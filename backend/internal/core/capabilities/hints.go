package capabilities

import (
	"strings"

	"llm-proxy/models"
)

// Fixed sentences for the read-only lines (Feature Builder hardening). Each is worded so the tool's own answer can meet it: the process
// list totals programs and reports swap, the weather has hours and days, the host check compares with the audit's first look and the radio
// digest reports unknown devices, deauthentication bursts and whether the sensor is listening. A sentence that names a second tool is only
// offered when the chat is shown that tool, so it never asks for what the model cannot do.

// hintIf is one sentence, offered only while every tool in needs is shown to the chat.
type hintIf struct {
	say   string
	needs []string
}

// gatedHints is the sentences whose tools are shown, in order.
func gatedHints(hs ...hintIf) func(Facts) []Hint {
	return func(f Facts) []Hint {
		var out []Hint
	next:
		for _, h := range hs {
			for _, t := range h.needs {
				if !f.Visible[t] {
					continue next
				}
			}
			out = append(out, Hint{Say: h.say})
		}
		return out[:min(len(out), maxHints)]
	}
}

var (
	processHints = fixedHints(
		"Which program uses the most memory (RAM)?",
		"Why is my computer slow? What is using the CPU?",
		"Is my computer short of memory or using swap?",
	)
	weatherHints = gatedHints(
		hintIf{say: "What is the weather like this week?"},
		hintIf{say: "Do I need a jacket tomorrow?"},
		hintIf{say: "Remind me tomorrow at 7 to check the weather", needs: []string{models.ToolScheduleReminder}},
	)
	// A line that ends in a space is finished by the owner, so each of these asks for something the one tool can answer on its own.
	searchHints    = fixedHints("What is the latest news about ", "Search the web and tell me which is better: ")
	fetchHints     = fixedHints("Summarise this page in three bullet points: ", "Read this page and list the dates it mentions: ")
	recallHints    = fixedHints("What do you remember about me?", "What do you remember about this workspace?")
	hostCheckHints = fixedHints("What on this computer is different from the audit's first look?")
	radioHints     = fixedHints(
		"Are there devices nearby that I do not know?",
		"Did anything knock devices off my Wi-Fi?",
		"Is the radio sensor listening?",
	)
)

// weeklyReviewHints is one sentence that asks for a short weekly look across what the chat can read: the reminders, the last audit and the
// week's weather. It names only the sources shown, and is offered when at least two of them are, since one source is not a review.
func weeklyReviewHints(f Facts) []Hint {
	var parts []string
	if f.Visible[models.ToolListReminders] {
		parts = append(parts, "my reminders")
	}
	if f.Visible[models.ToolNetworkFindings] {
		parts = append(parts, "what the last network audit found")
	}
	if f.Visible[models.ToolWeather] {
		parts = append(parts, "the weather this week")
	}
	if len(parts) < 2 {
		return nil
	}
	return []Hint{{Say: "Give me a weekly review: " + strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]}}
}
