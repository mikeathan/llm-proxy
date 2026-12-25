// Package scriptrun runs one model-written Python transform as a short-lived jailed child (ADR-0152): the script and its JSON input are the
// only two files in a fresh folder; the child has no network, no secrets, an empty environment and CPU, memory, time and output caps, and it
// is started only when the host can confine it. It is built on the one door to guarded programs, platform/isolation, and adds no switch that
// relaxes any of that.
package scriptrun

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

// The caps one scripted run is held to. Memory and CPU are set with prlimit, which the jail does not do; the output cap and the timeout
// are the runner's own.
const (
	// MaxInputBytes is the largest JSON input a script is given.
	MaxInputBytes  = 4 << 20
	scriptFile     = "script.py"
	inputFile      = "input.json"
	runTimeout     = 10 * time.Second
	runMaxOutput   = 64 << 10
	memoryCapBytes = 256 << 20
	cpuCapSeconds  = 5
	fileMode       = 0o600
	prlimitProgram = "prlimit"
	pythonProgram  = "python3"
)

// Typed refusals; match them with errors.Is.
var (
	// ErrUnconfined means the host has no file jail or cannot cap a script's memory, so no script is run (never an unconfined run).
	ErrUnconfined = errors.New("scripted sources are unavailable here: this host cannot confine a script")
	// ErrInputTooLarge means the input is over MaxInputBytes.
	ErrInputTooLarge = errors.New("the input is too large for a script")
)

// denialMarkers are the words a refused call leaves in a script's error text: how a run is said to have been stopped by the jail or the
// filter and not by the script's own mistake.
var denialMarkers = []string{"Permission denied", "Operation not permitted", "PermissionError", "Errno 1]", "Errno 13]", "Errno 97]"}

// capMarkers are the words a run leaves when the CPU limit ended it: prlimit's hard limit is a SIGKILL, its soft one a SIGXCPU.
var capMarkers = []string{"signal: killed", "CPU time limit exceeded", "cpu limit exceeded"}

// Result is what one scripted run produced.
type Result struct {
	Stdout   []byte
	Err      error
	Duration time.Duration
	// Denied is true when the error text names a refusal by the jail or the filter, not a mistake of the script.
	Denied bool
	// OverCap is true when the run was killed by the time or CPU limit or ran past the output cap.
	OverCap bool
}

// engine is what a Runner runs on; the jail is the only real one, and a test supplies another to prove the refusal.
type engine interface {
	Confined() bool
	Effective() string
	Run(ctx context.Context, script string, input []byte) (Result, error)
}

// Runner runs scripts. Make one with New.
type Runner struct{ run engine }

// New selects the host's jail. A host that cannot confine a script (Confined) gets a Runner whose Run always returns ErrUnconfined.
func New() Runner {
	return Runner{run: jail{runner: isolation.NewRunner(isolation.New(isolation.Config{Filesystem: true}), nil)}}
}

// Confined says whether the host can hold a script to every limit: an OS file jail, and prlimit for the memory and CPU caps. macOS has the jail
// and no memory cap (the kernel refuses one), so no script is run there.
func (r Runner) Confined() bool { return r.run.Confined() }

// Effective reports what the host actually enforces, for an audit line.
func (r Runner) Effective() string { return r.run.Effective() }

// Run runs the script on the input and returns what it printed. The error is for a refusal to start (unconfined, input too large, python3
// missing); a script that fails, is stopped by the jail or runs over a cap is a Result with Err set.
func (r Runner) Run(ctx context.Context, script string, input []byte) (Result, error) {
	if !r.run.Confined() {
		return Result{}, ErrUnconfined
	}
	if len(input) > MaxInputBytes {
		return Result{}, ErrInputTooLarge
	}
	return r.run.Run(ctx, script, input)
}

var prlimit = isolation.Program{Name: prlimitProgram, Binary: prlimitProgram}

type jail struct{ runner isolation.Runner }

func (j jail) Confined() bool {
	return isolation.Present(prlimit) == nil && j.runner.Effective().Filesystem.Mechanism != isolation.EnforcementNone
}

func (j jail) Effective() string { return j.runner.Effective().String() }

func (j jail) Run(ctx context.Context, script string, input []byte) (Result, error) {
	if _, err := exec.LookPath(pythonProgram); err != nil {
		return Result{}, fmt.Errorf("python3 is needed to run the scripts: %w", err)
	}
	root, err := os.MkdirTemp("", "scriptrun-")
	if err != nil {
		return Result{}, fmt.Errorf("make the run directory: %w", err)
	}
	defer os.RemoveAll(root)
	if err := writeRunFiles(root, script, input); err != nil {
		return Result{}, err
	}
	profile := isolation.ProfileFor(root)
	profile.NoNetwork = true
	profile.NoProc = true // a script learns nothing of other processes: not their command lines either
	profile.Timeout = runTimeout
	profile.MaxOutput = runMaxOutput
	args := []string{fmt.Sprintf("--as=%d", memoryCapBytes), fmt.Sprintf("--cpu=%d", cpuCapSeconds), "--", pythonProgram, "-I", "-S", scriptFile, inputFile}
	started := time.Now()
	out, err := j.runner.Run(ctx, prlimit, profile, args...)
	return classify(Result{Stdout: out.Stdout, Err: err, Duration: time.Since(started), OverCap: out.Truncated}), nil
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
func classify(r Result) Result {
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
