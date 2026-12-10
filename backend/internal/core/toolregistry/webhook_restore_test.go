package toolregistry

import (
	"context"
	"testing"
	"time"

	"llm-proxy/models"
)

type restoringConnector struct{ calls chan string }

func (restoringConnector) Send(context.Context, string) error { return nil }
func (restoringConnector) Name() string                       { return "r" }
func (c restoringConnector) RegisterWebhook(context.Context, string, string) error {
	c.calls <- "register"
	return nil
}
func (c restoringConnector) RestoreWebhook(context.Context, string, string) error {
	c.calls <- "restore"
	return nil
}

// A restart re-applies the stored webhook without discarding what the platform queued while the app was down.
func TestScheduleWebhookReregistration_PrefersRestoreSoQueuedMessagesSurvive(t *testing.T) {
	conn := restoringConnector{calls: make(chan string, 2)}
	scheduleWebhookReregistration("tg", models.ConnectorConfig{WebhookURL: "https://bot.example.com/x"}, conn)
	select {
	case got := <-conn.calls:
		if got != "restore" {
			t.Fatalf("startup used %q, want restore", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nothing was re-registered")
	}
}
