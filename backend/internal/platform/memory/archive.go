package memory

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"
)

// Archive: facts the operator retires without deleting them. An archived fact sits in memories_archive, outside every
// search, index and injection query (they all read the live table), and can be restored. This is the cheap first slice
// of the reviewed consolidation plan (docs/PLANS/memory/memory-recall-and-dream-plan.md, Phase 4): a deterministic
// sweep proposes, the operator approves, and every move is recoverable by id or by run.

// StaleAfterDays is how old a never-used fact must be before the sweep proposes it (the plan's D3 threshold).
const StaleAfterDays = 30

const archiveSQL = `
CREATE TABLE IF NOT EXISTS memories_archive (
    id             INTEGER PRIMARY KEY,
    workspace_id   TEXT NOT NULL,
    memory_type    TEXT NOT NULL,
    title          TEXT NOT NULL,
    content        TEXT NOT NULL,
    tags           TEXT NOT NULL,
    source         TEXT NOT NULL,
    priority       INTEGER NOT NULL,
    injected_count INTEGER NOT NULL,
    searched_count INTEGER NOT NULL,
    last_used_at   DATETIME,
    created_at     DATETIME NOT NULL,
    updated_at     DATETIME NOT NULL,
    kind           TEXT NOT NULL,
    why            TEXT NOT NULL,
    expires_at     DATETIME,
    archived_at    DATETIME NOT NULL,
    archive_run    TEXT NOT NULL,
    archive_reason TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_memories_archive_ws ON memories_archive(workspace_id, archive_run);
`

// archiveColumns are the fact's own columns, in the order both tables list them for a move.
const archiveColumns = `id, workspace_id, memory_type, title, content, tags, source, priority, injected_count, searched_count, last_used_at, created_at, updated_at, kind, why, expires_at`

// staleSQL selects the sweep's candidates before the exemptions that need the tags (hot) are applied in Go: long-term facts
// never injected nor searched, neither created, edited nor reviewed (kept or restored) within the window, with no expiry of their own (the reaper
// handles those), not pinned (priority high) and not about the user.
const staleSQL = selectColumnsSQL + ` FROM memories
WHERE workspace_id = ? AND memory_type = 'long_term' AND injected_count = 0 AND searched_count = 0 AND last_used_at IS NULL
  AND created_at <= ? AND updated_at <= ? AND (reviewed_at IS NULL OR reviewed_at <= ?) AND expires_at IS NULL AND priority < ? AND kind <> 'user'
ORDER BY created_at, id`

// StaleProposal is a fact the sweep suggests retiring, with the reason in words.
type StaleProposal struct {
	MemoryEntry
	Reason string `json:"reason"`
}

// StaleProposals lists the workspace's facts that were never used and have not been touched for StaleAfterDays. It
// changes nothing.
func (s *Store) StaleProposals(ctx context.Context, wsID string, now time.Time) ([]StaleProposal, error) {
	// Uses recorded in memory but not yet written would otherwise be invisible here.
	if err := s.FlushUsage(ctx); err != nil {
		return nil, fmt.Errorf("memory stale: %w", err)
	}
	cutoff := now.UTC().AddDate(0, 0, -StaleAfterDays).Format(sqliteDateTimeFormat)
	rows, err := s.db.QueryContext(ctx, staleSQL, wsID, cutoff, cutoff, cutoff, PriorityHigh)
	if err != nil {
		return nil, fmt.Errorf("memory stale: %w", err)
	}
	defer rows.Close()
	entries, err := scanRows(rows)
	if err != nil {
		return nil, fmt.Errorf("memory stale: %w", err)
	}
	out := []StaleProposal{}
	for _, e := range entries {
		if e.IsHot() {
			continue // always-loaded facts are used by definition
		}
		out = append(out, StaleProposal{MemoryEntry: e, Reason: fmt.Sprintf("never used, and not touched for %d days or more", StaleAfterDays)})
	}
	return out, nil
}

// ArchiveResult says which of the asked ids moved and which were left alone (not found, or not eligible any more).
type ArchiveResult struct {
	Archived []int64 `json:"archived"`
	Skipped  []int64 `json:"skipped"`
}

// ArchiveStale moves the asked facts into the archive under one new run id and returns it. A fact the sweep would not
// propose now (used since, edited, hot, pinned, another workspace's) is skipped, so a stale review screen cannot retire
// a fact that has become useful. Nothing is deleted: RestoreArchived undoes it.
func (s *Store) ArchiveStale(ctx context.Context, wsID string, ids []int64, now time.Time) (string, ArchiveResult, error) {
	props, err := s.StaleProposals(ctx, wsID, now)
	if err != nil {
		return "", ArchiveResult{Archived: []int64{}, Skipped: []int64{}}, err
	}
	eligible := map[int64]string{}
	for _, p := range props {
		eligible[p.ID] = p.Reason
	}
	return s.archiveEligible(ctx, wsID, ids, now, eligible)
}

// archiveEligible moves the asked ids that appear in eligible (id to the reason recorded) under one new run id; every other id is
// skipped. Both reviewed sweeps (stale, duplicates) end here, so the move, the run and the undo are the same for each.
func (s *Store) archiveEligible(ctx context.Context, wsID string, ids []int64, now time.Time, eligible map[int64]string) (string, ArchiveResult, error) {
	res := ArchiveResult{Archived: []int64{}, Skipped: []int64{}}
	run, err := newArchiveRun()
	if err != nil {
		return "", res, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", res, fmt.Errorf("memory archive: %w", err)
	}
	defer tx.Rollback()
	stamp := now.UTC().Format(sqliteDateTimeFormat)
	for _, id := range uniqueIDs(ids) {
		reason, ok := eligible[id]
		if !ok {
			res.Skipped = append(res.Skipped, id)
			continue
		}
		moved, err := moveToArchive(ctx, tx, wsID, id, stamp, run, reason)
		if err != nil {
			return "", ArchiveResult{Archived: []int64{}, Skipped: []int64{}}, err
		}
		if !moved {
			res.Skipped = append(res.Skipped, id) // the row vanished between the sweep and the move
			continue
		}
		res.Archived = append(res.Archived, id)
	}
	if err := tx.Commit(); err != nil {
		return "", ArchiveResult{Archived: []int64{}, Skipped: []int64{}}, fmt.Errorf("memory archive: %w", err)
	}
	if len(res.Archived) == 0 {
		return "", res, nil // nothing moved: there is no run to roll back
	}
	return run, res, nil
}

// moveToArchive copies one fact into the archive and removes it; false means the row was gone.
func moveToArchive(ctx context.Context, tx *sql.Tx, wsID string, id int64, stamp, run, reason string) (bool, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO memories_archive (`+archiveColumns+`, archived_at, archive_run, archive_reason)
		SELECT `+archiveColumns+`, ?, ?, ? FROM memories WHERE workspace_id = ? AND id = ?`, stamp, run, reason, wsID, id)
	if err != nil {
		return false, fmt.Errorf("memory archive copy: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memories WHERE workspace_id = ? AND id = ?`, wsID, id); err != nil {
		return false, fmt.Errorf("memory archive remove: %w", err)
	}
	return true, nil
}

// KeepFacts marks facts as reviewed, so the sweep leaves them alone for StaleAfterDays. It is not an edit: updated_at, which
// orders the index, does not move. Returns how many of the ids are facts of the workspace.
func (s *Store) KeepFacts(ctx context.Context, wsID string, ids []int64, now time.Time) (int, error) {
	stamp := now.UTC().Format(sqliteDateTimeFormat)
	n := 0
	for _, id := range ids {
		res, err := s.db.ExecContext(ctx, `UPDATE memories SET reviewed_at = ? WHERE workspace_id = ? AND id = ?`, stamp, wsID, id)
		if err != nil {
			return n, fmt.Errorf("memory keep: %w", err)
		}
		if c, _ := res.RowsAffected(); c > 0 {
			n++
		}
	}
	return n, nil
}

// uniqueIDs drops repeats, keeping the first of each, so a repeated id is neither moved twice nor reported as skipped.
func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func newArchiveRun() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("memory archive run id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// withExtras lets scanMemoryEntry read a row that has columns after the fact's own.
type withExtras struct {
	rows  *sql.Rows
	extra []any
}

func (w withExtras) Scan(dest ...any) error { return w.rows.Scan(append(dest, w.extra...)...) }

// ArchivedEntry is an archived fact with when, in which run and why it was archived.
type ArchivedEntry struct {
	MemoryEntry
	ArchivedAt string `json:"archived_at"`
	Run        string `json:"run"`
	Reason     string `json:"reason"`
}

// ListArchived returns the workspace's archived facts, newest archive first.
func (s *Store) ListArchived(ctx context.Context, wsID string) ([]ArchivedEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+archiveColumns+`, archived_at, archive_run, archive_reason FROM memories_archive
		WHERE workspace_id = ? ORDER BY archived_at DESC, id DESC`, wsID)
	if err != nil {
		return nil, fmt.Errorf("memory list archived: %w", err)
	}
	defer rows.Close()
	out := []ArchivedEntry{}
	for rows.Next() {
		var a ArchivedEntry
		e, err := scanMemoryEntry(withExtras{rows, []any{&a.ArchivedAt, &a.Run, &a.Reason}})
		if err != nil {
			return nil, fmt.Errorf("memory list archived: %w", err)
		}
		a.MemoryEntry = e
		out = append(out, a)
	}
	return out, rows.Err()
}

// RestoreArchived moves archived facts back, either the listed ids or (when run is not empty) every fact of that run. A
// fact whose text was saved again meanwhile is skipped instead of duplicated. A restored fact is stamped as reviewed
// (reviewed_at, not updated_at, which orders the index) so the sweep does not propose it again at once. Returns how many came back and the ids left in the archive.
func (s *Store) RestoreArchived(ctx context.Context, wsID string, ids []int64, run string) (int, []int64, error) {
	if run != "" {
		runIDs, err := s.archivedRunIDs(ctx, wsID, run)
		if err != nil {
			return 0, nil, err
		}
		ids = append(ids, runIDs...)
	}
	ids = uniqueIDs(ids)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("memory restore: %w", err)
	}
	defer tx.Rollback()
	stamp := time.Now().UTC().Format(sqliteDateTimeFormat)
	restored, skipped := 0, []int64{}
	for _, id := range ids {
		ok, err := restoreOne(ctx, tx, wsID, id, stamp)
		if err != nil {
			return 0, nil, err
		}
		if ok {
			restored++
		} else {
			skipped = append(skipped, id)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, fmt.Errorf("memory restore: %w", err)
	}
	return restored, skipped, nil
}

func (s *Store) archivedRunIDs(ctx context.Context, wsID, run string) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM memories_archive WHERE workspace_id = ? AND archive_run = ? ORDER BY id`, wsID, run)
	if err != nil {
		return nil, fmt.Errorf("memory restore run: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("memory restore run: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// restoreOne moves one fact back; false means it was left in the archive (not there, or the same text is live again).
func restoreOne(ctx context.Context, tx *sql.Tx, wsID string, id int64, stamp string) (bool, error) {
	var dup int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM memories_archive a JOIN memories m ON m.workspace_id = a.workspace_id AND m.content = a.content
		WHERE a.workspace_id = ? AND a.id = ?`, wsID, id).Scan(&dup)
	if err != nil {
		return false, fmt.Errorf("memory restore check: %w", err)
	}
	if dup > 0 {
		return false, nil
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO memories (`+archiveColumns+`, reviewed_at)
		SELECT `+archiveColumns+`, ?
		FROM memories_archive WHERE workspace_id = ? AND id = ?`, stamp, wsID, id)
	if err != nil {
		return false, fmt.Errorf("memory restore copy: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memories_archive WHERE workspace_id = ? AND id = ?`, wsID, id); err != nil {
		return false, fmt.Errorf("memory restore remove: %w", err)
	}
	return true, nil
}
