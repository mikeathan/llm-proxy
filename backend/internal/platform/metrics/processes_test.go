package metrics

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeProcs is a process table whose CPU times move by step between the first and second read.
type fakeProcs struct {
	names map[int32]string
	rss   map[int32]uint64
	cpu   map[int32][]float64 // seconds at the first and second read; a missing second read means it ended
	reads map[int32]int
	mcpu  []MachineCPU
	mi    int
}

func (f *fakeProcs) PIDs(context.Context) ([]int32, error) {
	return []int32{1, 2, 3, 4}, nil
}
func (f *fakeProcs) CPUSeconds(_ context.Context, pid int32) (float64, error) {
	s, ok := f.cpu[pid]
	n := f.reads[pid]
	f.reads[pid]++
	if !ok || n >= len(s) {
		return 0, errors.New("gone")
	}
	return s[n], nil
}
func (f *fakeProcs) Detail(_ context.Context, pid int32) (string, uint64, error) {
	return f.names[pid], f.rss[pid], nil
}
func (f *fakeProcs) CPU(context.Context) (MachineCPU, error) {
	c := f.mcpu[min(f.mi, len(f.mcpu)-1)]
	f.mi++
	return c, nil
}
func (f *fakeProcs) Memory(context.Context) (MachineMemory, error) {
	return MachineMemory{Total: 8 << 30, Used: 6 << 30, SwapUsed: 1 << 30}, nil
}

func TestReadProcessTable(t *testing.T) {
	f := &fakeProcs{
		names: map[int32]string{1: "llama-server", 2: "firefox\x1b[31m", 3: "sshd", 4: "gone"},
		rss:   map[int32]uint64{1: 4 << 30, 2: 1 << 30, 3: 8 << 20},
		cpu:   map[int32][]float64{1: {10, 10.5}, 2: {5, 5.02}, 3: {1, 1}, 4: {2}},
		reads: map[int32]int{},
		mcpu:  []MachineCPU{{Busy: 100, Total: 1000, Cores: 4}, {Busy: 102, Total: 1004, Cores: 4}},
	}
	got, err := ReadProcessTable(t.Context(), f, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Processes) != 3 || got.Unreadable != 1 {
		t.Fatalf("a process that ended is counted, not listed: %+v", got)
	}
	m := got.Machine
	if m.CPUPercent != 50 || m.Cores != 4 || m.MemoryPercent != 75 || m.MemoryTotalMB != 8192 || m.SwapUsedMB != 1024 {
		t.Errorf("machine = %+v", m)
	}
	top := TopBy(got.Processes, 2, func(p ProcessUse) float64 { return p.MemoryMB })
	if top[0].Name != "llama-server" || top[0].MemoryMB != 4096 || top[1].Name != "firefox[31m" || len(top) != 2 {
		t.Errorf("most memory first, control characters dropped: %+v", top)
	}
	if busy := TopBy(got.Processes, 1, func(p ProcessUse) float64 { return p.CPUPercent }); busy[0].PID != 1 || busy[0].CPUPercent < 100 {
		t.Errorf("CPU is the change over the window, per core: %+v", busy)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f.reads, f.mi = map[int32]int{}, 0
	if _, err := ReadProcessTable(ctx, f, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("the wait ends with the context: %v", err)
	}
}

func TestProcessSource_ReadsThisComputer(t *testing.T) {
	got, err := ReadProcessTable(t.Context(), NewProcessSource(), 50*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Processes) == 0 || got.Machine.MemoryTotalMB <= 0 || got.Machine.Cores <= 0 {
		t.Errorf("this computer has processes, memory and cores: %d processes, %+v", len(got.Processes), got.Machine)
	}
}

func TestByProgram(t *testing.T) {
	ps := []ProcessUse{
		{PID: 1, Name: "chrome", MemoryMB: 300, CPUPercent: 5},
		{PID: 2, Name: "chrome", MemoryMB: 250.5, CPUPercent: 7},
		{PID: 3, Name: "chrome", MemoryMB: 200, CPUPercent: 1},
		{PID: 4, Name: "llama-server", MemoryMB: 600, CPUPercent: 90},
		{PID: 5, Name: "(no name)", MemoryMB: 10},
	}
	got := ByProgram(ps)
	if len(got) != 3 || got[0].Name != "chrome" || got[0].Processes != 3 || got[0].MemoryMB != 750.5 || got[0].CPUPercent != 13 {
		t.Fatalf("one entry per name, summed, most memory first (many small processes beat one larger): %+v", got)
	}
	if got[1].Name != "llama-server" || got[2].Name != "(no name)" || got[2].Processes != 1 {
		t.Errorf("order and singletons: %+v", got)
	}
	tie := ByProgram([]ProcessUse{{PID: 9, Name: "b", MemoryMB: 5}, {PID: 2, Name: "a", MemoryMB: 5}})
	if tie[0].Name != "a" {
		t.Errorf("ties go to the name that sorts first: %+v", tie)
	}
	if ByProgram(nil) != nil && len(ByProgram(nil)) != 0 {
		t.Error("nothing in, nothing out")
	}
}
