package stackport

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"strings"
	"time"

	"llm-proxy-stacks/sdk"
)

// Fixed sentences a stack is told: never the standard library's own wording, which can quote a certificate or an address.
const (
	msgNoCert        = "the certificate authority file holds no certificate"
	msgBadPin        = "a pinned certificate is the 32 bytes of a SHA-256"
	msgNotPinned     = "the server's certificate is not the one that was trusted"
	msgTooManyRedirs = "too many redirects"
	msgRedirectHost  = "the server redirected to another host"
	msgRedirectPlain = "the server redirected from https to http"
)

// The limits of the client a stack is given.
const (
	httpMaxRedirects    = 5
	httpTLSHandshake    = 10 * time.Second
	httpIdleConnTimeout = 90 * time.Second
	httpIdlePerHost     = 2
	httpExpectContinue  = time.Second
)

// HTTP is the SDK's HTTP port: a client whose every connection is dialled through the guard (NetworkTools.DialContext), so DNS-rebinding protection
// and the LAN-versus-internet boundary apply at the socket as they do for every other outbound connection (Constitution I.1 to I.3). It never uses the
// environment's proxy (the guard must see the real destination), follows a redirect only to the same host and never from https to http, and has no
// overall timeout because a streamed answer must not be cut: the caller bounds each call with a context.
type HTTP struct {
	Dial Dial
}

// Client builds a client; it is cheap, and each connection of a stack makes its own so one server's keep-alives never reach another's.
func (h HTTP) Client(opts stacksdk.HTTPOptions) (*http.Client, error) {
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if len(opts.RootCAPEM) > 0 && !pool.AppendCertsFromPEM(opts.RootCAPEM) {
		return nil, stacksdk.Errorf(stacksdk.CodeInvalid, msgNoCert)
	}
	tlsConfig := &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	if len(opts.PinSHA256) > 0 {
		if len(opts.PinSHA256) != sha256.Size {
			return nil, stacksdk.Errorf(stacksdk.CodeInvalid, msgBadPin)
		}
		pin(tlsConfig, opts.PinSHA256)
	}
	transport := &http.Transport{
		DialContext:           h.Dial,
		Proxy:                 nil, // the guard checks the destination itself, never a proxy standing in for it
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   httpTLSHandshake,
		IdleConnTimeout:       httpIdleConnTimeout,
		MaxIdleConnsPerHost:   httpIdlePerHost,
		ExpectContinueTimeout: httpExpectContinue,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{Transport: transport, CheckRedirect: sameHostRedirect}, nil
}

// pin makes cfg accept the one certificate whose SHA-256 is sum, and no other. The chain and the names are not checked, because the pin replaces them:
// a certificate the owner chose by its fingerprint is exactly as trusted as one a chain would vouch for, and a service on a LAN address seldom has
// a name for it. Any other certificate fails the handshake as a *tls.CertificateVerificationError, the same type an untrusted chain gives, so the
// caller can offer the one presented.
func pin(cfg *tls.Config, sum []byte) {
	cfg.InsecureSkipVerify = true // #nosec G402 -- replaced by the pin check in VerifyConnection below
	cfg.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) > 0 {
			got := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(got[:], sum) == 1 {
				return nil
			}
		}
		return &tls.CertificateVerificationError{UnverifiedCertificates: cs.PeerCertificates, Err: errors.New(msgNotPinned)}
	}
}

// sameHostRedirect follows a redirect only to the host (and port) the request went to, and never from https down to http.
func sameHostRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= httpMaxRedirects {
		return errors.New(msgTooManyRedirs)
	}
	first := via[0]
	if !strings.EqualFold(req.URL.Host, first.URL.Host) {
		return errors.New(msgRedirectHost)
	}
	if first.URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New(msgRedirectPlain)
	}
	return nil
}

var _ stacksdk.HTTP = HTTP{}
