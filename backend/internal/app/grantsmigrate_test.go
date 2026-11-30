package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llm-proxy/internal/core/tools"
	"llm-proxy/models"

	"gopkg.in/yaml.v3"
)

func TestMigrateGrants(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	proj, other := filepath.Join(home, "proj"), filepath.Join(home, "other")
	gone := filepath.Join(base, "unmounted", "drive") // does not exist: kept, not lost
	for _, d := range []string{proj, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	meta := filepath.Join(base, "meta")
	settings := filepath.Join(base, "settings.yml")
	write := func(path, body string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(settings, "# kept comment\nlocal:\n  modeldir: /m\nguardrails:\n  filesystem:\n    allowedpaths: ["+other+"]\n    readonly: false\n")
	write(filepath.Join(meta, "w1", "config.yaml"), "model: x\nguardrails:\n  filesystem:\n    readonly: true\n    allowedpaths: ["+proj+", /, "+home+", "+gone+", rel/path]\n  terminal:\n    allowedexternalpaths: ["+proj+"]\n")
	write(filepath.Join(meta, "w2", "config.yaml"), "model: y\n")
	write(filepath.Join(meta, "w3", "config.yaml"), "")
	rules := tools.GrantRules{Homes: []string{home}}

	run := func() GrantsMoved {
		n := GrantsMoved{}
		if err := migrateGrants(settings, meta, rules, &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	n := run()

	grantsOf := func(id string) []models.FolderGrant {
		data, err := os.ReadFile(filepath.Join(meta, id, "config.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		var cfg models.WorkspaceConfig
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "allowedpaths") || strings.Contains(string(data), "allowedexternalpaths") {
			t.Errorf("%s: an old key is left: %s", id, data)
		}
		return cfg.Grants
	}
	// w1: its own entries and the global one, read because its file tools were read-only; the root, home and relative path are dropped.
	w1 := grantsOf("w1")
	want := map[string]models.GrantMode{proj: "read", gone: "read", other: "read"}
	if len(w1) != len(want) {
		t.Fatalf("w1 grants = %v, want %v", w1, want)
	}
	for _, g := range w1 {
		if want[g.Path] != g.Mode {
			t.Errorf("w1: %s is %q, want %q", g.Path, g.Mode, want[g.Path])
		}
	}
	// w2 had nothing of its own and gets the global entry, write (the global file tools were not read-only).
	if w2 := grantsOf("w2"); len(w2) != 1 || w2[0].Path != other || w2[0].Mode != models.GrantWrite {
		t.Errorf("w2 grants = %v", w2)
	}
	if len(n.Dropped) != 3 {
		t.Errorf("dropped = %v, want the root, the home folder and the relative path", n.Dropped)
	}
	data, _ := os.ReadFile(settings)
	if strings.Contains(string(data), "allowedpaths") || !strings.Contains(string(data), "# kept comment") || !strings.Contains(string(data), "modeldir") {
		t.Errorf("settings must lose only the old keys:\n%s", data)
	}
	// A grant must never create a guardrail layer: a workspace with no layer uses the global policy as it is.
	w2, _ := os.ReadFile(filepath.Join(meta, "w2", "config.yaml"))
	if strings.Contains(string(w2), "guardrails") {
		t.Errorf("w2 gained a guardrail layer:\n%s", w2)
	}
	if w3, _ := os.ReadFile(filepath.Join(meta, "w3", "config.yaml")); len(w3) != 0 {
		t.Errorf("an empty config must be left alone, got %q", w3)
	}
	// Idempotent: a second start changes nothing and reports nothing.
	if again := run(); len(again.Moved)+len(again.Dropped) != 0 || len(grantsOf("w1")) != 3 {
		t.Errorf("second run moved %v dropped %v", again.Moved, again.Dropped)
	}
}
