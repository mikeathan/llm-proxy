package backup

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func readString(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(data)
}

// TestRestoreRoundTrip: a backup of one folder, restored into another, replaces what it holds, keeps what it leaves
// out, and moves the replaced database's stale WAL aside so it is never read against the restored file.
func TestRestoreRoundTrip(t *testing.T) {
	src := sampleRoot(t)
	var buf bytes.Buffer
	if err := Write(context.Background(), &buf, testPolicy(src), "v1"); err != nil {
		t.Fatal(err)
	}

	dst := t.TempDir()
	writeFile(t, filepath.Join(dst, "settings.yml"), "port: 9999\n")
	writeFile(t, filepath.Join(dst, "secrets.json"), "this machine's keys")
	writeFile(t, filepath.Join(dst, "orchestrator.db-wal"), "stale wal")
	writeFile(t, filepath.Join(dst, "newsroom.json"), "not in the backup")
	if _, err := Stage(context.Background(), &buf, testPolicy(dst), testLimits); err != nil {
		t.Fatalf("Stage: %v", err)
	}

	sum, applied, err := ApplyPending(dst)
	if err != nil || !applied || sum.Version != "v1" {
		t.Fatalf("ApplyPending = %+v, %v, %v", sum, applied, err)
	}
	if got := readString(t, filepath.Join(dst, "settings.yml")); got != "port: 4001\n" {
		t.Errorf("settings.yml = %q, want the backup's", got)
	}
	if got := readString(t, filepath.Join(dst, "meta", "ws-1", "chat.json")); got != `{"a":1}` {
		t.Errorf("meta file = %q", got)
	}
	if got := readString(t, filepath.Join(dst, "secrets.json")); got != "this machine's keys" {
		t.Errorf("secrets.json = %q, want this machine's own (a backup never holds keys)", got)
	}
	if got := readString(t, filepath.Join(dst, "newsroom.json")); got != "not in the backup" {
		t.Errorf("an entry the backup does not hold changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dst, "orchestrator.db-wal")); !os.IsNotExist(err) {
		t.Error("the replaced database's WAL is still beside the restored one")
	}
	if got := readString(t, filepath.Join(dst, PreviousDir, "settings.yml")); got != "port: 9999\n" {
		t.Errorf("the replaced settings were not kept: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dst, PendingDir)); !os.IsNotExist(err) {
		t.Error("the restore folder is still there")
	}

	db, err := sql.Open(sqliteDriver, readOnlyDSN(filepath.Join(dst, "orchestrator.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var body string
	if err := db.QueryRow("SELECT body FROM notes").Scan(&body); err != nil || body != "kept in the WAL" {
		t.Fatalf("restored row = %q, %v", body, err)
	}
}

func TestApplyPendingWithNothingStaged(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, PendingDir, "half-written"), "x") // an upload cut off before its mark
	_, applied, err := ApplyPending(root)
	if err != nil || applied {
		t.Fatalf("ApplyPending = %v, %v; want nothing applied", applied, err)
	}
	if _, err := os.Stat(filepath.Join(root, PendingDir)); !os.IsNotExist(err) {
		t.Fatal("an unfinished upload was left in place")
	}
}

func TestMoveAllUndo(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a"), "a")
	moves := []move{
		{from: filepath.Join(dir, "a"), to: filepath.Join(dir, "b")},
		{from: filepath.Join(dir, "missing"), to: filepath.Join(dir, "c")},
		{from: filepath.Join(dir, "b"), to: filepath.Join(dir, "no-such-folder", "d")},
	}
	done, err := moveAll(moves)
	if err == nil || len(done) != 1 {
		t.Fatalf("moveAll = %d done, %v; want one done and an error", len(done), err)
	}
	undo(done)
	if got := readString(t, filepath.Join(dir, "a")); got != "a" {
		t.Fatalf("undo did not put the file back: %q", got)
	}
}
