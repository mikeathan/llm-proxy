package places

import (
	"fmt"
	"slices"
	"strings"

	"llm-proxy-stacks/sdk"
)

// maxQuick is how many quick searches the row holds.
const maxQuick = 24

// Quick is one search the owner starts with a press: a kind of the table, or words of their own ("Parcelforce").
type Quick struct {
	// What is what is searched for: the id of a kind, or words.
	What  string `json:"what"`
	Label string `json:"label"`
}

// kindView is a kind as the page offers it.
type kindView struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Group string `json:"group"`
}

func kindViews() []kindView {
	out := make([]kindView, len(kinds))
	for i, k := range kinds {
		out[i] = kindView{ID: k.id, Label: k.label, Group: k.group}
	}
	return out
}

// quick is the row the page shows: what the owner chose, or the first one. A kind has the name of the table.
func (d document) quick() []Quick {
	if len(d.Quick) == 0 {
		out := make([]Quick, len(firstQuick))
		for i, id := range firstQuick {
			out[i] = quickOf(Quick{What: id})
		}
		return out
	}
	out := make([]Quick, len(d.Quick))
	for i, q := range d.Quick {
		out[i] = quickOf(q)
	}
	return out
}

func quickOf(q Quick) Quick {
	if k, ok := kindByID(q.What); ok {
		return Quick{What: k.id, Label: k.label}
	}
	return Quick{What: q.What, Label: firstOf(q.Label, q.What)}
}

// setQuick replaces the row. An empty one goes back to the first row.
func (st *store) setQuick(list []Quick) ([]Quick, error) {
	if len(list) > maxQuick {
		return nil, stacksdk.Errorf(stacksdk.CodeInvalid, fmt.Sprintf("the row holds %d quick searches; remove one first", maxQuick))
	}
	kept := []Quick{}
	for _, q := range list {
		q = quickOf(Quick{What: oneLine(q.What, maxNameQuery), Label: oneLine(q.Label, maxPinGroup)})
		if q.What == "" || slices.ContainsFunc(kept, func(o Quick) bool { return strings.EqualFold(o.What, q.What) }) {
			continue
		}
		kept = append(kept, q)
	}
	err := st.change(func(d *document) error { d.Quick = kept; return nil })
	return st.read().quick(), err
}
