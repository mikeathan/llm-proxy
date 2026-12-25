//go:build !darwin

package isolationtest

import (
	"os"
	"path/filepath"
	"strconv"
)

// processStart reads the environment another program was started with.
func processStart(pid int) ([]byte, error) {
	return os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "environ"))
}
