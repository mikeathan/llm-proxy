package mocks

import (
	"context"
	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/assistant/guardrails"
	"llm-proxy/internal/core/assistant/profile"
	"llm-proxy/internal/core/eventbus"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/runlane"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/platform/ratelimiter"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

// noopLogger for testing
type noopLogger struct{}

func (l *noopLogger) Debug(msg string, args ...any)   {}
func (l *noopLogger) Info(msg string, args ...any)    {}
func (l *noopLogger) Warn(msg string, args ...any)    {}
func (l *noopLogger) Error(msg string, args ...any)   {}
func (l *noopLogger) With(args ...any) logging.Logger { return l }
func (l *noopLogger) SetLevel(logging.Level)          {}
func (l *noopLogger) Level() logging.Level            { return logging.LevelInfo }

type MockAssistantService struct {
	Dynamic        toolregistry.DynamicTools
	Client         proxy.LLMClientProvider
	RateLimiter    ratelimiter.Limiter
	LoggerRef      logging.Logger
	Model          string
	EngineRef      assistant.Engine
	PersistenceMgr *persistence.WorkspaceManager
	EventBusRef    *eventbus.Bus
	// GuardrailStore / GuardrailEng override the per-call constructed defaults
	// so tests can inject a decision store with retained payloads and an engine
	// backed by a real persistence manager.
	GuardrailStore *assistant.GuardrailDecisionStore
	GuardrailEng   *guardrails.GuardrailEngine
	// ModelConfigs are the registry models ModelConfig knows; empty means none.
	ModelConfigs map[string]models.ModelConfig
	// LaneRef is the run scheduler Lane returns; nil admits everything at once.
	LaneRef *runlane.Scheduler
	// ProfileCatalog overrides the default built-in-only catalog.
	ProfileCatalog *profile.Catalog
}

func (m *MockAssistantService) ClientProvider() proxy.LLMClientProvider {
	return m.Client
}

func (m *MockAssistantService) Limiter() ratelimiter.Limiter {
	return m.RateLimiter
}

func (m *MockAssistantService) Logger() logging.Logger {
	return m.LoggerRef
}

func (m *MockAssistantService) SelectModels() (string, string) {
	return "", ""
}

// Profiles is the built-in profile catalog (no user files) unless a test set its own.
func (m *MockAssistantService) Profiles() *profile.Catalog {
	if m.ProfileCatalog == nil {
		m.ProfileCatalog = profile.MustCatalog("", logging.NewNopLogger())
	}
	return m.ProfileCatalog
}

func (m *MockAssistantService) Lane() *runlane.Scheduler          { return m.LaneRef }
func (m *MockAssistantService) LaneKeyFor(string) runlane.LaneKey { return runlane.LaneLocal }

func (m *MockAssistantService) Engine() assistant.Engine {
	if m.EngineRef != nil {
		return m.EngineRef
	}
	return toolregistry.NewEngine(m.Dynamic, m.LoggerRef)
}

func (m *MockAssistantService) GetClientForModel(ctx context.Context, modelName string) (proxy.Client, error) {
	return m.Client.GetClientForModel(ctx, modelName)
}

func (m *MockAssistantService) GetPlaybackClient(ctx context.Context, ref string) (proxy.Client, error) {
	return nil, nil
}

func (m *MockAssistantService) ModelConfig(modelName string) (models.ModelConfig, bool) {
	cfg, ok := m.ModelConfigs[modelName]
	return cfg, ok
}

func (m *MockAssistantService) EffectiveToolCallFormat(ctx context.Context, modelName string) string {
	return ""
}

func (m *MockAssistantService) GuardrailEngine() *guardrails.GuardrailEngine {
	if m.GuardrailEng != nil {
		return m.GuardrailEng
	}
	return guardrails.NewGuardrailEngine(func() models.AgentGuardrailsConfig {
		return models.AgentGuardrailsConfig{}
	}, m.Resolver(), guardrails.ConfigWriterOf(m.PersistenceMgr), nil)
}

func (m *MockAssistantService) Config() *models.Config {
	return &models.Config{}
}

type mockToolProvider struct {
	dynamic toolregistry.DynamicTools
}

func (p *mockToolProvider) ListTools(ctx context.Context) ([]proxy.Tool, error) {
	return p.dynamic.ListTools(ctx)
}

func (p *mockToolProvider) CallTool(ctx context.Context, call proxy.ToolCall) (any, error) {
	return nil, nil
}

func (p *mockToolProvider) UseNativeTools() bool {
	return true
}

func (m *MockAssistantService) ToolProvider() assistant.ToolProvider {
	return &mockToolProvider{dynamic: m.Dynamic}
}

func (m *MockAssistantService) Persistence() *persistence.WorkspaceManager {
	return m.PersistenceMgr
}

func (m *MockAssistantService) ProcessLogger(workspaceID string) logging.Logger {
	return m.LoggerRef
}

func (m *MockAssistantService) RootDir() string {
	return ""
}

func (m *MockAssistantService) WorkspacesDir() string {
	return ""
}

func (m *MockAssistantService) MetadataDir() string {
	return ""
}

func (m *MockAssistantService) Resolver() storage.Resolver {
	return storage.NewPathResolver(m.RootDir(), m.WorkspacesDir(), m.MetadataDir())
}

func (m *MockAssistantService) GuardrailDecisionStore() *assistant.GuardrailDecisionStore {
	return m.GuardrailStore
}

func (m *MockAssistantService) Events() assistant.EventPublisher {
	if m.EventBusRef != nil {
		return m.EventBusRef
	}
	return eventbus.NewBus()
}

func (m *MockAssistantService) MemoryStore() *memory.Store { return nil }

func (m *MockAssistantService) Orchestrator() *orchestrator.Orchestrator {
	return nil
}

func (m *MockAssistantService) RecordDir() string                                 { return "" }
func (m *MockAssistantService) MemorySettings() *models.MemoryConfig              { return nil }
func (m *MockAssistantService) AgentSettings() *models.AgentConfig                { return nil }
func (m *MockAssistantService) SubRunner() assistant.SubRunner                    { return nil }
func (m *MockAssistantService) RunLoggingEnabled() bool                           { return true }
func (m *MockAssistantService) StepServices(context.Context) []models.StepService { return nil }

func NewMockAssistantService(
	client proxy.LLMClientProvider,
	limiter ratelimiter.Limiter,
	engine assistant.Engine,
	dynamic toolregistry.DynamicTools,
) *MockAssistantService {
	return &MockAssistantService{
		Client:      client,
		RateLimiter: limiter,
		EngineRef:   engine,
		Dynamic:     dynamic,
		LoggerRef:   &noopLogger{},
	}
}
