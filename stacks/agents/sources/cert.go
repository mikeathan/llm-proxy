package sources

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net/url"
	"strings"
	"time"
)

// A source's certificate (ADR-0111): the one certificate an https service must present, kept as its public PEM. A service on the owner's own
// network usually made its certificate itself, for a name that is not the address it is reached at, so no chain and no name can vouch for it;
// the owner chooses it instead, by looking at its fingerprint, and the reader then accepts that certificate and no other. The PEM is public, so
// it is kept in the clear beside the address; it is never a secret and the check below refuses anything that is not a certificate.
const (
	maxCertPEMLen = 8 * 1024
	maxCertNames  = 8
)

// ErrUntrusted is the failure of a read whose https service presented a certificate the source does not trust.
var ErrUntrusted = errors.New("the service's certificate is not trusted")

// UntrustedError is ErrUntrusted with the certificate that was presented, so the owner can look at it and trust it. Changed is true when the source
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

// ParseCertificate reads the certificate in a pasted PEM. It accepts only CERTIFICATE blocks, so a combined file that holds a private key is refused and
// never reaches the saved settings, and it takes the first (the service's own, in a chain). now dates the expiry.
func ParseCertificate(text string, now time.Time) (Certificate, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxCertPEMLen {
		return Certificate{}, invalid("the certificate is required, as PEM text of at most %d characters", maxCertPEMLen)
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
	return describe(first, now), nil
}

// describe is a certificate as the owner is shown it.
func describe(c *x509.Certificate, now time.Time) Certificate {
	sum := sha256.Sum256(c.Raw)
	names := append([]string{}, c.DNSNames...)
	for _, ip := range c.IPAddresses {
		names = append(names, ip.String())
	}
	if len(names) > maxCertNames {
		names = names[:maxCertNames]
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
		Subject: cutText(subject, 120), Issuer: cutText(issuer, 120), Names: names,
		Expires: c.NotAfter.UTC(), Expired: now.After(c.NotAfter), Fingerprint: fingerprintOf(sum[:]),
		SelfSigned: c.Subject.String() == c.Issuer.String(),
	}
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

// pinOf is the SHA-256 the source's certificate must have, or nil when the source trusts none. The PEM was checked by Validate.
func (s Source) pinOf() []byte {
	if s.CertPEM == "" {
		return nil
	}
	block, _ := pem.Decode([]byte(s.CertPEM))
	if block == nil {
		return nil
	}
	sum := sha256.Sum256(block.Bytes)
	return sum[:]
}

// Trusted is the certificate the source trusts, for the screen; false when it trusts none.
func (s Source) Trusted(now time.Time) (Certificate, bool) {
	if s.CertPEM == "" {
		return Certificate{}, false
	}
	c, err := ParseCertificate(s.CertPEM, now)
	return c, err == nil
}

// untrusted turns a failed handshake into an UntrustedError carrying the certificate that was presented, or reports false when err is not one.
// A certificate is offered only for an address on this computer or a private network, where a service making its own certificate is ordinary. An
// internet host that fails verification has an expired certificate or someone in the way: nothing is offered, and the failure is plain ErrUntrusted.
func untrusted(err error, s Source, now time.Time) (error, bool) {
	var verify *tls.CertificateVerificationError
	if !errors.As(err, &verify) {
		return nil, false
	}
	if len(verify.UnverifiedCertificates) == 0 || !isLANHost(hostnameOf(s.URL)) {
		return ErrUntrusted, true
	}
	return &UntrustedError{Cert: describe(verify.UnverifiedCertificates[0], now), Changed: s.CertPEM != ""}, true
}

func hostnameOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
