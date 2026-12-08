package handlers

import (
	"context"
	"net/http"
	"time"

	api "llm-proxy/internal/transport/http"

	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/core/tools/notifiers"
	"llm-proxy/models"
)

// connectorTestMessage is the one message the Test button sends. It is fixed: nothing a caller or a model supplies
// reaches the owner's mailbox through this route.
const connectorTestMessage = "Test message from llm-proxy.\n\nIf you can read this, email notifications are working."

const connectorTestTimeout = 60 * time.Second

// ConnectorTestHandler serves POST /admin/api/connectors/{name}/test: one fixed message through a built email connector.
// It needs the passphrase again (a test send is real mail from the owner's account) and shows only fixed sentences.
type ConnectorTestHandler struct {
	Registry  func() models.RegistryData
	CommTools *tools.CommunicationTools
}

func (h *ConnectorTestHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !api.StepUpGranted(r.Context()) {
		api.RefuseStepUp(w, r)
		return
	}
	name := r.PathValue("name")
	cfg, ok := h.Registry().Communication.Connectors[name]
	if !ok {
		writeJSONError(w, http.StatusNotFound, "connector not found")
		return
	}
	if cfg.Type != models.ConnectorTypeEmail {
		writeJSONError(w, http.StatusBadRequest, "only an email connector can be tested here")
		return
	}
	conn, ok := h.CommTools.GetByName(name)
	if !ok {
		writeJSONError(w, http.StatusConflict, "the connector is not ready: save its settings and password, and turn it on")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), connectorTestTimeout)
	defer cancel()
	if err := conn.Send(ctx, connectorTestMessage); err != nil {
		writeJSONError(w, http.StatusBadGateway, notifiers.EmailReason(err))
		return
	}
	respondJSON(w, map[string]string{"status": "sent"})
}
