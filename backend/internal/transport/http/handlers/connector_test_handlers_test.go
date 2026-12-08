package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	api "llm-proxy/internal/transport/http"

	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

type fakeConnector struct {
	err  error
	sent []string
}

func (f *fakeConnector) Name() string { return "Email" }
func (f *fakeConnector) Send(_ context.Context, m string) error {
	f.sent = append(f.sent, m)
	return f.err
}

func connectorTestRequest(name string, stepUp bool) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/admin/api/connectors/"+name+"/test", nil)
	r.SetPathValue("name", name)
	return r.WithContext(api.WithStepUp(r.Context(), stepUp))
}

func connectorTestHandler(conn tools.Connector) *ConnectorTestHandler {
	comm := tools.NewCommunicationTools()
	if conn != nil {
		comm.AddConnector("mail", models.ConnectorTypeEmail, conn)
	}
	return &ConnectorTestHandler{CommTools: comm, Registry: func() models.RegistryData {
		return models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{
			"mail": {Type: models.ConnectorTypeEmail, Enabled: true},
			"tg":   {Type: models.ConnectorTypeTelegram, Enabled: true},
		}}}
	}}
}

// S9: the test message is fixed, and sending it needs the passphrase again.
func TestConnectorTest_SendsOneFixedMessageAfterStepUp(t *testing.T) {
	c := &fakeConnector{}
	w := httptest.NewRecorder()
	connectorTestHandler(c).ServeHTTP(w, connectorTestRequest("mail", true))
	if w.Code != http.StatusOK || len(c.sent) != 1 || c.sent[0] != connectorTestMessage {
		t.Fatalf("code %d sent %v", w.Code, c.sent)
	}
}

func TestConnectorTest_NeedsStepUp(t *testing.T) {
	c := &fakeConnector{}
	w := httptest.NewRecorder()
	connectorTestHandler(c).ServeHTTP(w, connectorTestRequest("mail", false))
	if w.Code != http.StatusForbidden || len(c.sent) != 0 {
		t.Fatalf("code %d sent %v", w.Code, c.sent)
	}
}

func TestConnectorTest_RefusesWhatIsNotAnEmailConnector(t *testing.T) {
	c := &fakeConnector{}
	for name, want := range map[string]int{"nope": http.StatusNotFound, "tg": http.StatusBadRequest} {
		w := httptest.NewRecorder()
		connectorTestHandler(c).ServeHTTP(w, connectorTestRequest(name, true))
		if w.Code != want {
			t.Errorf("%s: code %d, want %d", name, w.Code, want)
		}
	}
	w := httptest.NewRecorder()
	connectorTestHandler(nil).ServeHTTP(w, connectorTestRequest("mail", true))
	if w.Code != http.StatusConflict {
		t.Errorf("not built: code %d", w.Code)
	}
}

// The failure shown is a fixed sentence: whatever the error carried (a server reply can quote the password) stays out.
func TestConnectorTest_AFailureShowsOnlyAFixedSentence(t *testing.T) {
	c := &fakeConnector{err: errors.New("535 bad credentials for hunter2-secret")}
	w := httptest.NewRecorder()
	connectorTestHandler(c).ServeHTTP(w, connectorTestRequest("mail", true))
	if w.Code != http.StatusBadGateway {
		t.Fatalf("code %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "hunter2") || strings.Contains(w.Body.String(), "535") {
		t.Fatalf("body leaks: %s", w.Body.String())
	}
}

// An email connector has no inbound path: no webhook secret can exist for it, and no inbound parser is defined.
func TestParseInboundMessage_EmailHasNoInbound(t *testing.T) {
	if _, _, err := parseInboundMessage(models.ConnectorTypeEmail, httptest.NewRequest(http.MethodPost, "/", nil)); err == nil {
		t.Fatal("email accepted an inbound message")
	}
}
