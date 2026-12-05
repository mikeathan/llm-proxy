package metrics

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/process"
)

// The process table: what each process on this computer uses, for the assistant's top_processes tool. Unlike the footprint it walks the whole
// table, so it is read only when that tool is called, never on a poll. CPU is the change between two reads ProcessWindow apart, like top. A
// process is kept by its short name only, never its command line: arguments carry keys and tokens, and the answer goes to a model.

// ProcessWindow is the time between the two reads that CPU use is measured over.
const ProcessWindow = time.Second

// maxProcessName bounds a process name kept; a name is the program's own text.
const maxProcessName = 64

// ProcessUse is one process: its id, short name, CPU (percent of one core, like top) and resident memory.
type ProcessUse struct {
	PID        int32   `json:"pid"`
	Name       string  `json:"name"`
	CPUPercent float64 `json:"cpu_percent"`
	MemoryMB   float64 `json:"memory_mb"`
}

// MachineUse is the whole computer: CPU busy across all cores, and memory and swap in use.
type MachineUse struct {
	CPUPercent    float64 `json:"cpu_percent"`
	Cores         int     `json:"cores"`
	MemoryTotalMB float64 `json:"memory_total_mb"`
	MemoryUsedMB  float64 `json:"memory_used_mb"`
	MemoryPercent float64 `json:"memory_percent"`
	SwapUsedMB    float64 `json:"swap_used_mb"`
}

// ProcessTable is one reading of the computer and its processes. Unreadable counts processes that ended between the reads or that this
// service may not read.
type ProcessTable struct {
	Machine    MachineUse
	Processes  []ProcessUse
	Unreadable int
}

// MachineMemory is the computer's memory, in bytes.
type MachineMemory struct {
	Total, Used, SwapUsed uint64
}

// MachineCPU is the computer's cumulative CPU time, in seconds across all cores.
type MachineCPU struct {
	Busy, Total float64
	Cores       int
}

// ProcessSource reads the raw figures: the operating system in production (NewProcessSource), a fake in tests.
type ProcessSource interface {
	PIDs(ctx context.Context) ([]int32, error)
	// CPUSeconds is a process's cumulative CPU time (user and system).
	CPUSeconds(ctx context.Context, pid int32) (float64, error)
	// Detail is a process's short name and resident memory in bytes.
	Detail(ctx context.Context, pid int32) (string, uint64, error)
	CPU(ctx context.Context) (MachineCPU, error)
	Memory(ctx context.Context) (MachineMemory, error)
}

// ReadProcessTable reads every process twice, window apart, and returns what each used in between. It waits out window or ctx.
func ReadProcessTable(ctx context.Context, src ProcessSource, window time.Duration) (ProcessTable, error) {
	pids, err := src.PIDs(ctx)
	if err != nil {
		return ProcessTable{}, err
	}
	cpu0, err := src.CPU(ctx)
	if err != nil {
		return ProcessTable{}, err
	}
	before := make(map[int32]float64, len(pids))
	for _, pid := range pids {
		if s, err := src.CPUSeconds(ctx, pid); err == nil {
			before[pid] = s
		}
	}
	start := time.Now()
	select {
	case <-ctx.Done():
		return ProcessTable{}, ctx.Err()
	case <-time.After(window):
	}
	wall := time.Since(start).Seconds()
	table, err := machine(ctx, src, cpu0)
	if err != nil {
		return ProcessTable{}, err
	}
	for _, pid := range pids {
		use, ok := after(ctx, src, pid, before, wall)
		if !ok {
			table.Unreadable++
			continue
		}
		table.Processes = append(table.Processes, use)
	}
	return table, nil
}

// after is one process's use over the window; false when it could not be read either time.
func after(ctx context.Context, src ProcessSource, pid int32, before map[int32]float64, wall float64) (ProcessUse, bool) {
	s0, ok := before[pid]
	if !ok {
		return ProcessUse{}, false
	}
	s1, err := src.CPUSeconds(ctx, pid)
	if err != nil {
		return ProcessUse{}, false
	}
	name, rss, err := src.Detail(ctx, pid)
	if err != nil {
		return ProcessUse{}, false
	}
	return ProcessUse{PID: pid, Name: cleanName(name), CPUPercent: round1(max(s1-s0, 0) / wall * percent), MemoryMB: round1(float64(rss) / bytesPerMB)}, true
}

func machine(ctx context.Context, src ProcessSource, cpu0 MachineCPU) (ProcessTable, error) {
	cpu1, err := src.CPU(ctx)
	if err != nil {
		return ProcessTable{}, err
	}
	m, err := src.Memory(ctx)
	if err != nil {
		return ProcessTable{}, err
	}
	use := MachineUse{Cores: cpu1.Cores, MemoryTotalMB: round1(float64(m.Total) / bytesPerMB), MemoryUsedMB: round1(float64(m.Used) / bytesPerMB),
		SwapUsedMB: round1(float64(m.SwapUsed) / bytesPerMB)}
	if total := cpu1.Total - cpu0.Total; total > 0 {
		use.CPUPercent = round1(max(cpu1.Busy-cpu0.Busy, 0) / total * percent)
	}
	if m.Total > 0 {
		use.MemoryPercent = round1(float64(m.Used) / float64(m.Total) * percent)
	}
	return ProcessTable{Machine: use}, nil
}

const percent = 100

func round1(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

// cleanName keeps a printable, bounded name: a process names itself, so its name is text from outside.
func cleanName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if r := []rune(name); len(r) > maxProcessName {
		name = string(r[:maxProcessName])
	}
	if name == "" {
		return "(no name)"
	}
	return name
}

// TopBy is the n processes that use the most of what key returns, most first; ties go to the lower id.
func TopBy(ps []ProcessUse, n int, key func(ProcessUse) float64) []ProcessUse {
	sorted := slices.Clone(ps)
	slices.SortFunc(sorted, func(a, b ProcessUse) int {
		if ka, kb := key(a), key(b); ka != kb {
			if ka > kb {
				return -1
			}
			return 1
		}
		return int(a.PID - b.PID)
	})
	return sorted[:min(n, len(sorted))]
}

// ProgramUse is every process of one name added together: how many there are and what they use between them. A program that runs as many
// small processes (a browser and its helpers) can use more than any one of them shows.
type ProgramUse struct {
	Name       string  `json:"name"`
	Processes  int     `json:"processes"`
	CPUPercent float64 `json:"cpu_percent"`
	MemoryMB   float64 `json:"memory_mb"`
}

// ByProgram adds the processes that share a name, most memory first; ties go to the name that sorts first. Different programs that share
// a name are added together, and memory the processes share is counted once for each of them, so a total can read high.
func ByProgram(ps []ProcessUse) []ProgramUse {
	at := map[string]int{} // index into out: a pointer would dangle when append moves the slice
	var out []ProgramUse
	for _, p := range ps {
		i, ok := at[p.Name]
		if !ok {
			i = len(out)
			at[p.Name] = i
			out = append(out, ProgramUse{Name: p.Name})
		}
		out[i].Processes++
		out[i].CPUPercent += p.CPUPercent
		out[i].MemoryMB += p.MemoryMB
	}
	for i := range out {
		out[i].CPUPercent, out[i].MemoryMB = round1(out[i].CPUPercent), round1(out[i].MemoryMB)
	}
	slices.SortFunc(out, func(a, b ProgramUse) int {
		if a.MemoryMB != b.MemoryMB {
			if a.MemoryMB > b.MemoryMB {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

// psutilSource reads the operating system through gopsutil.
type psutilSource struct{}

// NewProcessSource returns the source that reads this computer.
func NewProcessSource() ProcessSource { return psutilSource{} }

func (psutilSource) PIDs(ctx context.Context) ([]int32, error) { return process.PidsWithContext(ctx) }

func (psutilSource) CPUSeconds(ctx context.Context, pid int32) (float64, error) {
	t, err := (&process.Process{Pid: pid}).TimesWithContext(ctx)
	if err != nil {
		return 0, err
	}
	return t.User + t.System, nil
}

func (psutilSource) Detail(ctx context.Context, pid int32) (string, uint64, error) {
	p := &process.Process{Pid: pid}
	mi, err := p.MemoryInfoWithContext(ctx)
	if err != nil {
		return "", 0, err
	}
	name, err := p.NameWithContext(ctx)
	if err != nil {
		return "", 0, err
	}
	return name, mi.RSS, nil
}

var errNoCPUTimes = errors.New("the computer reported no CPU times")

func (psutilSource) CPU(ctx context.Context) (MachineCPU, error) {
	ts, err := cpu.TimesWithContext(ctx, false)
	if err != nil {
		return MachineCPU{}, err
	}
	if len(ts) == 0 {
		return MachineCPU{}, errNoCPUTimes
	}
	t := ts[0]
	idle := t.Idle + t.Iowait
	total := t.User + t.System + t.Nice + t.Irq + t.Softirq + t.Steal + idle
	cores, _ := cpu.CountsWithContext(ctx, true)
	return MachineCPU{Busy: total - idle, Total: total, Cores: cores}, nil
}

func (psutilSource) Memory(ctx context.Context) (MachineMemory, error) {
	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return MachineMemory{}, err
	}
	out := MachineMemory{Total: vm.Total, Used: vm.Total - vm.Available}
	if sw, err := mem.SwapMemoryWithContext(ctx); err == nil {
		out.SwapUsed = sw.Used
	}
	return out, nil
}
