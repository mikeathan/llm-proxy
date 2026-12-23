package handlers

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"

	api "llm-proxy/internal/transport/http"
)

const (
	adminMountPrefix = "/admin"
	adminIndexFile   = "index.html"
	// adminAPIDir is the admin API namespace below the mount; unknown API
	// paths must 404 instead of returning the SPA shell.
	adminAPIDir = "api/"
	// adminAssetsDir is Vite's build output directory for hashed bundles.
	adminAssetsDir = "assets/"

	// A file under assets/ has its content's hash in its name, so it never changes and is kept for a year. Every other file keeps its name
	// over an update, so the browser asks for it each time; the embedded files have no date for it to compare, and they are small.
	cacheForever = "public, max-age=31536000, immutable"
	cacheNever   = "no-cache"
)

// packedTypes are the endings worth packing; pictures and fonts are packed already.
var packedTypes = map[string]bool{".js": true, ".css": true, ".svg": true, ".json": true}

// packedAssets holds each bundle packed once, at its first request. The files are part of the program, so the set is bounded and never stale.
var packedAssets sync.Map // path -> []byte

// serveAdminUI serves the embedded admin SPA rooted at fsys (plan D18).
// Existing files are served as-is. Any other path is a client-side route and
// gets index.html, so a hard refresh on a deep link works — except paths that
// can only be files (the API namespace, Vite's assets directory, and files at
// the root such as /admin/favicon.png): those 404, so a stale bundle or a bad
// API call fails loudly instead of receiving HTML.
func serveAdminUI(fsys fs.FS, w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, adminMountPrefix), "/")
	if p == "" {
		p = adminIndexFile
	}

	if _, err := fs.Stat(fsys, p); errors.Is(err, fs.ErrNotExist) {
		if !isClientRoute(p) {
			http.NotFound(w, r)
			return
		}
		p = adminIndexFile
	}

	cache := cacheNever
	if strings.HasPrefix(p, adminAssetsDir) {
		cache = cacheForever
	}
	w.Header().Set("Cache-Control", cache)
	if strings.HasPrefix(p, adminAssetsDir) && packedTypes[path.Ext(p)] {
		w.Header().Add("Vary", "Accept-Encoding")
		if api.AcceptsGzip(r) && servePacked(fsys, w, p) {
			return
		}
	}

	// FileServer redirects /index.html to /, so the shell is requested as the root.
	r.URL.Path = "/"
	if p != adminIndexFile {
		r.URL.Path += p
	}
	http.FileServer(http.FS(fsys)).ServeHTTP(w, r)
}

// servePacked answers with the packed bundle, or reports false when it cannot be read.
func servePacked(fsys fs.FS, w http.ResponseWriter, p string) bool {
	packed, ok := packedAssets.Load(p)
	if !ok {
		b, err := pack(fsys, p)
		if err != nil {
			return false
		}
		packed, _ = packedAssets.LoadOrStore(p, b)
	}
	body := packed.([]byte)
	w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(p)))
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body) // the browser went away: there is nobody to tell
	return true
}

func pack(fsys fs.FS, p string) ([]byte, error) {
	raw, err := fs.ReadFile(fsys, p)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	zw, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(raw); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// isClientRoute reports whether a missing path belongs to the SPA router.
// Nested route segments may carry an extension (a workspace file path such as
// workspaces/ws/files/notes.md), so only root-level names are treated as files.
func isClientRoute(p string) bool {
	if strings.HasPrefix(p, adminAPIDir) || strings.HasPrefix(p, adminAssetsDir) {
		return false
	}
	return strings.Contains(p, "/") || path.Ext(p) == ""
}
