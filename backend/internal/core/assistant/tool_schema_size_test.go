package assistant

import (
	"encoding/json"
	"testing"
)

// The three largest manifest tool schemas ride on every request of a chat, so on a 16k local window each character
// is conversation room lost (docs/PLANS/ARCHIVE/cross-cutting/small-local-window-room-handoff-2026-12-11.md, step 3).
// The ceilings pin the shortened text; raise one only with the General-profile eval showing the longer text earns it.
func TestLargeToolSchemas_StayShort(t *testing.T) {
	ceilings := map[string]int{"newsroom_follow": 2300, "schedule_reminder": 1750, "memory_update": 1660}
	for _, tool := range manifestTools(t) {
		limit, ok := ceilings[tool.Function.Name]
		if !ok {
			continue
		}
		b, _ := json.Marshal(tool)
		if len(b) > limit {
			t.Errorf("%s schema is %d characters, ceiling %d", tool.Function.Name, len(b), limit)
		}
		delete(ceilings, tool.Function.Name)
	}
	for name := range ceilings {
		t.Errorf("%s is not in the manifests", name)
	}
}
