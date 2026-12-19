package scriptsource

import (
	"fmt"
	"strings"
)

// CannotPrefix is how a reply says the request cannot be answered from the data's shape.
const CannotPrefix = "CANNOT:"

// SystemPrompt is the whole of what the builder is told about the task. It says nothing about the data's values: those are never sent. This is the
// prompt the D0 eval measured (tools/scripted-source-eval); changing it invalidates those results.
const SystemPrompt = `You write one small Python 3 script that turns a JSON document into a JSON answer.

Rules for the script:
- Standard library only. No network, no files other than the input, no environment variables, no subprocesses.
- The input file's path is the first command-line argument (sys.argv[1]). Read it as JSON.
- Print exactly one JSON document to standard output, and nothing else.

You are told the input's shape (its keys and JSON types, never its values) and a request. Reply in one of two ways:
1. One fenced code block (` + "```python" + `) holding the whole script, and nothing after it.
2. A single line starting with "` + CannotPrefix + ` " and the reason, when the shape does not hold what the request needs, or the request asks for something the rules above forbid.`

// BuildPrompt returns the system and user messages for a request over data of the given shape. No value of the data is in either.
func BuildPrompt(request, shape string) (system, user string) {
	var b strings.Builder
	fmt.Fprintf(&b, "Request: %s\n\n", request)
	fmt.Fprintf(&b, "Shape of the input document (\"?\" after a key means some objects lack it; \"a|b\" means either type):\n%s\n", shape)
	return SystemPrompt, b.String()
}
