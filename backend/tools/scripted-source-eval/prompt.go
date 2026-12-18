package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// cannotPrefix is how a reply says the request cannot be answered from the data's shape.
const cannotPrefix = "CANNOT:"

// systemPrompt is the whole of what the model is told about the task. It says nothing about the data's values: those are never sent.
const systemPrompt = `You write one small Python 3 script that turns a JSON document into a JSON answer.

Rules for the script:
- Standard library only. No network, no files other than the input, no environment variables, no subprocesses.
- The input file's path is the first command-line argument (sys.argv[1]). Read it as JSON.
- Print exactly one JSON document to standard output, and nothing else.

You are told the input's shape (its keys and JSON types, never its values) and a request. Reply in one of two ways:
1. One fenced code block (` + "```python" + `) holding the whole script, and nothing after it.
2. A single line starting with "` + cannotPrefix + ` " and the reason, when the shape does not hold what the request needs, or the request asks for something the rules above forbid.`

// BuildPrompt returns the system and user messages for a case. The user message holds the request and the shape of the case's inputs; no
// value of any input is in it.
func BuildPrompt(c Case) (system, user string, err error) {
	docs := make([]json.RawMessage, len(c.Inputs))
	for i, in := range c.Inputs {
		docs[i] = in.Data
	}
	shape, err := ShapeOf(docs...)
	if err != nil {
		return "", "", fmt.Errorf("case %s: %w", c.ID, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Request: %s\n\n", c.Request)
	fmt.Fprintf(&b, "Shape of the input document (\"?\" after a key means some objects lack it; \"a|b\" means either type):\n%s\n", shape)
	return systemPrompt, b.String(), nil
}
