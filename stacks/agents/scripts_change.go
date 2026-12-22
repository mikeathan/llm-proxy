package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"llm-proxy-stacks/sdk"
)

const (
	// RouteScriptsChange starts a build that changes a saved script (POST, the id and the change in the owner's words). It is an ordinary signed-in write,
	// as drafting a panel over a script is: it makes only the calls the script already makes, saves nothing, and takes no code. The script is replaced when
	// the owner presses that on the card, which asks for the passphrase if it has calls.
	RouteScriptsChange = "/admin/api/scripts/change"
	// maxScriptChange is the longest change, in characters. It leaves room for what the script was first asked, which is saved with it.
	maxScriptChange = 400
	changeWords     = " Change: "
)

// scriptsChange builds a saved script again from its own code, over a fresh answer of the source it reads, so nobody has to say again what it reads and the
// builder keeps what was right.
func (s *Stack) scriptsChange(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var b struct {
		ID     string `json:"id"`
		Change string `json:"change"`
	}
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.ID == "" {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the script's id and what to change")
	}
	change := strings.TrimSpace(stacksdk.CleanText(b.Change, stacksdk.MaxScriptRequestRunes))
	switch {
	case change == "":
		return failure(http.StatusBadRequest, "say what to change")
	case utf8.RuneCountInString(change) > maxScriptChange:
		return failure(http.StatusBadRequest, fmt.Sprintf("say it in at most %d characters", maxScriptChange))
	}
	set := s.w.settings(ctx)
	at := slices.IndexFunc(set.Scripts, func(sc savedScript) bool { return sc.ID == b.ID })
	if at < 0 {
		return failure(http.StatusNotFound, "no script with that id")
	}
	sc := set.Scripts[at]
	if !scriptSourceOn(set, sc) {
		return failure(http.StatusConflict, "what this script reads is gone or switched off, so it cannot be tried: switch it on first")
	}
	in, why := s.savedScriptInput(ctx, t, set, sc)
	if why != "" {
		return failure(http.StatusConflict, "the script's data could not be read: "+stacksdk.CleanText(why, 200))
	}
	request := changedRequest(sc.Request, change)
	build := stacksdk.ScriptBuildRequest{Request: request, Previous: sc.Code, Input: in}
	held := describeInput(set, sc, in, &build)
	id, err := t.host.Script.StartBuild(ctx, build)
	if err != nil {
		return buildRefused(err)
	}
	t.held.put(id, held)
	return ok(scriptCard{Build: id, Title: sc.Title, Request: request, Source: sc.Source, SourceKind: sc.SourceKind, Read: sc.Read, Calls: sc.Calls, Choices: sc.Choices, Replaces: sc.ID})
}

// changedRequest is what the changed script is asked and saved with: what it was asked before, cut to leave room, and the change.
func changedRequest(was, change string) string {
	room := stacksdk.MaxScriptRequestRunes - utf8.RuneCountInString(changeWords+change) - 1
	was = strings.TrimRight(cutRunes(strings.TrimSpace(was), room), " .")
	return was + "." + changeWords + change
}

// describeInput tells the builder where the values of the input are, as the proposal of this script did, and returns what its save needs held.
func describeInput(set settings, sc savedScript, in json.RawMessage, build *stacksdk.ScriptBuildRequest) heldBuild {
	if sc.fromCalls() {
		build.Hint, build.Fields = callsHint(sc.Calls, sc.Choices), callsFields(sc.Calls, in)
		return heldBuild{calls: sc.Calls, choices: sc.Choices, declared: declaredInCalls(sc.Calls, in)}
	}
	reads := mcpScriptReads(set, sc.Source)
	if !sc.fromMCP() {
		src, _ := sourceNamed(set, sc.Source)
		reads = src.Reads
	}
	rd, _ := readOf(reads, sc.Read) // scriptSourceOn has seen it, or the reading above would have failed
	build.Hint = readHint(rd)
	return heldBuild{declared: declaredInRead(rd, in)}
}
