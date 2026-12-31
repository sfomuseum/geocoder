package parquet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"log/slog"

	parquet_go "github.com/parquet-go/parquet-go"
)

// DefaultReadBatchSize is the number of records [Iterate] reads at a time.
const DefaultReadBatchSize int = 100

// Iterate returns a sequence that yields pointers to records of type `T` read from the
// specified URIs.  The iterator is generic over the record type. Records are read in batches
// so that a whole file is not held in memory.
func Iterate[T any](ctx context.Context, uris ...string) iter.Seq2[*T, error] {

	return func(yield func(*T, error) bool) {

		for _, uri := range uris {

			logger := slog.Default()
			logger = logger.With("uri", uri)

			logger.Debug("Read records from URI")

			if !iterateURI[T](ctx, uri, yield) {
				return
			}
		}
	}
}

// iterateURI yields the records in 'uri'. It returns false if iteration should stop.
func iterateURI[T any](ctx context.Context, uri string, yield func(*T, error) bool) bool {

	r, sz, err := OpenURIWithOptions(ctx, uri, nil)

	if err != nil {
		yield(nil, fmt.Errorf("Failed to open URI '%s', %w", uri, err))
		return false
	}

	defer r.Close()

	pf, err := parquet_go.OpenFile(r, sz)

	if err != nil {
		yield(nil, fmt.Errorf("Failed to create Parquet reader for %s, %w", uri, err))
		return false
	}

	reader := parquet_go.NewGenericReader[*T](pf)
	defer reader.Close()

	for {

		// A new slice for each batch so that callers can safely keep records
		rows := make([]*T, DefaultReadBatchSize)

		n, err := reader.Read(rows)

		for _, rec := range rows[:n] {

			if !yield(rec, nil) {
				return false
			}
		}

		if errors.Is(err, io.EOF) {
			return true
		}

		if err != nil {
			yield(nil, fmt.Errorf("Failed to read records from %s, %w", uri, err))
			return false
		}
	}
}
