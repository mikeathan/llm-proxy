package places

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// maxChecked is how many places of one look are read up, the first ones: two requests to a shared service.
const maxChecked = 2 * lookupBatch

// narrow reads the entries of the places found and keeps those that have what is asked. A place that says nothing is left out and counted, because "does not
// say" is not "no".
func (s *Stack) narrow(ctx context.Context, r *Result, asked []string, check bool) error {
	known, words := needsFrom(asked)
	if (len(known)+len(words) == 0 && !check) || len(r.Places) == 0 {
		return nil
	}
	list := r.Places[:min(len(r.Places), maxChecked)]
	left := len(r.Places) - len(list)
	records, err := s.records(ctx, idsOf(list))
	filter := len(known)+len(words) > 0
	if err != nil && (filter || len(records) == 0) {
		return err
	}
	r.Checked = true
	for _, n := range known {
		r.Needs = append(r.Needs, n.label)
	}
	r.Needs = append(r.Needs, words...)
	verdicts := make([]verdict, len(list))
	for i := range list {
		rec, ok := records[list[i].ID]
		if ok {
			s.fill(&list[i], rec)
		}
		verdicts[i] = meets(list[i], rec, known, words)
	}
	if filter {
		var silent int
		r.Places, silent = fitting(list, verdicts)
		r.Notes = append(r.Notes, checkedNotes(len(list), silent, left)...)
	}
	return nil
}

// fitting keeps the places that have what is needed, and counts those that do not say.
func fitting(list []Place, verdicts []verdict) (kept []Place, silent int) {
	kept = []Place{}
	for i, v := range verdicts {
		switch v {
		case yes:
			kept = append(kept, list[i])
		case unsaid:
			silent++
		}
	}
	return kept, silent
}

func idsOf(list []Place) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		if p.ID != "" {
			out = append(out, p.ID)
		}
	}
	return out
}

// fill adds what the entry says to a place of a list.
func (s *Stack) fill(p *Place, r record) {
	p.Now, p.Cuisine, p.Offers = s.openNow(r), factValue(r.Tags["cuisine"]), offers(r.Tags)
}

// meets asks a place for everything that is needed: no when it says no to one, unsaid when it is silent on one.
func meets(p Place, r record, known []need, words []string) verdict {
	out := yes
	add := func(v verdict) {
		if v == no || (v == unsaid && out == yes) {
			out = v
		}
	}
	for _, n := range known {
		if n.id == needOpen {
			add(openVerdict(p.Now))
		} else {
			add(n.answer(r.Tags))
		}
	}
	for _, w := range words {
		add(r.serves(w))
	}
	return out
}

func openVerdict(now *OpenNow) verdict {
	switch {
	case now == nil:
		return unsaid
	case now.Open:
		return yes
	}
	return no
}

func checkedNotes(checked, silent, left int) (out []string) {
	if silent > 0 {
		out = append(out, fmt.Sprintf("%d of the %d places checked do not say, so one that fits may be missing.", silent, checked))
	}
	if left > 0 {
		out = append(out, fmt.Sprintf("Only the first %d places were checked, not the other %d. Look in a smaller area to check them all.", checked, left))
	}
	return out
}

// needViews are the needs the page offers as buttons.
func needViews() []chipView {
	out := make([]chipView, len(needs))
	for i, n := range needs {
		out[i] = chipView{ID: n.id, Label: n.label}
	}
	return out
}

// needsIn splits what a model wrote in one text ("open now, wheelchair").
func needsIn(text string) []string {
	return slices.DeleteFunc(strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' }), func(s string) bool { return strings.TrimSpace(s) == "" })
}
