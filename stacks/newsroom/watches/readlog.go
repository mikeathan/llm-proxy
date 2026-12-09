package watches

import (
	"sort"
	"time"

	"llm-proxy-stacks/newsroom/sources"
)

// The read log is the look-back list behind "Read today": every item a run read and what it did with it, so the owner can tune a watch by seeing what
// it passed over. It is a record of its own, kept apart from the seen ledger (which is the dedup memory and is capped at MaxSeen), because the two have
// different jobs: a busy watch reads far more items than it keeps, and clearing the list must never make an item come back as new.
const (
	// ReadLogRetention is how long a read item stays listed; the list is for the last few days, not an archive.
	ReadLogRetention = 3 * 24 * time.Hour
	// MaxReadLog bounds one watch's list, newest kept.
	MaxReadLog = 300
	// maxReadLinkBytes drops a link too long to be worth keeping (a cut link would not open).
	maxReadLinkBytes = 300
	readTitleRunes   = 100
)

// ReadReason says what a run did with an item it read.
type ReadReason string

// The reasons. Sent is only logged once the message went; an item in the feed of a watch with no channel is InFeed.
const (
	ReasonSent    ReadReason = "sent"
	ReasonInFeed  ReadReason = "in_feed"
	ReasonLeftOut ReadReason = "left_out"
	ReasonRepeat  ReadReason = "repeat"
	ReasonSkipped ReadReason = "skipped"
	ReasonTooOld  ReadReason = "too_old"
	// ReasonNoText is a profile, a repost or a bare handle: no words to judge, so it was recorded as seen without a model.
	ReasonNoText    ReadReason = "no_text"
	ReasonFirstLook ReadReason = "first_look"
)

// ReadEntry is one item a run read: when, from which source, its title (cut to 100 characters), its link and what became of it.
type ReadEntry struct {
	WatchID int64      `json:"watch_id"`
	At      time.Time  `json:"at"`
	Source  string     `json:"source,omitempty"`
	Title   string     `json:"title"`
	Link    string     `json:"link,omitempty"`
	Reason  ReadReason `json:"reason"`
}

// ReadGroup is a batch of items that shared one reason.
type ReadGroup struct {
	Reason ReadReason
	Items  []sources.Item
}

// RecordRead adds the groups to the watch's read log at now, drops entries past ReadLogRetention and keeps the watch's newest MaxReadLog. It never
// touches the seen ledger.
func (s *Store) RecordRead(watchID int64, now time.Time, groups ...ReadGroup) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index(watchID) < 0 {
		return ErrNotFound
	}
	for _, g := range groups {
		for _, it := range g.Items {
			link := it.Link
			if len(link) > maxReadLinkBytes {
				link = ""
			}
			s.doc.ReadLog = append(s.doc.ReadLog, ReadEntry{WatchID: watchID, At: now.UTC(), Source: it.Source, Title: sources.Line(it.Title, readTitleRunes), Link: link, Reason: g.Reason})
		}
	}
	s.pruneReadLog(watchID, now)
	return s.saveLocked()
}

// pruneReadLog drops entries past the retention, then keeps the watch's newest MaxReadLog. The caller holds s.mu.
func (s *Store) pruneReadLog(watchID int64, now time.Time) {
	cutoff := now.Add(-ReadLogRetention)
	kept := s.doc.ReadLog[:0]
	own := 0
	for _, e := range s.doc.ReadLog {
		if !e.At.After(cutoff) {
			continue
		}
		kept = append(kept, e)
		if e.WatchID == watchID {
			own++
		}
	}
	s.doc.ReadLog = kept
	over := own - MaxReadLog
	if over <= 0 {
		return
	}
	// Entries are appended in time order, so the oldest of the watch's own come first.
	kept = s.doc.ReadLog[:0]
	for _, e := range s.doc.ReadLog {
		if e.WatchID == watchID && over > 0 {
			over--
			continue
		}
		kept = append(kept, e)
	}
	s.doc.ReadLog = kept
}

// ReadLog returns a copy of the entries at or after since, newest first, for one watch or (watchID 0) every watch that exists.
func (s *Store) ReadLog(watchID int64, since time.Time) []ReadEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ReadEntry
	for _, e := range s.doc.ReadLog {
		if e.At.Before(since) || (watchID != 0 && e.WatchID != watchID) || s.index(e.WatchID) < 0 {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

// ReadLogCount is how many entries the log holds, for every watch that exists.
func (s *Store) ReadLogCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, e := range s.doc.ReadLog {
		if s.index(e.WatchID) >= 0 {
			n++
		}
	}
	return n
}

// ClearReadLog removes every entry for good and reports how many went. The seen ledger stays, so an item already read does not come back as new.
func (s *Store) ClearReadLog() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.doc.ReadLog)
	if n == 0 {
		return 0, nil
	}
	s.doc.ReadLog = nil
	return n, s.saveLocked()
}
