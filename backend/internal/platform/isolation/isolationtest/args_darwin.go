//go:build darwin

package isolationtest

import "golang.org/x/sys/unix"

// processArgs reads another program's arguments (and environment) the way macOS gives them.
func processArgs(pid int) ([]byte, error) { return unix.SysctlRaw("kern.procargs2", pid) }
