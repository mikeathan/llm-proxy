package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testToken = "tok-secret-123"

func newTestClient(url string) Client {
	return Client{BaseURL: url, Token: testToken, Model: "m", Temperature: 0.2, HTTP: http.DefaultClient, Sleep: func(time.Duration) {}}
}

func TestCompleteReadsReplyAndUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != chatPath || r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("path %q, auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Model != "m" || len(req.Messages) != 2 || req.MaxTokens != maxReplyTokens {
			t.Errorf("request %+v (%v)", req, err)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"OK"}}],"usage":{"prompt_tokens":37,"completion_tokens":16}}`))
	}))
	defer srv.Close()
	got, err := newTestClient(srv.URL).Complete(context.Background(), "s", "u")
	if err != nil || got.Text != "OK" || got.PromptTokens != 37 || got.CompletionTokens != 16 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCompleteRetriesTransientOnly(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		attempts int
	}{
		{"server error is retried", http.StatusBadGateway, maxAttempts},
		{"rate limit is retried", http.StatusTooManyRequests, maxAttempts},
		{"bad request is not", http.StatusBadRequest, 1},
		{"unauthorized is not", http.StatusUnauthorized, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(`{"error":"no"}`))
			}))
			defer srv.Close()
			if _, err := newTestClient(srv.URL).Complete(context.Background(), "s", "u"); err == nil {
				t.Fatal("want an error")
			}
			if calls != c.attempts {
				t.Fatalf("%d calls, want %d", calls, c.attempts)
			}
		})
	}
}

func TestCompleteRecoversAfterATransientFailure(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"fine"}}],"usage":{}}`))
	}))
	defer srv.Close()
	got, err := newTestClient(srv.URL).Complete(context.Background(), "s", "u")
	if err != nil || got.Text != "fine" || calls != 2 {
		t.Fatalf("got %+v, %v after %d calls", got, err, calls)
	}
}

func TestCompleteNeverPrintsTheToken(t *testing.T) {
	c := newTestClient("http://127.0.0.1:1")
	_, err := c.Complete(context.Background(), "s", "u")
	if err == nil || strings.Contains(err.Error(), testToken) {
		t.Fatalf("error %v", err)
	}
	if got := redact(errString("boom "+testToken), testToken); strings.Contains(got.Error(), testToken) {
		t.Fatalf("redact left the token: %v", got)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// A local model answers 202 {"status":"starting"} while it loads: that is waiting, not failing, and it takes far longer than a server error.
func TestCompleteWaitsForAModelThatIsStarting(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls <= maxAttempts+2 {
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"status":"starting"}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	r, err := newTestClient(srv.URL).Complete(context.Background(), "s", "u")
	if err != nil || r.Text != "ok" {
		t.Fatalf("reply %q, err %v after %d calls", r.Text, err, calls)
	}
}

func TestParseResponseRefusals(t *testing.T) {
	if _, err := parseResponse(http.StatusOK, []byte(`{"choices":[]}`), 0); err == nil {
		t.Fatal("no choices must be refused")
	}
	if _, err := parseResponse(http.StatusOK, []byte(`not json`), 0); err == nil {
		t.Fatal("bad json must be refused")
	}
}

func TestClientSendsTheTokenBudgetItWasGiven(t *testing.T) {
	var got struct {
		MaxTokens int `json:"max_tokens"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	c := newTestClient(srv.URL)
	if _, err := c.Complete(context.Background(), "s", "u"); err != nil || got.MaxTokens != maxReplyTokens {
		t.Fatalf("default budget: %d err=%v", got.MaxTokens, err)
	}
	c.MaxTokens = 12000
	if _, err := c.Complete(context.Background(), "s", "u"); err != nil || got.MaxTokens != 12000 {
		t.Fatalf("set budget: %d err=%v", got.MaxTokens, err)
	}
}
