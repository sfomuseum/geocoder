package vfs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"sync"
	"time"
)

const (
	defaultBlockSize   int64 = 64 * 1024
	defaultMaxBlocks   int   = 128
	maxFullBodyDiscard int64 = 16 * 1024 * 1024
)

type cachedBlock struct {
	data []byte
	used int64
}

// HTTPFile implements fs.File, io.ReaderAt, and io.Seeker to satisfy modernc.org/sqlite
type HTTPFile struct {
	// URL is the remote HTTP URL of the backing file.
	URL string
	// Client is the HTTP client used for range requests.
	Client   *http.Client
	fileSize int64
	fileName string
	mu       sync.Mutex
	offset   int64 // Tracking stateful pointer position
	blocks   map[int64]*cachedBlock
	tick     int64
}

// Seek handles cursor movement requests issued by modernc's VFS logic
func (f *HTTPFile) Seek(offset int64, whence int) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var next int64
	switch whence {
	case io.SeekStart:
		next = offset
	case io.SeekCurrent:
		next = f.offset + offset
	case io.SeekEnd:
		next = f.fileSize + offset
	default:
		return 0, errors.New("invalid whence value")
	}

	if next < 0 {
		return 0, errors.New("negative position error")
	}
	f.offset = next
	return f.offset, nil
}

// Read handles internal sequential block streaming
func (f *HTTPFile) Read(p []byte) (int, error) {
	f.mu.Lock()
	off := f.offset
	f.mu.Unlock()

	if off >= f.fileSize {
		return 0, io.EOF
	}

	n, err := f.ReadAt(p, off)

	f.mu.Lock()
	f.offset = off + int64(n)
	f.mu.Unlock()
	return n, err
}

// ReadAt performs pure independent random-access queries safely
func (f *HTTPFile) ReadAt(p []byte, off int64) (int, error) {

	if len(p) == 0 {
		return 0, nil
	}

	if off < 0 {
		return 0, errors.New("negative offset error")
	}

	if off >= f.fileSize {
		return 0, io.EOF
	}

	total := int64(len(p))

	if off+total > f.fileSize {
		total = f.fileSize - off
	}

	copied := int64(0)

	for copied < total {
		cur := off + copied
		block_idx := cur / defaultBlockSize
		block_off := cur % defaultBlockSize

		block_data, err := f.readBlock(block_idx)

		if err != nil {
			if copied > 0 {
				return int(copied), err
			}

			return 0, err
		}

		if block_off >= int64(len(block_data)) {
			break
		}

		n := copy(p[copied:total], block_data[block_off:])
		copied += int64(n)
	}

	if copied < int64(len(p)) {
		return int(copied), io.EOF
	}

	return int(copied), nil
}

func (f *HTTPFile) readBlock(block_idx int64) ([]byte, error) {

	f.mu.Lock()

	if f.blocks == nil {
		f.blocks = make(map[int64]*cachedBlock)
	}

	entry, ok := f.blocks[block_idx]

	if ok {
		f.tick += 1
		entry.used = f.tick
		data := entry.data
		f.mu.Unlock()
		return data, nil
	}

	f.mu.Unlock()

	start := block_idx * defaultBlockSize
	end := start + defaultBlockSize - 1

	if end >= f.fileSize {
		end = f.fileSize - 1
	}

	req, err := http.NewRequest("GET", f.URL, nil)

	if err != nil {
		return nil, err
	}

	range_hdr := fmt.Sprintf("bytes=%d-%d", start, end)
	req.Header.Set("Range", range_hdr)
	req.Header.Set("Accept-Encoding", "identity")

	rsp, err := f.Client.Do(req)

	if err != nil {
		return nil, err
	}

	defer rsp.Body.Close()

	if rsp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return nil, io.EOF
	}

	if rsp.StatusCode != http.StatusPartialContent && rsp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("remote server error status: %d", rsp.StatusCode)
	}

	if rsp.StatusCode == http.StatusOK && start > 0 {
		if start > maxFullBodyDiscard {
			return nil, fmt.Errorf("remote server ignored Range request and offset %d exceeds %d-byte fallback cap", start, maxFullBodyDiscard)
		}

		if _, err := io.CopyN(io.Discard, rsp.Body, start); err != nil {
			return nil, err
		}
	}

	want := int(end - start + 1)
	data := make([]byte, want)
	n, err := io.ReadFull(rsp.Body, data)

	if err == io.ErrUnexpectedEOF && end == f.fileSize-1 {
		data = data[:n]
	} else if err != nil {
		return nil, err
	} else {
		data = data[:n]
	}

	f.mu.Lock()
	f.tick += 1

	if len(f.blocks) >= defaultMaxBlocks {
		var oldest_idx int64
		var oldest_used int64
		first := true

		for idx, b := range f.blocks {
			if first || b.used < oldest_used {
				oldest_idx = idx
				oldest_used = b.used
				first = false
			}
		}

		delete(f.blocks, oldest_idx)
	}

	f.blocks[block_idx] = &cachedBlock{
		data: data,
		used: f.tick,
	}
	f.mu.Unlock()

	return data, nil
}

// Stat returns the HTTPFile itself as an fs.FileInfo.
func (f *HTTPFile) Stat() (fs.FileInfo, error) {
	return f, nil
}

// Close is a no-op because each read uses a self-contained HTTP request.
func (f *HTTPFile) Close() error {
	return nil
}

// Name returns the base name of the remote file.
func (f *HTTPFile) Name() string {
	return f.fileName
}

// Size returns the Content-Length of the remote file in bytes.
func (f *HTTPFile) Size() int64 {
	return f.fileSize
}

// Mode returns read-only file permissions (0444).
func (f *HTTPFile) Mode() fs.FileMode {
	// Enforce Read-Only permissions flag
	return 0444
}

// ModTime returns the current time.
func (f *HTTPFile) ModTime() time.Time {
	return time.Now()
}

// IsDir always returns false for HTTPFile.
func (f *HTTPFile) IsDir() bool {
	return false
}

// Sys always returns nil for HTTPFile.
func (f *HTTPFile) Sys() any {
	return nil
}
