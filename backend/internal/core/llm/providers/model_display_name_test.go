package providers

import (
	"encoding/json"
	"testing"
)

// A catalogue can keep one id across versions and say the version only in "name"
// (OpenCode Go lists id hy4-flash, name "Hy4.1 flash").
func TestParseModelEntries_DisplayName(t *testing.T) {
	cases := []struct {
		name, entry, want string
	}{
		{"named", `{"id":"hy4-flash","name":"Hy4.1 flash"}`, "Hy4.1 flash"},
		{"trimmed", `{"id":"hy4-flash","name":"  Hy4.1 flash "}`, "Hy4.1 flash"},
		{"no name", `{"id":"hy4-flash"}`, ""},
		{"same as id", `{"id":"hy4-flash","name":"hy4-flash"}`, ""},
		{"not a string", `{"id":"hy4-flash","name":41}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseModelEntries([]json.RawMessage{json.RawMessage(tc.entry)})
			if len(got) != 1 || got[0].ID != "hy4-flash" || got[0].DisplayName != tc.want {
				t.Fatalf("got %+v, want id hy4-flash with display name %q", got, tc.want)
			}
		})
	}
}
