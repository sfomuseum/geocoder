package iterate

import (
	"context"
	"iter"

	"github.com/aaronland/go-roster/v2"
)

// Iterator defines an interface for iterating through collections of Who's On First documents.
type Iterator interface {
	// Iterate will return an `iter.Seq2[*Record, error]` for each record encountered in one or more URIs.
	Iterate(context.Context, ...string) iter.Seq2[*Record, error]
	// Seen returns the total number of records processed so far.
	Seen() int64
	// IsIterating returns a boolean value indicating whether the iterator is still processing documents.
	IsIterating() bool
	// Close performs any implementation specific tasks before terminating the iterator.
	Close() error
}

// registry maps URI schemes to Iterator initialization functions.
var registry = roster.NewRegistry[Iterator]()

// IteratorInitializationFunc is a function used to create an Iterator from a URI.
type IteratorInitializationFunc = roster.Factory[Iterator]

// MustRegisterIterator is like RegisterIterator but panics if registration fails.
func MustRegisterIterator(ctx context.Context, scheme string, fn IteratorInitializationFunc) {

	err := RegisterIterator(ctx, scheme, fn)

	if err != nil {
		panic(err)
	}
}

// RegisterIterator registers 'fn' as the function used to create Iterator instances for 'scheme'.
func RegisterIterator(ctx context.Context, scheme string, fn IteratorInitializationFunc) error {
	return registry.Register(ctx, scheme, fn)
}

// NewIterator returns a new Iterator for 'uri', using the initialization function registered for its scheme.
func NewIterator(ctx context.Context, uri string) (Iterator, error) {
	return registry.New(ctx, uri)
}

// IteratorSchemes returns the list of registered iterator schemes.
func IteratorSchemes() []string {
	return registry.Schemes(context.Background())
}
