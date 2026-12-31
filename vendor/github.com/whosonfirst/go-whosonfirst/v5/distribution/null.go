package distribution

// This file is a reference implementation of the Distribution interface. To create a new kind of distribution
// copy it, register a new URI scheme and fill in the methods.

import (
	"context"
	"io"
	"log"

	wof_writer "github.com/whosonfirst/go-writer/v3"
	"gocloud.dev/blob"
)

// Registering the scheme makes the implementation available to NewDistribution. Implementations in other
// packages use a blank import of the package to run this.
func init() {

	err := RegisterDistribution(context.Background(), "null", NewNullDistribution)

	if err != nil {
		panic(err)
	}
}

// NullDistribution is a Distribution which discards everything written to it and creates no files.
type NullDistribution struct{}

// NewNullDistribution returns a new NullDistribution. 'uri' takes the form of null:// and is where other
// implementations would read their options from. 'b' is where they would create their files; it belongs to
// the caller, so must not be closed.
func NewNullDistribution(ctx context.Context, uri string, b *blob.Bucket) (Distribution, error) {
	return &NullDistribution{}, nil
}

// NewSourceWriter returns a writer which discards the records of the source 'name'.
func (d *NullDistribution) NewSourceWriter(ctx context.Context, name string) (wof_writer.Writer, error) {
	return &nullSourceWriter{}, nil
}

// Commit returns an empty list since nothing is created. Other implementations would complete their files here
// and return an Info for each one, sorted by name. They should not write index files, which is left to the caller.
func (d *NullDistribution) Commit(ctx context.Context) (InfoList, error) {
	return InfoList{}, nil
}

// Abort does nothing. Other implementations would discard incomplete files and release their resources. It is
// called even after a successful Commit.
func (d *NullDistribution) Abort() {}

// Close does nothing. Other implementations would release their resources, allowing for more than one call.
func (d *NullDistribution) Close() error {
	return nil
}

// nullSourceWriter is the writer.Writer for a single source of a NullDistribution.
type nullSourceWriter struct{}

// Write discards the GeoJSON feature in 'r'. 'key' is the path of the record.
func (wr *nullSourceWriter) Write(ctx context.Context, key string, r io.ReadSeeker) (int64, error) {
	return 0, nil
}

// WriterURI returns 'key' unchanged.
func (wr *nullSourceWriter) WriterURI(ctx context.Context, key string) string {
	return key
}

// Flush does nothing.
func (wr *nullSourceWriter) Flush(ctx context.Context) error {
	return nil
}

// Close does nothing. Other implementations would complete the source here.
func (wr *nullSourceWriter) Close(ctx context.Context) error {
	return nil
}

// SetLogger does nothing.
func (wr *nullSourceWriter) SetLogger(ctx context.Context, logger *log.Logger) error {
	return nil
}
