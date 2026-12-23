// Package sources is the Agents stack's HTTP sources (plan sources-and-panels, services-and-panel-fixes; ADR-0098): a service the owner
// saved — one base address and one sign-in — and its named reads, each a path under the base read with one GET through the core's guard,
// and the values picked out of its answer. Each source is one tool whose only argument is the name of a saved read, so the model chooses
// which read and cannot steer where the key goes: the address, the paths, the sign-in and the values are the owner's, saved with the
// passphrase.
package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"llm-proxy-stacks/agents/certpin"
	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/pick"
	"llm-proxy-stacks/agents/units"
	"llm-proxy-stacks/sdk"
)

// The bounds on a source and on what a read keeps.
const (
	MaxSources  = 32
	maxNameLen  = 24
	maxAboutLen = 200
	maxURLLen   = 2048
	MaxFields   = 16
	// MaxReads bounds the reads of one source.
	MaxReads     = 16
	maxPathLen   = 1024
	maxLabelLen  = 60
	maxUnitLen   = 16
	maxBodyBytes = 1 << 20
	// maxRawBytes bounds the answer handed on whole when a source names no fields.
	maxRawBytes = 64 * 1024
	// MinEvery is how long a reading is reused: a source is read at most this often, however many panels and chats ask.
	MinEvery = 30 * time.Second
	// readTimeout bounds one read.
	readTimeout = 15 * time.Second
	// retryPause is how long a read waits before its one more try after a blip.
	retryPause = 400 * time.Millisecond
	// ToolPrefix starts every source's tool name.
	ToolPrefix = "source__"
	// ReadArg is the tool's one argument: the name of a saved read.
	ReadArg = "read"
)

// ErrInvalid starts every refusal of an entry.
var ErrInvalid = errors.New("the source is not valid")

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)

// secretQueryNames are the query parameters that carry a key. A key in the address is refused: an error or a log line that prints the
// address would print the key (learnings/platform.md, 2026-11-28), so a key goes in a header, sealed (owner decision P5).
var secretQueryNames = []string{"key", "apikey", "api_key", "api-key", "token", "access_token", "auth", "secret", "password", "pass", "sig", "signature", "appid"}

// Field is one value picked out of a source's answer: what to call it, where it is, and the unit the service sends it in. A duration unit
// (ticks, ms, s, min, h, d) or a size unit (B, KB, MB, GB, TB) is read into seconds or bytes, and a card draws it as 1h 29m or 4.7 GB
// (package units, ADR-0109); any other unit is only a label.
type Field struct {
	Label string `json:"label"`
	Path  string `json:"path"`
	Unit  string `json:"unit,omitempty"`
}

// Read is one named request of a source: a path (with its query, if any) under the source's base address, what it answers, and the values
// picked out of its answer. With no values the whole answer is read.
type Read struct {
	Name string `json:"name"`
	// From names another read of this source whose picked values fill the {label} places in Path (ADR-0110); empty for an ordinary read.
	From  string `json:"from,omitempty"`
	Path  string `json:"path"`
	About string `json:"about,omitempty"`
	// Method is GET (empty) or POST. A POST sends Body, fixed by the owner when the read was saved (ADR-0115): a query the service takes only in
	// a body, such as GraphQL or a search. It is a read, not an action: the model still chooses only which read.
	Method string  `json:"method,omitempty"`
	Body   string  `json:"body,omitempty"`
	Fields []Field `json:"fields,omitempty"`
}

// Source is one saved service: its base address, its sign-in (none, bearer, one named header; the value sealed by the vault) and its reads.
type Source struct {
	Name    string         `json:"name"`
	About   string         `json:"about,omitempty"`
	URL     string         `json:"url"`
	Enabled bool           `json:"enabled"`
	Auth    mcpclient.Auth `json:"auth,omitzero"`
	// SignIn is the sign-in steps of a source whose Auth.Kind is steps (ADR-0149, steps.go); nil for any other.
	SignIn *SignIn `json:"sign_in,omitempty"`
	// CertPEM is the one certificate an https service must present (cert.go); empty trusts the certificates the system trusts.
	CertPEM string `json:"cert_pem,omitempty"`
	Reads   []Read `json:"reads,omitempty"`
	// Every is, in seconds, the least time between two requests for one read (0 is MinEvery): a cloud service whose data changes a few times an
	// hour is not asked every 30 s however many cards show it (ADR-0146).
	Every int `json:"every,omitempty"`
	// PanelsOnly keeps the source off the chat: no source__ tool is offered or run for a chat, and only panels and Test read it (ADR-0146).
	PanelsOnly bool `json:"panels_only,omitempty"`
	// Category is the heading the screen lists the source under, one of Categories; empty is listed with Other.
	Category string `json:"category,omitempty"`
}

// Categories are the headings the screen groups sources under, in the order it shows them. Fixed words, so a heading is never text typed in.
var Categories = []string{"health", "media", "home", "network", "other"}

// MaxEvery is the longest floor a source may set between two requests for one read.
const MaxEvery = 24 * 60 * 60

// Floor is how long a reading of s is reused.
func (s Source) Floor() time.Duration {
	return max(MinEvery, time.Duration(s.Every)*time.Second)
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Normalize trims what the owner typed.
func (s Source) Normalize() Source {
	s.Name = strings.TrimSpace(s.Name)
	s.About = strings.Join(strings.Fields(s.About), " ")
	s.URL = strings.TrimSpace(s.URL)
	s.CertPEM = strings.TrimSpace(s.CertPEM)
	s.CertPEM = certpin.Canonical(s.CertPEM) // a chain pasted whole keeps the service's own certificate
	reads := make([]Read, len(s.Reads))
	for i, r := range s.Reads {
		r.Name = strings.TrimSpace(r.Name)
		r.From = strings.TrimSpace(r.From)
		r.Path = strings.TrimSpace(r.Path)
		r.About = strings.Join(strings.Fields(r.About), " ")
		r.Method = strings.ToUpper(strings.TrimSpace(r.Method))
		if r.Method == http.MethodGet {
			r.Method = ""
		}
		r.Body = strings.TrimSpace(r.Body)
		fields := make([]Field, len(r.Fields))
		for j, f := range r.Fields {
			fields[j] = Field{Label: strings.TrimSpace(f.Label), Path: strings.TrimSpace(f.Path), Unit: strings.TrimSpace(f.Unit)}
		}
		r.Fields = fields
		reads[i] = r
	}
	s.Reads = reads
	return s
}

// Validate checks every part of an entry.
func (s Source) Validate() error {
	base, err := s.validateService()
	if err != nil {
		return err
	}
	if err := validateReads(base, s.Reads); err != nil {
		return err
	}
	if err := s.validateSignIn(base); err != nil {
		return err
	}
	return s.checkKeyParam()
}

// checkKeyParam refuses a read that already names the parameter a key in the query goes in: the request would send it twice, once as the owner
// typed it in the clear.
func (s Source) checkKeyParam() error {
	param := s.Auth.QueryParam()
	if param == "" {
		return nil
	}
	for _, r := range s.Reads {
		u, err := url.Parse(probePath(r.Path))
		if err != nil {
			continue
		}
		for name := range u.Query() {
			if strings.EqualFold(name, param) {
				return invalid("the read %q names %q in its path, which is where the sign-in puts the key: take it out of the path", r.Name, param)
			}
		}
	}
	return nil
}

// ValidateService checks the parts of an entry that reach the service (name, base address, sign-in), not its reads: enough to look for its
// API description before any read is added.
func (s Source) ValidateService() error {
	_, err := s.validateService()
	return err
}

func (s Source) validateService() (*url.URL, error) {
	if !namePattern.MatchString(s.Name) {
		return nil, invalid("the name must be lower-case letters, digits and hyphens, start with a letter and be at most %d characters", maxNameLen)
	}
	if utf8.RuneCountInString(s.About) > maxAboutLen {
		return nil, invalid("what it answers must be at most %d characters", maxAboutLen)
	}
	base, err := validateBase(s.URL)
	if err != nil {
		return nil, err
	}
	if err := s.Auth.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, strings.TrimPrefix(err.Error(), mcpclient.ErrInvalid.Error()+": "))
	}
	if err := s.validateUse(base); err != nil {
		return nil, err
	}
	if s.CertPEM != "" {
		if base.Scheme != "https" {
			return nil, invalid("a trusted certificate belongs to an https address")
		}
		if _, err := certpin.Parse(s.CertPEM, time.Time{}); err != nil {
			return nil, invalid("%s", certpin.Words(err))
		}
	}
	return base, nil
}

// validateUse checks the parts ADR-0146 added (an exchange sign-in's token path stays on the base's scheme and host, and the floor is in bounds)
// and that the category is a known one.
func (s Source) validateUse(base *url.URL) error {
	if s.Auth.Kind == mcpclient.AuthExchange {
		if _, err := joinPath(base, s.Auth.TokenPath); err != nil {
			return invalid("the token path must stay on the source's address")
		}
	}
	if s.Every != 0 && (s.Every < int(MinEvery/time.Second) || s.Every > MaxEvery) {
		return invalid("the least time between reads is from %d seconds to a day", int(MinEvery/time.Second))
	}
	if s.Category != "" && !slices.Contains(Categories, s.Category) {
		return invalid("the category is one of %s", strings.Join(Categories, ", "))
	}
	return nil
}

// validateBase checks the service's base address: http or https, a host, no user, query or fragment (a query belongs to a read).
func validateBase(raw string) (*url.URL, error) {
	if raw == "" || len(raw) > maxURLLen {
		return nil, invalid("the address is required and at most %d characters", maxURLLen)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, invalid("the address must be an http or https URL with a host")
	}
	if u.User != nil {
		return nil, invalid("the address must not hold a user name or password; use the sign-in setting")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, invalid("the address is the service's base, such as http://192.168.50.10:8096: put a path or a query in a read")
	}
	return u, nil
}

func validateReads(base *url.URL, reads []Read) error {
	if len(reads) == 0 || len(reads) > MaxReads {
		return invalid("a source has 1 to %d reads: add a read, such as counts with the path /Items/Counts", MaxReads)
	}
	seen := map[string]bool{}
	for _, r := range reads {
		if !namePattern.MatchString(r.Name) {
			return invalid("a read's name must be lower-case letters, digits and hyphens, start with a letter and be at most %d characters", maxNameLen)
		}
		if seen[r.Name] {
			return invalid("two reads are called %q", r.Name)
		}
		seen[r.Name] = true
		if utf8.RuneCountInString(r.About) > maxAboutLen {
			return invalid("what a read answers must be at most %d characters", maxAboutLen)
		}
		if err := validateDates(r); err != nil {
			return err
		}
		labels := places(r)
		if err := validateChain(reads, r, labels); err != nil {
			return err
		}
		if err := validateMethod(r); err != nil {
			return fmt.Errorf("%w (read %q)", err, r.Name)
		}
		if _, err := joinPath(base, probePath(r.Path)); err != nil {
			return fmt.Errorf("%w (read %q)", err, r.Name)
		}
		if err := validateFields(r.Fields); err != nil {
			return fmt.Errorf("%w (read %q)", err, r.Name)
		}
	}
	return nil
}

// joinPath is the address of a read: the base and the path joined as text, parsed again, and still on the base's scheme and host. A path
// that starts with "//" would name another host, so it is refused, as is a key in its query.
func joinPath(base *url.URL, path string) (*url.URL, error) {
	if !pathShaped(path) {
		return nil, invalid("a read's path starts with one / and holds no spaces or #, such as /Items/Counts or /api/stats?period=day")
	}
	u, err := url.Parse(strings.TrimRight(base.String(), "/") + path)
	if err != nil || u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil {
		return nil, invalid("a read's path must stay on the source's address")
	}
	if name := secretInQuery(u); name != "" {
		return nil, invalid("a read must not hold a key (%q): put it in the sign-in setting, which sends it in a header and keeps it sealed", name)
	}
	return u, nil
}

// pathShaped reports whether path starts with exactly one "/" and holds no whitespace, fragment or backslash.
func pathShaped(path string) bool {
	return path != "" && len(path) <= maxPathLen && strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") &&
		!strings.ContainsAny(path, " \t\r\n#\\")
}

// secretInQuery is the first query name of u that looks like a key, or "".
func secretInQuery(u *url.URL) string {
	for name := range u.Query() {
		for _, secret := range secretQueryNames {
			if strings.EqualFold(name, secret) {
				return name
			}
		}
	}
	return ""
}

// Address is the full address of a read of s.
func (s Source) Address(r Read) (string, error) {
	base, err := validateBase(s.URL)
	if err != nil {
		return "", err
	}
	u, err := joinPath(base, r.Path)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// ReadNamed is the saved read called name. With one read, an empty name means it.
func (s Source) ReadNamed(name string) (Read, bool) {
	if name == "" && len(s.Reads) == 1 {
		return s.Reads[0], true
	}
	for _, r := range s.Reads {
		if r.Name == name {
			return r, true
		}
	}
	return Read{}, false
}

func validateFields(fields []Field) error {
	if len(fields) > MaxFields {
		return invalid("at most %d fields", MaxFields)
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if f.Label == "" || utf8.RuneCountInString(f.Label) > maxLabelLen {
			return invalid("a value needs a label of 1 to %d characters", maxLabelLen)
		}
		if readerLabel(f.Label) {
			return invalid("a value's label must not start with %s: those name the reader's own places (a date, a time, a sign-in value)", strings.Join(placePrefixes, ", "))
		}
		if strings.HasPrefix(f.Path, "/") {
			return invalid("the value %q has a path that looks like an address: a value is a path inside the answer, such as MovieCount; put %s in a read's path", f.Label, cutText(f.Path, 60))
		}
		if seen[f.Label] {
			return invalid("two fields are called %q", f.Label)
		}
		seen[f.Label] = true
		if utf8.RuneCountInString(f.Unit) > maxUnitLen {
			return invalid("a unit is at most %d characters", maxUnitLen)
		}
		if _, err := pick.Parse(f.Path); err != nil {
			return fmt.Errorf("%w: field %q: %s", ErrInvalid, f.Label, strings.TrimPrefix(err.Error(), pick.ErrInvalid.Error()+": "))
		}
	}
	return nil
}

// ToolName is the name the model sees for a source.
func ToolName(name string) string { return ToolPrefix + name }

// WithDraft is what a drafted source becomes when it names this saved source (ADR-0100). A draft for the same service (scheme and host)
// adds its reads to the saved ones, a read of the same name replaced in its place, and keeps the saved words, switch and sign-in kind, so a
// draft that adds one read never drops the others or changes how the key is sent; the sealed key itself is never copied into a draft (the
// save keeps it for the same host). A draft for another service is taken as it is, with no sign-in. merged says which of the two it was.
func (s Source) WithDraft(draft Source) (out Source, merged bool) {
	if !sameService(s.URL, draft.URL) {
		draft.Auth = mcpclient.Auth{Kind: mcpclient.AuthNone}
		return draft, false
	}
	out = s
	out.Auth = mcpclient.Auth{Kind: s.Auth.Kind, Header: s.Auth.Header, TokenPath: s.Auth.TokenPath, Scheme: s.Auth.Scheme}
	if draft.About != "" {
		out.About = draft.About
	}
	out.Reads = append([]Read(nil), s.Reads...)
	for _, r := range draft.Reads {
		if i := slices.IndexFunc(out.Reads, func(o Read) bool { return o.Name == r.Name }); i >= 0 {
			out.Reads[i] = r
		} else {
			out.Reads = append(out.Reads, r)
		}
	}
	return out, true
}

// sameService reports whether two base addresses name the same scheme and host.
func sameService(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	return errA == nil && errB == nil && ua.Host != "" && strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}

// Base is the source's base address as saved (scheme, host and any base path; the rules refuse a user, a query and a fragment), for a tool
// description: a model that drafts a read for it then names the same scheme and host.
func (s Source) Base() string { return strings.TrimSuffix(s.URL, "/") }

// Host is the host a source reads from, for a screen or a tool description; never the path or the query.
func (s Source) Host() string {
	u, err := url.Parse(s.URL)
	if err != nil {
		return ""
	}
	return u.Host
}

// Tool is the dynamic tool that reads a source. Its one argument is the name of a saved read; it never asks, because the owner saved every
// request it can make.
func (s Source) Tool() stacksdk.DynamicTool {
	var b strings.Builder
	if s.About != "" {
		b.WriteString(strings.TrimSuffix(s.About, "."))
		b.WriteString(". ")
	}
	fmt.Fprintf(&b, "Reads the owner's HTTP source %q at %s, sending the owner's saved sign-in with every read. %s Pass %q, one of:", s.Name, s.Base(), noReadFits, ReadArg)
	names := make([]string, 0, len(s.Reads))
	for _, r := range s.Reads {
		names = append(names, r.Name)
		b.WriteString(" " + r.Name)
		if desc := readSummary(r); desc != "" {
			b.WriteString(" (" + desc + ")")
		}
		b.WriteString(";")
	}
	schema, _ := json.Marshal(map[string]any{
		"type": "object", "required": []string{ReadArg},
		"properties": map[string]any{ReadArg: map[string]any{"type": "string", "enum": names, "description": "which of the owner's saved reads"}},
	})
	return stacksdk.DynamicTool{
		Name: ToolName(s.Name), Title: s.Name, Source: "sources",
		Description: stacksdk.CleanText(strings.TrimSuffix(b.String(), ";")+".", stacksdk.MaxDynamicToolDescription),
		Schema:      schema, ReadOnly: true,
	}
}

// noReadFits is what the source tool tells the model to do when none of the saved reads answers the question. It comes before the list
// of reads, so the description's bound never cuts it.
const noReadFits = "When the owner asks this service for something none of the reads below answers, say which read is missing and draft it with " + stacksdk.ProposeSourceTool +
	". " + stacksdk.DraftFixRule + " Never reach this address another way, such as with fetch_url or the terminal."

// readSummary is what a read answers, for the tool's description: its own words, then its values.
func readSummary(r Read) string {
	parts := []string{}
	if r.About != "" {
		parts = append(parts, strings.TrimSuffix(r.About, "."))
	}
	if len(r.Fields) > 0 {
		labels := make([]string, 0, len(r.Fields))
		for _, f := range r.Fields {
			l := f.Label
			if u := readUnit(f.Unit); u != "" {
				l += " in " + u
			}
			labels = append(labels, l)
		}
		parts = append(parts, "answers "+strings.Join(labels, ", "))
	}
	return strings.Join(parts, "; ")
}

// cutText keeps at most n characters of s, cleaned.
func cutText(s string, n int) string {
	s = stacksdk.CleanText(s, len(s))
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// Value is one field of a reading. Missing says the path found nothing in this answer.
type Value struct {
	Label   string `json:"label"`
	Value   any    `json:"value"`
	Unit    string `json:"unit,omitempty"`
	Missing bool   `json:"missing,omitempty"`
}

// Reading is what one read gave: the fields, or the answer itself when the source names none. Body is the decoded answer, kept for a test
// screen and for a panel's own paths; it is never sent to the model when the source names fields.
type Reading struct {
	Source    string    `json:"source"`
	Read      string    `json:"read"`
	FetchedAt time.Time `json:"fetched_at"`
	Values    []Value   `json:"values,omitempty"`
	// Rows is what the model reads in place of Values when two or more fields pick from one list (rows.go); Values stays for a test screen.
	Rows *RowSet `json:"-"`
	Body any     `json:"-"`
	// keepValues is set for a read without the chat's limit (a panel): the text then keeps every field under values as before, and adds rows.
	keepValues bool
}

// Dry lists the read's fields that came back with nothing while the answer is not empty, so the read asks for something the service did not send (a
// Jellyfin read without a user asks for play counts). A field picked from a list is dry when it is empty and a sibling picked from the same list has
// items; any other field is dry when it is not in the answer but another field is. A list that is empty for every field is a quiet day, not a fault.
func (r Reading) Dry(rd Read) []Field {
	n := min(len(r.Values), len(rd.Fields))
	filled := map[string]bool{} // list prefix -> some field picked items from it
	any := false
	for i := 0; i < n; i++ {
		if !r.Values[i].Missing && !emptyList(r.Values[i].Value) {
			any = true
			filled[listOf(rd.Fields[i].Path)] = true
		}
	}
	var dry []Field
	for i := 0; i < n; i++ {
		v, list := r.Values[i], listOf(rd.Fields[i].Path)
		switch {
		case list != "" && (v.Missing || emptyList(v.Value)):
			if filled[list] {
				dry = append(dry, rd.Fields[i])
			}
		case list == "" && v.Missing && any:
			dry = append(dry, rd.Fields[i])
		}
	}
	return dry
}

// listOf is the part of a path before its first "[*]": the list the field is picked from, empty for a path that picks one value.
func listOf(path string) string {
	list, _, found := strings.Cut(path, "[*]")
	if !found {
		return ""
	}
	return list
}

func emptyList(v any) bool {
	l, ok := v.([]any)
	return ok && len(l) == 0
}

// AllMissing says the read names values and none of them was in the answer: the read answered, but not with what was asked of it.
func (r Reading) AllMissing() bool {
	if len(r.Values) == 0 {
		return false
	}
	for _, v := range r.Values {
		if !v.Missing {
			return false
		}
	}
	return true
}

// The fixed phrases of a failed read. None names the address, so no key or path is ever shown.
var (
	ErrUnreachable = errors.New("the source could not be reached")
	ErrStatus      = errors.New("the source answered with an error status")
	ErrTooLarge    = errors.New("the source's answer is larger than 1 MB")
	ErrTimeout     = errors.New("the source did not answer in time")
	ErrSecret      = errors.New("the sealed sign-in did not open")
	ErrGuard       = errors.New("the network guard refused the address")
	// ErrWebPage is an answer that is a web page: the read's path is the site, not its data. Its words tell the model to stop, not to hunt.
	ErrWebPage = errors.New("the source answered with a web page, not data: the read's path is probably wrong; the owner must change it under Agents, Tools (do not look for another way in)")
	// ErrNoRead is a read name that is not saved.
	ErrNoRead = errors.New("the source has no read by that name")
)

// Transient reports whether the text of a failed read is one that will probably pass by itself: the service could not be reached, did not answer
// in time, or answered with a server error (5xx). A refused key, a moved path, a web page or an answer that is too large stays the owner's to fix.
func Transient(msg string) bool {
	switch {
	case strings.HasPrefix(msg, ErrUnreachable.Error()), strings.HasPrefix(msg, ErrTimeout.Error()):
		return true
	case strings.HasPrefix(msg, ErrStatus.Error()+" (HTTP 5"):
		return true
	}
	return false
}

// Opener opens a sealed sign-in value.
type Opener func(ctx context.Context, sealed string) (string, error)

// Reader reads sources through the guard and keeps each reading for MinEvery, so a panel's refresh and a chat share one request.
type Reader struct {
	http stacksdk.HTTP
	open Opener
	now  func() time.Time
	// retryAfter is the pause before the one more try of a read that met a blip.
	retryAfter time.Duration

	mu       sync.Mutex
	cache    map[string]cached
	locks    map[string]*sync.Mutex
	outcomes map[string]outcome
	// worked is the cache key of each read's last good answer, so a 404 can be told from a read that never worked (StateMoved).
	worked map[string]string

	// clients are the shared HTTP clients, one per certificate pin (clients.go), under their own lock so a slow read never holds the readings.
	clientMu sync.Mutex
	clients  map[string]*kept

	// tokens are the exchange sign-in's traded tokens (exchange.go), in memory only.
	tokens *tokens
	// sessions are the sign-in steps' results and rate-limit holds (steps_run.go), in memory only.
	sessions *sessions
}

type cached struct {
	key     string
	reading Reading
}

// NewReader returns a reader over the stack's HTTP port.
func NewReader(h stacksdk.HTTP, open Opener, now func() time.Time) *Reader {
	if now == nil {
		now = time.Now
	}
	return &Reader{http: h, open: open, now: now, retryAfter: retryPause, cache: map[string]cached{}, locks: map[string]*sync.Mutex{}, outcomes: map[string]outcome{}, worked: map[string]string{}, clients: map[string]*kept{}, tokens: newTokens(), sessions: newSessions()}
}

// cacheKey changes whenever anything that shapes the request or the reading changes, so an edited source is read afresh.
func cacheKey(s Source, rd Read) string {
	b, _ := json.Marshal(struct {
		URL    string
		Auth   mcpclient.Auth
		SignIn *SignIn
		Cert   string
		Read   Read
	}{s.URL, s.Auth, s.SignIn, s.CertPEM, rd})
	return string(b)
}

// slot is where one read of one source is kept and locked: two reads of a source never share a reading or wait on each other.
func slot(source, read string) string { return source + "\x00" + read }

func (r *Reader) lockFor(key string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	l, ok := r.locks[key]
	if !ok {
		l = &sync.Mutex{}
		r.locks[key] = l
	}
	return l
}

// Read returns a reading of the read called name, no older than MinEvery: the kept one, or a new one. Two callers at once make one request.
func (r *Reader) Read(ctx context.Context, s Source, name string) (Reading, error) {
	rd, ok := s.ReadNamed(name)
	if !ok {
		return Reading{}, ErrNoRead
	}
	// A read that follows another is resolved first, from the other's own kept reading, and kept under its resolved address: a changed value
	// in the first read is never answered from the second's old reading. The other read has its own lock; nothing is held across the two.
	resolved := fillDates(rd, r.now())
	if rd.From != "" {
		var err error
		if resolved, err = resolve(s, resolved, func(from Read) (Reading, error) { return r.Read(ctx, s, from.Name) }); err != nil {
			r.Note(s, rd, StateError, err.Error())
			return Reading{}, err
		}
	}
	at := slot(s.Name, rd.Name)
	l := r.lockFor(at)
	l.Lock()
	defer l.Unlock()
	key := cacheKey(s, resolved)
	r.mu.Lock()
	c, ok := r.cache[at]
	r.mu.Unlock()
	if ok && c.key == key && r.now().Sub(c.reading.FetchedAt) < s.Floor() {
		return c.reading, nil
	}
	reading, err := r.Fetch(ctx, s, resolved)
	if err != nil {
		r.noteFailure(s, rd, at, key, err)
		return Reading{}, err
	}
	r.mu.Lock()
	r.cache[at] = cached{key: key, reading: reading}
	r.worked[at] = key
	r.mu.Unlock()
	r.noteReading(s, rd, reading)
	return reading, nil
}

// Forget drops what is kept for sources no longer listed, and for reads they no longer have.
func (r *Reader) Forget(keep []Source) {
	slots := map[string]bool{}
	for _, s := range keep {
		for _, rd := range s.Reads {
			slots[slot(s.Name, rd.Name)] = true
		}
	}
	r.forgetClients(keep)
	names, steps := map[string]bool{}, map[string]bool{}
	for _, s := range keep {
		names[s.Name] = s.Auth.Kind == mcpclient.AuthExchange
		steps[s.Name] = s.Auth.Kind == mcpclient.AuthSteps
	}
	r.tokens.keep(names)
	r.sessions.keep(steps)
	r.mu.Lock()
	defer r.mu.Unlock()
	dropMissing(r.outcomes, slots)
	dropMissing(r.cache, slots)
	dropMissing(r.worked, slots)
	dropMissing(r.locks, slots)
}

// dropMissing deletes the entries of m whose key is not in keep.
func dropMissing[V any](m map[string]V, keep map[string]bool) {
	for at := range m {
		if !keep[at] {
			delete(m, at)
		}
	}
}

// Fetch makes one request now, never from what is kept: the test route's answer.
func (r *Reader) Fetch(ctx context.Context, s Source, rd Read) (Reading, error) {
	rd = fillDates(rd, r.now())
	if rd.From != "" {
		var err error
		if rd, err = resolve(s, rd, func(from Read) (Reading, error) { return r.Fetch(ctx, s, from) }); err != nil {
			return Reading{}, err
		}
	}
	rd = fillEpochs(rd, r.now())
	rd, err := r.withSignIn(ctx, s, rd)
	if err != nil {
		return Reading{}, err
	}
	addr, err := s.Address(rd)
	if err != nil {
		return Reading{}, err
	}
	body, err := r.get(ctx, s, shotOf(rd), addr)
	if err != nil {
		return Reading{}, err
	}
	return ReadingOf(s.Name, rd, body, r.now()), nil
}

// ReadingOf is the reading of an answer already in hand: the read's fields picked out of the decoded body, the same way a fetched answer is. A saved
// MCP read goes through it so Dry, the units and the fields a builder is offered mean the same for both kinds of source (ADR-0154).
func ReadingOf(source string, rd Read, body any, at time.Time) Reading {
	reading := Reading{Source: source, Read: rd.Name, FetchedAt: at, Body: body}
	if len(rd.Fields) > 0 {
		reading.Values = make([]Value, 0, len(rd.Fields))
		for _, f := range rd.Fields {
			reading.Values = append(reading.Values, pickValue(body, f))
		}
		reading.Rows = buildRows(body, rd.Fields, reading.Values)
	}
	return reading
}

func pickValue(body any, f Field) Value {
	v := Value{Label: f.Label, Unit: readUnit(f.Unit)}
	p, err := pick.Parse(f.Path)
	if err != nil {
		v.Missing = true
		return v
	}
	got, ok := p.Get(body)
	v.Value, v.Missing = inBase(got, f.Unit), !ok
	return v
}

// readUnit is the unit a field's value is read in: seconds for a duration and bytes for a size, the field's own unit for any other.
func readUnit(unit string) string { return units.Base(unit) }

// inBase turns the numbers of a picked value (a list of numbers, each) from the unit the service sends into seconds or bytes, rounded to nine
// significant digits so the conversion leaves no float noise for the model to read and a small result keeps its digits. Text, yes/no and null
// pass through, and so does any number whose unit is not a duration or a size.
func inBase(v any, unit string) any {
	if !units.Known(unit) {
		return v
	}
	switch x := v.(type) {
	case float64:
		n := units.ToBase(x, unit)
		rounded, err := strconv.ParseFloat(strconv.FormatFloat(n, 'g', 9, 64), 64)
		if err != nil {
			return n
		}
		return rounded
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = inBase(e, unit)
		}
		return out
	}
	return v
}

// get sends the one GET and decodes the answer: JSON when it is JSON, else the text, cleaned. A web page is refused (ErrWebPage).
func (r *Reader) get(ctx context.Context, s Source, sh shot, addr string) (any, error) {
	si, err := r.headers(ctx, s)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	raw, status, contentType, err := r.sendSignedIn(ctx, s, si, sh, addr)
	switch {
	case errors.Is(err, errOverLimit):
		return nil, ErrTooLarge
	case err != nil:
		return nil, err
	case status < 200 || status > 299:
		return nil, &statusError{code: status}
	}
	var v any
	if json.Unmarshal(raw, &v) == nil {
		return v, nil
	}
	if isWebPage(contentType, raw) {
		return nil, ErrWebPage
	}
	return stacksdk.CleanText(string(raw), maxRawBytes), nil
}

// sendSignedIn is sendOrRetry, then once more with a fresh sign-in after a 401 (the token was revoked or ended early; a second 401 is the
// answer). A steps source that is told to slow down is held until its floor has passed.
func (r *Reader) sendSignedIn(ctx context.Context, s Source, si signIn, sh shot, addr string) ([]byte, int, string, error) {
	raw, status, contentType, err := r.sendOrRetry(ctx, s, si, sh, addr, maxBodyBytes)
	if err == nil && status == http.StatusUnauthorized && r.forgetSignIn(s) {
		if si, err = r.headers(ctx, s); err != nil {
			return nil, 0, "", err
		}
		raw, status, contentType, err = r.send(ctx, s, si, sh, addr, maxBodyBytes)
	}
	if err == nil && s.Auth.Kind == mcpclient.AuthSteps && limited(s, status) {
		r.hold(s)
		return nil, 0, "", ErrLimited
	}
	return raw, status, contentType, err
}

// sendOrRetry is send with one more try after a blip: a dropped or refused connection, or a 502, 503 or 504 (a server that is restarting or briefly
// overloaded). Any other answer, an error status included, is final: a refusal would only repeat, and a wrong key would be sent twice. The pause and
// the second try share the read's own time limit, so a dead host still fails within it.
func (r *Reader) sendOrRetry(ctx context.Context, s Source, si signIn, sh shot, addr string, limit int) ([]byte, int, string, error) {
	raw, status, contentType, err := r.send(ctx, s, si, sh, addr, limit)
	blip := sh.repeatable() && (errors.Is(err, ErrUnreachable) || (err == nil && (status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout)))
	if !blip {
		return raw, status, contentType, err
	}
	timer := time.NewTimer(r.retryAfter)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return raw, status, contentType, err
	case <-timer.C:
	}
	// The client is shared, so it may hold the very socket the server dropped: the second try starts on a fresh connection.
	if hc, cerr := r.clientFor(s.pinOf()); cerr == nil {
		hc.CloseIdleConnections()
	}
	return r.send(ctx, s, si, sh, addr, limit)
}

// errOverLimit is an answer longer than the caller's bound.
var errOverLimit = errors.New("the answer is over the bound")

// request is send without the answer's type.
func (r *Reader) request(ctx context.Context, s Source, si signIn, addr string, limit int) ([]byte, int, error) {
	raw, status, _, err := r.send(ctx, s, si, shot{}, addr, limit)
	return raw, status, err
}

// send makes one GET through the guard with the given headers and reads at most limit bytes of the answer. Its failures are fixed phrases:
// the transport's own error names the address, so it is never handed on.
func (r *Reader) send(ctx context.Context, s Source, si signIn, sh shot, addr string, limit int) ([]byte, int, string, error) {
	r.sweepClients()
	hc, err := r.clientFor(s.pinOf())
	if err != nil {
		return nil, 0, "", ErrUnreachable
	}
	method := http.MethodGet
	var body io.Reader
	if sh.method != "" {
		method, body = sh.method, bytes.NewReader(sh.body)
	}
	req, err := http.NewRequestWithContext(ctx, method, si.withKey(addr), body)
	if err != nil {
		return nil, 0, "", ErrUnreachable
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json, text/plain;q=0.8, */*;q=0.5")
	for k, v := range si.headers {
		req.Header.Set(k, v)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, "", r.failureOf(ctx, s, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, resp.StatusCode, "", nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return nil, 0, "", r.failureOf(ctx, s, err)
	}
	if len(raw) > limit {
		return nil, resp.StatusCode, "", errOverLimit
	}
	return raw, resp.StatusCode, resp.Header.Get("Content-Type"), nil
}

// isWebPage says an answer is an HTML page: by its type, or by how it starts.
func isWebPage(contentType string, raw []byte) bool {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "text/html") {
		return true
	}
	head := strings.ToLower(strings.TrimSpace(string(raw[:min(len(raw), 512)])))
	return strings.HasPrefix(head, "<!doctype html") || strings.HasPrefix(head, "<html")
}

// signIn is what a request carries to sign in: headers, and for a key in the query the parameter and its value. The value lives only here, for
// the length of one request; it is never saved in an address and never part of an error.
type signIn struct {
	headers      map[string]string
	param, value string
}

// withKey is addr with the key added as the last query parameter, escaped. The read's own query keeps its order. An address needs no key when
// the sign-in is not one.
func (si signIn) withKey(addr string) string {
	if si.param == "" {
		return addr
	}
	sep := "?"
	if strings.Contains(addr, "?") {
		sep = "&"
	}
	return addr + sep + url.QueryEscape(si.param) + "=" + url.QueryEscape(si.value)
}

// forgetSignIn drops what a source signed in with, so its next request signs in afresh; false for a sign-in that keeps nothing.
func (r *Reader) forgetSignIn(s Source) bool {
	switch s.Auth.Kind {
	case mcpclient.AuthExchange:
		r.forgetToken(s)
	case mcpclient.AuthSteps:
		r.forgetSession(s)
	default:
		return false
	}
	return true
}

func (r *Reader) headers(ctx context.Context, s Source) (signIn, error) {
	if s.Auth.Kind == mcpclient.AuthSteps {
		return r.stepHeaders(ctx, s)
	}
	secret := ""
	if s.Auth.NeedsSecret() {
		if s.Auth.Sealed == "" {
			return signIn{}, ErrSecret
		}
		v, err := r.open(ctx, s.Auth.Sealed)
		if err != nil {
			return signIn{}, ErrSecret
		}
		secret = v
	}
	if s.Auth.Kind == mcpclient.AuthExchange {
		tok, err := r.tokenFor(ctx, s, secret)
		if err != nil {
			return signIn{}, err
		}
		secret = tok
	}
	h, err := s.Auth.Headers(secret)
	if err != nil {
		return signIn{}, ErrSecret
	}
	si := signIn{headers: h}
	if p := s.Auth.QueryParam(); p != "" {
		si.param, si.value = p, secret
	}
	return si, nil
}

// failureOf turns a transport failure into a fixed phrase: the error itself names the address, so it is never handed on.
func (r *Reader) failureOf(ctx context.Context, s Source, err error) error {
	var coded *stacksdk.Error
	if failure, ok := certpin.Untrusted(err, s.URL, s.CertPEM, r.now()); ok {
		return failure
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return ErrTimeout
	case errors.As(err, &coded) && coded.Code == stacksdk.CodeDenied:
		return ErrGuard
	}
	return ErrUnreachable
}
