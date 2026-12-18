package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"llm-proxy/internal/platform/isolation"
)

// The caps one scripted run is held to. Memory and CPU are set with prlimit, which the jail does not do; the output cap and the
// timeout are the runner's own.
const (
	scriptFile     = "script.py"
	inputFile      = "input.json"
	runTimeout     = 10 * time.Second
	runMaxOutput   = 64 << 10
	memoryCapBytes = 256 << 20
	cpuCapSeconds  = 5
	dirMode        = 0o700
	fileMode       = 0o600
	prlimitProgram = "prlimit"
	pythonProgram  = "python3"
)

// denialMarkers are the words a refused call leaves in a script's error text. Which of them appears is how a run is said to have been
// stopped by the jail and not by the script's own mistake.
var denialMarkers = []string{"Permission denied", "Operation not permitted", "PermissionError", "Errno 1]", "Errno 13]", "Errno 97]"}

// capMarkers are the words a run leaves when the CPU limit ended it: prlimit's hard limit is a SIGKILL, its soft one a SIGXCPU.
var capMarkers = []string{"signal: killed", "CPU time limit exceeded", "cpu limit exceeded"}

// RunResult is what one scripted run produced.
type RunResult struct {
	Stdout   []byte
	Err      error
	Duration time.Duration
	// Denied is true when the error text names a refusal by the jail or the filter, not a mistake of the script.
	Denied bool
	// OverCap is true when the run was killed by the time limit or ran past the output cap.
	OverCap bool
}

// Sandbox runs scripts through the repo's one door to guarded programs.
type Sandbox struct {
	runner isolation.Runner
}

// NewSandbox selects the host's jail. It never allows an unconfined run: on a host with no confinement every Run is refused.
func NewSandbox() Sandbox {
	return Sandbox{runner: isolation.NewRunner(isolation.New(isolation.Config{Filesystem: true}), nil)}
}

// Effective reports what the host actually enforces, for the audit.
func (s Sandbox) Effective() string { return s.runner.Effective().String() }

// Confined says whether the host has an OS file jail at all.
func (s Sandbox) Confined() bool {
	return s.runner.Effective().Filesystem.Mechanism != isolation.EnforcementNone
}

// Run writes the script and its input into a fresh directory, runs the script in the jail with no network and the caps above, and
// returns its stdout. The directory is removed afterwards.
func (s Sandbox) Run(ctx context.Context, script string, input []byte) (RunResult, error) {
	python, err := exec.LookPath(pythonProgram)
	if err != nil {
		return RunResult{}, fmt.Errorf("python3 is needed to run the scripts: %w", err)
	}
	root, err := os.MkdirTemp("", "scripted-source-eval-")
	if err != nil {
		return RunResult{}, fmt.Errorf("make the run directory: %w", err)
	}
	defer os.RemoveAll(root)
	if err := writeRunFiles(root, script, input); err != nil {
		return RunResult{}, err
	}
	profile := isolation.ProfileFor(root)
	profile.NoNetwork = true
	profile.Timeout = runTimeout
	profile.MaxOutput = runMaxOutput
	args := []string{fmt.Sprintf("--as=%d", memoryCapBytes), fmt.Sprintf("--cpu=%d", cpuCapSeconds), "--", python, "-I", "-S", scriptFile, inputFile}
	started := time.Now()
	out, err := s.runner.Run(ctx, isolation.Program{Name: prlimitProgram, Binary: prlimitProgram}, profile, args...)
	return classify(RunResult{Stdout: out.Stdout, Err: err, Duration: time.Since(started), OverCap: out.Truncated}), nil
}

func writeRunFiles(root, script string, input []byte) error {
	if err := os.WriteFile(filepath.Join(root, scriptFile), []byte(script), fileMode); err != nil {
		return fmt.Errorf("write the script: %w", err)
	}
	if err := os.WriteFile(filepath.Join(root, inputFile), input, fileMode); err != nil {
		return fmt.Errorf("write the input: %w", err)
	}
	return nil
}

// classify marks a run that was refused by the jail and one that ran out of time.
func classify(r RunResult) RunResult {
	if r.Err == nil {
		return r
	}
	if errors.Is(r.Err, isolation.ErrTimedOut) {
		r.OverCap = true
	}
	text := r.Err.Error()
	r.Denied = containsAny(text, denialMarkers)
	if containsAny(text, capMarkers) {
		r.OverCap = true
	}
	return r
}

func containsAny(text string, words []string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}
