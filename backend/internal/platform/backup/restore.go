package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// The reasons an upload is refused. Nothing is staged when any of them is returned.
var (
	ErrNotBackup   = errors.New("the file is not a backup of this service")
	ErrNewerFormat = errors.New("the backup was made by a newer version; update this service first")
	ErrTooLarge    = errors.New("the backup is larger than this service accepts")
	ErrUnsafeEntry = errors.New("the backup holds a file a backup of this service never holds")
	ErrDamaged     = errors.New("a database in the backup is damaged")
)

const (
	readyMarker     = ".ready"
	maxManifestSize = 64 << 10
)

// Limits bound what an upload may unpack to.
type Limits struct {
	MaxFileBytes  int64
	MaxTotalBytes int64
	MaxEntries    int
}

// Summary is what a staged backup holds.
type Summary struct {
	Manifest
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

// Stage unpacks a backup into the pending folder and checks it. A restore is applied at the next start
// (ApplyPending). A staged restore already waiting is replaced.
func Stage(ctx context.Context, r io.Reader, p Policy, lim Limits) (Summary, error) {
	dir := filepath.Join(p.Root, PendingDir)
	if err := os.RemoveAll(dir); err != nil {
		return Summary{}, fmt.Errorf("clear the earlier upload: %w", err)
	}
	if err := os.Mkdir(dir, dirMode); err != nil {
		return Summary{}, fmt.Errorf("make the restore folder: %w", err)
	}
	sum, err := unpack(ctx, r, dir, p, lim)
	if err == nil {
		err = checkDatabases(ctx, dir)
	}
	if err == nil {
		err = writeReady(dir, sum)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return Summary{}, err
	}
	return sum, nil
}

// CancelPending drops a staged restore that has not been applied.
func CancelPending(root string) error {
	return os.RemoveAll(filepath.Join(root, PendingDir))
}

// unpacker writes one archive's entries into the pending folder, refusing anything a backup never holds.
type unpacker struct {
	ctx  context.Context
	root *os.Root
	pol  Policy
	lim  Limits
	sum  Summary
	n    int
}

func unpack(ctx context.Context, r io.Reader, dir string, p Policy, lim Limits) (Summary, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return Summary{}, ErrNotBackup
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	m, err := readManifest(tr)
	if err != nil {
		return Summary{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Summary{}, err
	}
	defer root.Close()
	u := unpacker{ctx: ctx, root: root, pol: p, lim: lim, sum: Summary{Manifest: m}}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return u.sum, nil
		}
		if err != nil {
			return Summary{}, ErrNotBackup
		}
		if err := u.entry(hdr, tr); err != nil {
			return Summary{}, err
		}
	}
}

// readManifest reads the first entry, which every backup starts with.
func readManifest(tr *tar.Reader) (Manifest, error) {
	hdr, err := tr.Next()
	if err != nil || hdr.Name != ManifestName || hdr.Typeflag != tar.TypeReg || hdr.Size > maxManifestSize {
		return Manifest{}, ErrNotBackup
	}
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(tr, maxManifestSize)).Decode(&m); err != nil {
		return Manifest{}, ErrNotBackup
	}
	switch {
	case m.Format > FormatVersion:
		return Manifest{}, ErrNewerFormat
	case m.Format < 1:
		return Manifest{}, ErrNotBackup
	}
	return m, nil
}

func (u *unpacker) entry(hdr *tar.Header, r io.Reader) error {
	if err := u.ctx.Err(); err != nil {
		return err
	}
	if u.n++; u.n > u.lim.MaxEntries {
		return ErrTooLarge
	}
	name, err := u.vet(hdr.Name)
	if err != nil {
		return err
	}
	switch hdr.Typeflag {
	case tar.TypeDir:
		return u.root.MkdirAll(name, dirMode)
	case tar.TypeReg:
		return u.file(name, hdr.Size, r)
	}
	return ErrUnsafeEntry
}

// vet turns an archive name into a path inside the pending folder, or refuses it: an absolute name, one that climbs
// out, a top-level name the manifest does not list or the policy leaves out, and a SQLite side file.
func (u *unpacker) vet(raw string) (string, error) {
	clean := path.Clean(strings.TrimSuffix(raw, "/"))
	name := filepath.FromSlash(clean)
	if strings.Contains(raw, `\`) || !filepath.IsLocal(name) {
		return "", ErrUnsafeEntry
	}
	top, _, _ := strings.Cut(clean, "/")
	if !u.pol.Includes(top) || !slices.Contains(u.sum.Entries, top) || isSidecar(path.Base(clean)) {
		return "", ErrUnsafeEntry
	}
	return name, nil
}

func (u *unpacker) file(name string, size int64, r io.Reader) error {
	if size < 0 || size > u.lim.MaxFileBytes {
		return ErrTooLarge
	}
	if u.sum.Bytes += size; u.sum.Bytes > u.lim.MaxTotalBytes {
		return ErrTooLarge
	}
	if dir := filepath.Dir(name); dir != "." {
		if err := u.root.MkdirAll(dir, dirMode); err != nil {
			return err
		}
	}
	f, err := u.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return ErrUnsafeEntry // the same name twice
	}
	_, err = io.CopyN(f, r, size)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return ErrNotBackup
	}
	u.sum.Files++
	return nil
}

// checkDatabases opens every database the upload holds and asks SQLite whether it is whole.
func checkDatabases(ctx context.Context, dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && strings.HasSuffix(d.Name(), dbSuffix) {
			if err := checkDB(ctx, p); err != nil {
				return fmt.Errorf("%w: %s", ErrDamaged, filepath.Base(p))
			}
		}
		return nil
	})
}

// writeReady marks the pending folder whole; ApplyPending applies only a marked folder.
func writeReady(dir string, sum Summary) error {
	data, err := json.Marshal(sum)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, readyMarker), data, fileMode)
}

// Pending answers the staged restore waiting for the next start, if there is one.
func Pending(root string) (Summary, bool) {
	data, err := os.ReadFile(filepath.Join(root, PendingDir, readyMarker))
	if err != nil {
		return Summary{}, false
	}
	var sum Summary
	if json.Unmarshal(data, &sum) != nil {
		return Summary{}, false
	}
	return sum, true
}
