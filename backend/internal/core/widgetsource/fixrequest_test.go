package widgetsource

import (
	"strings"
	"testing"
)

// A repair once hid the page's inputs behind a check of whether they exist, under another name, and the frame then left them out (2026-12-27).
func TestFixRequest_KeepsWhatThePageIsGiven(t *testing.T) {
	request, ok := FixRequest("<script>\ninputs.slider('a')\n</script>", "ReferenceError", 2)
	for _, said := range []string{"ReferenceError", "inputs.slider('a')", "by its own name", "do not rename, guard or remove"} {
		if !ok || !strings.Contains(request, said) {
			t.Errorf("want %q in %q", said, request)
		}
	}
	if unplaced, _ := FixRequest("", "TypeError", 0); !strings.Contains(unplaced, "do not rename, guard or remove") {
		t.Errorf("without a line: %q", unplaced)
	}
}
