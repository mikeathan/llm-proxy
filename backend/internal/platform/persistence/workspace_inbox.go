package persistence

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// The inbox of a "file" trigger: a directory of the workspace where a person (or another tool) drops files, and the two folders a finished run sorts
// them into. Everything goes through the workspace's os.Root, so a symlink or a ".." cannot reach outside it.

// The subfolders of an inbox: a file whose run completed moves to InboxDone, one whose run failed to InboxFailed.
const (
	InboxDone   = "done"
	InboxFailed = "failed"
)

// InboxFile is one regular file waiting in an inbox, as it looked when listed. Size and ModTime let a caller tell a file that is still being written
// (they changed since the last look) from one that is complete.
type InboxFile struct {
	Name    string
	Size    int64
	ModTime time.Time
}

// ListInbox lists the regular files of dir (a workspace-relative path, "." for the workspace itself) whose name matches pattern (path.Match syntax). A missing
// directory is an empty inbox. Dotfiles, subdirectories and symlinks are never listed: a link could name a file outside the workspace.
func (m *WorkspaceManager) ListInbox(workspaceID, dir, pattern string) ([]InboxFile, error) {
	var files []InboxFile
	err := m.withWorkspaceRoot(workspaceID, false, func(root *os.Root) error {
		d, err := root.Open(dir)
		if err != nil {
			return err
		}
		defer d.Close()
		entries, err := d.ReadDir(-1)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if ok, _ := path.Match(pattern, name); !ok {
				continue
			}
			info, err := root.Lstat(path.Join(dir, name))
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			files = append(files, InboxFile{Name: name, Size: info.Size(), ModTime: info.ModTime()})
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return files, err
}

// MoveInbox moves dir/name into dir/sub (InboxDone or InboxFailed), creating sub if needed. When a file of that name is already there the moved one gets a
// timestamp before its extension, so nothing is overwritten. A file that is already gone is not an error.
func (m *WorkspaceManager) MoveInbox(workspaceID, dir, name, sub string, at time.Time) error {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("inbox file name %q is not a plain name", name)
	}
	if sub != InboxDone && sub != InboxFailed {
		return fmt.Errorf("inbox folder %q is not one of %s, %s", sub, InboxDone, InboxFailed)
	}
	return m.withWorkspaceRoot(workspaceID, false, func(root *os.Root) error {
		from := path.Join(dir, name)
		if _, err := root.Lstat(from); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		target := path.Join(dir, sub)
		if err := root.MkdirAll(target, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", target, err)
		}
		to := path.Join(target, name)
		if _, err := root.Lstat(to); err == nil {
			ext := path.Ext(name)
			to = path.Join(target, strings.TrimSuffix(name, ext)+"-"+at.UTC().Format("20060102T150405")+ext)
		}
		return root.Rename(from, to)
	})
}
