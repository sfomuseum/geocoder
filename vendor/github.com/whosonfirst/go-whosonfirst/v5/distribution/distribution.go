// Package distribution defines an interface for building distributions of Who's On First data, and a registry
// of implementations identified by URI scheme. NullDistribution, in null.go, is a reference implementation to
// start from when writing a new one.
package distribution

import (
	"context"
	"fmt"

	"github.com/aaronland/go-roster/v2"
	wof_writer "github.com/whosonfirst/go-writer/v3"
	"gocloud.dev/blob"
)

// Distribution is built from the records of one or more sources. Callers write each source with its own writer,
// close it, and then call Commit. Abort should always be called once the Distribution is no longer needed, for
// example using defer. Implementations are not required to be safe for concurrent use.
type Distribution interface {
	// NewSourceWriter returns a go-writer.Writer which adds each GeoJSON feature written to it to the
	// distribution, as part of the source 'name'. Closing it completes the source.
	NewSourceWriter(ctx context.Context, name string) (wof_writer.Writer, error)
	// Commit completes the distribution. It should be called once every source writer has been closed. It returns
	// a description of everything which has been completed, including sources, sorted by name.
	Commit(context.Context) (InfoList, error)
	// Abort discards anything which is incomplete and releases any resources. Anything completed by closing
	// a source writer, or by Commit, is kept.
	Abort()
	// Close terminates the distibution and any internal processes that it uses.
	Close() error
}

// registry maps URI schemes to Distribution initialization functions.
var registry = roster.NewRegistry[DistributionInitializationFunc]()

// DistributionInitializationFunc is a function used to create a Distribution, configured by 'uri', which writes
// to the bucket 'b'. The Distribution must not close 'b'.
type DistributionInitializationFunc func(ctx context.Context, uri string, b *blob.Bucket) (Distribution, error)

// RegisterDistribution registers 'fn' as the function used to create Distribution instances for 'scheme'.
func RegisterDistribution(ctx context.Context, scheme string, fn DistributionInitializationFunc) error {

	if fn == nil {
		return fmt.Errorf("Nothing to register for scheme '%s'", scheme)
	}

	// go-roster factories only accept a URI so they are used to look up 'fn'
	return registry.Register(ctx, scheme, func(context.Context, string) (DistributionInitializationFunc, error) {
		return fn, nil
	})
}

// NewDistribution returns a new Distribution which writes to the bucket 'b', using the initialization function
// registered for the scheme of 'uri'. The caller is responsible for closing 'b', after calling Abort or Close on
// the Distribution.
func NewDistribution(ctx context.Context, uri string, b *blob.Bucket) (Distribution, error) {

	if b == nil {
		return nil, fmt.Errorf("Missing storage bucket")
	}

	fn, err := registry.New(ctx, uri)

	if err != nil {
		return nil, err
	}

	return fn(ctx, uri, b)
}

// Schemes returns the list of registered distribution schemes.
func Schemes() []string {
	return registry.Schemes(context.Background())
}
