package scriptbuild

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"llm-proxy/internal/core/scriptsource"
)

// How a build gets a usable reply out of a model it knows nothing about (ADR-0167). One policy for widgets, experiments and scripts: a reply that did not end is still read for
// code that is whole; one that holds none is asked for again in other words, told what was wrong with it; and what cannot be put right by asking again
// (a refused key, a limit, no room) ends the build at once with its own reason.

// Errors an Ask returns for a call that failed, beside ErrNoModel and ErrTooLong. Any other error is a model that could not answer.
var (
	// ErrSlow: the call ran out of its time.
	ErrSlow = errors.New("the model ran out of time")
	// ErrCutOff: the reply reached the most the model may write.
	ErrCutOff = errors.New("the reply reached the most the model may write")
	// ErrThought: the model spent all it may write on thinking.
	ErrThought = errors.New("the model spent the whole reply thinking")
	// ErrBroken: the connection closed before the model was done.
	ErrBroken = errors.New("the connection to the model closed")
	// ErrRefused: the provider refused the key or the model.
	ErrRefused = errors.New("the provider refused the request")
	// ErrRateLimited: the provider asks to wait.
	ErrRateLimited = errors.New("the provider limits requests")
	// ErrPicture: the model did not take the picture that came with the question.
	ErrPicture = errors.New("the model did not take the picture")
)

// Unfinished is what an Ask returns for a reply that did not end by itself: why, what had been written, and how many characters of thinking came with it.
type Unfinished struct {
	Why      error
	Answer   string
	Thinking int
}

func (e *Unfinished) Error() string { return e.Why.Error() }
func (e *Unfinished) Unwrap() error { return e.Why }

// Call is what one question asks of the model call beyond its texts.
type Call struct {
	// AnswerBytes is the least length of the answer, 0 when nothing is known. An Ask that sees the model's window has less room than that returns ErrTooLong
	// at once, instead of minutes of writing that is then cut off.
	AnswerBytes int
	// Output is the most tokens the kind of build may need, thinking included, 0 for the usual room; the model's window still bounds it.
	Output int
	// Timeout bounds the call where the usual time (BuildTimeout) is too short for that room, 0 for the usual time. Read it with Limit.
	Timeout time.Duration
	// Temperature is how freely the model may write. A question asked again is asked at a higher one: at the first, a model that looped loops again.
	Temperature float64
	// Thinking is the most characters the model may think before it answers, 0 for no limit of its own: past it the Ask returns ErrThought.
	Thinking int
	// Watch is shown the answer as it grows and ends the call with the error it returns.
	Watch func(answer string) error
	// Picture is shown to the model with the question: a JPEG, nil for none.
	Picture []byte
}

// Limit is how long the call may take.
func (c Call) Limit() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return BuildTimeout
}

const (
	firstTemperature = 0.2
	againTemperature = 0.6
	// maxAsks is how often one build asks for its code before it has any: the first question and one more.
	maxAsks = 2
)

type callKey struct{}

func withCall(ctx context.Context, c Call) context.Context {
	return context.WithValue(ctx, callKey{}, c)
}

// CallFrom is the Call a question's context carries.
func CallFrom(ctx context.Context) Call {
	c, ok := ctx.Value(callKey{}).(Call)
	if !ok {
		c.Temperature = firstTemperature
	}
	return c
}

// format is what a kind of build reads out of a reply, and the words that ask for it again.
type format struct {
	// output is the room to write (Call.Output), and timeout the time for it (Call.Timeout).
	output  int
	timeout time.Duration
	// thinking is the most it may think at the first question (Call.Thinking); one asked again has no such limit.
	thinking int
	// trace opens the reply's line in the log.
	trace   string
	parse   func(text string) scriptsource.Parsed
	maxCode int
	// noCode is told to a model whose finished reply held no code; form says how the reply must look; smaller asks for less than the reply that never ended.
	noCode, form, smaller string
	// brief asks a model that spent its whole reply thinking to think less.
	brief string
	// misfit is told to a model whose edits do not fit the code they are for; wholeBytes is the least length of the answer that is then asked for.
	misfit     string
	wholeBytes int
}

// question is one thing to ask for: the two texts, the least length of its answer, which try of the build it belongs to and how often it may be asked.
type question struct {
	system, user string
	answerBytes  int
	try, asks    int
	picture      []byte
}

// ask puts a question until its reply holds code or a "cannot", at most q.asks times. A failure is what stopped the last ask; its view carries the detail.
func (s *Service) ask(ctx context.Context, b *build, f format, q question) (scriptsource.Parsed, View, Failure) {
	call, told := Call{AnswerBytes: q.answerBytes, Output: f.output, Timeout: f.timeout, Thinking: f.thinking, Temperature: firstTemperature, Picture: q.picture}, ""
	for n := 1; ; n++ {
		b.asked++ // read and changed by the build's own goroutine only
		reply, watch := b.asked, watchFor(f)
		call.Watch = func(answer string) error {
			s.keepWritten(b, reply, answer)
			return watch(answer)
		}
		text, err := s.cfg.Ask(withCall(ctx, call), q.system, q.user+told)
		s.addUse(b, len(q.system)+len(q.user)+len(told), text, err)
		parsed, end := f.read(text, err)
		s.keepWritten(b, reply, end.text)
		s.traceReply(f, q.try, n > 1, parsed, end)
		if s.cancelled(ctx, b) {
			return scriptsource.Parsed{}, View{}, FailureCancelled
		}
		if end.failure == "" {
			return parsed, View{}, ""
		}
		// Edits that do not fit are no fault of the code: the whole of it is asked for once, also where nothing else is asked again.
		more := n < q.asks || (n == 1 && end.misfit)
		if !more || !end.again || ctx.Err() != nil {
			return scriptsource.Parsed{}, View{Detail: end.detail()}, end.failure
		}
		s.setStage(b, StageAgain)
		// Told to be brief, it may think as long as it needs: a second end by the same limit would leave nothing at all.
		told, call.Temperature, call.Thinking, call.AnswerBytes = "", againTemperature, 0, max(q.answerBytes, f.wholeBytes)
		if end.tell != "" {
			told = "\n\n" + end.tell
		}
	}
}

// ending is how a reply ended: the text there was, what stopped it (nil for a model that said it was done), and, when it holds nothing to use, the failure it
// is, whether asking again can help and what the model is then told.
type ending struct {
	text     string
	why      error
	thinking int
	failure  Failure
	again    bool
	tell     string
	// misfit says that it held edits that do not fit.
	misfit bool
}

// read is what a reply holds and how it ended. Code that is whole (scriptsource.EndsWhole) counts however the reply ended; a "cannot" only from a model that was done, and
// so do edits: nothing in one that was cut off says that more were to come.
func (f format) read(text string, err error) (scriptsource.Parsed, ending) {
	if err == nil {
		text = scriptsource.CloseLastBlock(text)
		parsed := f.parse(text)
		if parsed.Kind == scriptsource.ReplyMalformed && parsed.Edits {
			return parsed, ending{text: text, failure: FailureNoScript, again: true, misfit: true, tell: f.misfit + " " + f.form}
		}
		if parsed.Kind == scriptsource.ReplyMalformed {
			return parsed, ending{text: text, failure: FailureNoScript, again: true, tell: f.noCode + " " + f.form}
		}
		return parsed, ending{text: text}
	}
	end := ending{why: err}
	var unfinished *Unfinished
	if errors.As(err, &unfinished) {
		end.text, end.thinking = unfinished.Answer, unfinished.Thinking
		if parsed := f.parse(unfinished.Answer); parsed.Kind == scriptsource.ReplyCode && !parsed.Edits && scriptsource.EndsWhole(unfinished.Answer) {
			return parsed, end
		}
	}
	end.failure, end.again, end.tell = f.failed(err)
	return scriptsource.Parsed{Kind: scriptsource.ReplyMalformed}, end
}

// failed is what a call that gave no code means for the build.
func (f format) failed(err error) (failure Failure, again bool, tell string) {
	never := func(what string) string {
		return "Your last reply " + strings.TrimSuffix(what, ".") + ". " + f.smaller + " " + f.form
	}
	switch {
	case errors.Is(err, ErrNoModel):
		return FailureNoModel, false, ""
	case errors.Is(err, ErrTooLong):
		return FailureTooLong, false, ""
	case errors.Is(err, ErrRefused):
		return FailureRefused, false, ""
	case errors.Is(err, ErrRateLimited):
		return FailureRateLimited, false, ""
	case errors.Is(err, ErrPicture):
		return FailurePicture, false, ""
	case errors.Is(err, errRepeats):
		return FailureUnfinished, true, never("repeated the same text over and over and never finished")
	case errors.Is(err, errOversize), errors.Is(err, ErrCutOff):
		return FailureUnfinished, true, never("was far too long and never finished")
	case errors.Is(err, ErrThought):
		return FailureUnfinished, true, never("was all thinking and held no code. " + f.brief)
	case errors.Is(err, ErrSlow):
		return FailureTimeout, true, never("took too long to write and never finished")
	case errors.Is(err, ErrBroken):
		return FailureBroken, true, ""
	}
	return FailureModel, true, "" // work turns it into the right stop reason when the context ended
}

// detail says, for the owner, how far a reply that never ended had got: counts and fixed words, never the model's text.
func (e ending) detail() string {
	var got string
	switch {
	case e.why == nil:
		return ""
	case len(e.text) > 0:
		got = fmt.Sprintf("It had written about %d characters", len(e.text))
	case e.thinking > 0:
		got = fmt.Sprintf("It had written about %d characters of thinking and no code", e.thinking)
	default:
		return ""
	}
	if errors.Is(e.why, errRepeats) {
		got += " and was repeating itself"
	}
	return got + "."
}

const (
	// traceHead and traceTail are how much of a reply's start and end the trace keeps; the end shows a loop or where a reply was cut.
	traceHead = 300
	traceTail = 200
)

// traceReply logs what a reply came to, as fixed words, numbers and its first characters, and its last ones when it did not end by itself.
func (s *Service) traceReply(f format, try int, reasked bool, parsed scriptsource.Parsed, end ending) {
	fields := []string{"try", strconv.Itoa(try), "reasked", strconv.FormatBool(reasked), "kind", string(parsed.Kind),
		"blocks", scriptsource.FenceLanguages(end.text), "reply_bytes", strconv.Itoa(len(end.text)), "head", head(end.text, traceHead)}
	if end.why != nil {
		fields = append(fields, "ended", endedBy(end.why), "thinking_chars", strconv.Itoa(end.thinking), "open_block_bytes", strconv.Itoa(scriptsource.OpenBlockBytes(end.text)),
			"tail", head(end.text[max(0, len(end.text)-traceTail):], traceTail))
	}
	s.trace(f.trace, fields...)
}

// endedBy names what ended a reply, for the log. A cause outside the known ones is only called that: a provider's words may hold anything.
func endedBy(err error) string {
	for _, known := range []error{errRepeats, errOversize, ErrSlow, ErrCutOff, ErrThought, ErrBroken, ErrRefused, ErrRateLimited, ErrPicture, ErrNoModel, ErrTooLong,
		context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "the model could not answer"
}

// cancelled says the owner cancelled the build, or the service is closing: then nothing the model wrote is kept.
func (s *Service) cancelled(ctx context.Context, b *build) bool {
	return ctx.Err() != nil && s.stopFailure(ctx, b, ctx.Err()) == FailureCancelled
}
