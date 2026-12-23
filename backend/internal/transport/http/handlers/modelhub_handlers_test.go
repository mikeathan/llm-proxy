package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llm-proxy/internal/core/modelhub"
	"llm-proxy/models"
)

type fakeDownloads struct {
	ModelDownloads
	err  error
	path string
	got  string
}

func (f *fakeDownloads) Start(_ context.Context, repo modelhub.RepoID, choice string) (modelhub.Download, error) {
	f.got = repo.String() + "|" + choice
	return modelhub.Download{ID: "x", State: models.ModelDownloadQueued}, f.err
}
func (f *fakeDownloads) FinishedPath(string) (string, error) { return f.path, f.err }

func TestModelHubHandlers_Start(t *testing.T) {
	for name, tc := range map[string]struct {
		body   string
		err    error
		status int
		says   string
	}{
		"queued":                             {`{"repo":"a/b","choice":"m.gguf"}`, nil, http.StatusAccepted, `"queued"`},
		"not a model's name":                 {`{"repo":"../b","choice":"m.gguf"}`, nil, http.StatusBadRequest, "owner/name"},
		"folder not writable":                {`{"repo":"a/b","choice":"m.gguf"}`, &modelhub.FolderError{State: modelhub.FolderReadOnly}, http.StatusConflict, "may not save"},
		"disk full":                          {`{"repo":"a/b","choice":"m.gguf"}`, modelhub.ErrNoSpace, http.StatusConflict, "disk space"},
		"an unknown failure is not repeated": {`{"repo":"a/b","choice":"m.gguf"}`, errors.New("secret detail"), http.StatusInternalServerError, "server log"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeDownloads{err: tc.err}
			h := NewModelHubHandlers(ModelHubDeps{Downloads: f})
			req := httptest.NewRequest(http.MethodPost, "/admin/api/modelhub/downloads", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.Start(rec, req)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.says) || strings.Contains(rec.Body.String(), "secret") {
				t.Errorf("answer = %d %s, want %d with %q", rec.Code, rec.Body, tc.status, tc.says)
			}
			if tc.status == http.StatusAccepted && f.got != "a/b|m.gguf" {
				t.Errorf("asked for %q", f.got)
			}
		})
	}
}

func TestModelHubHandlers_ModelIsInTheShapeOfAFoundFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big-00001-of-00002.gguf")
	for _, p := range []string{path, strings.Replace(path, "00001-of", "00002-of", 1)} {
		if err := os.WriteFile(p, []byte("not a real one"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	NewModelHubHandlers(ModelHubDeps{Downloads: &fakeDownloads{path: path}}).Model(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	var got adminAvailableModel
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ResolvedPath != path || got.SizeBytes != 28 || got.Name != "big-00001-of-00002" {
		t.Errorf("file = %+v, want the first part with the size of both", got)
	}
	if found := scanModelFiles(context.Background(), filepath.Dir(path)); len(found) != 1 || found[0].ResolvedPath != path {
		t.Errorf("the folder lists %+v, want the split model once", found)
	}
}

func TestWithoutRegistered_ASecondQuantizationIsStillOffered(t *testing.T) {
	files := []adminAvailableModel{{Name: "Qwen", ResolvedPath: "/m/q4.gguf"}, {Name: "Qwen", ResolvedPath: "/m/q8.gguf"}, {Name: "Old", ResolvedPath: "/m/old.gguf"}}
	got := withoutRegistered(files, []models.ModelConfig{{Name: "Qwen", Path: "/m/q4.gguf"}, {Name: "Old"}})
	if len(got) != 1 || got[0].ResolvedPath != "/m/q8.gguf" {
		t.Errorf("offered = %+v, want only the file that is not a model yet", got)
	}
}

func TestModelHubHandlers_Speed(t *testing.T) {
	limit, fail := modelhub.GentleBytesPerSecond, error(nil)
	h := NewModelHubHandlers(ModelHubDeps{Limit: func() int64 { return limit }, SetGentle: func(gentle bool) error {
		if fail == nil {
			limit = 0
			if gentle {
				limit = modelhub.GentleBytesPerSecond
			}
		}
		return fail
	}})
	put := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/admin/api/modelhub/downloads/speed", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.SetSpeed(rec, req)
		return rec
	}
	if rec := put(`{"gentle":false}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"gentle":false`) || limit != 0 {
		t.Errorf("full speed: %d %s, limit %d", rec.Code, rec.Body, limit)
	}
	if rec := put(`{"gentle":true}`); !strings.Contains(rec.Body.String(), `"gentle":true,"gentle_bytes_per_second":5242880`) {
		t.Errorf("gentle: %s", rec.Body)
	}
	if rec := put(`{}`); rec.Code != http.StatusBadRequest {
		t.Errorf("no choice: %d", rec.Code)
	}
	fail = errors.New("secret detail")
	if rec := put(`{"gentle":false}`); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("a refused save: %d %s", rec.Code, rec.Body)
	}
}
