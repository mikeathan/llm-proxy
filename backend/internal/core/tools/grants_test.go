package tools

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"llm-proxy/models"
)

// rulesFor builds rules over a fake home and a fake service data folder, both made real so symlinks resolve as they do in life.
func rulesFor(t *testing.T) (r GrantRules, home, data string) {
	t.Helper()
	base := t.TempDir()
	home = filepath.Join(base, "home")
	data = filepath.Join(home, ".config", "llm-proxy")
	for _, d := range []string{filepath.Join(home, ".ssh"), filepath.Join(home, "projects", "app"), data} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return GrantRules{Homes: []string{home}, Protected: []string{data}, BlockedNames: []string{".env", "id_rsa"}}, home, data
}

func TestCheckGrant_RefusesWhatCanNeverBeGranted(t *testing.T) {
	r, home, data := rulesFor(t)
	file := filepath.Join(home, "projects", "notes.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "projects", "sneaky")
	if err := os.Symlink(filepath.Join(home, ".ssh"), link); err != nil {
		t.Fatal(err)
	}
	envDir := filepath.Join(home, "projects", ".env")
	if err := os.MkdirAll(envDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"the system root":              string(filepath.Separator),
		"the home folder itself":       home,
		"a parent of the home folder":  filepath.Dir(home),
		"~/.ssh":                       filepath.Join(home, ".ssh"),
		"inside the service data":      filepath.Join(data, "sub"),
		"the service data":             data,
		"a parent of the service data": filepath.Join(home, ".config"),
		"a link into ~/.ssh":           link,
		"a relative path":              "projects/app",
		"a file, not a folder":         file,
		"a folder that does not exist": filepath.Join(home, "projects", "nope"),
		"a folder with a blocked name": envDir,
		"a path with dot-dot":          filepath.Join(home, "projects", "..", ".ssh"),
		"an empty path":                "",
	}
	for name, p := range cases {
		if got, err := r.CheckGrant(p); err == nil {
			t.Errorf("%s: %q must be refused, got %q", name, p, got)
		}
	}
}

func TestCheckGrant_AcceptsAFolderUnderHomeAndReturnsItsRealPath(t *testing.T) {
	r, home, _ := rulesFor(t)
	want, _ := filepath.EvalSymlinks(filepath.Join(home, "projects", "app"))
	got, err := r.CheckGrant(filepath.Join(home, "projects", "app"))
	if err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestCheckAccess_RefusesProtectedPlacesEvenInsideAGrant(t *testing.T) {
	r, home, data := rulesFor(t)
	grant := filepath.Join(home, "projects", "app")
	if err := os.MkdirAll(filepath.Join(grant, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, ".ssh"), filepath.Join(grant, "keys")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(data, filepath.Join(grant, "svc")); err != nil {
		t.Fatal(err)
	}
	refused := []string{
		filepath.Join(grant, "keys", "id_ed25519"),
		filepath.Join(grant, "svc", "secrets.json"),
		filepath.Join(grant, "sub", "id_rsa"),
		filepath.Join(grant, ".env"),
	}
	for _, p := range refused {
		if err := r.CheckAccess(p); err == nil {
			t.Errorf("%q must be refused inside a grant", p)
		}
	}
	if err := r.CheckAccess(filepath.Join(grant, "sub", "main.go")); err != nil {
		t.Errorf("an ordinary file inside a grant must pass: %v", err)
	}
}

// The one door: IsSecurePath is what the file tools and the terminal both call, so the exclusions applied there hold for both
// (ADR-0094 point 3, read time: a hand-edited list cannot put the root or the home folder back).
func TestIsSecurePath_AppliesTheExclusionsToEveryRoot(t *testing.T) {
	r, home, data := rulesFor(t)
	SetGrantRules(r)
	t.Cleanup(func() { SetGrantRules(GrantRules{}) })
	app := filepath.Join(home, "projects", "app")
	if err := os.Symlink(data, filepath.Join(app, "svc")); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		path  string
		roots []string
		ok    bool
	}{
		{"an ordinary granted folder", filepath.Join(app, "main.go"), []string{app}, true},
		{"the system root as a root", app, []string{string(filepath.Separator)}, false},
		{"the home folder as a root", app, []string{home}, false},
		{"a parent of home as a root", app, []string{filepath.Dir(home)}, false},
		{"a root that holds the service data", filepath.Join(data, "secrets.json"), []string{filepath.Join(home, ".config")}, false},
		{"a link inside a grant into the data", filepath.Join(app, "svc", "secrets.json"), []string{app}, false},
		{"a root under home beside the data", filepath.Join(home, "projects", "x"), []string{filepath.Join(home, "projects")}, true},
		{"a valid root beside a refused one", filepath.Join(app, "a"), []string{home, app}, true},
	}
	for _, c := range cases {
		_, err := IsSecurePath(c.path, c.roots)
		if (err == nil) != c.ok {
			t.Errorf("%s: ok=%v, got %v", c.name, c.ok, err)
		}
	}
}

// Both tools judge a path the same way, on one table.
func TestFileToolsAndTerminalAgreeOnGrantedPaths(t *testing.T) {
	r, home, data := rulesFor(t)
	SetGrantRules(r)
	t.Cleanup(func() { SetGrantRules(GrantRules{}) })
	app := filepath.Join(home, "projects", "app")
	ws := filepath.Join(t.TempDir(), "ws")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path string
		ok   bool
	}{
		{filepath.Join(app, "main.go"), true},
		{filepath.Join(ws, "a.txt"), true},
		{filepath.Join(home, "notes.txt"), false},
		{filepath.Join(data, "secrets.json"), false},
		{filepath.Join(home, ".ssh", "id_ed25519"), false},
	}
	for _, c := range cases {
		cfg := models.FileSystemGuardrailsConfig{Enabled: true, AllowedPaths: []string{ws, app, home, string(filepath.Separator)}}
		_, fsErr := ValidateFileSystemPath(c.path, false, cfg)
		termErr := checkPathSecurity("cat "+c.path, ws, []string{app, home, string(filepath.Separator)}, nil, ws)
		if (fsErr == nil) != c.ok || (termErr == nil) != c.ok {
			t.Errorf("%s: want ok=%v, file tools %v, terminal %v", c.path, c.ok, fsErr, termErr)
		}
	}
}

// A read grant is read: the file tools may read in it and never change it; a write grant and the workspace may be changed.
func TestValidateFileSystemPath_ReadGrantIsNotWritable(t *testing.T) {
	base := t.TempDir()
	ws, ro, rw := filepath.Join(base, "ws"), filepath.Join(base, "ro"), filepath.Join(base, "rw")
	for _, d := range []string{ws, ro, rw, filepath.Join(ro, "inner")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := models.AgentGuardrailsConfig{FileSystem: models.FileSystemGuardrailsConfig{Enabled: true}}.WithRoots(ws, []models.FolderGrant{
		{Path: ro, Mode: models.GrantRead}, {Path: rw, Mode: models.GrantWrite},
		{Path: filepath.Join(ro, "inner"), Mode: models.GrantWrite},
	}).FileSystem
	cases := []struct {
		name  string
		path  string
		write bool
		ok    bool
	}{
		{"read in a read grant", filepath.Join(ro, "a.txt"), false, true},
		{"write in a read grant", filepath.Join(ro, "a.txt"), true, false},
		{"write in a write grant", filepath.Join(rw, "a.txt"), true, true},
		{"write in a write grant nested in a read grant", filepath.Join(ro, "inner", "a.txt"), true, true},
		{"write in the workspace", filepath.Join(ws, "a.txt"), true, true},
	}
	for _, c := range cases {
		if _, err := ValidateFileSystemPath(c.path, c.write, cfg); (err == nil) != c.ok {
			t.Errorf("%s: ok=%v, got %v", c.name, c.ok, err)
		}
	}
}

func TestGrantsEpoch_ChangesWithTheGrantsAndOnlyThen(t *testing.T) {
	a := models.TerminalGuardrailsConfig{AllowedExternalPaths: []string{"/x"}, GrantedReadPaths: []string{"/y"}}
	same := models.TerminalGuardrailsConfig{AllowedExternalPaths: []string{"/x"}, GrantedReadPaths: []string{"/y"}}
	moved := models.TerminalGuardrailsConfig{AllowedExternalPaths: []string{"/y"}, GrantedReadPaths: []string{"/x"}} // read and write swapped
	if grantsEpoch(a) != grantsEpoch(same) {
		t.Error("the same grants must give the same epoch")
	}
	if grantsEpoch(a) == grantsEpoch(moved) || grantsEpoch(a) == grantsEpoch(models.TerminalGuardrailsConfig{}) {
		t.Error("a changed grant must change the epoch")
	}
}

// The service often runs as its own user, so the owner's home is not the service's: every home on the machine is protected, not one
// (found live on vertex: /home/mikeathan and its .ssh were grantable while the service ran as llm-proxy).
func TestCheckGrant_RefusesEveryHomeNotJustTheFirst(t *testing.T) {
	serviceHome, ownerHome := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(ownerHome, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	rules := GrantRules{Homes: []string{serviceHome, ownerHome}}
	for _, p := range []string{ownerHome, filepath.Join(ownerHome, ".ssh"), serviceHome} {
		if _, err := rules.CheckGrant(p); !errors.Is(err, ErrGrantRefused) {
			t.Errorf("%s: want a refusal, got %v", p, err)
		}
		if !rules.Excluded(p) {
			t.Errorf("%s: want it excluded as a root", p)
		}
	}
	other := filepath.Join(ownerHome, "temp")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := rules.CheckGrant(other); err != nil {
		t.Errorf("a folder under a home stays grantable: %v", err)
	}
}
