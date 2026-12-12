package commands

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	muteName     = "mute"
	muteUsage    = "/mute [hours or 90m]"
	unmuteName   = "unmute"
	unmuteUsage  = "/unmute"
	defaultMute  = 2 * time.Hour
	muteSummary  = "Hold ordinary messages for a while; urgent ones still arrive"
	unmuteResult = "Unmuted: messages arrive as usual."
)

// Muter is what /mute and /unmute need from the attention policy.
type Muter interface {
	// CanMute is nil when a mute would be accepted now, or says why not (the policy is off): a preview shows it before Mute is tried.
	CanMute() error
	// Mute holds normal messages until the returned time.
	Mute(d time.Duration) (time.Time, error)
	// Unmute ends a mute and reports how many messages are still held for the next digest.
	Unmute() (held int, err error)
}

// Mute is the /mute command. It is plain code (no model) and, like every command, runs only for the owner: the web chat is signed in and a
// connector passes the sender check first.
func Mute(m Muter) Command {
	return Command{
		Name: muteName, Usage: muteUsage, Summary: muteSummary,
		Examples: []string{"4", "90m", "0.5"},
		Preview: func(_ context.Context, req Request) (string, error) {
			d, err := parseMute(req.Args)
			if err != nil {
				return "", err
			}
			if err := m.CanMute(); err != nil {
				return "", err
			}
			return fmt.Sprintf("Would mute until %s.", muteEnd(req, d)), nil
		},
		Run: func(_ context.Context, req Request) (string, error) {
			d, err := parseMute(req.Args)
			if err != nil {
				return "", err
			}
			until, err := m.Mute(d)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("Muted until %s. Ordinary messages wait for the digest; urgent ones still arrive. /unmute ends it.", until.In(zoneOf(req.Zone)).Format(muteClock)), nil
		},
	}
}

// Unmute is the /unmute command.
func Unmute(m Muter) Command {
	return Command{
		Name: unmuteName, Usage: unmuteUsage, Summary: "End a mute", Examples: []string{},
		Run: func(_ context.Context, req Request) (string, error) {
			if strings.TrimSpace(req.Args) != "" {
				return "", errors.New("/unmute takes nothing after it")
			}
			held, err := m.Unmute()
			if err != nil {
				return "", err
			}
			if held > 0 {
				return fmt.Sprintf("%s %d still held for the next digest.", unmuteResult, held), nil
			}
			return unmuteResult, nil
		},
	}
}

const muteClock = "15:04"

// muteEnd is the clock time (in the person's zone) a mute of length d starting at the request's time would end.
func muteEnd(req Request, d time.Duration) string {
	now := req.Now
	if now.IsZero() {
		now = time.Now()
	}
	return now.Add(d).In(zoneOf(req.Zone)).Format(muteClock)
}

// parseMute reads "" (two hours), a bare number of hours (0.5 allowed) or a Go duration such as 90m or 1h30m.
func parseMute(args string) (time.Duration, error) {
	args = strings.TrimSpace(args)
	if args == "" {
		return defaultMute, nil
	}
	if hours, err := strconv.ParseFloat(args, 64); err == nil {
		return time.Duration(hours * float64(time.Hour)), nil
	}
	if d, err := time.ParseDuration(args); err == nil {
		return d, nil
	}
	return 0, fmt.Errorf("%q is not a length of time: use hours (4) or minutes (90m)", args)
}

func zoneOf(name string) *time.Location {
	if loc, err := time.LoadLocation(name); err == nil && name != "" {
		return loc
	}
	return time.UTC
}
