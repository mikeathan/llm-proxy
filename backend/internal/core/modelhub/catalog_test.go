package modelhub

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// plainOpener stands in for the guarded client: it asks the test server and reports an unsuccessful answer as the real one does.
type plainOpener struct{ token string }

func (o plainOpener) SignedIn() bool { return o.token != "" }

func (o plainOpener) OpenAs(ctx context.Context, url, token string) (*http.Response, error) {
	return ask(ctx, url, "", token)
}

func (o plainOpener) Open(ctx context.Context, url string) (*http.Response, error) {
	return ask(ctx, url, "", o.token)
}

func (o plainOpener) OpenFrom(ctx context.Context, url string, offset int64) (*http.Response, error) {
	return ask(ctx, url, fmt.Sprintf("bytes=%d-", offset), o.token)
}

func ask(ctx context.Context, url, rng, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		resp.Body.Close()
		return nil, &StatusError{Code: resp.StatusCode}
	}
	return resp, nil
}

const testCommit = "a6adef130ffb23ddaf1a62fec9dced968c9bc482"

func catalogOn(t *testing.T, h http.HandlerFunc) *Catalog {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Catalog{open: plainOpener{}, base: srv.URL}
}

func TestCatalog_Search(t *testing.T) {
	var got string
	c := catalogOn(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RawQuery
		fmt.Fprint(w, `[{"id":"unsloth/Qwen3-8B-GGUF","downloads":312083,"likes":165,"gated":false,"lastModified":"2025-06-08T08:09:00.000Z",
			"tags":["gguf","license:apache-2.0"],"gguf":{"total":8190735360,"architecture":"qwen3","context_length":40960,"chat_template":"long"}},
			{"id":"meta/llama","gated":"manual"},{"id":"no-owner"}]`)
	})
	found, err := c.Search(context.Background(), Query{Words: "https://huggingface.co/unsloth/Qwen3-8B-GGUF", Sort: SortTrending, Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	repos := found.Models
	for _, want := range []string{"search=unsloth%2FQwen3-8B-GGUF", "sort=trendingScore", "limit=96", "filter=gguf"} {
		if !strings.Contains(got, want) {
			t.Errorf("asked %q, want %s in it", got, want)
		}
	}
	if len(repos) != 2 || repos[0].Parameters != 8190735360 || repos[0].License != "apache-2.0" || repos[0].Gated || !repos[1].Gated {
		t.Errorf("repos = %+v", repos)
	}
	if strings.Contains(got, "gated=false") {
		t.Errorf("asked %q: models with terms are listed unless the owner leaves them out", got)
	}
	if _, err := c.Search(context.Background(), Query{Open: true}); err != nil || !strings.Contains(got, "gated=false") {
		t.Errorf("asked %q (%v), want only models that need no account", got, err)
	}
}

func TestCatalog_Details(t *testing.T) {
	sha := strings.Repeat("ab", 32)
	c := catalogOn(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !strings.Contains(r.URL.Path, "/tree/"):
			fmt.Fprintf(w, `{"id":"a/b","sha":%q,"gguf":{"total":100}}`, testCommit)
		case r.URL.Query().Get("cursor") == "":
			w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?cursor=2>; rel="next"`, r.Host, r.URL.Path))
			fmt.Fprintf(w, `[{"type":"directory","path":"Q8"},{"type":"file","path":"README.md","size":5},{"type":"file","path":"m-Q4.gguf","size":50,"lfs":{"oid":%q}}]`, sha)
		default:
			fmt.Fprintf(w, `[{"type":"file","path":"m-Q8.gguf","size":90,"lfs":{"oid":%q}},{"type":"file","path":"../evil.gguf","size":9,"lfs":{"oid":%q}},{"type":"file","path":"unchecked.gguf","size":9}]`, sha, sha)
		}
	})
	d, err := c.Details(context.Background(), RepoID{"a", "b"}, Memory{})
	if err != nil {
		t.Fatal(err)
	}
	if d.Revision != testCommit || len(d.Choices) != 2 || d.Choices[0].Label != "Q4" || d.Choices[1].Label != "Q8" {
		t.Errorf("details = %+v, want the checked files of both pages and nothing else", d)
	}
}

func TestCatalog_FailuresAreSaidPlainly(t *testing.T) {
	for status, want := range map[int]error{401: ErrNotFound, 404: ErrNotFound, 403: ErrGated, 429: ErrSlowDown, 500: ErrUnreachable} {
		c := catalogOn(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		if _, err := c.Details(context.Background(), RepoID{"a", "b"}, Memory{}); !errors.Is(err, want) {
			t.Errorf("status %d = %v, want %v", status, err, want)
		}
	}
}

func TestCatalog_AccessToAModelWithTerms(t *testing.T) {
	for name, tc := range map[string]struct {
		token  string
		answer int
		want   Access
	}{
		"nobody is connected":         {"", http.StatusUnauthorized, AccessSignIn},
		"the terms are accepted":      {"hf_x", http.StatusOK, AccessOpen},
		"the terms are not accepted":  {"hf_x", http.StatusForbidden, AccessTerms},
		"the token is no longer good": {"hf_x", http.StatusUnauthorized, AccessToken},
	} {
		t.Run(name, func(t *testing.T) {
			c := catalogOn(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/auth-check"):
					w.WriteHeader(tc.answer)
				case strings.Contains(r.URL.Path, "/tree/"):
					fmt.Fprint(w, `[]`)
				default:
					fmt.Fprintf(w, `{"id":"a/b","sha":%q,"gated":"manual"}`, testCommit)
				}
			})
			c.open = plainOpener{tc.token}
			d, err := c.Details(context.Background(), RepoID{"a", "b"}, Memory{})
			if err != nil || d.Access != tc.want {
				t.Errorf("access = %q, %v, want %q", d.Access, err, tc.want)
			}
		})
	}
}
