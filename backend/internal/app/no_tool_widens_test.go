package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Feature Builder G2: only the owner widens, by a button a model cannot press. Whatever a tool, the agent loop, a stack or a command
// does, nothing but the scope PUT handler (which asks for the passphrase when it widens) may change the scan ranges or allow scans
// without file confinement, whether it calls the setters or writes the stored fields itself. Anything else is a way for a model to
// widen its own reach, so it fails here. The walk covers the whole backend and the stacks beside it.
// Turning a scan profile ON widens what a chat or an automation may send, so only the profiles handler (which asks for the passphrase
// when it widens) may call SetProfile or write the stored list.
func TestOnlyTheProfilesHandlerSwitchesProfiles(t *testing.T) {
	allowed := []string{"internal/transport/http/handlers/netaudit_profile_handlers.go", "internal/core/netaudit/scope.go"}
	writes := []string{".SetProfile(", ".ProfilesOff =", "ProfilesOff = append", "ProfilesOff: "}
	for _, root := range []string{"../..", "../../../stacks"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			slash := filepath.ToSlash(path)
			for _, ok := range allowed {
				if strings.HasSuffix(slash, ok) {
					return nil
				}
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, call := range writes {
				if strings.Contains(string(src), call) {
					t.Errorf("%s contains %q: only the profiles handler may switch a scan profile", slash, call)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestOnlyTheScopeHandlerChangesTheScanScope(t *testing.T) {
	allowed := []string{
		"internal/transport/http/handlers/netaudit_handlers.go", // asks for the passphrase when it widens
		"internal/core/netaudit/scope.go",                       // the definitions
	}
	writes := []string{".SetRanges(", ".SetResolved(", ".SetAllowUnconfined(", ".ScanRanges =", ".ScanRanges, ", ".AllowUnconfined =", "ScanRanges = append", "ScanRanges: "}
	for _, root := range []string{"../..", "../../../stacks"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			slash := filepath.ToSlash(path)
			for _, ok := range allowed {
				if strings.HasSuffix(slash, ok) {
					return nil
				}
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, call := range writes {
				if strings.Contains(string(src), call) {
					t.Errorf("%s contains %q: only the scope handler may change the scan scope", slash, call)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
