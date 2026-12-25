package netaudit

import (
	"strings"
	"testing"
)

// maxStepAction is two lines on a phone.
const maxStepAction = 72

func TestStepAction_EveryFixHasAShortLine(t *testing.T) {
	for check := range remediations {
		if a := StepAction(check); len(a) == 0 || len(a) > maxStepAction || !strings.HasSuffix(a, ".") {
			t.Errorf("%s: %q must be a sentence of at most %d characters", check, a, maxStepAction)
		}
	}
	for check := range stepActions {
		if RemediationFor(check) == "" {
			t.Errorf("%s has a short line and no fix", check)
		}
	}
}
