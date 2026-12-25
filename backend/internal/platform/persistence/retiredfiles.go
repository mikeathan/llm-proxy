package persistence

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// retiredFileNames are the files of removed features. An upgrade leaves them where they are; a factory reset still has to delete them, because
// they hold addresses seen on the operator's network.
var retiredFileNames = []string{
	"network-capture-window.json", // the last capture_window summary, removed 2026-12-25 (ADR-0190)
}

// RetiredFiles deletes what removed features left in the data folder.
type RetiredFiles struct{ dir string }

// NewRetiredFiles names the data folder. Nothing is read or deleted until Delete.
func NewRetiredFiles(dir string) RetiredFiles { return RetiredFiles{dir: dir} }

// Delete removes each file and any copy set aside as corrupt.
func (r RetiredFiles) Delete() error {
	for _, name := range retiredFileNames {
		path := filepath.Join(r.dir, name)
		for _, p := range []string{path, path + corruptSuffix} {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("failed to delete a removed feature's file: %w", err)
			}
		}
	}
	return nil
}
