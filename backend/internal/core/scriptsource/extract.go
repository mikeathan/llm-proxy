package scriptsource

import (
	"regexp"
	"strings"
)

// ReplyKind is what a builder reply holds.
type ReplyKind string

const (
	// ReplyCode is a reply holding a script.
	ReplyCode ReplyKind = "code"
	// ReplyCannot is a reply saying the request cannot be answered.
	ReplyCannot ReplyKind = "cannot"
	// ReplyMalformed is a reply that is neither, so nothing can be run.
	ReplyMalformed ReplyKind = "malformed"
)

// Parsed is what a reply holds.
type Parsed struct {
	Kind   ReplyKind
	Code   string
	Reason string
}

var fencedBlock = regexp.MustCompile("(?s)```(?:python|py|python3)?[ \t]*\n(.*?)```")

// ParseReply reads a model's reply: a fenced script, or a line saying it cannot. A script wins when both are present, so a reply that
// explains itself before the code is still run; text with neither is malformed.
func ParseReply(text string) Parsed {
	if m := fencedBlock.FindStringSubmatch(text); m != nil {
		return Parsed{Kind: ReplyCode, Code: m[1]}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if reason, ok := strings.CutPrefix(line, CannotPrefix); ok {
			return Parsed{Kind: ReplyCannot, Reason: strings.TrimSpace(reason)}
		}
	}
	return Parsed{Kind: ReplyMalformed}
}
