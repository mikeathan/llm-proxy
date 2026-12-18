package disktool

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/platform/metrics"
	"llm-proxy/models"
)

func reader(table metrics.VolumeTable, err error) Reader {
	return func(context.Context) (metrics.VolumeTable, error) { return table, err }
}

func TestAnswer(t *testing.T) {
	table := metrics.VolumeTable{
		Volumes:    []metrics.VolumeUse{{Mount: "/", Filesystem: "ext4", TotalGB: 100, FreeGB: 16, UsedPercent: 84}, {Mount: "/data", Filesystem: "xfs", TotalGB: 200, FreeGB: 150, UsedPercent: 25}},
		Left:       3,
		Unreadable: 1,
	}
	got, err := answer(t.Context(), reader(table, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"disk_usage:", "\"used_percent\":84", "\"mount\":\"/data\"", "3 more volumes were left out", "1 could not be read", "percent of the volume that is in use"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Index(got, "\"/\"") > strings.Index(got, "/data") {
		t.Errorf("the fullest volume comes first")
	}
}

func TestAnswerErrors(t *testing.T) {
	if _, err := answer(t.Context(), reader(metrics.VolumeTable{}, errors.New("denied"))); err == nil {
		t.Error("a failed read is an error")
	}
	got, err := answer(t.Context(), reader(metrics.VolumeTable{}, nil))
	if err != nil || !strings.Contains(got, "no volume could be read") {
		t.Errorf("no volumes is said, never a quiet disk: %v %q", err, got)
	}
}

func TestModule_OwnChatOnly(t *testing.T) {
	m := Module(nil)
	if !m.Available(t.Context()) || m.Available(models.WithUnattendedRun(t.Context())) {
		t.Error("offered in attended chat, never in an unattended run: a full-disk alert is a value watch, not a model's call")
	}
	if m.Available(models.WithOriginConnector(t.Context(), "telegram")) {
		t.Error("not offered in a connector chat")
	}
}
