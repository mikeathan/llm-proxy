package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"context"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/ratelimiter"
	"llm-proxy/models"
	"llm-proxy/utils"
)

// pressRecorder stands in for the remote approvals service: it records the presses it is handed.
type pressRecorder struct {
	mu      sync.Mutex
	presses []string
	// hold, when set, blocks Press until it is closed (a slow Telegram call).
	hold chan struct{}
}

func (p *pressRecorder) Press(_ context.Context, connector, callbackID, messageRef, data string) {
	if p.hold != nil {
		<-p.hold
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.presses = append(p.presses, strings.Join([]string{connector, callbackID, messageRef, data}, "|"))
}

// got is the presses recorded so far, after a short wait: the handler applies a press off the request path.
func (p *pressRecorder) got() []string {
	time.Sleep(100 * time.Millisecond)
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.presses...)
}

type pressRig struct {
	h      *WebhookHandler
	mux    *http.ServeMux
	press  *pressRecorder
	turns  *fakeTurns
	locked bool
}

// newPressRig has a Telegram connector "tg" for chat `chat` (and owner_user_id `owner` when not empty), with the real rate
// limiter, so the limit's behaviour is part of what is tested.
func newPressRig(t *testing.T, chatID, owner string) *pressRig {
	t.Helper()
	settings := map[string]string{"workspace_id": "ws", "chat_id": chatID, models.ConnectorSettingWebhookToken: "s3cret"}
	if owner != "" {
		settings["owner_user_id"] = owner
	}
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true, Settings: settings}
	reg := models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{"tg": cfg}}}
	rig := &pressRig{press: &pressRecorder{}, turns: &fakeTurns{ran: make(chan struct{})}}
	rig.h = &WebhookHandler{Registry: func() models.RegistryData { return reg }, Logger: logging.NewNopLogger(), Turns: rig.turns,
		CommTools: tools.NewCommunicationTools(), Approvals: rig.press, Limiter: ratelimiter.NewLimiter(utils.NewRealClock()),
		LockedDown: func() bool { return rig.locked }}
	rig.mux = http.NewServeMux()
	rig.mux.Handle("POST /api/v1/webhooks/{connector_name}", rig.h)
	return rig
}

func (r *pressRig) post(secret, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/tg", strings.NewReader(body))
	req.Header.Set("X-Webhook-Token", secret)
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	return rec
}

// pressUpdate is Telegram's update for a button press: who pressed, in which chat's message, and the button's data.
func pressUpdate(user, chat int64, data string) string {
	return fmt.Sprintf(`{"callback_query":{"id":"cb1","from":{"id":%d},"data":%q,"message":{"message_id":55,"chat":{"id":%d}}}}`, user, data, chat)
}

func TestWebhookPress_TheOwnersPressReachesTheApprovals(t *testing.T) {
	rig := newPressRig(t, "42", "")
	rec := rig.post("s3cret", pressUpdate(42, 42, "g:abc:a"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rig.press.got(); len(got) != 1 || got[0] != "tg|cb1|55|g:abc:a" {
		t.Errorf("presses = %q, want the connector, callback ID, message and data", got)
	}
	select {
	case <-rig.turns.ran:
		t.Error("a button press started an agent turn")
	case <-time.After(100 * time.Millisecond):
	}
}

// The press is checked the way a message is: the chat of the message the button is on, and the user who pressed it.
func TestWebhookPress_OnlyTheOwnerCanPress(t *testing.T) {
	cases := []struct {
		name, chat, owner string
		user, inChat      int64
		want              bool
	}{
		{"the owner's chat", "42", "", 42, 42, true},
		{"another chat", "42", "", 43, 43, false},
		{"a group member who is not the owner", "-1001", "5", 6, -1001, false},
		{"a group's owner", "-1001", "5", 5, -1001, true},
		{"a group with no owner set", "-1001", "", 5, -1001, false},
	}
	for _, tc := range cases {
		rig := newPressRig(t, tc.chat, tc.owner)
		rec := rig.post("s3cret", pressUpdate(tc.user, tc.inChat, "g:abc:a"))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200 so Telegram does not retry", tc.name, rec.Code)
		}
		if got := len(rig.press.got()) == 1; got != tc.want {
			t.Errorf("%s: pressed = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWebhookPress_NeedsTheSecretAndIsDroppedInLockDown(t *testing.T) {
	rig := newPressRig(t, "42", "")
	if rec := rig.post("wrong", pressUpdate(42, 42, "g:abc:a")); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong secret: status = %d, want 401", rec.Code)
	}
	rig.locked = true
	if rec := rig.post("s3cret", pressUpdate(42, 42, "g:abc:a")); rec.Code != http.StatusOK {
		t.Errorf("lock down: status = %d, want 200 (dropped, not retried)", rec.Code)
	}
	if got := rig.press.got(); len(got) != 0 {
		t.Errorf("presses = %q, want none", got)
	}
}

// A press follows the owner's own message within the second the message limit bounds, and is not refused for it; presses
// have a limit of their own.
func TestWebhookPress_HasItsOwnRateLimit(t *testing.T) {
	rig := newPressRig(t, "42", "")
	if rec := rig.post("s3cret", `{"message":{"text":"","from":{"id":42},"chat":{"id":42}}}`); rec.Code != http.StatusOK {
		t.Fatalf("message: status = %d", rec.Code)
	}
	if rec := rig.post("s3cret", pressUpdate(42, 42, "g:abc:a")); rec.Code != http.StatusOK {
		t.Errorf("a press straight after a message: status = %d, want 200", rec.Code)
	}
	if rec := rig.post("s3cret", pressUpdate(42, 42, "g:abc:d")); rec.Code != http.StatusTooManyRequests {
		t.Errorf("a second press within the interval: status = %d, want 429", rec.Code)
	}
}

// Without the service wired the press is acknowledged and nothing happens.
func TestWebhookPress_WithoutApprovalsIsHarmless(t *testing.T) {
	rig := newPressRig(t, "42", "")
	rig.h.Approvals = nil
	if rec := rig.post("s3cret", pressUpdate(42, 42, "g:abc:a")); rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

// The press is applied off the request path: Telegram is answered at once, so a slow Bot API call cannot make it send the
// same update again.
func TestWebhookPress_AnswersTelegramBeforeThePressIsApplied(t *testing.T) {
	rig := newPressRig(t, "42", "")
	rig.press.hold = make(chan struct{})
	done := make(chan int, 1)
	go func() { done <- rig.post("s3cret", pressUpdate(42, 42, "g:abc:a")).Code }()
	select {
	case code := <-done:
		if code != http.StatusOK {
			t.Errorf("status = %d, want 200", code)
		}
	case <-time.After(time.Second):
		t.Fatal("the webhook waited for the press to be applied")
	}
	close(rig.press.hold)
	if got := rig.press.got(); len(got) != 1 {
		t.Errorf("presses = %q after release, want 1", got)
	}
}

// A call that passes the secret check is noted for the Exposure card; one that fails it is not.
func TestWebhookHandler_NotesOnlyAuthenticatedCalls(t *testing.T) {
	rig := newPressRig(t, "42", "")
	rig.h.Activity = NewWebhookActivity()
	rig.post("wrong", `{}`)
	if d, _ := rig.h.Activity.Snapshot("tg"); !d.IsZero() {
		t.Fatal("a call without the secret was noted as a delivery")
	}
	rig.post("s3cret", `{}`)
	if d, _ := rig.h.Activity.Snapshot("tg"); d.IsZero() {
		t.Fatal("an authenticated call was not noted")
	}
}
