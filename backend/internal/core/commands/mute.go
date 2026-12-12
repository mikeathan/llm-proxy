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
	muteSummary  = "Hold ordinary messages for the digest for a while (default 2 hours); urgent ones still arrive"
	unmuteResult = "Unmuted: messages arrive as usual."
)

// Muter is what /mute and /unmute need from the attention policy.
type Muter interface {
	// Mute holds normal messages until the returned time.
	Mute(d time.Duration) (time.Time, error)
	Unmute() error
}

// Mute is the /mute command. It is plain code (no model) and, like every command, runs only for the owner: the web chat is signed in and a
// connector passes the sender check first.
func Mute(m Muter) Command {
	return Command{
		Name: muteName, Usage: muteUsage, Summary: muteSummary,
		Examples: []string{"4", "90m", "0.5"},
		Run: func(_ context.Context, req Request) (string, error) {
			d, err := parseMute(req.Args)
			if err != nil {
				return "", err
			}
			until, err := m.Mute(d)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("Muted until %s. Ordinary messages wait for the digest; urgent ones still arrive. /unmute ends it.", until.In(zoneOf(req.Zone)).Format("15:04")), nil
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
			if err := m.Unmute(); err != nil {
				return "", err
			}
			return unmuteResult, nil
		},
	}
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
