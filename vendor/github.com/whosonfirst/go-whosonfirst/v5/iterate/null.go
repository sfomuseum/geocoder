package iterate

import (
	"context"
	"iter"
)

func init() {
	MustRegisterIterator(context.Background(), "null", NewNullIterator)
}

// NullIterator implements the `Iterator` interface for appearing to crawl records but not doing anything.
type NullIterator struct {
	// Iterator is the embedded interface; it is left nil and its methods are implemented by NullIterator.
	Iterator
}

// NewNullIterator returns a new `NullIterator` instance configured by 'uri' in the form of:
//
//	null://
func NewNullIterator(ctx context.Context, uri string) (Iterator, error) {

	it := &NullIterator{}
	return it, nil
}

// Iterate does nothing and returns a sequence that yields no records.
func (it *NullIterator) Iterate(ctx context.Context, uris ...string) iter.Seq2[*Record, error] {
	return func(yield func(rec *Record, err error) bool) {}
}

// Seen always returns 0.
func (it *NullIterator) Seen() int64 {
	return int64(0)
}

// IsIterating reports whether the iterator is processing records. For a [NullIterator] it always returns false.
func (it *NullIterator) IsIterating() bool {
	return false
}

// Close performs any implementation specific tasks before terminating the iterator.
func (it *NullIterator) Close() error {
	return nil
}
