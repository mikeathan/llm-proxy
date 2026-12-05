package models

import "testing"

func TestEndsInFailure(t *testing.T) {
	failed := []Message{{Role: UserRole, Content: "hi"}, {Role: AssistantRole, Error: "HTTP 429"}}
	answeredAfter := append(append([]Message{}, failed...), Message{Role: UserRole, Content: "again"}, Message{Role: AssistantRole, Content: "ok"})
	for name, tc := range map[string]struct {
		history []Message
		want    bool
	}{
		"empty":                {nil, false},
		"answered":             {[]Message{{Role: UserRole, Content: "hi"}, {Role: AssistantRole, Content: "hello"}}, false},
		"last turn failed":     {failed, true},
		"failed then answered": {answeredAfter, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := EndsInFailure(tc.history); got != tc.want {
				t.Errorf("EndsInFailure = %v, want %v", got, tc.want)
			}
		})
	}
}
