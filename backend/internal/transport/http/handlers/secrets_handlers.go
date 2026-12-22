package handlers

import (
	"errors"
	"net/http"
	"strings"

	"llm-proxy/models"
)

// SecretsHandlers serves provider API key and tool secret endpoints.
// The frontend receives only masked values (sk-...1234) — never the real credential.
type SecretsHandlers struct {
	admin AdminService
}

func NewSecretsHandlers(admin AdminService) *SecretsHandlers {
	return &SecretsHandlers{admin: admin}
}

// writeSecretsError answers a refused or failed write. The refusals a person can act on (the saved keys cannot be read,
// a hidden key that matches none) carry their own sentence; anything else says what failed.
func writeSecretsError(w http.ResponseWriter, what string, err error) {
	switch {
	case errors.Is(err, models.ErrSecretsUnreadable), errors.Is(err, models.ErrSecretsNewer), errors.Is(err, models.ErrSecretsReadable):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, models.ErrMaskedKeyUnknown):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, what+": "+err.Error())
	}
}

// StatusHandler says whether the saved keys can be read and names what is stored, never a value.
func (h *SecretsHandlers) StatusHandler(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, h.admin.Secrets().Status())
}

// StartAgainHandler sets an unreadable store aside and starts an empty one; the answer is the new status.
func (h *SecretsHandlers) StartAgainHandler(w http.ResponseWriter, _ *http.Request) {
	if _, err := h.admin.Secrets().StartAgain(); err != nil {
		writeSecretsError(w, "failed to start again", err)
		return
	}
	respondJSON(w, h.admin.Secrets().Status())
}

// AdminProviderKeysHandler returns the masked set of API keys for a provider.
func (h *SecretsHandlers) AdminProviderKeysHandler(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	if provider == "" {
		writeJSONError(w, http.StatusBadRequest, "missing provider")
		return
	}

	keys := h.admin.Secrets().MaskedProviderKeys(provider)
	respondJSON(w, keys)
}

// AdminProviderKeysPutHandler replaces the full key set for a provider.
// Any key that carries a masked value is automatically hydrated from the store
// (the store handles this internally in SetProviderKeys), so round-tripping
// through the masked UI never discards a real key.
// After saving, models whose CredentialID no longer matches any remaining key
// are removed to prevent dead config.
func (h *SecretsHandlers) AdminProviderKeysPutHandler(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	if provider == "" {
		writeJSONError(w, http.StatusBadRequest, "missing provider")
		return
	}

	var keys []models.APIKeyItem
	if !decodeJSONBody(w, r, &keys) {
		return
	}
	if keys == nil {
		keys = []models.APIKeyItem{}
	}

	if err := h.admin.Secrets().SetProviderKeys(provider, keys); err != nil {
		writeSecretsError(w, "failed to save keys", err)
		return
	}

	remainingKeyNames := make(map[string]bool, len(keys))
	for _, k := range keys {
		remainingKeyNames[k.Name] = true
	}
	if err := h.admin.UpdateRegistry(func(reg *models.RegistryData) {
		out := reg.Catalogue[:0]
		for _, m := range reg.Catalogue {
			if m.ProviderID != provider {
				out = append(out, m)
				continue
			}
			if m.CredentialID != "" && remainingKeyNames[m.CredentialID] {
				out = append(out, m)
				continue
			}
			if m.CredentialID == "" && len(keys) > 0 {
				out = append(out, m)
				continue
			}
		}
		reg.Catalogue = out
		// Clear any primary/fallback that pointed at a now-removed model.
		models.ClearDanglingModelRefs(reg)
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to cleanup orphaned models: "+err.Error())
		return
	}

	respondJSON(w, h.admin.Secrets().MaskedProviderKeys(provider))
}

func cascadeRemoveModelsForKey(reg *models.RegistryData, provider, keyName, keyID string, remainingKeyCount int) {
	out := reg.Catalogue[:0]
	for _, m := range reg.Catalogue {
		if m.ProviderID != provider {
			out = append(out, m)
			continue
		}
		if m.CredentialID != "" && m.CredentialID != keyName && m.CredentialID != keyID {
			out = append(out, m)
			continue
		}
		if m.CredentialID == "" && remainingKeyCount > 0 {
			out = append(out, m)
			continue
		}
	}
	reg.Catalogue = out
	// Clear any primary/fallback that pointed at a now-removed model.
	models.ClearDanglingModelRefs(reg)
}

// AdminProviderKeyDeleteHandler removes a single key by ID from a provider,
// or all keys for the provider when key_id is empty.
func (h *SecretsHandlers) AdminProviderKeyDeleteHandler(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	if provider == "" {
		writeJSONError(w, http.StatusBadRequest, "missing provider")
		return
	}

	keyID := r.URL.Query().Get("key_id")
	if keyID == "" {
		if err := h.admin.DeleteProviderWithCleanup(provider); err != nil {
			writeSecretsError(w, "failed to remove the provider", err)
			return
		}

		respondJSON(w, h.admin.Secrets().MaskedProviderKeys(provider))
		return
	}

	keys := h.admin.Secrets().GetProviderKeys(provider)
	var targetName, targetID string
	for _, k := range keys {
		if k.ID == keyID {
			targetName = k.Name
			targetID = k.ID
			break
		}
	}

	if err := h.admin.Secrets().DeleteProviderKey(provider, keyID); err != nil {
		if err == models.ErrSecretNotFound {
			writeJSONError(w, http.StatusNotFound, "key not found")
			return
		}
		writeSecretsError(w, "failed to delete key", err)
		return
	}

	remainingKeys := h.admin.Secrets().GetProviderKeys(provider)
	if err := h.admin.UpdateRegistry(func(reg *models.RegistryData) {
		cascadeRemoveModelsForKey(reg, provider, targetName, targetID, len(remainingKeys))
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to cleanup orphaned models: "+err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *SecretsHandlers) AdminToolSecretHandler(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	provider := r.URL.Query().Get("provider")
	if category == "" || provider == "" {
		writeJSONError(w, http.StatusBadRequest, "missing category or provider")
		return
	}
	respondJSON(w, map[string]string{"secret": h.admin.Secrets().MaskedSecret(category, provider)})
}

func (h *SecretsHandlers) AdminToolSecretPutHandler(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	provider := r.URL.Query().Get("provider")
	if category == "" || provider == "" {
		writeJSONError(w, http.StatusBadRequest, "missing category or provider")
		return
	}
	var req struct {
		Secret string `json:"secret"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	// An empty secret is not a credential. Accepting it would silently wipe a
	// working key; clearing is the DELETE endpoint's job.
	if strings.TrimSpace(req.Secret) == "" {
		writeJSONError(w, http.StatusBadRequest, "secret must not be empty; use DELETE to remove a stored secret")
		return
	}

	if err := h.admin.Secrets().SetSecret(category, provider, req.Secret); err != nil {
		writeSecretsError(w, "failed to save secret", err)
		return
	}

	respondJSON(w, map[string]string{"secret": h.admin.Secrets().MaskedSecret(category, provider)})
}

// AdminToolSecretDeleteHandler clears a tool secret so the dependent tool
// reports unconfigured. Idempotent: deleting an absent secret succeeds, and the
// response carries the resulting (empty) mask so callers can update in place.
func (h *SecretsHandlers) AdminToolSecretDeleteHandler(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	provider := r.URL.Query().Get("provider")
	if category == "" || provider == "" {
		writeJSONError(w, http.StatusBadRequest, "missing category or provider")
		return
	}

	if err := h.admin.Secrets().DeleteSecret(category, provider); err != nil {
		writeSecretsError(w, "failed to delete secret", err)
		return
	}

	respondJSON(w, map[string]string{"secret": h.admin.Secrets().MaskedSecret(category, provider)})
}
