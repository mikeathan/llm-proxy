package storage

import (
	"strings"
	"testing"
)

// A mask is shown to anyone who can read the admin API, so it must not give away a large part of a short secret:
// a 16-character app password showing its first and last four characters leaks half of itself.
func TestMaskKey_ShortSecretsShowNothing(t *testing.T) {
	for _, key := range []string{"abcd1234efgh5678", "sk-abcdefgh1234", "short", "abcdefgh12345678abcd"} {
		got := MaskKey(key)
		if got != "***" {
			t.Errorf("MaskKey(%q) = %q, want ***", key, got)
		}
		if !IsMasked(got) {
			t.Errorf("MaskKey(%q) = %q must still read as masked", key, got)
		}
	}
}

func TestMaskKey_LongKeysKeepAnIdentifyingPrefixAndSuffix(t *testing.T) {
	key := "demo-" + strings.Repeat("x", 27) + "1234"
	got := MaskKey(key)
	if got != "demo...1234" {
		t.Errorf("MaskKey(%q) = %q, want demo...1234", key, got)
	}
}
