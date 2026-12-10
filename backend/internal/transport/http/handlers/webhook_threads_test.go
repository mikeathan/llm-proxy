package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/chat"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// conversationLog records the conversation ID of every turn; each turn runs in its own goroutine, so the test waits
// on a channel instead of reading a field.
type conversationLog struct {
	ids chan string
}

func (c *conversationLog) Run(_ context.Context, req *chat.Request, _ logging.Logger) (chat.ExecuteResult, error) {
	c.ids <- req.ConversationID
	return chat.ExecuteResult{}, nil
}

// threadRig posts Telegram messages from one chat to one handler, with a clock the test moves.
type threadRig struct {
	t     *testing.T
	h     *WebhookHandler
	mux   *http.ServeMux
	log   *conversationLog
	conn  *sentTo
	conn2 *sentTo
	now   time.Time
}

func newThreadRig(t *testing.T, continuityHours string) *threadRig {
	t.Helper()
	settings := map[string]string{"workspace_id": "ws", "chat_id": "42", models.ConnectorSettingWebhookToken: "s3cret"}
	if continuityHours != "" {
		settings["continuity_hours"] = continuityHours
	}
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true, Settings: settings}
	// Two more connectors in the same workspace and with the same window: another bot for the same chat, and a bot for
	// a different person's chat.
	bot := func(chat string) models.ConnectorConfig {
		extra := map[string]string{"workspace_id": "ws", "chat_id": chat, models.ConnectorSettingWebhookToken: "s3cret"}
		if continuityHours != "" {
			extra["continuity_hours"] = continuityHours
		}
		return models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true, Settings: extra}
	}
	reg := models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{
		"tg": cfg, "tg2": bot("42"), "tg3": bot("77")}}}
	rig := &threadRig{t: t, log: &conversationLog{ids: make(chan string, 8)}, conn: &sentTo{}, conn2: &sentTo{}, now: time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)}
	comm := tools.NewCommunicationTools()
	comm.AddConnector("tg", "telegram", rig.conn)
	comm.AddConnector("tg2", "telegram", rig.conn2)
	comm.AddConnector("tg3", "telegram", rig.conn2)
	rig.h = &WebhookHandler{Registry: func() models.RegistryData { return reg }, Logger: logging.NewNopLogger(), Turns: rig.log, CommTools: comm}
	rig.h.threads.now = func() time.Time { return rig.now }
	rig.mux = http.NewServeMux()
	rig.mux.Handle("POST /api/v1/webhooks/{connector_name}", rig.h)
	return rig
}

// say posts a message from the owner's chat `after` later than the last one and returns the conversation its turn ran in
// ("" when no turn ran).
func (r *threadRig) say(after time.Duration, text string) string {
	return r.sayOn("tg", 42, after, text)
}

// sayOn is say on a given connector, from that connector's chat.
func (r *threadRig) sayOn(connector string, chat int, after time.Duration, text string) string {
	r.t.Helper()
	r.now = r.now.Add(after)
	body := fmt.Sprintf(`{"message":{"text":%q,"chat":{"id":%d}}}`, text, chat)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/"+connector, strings.NewReader(body))
	req.Header.Set("X-Webhook-Token", "s3cret")
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		r.t.Fatalf("status = %d", rec.Code)
	}
	select {
	case id := <-r.log.ids:
		return id
	case <-time.After(200 * time.Millisecond):
		return ""
	}
}

// With continuity off (the default) every message gets its own conversation, as before.
func TestWebhookThreads_OffByDefaultEveryMessageIsFresh(t *testing.T) {
	rig := newThreadRig(t, "")
	first, second := rig.say(0, "hi"), rig.say(time.Minute, "again")
	if first == "" || first == second {
		t.Errorf("conversations %q and %q, want two different ones", first, second)
	}
	if !strings.HasPrefix(first, "wb_telegram_42_") {
		t.Errorf("conversation %q lost the wb_telegram_<chat>_ prefix the UI groups by", first)
	}
}

// With a window, messages continue one conversation while each arrives within the window of the one before; a longer
// gap starts a new one.
func TestWebhookThreads_MessagesInsideTheWindowShareAConversation(t *testing.T) {
	rig := newThreadRig(t, "6")
	first := rig.say(0, "hi")
	second := rig.say(5*time.Hour, "and then?")
	third := rig.say(5*time.Hour, "one more") // 10 h after the first, 5 h after the last: the window slides
	if first == "" || second != first || third != first {
		t.Errorf("conversations %q, %q, %q, want one", first, second, third)
	}
	fourth := rig.say(7*time.Hour, "back again")
	if fourth == "" || fourth == first {
		t.Errorf("after a 7 h gap the conversation is %q, want a new one", fourth)
	}
}

// /new starts a new conversation on request, says so, and is not sent to the agent.
func TestWebhookThreads_NewStartsAFreshConversation(t *testing.T) {
	rig := newThreadRig(t, "6")
	first := rig.say(0, "hi")
	if got := rig.say(time.Minute, "/new"); got != "" {
		t.Errorf("/new reached the agent in conversation %q", got)
	}
	if sent := rig.conn.sentMessages(); len(sent) != 1 || !strings.Contains(sent[0], "new conversation") {
		t.Errorf("connector was sent %q, want one line about the new conversation", sent)
	}
	if next := rig.say(time.Minute, "hello"); next == "" || next == first {
		t.Errorf("after /new the conversation is %q, want one other than %q", next, first)
	}
}

// A window that is not a positive number of hours leaves continuity off.
func TestWebhookThreads_BadWindowMeansOff(t *testing.T) {
	for _, v := range []string{"abc", "0", "-3", " "} {
		rig := newThreadRig(t, v)
		if a, b := rig.say(0, "x"), rig.say(time.Minute, "y"); a == b {
			t.Errorf("continuity_hours=%q shared conversation %q", v, a)
		}
	}
}

// The same chat on a second bot of the workspace continues one conversation (a Telegram private chat has the person's own
// ID through every bot), and the answer still goes back through the connector the message came on. A different chat in the
// workspace never shares it, and /new closes only its own chat's conversation.
func TestWebhookThreads_OneConversationPerChatAcrossBots(t *testing.T) {
	rig := newThreadRig(t, "6")
	first := rig.sayOn("tg", 42, 0, "hi")
	same := rig.sayOn("tg2", 42, time.Hour, "now from my other bot")
	if first == "" || same != first {
		t.Errorf("the same chat on two bots: conversations %q and %q, want one", first, same)
	}
	other := rig.sayOn("tg3", 77, time.Minute, "someone else")
	if other == "" || other == first {
		t.Errorf("a different chat got %q, which must not be %q", other, first)
	}
	rig.sayOn("tg3", 77, time.Minute, "/new")
	if again := rig.sayOn("tg", 42, time.Minute, "hello"); again != first {
		t.Errorf("/new from another chat closed this chat's conversation: %q, want %q", again, first)
	}
}
