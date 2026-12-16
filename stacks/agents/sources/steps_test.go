package sources

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/agents/mcpclient"
)

const (
	stepsEmail    = "owner@example.com"
	stepsPassword = "correct horse battery"
	stepsAppKey   = "3_public-app-key"
)

// cloudLogin is a fake of an app login of the Gigya kind: /accounts.login takes the app key, email and password as a form and answers a session
// with HTTP 200 (and an errorCode in the body when it fails, as Gigya does), /accounts.getJWT trades the session for a short JWT.
type cloudLogin struct {
	logins  atomic.Int32
	pending atomic.Bool
	limited atomic.Bool
}

func (f *cloudLogin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = r.ParseForm()
	switch r.URL.Path {
	case "/accounts.login":
		f.logins.Add(1)
		switch {
		case f.limited.Load():
			w.WriteHeader(229)
		case f.pending.Load():
			_, _ = w.Write([]byte(`{"errorCode":206001,"regToken":"x"}`))
		case r.PostForm.Get("apikey") != stepsAppKey || r.PostForm.Get("loginID") != stepsEmail || r.PostForm.Get("password") != stepsPassword:
			_, _ = w.Write([]byte(`{"errorCode":403042}`))
		default:
			_, _ = w.Write([]byte(`{"errorCode":0,"sessionInfo":{"sessionToken":"st-1","sessionSecret":"ss-1"}}`))
		}
	case "/accounts.getJWT":
		if r.PostForm.Get("oauth_token") != "st-1" || r.PostForm.Get("secret") != "ss-1" {
			_, _ = w.Write([]byte(`{"errorCode":403005}`))
			return
		}
		_, _ = w.Write([]byte(`{"id_token":"jwt-short"}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// cloudAPI is a fake of the device cloud: /prod/c/login trades the short JWT (sent twice, as idtoken and as a bearer) for an access token whose
// username claim is the user id, and the reads answer only with that token.
type cloudAPI struct {
	now     func() time.Time
	life    time.Duration
	trades  atomic.Int32
	reads   atomic.Int32
	revoke  atomic.Bool
	current atomic.Value
	asked   atomic.Value
}

func accessToken(user string, exp time.Time, n int32) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString(fmt.Appendf(nil, `{"username":%q,"exp":%d,"n":%d}`, user, exp.Unix(), n)) + ".sig"
}

func (f *cloudAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/prod/c/login" {
		if r.Method != http.MethodPost || r.Header.Get("idtoken") != "jwt-short" || r.Header.Get("Authorization") != "Bearer jwt-short" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		tok := accessToken("user-42", f.now().Add(f.life), f.trades.Add(1))
		f.current.Store(tok)
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": tok})
		return
	}
	f.reads.Add(1)
	cur, _ := f.current.Load().(string)
	if f.revoke.CompareAndSwap(true, false) || r.Header.Get("Authorization") != "Bearer "+cur {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.asked.Store(r.URL.Path)
	_, _ = w.Write([]byte(`{"states":[{"n":"fanspeed","v":37}]}`))
}

// cloudSource is a source that signs in the way Blueair's app does, across the two fakes, and reads with the token and the user id.
func cloudSource(login, api string) Source {
	return Source{
		Name: "blueair", URL: api + "/prod", Enabled: true,
		Auth: mcpclient.Auth{Kind: mcpclient.AuthSteps, Sealed: sealedSecrets(map[string]string{"email": stepsEmail, "password": stepsPassword})},
		SignIn: &SignIn{
			Secrets: []string{"email", "password"},
			Values:  []PlainValue{{Name: "app_key", Value: stepsAppKey}},
			Steps: []SignInStep{
				{
					Name: "login", Method: http.MethodPost, URL: login + "/accounts.login", Body: BodyForm,
					Fields:  []Pair{{"apikey", "{value:app_key}"}, {"loginID", "{secret:email}"}, {"password", "{secret:password}"}, {"targetEnv", "mobile"}},
					Results: []StepResult{{Name: "session_token", Path: "sessionInfo.sessionToken"}, {Name: "session_secret", Path: "sessionInfo.sessionSecret"}},
					Errors:  []StepError{{Path: "errorCode", Equals: "206001", Says: "Finish setting up your account in the Blueair app, then test again."}},
				},
				{
					Name: "jwt", Method: http.MethodPost, URL: login + "/accounts.getJWT", Body: BodyForm,
					Fields:  []Pair{{"oauth_token", "{step:session_token}"}, {"secret", "{step:session_secret}"}, {"targetEnv", "mobile"}},
					Results: []StepResult{{Name: "id_token", Path: "id_token"}},
				},
				{
					Name: "token", Method: http.MethodPost, URL: api + "/prod/c/login",
					Headers: []Pair{{"idtoken", "{step:id_token}"}, {"Authorization", "Bearer {step:id_token}"}},
					Results: []StepResult{{Name: "access_token", Path: "access_token"}, {Name: "user_id", From: FromClaim, Path: "access_token.username", Plain: true}},
				},
			},
			Send:    []Pair{{"Authorization", "Bearer {step:access_token}"}},
			Limited: []int{229},
		},
		Every: 300,
		Reads: []Read{{Name: "state", Method: MethodPost, Path: "/c/{auth:user_id}/r/initial", Body: `{"q":"all"}`, Fields: []Field{{Label: "Fan speed", Path: "states[n=fanspeed].v"}}}},
	}
}

// sealedSecrets is the owner's secrets sealed as openPlain opens them.
func sealedSecrets(m map[string]string) string {
	b, _ := json.Marshal(m)
	return "sealed:" + string(b)
}

func stepsSetup(t *testing.T) (*cloudLogin, *cloudAPI, *Reader, *clock, Source) {
	t.Helper()
	c := &clock{t: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)}
	login := &cloudLogin{}
	api := &cloudAPI{now: c.now, life: 24 * time.Hour}
	ls := httptest.NewServer(login)
	as := httptest.NewServer(api)
	t.Cleanup(ls.Close)
	t.Cleanup(as.Close)
	src := cloudSource(ls.URL, as.URL)
	if err := src.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	return login, api, NewReader(plainHTTP{}, openPlain, c.now), c, src
}

// The steps run in order across two hosts, each taking what the one before it gave; the read sends the token and fills the user id in its path.
func TestSteps_SignInAcrossTwoHostsAndRead(t *testing.T) {
	login, api, r, _, src := stepsSetup(t)
	got, err := r.Fetch(context.Background(), src, src.Reads[0])
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got.Values) != 1 || got.Values[0].Value != 37.0 {
		t.Fatalf("values %+v", got.Values)
	}
	if api.asked.Load() != "/prod/c/user-42/r/initial" || login.logins.Load() != 1 || api.trades.Load() != 1 {
		t.Fatalf("asked %v, logins %d, trades %d", api.asked.Load(), login.logins.Load(), api.trades.Load())
	}
}

// One sign-in serves every read while the token lasts; near its end the steps run again; a 401 runs them again once.
func TestSteps_OneSignInServesReadsAndIsRenewed(t *testing.T) {
	login, api, r, c, src := stepsSetup(t)
	for range 3 {
		if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil {
			t.Fatalf("fetch: %v", err)
		}
	}
	if login.logins.Load() != 1 {
		t.Fatalf("logins %d, want one sign-in for three reads", login.logins.Load())
	}
	c.t = c.t.Add(24*time.Hour - 30*time.Second)
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil || login.logins.Load() != 2 {
		t.Fatalf("near the end: %v, logins %d", err, login.logins.Load())
	}
	api.revoke.Store(true)
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil || login.logins.Load() != 3 {
		t.Fatalf("after a 401: %v, logins %d", err, login.logins.Load())
	}
}

// The owner's own phrase answers an error the steps know; any other failure is a fixed phrase. Neither holds a secret, a token or an address.
func TestSteps_FailuresAreFixedPhrases(t *testing.T) {
	login, _, r, _, src := stepsSetup(t)
	login.pending.Store(true)
	_, err := r.Fetch(context.Background(), src, src.Reads[0])
	if err == nil || err.Error() != "Finish setting up your account in the Blueair app, then test again." {
		t.Fatalf("pending: %v", err)
	}
	login.pending.Store(false)
	bad := src
	bad.Auth.Sealed = sealedSecrets(map[string]string{"email": stepsEmail, "password": "wrong"})
	_, err = r.Fetch(context.Background(), bad, bad.Reads[0])
	if !errors.Is(err, ErrSignInAnswer) {
		t.Fatalf("wrong password: %v", err)
	}
	for _, leak := range []string{stepsPassword, "wrong", stepsEmail, "127.0.0.1", "st-1"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("the failure %q names %q", err, leak)
		}
	}
}

// A status the source names as a rate limit stops the source's reads until its floor has passed: nothing is sent in between.
func TestSteps_ARateLimitHoldsTheSource(t *testing.T) {
	login, _, r, c, src := stepsSetup(t)
	login.limited.Store(true)
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); !errors.Is(err, ErrLimited) {
		t.Fatalf("err %v, want ErrLimited", err)
	}
	login.limited.Store(false)
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); !errors.Is(err, ErrLimited) || login.logins.Load() != 1 {
		t.Fatalf("held: %v, logins %d", err, login.logins.Load())
	}
	c.t = c.t.Add(src.Floor() + time.Second)
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil {
		t.Fatalf("after the floor: %v", err)
	}
}

// Test shows each step: whether it worked, which results it found, and the values of plain results only.
func TestSteps_TrySignInReportsEachStep(t *testing.T) {
	_, _, r, _, src := stepsSetup(t)
	got := r.TrySignIn(context.Background(), src)
	if len(got) != 3 || !got[2].OK || got[2].Plain["user_id"] != "user-42" {
		t.Fatalf("outcomes %+v", got)
	}
	if strings.Join(got[0].Found, ",") != "session_token,session_secret" || len(got[0].Plain) != 0 {
		t.Errorf("step 1 %+v: a secret result is named, never shown", got[0])
	}
}

func TestSteps_ValidationRules(t *testing.T) {
	good := cloudSource("https://accounts.eu1.gigya.com", "https://api.example.com")
	if err := good.Validate(); err != nil {
		t.Fatalf("good: %v", err)
	}
	cases := map[string]func(s *Source){
		"no steps":                 func(s *Source) { s.SignIn.Steps = nil },
		"five steps":               func(s *Source) { s.SignIn.Steps = append(s.SignIn.Steps, s.SignIn.Steps[0], s.SignIn.Steps[1]) },
		"a secret in the address":  func(s *Source) { s.SignIn.Steps[0].URL += "?p={secret:password}" },
		"a secret over plain http": func(s *Source) { s.SignIn.Steps[0].URL = "http://accounts.eu1.gigya.com/accounts.login" },
		"an unknown secret":        func(s *Source) { s.SignIn.Steps[0].Fields[1].Value = "{secret:pin}" },
		"a later step's result":    func(s *Source) { s.SignIn.Steps[0].Fields[0].Value = "{step:id_token}" },
		"an unknown value":         func(s *Source) { s.SignIn.Steps[0].Fields[0].Value = "{value:region}" },
		"a result named twice":     func(s *Source) { s.SignIn.Steps[1].Results[0].Name = "session_token" },
		"a bad result path":        func(s *Source) { s.SignIn.Steps[1].Results[0].Path = "a[" },
		"a body on a GET":          func(s *Source) { s.SignIn.Steps[1].Method = http.MethodGet },
		"no header to send":        func(s *Source) { s.SignIn.Send = nil },
		"a secret result in reads": func(s *Source) { s.Reads[0].Path = "/c/{auth:access_token}/r" },
		"an unknown auth value":    func(s *Source) { s.Reads[0].Path = "/c/{auth:nobody}/r" },
		"steps without the kind":   func(s *Source) { s.Auth.Kind = mcpclient.AuthBearer },
		"the kind without steps":   func(s *Source) { s.SignIn = nil },
		"a header with a newline":  func(s *Source) { s.SignIn.Send[0].Value = "Bearer x\r\nX: y" },
		"a value not a choice":     func(s *Source) { s.SignIn.Values[0].Choices = []string{"eu1", "us1"} },
	}
	for name, edit := range cases {
		s := cloudSource("https://accounts.eu1.gigya.com", "https://api.example.com")
		s.SignIn = s.SignIn.clone()
		edit(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}

// Which hosts each secret goes to: the form says it, and a saved secret is never sent to a host it was not given for.
func TestSteps_SecretHosts(t *testing.T) {
	s := cloudSource("https://accounts.eu1.gigya.com", "https://api.example.com")
	got := s.SignIn.SecretHosts()
	if strings.Join(got["password"], ",") != "accounts.eu1.gigya.com" || strings.Join(got["email"], ",") != "accounts.eu1.gigya.com" {
		t.Fatalf("hosts %v", got)
	}
	moved := s.SignIn.clone()
	moved.Steps[0].URL = "https://evil.example/accounts.login"
	if !SecretsMoved(s.SignIn, moved) {
		t.Error("a secret sent to a new host must need typing again")
	}
	if SecretsMoved(s.SignIn, s.SignIn.clone()) {
		t.Error("an unchanged sign-in keeps its secrets")
	}
}
