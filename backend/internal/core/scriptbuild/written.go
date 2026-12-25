package scriptbuild

import "unicode/utf8"

// Written is what the model has written of a running experiment, from a place in it on: the reply itself, never its thinking. Only an experiment has it: it is
// written from the owner's request alone, while a script's model has seen the shape of their data (ADR-0152 allows counts only there). Show it as text only.
type Written struct {
	// Reply counts the replies of the build: another number means another text, from its start.
	Reply int `json:"reply"`
	// From is where Text starts, and Next where the following piece will, in bytes.
	From int    `json:"from"`
	Next int    `json:"next"`
	Text string `json:"text"`
}

// Written answers with the text after `from` of the reply the reader holds, or with all of the reply there is when that is another one.
func (s *Service) Written(id string, reply, from int) Written {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.builds[id]
	if !ok {
		return Written{}
	}
	if reply != b.reply || from < 0 || from > len(b.written) || (from < len(b.written) && !utf8.RuneStart(b.written[from])) {
		from = 0
	}
	return Written{Reply: b.reply, From: from, Next: len(b.written), Text: b.written[from:]}
}

// keepWritten holds the text of reply n as it grows. The one before it stays until the new one has some.
func (s *Service) keepWritten(b *build, n int, text string) {
	if b.view.Kind != KindExperiment || text == "" {
		return
	}
	s.mu.Lock()
	b.reply, b.written = n, text
	s.mu.Unlock()
}
