package notifiers

import "testing"

// The strings are what Telegram's servers say in last_error_message and in a setWebhook refusal, as met in practice: the Bot
// API page documents the fields but gives no example text, so matching is by substring, case-insensitive, and anything
// unknown is "other" (shown to the person as Telegram wrote it).
func TestClassifyWebhookProblem(t *testing.T) {
	cases := []struct {
		message string
		want    string
	}{
		{"Connection timed out", WebhookTimeout},
		{"Read timeout expired", WebhookTimeout},
		{"Connection refused", WebhookRefused},
		{"Failed to resolve host: Name or service not known", WebhookDNS},
		{"Failed to resolve host: No address associated with hostname", WebhookDNS},
		{"SSL error {336031996, error:140000DB:SSL routines:SSL routines:unsafe legacy renegotiation disabled}", WebhookTLS},
		{"SSL error {...certificate verify failed}", WebhookTLS},
		{"Wrong response from the webhook: 401 Unauthorized", WebhookUnauthorized},
		{"Wrong response from the webhook: 403 Forbidden", WebhookForbidden},
		{"Wrong response from the webhook: 404 Not Found", WebhookNotFound},
		{"Wrong response from the webhook: 429 Too Many Requests", WebhookRateLimited},
		{"Wrong response from the webhook: 500 Internal Server Error", WebhookServerError},
		{"Wrong response from the webhook: 502 Bad Gateway", WebhookOriginDown},
		{"Wrong response from the webhook: 503 Service Unavailable", WebhookOriginDown},
		{"Wrong response from the webhook: 504 Gateway Timeout", WebhookOriginDown},
		{"Wrong response from the webhook: 530 <none>", WebhookOriginDown},
		{"Wrong response from the webhook: 1033", WebhookOriginDown},
		{"Bad Request: bad webhook: HTTPS url must be provided for webhook", WebhookNeedsHTTPS},
		{"Bad Request: bad webhook: Webhook can be set up only on ports 80, 88, 443 or 8443", WebhookBadPort},
		{"Bad Request: bad webhook: Failed to resolve host: Name or service not known", WebhookDNS},
		{"Unauthorized", WebhookBotToken},
		{"Not Found", WebhookBotToken},
		{"something Telegram has never said before", WebhookOther},
		{"", ""},
	}
	for _, tc := range cases {
		if got := ClassifyWebhookProblem(tc.message); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.message, got, tc.want)
		}
	}
}

// The classifier never panics and never claims a code for text that merely mentions a number.
func TestClassifyWebhookProblem_OnlyTheWebhookResponseIsAStatus(t *testing.T) {
	if got := ClassifyWebhookProblem("Retry in 404 seconds"); got != WebhookOther {
		t.Errorf("got %q, want other", got)
	}
}

func TestCheckWebhookAddress(t *testing.T) {
	cases := []struct {
		url      string
		wantCode string
	}{
		{"https://bot.example.com/api/v1/webhooks/tg", ""},
		{"https://box.tail1234.ts.net/api/v1/webhooks/tg", ""},
		{"https://box.tail1234.ts.net:8443/api/v1/webhooks/tg", ""},
		{"http://bot.example.com/x", WebhookNeedsHTTPS},
		{"bot.example.com/x", WebhookNeedsHTTPS},
		{"https://bot.example.com:3000/x", WebhookBadPort},
		{"https://localhost/x", WebhookUnreachable},
		{"https://192.168.1.5/x", WebhookUnreachable},
		{"https://[::1]/x", WebhookUnreachable},
		{"https://vertex.local/x", WebhookUnreachable},
		{"https://myhost/x", WebhookUnreachable},
	}
	for _, tc := range cases {
		got, msg := CheckWebhookAddress(tc.url)
		if got != tc.wantCode {
			t.Errorf("%s: code %q want %q (%s)", tc.url, got, tc.wantCode, msg)
		}
		if got != "" && msg == "" {
			t.Errorf("%s: a refusal needs a plain-language message", tc.url)
		}
	}
}

func TestCheckWebhookAddress_QuickTunnelWarns(t *testing.T) {
	code, msg := CheckWebhookAddress("https://random-words.trycloudflare.com/x")
	if code != "" || msg == "" {
		t.Fatalf("a quick tunnel is allowed with a warning, got code %q msg %q", code, msg)
	}
}
