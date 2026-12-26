package persistence

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRetiredFilesAreDeletedAndNothingElse(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"network-capture-window.json", "network-capture-window.json" + corruptSuffix, "device-ports.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := NewRetiredFiles(dir)
	for range 2 { // the second time there is nothing left, which is no error
		if err := r.Delete(); err != nil {
			t.Fatal(err)
		}
	}
	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 1 || left[0].Name() != "device-ports.json" {
		t.Fatalf("left = %v, err = %v", left, err)
	}
}
