package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"llm-proxy/internal/testing/mocks"
	"llm-proxy/internal/testing/utils"
	"llm-proxy/models"
)

type modelValues struct {
	Settings []struct {
		Setting string `json:"setting"`
		InForce string `json:"in_force"`
		Source  string `json:"source"`
	} `json:"settings"`
	ArgsFromDefaults bool   `json:"args_from_defaults"`
	FileError        string `json:"file_error"`
}

func TestModelValuesHandler(t *testing.T) {
	stored := utils.WriteGGUF(t, 32768,
		utils.GGUFKey{Key: "general.sampling.temp", Type: utils.GGUFFloat32, Value: float32(1)},
		utils.GGUFKey{Key: "general.sampling.top_k", Type: utils.GGUFInt32, Value: int32(20)},
		utils.GGUFKey{Key: "general.sampling.top_p", Type: utils.GGUFFloat32, Value: float32(0.95)},
	)
	manager := &mocks.MockManager{ListModelsFunc: func() []models.ModelConfig {
		return []models.ModelConfig{
			{Name: "stored", Provider: "local", Path: stored, Temperature: 0.7, Args: []string{"--top-p", "0.9"}, ArgsFromDefaults: true},
			{Name: "gone", Provider: "local", Path: filepath.Join(t.TempDir(), "gone.gguf")},
			{Name: "cloud", Provider: "openai"},
		}
	}}
	h := newModelHandlers(manager, &mocks.MockAdminService{})
	get := func(name string) (int, modelValues) {
		rr := httptest.NewRecorder()
		h.ValuesHandler(rr, httptest.NewRequest(http.MethodGet, "/admin/api/models/values?name="+name, nil))
		var v modelValues
		_ = json.Unmarshal(rr.Body.Bytes(), &v)
		return rr.Code, v
	}

	code, v := get("stored")
	if code != http.StatusOK || v.FileError != "" || !v.ArgsFromDefaults {
		t.Fatalf("stored = %d %+v", code, v)
	}
	want := map[string][2]string{"temperature": {"0.7", "app"}, "top_k": {"20", "file"}, "top_p": {"0.9", "arguments"}, "context": {"32768", "file"}}
	for _, s := range v.Settings {
		if w, ok := want[s.Setting]; ok {
			if w != [2]string{s.InForce, s.Source} {
				t.Errorf("%s = %s from %s, want %v", s.Setting, s.InForce, s.Source, w)
			}
			delete(want, s.Setting)
		}
	}
	if len(want) > 0 {
		t.Errorf("not listed: %v", want)
	}
	if code, v := get("gone"); code != http.StatusOK || v.FileError == "" || len(v.Settings) == 0 {
		t.Errorf("a model whose file is gone = %d %+v; want the rest of the settings and why", code, v)
	}
	if code, _ := get("cloud"); code != http.StatusBadRequest {
		t.Errorf("a cloud model = %d, want 400", code)
	}
	if code, _ := get("nobody"); code != http.StatusNotFound {
		t.Errorf("an unknown model = %d, want 404", code)
	}
}
