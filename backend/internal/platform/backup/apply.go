package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// move is one rename, kept so it can be undone.
type move struct{ from, to string }

// ApplyPending puts a staged restore in place. It must run at start, before anything opens a file in the data folder.
// Each top-level entry the backup holds replaces the one of the same name (a database with its side files); what it
// replaces goes to PreviousDir, which keeps only the last restore's. Entries the backup does not hold are left alone.
// A failure puts every entry back as it was. An unfinished upload (no ready mark) is removed. applied says a restore
// was put in place.
func ApplyPending(root string) (sum Summary, applied bool, err error) {
	pending := filepath.Join(root, PendingDir)
	sum, ok := Pending(root)
	if !ok {
		if rerr := os.RemoveAll(pending); rerr != nil {
			return Summary{}, false, fmt.Errorf("remove an unfinished upload: %w", rerr)
		}
		return Summary{}, false, nil
	}
	prev := filepath.Join(root, PreviousDir)
	if err := os.RemoveAll(prev); err != nil {
		return Summary{}, false, fmt.Errorf("clear the earlier restore's copy: %w", err)
	}
	if err := os.Mkdir(prev, dirMode); err != nil {
		return Summary{}, false, fmt.Errorf("make the restore's copy folder: %w", err)
	}
	names, err := stagedNames(pending)
	if err != nil {
		return Summary{}, false, err
	}
	aside, err := moveAll(asideMoves(root, prev, names))
	if err != nil {
		undo(aside)
		return Summary{}, false, fmt.Errorf("move the current data aside: %w", err)
	}
	placed, err := moveAll(placeMoves(root, pending, names))
	if err != nil {
		undo(placed)
		undo(aside)
		return Summary{}, false, fmt.Errorf("put the backup in place: %w", err)
	}
	if err := os.RemoveAll(pending); err != nil {
		return sum, true, fmt.Errorf("remove the restore folder: %w", err)
	}
	return sum, true, nil
}

// stagedNames lists the top-level entries of the pending folder, without its mark.
func stagedNames(pending string) ([]string, error) {
	list, err := os.ReadDir(pending)
	if err != nil {
		return nil, fmt.Errorf("read the restore folder: %w", err)
	}
	var names []string
	for _, e := range list {
		if e.Name() != readyMarker {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// asideMoves are the renames that take the current entries out of the way: each name, and a database's side files,
// which belong to the database being replaced and would be read against the restored one.
func asideMoves(root, prev string, names []string) []move {
	var moves []move
	for _, name := range names {
		related := []string{name}
		if strings.HasSuffix(name, dbSuffix) {
			for _, s := range sqliteSidecars {
				related = append(related, name+s)
			}
		}
		for _, n := range related {
			moves = append(moves, move{from: filepath.Join(root, n), to: filepath.Join(prev, n)})
		}
	}
	return moves
}

func placeMoves(root, pending string, names []string) []move {
	moves := make([]move, 0, len(names))
	for _, name := range names {
		moves = append(moves, move{from: filepath.Join(pending, name), to: filepath.Join(root, name)})
	}
	return moves
}

// moveAll renames in order, skipping a source that does not exist, and returns the renames done.
func moveAll(moves []move) ([]move, error) {
	var done []move
	for _, m := range moves {
		if _, err := os.Lstat(m.from); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := os.Rename(m.from, m.to); err != nil {
			return done, err
		}
		done = append(done, m)
	}
	return done, nil
}

// undo reverses renames, last first. It is best effort: it runs only after a failure, which is reported.
func undo(done []move) {
	for i := len(done) - 1; i >= 0; i-- {
		_ = os.Rename(done[i].to, done[i].from)
	}
}
