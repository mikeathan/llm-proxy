package prompts

import (
	"strings"
	"testing"
)

// A follow-up run's reply is sent to the owner by the service; the run is told so, and does not message the owner itself.
func TestFollowUpTaskSaysTheReplyIsSentForIt(t *testing.T) {
	got := FollowUpTask("check the parcel")
	for _, want := range []string{"<note>\ncheck the parcel\n</note>", "your reply is sent to the owner for you", "do not try to message them yourself"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}
