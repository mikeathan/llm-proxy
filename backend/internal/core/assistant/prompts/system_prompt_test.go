package prompts

import (
	"strings"
	"testing"
	"time"
)

func TestBuildSystemMessage_NativeMode(t *testing.T) {
	system := BuildSystemMessage("test", true, "conv-1", "v1", "UTC")
	if strings.Contains(system, "clear natural language or Markdown answer") {
		t.Error("native mode should NOT contain 'clear natural language' instruction")
	}
	if !strings.Contains(system, "write your final answer as a regular assistant message") {
		t.Error("native mode should contain natural completion instruction")
	}
	if !strings.Contains(system, "stop calling tools") {
		t.Error("native mode should mention stopping tool calls")
	}
	if strings.Contains(system, "submit_final_answer") {
		t.Error("native mode should NOT reference the removed submit_final_answer tool")
	}
}

func TestBuildSystemMessage_NonNativeMode(t *testing.T) {
	system := BuildSystemMessage("test", false, "conv-1", "v1", "UTC")
	if !strings.Contains(system, "clear natural language or Markdown answer") {
		t.Error("non-native mode should contain 'clear natural language' instruction")
	}
}

// An assistant that has a tool's answer must not rebuild it through files or the shell (vertex, 2026-12-04: 99 movies retyped into a file, then an
// rm). How to behave is the profile's, not the code floor's (pitfall 55), so the rule is in the General profile.
func TestGeneralProfile_NeverReshapesAToolAnswerThroughFiles(t *testing.T) {
	b, err := BuiltinProfileFiles.ReadFile("profiles/general.md")
	if err != nil || !strings.Contains(string(b), "never copy it into a file, a script or the shell to reshape it") {
		t.Error("the General profile lacks the rule against reshaping a tool's answer")
	}
}

// A person who names a connector or service must get the capabilities tool first, not a web search or a fetch from an address service that
// answers for the wrong place (vertex, 2026-12-05: "use the connector to find the weather" got wttr.in's guess, Gravesend, not Sheffield).
func TestGeneralProfile_ChecksCapabilitiesBeforeSubstitutingForANamedConnector(t *testing.T) {
	b, err := BuiltinProfileFiles.ReadFile("profiles/general.md")
	if err != nil || !strings.Contains(string(b), "call capabilities first") || !strings.Contains(string(b), "never swap in a web search") {
		t.Error("the General profile lacks the rule to check capabilities when a connector is named")
	}
}

func TestLocalTimeBlock(t *testing.T) {
	// 19:29 UTC on Mon 12 Oct 2026 is 20:29 BST in London.
	now := time.Date(2026, 10, 12, 19, 29, 0, 0, time.UTC)
	block := LocalTimeBlock(now, "Europe/London")
	for _, want := range []string{"Mon 12 Oct 2026 20:29", "UTC+01:00", "Sun 18 Oct", "Mon 19 Oct", "Europe/London"} {
		if !strings.Contains(block, want) {
			t.Errorf("block missing %q:\n%s", want, block)
		}
	}
}

func TestLocalTimeBlock_UnknownZoneFallsBackToUTC(t *testing.T) {
	now := time.Date(2026, 10, 12, 19, 29, 0, 0, time.UTC)
	for _, zone := range []string{"", "Mars/Base"} {
		block := LocalTimeBlock(now, zone)
		if !strings.Contains(block, "Mon 12 Oct 2026 19:29") || !strings.Contains(block, "UTC+00:00") {
			t.Errorf("zone %q: want UTC local time, got:\n%s", zone, block)
		}
	}
}

// The system message is rebuilt every turn, so it must be the same text turn after turn (the model server reuses
// its cache for an identical prefix): no clock in it. The local time rides on each turn's own message.
func TestBuildSystemMessage_HasNoClock(t *testing.T) {
	system := BuildSystemMessage("test", true, "conv-1", "v1", "Europe/London")
	if strings.Contains(system, "Next 14 days:") || strings.Contains(system, "Current Time") {
		t.Errorf("the clock rides on each turn, not in the system prompt:\n%s", system)
	}
	if again := BuildSystemMessage("test", true, "conv-1", "v1", "Europe/London"); again != system {
		t.Error("the system message must be identical on every build")
	}
}

func TestTurnTimeNote(t *testing.T) {
	note := TurnTimeNote(time.Date(2026, 10, 14, 19, 29, 0, 0, time.UTC), "Europe/London")
	if !strings.HasPrefix(note, LocalTimeNoteHeader) || !strings.Contains(note, "Wed 14 Oct 2026 20:29") {
		t.Errorf("note = %q", note)
	}
}

// Every note the chat adds to the model's copy of a user message opens with ContextNotePrefix, so StripContextNotes
// removes it from what a search reads, and a note added later is covered by the same rule.
func TestStripContextNotes(t *testing.T) {
	for name, note := range map[string]string{"time": TurnTimeNote(time.Date(2026, 10, 14, 20, 29, 0, 0, time.UTC), "UTC"), "helpers": HelpersNote, "scene": SceneTopicsNote()} {
		if !strings.HasPrefix(note, ContextNotePrefix) {
			t.Errorf("%s note does not open with ContextNotePrefix: %q", name, note)
		}
		if got := StripContextNotes("compare A and B\n\n" + note + "\n\n" + HelpersNote); got != "compare A and B" {
			t.Errorf("%s: got %q", name, got)
		}
	}
	for _, plain := range []string{"", "no note here", "a message that quotes [Context for this message mid-line\n\nstill the user's"} {
		if got := StripContextNotes(plain); got != plain {
			t.Errorf("changed %q to %q", plain, got)
		}
	}
}
