package notifiers

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"time"

	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// EmailNotifier sends one plain-text message to the owner's own address through the owner's SMTP account. It is send
// only: nothing is read, and there is no way for a message to choose who receives it. Every error it returns is a fixed
// sentence: a mail server's reply can quote the password, so no reply text is ever passed on.
type EmailNotifier struct {
	name     string
	settings models.EmailSettings
	password string
	dial     func(ctx context.Context, network, addr string) (net.Conn, error)
	allowed  func(host string) bool // the egress allow-list; nil allows every host
	rootCAs  *x509.CertPool         // nil means the system roots; only tests set it
}

// Fixed reasons. A failed send shows one of these and nothing the server said.
const (
	emailReasonRefusedHost = "email: this mail server is not on the egress allow-list"
	emailReasonConnect     = "email: could not connect to the mail server"
	emailReasonTimeout     = "email: the mail server took too long to answer"
	emailReasonCert        = "email: the mail server's certificate could not be verified; nothing was sent"
	emailReasonNoTLS       = "email: the mail server does not offer encryption; nothing was sent"
	emailReasonAuth        = "email: the mail server refused the sign-in; check the username and password"
	emailReasonRejected    = "email: the mail server refused the message"
	emailReasonLimit       = "email: the sending limit was reached; try again later"
	emailReasonTooLarge    = "email: the message is too large to send"
	emailReasonEmpty       = "email: there is nothing to send"
	emailReasonConfig      = "email connector not fully configured"
)

const (
	emailSessionTimeout = 45 * time.Second
	emailRetryWait      = 2 * time.Second
)

// emailFailure is a send that failed with a fixed reason. A transient one (the connection, a 4xx reply) is tried once more.
type emailFailure struct {
	reason    string
	transient bool
}

func (e *emailFailure) Error() string { return e.reason }

// EmailReason is the sentence to show for a failed send. It is one of the fixed reasons above, or a generic line; the text
// of any other error (which a mail server's reply could have shaped) is never returned.
func EmailReason(err error) string {
	var f *emailFailure
	var unavailable *models.ToolUnavailableError
	switch {
	case errors.As(err, &f):
		return f.reason
	case errors.As(err, &unavailable):
		return unavailable.Reason
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return emailReasonTimeout
	}
	return "email: the message could not be sent"
}

// NewEmailNotifier builds the notifier. dial is the guarded dial (NetworkTools.DialContext); allowed may be nil.
func NewEmailNotifier(name string, s models.EmailSettings, password string, dial func(context.Context, string, string) (net.Conn, error), allowed func(string) bool) *EmailNotifier {
	return &EmailNotifier{name: name, settings: s, password: password, dial: dial, allowed: allowed}
}

func (e *EmailNotifier) Name() string { return "Email" }

// SendPlain is Send: the body is plain text already.
func (e *EmailNotifier) SendPlain(ctx context.Context, message string) error {
	return e.Send(ctx, message)
}

// Send mails message to the configured recipient.
func (e *EmailNotifier) Send(ctx context.Context, message string) error {
	if e.password == "" || e.dial == nil || e.settings.Host == "" {
		return errors.New(emailReasonConfig)
	}
	err := e.sendChecked(ctx, message)
	result := "sent"
	if err != nil {
		result = err.Error()
	}
	// One line per send: which connector, how big, how it ended. Never the text, the subject or an address.
	logging.Info("email send", "connector", e.name, "bytes", len(message), "result", result)
	return err
}

func (e *EmailNotifier) sendChecked(ctx context.Context, message string) error {
	switch {
	case len(message) > emailMaxBody:
		return &emailFailure{reason: emailReasonTooLarge}
	case len([]rune(message)) == 0 || cleanHeaderValue(message) == "":
		return &emailFailure{reason: emailReasonEmpty}
	case e.allowed != nil && !e.allowed(e.settings.Host):
		return &models.ToolUnavailableError{Reason: emailReasonRefusedHost}
	case !emailAllow(e.name):
		return &emailFailure{reason: emailReasonLimit}
	}
	msg := buildEmail(e.settings.From, e.settings.To, message, time.Now())
	err := e.deliver(ctx, msg)
	var f *emailFailure
	if errors.As(err, &f) && f.transient {
		select {
		case <-ctx.Done():
			return err
		case <-time.After(emailRetryWait):
		}
		err = e.deliver(ctx, msg)
	}
	return err
}

// deliver runs one SMTP session. The connection is closed on every path, a deadline bounds it, and cancelling ctx closes
// it, because net/smtp takes no context.
func (e *EmailNotifier) deliver(ctx context.Context, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, emailSessionTimeout)
	defer cancel()

	addr := net.JoinHostPort(e.settings.Host, strconv.Itoa(e.settings.Port))
	raw, err := e.dial(ctx, "tcp", addr)
	if err != nil {
		return e.classify(ctx, err, emailReasonConnect)
	}
	defer raw.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = raw.SetDeadline(dl)
	}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = raw.Close()
		case <-stop:
		}
	}()

	client, err := e.open(ctx, raw)
	if err != nil {
		return e.classify(ctx, err, emailReasonConnect)
	}
	defer client.Close()
	return e.transact(ctx, client, msg)
}

// open returns an SMTP client on an encrypted connection: implicit TLS, or STARTTLS that the server must offer. The
// certificate is always verified against the host name.
func (e *EmailNotifier) open(ctx context.Context, raw net.Conn) (*smtp.Client, error) {
	cfg := &tls.Config{ServerName: e.settings.Host, MinVersion: tls.VersionTLS12, RootCAs: e.rootCAs}
	if e.settings.Security == models.EmailSecurityTLS {
		conn := tls.Client(raw, cfg)
		if err := conn.HandshakeContext(ctx); err != nil {
			return nil, err
		}
		// A *tls.Conn goes to NewClient as it is: that is how the client knows the link is encrypted.
		return smtp.NewClient(conn, e.settings.Host)
	}
	client, err := smtp.NewClient(raw, e.settings.Host)
	if err != nil {
		return nil, err
	}
	if ok, _ := client.Extension("STARTTLS"); !ok {
		client.Close()
		return nil, &emailFailure{reason: emailReasonNoTLS}
	}
	if err := client.StartTLS(cfg); err != nil {
		client.Close()
		return nil, err
	}
	return client, nil
}

func (e *EmailNotifier) transact(ctx context.Context, c *smtp.Client, msg []byte) error {
	if ok, _ := c.Extension("AUTH"); !ok {
		return &models.ToolUnavailableError{Reason: emailReasonAuth}
	}
	if err := c.Auth(smtp.PlainAuth("", e.settings.Username, e.password, e.settings.Host)); err != nil {
		return &models.ToolUnavailableError{Reason: emailReasonAuth}
	}
	steps := []func() error{
		func() error { return c.Mail(e.settings.From) },
		func() error { return c.Rcpt(e.settings.To) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return e.classify(ctx, err, emailReasonRejected)
		}
	}
	w, err := c.Data()
	if err != nil {
		return e.classify(ctx, err, emailReasonRejected)
	}
	if _, err := w.Write(msg); err != nil {
		return e.afterBody(ctx, err)
	}
	if err := w.Close(); err != nil {
		return e.afterBody(ctx, err)
	}
	_ = c.Quit()
	return nil
}

// afterBody classifies an error once the body has started to go out. A timeout or a dropped link may mean the server
// kept the message and only its answer was lost, so it is not retried: a retry could deliver it twice. A 4xx reply is a
// definite refusal and stays retryable.
func (e *EmailNotifier) afterBody(ctx context.Context, err error) error {
	var proto *textproto.Error
	if errors.As(err, &proto) {
		return e.classify(ctx, err, emailReasonRejected)
	}
	err = e.classify(ctx, err, emailReasonConnect)
	var f *emailFailure
	if errors.As(err, &f) {
		f.transient = false
	}
	return err
}

// classify turns a library error into a fixed failure. The library's text is read for its kind and dropped.
func (e *EmailNotifier) classify(ctx context.Context, err error, fallback string) error {
	var f *emailFailure
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var host x509.HostnameError
	var proto *textproto.Error
	var netErr net.Error
	switch {
	case errors.As(err, &f):
		return f
	case errors.As(err, &unknown), errors.As(err, &invalid), errors.As(err, &host):
		return &emailFailure{reason: emailReasonCert}
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return &emailFailure{reason: emailReasonTimeout, transient: true}
	case errors.As(err, &proto):
		return &emailFailure{reason: fallback, transient: proto.Code >= 400 && proto.Code < 500}
	case errors.Is(ctx.Err(), context.Canceled):
		return ctx.Err()
	}
	return &emailFailure{reason: fallback, transient: fallback == emailReasonConnect}
}

func init() {
	tools.RegisterConnectorFactory(models.ConnectorTypeEmail, func(
		name string,
		cfg models.ConnectorConfig,
		secrets models.SecretsStore,
		network *tools.NetworkTools,
	) (tools.Connector, bool) {
		password := secrets.GetSecret("connector", name)
		settings, err := models.ParseEmailSettings(cfg.Settings)
		if password == "" || err != nil || network == nil {
			return nil, false
		}
		// A password the owner chose has no shape a pattern can find: register it so a recording, a log or an error
		// that quotes it is scrubbed by exact match.
		tools.RegisterExactSecret(tools.ConnectorSecretOwner(name), password)
		return NewEmailNotifier(name, settings, password, network.DialContext(), network.EgressAllows), true
	})
}
