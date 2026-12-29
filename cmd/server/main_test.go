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
	h := staticHandler(filepath.Join(dir, "dist"), "")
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
	if rec := get(staticHandler(dir, ""), "/"); rec.Code != http.StatusOK || rec.Body.String() != "client" {
		t.Errorf("%d %q", rec.Code, rec.Body)
	}
}

func TestStaticHandlerCaching(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "assets/index-a1.js"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h := staticHandler(dir, "")
	for path, want := range map[string]string{
		"/":                   "no-store",
		"/assets/index-a1.js": "public, max-age=31536000, immutable",
		"/assets/gone.js":     "", // must not be remembered as missing
	} {
		if got := get(h, path).Header().Get("Cache-Control"); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	for _, path := range []string{"/assets/", "/assets//"} {
		if rec := get(h, path); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "index-a1") {
			t.Errorf("%s lists the files: %d %q", path, rec.Code, rec.Body)
		}
	}
}

func TestPictureForLinksHasAbsoluteAddress(t *testing.T) {
	dir := t.TempDir()
	page := `<meta property="og:image" content="./share.jpg"><script src="./a.js">`
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := get(staticHandler(dir, "https://example.com/games"), "/?invite=ABC")
	want := `<meta property="og:image" content="https://example.com/games/share.jpg"><script src="./a.js">`
	if rec.Body.String() != want || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Errorf("%q %q", rec.Header().Get("Content-Type"), rec.Body)
	}
}
