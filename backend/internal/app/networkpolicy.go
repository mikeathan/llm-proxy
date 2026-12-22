package app

import (
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

// networkPolicy is the network part of the guardrails the owner saved, for the services that read the network themselves (the network modules, the
// weather). A settings file with no guardrails section, as a new install's is, gives the shipped defaults, which are what the agents' own tools use then.
// A saved section is used as it is.
func networkPolicy(dataMgr *storage.DataManager) models.NetworkGuardrailsConfig {
	if saved := dataMgr.Settings().Get().Guardrails; saved != nil {
		return saved.Network
	}
	return tools.GetDefaultGuardrails().Network
}
