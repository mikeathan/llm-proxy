package sandbox

import (
	"os"
	"path/filepath"
	"strings"
)

// toolchainDirs extracts PATH entries from the child's prepared env (falls
// back to the process env) — the ro-exec grant set derives from the same PATH
// the shell will use, so tools resolve inside the jail.
func toolchainDirs(cmdEnv []string) []string {
	pathVal := ""
	for _, e := range cmdEnv {
		if v, ok := strings.CutPrefix(e, "PATH="); ok {
			pathVal = v
			break
		}
	}
	if pathVal == "" {
		pathVal = os.Getenv("PATH")
	}
	var dirs []string
	for _, d := range filepath.SplitList(pathVal) {
		if d != "" {
			dirs = append(dirs, d)
		}
	}
	return dirs
}
