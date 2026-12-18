package stackport

import (
	"context"
	"math"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/platform/metrics"
	"llm-proxy/internal/platform/units"
)

// msgMachineUnavailable is the one sentence a stack is told when nothing about this computer could be read. No path or system error crosses.
const msgMachineUnavailable = "this computer's use could not be read"

// MachineSource is what the port reads: the core's cached host reading (*metrics.MetricsService). It never starts a program and never reads the GPU or
// the process table.
type MachineSource interface {
	Host() metrics.HostMetrics
}

// Machine is the SDK's Machine port over the core's host reading (ADR-0118, amended): CPU and memory in percent, and how full the system disk and the service
// account's home are, under the fixed names "system" and "home". It gives no path, mount, volume label or process name, and it writes and sends nothing.
type Machine struct {
	Source MachineSource
	// System and Home are the two fixed volumes' paths ("/" and the service account's home); Space reads one volume's free and total bytes and SameVolume says
	// whether two paths are on one volume (a home on the system volume is the same disk and is reported once).
	System, Home string
	Space        func(path string) (free, total uint64, err error)
	SameVolume   func(a, b string) bool
}

// Now reads this computer's use. A reading that failed is unknown (its flag is false), never zero. Nothing at all known is CodeUnavailable.
func (m Machine) Now(context.Context) (stacksdk.MachineView, error) {
	host := m.Source.Host()
	var v stacksdk.MachineView
	if host.CPUKnown {
		v.HasCPU, v.CPUPercent = true, round1(host.LoadPct)
	}
	if host.MemKnown && host.MemTotalMB > 0 {
		v.HasMemory, v.MemoryPercent = true, round1((host.MemTotalMB-host.MemAvailableMB)/host.MemTotalMB*100)
	}
	if d, ok := m.disk(stacksdk.MachineDiskSystem, m.System); ok {
		v.Disks = append(v.Disks, d)
	}
	if m.Home != "" && !(m.SameVolume != nil && m.SameVolume(m.System, m.Home)) {
		if d, ok := m.disk(stacksdk.MachineDiskHome, m.Home); ok {
			v.Disks = append(v.Disks, d)
		}
	}
	if !v.HasCPU && !v.HasMemory && len(v.Disks) == 0 {
		return stacksdk.MachineView{}, stacksdk.Errorf(stacksdk.CodeUnavailable, msgMachineUnavailable)
	}
	return v, nil
}

// disk reads one fixed volume; a volume that cannot be read, or has no size, is left out.
func (m Machine) disk(name, path string) (stacksdk.MachineDisk, bool) {
	if m.Space == nil || path == "" {
		return stacksdk.MachineDisk{}, false
	}
	free, total, err := m.Space(path)
	if err != nil || total == 0 {
		return stacksdk.MachineDisk{}, false
	}
	free = min(free, total)
	return stacksdk.MachineDisk{
		Name: name, UsedPercent: round1(float64(total-free) / float64(total) * 100),
		FreeGB: round1(float64(free) / float64(units.GiB(1))), TotalGB: round1(float64(total) / float64(units.GiB(1))),
	}, true
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }
