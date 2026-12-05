package sources

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/agents/certpin"
	"llm-proxy-stacks/sdk"
)

// pinHTTP is the SDK's HTTP port as the core builds it, in miniature: it honours the pin the way the core does, and fails any other certificate with
// the certificate it presented.
type pinHTTP struct{ got *[]byte }

func (p pinHTTP) Client(o stacksdk.HTTPOptions) (*http.Client, error) {
	if p.got != nil {
		*p.got = o.PinSHA256
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if len(o.PinSHA256) > 0 {
		cfg.InsecureSkipVerify = true
		cfg.VerifyConnection = func(cs tls.ConnectionState) error {
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(sum[:], o.PinSHA256) == 1 {
				return nil
			}
			return &tls.CertificateVerificationError{UnverifiedCertificates: cs.PeerCertificates, Err: errors.New("not the pinned certificate")}
		}
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}}, nil
}

func tlsService(t *testing.T) (*httptest.Server, string, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})), &hits
}

// selfSigned is a certificate that is not the test server's built-in one (every httptest TLS server shares that).
func selfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "localhost"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"localhost"}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func tlsReader() *Reader {
	return NewReader(pinHTTP{}, openPlain, time.Now)
}

func TestFetch_AnUnknownCertificateIsHandedOnForTheOwnerToTrust(t *testing.T) {
	srv, certPEM, hits := tlsService(t)
	src := Source{Name: "pt", URL: srv.URL, Enabled: true, Reads: one("/api/stacks")}
	_, err := tlsReader().Fetch(context.Background(), src, src.Reads[0])
	var u *certpin.UntrustedError
	if !errors.Is(err, certpin.ErrUntrusted) || !errors.As(err, &u) {
		t.Fatalf("an unknown certificate is its own failure, not 'could not be reached': %v", err)
	}
	if strings.TrimSpace(u.Cert.PEM) != certPEM[:len(certPEM)-1] || u.Changed || u.Cert.Fingerprint == "" {
		t.Errorf("the certificate presented is handed on whole: %+v", u)
	}
	if hits.Load() != 0 {
		t.Errorf("the handshake failed before any request, so no sign-in value left: %d requests", hits.Load())
	}
	if strings.Contains(err.Error(), srv.URL) {
		t.Errorf("the failure never names the address: %q", err)
	}
}

func TestFetch_ATrustedCertificateIsAcceptedAndAnotherOneIsSaid(t *testing.T) {
	srv, certPEM, _ := tlsService(t)
	src := Source{Name: "pt", URL: srv.URL, Enabled: true, CertPEM: certPEM, Reads: one("/api/stacks")}.Normalize()
	if err := src.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := tlsReader().Fetch(context.Background(), src, src.Reads[0]); err != nil {
		t.Fatalf("the trusted certificate is accepted: %v", err)
	}

	other := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	other.TLS = &tls.Config{Certificates: []tls.Certificate{selfSigned(t)}}
	other.StartTLS()
	defer other.Close()
	src.URL = other.URL
	_, err := tlsReader().Fetch(context.Background(), src, src.Reads[0])
	var u *certpin.UntrustedError
	if !errors.As(err, &u) || !u.Changed {
		t.Errorf("another certificate than the trusted one is a change, with the new one handed on: %v", err)
	}
}

func TestFetch_ThePinReachesTheClientAndTheCacheKeyChangesWithIt(t *testing.T) {
	var got []byte
	srv, certPEM, _ := tlsService(t)
	src := Source{Name: "pt", URL: srv.URL, Enabled: true, CertPEM: certPEM, Reads: one("/x")}.Normalize()
	r := NewReader(pinHTTP{got: &got}, openPlain, time.Now)
	_, _ = r.Fetch(context.Background(), src, src.Reads[0])
	sum := sha256.Sum256(srv.Certificate().Raw)
	if string(got) != string(sum[:]) {
		t.Errorf("the client is asked for the pin of the saved certificate")
	}
	plain := src
	plain.CertPEM = ""
	if cacheKey(src, src.Reads[0]) == cacheKey(plain, src.Reads[0]) {
		t.Error("a changed certificate must not be answered from a reading made under the old one")
	}
}

func TestValidate_ACertificateIsOnlyACertificateOnAnHTTPSAddress(t *testing.T) {
	_, certPEM, _ := tlsService(t)
	key := "-----BEGIN PRIVATE KEY-----\nMIGHAgEAMBMG\n-----END PRIVATE KEY-----\n"
	base := Source{Name: "pt", URL: "https://192.168.50.10:9443", Reads: one("/a")}
	cases := map[string]struct {
		pem, url string
		ok       bool
	}{
		"a certificate":        {pem: certPEM, ok: true},
		"a whole chain":        {pem: certPEM + certPEM, ok: true},
		"padding around it":    {pem: "\n\n" + certPEM + "\n\n", ok: true},
		"a key with it":        {pem: certPEM + key},
		"only a key":           {pem: key},
		"not PEM":              {pem: "hello"},
		"a damaged one":        {pem: "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"},
		"too large":            {pem: strings.Repeat("A", 8*1024+1)},
		"on plain http":        {pem: certPEM, url: "http://192.168.50.10:9000"},
		"nothing (the system)": {pem: "", ok: true},
	}
	for name, c := range cases {
		s := base
		s.CertPEM = c.pem
		if c.url != "" {
			s.URL = c.url
		}
		err := s.Normalize().Validate()
		if (err == nil) != c.ok {
			t.Errorf("%s: want ok=%v, got %v", name, c.ok, err)
		}
	}
	norm := Source{Name: "pt", URL: "https://x", CertPEM: certPEM + certPEM, Reads: one("/a")}.Normalize()
	if strings.Count(norm.CertPEM, "BEGIN CERTIFICATE") != 1 {
		t.Errorf("a chain keeps the service's own certificate only")
	}
}

func TestCertificate_SaysWhoItNamesAndWhenItEnds(t *testing.T) {
	_, certPEM, _ := tlsService(t)
	c, err := certpin.Parse(certPEM, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Fingerprint) != 95 || c.Expired || c.Expires.IsZero() {
		t.Errorf("a fingerprint of 32 pairs, not expired: %+v", c)
	}
	if late, _ := certpin.Parse(certPEM, c.Expires.Add(time.Hour)); !late.Expired {
		t.Error("a certificate past its end date says so")
	}
}

func TestUntrusted_ACertificateIsOfferedOnlyForAnAddressOnTheOwnersNetwork(t *testing.T) {
	_, certPEM, _ := tlsService(t)
	block, _ := pem.Decode([]byte(certPEM))
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	failure := &url.Error{Op: "Get", URL: "https://x", Err: &tls.CertificateVerificationError{UnverifiedCertificates: []*x509.Certificate{leaf}, Err: errors.New("unknown authority")}}
	for url, offered := range map[string]bool{"https://192.168.50.10:9443": true, "https://portainer.local": true, "https://127.0.0.1:1": true, "https://bank.example.com": false, "https://8.8.8.8": false} {
		got, ok := certpin.Untrusted(failure, url, "", time.Now())
		var u *certpin.UntrustedError
		if !ok || !errors.Is(got, certpin.ErrUntrusted) || errors.As(got, &u) != offered {
			t.Errorf("%s: offered=%v, got %v", url, offered, got)
		}
	}
	if _, ok := certpin.Untrusted(errors.New("connection refused"), "https://192.168.50.10", "", time.Now()); ok {
		t.Error("only a certificate failure is one")
	}
}
