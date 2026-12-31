package server

import (
	"context"
	"flag"
	"fmt"

	"github.com/sfomuseum/geocoder/coarse"
	"github.com/sfomuseum/go-flags/flagset"
)

// Options holds the resolved configuration for running the coarse geocoder HTTP server.
type Options struct {
	// Geocoder is the geocoder backend used to answer API requests.
	Geocoder coarse.Geocoder
	// ServerURI is the aaronland/go-http/v5/server URI to listen on.
	ServerURI string
	// Prefix is an optional URL path prefix mounted ahead of all server routes.
	Prefix string
	// QueryTimeout is the maximum query duration in seconds.
	QueryTimeout int
	// AllowQueryEmbeddings enables vector embedding queries on /api/query/.
	AllowQueryEmbeddings bool
	// PaginationPerPage is the maximum number of results returned per API request.
	PaginationPerPage int64
	// Demo serves the embedded web demo at the server root URL when true.
	Demo bool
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

	opts.ServerURI = server_uri
	opts.Prefix = prefix
	opts.QueryTimeout = query_timeout
	opts.PaginationPerPage = per_page
	opts.Demo = with_demo
	opts.AllowQueryEmbeddings = allow_query_embeddings

	opts.Verbose = verbose

	return opts, nil
}
