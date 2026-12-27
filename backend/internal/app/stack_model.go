package app

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/chat"
	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/runlane"
	"llm-proxy/internal/core/scriptbuild"
	"llm-proxy/internal/core/stackport"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/scriptrun"
	"llm-proxy/models"
)

// What a stack's model call asks of the model (ADR-0071): a short, plain answer and no thinking, as the memory review's call does.
// How much it may write is sized per call from the model's own window and output cap (chat.OneShotAllowance): a cloud reasoning model counts its
// thinking against the allowance, and a fixed 2000 left it no room, so the newsroom's watches failed for days; a small local window must not be given
// more than it has.
const stackModelTemperature = 0.2

// stackModelPort builds the Model port a stack with the given id is handed: the owner's configured model answers one tool-free question, while the
// module's switch is on, up to the daily limit the owner set (limit; nil means the default). Only a stack whose manifest requires PortModel is given it (checkPorts).
func (s *AppServices) stackModelPort(stackID string, enabled func() bool, limit func() int) *stackport.Model {
	turn := s.newBackgroundTurn()
	return &stackport.Model{
		Stack: stackID, Enabled: enabled, Limit: limit,
		Ask: func(ctx context.Context, system, user string) (stackport.ModelAnswer, error) {
			return s.stackModelAsk(ctx, turn, system, user)
		},
		// The call's own time (stackport.ModelTimeout) starts after it has waited its turn and a cold local model has loaded, so the outer bound allows
		// for those waits too.
		Timeout: backgroundPatience + backgroundPoll + models.ModelStartWaitTimeout + stackport.ModelTimeout,
		Log:     func(msg string, fields ...string) { logging.Info(msg, stringsToAny(fields)...) },
	}
}

func stringsToAny(fields []string) []any {
	out := make([]any, len(fields))
	for i, f := range fields {
		out[i] = f
	}
	return out
}

// stackModelAsk is the one-shot completion behind the port: the model the owner chose for the assistant (primary, else fallback), waited for if it is a
// local model still loading, asked once with no tools, no memory and no history, and not admitted through the run lane (it is background work and must
// not take a chat's place). When the model is on this computer it first waits its turn (backgroundTurn), so it neither shares a chat's context window nor
// unloads the model of a chat between two messages. It never falls back to a model the owner did not choose.
func (s *AppServices) stackModelAsk(ctx context.Context, turn *backgroundTurn, system, user string) (stackport.ModelAnswer, error) {
	if s.AppCtx != nil {
		if model, _ := s.SelectModels(); s.modelIsLocal(model) {
			if err := turn.wait(ctx, stackport.OwnerWaits(ctx)); err != nil {
				return stackport.ModelAnswer{Local: true}, err
			}
		}
	}
	ans, err := s.oneShotAsk(ctx, system, user, oneShotLimits{timeout: stackport.ModelTimeout, json: stackport.WantsJSONAnswer(ctx)})
	var failed *modelCallError
	if errors.As(err, &failed) {
		err = failed.cause // the port reads the cause alone: the call's own deadline is not the port's
	}
	return ans, err
}

// oneShotLimits are what a one-shot call may take: the time of the call itself (after a cold model has loaded), the most it may write when the model's own
// cap is lower (0 keeps the model's cap), and whether the answer must be JSON.
type oneShotLimits struct {
	timeout   time.Duration
	minOutput int
	// answerBytes is the least the answer is known to need, 0 when nothing is known: a window with less room refuses the call at once.
	answerBytes int
	json        bool
	// model is the model to ask, "" for the one the owner chose for the assistant.
	model string
	// temperature is how freely it may write, 0 for the stacks' own (stackModelTemperature).
	temperature float64
	// watch, when set, is shown the answer as it grows and may end it (chat.Completer.Watch).
	watch func(answer string) error
	// thinking is the most characters it may think before it answers, 0 for no limit (chat.Completer.MaxThinking).
	thinking int
	// picture is shown to the model with the question: a JPEG, nil for none.
	picture []byte
	// progress, when set, is told when a local model is being loaded and then how much of the answer has been written (counts only).
	progress scriptbuild.Progress
}

// modelCallError is a failed one-shot call: the port's cause, which is all its text says, and beside it the call's own error for a caller that needs more.
type modelCallError struct{ cause, err error }

func (e *modelCallError) Error() string   { return e.cause.Error() }
func (e *modelCallError) Unwrap() []error { return []error{e.cause, e.err} }

func modelCallFailed(model string, err error) error {
	if errors.Is(err, chat.ErrStopped) {
		return err // the caller's own watcher ended it, and says why itself
	}
	return &modelCallError{cause: stackModelCause(model, err), err: err}
}

// oneShotAsk is the one-shot completion behind the stack's Model port and the script builder: the owner's chosen model, waited for while a local one loads,
// asked once with no tools, memory or history, outside the run lane, never falling back to a model the owner did not choose, and refusing a cut-off answer.
func (s *AppServices) oneShotAsk(ctx context.Context, system, user string, lim oneShotLimits) (stackport.ModelAnswer, error) {
	if s.clientProvider == nil || s.AppCtx == nil {
		return stackport.ModelAnswer{}, stackport.ErrNoModel
	}
	// SelectModels already gives the fallback when no primary is set, and never an arbitrary catalogue entry.
	model := lim.model
	if model == "" {
		model, _ = s.SelectModels()
	}
	if model == "" {
		return stackport.ModelAnswer{}, stackport.ErrNoModel
	}
	// What a failed call reports too: the port logs the class of every call, and an empty answer made every failure read "cloud".
	failed := stackport.ModelAnswer{Local: s.modelIsLocal(model)}
	// Loading is reported only when the model is really starting (ErrModelStarting), so a model that is already loaded never shows as loading.
	starting := false
	onStarting := func() {
		starting = true
		if lim.progress != nil {
			lim.progress(scriptbuild.Update{Loading: true})
		}
	}
	client, err := proxy.WaitForClient(ctx, func() (proxy.Client, error) { return s.GetClientForModel(ctx, model) }, proxy.ModelWait{
		ModelName: model, PollInterval: models.ModelStartPollInterval, Timeout: models.ModelStartWaitTimeout, OnStarting: onStarting,
	})
	if err != nil {
		return failed, err
	}
	// The wait is over, so the card stops saying "loading": the model is reading the question now, which on a long one takes a while before any text.
	if starting && lim.progress != nil {
		lim.progress(scriptbuild.Update{Loaded: true})
	}
	allowance, err := s.stackModelAllowance(model, len(system)+len(user)+pictureBytes(lim.picture), lim)
	if err != nil {
		return failed, modelCallFailed(model, err)
	}
	// The model has loaded: only the call itself is held to its time, so a slow start cannot eat it.
	callCtx, cancel := context.WithTimeout(ctx, lim.timeout)
	defer cancel()
	completer := chat.Completer{Client: client, Model: model, MaxTokens: allowance, Temperature: cmp.Or(lim.temperature, stackModelTemperature), RejectCutOff: true, Stream: true,
		JSON: lim.json, Watch: lim.watch, MaxThinking: lim.thinking, Picture: pictureAddress(lim.picture)}
	if lim.progress != nil {
		completer.Progress = func(reasoning, answer int) {
			lim.progress(scriptbuild.Update{Reasoning: reasoning, Answer: answer})
		}
		completer.Used = func(u models.TokenUsage) { lim.progress(scriptbuild.Update{Used: &u}) }
	}
	text, err := completer.Complete(callCtx, system, user)
	if err != nil {
		return failed, modelCallFailed(model, err)
	}
	failed.Text = text
	return failed, nil
}

// stackModelAllowance is what the model may write for a question of promptBytes: its own output cap, as far as its window leaves room, and ErrTooLong when
// that is less than the answer is known to need.
func (s *AppServices) stackModelAllowance(model string, promptBytes int, lim oneShotLimits) (int, error) {
	window, outputCap := 0, lim.minOutput
	if cfg, known := s.ModelConfig(model); known {
		window, _ = orchestrator.ContextWindow(cfg)
		outputCap = max(orchestrator.ResolveOutputCap(cfg), lim.minOutput)
	}
	allowance, err := chat.OneShotAllowance(window, outputCap, promptBytes)
	if err == nil && allowance < chat.TokensToRepeat(lim.answerBytes) {
		return 0, chat.ErrTooLong
	}
	return allowance, err
}

// stackModelCause names why a call failed, as one of the port's causes, and logs it for the owner: the port tells a stack only a fixed sentence, but the
// owner needs to know whether the key, the limit, the connection or the model's own answer is at fault. The provider's own words are never kept.
func stackModelCause(model string, err error) error {
	cause := stackport.ErrModelFailed
	var httpErr *proxy.LLMHTTPError
	var overflow *providers.ContextOverflowError
	var transport *proxy.TransportError
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &transport) && transport.Class == "timeout":
		cause = stackport.ErrModelSlow
	case errors.Is(err, chat.ErrOutOfRoom):
		cause = stackport.ErrModelOutOfRoom
	case errors.Is(err, chat.ErrCutOff):
		cause = stackport.ErrModelCutOff
	case errors.Is(err, chat.ErrTooLong), errors.As(err, &overflow):
		cause = stackport.ErrModelNoRoom
	case errors.As(err, &httpErr) && (httpErr.StatusCode == 401 || httpErr.StatusCode == 403):
		cause = stackport.ErrModelRefused
	case errors.As(err, &httpErr) && httpErr.StatusCode == 429:
		cause = stackport.ErrModelRateLimited
	}
	fields := []any{"model", model, "cause", cause.Error()}
	var unfinished *chat.UnfinishedError
	if errors.As(err, &unfinished) {
		// What a call that did not finish had written, in counts only: a model still thinking, still writing JSON, or silent are different faults.
		fields = append(fields, "content_chars", len(unfinished.Answer), "reasoning_chars", unfinished.ReasoningChars)
	}
	logging.Warn("stack model call failed", fields...)
	return cause
}

var _ stacksdk.Model = (*stackport.Model)(nil)

// scriptBuildOutput is the most a script build may write when the model's own cap is lower: a reasoning model spends part of it thinking, and the
// D0 runs that were cut off at 8000 tokens wrote no script at all (docs/audits/2026-12-18-scripted-source-eval-d0-qwen36-results.md).
const scriptBuildOutput = 12000

// newScriptBuilds makes the service that builds scripted sources (ADR-0152) over the chat's model and the jailed runner, and keeps it so
// Shutdown can stop a build that is still thinking.
func (s *AppServices) newScriptBuilds() *scriptbuild.Service {
	s.scriptBuilds = scriptbuild.New(scriptbuild.Config{Ask: s.scriptBuildAsk, Admit: s.scriptBuildAdmit, Runner: scriptrun.New(),
		// The build asks the panel step's own test, so a script whose answer no panel can draw is rewritten while it can be, not found out at "Add to dashboard".
		Drawable: scriptAnswerProblem,
		Trace:    func(msg string, fields ...string) { logging.Info(msg, stringsToAny(fields)...) }})
	return s.scriptBuilds
}

// scriptBuildModel is the model that writes a script: the one of the chat that asked for it, when it is still in the catalogue, else the one the owner chose
// for the assistant. Both are the owner's choice. A chat on another local model than the assistant's had it unloaded for the build and loaded again for the
// next message, 30 s each way (conv_20261221214235), and a chat on a cloud model needs nothing on this computer.
func (s *AppServices) scriptBuildModel(ctx context.Context) string {
	if model := models.GetModelOverride(ctx); model != "" {
		if _, known := s.ModelConfig(model); known {
			return model
		}
	}
	if s.AppCtx == nil {
		return ""
	}
	model, _ := s.SelectModels()
	return model
}

// scriptBuildAsk is one question to the script builder's model (scriptBuildModel) for a script, a widget or an experiment: no tools, memory or history, outside the run lane, a
// long call time and a token budget above the model's own cap. A reply that did not finish comes back as scriptbuild.Unfinished with what was written.
func (s *AppServices) scriptBuildAsk(ctx context.Context, system, user string) (string, error) {
	model, call := s.scriptBuildModel(ctx), scriptbuild.CallFrom(ctx)
	logging.Info("script build asks the model", "model", model, "chat_model", models.GetModelOverride(ctx))
	progress := scriptbuild.ProgressFrom(ctx)
	progress(scriptbuild.Update{Model: model})
	ans, err := s.oneShotAsk(ctx, system, user, oneShotLimits{model: model, timeout: call.Limit(), minOutput: max(scriptBuildOutput, call.Output), progress: progress,
		answerBytes: call.AnswerBytes, temperature: call.Temperature, watch: call.Watch, thinking: call.Thinking, picture: call.Picture})
	if call.Picture != nil && refusesPicture(err) {
		return "", scriptbuild.ErrPicture
	}
	if err != nil {
		return "", scriptBuildError(err)
	}
	return ans.Text, nil
}

// pictureRoom is what a picture takes of the model's window, in bytes of text: up to some 1,600 tokens.
const pictureRoom = 1600 * models.BytesPerToken

// pictureBytes is what a picture counts for in the size of a question.
func pictureBytes(picture []byte) int {
	if picture == nil {
		return 0
	}
	return pictureRoom
}

func pictureAddress(picture []byte) string {
	if picture == nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(picture)
}

// refusesPicture says whether a call that came with a picture failed because of it. No provider names that in one way: a request it cannot read, a model that
// is not there for pictures, and llama.cpp, which answers 500 without its vision part. A window that is too small is another matter.
func refusesPicture(err error) bool {
	var overflow *providers.ContextOverflowError
	var httpErr *proxy.LLMHTTPError
	if errors.As(err, &overflow) || !errors.As(err, &httpErr) {
		return false
	}
	switch httpErr.StatusCode {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity, http.StatusInternalServerError, http.StatusNotImplemented:
		return true
	}
	return false
}

// buildErrors is what a cause of the model call is to a build, the first match winning: a broken connection is a cut-off answer to the port too.
var buildErrors = []struct{ cause, is error }{
	{stackport.ErrNoModel, scriptbuild.ErrNoModel},
	{stackport.ErrModelNoRoom, scriptbuild.ErrTooLong},
	{chat.ErrBrokenOff, scriptbuild.ErrBroken},
	{chat.ErrCutOff, scriptbuild.ErrCutOff},
	{chat.ErrOutOfRoom, scriptbuild.ErrThought},
	{stackport.ErrModelSlow, scriptbuild.ErrSlow},
	{stackport.ErrModelRefused, scriptbuild.ErrRefused},
	{stackport.ErrModelRateLimited, scriptbuild.ErrRateLimited},
}

// scriptBuildError puts a failed call in the builder's words, with the unfinished text when there is some. A reply the builder's own watcher ended keeps the
// watcher's reason.
func scriptBuildError(err error) error {
	why := err
	for _, known := range buildErrors {
		if errors.Is(err, known.cause) {
			why = known.is
			break
		}
	}
	var unfinished *chat.UnfinishedError
	if errors.As(err, &unfinished) {
		return &scriptbuild.Unfinished{Why: why, Answer: unfinished.Answer, Thinking: unfinished.ReasoningChars}
	}
	return why
}

// scriptBuildAdmit holds the model's run lane for a build, local or cloud, so the build is seen as running work and counts against that lane's limit.
// A build is minutes of generation, so it is background work that yields to the owner's chat: it is a preemptible job, so it waits while the lane is
// full, and is stopped (and says so) when a chat needs its slot.
func (s *AppServices) scriptBuildAdmit(ctx context.Context) (context.Context, func(), error) {
	model := s.scriptBuildModel(ctx)
	if model == "" || s.runLane == nil {
		return ctx, func() {}, nil
	}
	return admitLane(ctx, s.runLane, s.scriptBuildJob(model))
}

// scriptBuildJob is the lane's view of a build on model. A cloud build's label names the model and its provider.
func (s *AppServices) scriptBuildJob(model string) runlane.Job {
	job := runlane.Job{LaneKey: s.LaneKeyFor(model), Label: "Script build", Model: model}
	if cfg, known := s.ModelConfig(model); known && job.LaneKey == runlane.LaneCloud {
		job.Label = fmt.Sprintf("%s · %s (%s)", job.Label, model, cfg.Provider)
	}
	return job
}

// scriptBuildLaneKey names the build in the lane's list of running and queued work.
const scriptBuildLaneKey = "script-build"

// admitLane submits a job that holds a slot of its lane until the returned release is called. The returned context ends when the lane takes the
// slot back for a chat (the job is Manual, so the lane drops it and does not start it again).
func admitLane(ctx context.Context, lane *runlane.Scheduler, job runlane.Job) (context.Context, func(), error) {
	granted := make(chan context.Context, 1)
	done := make(chan struct{})
	job.Key, job.Automation, job.Kind, job.Manual = scriptBuildLaneKey, scriptBuildLaneKey, runlane.KindFollowUp, true
	job.Run = func(runCtx context.Context) error {
		granted <- runCtx
		select {
		case <-done:
		case <-runCtx.Done():
		}
		return nil
	}
	if _, err := lane.Submit(job); err != nil {
		return nil, nil, err
	}
	select {
	case runCtx := <-granted:
		var once sync.Once
		return runCtx, func() { once.Do(func() { close(done) }) }, nil
	case <-ctx.Done():
		if !lane.CancelQueued(scriptBuildLaneKey) {
			<-granted // it started in the same instant: let it go at once
			close(done)
		}
		return nil, nil, ctx.Err()
	}
}
