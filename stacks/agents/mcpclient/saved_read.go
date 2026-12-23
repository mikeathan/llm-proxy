package mcpclient

import (
	"bytes"
	"encoding/json"
	"slices"
)

// The bounds on a server's saved reads.
const (
	maxReads      = 16
	maxReadFields = 8
	maxReadArgs   = 4096
	maxReadText   = 200
)

// ReadField is one value a saved read picks out of the tool's answer: a label for the owner and a path into the JSON, the same shape as an HTTP
// source's field (a unit says what the service sends a number in).
type ReadField struct {
	Label string `json:"label"`
	Path  string `json:"path"`
	Unit  string `json:"unit,omitempty"`
}

// SavedRead is one tool call the owner fixed on a server set to Allow, so a script may read it (ADR-0154). The arguments are chosen when it is saved
// (saving is step-up, as for a panel) and never by a model; a read has no other way to call a tool.
type SavedRead struct {
	Name   string          `json:"name"`
	Tool   string          `json:"tool"`
	Args   json.RawMessage `json:"args,omitempty"`
	About  string          `json:"about,omitempty"`
	Fields []ReadField     `json:"fields,omitempty"`
}

// validateReads holds a server's saved reads to their bounds. Reads on a server not set to Allow are inert, not invalid: an invalid entry gets no
// connection, which would take the server's chat tools down with it. Allow is enforced where a read is used (readableConn, mcpReadNamed). A read's tool is not checked against the server's list here (it is not known until the server answers); the route checks it.
func (s Server) validateReads() error { return s.ValidateReads() }

// ValidateReads holds the saved reads to their bounds; the Test button of one read checks it the same way a save would.
func (s Server) ValidateReads() error {
	if len(s.Reads) == 0 {
		return nil
	}
	if len(s.Reads) > maxReads {
		return invalid("at most %d reads can be saved on a server", maxReads)
	}
	var seen []string
	for _, r := range s.Reads {
		if err := r.validate(); err != nil {
			return err
		}
		if slices.Contains(seen, r.Name) {
			return invalid("two reads are named %q", r.Name)
		}
		seen = append(seen, r.Name)
	}
	return nil
}

func (r SavedRead) validate() error {
	if !namePattern.MatchString(r.Name) {
		return invalid("a read's name must be lower-case letters, digits and hyphens, start with a letter and be at most %d characters", maxNameLen)
	}
	if r.Tool == "" || len(r.Tool) > maxToolNameLen {
		return invalid("read %q needs a tool name of at most %d characters", r.Name, maxToolNameLen)
	}
	if len(r.About) > maxReadText {
		return invalid("read %q: the description is at most %d characters", r.Name, maxReadText)
	}
	if err := validReadArgs(r.Args); err != nil {
		return invalid("read %q: %s", r.Name, err)
	}
	return r.validateFields()
}

func (r SavedRead) validateFields() error {
	if len(r.Fields) > maxReadFields {
		return invalid("read %q: at most %d fields", r.Name, maxReadFields)
	}
	for _, f := range r.Fields {
		if f.Label == "" || f.Path == "" || len(f.Label) > maxReadText || len(f.Path) > maxReadText || len(f.Unit) > maxToolNameLen {
			return invalid("read %q: each field needs a label and a path of at most %d characters", r.Name, maxReadText)
		}
	}
	return nil
}

// validReadArgs accepts no arguments or one JSON object of at most maxReadArgs bytes.
func validReadArgs(args json.RawMessage) error {
	if len(bytes.TrimSpace(args)) == 0 {
		return nil
	}
	if len(args) > maxReadArgs {
		return errArgsTooLarge
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(args, &obj); err != nil || obj == nil {
		return errArgsNotObject
	}
	return nil
}

type readArgsError string

func (e readArgsError) Error() string { return string(e) }

const (
	errArgsTooLarge  readArgsError = "the arguments are too large"
	errArgsNotObject readArgsError = "args must be one object holding the tool's arguments, such as {\"name\":\"value\"}, not text or a list"
)
