package parquet

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/url"
	"sync"

	sfom_parquet "github.com/sfomuseum/go-parquet"
	wof_writer "github.com/whosonfirst/go-writer/v3"
)

func init() {

	ctx := context.Background()
	err := wof_writer.RegisterWriter(ctx, "parquet", NewWOFWriter)

	if err != nil {
		panic(err)
	}
}

// WOFWriter implements the whosonfirst/go-writer/v3.Writer interface, writing each GeoJSON feature as a row
// in a single Parquet file.
type WOFWriter struct {
	// path is the destination of the Parquet file.
	path string
	// writer is the underlying Parquet writer.
	writer *sfom_parquet.ParquetWriter[*Record]
	// mu serializes access to writer and closed.
	mu sync.Mutex
	// closed is true once Close has been called.
	closed bool
}

// NewWOFWriter returns a new WOFWriter for 'uri' which takes the form of parquet://{PATH} where {PATH} is a
// local file path, "-" (STDOUT) or "/dev/null". An existing file is truncated. It is registered with the
// whosonfirst/go-writer/v3 package for the "parquet" scheme.
func NewWOFWriter(ctx context.Context, uri string) (wof_writer.Writer, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// The first element of a relative path is parsed as the URI's host
	path := u.Host + u.Path

	if path == "" {
		return nil, fmt.Errorf("URI is missing a path")
	}

	pw, err := NewWriter(ctx, path)

	if err != nil {
		return nil, fmt.Errorf("Failed to create Parquet writer, %w", err)
	}

	wr := &WOFWriter{
		path:   path,
		writer: pw,
	}

	return wr, nil
}

// Write converts the GeoJSON feature in 'r' to a Record and adds it to the Parquet file, returning the number
// of rows written. 'key' is ignored.
func (wr *WOFWriter) Write(ctx context.Context, key string, r io.ReadSeeker) (int64, error) {

	wr.mu.Lock()
	defer wr.mu.Unlock()

	n, err := WriteFromReader(wr.writer, r)

	if err != nil {
		return 0, err
	}

	return int64(n), nil
}

// WriterURI returns the path of the Parquet file; 'key' is ignored.
func (wr *WOFWriter) WriterURI(ctx context.Context, key string) string {
	return wr.path
}

// Flush is a no-op and returns nil. Buffered rows are written by Close.
func (wr *WOFWriter) Flush(ctx context.Context) error {
	return nil
}

// Close writes any buffered rows and the Parquet footer. Subsequent calls do nothing.
func (wr *WOFWriter) Close(ctx context.Context) error {

	wr.mu.Lock()
	defer wr.mu.Unlock()

	if wr.closed {
		return nil
	}

	wr.closed = true
	return wr.writer.Close()
}

// SetLogger is a no-op and returns nil.
func (wr *WOFWriter) SetLogger(ctx context.Context, logger *log.Logger) error {
	return nil
}
