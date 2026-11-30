package app

import (
	"os"
	"path/filepath"
	"testing"

	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/storage"
)

// The rules must never refuse a real workspace file: the workspace folders sit beside the data root, or inside it, and stay reachable.
func TestGrantRulesFor_KeepsWorkspacesReachableAndTheDataRootClosed(t *testing.T) {
	root := t.TempDir()
	for _, layout := range []struct{ name, workspaces string }{
		{"beside the data root", filepath.Join(t.TempDir(), "workspaces")},
		{"inside the data root", filepath.Join(root, "workspaces")},
	} {
		t.Run(layout.name, func(t *testing.T) {
			r := storage.NewPathResolver(root, layout.workspaces, filepath.Join(root, "meta"))
			ws := r.WorkspaceDir("w1")
			for _, d := range []string{ws, r.MetadataRoot()} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			tools.SetGrantRules(grantRulesFor(r, nil))
			t.Cleanup(func() { tools.SetGrantRules(tools.GrantRules{}) })
			if _, err := tools.IsSecurePath(filepath.Join(ws, "a.txt"), []string{ws}); err != nil {
				t.Errorf("a workspace file must pass: %v", err)
			}
			for _, p := range []string{filepath.Join(root, "secrets.json"), filepath.Join(root, "master.key"), filepath.Join(r.MetadataRoot(), "w1", "config.yaml")} {
				if _, err := tools.IsSecurePath(p, []string{root, ws, r.MetadataRoot()}); err == nil {
					t.Errorf("%s must be refused", p)
				}
			}
		})
	}
}
