package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

type grantsFixture struct {
	h          *GrantHandlers
	ws         WorkspaceService
	home, a, b string
	notice     string
}

func newGrantsFixture(t *testing.T) grantsFixture {
	t.Helper()
	ws, tmp := setupWS(t)
	home := filepath.Join(tmp, "home")
	a, b := filepath.Join(home, "a"), filepath.Join(home, "b")
	for _, d := range []string{a, b, filepath.Join(home, ".ssh")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	notice := filepath.Join(tmp, "grants-moved.json")
	h := NewGrantHandlers(ws, func() tools.GrantRules { return tools.GrantRules{Homes: []string{home}} }, notice)
	return grantsFixture{h: h, ws: ws, home: home, a: a, b: b, notice: notice}
}

func (f grantsFixture) call(t *testing.T, fn http.HandlerFunc, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/admin/api/grants", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	fn(rec, req)
	return rec
}

func (f grantsFixture) stored(t *testing.T) []models.FolderGrant {
	t.Helper()
	cfg, err := f.ws.GetConfig("w1")
	if err != nil {
		t.Fatal(err)
	}
	return storedGrants(cfg)
}

func TestGrants_OnlyThePutRouteWidens(t *testing.T) {
	f := newGrantsFixture(t)
	add := `{"workspace":"w1","grants":[{"path":"` + f.a + `","mode":"read"}]}`
	if rec := f.call(t, f.h.Narrow, add); rec.Code != http.StatusForbidden {
		t.Fatalf("the narrow route must refuse an added folder, got %d %s", rec.Code, rec.Body)
	}
	if rec := f.call(t, f.h.Preview, add); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"widens":true`) {
		t.Fatalf("preview must say it widens: %d %s", rec.Code, rec.Body)
	}
	if len(f.stored(t)) != 0 {
		t.Fatal("neither the refused narrow nor the preview may store anything")
	}
	if rec := f.call(t, f.h.Put, add); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	// Widen read to write: Put only. Narrow write to read and remove: Narrow is enough.
	widen := `{"workspace":"w1","grants":[{"path":"` + f.a + `","mode":"write"}]}`
	if rec := f.call(t, f.h.Narrow, widen); rec.Code != http.StatusForbidden {
		t.Fatalf("read to write is a widening: %d", rec.Code)
	}
	if rec := f.call(t, f.h.Put, widen); rec.Code != http.StatusOK {
		t.Fatalf("put widen: %d %s", rec.Code, rec.Body)
	}
	narrow := `{"workspace":"w1","grants":[{"path":"` + f.a + `","mode":"read"}]}`
	if rec := f.call(t, f.h.Narrow, narrow); rec.Code != http.StatusOK {
		t.Fatalf("narrow: %d %s", rec.Code, rec.Body)
	}
	if got := f.stored(t); len(got) != 1 || got[0].Mode != models.GrantRead {
		t.Fatalf("stored %v, want a read grant", got)
	}
	if rec := f.call(t, f.h.Narrow, `{"workspace":"w1","grants":[]}`); rec.Code != http.StatusOK || len(f.stored(t)) != 0 {
		t.Fatalf("removing is a narrowing: %d %v", rec.Code, f.stored(t))
	}
}

// Saving a grant must not create a guardrail layer: a workspace with none uses the global policy, and a zero layer would switch off
// notification review and the idle timeout (MergeWith applies a layer's zero values).
func TestGrants_APutNeverCreatesAGuardrailLayer(t *testing.T) {
	f := newGrantsFixture(t)
	if rec := f.call(t, f.h.Put, `{"workspace":"w1","grants":[{"path":"`+f.a+`","mode":"write"}]}`); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	cfg, _ := f.ws.GetConfig("w1")
	if cfg.Guardrails != nil {
		t.Fatalf("a guardrail layer was created: %+v", cfg.Guardrails)
	}
}

func TestGrants_PutRefusesWhatCanNeverBeGranted(t *testing.T) {
	f := newGrantsFixture(t)
	for name, path := range map[string]string{"root": "/", "home": f.home, "ssh": filepath.Join(f.home, ".ssh"), "relative": "a", "missing": filepath.Join(f.home, "nope")} {
		body := `{"workspace":"w1","grants":[{"path":"` + path + `","mode":"write"}]}`
		if rec := f.call(t, f.h.Put, body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: want 422, got %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := f.call(t, f.h.Put, `{"workspace":"w1","grants":[{"path":"`+f.a+`","mode":"admin"}]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("an unknown mode: want 422, got %d", rec.Code)
	}
	if len(f.stored(t)) != 0 {
		t.Fatal("a refused request stores nothing")
	}
}

// The generic workspace-config write is how the UI saves everything else; it must never carry a grant in or out.
func TestGrants_AGenericConfigWriteCannotChangeThem(t *testing.T) {
	f := newGrantsFixture(t)
	f.call(t, f.h.Put, `{"workspace":"w1","grants":[{"path":"`+f.a+`","mode":"read"}]}`)
	next := &models.WorkspaceConfig{Grants: []models.FolderGrant{{Path: f.b, Mode: models.GrantWrite}}}
	stored, _ := f.ws.GetConfig("w1")
	keepGrants(next, stored)
	if got := next.Grants; len(got) != 1 || got[0].Path != filepath.Clean(mustReal(t, f.a)) || got[0].Mode != models.GrantRead {
		t.Fatalf("grants after a generic write = %v, want only the stored read grant", got)
	}
	bare := &models.WorkspaceConfig{}
	keepGrants(bare, stored)
	if len(bare.Grants) != 1 {
		t.Fatal("a config with no grants must get the stored ones back")
	}
	if bare.Guardrails != nil {
		t.Fatal("keeping grants must never create a guardrail layer")
	}
}

func TestGrants_GetShowsAndPutClearsTheMoveNotice(t *testing.T) {
	f := newGrantsFixture(t)
	if err := os.WriteFile(f.notice, []byte(`{"moved":[],"dropped":[{"path":"/"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	get := func() string {
		rec := httptest.NewRecorder()
		f.h.Get(rec, httptest.NewRequest(http.MethodGet, "/admin/api/grants?workspace=w1", nil))
		return rec.Body.String()
	}
	if !strings.Contains(get(), `"dropped"`) {
		t.Fatal("the notice must be shown")
	}
	f.call(t, f.h.Put, `{"workspace":"w1","grants":[]}`)
	if strings.Contains(get(), `"dropped"`) {
		t.Fatal("saving the grants screen clears the notice")
	}
}

func mustReal(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The page says what this computer does: that the kernel confines the terminal only where the sandbox says so, whatever the system is.
func TestGrants_TheNoteFollowsWhatTheSandboxEnforces(t *testing.T) {
	const confined, open = "The kernel confines the terminal's shell", "the kernel does not confine the terminal"
	h := &GrantHandlers{}
	if note := h.platformNote(); !strings.Contains(note, open) {
		t.Errorf("nothing said the terminal is confined, but the note claims it: %s", note)
	}
	if note := h.WithConfinement(func() bool { return true }).platformNote(); !strings.Contains(note, confined) || strings.Contains(note, open) {
		t.Errorf("a confined terminal is not said to be one: %s", note)
	}
}
