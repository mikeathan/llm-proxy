package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"llm-proxy/internal/platform/logging"
	api "llm-proxy/internal/transport/http"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// What a caller outside the LAN gets from the webhook route, through the real router and the Guard: the facts the tunnel
// guide (docs/guides/webhook-tunnels.md) tells a person to check with curl. If one of these changes, change the guide and
// frontend/src/constants/webhookProblems.ts with it.
func TestWebhookRoute_WhatATunnelCheckSees(t *testing.T) {
	reg := models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{
		"tg": {Type: models.ConnectorTypeTelegram, Enabled: true, Settings: map[string]string{
			models.ConnectorSettingWebhookToken: "s3cret", "workspace_id": "w", "chat_id": "42"}},
	}}}
	hs := zeroHandlerSet()
	hs.Webhook = &handlers.WebhookHandler{Registry: func() models.RegistryData { return reg }, Logger: logging.NewNopLogger()}
	h := api.Guard(buildRouter(hs), api.GuardConfig{Hostname: "vertex", AllowedHosts: func() []string { return nil }})

	do := func(method, path, host, token string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		req.Host = host
		if token != "" {
			req.Header.Set("X-Webhook-Token", token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	const tunnel = "bot.example.com"
	cases := []struct {
		name, method, path, token string
		want                      int
	}{
		{"real connector, no secret: the app refuses it", "POST", "/api/v1/webhooks/tg", "", http.StatusUnauthorized},
		{"real connector, wrong secret", "POST", "/api/v1/webhooks/tg", "nope", http.StatusUnauthorized},
		{"unknown connector answers 404 before any secret is checked", "POST", "/api/v1/webhooks/x", "", http.StatusNotFound},
		{"a GET is not a webhook call", "GET", "/api/v1/webhooks/tg", "", http.StatusMethodNotAllowed},
		{"the right secret is accepted (an empty update is ignored)", "POST", "/api/v1/webhooks/tg", "s3cret", http.StatusOK},
		{"the admin shell is refused on a tunnel host", "GET", "/admin/", "", http.StatusMisdirectedRequest},
		{"the admin API is refused on a tunnel host", "GET", "/admin/api/state", "", http.StatusMisdirectedRequest},
	}
	for _, tc := range cases {
		if got := do(tc.method, tc.path, tunnel, tc.token); got != tc.want {
			t.Errorf("%s: %s %s = %d, want %d", tc.name, tc.method, tc.path, got, tc.want)
		}
	}
}
