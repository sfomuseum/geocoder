//go:build !wasmjs

package parquet

import (
	"errors"
	"io"
	"math"
	"sync"
)

// Create a wrapper interface that bundles all required behaviors
type ReadCloserAt interface {
	io.ReaderAt
	io.Closer
}

// Ensure cachedReaderAt implements our interface
var _ ReadCloserAt = (*cachedReaderAt)(nil)

type cachedReaderAt struct {
	src    io.ReadCloser
	size   int64 // -1 if unknown
	buf    []byte
	closed bool
	err    error
	mu     sync.Mutex
}

func NewCachedReaderAt(src io.ReadCloser) ReadCloserAt {
	return &cachedReaderAt{
		src:  src,
		size: -1,
	}
}

// Size returns the length of the source, which parquet-go needs to determine. If it was not
// known when the reader was created then the source is read to the end.
func (c *cachedReaderAt) Size() int64 {

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.size >= 0 {
		return c.size
	}

	c.fill(math.MaxInt64)
	return int64(len(c.buf))
}

// fill pulls data into the cache until it is 'end' bytes long or hits EOF/error. c.mu must be held.
func (c *cachedReaderAt) fill(end int64) {

	var tmp []byte

	for end > int64(len(c.buf)) && !c.closed {
		if tmp == nil {
			tmp = make([]byte, 4096)
		}

		n, err := c.src.Read(tmp)
		if n > 0 {
			c.buf = append(c.buf, tmp[:n]...)
		}
		if err != nil {
			c.closed = true
			if err != io.EOF {
				c.err = err
			}
			break
		}
	}
}

func (c *cachedReaderAt) ReadAt(p []byte, off int64) (int, error) {

	if off < 0 {
		return 0, errors.New("cachedReaderAt.ReadAt: negative offset")
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	reqEnd := off + int64(len(p))

	c.fill(reqEnd)

	bufLen := int64(len(c.buf))

	// Case 1: Offset is completely out of bounds
	if off >= bufLen {
		if c.err != nil {
			return 0, c.err
		}
		return 0, io.EOF
	}

	// Case 2: Partial data match
	if reqEnd > bufLen {
		n := copy(p, c.buf[off:])
		if c.err != nil {
			return n, c.err
		}
		return n, io.EOF
	}

	// Case 3: Complete match satisfied safely
	n := copy(p, c.buf[off:reqEnd])
	return n, nil
}

func (c *cachedReaderAt) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed && c.err == io.ErrClosedPipe {
		return nil
	}

	c.closed = true
	c.err = io.ErrClosedPipe
	return c.src.Close()
}
