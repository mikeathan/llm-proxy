package handlers

import (
	"net/http"
	"slices"

	"llm-proxy/internal/core/llm/metadata"
	"llm-proxy/internal/core/modeltune"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// modelValuesView is GET /admin/api/models/values: the settings a local model runs with and what decides each.
type modelValuesView struct {
	Model    string            `json:"model"`
	Settings []modeltune.Value `json:"settings"`
	// ArgsFromDefaults says the arguments are the engine's, not the model's own.
	ArgsFromDefaults bool `json:"args_from_defaults"`
	// FileError and EngineError say why the model file's values or the program's defaults are missing.
	FileError   string `json:"file_error,omitempty"`
	EngineError string `json:"engine_error,omitempty"`
}

// ValuesHandler reads the model's file and the installed llama-server when it is asked, never when a model starts.
func (h *ModelHandlers) ValuesHandler(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	list := h.runtime.ListModels()
	i := slices.IndexFunc(list, func(m models.ModelConfig) bool { return m.Name == name })
	if i < 0 {
		writeJSONError(w, http.StatusNotFound, "unknown model")
		return
	}
	cfg := list[i]
	if cfg.Provider != "" && cfg.Provider != models.ProviderLocal {
		writeJSONError(w, http.StatusBadRequest, "only a model that runs on this computer has a file and arguments")
		return
	}
	view := modelValuesView{Model: cfg.Name, ArgsFromDefaults: cfg.ArgsFromDefaults}
	file, err := metadata.NewGGUFScanner().FileValues(r.Context(), cfg.Path)
	if err != nil {
		logging.Debug("model file values not read", "model", cfg.Name, "error", err.Error())
		view.FileError = "The model's file could not be read."
	}
	engine, err := h.inspect(r.Context(), h.admin.GetSettings().Local.LlamaServerBinary)
	if err != nil {
		view.EngineError = err.Error()
	}
	view.Settings = modeltune.InForce(cfg, file, engine.Options)
	respondJSON(w, view)
}
