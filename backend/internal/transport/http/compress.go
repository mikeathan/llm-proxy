package api

import (
	"compress/gzip"
	"net/http"
	"strings"
	"sync"
)

const (
	headerContentType     = "Content-Type"
	headerContentEncoding = "Content-Encoding"
	headerContentLength   = "Content-Length"
	headerVary            = "Vary"
	headerAcceptEncoding  = "Accept-Encoding"

	encodingGzip = "gzip"
	jsonType     = "application/json"

	// gzipFrom is the smallest answer worth packing: below it the packed one is about as long.
	gzipFrom = 1024
)

var gzipWriters = sync.Pool{New: func() any { return gzip.NewWriter(nil) }}

// AcceptsGzip reports whether the client takes a gzip answer. "gzip;q=0" is a refusal.
func AcceptsGzip(r *http.Request) bool {
	for part := range strings.SplitSeq(r.Header.Get(headerAcceptEncoding), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), encodingGzip) {
			continue
		}
		q := strings.ReplaceAll(strings.ToLower(params), " ", "")
		return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
	}
	return false
}

// CompressJSON packs the JSON answers of the admin API: lists the pages read again every few seconds shrink to about a tenth, which is what
// a phone on a busy Wi-Fi notices. Only application/json is touched, so an event stream, a file and a backup pass through as they are, and
// so does everything outside /admin/api/ (the model proxy). An answer that shares its body with a secret is not at risk from its length: a
// cross-site page cannot make these requests (Guard).
func CompressJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, adminAPIPrefix) || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Add(headerVary, headerAcceptEncoding)
		if !AcceptsGzip(r) {
			next.ServeHTTP(w, r)
			return
		}
		cw := &jsonCompressor{ResponseWriter: w}
		defer cw.close()
		next.ServeHTTP(cw, r)
	})
}

// jsonCompressor decides at the first write, when the type and the size of the answer are known.
type jsonCompressor struct {
	http.ResponseWriter
	status  int // set by WriteHeader and sent with the first write
	decided bool
	gz      *gzip.Writer
}

// Unwrap lets http.ResponseController reach the server's own writer, for deadlines.
func (w *jsonCompressor) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *jsonCompressor) WriteHeader(status int) {
	if w.decided {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if !w.isJSON() || status < http.StatusOK || status == http.StatusNoContent || status == http.StatusNotModified {
		w.decided = status >= http.StatusOK // an early 1xx is followed by the real answer
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.status == 0 {
		w.status = status
	}
}

func (w *jsonCompressor) isJSON() bool {
	h := w.Header()
	kind, _, _ := strings.Cut(h.Get(headerContentType), ";")
	return strings.EqualFold(strings.TrimSpace(kind), jsonType) && h.Get(headerContentEncoding) == ""
}

// decide sends the headers: packed when the first piece of the answer is large enough.
func (w *jsonCompressor) decide(size int) {
	if w.decided {
		return
	}
	w.decided = true
	if size >= gzipFrom && w.isJSON() {
		w.Header().Del(headerContentLength)
		w.Header().Set(headerContentEncoding, encodingGzip)
		w.gz = gzipWriters.Get().(*gzip.Writer)
		w.gz.Reset(w.ResponseWriter)
	}
	if w.status != 0 {
		w.ResponseWriter.WriteHeader(w.status)
	}
}

func (w *jsonCompressor) Write(b []byte) (int, error) {
	w.decide(len(b))
	if w.gz != nil {
		return w.gz.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func (w *jsonCompressor) Flush() {
	w.decide(0)
	if w.gz != nil {
		_ = w.gz.Flush() // a broken connection shows at the next write
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// close ends the answer. It also runs when the handler panicked, so the writer always goes back to the pool.
func (w *jsonCompressor) close() {
	w.decide(0)
	if w.gz == nil {
		return
	}
	_ = w.gz.Close()
	w.gz.Reset(nil)
	gzipWriters.Put(w.gz)
	w.gz = nil
}
