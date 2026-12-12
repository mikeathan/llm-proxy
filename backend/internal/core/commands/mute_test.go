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
	// off is the reason a mute is refused before it is tried (the policy is off); "" means allowed.
	off string
	// held is how many messages Unmute reports as still waiting.
	held int
}

func (f *fakeMuter) CanMute() error {
	if f.off != "" {
		return errors.New(f.off)
	}
	return nil
}

func (f *fakeMuter) Mute(d time.Duration) (time.Time, error) {
	f.muted = append(f.muted, d)
	return time.Date(2026, 6, 10, 14, 0, 0, 0, time.UTC), f.err
}
func (f *fakeMuter) Unmute() (int, error) { f.unmuted++; return f.held, f.err }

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

// While the person types, /mute says when it would end, in their zone, without muting anything.
func TestMute_PreviewSaysWhenItWouldEndAndChangesNothing(t *testing.T) {
	m := &fakeMuter{}
	env := Env{Zone: "Europe/London", Now: time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)}
	got, ok := New(Mute(m), Unmute(m)).Preview(context.Background(), "/mute 3", env)
	if !ok || got.Error != "" || !strings.Contains(got.Text, "16:00") {
		t.Fatalf("preview = %+v", got) // 12:00 UTC + 3h = 15:00 UTC = 16:00 in London (summer time)
	}
	if bad, _ := New(Mute(m)).Preview(context.Background(), "/mute soon", env); bad.Error == "" {
		t.Fatalf("an unreadable length must show its error: %+v", bad)
	}
	if len(m.muted) != 0 {
		t.Fatal("a preview must not mute")
	}
}

// A preview must not promise what sending would refuse: with the policy off it shows the refusal, not a time.
func TestMute_PreviewShowsTheRefusalWhenTheServiceWouldRefuse(t *testing.T) {
	m := &fakeMuter{off: "the attention policy is off"}
	got, _ := New(Mute(m)).Preview(context.Background(), "/mute 3", Env{Zone: "UTC"})
	if !strings.Contains(got.Error, "attention policy is off") || got.Text != "" {
		t.Fatalf("preview = %+v", got)
	}
}

func TestUnmute_SaysHowManyAreStillHeld(t *testing.T) {
	r := New(Mute(&fakeMuter{}), Unmute(&fakeMuter{held: 2}))
	reply, _ := r.Execute(context.Background(), "/unmute", Env{})
	if reply.Failed || !strings.Contains(reply.Text, "2 still held for the next digest") {
		t.Fatalf("reply = %+v", reply)
	}
	reply, _ = New(Unmute(&fakeMuter{})).Execute(context.Background(), "/unmute", Env{})
	if strings.Contains(reply.Text, "held") {
		t.Fatalf("nothing held, nothing said: %+v", reply)
	}
}
