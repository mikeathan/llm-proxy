package models

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// AttentionConfig is the owner's policy for proactive messages (plan attention-policy, ADR-0137): quiet hours, a daily budget, a digest time and a cap on
// urgent messages in a night. The shipped state is no block at all, which is the policy off: every message is delivered at once, as before it existed. An
// empty or zero field, once Enabled, reads as the plan's default (22:00 to 07:30, 6 a day, digest 08:00, 2 urgent a night). The zone is the Reminders
// timezone setting, so the owner states it once.
type AttentionConfig struct {
	Enabled    bool   `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	QuietStart string `yaml:"quiet_start,omitempty" json:"quiet_start,omitempty"`
	QuietEnd   string `yaml:"quiet_end,omitempty" json:"quiet_end,omitempty"`
	Budget     int    `yaml:"budget,omitempty" json:"budget,omitempty"`
	DigestAt   string `yaml:"digest_at,omitempty" json:"digest_at,omitempty"`
	UrgentCap  int    `yaml:"urgent_cap,omitempty" json:"urgent_cap,omitempty"`
	// PresenceMinutes sends a message meant for every connector to the one the owner last wrote from, if that was within this many minutes. Zero is off (the
	// shipped state: every connector, as before).
	PresenceMinutes int `yaml:"presence_minutes,omitempty" json:"presence_minutes,omitempty"`
}

// Bounds the save boundary enforces.
const (
	MaxAttentionBudget    = 1000
	MaxAttentionUrgentCap = 100
	// MaxAttentionPresenceMinutes is a day: a longer window would send to a channel the owner left long ago.
	MaxAttentionPresenceMinutes = 1440
)

// ErrAttentionConfigInvalid is the save-boundary failure for attention settings; IsAttentionConfigError lets transport map it to a 400.
var ErrAttentionConfigInvalid = errors.New("invalid attention settings")

// IsAttentionConfigError reports whether err is an attention-settings validation failure.
func IsAttentionConfigError(err error) bool { return errors.Is(err, ErrAttentionConfigInvalid) }

// Validate rejects a clock that is not HH:MM and a count out of range before anything is saved. Nil-safe.
func (c *AttentionConfig) Validate() error {
	if c == nil {
		return nil
	}
	for name, v := range map[string]string{"quiet start": c.QuietStart, "quiet end": c.QuietEnd, "digest time": c.DigestAt} {
		if v != "" && !validClock(v) {
			return fmt.Errorf("%w: %s %q is not a time of day (use HH:MM, for example 22:00)", ErrAttentionConfigInvalid, name, v)
		}
	}
	if c.Budget < 0 || c.Budget > MaxAttentionBudget {
		return fmt.Errorf("%w: the daily limit must be between 0 and %d", ErrAttentionConfigInvalid, MaxAttentionBudget)
	}
	if c.UrgentCap < 0 || c.UrgentCap > MaxAttentionUrgentCap {
		return fmt.Errorf("%w: the night limit for urgent messages must be between 0 and %d", ErrAttentionConfigInvalid, MaxAttentionUrgentCap)
	}
	if c.PresenceMinutes < 0 || c.PresenceMinutes > MaxAttentionPresenceMinutes {
		return fmt.Errorf("%w: the presence window must be between 0 and %d minutes", ErrAttentionConfigInvalid, MaxAttentionPresenceMinutes)
	}
	return nil
}

func validClock(s string) bool {
	h, m, ok := strings.Cut(s, ":")
	if !ok || len(h) != 2 || len(m) != 2 {
		return false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	return err1 == nil && err2 == nil && hh >= 0 && hh <= 23 && mm >= 0 && mm <= 59
}
