package commands

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeMuter struct {
	muted   []time.Duration
	unmuted int
	err     error
}

func (f *fakeMuter) Mute(d time.Duration) (time.Time, error) {
	f.muted = append(f.muted, d)
	return time.Date(2026, 6, 10, 14, 0, 0, 0, time.UTC), f.err
}
func (f *fakeMuter) Unmute() error { f.unmuted++; return f.err }

func TestMute_ReadsAHoursNumberADurationOrNothing(t *testing.T) {
	cases := map[string]time.Duration{"": 2 * time.Hour, " 3": 3 * time.Hour, " 90m": 90 * time.Minute, " 1h30m": 90 * time.Minute, " 0.5": 30 * time.Minute}
	for args, want := range cases {
		m := &fakeMuter{}
		reply, handled := New(Mute(m), Unmute(m)).Execute(context.Background(), "/mute"+args, Env{Zone: "UTC"})
		if !handled || reply.Failed || len(m.muted) != 1 || m.muted[0] != want {
			t.Errorf("%q: handled=%v reply=%+v muted=%v", args, handled, reply, m.muted)
		}
	}
}

func TestMute_RefusesTextItCannotReadAndShowsTheServicesReason(t *testing.T) {
	m := &fakeMuter{}
	r := New(Mute(m), Unmute(m))
	if reply, _ := r.Execute(context.Background(), "/mute until tomorrow", Env{}); !reply.Failed || len(m.muted) != 0 {
		t.Fatalf("reply=%+v muted=%v", reply, m.muted)
	}
	m.err = errors.New("the attention policy is off")
	reply, _ := r.Execute(context.Background(), "/mute 1", Env{})
	if !reply.Failed || !strings.Contains(reply.Text, "attention policy is off") {
		t.Fatalf("reply=%+v", reply)
	}
}

func TestUnmute_TakesNothingAndLiftsTheMute(t *testing.T) {
	m := &fakeMuter{}
	r := New(Mute(m), Unmute(m))
	if reply, _ := r.Execute(context.Background(), "/unmute now", Env{}); !reply.Failed || m.unmuted != 0 {
		t.Fatalf("reply=%+v", reply)
	}
	if reply, _ := r.Execute(context.Background(), "/unmute", Env{}); reply.Failed || m.unmuted != 1 {
		t.Fatalf("reply=%+v", reply)
	}
}

// A UI draws each example as a button, so an empty one would be a blank button.
func TestMute_ExamplesAreAllReadableAndNeverEmpty(t *testing.T) {
	m := &fakeMuter{}
	for _, info := range New(Mute(m), Unmute(m)).List() {
		for _, ex := range info.Examples {
			if strings.TrimSpace(ex) == "" {
				t.Errorf("/%s has an empty example", info.Name)
			}
			if info.Name == "mute" {
				if _, err := parseMute(ex); err != nil {
					t.Errorf("example %q: %v", ex, err)
				}
			}
		}
	}
}
