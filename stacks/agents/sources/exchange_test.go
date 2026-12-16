package sources

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/agents/mcpclient"
)

const (
	testKey       = "garmin-personal-key-0123456789"
	testTokenPath = "/personalapitoken-service/personal-api/personal-api-key/token"
)

// jwtUntil is a token shaped like a JWT whose exp is at.
func jwtUntil(at time.Time, n int) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString(fmt.Appendf(nil, `{"exp":%d,"n":%d}`, at.Unix(), n)) + ".sig"
}

// jwtIssued is a JWT with both iat and exp.
func jwtIssued(iat, exp time.Time) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString(fmt.Appendf(nil, `{"iat":%d,"exp":%d}`, iat.Unix(), exp.Unix())) + ".sig"
}

// exchangeService is a fake of Garmin's Personal API: the token path trades the key for a JWT that ends at life after now, and a data path
// answers only with the latest token. revoke makes the next data read get a 401 once.
type exchangeService struct {
	trades, reads atomic.Int32
	mu            sync.Mutex
	current       string
	life          time.Duration
	now           func() time.Time
	revoke        atomic.Bool
	refuseKey     bool
}

func (f *exchangeService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == testTokenPath {
		f.trades.Add(1)
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "ApiKey "+testKey || f.refuseKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		f.current = jwtUntil(f.now().Add(f.life), int(f.trades.Load()))
		tok := f.current
		f.mu.Unlock()
		_, _ = w.Write([]byte(tok))
		return
	}
	f.reads.Add(1)
	f.mu.Lock()
	want := "Bearer " + f.current
	f.mu.Unlock()
	if f.revoke.CompareAndSwap(true, false) || r.Header.Get("Authorization") != want {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"date":%q}`, r.URL.Query().Get("date"))
}

func exchangeSource(url string) Source {
	return Source{
		Name: "garmin", URL: url, Enabled: true,
		Auth:  mcpclient.Auth{Kind: mcpclient.AuthExchange, TokenPath: testTokenPath, Scheme: "ApiKey", Sealed: "sealed:" + testKey},
		Reads: []Read{{Name: "sleep", Path: "/sleep-service/sleep/dailySleep?date={date:today}", Fields: []Field{{Label: "Day", Path: "date"}}}},
	}
}

func exchangeSetup(t *testing.T, life time.Duration) (*exchangeService, *Reader, *clock, Source) {
	t.Helper()
	c := &clock{t: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)}
	f := &exchangeService{life: life, now: c.now}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	r := NewReader(plainHTTP{}, openPlain, c.now)
	src := exchangeSource(srv.URL)
	if err := src.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	return f, r, c, src
}

// One trade serves every read while the token lasts; a token near its end is traded again before it is used.
func TestExchange_OneTradeServesManyReadsAndANearEndTokenIsRenewed(t *testing.T) {
	f, r, c, src := exchangeSetup(t, 24*time.Hour)
	for range 3 {
		if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil {
			t.Fatalf("fetch: %v", err)
		}
	}
	if f.trades.Load() != 1 || f.reads.Load() != 3 {
		t.Fatalf("trades %d reads %d, want 1 and 3", f.trades.Load(), f.reads.Load())
	}
	c.t = c.t.Add(23*time.Hour + 30*time.Minute) // under an hour left
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil {
		t.Fatalf("fetch near the end: %v", err)
	}
	if f.trades.Load() != 2 {
		t.Fatalf("trades %d, want a second trade near the token's end", f.trades.Load())
	}
}

// A 401 on a read drops the token, trades the key once more and repeats the read once.
func TestExchange_A401TradesAgainOnce(t *testing.T) {
	f, r, _, src := exchangeSetup(t, 24*time.Hour)
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	f.revoke.Store(true)
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil {
		t.Fatalf("fetch after a revoke: %v", err)
	}
	if f.trades.Load() != 2 || f.reads.Load() != 3 {
		t.Fatalf("trades %d reads %d, want 2 and 3", f.trades.Load(), f.reads.Load())
	}
}

// A refused key is a fixed phrase that names neither the key nor the address, and it is not sent twice.
func TestExchange_ARefusedKeyIsAFixedPhrase(t *testing.T) {
	f, r, _, src := exchangeSetup(t, 24*time.Hour)
	f.refuseKey = true
	_, err := r.Fetch(context.Background(), src, src.Reads[0])
	if !errors.Is(err, ErrKeyRefused) {
		t.Fatalf("err = %v, want ErrKeyRefused", err)
	}
	if strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), "127.0.0.1") || f.trades.Load() != 1 {
		t.Fatalf("err %q, trades %d", err, f.trades.Load())
	}
}

// The service cuts a token to the key's end: a token of under a day says the key ends soon.
func TestExchange_AShortTokenSaysTheKeyEndsSoon(t *testing.T) {
	_, r, _, src := exchangeSetup(t, 5*time.Hour)
	if r.KeyEndsSoon(src) {
		t.Fatal("no token yet, so nothing is known")
	}
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if !r.KeyEndsSoon(src) {
		t.Fatal("a 5-hour token means the key ends within a day")
	}
}

// The read's date place is filled with the reader's own day.
func TestExchange_TheDatePlaceIsFilled(t *testing.T) {
	_, r, _, src := exchangeSetup(t, 24*time.Hour)
	reading, err := r.Fetch(context.Background(), src, src.Reads[0])
	if err != nil || reading.Values[0].Value != "2026-12-15" {
		t.Fatalf("reading %+v, %v", reading.Values, err)
	}
}

// A token is taken from the usual answer shapes, and an answer that could carry more than a token is refused.
func TestTokenIn(t *testing.T) {
	cases := []struct {
		raw, want string
		ok        bool
	}{
		{"abc.def.ghi\n", "abc.def.ghi", true},
		{`{"access_token":"tok-1","expires_in":3600}`, "tok-1", true},
		{`"tok-2"`, "tok-2", true},
		{`{"other":"x"}`, "", false},
		{"two words", "", false},
		{"", "", false},
		{"tok\r\nX-Evil: 1", "", false},
	}
	for _, c := range cases {
		got, err := tokenIn([]byte(c.raw))
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("tokenIn(%q) = %q, %v", c.raw, got, err)
		}
	}
}

func TestValidate_TheExchangeSignIn(t *testing.T) {
	base := exchangeSource("https://personal.connectapi.garmin.com")
	if err := base.Validate(); err != nil {
		t.Fatalf("valid entry refused: %v", err)
	}
	bad := map[string]mcpclient.Auth{
		"no token path":       {Kind: mcpclient.AuthExchange, Scheme: "ApiKey"},
		"another host":        {Kind: mcpclient.AuthExchange, Scheme: "ApiKey", TokenPath: "//evil.example/token"},
		"a query":             {Kind: mcpclient.AuthExchange, Scheme: "ApiKey", TokenPath: "/token?key=x"},
		"no scheme":           {Kind: mcpclient.AuthExchange, TokenPath: "/token"},
		"a scheme with space": {Kind: mcpclient.AuthExchange, Scheme: "Api Key", TokenPath: "/token"},
		"a header name":       {Kind: mcpclient.AuthExchange, Scheme: "ApiKey", TokenPath: "/token", Header: "X-Key"},
		"a path on bearer":    {Kind: mcpclient.AuthBearer, TokenPath: "/token"},
	}
	for name, a := range bad {
		s := base
		s.Auth = a
		if err := s.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// An MCP server never takes the exchange sign-in: it is for sources only.
func TestMCPServerRefusesTheExchangeSignIn(t *testing.T) {
	srv := mcpclient.Server{Name: "x", URL: "https://example.com/mcp", Auth: mcpclient.Auth{Kind: mcpclient.AuthExchange, Scheme: "ApiKey", TokenPath: "/t"}}
	if err := srv.Validate(); err == nil {
		t.Fatal("an MCP server took the exchange sign-in")
	}
}

// A token's own life (exp - iat) decides "the key ends soon", so a full-day token read on a clock that is minutes off never raises it, and a
// token without iat falls back to the time it arrived.
func TestKeyEndsSoon_ReadsTheTokensOwnLife(t *testing.T) {
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"a full day, our clock 20 min ahead", jwtIssued(now.Add(-20*time.Minute), now.Add(-20*time.Minute+24*time.Hour)), false},
		{"a full day minus a few seconds", jwtIssued(now, now.Add(24*time.Hour-5*time.Second)), false},
		{"cut to 5 hours", jwtIssued(now, now.Add(5*time.Hour)), true},
		{"no iat, 23 h 59 m left", jwtUntil(now.Add(24*time.Hour-time.Minute), 1), false},
		{"no iat, 10 h left", jwtUntil(now.Add(10*time.Hour), 1), true},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(c.body)) }))
		r := NewReader(plainHTTP{}, openPlain, func() time.Time { return now })
		src := exchangeSource(srv.URL)
		if _, err := r.tokenFor(context.Background(), src, testKey); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := r.KeyEndsSoon(src); got != c.want {
			t.Errorf("%s: key ends soon = %v, want %v", c.name, got, c.want)
		}
		srv.Close()
	}
}
