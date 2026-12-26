package models

import "time"

// SSHLoginState is which login methods an SSH server offered when it was last asked.
type SSHLoginState string

const (
	// SSHLoginKeysOnly means the server listed its methods, a key among them and no password method.
	SSHLoginKeysOnly SSHLoginState = "keys_only"
	// SSHLoginPasswords means it offers password login.
	SSHLoginPasswords SSHLoginState = "passwords"
	// SSHLoginInteractive means it offers keyboard-interactive login, which is usually a password.
	SSHLoginInteractive SSHLoginState = "keyboard_interactive"
)

// SSHLogin is what is known about one SSH port. State and CheckedAt are of the last answer and are empty when the server has never
// answered; AttemptedAt is when it was last asked, answered or not, which is what limits how often it is asked.
type SSHLogin struct {
	Device      string        `json:"device"`
	Port        int           `json:"port"`
	State       SSHLoginState `json:"state,omitempty"`
	CheckedAt   time.Time     `json:"checked_at,omitzero"`
	AttemptedAt time.Time     `json:"attempted_at,omitzero"`
	// Nightly is true when the answer came from the nightly check rather than a deep check.
	Nightly bool `json:"nightly,omitempty"`
}
