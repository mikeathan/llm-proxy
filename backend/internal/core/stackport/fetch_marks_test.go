package stackport

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/tools"
)

// markedOpener is a server that knows its marks, behind an opener that can send them.
type markedOpener struct {
	opener
	sent map[string]string
}

func (m *markedOpener) OpenWith(_ context.Context, _, _ string, headers map[string]string) (*http.Response, error) {
	m.sent = headers
	if headers["If-None-Match"] == `"v1"` {
		return nil, &tools.StatusError{Code: http.StatusNotModified, Status: "304 Not Modified"}
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("new")), Header: http.Header{"Etag": {`"v2"`}, "Last-Modified": {"Thu, 24 Dec 2026 10:00:00 GMT"}}}, nil
}

func TestFetch_SendsTheMarksAndTellsAnUnchangedFile(t *testing.T) {
	o := &markedOpener{}
	get := func(req stacksdk.FetchRequest) stacksdk.FetchResponse {
		t.Helper()
		req.URL = "https://example.org"
		got, err := Fetch{Opener: o}.Get(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := get(stacksdk.FetchRequest{IfNoneMatch: `"v1"`, IfModifiedSince: "then"}); !got.NotModified || len(got.Body) != 0 || o.sent["If-Modified-Since"] != "then" || len(o.sent) != 2 {
		t.Errorf("unchanged = %+v, sent %v", got, o.sent)
	}
	if got := get(stacksdk.FetchRequest{IfNoneMatch: `"old"`}); got.NotModified || string(got.Body) != "new" || got.ETag != `"v2"` || got.LastModified == "" {
		t.Errorf("changed = %+v", got)
	}
	o.sent = nil
	get2, err := Fetch{Opener: o}.Get(context.Background(), stacksdk.FetchRequest{URL: "https://example.org", IfNoneMatch: strings.Repeat("x", maxMark+1)})
	if err != nil || get2.NotModified || o.sent != nil {
		t.Errorf("a mark that is too long is not sent: %+v, %v, %v", get2, err, o.sent)
	}
}

// An opener that cannot send marks (a map's tiles) reads the whole file.
func TestFetch_WithoutAMarkedOpenerReadsTheWholeFile(t *testing.T) {
	got, err := Fetch{Opener: &opener{body: "all"}}.Get(context.Background(), stacksdk.FetchRequest{URL: "https://example.org", IfNoneMatch: `"v1"`})
	if err != nil || string(got.Body) != "all" || got.NotModified {
		t.Errorf("got %+v, %v", got, err)
	}
}
