package capture

import (
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func TestInterfaceNamesAreChecked(t *testing.T) {
	for name, want := range map[string]bool{"wlp2s0": true, "eth0.100": true, "br-lan": true, "": false, "a b": false, "a/b": false, "-x": false, "0123456789abcdef": false, "..": false} {
		if got := ValidInterface(name); got != want {
			t.Errorf("%q: got %v", name, got)
		}
	}
}
