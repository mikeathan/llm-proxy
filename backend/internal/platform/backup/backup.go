// Package backup makes a copy of the data folder that a person can download, and puts one back (plan
// cross-cutting/service-review-backlog, phase 8; audit 2026-12-09 feature 2).
//
// A backup is a gzip tar: a manifest (backup.json) first, then every top-level entry of the data folder the policy
// keeps. SQLite files are copied with VACUUM INTO, so a database in WAL mode is a consistent snapshot, never a file
// caught mid-write; their -wal and -shm files are never copied. The policy, not this package, says what is left out
// (keys, sign-in, logs, run history): this package only refuses names that start with a dot, which are its own.
//
// A restore happens in two steps. Stage unpacks an upload into a hidden folder of the data folder and checks it; the
// service then restarts, and ApplyPending, called at start before anything opens a file, swaps the staged entries in.
// What they replace is kept in a second hidden folder until the next restore.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// FormatVersion is the layout this code writes and reads. A newer one is refused rather than half read.
	FormatVersion = 1
	// ManifestName is the first entry of every backup.
	ManifestName = "backup.json"
	// PendingDir holds a checked upload until the next start applies it.
	PendingDir = ".restore-pending"
	// PreviousDir holds what the last restore replaced.
	PreviousDir = ".restore-previous"

	dbSuffix       = ".db"
	dirMode        = 0o700
	fileMode       = 0o600
	tempDirPattern = "llm-proxy-backup-*"
)

// sqliteSidecars are the files SQLite keeps beside a database. They belong to the live file, so a backup never
// carries them and a restore moves them aside with the database they belonged to.
var sqliteSidecars = []string{"-wal", "-shm", "-journal"}

// Policy is the data folder and the top-level names a backup leaves out.
type Policy struct {
	Root string
	// Exclude holds filepath.Match patterns over top-level names.
	Exclude []string
}

// Manifest describes a backup. Entries are the top-level names it holds.
type Manifest struct {
	Format  int       `json:"format"`
	Created time.Time `json:"created"`
	Version string    `json:"version"`
	Entries []string  `json:"entries"`
}

// Includes says whether a top-level name of the data folder belongs in a backup.
func (p Policy) Includes(name string) bool {
	if strings.HasPrefix(name, ".") || isSidecar(name) {
		return false
	}
	return !slices.ContainsFunc(p.Exclude, func(pattern string) bool {
		ok, _ := filepath.Match(pattern, name)
		return ok
	})
}

func isSidecar(name string) bool {
	return slices.ContainsFunc(sqliteSidecars, func(s string) bool { return strings.HasSuffix(name, dbSuffix+s) })
}

// entries lists the top-level names a backup of the folder holds, sorted.
func (p Policy) entries() ([]string, error) {
	list, err := os.ReadDir(p.Root)
	if err != nil {
		return nil, fmt.Errorf("read data folder: %w", err)
	}
	var names []string
	for _, e := range list {
		if p.Includes(e.Name()) && (e.IsDir() || e.Type().IsRegular()) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// Write streams a backup of the folder to w. Version names the program that made it.
func Write(ctx context.Context, w io.Writer, p Policy, version string) error {
	names, err := p.entries()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", tempDirPattern)
	if err != nil {
		return fmt.Errorf("make snapshot folder: %w", err)
	}
	defer os.RemoveAll(tmp)

	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	b := writer{ctx: ctx, tw: tw, root: p.Root, tmp: tmp}
	m := Manifest{Format: FormatVersion, Created: time.Now().UTC(), Version: version, Entries: names}
	if err := b.manifest(m); err != nil {
		return err
	}
	for _, name := range names {
		if err := b.entry(name); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("finish backup: %w", err)
	}
	return gz.Close()
}

// writer adds the folder's entries to one archive.
type writer struct {
	ctx  context.Context
	tw   *tar.Writer
	root string
	tmp  string
	n    int
}

func (b *writer) manifest(m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	hdr := &tar.Header{Name: ManifestName, Mode: fileMode, Size: int64(len(data)), ModTime: m.Created, Typeflag: tar.TypeReg}
	if err := b.tw.WriteHeader(hdr); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}
	_, err = b.tw.Write(data)
	return err
}

// entry adds one top-level entry: a file, or a folder and everything regular inside it. Links and devices are skipped.
func (b *writer) entry(name string) error {
	return filepath.WalkDir(filepath.Join(b.root, name), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		if err := b.ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(b.root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			return b.tw.WriteHeader(&tar.Header{Name: rel + "/", Mode: dirMode, Typeflag: tar.TypeDir, ModTime: time.Now().UTC()})
		case d.Type().IsRegular() && !isSidecar(d.Name()):
			return b.file(p, rel)
		}
		return nil
	})
}

// file adds one regular file; a database is added as a snapshot.
func (b *writer) file(src, name string) error {
	if strings.HasSuffix(name, dbSuffix) {
		b.n++
		snap := filepath.Join(b.tmp, fmt.Sprintf("%d%s", b.n, dbSuffix))
		if err := snapshotDB(b.ctx, src, snap); err != nil {
			return fmt.Errorf("copy database %s: %w", name, err)
		}
		defer os.Remove(snap)
		src = snap
	}
	f, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", name, err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", name, err)
	}
	hdr := &tar.Header{Name: path.Clean(name), Mode: fileMode, Size: fi.Size(), ModTime: fi.ModTime().UTC(), Typeflag: tar.TypeReg}
	if err := b.tw.WriteHeader(hdr); err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}
	// The size is fixed by the header: a file that grew since is cut at that size (written files are replaced by a
	// rename, so the open file does not change), and one that shrank is an error rather than a short archive.
	if _, err := io.CopyN(b.tw, f, fi.Size()); err != nil {
		return fmt.Errorf("copy %s: %w", name, err)
	}
	return nil
}
