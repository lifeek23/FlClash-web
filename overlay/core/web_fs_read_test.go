package core

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestWebFsReadByteRanges(t *testing.T) {
	previousDataDir := webDataDir
	webDataDir = t.TempDir()
	t.Cleanup(func() { webDataDir = previousDataDir })
	data := bytes.Repeat([]byte{0, 1, 127, 128, 255}, 300)
	filePath := filepath.Join(webDataDir, "rules.bin")
	if err := os.WriteFile(filePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	mtime := time.Unix(1700000000, 123000000)
	if err := os.Chtimes(filePath, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDataDir, "empty"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(webDataDir, "directory"), 0o700); err != nil {
		t.Fatal(err)
	}
	handler := newWebServerHandler(nil, "local")
	tests := []struct {
		name, method, path, byteRange string
		status                        int
		body                          []byte
		contentRange                  string
	}{
		{name: "full binary read", method: http.MethodGet, path: "/data/rules.bin", status: 200, body: data},
		{name: "header probe", method: http.MethodGet, path: "/data/rules.bin", byteRange: "bytes=0-511", status: 206, body: data[:512], contentRange: "bytes 0-511/1500"},
		{name: "middle", method: http.MethodGet, path: "/data/rules.bin", byteRange: "bytes=501-532", status: 206, body: data[501:533], contentRange: "bytes 501-532/1500"},
		{name: "open end", method: http.MethodGet, path: "/data/rules.bin", byteRange: "bytes=1490-", status: 206, body: data[1490:], contentRange: "bytes 1490-1499/1500"},
		{name: "clamped end", method: http.MethodGet, path: "/data/rules.bin", byteRange: "bytes=1490-9000", status: 206, body: data[1490:], contentRange: "bytes 1490-1499/1500"},
		{name: "suffix", method: http.MethodGet, path: "/data/rules.bin", byteRange: "bytes=-7", status: 206, body: data[len(data)-7:], contentRange: "bytes 1493-1499/1500"},
		{name: "EOF", method: http.MethodGet, path: "/data/rules.bin", byteRange: "bytes=1500-", status: 416, contentRange: "bytes */1500"},
		{name: "zero suffix", method: http.MethodGet, path: "/data/rules.bin", byteRange: "bytes=-0", status: 416, contentRange: "bytes */1500"},
		{name: "invalid range", method: http.MethodGet, path: "/data/rules.bin", byteRange: "bytes=oops", status: 416},
		{name: "empty", method: http.MethodGet, path: "/data/empty", byteRange: "bytes=0-511", status: 200, body: []byte{}},
		{name: "HEAD", method: http.MethodHead, path: "/data/rules.bin", byteRange: "bytes=0-511", status: 206, body: []byte{}, contentRange: "bytes 0-511/1500"},
		{name: "missing", method: http.MethodGet, path: "/data/missing", status: 404},
		{name: "directory", method: http.MethodGet, path: "/data/directory", status: 404},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, "/api/fs/read?path="+url.QueryEscape(tc.path), nil)
			if tc.byteRange != "" {
				request.Header.Set("Range", tc.byteRange)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("HTTP %d, want %d: %s", response.Code, tc.status, response.Body.String())
			}
			if got := response.Header().Get("Content-Range"); got != tc.contentRange {
				t.Errorf("Content-Range = %q, want %q", got, tc.contentRange)
			}
			if tc.status < 400 && !bytes.Equal(response.Body.Bytes(), tc.body) {
				t.Errorf("unexpected binary response (%d bytes), want %d bytes", response.Body.Len(), len(tc.body))
			}
			if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Last-Modified") != "" || response.Header().Get("ETag") != "" {
				t.Errorf("private read cache headers: %v", response.Header())
			}
			if tc.status < 400 && response.Header().Get("Content-Type") != "application/octet-stream" {
				t.Errorf("unexpected Content-Type: %q", response.Header().Get("Content-Type"))
			}
			if tc.path == "/data/rules.bin" && tc.status < 400 && response.Header().Get("X-File-Mtime") != strconv.FormatInt(mtime.UnixMilli(), 10) {
				t.Errorf("missing VFS mtime: %v", response.Header())
			}
		})
	}
}

type countedReadSeeker struct {
	*bytes.Reader
	bytesRead int
}

func (r *countedReadSeeker) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.bytesRead += n
	return n, err
}

func TestWebFsReadProbeDoesNotReadTheWholeFile(t *testing.T) {
	data := bytes.Repeat([]byte("large-rule-set"), 1<<20)
	reader := &countedReadSeeker{Reader: bytes.NewReader(data)}
	request := httptest.NewRequest(http.MethodGet, "/api/fs/read", nil)
	request.Header.Set("Range", "bytes=0-511")
	// Even stale browser validators must not cause full-file fallback or 304.
	for _, header := range []string{"If-Match", "If-None-Match", "If-Range"} {
		request.Header.Set(header, `"stale"`)
	}
	request.Header.Set("If-Modified-Since", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
	request.Header.Set("If-Unmodified-Since", time.Unix(1, 0).UTC().Format(http.TimeFormat))
	response := httptest.NewRecorder()
	serveFsReadContent(response, request, "rules.bin", time.Now(), reader)
	if response.Code != http.StatusPartialContent || !bytes.Equal(response.Body.Bytes(), data[:512]) {
		t.Fatalf("probe returned HTTP %d (%d bytes)", response.Code, response.Body.Len())
	}
	if reader.bytesRead != 512 {
		t.Fatalf("header probe read %d bytes from %d-byte file, want exactly 512", reader.bytesRead, len(data))
	}
	if request.Header.Get("If-Range") == "" {
		t.Fatal("handler mutated the caller's request")
	}
}

func TestWebFsReadDoesNotEscapeVirtualDataRoot(t *testing.T) {
	previousDataDir := webDataDir
	base := t.TempDir()
	webDataDir = filepath.Join(base, "data")
	if err := os.Mkdir(webDataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { webDataDir = previousDataDir })
	outside := filepath.Join(base, "private")
	if err := os.WriteFile(outside, []byte("outside-root"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := newWebServerHandler(nil, "local")
	for _, path := range []string{"/data/../private", "/data/../../private", outside} {
		request := httptest.NewRequest(http.MethodGet, "/api/fs/read?path="+url.QueryEscape(path), nil)
		request.Header.Set("Range", "bytes=0-511")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code < 400 || strings.Contains(response.Body.String(), "outside-root") {
			t.Errorf("read escaped virtual data root for %q: HTTP %d", path, response.Code)
		}
	}
}

var _ io.ReadSeeker = (*countedReadSeeker)(nil)
