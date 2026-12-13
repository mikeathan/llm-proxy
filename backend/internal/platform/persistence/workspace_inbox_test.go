package persistence

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"llm-proxy/internal/platform/storage"
)

func inboxManager(t *testing.T) (*WorkspaceManager, string) {
	t.Helper()
	tmp := t.TempDir()
	m := NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))
	dir := m.resolver.WorkspaceDir("ws")
	if err := os.MkdirAll(filepath.Join(dir, "inbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	return m, dir
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestListInbox_OnlyPlainMatchingFilesOfTheWorkspace(t *testing.T) {
	m, dir := inboxManager(t)
	in := filepath.Join(dir, "inbox")
	put(t, filepath.Join(in, "a.pdf"), "aaa")
	put(t, filepath.Join(in, "b.txt"), "b")
	put(t, filepath.Join(in, ".hidden.pdf"), "h")
	if err := os.Mkdir(filepath.Join(in, "sub.pdf"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.pdf")
	put(t, outside, "secret")
	if err := os.Symlink(outside, filepath.Join(in, "link.pdf")); err != nil {
		t.Fatal(err)
	}

	got, err := m.ListInbox("ws", "inbox", "*.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "a.pdf" || got[0].Size != 3 {
		t.Errorf("only the plain matching file is listed: %+v", got)
	}
}

func TestListInbox_AMissingDirectoryIsAnEmptyInbox(t *testing.T) {
	m, _ := inboxManager(t)
	got, err := m.ListInbox("ws", "nowhere", "*")
	if err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestMoveInbox_SortsIntoDoneOrFailedAndNeverOverwrites(t *testing.T) {
	m, dir := inboxManager(t)
	in := filepath.Join(dir, "inbox")
	at := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	put(t, filepath.Join(in, "a.pdf"), "first")
	if err := m.MoveInbox("ws", "inbox", "a.pdf", InboxDone, at); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(in, "a.pdf"), "second")
	if err := m.MoveInbox("ws", "inbox", "a.pdf", InboxDone, at); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(in, "b.pdf"), "bad")
	if err := m.MoveInbox("ws", "inbox", "b.pdf", InboxFailed, at); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"done/a.pdf", "done/a-20261212T100000.pdf", "failed/b.pdf"} {
		if _, err := os.Stat(filepath.Join(in, want)); err != nil {
			t.Errorf("%s: %v", want, err)
		}
	}
	if left, _ := m.ListInbox("ws", "inbox", "*"); len(left) != 0 {
		t.Errorf("the inbox is empty after the moves: %+v", left)
	}
	if err := m.MoveInbox("ws", "inbox", "gone.pdf", InboxDone, at); err != nil {
		t.Errorf("a file that is already gone is not an error: %v", err)
	}
}

func TestMoveInbox_RefusesNamesThatAreNotPlainAndUnknownFolders(t *testing.T) {
	m, _ := inboxManager(t)
	at := time.Now()
	for _, name := range []string{"", "../x", "a/b", `a\b`} {
		if err := m.MoveInbox("ws", "inbox", name, InboxDone, at); err == nil {
			t.Errorf("name %q must be refused", name)
		}
	}
	if err := m.MoveInbox("ws", "inbox", "a.pdf", "elsewhere", at); err == nil {
		t.Error("an unknown folder must be refused")
	}
}
