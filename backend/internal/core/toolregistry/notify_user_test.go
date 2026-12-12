package toolregistry

import (
	"context"
	"errors"
	"testing"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/attention"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

// sendCounter is a connector that records what it was sent and can be made to fail.
type sendCounter struct {
	sent []string
	err  error
}

func (s *sendCounter) Name() string { return "Telegram" }
func (s *sendCounter) Send(_ context.Context, message string) error {
	if s.err != nil {
		return s.err
	}
	s.sent = append(s.sent, message)
	return nil
}

func notifyCall(args string) proxy.ToolCall {
	return proxy.ToolCall{Function: proxy.FunctionCall{Name: models.ToolNotifyUser, Arguments: args}}
}

// Pins what the model is told today: a sent message answers the fixed sentence, and an error means the message was NOT delivered.
func TestNotifyUser_SentAnswersTheFixedSentence(t *testing.T) {
	comm := tools.NewCommunicationTools()
	conn := &sendCounter{}
	comm.AddConnector("tg", "telegram", conn)
	r := NewLocalToolRegistry(nil, comm, nil, nil, nil, nil)

	got, err := r.ExecuteTool(context.Background(), notifyCall(`{"message":"build done"}`))
	if err != nil || got != "Notification sent successfully" {
		t.Fatalf("got %v, %v", got, err)
	}
	if len(conn.sent) != 1 || conn.sent[0] != "build done" {
		t.Fatalf("sent %v", conn.sent)
	}
}

func TestNotifyUser_FailureIsAnErrorNotASuccess(t *testing.T) {
	comm := tools.NewCommunicationTools()
	comm.AddConnector("tg", "telegram", &sendCounter{err: errors.New("telegram is down")})
	r := NewLocalToolRegistry(nil, comm, nil, nil, nil, nil)

	got, err := r.ExecuteTool(context.Background(), notifyCall(`{"message":"x"}`))
	if err == nil || got == "Notification sent successfully" {
		t.Fatalf("a failed send must be an error, got %v, %v", got, err)
	}
}

type fakeGate struct {
	out attention.Outcome
	err error
	got []attention.Notice
}

func (f *fakeGate) Submit(_ context.Context, n attention.Notice) (attention.Outcome, error) {
	f.got = append(f.got, n)
	return f.out, f.err
}

// With the gate on, a held message answers "not sent now" (neither success nor error); a delivered one answers the usual sentence.
func TestNotifyUser_ThroughTheGate(t *testing.T) {
	comm := tools.NewCommunicationTools()
	r := NewLocalToolRegistry(nil, comm, nil, nil, nil, nil)

	gate := &fakeGate{out: attention.Held}
	r.Attention = gate
	unattended := models.WithUnattendedRun(context.Background())
	got, err := r.ExecuteTool(unattended, notifyCall(`{"message":"late news","connector":"telegram"}`))
	if err != nil || got != prompts.NotifyHeldResult {
		t.Fatalf("held: %v, %v", got, err)
	}
	if len(gate.got) != 1 || gate.got[0].Body != "late news" || gate.got[0].Connector != "telegram" || gate.got[0].Urgency != attention.UrgencyNormal || gate.got[0].Source != "agent" {
		t.Fatalf("notice %+v", gate.got)
	}

	gate.out = attention.Delivered
	if got, err := r.ExecuteTool(unattended, notifyCall(`{"message":"x"}`)); err != nil || got != "Notification sent successfully" {
		t.Fatalf("delivered: %v, %v", got, err)
	}

	gate.err = errors.New("telegram is down")
	if got, err := r.ExecuteTool(unattended, notifyCall(`{"message":"x"}`)); err == nil || got == "Notification sent successfully" {
		t.Fatalf("a delivery error must stay an error: %v, %v", got, err)
	}
}

// The owner is in the chat when they ask for a message to be sent, so an attended turn is never held: it goes out at once, as before the policy.
func TestNotifyUser_AnAttendedChatBypassesTheGate(t *testing.T) {
	comm := tools.NewCommunicationTools()
	conn := &sendCounter{}
	comm.AddConnector("tg", "telegram", conn)
	r := NewLocalToolRegistry(nil, comm, nil, nil, nil, nil)
	gate := &fakeGate{out: attention.Held}
	r.Attention = gate

	got, err := r.ExecuteTool(context.Background(), notifyCall(`{"message":"send this to my phone"}`))
	if err != nil || got != "Notification sent successfully" {
		t.Fatalf("%v, %v", got, err)
	}
	if len(gate.got) != 0 || len(conn.sent) != 1 {
		t.Fatalf("an attended message must skip the gate: gate saw %d, connector got %d", len(gate.got), len(conn.sent))
	}
}
