package vfs

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestHTTPFileReadAtAndSeek(t *testing.T) {

	payload := []byte("0123456789abcdef")

	range_server := httptest.NewServer(http.HandlerFunc(func(rsp http.ResponseWriter, req *http.Request) {

		if req.Method == http.MethodHead {
			rsp.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			rsp.Header().Set("Accept-Ranges", "bytes")
			rsp.WriteHeader(http.StatusOK)
			return
		}

		range_hdr := req.Header.Get("Range")
		trimmed := strings.TrimPrefix(range_hdr, "bytes=")
		parts := strings.Split(trimmed, "-")

		if len(parts) != 2 {
			rsp.WriteHeader(http.StatusBadRequest)
			return
		}

		start, err := strconv.Atoi(parts[0])

		if err != nil {
			rsp.WriteHeader(http.StatusBadRequest)
			return
		}

		end, err := strconv.Atoi(parts[1])

		if err != nil {
			rsp.WriteHeader(http.StatusBadRequest)
			return
		}

		if start >= len(payload) {
			rsp.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}

		if end >= len(payload) {
			end = len(payload) - 1
		}

		rsp.WriteHeader(http.StatusPartialContent)
		_, _ = rsp.Write(payload[start : end+1])
	}))

	defer range_server.Close()

	remote_fs := &RemoteHTTPFS{
		BaseURL: range_server.URL,
		Client:  range_server.Client(),
	}

	f, err := remote_fs.Open("test.db")

	if err != nil {
		t.Fatalf("Failed to open remote file, %v", err)
	}

	defer f.Close()

	http_file := f.(*HTTPFile)

	buf := make([]byte, 4)
	n, err := http_file.ReadAt(buf, 4)

	if err != nil {
		t.Fatalf("ReadAt failed, %v", err)
	}

	if n != 4 {
		t.Fatalf("Expected 4 bytes, got %d", n)
	}

	if !bytes.Equal(buf, []byte("4567")) {
		t.Fatalf("Expected '4567', got '%s'", string(buf))
	}

	pos, err := http_file.Seek(10, io.SeekStart)

	if err != nil {
		t.Fatalf("Seek failed, %v", err)
	}

	if pos != 10 {
		t.Fatalf("Expected position 10, got %d", pos)
	}

	seq_buf := make([]byte, 3)
	n, err = http_file.Read(seq_buf)

	if err != nil {
		t.Fatalf("Read failed, %v", err)
	}

	if n != 3 {
		t.Fatalf("Expected 3 bytes, got %d", n)
	}

	if !bytes.Equal(seq_buf, []byte("abc")) {
		t.Fatalf("Expected 'abc', got '%s'", string(seq_buf))
	}

	eof_buf := make([]byte, 4)
	_, err = http_file.ReadAt(eof_buf, int64(len(payload)))

	if err != io.EOF {
		t.Fatalf("Expected io.EOF, got %v", err)
	}

	wg := new(sync.WaitGroup)

	for i := 0; i < 8; i++ {
		wg.Add(1)

		go func() {

			defer wg.Done()

			_, _ = http_file.Seek(0, io.SeekStart)
			local_buf := make([]byte, 4)
			_, _ = http_file.Read(local_buf)
		}()
	}

	wg.Wait()
}

func TestHTTPFileFullResponseFallback(t *testing.T) {

	payload := []byte("0123456789abcdef")

	server := httptest.NewServer(http.HandlerFunc(func(rsp http.ResponseWriter, req *http.Request) {

		rsp.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		rsp.WriteHeader(http.StatusOK)

		if req.Method == http.MethodGet {
			_, _ = rsp.Write(payload)
		}
	}))

	defer server.Close()

	http_file := &HTTPFile{
		URL:      server.URL + "/test.db",
		Client:   server.Client(),
		fileSize: int64(len(payload)),
		fileName: "test.db",
	}

	buf := make([]byte, 4)
	n, err := http_file.ReadAt(buf, 6)

	if err != nil {
		t.Fatalf("ReadAt failed, %v", err)
	}

	if n != 4 {
		t.Fatalf("Expected 4 bytes, got %d", n)
	}

	if !bytes.Equal(buf, []byte("6789")) {
		t.Fatalf("Expected '6789', got '%s'", string(buf))
	}
}
