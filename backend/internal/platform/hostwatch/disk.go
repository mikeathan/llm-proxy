package hostwatch

import "syscall"

// Levels of DiskLow.
const (
	DiskLow      = 1 // under 10% free and under 50 GiB free
	DiskCritical = 2 // under 3% free or under 2 GiB free
)

const (
	lowFraction      = 10 // percent
	lowBytes         = 50 << 30
	criticalFraction = 3
	criticalBytes    = 2 << 30
)

// DiskPaths are the folders whose volume's free space is checked: the system disk and the one holding the service account's home (where the
// program's data and, by default, the model files live). The network audit and the Machine port read these two and no others.
func DiskPaths(home string) []string {
	if home == "" {
		return []string{"/"}
	}
	return []string{"/", home}
}

// SameVolume says whether two paths are on one volume (the same device); a path that cannot be read is not the same as anything.
func SameVolume(a, b string) bool {
	var sa, sb syscall.Stat_t
	if syscall.Stat(a, &sa) != nil || syscall.Stat(b, &sb) != nil {
		return false
	}
	return uint64(sa.Dev) == uint64(sb.Dev) //nolint:gosec // a device number is never negative
}

// DiskLevel judges one volume (0, DiskLow or DiskCritical). A large volume is not a finding for being at 9%: the free bytes must be low too.
func DiskLevel(free, total uint64) int {
	if total == 0 {
		return 0
	}
	pct := free * 100 / total
	switch {
	case pct < criticalFraction || free < criticalBytes:
		return DiskCritical
	case pct < lowFraction && free < lowBytes:
		return DiskLow
	}
	return 0
}

// diskLow returns the worst level over the configured volumes. It reads each volume's size and free space only: no file name,
// no content. A volume that cannot be read is counted, never reported as full.
func (h Hardener) diskLow(out *Hardening) {
	space := h.Space
	if space == nil {
		space = VolumeSpace
	}
	for _, p := range h.DiskPaths {
		free, total, err := space(p)
		if err != nil {
			out.Unreadable++
			continue
		}
		out.DiskLow = max(out.DiskLow, DiskLevel(free, total))
	}
}

// VolumeSpace is the free space (what an ordinary account may use) and the size of the volume holding path.
func VolumeSpace(path string) (free, total uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	size := uint64(st.Bsize) //nolint:gosec // a block size is never negative
	return uint64(st.Bavail) * size, uint64(st.Blocks) * size, nil
}
