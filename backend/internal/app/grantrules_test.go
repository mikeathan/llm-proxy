package app

import (
	"os"
	"path/filepath"
	"slices"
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

func TestPasswdHomes_KeepsPeopleNotSystemAccounts(t *testing.T) {
	data := "root:x:0:0:root:/root:/bin/bash\n" +
		"daemon:x:1:1::/usr/sbin:/usr/sbin/nologin\n" +
		"llm-proxy:x:998:998::/var/lib/llm-proxy:/usr/sbin/nologin\n" +
		"mikeathan:x:1000:1000:Mike:/home/mikeathan:/bin/bash\n" +
		"nobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin\n" +
		"bad line\n" +
		"guest:x:1001:1001::relative/home:/bin/sh\n"
	got := passwdHomes(data)
	if !slices.Equal(got, []string{"/home/mikeathan"}) {
		t.Errorf("got %v, want only /home/mikeathan", got)
	}
}
