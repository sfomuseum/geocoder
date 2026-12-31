package index

import (
	"context"
	"flag"
	"fmt"
	"github.com/aaronland/go-json-query"
	"log/slog"
	"net/url"
	"slices"

	"github.com/dgraph-io/ristretto/v2"
	"github.com/sfomuseum/geocoder/coarse"
	"github.com/sfomuseum/go-embeddings"
	"github.com/sfomuseum/go-flags/flagset"
	"github.com/whosonfirst/go-whosonfirst/v5/iterate"
)

// Options holds the resolved configuration for running the coarse geocoder indexer.
type Options struct {
	// Geocoder is the destination geocoder backend to write indexed records into.
	Geocoder coarse.Geocoder
	// Iterator reads records from the configured input sources.
	Iterator iterate.Iterator
	// IteratorSources lists the input URIs or paths passed to Iterator.
	IteratorSources []string
	// VectorCache optionally caches generated vector embeddings by text and model key.
	VectorCache *ristretto.Cache[string, *coarse.VectorEmbeddings]
	// Fresh disables checks for existing or unchanged records before indexing.
	Fresh bool
	// Prune removes existing records before re-adding updated versions.
	Prune bool
	// Offset skips records before this 1-based document offset.
	Offset int64
	// IndexJuggling enables pre-index and post-index schema optimizations.
	IndexJuggling bool
	// ExcludeDeprecated skips records marked as deprecated.
	ExcludeDeprecated bool
	// ExcludeSuperseded skips records marked as superseded.
	ExcludeSuperseded bool
	// ExcludeFunky skips records flagged as funky.
	ExcludeFunky bool
	// ExcludeNullIsland skips records whose centroid is at latitude 0, longitude 0.
	ExcludeNullIsland bool
	// Embedder generates vector embeddings when EmbeddingsIndex is true.
	Embedder embeddings.Embedder[float32]
	// EmbeddingsIndex enables generating and storing vector embeddings for place names.
	EmbeddingsIndex bool
	// EmbeddingsModel specifies the model identifier used for generating embeddings.
	EmbeddingsModel string
	// Verbose enables debug-level logging.
	Verbose bool
}

// OptionsFromFlagSet parses flags and GEOCODER_* environment variables into Options.
func OptionsFromFlagSet(ctx context.Context, fs *flag.FlagSet) (*Options, error) {

	flagset.Parse(fs)

	err := flagset.SetFlagsFromEnvVars(fs, "GEOCODER")

	if err != nil {
		return nil, fmt.Errorf("Failed to set flags from environment variables, %w", err)
	}

	opts := new(Options)

	gc, err := coarse.NewGeocoder(ctx, geocoder_uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to create geocoder, %w", err)
	}

	opts.Geocoder = gc

	close_on_err := true

	defer func() {
		if close_on_err {
			gc.Close()

			if opts.VectorCache != nil {
				opts.VectorCache.Close()
			}
		}
	}()

	resolved_iterator_uri := iterator_uri

	if exclude_deprecated || exclude_superseded || exclude_funky {

		exclude_deprecated_path := "properties.edtf:deprecated=.*"
		exclude_superseded_path := "properties.wof:superseded_by=.*"
		exclude_funky_path := "properties.mz:is_funky=1"

		u, err := url.Parse(resolved_iterator_uri)

		if err != nil {
			return nil, fmt.Errorf("Failed to parse iterator URI, %w", err)
		}

		q := u.Query()

		to_exclude := make([]string, 0)

		if exclude_deprecated {
			to_exclude = append(to_exclude, exclude_deprecated_path)
		}

		if exclude_superseded {
			to_exclude = append(to_exclude, exclude_superseded_path)
		}

		if exclude_funky {
			to_exclude = append(to_exclude, exclude_funky_path)
		}

		_, ok := q["exclude"]

		if ok {

			for _, v := range q["exclude"] {

				if !slices.Contains(to_exclude, v) {
					to_exclude = append(to_exclude, v)
				}
			}
		}

		q["exclude"] = to_exclude

		q.Set("exclude_mode", query.QUERYSET_MODE_ANY)
		u.RawQuery = q.Encode()
		resolved_iterator_uri = u.String()

		slog.Info("Rewrote iterator URI", "uri", resolved_iterator_uri)
	}

	iter, err := iterate.NewIterator(ctx, resolved_iterator_uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to create iterator, %w", err)
	}

	opts.Iterator = iter
	opts.IteratorSources = fs.Args()

	if embeddings_index {

		embedder, err := embeddings.NewEmbedder32(ctx, embedder_uri)

		if err != nil {
			return nil, fmt.Errorf("Failed to create embedder, %w", err)
		}

		opts.Embedder = embedder
		opts.EmbeddingsModel = embeddings_model
	}

	if embeddings_cache {

		cfg := &ristretto.Config[string, *coarse.VectorEmbeddings]{
			NumCounters: 1e7,
			MaxCost:     1 << 30,
			BufferItems: 64,
		}

		cache, err := ristretto.NewCache(cfg)

		if err != nil {
			return nil, fmt.Errorf("Failed to create vector cache, %w", err)
		}

		opts.VectorCache = cache
	}

	opts.EmbeddingsIndex = embeddings_index

	opts.Fresh = fresh
	opts.Prune = prune
	opts.Offset = offset
	opts.IndexJuggling = index_juggling
	opts.ExcludeDeprecated = exclude_deprecated
	opts.ExcludeSuperseded = exclude_superseded
	opts.ExcludeFunky = exclude_funky
	opts.ExcludeNullIsland = exclude_nullisland
	opts.Verbose = verbose

	close_on_err = false
	return opts, nil
}
