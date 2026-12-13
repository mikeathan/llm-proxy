package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Duplicates: the same fact saved twice, or said twice in nearly the same words. Like the stale sweep this only proposes: the operator
// ticks the copies to archive, the archive keeps them and a run can be undone. The model is not asked; a fact is a copy only by its words.

const (
	// duplicateSimilarity is the share of words two facts must have in common (Jaccard) to be one fact said twice. High on purpose: a
	// pair that differs by a number or a name is two facts.
	duplicateSimilarity = 0.8
	// duplicateMinWords keeps a very short fact ("Yes", "Use Go") from matching others by chance.
	duplicateMinWords = 3
	// maxDuplicateScan bounds the pairwise comparison to the newest facts of each type.
	maxDuplicateScan = 1000
)

// DuplicateGroup is one fact the operator keeps and the copies of it that could go.
type DuplicateGroup struct {
	Keep   MemoryEntry   `json:"keep"`
	Copies []MemoryEntry `json:"copies"`
	Reason string        `json:"reason"`
}

// DuplicateGroups lists the workspace's long-term and profile facts that repeat each other. It changes nothing.
func (s *Store) DuplicateGroups(ctx context.Context, wsID string) ([]DuplicateGroup, error) {
	if err := s.FlushUsage(ctx); err != nil {
		return nil, fmt.Errorf("memory duplicates: %w", err)
	}
	var groups []DuplicateGroup
	for _, t := range []MemoryType{LongTerm, UserProfile} {
		entries, err := s.List(ctx, wsID, t, maxDuplicateScan, 0)
		if err != nil {
			return nil, fmt.Errorf("memory duplicates: %w", err)
		}
		groups = append(groups, groupDuplicates(entries)...)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Keep.ID < groups[j].Keep.ID })
	return groups, nil
}

// groupDuplicates joins facts whose words match into groups (a fact joins the group of any it matches) and keeps the best of each.
func groupDuplicates(entries []MemoryEntry) []DuplicateGroup {
	var cands []MemoryEntry
	var words []map[string]bool
	for _, e := range entries {
		if e.ExpiresAt != "" {
			continue // expiring facts are the reaper's
		}
		w := wordSet(e.Content)
		if len(w) < duplicateMinWords {
			continue
		}
		cands = append(cands, e)
		words = append(words, w)
	}
	parent := make([]int, len(cands))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i := range cands {
		for j := i + 1; j < len(cands); j++ {
			if sameFact(words[i], words[j]) {
				parent[find(j)] = find(i)
			}
		}
	}
	byRoot := map[int][]MemoryEntry{}
	for i, e := range cands {
		byRoot[find(i)] = append(byRoot[find(i)], e)
	}
	var out []DuplicateGroup
	for _, members := range byRoot {
		if len(members) < 2 {
			continue
		}
		sort.SliceStable(members, func(a, b int) bool { return betterToKeep(members[a], members[b]) })
		out = append(out, DuplicateGroup{Keep: members[0], Copies: members[1:], Reason: "says the same as another fact"})
	}
	return out
}

// betterToKeep orders the fact to keep first: always-loaded, then pinned, then the most used, then the oldest.
func betterToKeep(a, b MemoryEntry) bool {
	if a.IsHot() != b.IsHot() {
		return a.IsHot()
	}
	if a.Priority != b.Priority {
		return a.Priority > b.Priority
	}
	if ua, ub := a.InjectedCount+a.SearchedCount, b.InjectedCount+b.SearchedCount; ua != ub {
		return ua > ub
	}
	return a.ID < b.ID
}

func wordSet(text string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		set[w] = true
	}
	return set
}

// sameFact is true when the word sets overlap enough and agree on every number: "port 5433" and "port 5434" are two facts.
func sameFact(a, b map[string]bool) bool {
	shared := 0
	for w := range a {
		if b[w] {
			shared++
		}
	}
	union := len(a) + len(b) - shared
	if union == 0 || float64(shared)/float64(union) < duplicateSimilarity {
		return false
	}
	return numbersOf(a) == numbersOf(b)
}

// numbersOf is the sorted digit-bearing words of a set, as one string to compare.
func numbersOf(set map[string]bool) string {
	var nums []string
	for w := range set {
		if strings.IndexFunc(w, unicode.IsDigit) >= 0 {
			nums = append(nums, w)
		}
	}
	sort.Strings(nums)
	return strings.Join(nums, " ")
}

// ArchiveDuplicates archives the asked facts that are copies in the groups as they stand now (the keeper of a group is never moved, and a
// fact that stopped being a copy is skipped), as one run that RestoreArchived undoes.
func (s *Store) ArchiveDuplicates(ctx context.Context, wsID string, ids []int64, now time.Time) (string, ArchiveResult, error) {
	groups, err := s.DuplicateGroups(ctx, wsID)
	if err != nil {
		return "", ArchiveResult{Archived: []int64{}, Skipped: []int64{}}, err
	}
	eligible := map[int64]string{}
	for _, g := range groups {
		for _, c := range g.Copies {
			eligible[c.ID] = g.Reason
		}
	}
	return s.archiveEligible(ctx, wsID, ids, now, eligible)
}
