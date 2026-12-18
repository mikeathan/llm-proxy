package stackport

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/platform/metrics"
)

type fakeHost struct{ m metrics.HostMetrics }

func (f fakeHost) Host() metrics.HostMetrics { return f.m }

const gib = 1 << 30

func machine(host metrics.HostMetrics, space func(string) (uint64, uint64, error), same bool) Machine {
	return Machine{
		Source: fakeHost{host}, System: "/", Home: "/home/me", Space: space,
		SameVolume: func(a, b string) bool { return same },
	}
}

func spaces(m map[string][2]uint64) func(string) (uint64, uint64, error) {
	return func(p string) (uint64, uint64, error) {
		if v, ok := m[p]; ok {
			return v[0], v[1], nil
		}
		return 0, 0, errors.New("denied")
	}
}

var known = metrics.HostMetrics{LoadPct: 12.5, MemTotalMB: 1000, MemAvailableMB: 250, CPUKnown: true, MemKnown: true}

func TestMachineGivesNumbersAndTheTwoFixedNames(t *testing.T) {
	got, err := machine(known, spaces(map[string][2]uint64{"/": {16 * gib, 100 * gib}, "/home/me": {150 * gib, 200 * gib}}), false).Now(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !got.HasCPU || got.CPUPercent != 12.5 || !got.HasMemory || got.MemoryPercent != 75 {
		t.Errorf("cpu and memory (used = total - available): %+v", got)
	}
	if len(got.Disks) != 2 || got.Disks[0].Name != stacksdk.MachineDiskSystem || got.Disks[0].UsedPercent != 84 || got.Disks[0].FreeGB != 16 || got.Disks[0].TotalGB != 100 ||
		got.Disks[1].Name != stacksdk.MachineDiskHome || got.Disks[1].UsedPercent != 25 {
		t.Errorf("the two fixed volumes, by name: %+v", got.Disks)
	}
}

func TestMachineLeavesOutWhatItCouldNotRead_NeverZero(t *testing.T) {
	got, err := machine(metrics.HostMetrics{LoadPct: 0, MemTotalMB: 0}, spaces(map[string][2]uint64{"/": {50 * gib, 100 * gib}}), false).Now(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.HasCPU || got.HasMemory || got.CPUPercent != 0 || got.MemoryPercent != 0 {
		t.Errorf("a failed CPU or memory read is unknown, not 0%%: %+v", got)
	}
	if len(got.Disks) != 1 || got.Disks[0].Name != stacksdk.MachineDiskSystem {
		t.Errorf("an unreadable home volume is left out, not reported empty: %+v", got.Disks)
	}
}

func TestMachineReportsOneDiskOnce(t *testing.T) {
	got, _ := machine(known, spaces(map[string][2]uint64{"/": {50 * gib, 100 * gib}, "/home/me": {50 * gib, 100 * gib}}), true).Now(context.Background())
	if len(got.Disks) != 1 || got.Disks[0].Name != stacksdk.MachineDiskSystem {
		t.Errorf("a home on the system volume is the same disk, said once: %+v", got.Disks)
	}
}

func TestMachineWithNothingKnownIsUnavailableInAFixedSentence(t *testing.T) {
	_, err := machine(metrics.HostMetrics{}, spaces(nil), false).Now(context.Background())
	var e *stacksdk.Error
	if !errors.As(err, &e) || e.Code != stacksdk.CodeUnavailable || strings.Contains(e.Message, "/") {
		t.Errorf("want CodeUnavailable with a fixed sentence, got %v", err)
	}
}
