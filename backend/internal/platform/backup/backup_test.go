package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// testPolicy leaves out what the service's own policy leaves out, in small.
func testPolicy(root string) Policy {
	return Policy{Root: root, Exclude: []string{"secrets.json", "master.key*", "runs", "logs"}}
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// openWAL opens a database in WAL mode with one row, and keeps it open (as the service does) until the test ends.
func openWAL(t *testing.T, file string, rows ...string) *sql.DB {
	t.Helper()
	db, err := sql.Open(sqliteDriver, "file:"+file+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("CREATE TABLE notes (body TEXT)"); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := db.Exec("INSERT INTO notes VALUES (?)", r); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// sampleRoot is a data folder with something of every kind.
func sampleRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "settings.yml"), "port: 4001\n")
	writeFile(t, filepath.Join(root, "meta", "ws-1", "chat.json"), `{"a":1}`)
	writeFile(t, filepath.Join(root, "secrets.json"), "ciphertext")
	writeFile(t, filepath.Join(root, "master.key"), "key")
	writeFile(t, filepath.Join(root, "runs", "r1", "final-report.md"), "report")
	writeFile(t, filepath.Join(root, ".restore-previous", "old"), "old")
	openWAL(t, filepath.Join(root, "orchestrator.db"), "kept in the WAL")
	return root
}

func archiveNames(t *testing.T, data []byte) []string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, hdr.Name)
	}
}

func TestWriteKeepsWhatThePolicyKeeps(t *testing.T) {
	root := sampleRoot(t)
	var buf bytes.Buffer
	if err := Write(context.Background(), &buf, testPolicy(root), "v1.2.3"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	names := archiveNames(t, buf.Bytes())
	if names[0] != ManifestName {
		t.Fatalf("first entry = %q, want the manifest", names[0])
	}
	for _, want := range []string{"settings.yml", "meta/", "meta/ws-1/", "meta/ws-1/chat.json", "orchestrator.db"} {
		if !slices.Contains(names, want) {
			t.Errorf("backup lacks %q: %v", want, names)
		}
	}
	for _, name := range names {
		switch {
		case name == "secrets.json", name == "master.key", filepath.Dir(name) == "runs", name == "runs/",
			name == "orchestrator.db-wal", name == "orchestrator.db-shm", name == ".restore-previous/":
			t.Errorf("backup holds %q, which it must leave out", name)
		}
	}
}

func TestIncludes(t *testing.T) {
	p := testPolicy("/x")
	cases := map[string]bool{
		"settings.yml": true, "meta": true, "reminders.db": true,
		"secrets.json": false, "master.key.hash": false, "runs": false,
		".restore-pending": false, "orchestrator.db-wal": false, "radio.db-shm": false,
	}
	for name, want := range cases {
		if got := p.Includes(name); got != want {
			t.Errorf("Includes(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestWriteStopsWhenCancelled(t *testing.T) {
	root := sampleRoot(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Write(ctx, io.Discard, testPolicy(root), "v"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Write on a cancelled context = %v, want context.Canceled", err)
	}
}
