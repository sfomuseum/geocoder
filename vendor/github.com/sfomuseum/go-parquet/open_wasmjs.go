//go:build wasmjs

package parquet

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"syscall/js"
)

// OpenOptions configures [OpenURIWithOptions]. There are no options for WASM targets.
type OpenOptions struct{}

// OpenURIWithOptions is equivalent to [OpenURI] for WASM targets, except that it fails if 'ctx'
// is already done.
func OpenURIWithOptions(ctx context.Context, uri string, opts *OpenOptions) (ReadCloserAt, int64, error) {

	err := ctx.Err()

	if err != nil {
		return nil, 0, err
	}

	return OpenURI(uri)
}

// OpenURI checks file metadata via HEAD to get size, then prepares our Range Reader.
func OpenURI(uri string) (ReadCloserAt, int64, error) {

	if strings.HasPrefix(uri, "file://") || !strings.Contains(uri, "://") {
		return nil, 0, fmt.Errorf("Local file access disabled in WASM targets")
	}

	global := js.Global()
	fetch := global.Get("fetch")

	options := global.Get("Object").New()
	options.Set("method", "HEAD")

	promise := fetch.Invoke(uri, options)
	ch := make(chan js.Value, 1)

	success := js.FuncOf(func(this js.Value, args []js.Value) any {
		ch <- args[0]
		return nil
	})

	defer success.Release()

	failure_ch := make(chan error, 1)

	failure := js.FuncOf(func(this js.Value, args []js.Value) any {
		failure_ch <- fmt.Errorf("Network error, %s", args[0].Call("toString").String())
		return nil
	})

	defer failure.Release()

	promise.Call("then", success, failure)

	var resp js.Value

	select {
	case resp = <-ch:
	case err := <-failure_ch:
		return nil, 0, err
	}

	if !resp.Get("ok").Bool() {
		return nil, 0, fmt.Errorf("Unexpected status code for %s: %d", uri, resp.Get("status").Int())
	}

	var content_len int64

	headers := resp.Get("headers")

	if headers.Type() != js.TypeUndefined && headers.Type() != js.TypeNull {

		v := headers.Call("get", "content-length")

		if v.Type() == js.TypeString {

			parsed, err := strconv.ParseInt(v.String(), 10, 64)

			if err == nil {
				content_len = parsed
			}
		}
	}

	if content_len == 0 {
		return nil, 0, fmt.Errorf("Failed to fetch valid content-length header from server")
	}

	reader := &HTTPRangeReader{
		uri:  uri,
		size: content_len,
	}

	return reader, content_len, nil
}
