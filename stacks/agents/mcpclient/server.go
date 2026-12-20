// Package mcpclient is a general MCP client for tools (ADR-0069): it connects to the servers the owner listed over Streamable HTTP, falling back to the
// old HTTP+SSE transport as the specification asks, keeps the tools each one offers in a cache, and calls one by name. It carries no sign-in of its own
// beyond a bearer token or one header, which it is handed already opened, and it dials only through the HTTP client it is given (stacksdk.HTTP).
package mcpclient

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"llm-proxy-stacks/agents/certpin"
)

// Trust says whether the owner approves each call of a server's tools.
type Trust string

// The two trust settings. Ask is the default: an unknown value reads as Ask, never as Allow.
const (
	TrustAsk   Trust = "ask"
	TrustAllow Trust = "allow"
)

// AuthKind is how a server is signed in to. OAuth is not offered yet; a new kind is added here and in Auth.Validate.
type AuthKind string

// The ways to sign in.
const (
	AuthNone   AuthKind = "none"
	AuthBearer AuthKind = "bearer" // Authorization: Bearer <value>
	AuthHeader AuthKind = "header" // one named header with the value
	AuthBasic  AuthKind = "basic"  // Authorization: Basic <user:password, encoded>; the sealed value is typed as user:password
	// AuthQuery sends the value as one named query parameter (Plex, older Pi-hole). It puts a key in a URL, so only an HTTP source offers it: the
	// address saved never holds it, the request adds it, and every failure of a read is a fixed phrase (ADR-0114).
	AuthQuery AuthKind = "query"
	// AuthExchange trades the sealed key for a short-lived token at a fixed path of the same host, and every read then sends
	// Authorization: Bearer <token> (Garmin's Personal API, ADR-0146). The token lives in the reader's memory only. Only an HTTP source offers it.
	AuthExchange AuthKind = "exchange"
	// AuthSteps signs in by the source's own steps (ADR-0149): requests the owner wrote or a preset filled in, such as an app's email and password
	// login and the token trades after it. The steps and their plain values live on the source; the sealed value is the owner's named secrets as
	// one JSON object. Only an HTTP source offers it.
	AuthSteps AuthKind = "steps"
)

// Auth is a server's sign-in. Sealed is the value encrypted with the vault (the stack never stores it in the clear); it is never sent to the screen.
type Auth struct {
	Kind AuthKind `json:"kind"`
	// Header is the name of the header (kind header) or of the query parameter (kind query); empty for every other kind.
	Header string `json:"header,omitempty"`
	Sealed string `json:"sealed,omitempty"`
	// TokenPath and Scheme belong to the exchange sign-in only: the path under the base address the key is sent to (POST, no body), and the word
	// before the key in that request's Authorization header (Authorization: <Scheme> <key>).
	TokenPath string `json:"token_path,omitempty"`
	Scheme    string `json:"scheme,omitempty"`
}

// Server is one MCP server the owner listed, as the stack's settings keep it.
type Server struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
	Trust   Trust  `json:"trust,omitempty"`
	Auth    Auth   `json:"auth,omitzero"`
	CACert  string `json:"ca_cert,omitempty"`
	// CertPEM is the one certificate an https server must present (certpin, ADR-0111): public text, kept beside the address. It replaces the
	// chain and the name check for this server, so it cannot be set together with CACert.
	CertPEM       string   `json:"cert_pem,omitempty"`
	DisabledTools []string `json:"disabled_tools,omitempty"`
	// PanelTools are the tools of a server set to Ask that panels may read without asking (ADR-0099). A chat still asks before each call;
	// on a server set to Allow the list changes nothing.
	PanelTools []string `json:"panel_tools,omitempty"`
	// Reads are the tool calls the owner fixed for scripts to read (ADR-0154); only on a server set to Allow.
	Reads []SavedRead `json:"reads,omitempty"`
}

// The bounds on what a server entry may hold.
const (
	maxNameLen        = 24
	maxURLLen         = 2048
	maxPathLen        = 4096
	maxDisabledTools  = 256
	maxToolNameLen    = 128
	maxHeaderNameLen  = 64
	maxParamNameLen   = 40
	toolNamePrefix    = "mcp__"
	toolNameSeparator = "__"
	hashLen           = 6
)

var (
	namePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)
	headerPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
	paramPattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,39}$`)
	schemePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,31}$`)
	// headersOwned are the headers the client sets itself; a server entry may not override one.
	headersOwned = []string{"host", "content-length", "content-type", "accept", "mcp-session-id", "mcp-protocol-version", "transfer-encoding", "connection", "upgrade", "cookie", "origin", "last-event-id"}
)

// ErrInvalid marks a server entry that cannot be used; its message says what to change.
var ErrInvalid = errors.New("invalid MCP server")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Normalize returns the entry with the defaults filled in: Ask when no trust is set (or an unknown one), no sign-in when none is set.
func (s Server) Normalize() Server {
	s.CertPEM = certpin.Canonical(s.CertPEM)
	if s.Trust != TrustAllow {
		s.Trust = TrustAsk
	}
	if s.Auth.Kind == "" {
		s.Auth.Kind = AuthNone
	}
	return s
}

// Validate refuses an entry that cannot be used, in words that name the field to change.
func (s Server) Validate() error {
	if !namePattern.MatchString(s.Name) {
		return invalid("the name must be lower-case letters, digits and hyphens, start with a letter and be at most %d characters", maxNameLen)
	}
	if err := validateURL(s.URL); err != nil {
		return err
	}
	if s.Trust != "" && s.Trust != TrustAsk && s.Trust != TrustAllow {
		return invalid("trust must be %q or %q", TrustAsk, TrustAllow)
	}
	if s.Auth.Kind == AuthExchange {
		return invalid("an MCP server signs in with a bearer token or a named header; a key traded for a token is for HTTP sources")
	}
	if s.Auth.Kind == AuthQuery {
		return invalid("an MCP server's key goes in a header: a key in the address would be printed by any error or log line that shows the address")
	}
	if s.Auth.Kind == AuthSteps {
		return invalid("an MCP server signs in with a bearer token or a named header; sign-in steps are for HTTP sources")
	}
	if err := s.Auth.Validate(); err != nil {
		return err
	}
	return s.validateLimits()
}

// validateLimits holds the certificate authority path and the list of tools switched off to their bounds.
func (s Server) validateLimits() error {
	if err := s.validateCertificate(); err != nil {
		return err
	}
	if len(s.CACert) > maxPathLen || (s.CACert != "" && !strings.HasPrefix(s.CACert, "/")) {
		return invalid("the certificate authority file must be an absolute path")
	}
	if err := validToolNames(s.DisabledTools, "switched off"); err != nil {
		return err
	}
	if err := validToolNames(s.PanelTools, "read by panels"); err != nil {
		return err
	}
	return s.validateReads()
}

// validateCertificate checks the pinned certificate: PEM text that holds only a certificate, on an https address, and not beside an authority file (the
// pin replaces the chain, so the two cannot both say who to trust).
func (s Server) validateCertificate() error {
	if s.CertPEM == "" {
		return nil
	}
	if !strings.HasPrefix(strings.ToLower(s.URL), "https://") {
		return invalid("a trusted certificate belongs to an https address")
	}
	if s.CACert != "" {
		return invalid("a trusted certificate and a certificate authority file are two ways to say who to trust: set one")
	}
	if _, err := certpin.Parse(s.CertPEM, time.Time{}); err != nil {
		return invalid("%s", certpin.Words(err))
	}
	return nil
}

// validToolNames holds one list of a server's tool names to its bounds; what says what the list is for, in the refusal.
func validToolNames(names []string, what string) error {
	if len(names) > maxDisabledTools {
		return invalid("at most %d tools can be %s", maxDisabledTools, what)
	}
	for _, t := range names {
		if t == "" || len(t) > maxToolNameLen {
			return invalid("a tool %s needs a name of at most %d characters", what, maxToolNameLen)
		}
	}
	return nil
}

func validateURL(raw string) error {
	if raw == "" || len(raw) > maxURLLen {
		return invalid("the address is required and at most %d characters", maxURLLen)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return invalid("the address must be an http or https URL with a host")
	}
	if u.User != nil {
		return invalid("the address must not hold a user name or password; use the sign-in setting")
	}
	if u.Fragment != "" {
		return invalid("the address must not hold a fragment")
	}
	return nil
}

// Validate checks the sign-in kind and, for a named header, that the name is one a client may set.
func (a Auth) Validate() error {
	if a.Kind != AuthExchange && (a.TokenPath != "" || a.Scheme != "") {
		return invalid("a token path and a scheme only go with the %q sign-in", AuthExchange)
	}
	switch a.Kind {
	case "", AuthNone, AuthBearer, AuthBasic:
		if a.Header != "" {
			return invalid("a header name only goes with the %q sign-in", AuthHeader)
		}
	case AuthHeader, AuthQuery:
		return a.validateNamed()
	case AuthExchange:
		return a.validateExchange()
	case AuthSteps:
		if a.Header != "" {
			return invalid("a header name does not go with the %q sign-in: its steps name the headers", AuthSteps)
		}
	default:
		return invalid("the sign-in must be %q, %q, %q, %q, %q, %q or %q", AuthNone, AuthBearer, AuthBasic, AuthHeader, AuthQuery, AuthExchange, AuthSteps)
	}
	return nil
}

// validateNamed checks the name of the header (kind header) or of the query parameter (kind query) the value goes in.
func (a Auth) validateNamed() error {
	if a.Kind == AuthQuery {
		if !paramPattern.MatchString(a.Header) {
			return invalid("the query parameter's name must start with a letter, hold letters, digits, - _ or ., and be at most %d characters", maxParamNameLen)
		}
		return nil
	}
	if !headerPattern.MatchString(a.Header) || slices.Contains(headersOwned, strings.ToLower(a.Header)) {
		return invalid("the header name must be letters, digits and hyphens, at most %d characters, and not one the client sets itself", maxHeaderNameLen)
	}
	return nil
}

// validateExchange checks the exchange sign-in's own parts. The token path is checked again against the base address by the source (same host).
func (a Auth) validateExchange() error {
	switch {
	case a.Header != "":
		return invalid("a header name does not go with the %q sign-in", AuthExchange)
	case !schemePattern.MatchString(a.Scheme):
		return invalid("the scheme is the word the service wants before the key, such as ApiKey: letters, digits and hyphens, at most 32")
	case a.TokenPath == "" || len(a.TokenPath) > maxPathLen || !strings.HasPrefix(a.TokenPath, "/") || strings.HasPrefix(a.TokenPath, "//") ||
		strings.ContainsAny(a.TokenPath, " \t\r\n#\\?{}"):
		return invalid("the token path starts with one /, such as /oauth/token, and holds no query, spaces or braces")
	}
	return nil
}

// QueryParam is the name of the query parameter that carries the key, or "" when the sign-in is not a key in the query.
func (a Auth) QueryParam() string {
	if a.Kind == AuthQuery {
		return a.Header
	}
	return ""
}

// Headers returns the request headers for an opened secret. An empty secret on a kind that needs one is an error: a half-set sign-in never goes out as none.
func (a Auth) Headers(secret string) (map[string]string, error) {
	switch a.Kind {
	case "", AuthNone:
		return nil, nil
	case AuthBearer, AuthExchange:
		// For the exchange sign-in the value handed here is the token the key was traded for, never the key itself.
		if secret == "" {
			return nil, invalid("the bearer token is missing")
		}
		return map[string]string{"Authorization": "Bearer " + secret}, nil
	case AuthBasic:
		// RFC 7617: the user id holds no colon, so the first one splits user from password; the password may hold any.
		if user, _, ok := strings.Cut(secret, ":"); !ok || user == "" {
			return nil, invalid("the basic sign-in must be typed as user:password")
		}
		return map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(secret))}, nil
	case AuthHeader:
		if secret == "" {
			return nil, invalid("the header value is missing")
		}
		return map[string]string{a.Header: secret}, nil
	case AuthQuery:
		// No header: the request adds the key to its query. An empty key is still refused here, so a half-set sign-in never goes out as none.
		if secret == "" {
			return nil, invalid("the key is missing")
		}
		return nil, nil
	}
	return nil, invalid("the sign-in kind is unknown")
}

// NeedsSecret reports whether the sign-in kind carries a value.
func (a Auth) NeedsSecret() bool {
	return a.Kind == AuthBearer || a.Kind == AuthBasic || a.Kind == AuthHeader || a.Kind == AuthQuery || a.Kind == AuthExchange || a.Kind == AuthSteps
}

// sameConnection reports whether two entries open the same connection: when it is true a change between them needs no reconnect.
func (s Server) sameConnection(o Server) bool {
	return s.URL == o.URL && s.Auth == o.Auth && s.CACert == o.CACert && s.CertPEM == o.CertPEM && s.Enabled == o.Enabled
}

// IsToolName says name is shaped like a server tool's offered name (never a guide's, which has its own prefix).
func IsToolName(name string) bool { return strings.HasPrefix(name, toolNamePrefix) }

// ToolName is the name the model sees for one tool of one server: mcp__<server>__<tool>, at most limit characters. A tool name with characters the
// model's interface refuses, or one that makes the name too long, is cleaned and gets a short hash of the original so two different tools never
// share a name.
func ToolName(server, tool string, limit int) string {
	clean := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			return r
		}
		return '_'
	}, tool)
	prefix := toolNamePrefix + server + toolNameSeparator
	name := prefix + clean
	if clean == tool && len(name) <= limit {
		return name
	}
	sum := sha256.Sum256([]byte(tool))
	suffix := "_" + hex.EncodeToString(sum[:])[:hashLen]
	if room := limit - len(prefix) - len(suffix); len(clean) > room {
		clean = clean[:max(room, 0)]
	}
	return prefix + clean + suffix
}
