//go:build !linux && !darwin

package sandbox

// newFilesystemProvider reports no OS filesystem mechanism on this build. The
// no-op provider reports this honestly (downgrade-never-bypass).
func newFilesystemProvider(_ Config) (Provider, string) {
	return nil, "no filesystem jail mechanism on this operating system"
}
