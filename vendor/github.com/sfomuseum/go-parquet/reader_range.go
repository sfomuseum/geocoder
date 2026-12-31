//go:build !wasmjs

package parquet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	// rangeBlockSize is the smallest amount requested from a server, so that the many small reads
	// made while decoding a Parquet file don't each become a request.
	rangeBlockSize int64 = 512 * 1024
	// rangeCacheBlocks is the number of blocks a reader keeps in memory.
	rangeCacheBlocks = 32
)

var _ ReadCloserAt = (*httpRangeReader)(nil)

// httpRangeReader reads a remote file using HTTP range requests.
type httpRangeReader struct {
	ctx        context.Context
	client     *http.Client
	ownsClient bool
	uri        string
	size       int64
	etag       string

	mu     sync.Mutex
	blocks map[int64][]byte
	recent []int64 // block numbers, least recently used first
	closed bool
}

// openHTTP asks for the first byte of 'uri' to find out whether the server supports range requests.
func openHTTP(ctx context.Context, uri string, opts *OpenOptions) (ReadCloserAt, int64, error) {

	client := opts.HTTPClient
	owns_client := client == nil

	if owns_client {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.ResponseHeaderTimeout = DefaultHTTPTimeout
		client = &http.Client{Transport: transport}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)

	if err != nil {
		return nil, 0, err
	}

	req.Header.Set("Range", "bytes=0-0")

	rsp, err := client.Do(req)

	if err != nil {
		return nil, 0, err
	}

	switch rsp.StatusCode {
	case http.StatusPartialContent:

		defer rsp.Body.Close()

		_, size, err := parseContentRange(rsp.Header.Get("Content-Range"))

		if err != nil {
			return nil, 0, fmt.Errorf("Failed to determine size of %s, %w", uri, err)
		}

		// Read the requested byte so that the connection can be reused
		io.Copy(io.Discard, io.LimitReader(rsp.Body, 1))

		r := &httpRangeReader{
			ctx:        ctx,
			client:     client,
			ownsClient: owns_client,
			uri:        uri,
			size:       size,
			blocks:     make(map[int64][]byte),
		}

		// Weak entity tags can't be used with If-Range
		etag := rsp.Header.Get("ETag")

		if !strings.HasPrefix(etag, "W/") {
			r.etag = etag
		}

		return r, size, nil

	case http.StatusOK:

		// The server ignored the Range header and is sending the whole file

		if rsp.ContentLength < 0 {
			rsp.Body.Close()
			return nil, 0, fmt.Errorf("Unknown content length for %s", uri)
		}

		if opts.MaxDownloadBytes > 0 && rsp.ContentLength > opts.MaxDownloadBytes {
			rsp.Body.Close()
			return nil, 0, fmt.Errorf("Size of %s (%d bytes) exceeds limit of %d bytes and server does not support range requests", uri, rsp.ContentLength, opts.MaxDownloadBytes)
		}

		r := &cachedReaderAt{
			src:  rsp.Body,
			size: rsp.ContentLength,
		}

		return r, rsp.ContentLength, nil

	default:
		rsp.Body.Close()
		return nil, 0, fmt.Errorf("Unexpected status code for %s: %s", uri, rsp.Status)
	}
}

// parseContentRange parses a header like "bytes 0-99/1234" returning the first byte and total size.
func parseContentRange(header string) (int64, int64, error) {

	invalid := fmt.Errorf("Invalid Content-Range header '%s'", header)

	str_range, ok := strings.CutPrefix(header, "bytes ")

	if !ok {
		return 0, 0, invalid
	}

	str_range, str_size, ok := strings.Cut(str_range, "/")

	if !ok {
		return 0, 0, invalid
	}

	str_start, _, ok := strings.Cut(str_range, "-")

	if !ok {
		return 0, 0, invalid
	}

	start, err := strconv.ParseInt(str_start, 10, 64)

	if err != nil {
		return 0, 0, invalid
	}

	size, err := strconv.ParseInt(str_size, 10, 64)

	if err != nil {
		return 0, 0, invalid
	}

	return start, size, nil
}

// Size returns the length of the remote file.
func (r *httpRangeReader) Size() int64 {
	return r.size
}

// ReadAt implements [io.ReaderAt].
func (r *httpRangeReader) ReadAt(p []byte, off int64) (int, error) {

	if off < 0 {
		return 0, errors.New("httpRangeReader.ReadAt: negative offset")
	}

	r.mu.Lock()
	closed := r.closed
	r.mu.Unlock()

	if closed {
		return 0, io.ErrClosedPipe
	}

	if off >= r.size {
		return 0, io.EOF
	}

	want := int(min(int64(len(p)), r.size-off))

	if int64(want) >= rangeBlockSize {

		err := r.fetch(p[:want], off)

		if err != nil {
			return 0, err
		}

	} else {

		for n := 0; n < want; {

			pos := off + int64(n)
			block, err := r.block(pos / rangeBlockSize)

			if err != nil {
				return n, err
			}

			n += copy(p[n:want], block[pos%rangeBlockSize:])
		}
	}

	if want < len(p) {
		return want, io.EOF
	}

	return want, nil
}

// block returns the block numbered 'num', fetching it if it isn't cached.
func (r *httpRangeReader) block(num int64) ([]byte, error) {

	r.mu.Lock()
	block, ok := r.blocks[num]

	if ok {
		idx := slices.Index(r.recent, num)
		r.recent = append(slices.Delete(r.recent, idx, idx+1), num)
	}

	r.mu.Unlock()

	if ok {
		return block, nil
	}

	start := num * rangeBlockSize
	block = make([]byte, min(rangeBlockSize, r.size-start))

	err := r.fetch(block, start)

	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	_, exists := r.blocks[num]

	if !exists && !r.closed {

		if len(r.recent) >= rangeCacheBlocks {
			delete(r.blocks, r.recent[0])
			r.recent = r.recent[1:]
		}

		r.blocks[num] = block
		r.recent = append(r.recent, num)
	}

	return block, nil
}

// fetch fills 'p' with the bytes starting at 'off'.
func (r *httpRangeReader) fetch(p []byte, off int64) error {

	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.uri, nil)

	if err != nil {
		return err
	}

	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, off+int64(len(p))-1))

	if r.etag != "" {
		req.Header.Set("If-Range", r.etag)
	}

	rsp, err := r.client.Do(req)

	if err != nil {
		return err
	}

	defer rsp.Body.Close()

	// A 200 response to a request with If-Range means the file has changed
	if rsp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("Unexpected status code for range request of %s: %s", r.uri, rsp.Status)
	}

	start, size, err := parseContentRange(rsp.Header.Get("Content-Range"))

	if err != nil {
		return fmt.Errorf("Failed to read range of %s, %w", r.uri, err)
	}

	if start != off || size != r.size {
		return fmt.Errorf("Unexpected range returned for %s, file may have changed", r.uri)
	}

	_, err = io.ReadFull(rsp.Body, p)

	if err != nil {
		return fmt.Errorf("Failed to read range of %s, %w", r.uri, err)
	}

	return nil
}

// Close releases cached blocks and any idle connections.
func (r *httpRangeReader) Close() error {

	r.mu.Lock()
	defer r.mu.Unlock()

	r.closed = true
	r.blocks = nil
	r.recent = nil

	if r.ownsClient {
		r.client.CloseIdleConnections()
	}

	return nil
}
