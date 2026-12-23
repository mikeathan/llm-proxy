package scriptbuild

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestRepeats(t *testing.T) {
	var rows, css strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&rows, "<button class=\"key\" data-key=\"%d\">%d</button>\n", i, i)
		fmt.Fprintf(&css, ".c%d { color: var(--text); padding: 4px 8px; border: 1px solid var(--line); }\n", i)
	}
	block := "function draw() {\n  ctx.clearRect(0, 0, w, h)\n  points.forEach((p) => line(p.x, p.y))\n}\n"
	for name, tc := range map[string]struct {
		text string
		want bool
	}{
		"one line for ever":          {"<p>" + strings.Repeat("<br>\n", 1500), true},
		"a function over and over":   {goodWidget + strings.Repeat(block, 60), true},
		"a long part, four times":    {strings.Repeat(rows.String()[:1900], 5), true},
		"a loop cut mid-turn":        {strings.Repeat(block, 60) + block[:20], true},
		"rows that differ in number": {rows.String(), false},
		"many like rules":            {css.String(), false},
		"a short repeated tail":      {rows.String() + strings.Repeat("0,", 1000), false},
		"a short text":               {strings.Repeat("a", 500), false},
	} {
		if got := repeats(tc.text); got != tc.want {
			t.Errorf("%s: repeats = %v, want %v", name, got, tc.want)
		}
	}
}

// grow feeds a watcher the text a kilobyte at a time, as the completer does, and gives the error that ended it.
func grow(f format, text string) (error, int) {
	watch := watchFor(f)
	for n := 1024; n < len(text); n += 1024 {
		if err := watch(text[:n]); err != nil {
			return err, n
		}
	}
	return nil, len(text)
}

func prose(n int) string {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "Point %d is that the widget works as asked.\n", i)
	}
	return b.String()
}

func TestWatch_EndsAReplyOnlyWhenNothingMoreCanCome(t *testing.T) {
	f := widgetFormat(&build{})
	draft := "```html\n<b>draft</b>\n```\n"
	for name, tc := range map[string]struct {
		text string
		want error
	}{
		"a widget and a word":          {fenced(goodWidget) + prose(2000), nil},
		"a widget, then rambling":      {fenced(goodWidget) + prose(3*settledAfter), errSettled},
		"code that never closes":       {"```html\n" + prose(2*f.maxCode), errOversize},
		"a loop":                       {"```html\n<p>" + strings.Repeat("<br>\n", 3000), errRepeats},
		"thinking that is marked open": {"<think>" + draft + prose(3*settledAfter), nil},
	} {
		if got, at := grow(f, tc.text); !errors.Is(got, tc.want) || tc.want == nil && got != nil {
			t.Errorf("%s: ended by %v at %d, want %v", name, got, at, tc.want)
		}
	}
}

func BenchmarkWatchAFullReply(b *testing.B) {
	text := "```html\n" + prose(40<<10)
	for b.Loop() {
		grow(widgetFormat(&build{}), text)
	}
}
