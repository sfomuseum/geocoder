package query

import (
	"context"
	"flag"
	"fmt"

	"github.com/sfomuseum/geocoder/coarse"
	"github.com/sfomuseum/go-embeddings"
	"github.com/sfomuseum/go-flags/flagset"
)

// Options holds the resolved configuration for running a command-line geocoding query.
type Options struct {
	// Geocoder is the geocoder backend to query.
	Geocoder coarse.Geocoder
	// Embedder generates query embeddings when EmbeddingsSearch is true.
	Embedder embeddings.Embedder[float32]
	// Query is the place name or term to search for.
	Query string
	// EmbeddingsSearch enables vector similarity search using Embedder.
	EmbeddingsSearch bool
	// EmbeddingsModel specifies the model identifier used for query embeddings.
	EmbeddingsModel string
	// Lang filters results by 3-letter language code.
	Lang string
	// LangTag filters results by Who's On First language tag.
	LangTag string
	// Placetypes filters results to one or more placetypes.
	Placetypes []string
	// Countries filters results to one or more 2-letter ISO country codes.
	Countries []string
	// BelongsTo filters results to descendants of one or more ancestor identifiers.
	BelongsTo []string
	// Bounds filters results to those intersecting the given bounding box string.
	Bounds string
	// DateStarts filters results by EDTF start date range.
	DateStarts string
	// DateEnds filters results by EDTF end date range.
	DateEnds string
	// Source filters results by identifier prefix.
	Source string
	// Page is the 1-based pagination page number to return.
	Page int64
	// PerPage is the number of results to return per page.
	PerPage int64
	// QueryTimeout is the maximum query duration in seconds.
	QueryTimeout int
	// Mode selects the output format (csv, geojson, or tab).
	Mode string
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
		}
	}()

	if embeddings_search {

		embedder, err := embeddings.NewEmbedder32(ctx, embedder_uri)

		if err != nil {
			return nil, fmt.Errorf("Failed to create embedder, %w", err)
		}

		opts.Embedder = embedder
		opts.EmbeddingsModel = embeddings_model
	}

	opts.EmbeddingsSearch = embeddings_search
	opts.Lang = lang
	opts.LangTag = lang_tag
	opts.Placetypes = placetypes
	opts.Query = query
	opts.Countries = countries
	opts.BelongsTo = belongsto
	opts.Bounds = str_bounds
	opts.DateStarts = date_starts
	opts.DateEnds = date_ends
	opts.Source = source
	opts.Page = page
	opts.PerPage = per_page
	opts.QueryTimeout = query_timeout
	opts.Mode = mode
	opts.Verbose = verbose

	close_on_err = false
	return opts, nil
}
