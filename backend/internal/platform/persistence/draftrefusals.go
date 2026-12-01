package persistence

import (
	"fmt"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"llm-proxy/models"
)

// draftRefusalsFileName holds a workspace's draft refusal counts beside its other internal files, outside the agent's workspace jail:
// only the draft_setup tool's refusal path writes it.
const draftRefusalsFileName = "draft-refusals.json"

const draftRefusalsLabel = "draft refusals"

// maxDraftRefusalRows bounds the file: the tool name is the only free part of a row, and an old, rarely seen row is dropped first.
const maxDraftRefusalRows = 200

var draftRefusalsMu sync.Mutex

func (m *WorkspaceManager) draftRefusalsPath(workspaceID string) string {
	return filepath.Join(m.resolver.InternalDir(workspaceID), draftRefusalsFileName)
}

// ReadDraftRefusals returns the workspace's refusal counts, most often refused first. A missing file is none, not an error.
func (m *WorkspaceManager) ReadDraftRefusals(workspaceID string) ([]models.DraftRefusal, error) {
	rows, err := readJSONFile[[]models.DraftRefusal](m.draftRefusalsPath(workspaceID), draftRefusalsLabel)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Count > rows[j].Count })
	return rows, nil
}

// RecordDraftRefusal adds one to the count for (tool, kind) and sets its last time, under one lock.
func (m *WorkspaceManager) RecordDraftRefusal(workspaceID, tool, kind string, at time.Time) error {
	draftRefusalsMu.Lock()
	defer draftRefusalsMu.Unlock()
	rows, err := readJSONFile[[]models.DraftRefusal](m.draftRefusalsPath(workspaceID), draftRefusalsLabel)
	if err != nil {
		return err
	}
	found := false
	for i := range rows {
		if rows[i].Tool == tool && rows[i].Kind == kind {
			rows[i].Count++
			rows[i].Last = at
			found = true
		}
	}
	if !found {
		rows = append(rows, models.DraftRefusal{Tool: tool, Kind: kind, Count: 1, Last: at})
	}
	if len(rows) > maxDraftRefusalRows {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Last.After(rows[j].Last) })
		rows = rows[:maxDraftRefusalRows]
	}
	if err := writeJSONFile(m.draftRefusalsPath(workspaceID), "draftrefusals-*.json.tmp", draftRefusalsLabel, rows); err != nil {
		return fmt.Errorf("failed to save the draft refusals: %w", err)
	}
	return nil
}
