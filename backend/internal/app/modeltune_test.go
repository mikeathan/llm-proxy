package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"llm-proxy/internal/core/llm"
	"llm-proxy/internal/platform/metrics"
	"llm-proxy/models"
)

func TestTuneSlot(t *testing.T) {
	now := time.Now()
	loaded := func(lastUsed time.Duration) *llm.ActiveModelInfo {
		return &llm.ActiveModelInfo{Name: "qwen", Port: 1, Started: now.Add(-time.Hour), LastUsed: now.Add(-lastUsed)}
	}
	for _, tc := range []struct {
		name             string
		free             bool
		active           *llm.ActiveModelInfo
		answering, known bool
		usedAt           time.Duration
		quiet            bool
		want             string // why there is no hold, "" for a hold
	}{
		{"nothing is loaded", true, nil, false, false, time.Second, false, ""},
		{"somebody has the lane", false, nil, false, false, time.Hour, false, "A model is in use. The tune goes on when it is free."},
		{"the owner starts it over a model that is loaded", true, loaded(time.Second), false, true, time.Second, false, ""},
		{"a stack's question outside the lane", true, loaded(time.Hour), true, true, time.Hour, false, "qwen is in use. The tune goes on when it is free."},
		{"the same after giving way", true, loaded(time.Hour), true, true, time.Hour, true, "qwen is in use. The tune goes on 5 minutes after the last use of a model."},
		{"after giving way, between two messages", true, loaded(time.Minute), false, true, time.Hour, true, "qwen was used a moment ago. The tune goes on in about 4 minutes, unless a model is used before."},
		{"nearly over", true, loaded(backgroundQuiet - 10*time.Second), false, true, time.Hour, true, "qwen was used a moment ago. The tune goes on in about a minute, unless a model is used before."},
		{"after giving way, when the chat is long over", true, loaded(backgroundQuiet), false, true, time.Hour, true, ""},
		{"after a restart", true, nil, false, false, 90 * time.Second, true, "A model was used a moment ago. The tune goes on in about 4 minutes, unless a model is used before."},
		{"a server that does not say, used just now", true, loaded(time.Minute), false, false, time.Hour, false, "qwen was used a moment ago. The tune goes on in about 4 minutes, unless a model is used before."},
		{"a server that does not say, unused for long", true, loaded(time.Hour), false, false, time.Hour, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			released := false
			slot := &tuneSlot{
				claim:     func() (context.Context, func(), bool) { return t.Context(), func() { released = true }, tc.free },
				active:    func() *llm.ActiveModelInfo { return tc.active },
				answering: func(context.Context, string, int) (bool, bool) { return tc.answering, tc.known },
				now:       func() time.Time { return now },
				usedAt:    now.Add(-tc.usedAt),
			}
			hold, why := slot.take(tc.quiet)
			if why != tc.want || (hold == nil) != (tc.want != "") {
				t.Fatalf("take = %v, %q; want %q", hold, why, tc.want)
			}
			if tc.free && released != (hold == nil) {
				t.Errorf("released = %v", released)
			}
		})
	}
}

func TestRoomForModel(t *testing.T) {
	host := metrics.HostMetrics{MemKnown: true, MemTotalMB: 1000, MemAvailableMB: 800}
	for _, tc := range []struct {
		name   string
		in     metrics.MetricsSnapshot
		wantMB int64
	}{
		{"the main memory less the share kept", metrics.MetricsSnapshot{HostMetrics: host}, 650},
		{"what a card borrows from the main memory is not counted twice",
			metrics.MetricsSnapshot{HostMetrics: host, GPU: &metrics.GPUMetrics{MemoryTotalMB: 500, MemoryUsedMB: 700, GttUsedMB: 600}}, 1050},
		{"an old reading of the card", metrics.MetricsSnapshot{HostMetrics: host, GPUStale: true, GPU: &metrics.GPUMetrics{MemoryTotalMB: 500}}, 650},
		{"a full computer", metrics.MetricsSnapshot{HostMetrics: metrics.HostMetrics{MemKnown: true, MemTotalMB: 1000, MemAvailableMB: 100}}, 0},
	} {
		if got, err := roomForModel(tc.in); err != nil || got != tc.wantMB*bytesPerMB {
			t.Errorf("%s: %d MB, %v; want %d", tc.name, got/bytesPerMB, err, tc.wantMB)
		}
	}
	if _, err := roomForModel(metrics.MetricsSnapshot{}); err == nil {
		t.Error("an unknown memory must stop a tune, not pass for a full or an empty one")
	}
}

func TestTuneSubject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.gguf")
	if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	of := func(build string, env map[string]string) models.TuneSubject {
		t.Helper()
		s, err := tuneSubject(models.ModelConfig{Path: path, Environment: env}, build, metrics.HostMetrics{Cores: 8, MemTotalMB: 32000})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := of("b1", map[string]string{"HF_TOKEN": "hunter2"})
	if !first.Equal(of("b1", map[string]string{"HF_TOKEN": "hunter2"})) {
		t.Error("the same file, computer, build and environment differ")
	}
	if first.Equal(of("b2", map[string]string{"HF_TOKEN": "hunter2"})) || first.Equal(of("b1", nil)) {
		t.Error("another build or environment passes for the same")
	}
	if err := os.WriteFile(path, []byte("another"), 0o600); err != nil {
		t.Fatal(err)
	}
	if first.Equal(of("b1", map[string]string{"HF_TOKEN": "hunter2"})) {
		t.Error("another file under the same name passes for the same")
	}
}
