// Package commands holds the slash commands a person can type instead of asking
// the assistant ("/remind tomorrow 9am call the bank"). A command is plain code:
// it runs without a model, so it is instant and costs nothing. A turn command
// ("/research <question>") shapes a chat turn instead of answering: it says what
// the assistant is asked and how the turn runs, and the channel starts that turn
// the way it starts any message. The registry is independent of the channel; the
// web chat and every connector call the same Match/Execute/Preview.
package commands

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Env is what a channel knows about the person typing.
type Env struct {
	Zone        string    // IANA zone the person's times are in (reminders.ChatZone)
	Now         time.Time // zero means time.Now()
	WorkspaceID string    // the workspace the message is in ("" when the channel has none)
}

// Request is a command's arguments in that environment.
type Request struct {
	Args        string
	Zone        string
	Now         time.Time
	WorkspaceID string
}

// Command is one slash command. Preview says what Run would do without doing it;
// both return an error whose text is meant to be shown to the person. A turn
// command sets Turn instead of Run (and needs no Preview: its TurnStart says);
// a command that starts an automation sets Start, so the channel can follow it.
type Command struct {
	Name     string
	Usage    string
	Summary  string
	Examples []string
	Preview  func(ctx context.Context, req Request) (string, error)
	Run      func(ctx context.Context, req Request) (string, error)
	Turn     func(ctx context.Context, req Request) (TurnStart, error)
	Start    func(ctx context.Context, req Request) (Started, error)
	// ClearsJob marks the command that leaves the job a chat is in (/exit): its reply tells the channel to stop sending the job.
	ClearsJob bool
}

// Started is what a command that starts an automation did: the line to show, and the automation whose result the
// channel may follow ("" when nothing will run, e.g. a skipped run).
type Started struct {
	Text       string
	Automation string
}

// TurnSpec is the chat turn a turn command asks for: the message the assistant is
// asked (without the command), the agent (a profile id) it runs under for this
// message only, and whether it hands work to helpers.
type TurnSpec struct {
	Message    string `json:"message"`
	Agent      string `json:"agent,omitempty"`
	UseHelpers bool   `json:"use_helpers,omitempty"`
	// Job is the job the message runs for (/script, /panel, /create): the run's tool set for it travels whole (ADR-0157).
	Job string `json:"job,omitempty"`
}

// TurnStart is what a turn command decided: the turn, a note to show the person
// first ("" for none) and the one line a preview shows.
type TurnStart struct {
	Spec    TurnSpec
	Note    string
	Preview string
}

// Info describes a command to a UI that offers it.
type Info struct {
	Name     string   `json:"name"`
	Usage    string   `json:"usage"`
	Summary  string   `json:"summary"`
	Examples []string `json:"examples"`
}

// Preview is what a command would do with the text typed so far.
type Preview struct {
	Command string `json:"command"`
	Text    string `json:"text,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Registry looks commands up by name, in registration order.
type Registry struct {
	order  []string
	byName map[string]Command
}

// New builds a registry of the commands.
func New(cmds ...Command) *Registry {
	r := &Registry{byName: make(map[string]Command, len(cmds))}
	for _, c := range cmds {
		r.order = append(r.order, c.Name)
		r.byName[c.Name] = c
	}
	return r
}

// Match reads a message as a command: "/name args", with Telegram's "/name@bot"
// form accepted. ok is false for plain text and for an unknown name, which are not
// commands and go to the assistant.
func (r *Registry) Match(message string) (Command, string, bool) {
	message = strings.TrimSpace(message)
	if r == nil {
		return Command{}, "", false
	}
	if !strings.HasPrefix(message, "/") {
		return Command{}, "", false
	}
	head, args := message[1:], ""
	if i := strings.IndexAny(head, " \t\r\n"); i >= 0 {
		head, args = head[:i], head[i:]
	}
	if i := strings.IndexByte(head, '@'); i >= 0 {
		head = head[:i]
	}
	cmd, ok := r.byName[strings.ToLower(head)]
	if !ok {
		return Command{}, "", false
	}
	return cmd, strings.TrimSpace(args), true
}

// commandWord matches a message that is only a command-shaped word ("/new", "/help me"): a slash, a letter, then letters, digits,
// "_" or "-", then the end or a space. A path ("/etc/hosts") or a slash inside text never matches.
var commandWord = regexp.MustCompile(`^/([A-Za-z][A-Za-z0-9_-]*)(?:\s|$)`)

// Unknown returns the name of a command the message asks for that does not exist ("new" for "/new"), so a chat can say so
// instead of sending the word to the model as a message.
func (r *Registry) Unknown(message string) (string, bool) {
	message = strings.TrimSpace(message)
	m := commandWord.FindStringSubmatch(message)
	if m == nil {
		return "", false
	}
	if _, _, ok := r.Match(message); ok {
		return "", false
	}
	return m[1], true
}

func (e Env) request(args string) Request {
	now := e.Now
	if now.IsZero() {
		now = time.Now()
	}
	return Request{Args: args, Zone: e.Zone, Now: now, WorkspaceID: e.WorkspaceID}
}

// Reply is what a command answers: Text to show, and Failed when the command was
// refused (Text then carries the reason and the usage). Turn is set by a turn
// command: the channel starts that turn, after showing Text when there is one.
// Automation names the automation a command started, for a channel that sends
// its result when it ends.
type Reply struct {
	Text       string
	Failed     bool
	Turn       *TurnSpec
	Automation string
	// JobOff says the chat leaves its job (/exit).
	JobOff bool
}

// Execute runs the message if it is a command and returns the reply to show;
// handled is false when it is not one.
func (r *Registry) Execute(ctx context.Context, message string, env Env) (reply Reply, handled bool) {
	cmd, args, ok := r.Match(message)
	if !ok {
		return Reply{}, false
	}
	if cmd.Turn != nil {
		start, err := cmd.Turn(ctx, env.request(args))
		if err != nil {
			return refused(cmd, err), true
		}
		return Reply{Text: start.Note, Turn: &start.Spec}, true
	}
	if cmd.Start != nil {
		started, err := cmd.Start(ctx, env.request(args))
		if err != nil {
			return refused(cmd, err), true
		}
		return Reply{Text: started.Text, Automation: started.Automation}, true
	}
	text, err := cmd.Run(ctx, env.request(args))
	if err != nil {
		return refused(cmd, err), true
	}
	return Reply{Text: text, JobOff: cmd.ClearsJob}, true
}

// refused is the reply of a command that would not run: why, and how to use it.
func refused(cmd Command, err error) Reply {
	return Reply{Text: fmt.Sprintf("%s\nUsage: %s", err, cmd.Usage), Failed: true}
}

// Preview says what the message would do, for a UI that shows it while typing.
func (r *Registry) Preview(ctx context.Context, message string, env Env) (Preview, bool) {
	cmd, args, ok := r.Match(message)
	if !ok {
		return Preview{}, false
	}
	p := Preview{Command: cmd.Name}
	preview := cmd.Preview
	if preview == nil && cmd.Turn != nil {
		preview = func(ctx context.Context, req Request) (string, error) {
			start, err := cmd.Turn(ctx, req)
			return start.Preview, err
		}
	}
	if preview == nil {
		return p, true
	}
	text, err := preview(ctx, env.request(args))
	if err != nil {
		p.Error = err.Error()
		return p, true
	}
	p.Text = text
	return p, true
}

// List describes the commands in registration order.
func (r *Registry) List() []Info {
	if r == nil {
		return []Info{}
	}
	infos := make([]Info, 0, len(r.order))
	for _, name := range r.order {
		c := r.byName[name]
		infos = append(infos, Info{Name: c.Name, Usage: c.Usage, Summary: c.Summary, Examples: c.Examples})
	}
	return infos
}
