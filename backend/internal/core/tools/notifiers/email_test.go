package notifiers

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"math/big"
	"mime"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/testing/mocks"
	"llm-proxy/models"
)

const testPassword = "app-pass-qpzv-1234"

// fakeSMTP is a small SMTP server for the tests: implicit TLS or STARTTLS, AUTH PLAIN, and a record of what it saw.
type fakeSMTP struct {
	ln       net.Listener
	cert     tls.Certificate
	pool     *x509.CertPool
	implicit bool
	starttls bool // offered (and, in the STARTTLS tests, taken)
	failAuth bool
	hang     bool

	mu       sync.Mutex
	sessions int
	authSeen bool
	rcpts    []string
	data     string
}

func newFakeSMTP(t *testing.T, implicit, offerSTARTTLS bool) *fakeSMTP {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "smtp.test"}, DNSNames: []string{"smtp.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln, cert: tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool: pool, implicit: implicit, starttls: offerSTARTTLS}
	go f.serve()
	t.Cleanup(func() { ln.Close() })
	return f
}

func (f *fakeSMTP) serve() {
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.handle(c)
	}
}

func (f *fakeSMTP) handle(raw net.Conn) {
	defer raw.Close()
	f.mu.Lock()
	f.sessions++
	f.mu.Unlock()
	f.mu.Lock()
	hang := f.hang
	f.mu.Unlock()
	if hang {
		time.Sleep(5 * time.Second)
		return
	}
	cfg := &tls.Config{Certificates: []tls.Certificate{f.cert}}
	var conn net.Conn = raw
	secure := false
	if f.implicit {
		conn, secure = tls.Server(raw, cfg), true
	}
	r := bufio.NewReader(conn)
	say := func(s string) { conn.Write([]byte(s + "\r\n")) }
	say("220 smtp.test ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "EHLO"):
			say("250-smtp.test")
			if f.starttls && !secure {
				say("250-STARTTLS")
			}
			say("250 AUTH PLAIN")
		case line == "STARTTLS":
			say("220 go ahead")
			conn, secure = tls.Server(conn, cfg), true
			r = bufio.NewReader(conn)
		case strings.HasPrefix(line, "AUTH PLAIN "):
			f.mu.Lock()
			f.authSeen = true
			f.mu.Unlock()
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
			if f.failAuth || !strings.HasSuffix(string(raw), "\x00"+testPassword) {
				say("535 5.7.8 bad credentials for " + testPassword + " from robot")
				continue
			}
			say("235 ok")
		case strings.HasPrefix(line, "MAIL FROM:"):
			say("250 ok")
		case strings.HasPrefix(line, "RCPT TO:"):
			f.mu.Lock()
			f.rcpts = append(f.rcpts, line)
			f.mu.Unlock()
			say("250 ok")
		case line == "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.mu.Lock()
			f.data = b.String()
			f.mu.Unlock()
			say("250 queued")
		case line == "QUIT":
			say("221 bye")
			return
		default:
			say("502 no")
		}
	}
}

func (f *fakeSMTP) dial(counter *int) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if counter != nil {
			*counter++
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", f.ln.Addr().String())
	}
}

func testSettings(security string) models.EmailSettings {
	return models.EmailSettings{Host: "smtp.test", Port: 465, Security: security, Username: "robot@example.com", From: "robot@example.com", To: "owner@example.com"}
}

func newTestNotifier(t *testing.T, f *fakeSMTP, security string) *EmailNotifier {
	t.Helper()
	n := NewEmailNotifier(t.Name(), testSettings(security), testPassword, f.dial(nil), nil)
	n.rootCAs = f.pool
	return n
}

func TestEmailNotifier_ImplicitTLSDeliversToTheOwnerOnly(t *testing.T) {
	f := newFakeSMTP(t, true, false)
	n := newTestNotifier(t, f, models.EmailSecurityTLS)
	if err := n.Send(context.Background(), "Daily brief\n\nSomething happened."); err != nil {
		t.Fatalf("send: %v", err)
	}
	if len(f.rcpts) != 1 || !strings.Contains(f.rcpts[0], "owner@example.com") {
		t.Fatalf("recipients %v", f.rcpts)
	}
	msg, err := mail.ReadMessage(strings.NewReader(f.data))
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"Cc", "Bcc", "Reply-To"} {
		if msg.Header.Get(h) != "" {
			t.Errorf("unexpected %s header", h)
		}
	}
	if got := msg.Header.Get("Subject"); got != "Notification: Daily brief" {
		t.Errorf("subject %q", got)
	}
	if msg.Header.Get("To") != "owner@example.com" || msg.Header.Get("Message-ID") == "" || msg.Header.Get("Date") == "" {
		t.Errorf("headers %v", msg.Header)
	}
}

func TestEmailNotifier_STARTTLSDelivers(t *testing.T) {
	f := newFakeSMTP(t, false, true)
	n := newTestNotifier(t, f, models.EmailSecuritySTARTTLS)
	if err := n.Send(context.Background(), "hello there"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if !f.authSeen {
		t.Fatal("never signed in")
	}
}

// S1: a server that does not offer STARTTLS is refused before any credential is sent.
func TestEmailNotifier_RefusesAServerWithoutSTARTTLS(t *testing.T) {
	f := newFakeSMTP(t, false, false)
	n := newTestNotifier(t, f, models.EmailSecuritySTARTTLS)
	err := n.Send(context.Background(), "hello there")
	if err == nil || err.Error() != emailReasonNoTLS {
		t.Fatalf("err = %v", err)
	}
	if f.authSeen {
		t.Fatal("a password was sent over an unencrypted link")
	}
}

func TestEmailNotifier_RefusesAnUntrustedCertificate(t *testing.T) {
	f := newFakeSMTP(t, true, false)
	n := newTestNotifier(t, f, models.EmailSecurityTLS)
	n.rootCAs = x509.NewCertPool() // does not hold the server's certificate
	err := n.Send(context.Background(), "hello there")
	if err == nil || err.Error() != emailReasonCert {
		t.Fatalf("err = %v", err)
	}
	if f.authSeen {
		t.Fatal("a password was sent to an unverified server")
	}
}

func TestEmailNotifier_RefusesACertificateForAnotherName(t *testing.T) {
	f := newFakeSMTP(t, true, false)
	n := newTestNotifier(t, f, models.EmailSecurityTLS)
	n.settings.Host = "other.test"
	err := n.Send(context.Background(), "hello there")
	if err == nil || err.Error() != emailReasonCert || f.authSeen {
		t.Fatalf("err = %v, auth seen %v", err, f.authSeen)
	}
}

// S3: the server's reply quotes the password; neither the error nor the log may.
func TestEmailNotifier_AFailedSignInCarriesNoServerText(t *testing.T) {
	f := newFakeSMTP(t, true, false)
	f.failAuth = true
	n := newTestNotifier(t, f, models.EmailSecurityTLS)
	err := n.Send(context.Background(), "hello there")
	if err == nil {
		t.Fatal("expected a failure")
	}
	var unavailable *models.ToolUnavailableError
	if !errors.As(err, &unavailable) || unavailable.Reason != emailReasonAuth {
		t.Fatalf("a refused sign-in is a fixed, terminal error, got %v", err)
	}
	for _, s := range []string{testPassword, "robot", "535", "5.7.8"} {
		if strings.Contains(err.Error(), s) {
			t.Errorf("error %q holds %q", err, s)
		}
	}
	if f.sessions != 1 {
		t.Errorf("a refused sign-in was retried: %d sessions", f.sessions)
	}
}

// S5: a line break in the text cannot start a header.
func TestEmailNotifier_NoHeaderInjection(t *testing.T) {
	f := newFakeSMTP(t, true, false)
	n := newTestNotifier(t, f, models.EmailSecurityTLS)
	if err := n.Send(context.Background(), "Hello\r\nBcc: evil@example.com\r\n\r\nbody"); err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(f.data))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get("Bcc") != "" {
		t.Fatal("the text started a header")
	}
	if strings.ContainsAny(msg.Header.Get("Subject"), "\r\n") {
		t.Fatal("line break in subject")
	}
}

func TestBuildEmail_LongLinesAndNonASCII(t *testing.T) {
	body := strings.Repeat("word ", 1000) + "\n" + "café ☕"
	raw := string(buildEmail("a@example.com", "b@example.com", "Résumé of the day\n"+body, time.Unix(0, 0).UTC()))
	for _, line := range strings.Split(raw, "\r\n") {
		if len(line) > 998 {
			t.Fatalf("line of %d bytes", len(line))
		}
	}
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || !strings.Contains(subject, "Résumé") {
		t.Fatalf("subject %q (%v)", subject, err)
	}
}

func TestEmailSubject(t *testing.T) {
	cases := map[string]string{
		"":                           "Notification",
		"\n\n  # Heading line\nbody": "Notification: Heading line",
		"a\x00b\x1b[31mred":          "Notification: ab[31mred",
	}
	for in, want := range cases {
		if got := emailSubject(in); got != want {
			t.Errorf("emailSubject(%q) = %q, want %q", in, got, want)
		}
	}
	if got := emailSubject(strings.Repeat("x", 500)); len([]rune(got)) > len("Notification: ")+emailMaxSubject+1 {
		t.Errorf("subject not bounded: %d", len(got))
	}
}

func TestEmailNotifier_RefusesBigAndEmptyMessagesBeforeConnecting(t *testing.T) {
	f := newFakeSMTP(t, true, false)
	dials := 0
	n := newTestNotifier(t, f, models.EmailSecurityTLS)
	n.dial = f.dial(&dials)
	for msg, want := range map[string]string{strings.Repeat("x", emailMaxBody+1): emailReasonTooLarge, " \n\t": emailReasonEmpty} {
		if err := n.Send(context.Background(), msg); err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	if dials != 0 {
		t.Fatalf("dialled %d times", dials)
	}
}

// S7: a host the egress allow-list does not name is never dialled.
func TestEmailNotifier_AHostOffTheAllowListIsNeverDialled(t *testing.T) {
	f := newFakeSMTP(t, true, false)
	dials := 0
	n := NewEmailNotifier(t.Name(), testSettings(models.EmailSecurityTLS), testPassword, f.dial(&dials), func(string) bool { return false })
	err := n.Send(context.Background(), "hello there")
	var unavailable *models.ToolUnavailableError
	if !errors.As(err, &unavailable) || dials != 0 {
		t.Fatalf("err = %v, dials = %d", err, dials)
	}
}

// S6: the limit holds across a rebuild, because connectors are rebuilt on every settings change.
func TestEmailNotifier_LimitSurvivesARebuild(t *testing.T) {
	f := newFakeSMTP(t, true, false)
	now := time.Now()
	emailClock = func() time.Time { return now }
	t.Cleanup(func() { emailClock = time.Now })
	name := t.Name()
	emailSent.Lock()
	delete(emailSent.at, name)
	emailSent.Unlock()

	for i := 0; i < emailPerHour; i++ {
		if err := newTestNotifier(t, f, models.EmailSecurityTLS).Send(context.Background(), "hello there"); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	err := newTestNotifier(t, f, models.EmailSecurityTLS).Send(context.Background(), "hello there")
	if err == nil || err.Error() != emailReasonLimit {
		t.Fatalf("send over the limit: %v", err)
	}
	now = now.Add(61 * time.Minute)
	if err := newTestNotifier(t, f, models.EmailSecurityTLS).Send(context.Background(), "hello there"); err != nil {
		t.Fatalf("after the hour: %v", err)
	}
}

func TestEmailNotifier_CancellingStopsAHungServer(t *testing.T) {
	f := newFakeSMTP(t, true, false)
	f.mu.Lock()
	f.hang = true
	f.mu.Unlock()
	n := newTestNotifier(t, f, models.EmailSecurityTLS)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := n.Send(ctx, "hello there")
	if err == nil {
		t.Fatal("expected a failure")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
}

func TestEmailFactory(t *testing.T) {
	factory, ok := tools.GetConnectorFactory(models.ConnectorTypeEmail)
	if !ok {
		t.Fatal("email factory not registered")
	}
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeEmail, Enabled: true, Settings: map[string]string{
		"host": "smtp.example.com", "security": "tls", "username": "robot@example.com", "from": "robot@example.com", "to": "owner@example.com"}}
	secrets := mapSecrets(map[string]string{"connector:mail": testPassword})
	if c, ok := factory("mail", cfg, secrets, nil); ok || c != nil {
		t.Fatal("built without a network")
	}
	nw := tools.NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return models.NetworkGuardrailsConfig{} }, nil)
	if _, ok := factory("mail", cfg, mapSecrets(nil), nw); ok {
		t.Fatal("built without a password")
	}
	bad := cfg
	bad.Settings = map[string]string{"host": "smtp.example.com", "security": "plain"}
	if _, ok := factory("mail", bad, secrets, nw); ok {
		t.Fatal("built from invalid settings")
	}
	conn, ok := factory("mail", cfg, secrets, nw)
	if !ok || conn == nil {
		t.Fatal("not built")
	}
	t.Cleanup(func() { tools.UnregisterExactSecret(tools.ConnectorSecretOwner("mail")) })
	if got := tools.RedactForRecording("535 bad " + testPassword); strings.Contains(got, testPassword) {
		t.Fatalf("the connector's password is not scrubbed: %q", got)
	}
}

func mapSecrets(m map[string]string) *mocks.MockSecretsStore {
	return &mocks.MockSecretsStore{GetSecretFunc: func(category, name string) string { return m[category+":"+name] }}
}

// A timeout or a dropped link after the body was sent may have been delivered anyway: a retry would send it twice.
// A 4xx reply to the end of the data is a definite refusal and stays retryable.
func TestEmailNotifier_ATimeoutAfterTheBodyIsNotRetried(t *testing.T) {
	e := &EmailNotifier{}
	for _, tc := range []struct {
		name      string
		err       error
		transient bool
	}{
		{"timeout", &net.DNSError{IsTimeout: true}, false},
		{"dropped link", errors.New("connection reset"), false},
		{"4xx reply", &textproto.Error{Code: 451}, true},
	} {
		err := e.afterBody(context.Background(), tc.err)
		var f *emailFailure
		if !errors.As(err, &f) {
			t.Fatalf("%s: want a fixed failure, got %v", tc.name, err)
		}
		if f.transient != tc.transient {
			t.Errorf("%s: transient = %v, want %v", tc.name, f.transient, tc.transient)
		}
	}
}
