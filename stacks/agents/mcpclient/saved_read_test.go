package mcpclient

import (
	"errors"
	"strings"
	"testing"
)

func allowServer() Server {
	s := goodServer()
	s.Trust = TrustAllow
	return s
}

func goodRead() SavedRead {
	return SavedRead{Name: "integrations", Tool: "list_integrations", Args: []byte(`{}`), About: "Every configured integration"}
}

func TestSavedRead_AnAllowServerAcceptsAGoodRead(t *testing.T) {
	s := allowServer()
	s.Reads = []SavedRead{goodRead(), {Name: "cpu", Tool: "query_device", Args: []byte(`{"metric":"cpu"}`), Fields: []ReadField{{Label: "CPU", Path: "data.cpu", Unit: "%"}}}}
	if err := s.Validate(); err != nil {
		t.Fatalf("a good read: %v", err)
	}
}

func TestSavedRead_ReadsOnAServerNotOnAllowAreInertNotInvalid(t *testing.T) {
	for _, trust := range []Trust{"", TrustAsk} {
		s := goodServer()
		s.Trust = trust
		s.Reads = []SavedRead{goodRead()}
		if err := s.Validate(); err != nil {
			t.Fatalf("trust %q: an invalid entry gets no connection, so its chat tools would go: %v", trust, err)
		}
	}
}

func TestSavedRead_RefusesWhatCannotRunUnattended(t *testing.T) {
	big := make([]byte, maxReadArgs+1)
	for i := range big {
		big[i] = 'a'
	}
	cases := map[string]func(*Server){
		"empty read name":      func(s *Server) { s.Reads[0].Name = "" },
		"upper-case read name": func(s *Server) { s.Reads[0].Name = "Integrations" },
		"duplicate read name":  func(s *Server) { s.Reads = append(s.Reads, s.Reads[0]) },
		"no tool":              func(s *Server) { s.Reads[0].Tool = "" },
		"tool name too long":   func(s *Server) { s.Reads[0].Tool = strings.Repeat("t", maxToolNameLen+1) },
		"arguments an array":   func(s *Server) { s.Reads[0].Args = []byte(`[1]`) },
		"arguments not JSON":   func(s *Server) { s.Reads[0].Args = []byte(`{`) },
		"arguments too large":  func(s *Server) { s.Reads[0].Args = []byte(`{"a":"` + string(big) + `"}`) },
		"too many reads": func(s *Server) {
			s.Reads = nil
			for i := 0; i <= maxReads; i++ {
				s.Reads = append(s.Reads, SavedRead{Name: "r" + string(rune('a'+i)), Tool: "t"})
			}
		},
		"too many fields": func(s *Server) {
			for i := 0; i <= maxReadFields; i++ {
				s.Reads[0].Fields = append(s.Reads[0].Fields, ReadField{Label: "f", Path: "a"})
			}
		},
		"field without a label": func(s *Server) { s.Reads[0].Fields = []ReadField{{Path: "a"}} },
		"field without a path":  func(s *Server) { s.Reads[0].Fields = []ReadField{{Label: "a"}} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s := allowServer()
			s.Reads = []SavedRead{goodRead()}
			mutate(&s)
			if err := s.Validate(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("want ErrInvalid, got %v", err)
			}
		})
	}
}

func TestSavedRead_ANilArgumentIsTheEmptyObject(t *testing.T) {
	s := allowServer()
	s.Reads = []SavedRead{{Name: "g", Tool: "guide"}}
	if err := s.Validate(); err != nil {
		t.Fatalf("a read with no arguments: %v", err)
	}
}
