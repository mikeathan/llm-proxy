// Package scriptsource is the core's side of a scripted source (ADR-0152): a model-written Python transform stored with the shape of the data it
// was written for. Apply feeds it the source's JSON through the jailed runner (platform/scriptrun) and returns the JSON it printed, or a named
// problem. It draws nothing, holds no state and never shows a stale value as current.
package scriptsource

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"llm-proxy/internal/platform/scriptrun"
)

// Limits of a stored script.
const (
	// MaxCodeBytes is the longest script a source may hold: a transform is a few dozen lines, not a program.
	MaxCodeBytes = 16 << 10
	// MaxInputBytes is the largest source answer a script is given (the runner's own limit).
	MaxInputBytes = scriptrun.MaxInputBytes
	maxTitleRunes = 80
)

// Named problems; match them with errors.Is. None carries the script's own output or error text, which is untrusted and not for the owner's eyes.
var (
	// ErrShapeChanged means the data no longer has the structure the script was written for, so the script was not run.
	ErrShapeChanged = errors.New("the data changed shape since this script was written")
	// ErrScriptFailed means the script exited with an error.
	ErrScriptFailed = errors.New("the script failed")
	// ErrScriptDenied means the jail or the filter refused something the script tried (a file, a socket).
	ErrScriptDenied = errors.New("the script tried something it may not do and was stopped")
	// ErrScriptOverCap means the script ran past its time, CPU, memory or output limit.
	ErrScriptOverCap = errors.New("the script ran past its limits and was stopped")
	// ErrBadOutput means the script printed nothing, or something that is not JSON.
	ErrBadOutput = errors.New("the script did not print JSON")
	// ErrBadInput means the source's answer is not JSON.
	ErrBadInput = errors.New("the source's answer is not JSON")
	// ErrUnavailable means scripts cannot run on this host (no file jail, or python3 missing).
	ErrUnavailable = errors.New("scripted sources are unavailable on this host")
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// Runner is what Apply runs a script on; scriptrun.Runner is the only real one.
type Runner interface {
	Run(ctx context.Context, script string, input []byte) (scriptrun.Result, error)
}

// Def is a scripted source: the script and the structure of the data it was written for.
type Def struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Code  string `json:"code"`
	Paths Paths  `json:"paths"`
}

// Validate refuses a definition that cannot be stored.
func (d Def) Validate() error {
	switch {
	case !idPattern.MatchString(d.ID):
		return fmt.Errorf("id %q must be lowercase letters, digits and underscores, starting with a letter, at most 32", d.ID)
	case strings.TrimSpace(d.Title) == "" || len([]rune(d.Title)) > maxTitleRunes:
		return fmt.Errorf("title must be 1 to %d characters", maxTitleRunes)
	case strings.TrimSpace(d.Code) == "":
		return errors.New("the script is empty")
	case len(d.Code) > MaxCodeBytes:
		return fmt.Errorf("the script is longer than %d bytes", MaxCodeBytes)
	case len(d.Paths) == 0:
		return errors.New("the script has no recorded shape of its data")
	}
	return nil
}

// Apply runs the script on the source's JSON answer and returns the JSON it printed, compacted. A changed shape is refused before the script
// runs; every other failure is one of the named problems above.
func (d Def) Apply(ctx context.Context, r Runner, input json.RawMessage) (json.RawMessage, error) {
	if !json.Valid(input) {
		return nil, ErrBadInput
	}
	now, err := PathsOf(input)
	if err != nil {
		return nil, ErrBadInput
	}
	if !d.Paths.Compatible(now) {
		return nil, ErrShapeChanged
	}
	res, err := r.Run(ctx, d.Code, input)
	if err != nil {
		if errors.Is(err, scriptrun.ErrUnconfined) {
			return nil, ErrUnavailable
		}
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if res.Err != nil {
		switch {
		case res.Denied:
			return nil, ErrScriptDenied
		case res.OverCap:
			return nil, ErrScriptOverCap
		}
		return nil, &FailedError{Diagnosis: Diagnose(res.Err.Error())}
	}
	text := bytes.TrimSpace(res.Stdout)
	if len(text) == 0 || !json.Valid(text) {
		return nil, ErrBadOutput
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, text); err != nil {
		return nil, ErrBadOutput
	}
	return compact.Bytes(), nil
}
