package persistence

import (
	"testing"
	"time"

	"llm-proxy/models"
)

func TestNetworkMonitorStore_KeepsWhatItWasGivenUntilDeleted(t *testing.T) {
	s := NewNetworkMonitorStore(t.TempDir())
	if m, err := s.Read(); err != nil || len(m.Parts) != 0 {
		t.Fatalf("missing file: %+v, %v", m, err)
	}
	good := time.Date(2026, 12, 13, 9, 24, 0, 0, time.UTC)
	if err := s.Write(models.MonitorMemory{Parts: map[string]models.MonitorPartMemory{"router_log": {Good: good, Stopped: true, Told: true}}}); err != nil {
		t.Fatal(err)
	}
	if m, err := s.Read(); err != nil || !m.Parts["router_log"].Good.Equal(good) || !m.Parts["router_log"].Told {
		t.Fatalf("read back %+v, %v", m, err)
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.Read(); len(m.Parts) != 0 {
		t.Fatal("still there after the reset")
	}
}
