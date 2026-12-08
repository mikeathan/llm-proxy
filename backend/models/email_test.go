package models

import (
	"strings"
	"testing"
)

func validEmail() map[string]string {
	return map[string]string{"host": "smtp.example.com", "port": "465", "security": "tls", "username": "robot@example.com", "from": "robot@example.com", "to": "owner@example.com"}
}

func TestParseEmailSettings_Valid(t *testing.T) {
	got, err := ParseEmailSettings(validEmail())
	if err != nil {
		t.Fatal(err)
	}
	if got.Host != "smtp.example.com" || got.Port != 465 || got.Security != EmailSecurityTLS || got.From != "robot@example.com" || got.To != "owner@example.com" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseEmailSettings_PortDefaultsFromSecurity(t *testing.T) {
	s := validEmail()
	delete(s, "port")
	got, _ := ParseEmailSettings(s)
	if got.Port != 465 {
		t.Fatalf("tls default port = %d", got.Port)
	}
	s["security"] = "starttls"
	got, _ = ParseEmailSettings(s)
	if got.Port != 587 {
		t.Fatalf("starttls default port = %d", got.Port)
	}
}

// There is no plain mode and no way to skip certificate checks: anything but tls or starttls is refused, and a typo is
// never read as plaintext.
func TestParseEmailSettings_Refuses(t *testing.T) {
	cases := map[string]func(map[string]string){
		"plain mode":        func(s map[string]string) { s["security"] = "plain" },
		"empty security":    func(s map[string]string) { s["security"] = "" },
		"typo security":     func(s map[string]string) { s["security"] = "starttsl" },
		"no host":           func(s map[string]string) { s["host"] = "" },
		"host with a path":  func(s map[string]string) { s["host"] = "smtp.example.com/x" },
		"host with a port":  func(s map[string]string) { s["host"] = "smtp.example.com:25" },
		"host with space":   func(s map[string]string) { s["host"] = "smtp example.com" },
		"port zero":         func(s map[string]string) { s["port"] = "0" },
		"port too big":      func(s map[string]string) { s["port"] = "70000" },
		"port not a number": func(s map[string]string) { s["port"] = "smtp" },
		"from not an email": func(s map[string]string) { s["from"] = "nobody" },
		"from with a name":  func(s map[string]string) { s["from"] = "Robot <robot@example.com>" },
		"to has two":        func(s map[string]string) { s["to"] = "a@example.com, b@example.com" },
		"to with newline":   func(s map[string]string) { s["to"] = "a@example.com\r\nBcc: x@example.com" },
		"username newline":  func(s map[string]string) { s["username"] = "u\nser" },
		"no username":       func(s map[string]string) { s["username"] = "" },
		"unknown setting":   func(s map[string]string) { s["bcc"] = "x@example.com" },
		"webhook token set": func(s map[string]string) { s["webhook_token"] = "abc" },
		"workspace id set":  func(s map[string]string) { s["workspace_id"] = "w1" },
	}
	for name, mutate := range cases {
		s := validEmail()
		mutate(s)
		if _, err := ParseEmailSettings(s); err == nil {
			t.Errorf("%s: accepted %v", name, s)
		}
	}
}

func TestCommunicationConfigValidate_OnlyChecksEmailConnectors(t *testing.T) {
	cfg := CommunicationConfig{Connectors: map[string]ConnectorConfig{
		"tg":   {Type: ConnectorTypeTelegram, Enabled: true, Settings: map[string]string{"chat_id": "1"}},
		"mail": {Type: ConnectorTypeEmail, Enabled: true, Settings: validEmail()},
	}}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := validEmail()
	bad["security"] = "plain"
	cfg.Connectors["mail"] = ConnectorConfig{Type: ConnectorTypeEmail, Enabled: true, Settings: bad}
	err := cfg.Validate()
	if !IsCommunicationConfigError(err) {
		t.Fatalf("want a communication config error, got %v", err)
	}
	if strings.Contains(err.Error(), "plain") && !strings.Contains(err.Error(), "security") {
		t.Fatalf("unhelpful: %v", err)
	}
}

func TestEmailConnectorChanged(t *testing.T) {
	stored := CommunicationConfig{Connectors: map[string]ConnectorConfig{"mail": {Type: ConnectorTypeEmail, Enabled: true, Settings: validEmail()}}}
	same := CommunicationConfig{Connectors: map[string]ConnectorConfig{"mail": {Type: ConnectorTypeEmail, Enabled: true, Settings: validEmail()}}}
	if EmailConnectorsChanged(same, stored) {
		t.Fatal("an unchanged save reported a change")
	}
	moved := validEmail()
	moved["to"] = "someone-else@example.com"
	next := CommunicationConfig{Connectors: map[string]ConnectorConfig{"mail": {Type: ConnectorTypeEmail, Enabled: true, Settings: moved}}}
	if !EmailConnectorsChanged(next, stored) {
		t.Fatal("a new recipient was not reported")
	}
	added := CommunicationConfig{Connectors: map[string]ConnectorConfig{"mail": stored.Connectors["mail"], "mail2": {Type: ConnectorTypeEmail, Enabled: true, Settings: validEmail()}}}
	if !EmailConnectorsChanged(added, stored) {
		t.Fatal("a new email connector was not reported")
	}
	removed := CommunicationConfig{Connectors: map[string]ConnectorConfig{}}
	if EmailConnectorsChanged(removed, stored) {
		t.Fatal("removing a connector does not redirect mail and must not ask for the passphrase")
	}
}
