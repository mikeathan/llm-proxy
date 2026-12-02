// Package sources is the Agents stack's HTTP sources (plan sources-and-panels): an address the owner saved, read with one GET through the
// core's guard, and the fields picked out of its answer. Each source is one tool with no arguments, so the model can read it and cannot steer
// it: the address, the sign-in and the fields are the owner's, saved with the passphrase.
package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/pick"
	"llm-proxy-stacks/sdk"
)

// The bounds on a source and on what a read keeps.
const (
	MaxSources   = 32
	maxNameLen   = 24
	maxAboutLen  = 200
	maxURLLen    = 2048
	MaxFields    = 16
	maxLabelLen  = 60
	maxUnitLen   = 16
	maxBodyBytes = 1 << 20
	// maxRawBytes bounds the answer handed on whole when a source names no fields.
	maxRawBytes = 64 * 1024
	// MinEvery is how long a reading is reused: a source is read at most this often, however many panels and chats ask.
	MinEvery = 30 * time.Second
	// readTimeout bounds one read.
	readTimeout = 15 * time.Second
	// ToolPrefix starts every source's tool name.
	ToolPrefix = "source__"
)

// ErrInvalid starts every refusal of an entry.
var ErrInvalid = errors.New("the source is not valid")

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)

// secretQueryNames are the query parameters that carry a key. A key in the address is refused: an error or a log line that prints the
// address would print the key (learnings/platform.md, 2026-11-28), so a key goes in a header, sealed (owner decision P5).
var secretQueryNames = []string{"key", "apikey", "api_key", "api-key", "token", "access_token", "auth", "secret", "password", "pass", "sig", "signature", "appid"}

// Field is one value picked out of a source's answer: what to call it, where it is, and its unit.
type Field struct {
	Label string `json:"label"`
	Path  string `json:"path"`
	Unit  string `json:"unit,omitempty"`
}

// Source is one saved source. Auth is the Tools layer's sign-in (none, bearer, one named header), its value sealed by the vault.
type Source struct {
	Name    string         `json:"name"`
	About   string         `json:"about,omitempty"`
	URL     string         `json:"url"`
	Enabled bool           `json:"enabled"`
	Auth    mcpclient.Auth `json:"auth,omitzero"`
	Fields  []Field        `json:"fields,omitempty"`
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Normalize trims what the owner typed.
func (s Source) Normalize() Source {
	s.Name = strings.TrimSpace(s.Name)
	s.About = strings.Join(strings.Fields(s.About), " ")
	s.URL = strings.TrimSpace(s.URL)
	for i := range s.Fields {
		s.Fields[i].Label = strings.TrimSpace(s.Fields[i].Label)
		s.Fields[i].Path = strings.TrimSpace(s.Fields[i].Path)
		s.Fields[i].Unit = strings.TrimSpace(s.Fields[i].Unit)
	}
	return s
}

// Validate checks every part of an entry.
func (s Source) Validate() error {
	if !namePattern.MatchString(s.Name) {
		return invalid("the name must be lower-case letters, digits and hyphens, start with a letter and be at most %d characters", maxNameLen)
	}
	if utf8.RuneCountInString(s.About) > maxAboutLen {
		return invalid("what it answers must be at most %d characters", maxAboutLen)
	}
	if err := validateURL(s.URL); err != nil {
		return err
	}
	if err := s.Auth.Validate(); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalid, strings.TrimPrefix(err.Error(), mcpclient.ErrInvalid.Error()+": "))
	}
	return validateFields(s.Fields)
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
	for name := range u.Query() {
		for _, secret := range secretQueryNames {
			if strings.EqualFold(name, secret) {
				return invalid("the address must not hold a key (%q): put it in the sign-in setting, which sends it in a header and keeps it sealed", name)
			}
		}
	}
	return nil
}

func validateFields(fields []Field) error {
	if len(fields) > MaxFields {
		return invalid("at most %d fields", MaxFields)
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if f.Label == "" || utf8.RuneCountInString(f.Label) > maxLabelLen {
			return invalid("a field needs a label of 1 to %d characters", maxLabelLen)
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

// Host is the host a source reads from, for a screen or a tool description; never the path or the query.
func (s Source) Host() string {
	u, err := url.Parse(s.URL)
	if err != nil {
		return ""
	}
	return u.Host
}

// Tool is the dynamic tool that reads a source. It takes no arguments and never asks: the owner saved the one request it makes.
func (s Source) Tool() stacksdk.DynamicTool {
	var b strings.Builder
	if s.About != "" {
		b.WriteString(s.About)
		if !strings.HasSuffix(s.About, ".") {
			b.WriteString(".")
		}
		b.WriteString(" ")
	}
	fmt.Fprintf(&b, "Reads the owner's HTTP source %q at %s.", s.Name, s.Host())
	if len(s.Fields) > 0 {
		labels := make([]string, 0, len(s.Fields))
		for _, f := range s.Fields {
			l := f.Label
			if f.Unit != "" {
				l += " (" + f.Unit + ")"
			}
			labels = append(labels, l)
		}
		b.WriteString(" Answers: " + strings.Join(labels, ", ") + ".")
	}
	return stacksdk.DynamicTool{
		Name: ToolName(s.Name), Title: s.Name, Source: "sources",
		Description: stacksdk.CleanText(b.String(), stacksdk.MaxDynamicToolDescription),
		Schema:      []byte(`{"type":"object","properties":{}}`),
	}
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
	FetchedAt time.Time `json:"fetched_at"`
	Values    []Value   `json:"values,omitempty"`
	Body      any       `json:"-"`
}

// ToolText is the reading as the model reads it: the fields, or the whole answer (bounded) when there are none.
func (r Reading) ToolText() string {
	out := map[string]any{"source": r.Source, "fetched_at": r.FetchedAt.UTC().Format(time.RFC3339)}
	if r.Values != nil {
		out["values"] = r.Values
	} else {
		out["answer"] = r.Body
	}
	b, err := json.Marshal(out)
	if err != nil {
		return `{"error":"the answer could not be written"}`
	}
	if len(b) > maxRawBytes {
		return string(b[:maxRawBytes]) + "\n[the answer was cut here]"
	}
	return string(b)
}

// The fixed phrases of a failed read. None names the address, so no key or path is ever shown.
var (
	ErrUnreachable = errors.New("the source could not be reached")
	ErrStatus      = errors.New("the source answered with an error status")
	ErrTooLarge    = errors.New("the source's answer is larger than 1 MB")
	ErrTimeout     = errors.New("the source did not answer in time")
	ErrSecret      = errors.New("the sealed sign-in did not open")
	ErrGuard       = errors.New("the network guard refused the address")
)

// Opener opens a sealed sign-in value.
type Opener func(ctx context.Context, sealed string) (string, error)

// Reader reads sources through the guard and keeps each reading for MinEvery, so a panel's refresh and a chat share one request.
type Reader struct {
	http stacksdk.HTTP
	open Opener
	now  func() time.Time

	mu    sync.Mutex
	cache map[string]cached
	locks map[string]*sync.Mutex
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
	return &Reader{http: h, open: open, now: now, cache: map[string]cached{}, locks: map[string]*sync.Mutex{}}
}

// cacheKey changes whenever anything that shapes the request or the reading changes, so an edited source is read afresh.
func cacheKey(s Source) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (r *Reader) lockFor(name string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	l, ok := r.locks[name]
	if !ok {
		l = &sync.Mutex{}
		r.locks[name] = l
	}
	return l
}

// Read returns a reading of s no older than MinEvery: the kept one, or a new one. Two callers at once make one request.
func (r *Reader) Read(ctx context.Context, s Source) (Reading, error) {
	l := r.lockFor(s.Name)
	l.Lock()
	defer l.Unlock()
	key := cacheKey(s)
	r.mu.Lock()
	c, ok := r.cache[s.Name]
	r.mu.Unlock()
	if ok && c.key == key && r.now().Sub(c.reading.FetchedAt) < MinEvery {
		return c.reading, nil
	}
	reading, err := r.Fetch(ctx, s)
	if err != nil {
		return Reading{}, err
	}
	r.mu.Lock()
	r.cache[s.Name] = cached{key: key, reading: reading}
	r.mu.Unlock()
	return reading, nil
}

// Forget drops what is kept for sources no longer listed.
func (r *Reader) Forget(keep []Source) {
	names := map[string]bool{}
	for _, s := range keep {
		names[s.Name] = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for name := range r.cache {
		if !names[name] {
			delete(r.cache, name)
			delete(r.locks, name)
		}
	}
}

// Fetch makes one request now, never from what is kept: the test route's answer.
func (r *Reader) Fetch(ctx context.Context, s Source) (Reading, error) {
	body, err := r.get(ctx, s)
	if err != nil {
		return Reading{}, err
	}
	reading := Reading{Source: s.Name, FetchedAt: r.now(), Body: body}
	if len(s.Fields) > 0 {
		reading.Values = make([]Value, 0, len(s.Fields))
		for _, f := range s.Fields {
			reading.Values = append(reading.Values, pickValue(body, f))
		}
	}
	return reading, nil
}

func pickValue(body any, f Field) Value {
	v := Value{Label: f.Label, Unit: f.Unit}
	p, err := pick.Parse(f.Path)
	if err != nil {
		v.Missing = true
		return v
	}
	got, ok := p.Get(body)
	v.Value, v.Missing = got, !ok
	return v
}

// get sends the one GET and decodes the answer: JSON when it is JSON, else the text, cleaned.
func (r *Reader) get(ctx context.Context, s Source) (any, error) {
	headers, err := r.headers(ctx, s)
	if err != nil {
		return nil, err
	}
	hc, err := r.http.Client(stacksdk.HTTPOptions{})
	if err != nil {
		return nil, ErrUnreachable
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return nil, ErrUnreachable
	}
	req.Header.Set("Accept", "application/json, text/plain;q=0.8, */*;q=0.5")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, failureOf(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("%w (HTTP %d)", ErrStatus, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return nil, failureOf(ctx, err)
	}
	if len(raw) > maxBodyBytes {
		return nil, ErrTooLarge
	}
	var v any
	if json.Unmarshal(raw, &v) == nil {
		return v, nil
	}
	return stacksdk.CleanText(string(raw), maxRawBytes), nil
}

func (r *Reader) headers(ctx context.Context, s Source) (map[string]string, error) {
	secret := ""
	if s.Auth.NeedsSecret() {
		if s.Auth.Sealed == "" {
			return nil, ErrSecret
		}
		v, err := r.open(ctx, s.Auth.Sealed)
		if err != nil {
			return nil, ErrSecret
		}
		secret = v
	}
	h, err := s.Auth.Headers(secret)
	if err != nil {
		return nil, ErrSecret
	}
	return h, nil
}

// failureOf turns a transport failure into a fixed phrase: the error itself names the address, so it is never handed on.
func failureOf(ctx context.Context, err error) error {
	var coded *stacksdk.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return ErrTimeout
	case errors.As(err, &coded) && coded.Code == stacksdk.CodeDenied:
		return ErrGuard
	}
	return ErrUnreachable
}
