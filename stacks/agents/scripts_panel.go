package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// RouteScriptsPanel runs a saved script once and answers a panel drafted over what it printed (the id in the body). A script draws nothing itself
// (ADR-0152): a panel reads it by its tool, so this is the step from "added" to something on the dashboard. The draft is only offered; the owner
// previews and adds it, and that save stays a step-up write.
const RouteScriptsPanel = "/admin/api/scripts/panel"

// maxPieceLabel bounds a column heading or a piece title drawn from a key.
const maxPieceLabel = 40

// Why a script's answer cannot be drawn, in the core's own fixed words: kinds only, never a key or a value of the owner's data.
const (
	whyNotJSON      = "the script's answer is not JSON"
	whyNull         = "the script printed null: it found nothing in your data"
	whyEmpty        = "the script's answer is empty: it found nothing in your data"
	whyAllEmpty     = "every entry of the script's answer is empty (null or nothing): the script found none of what it looks for in your data"
	whyNothingFound = "the script's answer has nothing a panel can draw: a list of records or of plain values, a number, a text, a true/false, or a record of plain values (or of records of plain values)"
)

// ScriptAnswerProblem says why a script's answer cannot be drawn by a panel, or "" when it can. It is the one test the build and the panel step share, so
// a script that would fail at the panel step is told to the builder while it can still be rewritten. The words are fixed ones: no key or value of the
// owner's data is in them, so they may go to the builder model as they are.
func ScriptAnswerProblem(output json.RawMessage) string {
	_, why := scriptPanel(savedScript{ID: "check", Title: "check"}, output)
	return why
}

// scriptPanel drafts the panel that shows what a script printed, from the shape of that one answer alone (no model, no guess): a list of records is a
// table with a column per plain key, a list of plain values a list, a number a number, a text or a true/false a text, and a record one piece per plain
// key (a record under a key gives one piece per plain key of its own, read at "key.sub"). It answers the reason when the answer has nothing a piece can
// draw. The answer is the script's own words about the owner's data: only its keys and kinds are read here, and the keys go into paths and headings as text.
func scriptPanel(sc savedScript, output json.RawMessage) (panels.Panel, string) {
	var got any
	if err := json.Unmarshal(output, &got); err != nil {
		return panels.Panel{}, whyNotJSON
	}
	piece := func(kind panels.Kind, title, path string) panels.Piece {
		return panels.Piece{Kind: kind, Title: cutRunes(title, maxPieceLabel), Tool: sc.toolName(), Path: path}
	}
	var pieces []panels.Piece
	switch v := got.(type) {
	case float64:
		pieces = []panels.Piece{piece(panels.KindNumber, sc.Title, "")}
	case string, bool:
		pieces = []panels.Piece{piece(panels.KindText, sc.Title, "")}
	case []any:
		if pieces = separateRecordPieces(output, v, piece); pieces == nil {
			pieces = listPieces(sc.Title, v, output, piece)
		}
	case map[string]any:
		pieces = recordPieces(output, v, piece)
	}
	if len(pieces) == 0 {
		return panels.Panel{}, undrawableWhy(got)
	}
	offered := panelChoices(sc.Choices)
	for i := range pieces {
		pieces[i].Args = firstOptions(offered)
	}
	return panels.Panel{Title: cutRunes(sc.Title, maxPieceLabel+20), Pieces: pieces, Choices: offered}, ""
}

// undrawableWhy words why an answer gave no piece, by what the answer is: nothing at all is a different thing to fix from the wrong shape.
func undrawableWhy(got any) string {
	switch {
	case got == nil:
		return whyNull
	case emptyAnswer(got):
		if isRecord(got) {
			return whyAllEmpty
		}
		return whyEmpty
	}
	return whyNothingFound
}

func isRecord(v any) bool { _, ok := v.(map[string]any); return ok }

// emptyAnswer is an answer that holds nothing: null, an empty text, list or record, or a record whose every value is itself empty.
func emptyAnswer(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		for _, e := range x {
			if !emptyAnswer(e) {
				return false
			}
		}
		return true
	}
	return false
}

func listPieces(title string, list []any, raw json.RawMessage, piece func(panels.Kind, string, string) panels.Piece) []panels.Piece {
	if len(list) == 0 {
		return nil
	}
	switch first := list[0].(type) {
	case map[string]any:
		keys := tableKeys(raw, list, first)
		if len(keys) == 0 {
			return nil
		}
		pc := piece(panels.KindTable, title, "")
		for _, k := range keys {
			pc.Columns = append(pc.Columns, panels.Column{Label: heading(k), Path: k, Unit: keyUnit(k)})
		}
		return []panels.Piece{pc}
	case string, float64, bool:
		return []panels.Piece{piece(panels.KindList, title, "")}
	}
	return nil
}

func recordPieces(raw json.RawMessage, record map[string]any, piece func(panels.Kind, string, string) panels.Piece) []panels.Piece {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	var pieces []panels.Piece
	for _, k := range orderedKeys(raw) {
		if len(pieces) >= panels.MaxPieces {
			break
		}
		if !pathKey(k) || slices.ContainsFunc(pieces, func(p panels.Piece) bool { return p.Path == k }) {
			continue
		}
		switch v := record[k].(type) {
		case string, float64, bool:
			pieces = append(pieces, plainPiece(piece, heading(k), k, v))
		case []any:
			// A list under a key is drawn as the list or table it is, read at that key: a script that wraps its rows in a record still gets its table.
			for _, pc := range listPieces(heading(k), v, fields[k], piece) {
				pc.Path = k
				pieces = append(pieces, pc)
			}
		case map[string]any:
			// A record under a key (one answer per thing asked for) gives a piece for each plain key of its own, read at "key.sub".
			pieces = append(pieces, nestedPieces(k, fields[k], v, piece)...)
		}
	}
	return pieces[:min(len(pieces), panels.MaxPieces)]
}

// pathKey says a key can be named by a path: not empty, not long, and none of the characters a path gives a meaning to.
func pathKey(k string) bool { return k != "" && len(k) <= 100 && !strings.ContainsAny(k, ".[]") }

// plainPiece is the piece for one text, number or true/false read at path.
func plainPiece(piece func(panels.Kind, string, string) panels.Piece, title, path string, v any) panels.Piece {
	if _, isNumber := v.(float64); isNumber {
		pc := piece(panels.KindNumber, title, path)
		pc.Unit = keyUnit(path[strings.LastIndex(path, ".")+1:])
		return pc
	}
	return piece(panels.KindText, title, path)
}

// nestedPieces are the pieces of one record held under a key of the answer: its plain keys, in the order the script wrote them, headed "Key · sub".
func nestedPieces(key string, raw json.RawMessage, record map[string]any, piece func(panels.Kind, string, string) panels.Piece) []panels.Piece {
	var pieces []panels.Piece
	for _, sub := range plainKeys(raw, record) {
		pieces = append(pieces, plainPiece(piece, heading(key)+" · "+heading(sub), key+"."+sub, record[sub]))
	}
	return pieces
}

// keyUnit is the unit a script's number is in, from the key it was printed under: the builder is told to print a size in bytes under a key ending
// _bytes and a duration in seconds under one ending _seconds, so the panel draws it with the shared formatter (units.Format) and not as the script wrote it.
func keyUnit(key string) string {
	k := strings.ToLower(key)
	switch {
	case k == "bytes" || strings.HasSuffix(k, "_bytes"):
		return "bytes"
	case k == "seconds" || strings.HasSuffix(k, "_seconds"):
		return "seconds"
	}
	return ""
}

// plainKeys are the keys of a record that hold a text, number or true/false and that a path can name, in the order the script wrote them (a decoded
// map has none), at most a table's columns.
func plainKeys(raw json.RawMessage, record map[string]any) []string {
	var keys []string
	for _, k := range orderedKeys(raw) {
		if len(keys) == panels.MaxPieces {
			break
		}
		if k == "" || len(k) > 100 || strings.ContainsAny(k, ".[]") || slices.Contains(keys, k) {
			continue
		}
		switch record[k].(type) {
		case string, float64, bool:
			keys = append(keys, k)
		}
	}
	return keys
}

// separateRecordPieces draws a list of two or more records that share no key as one record of header and value pairs: a script that printed one record per
// thing asked for (a sensor, a temperature, an alert) answered one thing, not rows of one kind, and a table of them is a diagonal of dashes. Each plain key
// of each record is a piece read at its record's position ("[1].temperature"), in the order written, up to the piece limit. Nil when the list is not that
// (records that share a key stay a table, see tableKeys).
func separateRecordPieces(raw json.RawMessage, list []any, piece func(panels.Kind, string, string) panels.Piece) []panels.Piece {
	var items []json.RawMessage
	if len(list) < 2 || json.Unmarshal(raw, &items) != nil || len(items) != len(list) {
		return nil
	}
	var pieces []panels.Piece
	seen := map[string]bool{}
	for i, item := range list {
		rec, ok := item.(map[string]any)
		if !ok {
			return nil
		}
		keys := plainKeys(items[i], rec)
		if len(keys) == 0 {
			return nil
		}
		for _, k := range keys {
			if seen[k] {
				return nil
			}
			seen[k] = true
			if len(pieces) < panels.MaxPieces {
				pieces = append(pieces, plainPiece(piece, heading(k), "["+strconv.Itoa(i)+"]."+k, rec[k]))
			}
		}
	}
	return pieces
}

// tableKeys are the columns of a list of records: the plain keys of the first record, then those only a later record carries, in the order first written, up
// to the piece limit. A script that prints one record per thing asked for (each with its own keys) would otherwise lose every key the first record lacks.
func tableKeys(raw json.RawMessage, list []any, first map[string]any) []string {
	keys := plainKeys(firstRecordRaw(raw), first)
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || len(items) != len(list) {
		return keys
	}
	for i := 1; i < len(items) && len(keys) < panels.MaxPieces; i++ {
		rec, ok := list[i].(map[string]any)
		if !ok {
			continue
		}
		for _, k := range plainKeys(items[i], rec) {
			if len(keys) < panels.MaxPieces && !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// firstRecordRaw is the text of the first item of a list of records, so its keys can be read in order.
func firstRecordRaw(raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('[') {
		return nil
	}
	var first json.RawMessage
	if err := dec.Decode(&first); err != nil {
		return nil
	}
	return first
}

// orderedKeys are the top-level keys of a JSON record in the order they were written; nothing when it is not one.
func orderedKeys(raw json.RawMessage) []string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	var keys []string
	for dec.More() {
		t, err := dec.Token()
		key, isKey := t.(string)
		if err != nil || !isKey {
			return keys
		}
		keys = append(keys, key)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return keys
		}
	}
	return keys
}

// heading is a key as a person reads it: "play_count" is "Play count".
func heading(key string) string {
	// The unit is drawn with the value (keyUnit), so "size_bytes" is headed "Size".
	for _, unit := range []string{"_bytes", "_seconds"} {
		if t := strings.TrimSuffix(key, unit); t != "" && t != key {
			key = t
		}
	}
	words := strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(key))
	r, size := utf8.DecodeRuneInString(words)
	if size == 0 {
		return key
	}
	return cutRunes(string(unicode.ToUpper(r))+words[size:], maxPieceLabel)
}

// danglingWords are the small words a shortened title may not end with.
var danglingWords = map[string]bool{"a": true, "an": true, "and": true, "as": true, "at": true, "by": true, "for": true, "from": true, "in": true, "of": true, "on": true, "or": true, "the": true, "to": true, "with": true}

// cutRunes shortens a text to at most n characters in whole words, without the opened bracket, punctuation or small word the cut would leave at its
// end. A text whose first word alone is longer is cut in the word.
func cutRunes(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	if short := wholeWords(r, n); short != "" {
		return short
	}
	return string(r[:n]) // nothing but symbols: cut as it is, since a title may not be empty
}

// wholeWords is cutRunes for a text longer than n; empty when no word is left.
func wholeWords(r []rune, n int) string {
	short := string(r[:n])
	if at := strings.LastIndexByte(short, ' '); r[n] != ' ' && at > 0 {
		short = short[:at]
	}
	if at := strings.LastIndexByte(short, '('); at > 0 && !strings.Contains(short[at:], ")") {
		short = short[:at]
	}
	for {
		short = strings.TrimRightFunc(short, func(c rune) bool { return c != ')' && !unicode.IsLetter(c) && !unicode.IsDigit(c) })
		at := strings.LastIndexByte(short, ' ')
		if at < 0 || !danglingWords[strings.ToLower(short[at+1:])] {
			return short
		}
		short = short[:at]
	}
}

// scriptsPanel runs a saved script once on its source's current answer and drafts a panel over what it printed. A busy host is a retry; a script
// that fails (its source's read included, which callScript words) or prints nothing drawable is the owner's to see, in the core's own fixed sentence.
// The draft passes the checks a save runs (panelProblem, Validate included), so a bad one fails here and not at Add.
func (s *Stack) scriptsPanel(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var b struct {
		ID string `json:"id"`
	}
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.ID == "" {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the id of the script")
	}
	set := s.w.settings(ctx)
	i := slices.IndexFunc(set.Scripts, func(sc savedScript) bool { return sc.ID == b.ID })
	if i < 0 {
		return failure(http.StatusNotFound, "no saved script has that id")
	}
	sc := set.Scripts[i]
	res, in, err := s.runScript(ctx, t, set, sc)
	var transient panels.TransientError
	switch {
	case errors.As(err, &transient):
		return failure(http.StatusServiceUnavailable, "the script could not run just now: try again in a moment")
	case err != nil:
		return failure(http.StatusServiceUnavailable, scriptsOff)
	case res.IsError:
		return failure(http.StatusUnprocessableEntity, res.Text)
	}
	panel, why := scriptPanel(sc, json.RawMessage(res.Text))
	if why != "" {
		return failure(http.StatusUnprocessableEntity, why)
	}
	panel = withDeclaredUnits(panel, json.RawMessage(res.Text), declaredBy(set, sc, in))
	d := panelDraft{draftPanel: draftPanel{Panel: panel.Normalize()}}
	if msg := placeDraft(&d, set.Panels); msg != "" {
		return failure(http.StatusInternalServerError, msg)
	}
	if msg := panelProblem(d.Panel, panelData(t, set), set.MCPServers); msg != "" {
		return failure(http.StatusUnprocessableEntity, msg)
	}
	return ok(d)
}
