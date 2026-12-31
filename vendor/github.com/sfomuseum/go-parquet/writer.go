package parquet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	parquet_go "github.com/parquet-go/parquet-go"
)

// nopWriteCloser is an io.WriteCloser that does nothing on Close().
type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// NopWriteCloser returns an io.WriteCloser that wraps w and whose Close() is a no‑op.
func NopWriteCloser(w io.Writer) io.WriteCloser {
	return nopWriteCloser{w}
}

// DefaultBatchSize is the number of rows a [ParquetWriter] buffers before writing them.
const DefaultBatchSize int = 10000

// ParquetWriter is a convenience struct for wrapping the creation of both a Parquet "GenericWriter"
// and the underlying [io.Writer] instance that it writes to.
type ParquetWriter[T any] struct {
	writer         io.WriteCloser
	parquet_writer *parquet_go.GenericWriter[T]
	batch_size     int
	buffer         []T
	mu             *sync.RWMutex
}

// NewWriter returns a new [ParquetWriter] instance configured using 'uri'. If 'uri' is "-"
// then data written (to the writer) will be dispatched to STDOUT. Otherwise 'uri' will be
// treated as the path to a file on the local filesystem, and any existing file is truncated.
// Zero or more 'opts' are passed to the underlying Parquet `GenericWriter`.
func NewWriter[T any](ctx context.Context, uri string, opts ...parquet_go.WriterOption) (*ParquetWriter[T], error) {

	var wr io.WriteCloser

	switch uri {
	case "-":
		wr = NopWriteCloser(os.Stdout)
	case "/dev/null":
		wr = NopWriteCloser(io.Discard)
	default:

		abs_uri, err := filepath.Abs(uri)

		if err != nil {
			return nil, err
		}

		w, err := os.OpenFile(abs_uri, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)

		if err != nil {
			return nil, fmt.Errorf("Failed to open %s for writing, %w", uri, err)
		}

		wr = w
	}

	return NewWriterWithIoWriteCloser[T](ctx, wr, opts...)
}

// NewWriterWithIoWriteCloser returns a new [ParquetWriter] instance which writes to 'wr'.
// Zero or more 'opts' are passed to the underlying Parquet `GenericWriter`.
func NewWriterWithIoWriteCloser[T any](ctx context.Context, wr io.WriteCloser, opts ...parquet_go.WriterOption) (*ParquetWriter[T], error) {

	p_wr := parquet_go.NewGenericWriter[T](wr, opts...)

	mu := new(sync.RWMutex)
	buf := make([]T, 0)

	pw := &ParquetWriter[T]{
		writer:         wr,
		parquet_writer: p_wr,
		batch_size:     DefaultBatchSize,
		buffer:         buf,
		mu:             mu,
	}

	return pw, nil
}

// SetBatchSize sets the number of rows to buffer before writing them. A value of 1 or less
// writes rows immediately.
func (pw *ParquetWriter[T]) SetBatchSize(size int) {

	pw.mu.Lock()
	defer pw.mu.Unlock()

	pw.batch_size = size
}

// WriteRow writes a single record of type T to the underlying Parquet writer.
// It simply wraps the record in a one‑element slice and forwards the call to
// the generic Write method.
func (pw *ParquetWriter[T]) WriteRow(row T) (int, error) {
	return pw.Write([]T{row})
}

// Write buffers 'rows', dispatching them to the underlying Parquet `GenericWriter` instance
// once the batch size is reached. It returns the number of rows accepted.
func (pw *ParquetWriter[T]) Write(rows []T) (int, error) {

	pw.mu.Lock()
	defer pw.mu.Unlock()

	pw.buffer = append(pw.buffer, rows...)

	if len(pw.buffer) >= pw.batch_size {

		_, err := pw.writeBuffer()

		if err != nil {
			return 0, err
		}
	}

	return len(rows), nil
}

// Flush writes any buffered rows and then invokes the underlying Parquet `GenericWriter`
// instance's `Flush` method, which writes them out as a row group and frees their memory.
func (pw *ParquetWriter[T]) Flush() error {

	pw.mu.Lock()
	defer pw.mu.Unlock()

	_, err := pw.writeBuffer()

	if err != nil {
		return err
	}

	return pw.parquet_writer.Flush()
}

// Writer returns the underlying [io.WriteCloser] instance.
func (pw *ParquetWriter[T]) Writer() io.WriteCloser {
	return pw.writer
}

// ParquetWriter returns the underlying	Parquet	`GenericWriter`	instance.
func (pw *ParquetWriter[T]) ParquetWriter() *parquet_go.GenericWriter[T] {
	return pw.parquet_writer
}

// Close will flush any remaining output and close both the underlying Parquet `GenericWriter`
// and [io.WriteCloser] instances. The [io.WriteCloser] is closed even if writing fails.
func (pw *ParquetWriter[T]) Close() (close_err error) {

	pw.mu.Lock()
	defer pw.mu.Unlock()

	defer func() {

		err := pw.writer.Close()

		if err != nil {
			close_err = errors.Join(close_err, fmt.Errorf("Failed to close writer, %w", err))
		}
	}()

	// Returning before the footer is written means an incomplete file can't be read
	_, err := pw.writeBuffer()

	if err != nil {
		return fmt.Errorf("Failed to write buffered rows, %w", err)
	}

	err = pw.parquet_writer.Close()

	if err != nil {
		return fmt.Errorf("Failed to close Parquet writer, %w", err)
	}

	return nil
}

func (pw *ParquetWriter[T]) writeBuffer() (int, error) {

	var n int
	var err error

	if len(pw.buffer) > 0 {

		n, err = pw.parquet_writer.Write(pw.buffer)

		if err != nil {
			return n, err
		}

		pw.buffer = make([]T, 0)
	}

	return n, nil
}
