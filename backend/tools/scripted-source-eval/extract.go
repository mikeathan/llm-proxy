package main

import "llm-proxy/internal/core/scriptsource"

// The reply parser is the product's own (core/scriptsource), so the eval reads a reply exactly as a product would.
type (
	ReplyKind = scriptsource.ReplyKind
	Parsed    = scriptsource.Parsed
)

const (
	ReplyCode      = scriptsource.ReplyCode
	ReplyCannot    = scriptsource.ReplyCannot
	ReplyMalformed = scriptsource.ReplyMalformed
	cannotPrefix   = scriptsource.CannotPrefix
)

// ParseReply reads a model's reply: a fenced script, or a line saying it cannot.
func ParseReply(text string) Parsed { return scriptsource.ParseReply(text) }
