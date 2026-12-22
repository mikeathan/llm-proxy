package modelhub

import (
	"testing"

	"llm-proxy/internal/platform/units"
	"llm-proxy/models"
)

// The sizes are those of unsloth/Qwen3-8B-GGUF, read from the hub on 2026-12-22.
const qwen8B = 8190735360

func qwenFiles() []models.ModelDownloadFile {
	return []models.ModelDownloadFile{
		{Path: "Qwen3-8B-BF16.gguf", SizeBytes: 16388044384},
		{Path: "Qwen3-8B-IQ4_XS.gguf", SizeBytes: 4581287744},
		{Path: "Qwen3-8B-Q2_K.gguf", SizeBytes: 3281733440},
		{Path: "Qwen3-8B-Q4_K_M.gguf", SizeBytes: 5027784512},
	}
}

func byLabel(t *testing.T, choices []Choice, label string) Choice {
	t.Helper()
	for _, c := range choices {
		if c.Label == label {
			return c
		}
	}
	t.Fatalf("no choice is labelled %q in %+v", label, choices)
	return Choice{}
}

func TestBuildChoices(t *testing.T) {
	desktop := Memory{GPUBytes: units.GiB(16), SharedBytes: units.GiB(48)}

	t.Run("quality from bits per parameter, fit from memory, one suggestion", func(t *testing.T) {
		choices := buildChoices(qwenFiles(), qwen8B, desktop)
		for label, want := range map[string]struct {
			quality Quality
			fit     Fit
			rec     bool
		}{
			"Q2_K": {QualityFair, FitGPU, false}, "IQ4_XS": {QualityGood, FitGPU, false},
			"Q4_K_M": {QualityGood, FitGPU, true}, "BF16": {QualityFull, FitShared, false},
		} {
			c := byLabel(t, choices, label)
			if c.Quality != want.quality || c.Fit != want.fit || c.Recommended != want.rec {
				t.Errorf("%s = %s/%s/%v, want %+v", label, c.Quality, c.Fit, c.Recommended, want)
			}
		}
		if choices[0].Label != "Q2_K" {
			t.Errorf("first is %s, want the smallest", choices[0].Label)
		}
	})

	t.Run("nothing is suggested when nothing runs, or the memory or the parameter count is not known", func(t *testing.T) {
		for name, choices := range map[string][]Choice{
			"small computer": buildChoices(qwenFiles(), qwen8B, Memory{SharedBytes: units.GiB(2)}),
			"unknown memory": buildChoices(qwenFiles(), qwen8B, Memory{}),
			"no parameters":  buildChoices(qwenFiles(), 0, desktop),
		} {
			for _, c := range choices {
				if c.Recommended {
					t.Errorf("%s: %s is suggested", name, c.Label)
				}
			}
		}
	})

	t.Run("a split model is one choice, and its parts are in order", func(t *testing.T) {
		choices := buildChoices([]models.ModelDownloadFile{
			{Path: "Q8_0/Big-Q8_0-00002-of-00002.gguf", SizeBytes: 10}, {Path: "Q8_0/Big-Q8_0-00001-of-00002.gguf", SizeBytes: 30},
			{Path: "Big-Q4_K_M.gguf", SizeBytes: 20},
		}, 0, Memory{})
		c := byLabel(t, choices, "Q8_0")
		if len(choices) != 2 || len(c.Files) != 2 || c.SizeBytes != 40 || c.ID != "Q8_0/Big-Q8_0-00001-of-00002.gguf" {
			t.Errorf("choices = %+v", choices)
		}
	})

	t.Run("vision, draft and calibration parts are helpers, whatever their size", func(t *testing.T) {
		choices := buildChoices(append(qwenFiles(),
			models.ModelDownloadFile{Path: "mmproj-F16.gguf", SizeBytes: 900_000_000},
			models.ModelDownloadFile{Path: "mtp-Qwen3-8B-Q4_K_M.gguf", SizeBytes: 400_000_000},
			models.ModelDownloadFile{Path: "imatrix.gguf", SizeBytes: 5_000_000}), qwen8B, desktop)
		for _, label := range []string{"mmproj-F16", "mtp-Qwen3-8B-Q4_K_M", "imatrix"} {
			if c := byLabel(t, choices, label); !c.Helper || c.Quality != "" || c.Recommended {
				t.Errorf("%s = %+v, want a helper", label, c)
			}
		}
		byLabel(t, choices, "Q4_K_M") // helpers do not change the models' short labels
	})

	t.Run("a single file keeps a label", func(t *testing.T) {
		if c := buildChoices([]models.ModelDownloadFile{{Path: "model.gguf", SizeBytes: 1}}, 0, Memory{}); c[0].Label != "model" {
			t.Errorf("label = %q", c[0].Label)
		}
	})
}
