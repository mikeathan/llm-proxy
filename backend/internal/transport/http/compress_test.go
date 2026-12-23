package api

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func answer(kind, body string, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", kind)
		if status != 0 {
			w.WriteHeader(status)
		}
		if body != "" {
			_, _ = io.WriteString(w, body)
		}
	})
}

func TestCompressJSON(t *testing.T) {
	long := `{"a":"` + strings.Repeat("run output ", 500) + `"}`
	for name, tc := range map[string]struct {
		path, accept, kind, body string
		status                   int
		packed                   bool
	}{
		"a long list":                  {"/admin/api/x", "gzip, deflate, br", "application/json", long, 0, true},
		"with a charset and a status":  {"/admin/api/x", "gzip", "application/json; charset=utf-8", long, http.StatusAccepted, true},
		"a short answer":               {"/admin/api/x", "gzip", "application/json", `{"ok":true}`, 0, false},
		"a client that takes no gzip":  {"/admin/api/x", "", "application/json", long, 0, false},
		"a client that refuses gzip":   {"/admin/api/x", "gzip;q=0", "application/json", long, 0, false},
		"an event stream":              {"/admin/api/x", "gzip", "text/event-stream", long, 0, false},
		"a file":                       {"/admin/api/x", "gzip", "application/gzip", long, 0, false},
		"the model proxy":              {"/v1/chat/completions", "gzip", "application/json", long, 0, false},
		"no body":                      {"/admin/api/x", "gzip", "application/json", "", http.StatusNoContent, false},
		"an error that says only that": {"/admin/api/x", "gzip", "application/json", "", http.StatusNotFound, false},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("Accept-Encoding", tc.accept)
			rec := httptest.NewRecorder()
			CompressJSON(answer(tc.kind, tc.body, tc.status)).ServeHTTP(rec, req)
			want := tc.status
			if want == 0 {
				want = http.StatusOK
			}
			if rec.Code != want {
				t.Errorf("status %d, want %d", rec.Code, want)
			}
			if got := rec.Header().Get("Content-Encoding") == "gzip"; got != tc.packed {
				t.Fatalf("packed = %v, want %v", got, tc.packed)
			}
			got := rec.Body.String()
			if tc.packed {
				if len(got) > len(tc.body)/4 {
					t.Errorf("%d bytes of %d", len(got), len(tc.body))
				}
				zr, err := gzip.NewReader(strings.NewReader(got))
				if err != nil {
					t.Fatal(err)
				}
				b, err := io.ReadAll(zr)
				if err != nil {
					t.Fatal(err)
				}
				got = string(b)
			}
			if got != tc.body {
				t.Errorf("the body changed: %d bytes, want %d", len(got), len(tc.body))
			}
		})
	}
}

// An event must reach the browser when it is sent, not when the stream ends.
func TestCompressJSON_StreamsArePassedOnAsTheyCome(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/api/live", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	CompressJSON(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: 1\n\n")
		w.(http.Flusher).Flush()
		if rec.Body.String() != "data: 1\n\n" || !rec.Flushed {
			t.Errorf("after the first event: %q, flushed %v", rec.Body, rec.Flushed)
		}
	})).ServeHTTP(rec, req)
}
