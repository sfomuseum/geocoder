package iterate

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"

	parquet_go "github.com/parquet-go/parquet-go"
	sfom_parquet "github.com/sfomuseum/go-parquet"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-ioutil"
	"github.com/whosonfirst/go-whosonfirst/v5/iterate/filters"
	parquet_wof "github.com/whosonfirst/go-whosonfirst/v5/parquet"
	wof_uri "github.com/whosonfirst/go-whosonfirst/v5/uri"
)

// DefaultParquetHTTPTimeout is the default time limit for receiving response headers when fetching a remote Parquet file.
const DefaultParquetHTTPTimeout time.Duration = 30 * time.Second

func init() {
	MustRegisterIterator(context.Background(), "parquet", NewParquetIterator)
}

// ParquetIterator implements the `Iterator` interface for crawling records in Parquet files produced
// by `github.com/whosonfirst/go-whosonfirst/v5/parquet`.
type ParquetIterator struct {
	// Iterator is the embedded interface; it is left nil and its methods are implemented by ParquetIterator.
	Iterator
	// seen is the count of documents that have been processed so far.
	seen int64
	// iterating indicates whether records are still being iterated.
	iterating *atomic.Bool
	// filters is a `filters.Filters` instance used to include or exclude specific records from being crawled.
	filters filters.Filters
	// http_client is used to fetch remote Parquet files.
	http_client *http.Client
	// max_bytes is the maximum size of a remote Parquet file. Zero or less means no limit.
	max_bytes int64
}

// NewParquetIterator returns a new `ParquetIterator` instance configured by 'uri' in the form of:
//
//	parquet://
//
// Supported query parameters:
//
//   - `?include=` Zero or more `aaronland/go-json-query` query strings containing rules that must match.
//   - `?exclude=` Zero or more `aaronland/go-json-query` query strings containing rules that exclude a record.
//   - `?include_mode=` A valid `aaronland/go-json-query` query mode string for inclusion rules.
//   - `?exclude_mode=` A valid `aaronland/go-json-query` query mode string for exclusion rules.
//   - `?timeout=` A Go duration string (for example "10s") limiting how long to wait for response headers of a remote (http or https) Parquet file. Defaults to DefaultParquetHTTPTimeout; "0" disables the limit.
//   - `?max-bytes=` The maximum size in bytes of a remote Parquet file; larger files produce an error. Defaults to 0 (no limit).
func NewParquetIterator(ctx context.Context, uri string) (Iterator, error) {

	f, err := filters.NewQueryFiltersFromURI(ctx, uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to create filters from query, %w", err)
	}

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	q := u.Query()

	timeout := DefaultParquetHTTPTimeout

	if q.Has("timeout") {

		d, err := time.ParseDuration(q.Get("timeout"))

		if err != nil || d < 0 {
			return nil, fmt.Errorf("Invalid timeout parameter '%s'", q.Get("timeout"))
		}

		timeout = d
	}

	var max_bytes int64

	if q.Has("max-bytes") {

		n, err := strconv.ParseInt(q.Get("max-bytes"), 10, 64)

		if err != nil || n < 0 {
			return nil, fmt.Errorf("Invalid max-bytes parameter '%s'", q.Get("max-bytes"))
		}

		max_bytes = n
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = timeout

	it := &ParquetIterator{
		filters:     f,
		seen:        int64(0),
		iterating:   new(atomic.Bool),
		http_client: &http.Client{Transport: transport},
		max_bytes:   max_bytes,
	}

	return it, nil
}

// Iterate returns an `iter.Seq2[*Record, error]` for each record encountered in 'uris'.
func (it *ParquetIterator) Iterate(ctx context.Context, uris ...string) iter.Seq2[*Record, error] {

	return func(yield func(rec *Record, err error) bool) {

		it.iterating.Swap(true)
		defer it.iterating.Swap(false)

		for _, uri := range uris {

			logger := slog.Default()
			logger = logger.With("uri", uri)

			logger.Debug("Read records from URI")

			u, err := url.Parse(uri)

			if err != nil {
				logger.Error("Failed to parse URI", "error", err)

				if !yield(nil, fmt.Errorf("Failed to parse URI '%s', %w", uri, err)) {
					return
				}

				continue
			}

			switch u.Scheme {
			case "http", "https":
				if !it.iterateHTTP(ctx, uri, yield) {
					return
				}
			default:
				if !it.iterateLocal(ctx, uri, yield) {
					return
				}
			}

			logger.Debug("Finished processing URI", "count seen (total)", it.Seen())
		}
	}
}

// iterateLocal yields the records of the Parquet file identified by 'uri' (any URI that is not "http"
// or "https"). It returns false if iteration should stop.
func (it *ParquetIterator) iterateLocal(ctx context.Context, uri string, yield func(*Record, error) bool) bool {

	i := 0

	for p_rec, err := range sfom_parquet.Iterate[parquet_wof.Record](ctx, uri) {

		if err != nil {
			return yield(nil, fmt.Errorf("Failed to iterate Parquet URI '%s', %w", uri, err))
		}

		keep, err := it.yieldParquetRecord(ctx, uri, i, p_rec, yield)
		i++

		if err != nil || !keep {
			return keep
		}
	}

	return true
}

// iterateHTTP fetches the remote Parquet file at 'uri' and yields its records. It returns false if
// iteration should stop.
func (it *ParquetIterator) iterateHTTP(ctx context.Context, uri string, yield func(*Record, error) bool) bool {

	logger := slog.Default()
	logger = logger.With("uri", uri)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)

	if err != nil {
		return yield(nil, fmt.Errorf("Failed to create request for %s, %w", uri, err))
	}

	rsp, err := it.http_client.Do(req)

	if err != nil {
		logger.Error("Failed to retrieve URI", "error", err)
		return yield(nil, fmt.Errorf("Failed to retrieve %s, %w", uri, err))
	}

	if rsp.StatusCode != http.StatusOK {
		rsp.Body.Close()
		logger.Error("Unexpected status code", "status", rsp.Status)
		return yield(nil, fmt.Errorf("Failed to retrieve %s, unexpected status code: %s", uri, rsp.Status))
	}

	var body io.ReadCloser = rsp.Body

	if it.max_bytes > 0 {

		if rsp.ContentLength > it.max_bytes {
			rsp.Body.Close()
			return yield(nil, fmt.Errorf("%s is too large (%d bytes, limit is %d)", uri, rsp.ContentLength, it.max_bytes))
		}

		body = http.MaxBytesReader(nil, rsp.Body, it.max_bytes)
	}

	r := sfom_parquet.NewCachedReaderAt(body)
	defer r.Close()

	rows, err := parquet_go.Read[*parquet_wof.Record](r, rsp.ContentLength)

	if err != nil {
		logger.Error("Failed to create Parquet reader", "error", err)
		return yield(nil, fmt.Errorf("Failed to create Parquet reader for %s, %w", uri, err))
	}

	for i, p_rec := range rows {

		keep, err := it.yieldParquetRecord(ctx, uri, i, p_rec, yield)

		if err != nil || !keep {
			return keep
		}
	}

	return true
}

// yieldParquetRecord converts 'p_rec', the record at position 'idx' in 'uri', to a GeoJSON `Record`,
// applies any filters and passes it to 'yield'. The boolean return value indicates whether iteration
// should continue (it is the result of 'yield' if anything was yielded). The error is non-nil if
// processing the record failed, in which case it has already been passed to 'yield'.
func (it *ParquetIterator) yieldParquetRecord(ctx context.Context, uri string, idx int, p_rec *parquet_wof.Record, yield func(*Record, error) bool) (bool, error) {

	atomic.AddInt64(&it.seen, 1)

	body, err := p_rec.AsGeoJSONBytes()

	if err != nil {
		err = fmt.Errorf("Failed to derive geojson from record %d for %s#%d, %w", idx, uri, idx, err)
		return yield(nil, err), err
	}

	path := fmt.Sprintf("%s#%d", uri, idx)

	// 0 is a valid WOF ID
	if p_rec.Id >= 0 {

		uri_args := &wof_uri.URIArgs{}
		alt_rsp := gjson.GetBytes(body, "properties.src:alt_label")
		alt_label := alt_rsp.String()

		if alt_label != "" {
			uri_args.IsAlternate = true
			uri_args.AltGeom = &wof_uri.AltGeom{
				Source: alt_label,
			}
		}

		rel_path, err := wof_uri.Id2RelPath(p_rec.Id, uri_args)
		if err == nil {
			path = rel_path
		}
	}

	br := bytes.NewReader(body)
	rsc, err := ioutil.NewReadSeekCloser(br)

	if err != nil {
		err = fmt.Errorf("Failed to create ReadSeekCloser for record %d of %s, %w", idx, path, err)
		return yield(nil, err), err
	}

	if it.filters != nil {

		ok, err := ApplyFilters(ctx, rsc, it.filters)

		if err != nil {
			rsc.Close()
			err = fmt.Errorf("Failed to apply filters for '%s', %w", path, err)
			return yield(nil, err), err
		}

		if !ok {
			rsc.Close()
			return true, nil
		}
	}

	rec := &Record{
		Path: path,
		Body: rsc,
	}

	return yield(rec, nil), nil
}

// Seen returns the total number of records processed so far.
func (it *ParquetIterator) Seen() int64 {
	return atomic.LoadInt64(&it.seen)
}

// IsIterating returns a boolean value indicating whether 'it' is still processing documents.
func (it *ParquetIterator) IsIterating() bool {
	return it.iterating.Load()
}

// Close performs any implementation specific tasks before terminating the iterator.
func (it *ParquetIterator) Close() error {
	return nil
}
