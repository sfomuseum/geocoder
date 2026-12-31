package parquet

import (
	"errors"
	"fmt"
	"io"

	"github.com/parquet-go/parquet-go"
)

// FindRecordById scans any parquet schema by an ID field.
// T: Represents the Go struct model to return
// K: Represents the search key type (string or int64)
func FindRecordById[T any, K Id](uri string, id K) (T, error) {

	var zero T

	rsp, err := FindRecordByIdAll[T, K](uri, id)

	if err != nil {
		return zero, err
	}

	switch len(rsp) {
	case 1:
		return rsp[0], nil
	case 0:
		return zero, fmt.Errorf("Not found")
	default:
		return zero, fmt.Errorf("Multiple results")
	}
}

func FindRecordByIdAll[T any, K Id](uri string, id K) ([]T, error) {

	file, sz, err := OpenURI(uri)

	if err != nil {
		return nil, err
	}

	defer file.Close()

	pf, err := parquet.OpenFile(file, sz)

	if err != nil {
		return nil, err
	}

	return FindRecordByIdWithParquetFileAll[T, K](file, pf, id)
}

func FindRecordByIdWithParquetFile[T any, K Id](file io.ReaderAt, pf *parquet.File, id K) (T, error) {

	var zero T

	rsp, err := FindRecordByIdWithParquetFileAll[T, K](file, pf, id)

	if err != nil {
		return zero, err
	}

	switch len(rsp) {
	case 1:
		return rsp[0], nil
	case 0:
		return zero, fmt.Errorf("Not found")
	default:
		return zero, fmt.Errorf("Multiple results")
	}
}

// FindRecordByIdWithParquetFileAll returns all the records in 'pf' matching 'id'. All reads are
// made through 'pf'; the first argument is not used and is kept for compatibility.
func FindRecordByIdWithParquetFileAll[T any, K Id](_ io.ReaderAt, pf *parquet.File, id K) ([]T, error) {

	id_idx := 0

	// Nested columns mean that the position of a field is not necessarily the position of its column
	leaf, ok := pf.Schema().Lookup("id")

	if ok {
		id_idx = leaf.ColumnIndex
	}

	var target parquet.Value

	switch v := any(id).(type) {
	case int64:
		target = parquet.Int64Value(v)
	case string:
		target = parquet.ByteArrayValue([]byte(v))
	}

	// rg_start is the position in the file of the first row in a row group
	var rg_start int64
	var matched_idx []int64

	values := make([]parquet.Value, 1024)

	for _, rg := range pf.RowGroups() {

		chunks := rg.ColumnChunks()

		if len(chunks) > id_idx {

			rows, err := findRows(chunks[id_idx], id, target, values)

			if err != nil {
				return nil, err
			}

			for _, row := range rows {
				matched_idx = append(matched_idx, rg_start+row)
			}
		}

		rg_start += rg.NumRows()
	}

	return fetchFullRowsAt[T](pf, matched_idx)
}

// findRows returns the positions, relative to the start of the column chunk, of values matching 'id'.
// The bloom filter and page index are used, if present, to avoid reading pages.
func findRows[K Id](chunk parquet.ColumnChunk, id K, target parquet.Value, values []parquet.Value) ([]int64, error) {

	// Bloom filters and min/max statistics can only be trusted if the column and ID have the same type
	same_type := chunk.Type().Kind() == target.Kind()

	if same_type {

		bf := chunk.BloomFilter()

		if bf != nil {

			has_value, err := bf.Check(target)

			if err == nil && !has_value {
				return nil, nil
			}
		}
	}

	pages := chunk.Pages()
	defer pages.Close()

	var matches []int64

	// scan appends the matches in the next page, whose first row is 'row', and returns the
	// number of values in the page.
	scan := func(row int64) (int64, error) {

		p, err := pages.ReadPage()

		if err != nil {
			return 0, err
		}

		defer parquet.Release(p)

		r := p.Values()
		var count int64

		for {

			n, err := r.ReadValues(values)

			for i, v := range values[:n] {

				if matchesId(v, id) {
					matches = append(matches, row+count+int64(i))
				}
			}

			count += int64(n)

			if errors.Is(err, io.EOF) {
				return count, nil
			}

			if err != nil {
				return count, err
			}

			if n == 0 {
				return count, io.ErrNoProgress
			}
		}
	}

	if same_type {

		column_index, column_err := chunk.ColumnIndex()
		offset_index, offset_err := chunk.OffsetIndex()

		if column_err == nil && offset_err == nil && column_index.NumPages() == offset_index.NumPages() {

			compare := chunk.Type().Compare

			for i := range column_index.NumPages() {

				if column_index.NullPage(i) || compare(target, column_index.MinValue(i)) < 0 || compare(target, column_index.MaxValue(i)) > 0 {
					continue
				}

				first_row := offset_index.FirstRowIndex(i)
				err := pages.SeekToRow(first_row)

				if err != nil {
					return nil, fmt.Errorf("Failed to seek to row at index %d, %w", first_row, err)
				}

				_, err = scan(first_row)

				if err != nil {
					return nil, fmt.Errorf("Failed to read page, %w", err)
				}
			}

			return matches, nil
		}
	}

	var row int64

	for {

		n, err := scan(row)

		if errors.Is(err, io.EOF) {
			return matches, nil
		}

		if err != nil {
			return nil, fmt.Errorf("Failed to read page, %w", err)
		}

		row += n
	}
}

// matchesId reports whether 'v' is equal to 'id'.
func matchesId[K Id](v parquet.Value, id K) bool {

	if v.IsNull() {
		return false
	}

	switch target := any(id).(type) {
	case int64:

		switch v.Kind() {
		case parquet.Int64:
			return v.Int64() == target
		case parquet.Int32:
			return int64(v.Int32()) == target
		}

	case string:

		switch v.Kind() {
		case parquet.ByteArray, parquet.FixedLenByteArray:
			return string(v.ByteArray()) == target
		default:
			return v.String() == target
		}
	}

	return false
}

func fetchFullRowsAt[T any](pf *parquet.File, row_idx []int64) ([]T, error) {

	if len(row_idx) == 0 {
		return []T{}, nil
	}

	// Passing 'pf' reuses the already opened file rather than reading its metadata again
	reader := parquet.NewReader(pf, pf.Schema())
	defer reader.Close()

	results := make([]T, 0, len(row_idx))
	buf := make([]parquet.Row, 1)

	schema := parquet.SchemaOf(new(T))

	for _, idx := range row_idx {

		err := reader.SeekToRow(idx)

		if err != nil {
			return nil, fmt.Errorf("Failed to seek to row at index %d, %w", idx, err)
		}

		n, err := reader.ReadRows(buf)

		if n > 0 {

			var record T

			err := schema.Reconstruct(&record, buf[0])

			if err != nil {
				return nil, fmt.Errorf("Failed reconstructing record from schema, %w", err)
			}

			results = append(results, record)
		}

		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("Read error, %w", err)
		}
	}

	return results, nil
}
