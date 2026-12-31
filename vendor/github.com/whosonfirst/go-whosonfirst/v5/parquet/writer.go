package parquet

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	sfom_parquet "github.com/sfomuseum/go-parquet"
)

// NewWriter returns a new Parquet writer for Records, writing to 'uri'.
func NewWriter(ctx context.Context, uri string) (*sfom_parquet.ParquetWriter[*Record], error) {
	return NewGenericWriter[*Record](ctx, uri)
}

// NewWriterWithWriteCloser returns a new Parquet writer for Records, writing to 'wr'.
func NewWriterWithWriteCloser(ctx context.Context, wr io.WriteCloser) (*sfom_parquet.ParquetWriter[*Record], error) {
	return NewGenericWriterWithWriteCloser[*Record](ctx, wr)
}

// NewGenericWriter returns a new Parquet writer for rows of type T, writing to 'uri' which is a local file path,
// "-" (STDOUT) or "/dev/null". An existing file is truncated.
func NewGenericWriter[T any](ctx context.Context, uri string) (*sfom_parquet.ParquetWriter[T], error) {

	switch uri {
	case "-", "/dev/null":
		return sfom_parquet.NewWriter[T](ctx, uri)
	}

	abs_path, err := filepath.Abs(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive absolute path for %s, %w", uri, err)
	}

	// sfom_parquet.NewWriter doesn't truncate, which would leave stale data after the new footer.
	wr, err := os.OpenFile(abs_path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)

	if err != nil {
		return nil, fmt.Errorf("Failed to open %s for writing, %w", uri, err)
	}

	return NewGenericWriterWithWriteCloser[T](ctx, wr)
}

// NewGenericWriterWithWriteCloser returns a new Parquet writer for rows of type T, writing to 'wr'.
func NewGenericWriterWithWriteCloser[T any](ctx context.Context, wr io.WriteCloser) (*sfom_parquet.ParquetWriter[T], error) {

	return sfom_parquet.NewWriterWithIoWriteCloser[T](ctx, wr)
}

// WriteFromReader converts the GeoJSON feature in 'r' to a Record and writes it with 'pw', returning the
// result of the write. It returns 0 and an error if the feature can't be converted.
func WriteFromReader(pw *sfom_parquet.ParquetWriter[*Record], r io.Reader) (int, error) {

	record, err := RecordFromGeoJSONReader(r)

	if err != nil {
		return 0, err
	}

	return pw.Write([]*Record{record})
}
