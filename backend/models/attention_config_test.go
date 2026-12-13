package models

import "testing"

func TestAttentionConfigValidate_PresenceWindow(t *testing.T) {
	for _, minutes := range []int{0, 30, MaxAttentionPresenceMinutes} {
		if err := (&AttentionConfig{PresenceMinutes: minutes}).Validate(); err != nil {
			t.Errorf("%d minutes: %v", minutes, err)
		}
	}
	for _, minutes := range []int{-1, MaxAttentionPresenceMinutes + 1} {
		if err := (&AttentionConfig{PresenceMinutes: minutes}).Validate(); !IsAttentionConfigError(err) {
			t.Errorf("%d minutes: err = %v, want an attention config error", minutes, err)
		}
	}
}
