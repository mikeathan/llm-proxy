//go:build darwin

package isolationtest

import (
	"errors"

	"golang.org/x/sys/unix"
)

// processStart reads what another program was started with, its environment included, in both ways macOS gives it.
func processStart(pid int) ([]byte, error) {
	newer, err1 := unix.SysctlRaw("kern.procargs2", pid)
	older, err2 := unix.SysctlRaw("kern.procargs", pid)
	if len(newer)+len(older) == 0 {
		return nil, errors.Join(err1, err2)
	}
	return append(newer, older...), nil
}
