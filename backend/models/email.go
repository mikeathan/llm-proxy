package models

import (
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
)

// The email connector sends through the owner's SMTP account to the owner's own address. Every value that decides where
// mail goes or how it is secured is checked here, once, at the save boundary and again when the connector is built.

// Settings keys of an email connector. The password is the stored secret ("connector", name), never a setting.
const (
	EmailSettingHost     = "host"
	EmailSettingPort     = "port"
	EmailSettingSecurity = "security"
	EmailSettingUsername = "username"
	EmailSettingFrom     = "from"
	EmailSettingTo       = "to"
)

// Security modes. There is no plain mode and no way to skip certificate checks: a value that is neither is refused, so a
// typo is never read as plaintext.
const (
	EmailSecurityTLS      = "tls"      // implicit TLS, usually port 465
	EmailSecuritySTARTTLS = "starttls" // upgrade on the submission port, usually 587
)

const (
	emailMaxFieldLen    = 254
	emailDefaultTLSPort = 465
	emailDefaultSTARTTL = 587
)

var emailSettingKeys = map[string]bool{
	EmailSettingHost: true, EmailSettingPort: true, EmailSettingSecurity: true,
	EmailSettingUsername: true, EmailSettingFrom: true, EmailSettingTo: true,
}

// ErrCommunicationConfigInvalid is the save-boundary failure for connector settings; IsCommunicationConfigError lets
// transport map it to a 400.
var ErrCommunicationConfigInvalid = errors.New("invalid communication settings")

// IsCommunicationConfigError reports whether err is a connector-settings validation failure.
func IsCommunicationConfigError(err error) bool { return errors.Is(err, ErrCommunicationConfigInvalid) }

// EmailSettings are the validated settings of an email connector.
type EmailSettings struct {
	Host     string
	Port     int
	Security string
	Username string
	From     string
	To       string
}

// ParseEmailSettings validates the Settings map of an email connector. It names the offending field and never repeats
// its value. A setting outside the known set is refused: there is no CC, BCC or Reply-To, and an email connector has no
// webhook secret or workspace.
func ParseEmailSettings(settings map[string]string) (EmailSettings, error) {
	for key := range settings {
		if !emailSettingKeys[key] {
			return EmailSettings{}, emailInvalid("setting %q is not an email setting", key)
		}
	}
	out := EmailSettings{
		Host:     strings.TrimSpace(settings[EmailSettingHost]),
		Security: strings.TrimSpace(settings[EmailSettingSecurity]),
		Username: strings.TrimSpace(settings[EmailSettingUsername]),
	}
	if out.Security != EmailSecurityTLS && out.Security != EmailSecuritySTARTTLS {
		return EmailSettings{}, emailInvalid("security must be %q or %q", EmailSecurityTLS, EmailSecuritySTARTTLS)
	}
	if err := checkEmailHost(out.Host); err != nil {
		return EmailSettings{}, err
	}
	port, err := parseEmailPort(settings[EmailSettingPort], out.Security)
	if err != nil {
		return EmailSettings{}, err
	}
	out.Port = port
	if out.Username == "" || len(out.Username) > emailMaxFieldLen || hasControl(out.Username) {
		return EmailSettings{}, emailInvalid("username is required and must be plain text")
	}
	if out.From, err = parseBareAddress("from", settings[EmailSettingFrom]); err != nil {
		return EmailSettings{}, err
	}
	if out.To, err = parseBareAddress("to", settings[EmailSettingTo]); err != nil {
		return EmailSettings{}, err
	}
	return out, nil
}

func emailInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: email %s", ErrCommunicationConfigInvalid, fmt.Sprintf(format, args...))
}

func checkEmailHost(host string) error {
	if host == "" || len(host) > emailMaxFieldLen {
		return emailInvalid("host is required")
	}
	for _, r := range host {
		ok := r == '.' || r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !ok {
			return emailInvalid("host must be a name such as smtp.example.com, with no port, path or spaces")
		}
	}
	return nil
}

func parseEmailPort(raw, security string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if security == EmailSecurityTLS {
			return emailDefaultTLSPort, nil
		}
		return emailDefaultSTARTTL, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, emailInvalid("port must be a number from 1 to 65535")
	}
	return port, nil
}

// parseBareAddress accepts one plain address ("a@b.c"): no display name, no list, no control characters.
func parseBareAddress(field, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > emailMaxFieldLen || hasControl(raw) {
		return "", emailInvalid("%s must be one email address", field)
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil || addr.Address != raw {
		return "", emailInvalid("%s must be one plain email address such as name@example.com", field)
	}
	return addr.Address, nil
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// Validate checks every enabled email connector; other types are left to their own code.
func (c CommunicationConfig) Validate() error {
	for name, cfg := range c.Connectors {
		if cfg.Type != ConnectorTypeEmail || !cfg.Enabled {
			continue
		}
		if _, err := ParseEmailSettings(cfg.Settings); err != nil {
			return fmt.Errorf("connector %q: %w", name, err)
		}
	}
	return nil
}

// EmailConnectorsChanged reports whether next adds an email connector or changes where one sends or how it signs in:
// a new one, one turned on, or any setting different from stored. Removing or turning one off changes nothing about where
// mail goes. The admin API asks for the passphrase again before such a save: a changed recipient or host would send
// the owner's mail somewhere else.
func EmailConnectorsChanged(next, stored CommunicationConfig) bool {
	for name, cfg := range next.Connectors {
		if cfg.Type != ConnectorTypeEmail || !cfg.Enabled {
			continue
		}
		was, ok := stored.Connectors[name]
		if !ok || was.Type != ConnectorTypeEmail || !was.Enabled || !sameSettings(was.Settings, cfg.Settings) {
			return true
		}
	}
	return false
}

func sameSettings(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
