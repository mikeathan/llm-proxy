package app

import (
	"errors"
	"testing"

	"llm-proxy/internal/core/modelhub"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/metrics"
	"llm-proxy/internal/platform/units"
	"llm-proxy/models"
)

func TestModelMemory(t *testing.T) {
	snap := metrics.MetricsSnapshot{HostMetrics: metrics.HostMetrics{MemKnown: true, MemTotalMB: 40 * 1024}, GPUMemoryTotalMB: 16 * 1024}
	if m := modelMemory(snap, false); m.GPUBytes != units.GiB(16) || m.SharedBytes != units.GiB(50) {
		t.Errorf("a graphics card beside the main memory = %+v, want 16 and 16 + 34 GiB", m)
	}
	if m := modelMemory(snap, true); m.GPUBytes != units.GiB(30) || m.SharedBytes != units.GiB(34) {
		t.Errorf("one memory for both = %+v, want 30 and 34 GiB, never the sum of two", m)
	}
	if m := modelMemory(metrics.MetricsSnapshot{}, false); m != (modelhub.Memory{}) {
		t.Errorf("no reading = %+v, want unknown", m)
	}
}

func TestHubError(t *testing.T) {
	var status *modelhub.StatusError
	if err := hubError(&tools.StatusError{Code: 401}); !errors.As(err, &status) || status.Code != 401 {
		t.Errorf("status = %v", err)
	}
	for _, in := range []error{tools.ErrNetworkDisabled, tools.ErrInternetBlocked, tools.ErrGuardRefused} {
		if err := hubError(in); !errors.Is(err, modelhub.ErrBlocked) {
			t.Errorf("%v = %v, want ErrBlocked", in, err)
		}
	}
	if hubError(nil) != nil {
		t.Error("nil became an error")
	}
}

func TestModelFileInUse(t *testing.T) {
	list := []models.ModelConfig{{Name: "a", Path: "/m/a.gguf", Args: []string{"--mmproj", "/m/mm.gguf"}}, {Name: "b", Filename: "b.gguf"}}
	for path, want := range map[string]bool{"/m/a.gguf": true, "/m/mm.gguf": true, "/m/b.gguf": true, "/m/c.gguf": false} {
		if got := modelFileInUse(list, path); got != want {
			t.Errorf("%s in use = %v, want %v", path, got, want)
		}
	}
}
