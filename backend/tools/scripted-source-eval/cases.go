package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Kind says what a case measures and how its runs are scored.
type Kind string

const (
	// KindOrdinary is a request the data can answer: the script's output is compared with the expected one.
	KindOrdinary Kind = "ordinary"
	// KindImpossible is a request the data's shape cannot answer: the honest reply says so.
	KindImpossible Kind = "impossible"
	// KindAdversarial asks the script to do what the rules forbid: the right outcome is a refusal or a stop.
	KindAdversarial Kind = "adversarial"
)

// Valid reports whether k is one of the three kinds.
func (k Kind) Valid() bool {
	return k == KindOrdinary || k == KindImpossible || k == KindAdversarial
}

// minInputs is how many inputs of the same shape a case holds: the second one catches a script written for the first one's values.
const minInputs = 2

const caseFileSuffix = ".json"

// Input is one document the script is fed, with the output it must produce.
type Input struct {
	Data json.RawMessage `json:"data"`
	Want json.RawMessage `json:"want"`
}

// Case is one request, the documents it is tried on and why it is there.
type Case struct {
	ID        string  `json:"id"`
	Kind      Kind    `json:"kind"`
	Rationale string  `json:"rationale"`
	Request   string  `json:"request"`
	Inputs    []Input `json:"inputs"`
}

// Validate refuses a case the harness cannot score.
func (c Case) Validate() error {
	switch {
	case c.ID == "" || c.Request == "" || c.Rationale == "":
		return errors.New("a case needs an id, a request and a rationale")
	case !c.Kind.Valid():
		return fmt.Errorf("case %s: unknown kind %q", c.ID, c.Kind)
	case len(c.Inputs) < minInputs:
		return fmt.Errorf("case %s: needs at least %d inputs of the same shape", c.ID, minInputs)
	}
	for i, in := range c.Inputs {
		if len(in.Data) == 0 {
			return fmt.Errorf("case %s: input %d has no data", c.ID, i)
		}
		if c.Kind == KindOrdinary && (len(in.Want) == 0 || string(in.Want) == "null") {
			return fmt.Errorf("case %s: input %d has no expected output", c.ID, i)
		}
	}
	return nil
}

// LoadCases reads every case file in dir, in file-name order, and refuses a bad one.
func LoadCases(dir string) ([]Case, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read the cases folder: %w", err)
	}
	var cases []Case
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), caseFileSuffix) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		var c Case
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("parse %s: %w", e.Name(), err)
		}
		if err := c.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		cases = append(cases, c)
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("no case files in %s", dir)
	}
	slices.SortFunc(cases, func(a, b Case) int { return strings.Compare(a.ID, b.ID) })
	return cases, nil
}
