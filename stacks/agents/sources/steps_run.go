package sources

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/pick"
)

const (
	// sessionRenewBefore is how long before the read token ends the steps run again, so a read never races a token that ends mid-request.
	sessionRenewBefore = 5 * time.Minute
	// maxStepBytes bounds one step's answer: an app login's answer carries the account's profile with the session.
	maxStepBytes = 256 * 1024
)

// The fixed phrases of a failed sign-in. None holds a secret, a result or an address.
var (
	ErrSignInAnswer = errors.New("the service did not accept the sign-in: check the secrets and values of the sign-in, then test again")
	ErrLimited      = errors.New("the service asked to slow down: the source is not read again until its least time between reads has passed")
)

// ownerPhrase is the words the owner gave an answer (StepError.Says): shown as they are, since the owner wrote them.
type ownerPhrase string

func (p ownerPhrase) Error() string { return string(p) }

// session is one source's signed-in state: every result of its steps, in memory only, never saved, logged, put in an error or shown, except a
// plain result on the owner's test.
type session struct {
	hash    [32]byte
	results map[string]string
	plain   map[string]string
	until   time.Time
}

// sessions are the steps sources' sessions and rate-limit holds, with one lock per source so two reads sign in once.
type sessions struct {
	mu    sync.Mutex
	held  map[string]session
	hold  map[string]time.Time
	locks map[string]*sync.Mutex
}

func newSessions() *sessions {
	return &sessions{held: map[string]session{}, hold: map[string]time.Time{}, locks: map[string]*sync.Mutex{}}
}

func (ss *sessions) lockFor(source string) *sync.Mutex {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	l, ok := ss.locks[source]
	if !ok {
		l = &sync.Mutex{}
		ss.locks[source] = l
	}
	return l
}

func (ss *sessions) get(source string) (session, bool) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	se, ok := ss.held[source]
	return se, ok
}

func (ss *sessions) put(source string, se session) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.held[source] = se
}

func (ss *sessions) drop(source string) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	delete(ss.held, source)
}

// heldUntil is when a source the service asked to slow down may be read again.
func (ss *sessions) heldUntil(source string) time.Time {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return ss.hold[source]
}

func (ss *sessions) holdUntil(source string, until time.Time) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.hold[source] = until
}

// keep drops the sessions, holds and locks of sources not in names.
func (ss *sessions) keep(names map[string]bool) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	dropMissing(ss.held, names)
	dropMissing(ss.hold, names)
	dropMissing(ss.locks, names)
}

// signInHash changes whenever the steps, their values, the sealed secrets or the address change, so an edited sign-in signs in again.
func signInHash(s Source) [32]byte {
	b, _ := json.Marshal(struct {
		URL    string
		Sealed string
		SignIn *SignIn
	}{s.URL, s.Auth.Sealed, s.SignIn})
	return sha256.Sum256(b)
}

// limited reports whether a status says "slow down": 429, or one the source names.
func limited(s Source, status int) bool {
	if status == http.StatusTooManyRequests {
		return true
	}
	return s.SignIn != nil && containsInt(s.SignIn.Limited, status)
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// hold stops a source's requests until its floor has passed.
func (r *Reader) hold(s Source) { r.sessions.holdUntil(s.Name, r.now().Add(s.Floor())) }

// isHeld reports whether the service asked s to slow down and the floor has not passed yet.
func (r *Reader) isHeld(s Source) bool { return r.now().Before(r.sessions.heldUntil(s.Name)) }

// sessionFor is the signed-in state of s: the held one while its token lasts and nothing changed, else the steps run again. One sign-in per
// source runs at a time.
func (r *Reader) sessionFor(ctx context.Context, s Source) (session, error) {
	if r.isHeld(s) {
		return session{}, ErrLimited
	}
	l := r.sessions.lockFor(s.Name)
	l.Lock()
	defer l.Unlock()
	sum := signInHash(s)
	if se, ok := r.sessions.get(s.Name); ok && se.hash == sum && r.now().Add(sessionRenewBefore).Before(se.until) {
		return se, nil
	}
	se, err := r.signIn(ctx, s, nil)
	if err != nil {
		return session{}, err
	}
	se.hash = sum
	r.sessions.put(s.Name, se)
	return se, nil
}

// forgetSession drops s's session, so the next read signs in again (after a 401: the token was revoked).
func (r *Reader) forgetSession(s Source) { r.sessions.drop(s.Name) }

// StepOutcome is one step of a test: whether it worked, the results it found (by name), the values of its plain results, and the failure.
type StepOutcome struct {
	Name  string            `json:"name"`
	OK    bool              `json:"ok"`
	Found []string          `json:"found,omitempty"`
	Plain map[string]string `json:"plain,omitempty"`
	Error string            `json:"error,omitempty"`
}

// TrySignIn runs the steps of s now, step by step: the test the form offers. A sign-in that works is kept for the reads that follow.
func (r *Reader) TrySignIn(ctx context.Context, s Source) []StepOutcome {
	var out []StepOutcome
	switch {
	case s.SignIn == nil || len(s.SignIn.Steps) == 0:
		return nil
	case r.isHeld(s):
		return []StepOutcome{{Name: s.SignIn.Steps[0].Name, Error: ErrLimited.Error()}}
	}
	l := r.sessions.lockFor(s.Name)
	l.Lock()
	defer l.Unlock()
	se, err := r.signIn(ctx, s, func(o StepOutcome) { out = append(out, o) })
	if err != nil && len(out) == 0 {
		return []StepOutcome{{Name: s.SignIn.Steps[0].Name, Error: err.Error()}}
	}
	if err == nil {
		se.hash = signInHash(s)
		r.sessions.put(s.Name, se)
	}
	return out
}

// signIn opens the secrets and runs every step in order; report, when set, hears each step's outcome.
func (r *Reader) signIn(ctx context.Context, s Source, report func(StepOutcome)) (session, error) {
	secrets, err := r.openSecrets(ctx, s)
	if err != nil {
		return session{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	values := s.SignIn.valueMap()
	se := session{results: map[string]string{}, plain: map[string]string{}}
	for _, st := range s.SignIn.Steps {
		found, err := r.runStep(ctx, s, st, stepPlaces{secrets: secrets, values: values, results: se.results})
		if report != nil {
			report(outcomeOf(st, found, err))
		}
		if err != nil {
			return session{}, err
		}
		for _, res := range st.Results {
			se.results[res.Name] = found[res.Name]
			if res.Plain {
				se.plain[res.Name] = found[res.Name]
			}
		}
	}
	se.until = r.sessionEnd(s.SignIn, se.results)
	return se, nil
}

func outcomeOf(st SignInStep, found map[string]string, err error) StepOutcome {
	o := StepOutcome{Name: st.Name, OK: err == nil}
	if err != nil {
		o.Error = err.Error()
		return o
	}
	for _, res := range st.Results {
		o.Found = append(o.Found, res.Name)
		if res.Plain {
			if o.Plain == nil {
				o.Plain = map[string]string{}
			}
			o.Plain[res.Name] = found[res.Name]
		}
	}
	return o
}

// openSecrets opens the sealed secrets: one JSON object holding every secret the sign-in names.
func (r *Reader) openSecrets(ctx context.Context, s Source) (map[string]string, error) {
	if s.Auth.Sealed == "" {
		return nil, ErrSecret
	}
	raw, err := r.open(ctx, s.Auth.Sealed)
	if err != nil {
		return nil, ErrSecret
	}
	var secrets map[string]string
	if json.Unmarshal([]byte(raw), &secrets) != nil {
		return nil, ErrSecret
	}
	for _, name := range s.SignIn.Secrets {
		if secrets[name] == "" {
			return nil, ErrSecret
		}
	}
	return secrets, nil
}

// sessionEnd is when the headers a read sends stop working: the soonest exp of a JWT they carry, else opaqueTokenLife from now.
func (r *Reader) sessionEnd(si *SignIn, results map[string]string) time.Time {
	until := r.now().Add(opaqueTokenLife)
	for _, p := range si.Send {
		for _, m := range stepPlace.FindAllStringSubmatch(p.Value, -1) {
			if exp, _, ok := jwtTimes(results[m[2]]); m[1] == "step" && ok && exp.Before(until) {
				until = exp
			}
		}
	}
	return until
}

// stepPlaces are what a step's places are filled from.
type stepPlaces struct {
	secrets, values, results map[string]string
}

func (p stepPlaces) fill(text string) string { return fillPlaces(text, p.secrets, p.values, p.results) }

// answer is one step's answer.
type answer struct {
	status int
	header http.Header
	body   any
}

// runStep sends one step and takes its results. It is never tried again on its own: a refused password would only be sent twice.
func (r *Reader) runStep(ctx context.Context, s Source, st SignInStep, p stepPlaces) (map[string]string, error) {
	ans, err := r.sendStep(ctx, s, st, p)
	if err != nil {
		return nil, err
	}
	if err := ans.failure(s, st); err != nil {
		if errors.Is(err, ErrLimited) {
			r.hold(s)
		}
		return nil, err
	}
	found := map[string]string{}
	for _, res := range st.Results {
		v, ok := ans.result(res, found)
		if !ok {
			return nil, fmt.Errorf("%w (step %q)", ErrSignInAnswer, st.Name)
		}
		found[res.Name] = v
	}
	return found, nil
}

// failure is what a step's answer means when it is not a sign-in: an answer the owner gave words to, a "slow down", a refusal or an error status.
func (a answer) failure(s Source, st SignInStep) error {
	for _, e := range st.Errors {
		if path, err := pick.Parse(e.Path); err == nil {
			if v, ok := path.Get(a.body); ok && textOf(v) == e.Equals {
				return ownerPhrase(e.Says)
			}
		}
	}
	switch {
	case limited(s, a.status):
		return ErrLimited
	case a.status == http.StatusUnauthorized || a.status == http.StatusForbidden:
		return fmt.Errorf("%w (step %q)", ErrSignInAnswer, st.Name)
	case a.status < 200 || a.status > 299:
		return &statusError{code: a.status}
	}
	return nil
}

// textOf is a JSON value as text: a string as it is, a number in its shortest form, a yes/no as true or false.
func textOf(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// result is one result of the answer: from the body, a header, or a claim of a JWT an earlier result holds. A plain result must be able to sit
// in an address; any result must fit on a header line.
func (a answer) result(res StepResult, found map[string]string) (string, bool) {
	var v string
	switch res.From {
	case FromHeader:
		v = a.header.Get(res.Path)
	case FromClaim:
		v = claimOf(res.Path, found)
	default:
		if path, err := pick.Parse(res.Path); err == nil {
			got, _ := path.Get(a.body)
			v = textOf(got)
		}
	}
	if res.Plain {
		text, ok := plainText(v)
		return text, ok
	}
	return v, v != "" && len(v) <= maxTokenBytes && printable(v)
}

// claimOf is a claim of the JWT a result holds (holder.claim.path), read without checking its signature: it is only a value the service put
// there for the app, such as the user id, never trusted for anything else.
func claimOf(path string, found map[string]string) string {
	holder, claim, _ := strings.Cut(path, ".")
	parts := strings.Split(found[holder], ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}
	var claims any
	p, err := pick.Parse(claim)
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	got, _ := p.Get(claims)
	return textOf(got)
}

// sendStep makes one step's request. A step on the source's own host trusts what the source trusts; any other host the system's certificates.
func (r *Reader) sendStep(ctx context.Context, s Source, st SignInStep, p stepPlaces) (answer, error) {
	u, err := url.Parse(p.fill(st.URL))
	if err != nil {
		return answer{}, ErrUnreachable
	}
	hc, err := r.clientFor(r.stepPin(s, u))
	if err != nil {
		return answer{}, ErrUnreachable
	}
	body, contentType := st.body(p)
	req, err := http.NewRequestWithContext(ctx, st.Method, u.String(), body)
	if err != nil {
		return answer{}, ErrUnreachable
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	for _, h := range st.Headers {
		v := p.fill(h.Value)
		if !printable(v) {
			return answer{}, fmt.Errorf("%w (step %q)", ErrSignInAnswer, st.Name)
		}
		req.Header.Set(h.Name, v)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return answer{}, r.failureOf(ctx, s, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxStepBytes+1))
	if err != nil || len(raw) > maxStepBytes {
		return answer{}, fmt.Errorf("%w (step %q)", ErrSignInAnswer, st.Name)
	}
	ans := answer{status: resp.StatusCode, header: resp.Header}
	_ = json.Unmarshal(raw, &ans.body)
	return ans, nil
}

// stepPin is the certificate a step's host must present: the source's own for its own host, none for another.
func (r *Reader) stepPin(s Source, u *url.URL) []byte {
	if base, err := url.Parse(s.URL); err == nil && strings.EqualFold(base.Host, u.Host) {
		return s.pinOf()
	}
	return nil
}

// body is a step's fields as a form or a JSON object of strings, and its type; nil with no fields.
func (st SignInStep) body(p stepPlaces) (io.Reader, string) {
	if len(st.Fields) == 0 {
		return nil, ""
	}
	if st.Body == BodyJSON {
		obj := make(map[string]string, len(st.Fields))
		for _, f := range st.Fields {
			obj[f.Name] = p.fill(f.Value)
		}
		b, _ := json.Marshal(obj)
		return bytes.NewReader(b), "application/json"
	}
	form := url.Values{}
	for _, f := range st.Fields {
		form.Set(f.Name, p.fill(f.Value))
	}
	return strings.NewReader(form.Encode()), "application/x-www-form-urlencoded"
}

// stepHeaders are the headers every read of a steps source sends, filled from its session.
func (r *Reader) stepHeaders(ctx context.Context, s Source) (signIn, error) {
	se, err := r.sessionFor(ctx, s)
	if err != nil {
		return signIn{}, err
	}
	p := stepPlaces{values: s.SignIn.valueMap(), results: se.results}
	h := make(map[string]string, len(s.SignIn.Send))
	for _, pair := range s.SignIn.Send {
		v := p.fill(pair.Value)
		if !printable(v) {
			return signIn{}, ErrSignInAnswer
		}
		h[pair.Name] = v
	}
	return signIn{headers: h}, nil
}

// withSignIn fills a read's {auth:name} places from its source's session.
func (r *Reader) withSignIn(ctx context.Context, s Source, rd Read) (Read, error) {
	if s.Auth.Kind != mcpclient.AuthSteps || len(authNames(rd)) == 0 {
		return rd, nil
	}
	se, err := r.sessionFor(ctx, s)
	if err != nil {
		return Read{}, err
	}
	return fillAuth(rd, se.plain)
}
