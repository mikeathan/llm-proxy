package agents

import (
	"regexp"
	"strings"
	"time"
)

// A panel is read again every few minutes, so a title with the day it was made on is wrong the next morning: "2026-12-23 (Wednesday) Weather".

// dayForms are the ways a model writes a date, the longer ones first.
var dayForms = []string{
	"2006-01-02", "02/01/2006", "01/02/2006", "2 January 2006", "January 2, 2006", "2 Jan 2006", "Jan 2, 2006", "2 January", "January 2", "2 Jan", "Jan 2",
}

var (
	emptyBrackets = regexp.MustCompile(`\(\s*[,;:–-]*\s*\)|\[\s*\]`)
	manySpaces    = regexp.MustCompile(`\s+`)
	leftForADay   = regexp.MustCompile(`(?i)\s+(for|on|of|from)$`)
)

// undated is a title without today's date, and without the weekday beside it. A weekday or any other date alone is what the panel is about.
func undated(title string, now time.Time) string {
	title = strings.TrimSpace(title)
	out := title
	for _, form := range dayForms {
		out = dropWord(out, now.Format(form))
	}
	if out == title {
		return title
	}
	out = dropWord(dropWord(out, now.Format("Monday")), now.Format("Mon"))
	out = emptyBrackets.ReplaceAllString(out, " ")
	out = strings.Trim(manySpaces.ReplaceAllString(out, " "), " ,;:–—-")
	return leftForADay.ReplaceAllString(out, "")
}

func dropWord(s, word string) string {
	return regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(word)+`\b`).ReplaceAllString(s, "")
}

// undate takes today's date out of a drafted panel's title and the titles of its pieces. A title that was nothing else is made from the tool, as if it was left out.
func undate(d *draftPanel, now time.Time) {
	d.Title = undated(d.Title, now)
	for i := range d.Pieces {
		d.Pieces[i].Title, d.Pieces[i].Label = undated(d.Pieces[i].Title, now), undated(d.Pieces[i].Label, now)
	}
}
