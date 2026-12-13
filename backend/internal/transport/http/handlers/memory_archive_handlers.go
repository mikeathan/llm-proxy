package handlers

import (
	"fmt"
	"net/http"
	"time"

	"llm-proxy/internal/platform/memory"
)

// maxArchiveIDs bounds one archive or restore request.
const maxArchiveIDs = 500

// ListStale proposes the workspace's never-used old facts for archiving. It changes nothing: the operator reviews the
// list and sends the ids to ArchiveStale.
func (h *MemoryHandlers) ListStale(w http.ResponseWriter, r *http.Request) {
	vals, ok := requirePathParams(w, r, "workspace")
	if !ok {
		return
	}
	proposals, err := h.store.StaleProposals(r.Context(), vals[0], h.clock())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("sweep failed: %v", err))
		return
	}
	respondJSON(w, map[string]any{"proposals": proposals, "after_days": memory.StaleAfterDays})
}

type archiveRequest struct {
	IDs []int64 `json:"ids"`
}

// ArchiveStale moves the named facts into the archive. Facts the sweep would not propose now are skipped and reported.
func (h *MemoryHandlers) ArchiveStale(w http.ResponseWriter, r *http.Request) {
	vals, ok := requirePathParams(w, r, "workspace")
	if !ok {
		return
	}
	var req archiveRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > maxArchiveIDs {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("ids must name between 1 and %d facts", maxArchiveIDs))
		return
	}
	run, res, err := h.store.ArchiveStale(r.Context(), vals[0], req.IDs, h.clock())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("archive failed: %v", err))
		return
	}
	respondJSON(w, map[string]any{"run": run, "archived": res.Archived, "skipped": res.Skipped})
}

// ListArchived returns the workspace's archived facts.
func (h *MemoryHandlers) ListArchived(w http.ResponseWriter, r *http.Request) {
	vals, ok := requirePathParams(w, r, "workspace")
	if !ok {
		return
	}
	archived, err := h.store.ListArchived(r.Context(), vals[0])
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("list failed: %v", err))
		return
	}
	respondJSON(w, map[string]any{"archived": archived})
}

type restoreRequest struct {
	IDs []int64 `json:"ids"`
	Run string  `json:"run"`
}

// RestoreArchived brings archived facts back: the named ids, or every fact of one archive run (a rollback).
func (h *MemoryHandlers) RestoreArchived(w http.ResponseWriter, r *http.Request) {
	vals, ok := requirePathParams(w, r, "workspace")
	if !ok {
		return
	}
	var req restoreRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if (len(req.IDs) == 0 && req.Run == "") || len(req.IDs) > maxArchiveIDs {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("name a run, or between 1 and %d ids", maxArchiveIDs))
		return
	}
	restored, skipped, err := h.store.RestoreArchived(r.Context(), vals[0], req.IDs, req.Run)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("restore failed: %v", err))
		return
	}
	respondJSON(w, map[string]any{"restored": restored, "skipped": skipped})
}

type keepRequest struct {
	IDs []int64 `json:"ids"`
}

// KeepFacts marks facts as reviewed: the sweep leaves them alone for the same window it waits before proposing a fact.
func (h *MemoryHandlers) KeepFacts(w http.ResponseWriter, r *http.Request) {
	vals, ok := requirePathParams(w, r, "workspace")
	if !ok {
		return
	}
	var req keepRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > maxArchiveIDs {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("ids must name between 1 and %d facts", maxArchiveIDs))
		return
	}
	kept, err := h.store.KeepFacts(r.Context(), vals[0], req.IDs, h.clock())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("keep failed: %v", err))
		return
	}
	respondJSON(w, map[string]any{"kept": kept})
}

// clock is the time the sweep reads; a handler built without NewMemoryHandlers uses the real clock.
func (h *MemoryHandlers) clock() time.Time {
	if h.now == nil {
		return time.Now()
	}
	return h.now()
}

// ListDuplicates proposes the workspace's repeated facts: one to keep and the copies that could be archived. It changes nothing.
func (h *MemoryHandlers) ListDuplicates(w http.ResponseWriter, r *http.Request) {
	vals, ok := requirePathParams(w, r, "workspace")
	if !ok {
		return
	}
	groups, err := h.store.DuplicateGroups(r.Context(), vals[0])
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("sweep failed: %v", err))
		return
	}
	if groups == nil {
		groups = []memory.DuplicateGroup{}
	}
	respondJSON(w, map[string]any{"groups": groups})
}

// ArchiveDuplicates archives the named copies (never a group's kept fact) as one run the restore call undoes.
func (h *MemoryHandlers) ArchiveDuplicates(w http.ResponseWriter, r *http.Request) {
	vals, ok := requirePathParams(w, r, "workspace")
	if !ok {
		return
	}
	var req archiveRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > maxArchiveIDs {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("ids must name between 1 and %d facts", maxArchiveIDs))
		return
	}
	run, res, err := h.store.ArchiveDuplicates(r.Context(), vals[0], req.IDs, h.clock())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("archive failed: %v", err))
		return
	}
	respondJSON(w, map[string]any{"run": run, "archived": res.Archived, "skipped": res.Skipped})
}
