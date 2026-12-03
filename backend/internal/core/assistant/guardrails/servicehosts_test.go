package guardrails

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

func TestMentionsHost(t *testing.T) {
	cases := []struct {
		command, host string
		want          bool
	}{
		{`curl -s "http://192.168.50.10:8096/Items"`, "192.168.50.10", true},
		{"curl http://192.168.50.100/", "192.168.50.10", false},
		{"ping 10.192.168.50.10", "192.168.50.10", false},
		{"curl https://Jellyfin.Lan/api", "jellyfin.lan", true},
		{"curl https://jellyfin.example/api", "jellyfin", false},
		{"echo jellyfin is slow", "jellyfin", true},
		{"ls -la", "jellyfin.lan", false},
	}
	for _, c := range cases {
		if got := mentionsHost(c.command, c.host); got != c.want {
			t.Errorf("mentionsHost(%q, %q) = %v", c.command, c.host, got)
		}
	}
	for host, want := range map[string]bool{"": false, "localhost": false, "127.0.0.1": false, "::1": false, "[::1]": false, "192.168.50.10": true, "nas.lan": true} {
		if guardedHost(host) != want {
			t.Errorf("guardedHost(%q) != %v", host, want)
		}
	}
}

// A terminal command that names a saved service's host is refused and pointed at the service's tool; another command passes, and an
// approval of that exact call lets it through, as for every terminal refusal.
func TestValidateToolCall_TerminalDoesNotReachSavedServices(t *testing.T) {
	tmp := t.TempDir()
	g := models.AgentGuardrailsConfig{Terminal: models.TerminalGuardrailsConfig{Enabled: true, AllowedCommands: []string{"ls", "curl"}}}
	e := newGuardrailEngine(func() models.AgentGuardrailsConfig { return g }, storage.NewPathResolver(tmp, tmp, tmp), nil,
		func(string) (*models.WorkspaceConfig, error) { return &models.WorkspaceConfig{}, nil }, 0, 0)
	t.Cleanup(e.Stop)
	ctx := context.Background()
	reach := terminalCall(`curl -s -X POST "http://192.168.50.10:8096/Users/AuthenticateByName" -d '{"Username":"admin"}'`)
	if err := e.ValidateToolCall(ctx, reach, "ws"); err != nil {
		t.Fatalf("with no list the guard is off: %v", err)
	}
	e.SetServiceHosts(func(context.Context) []ServiceHost {
		return []ServiceHost{{Host: "localhost", Name: "dev"}, {Host: "192.168.50.10", Name: "jellyfin", Tool: "source__jellyfin"}}
	})
	err := e.ValidateToolCall(ctx, reach, "ws")
	if !errors.Is(err, ErrServiceHost) || !strings.Contains(err.Error(), "source__jellyfin") || !strings.Contains(err.Error(), `"jellyfin"`) {
		t.Fatalf("refused and pointed at the tool: %v", err)
	}
	for _, ok := range []string{"curl http://localhost:3000/", "curl https://example.com/", "ls"} {
		if err := e.ValidateToolCall(ctx, terminalCall(ok), "ws"); err != nil {
			t.Errorf("%q is not a saved service: %v", ok, err)
		}
	}
	e.MarkApproved("ws", reach)
	if err := e.ValidateToolCall(ctx, reach, "ws"); err != nil {
		t.Errorf("the owner can approve this one call: %v", err)
	}
}
