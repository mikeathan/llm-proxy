package sources

import (
	"errors"
	"fmt"
	"net/http"
)

// What became of each read the last time it was made, so the assistant can see which of the owner's reads need a fix without anyone asking
// (ADR-0105). An outcome belongs to the read as it was saved: an edited read starts clean.

// The outcomes of a read.
const (
	// StateUnknown: not read since the stack started, or since the read was last saved.
	StateUnknown = "not_read_yet"
	StateOK      = "ok"
	// StateNeedsPicks: the answer was too large for the chat and the read picks no values, so a read that picks some would fit.
	StateNeedsPicks = "needs_picks"
	// StateTooBig: the answer was too large for the chat even with the values the read picks.
	StateTooBig = "too_big"
	// StateMissing: the read answered, but none of the values it picks was in the answer.
	StateMissing = "values_missing"
	// StateMoved: the read answered before and now gets a 404 for the same path: the service probably renamed it, so its API description is the place to look
	// for the read again (ADR-0113).
	StateMoved = "moved"
	// StateError: the read failed; the detail is the reader's own fixed phrase, never the address.
	StateError = "error"
)

// outcome is one remembered result; key is the read's cache key, which changes with anything that shapes the request or the reading.
type outcome struct {
	key, state, detail string
	// dry are the labels of the fields the last answer left empty while the rest had values; the next-step examples skip them.
	dry []string
}

// ReadState is one read and how it stands.
type ReadState struct {
	Name   string   `json:"name"`
	State  string   `json:"state"`
	Detail string   `json:"detail,omitempty"`
	Dry    []string `json:"dry,omitempty"`
}

// Note remembers what became of a read. A caller that fits an answer to the chat notes needs_picks, too_big or ok; the reader notes errors and
// missing values itself.
func (r *Reader) Note(s Source, rd Read, state, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.outcomes[slot(s.Name, rd.Name)] = outcome{key: cacheKey(s, rd), state: state, detail: detail}
}

// noteFailure records a failed read: moved when it answered under this very definition before and now gets a 404, an error otherwise.
func (r *Reader) noteFailure(s Source, rd Read, at, key string, err error) {
	var status *statusError
	r.mu.Lock()
	moved := errors.As(err, &status) && status.code == http.StatusNotFound && r.worked[at] == key
	r.mu.Unlock()
	if moved {
		r.Note(s, rd, StateMoved, err.Error())
		return
	}
	r.Note(s, rd, StateError, err.Error())
}

// statusError is a read answered with an error status. Its words are ErrStatus's own with the code, and it is an ErrStatus.
type statusError struct{ code int }

func (e *statusError) Error() string        { return fmt.Sprintf("%s (HTTP %d)", ErrStatus.Error(), e.code) }
func (e *statusError) Is(target error) bool { return target == ErrStatus }

// noteReading records a read that answered: values missing, or fine unless an earlier chat call found it too large (that stays until a chat
// call of the same read fits, because a panel's larger allowance would otherwise hide it).
func (r *Reader) noteReading(s Source, rd Read, reading Reading) {
	if reading.AllMissing() {
		r.Note(s, rd, StateMissing, "")
		return
	}
	if cur := r.state(s, rd); cur != StateNeedsPicks && cur != StateTooBig {
		r.Note(s, rd, StateOK, "")
	}
	r.noteDry(s, rd, reading.Dry(rd))
}

// noteDry remembers which fields the last answer left empty, on the outcome the read already has.
func (r *Reader) noteDry(s Source, rd Read, dry []Field) {
	labels := make([]string, 0, len(dry))
	for _, f := range dry {
		labels = append(labels, f.Label)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if o, ok := r.outcomes[slot(s.Name, rd.Name)]; ok && o.key == cacheKey(s, rd) {
		o.dry = labels
		r.outcomes[slot(s.Name, rd.Name)] = o
	}
}

func (r *Reader) state(s Source, rd Read) string {
	st, _ := r.stateDetail(s, rd)
	return st
}

func (r *Reader) stateDetail(s Source, rd Read) (string, string) {
	st, detail, _ := r.stateFull(s, rd)
	return st, detail
}

func (r *Reader) stateFull(s Source, rd Read) (string, string, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.outcomes[slot(s.Name, rd.Name)]
	if !ok || o.key != cacheKey(s, rd) {
		return StateUnknown, "", nil
	}
	return o.state, o.detail, o.dry
}

// States are the source's reads with how each stands, in the order saved.
func (r *Reader) States(s Source) []ReadState {
	out := make([]ReadState, 0, len(s.Reads))
	for _, rd := range s.Reads {
		st, detail, dry := r.stateFull(s, rd)
		out = append(out, ReadState{Name: rd.Name, State: st, Detail: detail, Dry: dry})
	}
	return out
}

// Worst is the state that most needs the owner's attention among states, ok when none does.
func Worst(states []ReadState) string {
	rank := map[string]int{StateMoved: 5, StateError: 4, StateMissing: 3, StateNeedsPicks: 2, StateTooBig: 1}
	worst := StateOK
	for _, st := range states {
		if rank[st.State] > rank[worst] {
			worst = st.State
		}
	}
	return worst
}
