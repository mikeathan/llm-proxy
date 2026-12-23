package handlers

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const testIndexHTML = `<div id="app"></div>`

func TestServeAdminUI(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":         {Data: []byte(testIndexHTML)},
		"theme-boot.js":      {Data: []byte("boot()")},
		"assets/index-ab.js": {Data: []byte("app()")},
	}

	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
	}{
		{"root serves the app", "/admin/", http.StatusOK, testIndexHTML},
		{"existing root file", "/admin/theme-boot.js", http.StatusOK, "boot()"},
		{"existing asset", "/admin/assets/index-ab.js", http.StatusOK, "app()"},
		{"deep link serves the app", "/admin/workspaces/ws/assistant/c1", http.StatusOK, testIndexHTML},
		{"deep file path with an extension serves the app", "/admin/workspaces/ws/files/docs/notes.md", http.StatusOK, testIndexHTML},
		{"missing hashed asset is a 404", "/admin/assets/index-old.js", http.StatusNotFound, ""},
		{"missing root file is a 404", "/admin/favicon.png", http.StatusNotFound, ""},
		{"unknown API path is a 404", "/admin/api/nope", http.StatusNotFound, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			serveAdminUI(fsys, rec, httptest.NewRequest(http.MethodGet, tc.path, nil))

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("body = %q, want it to contain %q", rec.Body.String(), tc.wantBody)
			}
			if tc.wantStatus == http.StatusNotFound && strings.Contains(rec.Body.String(), testIndexHTML) {
				t.Fatal("a 404 must not fall back to index.html")
			}
		})
	}
}

// A reload fetched the whole app again: nothing said how long a file may be kept (UI audit 2026-12-23).
func TestServeAdminUI_CachesAndPacksTheBundles(t *testing.T) {
	script := strings.Repeat("function run(){return 1}\n", 200)
	fsys := fstest.MapFS{
		"index.html":           {Data: []byte(testIndexHTML)},
		"logo.svg":             {Data: []byte("<svg/>")},
		"assets/packed-ab.js":  {Data: []byte(script)},
		"assets/font-ab.woff2": {Data: []byte("font")},
	}
	get := func(path, accept string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Encoding", accept)
		rec := httptest.NewRecorder()
		serveAdminUI(fsys, rec, req)
		return rec
	}
	for path, want := range map[string]string{
		"/admin/": cacheNever, "/admin/workspaces/ws": cacheNever, "/admin/logo.svg": cacheNever,
		"/admin/assets/packed-ab.js": cacheForever, "/admin/assets/font-ab.woff2": cacheForever, "/admin/assets/gone.js": "",
	} {
		if got := get(path, "gzip").Header().Get("Cache-Control"); got != want {
			t.Errorf("%s: Cache-Control %q, want %q", path, got, want)
		}
	}
	for range 2 { // the second answer comes from memory
		rec := get("/admin/assets/packed-ab.js", "gzip")
		if rec.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
			t.Fatalf("headers %v", rec.Header())
		}
		zr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		if b, err := io.ReadAll(zr); err != nil || string(b) != script {
			t.Errorf("unpacked %d bytes, %v; want the script", len(b), err)
		}
	}
	if rec := get("/admin/assets/packed-ab.js", ""); rec.Header().Get("Content-Encoding") != "" || rec.Body.String() != script {
		t.Error("a client that takes no gzip got something else than the file")
	}
	if rec := get("/admin/assets/font-ab.woff2", "gzip"); rec.Header().Get("Content-Encoding") != "" {
		t.Error("a font is packed already")
	}
}
