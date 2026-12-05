package processtool

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"llm-proxy/internal/platform/metrics"
	"llm-proxy/models"
)

func table(n int) metrics.ProcessTable {
	t := metrics.ProcessTable{Machine: metrics.MachineUse{Cores: 8, CPUPercent: 12.5, MemoryPercent: 81}, Unreadable: 2}
	for i := range n {
		t.Processes = append(t.Processes, metrics.ProcessUse{PID: int32(i + 1), Name: fmt.Sprintf("prog-%02d", i), CPUPercent: float64(i), MemoryMB: float64(n - i)})
	}
	return t
}

func TestAnswer(t *testing.T) {
	read := func(n int) Reader {
		return func(context.Context) (metrics.ProcessTable, error) { return table(n), nil }
	}
	got, err := answer(t.Context(), read(30))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"30 processes were read", "the 9 using the most memory", "2 more could not be read", "\"most_memory\"", "prog-00", "prog-29", "\"memory_percent\":81"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, want := range []string{"\"most_memory_by_program\"", "by name", "counted more than once", "same name"} {
		if !strings.Contains(got, want) {
			t.Errorf("the program totals and what they mean are said: missing %q", want)
		}
	}
	if strings.Index(got, "prog-00") > strings.Index(got, "most_cpu") {
		t.Errorf("the most memory comes first in its list")
	}
	// Long names fill the chat's smallest cap (proxy.MaxReturnChars) before ten rows of each list: fewer whole rows are listed, and said.
	long := func(context.Context) (metrics.ProcessTable, error) {
		tb := table(30)
		for i := range tb.Processes {
			tb.Processes[i].Name += strings.Repeat("x", 60)
		}
		return tb, nil
	}
	small, _ := answer(models.WithResultCap(t.Context(), 1), long)
	if strings.Contains(small, "the 10 using") || len(small) > 3000 {
		t.Errorf("a small cap lists fewer whole rows (%d chars): %s", len(small), small[:200])
	}
	if _, err := answer(t.Context(), func(context.Context) (metrics.ProcessTable, error) {
		return metrics.ProcessTable{}, errors.New("denied")
	}); err == nil {
		t.Error("a failed read is an error")
	}
}

func TestModule_OwnChatOnly(t *testing.T) {
	m := Module(nil)
	if !m.Available(t.Context()) || m.Available(models.WithUnattendedRun(t.Context())) {
		t.Error("offered in attended chat, never in an unattended run")
	}
}
