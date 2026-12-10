package backup

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// TestSnapshotHoldsWhatTheWALHolds: rows still in the WAL of a database the service keeps open are in the snapshot.
func TestSnapshotHoldsWhatTheWALHolds(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "live.db")
	openWAL(t, src, "one", "two")
	if _, err := os.Stat(src + "-wal"); err != nil {
		t.Fatalf("the test needs a WAL file beside the database: %v", err)
	}
	dst := filepath.Join(dir, "snap.db")
	if err := snapshotDB(context.Background(), src, dst); err != nil {
		t.Fatalf("snapshotDB: %v", err)
	}
	db, err := sql.Open(sqliteDriver, readOnlyDSN(dst))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM notes").Scan(&n); err != nil || n != 2 {
		t.Fatalf("snapshot rows = %d, %v; want 2", n, err)
	}
	if err := checkDB(context.Background(), dst); err != nil {
		t.Fatalf("checkDB on a good snapshot: %v", err)
	}
}

func TestCheckDBRefusesAFileThatIsNotADatabase(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.db")
	writeFile(t, p, "this is not a database, only text long enough to look like a header of one....")
	if err := checkDB(context.Background(), p); err == nil {
		t.Fatal("checkDB accepted a text file")
	}
}

func TestReadOnlyDSNEscapesThePath(t *testing.T) {
	got := readOnlyDSN("/data/a b?c.db")
	want := "file:/data/a%20b%3Fc.db?_pragma=busy_timeout%285000%29&mode=ro"
	if got != want {
		t.Fatalf("readOnlyDSN = %q, want %q", got, want)
	}
}
