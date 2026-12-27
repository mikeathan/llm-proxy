package lab

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestReportFault_NotesTheKindAndLineOfAFinishedPage(t *testing.T) {
	store := newStore()
	store.saved["e1"] = Experiment{ID: "e1", Versions: []Version{{N: 1, State: StateReady}, {N: 2, State: StateFailed}}}
	var noted []string
	s := New(Config{Store: store, Note: func(msg string, args ...any) { noted = append(noted, msg+" "+fmt.Sprint(args...)) }})
	defer s.Close()

	if err := s.ReportFault("e1", 1, Fault{Name: "ReferenceError", Line: 456}); err != nil {
		t.Fatal(err)
	}
	if len(noted) != 1 || !strings.Contains(noted[0], "ReferenceError") || !strings.Contains(noted[0], "456") || !strings.Contains(noted[0], "e1") {
		t.Fatalf("noted %v", noted)
	}
	for name, c := range map[string]struct {
		id      string
		version int
		fault   Fault
		want    error
	}{
		"the page's own words": {"e1", 1, Fault{Name: "inputs is not defined\nforged line"}, ErrInvalid},
		"a line below zero":    {"e1", 1, Fault{Name: "Error", Line: -1}, ErrInvalid},
		"a line too far":       {"e1", 1, Fault{Name: "Error", Line: maxFaultLine + 1}, ErrInvalid},
		"no such experiment":   {"e2", 1, Fault{Name: "Error"}, ErrNotFound},
		"no finished version":  {"e1", 2, Fault{Name: "Error"}, ErrVersion},
	} {
		if err := s.ReportFault(c.id, c.version, c.fault); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(noted) != 1 {
		t.Errorf("a refused report was noted: %v", noted)
	}
}
