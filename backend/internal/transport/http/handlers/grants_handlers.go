package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

// GrantHandlers serve a workspace's granted folders (ADR-0094). Only the owner widens the list: adding a folder or changing read to write
// is the one step-up route (PUT), and the narrow route refuses any change that is not narrower. The generic workspace and settings writes
// keep the stored grants whatever they are sent, so there is no other way in.
type GrantHandlers struct {
	ws         WorkspaceService
	rules      func() tools.GrantRules
	noticePath string
	// confined says whether the kernel holds the terminal's shell to the granted folders on this computer; nil means it does not.
	confined func() bool
}

// NewGrantHandlers serves grants over the workspace store. rules are the machine's exclusions; noticePath is the file that holds the
// one-time notice of the move from the old lists (it may not exist).
func NewGrantHandlers(ws WorkspaceService, rules func() tools.GrantRules, noticePath string) *GrantHandlers {
	return &GrantHandlers{ws: ws, rules: rules, noticePath: noticePath}
}

// WithConfinement tells the page whether this computer's kernel confines the terminal, read from what the sandbox enforces and not from the system's name.
func (h *GrantHandlers) WithConfinement(confined func() bool) *GrantHandlers {
	h.confined = confined
	return h
}

type grantsRequest struct {
	Workspace string               `json:"workspace"`
	Grants    []models.FolderGrant `json:"grants"`
}

// grantChange is what one entry of a request does to the stored list.
type grantChange string

const (
	changeAdded     grantChange = "added"
	changeWidened   grantChange = "widened"
	changeNarrowed  grantChange = "narrowed"
	changeUnchanged grantChange = "unchanged"
	changeRemoved   grantChange = "removed"
)

type grantVerdict struct {
	Path    string           `json:"path"`
	Mode    models.GrantMode `json:"mode"`
	Change  grantChange      `json:"change"`
	Refused string           `json:"refused,omitempty"`
}

type grantsPlan struct {
	Verdicts []grantVerdict       `json:"verdicts"`
	Widens   bool                 `json:"widens"`
	Refused  bool                 `json:"refused"`
	Result   []models.FolderGrant `json:"-"`
}

// planGrants judges a requested list against the stored one. An added folder is checked against the exclusions and recorded by its real
// path; a folder already stored keeps its stored path, so a narrowing never needs the folder to exist.
func planGrants(stored, requested []models.FolderGrant, rules tools.GrantRules) grantsPlan {
	have := make(map[string]models.FolderGrant, len(stored))
	for _, g := range stored {
		have[grantKey(g.Path)] = g
	}
	plan := grantsPlan{Verdicts: []grantVerdict{}, Result: []models.FolderGrant{}}
	seen := map[string]bool{}
	for _, g := range requested {
		key := grantKey(g.Path)
		v := judgeGrant(g, have[key], seen[key], rules)
		seen[key] = true
		plan.Widens = plan.Widens || v.Change == changeAdded || v.Change == changeWidened
		plan.Refused = plan.Refused || v.Refused != ""
		plan.Verdicts = append(plan.Verdicts, v)
		if v.Refused == "" {
			plan.Result = append(plan.Result, models.FolderGrant{Path: v.Path, Mode: g.Mode})
		}
	}
	for _, g := range stored {
		if !seen[grantKey(g.Path)] {
			plan.Verdicts = append(plan.Verdicts, grantVerdict{Path: g.Path, Mode: g.Mode, Change: changeRemoved})
		}
	}
	return plan
}

// judgeGrant says what one requested entry does. old is the stored entry for the same folder (zero Path when there is none) and listed
// whether the request already named the folder.
func judgeGrant(g, old models.FolderGrant, listed bool, rules tools.GrantRules) grantVerdict {
	v := grantVerdict{Path: g.Path, Mode: g.Mode, Change: changeUnchanged}
	switch {
	case !g.Mode.Valid():
		v.Refused = "the mode is read or write"
	case listed:
		v.Refused = "it is listed twice"
	case old.Path == "":
		v.Change = changeAdded
		if real, err := rules.CheckGrant(g.Path); err != nil {
			v.Refused = err.Error()
		} else {
			v.Path = real
		}
	default:
		v.Path = old.Path // the stored spelling, so a request in another spelling of the same folder changes nothing
		switch {
		case old.Mode == models.GrantRead && g.Mode == models.GrantWrite:
			v.Change = changeWidened
		case old.Mode == models.GrantWrite && g.Mode == models.GrantRead:
			v.Change = changeNarrowed
		}
	}
	return v
}

// grantKey is a folder's identity for comparing a request with the stored list: its real path when it exists, else the cleaned one.
func grantKey(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return filepath.Clean(p)
}

func (h *GrantHandlers) platformNote() string {
	const common = "The file tools may read a read folder and change a write folder. The terminal may name write folders only, because its command parser cannot tell a read from a change. "
	if h.confined != nil && h.confined() {
		return common + "The kernel confines the terminal's shell to the workspace and the write folders (it may read the read folders)."
	}
	return common + "On this computer the kernel does not confine the terminal: a command that builds a path while it runs (for example cat $(cat p.txt)) can reach files outside this list. Keep keys and secrets out of the folders you grant."
}

type grantsResponse struct {
	Grants   []models.FolderGrant `json:"grants"`
	Platform string               `json:"platform"`
	Moved    json.RawMessage      `json:"moved,omitempty"`
}

// workspaceFor reads the workspace id of a request body or query and the stored config; it answers the error itself.
func (h *GrantHandlers) workspaceFor(w http.ResponseWriter, id string) (*models.WorkspaceConfig, bool) {
	if id == "" || !validateID(id) {
		respondError(w, http.StatusBadRequest, "invalid workspace")
		return nil, false
	}
	cfg, err := h.ws.GetConfig(id)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return nil, false
	}
	return cfg, true
}

func storedGrants(cfg *models.WorkspaceConfig) []models.FolderGrant {
	if cfg == nil {
		return []models.FolderGrant{}
	}
	return append([]models.FolderGrant{}, cfg.Grants...)
}

// rulesFor are the exclusions with the workspace's own blocked names added.
func (h *GrantHandlers) rulesFor(cfg *models.WorkspaceConfig) tools.GrantRules {
	r := h.rules()
	var user []string
	if cfg != nil && cfg.Guardrails != nil {
		user = cfg.Guardrails.FileSystem.BlockedFilenames
	}
	r.BlockedNames = tools.EffectiveBlockedFilenames(user)
	return r
}

// Get lists the workspace's granted folders, what a grant means on this computer, and the notice of the move from the old lists when it is still waiting.
func (h *GrantHandlers) Get(w http.ResponseWriter, r *http.Request) {
	cfg, ok := h.workspaceFor(w, r.URL.Query().Get("workspace"))
	if !ok {
		return
	}
	resp := grantsResponse{Grants: storedGrants(cfg), Platform: h.platformNote()}
	if data, err := os.ReadFile(h.noticePath); err == nil && json.Valid(data) {
		resp.Moved = data
	}
	respondJSON(w, resp)
}

// Preview says what saving a list would change, folder by folder, and whether it widens. It changes nothing.
func (h *GrantHandlers) Preview(w http.ResponseWriter, r *http.Request) {
	var req grantsRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	cfg, ok := h.workspaceFor(w, req.Workspace)
	if !ok {
		return
	}
	respondJSON(w, planGrants(storedGrants(cfg), req.Grants, h.rulesFor(cfg)))
}

// Put saves a list that may widen. It is a step-up route: the passphrase was asked for shortly before, and a token cannot give it.
func (h *GrantHandlers) Put(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, true)
}

// Narrow saves a list that only removes folders or turns write into read. Anything wider is refused here and belongs to Put.
func (h *GrantHandlers) Narrow(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, false)
}

func (h *GrantHandlers) save(w http.ResponseWriter, r *http.Request, mayWiden bool) {
	var req grantsRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	cfg, ok := h.workspaceFor(w, req.Workspace)
	if !ok {
		return
	}
	plan := planGrants(storedGrants(cfg), req.Grants, h.rulesFor(cfg))
	if plan.Refused {
		writeJSONError(w, http.StatusUnprocessableEntity, "a folder cannot be granted: "+firstRefusal(plan))
		return
	}
	if plan.Widens && !mayWiden {
		writeJSONError(w, http.StatusForbidden, "adding a folder or letting the assistant change one needs your passphrase")
		return
	}
	if err := h.ws.MutateConfig(req.Workspace, func(c *models.WorkspaceConfig) error {
		c.Grants = plan.Result
		return nil
	}); err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = os.Remove(h.noticePath) // the owner has seen the notice and decided
	respondJSON(w, grantsResponse{Grants: plan.Result, Platform: h.platformNote()})
}

func firstRefusal(p grantsPlan) string {
	for _, v := range p.Verdicts {
		if v.Refused != "" {
			return fmt.Sprintf("%s: %s", v.Path, v.Refused)
		}
	}
	return ""
}

// keepGrants puts the stored granted folders back into a config a generic write is about to store: only the grants routes change them.
func keepGrants(next, stored *models.WorkspaceConfig) {
	next.Grants = nil
	if stored != nil {
		next.Grants = stored.Grants
	}
}
