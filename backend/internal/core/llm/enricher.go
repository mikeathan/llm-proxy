package llm

import (
	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/models"
)

func configModelFromConfig(cfg *models.Config, model models.ModelConfig) models.ModelConfig {
	var args []string
	if len(model.Args) == 0 {
		args = append([]string(nil), cfg.Server.DefaultArgs...)
	} else {
		args = append([]string(nil), model.Args...)
	}

	env := make(map[string]string)
	for k, v := range cfg.Server.Environment {
		env[k] = v
	}

	pName := model.Provider
	if pName == "" {
		pName = "local"
	}

	if p, ok := cfg.Providers[pName]; ok {
		for k, v := range p.Environment {
			env[k] = v
		}
	}

	for k, v := range model.Environment {
		env[k] = v
	}

	modelDir := ""
	if local, ok := cfg.Providers["local"]; ok {
		modelDir = local.ModelDir
	}

	out := model
	out.Args = args
	out.Environment = env
	out.Path = providers.ResolveModelFile(modelDir, model)
	return out
}

// normalizeModelConfig fills in what a saved model leaves out, from the local engine's settings. The default arguments
// come first: they can set the serving window.
func normalizeModelConfig(local models.ProviderItem, cfg models.ModelConfig) models.ModelConfig {
	return providers.NormalizeModelConfig(local.ModelDir, providers.WithDefaultArgs(cfg, local.DefaultArgs))
}

func (m *LLMRuntimeManager) enrichModelLocked(cfg models.ModelConfig) models.ModelConfig {
	env := make(map[string]string)
	for k, v := range m.serverEnv {
		env[k] = v
	}

	pName := cfg.Provider
	if pName == "" {
		pName = "local"
	}

	if p, ok := m.registrar.ListConfigs()[pName]; ok {
		for k, v := range p.Environment {
			env[k] = v
		}
	}

	for k, v := range cfg.Environment {
		env[k] = v
	}

	out := cfg
	out.Environment = env
	return out
}
