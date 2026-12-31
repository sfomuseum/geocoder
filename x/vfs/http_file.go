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

	if off >= f.fileSize {
		return 0, io.EOF
	}

	req, err := http.NewRequest("GET", f.URL, nil)

	if err != nil {
		return 0, err
	}

	endOffset := off + int64(len(p)) - 1

	if endOffset >= f.fileSize {
		endOffset = f.fileSize - 1
	}

	rangeHeader := fmt.Sprintf("bytes=%d-%d", off, endOffset)
	req.Header.Set("Range", rangeHeader)
	req.Header.Set("Accept-Encoding", "identity")

	rsp, err := f.Client.Do(req)

	if err != nil {
		return 0, err
	}

	defer rsp.Body.Close()

	if rsp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return 0, io.EOF
	}

	if rsp.StatusCode != http.StatusPartialContent && rsp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("remote server error status: %d", rsp.StatusCode)
	}

	if rsp.StatusCode == http.StatusOK && off > 0 {
		if _, err := io.CopyN(io.Discard, rsp.Body, off); err != nil {
			return 0, err
		}
	}

	bytesToRead := int(endOffset - off + 1)
	n, err := io.ReadFull(rsp.Body, p[:bytesToRead])

	if err == io.ErrUnexpectedEOF && endOffset == f.fileSize-1 {
		return n, nil
	}
	return n, err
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
