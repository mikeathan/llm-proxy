package lab

import (
	"slices"

	"llm-proxy/internal/core/widgetsource"
)

// maxFaultLine is past the last line a page can have.
const maxFaultLine = 1_000_000

// ReportFault notes that a finished page stopped with an error in the owner's browser. The page is code a model wrote, so only the kind of the error and
// its line are taken, never its words (ADR-0160).
func (s *Service) ReportFault(id string, version int, fault Fault) error {
	if !widgetsource.IsErrorKind(fault.Name) || fault.Line < 0 || fault.Line > maxFaultLine {
		return ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return ErrNotFound
	}
	if !slices.ContainsFunc(e.Versions, func(v Version) bool { return v.N == version && v.State == StateReady }) {
		return ErrVersion
	}
	s.cfg.Note("lab page error", "experiment", e.ID, "version", version, "kind", fault.Name, "line", fault.Line)
	return nil
}
