package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"llm-proxy/internal/buildinfo"
	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/commands"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/tools/notifiers"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/network"
	api "llm-proxy/internal/transport/http"
	"llm-proxy/models"
)

func init() {
	_ = mime.AddExtensionType(".js", "application/javascript")
	_ = mime.AddExtensionType(".css", "text/css")
	_ = mime.AddExtensionType(".svg", "image/svg+xml")
}

var frontendFS = api.FrontendFS

// modelDiscoveryCache caches the result of a model directory scan: every GGUF file under it, whether or not it is registered
// (which files are offered is decided on each request). It is invalidated automatically when the change time of the model
// directory or of any folder under it moves (a file was added, removed or moved, at any depth).
type modelDiscoveryCache struct {
	mu      sync.Mutex
	dir     string
	stamps  map[string]time.Time
	results []adminAvailableModel
}

// folderStamps is the change time of dir and of every folder under it. Only folders are visited, so it is cheap next to
// reading the files' headers.
func folderStamps(dir string) (map[string]time.Time, bool) {
	stamps := map[string]time.Time{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			return nil
		}
		if d.IsDir() {
			if info, err := d.Info(); err == nil {
				stamps[path] = info.ModTime()
			}
		}
		return nil
	})
	return stamps, err == nil
}

func (c *modelDiscoveryCache) get(dir string) ([]adminAvailableModel, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dir != dir {
		return nil, false
	}
	now, ok := folderStamps(dir)
	if !ok || !maps.EqualFunc(now, c.stamps, time.Time.Equal) {
		return nil, false // a folder changed or is gone
	}
	return c.results, true
}

func (c *modelDiscoveryCache) set(dir string, results []adminAvailableModel) {
	c.mu.Lock()
	defer c.mu.Unlock()
	stamps, ok := folderStamps(dir)
	if !ok {
		return
	}
	c.dir = dir
	c.stamps = stamps
	c.results = results
}

type AdminHandlers struct {
	runtime        RuntimeService
	admin          AdminService
	logger         logging.Logger
	buildInfo      *buildinfo.Info
	discoveryCache modelDiscoveryCache
	orchestrator   *orchestrator.Orchestrator
	// Commands is the slash-command registry whose names become the Telegram command menu on Register; nil leaves the menu to /new.
	Commands *commands.Registry
	// Activity records the result of each Verify for the Exposure card; nil records nothing.
	Activity *WebhookActivity
}

func NewAdminHandlers(
	runtime RuntimeService,
	admin AdminService,
	logger logging.Logger,
	buildInfo *buildinfo.Info,
	orch *orchestrator.Orchestrator,
) *AdminHandlers {
	return &AdminHandlers{
		runtime:      runtime,
		admin:        admin,
		logger:       logger,
		buildInfo:    buildInfo,
		orchestrator: orch,
	}
}

type adminModelView struct {
	Name          string               `json:"name"`
	Provider      string               `json:"provider"`
	WorkloadClass models.WorkloadClass `json:"workload_class,omitempty"`
	Filename      string               `json:"filename"`
	ResolvedPath  string               `json:"resolved_path"`
	Args          []string             `json:"args"`
	// DefaultArgs says Args are the engine's default arguments: the model has none of its own.
	DefaultArgs bool `json:"default_args,omitempty"`
	// ServingContext is the window a local model runs with; its metadata holds the one it was trained for.
	ServingContext   int                    `json:"serving_context,omitempty"`
	Port             int                    `json:"port"`
	Endpoint         string                 `json:"endpoint"`
	Active           bool                   `json:"active"`
	Ready            bool                   `json:"ready"`
	ProviderConfig   *models.ProviderConfig `json:"provider_config,omitempty"`
	Metadata         *models.ModelMetadata  `json:"metadata,omitempty"`
	Prefill          bool                   `json:"prefill"`
	MaxSteps         int                    `json:"max_steps"`
	ContextBudget    int                    `json:"context_budget"`
	MaxTokens        int                    `json:"max_tokens"`
	Temperature      float64                `json:"temperature"`
	ReasoningBudget  int                    `json:"reasoning_budget"`
	ReasoningEnabled *bool                  `json:"reasoning_enabled,omitempty"`
	SlotTimeout      int                    `json:"slot_timeout"`
	TimeoutMinutes   int                    `json:"timeout_minutes"`
	ToolCallFormat   string                 `json:"tool_call_format"`
	LoopStrategy     string                 `json:"loop_strategy"`
	// SmallWindow is true for a local model whose context budget is below what a 16384-token window gives by default: its
	// chats are offered the core tools only (toolpolicy.IsSmallWindow, the agent's own rule).
	SmallWindow bool `json:"small_window,omitempty"`
}

type adminActiveModel struct {
	Name      string    `json:"name"`
	Provider  string    `json:"provider"`
	Endpoint  string    `json:"endpoint"`
	Port      int       `json:"port"`
	PID       int       `json:"pid"`
	Ready     bool      `json:"ready"`
	StartedAt time.Time `json:"started_at"`
	LastUsed  time.Time `json:"last_used_at"`
}

type adminAvailableModel struct {
	Name         string               `json:"name"`
	Filename     string               `json:"filename"`
	ResolvedPath string               `json:"resolved_path"`
	SizeBytes    int64                `json:"size_bytes"`
	Metadata     models.ModelMetadata `json:"metadata"`
}

type adminStateResponse struct {
	Models    []adminModelView      `json:"models"`
	Available []adminAvailableModel `json:"available,omitempty"`
	NextPort  int                   `json:"next_port"`
	Active    *adminActiveModel     `json:"active,omitempty"`
	Config    adminConfigView       `json:"config"`
	// ModelError reports the most recent local-model startup/runtime failure
	// (e.g. llama-server crashed on launch), even after the dead model is
	// cleared from Active.
	ModelError string `json:"model_error,omitempty"`
	// SecretsState says whether the saved keys can be read; while they cannot, every cloud model looks as if it had no key.
	SecretsState models.SecretsState `json:"secrets_state"`
}

// adminTuningDefaults exposes the agent loop's runtime defaults to the frontend
// so the UI can prefill model forms with values that match actual runtime behaviour.
type adminTuningDefaults struct {
	MaxSteps        int     `json:"max_steps"`
	ContextBudget   int     `json:"context_budget"`
	MaxTokens       int     `json:"max_tokens"`
	Temperature     float64 `json:"temperature"`
	ReasoningBudget int     `json:"reasoning_budget"`
	TimeoutMinutes  int     `json:"timeout_minutes"`
	ToolCallFormat  string  `json:"tool_call_format"`
	Prefill         bool    `json:"prefill"`

	ToolTimeoutSeconds           int    `json:"tool_timeout_seconds"`
	FilesystemToolTimeoutSeconds int    `json:"filesystem_tool_timeout_seconds"`
	MaxPlanDurationMinutes       int    `json:"max_plan_duration_minutes"`
	MaxPlanSteps                 int    `json:"max_plan_steps"`
	GuardrailTimeoutSeconds      int    `json:"guardrail_timeout_seconds"`
	GuardrailTimeoutBehavior     string `json:"guardrail_timeout_behavior"`
	GuardrailApprovalTimeoutSecs int    `json:"guardrail_approval_timeout_seconds"`
	LoopStrategy                 string `json:"loop_strategy"`

	Reasoning       adminReasoningCapability `json:"reasoning"`
	SupportsBaseURL bool                     `json:"supports_base_url"`
}

// adminReasoningCapability exposes the provider's reasoning toggle capability
// to the frontend so the UI can render the "Enable Thinking" control without
// hardcoding provider names. Surfaced via provider_defaults.
type adminReasoningCapability struct {
	Supported      bool   `json:"supported"`
	Toggleable     bool   `json:"toggleable"`
	DefaultEnabled bool   `json:"default_enabled"`
	Mode           string `json:"mode"`
}

type adminConfigView struct {
	WorkspacesDir        string                         `json:"workspaces_dir"`
	ModelHost            string                         `json:"model_host"`
	IdleTimeoutSecs      int                            `json:"idle_timeout_seconds"`
	GPUProvider          string                         `json:"gpu_provider"`
	GPUBinary            string                         `json:"gpu_binary"`
	GPUIndex             int                            `json:"gpu_index"`
	GPUSampleIntervalSec int                            `json:"gpu_sample_interval_seconds,omitempty"`
	GPUSmoothingAlpha    float64                        `json:"gpu_smoothing_alpha,omitempty"`
	DefaultArgs          []string                       `json:"default_args"`
	ServiceClientID      string                         `json:"service_client_id,omitempty"`
	ServiceClientSecret  string                         `json:"service_client_secret,omitempty"`
	PrimaryModel         string                         `json:"primary_model"`
	FallbackModel        string                         `json:"fallback_model"`
	Providers            map[string]adminProviderView   `json:"providers"`
	Guardrails           models.AgentGuardrailsConfig   `json:"guardrails"`
	Communication        models.CommunicationConfig     `json:"communication"`
	Search               models.SearchConfig            `json:"search"`
	Weather              models.WeatherConfig           `json:"weather"`
	AgentDefaults        adminTuningDefaults            `json:"agent_defaults"`
	ProviderDefaults     map[string]adminTuningDefaults `json:"provider_defaults"`
	LoopStrategyOptions  []string                       `json:"loop_strategy_options"`
	SearchProviders      []string                       `json:"search_providers"`
	WeatherProviders     []weatherProviderView          `json:"weather_providers"`
	RunLogging           *models.RunLoggingConfig       `json:"run_logging,omitempty"`
	Scheduler            *models.SchedulerConfig        `json:"scheduler,omitempty"`
	Memory               models.MemoryHotDefaults       `json:"memory"`
	Reminders            models.RemindersConfig         `json:"reminders"`
	// Attention is absent until the owner saves rules: off, and nothing to show.
	Attention *models.AttentionConfig `json:"attention,omitempty"`
	Agent     models.AgentConfig      `json:"agent"`
}

type adminSystemView struct {
	Bind            string               `json:"bind"`
	ModelHost       string               `json:"model_host"`
	IdleTimeoutSecs int                  `json:"idle_timeout_seconds"`
	WorkspacesDir   string               `json:"workspaces_dir"`
	GPU             models.GPUConfig     `json:"gpu"`
	Environment     map[string]string    `json:"environment"`
	Local           models.LocalSettings `json:"local"`
}

type adminRegistryView struct {
	Catalogue []models.ModelRegistryEntry  `json:"catalogue"`
	Providers map[string]adminProviderView `json:"providers"`
}

type adminProviderView struct {
	models.ProviderItem
	APIKeys []models.APIKeyItem `json:"api_keys,omitempty"`
}

type adminStartResponse struct {
	Status   string `json:"status"`
	Model    string `json:"model"`
	Endpoint string `json:"endpoint,omitempty"`
	Port     int    `json:"port,omitempty"`
}

type adminStopResponse struct {
	Status  string `json:"status"`
	Stopped string `json:"stopped,omitempty"`
	Error   string `json:"error,omitempty"`
}

type adminLogsResponse struct {
	Running   bool      `json:"running"`
	Name      string    `json:"name,omitempty"`
	Ready     bool      `json:"ready,omitempty"`
	StartedAt time.Time `json:"started_at,omitempty"`
	Logs      string    `json:"logs"`
	AppLogOK  bool      `json:"app_log_ok,omitempty"`
	// Error reports the most recent local-model startup/runtime failure.
	Error string `json:"error,omitempty"`
}

type adminLogLevelResponse struct {
	Level string `json:"level"`
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := decodeJSON(w, r, v); err != nil {
		if errors.Is(err, ErrUnsupportedContentType) {
			writeJSONError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		} else {
			writeJSONError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		}
		return false
	}
	return true
}

func (h *AdminHandlers) AdminStateHandler(w http.ResponseWriter, r *http.Request) {
	modelsList := h.runtime.ListModels()
	host := h.runtime.ModelHost()
	settings := h.admin.GetSettings()
	var available []adminAvailableModel
	if v := strings.ToLower(r.URL.Query().Get("available")); v == "1" || v == "true" {
		modelDir := settings.Local.ModelDir
		files, ok := h.discoveryCache.get(modelDir)
		if !ok {
			files = scanModelFiles(r.Context(), modelDir)
			h.discoveryCache.set(modelDir, files)
		}
		available = withoutRegistered(files, modelsList)
	}

	sort.Slice(modelsList, func(i, j int) bool {
		return modelsList[i].Name < modelsList[j].Name
	})

	var activeName string
	var activeDetails *adminActiveModel
	if ai := h.runtime.ActiveInfo(); ai != nil {
		activeName = ai.Name
		activeDetails = &adminActiveModel{
			Name:      ai.Name,
			Provider:  ai.Provider,
			Endpoint:  network.FormatURL(host, ai.Port),
			Port:      ai.Port,
			PID:       ai.PID,
			Ready:     ai.Ready,
			StartedAt: ai.Started,
			LastUsed:  ai.LastUsed,
		}
	}

	activePort := 0
	if activeDetails != nil {
		activePort = activeDetails.Port
	}
	nextPort := nextAvailablePort(modelsList, activePort)
	sys := h.admin.GetSystem()
	reg := h.admin.GetRegistry()
	id, _ := h.admin.ServiceCredentials()
	state := adminStateResponse{
		Models:       getModelsView(r.Context(), modelsList, activeName, activeDetails != nil && activeDetails.Ready, h.runtime.ModelHost(), h.admin),
		Available:    available,
		NextPort:     nextPort,
		Active:       activeDetails,
		ModelError:   h.runtime.LastModelError(),
		SecretsState: h.admin.Secrets().Status().State,
		Config: adminConfigView{
			WorkspacesDir:        sys.WorkspacesDir,
			ModelHost:            sys.Server.ModelHost,
			IdleTimeoutSecs:      sys.Server.IdleTimeoutSecs,
			GPUProvider:          h.admin.GPUConfig().Provider,
			GPUBinary:            h.admin.GPUConfig().Binary,
			GPUIndex:             h.admin.GPUConfig().Index,
			GPUSampleIntervalSec: sys.Metrics.GPUSampleIntervalSec,
			GPUSmoothingAlpha:    sys.Metrics.GPUSmoothingAlpha,
			DefaultArgs:          settings.Local.DefaultArgs,
			ServiceClientID:      id,
			// ServiceClientSecret is deliberately never emitted (see
			// SystemHandlers.AdminConfigHandler): it leaked the credential to
			// any client that could reach the API.
			PrimaryModel:  reg.PrimaryModel,
			FallbackModel: reg.FallbackModel,
			Providers:     getProvidersView(h.admin),
			Guardrails:    h.admin.GetGuardrails(),
			Communication: reg.Communication.MaskedWebhookSecrets(),
			Search:        reg.Search,
			Weather:       reg.Weather,
			AgentDefaults: func() adminTuningDefaults {
				d := baseAdminTuningDefaults()
				d.MaxSteps = assistant.DefaultMaxSteps
				d.ContextBudget = assistant.DefaultContextBudget
				d.MaxTokens = assistant.DefaultMaxTokens
				return d
			}(),
			ProviderDefaults: convertProviderTiers(assistant.ProviderTiers()),
			// Backend-driven dropdown option list: registered strategies, sorted.
			// The frontend never hardcodes the list, so a new strategy needs no
			// UI edit.
			LoopStrategyOptions: assistant.RegisteredLoopStrategyNames(),
			// Backend-driven search-provider option list (canonical enum order).
			SearchProviders:  searchProviderOptions(),
			WeatherProviders: weatherProviderOptions(),
			Scheduler:        settings.Scheduler,
			Memory:           settings.Memory.HotDefaults(),
			Reminders:        settings.Reminders.Effective(),
			Agent:            settings.Agent.Effective(),
			RunLogging:       &models.RunLoggingConfig{Enabled: h.admin.RunLoggingEnabled()},
		},
	}

	respondJSON(w, state)
}

func (h *AdminHandlers) AdminPageHandler(w http.ResponseWriter, r *http.Request) {
	fsys, err := fs.Sub(frontendFS, "frontend_dist")
	if err != nil {
		http.Error(w, "Failed to load UI assets", http.StatusInternalServerError)
		return
	}

	serveAdminUI(fsys, w, r)
}

func parseLogLevel(input string) (logging.Level, error) {
	level := strings.ToUpper(strings.TrimSpace(input))
	switch level {
	case string(logging.LevelDebug):
		return logging.LevelDebug, nil
	case string(logging.LevelInfo):
		return logging.LevelInfo, nil
	case string(logging.LevelWarn):
		return logging.LevelWarn, nil
	case string(logging.LevelError):
		return logging.LevelError, nil
	default:
		return "", fmt.Errorf("invalid log level: %s", input)
	}
}

// baseAdminTuningDefaults returns the adminTuningDefaults fields shared by every
// record (agent + per-provider defaults): an unset temperature (0: the request omits it, so the provider's or the
// local server's own default applies; the runtime has no temperature default of its own, and a non-zero value here
// would be pre-filled into the new-model form and persisted as if it were a choice), zero reasoning budget, and the
// suite of timeout/duration/guardrail fields
// sourced from assistant package constants.  Per-record fields (MaxSteps,
// ContextBudget, MaxTokens, ToolCallFormat, Prefill) are set by the caller.
func baseAdminTuningDefaults() adminTuningDefaults {
	return adminTuningDefaults{
		ReasoningBudget:              0,
		TimeoutMinutes:               int(assistant.AgentGlobalTimeout.Minutes()),
		ToolTimeoutSeconds:           int(assistant.DefaultToolTimeout.Seconds()),
		FilesystemToolTimeoutSeconds: int(assistant.DefaultFilesystemToolTimeout.Seconds()),
		MaxPlanDurationMinutes:       int(assistant.DefaultMaxPlanDuration.Minutes()),
		MaxPlanSteps:                 assistant.DefaultMaxPlanSteps,
		GuardrailTimeoutSeconds:      int(assistant.DefaultGuardrailTimeout.Seconds()),
		GuardrailTimeoutBehavior:     assistant.DefaultGuardrailTimeoutBehavior,
		GuardrailApprovalTimeoutSecs: int(assistant.DefaultGuardrailApprovalTimeout.Seconds()),
	}
}

// convertProviderTiers builds the admin provider_defaults payload from the
// composed assistant.ProviderTiers table. Numeric fields come from the embedded
// models.ProviderTuning; the reasoning capability from the assistant capability
// table (assistant.ReasoningCapabilityFor), so the frontend never hardcodes
// provider names.
func convertProviderTiers(in map[string]assistant.ProviderTuningDefaults) map[string]adminTuningDefaults {
	out := make(map[string]adminTuningDefaults, len(in))
	for k, v := range in {
		d := baseAdminTuningDefaults()
		d.MaxSteps = v.MaxSteps
		d.ContextBudget = v.ContextBudget
		d.MaxTokens = v.MaxTokens
		d.ToolCallFormat = v.ToolCallFormat
		d.Prefill = v.Prefill
		cap := assistant.ReasoningCapabilityFor(k)
		d.Reasoning = adminReasoningCapability{
			Supported:      cap.Toggleable || cap.DefaultEnabled,
			Toggleable:     cap.Toggleable,
			DefaultEnabled: cap.DefaultEnabled,
			Mode:           cap.Mode.String(),
		}
		d.SupportsBaseURL = models.SupportsBaseURL(k)
		out[k] = d
	}
	return out
}

// searchProviderOptions converts the canonical search-provider enum into the
// string list the frontend dropdown consumes, so the UI never hardcodes it.
func searchProviderOptions() []string {
	ids := models.SearchProviderIDs()
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

// AdminICUBalanceHandler returns the current ICU balance for a workspace
// (or "default").  Requires the orchestrator to be initialized.
func (h *AdminHandlers) AdminICUBalanceHandler(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "default"
	}
	if h.orchestrator == nil || h.orchestrator.Store == nil {
		respondJSON(w, map[string]any{"balance": 0, "message": "orchestrator not initialized"})
		return
	}
	window := time.Now().UTC().Truncate(24 * time.Hour)
	balance, err := h.orchestrator.Store.GetBalance(r.Context(), workspaceID, window)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to get balance: "+err.Error())
		return
	}
	respondJSON(w, map[string]any{
		"workspace":    workspaceID,
		"window_start": window,
		"balance":      balance,
	})
}

// AdminConnectorWebhookHandler manages Telegram webhook registration.
// Supports three actions: create, verify, delete.
func (h *AdminHandlers) AdminConnectorWebhookHandler(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeJSONError(w, http.StatusBadRequest, "missing connector name")
		return
	}

	var req struct {
		Action string `json:"action"`
		URL    string `json:"url,omitempty"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}

	tg, webhookSecret, ok := h.telegramForConnector(w, name)
	if !ok {
		return
	}

	ctx := r.Context()
	switch req.Action {
	case "create":
		h.createConnectorWebhook(ctx, w, tg, name, req.URL, webhookSecret)
	case "verify":
		info, err := tg.GetWebhookInfo(ctx)
		if err != nil {
			h.logger.Warn("telegram getWebhookInfo failed", "connector", name, "error", err)
			writeJSONError(w, http.StatusBadGateway, "telegram verify failed: "+err.Error())
			return
		}
		h.Activity.Verified(name, WebhookVerified{Code: info.ErrorCode, Pending: info.PendingUpdates, Buttons: deliversButtonPresses(info.AllowedUpdates)})
		respondJSON(w, info)
	case "delete":
		h.deleteConnectorWebhook(ctx, w, tg, name)
	default:
		writeJSONError(w, http.StatusBadRequest, "unknown action; use create, verify, or delete")
	}
}

// telegramForConnector resolves the named Telegram connector and builds its notifier, with the webhook secret.
// It writes the error response and returns false when the connector is missing, not Telegram, or has no token.
func (h *AdminHandlers) telegramForConnector(w http.ResponseWriter, name string) (*notifiers.TelegramNotifier, string, bool) {
	reg := h.admin.GetRegistry()
	cfg, ok := reg.Communication.Connectors[name]
	if !ok {
		writeJSONError(w, http.StatusNotFound, "connector not found")
		return nil, "", false
	}
	if cfg.Type != models.ConnectorTypeTelegram {
		writeJSONError(w, http.StatusBadRequest, "unsupported connector type")
		return nil, "", false
	}

	token := h.admin.Secrets().GetSecret("connector", name)
	if token == "" {
		writeJSONError(w, http.StatusBadRequest, "no bot token stored for connector")
		return nil, "", false
	}

	// Operator/admin Telegram webhook actions are infrastructure (Constitution
	// I.2 carve-out), not agent egress: ride the shared pooled transport rather
	// than a raw client (I.1). No agent-tool guardrails apply here.
	client := &http.Client{Transport: network.SharedTransport, Timeout: 15 * time.Second}
	return notifiers.NewTelegramNotifier(token, cfg.Settings["chat_id"], client), cfg.Settings[models.ConnectorSettingWebhookToken], true
}

// createConnectorWebhook registers url with Telegram and remembers it on the connector.
func (h *AdminHandlers) createConnectorWebhook(ctx context.Context, w http.ResponseWriter, tg *notifiers.TelegramNotifier, name, url, secret string) {
	if url == "" {
		writeJSONError(w, http.StatusBadRequest, "url required")
		return
	}
	if secret == "" {
		writeJSONError(w, http.StatusBadRequest, "save a webhook secret for this connector first: the endpoint refuses calls without one")
		return
	}
	code, note := notifiers.CheckWebhookAddress(url)
	if code != "" {
		writeWebhookProblem(w, http.StatusBadRequest, code, note, "")
		return
	}
	if err := tg.RegisterWebhook(ctx, url, secret); err != nil {
		h.logger.Warn("telegram setWebhook failed", "connector", name, "error", err)
		writeWebhookProblem(w, http.StatusBadGateway, notifiers.ClassifyWebhookProblem(err.Error()),
			"telegram rejected webhook registration: "+err.Error(), err.Error())
		return
	}
	if err := h.setConnectorWebhookURL(name, url); err != nil {
		h.logger.Warn("failed to persist webhook URL", "connector", name, "error", err)
	}
	resp := map[string]string{"status": "ok", "url": url}
	if note != "" {
		resp["warning"] = note
	}
	// Registering also sets the bot's command menu, replacing what was set in BotFather. A failure here is a warning:
	// the webhook itself is registered.
	if err := tg.SetCommands(ctx, h.commandMenu()); err != nil {
		h.logger.Warn("telegram setMyCommands failed", "connector", name, "error", err)
		resp["menu_warning"] = "The webhook is registered, but Telegram's command menu could not be set: " + err.Error()
	}
	respondJSON(w, resp)
}

// deleteConnectorWebhook removes the Telegram webhook and clears it from the connector.
func (h *AdminHandlers) deleteConnectorWebhook(ctx context.Context, w http.ResponseWriter, tg *notifiers.TelegramNotifier, name string) {
	if err := tg.DeleteWebhook(ctx); err != nil {
		h.logger.Warn("telegram deleteWebhook failed", "connector", name, "error", err)
		writeJSONError(w, http.StatusBadGateway, "telegram rejected webhook deletion: "+err.Error())
		return
	}
	if err := h.setConnectorWebhookURL(name, ""); err != nil {
		h.logger.Warn("failed to clear webhook URL", "connector", name, "error", err)
	}
	respondJSON(w, map[string]string{"status": "deleted"})
}

// setConnectorWebhookURL stores url as the connector's webhook URL ("" clears it).
func (h *AdminHandlers) setConnectorWebhookURL(name, url string) error {
	return h.admin.UpdateRegistry(func(reg *models.RegistryData) {
		if c, ok := reg.Communication.Connectors[name]; ok {
			c.WebhookURL = url
			reg.Communication.Connectors[name] = c
		}
	})
}

// writeWebhookProblem answers a failed webhook registration with a stable code the settings page words in plain
// language (frontend/src/constants/webhookProblems.ts); detail is the raw text, shown under "Details".
func writeWebhookProblem(w http.ResponseWriter, status int, code, msg, detail string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg, "code": code, "detail": detail})
}

// commandMenu is the Telegram command menu: /new, then every slash command the registry answers.
func (h *AdminHandlers) commandMenu() []notifiers.BotCommand {
	menu := []notifiers.BotCommand{{Command: "new", Description: "Start a new conversation"}}
	for _, c := range h.Commands.List() {
		menu = append(menu, notifiers.BotCommand{Command: c.Name, Description: c.Summary})
	}
	return menu
}

// deliversButtonPresses: Telegram reports an empty allowed_updates when the default set applies, and that set includes callback_query.
func deliversButtonPresses(allowed []string) bool {
	return len(allowed) == 0 || slices.Contains(allowed, "callback_query")
}
