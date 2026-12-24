package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"llm-proxy/internal/core/modeltune"
	"llm-proxy/models"
)

type fakeTuner struct {
	wish modeltune.Wish
	err  error
	of   []models.TuneMeasurement
	now  models.TuneSubject
}

func (f *fakeTuner) Start(_ context.Context, name string, wish modeltune.Wish) (models.ModelTune, error) {
	f.wish = wish
	return models.ModelTune{Model: name, State: models.ModelTuneWaiting}, f.err
}
func (f *fakeTuner) Now(_ context.Context, name string) (modeltune.Now, error) {
	if name != "qwen" {
		return modeltune.Now{}, modeltune.ErrNotLocal
	}
	return modeltune.Now{Subject: f.now}, nil
}
func (f *fakeTuner) Stop(string) error { return f.err }
func (f *fakeTuner) Of(string) (*models.ModelTune, []models.TuneMeasurement) {
	return nil, f.of
}

func TestModelTuneHandlers(t *testing.T) {
	now := models.TuneSubject{Path: "/m.gguf", Build: "b2", Computer: "desk"}
	old := now
	old.Build = "b1"
	call := func(f *fakeTuner, method, query, body string) *httptest.ResponseRecorder {
		f.now = now
		h := NewModelTuneHandlers(f)
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/admin/api/models/tune"+query, strings.NewReader(body))
		map[string]http.HandlerFunc{http.MethodGet: h.Get, http.MethodPost: h.Start, http.MethodDelete: h.Stop}[method](w, r)
		return w
	}

	t.Run("a measurement of another build is marked", func(t *testing.T) {
		w := call(&fakeTuner{of: []models.TuneMeasurement{{Subject: old}, {Subject: now}}}, http.MethodGet, "?name=qwen", "")
		body := w.Body.String()
		first, second := strings.Index(body, `"outdated":true`), strings.Index(body, `"outdated":false`)
		if w.Code != http.StatusOK || first < 0 || second < first || !strings.Contains(body, `"tune":null`) || !strings.Contains(body, `"args":[]`) || !strings.Contains(body, `"build":"b2"`) || !strings.Contains(body, `"default_limit_minutes":30`) {
			t.Fatalf("%d %s", w.Code, body)
		}
	})
	t.Run("what the owner asks is passed on as given, none as none", func(t *testing.T) {
		f := &fakeTuner{}
		if w := call(f, http.MethodPost, "", `{"name":"qwen","kind":"full","limit_minutes":25,"keep_free_mb":0,"again":true}`); w.Code != http.StatusOK || f.wish.LimitMinutes != 25 || f.wish.Kind != models.ModelTuneFull || f.wish.KeepFreeMB == nil || !f.wish.Again {
			t.Fatalf("%d, %+v", w.Code, f.wish)
		}
		if call(f, http.MethodPost, "", `{"name":"qwen"}`); f.wish.LimitMinutes != 0 || f.wish.KeepFreeMB != nil {
			t.Fatalf("a limit was made up: %+v", f.wish)
		}
	})
	for name, tc := range map[string]struct {
		err                 error
		method, query, body string
		want                int
	}{
		"get another model":    {nil, http.MethodGet, "?name=cloud", "", http.StatusNotFound},
		"start another model":  {modeltune.ErrNotLocal, http.MethodPost, "", `{}`, http.StatusNotFound},
		"start without kind":   {modeltune.ErrKind, http.MethodPost, "", `{}`, http.StatusBadRequest},
		"start with bad limit": {modeltune.ErrLimit, http.MethodPost, "", `{}`, http.StatusBadRequest},
		"start with no JSON":   {nil, http.MethodPost, "", `{`, http.StatusBadRequest},
		"start twice":          {modeltune.ErrActive, http.MethodPost, "", `{}`, http.StatusConflict},
		"start without engine": {errors.New("no llama-server is set"), http.MethodPost, "", `{}`, http.StatusConflict},
		"stop nothing":         {modeltune.ErrNoTune, http.MethodDelete, "?name=qwen", "", http.StatusNotFound},
		"stop":                 {nil, http.MethodDelete, "?name=qwen", "", http.StatusOK},
	} {
		if w := call(&fakeTuner{err: tc.err}, tc.method, tc.query, tc.body); w.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, w.Code, w.Body, tc.want)
		}
	}
}
