package tools

import (
	"sort"
	"strings"
	"sync"
)

// Shape-based masking cannot recognise a password the owner chose: it has no prefix and no label, so a failing login
// that echoes it would reach a recording, a log or an answer unmasked. A component that holds such a value (a
// connector, for one) registers it here and RedactExact / RedactForRecording scrub it by exact match. Hermes does the
// same for the secrets it applies (agent/redact_secret_sources.py).

// minExactSecretLen is the shortest value registered. A shorter one would scrub common substrings out of ordinary text.
const minExactSecretLen = 8

// ConnectorSecretPrefix starts the owner name of every connector's registered secret.
const ConnectorSecretPrefix = "connector:"

// ConnectorSecretOwner is the owner name a connector registers its secret under.
func ConnectorSecretOwner(connector string) string { return ConnectorSecretPrefix + connector }

var exactSecrets = struct {
	sync.RWMutex
	byOwner map[string]string
}{byOwner: map[string]string{}}

// RegisterExactSecret makes value scrubbed from recordings and errors. Each owner holds one value: registering again
// replaces the previous one (a connector is rebuilt on every settings change, so values must not pile up), and a value
// shorter than minExactSecretLen, or empty, removes the owner's entry instead.
func RegisterExactSecret(owner, value string) {
	exactSecrets.Lock()
	defer exactSecrets.Unlock()
	if len(value) < minExactSecretLen {
		delete(exactSecrets.byOwner, owner)
		return
	}
	exactSecrets.byOwner[owner] = value
}

// UnregisterExactSecret forgets the owner's value, for a connector that was removed or disabled.
func UnregisterExactSecret(owner string) {
	exactSecrets.Lock()
	delete(exactSecrets.byOwner, owner)
	exactSecrets.Unlock()
}

// PruneExactSecrets forgets every owner whose name starts with prefix and is not in keep. A rebuild calls it after the
// factories have registered the connectors that still exist, so a removed or disabled connector's value stops being
// kept, and no gap opens in which a live value is unregistered.
func PruneExactSecrets(prefix string, keep map[string]bool) {
	exactSecrets.Lock()
	defer exactSecrets.Unlock()
	for owner := range exactSecrets.byOwner {
		if strings.HasPrefix(owner, prefix) && !keep[owner] {
			delete(exactSecrets.byOwner, owner)
		}
	}
}

// RedactExact replaces every registered secret in s with the redaction marker. Longer values go first, so a secret
// that contains another is scrubbed whole, whatever the map order.
func RedactExact(s string) string {
	exactSecrets.RLock()
	defer exactSecrets.RUnlock()
	if len(exactSecrets.byOwner) == 0 {
		return s
	}
	values := make([]string, 0, len(exactSecrets.byOwner))
	for _, v := range exactSecrets.byOwner {
		values = append(values, v)
	}
	sort.Slice(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })
	for _, v := range values {
		if strings.Contains(s, v) {
			s = strings.ReplaceAll(s, v, redactedMarker)
		}
	}
	return s
}
