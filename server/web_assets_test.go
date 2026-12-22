package server

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestWebAssetRepresentations(t *testing.T) {
	const filename = "canvaskit/canvaskit.wasm"
	files := fstest.MapFS{
		filename:         {Data: []byte("identity bytes")},
		filename + ".gz": {Data: []byte("gzip bytes")},
		filename + ".br": {Data: []byte("brotli bytes")},
	}
	handler := newWebAssetHandler(files)
	for _, tt := range []struct {
		accept, encoding, body string
		status                 int
	}{
		{"", "", "identity bytes", http.StatusOK},
		{"gzip, br", "br", "brotli bytes", http.StatusOK},
		{"br;q=0, gzip", "gzip", "gzip bytes", http.StatusOK},
		{"br;q=0.4, gzip;q=0.8, identity;q=0", "gzip", "gzip bytes", http.StatusOK},
		{"gzip;q=0, br;q=0, *;q=1", "", "identity bytes", http.StatusOK},
		{"foo-br, gzip;q=0", "", "identity bytes", http.StatusOK},
		{"br;q=NaN, gzip;q=-1", "", "identity bytes", http.StatusOK},
		{"br;q=0, gzip;q=0, identity;q=0", "", "no acceptable asset encoding\n", http.StatusNotAcceptable},
	} {
		t.Run(tt.accept, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/"+filename, nil)
			req.Header.Set("Accept-Encoding", tt.accept)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != tt.status || res.Body.String() != tt.body {
				t.Fatalf("got HTTP %d, body %q, want HTTP %d, body %q", res.Code, res.Body.String(), tt.status, tt.body)
			}
			if got := res.Header().Get("Content-Encoding"); got != tt.encoding {
				t.Errorf("Content-Encoding = %q, want %q", got, tt.encoding)
			}
			if got := res.Header().Get("Vary"); got != "Accept-Encoding" {
				t.Errorf("Vary = %q, want Accept-Encoding", got)
			}
			if tt.status != http.StatusOK {
				return
			}
			if got := res.Header().Get("Content-Type"); got != "application/wasm" {
				t.Errorf("Content-Type = %q, want application/wasm", got)
			}
			if got := res.Header().Get("ETag"); got != fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(tt.body))) {
				t.Errorf("ETag %q doesn't match the bytes of the selected representation", got)
			}
		})
	}
}

func TestWebAssetConditionalRequests(t *testing.T) {
	files := fstest.MapFS{
		"main.dart.js":    {Data: []byte("identity bytes")},
		"main.dart.js.br": {Data: []byte("brotli bytes")},
	}
	handler := newWebAssetHandler(files)
	doRequest := func(method, encoding, validator string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/main.dart.js", nil)
		req.Header.Set("Accept-Encoding", encoding)
		req.Header.Set("If-None-Match", validator)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	get := doRequest(http.MethodGet, "br", "")
	validator := get.Header().Get("ETag")
	if get.Code != http.StatusOK || validator == "" {
		t.Fatalf("initial request: HTTP %d with ETag %q", get.Code, validator)
	}
	head := doRequest(http.MethodHead, "br", "")
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("ETag") != validator || head.Header().Get("Content-Length") != "12" {
		t.Fatalf("HEAD status %d, headers %v, body %q", head.Code, head.Header(), head.Body.String())
	}
	notModified := doRequest(http.MethodGet, "br", validator)
	if notModified.Code != http.StatusNotModified || notModified.Body.Len() != 0 ||
		notModified.Header().Get("Vary") != "Accept-Encoding" || notModified.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("conditional GET status %d, headers %v, body %q", notModified.Code, notModified.Header(), notModified.Body.String())
	}
	otherEncoding := doRequest(http.MethodGet, "identity", validator)
	if otherEncoding.Code != http.StatusOK || otherEncoding.Header().Get("ETag") == validator {
		t.Fatalf("different encoding reused the previous validator: HTTP %d, ETag %q", otherEncoding.Code, otherEncoding.Header().Get("ETag"))
	}
}

func TestWebAssetCacheAndNavigation(t *testing.T) {
	const immutable = "public, max-age=31536000, immutable"
	body := []byte("asset content")
	digest := fmt.Sprintf("%x", sha256.Sum256(body))
	name := "main.dart." + digest[:8] + ".js"
	files := fstest.MapFS{
		"index.html":                {Data: []byte("<!doctype html>")},
		"flutter_bootstrap.js":      {Data: body},
		"flutter_service_worker.js": {Data: body},
		"sqlite3.wasm":              {Data: body},
		name:                        {Data: body},
		webAssetManifestName: {Data: fmt.Appendf(nil,
			`{"version":1,"assets":{"%s":{"sha256":"%s","immutable":true},"sqlite3.wasm":{"sha256":"%s"},"flutter_bootstrap.js":{"sha256":"%s"}}}`,
			name, digest, digest, digest)},
	}
	handler := newWebAssetHandler(files)
	for _, tt := range []struct {
		url, accept, cache string
		status             int
	}{
		{"/", "", "no-cache", http.StatusOK},
		{"/profile/edit", "text/html", "no-cache", http.StatusOK},
		{"/profile/edit", "*/*", "no-store", http.StatusNotFound},
		{"/assets/no-file", "text/html", "no-store", http.StatusNotFound},
		{"/missing.js", "text/html", "no-store", http.StatusNotFound},
		{"/" + name, "", immutable, http.StatusOK},
		{"/" + name + ".gz", "", "no-store", http.StatusNotFound},
		{"/sqlite3.wasm", "", "no-cache", http.StatusOK},
		{"/sqlite3.wasm?v=" + digest, "", immutable, http.StatusOK},
		{"/sqlite3.wasm?v=stale", "", "no-store", http.StatusNotFound},
		{"/flutter_service_worker.js?v=40045663", "", "no-cache", http.StatusOK},
		{"/flutter_bootstrap.js?v=" + digest, "", "no-cache", http.StatusOK},
		{"/" + webAssetManifestName, "", "no-cache", http.StatusOK},
	} {
		t.Run(tt.url+tt.accept, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			req.Header.Set("Accept", tt.accept)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if got := res.Header().Get("Cache-Control"); res.Code != tt.status || got != tt.cache {
				t.Fatalf("status %d with Cache-Control %q, want %d with %q", res.Code, got, tt.status, tt.cache)
			}
		})
	}
}
