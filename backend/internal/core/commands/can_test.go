package commands

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCanAnswersWithTheDescriptionForTheChatsWorkspace(t *testing.T) {
	var asked string
	cmd := Can(func(_ context.Context, ws string) (string, error) { asked = ws; return "Files: ready", nil })
	reg := New(cmd)
	reply, handled := reg.Execute(context.Background(), "/can", Env{WorkspaceID: "ws"})
	if !handled || asked != "ws" || reply.Text != "Files: ready" {
		t.Fatalf("handled %v, asked %q, reply %+v", handled, asked, reply)
	}
}

func TestCanHasNothingToPreviewAndTheMenuTextDoesNotPanic(t *testing.T) {
	reg := New(Can(func(context.Context, string) (string, error) { return "", nil }))
	p, matched := reg.Preview(context.Background(), "/can ", Env{WorkspaceID: "ws"})
	if !matched || p.Command != "can" || p.Text != "" {
		t.Fatalf("preview = %+v, matched %v", p, matched)
	}
	if infos := reg.List(); infos[0].Examples == nil {
		t.Fatalf("examples must list as [], not null")
	}
}

func TestCanNeedsAWorkspaceAndReportsAFailure(t *testing.T) {
	reg := New(Can(func(context.Context, string) (string, error) { return "", errors.New("boom") }))
	if reply, _ := reg.Execute(context.Background(), "/can", Env{}); !reply.Failed || !strings.Contains(reply.Text, "workspace") {
		t.Fatalf("no workspace: %+v", reply)
	}
	if reply, _ := reg.Execute(context.Background(), "/can", Env{WorkspaceID: "ws"}); !reply.Failed {
		t.Fatalf("failure: %+v", reply)
	}
}

// Words after /can are not ignored: the owner typed a tool name and would otherwise get the whole list with no hint it was not read.
func TestCanRefusesWordsAfterItInsteadOfIgnoringThem(t *testing.T) {
	called := false
	reg := New(Can(func(context.Context, string) (string, error) { called = true; return "all", nil }))
	reply, _ := reg.Execute(context.Background(), "/can network_findings", Env{WorkspaceID: "ws"})
	if !reply.Failed || called || !strings.Contains(reply.Text, "just /can") {
		t.Fatalf("reply %+v, described %v", reply, called)
	}
}
