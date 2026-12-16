package handlers

import (
	"testing"

	"llm-proxy/internal/core/dashboard"
)

// The dashboard's image card points at a workspace file that the page draws from the ?raw=1 route; a suffix the card accepts that the route does not serve
// would be a card that can never draw.
func TestDashboardImageSuffixesAreServedRaw(t *testing.T) {
	for _, suffix := range dashboard.ImageSuffixes() {
		if _, ok := rawImageTypes[suffix]; !ok {
			t.Errorf("image card suffix %q is not in the raw image table", suffix)
		}
		if suffix == ".svg" {
			t.Errorf("svg has its own kind and must not be an image suffix")
		}
	}
}
