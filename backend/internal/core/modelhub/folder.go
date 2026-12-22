package modelhub

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"llm-proxy/internal/platform/hostwatch"
)

// FolderState is whether models can be saved in the model folder.
type FolderState string

const (
	FolderReady FolderState = "ready"
	// FolderUnset: no model folder is chosen yet.
	FolderUnset FolderState = "unset"
	// FolderMissing: the chosen folder does not exist.
	FolderMissing FolderState = "missing"
	// FolderReadOnly: the system shows the folder to this service read-only (the service's own sandbox, or a read-only disk).
	FolderReadOnly FolderState = "read_only"
	// FolderDenied: the account the service runs as may not write there.
	FolderDenied FolderState = "denied"
)

// Folder is the model folder as a download finds it.
type Folder struct {
	Path      string      `json:"path"`
	State     FolderState `json:"state"`
	FreeBytes int64       `json:"free_bytes"`
}

const probePattern = ".llm-proxy-write-test-*"

// LookAtFolder tries the folder by making and removing an empty file: the permission bits alone do not show an access list or the
// service's sandbox.
func LookAtFolder(dir string) Folder {
	f := Folder{Path: dir, State: probe(dir)}
	if free, _, err := hostwatch.VolumeSpace(dir); err == nil {
		f.FreeBytes = int64(free) //nolint:gosec // free disk space is far below 2^63
	}
	return f
}

func probe(dir string) FolderState {
	if dir == "" {
		return FolderUnset
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		if errors.Is(err, fs.ErrPermission) {
			return FolderDenied
		}
		return FolderMissing
	}
	file, err := os.CreateTemp(dir, probePattern)
	switch {
	case err == nil:
		_ = file.Close()
		_ = os.Remove(file.Name())
		return FolderReady
	case errors.Is(err, syscall.EROFS):
		return FolderReadOnly
	}
	return FolderDenied
}

// heldNames are the names of the model files below dir, at any depth. The registry finds a model that moved by its file name alone, so a
// second file of the same name would make both ambiguous.
func heldNames(dir string) map[string]bool {
	held := map[string]bool{}
	if dir == "" {
		return held
	}
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && isGGUF(d.Name()) {
			held[d.Name()] = true
		}
		return nil
	})
	return held
}
