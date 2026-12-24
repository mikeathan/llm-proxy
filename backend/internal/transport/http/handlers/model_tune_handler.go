package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"llm-proxy/internal/core/modeltune"
	"llm-proxy/models"
)

// ModelTuner is the tune of local models.
type ModelTuner interface {
	Start(ctx context.Context, name string, wish modeltune.Wish) (models.ModelTune, error)
	Stop(name string) error
	Of(name string) (*models.ModelTune, []models.TuneMeasurement)
	Now(ctx context.Context, name string) (modeltune.Now, error)
}

// ModelTuneHandlers serves /admin/api/models/tune. A tune suggests; saving its arguments is the model editor's own PUT.
type ModelTuneHandlers struct{ tuner ModelTuner }

func NewModelTuneHandlers(tuner ModelTuner) *ModelTuneHandlers {
	return &ModelTuneHandlers{tuner: tuner}
}

type tuneMeasurementView struct {
	models.TuneMeasurement
	// Outdated: it was made with another model file, computer, llama.cpp build or environment than there is now.
	Outdated bool `json:"outdated"`
}

type modelTuneView struct {
	// Tune is the model's last one, null when there was none.
	Tune         *models.ModelTune     `json:"tune"`
	Measurements []tuneMeasurementView `json:"measurements"`
	// Args are what the saved model starts with now.
	Args     []string `json:"args"`
	Computer string   `json:"computer,omitempty"`
	Build    string   `json:"build,omitempty"`
	// Error says why the model cannot be tuned now.
	Error               string `json:"error,omitempty"`
	QuickLimitMinutes   int    `json:"quick_limit_minutes"`
	DefaultLimitMinutes int    `json:"default_limit_minutes"`
	MinLimitMinutes     int    `json:"min_limit_minutes"`
	MaxLimitMinutes     int    `json:"max_limit_minutes"`
	DefaultKeepFreeMB   int    `json:"default_keep_free_mb"`
}

// Get answers with the last tune of the model named in ?name= and everything measured of it.
func (h *ModelTuneHandlers) Get(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	now, err := h.tuner.Now(r.Context(), name)
	if errors.Is(err, modeltune.ErrNotLocal) {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	view := modelTuneView{
		Args: append([]string{}, now.Args...), Computer: now.Subject.Computer, Build: now.Subject.Build, Measurements: []tuneMeasurementView{},
		QuickLimitMinutes: modeltune.QuickLimitMinutes, DefaultLimitMinutes: modeltune.DefaultLimitMinutes, MinLimitMinutes: modeltune.MinLimitMinutes, MaxLimitMinutes: modeltune.MaxLimitMinutes,
		DefaultKeepFreeMB: modeltune.DefaultKeepFreeMB,
	}
	if err != nil {
		view.Error = err.Error()
	}
	tune, measured := h.tuner.Of(name)
	view.Tune = tune
	for _, m := range measured {
		view.Measurements = append(view.Measurements, tuneMeasurementView{TuneMeasurement: m, Outdated: !m.Subject.Equal(now.Subject)})
	}
	respondJSON(w, view)
}

// Start begins a tune: {"name", "kind": "quick" or "full", "limit_minutes", "keep_free_mb", "again"}. The limit is for a full one; without it, and
// without keep_free_mb (0 is no limit), the usual one holds. again measures everything once more.
func (h *ModelTuneHandlers) Start(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name         string          `json:"name"`
		Kind         models.TuneKind `json:"kind"`
		LimitMinutes int             `json:"limit_minutes"`
		KeepFreeMB   *int            `json:"keep_free_mb"`
		Again        bool            `json:"again"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "the request is not valid JSON")
		return
	}
	tune, err := h.tuner.Start(r.Context(), body.Name, modeltune.Wish{Kind: body.Kind, LimitMinutes: body.LimitMinutes, KeepFreeMB: body.KeepFreeMB, Again: body.Again})
	switch {
	case err == nil:
		respondJSON(w, tune)
	case errors.Is(err, modeltune.ErrNotLocal):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, modeltune.ErrLimit), errors.Is(err, modeltune.ErrKind), errors.Is(err, modeltune.ErrKeepFree):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default: // it runs already, or the file or llama-server cannot be read
		writeJSONError(w, http.StatusConflict, err.Error())
	}
}

// Stop ends the tune of the model named in ?name=; what was measured is kept.
func (h *ModelTuneHandlers) Stop(w http.ResponseWriter, r *http.Request) {
	if err := h.tuner.Stop(r.URL.Query().Get("name")); err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	respondJSON(w, map[string]bool{"stopped": true})
}
