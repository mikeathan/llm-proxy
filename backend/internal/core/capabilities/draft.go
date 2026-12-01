package capabilities

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"llm-proxy/models"
)

// A draft is a setup the assistant proposes and the owner saves (Feature Builder Tier A, A6). Building one writes nothing and grants
// nothing: it only checks that what is asked for can run as an unattended automation, and says so when it can only approximate.

// Limits on what a draft carries, in runes, so a model cannot fill a card or a task file with text.
const (
	maxDraftTask  = 4000
	maxDraftTools = 20
)

// validName is the create route's own rule for an automation id (handlers.validIDRegex), kept in step by a test there.
var validName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

var (
	// ErrDraftIncomplete means the request lacks a name, a task or a tool.
	ErrDraftIncomplete = errors.New("draft is incomplete")
	// ErrBadName means the name is not one the create route accepts (letters, digits, "_" and "-", at most 64): it is the automation's id
	// and its task file's name.
	ErrBadName = errors.New("invalid name")
	// ErrToolUnavailable means a named tool is not available to an unattended run; the wrapped text says how to turn it on or why it never will be.
	ErrToolUnavailable = errors.New("tool is not available to an automation")
	// ErrBadTrigger means the schedule is not one the scheduler reads. Only cron, interval and manual exist.
	ErrBadTrigger = errors.New("invalid schedule")
)

// DraftRequest is what the model supplies. Every field is untrusted text: nothing here is applied until the owner saves.
type DraftRequest struct {
	Name         string
	Task         string
	TriggerType  string
	TriggerValue string
	Tools        []string
	// When is the owner's own wording of an event ("when a new device joins"). It is not a trigger: the draft keeps the schedule and says so.
	When string
}

// Draft is the proposal as the card shows it and Save writes it.
type Draft struct {
	Name    string
	Task    string
	Trigger models.TriggerConfig
	Tools   []string
	// Notes are things the owner should read before saving, for example that a schedule only approximates an event.
	Notes []string
}

// NewDraft checks a request against what an unattended run is offered (unattended is Offers computed for an automation, so a tool that
// only works in the owner's own chat is already off there) and against the scheduler's own trigger check.
func NewDraft(unattended []Offer, validTrigger func(models.TriggerConfig) error, req DraftRequest) (Draft, error) {
	d := Draft{Name: strings.TrimSpace(req.Name), Task: clip(req.Task, maxDraftTask)}
	if d.Name != "" && (!validName.MatchString(d.Name) || strings.EqualFold(d.Name, models.HeartbeatAutomationName)) {
		return Draft{}, fmt.Errorf("%w: use letters, digits, - and _ only, at most 64, for example nightly-scan", ErrBadName)
	}
	if d.Name == "" || d.Task == "" || len(req.Tools) == 0 {
		return Draft{}, fmt.Errorf("%w: a name, a task and at least one tool are needed", ErrDraftIncomplete)
	}
	if len(req.Tools) > maxDraftTools {
		return Draft{}, fmt.Errorf("%w: at most %d tools", ErrDraftIncomplete, maxDraftTools)
	}
	trigger, err := triggerOf(req, validTrigger)
	if err != nil {
		return Draft{}, err
	}
	d.Trigger = trigger
	for _, name := range req.Tools {
		if err := usable(unattended, name); err != nil {
			return Draft{}, err
		}
		d.Tools = append(d.Tools, name)
	}
	if when := strings.TrimSpace(req.When); when != "" {
		d.Notes = append(d.Notes, fmt.Sprintf("This runs on a schedule, not %q: nothing starts a run when that happens.", clip(when, 120)))
	}
	return d, nil
}

// triggerOf is the schedule the draft will carry. A manual trigger takes no value.
func triggerOf(req DraftRequest, validTrigger func(models.TriggerConfig) error) (models.TriggerConfig, error) {
	t := models.TriggerConfig{Type: models.TriggerType(strings.TrimSpace(req.TriggerType)), Value: strings.TrimSpace(req.TriggerValue)}
	switch t.Type {
	case models.TriggerManual:
		t.Value = ""
	case models.TriggerCron, models.TriggerInterval:
	default:
		return t, fmt.Errorf("%w: %q is not cron, interval or manual", ErrBadTrigger, t.Type)
	}
	if err := validTrigger(t); err != nil {
		return t, fmt.Errorf("%w: %v", ErrBadTrigger, err)
	}
	return t, nil
}

// The kinds of refusal the request log counts.
const (
	RefusedToolUnknown = "tool_unknown"
	RefusedToolOff     = "tool_off"
	RefusedSchedule    = "schedule"
	RefusedName        = "name"
	RefusedIncomplete  = "incomplete"
)

// toolRefusal is a refusal about one tool, carrying the name the request log counts.
type toolRefusal struct {
	tool string
	err  error
}

func (e *toolRefusal) Error() string { return e.err.Error() }
func (e *toolRefusal) Unwrap() error { return e.err }

// loggableTool is the shape a tool name must have to be counted by name: the model's own free text is never stored.
var loggableTool = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// RefusalOf says what a NewDraft error was about, for the request log: its kind, and for a tool the tool's name ("other" when the name
// is not shaped like one). It returns nothing for nil or for an error that is not a draft refusal.
func RefusalOf(err error) (tool, kind string) {
	var tr *toolRefusal
	switch {
	case err == nil:
		return "", ""
	case errors.As(err, &tr):
		tool = tr.tool
		if !loggableTool.MatchString(tool) {
			tool = "other"
		}
		if errors.Is(err, ErrUnknownTool) {
			return tool, RefusedToolUnknown
		}
		return tool, RefusedToolOff
	case errors.Is(err, ErrBadTrigger):
		return "", RefusedSchedule
	case errors.Is(err, ErrBadName):
		return "", RefusedName
	case errors.Is(err, ErrDraftIncomplete):
		return "", RefusedIncomplete
	}
	return "", ""
}

// usable reports whether an unattended run may call the tool, wrapping ErrUnknownTool or ErrToolUnavailable otherwise.
func usable(unattended []Offer, name string) error {
	if err := Check(unattended, name); err != nil {
		return &toolRefusal{tool: name, err: err}
	}
	for _, o := range unattended {
		if o.Name != name || o.Available {
			continue
		}
		if o.Fix == "" {
			return &toolRefusal{tool: name, err: fmt.Errorf("%w: %s", ErrToolUnavailable, name)}
		}
		return &toolRefusal{tool: name, err: fmt.Errorf("%w: %s. %s", ErrToolUnavailable, name, o.Fix)}
	}
	return nil
}

// clip trims s and cuts it to max runes.
func clip(s string, max int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		return string(r[:max])
	}
	return s
}
