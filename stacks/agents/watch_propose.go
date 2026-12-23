package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/agents/valuewatch"
	"llm-proxy-stacks/sdk"
)

// ProposeWatchTool is the tool the model drafts a value watch with; the chat shows the draft on a card with Start watching. Its name lives in the SDK
// because the core offers next steps that use it.
const ProposeWatchTool = stacksdk.ProposeWatchTool

// WatchCardKind is the kind of the chat card a proposed watch becomes.
const WatchCardKind = "watch_draft"

// channelsTimeout bounds the one look at which connectors are switched on, so a slow connector list never holds the model's call.
const channelsTimeout = 3 * time.Second

// defaultWatchEvery is the period a draft takes when the model gives none: 15 minutes, as the card's own form does.
const defaultWatchEvery = 900

const proposeWatchDescription = "Draft a value watch: a message when one number crosses a line. The number is an HTTP source's picked value (source, read, field = its path) " +
	"or this computer (source \"@core\", read \"machine\", field cpu_percent, memory_percent or disks.system.used_percent, disks.system.free_gb, disks.home.used_percent). " +
	"op is above, below, changes or moves (moves: value is a percent since the look before). value is in the field's base unit: bytes for sizes, seconds for times, " +
	"percent as shown. every is seconds, 300 or more (default 900). The number is read once and shown on a card; it is not saved: the owner starts it."

const proposeWatchSchema = `{"type":"object","required":["label","source","read","field","op"],"properties":{` +
	`"label":{"type":"string","description":"what the owner calls it, at most 60 characters"},` +
	`"source":{"type":"string"},"read":{"type":"string"},"field":{"type":"string"},` +
	`"op":{"type":"string","enum":["above","below","changes","moves"]},` +
	`"value":{"type":"number","description":"the line; not for changes"},` +
	`"every":{"type":"integer","description":"seconds between looks"}}}`

func proposeWatchTool() stacksdk.DynamicTool {
	return stacksdk.DynamicTool{
		Name: ProposeWatchTool, Title: "Propose a watch", Source: "watches",
		Description: stacksdk.CleanText(proposeWatchDescription, stacksdk.MaxDynamicToolDescription), Schema: json.RawMessage(proposeWatchSchema),
	}
}

// watchable says whether anything can be watched now: this computer's use, or an enabled source (not one kept for panels only) with a read that picks a number.
func watchable(t *toolsState, set settings) bool {
	if t != nil && t.host.Machine != nil {
		return true
	}
	if set.SourcesOff {
		return false
	}
	for _, src := range set.Sources {
		if !src.Enabled || src.PanelsOnly || src.Validate() != nil {
			continue
		}
		if slices.ContainsFunc(src.Reads, func(r sources.Read) bool { return len(r.Fields) > 0 }) {
			return true
		}
	}
	return false
}

// watchDraft is what propose_watch reads.
type watchDraft struct {
	Label  string   `json:"label"`
	Source string   `json:"source"`
	Read   string   `json:"read"`
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Value  *float64 `json:"value"`
	Every  int      `json:"every"`
}

// watchCard is what the draft's card carries: the checked watch, the number now as the owner sees it, and the connectors a message would go to.
type watchCard struct {
	Watch    valuewatch.Watch `json:"watch"`
	Now      string           `json:"now"`
	Channels []string         `json:"channels"`
}

func refuse(format string, a ...any) stacksdk.ToolResult {
	return stacksdk.ToolResult{IsError: true, Text: fmt.Sprintf(format, a...)}
}

// argsRefused answers a call whose arguments are not of the shape the tool reads: first which field is wrong and what it must be, then what the whole is.
const argsRefused = "%s. %s"

// proposeWatch checks a draft, reads its number once and hands it to the chat as a card; nothing is saved, and the model never picks the watch's name. Each
// refusal is worded so the model can correct the call.
func (s *Stack) proposeWatch(ctx context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	var d watchDraft
	if err := stacksdk.DecodeArgs(args, &d); err != nil {
		return refuse(argsRefused, err, "A watch is a label, source, read, field and op, and value for a line")
	}
	w := valuewatch.Watch{Label: d.Label, Source: d.Source, Read: d.Read, Field: d.Field, Op: valuewatch.Op(d.Op), Every: d.Every, Enabled: true}
	if d.Value != nil {
		w.Value = *d.Value
	}
	if d.Value == nil && w.Op != valuewatch.OpChanges {
		return refuse("give the line in value: the number to cross (a percent for moves)")
	}
	w.ID = freeWatchID(d.Label, set.ValueWatches)
	w = w.Normalize()
	if err := w.Validate(); err != nil {
		return refuse("%s", strings.TrimPrefix(err.Error(), valuewatch.ErrInvalid.Error()+": "))
	}
	if msg := s.watchDraftProblem(ctx, set, w); msg != "" {
		return stacksdk.ToolResult{IsError: true, Text: msg}
	}
	channels := s.channelsNow(ctx)
	if len(channels) == 0 {
		return refuse("no connector is switched on, so a message would have nowhere to go: the owner switches one on in Settings first")
	}
	now, why := s.valueOf(ctx, t, set, w, s.now())
	if why != "" {
		return refuse("%s", unreadableWatch(w, why))
	}
	shown := showFor(set, w)(now)
	data, err := json.Marshal(watchCard{Watch: w, Now: shown, Channels: channels})
	if err != nil {
		return refuse("the draft could not be written")
	}
	text := fmt.Sprintf("The watch %q (%s %s, checked every %d seconds) is checked: the number now is %s. It is not saved; the owner starts it from its card.",
		w.Label, w.Field, watchWords(w, showFor(set, w)), w.Every, shown)
	return stacksdk.ToolResult{Text: text, Card: stacksdk.ToolCard{Kind: WatchCardKind, Data: data}}
}

// watchDraftProblem is the refusal of a draft against what is saved: the source and its value, a source kept for panels only, a copy of a watch already
// there, a full list. It reads nothing.
func (s *Stack) watchDraftProblem(_ context.Context, set settings, w valuewatch.Watch) string {
	if w.Source != coreWatchSource {
		if set.SourcesOff {
			return errSourcesOff.Message
		}
		if src, ok := sourceNamed(set, w.Source); ok && src.PanelsOnly {
			return fmt.Sprintf(panelsOnlyDraft, w.Source)
		}
	}
	if err := s.checkWatch(set, w); err != nil {
		return err.Error()
	}
	if slices.ContainsFunc(set.ValueWatches, func(o valuewatch.Watch) bool {
		return o.Source == w.Source && o.Read == w.Read && o.Field == w.Field && o.Op == w.Op
	}) {
		return "a watch with that number and kind of line is already listed: change or stop it instead"
	}
	if len(set.ValueWatches) >= valuewatch.MaxWatches {
		return fmt.Sprintf("at most %d watches can be listed: the owner stops one first", valuewatch.MaxWatches)
	}
	return ""
}

// channelsNow is the connectors the owner enabled, looked at once under a short bound; none when there is no notifier or it does not answer.
func (s *Stack) channelsNow(ctx context.Context) []string {
	if s.w.notify == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, channelsTimeout)
	defer cancel()
	c, err := s.w.notify.Channels(ctx)
	if err != nil {
		return nil
	}
	return c
}

// unreadableWatch words a number that could not be read for the draft's dry run. A home volume the core did not report is said as such.
func unreadableWatch(w valuewatch.Watch, why string) string {
	if w.Source == coreWatchSource && strings.HasPrefix(w.Field, "disks.home.") {
		return "this computer reports only the system disk now (the home is on the same volume, or could not be read), so there is no home number to watch"
	}
	return "the number could not be read now: " + why
}

// watchWords is the line in a few words for the model's text: "goes above 80", "moves by more than 5%", "changes".
func watchWords(w valuewatch.Watch, show func(float64) string) string {
	switch w.Op {
	case valuewatch.OpAbove:
		return "goes above " + show(w.Value)
	case valuewatch.OpBelow:
		return "goes below " + show(w.Value)
	case valuewatch.OpMoves:
		return "moves by more than " + show(w.Value) + "%"
	}
	return "changes"
}

// freeWatchID makes a watch's name from its label (lower-case letters, digits and hyphens, starting with a letter, at most 24 characters) that no saved watch
// has, as the card's own form does.
func freeWatchID(label string, saved []valuewatch.Watch) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(label) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	base := strings.TrimLeft(strings.Trim(b.String(), "-"), "0123456789-")
	base = strings.Trim(base[:min(len(base), 21)], "-")
	if base == "" {
		base = "watch"
	}
	id := base
	for n := 2; slices.ContainsFunc(saved, func(o valuewatch.Watch) bool { return o.ID == id }); n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}
