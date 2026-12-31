//go:build !wasmjs

package parquet

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"time"
)

// DefaultHTTPTimeout is the time limit for receiving response headers when fetching a remote URI.
// Zero means no limit. It is not applied to a client passed in [OpenOptions].
var DefaultHTTPTimeout = 30 * time.Second

// OpenOptions configures [OpenURIWithOptions]. The zero value uses the defaults.
type OpenOptions struct {
	// HTTPClient is used to fetch remote URIs.
	HTTPClient *http.Client
	// MaxDownloadBytes is the largest remote file which will be downloaded in full, which happens
	// when a server does not support range requests. Zero means no limit.
	MaxDownloadBytes int64
}

// OpenURI opens the local file or HTTP(S) URL 'uri' and returns it along with its size.
func OpenURI(uri string) (ReadCloserAt, int64, error) {
	return OpenURIWithOptions(context.Background(), uri, nil)
}

// OpenURIWithOptions opens the local file or HTTP(S) URL 'uri' and returns it along with its size.
// Remote files are read using HTTP range requests if the server supports them, otherwise they are
// downloaded in to memory as they are read. 'ctx' applies to all the requests made by the returned
// reader, so cancelling it causes any later request to fail. 'opts' may be nil.
func OpenURIWithOptions(ctx context.Context, uri string, opts *OpenOptions) (ReadCloserAt, int64, error) {

	if opts == nil {
		opts = &OpenOptions{}
	}

	var r ReadCloserAt
	var sz int64

	err := ctx.Err()

	if err != nil {
		return nil, 0, err
	}

	u, err := url.Parse(uri)

	if err != nil {
		return nil, 0, err
	}

	switch u.Scheme {
	case "http", "https":

		return openHTTP(ctx, uri, opts)

	default:

		f, err := os.Open(uri)

		if err != nil {
			return nil, 0, err
		}

		info, err := f.Stat()

		if err != nil {
			f.Close()
			return nil, 0, err
		}

		r = f
		sz = info.Size()
	}

	return r, sz, nil
}
