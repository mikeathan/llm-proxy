package sources

import (
	"fmt"
	"testing"
)

// A failure that passes by itself keeps the card's last good reading; one only the owner can fix does not.
func TestTransient(t *testing.T) {
	for _, err := range []error{ErrUnreachable, ErrTimeout, fmt.Errorf("%w (HTTP 503)", ErrStatus), fmt.Errorf("%w (HTTP 500)", ErrStatus)} {
		if !Transient(err.Error()) {
			t.Errorf("%q passes by itself", err)
		}
	}
	for _, err := range []error{ErrSecret, ErrGuard, ErrWebPage, ErrTooLarge, ErrNoRead, fmt.Errorf("%w (HTTP 401)", ErrStatus), fmt.Errorf("%w (HTTP 404)", ErrStatus)} {
		if Transient(err.Error()) {
			t.Errorf("%q needs the owner", err)
		}
	}
	if Transient("") {
		t.Error("nothing is not a failure")
	}
}
