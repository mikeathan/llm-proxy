package sources

import (
	"time"

	"llm-proxy-stacks/agents/certpin"
)

// A source's certificate (ADR-0111): the one certificate an https service must present, kept as its public PEM; package certpin holds the parsing,
// the pin and the offer of a presented certificate, which an MCP server shares.

// pinOf is the SHA-256 the source's certificate must have, or nil when the source trusts none. The PEM was checked by Validate.
func (s Source) pinOf() []byte { return certpin.PinOf(s.CertPEM) }

// Trusted is the certificate the source trusts, for the screen; false when it trusts none.
func (s Source) Trusted(now time.Time) (certpin.Certificate, bool) {
	if s.CertPEM == "" {
		return certpin.Certificate{}, false
	}
	c, err := certpin.Parse(s.CertPEM, now)
	return c, err == nil
}
