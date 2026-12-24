package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestStaticHandlerWithoutBuild(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := staticHandler(filepath.Join(dir, "dist"))
	for _, path := range []string{"/", "/package.json", "/../package.json"} {
		if rec := get(h, path); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "make web-build") {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Body)
		}
	}
}

func TestStaticHandlerServesBuild(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("client"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rec := get(staticHandler(dir), "/"); rec.Code != http.StatusOK || rec.Body.String() != "client" {
		t.Errorf("%d %q", rec.Code, rec.Body)
	}
}
