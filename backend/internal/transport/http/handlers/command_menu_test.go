package handlers

import (
	"context"
	"strings"
	"testing"

	"llm-proxy/internal/core/commands"
)

// The Telegram menu starts with /new (answered by the webhook, not the registry) and then lists each registered command.
func TestAdminHandlers_CommandMenu(t *testing.T) {
	run := func(context.Context, commands.Request) (string, error) { return "", nil }
	h := &AdminHandlers{Commands: commands.New(commands.Command{Name: "run", Summary: "Run an automation", Run: run})}
	menu := h.commandMenu()
	if len(menu) != 2 || menu[0].Command != "new" || menu[1].Command != "run" || menu[1].Description != "Run an automation" {
		t.Fatalf("menu = %+v", menu)
	}
	if got := (&AdminHandlers{}).commandMenu(); len(got) != 1 || got[0].Command != "new" {
		t.Fatalf("without a registry the menu is /new alone, got %+v", got)
	}
}

func TestDeliversButtonPresses(t *testing.T) {
	for allowed, want := range map[string]bool{"": true, "message": false, "message,callback_query": true} {
		var list []string
		if allowed != "" {
			list = strings.Split(allowed, ",")
		}
		if got := deliversButtonPresses(list); got != want {
			t.Errorf("%q = %v, want %v", allowed, got, want)
		}
	}
}
