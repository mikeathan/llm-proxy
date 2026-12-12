package llm

import "time"

// SetStartBackoffForTest replaces the wait between launches of a model that keeps failing and returns what restores it.
func SetStartBackoffForTest(d []time.Duration) func() {
	old := startBackoff
	startBackoff = d
	return func() { startBackoff = old }
}
