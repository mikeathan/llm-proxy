//go:build !linux && !darwin

package sandbox

// filesystemMechanismAvailable reports whether this host selects a real
// filesystem mechanism (test-only seam; only Linux and macOS have one).
func filesystemMechanismAvailable() bool { return false }
