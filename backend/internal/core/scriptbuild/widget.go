package scriptbuild

import (
	"context"
	"errors"
	"strconv"

	"llm-proxy/internal/core/scriptsource"
	"llm-proxy/internal/core/widgetsource"
)

const (
	reaskWidgetForm = "Your last reply held no widget. Reply with the whole widget in one fenced code block marked html, and nothing after it."
	widgetTooLarge  = "it is too long: write a smaller one"
	// widgetMayFail opens the detail of a widget that still has a problem after its second try. It is kept, because the frame it runs in is what makes it
	// safe, and the owner sees it run before adding it.
	widgetMayFail = "Part of it may not work: "
)

// composeWidget writes a widget: the builder call, a static check, and one more try told what the check found or that the reply held no widget. Nothing is
// run here: the owner's own browser runs it, in the widget frame, when they look at the card.
func (s *Service) composeWidget(ctx context.Context, b *build) (View, Failure) {
	ask := widgetsource.Ask{Request: b.view.Request, Previous: b.previous, Readings: b.readings}
	system, user := ask.Prompt()
	ctx = withAnswerBytes(ctx, len(ask.Previous))
	var kept View
	for try := 1; ; try++ {
		text, err := s.cfg.Ask(ctx, system, user)
		if err != nil {
			return keptWidget(ctx, kept, View{}, askFailure(err))
		}
		parsed := scriptsource.ParseMarkupReply(text)
		problem := widgetProblem(ask, parsed)
		s.trace("widget build reply", "try", strconv.Itoa(try), "kind", string(parsed.Kind), "reply_bytes", strconv.Itoa(len(text)), "problem", problem.Words, "head", head(text, traceHead))
		switch {
		case parsed.Kind == scriptsource.ReplyCannot:
			return keptWidget(ctx, kept, View{Reason: cleanReason(parsed.Reason)}, FailureCannot)
		case parsed.Kind == scriptsource.ReplyCode && problem.Words == "":
			return View{Code: parsed.Code}, ""
		case parsed.Kind == scriptsource.ReplyCode && problem.Words != widgetTooLarge:
			kept = View{Code: parsed.Code, Detail: widgetMayFail + problem.Words + "."}
		}
		if try == maxTries || ctx.Err() != nil {
			return keptWidget(ctx, kept, View{}, FailureNoScript)
		}
		s.setTry(b, try+1)
		if parsed.Kind == scriptsource.ReplyCode {
			system, user = ask.Repair(parsed.Code, problem.Quoted)
		} else {
			user += "\n\n" + reaskWidgetForm
		}
	}
}

// widgetProblem is what the static check has against a reply's widget; empty for none, and for a reply that holds no widget.
func widgetProblem(ask widgetsource.Ask, parsed scriptsource.Parsed) widgetsource.Doubt {
	switch {
	case parsed.Kind != scriptsource.ReplyCode:
		return widgetsource.Doubt{}
	case len(parsed.Code) > widgetsource.MaxCodeBytes:
		return widgetsource.Doubt{Words: widgetTooLarge, Quoted: widgetTooLarge}
	}
	return ask.Check(parsed.Code)
}

func askFailure(err error) Failure {
	switch {
	case errors.Is(err, ErrNoModel):
		return FailureNoModel
	case errors.Is(err, ErrTooLong):
		return FailureTooLong
	}
	return FailureModel // work turns it into the right stop reason when the context ended
}

// keptWidget is a failed try's outcome, unless an earlier try wrote a widget that only the check doubted and nothing stopped the build.
func keptWidget(ctx context.Context, kept, view View, failure Failure) (View, Failure) {
	if kept.Code != "" && ctx.Err() == nil {
		return kept, ""
	}
	return view, failure
}
