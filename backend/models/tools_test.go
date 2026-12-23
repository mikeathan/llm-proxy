package models

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestToolConstants(t *testing.T) {
	// Verify critical tool names remain unchanged to prevent breaking LLM prompts/tool-calling
	tests := []struct {
		name     string
		constant string
		expected string
	}{
		{"TerminalExecute", ToolTerminalExecute, "execute_terminal_command"},
		{"InternetSearch", ToolInternetSearch, "internet_search"},
		{"NotifyUser", ToolNotifyUser, "notify_user"},
		{"FileRead", ToolFileRead, "read_file"},
		{"FileWrite", ToolFileWrite, "write_file"},
		{"DirectoryList", ToolDirectoryList, "list_directory"},
	}

	for _, tt := range tests {
		if tt.constant != tt.expected {
			t.Errorf("Tool constant %s mismatch: got %v, want %v", tt.name, tt.constant, tt.expected)
		}
	}
}

func TestCategoryConstants(t *testing.T) {
	// Verify category names match manifest filenames
	tests := []struct {
		name     string
		constant string
		expected string
	}{
		{"Terminal", CategoryTerminal, "terminal"},
		{"FileSystem", CategoryFileSystem, "filesystem"},
		{"Search", CategorySearch, "search"},
		{"Communication", CategoryCommunication, "communication"},
		{"Security", CategoryGlobal, "security"},
	}

	for _, tt := range tests {
		if tt.constant != tt.expected {
			t.Errorf("Category constant %s mismatch: got %v, want %v", tt.name, tt.constant, tt.expected)
		}
	}
}

// A rejected credential carries a short reason for people, while errors.Is still classifies it and Error() keeps the
// full provider detail for logs and the model.
func TestUnavailableReason(t *testing.T) {
	cause := errors.New(`brave API error (status 422): {"error":{"detail":"The provided API key is invalid."}}`)
	rejected := fmt.Errorf("internet search failed: %w", &ToolUnavailableError{Reason: "brave rejected the API key (HTTP 422)", Cause: cause})

	if !errors.Is(rejected, ErrToolUnavailable) {
		t.Fatal("a ToolUnavailableError must still match ErrToolUnavailable")
	}
	if got := UnavailableReason(rejected); got != "brave rejected the API key (HTTP 422)" {
		t.Errorf("UnavailableReason = %q", got)
	}
	if msg := rejected.Error(); !strings.Contains(msg, "The provided API key is invalid.") || !strings.Contains(msg, "operator action required") {
		t.Errorf("Error() must keep the full detail and the classification text: %q", msg)
	}
	plain := fmt.Errorf("not configured: %w", ErrToolUnavailable)
	if got := UnavailableReason(plain); got != plain.Error() {
		t.Errorf("an error without a short reason falls back to its text, got %q", got)
	}
}

// The network scan's refusal gave the same sentence as the reason and as the cause, and the model read it twice.
func TestToolUnavailableError_ACauseThatIsTheReasonIsSaidOnce(t *testing.T) {
	said := (&ToolUnavailableError{Reason: "outside the ranges", Cause: errors.New("outside the ranges")}).Error()
	if strings.Count(said, "outside the ranges") != 1 {
		t.Errorf("%q", said)
	}
	if said := (&ToolUnavailableError{Reason: "rejected", Cause: errors.New("HTTP 401")}).Error(); !strings.Contains(said, "rejected: HTTP 401") {
		t.Errorf("a cause of its own is kept: %q", said)
	}
}

func TestToolsInCategory(t *testing.T) {
	got := ToolsInCategory(CategoryReminders)
	want := []string{ToolScheduleReminder, ToolListReminders, ToolCancelReminder, ToolScheduleFollowUp, ToolProposeGoal, ToolReportGoalProgress}
	if len(got) != len(want) {
		t.Fatalf("ToolsInCategory(reminders) = %v, want %v", got, want)
	}
	got[0] = "mutated"
	if ToolsInCategory(CategoryReminders)[0] == "mutated" {
		t.Error("ToolsInCategory must return a copy")
	}
	if ToolsInCategory("nonsense") != nil || IsToolCategory("nonsense") {
		t.Error("an unknown category has no tools and is not a category")
	}
}

// Every built-in tool belongs to exactly one category, or a profile could not hide or show it.
func TestEveryToolHasOneCategory(t *testing.T) {
	seen := map[string]string{}
	for _, category := range ToolCategories() {
		for _, tool := range ToolsInCategory(category) {
			if prev, dup := seen[tool]; dup {
				t.Errorf("%s is in both %s and %s", tool, prev, category)
			}
			seen[tool] = category
		}
	}
	for _, tool := range []string{ToolTerminalExecute, ToolInternetSearch, ToolNotifyUser, ToolScheduleReminder, ToolListReminders,
		ToolCancelReminder, ToolFileRead, ToolFileWrite, ToolFileAppend, ToolFileEditBlock, ToolDirectoryList, ToolNetworkFetch,
		ToolNetworkScan, ToolNetworkInfo, ToolApplyGuardrails, ToolMemorySearch, ToolMemoryUpdate, ToolMemoryForget,
		ToolSessionSearch, ToolAutomationJournal, ToolSystemError, ToolAskOwner, ToolDelegate} {
		if seen[tool] == "" {
			t.Errorf("%s is in no category", tool)
		}
	}
}

// CategoryOf is the reverse of ToolsInCategory: every built-in tool maps back to its one category.
func TestCategoryOf(t *testing.T) {
	for _, category := range ToolCategories() {
		for _, tool := range ToolsInCategory(category) {
			if got := CategoryOf(tool); got != category {
				t.Errorf("CategoryOf(%s) = %q, want %q", tool, got, category)
			}
		}
	}
	if got := CategoryOf("mcp_some_tool"); got != CategoryGeneral {
		t.Errorf("a tool outside the built-in table is %q, want %q", got, CategoryGeneral)
	}
}
