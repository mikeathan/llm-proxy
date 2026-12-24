package brief

import (
	"context"
	"errors"
	"fmt"
	"time"

	"llm-proxy-stacks/newsroom/sources"
)

// Outcome is what one collection of one topic did, for the caller to log or show.
type Outcome struct {
	TopicID  int64    `json:"topic_id"`
	Name     string   `json:"name"`
	New      int      `json:"new"`
	Problems []string `json:"problems,omitempty"`
}

// Collector reads the sources of the topics that are due and puts the headlines in the pool. It reads and stores; it never calls a model. Tick does one
// pass and returns, and the stack's one loop calls it on a timer: the collector owns no goroutine.
type Collector struct {
	Timing
	Store   *Store
	Readers *sources.Registry
}

// Collecting says whether an edition is in its collection window at now: it is enabled and its next ready time is no more than CollectFor away.
func (c *Collector) Collecting(e Edition, now time.Time) (bool, error) {
	if !e.Enabled {
		return false, nil
	}
	ready, err := c.NextReady(e, now)
	if err != nil || ready.IsZero() {
		return false, err
	}
	return ready.Sub(now) <= e.CollectFor, nil
}

// FreshFor is how old a topic's headlines may be when an edition is written: older ones are read again just before (CollectStale).
const FreshFor = 20 * time.Minute

// dueTopics are the topics some collecting edition lists and that were last collected at least that edition's CollectEvery ago (or never). A topic in
// several collecting editions follows the shortest interval. An edition whose schedule cannot be read is named in the error; the others still count.
func (c *Collector) dueTopics(now time.Time) ([]Topic, error) {
	every := map[int64]time.Duration{}
	var bad error
	for _, e := range c.Store.Editions() {
		on, err := c.Collecting(e, now)
		if err != nil {
			bad = errors.Join(bad, fmt.Errorf("edition %d: %w", e.ID, err))
			continue
		}
		if !on {
			continue
		}
		for _, s := range e.Sections {
			if d, ok := every[s.TopicID]; !ok || e.CollectEvery < d {
				every[s.TopicID] = e.CollectEvery
			}
		}
	}
	var due []Topic
	for _, t := range c.Store.Topics() {
		if d, ok := every[t.ID]; ok && (t.LastCollected.IsZero() || !now.Before(t.LastCollected.Add(d))) {
			due = append(due, t)
		}
	}
	return due, bad
}

// Tick collects every topic that is due, one after another, and returns what each did. A cancelled context stops before the next topic.
func (c *Collector) Tick(ctx context.Context) ([]Outcome, error) {
	now := c.now()
	due, bad := c.dueTopics(now)
	var out []Outcome
	for _, t := range due {
		if ctx.Err() != nil {
			break
		}
		o, err := c.collect(ctx, t, now)
		if errors.Is(err, ErrNotFound) {
			continue // the owner deleted the topic while this pass ran: carry on with the others
		}
		if err != nil {
			return out, errors.Join(bad, err)
		}
		out = append(out, o)
	}
	return out, bad
}

// CollectNow collects one topic now, whatever the schedule says (the owner pressed "collect now").
func (c *Collector) CollectNow(ctx context.Context, id int64) (Outcome, error) {
	t, err := c.Store.Topic(id)
	if err != nil {
		return Outcome{}, err
	}
	return c.collect(ctx, t, c.now())
}

// CollectStale collects the topics of an edition that were never collected or not within FreshFor, so an edition is written from what the sources say now
// and not from what they said hours ago. A topic that was collected recently is left alone. It returns what each collected topic did.
func (c *Collector) CollectStale(ctx context.Context, editionID int64, progress Progress) ([]Outcome, error) {
	e, err := c.Store.Edition(editionID)
	if err != nil {
		return nil, err
	}
	now := c.now()
	var out []Outcome
	for i, s := range e.Sections {
		progress.tell(Step{Stage: StageReading, Done: i, Total: len(e.Sections)})
		t, err := c.Store.Topic(s.TopicID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return out, err
		}
		if ctx.Err() != nil {
			break
		}
		if !t.LastCollected.IsZero() && now.Before(t.LastCollected.Add(FreshFor)) {
			continue
		}
		o, err := c.collect(ctx, t, now)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return out, err
		}
		out = append(out, o)
	}
	return out, nil
}

// collect reads every source of the topic and stores what they answered. A source that fails is named in the outcome and in the topic's record; the
// others still count. Every source failing is recorded too, so the owner sees why a section is empty, and the topic is read again at its next interval.
func (c *Collector) collect(ctx context.Context, t Topic, now time.Time) (Outcome, error) {
	specs := t.Readers()
	var got Collection
	for i, read := range c.Readers.ReadAll(ctx, specs) {
		h := SourceHealth{Name: specs[i].Name(), Kind: specs[i].Kind, ReadAt: now.UTC(), Items: len(read.Items)}
		if read.Err != nil {
			h.Problem = read.Err.Error() // every reader already names itself in its error
			got.Problems = append(got.Problems, h.Problem)
		}
		for _, it := range read.Items {
			if it.At.After(h.Newest) && !it.At.After(now) {
				h.Newest = it.At
			}
		}
		got.Items, got.Sources = append(got.Items, read.Items...), append(got.Sources, h)
	}
	if err := ctx.Err(); err != nil {
		return Outcome{}, err // stopped while reading: what failed for that reason is no news about the sources
	}
	added, err := c.Store.RecordCollection(t.ID, got, now)
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{TopicID: t.ID, Name: t.Name, New: added, Problems: got.Problems}, nil
}
