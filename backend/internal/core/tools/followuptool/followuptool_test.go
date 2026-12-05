package followuptool

import (
	"context"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/followup"
	"llm-proxy/models"
)

type fakeScheduler struct {
	got followup.Request
	err error
}

func (f *fakeScheduler) Schedule(_ context.Context, q followup.Request) (followup.Record, error) {
	f.got = q
	if f.err != nil {
		return followup.Record{}, f.err
	}
	return followup.Record{ID: "fu-1", Task: q.Task, DueAt: q.At}, nil
}

var now = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func chatCtx() context.Context {
	ctx := models.WithWorkspaceID(context.Background(), "ws1")
	ctx = models.WithShownTools(ctx, map[string]bool{"internet_search": true, "read_file": true, "write_file": false, models.ToolScheduleFollowUp: true})
	ctx = models.WithModelOverride(ctx, "m1")
	ctx = models.WithRunNetworkScope(ctx, models.NetworkScopeInternet)
	return models.WithChatTimezone(ctx, "Europe/London")
}

func call(t *testing.T, s Scheduler, ctx context.Context, a args) (string, error) {
	t.Helper()
	return schedule(ctx, s, now, a)
}

func TestGrantsComeFromTheChatNotFromTheArguments(t *testing.T) {
	s := &fakeScheduler{}
	if _, err := call(t, s, chatCtx(), args{Task: "check the parcel", InMinutes: 120}); err != nil {
		t.Fatal(err)
	}
	if s.got.Workspace != "ws1" || s.got.Model != "m1" || s.got.Scope != models.NetworkScopeInternet {
		t.Fatalf("request %+v", s.got)
	}
	if strings.Join(s.got.Tools, ",") != "internet_search,read_file" {
		t.Fatalf("tools %v: a hidden tool, or the follow-up tool itself, was granted", s.got.Tools)
	}
	if !s.got.At.Equal(now.Add(2 * time.Hour)) {
		t.Fatalf("at %v", s.got.At)
	}
}

func TestLocalTimeIsReadInTheChatsZone(t *testing.T) {
	s := &fakeScheduler{}
	out, err := call(t, s, chatCtx(), args{Task: "x", When: "2026-12-06 10:00"})
	if err != nil {
		t.Fatal(err)
	}
	if !s.got.At.Equal(time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)) { // London is UTC in December
		t.Fatalf("at %v", s.got.At)
	}
	if !strings.Contains(out, "Sun 6 Dec 2026 10:00 (Europe/London)") {
		t.Fatalf("answer does not state the time: %q", out)
	}
}

func TestBothOrNeitherTimeIsRefused(t *testing.T) {
	for _, a := range []args{{Task: "x"}, {Task: "x", When: "2026-12-06 10:00", InMinutes: 30}, {Task: "x", When: "tomorrow"}} {
		if _, err := call(t, &fakeScheduler{}, chatCtx(), a); err == nil {
			t.Errorf("%+v was accepted", a)
		}
	}
}

func TestNoToolsMeansNoFollowUp(t *testing.T) {
	for _, ctx := range []context.Context{
		models.WithWorkspaceID(context.Background(), "ws1"), // no shown tools known
		models.WithShownTools(models.WithWorkspaceID(context.Background(), "ws1"), map[string]bool{models.ToolScheduleFollowUp: true}),
	} {
		s := &fakeScheduler{}
		if _, err := call(t, s, ctx, args{Task: "x", InMinutes: 60}); err == nil {
			t.Error("a follow-up with no tool list was made: an empty list means every tool")
		}
		if s.got.Task != "" {
			t.Error("the service was asked anyway")
		}
	}
}

func TestARefusalOfTheServiceReachesTheModel(t *testing.T) {
	s := &fakeScheduler{err: followup.ErrTooMany}
	if _, err := call(t, s, chatCtx(), args{Task: "x", InMinutes: 60}); err == nil || !strings.Contains(err.Error(), "open follow-ups") {
		t.Fatalf("got %v", err)
	}
}
