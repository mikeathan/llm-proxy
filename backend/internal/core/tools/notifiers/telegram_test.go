package notifiers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestTelegramNotifier_Send_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Fatalf("expected POST, got %s", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Fatalf("expected form content-type, got %s", r.Header.Get("Content-Type"))
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("chat_id") != "12345" {
			t.Fatalf("expected chat_id=12345, got %s", r.Form.Get("chat_id"))
		}
		if r.Form.Get("text") != "hello" {
			t.Fatalf("expected text=hello, got %s", r.Form.Get("text"))
		}
		if r.Form.Get("parse_mode") != "Markdown" {
			t.Fatalf("expected parse_mode=Markdown, got %s", r.Form.Get("parse_mode"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := &TelegramNotifier{
		Token:  "test-token",
		ChatID: "12345",
		client: srv.Client(),
	}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})

	err := n.Send(context.Background(), "hello")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestTelegramNotifier_Send_MissingCredentials(t *testing.T) {
	tests := []struct {
		name  string
		token string
		chat  string
	}{
		{"empty token", "", "12345"},
		{"empty chat", "token", ""},
		{"both empty", "", ""},
		{"nil client", "token", "12345"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n := &TelegramNotifier{Token: tc.token, ChatID: tc.chat}
			err := n.Send(context.Background(), "msg")
			if err == nil {
				t.Fatal("expected error for missing credentials")
			}
		})
	}
}

func TestTelegramNotifier_Send_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"invalid token"}`))
	}))
	defer srv.Close()

	n := &TelegramNotifier{
		Token:  "bad-token",
		ChatID: "12345",
		client: srv.Client(),
	}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})

	err := n.Send(context.Background(), "msg")
	if err == nil {
		t.Fatal("expected error for API failure")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 in error, got: %v", err)
	}
	// A rejected bot token is operator-actionable → classified terminal.
	if !errors.Is(err, models.ErrToolUnavailable) {
		t.Fatalf("401 must carry models.ErrToolUnavailable for loop classification, got %v", err)
	}
	if got := models.UnavailableReason(err); got != "telegram rejected the bot token (HTTP 401)" {
		t.Errorf("reason = %q, want a short reason for people", got)
	}
}

// newTelegramTestNotifier points a notifier at handler instead of api.telegram.org.
func newTelegramTestNotifier(t *testing.T, handler http.HandlerFunc) *TelegramNotifier {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	n := &TelegramNotifier{Token: "test-token", ChatID: "12345", client: srv.Client()}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	return n
}

func TestTelegramNotifier_Send_RetriesPlainOnParseError(t *testing.T) {
	var modes []string
	n := newTelegramTestNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		modes = append(modes, r.Form.Get("parse_mode"))
		if r.Form.Get("parse_mode") == "Markdown" {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"ok":false,"description":"Bad Request: can't parse entities: Can't find end of the entity"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	if err := n.Send(context.Background(), "snake_case_model_name"); err != nil {
		t.Fatalf("a markup rejection must fall back to plain text, got: %v", err)
	}
	if len(modes) != 2 || modes[0] != "Markdown" || modes[1] != "" {
		t.Fatalf("parse modes = %q, want [Markdown \"\"]", modes)
	}
}

func TestTelegramNotifier_Send_OtherBadRequestIsAnError(t *testing.T) {
	calls := 0
	n := newTelegramTestNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"ok":false,"description":"Bad Request: chat not found"}`))
	})
	if err := n.Send(context.Background(), "msg"); err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("expected chat-not-found error, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("only parse errors may be retried, got %d calls", calls)
	}
}

func TestTelegramNotifier_Send_SplitsLongMessages(t *testing.T) {
	var got []string
	n := newTelegramTestNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = append(got, r.Form.Get("text"))
		w.WriteHeader(http.StatusOK)
	})

	line := strings.Repeat("x", 99) + "\n"
	msg := strings.Repeat(line, 100) // 10,000 chars
	if err := n.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if len(got) < 3 {
		t.Fatalf("expected the message to be split, got %d part(s)", len(got))
	}
	for i, part := range got {
		if len([]rune(part)) > telegramChunkSize {
			t.Errorf("part %d has %d chars, over the %d limit", i, len([]rune(part)), telegramChunkSize)
		}
		for _, l := range strings.Split(part, "\n") {
			if l != "" && len(l) != 99 {
				t.Errorf("part %d was cut mid-line (line of %d chars)", i, len(l))
				break
			}
		}
	}
	if joined := strings.Join(got, "\n"); strings.Count(joined, "x") != 9900 {
		t.Errorf("content lost or duplicated while splitting: %d x's, want 9900", strings.Count(joined, "x"))
	}

	t.Run("one line longer than the limit is hard-split", func(t *testing.T) {
		got = nil
		if err := n.Send(context.Background(), strings.Repeat("y", telegramChunkSize*2+5)); err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 {
			t.Fatalf("got %d parts, want 3", len(got))
		}
	})
}

func TestTelegramNotifier_RegisterWebhook_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Fatalf("expected POST, got %s", r.Method)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("url") != "https://example.com/webhook/tg-1" {
			t.Fatalf("expected url=https://example.com/webhook/tg-1, got %s", r.Form.Get("url"))
		}
		// Button presses (remote approvals) arrive as callback_query updates, which Telegram sends only when asked for.
		if r.Form.Get("allowed_updates") != `["message","callback_query"]` {
			t.Fatalf("expected allowed_updates=[\"message\",\"callback_query\"], got %s", r.Form.Get("allowed_updates"))
		}
		if r.Form.Get("secret_token") != "sec-123" {
			t.Fatalf("expected secret_token=sec-123, got %s", r.Form.Get("secret_token"))
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true,"result":true,"description":"Webhook was set"}`))
	}))
	defer srv.Close()

	n := &TelegramNotifier{Token: "test-token", ChatID: "12345", client: srv.Client()}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})

	err := n.RegisterWebhook(context.Background(), "https://example.com/webhook/tg-1", "sec-123")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestTelegramNotifier_RegisterWebhook_NoSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("secret_token") != "" {
			t.Fatalf("expected no secret_token, got %s", r.Form.Get("secret_token"))
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer srv.Close()

	n := &TelegramNotifier{Token: "test-token", ChatID: "12345", client: srv.Client()}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})

	err := n.RegisterWebhook(context.Background(), "https://example.com/webhook/tg-1", "")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestTelegramNotifier_RegisterWebhook_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":false,"description":"Not authorized"}`))
	}))
	defer srv.Close()

	n := &TelegramNotifier{Token: "bad-token", ChatID: "12345", client: srv.Client()}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})

	err := n.RegisterWebhook(context.Background(), "https://example.com/w", "")
	if err == nil {
		t.Fatal("expected error for API rejection")
	}
	if !strings.Contains(err.Error(), "Not authorized") {
		t.Fatalf("expected 'Not authorized' in error, got: %v", err)
	}
}

func TestTelegramNotifier_GetWebhookInfo_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true,"result":{"url":"https://example.com/w","pending_update_count":3,"last_error_message":"connection timeout"}}`))
	}))
	defer srv.Close()

	n := &TelegramNotifier{Token: "test-token", ChatID: "12345", client: srv.Client()}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})

	info, err := n.GetWebhookInfo(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if info.URL != "https://example.com/w" {
		t.Fatalf("expected URL https://example.com/w, got %s", info.URL)
	}
	if info.PendingUpdates != 3 {
		t.Fatalf("expected 3 pending updates, got %d", info.PendingUpdates)
	}
	if info.LastError != "connection timeout" {
		t.Fatalf("expected 'connection timeout' last error, got %s", info.LastError)
	}
}

func TestTelegramNotifier_GetWebhookInfo_NoWebhook(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true,"result":{"url":"","pending_update_count":0,"last_error_message":""}}`))
	}))
	defer srv.Close()

	n := &TelegramNotifier{Token: "test-token", ChatID: "12345", client: srv.Client()}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})

	info, err := n.GetWebhookInfo(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if info.URL != "" {
		t.Fatalf("expected empty URL for no webhook, got %s", info.URL)
	}
}

func TestTelegramNotifier_DeleteWebhook_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true,"result":true,"description":"Webhook was deleted"}`))
	}))
	defer srv.Close()

	n := &TelegramNotifier{Token: "test-token", ChatID: "12345", client: srv.Client()}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})

	err := n.DeleteWebhook(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestTelegramNotifier_WebhookMethods_MissingCredentials(t *testing.T) {
	t.Run("RegisterWebhook empty token", func(t *testing.T) {
		n := &TelegramNotifier{Token: "", ChatID: "12345", client: http.DefaultClient}
		err := n.RegisterWebhook(context.Background(), "https://example.com/w", "")
		if err == nil {
			t.Fatal("expected error for empty token")
		}
	})
	t.Run("GetWebhookInfo empty token", func(t *testing.T) {
		n := &TelegramNotifier{Token: "", ChatID: "12345", client: http.DefaultClient}
		_, err := n.GetWebhookInfo(context.Background())
		if err == nil {
			t.Fatal("expected error for empty token")
		}
	})
	t.Run("DeleteWebhook nil client", func(t *testing.T) {
		n := &TelegramNotifier{Token: "token", ChatID: "12345"}
		err := n.DeleteWebhook(context.Background())
		if err == nil {
			t.Fatal("expected error for nil client")
		}
	})
}

func TestTelegramFactoryRegistered(t *testing.T) {
	factory, ok := tools.GetConnectorFactory(models.ConnectorTypeTelegram)
	if !ok {
		t.Fatal("expected telegram connector factory to be registered via init()")
	}

	secrets := &fakeSecrets{creds: map[string]string{"connector:my-tg": "bot-token"}}
	cfg := models.ConnectorConfig{
		Type:     models.ConnectorTypeTelegram,
		Settings: map[string]string{"chat_id": "12345"},
	}
	conn, ok := factory("my-tg", cfg, secrets, tools.NewNetworkTools(nil, nil))
	if !ok {
		t.Fatal("expected factory to build connector with valid credentials")
	}
	if conn.Name() != "Telegram" {
		t.Errorf("unexpected connector name: %q", conn.Name())
	}

	// Missing credentials -> ok=false
	badCfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Settings: map[string]string{}}
	if _, ok := factory("my-tg", badCfg, secrets, tools.NewNetworkTools(nil, nil)); ok {
		t.Error("expected factory to reject missing chat_id")
	}
}

type fakeSecrets struct {
	creds map[string]string
}

func (f *fakeSecrets) GetSecret(category, provider string) string {
	return f.creds[category+":"+provider]
}
func (f *fakeSecrets) SetSecret(category, provider, value string) error                { return nil }
func (f *fakeSecrets) DeleteSecret(category, provider string) error                    { return nil }
func (f *fakeSecrets) MaskedSecret(category, provider string) string                   { return "" }
func (f *fakeSecrets) GetProviderKeys(provider string) []models.APIKeyItem             { return nil }
func (f *fakeSecrets) SetProviderKeys(provider string, keys []models.APIKeyItem) error { return nil }
func (f *fakeSecrets) DeleteProviderKey(provider, keyID string) error                  { return nil }
func (f *fakeSecrets) DeleteAllProviderKeys(provider string) error                     { return nil }
func (f *fakeSecrets) MaskedProviderKeys(provider string) []models.APIKeyItem          { return nil }
func (f *fakeSecrets) GetResolvedProviderKey(provider, name string) (string, error)    { return "", nil }
func (f *fakeSecrets) GetResolvedProviderKeyInfo(provider, name string) (*models.ResolvedProviderKeyInfo, error) {
	return nil, nil
}
func (f *fakeSecrets) ResolveMaskedKey(provider, maskedKey string) (string, error) { return "", nil }
func (f *fakeSecrets) Status() models.SecretsStatus                                { return models.SecretsStatus{} }
func (f *fakeSecrets) StartAgain() (string, error)                                 { return "", nil }

// A transport failure's *url.Error embeds the request URL, which carries the
// bot token; none of the Telegram calls may return or log it.
func TestTelegramNotifier_TransportErrorsDoNotLeakToken(t *testing.T) {
	const secret = "123456:SECRET-TOKEN"
	boom := errors.New("connection refused")
	newNotifier := func() *TelegramNotifier {
		return &TelegramNotifier{
			Token:  secret,
			ChatID: "12345",
			client: &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
				return nil, boom
			})},
		}
	}
	ctx := context.Background()
	calls := map[string]func(*TelegramNotifier) error{
		"send":    func(n *TelegramNotifier) error { return n.Send(ctx, "msg") },
		"set":     func(n *TelegramNotifier) error { return n.RegisterWebhook(ctx, "https://x.example/hook", "") },
		"delete":  func(n *TelegramNotifier) error { return n.DeleteWebhook(ctx) },
		"getinfo": func(n *TelegramNotifier) error { _, err := n.GetWebhookInfo(ctx); return err },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call(newNotifier())
			if err == nil {
				t.Fatal("expected a transport error")
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error leaks the bot token: %v", err)
			}
			if !errors.Is(err, boom) {
				t.Errorf("redaction must keep the error chain, got %v", err)
			}
		})
	}
}

// Telegram counts UTF-16 code units, so an emoji is 2: a part of 4000 emoji
// would be 8000 units and be rejected as too long.
func TestSplitMessage_CountsUTF16Units(t *testing.T) {
	text := strings.Repeat("😀", 3000) // 3000 runes, 6000 UTF-16 units
	parts := splitMessage(text, telegramChunkSize)
	if len(parts) < 2 {
		t.Fatalf("emoji text of 6000 units must be split, got %d part(s)", len(parts))
	}
	for i, p := range parts {
		if n := utf16Len(p); n > telegramChunkSize {
			t.Errorf("part %d is %d UTF-16 units, over the %d limit", i, n, telegramChunkSize)
		}
	}
	if strings.Join(parts, "") != text {
		t.Error("splitting lost or altered characters")
	}
}

func TestTelegramNotifier_Send_RetriesOnceAfterRateLimit(t *testing.T) {
	calls := 0
	n := newTelegramTestNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":429,"parameters":{"retry_after":0}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	if err := n.Send(context.Background(), "hello"); err != nil {
		t.Fatalf("a rate-limited send must succeed after the retry: %v", err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestTelegramNotifier_Send_DoesNotWaitOutALongRateLimit(t *testing.T) {
	calls := 0
	n := newTelegramTestNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":429,"parameters":{"retry_after":3600}}`))
	})
	err := n.Send(context.Background(), "hello")
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("expected a 429 error, got %v", err)
	}
	if calls != 1 {
		t.Errorf("a wait over the cap must not be retried, calls = %d", calls)
	}
}

// A reminder is the user's own text: it must reach Telegram without Markdown
// parsing, or `[bank](https://evil.example)` arrives as a link.
func TestTelegramNotifier_SendPlain_SendsNoParseMode(t *testing.T) {
	var modes []string
	var texts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		modes = append(modes, r.Form.Get("parse_mode"))
		texts = append(texts, r.Form.Get("text"))
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	n := newTestTelegram(t, srv)
	if err := n.SendPlain(context.Background(), "[bank](https://evil.example) *now*"); err != nil {
		t.Fatalf("SendPlain: %v", err)
	}
	if len(modes) != 1 || modes[0] != "" || texts[0] != "[bank](https://evil.example) *now*" {
		t.Fatalf("modes=%v texts=%v, want one request with no parse_mode and the text unchanged", modes, texts)
	}
}

func newTestTelegram(t *testing.T, srv *httptest.Server) *TelegramNotifier {
	t.Helper()
	n := &TelegramNotifier{Token: "test-token", ChatID: "12345", client: srv.Client()}
	n.client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	return n
}

var _ tools.InteractiveSender = (*TelegramNotifier)(nil)

// Buttons ride on a plain-text message (no parse mode: the text may hold a command or a path), and the message's ID comes
// back as the reference for a later update.
func TestTelegramNotifier_SendWithActions(t *testing.T) {
	var form map[string][]string
	n := newTelegramTestNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/sendMessage") {
			t.Errorf("path = %s, want sendMessage", r.URL.Path)
		}
		_ = r.ParseForm()
		form = r.PostForm
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":77}}`))
	})
	ref, err := n.SendWithActions(context.Background(), "rm -rf *.tmp", []tools.Action{{Label: "Approve", Data: "g:abc:a"}, {Label: "Deny", Data: "g:abc:d"}})
	if err != nil || ref != "77" {
		t.Fatalf("ref, err = %q, %v; want 77, nil", ref, err)
	}
	if got := form["parse_mode"]; len(got) != 0 {
		t.Errorf("parse_mode = %v, want none", got)
	}
	if form["chat_id"][0] != "12345" || form["text"][0] != "rm -rf *.tmp" {
		t.Errorf("form = %v", form)
	}
	want := `{"inline_keyboard":[[{"text":"Approve","callback_data":"g:abc:a"},{"text":"Deny","callback_data":"g:abc:d"}]]}`
	if got := form["reply_markup"][0]; got != want {
		t.Errorf("reply_markup = %s, want %s", got, want)
	}
}

// Telegram refuses callback data over 64 bytes; that is caught before anything is sent.
func TestTelegramNotifier_SendWithActionsRefusesLongData(t *testing.T) {
	n := newTelegramTestNotifier(t, func(http.ResponseWriter, *http.Request) { t.Error("a request was sent") })
	_, err := n.SendWithActions(context.Background(), "x", []tools.Action{{Label: "Go", Data: strings.Repeat("a", 65)}})
	if err == nil {
		t.Fatal("want an error for callback data over 64 bytes")
	}
}

func TestTelegramNotifier_UpdateMessageRemovesTheButtons(t *testing.T) {
	var form map[string][]string
	n := newTelegramTestNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/editMessageText") {
			t.Errorf("path = %s, want editMessageText", r.URL.Path)
		}
		_ = r.ParseForm()
		form = r.PostForm
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	if err := n.UpdateMessage(context.Background(), "77", "Approved ✓"); err != nil {
		t.Fatal(err)
	}
	if form["chat_id"][0] != "12345" || form["message_id"][0] != "77" || form["text"][0] != "Approved ✓" {
		t.Errorf("form = %v", form)
	}
	if got := form["reply_markup"][0]; got != `{"inline_keyboard":[]}` {
		t.Errorf("reply_markup = %s, want an empty keyboard", got)
	}
	if len(form["parse_mode"]) != 0 {
		t.Errorf("parse_mode = %v, want none", form["parse_mode"])
	}
}

func TestTelegramNotifier_AnswerCallback(t *testing.T) {
	var form map[string][]string
	n := newTelegramTestNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/answerCallbackQuery") {
			t.Errorf("path = %s, want answerCallbackQuery", r.URL.Path)
		}
		_ = r.ParseForm()
		form = r.PostForm
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	if err := n.AnswerCallback(context.Background(), "cb1", "Approved"); err != nil {
		t.Fatal(err)
	}
	if form["callback_query_id"][0] != "cb1" || form["text"][0] != "Approved" {
		t.Errorf("form = %v", form)
	}
}

func TestTelegramNotifier_InteractiveCallsReportAnAPIError(t *testing.T) {
	n := newTelegramTestNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"ok":false,"description":"message to edit not found"}`))
	})
	if err := n.UpdateMessage(context.Background(), "1", "x"); err == nil {
		t.Error("UpdateMessage: want an error")
	}
	if err := n.AnswerCallback(context.Background(), "1", "x"); err == nil {
		t.Error("AnswerCallback: want an error")
	}
	if _, err := n.SendWithActions(context.Background(), "x", nil); err == nil {
		t.Error("SendWithActions: want an error")
	}
}

func TestTelegramNotifier_GetWebhookInfo_ClassifiesLastError(t *testing.T) {
	n := &TelegramNotifier{Token: "test-token", ChatID: "1", client: &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		body := `{"ok":true,"result":{"url":"https://a.example/w","last_error_date":1700000000,"last_error_message":"Wrong response from the webhook: 502 Bad Gateway","allowed_updates":["message","callback_query"]}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}}
	info, err := n.GetWebhookInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.ErrorCode != WebhookOriginDown && info.ErrorCode != WebhookServerError {
		t.Fatalf("502 should classify as origin_down/server_error, got %q", info.ErrorCode)
	}
	if info.LastErrorDate != 1700000000 || len(info.AllowedUpdates) != 2 {
		t.Fatalf("date/allowed_updates not carried: %+v", info)
	}
}

func TestTelegramNotifier_RegisterWebhook_RefusesAnAddressTelegramCannotUse(t *testing.T) {
	called := false
	n := &TelegramNotifier{Token: "t", ChatID: "1", client: &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, io.EOF
	})}}
	err := n.RegisterWebhook(context.Background(), "http://192.168.1.5/x", "s")
	if err == nil || called {
		t.Fatalf("err=%v called=%v: a refused address must fail before any call to Telegram", err, called)
	}
	if !strings.Contains(err.Error(), WebhookNeedsHTTPS) {
		t.Errorf("the error should carry the code: %v", err)
	}
}

func TestTelegramNotifier_SetCommands_SendsOnlyValidCommands(t *testing.T) {
	var sent url.Values
	n := &TelegramNotifier{Token: "t", ChatID: "1", client: &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(req.URL.Path, "/setMyCommands") {
			t.Errorf("path %s", req.URL.Path)
		}
		b, _ := io.ReadAll(req.Body)
		sent, _ = url.ParseQuery(string(b))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: http.Header{}}, nil
	})}}
	err := n.SetCommands(context.Background(), []BotCommand{
		{"new", "Start a new conversation"},
		{"Remind", "uppercase is refused by Telegram"},
		{"waytoolongcommandnamewaytoolongcommandname", "x"},
		{"empty", ""},
		{"run", strings.Repeat("d", 300)},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]string
	if err := json.Unmarshal([]byte(sent.Get("commands")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0]["command"] != "new" || got[1]["command"] != "remind" || got[2]["command"] != "run" {
		t.Fatalf("commands = %v", got)
	}
	if len(got[2]["description"]) > 256 {
		t.Errorf("description over 256: %d", len(got[2]["description"]))
	}
}

// Registering by hand drops what Telegram queued; the restart's re-registration keeps it.
func TestTelegramNotifier_RestoreWebhook_KeepsPendingUpdates(t *testing.T) {
	send := func(call func(n *TelegramNotifier) error) url.Values {
		var sent url.Values
		n := &TelegramNotifier{Token: "t", ChatID: "1", client: &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			b, _ := io.ReadAll(req.Body)
			sent, _ = url.ParseQuery(string(b))
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: http.Header{}}, nil
		})}}
		if err := call(n); err != nil {
			t.Fatal(err)
		}
		return sent
	}
	const addr = "https://bot.example.com/api/v1/webhooks/tg"
	if got := send(func(n *TelegramNotifier) error { return n.RegisterWebhook(context.Background(), addr, "s") }); got.Get("drop_pending_updates") != "true" {
		t.Errorf("a manual Register should drop the queue, got %q", got.Get("drop_pending_updates"))
	}
	got := send(func(n *TelegramNotifier) error { return n.RestoreWebhook(context.Background(), addr, "s") })
	if got.Get("drop_pending_updates") != "" || got.Get("url") != addr || got.Get("allowed_updates") != `["message","callback_query"]` {
		t.Errorf("restore = %v", got)
	}
}
