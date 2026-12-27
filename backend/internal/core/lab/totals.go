package lab

import (
	"cmp"
	"maps"
	"slices"
)

// ModelTotal is what one model did for the experiments that are kept: a version that made room, or went with its experiment, is not in it any more.
type ModelTotal struct {
	// Model is "" for builds from before this was counted whose experiment named none: the owner's chosen one of that time wrote them.
	Model            string `json:"model"`
	Builds           int    `json:"builds"`
	Failed           int    `json:"failed"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	// Estimated says that a part of the tokens is worked out and not counted by the provider.
	Estimated bool `json:"estimated"`
	// Uncounted is how many of the builds nothing is known of.
	Uncounted int `json:"uncounted"`
}

// ModelTotals sums every version that has ended by the model that wrote it, the one with the most tokens first.
func ModelTotals(all []Experiment) []ModelTotal {
	by := map[string]*ModelTotal{}
	for _, e := range all {
		for _, v := range e.Versions {
			if v.State != StateBuilding {
				addVersion(by, e.Model, v)
			}
		}
	}
	out := make([]ModelTotal, 0, len(by))
	for _, name := range slices.Sorted(maps.Keys(by)) {
		out = append(out, *by[name])
	}
	slices.SortStableFunc(out, func(a, b ModelTotal) int {
		return cmp.Compare(b.PromptTokens+b.CompletionTokens, a.PromptTokens+a.CompletionTokens)
	})
	return out
}

func addVersion(by map[string]*ModelTotal, model string, v Version) {
	if v.Use != nil {
		model = v.Use.Model
	}
	t := by[model]
	if t == nil {
		t = &ModelTotal{Model: model}
		by[model] = t
	}
	t.Builds++
	if v.State == StateFailed {
		t.Failed++
	}
	if v.Use == nil {
		t.Uncounted++
		return
	}
	t.PromptTokens += v.Use.PromptTokens
	t.CompletionTokens += v.Use.CompletionTokens
	t.Estimated = t.Estimated || v.Use.Estimated
}
