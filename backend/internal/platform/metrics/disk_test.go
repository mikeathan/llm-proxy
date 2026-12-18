package metrics

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/shirou/gopsutil/v3/disk"
)

type fakeVolumes struct {
	parts []disk.PartitionStat
	use   map[string]*disk.UsageStat
}

func (f fakeVolumes) Partitions(context.Context) ([]disk.PartitionStat, error) { return f.parts, nil }
func (f fakeVolumes) Usage(_ context.Context, path string) (*disk.UsageStat, error) {
	if u, ok := f.use[path]; ok {
		return u, nil
	}
	return nil, errors.New("not readable")
}

const gib = 1 << 30

func TestReadVolumes(t *testing.T) {
	src := fakeVolumes{
		parts: []disk.PartitionStat{{Mountpoint: "/", Fstype: "ext4"}, {Mountpoint: "/data", Fstype: "xfs"}, {Mountpoint: "/gone", Fstype: "ext4"}, {Mountpoint: "/empty", Fstype: "ext4"}},
		use: map[string]*disk.UsageStat{
			"/":      {Total: 100 * gib, Free: 16 * gib, Used: 84 * gib},
			"/data":  {Total: 200 * gib, Free: 150 * gib, Used: 50 * gib},
			"/empty": {Total: 0},
		},
	}
	got, err := ReadVolumes(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Volumes) != 2 || got.Unreadable != 2 {
		t.Fatalf("want 2 volumes and 2 unreadable (a failed read and a zero-size volume are skipped), got %+v", got)
	}
	if got.Volumes[0].Mount != "/" || got.Volumes[0].UsedPercent != 84 || got.Volumes[0].FreeGB != 16 || got.Volumes[0].TotalGB != 100 {
		t.Errorf("the fullest volume comes first with its numbers: %+v", got.Volumes[0])
	}
}

func TestReadVolumesBounded(t *testing.T) {
	src := fakeVolumes{use: map[string]*disk.UsageStat{}}
	for i := range MaxVolumes + 5 {
		mount := fmt.Sprintf("/m%02d", i)
		src.parts = append(src.parts, disk.PartitionStat{Mountpoint: mount, Fstype: "ext4"})
		src.use[mount] = &disk.UsageStat{Total: 10 * gib, Free: 5 * gib, Used: 5 * gib}
	}
	got, err := ReadVolumes(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Volumes) != MaxVolumes || got.Left != 5 {
		t.Errorf("the list is bounded and the count left out is stated: %d listed, %d left", len(got.Volumes), got.Left)
	}
}

func TestReadVolumesNoPartitions(t *testing.T) {
	if _, err := ReadVolumes(t.Context(), failingVolumes{}); err == nil {
		t.Error("a failed mount list is an error, never an empty answer")
	}
}

type failingVolumes struct{ fakeVolumes }

func (failingVolumes) Partitions(context.Context) ([]disk.PartitionStat, error) {
	return nil, errors.New("no mounts")
}
