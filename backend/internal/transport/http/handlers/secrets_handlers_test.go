package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"llm-proxy/internal/testing/mocks"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

func newToolSecretDeleteHandler(store *mocks.MockSecretsStore) *handlers.SecretsHandlers {
	return handlers.NewSecretsHandlers(&mocks.MockAdminService{
		SecretsFunc: func() models.SecretsStore { return store },
	})
}

func TestAdminToolSecretDeleteHandler_ClearsSecret(t *testing.T) {
	var gotCategory, gotProvider string
	store := &mocks.MockSecretsStore{
		DeleteSecretFunc: func(category, provider string) error {
			gotCategory, gotProvider = category, provider
			return nil
		},
		// After a successful delete the store reports no secret.
		MaskedSecretFunc: func(category, provider string) string { return "" },
	}

	req := httptest.NewRequest(http.MethodDelete, "/admin/api/secrets/tools?category=search&provider=tavily", nil)
	rec := httptest.NewRecorder()
	newToolSecretDeleteHandler(store).AdminToolSecretDeleteHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotCategory != "search" || gotProvider != "tavily" {
		t.Errorf("store called with (%q, %q), want (search, tavily)", gotCategory, gotProvider)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["secret"] != "" {
		t.Errorf("secret = %q, want empty after delete", body["secret"])
	}
}

// An empty secret is not a credential: accepting it would silently wipe a
// working key (a stray or malformed PUT would clear the provider). Clearing is
// DELETE's job.
func TestAdminToolSecretPutHandler_RejectsEmptySecret(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"empty string", `{"secret":""}`},
		{"whitespace only", `{"secret":"   "}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			store := &mocks.MockSecretsStore{
				SetSecretFunc: func(category, provider, value string) error {
					called = true
					return nil
				},
			}

			req := httptest.NewRequest(http.MethodPut, "/admin/api/secrets/tools?category=search&provider=tavily", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			newToolSecretDeleteHandler(store).AdminToolSecretPutHandler(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if called {
				t.Error("an empty secret must not reach the store")
			}
		})
	}
}

// A malformed request must not reach the store: a missing parameter would
// otherwise delete the wrong (or an empty-category) secret.
func TestAdminToolSecretDeleteHandler_RejectsMissingParams(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
	}{
		{"missing provider", "?category=search"},
		{"missing category", "?provider=tavily"},
		{"missing both", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			store := &mocks.MockSecretsStore{
				DeleteSecretFunc: func(category, provider string) error {
					called = true
					return nil
				},
			}

			req := httptest.NewRequest(http.MethodDelete, "/admin/api/secrets/tools"+tc.query, nil)
			rec := httptest.NewRecorder()
			newToolSecretDeleteHandler(store).AdminToolSecretDeleteHandler(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if called {
				t.Error("store must not be called when a parameter is missing")
			}
		})
	}
}

func TestSecretsStatusAndStartAgain(t *testing.T) {
	state := models.SecretsUnreadable
	store := &mocks.MockSecretsStore{
		StatusFunc: func() models.SecretsStatus { return models.SecretsStatus{State: state} },
		StartAgainFunc: func() (string, error) {
			if state == models.SecretsOK {
				return "", models.ErrSecretsReadable
			}
			state = models.SecretsOK
			return "secrets.json.unreadable-x", nil
		},
	}
	h := newToolSecretDeleteHandler(store)
	call := func(f http.HandlerFunc) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		f(rec, httptest.NewRequest(http.MethodPost, "/", nil))
		return rec
	}
	if rec := call(h.StatusHandler); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"unreadable"`) {
		t.Errorf("status: %d %s", rec.Code, rec.Body)
	}
	if rec := call(h.StartAgainHandler); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"ok"`) {
		t.Errorf("start again: %d %s", rec.Code, rec.Body)
	}
	if rec := call(h.StartAgainHandler); rec.Code != http.StatusConflict {
		t.Errorf("a store that works must be refused: %d", rec.Code)
	}
}

// A refusal a person can act on is a 4xx with its own sentence, not a server error.
func TestAdminProviderKeysPut_ReportsWhyItRefused(t *testing.T) {
	for want, err := range map[int]error{
		http.StatusConflict:            models.ErrSecretsUnreadable,
		http.StatusBadRequest:          models.ErrMaskedKeyUnknown,
		http.StatusInternalServerError: http.ErrBodyNotAllowed,
	} {
		store := &mocks.MockSecretsStore{SetProviderKeysFunc: func(string, []models.APIKeyItem) error { return err }}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/admin/api/secrets/keys?provider=openai", strings.NewReader("[]"))
		req.Header.Set("Content-Type", "application/json")
		newToolSecretDeleteHandler(store).AdminProviderKeysPutHandler(rec, req)
		if rec.Code != want {
			t.Errorf("%v: status %d, want %d", err, rec.Code, want)
		}
	}
}
