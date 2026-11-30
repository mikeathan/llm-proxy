package tools

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"llm-proxy/models"
)

func offerOf(t *testing.T, err error) *models.SetupNeeded {
	t.Helper()
	var need *models.SetupNeeded
	if !errors.As(err, &need) {
		return nil
	}
	return need
}

// A file call outside every root is refused with the folder the owner could grant: the nearest folder that exists, found on disk,
// never text the model wrote. The refusal text is unchanged, so a guardrail still treats it as a security boundary.
func TestValidateFileSystemPath_OutsideRefusalOffersTheExistingFolder(t *testing.T) {
	r, home, _ := rulesFor(t)
	SetGrantRules(r)
	t.Cleanup(func() { SetGrantRules(GrantRules{}) })
	ws := filepath.Join(t.TempDir(), "ws")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	app, _ := filepath.EvalSymlinks(filepath.Join(home, "projects", "app"))
	cfg := models.FileSystemGuardrailsConfig{Enabled: true, AllowedPaths: []string{ws}}

	cases := []struct {
		name  string
		path  string
		write bool
		want  string
		mode  models.GrantMode
	}{
		{"a file in an existing folder", filepath.Join(app, "main.go"), false, app, models.GrantRead},
		{"a folder that does not exist yet", filepath.Join(app, "new", "deep", "a.txt"), true, app, models.GrantWrite},
		{"a folder itself", app, false, app, models.GrantRead},
	}
	for _, c := range cases {
		_, err := ValidateFileSystemPath(c.path, c.write, cfg)
		need := offerOf(t, err)
		if need == nil || need.Kind != models.SetupFolder || len(need.Targets) != 1 || need.Targets[0] != c.want || need.Mode != c.mode {
			t.Errorf("%s: offer = %+v (err %v)", c.name, need, err)
			continue
		}
		if err.Error() != "path access denied: outside of authorized workspaces" {
			t.Errorf("%s: the refusal text changed: %q", c.name, err)
		}
	}
}

// Nothing is offered for a place that can never be granted: home, a parent of it, key places, the service's data.
func TestValidateFileSystemPath_NoOfferForWhatCanNeverBeGranted(t *testing.T) {
	r, home, data := rulesFor(t)
	SetGrantRules(r)
	t.Cleanup(func() { SetGrantRules(GrantRules{}) })
	ws := filepath.Join(t.TempDir(), "ws")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := models.FileSystemGuardrailsConfig{Enabled: true, AllowedPaths: []string{ws}}
	for name, p := range map[string]string{
		"a file in home":     filepath.Join(home, "notes.txt"),
		"the system root":    "/etc-not-real-here/x",
		"a key place":        filepath.Join(home, ".ssh", "id_ed25519"),
		"the service's data": filepath.Join(data, "secrets.json"),
	} {
		_, err := ValidateFileSystemPath(p, false, cfg)
		if err == nil {
			t.Errorf("%s: allowed", name)
		} else if need := offerOf(t, err); need != nil {
			t.Errorf("%s: offered %+v", name, need)
		}
	}
}

// Writing in a folder granted for reading offers that the folder be made writable.
func TestValidateFileSystemPath_ReadOnlyRefusalOffersWrite(t *testing.T) {
	base := t.TempDir()
	ws, ro := filepath.Join(base, "ws"), filepath.Join(base, "ro")
	for _, d := range []string{ws, ro} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	realRo, _ := filepath.EvalSymlinks(ro)
	cfg := models.AgentGuardrailsConfig{FileSystem: models.FileSystemGuardrailsConfig{Enabled: true}}.
		WithRoots(ws, []models.FolderGrant{{Path: ro, Mode: models.GrantRead}}).FileSystem
	_, err := ValidateFileSystemPath(filepath.Join(ro, "a.txt"), true, cfg)
	need := offerOf(t, err)
	if need == nil || need.Kind != models.SetupFolder || need.Mode != models.GrantWrite || len(need.Targets) != 1 || need.Targets[0] != realRo {
		t.Fatalf("offer = %+v (err %v)", need, err)
	}
}
