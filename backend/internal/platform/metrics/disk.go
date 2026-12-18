package metrics

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/shirou/gopsutil/v3/disk"

	"llm-proxy/internal/platform/units"
)

// The volume table: how full each mounted volume of this computer is, for the assistant's disk_usage tool and for automation rules that watch
// a disk. It reads only the mount list and each volume's size counters (statfs): no file name, no folder, nothing of what is stored.

// MaxVolumes bounds the volumes listed; the count left out is stated, so a long mount list never fills a small window.
const MaxVolumes = 16

// VolumeUse is one mounted volume: where it is mounted, its file system, its size and free space in GB, and how full it is in percent.
type VolumeUse struct {
	Mount       string  `json:"mount"`
	Filesystem  string  `json:"filesystem"`
	TotalGB     float64 `json:"total_gb"`
	FreeGB      float64 `json:"free_gb"`
	UsedPercent float64 `json:"used_percent"`
}

// VolumeTable is the listed volumes (fullest first), how many more were left out for the bound, and how many could not be read.
type VolumeTable struct {
	Volumes    []VolumeUse
	Left       int
	Unreadable int
}

// VolumeSource is the two reads the table needs; the real one is gopsutil (Linux and macOS), a test gives its own.
type VolumeSource interface {
	Partitions(ctx context.Context) ([]disk.PartitionStat, error)
	Usage(ctx context.Context, path string) (*disk.UsageStat, error)
}

// SystemVolumes is the real source: physical volumes only (not /proc, tmpfs or other pseudo file systems).
type SystemVolumes struct{}

// Partitions lists the mounted physical volumes.
func (SystemVolumes) Partitions(ctx context.Context) ([]disk.PartitionStat, error) {
	return disk.PartitionsWithContext(ctx, false)
}

// Usage reads one volume's counters.
func (SystemVolumes) Usage(ctx context.Context, path string) (*disk.UsageStat, error) {
	return disk.UsageWithContext(ctx, path)
}

// ReadVolumes takes one reading of every mounted volume. A failed mount list is an error, never an empty answer; a volume that cannot be
// read, or has no size, is counted in Unreadable and left out.
func ReadVolumes(ctx context.Context, src VolumeSource) (VolumeTable, error) {
	parts, err := src.Partitions(ctx)
	if err != nil {
		return VolumeTable{}, fmt.Errorf("failed to list the mounted volumes: %w", err)
	}
	var table VolumeTable
	for _, p := range parts {
		use, err := src.Usage(ctx, p.Mountpoint)
		if err != nil || use == nil || use.Total == 0 {
			table.Unreadable++
			continue
		}
		table.Volumes = append(table.Volumes, VolumeUse{
			Mount: p.Mountpoint, Filesystem: p.Fstype,
			TotalGB: gb(use.Total), FreeGB: gb(use.Free),
			UsedPercent: math.Round(float64(use.Total-min(use.Free, use.Total))/float64(use.Total)*100*10) / 10,
		})
	}
	slices.SortStableFunc(table.Volumes, func(a, b VolumeUse) int {
		if a.UsedPercent == b.UsedPercent {
			return 0
		}
		if a.UsedPercent > b.UsedPercent {
			return -1
		}
		return 1
	})
	if len(table.Volumes) > MaxVolumes {
		table.Left = len(table.Volumes) - MaxVolumes
		table.Volumes = table.Volumes[:MaxVolumes]
	}
	return table, nil
}

// gb is bytes in GB (binary, one place), to one decimal.
func gb(b uint64) float64 {
	return math.Round(float64(b)/float64(units.GiB(1))*10) / 10
}
