//go:build !darwin

package isolationtest

import (
	"os"
	"path/filepath"
	"strconv"
)

// processArgs reads another program's arguments.
func processArgs(pid int) ([]byte, error) {
	return os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
}
