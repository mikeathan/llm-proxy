package sources

import (
	"regexp"
	"strings"
)

// A profile or a repost, as the news search indexes a post of X: the title is the account's name and handle (with " on X" after it, or not) or "Reposts
// by", and there is no post text behind it. Nothing in it can be judged against what the owner looks for.
var (
	profileTitleRe = regexp.MustCompile(`\(@[\w.]+\)(\s+on X)?$`)
	repostTitleRe  = regexp.MustCompile(`^Reposts? by `)
)

// xPublisher is the publisher the X search gives every post (x.go). Only there is a one-word title a handle: elsewhere a one-word headline is a headline.
const xPublisher = "X"

// HasNoText says an item carries no words to judge: no body and a title that is empty, a profile or repost card, or (from X) one bare token such as a
// handle or a short link. Such an item would only take a place in a batch and be turned away, so a run records it as seen without asking a model. An item with body text is
// never empty, whatever its title.
func HasNoText(it Item) bool {
	if strings.TrimSpace(it.Text) != "" {
		return false
	}
	title := strings.TrimSpace(it.Title)
	bareFromX := it.Publisher == xPublisher && len(strings.Fields(title)) == 1
	return title == "" || bareFromX || profileTitleRe.MatchString(title) || repostTitleRe.MatchString(title)
}
