// Package certpin is the one certificate a service must present (ADR-0111): the public PEM the owner chose by its fingerprint, the pin a client is
// built with, and the failure that offers the certificate a service presented instead. An HTTP source and an MCP server both trust a service this
// way, so the code is here and neither depends on the other.
package certpin

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"llm-proxy-stacks/sdk"
)

// A pinned certificate is public, so it is kept in the clear beside the address; it is never a secret and Parse refuses anything that is not a
// certificate.
const (
	maxPEMLen = 8 * 1024
	maxNames  = 8
)

// ErrInvalid starts every refusal of a pasted certificate; its words say what to change.
var ErrInvalid = errors.New("the certificate is not valid")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Words is the refusal's own sentence, without the prefix that marks it.
func Words(err error) string { return strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": ") }

// ErrUntrusted is the failure of a read or a connection whose https service presented a certificate that is not trusted.
var ErrUntrusted = errors.New("the service's certificate is not trusted")

// UntrustedError is ErrUntrusted with the certificate that was presented, so the owner can look at it and trust it. Changed is true when the entry
// already trusted a certificate and the service now presents another.
type UntrustedError struct {
	Cert    Certificate
	Changed bool
}

func (e *UntrustedError) Error() string { return ErrUntrusted.Error() }
func (e *UntrustedError) Unwrap() error { return ErrUntrusted }

// Certificate is what the owner needs to see to decide whether to trust one: who it names, who made it, until when, and its fingerprint.
type Certificate struct {
	PEM         string    `json:"pem"`
	Subject     string    `json:"subject"`
	Issuer      string    `json:"issuer"`
	Names       []string  `json:"names,omitempty"`
	Expires     time.Time `json:"expires"`
	Expired     bool      `json:"expired,omitempty"`
	Fingerprint string    `json:"fingerprint"`
	SelfSigned  bool      `json:"self_signed,omitempty"`
}

// Parse reads the certificate in a pasted PEM. It accepts only CERTIFICATE blocks, so a combined file that holds a private key is refused and
// never reaches the saved settings, and it takes the first (the service's own, in a chain). now dates the expiry.
func Parse(text string, now time.Time) (Certificate, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxPEMLen {
		return Certificate{}, invalid("the certificate is required, as PEM text of at most %d characters", maxPEMLen)
	}
	var first *x509.Certificate
	rest := []byte(text)
	for len(strings.TrimSpace(string(rest))) > 0 {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		switch {
		case block == nil:
			return Certificate{}, invalid("the certificate is not PEM text: it starts with -----BEGIN CERTIFICATE-----")
		case block.Type != "CERTIFICATE":
			return Certificate{}, invalid("the text holds a %s: paste only the certificate, never a key", strings.ToLower(block.Type))
		}
		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return Certificate{}, invalid("the certificate could not be read")
		}
		if first == nil {
			first = c
		}
	}
	if first == nil {
		return Certificate{}, invalid("the text holds no certificate")
	}
	return Describe(first, now), nil
}

// Describe is a certificate as the owner is shown it.
func Describe(c *x509.Certificate, now time.Time) Certificate {
	sum := sha256.Sum256(c.Raw)
	names := append([]string{}, c.DNSNames...)
	for _, ip := range c.IPAddresses {
		names = append(names, ip.String())
	}
	if len(names) > maxNames {
		names = names[:maxNames]
	}
	subject := c.Subject.CommonName
	if subject == "" {
		subject = c.Subject.String()
	}
	issuer := c.Issuer.CommonName
	if issuer == "" {
		issuer = c.Issuer.String()
	}
	return Certificate{
		PEM:     string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})),
		Subject: cut(subject, 120), Issuer: cut(issuer, 120), Names: names,
		Expires: c.NotAfter.UTC(), Expired: now.After(c.NotAfter), Fingerprint: fingerprintOf(sum[:]),
		SelfSigned: c.Subject.String() == c.Issuer.String(),
	}
}

// cut keeps at most n characters of s, cleaned.
func cut(s string, n int) string {
	s = stacksdk.CleanText(s, len(s))
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// fingerprintOf writes a SHA-256 as the pairs of hex digits a service's own screen shows.
func fingerprintOf(sum []byte) string {
	h := strings.ToUpper(hex.EncodeToString(sum))
	pairs := make([]string, 0, len(sum))
	for i := 0; i+2 <= len(h); i += 2 {
		pairs = append(pairs, h[i:i+2])
	}
	return strings.Join(pairs, ":")
}

// Canonical is a pasted chain reduced to the service's own certificate, as PEM; text that is not a certificate comes back trimmed and unchanged
// (validation refuses it later).
func Canonical(text string) string {
	text = strings.TrimSpace(text)
	if c, err := Parse(text, time.Time{}); err == nil {
		return strings.TrimSpace(c.PEM)
	}
	return text
}

// PinOf is the SHA-256 the certificate in pemText must have, or nil when there is none. The PEM was checked by Parse.
func PinOf(pemText string) []byte {
	if pemText == "" {
		return nil
	}
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil
	}
	sum := sha256.Sum256(block.Bytes)
	return sum[:]
}

// Untrusted turns a failed handshake into an UntrustedError carrying the certificate that was presented, or reports false when err is not one.
// trusted is the PEM the entry already trusts, if any. A certificate is offered only for an address on this computer or a private network, where
// a service making its own certificate is ordinary. An internet host that fails verification has an expired certificate or someone in the way:
// nothing is offered, and the failure is plain ErrUntrusted.
func Untrusted(err error, rawURL, trusted string, now time.Time) (error, bool) {
	var verify *tls.CertificateVerificationError
	if !errors.As(err, &verify) {
		return nil, false
	}
	if len(verify.UnverifiedCertificates) == 0 || !IsLANHost(hostnameOf(rawURL)) {
		return ErrUntrusted, true
	}
	return &UntrustedError{Cert: Describe(verify.UnverifiedCertificates[0], now), Changed: trusted != ""}, true
}

func hostnameOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// IsLANHost says the host is this computer or on a private network: a private, loopback or link-local address, a name with no dot, or .local.
func IsLANHost(host string) bool {
	if a, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast()
	}
	h := strings.ToLower(host)
	return !strings.Contains(h, ".") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") || strings.HasSuffix(h, ".home.arpa")
}
