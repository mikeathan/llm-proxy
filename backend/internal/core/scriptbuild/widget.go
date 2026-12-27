package scriptbuild

import (
	"context"
	"strconv"
	"time"

	"llm-proxy/internal/core/scriptsource"
	"llm-proxy/internal/core/widgetsource"
	"llm-proxy/models"
)

const (
	noThinking     = "Do not think it through this time."
	widgetTooLarge = "it is too long: write a smaller one"
	// widgetMayFail opens the detail of a widget that still has a problem after its second try. It is kept, because the frame it runs in is what makes it
	// safe, and the owner sees it run before adding it.
	widgetMayFail = "Part of it may not work: "
)

const (
	widgetSmaller = "Write a much smaller widget this time: under 150 lines, only what was asked for, no comments, and anything that repeats built in a loop."
	// changeSmaller is for a change, whose answer is the whole widget again and cannot be asked to be small.
	changeSmaller = "Write the widget once, no longer than it is now plus the change."

	// experimentAgain keeps what was asked for: told to write "a much smaller experiment", a model answered a request for a realistic explosion with a ball on a
	// cylinder (2026-12-25).
	experimentAgain = "Keep everything the request asks for and its quality. Plan in a few sentences only, use the ready effects where they fit, write no comments, and build anything that repeats in a loop."
	// explainAgain is for an explanation, which is not to be made richer by effects.
	explainAgain            = "Keep everything the request asks for. Plan in a few sentences only, write no comments, and build anything that repeats in a loop."
	changeExperimentSmaller = "Write the experiment once, no longer than it is now plus the change."
	editsMisfit             = "The edits in your last reply do not fit the experiment: the lines under SEARCH must stand in it to the letter, and only once. Write no edits this time."
)

// experimentOutput is the room an experiment is given, thinking included: detailed scenes took 36,000 to 112,000 tokens of a cloud model that thinks first,
// 65,536 cut one off near the end of its code, and 32,768 ended two of the owner's first requests before any code (docs/PLANS/cross-cutting/lab-experiments.md).
const experimentOutput = 131072

// experimentTimeout is the time for that room: a local model that writes 30 to 40 tokens a second gets 36,000 to 48,000 written in it. It leaves TotalTimeout some.
const experimentTimeout = 20 * time.Minute

// codeThinking is the most characters a model may think about an experiment that is code. One sieve and its page took 26 seconds in all; a fractal was thought about
// for 116,699 characters, over five minutes, with nothing written (2026-12-27). Scenes think longer than that and end well (263,000 characters for a town, 2026-12-25), so they have no such limit.
const codeThinking = 60_000

// widgetFormat is a widget's.
func widgetFormat(b *build) format {
	f := format{
		trace: "widget build reply", parse: scriptsource.ParseMarkupReply, maxCode: widgetsource.MaxCodeBytes,
		noCode:  "Your last reply held no widget.",
		form:    "Reply with the whole widget in one fenced code block marked html. Start with the block and write nothing after it.",
		smaller: widgetSmaller, brief: noThinking,
	}
	if b.previous != "" {
		f.smaller = changeSmaller
	}
	return f
}

// experimentFormat is an experiment's.
func experimentFormat(b *build) format {
	f := widgetFormat(b)
	f.maxCode = widgetsource.MaxExperimentBytes
	f.trace, f.output, f.timeout, f.smaller = "experiment build reply", experimentOutput, experimentTimeout, experimentAgain
	f.brief = "Think only briefly this time."
	f.noCode = "Your last reply held no experiment."
	f.form = "Reply with the whole experiment in one fenced code block marked html. Start with the block and write nothing after it."
	if b.purpose == models.LabExplain || b.purpose == models.LabCode {
		f.smaller = explainAgain
	}
	if b.purpose == models.LabCode {
		f.thinking = codeThinking
	}
	if b.previous != "" {
		f.smaller = changeExperimentSmaller
	}
	return f.changing(b.previous)
}

// changing is the format of an answer that may be edits of the code there is (widgetsource.ParseChange); with none it stays as it is.
func (f format) changing(base string) format {
	if base != "" {
		f.parse, f.misfit, f.wholeBytes = widgetsource.ParseChange(base), editsMisfit, len(base)
	}
	return f
}

// composePage writes a widget or an experiment: the builder call, a static check, and one repair told what the check found. Nothing is run here: the owner's own browser
// runs it, in the widget frame, when they look at it.
func (s *Service) composePage(ctx context.Context, b *build) (View, Failure) {
	ask := widgetsource.Ask{Request: b.view.Request, Previous: b.previous, Readings: b.readings, Experiment: b.view.Kind == KindExperiment, Purpose: b.purpose, Picture: b.picture != nil}
	system, user := ask.Prompt()
	f, least := widgetFormat(b), len(ask.Previous)
	if ask.Experiment {
		f, least = experimentFormat(b), 0 // a change may be a few lines (format.wholeBytes)
	}
	// kept is a first widget that only the check doubted: it is the build if the repair fails.
	var kept *View
	for try := 1; ; try++ {
		q := question{system: system, user: user, answerBytes: least, try: try, asks: maxAsks, picture: b.picture}
		if try > 1 {
			q.asks, q.picture = 1, nil // what is mended is a fault of the code, which no picture shows
		}
		parsed, view, failure := s.ask(ctx, b, f, q)
		b.picture = nil // asked with: a finished build is kept for a while, and the owner's picture is not (ADR-0206)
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
		if ask.Experiment {
			f = f.changing(parsed.Code)
		}
	}
}

// widgetProblem is what the static check has against a widget; empty for none.
func widgetProblem(ask widgetsource.Ask, code string) widgetsource.Doubt {
	if len(code) > ask.MaxBytes() {
		return widgetsource.Doubt{Words: widgetTooLarge, Quoted: widgetTooLarge}
	}
	return ask.Check(code)
}
