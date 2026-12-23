package scriptbuild

import (
	"context"
	"strconv"

	"llm-proxy/internal/core/scriptsource"
	"llm-proxy/internal/core/widgetsource"
)

const (
	widgetTooLarge = "it is too long: write a smaller one"
	// widgetMayFail opens the detail of a widget that still has a problem after its second try. It is kept, because the frame it runs in is what makes it
	// safe, and the owner sees it run before adding it.
	widgetMayFail = "Part of it may not work: "
)

const (
	widgetSmaller = "Write a much smaller widget this time: under 150 lines, only what was asked for, no comments, and anything that repeats built in a loop."
	// changeSmaller is for a change, whose answer is the whole widget again and cannot be asked to be small.
	changeSmaller = "Write the widget once, no longer than it is now plus the change."
)

// widgetFormat is a widget's.
func widgetFormat(b *build) format {
	f := format{
		trace: "widget build reply", parse: scriptsource.ParseMarkupReply, maxCode: widgetsource.MaxCodeBytes,
		noCode:  "Your last reply held no widget.",
		form:    "Reply with the whole widget in one fenced code block marked html. Start with the block and write nothing after it.",
		smaller: widgetSmaller,
	}
	if b.previous != "" {
		f.smaller = changeSmaller
	}
	return f
}

// composeWidget writes a widget: the builder call, a static check, and one repair told what the check found. Nothing is run here: the owner's own browser
// runs it, in the widget frame, when they look at the card.
func (s *Service) composeWidget(ctx context.Context, b *build) (View, Failure) {
	ask := widgetsource.Ask{Request: b.view.Request, Previous: b.previous, Readings: b.readings}
	system, user := ask.Prompt()
	f := widgetFormat(b)
	// kept is a first widget that only the check doubted: it is the build if the repair fails.
	var kept *View
	for try := 1; ; try++ {
		q := question{system: system, user: user, answerBytes: len(ask.Previous), try: try, asks: maxAsks}
		if try > 1 {
			q.asks = 1
		}
		parsed, view, failure := s.ask(ctx, b, f, q)
		if failure != "" {
			return s.orKept(ctx, b, kept, view, failure)
		}
		if parsed.Kind == scriptsource.ReplyCannot {
			return s.orKept(ctx, b, kept, View{Reason: cleanReason(parsed.Reason)}, FailureCannot)
		}
		problem := widgetProblem(ask, parsed.Code)
		if problem.Words == "" {
			return View{Code: parsed.Code}, ""
		}
		s.trace("widget build check", "try", strconv.Itoa(try), "problem", problem.Words)
		if problem.Words != widgetTooLarge {
			kept = &View{Code: parsed.Code, Detail: widgetMayFail + problem.Words + "."}
		}
		if try == maxTries || ctx.Err() != nil {
			return s.orKept(ctx, b, kept, View{}, FailureNoScript)
		}
		s.setTry(b, try+1)
		system, user = ask.Repair(parsed.Code, problem.Quoted)
	}
}

// widgetProblem is what the static check has against a widget; empty for none.
func widgetProblem(ask widgetsource.Ask, code string) widgetsource.Doubt {
	if len(code) > widgetsource.MaxCodeBytes {
		return widgetsource.Doubt{Words: widgetTooLarge, Quoted: widgetTooLarge}
	}
	return ask.Check(code)
}
