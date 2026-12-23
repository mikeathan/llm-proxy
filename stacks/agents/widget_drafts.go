package agents

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"
)

// Widget drafts (ADR-0163): a widget the builder finished and the owner has not added yet. The core keeps a build for half an hour and loses it at a
// restart; the stack copies a finished widget to a file of its own, by the id of its build, so its card goes on working and the Panels page lists it until
// the owner adds it or discards it. A draft holds the code, the words it was asked with and the calls it would read; never a reading. Scripts are not
// kept: a script's build holds the owner's data. One that failed is kept too, with why and with what it was asked, so the owner can press "Try again"
// without going back to the chat (ADR-0167); one the owner stopped is not.
const (
	// WidgetDraftsFile holds the widgets that are built and not added.
	WidgetDraftsFile = "agent-widget-drafts.json"
	// RouteWidgetDrafts lists the drafts (GET) and discards one with the versions it was changed from (DELETE, the build's id in the query).
	RouteWidgetDrafts = "/admin/api/widgets/drafts"
	// maxWidgetDrafts bounds what is kept, versions included; older versions go first, then the oldest.
	maxWidgetDrafts = 12

	stateBuilding = "building"
	stateReady    = "ready"
	stateFailed   = "failed"
	// failureCancelled is the core's word for a build the owner stopped.
	failureCancelled = "cancelled"

	// buildLost is why a build ended that the core knows nothing of any more: it was still being written when the service stopped.
	buildLost = "The service was restarted while this was being built."
)

// keptDraft is one draft. Code and Sentence are empty while it is being built; Sentence says why one that failed did.
type keptDraft struct {
	widgetCard
	At     time.Time `json:"at"`
	Code   string    `json:"code,omitempty"`
	Detail string    `json:"detail,omitempty"`
	// Change is what the owner asked to change last, and Before the build it was changed from, which stays to go back to.
	Change string `json:"change,omitempty"`
	Before string `json:"before,omitempty"`
	// Asked is what the builder was asked, when that is not the card's request: a change, or a fix with the line it is for.
	Asked    string `json:"asked,omitempty"`
	Failure  string `json:"failure,omitempty"`
	Sentence string `json:"sentence,omitempty"`
}

func (k keptDraft) state() string {
	switch {
	case k.Code != "":
		return stateReady
	case k.Sentence != "":
		return stateFailed
	}
	return stateBuilding
}

// draftView is a draft as the Panels page lists it: with no code, which the build route answers.
type draftView struct {
	widgetCard
	At     time.Time `json:"at"`
	State  string    `json:"state"`
	Change string    `json:"change,omitempty"`
	Before string    `json:"before,omitempty"`
}

type draftDoc struct {
	Drafts []keptDraft `json:"drafts"`
}

// draftStore is the file of drafts, oldest first.
type draftStore struct {
	mu  sync.Mutex
	dir stacksdk.DataDir
	log stacksdk.Logger
	// settled is true once nothing in the file is still being built, so the minute tick does not read it for nothing.
	settled bool
}

func (d *draftStore) read() ([]keptDraft, error) {
	if d.dir == nil {
		return nil, errors.New("the widget drafts have no folder")
	}
	data, err := d.dir.Read(WidgetDraftsFile)
	if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read the widget drafts: %w", err)
	}
	var doc draftDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, errors.Join(fmt.Errorf("failed to decode the widget drafts: %w", err), d.dir.Quarantine(WidgetDraftsFile))
	}
	return doc.Drafts, nil
}

// change reads the drafts, lets fn change them and writes them when it says that it did.
func (d *draftStore) change(fn func([]keptDraft) ([]keptDraft, bool)) ([]keptDraft, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	list, err := d.read()
	if err != nil {
		return nil, err
	}
	next, changed := fn(list)
	if changed {
		data, err := json.Marshal(draftDoc{Drafts: next})
		if err != nil {
			return list, fmt.Errorf("failed to encode the widget drafts: %w", err)
		}
		if err := d.dir.Write(WidgetDraftsFile, data); err != nil {
			return list, fmt.Errorf("failed to save the widget drafts: %w", err)
		}
	}
	d.settled = !slices.ContainsFunc(next, func(k keptDraft) bool { return k.state() == stateBuilding })
	return next, nil
}

func (d *draftStore) quiet() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.settled
}

func (d *draftStore) warn(err error) {
	if err != nil && d.log != nil {
		d.log.Log(stacksdk.LevelWarn, "widget drafts", "error", err.Error())
	}
}

// noteDraft remembers a build that has just been started. A draft that cannot be written is logged and never stops the build: its card still follows it.
func (s *Stack) noteDraft(k keptDraft) {
	k.At = s.now().UTC()
	_, err := s.drafts.change(func(list []keptDraft) ([]keptDraft, bool) {
		list = append(slices.DeleteFunc(list, func(o keptDraft) bool { return o.Build == k.Build }), k)
		for len(list) > maxWidgetDrafts {
			// An older version goes before one that failed, and that before a widget that is the only one of its kind.
			at := slices.IndexFunc(list, func(o keptDraft) bool { return superseded(list, o) })
			if at < 0 {
				at = max(0, slices.IndexFunc(list, func(o keptDraft) bool { return o.state() == stateFailed }))
			}
			list = slices.Delete(list, at, at+1)
		}
		return list, true
	})
	s.drafts.warn(err)
}

// noteChange remembers a build started from a draft: the same card, going on with the new build.
func (s *Stack) noteChange(from, build, change, asked string) {
	at, ok := s.draft(from)
	if !ok {
		return // a build from before drafts were kept: its card follows the new one as it did
	}
	at.Build, at.Code, at.Detail, at.Change, at.Before, at.Asked = build, "", "", change, from, asked
	s.noteDraft(at)
}

// noteRetry puts a new build in the place of the one that failed.
func (s *Stack) noteRetry(failed keptDraft, build string) {
	again := failed
	again.Build, again.Failure, again.Sentence, again.Detail = build, "", "", ""
	_, err := s.drafts.change(func(list []keptDraft) ([]keptDraft, bool) {
		return slices.DeleteFunc(list, func(o keptDraft) bool { return o.Build == failed.Build }), true
	})
	s.drafts.warn(err)
	s.noteDraft(again)
}

// draft is the kept draft of a build.
func (s *Stack) draft(build string) (keptDraft, bool) {
	list, err := s.drafts.change(func(l []keptDraft) ([]keptDraft, bool) { return l, false })
	s.drafts.warn(err)
	at := slices.IndexFunc(list, func(k keptDraft) bool { return k.Build == build })
	if at < 0 {
		return keptDraft{}, false
	}
	return list[at], true
}

// captureDrafts copies the widgets that have finished into the file, notes why others failed, and forgets those the owner stopped.
func (s *Stack) captureDrafts(ctx context.Context, t *toolsState) {
	if t == nil || t.host.Script == nil || s.drafts.quiet() {
		return
	}
	_, err := s.drafts.change(func(list []keptDraft) ([]keptDraft, bool) {
		changed := false
		next := make([]keptDraft, 0, len(list))
		for _, k := range list {
			now, keep := settledDraft(ctx, t, k)
			changed = changed || !keep || now.state() != k.state()
			if keep {
				next = append(next, now)
			}
		}
		return next, changed
	})
	s.drafts.warn(err)
}

// settledDraft is a draft as its build stands now; keep is false for one the owner stopped.
func settledDraft(ctx context.Context, t *toolsState, k keptDraft) (now keptDraft, keep bool) {
	if k.state() != stateBuilding {
		return k, true
	}
	b, err := t.host.Script.Build(ctx, k.Build)
	switch {
	case stacksdk.CodeOf(err) == stacksdk.CodeNotFound:
		k.Sentence = buildLost
	case err != nil: // a blip: it is read again
	case b.State == stateReady:
		k.Code, k.Detail = b.Code, b.Detail
	case b.State == stateFailed:
		k.Failure, k.Sentence, k.Detail = b.Failure, cmp.Or(b.Sentence, buildLost), b.Detail
		return k, b.Failure != failureCancelled
	}
	return k, true
}

// build is a build by its id: the core's, or, once the core has forgotten it, the draft kept of it.
func (s *Stack) build(ctx context.Context, t *toolsState, id string) (stacksdk.ScriptBuild, error) {
	b, err := t.host.Script.Build(ctx, id)
	if stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		if err == nil && b.Kind == stacksdk.BuildWidget && b.State == stateReady {
			s.captureDrafts(ctx, t)
			if k, ok := s.draft(id); ok && k.Code != "" {
				b.ExpiresInSeconds = 0 // the draft outlives the core's build
			}
		}
		return b, err
	}
	s.captureDrafts(ctx, t)
	k, ok := s.draft(id)
	if !ok || k.state() == stateBuilding {
		return b, err
	}
	return stacksdk.ScriptBuild{ID: id, Kind: stacksdk.BuildWidget, State: k.state(), Request: k.Request, Code: k.Code, Detail: k.Detail, Failure: k.Failure, Sentence: k.Sentence}, nil
}

// family is the builds one widget went through: this one, those it was changed from and those that were changed from it.
func family(list []keptDraft, build string) map[string]bool {
	in := map[string]bool{build: true}
	for grown := true; grown; {
		grown = false
		for _, k := range list {
			if k.Before != "" && in[k.Build] != in[k.Before] {
				in[k.Build], in[k.Before], grown = true, true, true
			}
		}
	}
	return in
}

// dropDraft forgets a widget that was added or discarded, in every version; one that is still being built is stopped, or it would hold the model for nothing.
func (s *Stack) dropDraft(ctx context.Context, t *toolsState, build string) (found bool, err error) {
	return s.dropDrafts(ctx, t, build, family)
}

// dropDrafts forgets the drafts that go with a build, by which, and stops those that are still being built.
func (s *Stack) dropDrafts(ctx context.Context, t *toolsState, build string, which func([]keptDraft, string) map[string]bool) (found bool, err error) {
	var running []string
	_, err = s.drafts.change(func(list []keptDraft) ([]keptDraft, bool) {
		found = slices.ContainsFunc(list, func(k keptDraft) bool { return k.Build == build })
		if !found {
			return list, false
		}
		in := which(list, build)
		return slices.DeleteFunc(list, func(k keptDraft) bool {
			if in[k.Build] && k.state() == stateBuilding {
				running = append(running, k.Build)
			}
			return in[k.Build]
		}), true
	})
	if t == nil || t.host.Script == nil {
		return found, err
	}
	for _, id := range running {
		_ = t.host.Script.CancelBuild(ctx, id) // one that has just ended is not there to stop
	}
	return found, err
}

// discarded is what goes with a draft the owner discards: a finished widget with every version of it, but of a change that is still being built, or that failed, only the
// change, so the finished widget it was asked of stays.
func discarded(list []keptDraft, build string) map[string]bool {
	at := slices.IndexFunc(list, func(k keptDraft) bool { return k.Build == build })
	if at >= 0 && list[at].Code == "" {
		return map[string]bool{build: true}
	}
	return family(list, build)
}

// superseded says whether a finished change took the place of a draft, which is then only kept to go back to.
func superseded(list []keptDraft, k keptDraft) bool {
	return slices.ContainsFunc(list, func(o keptDraft) bool { return o.Before == k.Build && o.Code != "" })
}

// draftsList is the drafts, newest first, each widget once: a version that was changed is left out once the change is there.
func (s *Stack) draftsList(ctx context.Context, t *toolsState, _ stacksdk.Request) stacksdk.Response {
	s.captureDrafts(ctx, t)
	list, err := s.drafts.change(func(l []keptDraft) ([]keptDraft, bool) { return l, false })
	if err != nil {
		return failure(http.StatusInternalServerError, "the widget drafts could not be read")
	}
	views := make([]draftView, 0, len(list))
	for _, k := range slices.Backward(list) {
		if superseded(list, k) {
			continue
		}
		views = append(views, draftView{widgetCard: k.widgetCard, At: k.At, State: k.state(), Change: k.Change, Before: k.Before})
	}
	return ok(map[string]any{"drafts": views, "max": maxWidgetDrafts})
}

// draftDiscard forgets one draft for good. It is an ordinary signed-in write, as removing a widget is.
func (s *Stack) draftDiscard(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	query, err := url.ParseQuery(req.Query)
	id := query.Get("id")
	if err != nil || id == "" {
		return failure(http.StatusBadRequest, "the id of the draft is required")
	}
	s.captureDrafts(ctx, t) // one that has just finished is a finished widget, whatever the page last showed
	found, err := s.dropDrafts(ctx, t, id, discarded)
	switch {
	case err != nil:
		return failure(http.StatusInternalServerError, "the draft could not be discarded")
	case !found:
		return failure(http.StatusNotFound, "that draft is gone")
	}
	return stacksdk.Response{Status: http.StatusNoContent}
}
