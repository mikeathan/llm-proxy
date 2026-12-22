package stackport

import (
	"context"
	"encoding/json"
	"errors"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/scriptbuild"
	"llm-proxy/internal/core/scriptsource"
	"llm-proxy/internal/core/widgetsource"
	"llm-proxy/models"
)

// Fixed sentences of the Script port. None carries the script's own output or error text, which is untrusted.
const (
	msgScriptBusy     = "too many scripts are running; try again shortly"
	msgScriptBadCode  = "the script is empty or too long"
	msgScriptBadPaths = "the script has no usable recorded shape"
	msgScriptTooLarge = "the input is too large for a script"
	scriptPlaceholder = "script"
	// DefaultScriptSlots is how many scripts may run at once unless the composition root says otherwise.
	DefaultScriptSlots = 2
)

// Script is the SDK's Script port over the core's jailed runner (ADR-0152). The core fixes the interpreter, the jail and the limits; the stack passes the
// code, the recorded shape and the input and gets JSON back. At most a few scripts run at once (each may use 256 MiB and 5 s of CPU): past that a run is
// refused at once with CodeUnavailable, never queued, so a board of panels refreshing together cannot pile up children. A host that cannot confine a
// script gets CodeUnavailable, and the port is always given, so the stack still starts there.
type Script struct {
	runner scriptsource.Runner
	slots  chan struct{}
	builds *scriptbuild.Service
}

// NewScript makes the port. slots is how many runs may be under way at once; below 1 it is the default.
func NewScript(r scriptsource.Runner, slots int) Script {
	if slots < 1 {
		slots = DefaultScriptSlots
	}
	return Script{runner: r, slots: make(chan struct{}, slots)}
}

// WithBuilder gives the port the service that builds scripts in the background (ADR-0152). Without one, a build is unavailable.
func (s Script) WithBuilder(b *scriptbuild.Service) Script {
	s.builds = b
	return s
}

// Run checks the request, checks the input against the recorded shape and runs the script.
func (s Script) Run(ctx context.Context, req stacksdk.ScriptRequest) (stacksdk.ScriptResult, error) {
	if len(req.Input) > stacksdk.MaxScriptInputBytes {
		return stacksdk.ScriptResult{}, stacksdk.Errorf(stacksdk.CodeInvalid, msgScriptTooLarge)
	}
	if req.Code == "" || len(req.Code) > stacksdk.MaxScriptCodeBytes {
		return stacksdk.ScriptResult{}, stacksdk.Errorf(stacksdk.CodeInvalid, msgScriptBadCode)
	}
	var paths scriptsource.Paths
	if err := json.Unmarshal(req.Paths, &paths); err != nil || len(paths) == 0 {
		return stacksdk.ScriptResult{}, stacksdk.Errorf(stacksdk.CodeInvalid, msgScriptBadPaths)
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return stacksdk.ScriptResult{}, stacksdk.Errorf(stacksdk.CodeUnavailable, msgScriptBusy)
	}
	def := scriptsource.Def{ID: scriptPlaceholder, Title: scriptPlaceholder, Code: req.Code, Paths: paths}
	out, err := def.Apply(ctx, s.runner, req.Input)
	if err != nil {
		return stacksdk.ScriptResult{}, scriptError(err)
	}
	return stacksdk.ScriptResult{Output: out}, nil
}

// scriptError gives a named problem its code and its own fixed sentence.
func scriptError(err error) error {
	switch {
	case errors.Is(err, scriptsource.ErrScriptDenied):
		return stacksdk.Errorf(stacksdk.CodeDenied, scriptsource.ErrScriptDenied.Error())
	case errors.Is(err, scriptsource.ErrScriptOverCap):
		return stacksdk.Errorf(stacksdk.CodeTimeout, scriptsource.ErrScriptOverCap.Error())
	case errors.Is(err, scriptsource.ErrUnavailable):
		return stacksdk.Errorf(stacksdk.CodeUnavailable, scriptsource.ErrUnavailable.Error())
	}
	for _, known := range []error{scriptsource.ErrShapeChanged, scriptsource.ErrScriptFailed, scriptsource.ErrBadOutput, scriptsource.ErrBadInput} {
		if errors.Is(err, known) {
			return stacksdk.Errorf(stacksdk.CodeInvalid, known.Error())
		}
	}
	return stacksdk.Errorf(stacksdk.CodeInternal, "the script could not be run")
}

const (
	msgBuildNone     = "scripted sources cannot be built here"
	msgBuildBadAsk   = "the request is empty or too long, or the data cannot be built from"
	msgBuildBusy     = "something is already being built; wait for it or cancel it"
	msgBuildNotFound = "there is no such build, or it is no longer kept"
)

// StartBuild starts a background build and returns its id. The builder is told the request and the shape of the input, never a value of it. The fields,
// places in the input, are held to their bounds by the build (CodeInvalid past them) and only decide whether its one re-ask is used. The
// build is written by the model of the chat that asked (the run's context names it), so a local machine does not unload it to load another.
func (s Script) StartBuild(ctx context.Context, req stacksdk.ScriptBuildRequest) (string, error) {
	if s.builds == nil {
		return "", stacksdk.Errorf(stacksdk.CodeUnavailable, msgBuildNone)
	}
	fields := make([]scriptbuild.Field, 0, len(req.Fields))
	for _, f := range req.Fields {
		fields = append(fields, scriptbuild.Field{Label: f.Label, At: f.At})
	}
	var readings []widgetsource.Reading
	for _, r := range req.Readings {
		readings = append(readings, widgetsource.Reading(r))
	}
	id, err := s.builds.StartWith(scriptbuild.Request{Readings: readings, Kind: scriptbuild.Kind(req.Kind), Previous: req.Previous, Text: req.Request, Hint: req.Hint, Input: req.Input, Fields: fields, Model: models.GetModelOverride(ctx)})
	switch {
	case errors.Is(err, scriptbuild.ErrInvalid):
		return "", stacksdk.Errorf(stacksdk.CodeInvalid, msgBuildBadAsk)
	case errors.Is(err, scriptbuild.ErrBusy):
		return "", stacksdk.Errorf(stacksdk.CodeUnavailable, msgBuildBusy)
	case err != nil:
		return "", stacksdk.Errorf(stacksdk.CodeInternal, "the build could not be started")
	}
	return id, nil
}

// Build reads a build.
func (s Script) Build(_ context.Context, id string) (stacksdk.ScriptBuild, error) {
	if s.builds == nil {
		return stacksdk.ScriptBuild{}, stacksdk.Errorf(stacksdk.CodeNotFound, msgBuildNotFound)
	}
	v, ok := s.builds.Get(id)
	if !ok {
		return stacksdk.ScriptBuild{}, stacksdk.Errorf(stacksdk.CodeNotFound, msgBuildNotFound)
	}
	return stacksdk.ScriptBuild{
		ID: v.ID, Kind: string(v.Kind), State: string(v.State), Failure: string(v.Failure), Sentence: v.Sentence, Reason: v.Reason, Fields: v.Fields, Detail: v.Detail, Request: v.Request,
		Stage: string(v.Stage), Chars: v.Chars, IdleSeconds: v.IdleSeconds, Try: v.Try, ElapsedSeconds: v.ElapsedSeconds, ExpiresInSeconds: v.ExpiresInSeconds, Code: v.Code, Result: v.Result,
	}, nil
}

// CancelBuild stops a running build.
func (s Script) CancelBuild(_ context.Context, id string) error {
	if s.builds == nil || !s.builds.Cancel(id) {
		return stacksdk.Errorf(stacksdk.CodeNotFound, msgBuildNotFound)
	}
	return nil
}

// TakeBuild hands a ready build to a save, once.
func (s Script) TakeBuild(_ context.Context, id string) (stacksdk.ScriptDraft, error) {
	if s.builds == nil {
		return stacksdk.ScriptDraft{}, stacksdk.Errorf(stacksdk.CodeNotFound, msgBuildNotFound)
	}
	t, ok := s.builds.Take(id)
	if !ok {
		return stacksdk.ScriptDraft{}, stacksdk.Errorf(stacksdk.CodeNotFound, msgBuildNotFound)
	}
	if t.Kind == scriptbuild.KindWidget {
		return stacksdk.ScriptDraft{Kind: string(t.Kind), Request: t.Request, Code: t.Code}, nil
	}
	paths, err := json.Marshal(t.Paths)
	if err != nil {
		return stacksdk.ScriptDraft{}, stacksdk.Errorf(stacksdk.CodeInternal, "the build could not be read")
	}
	return stacksdk.ScriptDraft{Request: t.Request, Code: t.Code, Paths: paths}, nil
}

var _ stacksdk.Script = Script{}
