// Package rundir owns the on-disk layout of agent run directories: creating a
// run's output folder before execution and pruning completed runs on a
// retention window. It has no dependency on the automation domain — it is
// filesystem infrastructure.
package rundir

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	"llm-proxy/internal/platform/storage"
)

// RunDir owns a single automation run's output directory.
// Created before agent execution, produces:
//
//	{root}/events.jsonl      — live AgentEvent stream
//	{root}/recording.jsonl   — LLM request/response (when RecordingClient is configured)
//	{root}/final-report.md   — agent final completion output
//	{root}/run-meta.json     — summary (duration, model, recordings path, error)
type RunDir struct {
	Root  string // Absolute path to the run folder
	model string
	task  string
}

// RunMeta is written to run-meta.json at the end of the run.
type RunMeta struct {
	Model      string `json:"model"`
	Task       string `json:"task"`
	DurationMs int64  `json:"duration_ms"`
	StepCount  int    `json:"step_count,omitempty"`
	LLMCalls   int    `json:"llm_calls,omitempty"`
	ToolCalls  int    `json:"tool_calls,omitempty"`
	// PromptTokens, CompletionTokens and CachedTokens are what the provider reported for the run (zero when it reported none).
	PromptTokens     int    `json:"prompt_tokens,omitempty"`
	CompletionTokens int    `json:"completion_tokens,omitempty"`
	CachedTokens     int    `json:"cached_tokens,omitempty"`
	Error            string `json:"error,omitempty"`
	Result           string `json:"result,omitempty"`
	RecordingPath    string `json:"recording_path,omitempty"`
	// Warnings records non-fatal tool failures (e.g. a delivery connector being
	// down). Populated on success; a run can complete with warnings and no error.
	Warnings []string `json:"warnings,omitempty"`
	// NetworkScope is the resolved per-run network scope ('' = inherit/none/
	// lan/internet) — sandboxing plan §4.4 audit trail.
	NetworkScope string `json:"network_scope,omitempty"`
}

// runFileClass is the permission policy of a run folder and its files: the folder
// is the service account's alone (0700) because a run holds whatever the agent
// read; the files are 0644 inside it, like other workspace content.
const runFileClass = storage.ClassUserContent

// tempPattern names the temp file a report or meta is written to before the
// rename that puts it in place.
const tempPattern = ".run-*.tmp"

// unknownTaskFallback substitutes for an empty task segment so the run
// directory layout {workspace}/{model}/{task}/{timestamp}_{session} is never
// silently collapsed by filepath.Join (which drops empty elements, orphaning
// the directory directly beneath the model).
const unknownTaskFallback = "unknown"

// NewRunDir creates the run directory under parent/{workspaceID}/{model}/{task}/{timestamp}_{sessionID}.
// parent is the base directory (record-dir or data/runs/) — must already exist.
func NewRunDir(parent, workspaceID, task, model string) (*RunDir, error) {
	if task == "" {
		task = unknownTaskFallback
	}
	sessionID := generateSessionID()
	timestamp := time.Now().UTC().Format("20060102T150405Z")
	dirName := fmt.Sprintf("%s_%s", timestamp, sessionID)
	root := filepath.Join(parent, workspaceID, model, task, dirName)
	if err := storage.MkdirAllClass(root, runFileClass); err != nil {
		return nil, fmt.Errorf("create run dir %s: %w", root, err)
	}
	return &RunDir{Root: root, model: model, task: task}, nil
}

func (r *RunDir) RecordingPath() string { return filepath.Join(r.Root, "recording.jsonl") }
func (r *RunDir) EventsPath() string    { return filepath.Join(r.Root, "events.jsonl") }
func (r *RunDir) MetaPath() string      { return filepath.Join(r.Root, "run-meta.json") }
func (r *RunDir) ReportPath() string    { return filepath.Join(r.Root, "final-report.md") }

func (r *RunDir) RecordingRelPath(parent string) string {
	if parent == "" {
		return ""
	}
	rel, _ := filepath.Rel(parent, r.RecordingPath())
	return rel
}

func (r *RunDir) WriteFinalReport(content string) error {
	return storage.WriteAtomic(r.ReportPath(), tempPattern, []byte(content), runFileClass)
}

func (r *RunDir) WriteMeta(meta RunMeta) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal run-meta: %w", err)
	}
	return storage.WriteAtomic(r.MetaPath(), tempPattern, data, runFileClass)
}

func generateSessionID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
