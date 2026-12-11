package prompts

import (
	"fmt"
	"strings"
	"time"
)

// BuildSystemMessage wraps the layered prompt with the user's timezone and the final-answer rule. It carries nothing that
// differs per conversation: a model server reuses its prompt cache only up to the first byte two requests differ, so a
// conversation id here made every new chat re-read its whole prompt. What differs per conversation or per turn rides on
// the user's message instead (see TurnTimeNote). Pitfall 92.
func BuildSystemMessage(systemPrompt string, useNativeTools bool, timezone string) string {
	// Termination is implicit: a normal assistant message with no tool calls
	// signals completion. In native tool-calling mode the model must write its
	// final answer as text and stop, not call a synthetic submission tool.
	finalAnswerInstruction := "CRITICAL: When you have finished your task or have a final answer for the user, your response MUST be a clear natural language or Markdown answer. \nDO NOT include raw technical data structures. Never end a turn with a promise of future action — if you need more tools, call them immediately. When you are done, respond with only your final answer as a normal message."
	if useNativeTools {
		finalAnswerInstruction = "CRITICAL: In native tool-calling mode, write your final answer as a regular assistant message and stop calling tools. Never end a turn with a promise of future action — if you need more tools, call them immediately. When you are done, respond with only your final answer."
	}

	return fmt.Sprintf(
		`%s

Timezone: %s

%s`,
		systemPrompt,
		timezone,
		finalAnswerInstruction,
	)
}

// TurnTimeNote is the user's local date, time and calendar as a note appended to
// the turn's user message for the model only (never stored), so it is fresh on every
// turn of a conversation that stays open for days and the system prompt's prefix
// stays byte-identical for the model server's cache.
func TurnTimeNote(now time.Time, zone string) string {
	return LocalTimeNoteHeader + "\n" + LocalTimeBlock(now, zone)
}

// StripContextNotes returns message without the model-only notes the chat appended after it (each opens with
// ContextNotePrefix on a new paragraph, see withLocalTime and withHelpersNote in the chat package). A message without a
// note is returned as it is.
func StripContextNotes(message string) string {
	if i := strings.Index(message, "\n\n"+ContextNotePrefix); i >= 0 {
		return message[:i]
	}
	return message
}

// LocalTimeBlock is the user's local date and time plus the next days' calendar, in
// zone (UTC when it is empty or unknown). The prompt gives the model a calendar so
// "Sunday the 18th" is read off it, not worked out.
func LocalTimeBlock(now time.Time, zone string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" {
		loc = time.UTC
	}
	local := now.In(loc)
	_, offset := local.Zone()
	sign := "+"
	if offset < 0 {
		sign, offset = "-", -offset
	}
	offsetText := fmt.Sprintf("%s%02d:%02d", sign, offset/3600, offset%3600/60)
	days := make([]string, 0, LocalCalendarDays)
	for i := 1; i <= LocalCalendarDays; i++ {
		days = append(days, local.AddDate(0, 0, i).Format(LocalDayLayout))
	}
	return fmt.Sprintf(LocalNowLine, loc, local.Format(LocalNowLayout), offsetText) + "\n" +
		fmt.Sprintf(LocalCalendarLine, LocalCalendarDays, strings.Join(days, ", "))
}
