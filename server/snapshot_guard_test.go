package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

func pageRequest(s http.Handler, token, path, body string) *httptest.ResponseRecorder {
	method := "POST"
	if path == "snapshot" {
		method = "GET"
	}
	r := httptest.NewRequest(method, "/api/fs/"+path, strings.NewReader(body))
	r.Header.Set("X-FlClash-Snapshot", token)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func openPage(s http.Handler) string {
	return pageRequest(s, "", "snapshot", "").Header().Get("X-FlClash-Snapshot")
}

const saveDB = "write?path=/data/database.sqlite"

func TestStalePageCannotReplaceSubscription(t *testing.T) {
	dir := t.TempDir()
	s := newTestWebHandler(dir, "local")
	a, b := openPage(s), openPage(s)
	for _, body := range []string{"import", "new subscription"} {
		if w := pageRequest(s, b, saveDB, body); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	for _, path := range []string{saveDB, "write?path=/data/shared_preferences.json", "write?path=/data/profiles/1.yaml", "delete?path=/data/database.sqlite", "rename", "copy"} {
		w := pageRequest(s, a, path, `{"from":"/data/database.sqlite","to":"/data/config.yaml"}`)
		if w.Code != 409 {
			t.Errorf("stale %s: %d", path, w.Code)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "database.sqlite")); err != nil || string(data) != "new subscription" {
		t.Errorf("new database lost: %s", data)
	}
	if w := pageRequest(s, "", saveDB, "legacy"); w.Code != 428 {
		t.Errorf("legacy write: %d", w.Code)
	}
	s = newTestWebHandler(dir, "local")
	if w := pageRequest(s, b, saveDB, "previous process"); w.Code != 409 {
		t.Errorf("restart: %d", w.Code)
	}
	if w := pageRequest(s, openPage(s), saveDB, "refreshed"); w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestConcurrentPageWrites(t *testing.T) {
	s := newTestWebHandler(t.TempDir(), "local")
	pages := []string{openPage(s), openPage(s)}
	results := make(chan int, 2)
	for _, p := range pages {
		go func() { results <- pageRequest(s, p, saveDB, p).Code }()
	}
	codes := []int{<-results, <-results}
	sort.Ints(codes)
	if !slices.Equal(codes, []int{200, 409}) {
		t.Fatal(codes)
	}
}

func TestRepeatWriterInvalidatesIntermediateSnapshot(t *testing.T) {
	s := newTestWebHandler(t.TempDir(), "local").(*WebServer)
	first := openPage(s)
	if pageRequest(s, first, saveDB, "a").Code != 200 {
		t.Fatal("first write")
	}
	between := openPage(s)
	if pageRequest(s, first, saveDB, "b").Code != 200 {
		t.Fatal("repeat write")
	}
	if pageRequest(s, between, saveDB, "a").Code != 409 {
		t.Fatal("intermediate snapshot was stale")
	}
	sink := newMockSink()
	for _, method := range []string{"config.apply", "config.patch", "engine.start", "engine.stop"} {
		if err := s.forwardPageFrame(between, &bridgeClient{sink: sink}, []byte(`{"id":42,"method":"`+method+`"}`)); err != nil {
			t.Fatal(err)
		}
		if result := <-sink.ch; !strings.Contains(result, `"code":-32049`) || !strings.Contains(result, `"id":42`) {
			t.Fatal(result)
		}
	}
}

func TestUnchangedWriteDoesNotInvalidateOtherPages(t *testing.T) {
	s := newTestWebHandler(t.TempDir(), "local")
	a := openPage(s)
	pageRequest(s, a, saveDB, "a")
	b := openPage(s)
	if pageRequest(s, a, saveDB, "a").Code != 200 || pageRequest(s, b, saveDB, "b").Code != 200 {
		t.Fatal("no-op write invalidated other tab")
	}
}

func TestNewEditorTakesOverBeforeBackgroundFlush(t *testing.T) {
	s := newTestWebHandler(t.TempDir(), "local")
	editor := func() string {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/fs/snapshot", nil)
		r.Header.Set("X-FlClash-Editor", "1")
		s.ServeHTTP(w, r)
		return w.Header().Get(snapshotHeader)
	}
	old := editor()
	if pageRequest(s, old, saveDB, "old").Code != 200 {
		t.Fatal("initial editor")
	}
	fresh := editor()
	if pageRequest(s, old, saveDB, "late flush").Code != 409 {
		t.Fatal("superseded editor won race")
	}
	openPage(s)
	if pageRequest(s, fresh, saveDB, "ok").Code != 200 {
		t.Fatal("read-only probe invalidated active editor")
	}
}

func TestLateSubscriptionDownloadCannotReplaceNewProfile(t *testing.T) {
	dir := t.TempDir()
	s := newTestWebHandler(dir, "local")
	old := openPage(s)
	fresh := openPage(s)
	const path = "/data/profiles/1.yaml"
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if pageRequest(s, fresh, "write?path="+path, "new").Code != 200 {
			t.Error("new profile save failed")
		}
		_, _ = w.Write([]byte("old"))
	}))
	defer remote.Close()
	req := httptest.NewRequest("POST", "/api/http-proxy", strings.NewReader(`{"url":"`+remote.URL+`","savePath":"`+path+`"}`))
	req.Header.Set(snapshotHeader, old)
	res := httptest.NewRecorder()
	s.ServeHTTP(res, req)
	if res.Code != 409 {
		t.Fatalf("late download: %d %s", res.Code, res.Body.String())
	}
	if b, err := os.ReadFile(filepath.Join(dir, "profiles", "1.yaml")); err != nil || string(b) != "new" {
		t.Fatal("new profile lost")
	}
}
