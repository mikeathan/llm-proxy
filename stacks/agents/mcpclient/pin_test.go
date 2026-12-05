package mcpclient

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/server"
)

func tlsMCP(t *testing.T) (url, certPEM string) {
	t.Helper()
	f := &fixture{seen: map[string]bool{}, dead: map[string]bool{}}
	f.mcp = newMCPServer(f)
	s := httptest.NewTLSServer(server.NewStreamableHTTPServer(f.mcp))
	t.Cleanup(s.Close)
	return s.URL + "/mcp", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}))
}

// An MCP server on a LAN address often has a certificate of its own making: the owner trusts that one certificate by its fingerprint, as for a source.
func TestPool_APinnedCertificateMakesATLSServerTrusted(t *testing.T) {
	url, certPEM := tlsMCP(t)
	p := newTestPool(t, testHTTP{})
	s := entry("secure", url)
	s.CertPEM = certPEM
	if err := s.Normalize().Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	p.Reconcile([]Server{s.Normalize()}, true)
	settled(t, p)
	if v := byName(p.Views(), "secure"); v.Status != string(StatusReady) {
		t.Fatalf("with the pinned certificate the server connects: %+v", v)
	}
}

// A test of a server whose certificate is not trusted offers the one it presented; nothing was sent, and nothing is saved.
func TestPool_ATestOffersTheCertificateTheServerPresents(t *testing.T) {
	url, certPEM := tlsMCP(t)
	p := newTestPool(t, testHTTP{})
	v := p.Test(t.Context(), entry("secure", url))
	if v.ProblemCode != string(ProblemTLS) || v.Untrusted == nil || v.Untrusted.Changed || strings.TrimSpace(v.Untrusted.Certificate.PEM) != strings.TrimSpace(certPEM) {
		t.Fatalf("the certificate presented is offered whole: %+v", v)
	}
	other := entry("secure", url)
	other.CertPEM = otherCertificate(t)
	v = p.Test(t.Context(), other)
	if v.Untrusted == nil || !v.Untrusted.Changed {
		t.Errorf("another certificate than the trusted one is a change: %+v", v)
	}
	trusted := entry("secure", url)
	trusted.CertPEM = certPEM
	if v = p.Test(t.Context(), trusted); v.Status != string(StatusReady) || v.Untrusted != nil {
		t.Errorf("the trusted certificate connects: %+v", v)
	}
}

// otherCertificate is a valid certificate that is not the test server's own (every httptest TLS server shares one built-in certificate).
func otherCertificate(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "localhost"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestServer_CertificateRules(t *testing.T) {
	_, certPEM := tlsMCP(t)
	key := "-----BEGIN PRIVATE KEY-----\nMIGHAgEAMBMG\n-----END PRIVATE KEY-----\n"
	cases := map[string]struct {
		mutate func(*Server)
		ok     bool
	}{
		"a certificate on https": {func(s *Server) { s.CertPEM = certPEM }, true},
		"a whole chain":          {func(s *Server) { s.CertPEM = certPEM + certPEM }, true},
		"a key with it":          {func(s *Server) { s.CertPEM = certPEM + key }, false},
		"not PEM":                {func(s *Server) { s.CertPEM = "hello" }, false},
		"on plain http":          {func(s *Server) { s.URL = "http://192.168.50.10:9000/mcp"; s.CertPEM = certPEM }, false},
		"with an authority file": {func(s *Server) { s.CertPEM = certPEM; s.CACert = "/etc/ca.pem" }, false},
		"none":                   {func(s *Server) {}, true},
	}
	for name, c := range cases {
		s := entry("secure", "https://192.168.50.10:9443/mcp")
		c.mutate(&s)
		if err := s.Normalize().Validate(); (err == nil) != c.ok {
			t.Errorf("%s: want ok=%v, got %v", name, c.ok, err)
		}
	}
	norm := entry("secure", "https://x/mcp")
	norm.CertPEM = certPEM + certPEM
	if strings.Count(norm.Normalize().CertPEM, "BEGIN CERTIFICATE") != 1 {
		t.Error("a chain keeps the server's own certificate only")
	}
}
