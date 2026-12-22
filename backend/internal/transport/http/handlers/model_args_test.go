package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"llm-proxy/internal/testing/mocks"
	"llm-proxy/models"
)

var engineArgs = []string{"--ctx-size", "4096"}

// saveModel sends a save of the local model "alpha" and returns the status, the body and what reached the runtime.
func saveModel(t *testing.T, method, argsField string, existing *models.ModelConfig) (int, string, models.ModelConfig) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "alpha.gguf")
	if err := os.WriteFile(file, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	var saved models.ModelConfig
	keep := func(cfg models.ModelConfig) error { saved = cfg; return nil }
	manager := &mocks.MockManager{AddModelFunc: keep, UpdateModelFunc: keep, ListModelsFunc: func() []models.ModelConfig {
		if existing == nil {
			return nil
		}
		return []models.ModelConfig{*existing}
	}}
	admin := &mocks.MockAdminService{
		ResolveModelPathFunc: func(string, string) string { return file },
		GetSettingsFunc: func() models.UserSettings {
			return models.UserSettings{Local: models.LocalSettings{DefaultArgs: engineArgs}}
		},
	}
	h := newModelHandlers(manager, admin)
	h.ProbeLauncher = func(func()) {}
	req := httptest.NewRequest(method, "/admin/api/models", strings.NewReader(`{"name":"alpha","provider":"local","filename":"alpha.gguf"`+argsField+`}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	if method == http.MethodPost {
		h.AdminAddModelHandler(rr, req)
	} else {
		h.AdminUpdateModelHandler(rr, req)
	}
	return rr.Code, rr.Body.String(), saved
}

// Clearing a model's arguments used to keep the old ones, and a save that left them out used to erase them.
func TestSavingAModelsArguments(t *testing.T) {
	own := []string{"--jinja"}
	withOwn := &models.ModelConfig{Name: "alpha", Provider: "local", Filename: "alpha.gguf", Port: 9001, Args: own}
	onDefaults := &models.ModelConfig{Name: "alpha", Provider: "local", Filename: "alpha.gguf", Port: 9001, Args: []string{"--old"}, ArgsFromDefaults: true}
	for _, c := range []struct {
		name, method, args string
		existing           *models.ModelConfig
		want               []string
		fromDefaults       bool
	}{
		{"add without", http.MethodPost, "", nil, engineArgs, true},
		{"add with its own", http.MethodPost, `,"args":["--jinja"]`, nil, own, false},
		{"update without keeps its own", http.MethodPut, "", withOwn, own, false},
		{"update without stays on the defaults", http.MethodPut, "", onDefaults, engineArgs, true},
		{"update with an empty list goes back to the defaults", http.MethodPut, `,"args":[]`, withOwn, engineArgs, true},
		{"update with new ones", http.MethodPut, `,"args":["--mlock"]`, onDefaults, []string{"--mlock"}, false},
	} {
		code, body, saved := saveModel(t, c.method, c.args, c.existing)
		if code >= 300 || !slices.Equal(saved.Args, c.want) || saved.ArgsFromDefaults != c.fromDefaults {
			t.Errorf("%s: %d %s: args %q from defaults %v, want %q %v", c.name, code, body, saved.Args, saved.ArgsFromDefaults, c.want, c.fromDefaults)
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		existing := withOwn
		if method == http.MethodPost {
			existing = nil
		}
		code, body, saved := saveModel(t, method, `,"args":["--host","0.0.0.0"]`, existing)
		if code != http.StatusBadRequest || !strings.Contains(body, "--host") || saved.Name != "" {
			t.Errorf("%s with --host = %d %s, saved %+v; want it refused", method, code, body, saved)
		}
	}
}

func TestEngineHandler(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "llama-server")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'version: 7 (build 1)' >&2; else echo '-c,    --ctx-size N                       size of the prompt context (default: 0)'; fi\n"
	if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	type view struct {
		Binary, Version, Error string
		Options                []struct{ Flags []string }
	}
	get := func(path string) (view, string) {
		h := newModelHandlers(&mocks.MockManager{}, &mocks.MockAdminService{GetSettingsFunc: func() models.UserSettings {
			return models.UserSettings{Local: models.LocalSettings{LlamaServerBinary: path}}
		}})
		rr := httptest.NewRecorder()
		h.EngineHandler(rr, httptest.NewRequest(http.MethodGet, "/admin/api/engine", nil))
		var v view
		if err := json.Unmarshal(rr.Body.Bytes(), &v); err != nil || rr.Code != http.StatusOK {
			t.Fatalf("%d %s: %v", rr.Code, rr.Body.String(), err)
		}
		return v, rr.Body.String()
	}
	if v, body := get(binary); v.Binary != binary || v.Version != "7 (build 1)" || v.Error != "" || len(v.Options) != 1 || !slices.Contains(v.Options[0].Flags, "--ctx-size") {
		t.Errorf("a working llama-server: %s", body)
	}
	if v, body := get("/nonexistent/llama-server"); v.Error == "" || !strings.Contains(body, `"options":[]`) {
		t.Errorf("a missing llama-server: %s", body)
	}
}
