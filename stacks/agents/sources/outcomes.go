package sources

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
	// StateError: the read failed; the detail is the reader's own fixed phrase, never the address.
	StateError = "error"
)

// outcome is one remembered result; key is the read's cache key, which changes with anything that shapes the request or the reading.
type outcome struct {
	key, state, detail string
}

// ReadState is one read and how it stands.
type ReadState struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

// Note remembers what became of a read. A caller that fits an answer to the chat notes needs_picks, too_big or ok; the reader notes errors and
// missing values itself.
func (r *Reader) Note(s Source, rd Read, state, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.outcomes[slot(s.Name, rd.Name)] = outcome{key: cacheKey(s, rd), state: state, detail: detail}
}

// noteReading records a read that answered: values missing, or fine unless an earlier chat call found it too large (that stays until a chat
// call of the same read fits, because a panel's larger allowance would otherwise hide it).
func (r *Reader) noteReading(s Source, rd Read, reading Reading) {
	if reading.AllMissing() {
		r.Note(s, rd, StateMissing, "")
		return
	}
	if cur := r.state(s, rd); cur == StateNeedsPicks || cur == StateTooBig {
		return
	}
	r.Note(s, rd, StateOK, "")
}

func (r *Reader) state(s Source, rd Read) string {
	st, _ := r.stateDetail(s, rd)
	return st
}

func (r *Reader) stateDetail(s Source, rd Read) (string, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.outcomes[slot(s.Name, rd.Name)]
	if !ok || o.key != cacheKey(s, rd) {
		return StateUnknown, ""
	}
	return o.state, o.detail
}

// States are the source's reads with how each stands, in the order saved.
func (r *Reader) States(s Source) []ReadState {
	out := make([]ReadState, 0, len(s.Reads))
	for _, rd := range s.Reads {
		st, detail := r.stateDetail(s, rd)
		out = append(out, ReadState{Name: rd.Name, State: st, Detail: detail})
	}
	return out
}

// Worst is the state that most needs the owner's attention among states, ok when none does.
func Worst(states []ReadState) string {
	rank := map[string]int{StateError: 4, StateMissing: 3, StateNeedsPicks: 2, StateTooBig: 1}
	worst := StateOK
	for _, st := range states {
		if rank[st.State] > rank[worst] {
			worst = st.State
		}
	}
	return worst
}
