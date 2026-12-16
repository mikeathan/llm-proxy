package sources

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/agents/mcpclient"
)

// The exchange sign-in (ADR-0146): the sealed key is traded for a short-lived token at a fixed path of the source's own host, and every read
// sends that token. The token is kept in memory only, one per source, and is never saved, logged, put in an error or shown.
const (
	// tokenRenewBefore is how long before its end a token is traded again, so a read never races a token that ends mid-request.
	tokenRenewBefore = time.Hour
	// opaqueTokenLife is how long a token is used when it does not say when it ends (it is not a JWT with an exp).
	opaqueTokenLife = 23 * time.Hour
	// maxTokenBytes bounds the exchange's answer.
	maxTokenBytes = 16 * 1024
	// keyEndsBelow is the life under which a fresh token says the key itself ends soon: a token lasts 24 h, or until the key ends if that is
	// sooner. An hour of margin keeps a token a little short of 24 h, or a clock a little off, from raising it every day.
	keyEndsBelow = 23 * time.Hour
)

// The fixed phrases of a failed exchange. None holds the key, the token or the address.
var (
	ErrKeyRefused   = errors.New("the service refused the key: it may have expired or been deleted, so make a new one and enter it again")
	ErrNoToken      = errors.New("the key could not be traded for a token: the service's answer held none")
	errTokenTooLong = errors.New("token too long")
)

// token is one source's traded token.
type token struct {
	keyHash [32]byte
	value   string
	until   time.Time
	// keyEndsSoon is set when the token's own life is under a day: the service cut it to the key's end.
	keyEndsSoon bool
}

// tokens holds the traded tokens and one lock per source, so two reads of a source trade the key once.
type tokens struct {
	mu    sync.Mutex
	held  map[string]token
	locks map[string]*sync.Mutex
}

func newTokens() *tokens {
	return &tokens{held: map[string]token{}, locks: map[string]*sync.Mutex{}}
}

func (t *tokens) lockFor(source string) *sync.Mutex {
	t.mu.Lock()
	defer t.mu.Unlock()
	l, ok := t.locks[source]
	if !ok {
		l = &sync.Mutex{}
		t.locks[source] = l
	}
	return l
}

func (t *tokens) get(source string) (token, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tk, ok := t.held[source]
	return tk, ok
}

func (t *tokens) put(source string, tk token) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.held[source] = tk
}

func (t *tokens) drop(source string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.held, source)
}

// keep drops the tokens and locks of sources not in names.
func (t *tokens) keep(names map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for n := range t.held {
		if !names[n] {
			delete(t.held, n)
		}
	}
	for n := range t.locks {
		if !names[n] {
			delete(t.locks, n)
		}
	}
}

// tokenFor is a token for s traded with key: the held one while it has more than tokenRenewBefore left and was traded with this key, else a new
// one. One trade per source runs at a time.
func (r *Reader) tokenFor(ctx context.Context, s Source, key string) (string, error) {
	sum := sha256.Sum256([]byte(s.URL + "\x00" + s.Auth.TokenPath + "\x00" + key))
	l := r.tokens.lockFor(s.Name)
	l.Lock()
	defer l.Unlock()
	if tk, ok := r.tokens.get(s.Name); ok && tk.keyHash == sum && r.now().Add(tokenRenewBefore).Before(tk.until) {
		return tk.value, nil
	}
	tk, err := r.trade(ctx, s, key)
	if err != nil {
		return "", err
	}
	tk.keyHash = sum
	r.tokens.put(s.Name, tk)
	return tk.value, nil
}

// trade sends the key to the token path once: a POST with no body and Authorization: <Scheme> <key>. It is never tried again on its own: a
// refused key would only be sent twice.
func (r *Reader) trade(ctx context.Context, s Source, key string) (token, error) {
	base, err := validateBase(s.URL)
	if err != nil {
		return token{}, err
	}
	u, err := joinPath(base, s.Auth.TokenPath)
	if err != nil {
		return token{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	si := signIn{headers: map[string]string{"Authorization": s.Auth.Scheme + " " + key}}
	raw, status, _, err := r.send(ctx, s, si, shot{method: http.MethodPost}, u.String(), maxTokenBytes)
	switch {
	case errors.Is(err, errOverLimit):
		return token{}, ErrNoToken
	case err != nil:
		return token{}, err
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return token{}, ErrKeyRefused
	case status < 200 || status > 299:
		return token{}, &statusError{code: status}
	}
	value, err := tokenIn(raw)
	if err != nil {
		return token{}, ErrNoToken
	}
	now := r.now()
	until, issued := now.Add(opaqueTokenLife), now
	if exp, iat, ok := jwtTimes(value); ok {
		until = exp
		if !iat.IsZero() {
			issued = iat // the token's own life, free of any skew between the two clocks
		}
	}
	return token{value: value, until: until, keyEndsSoon: until.Sub(issued) < keyEndsBelow}, nil
}

// tokenIn is the token in an exchange's answer: the access_token (or token) of a JSON object, a JSON string, or the bare text. A token is
// printable with no spaces, so it can sit in a header and nothing else rides along.
func tokenIn(raw []byte) (string, error) {
	text := strings.TrimSpace(string(raw))
	var obj map[string]any
	var str string
	switch {
	case json.Unmarshal(raw, &obj) == nil:
		text = ""
		for _, k := range []string{"access_token", "token", "accessToken"} {
			if v, ok := obj[k].(string); ok {
				text = v
				break
			}
		}
	case json.Unmarshal(raw, &str) == nil:
		text = str
	}
	if text == "" {
		return "", ErrNoToken
	}
	if len(text) > maxTokenBytes {
		return "", errTokenTooLong
	}
	for _, c := range text {
		if c <= ' ' || c > '~' {
			return "", ErrNoToken
		}
	}
	return text, nil
}

// jwtTimes is the exp claim of a JWT and its iat when it has one, read without checking the signature: they only say when to trade again and
// whether the service cut the token short, and are trusted for nothing else.
func jwtTimes(tok string) (exp, iat time.Time, ok bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return time.Time{}, time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	var claims struct {
		Exp float64 `json:"exp"`
		Iat float64 `json:"iat"`
	}
	if json.Unmarshal(payload, &claims) != nil || claims.Exp <= 0 {
		return time.Time{}, time.Time{}, false
	}
	if claims.Iat > 0 {
		iat = time.Unix(int64(claims.Iat), 0)
	}
	return time.Unix(int64(claims.Exp), 0), iat, true
}

// KeyEndsSoon reports whether the last token traded for s was cut short by the service, which means its key ends within a day.
func (r *Reader) KeyEndsSoon(s Source) bool {
	if s.Auth.Kind != mcpclient.AuthExchange {
		return false
	}
	tk, ok := r.tokens.get(s.Name)
	return ok && tk.keyEndsSoon
}

// forgetToken drops the token held for s, so the next read trades the key again (after a 401: the token was revoked or the key changed).
func (r *Reader) forgetToken(s Source) { r.tokens.drop(s.Name) }
