package audittool

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/models"
)

func audits(names ...string) func(string) []string { return func(string) []string { return names } }

type started struct{ ws, name string }

func recorder(status string, pos int, err error, got *[]started) Start {
	return func(ws, name string) (string, int, error) {
		*got = append(*got, started{ws, name})
		return status, pos, err
	}
}

func run(t *testing.T, ctx context.Context, start Start, list func(string) []string, args string) (string, error) {
	t.Helper()
	out, err := Module(start, list).Handlers[models.ToolAuditStart](ctx, args)
	s, _ := out.(string)
	return s, err
}

func TestAuditStart_IsOfferedOnlyInAttendedChatWhereAnAuditExists(t *testing.T) {
	chat := models.WithWorkspaceID(context.Background(), "w")
	cases := []struct {
		name string
		ctx  context.Context
		list func(string) []string
		want bool
	}{
		{"attended chat with an audit", chat, audits("nightly"), true},
		{"an unattended run", models.WithUnattendedRun(chat), audits("nightly"), false},
		{"a connector chat", models.WithOriginConnector(chat, "telegram"), audits("nightly"), false},
		{"no audit in the workspace", chat, audits(), false},
	}
	for _, c := range cases {
		if got := Module(nil, c.list).Available(c.ctx); got != c.want {
			t.Errorf("%s: available = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAuditStart_StartsTheOnlyAuditOfTheRunsOwnWorkspace(t *testing.T) {
	var got []started
	out, err := run(t, models.WithWorkspaceID(context.Background(), "home"), recorder(Started, 0, nil, &got), audits("nightly"), "{}")
	if err != nil || len(got) != 1 || got[0] != (started{"home", "nightly"}) {
		t.Fatalf("started %v, err %v", got, err)
	}
	if !strings.Contains(out, "has started") {
		t.Errorf("answer = %q", out)
	}
}

func TestAuditStart_NeverStartsAnAutomationThatIsNotAnAuditOfThisWorkspace(t *testing.T) {
	var got []started
	ctx := models.WithWorkspaceID(context.Background(), "home")
	if _, err := run(t, ctx, recorder(Started, 0, nil, &got), audits("nightly"), `{"name":"weekly-news"}`); err == nil {
		t.Error("a name that is not an audit must be refused")
	}
	if len(got) != 0 {
		t.Errorf("started %v, want nothing", got)
	}
}

func TestAuditStart_SeveralAuditsNeedAName(t *testing.T) {
	var got []started
	ctx := models.WithWorkspaceID(context.Background(), "home")
	if _, err := run(t, ctx, recorder(Started, 0, nil, &got), audits("a", "b"), "{}"); err == nil || !strings.Contains(err.Error(), "a, b") {
		t.Errorf("err = %v, want the audits named", err)
	}
	if _, err := run(t, ctx, recorder(Started, 0, nil, &got), audits("a", "b"), `{"name":"b"}`); err != nil || len(got) != 1 || got[0].name != "b" {
		t.Errorf("started %v, err %v", got, err)
	}
}

func TestAuditStart_SaysQueuedAndSkippedInPlainWords(t *testing.T) {
	var got []started
	ctx := models.WithWorkspaceID(context.Background(), "home")
	if out, _ := run(t, ctx, recorder(Queued, 2, nil, &got), audits("a"), "{}"); !strings.Contains(out, "queued at position 2") {
		t.Errorf("queued answer = %q", out)
	}
	if out, _ := run(t, ctx, recorder(Skipped, 0, nil, &got), audits("a"), "{}"); !strings.Contains(out, "Nothing ran") {
		t.Errorf("skipped answer = %q", out)
	}
}

func TestAuditStart_AFailedStartIsAnError(t *testing.T) {
	var got []started
	ctx := models.WithWorkspaceID(context.Background(), "home")
	if _, err := run(t, ctx, recorder("", 0, errors.New("boom"), &got), audits("a"), "{}"); err == nil {
		t.Error("a failed start must be an error, never a quiet success")
	}
}
