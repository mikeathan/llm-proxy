package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"

	"gopkg.in/yaml.v3"
)

// workspaceFiles are legacy metadata names reserved at the workspace root
// (they now live in the metadata root); a nested file of the same name is
// ordinary user content.
var workspaceFiles = []string{
	models.StateFilename,
	models.ConfigFilename,
}

// ErrRunNotFound is returned when a requested run ID has no history entry.
var ErrRunNotFound = errors.New("run not found")

// MaxRecentRuns caps the cross-workspace run feed returned by RecentRuns.
const MaxRecentRuns = 100

// WorkspaceManager handles atomic file I/O for workspaces with flock locking.
type WorkspaceManager struct {
	resolver *storage.PathResolver
	mu       sync.RWMutex
}

// NewWorkspaceManager creates a WorkspaceManager with the given path resolver.
func NewWorkspaceManager(r *storage.PathResolver) *WorkspaceManager {
	os.MkdirAll(r.WorkspacesRoot(), 0755)
	os.MkdirAll(r.MetadataRoot(), 0755)
	return &WorkspaceManager{resolver: r}
}

// ============================================================================
// Locking
// ============================================================================

func (m *WorkspaceManager) openLockFile(workspaceID string) (*os.File, error) {
	dirPath := m.resolver.WorkspaceDir(workspaceID)
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create workspace dir: %w", err)
	}
	if err := os.MkdirAll(m.resolver.InternalDir(workspaceID), 0755); err != nil {
		return nil, fmt.Errorf("failed to create internal dir: %w", err)
	}
	lockPath := m.resolver.Lock(workspaceID)
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("failed to open lock file: %w", err)
	}
	return f, nil
}

// AcquireLock acquires an exclusive flock on the workspace.
func (m *WorkspaceManager) AcquireLock(workspaceID string) (*os.File, error) {
	f, err := m.openLockFile(workspaceID)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, fmt.Errorf("failed to acquire flock: %w", err)
	}
	return f, nil
}

// TryAcquireLock attempts a non-blocking exclusive flock.
func (m *WorkspaceManager) TryAcquireLock(workspaceID string) (*os.File, error) {
	f, err := m.openLockFile(workspaceID)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("lock already held or unavailable: %w", err)
	}
	return f, nil
}

// ReleaseLock releases an exclusive flock.
func (m *WorkspaceManager) ReleaseLock(f *os.File) error {
	if f == nil {
		return nil
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN); err != nil {
		return fmt.Errorf("failed to release flock: %w", err)
	}
	return nil
}

// ============================================================================
// State
// ============================================================================

// ReadState reads state.json for a workspace. Returns empty state if absent.
func (m *WorkspaceManager) ReadState(workspaceID string) (*models.AgentState, error) {
	state := &models.AgentState{}
	path := m.resolver.State(workspaceID)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return state, nil
		}
		return state, fmt.Errorf("failed to read state.json: %w", err)
	}
	if err := json.Unmarshal(data, state); err != nil {
		fmt.Printf("FAILED TO DECODE %s: %v\n", path, err)
		return state, fmt.Errorf("failed to decode state.json: %w", err)
	}
	return state, nil
}

// RunOutcome is when an automation last ran and its error, if it failed.
type RunOutcome struct {
	Timestamp time.Time `json:"timestamp"`
	Error     string    `json:"error"`
}

// LastRunOutcomes reads only each automation's latest run time and error from state.json, so a caller that needs no more (the capability
// panel, ADR-0101) does not build every run's event log. A missing file is no runs.
func (m *WorkspaceManager) LastRunOutcomes(workspaceID string) (map[string]RunOutcome, error) {
	data, err := os.ReadFile(m.resolver.State(workspaceID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read state.json: %w", err)
	}
	var state struct {
		LastRuns map[string]*RunOutcome `json:"last_runs"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to decode state.json: %w", err)
	}
	out := make(map[string]RunOutcome, len(state.LastRuns))
	for name, r := range state.LastRuns {
		if r != nil {
			out[name] = *r
		}
	}
	return out, nil
}

// WriteState writes state.json atomically (temp file + rename + sync).
func (m *WorkspaceManager) WriteState(workspaceID string, state *models.AgentState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode state: %w", err)
	}
	return storage.WriteAtomic(m.resolver.State(workspaceID), "state-*.json.tmp", data, storage.ClassUserContent)
}

// ============================================================================
// Config
// ============================================================================

// ReadConfig reads config.yaml for a workspace. Returns empty config if absent.
func (m *WorkspaceManager) ReadConfig(workspaceID string) (*models.WorkspaceConfig, error) {
	cfg := &models.WorkspaceConfig{}
	path := m.resolver.Config(workspaceID)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("failed to read config.yaml: %w", err)
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		fmt.Printf("FAILED TO DECODE %s: %v\n", path, err)
		return cfg, fmt.Errorf("failed to decode config.yaml: %w", err)
	}
	return cfg, nil
}

// WriteConfig writes config.yaml atomically.
func (m *WorkspaceManager) WriteConfig(workspaceID string, cfg *models.WorkspaceConfig) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}
	return storage.WriteAtomic(m.resolver.Config(workspaceID), "config-*.yaml.tmp", data, storage.ClassUserContent)
}

// ============================================================================
// Heartbeat
// ============================================================================

// ReadHeartbeat reads heartbeat.md. Returns empty string if absent.
func (m *WorkspaceManager) ReadHeartbeat(workspaceID string) (string, error) {
	path := m.resolver.Heartbeat(workspaceID)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("failed to read heartbeat.md: %w", err)
	}
	return string(data), nil
}

// heartbeatStatusFile holds the last heartbeat check, beside state.json outside the agent's workspace jail.
const heartbeatStatusFile = "heartbeat-status.json"

// ReadHeartbeatStatus returns the last heartbeat check, nil when none has happened. An undecodable file is an error.
func (m *WorkspaceManager) ReadHeartbeatStatus(workspaceID string) (*models.HeartbeatStatus, error) {
	data, err := os.ReadFile(filepath.Join(m.resolver.InternalDir(workspaceID), heartbeatStatusFile))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read heartbeat status: %w", err)
	}
	var status models.HeartbeatStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return nil, fmt.Errorf("failed to decode heartbeat status: %w", err)
	}
	return &status, nil
}

// WriteHeartbeatStatus replaces the last heartbeat check atomically.
func (m *WorkspaceManager) WriteHeartbeatStatus(workspaceID string, status models.HeartbeatStatus) error {
	data, err := json.Marshal(status)
	if err != nil {
		return fmt.Errorf("failed to encode heartbeat status: %w", err)
	}
	return storage.WriteAtomic(filepath.Join(m.resolver.InternalDir(workspaceID), heartbeatStatusFile), "heartbeat-status-*.json.tmp", data, storage.ClassUserContent)
}

// WriteHeartbeat writes heartbeat.md atomically.
func (m *WorkspaceManager) WriteHeartbeat(workspaceID string, content string) error {
	return storage.WriteAtomic(m.resolver.Heartbeat(workspaceID), "heartbeat-*.md.tmp", []byte(content), storage.ClassUserContent)
}

// ============================================================================
// Task Files
// ============================================================================

// Task files are addressed by workspace-relative slash paths and may be nested.
// Every read, write, delete and listing goes through withWorkspaceRoot, so no
// path — via ".." or a symlink — can resolve outside the workspace directory.

// withWorkspaceRoot opens the workspace directory as an *os.Root and runs fn
// with it. The root is traversal- and symlink-escape-resistant by construction
// (no check-then-use gap). With create, a missing workspace directory is made
// first; otherwise its absence surfaces as fs.ErrNotExist.
func (m *WorkspaceManager) withWorkspaceRoot(workspaceID string, create bool, fn func(*os.Root) error) error {
	dir := m.resolver.WorkspaceDir(workspaceID)
	if create {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create workspace dir: %w", err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open workspace %s: %w", workspaceID, err)
	}
	defer root.Close()
	return fn(root)
}

// ReadTaskFile reads a task file from the workspace; a missing file reads as "".
func (m *WorkspaceManager) ReadTaskFile(workspaceID, filename string) (string, error) {
	var data []byte
	err := m.withWorkspaceRoot(workspaceID, false, func(root *os.Root) error {
		var readErr error
		data, readErr = root.ReadFile(filename)
		return readErr
	})
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("failed to read %s: %w", filename, err)
	}
	return string(data), nil
}

// WriteTaskFile writes a task file atomically, creating parent directories.
func (m *WorkspaceManager) WriteTaskFile(workspaceID, filename, content string) error {
	return m.withWorkspaceRoot(workspaceID, true, func(root *os.Root) error {
		return storage.WriteAtomicInRoot(root, filename, []byte(content), storage.ClassUserContent)
	})
}

// WorkspaceExists says whether the workspace has a directory. It reads only; unlike the lock, it never creates one.
func (m *WorkspaceManager) WorkspaceExists(workspaceID string) bool {
	info, err := os.Stat(m.resolver.WorkspaceDir(workspaceID))
	return err == nil && info.IsDir()
}

func (m *WorkspaceManager) ListWorkspaces() ([]*models.Workspace, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ids, err := m.workspaceIDs()
	if err != nil {
		return nil, err
	}

	workspaces := make([]*models.Workspace, 0, len(ids))
	for _, id := range ids {
		cfg, _ := m.ReadConfig(id)
		state, _ := m.ReadState(id)
		heartbeat, _ := m.ReadHeartbeat(id)

		ws := &models.Workspace{
			ID:        id,
			Config:    *cfg,
			State:     *state,
			Heartbeat: heartbeat,
		}
		workspaces = append(workspaces, ws)
	}
	return workspaces, nil
}

// workspaceIDs lists the workspaces (directories under the workspaces root); a
// missing root means there are none yet.
func (m *WorkspaceManager) workspaceIDs() ([]string, error) {
	entries, err := os.ReadDir(m.resolver.WorkspacesRoot())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read workspace directory: %w", err)
	}
	var ids []string
	for _, entry := range entries {
		if entry.IsDir() {
			ids = append(ids, entry.Name())
		}
	}
	return ids, nil
}

// RecentRuns returns the newest MaxRecentRuns automation runs across every
// workspace, oldest first, read from each workspace's state.json — the single
// source of truth for run history, so a deleted run disappears here with no
// extra bookkeeping. A run stored without a workspace ID reports the workspace
// it was read from. A workspace whose state cannot be read is skipped so one
// corrupt state.json does not hide every other workspace's runs.
func (m *WorkspaceManager) RecentRuns(ctx context.Context) ([]models.AutomationRun, error) {
	ids, err := m.workspaceIDs()
	if err != nil {
		return nil, err
	}

	runs := []models.AutomationRun{}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("read recent runs: %w", err)
		}
		state, err := m.ReadState(id)
		if err != nil {
			continue
		}
		for _, run := range state.History {
			if run.WorkspaceID == "" {
				run.WorkspaceID = id
			}
			runs = append(runs, run)
		}
	}

	slices.SortStableFunc(runs, func(a, b models.AutomationRun) int {
		return a.Timestamp.Compare(b.Timestamp)
	})
	return runs[max(0, len(runs)-MaxRecentRuns):], nil
}

// MetadataRoot returns the per-workspace metadata root that holds config.yaml
// and state.json, distinct from the workspace content root.
func (m *WorkspaceManager) MetadataRoot() string {
	return m.resolver.MetadataRoot()
}

// GetRelativeWorkspacePath returns the relative path from the current working directory to the base workspace directory.
func (m *WorkspaceManager) GetRelativeWorkspacePath() string {
	cwd, _ := os.Getwd()
	relWs, err := filepath.Rel(cwd, m.resolver.WorkspacesRoot())
	if err != nil {
		return m.resolver.WorkspacesRoot()
	}
	return filepath.Clean(relWs)
}

func (m *WorkspaceManager) LastModified(workspaceID string) (time.Time, error) {
	path := m.resolver.State(workspaceID)
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return time.Time{}, nil
		}
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

// DeleteTaskFile removes a task file from the workspace.
func (m *WorkspaceManager) DeleteTaskFile(workspaceID, filename string) error {
	return m.withWorkspaceRoot(workspaceID, false, func(root *os.Root) error {
		return root.Remove(filename)
	})
}

// DeleteTaskTree removes a task file or a folder with everything under it. The
// removal stays inside the workspace root; the caller must refuse the root
// itself ("" or ".").
func (m *WorkspaceManager) DeleteTaskTree(ctx context.Context, workspaceID, path string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("delete %s: %w", path, err)
	}
	return m.withWorkspaceRoot(workspaceID, false, func(root *os.Root) error {
		if err := root.RemoveAll(path); err != nil {
			return fmt.Errorf("delete %s: %w", path, err)
		}
		return nil
	})
}

func (m *WorkspaceManager) DeleteWorkspace(workspaceID string) error {
	if err := os.RemoveAll(m.resolver.WorkspaceDir(workspaceID)); err != nil {
		return err
	}
	// Remove the full per-workspace metadata dir (config.yaml, state.json,
	// .lock, process.log, sessions/). Deleting it also clears the nested
	// sessions dir that the old code removed separately.
	if err := os.RemoveAll(m.resolver.InternalDir(workspaceID)); err != nil {
		return err
	}
	// Remove the per-workspace automation runs tree (data/runs/{ws}) so deleting
	// a workspace does not leave orphaned run dirs/recordings behind.
	return storage.RemoveScopedDir(m.resolver.RunsRoot(), m.resolver.WorkspaceRunsDir(workspaceID))
}

// purgeHistory removes history entries for which keep returns false.
func purgeHistory(state *models.AgentState, keep func(models.AutomationRun) bool) {
	if state == nil || len(state.History) == 0 {
		return
	}
	filtered := state.History[:0]
	for _, run := range state.History {
		if keep(run) {
			filtered = append(filtered, run)
		}
	}
	state.History = filtered
}

// pruneEmptyParents removes now-empty ancestor directories beneath the runs
// root after a run tree has been deleted. Only empty directories are removed
// (os.Remove fails on non-empty), so unrelated runs/automations are preserved.
// Each path is treated independently, so a non-empty dir does not prevent
// pruning a sibling empty dir (e.g. when clearing all runs across models).
func (m *WorkspaceManager) pruneEmptyParents(paths ...string) {
	for _, p := range paths {
		if p == "" || p == m.resolver.RunsRoot() {
			continue
		}
		rel, err := filepath.Rel(m.resolver.RunsRoot(), p)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		os.Remove(p) // dir is non-empty or gone; skip it and continue
	}
}

// DeleteAutomationRuns removes every on-disk run directory for an automation
// across all model subdirs (data/runs/{workspaceID}/{model}/{automation}) and
// purges the matching History/LastRuns entries from state.json so deleted runs
// do not resurface in the UI. The workspace lock serializes the read-modify-
// write against a concurrently running automation. The automation's seen
// ledger and journal go with it, so a deleted automation leaves no delivery or
// learning state behind.
func (m *WorkspaceManager) DeleteAutomationRuns(workspaceID, automation string) error {
	lock, err := m.AcquireLock(workspaceID)
	if err != nil {
		return fmt.Errorf("acquire lock: %w", err)
	}
	defer m.ReleaseLock(lock)

	runsRoot := m.resolver.WorkspaceRunsDir(workspaceID)
	modelsDir, err := os.ReadDir(runsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			modelsDir = nil
		} else {
			return fmt.Errorf("list runs models: %w", err)
		}
	}
	var modelDirs []string
	for _, modelEntry := range modelsDir {
		if !modelEntry.IsDir() {
			continue
		}
		model := modelEntry.Name()
		autoDir := m.resolver.WorkspaceAutomationRunsDirModel(workspaceID, model, automation)
		if err := storage.RemoveScopedDir(m.resolver.RunsRoot(), autoDir); err != nil {
			return err
		}
		modelDirs = append(modelDirs, filepath.Join(runsRoot, model))
	}

	state, err := m.ReadState(workspaceID)
	if err != nil {
		return err
	}
	purgeHistory(state, func(run models.AutomationRun) bool { return run.AutomationName != automation })
	delete(state.LastRuns, automation)

	if err := m.WriteState(workspaceID, state); err != nil {
		return err
	}

	m.pruneEmptyParents(modelDirs...)
	return errors.Join(m.DeleteSeen(workspaceID, automation), m.DeleteJournal(workspaceID, automation), m.DeleteBaseline(workspaceID, automation))
}

// DeleteRunByID removes a single automation run by its history ID. It looks up
// the run in state.json, removes its on-disk run directory (when a
// run_dir_name is present), and purges the matching History/LastRuns entries so
// the deleted run does not resurface in the UI after a refresh. Deleting by ID
// works uniformly for every run, including runs that predate run_dir_name
// persistence (those simply have no on-disk directory to remove). The workspace
// lock serializes the read-modify-write against a concurrently running
// automation writing its own state.
func (m *WorkspaceManager) DeleteRunByID(workspaceID, runID string) error {
	// Check the run exists before taking the lock, so a delete request for a
	// non-existent run never triggers AcquireLock's mkdir side effect on a
	// workspace that does not exist.
	if probe, err := m.ReadState(workspaceID); err != nil {
		return err
	} else if findRun(probe, runID) == nil {
		return fmt.Errorf("run %q: %w", runID, ErrRunNotFound)
	}

	lock, err := m.AcquireLock(workspaceID)
	if err != nil {
		return fmt.Errorf("acquire lock: %w", err)
	}
	defer m.ReleaseLock(lock)

	// Re-read under the lock so a concurrently written state is not clobbered.
	state, err := m.ReadState(workspaceID)
	if err != nil {
		return err
	}
	target := findRun(state, runID)
	if target == nil {
		return fmt.Errorf("run %q: %w", runID, ErrRunNotFound)
	}
	// Snapshot the run's identity before purging history — purgeHistory filters
	// the History slice in place, which would otherwise overwrite the backing
	// array that target points into.
	targetModel := target.Model
	targetAutomation := target.AutomationName
	targetRunDir := target.RunDirName

	// Remove the on-disk run directory when the run is addressable by a dir
	// name. Guarded to stay beneath the runs root.
	if targetRunDir != "" {
		runPath := m.resolver.RunDir(workspaceID, targetModel, targetAutomation, targetRunDir)
		if err := storage.RemoveScopedDir(m.resolver.RunsRoot(), runPath); err != nil {
			return err
		}
	}

	purgeHistory(state, func(run models.AutomationRun) bool { return run.ID != runID })

	if last, ok := state.LastRuns[targetAutomation]; ok && last != nil && last.ID == runID {
		delete(state.LastRuns, targetAutomation)
	}

	if err := m.WriteState(workspaceID, state); err != nil {
		return err
	}

	// Prune now-empty model/automation parent dirs so deleting the last run of
	// an automation leaves no dangling empty folders.
	if targetModel != "" && targetAutomation != "" {
		m.pruneEmptyParents(
			filepath.Join(m.resolver.WorkspaceRunsDir(workspaceID), targetModel, targetAutomation),
			filepath.Join(m.resolver.WorkspaceRunsDir(workspaceID), targetModel),
		)
	}
	return nil
}

// findRun returns the history entry with the given run ID, or nil.
func findRun(state *models.AgentState, runID string) *models.AutomationRun {
	if state == nil {
		return nil
	}
	for i := range state.History {
		if state.History[i].ID == runID {
			return &state.History[i]
		}
	}
	return nil
}

// ============================================================================
// Assistant Sessions
// ============================================================================

// legacySessionsDirName is the pre-metadata-root sessions directory, still read
// for migration at the workspace root.
const legacySessionsDirName = "sessions"

// sessionOldDir returns the legacy sessions path inside the workspace directory.
func (m *WorkspaceManager) sessionOldDir(workspaceID string) string {
	return filepath.Join(m.resolver.WorkspaceDir(workspaceID), legacySessionsDirName)
}

// ReadSession reads a specific assistant session JSON file.
// Falls back to the legacy workspace-located sessions directory if not found in the metadata dir.
func (m *WorkspaceManager) ReadSession(workspaceID, sessionID string) (*models.AssistantSession, error) {
	path := filepath.Join(m.resolver.SessionsDir(workspaceID), sessionID+".json")
	data, err := os.ReadFile(path)
	if err == nil {
		session := &models.AssistantSession{}
		if err := json.Unmarshal(data, session); err != nil {
			return nil, fmt.Errorf("failed to decode session %s: %w", sessionID, err)
		}
		return session, nil
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to read session %s: %w", sessionID, err)
	}

	// Fallback: check legacy path inside workspace
	oldPath := filepath.Join(m.sessionOldDir(workspaceID), sessionID+".json")
	data, err = os.ReadFile(oldPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read session %s: %w", sessionID, err)
	}
	session := &models.AssistantSession{}
	if err := json.Unmarshal(data, session); err != nil {
		return nil, fmt.Errorf("failed to decode session %s: %w", sessionID, err)
	}
	return session, nil
}

// migrateSessionDir moves a session file from the legacy workspace location to the metadata directory.
func (m *WorkspaceManager) migrateSessionDir(workspaceID, sessionID string) error {
	oldPath := filepath.Join(m.sessionOldDir(workspaceID), sessionID+".json")
	newDir := m.resolver.SessionsDir(workspaceID)
	newPath := filepath.Join(newDir, sessionID+".json")

	if err := os.MkdirAll(newDir, 0755); err != nil {
		return fmt.Errorf("failed to create sessions dir: %w", err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return fmt.Errorf("failed to migrate session %s: %w", sessionID, err)
	}
	return nil
}

// WriteSession writes an assistant session JSON file atomically. Compact
// (non-indented) encoding keeps per-checkpoint writes small and fast — sessions
// can grow to MBs over a long run, and checkpoints fire on every tool cycle.
func (m *WorkspaceManager) WriteSession(workspaceID string, session *models.AssistantSession) error {
	session.UpdatedAt = time.Now()
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("failed to encode session: %w", err)
	}
	destPath := filepath.Join(m.resolver.SessionsDir(workspaceID), session.ID+".json")
	return storage.WriteAtomic(destPath, "session-*.json.tmp", data, storage.ClassUserContent)
}

// DeleteSession deletes an assistant session JSON file from both locations and
// removes the conversation's on-disk run directories so deleting a conversation
// does not orphan its events/recording artifacts under runs/.
func (m *WorkspaceManager) DeleteSession(workspaceID, sessionID string) error {
	path := filepath.Join(m.resolver.SessionsDir(workspaceID), sessionID+".json")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	oldPath := filepath.Join(m.sessionOldDir(workspaceID), sessionID+".json")
	os.Remove(oldPath)
	return m.removeSessionRunDirs(workspaceID, sessionID)
}

// removeSessionRunDirs removes the per-conversation run directories
// (runs/{ws}/{model}/{sessionID}) across all model subdirs and prunes now-empty
// model dirs. Assistant conversations live under {model}/{conversationID}, so
// deleting a conversation must also clean its run artifacts. A missing runs
// tree is not an error.
func (m *WorkspaceManager) removeSessionRunDirs(workspaceID, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	runsRoot := m.resolver.WorkspaceRunsDir(workspaceID)
	modelsDir, err := os.ReadDir(runsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("list runs models: %w", err)
	}
	var modelDirs []string
	for _, modelEntry := range modelsDir {
		if !modelEntry.IsDir() {
			continue
		}
		model := modelEntry.Name()
		dir := m.resolver.WorkspaceAutomationRunsDirModel(workspaceID, model, sessionID)
		if err := storage.RemoveScopedDir(m.resolver.RunsRoot(), dir); err != nil {
			return err
		}
		modelDirs = append(modelDirs, filepath.Join(runsRoot, model))
	}
	m.pruneEmptyParents(modelDirs...)
	return nil
}

// DeleteAllSessions removes all assistant session files for a workspace and
// their per-conversation run directories. Session IDs are collected before the
// sessions dir is wiped so the corresponding run dirs can still be located.
func (m *WorkspaceManager) DeleteAllSessions(workspaceID string) error {
	sessionIDs := m.collectSessionIDs(workspaceID)

	dir := m.resolver.SessionsDir(workspaceID)
	if err := os.RemoveAll(dir); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	oldDir := m.sessionOldDir(workspaceID)
	if err := os.RemoveAll(oldDir); err != nil && !os.IsNotExist(err) {
		return err
	}

	for _, sessionID := range sessionIDs {
		if err := m.removeSessionRunDirs(workspaceID, sessionID); err != nil {
			return err
		}
	}
	return nil
}

// collectSessionIDs returns the unique session IDs across both the metadata
// sessions directory and the legacy workspace-located directory.
func (m *WorkspaceManager) collectSessionIDs(workspaceID string) []string {
	seen := map[string]bool{}
	var sessionIDs []string

	collectIDs := func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			id := strings.TrimSuffix(entry.Name(), ".json")
			if !seen[id] {
				seen[id] = true
				sessionIDs = append(sessionIDs, id)
			}
		}
	}

	collectIDs(m.resolver.SessionsDir(workspaceID))
	collectIDs(m.sessionOldDir(workspaceID))
	return sessionIDs
}

// RecentSessionIDs lists a workspace's conversation ids, the most recently written first, at most max, from the files' own times: no
// conversation is decoded. A conversation in both the metadata directory and the legacy one is listed once.
func (m *WorkspaceManager) RecentSessionIDs(workspaceID string, max int) []string {
	type entry struct {
		id string
		at time.Time
	}
	seen := map[string]bool{}
	var all []entry
	for _, dir := range []string{m.resolver.SessionsDir(workspaceID), m.sessionOldDir(workspaceID)} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			id := strings.TrimSuffix(e.Name(), ".json")
			if e.IsDir() || filepath.Ext(e.Name()) != ".json" || seen[id] {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			seen[id] = true
			all = append(all, entry{id: id, at: info.ModTime()})
		}
	}
	slices.SortStableFunc(all, func(a, b entry) int { return b.at.Compare(a.at) })
	out := make([]string, 0, min(len(all), max))
	for _, e := range all[:min(len(all), max)] {
		out = append(out, e.id)
	}
	return out
}

// ListSessions returns a list of session summaries for a workspace.
// Checks both the metadata directory and the legacy workspace directory.
func (m *WorkspaceManager) ListSessions(workspaceID string) ([]models.SessionBrief, error) {
	sessionIDs := m.collectSessionIDs(workspaceID)

	var briefs []models.SessionBrief
	for _, sessionID := range sessionIDs {
		session, err := m.ReadSession(workspaceID, sessionID)
		if err != nil || session == nil {
			continue
		}

		snippet := firstUserSnippet(session.History)

		briefs = append(briefs, models.SessionBrief{
			ID:        session.ID,
			Snippet:   snippet,
			UpdatedAt: session.UpdatedAt,
			Source:    models.SessionSource(session.ID),
			Failed:    models.EndsInFailure(session.History),
		})
	}

	// Sort by updated at descending
	slices.SortFunc(briefs, func(a, b models.SessionBrief) int {
		if b.UpdatedAt.After(a.UpdatedAt) {
			return 1
		}
		if a.UpdatedAt.After(b.UpdatedAt) {
			return -1
		}
		return 0
	})

	return briefs, nil
}

// firstUserSnippet returns a short preview of the session's first user message
// for use as a stable conversation title. It falls back to the first non-empty
// content when no user message exists (e.g. system-only sessions).
func firstUserSnippet(history []models.Message) string {
	for _, m := range history {
		if m.Role == models.UserRole && m.Content != "" {
			s := m.Content
			if len(s) > 80 {
				s = s[:77] + "..."
			}
			return s
		}
	}
	for _, m := range history {
		if m.Content != "" {
			s := m.Content
			if len(s) > 80 {
				s = s[:77] + "..."
			}
			return s
		}
	}
	return ""
}
