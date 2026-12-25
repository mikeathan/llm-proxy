package app

import (
	"fmt"
	"llm-proxy/internal/core/goals"
	"net/http"
	"os"
	"path/filepath"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/buildinfo"
	"llm-proxy/internal/core/automation"
	"llm-proxy/internal/core/chat"
	"llm-proxy/internal/core/eventbus"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/ratelimiter"
	"llm-proxy/internal/platform/storage"
	api "llm-proxy/internal/transport/http"
	handlers "llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
	"llm-proxy/utils"
)

// HandlerSet bundles all constructed HTTP handler types.
type HandlerSet struct {
	Admin         *handlers.AdminHandlers
	System        *handlers.SystemHandlers
	Storage       *handlers.StorageHandlers
	Secrets       *handlers.SecretsHandlers
	Process       *handlers.ProcessHandlers
	Model         *handlers.ModelHandlers
	Proxy         *handlers.ProxyHandlers
	Turns         *chat.Service
	Assistant     *handlers.AssistantMessageHandler
	ActiveRuns    *handlers.ActiveRunsHandler
	Dispatcher    *handlers.DispatcherHandlers
	Recordings    *handlers.RecordingHandlers
	ModelStats    *handlers.ModelStatsHandlers
	Memory        *handlers.MemoryHandlers
	Profiles      *handlers.ProfileHandlers
	Helpers       *handlers.HelpersHandlers
	Netaudit      *handlers.NetauditHandlers
	Stacks        *handlers.StackHandlers
	KnownBad      *handlers.NetauditKnownBadHandlers
	DestOwners    *handlers.NetauditDestinationDataHandlers
	DestPlaces    *handlers.NetauditDestinationDataHandlers
	RouteTrace    *handlers.NetauditRouteTraceHandlers
	Lookups       *handlers.NetauditLookupsHandlers
	RouterConn    *handlers.NetauditRouterConnHandlers
	Footprint     *handlers.NetauditFootprintHandlers
	Weather       *handlers.WeatherHandlers
	FollowUps     *handlers.FollowUpHandlers
	Goals         *handlers.GoalHandlers
	Attention     *handlers.AttentionHandlers
	VulnData      *handlers.VulnDataHandlers
	ModelHub      *handlers.ModelHubHandlers
	ModelTune     *handlers.ModelTuneHandlers // nil without a runtime that starts llama-server
	Lab           *handlers.LabHandlers       // nil without the build service
	Devices       *handlers.NetauditDevicesHandlers
	Overview      *handlers.NetauditOverviewHandlers
	Activity      *handlers.NetauditActivityHandlers
	UbuntuData    *handlers.UbuntuDataHandlers
	Timeline      *handlers.NetauditSummaryHandlers
	Summary       *handlers.NetauditSwitchHandlers
	DeviceNames   *handlers.NetauditSwitchHandlers
	FollowUp      *handlers.NetauditSwitchHandlers
	CheckIn       *handlers.NetauditSwitchHandlers
	Decoys        *handlers.NetauditDecoyHandlers
	ScanProfiles  *handlers.NetauditProfileHandlers
	Grants        *handlers.GrantHandlers
	Capability    *handlers.CapabilityHandlers
	RouterLog     *handlers.NetauditRouterLogHandlers
	Wifi          *handlers.NetauditWifiHandlers
	OutsideLook   *handlers.NetauditOutsideLookupHandlers
	Nearby        *handlers.NetauditNearbyHandlers
	Alerts        *handlers.NetauditAlertHandlers
	Lockdown      *handlers.LockdownHandlers
	Dashboard     *handlers.DashboardHandlers
	Discovery6    *handlers.NetauditDiscovery6Handlers
	Commands      *handlers.CommandHandlers
	Webhook       *handlers.WebhookHandler
	ConnectorTest *handlers.ConnectorTestHandler
	Auth          *handlers.AuthHandlers
	Exposure      *handlers.ExposureHandlers
	Helper        *helperRoutes
	// Hosted are the stacks running in the service; each declares its routes as data and the core mounts them (plan P3b D5).
	Hosted []stacksdk.Stack
}

// wireHandlers constructs all HTTP handler types from AppServices + Dispatcher.
func wireHandlers(s *AppServices, disp *automation.Dispatcher, buildInfo *buildinfo.Info) *HandlerSet {
	hs := &HandlerSet{}
	webhookActivity := handlers.NewWebhookActivity() // the one record the webhook, Verify and the Exposure card share
	if s.auth != nil {
		trusted := func() []string { return s.AppCtx.GetSystem().Server.TrustedProxies }
		warnInvalidTrustedProxies(trusted())
		hs.Auth = handlers.NewAuthHandlers(s.auth).WithTrustedProxies(trusted).WithSessionLength(
			func() models.AuthSettings { return s.AppCtx.GetSystem().Server.Auth }, s.AppCtx.SetAuthSettings)
		hs.Exposure = handlers.NewExposureHandlers(handlers.ExposureSource{
			Auth:            s.auth,
			Bind:            func() string { return bindAddress(s.AppCtx.GetSystem()) },
			ModelHost:       func() string { return s.AppCtx.GetSystem().Server.ModelHost },
			Tokens:          s.auth.Tokens,
			Registry:        s.AppCtx.GetRegistry,
			Host:            s.AppCtx.HostSettings,
			TrustedProxies:  trusted,
			AllowedHosts:    func() []string { return s.AppCtx.GetSystem().Server.AllowedHosts },
			AddTrustedProxy: s.AppCtx.AddTrustedProxy,
			AddAllowedHost:  s.AppCtx.AddAllowedHost,
			Activity:        webhookActivity,
		})
	}
	ownerZone := func() string { return s.AppCtx.GetSettings().Reminders.Effective().Timezone }
	hs.Turns = chat.New(s, ownerZone)
	hs.Assistant = handlers.NewAssistantMessageHandler(s, hs.Turns)
	// Operator actions on queued inbound callers. These are the only paths that
	// cancel a run to free the local model, alongside the host's explicit
	// inbound-preempt policy.
	var promoteModelWait func(string) error
	var cancelModelWait func(string) bool
	if lane := s.Lane(); lane != nil {
		promoteModelWait = lane.PromoteModelWait
		cancelModelWait = lane.CancelModelWait
	}
	// Authoritative per-workspace "running" source, aggregating the assistant
	// and automation subsystems so the frontend has one endpoint to poll.
	hs.ActiveRuns = handlers.NewActiveRunsHandler(handlers.ActiveRunsSources{
		AssistantRunning:        hs.Turns.Running,
		AutomationRunning:       disp.IsAutomationRunning,
		AssistantConversationID: hs.Turns.RunningConversation,
		AssistantQueued:         hs.Turns.Queued,
		AssistantModel:          hs.Turns.RunningModel,
		LaneSnapshot:            disp.LaneSnapshot,
		PromoteModelWait:        promoteModelWait,
		CancelModelWait:         cancelModelWait,
	})
	hs.Admin = handlers.NewAdminHandlers(s.Runtime, s.AppCtx, s.Logger(), buildInfo, s.AppCtx.Orchestrator())
	hs.System = handlers.NewSystemHandlers(s.AppCtx, s.Logger(), buildInfo)
	hs.System.SetExitRequester(s.requestExit) // nil (no lifecycle) keeps the handler's direct exit
	hs.System.SetHealthCheck(s.AppCtx.HealthCheck)
	hs.Storage = handlers.NewStorageHandlers(s.StorageReport).WithBackup(handlers.BackupSource{
		Write: s.writeBackup(buildVersion(buildInfo)), Stage: s.stageRestore, Pending: s.pendingRestore, Cancel: s.cancelRestore,
		MaxUpload: maxRestoreUpload,
	})
	hs.Secrets = handlers.NewSecretsHandlers(s.AppCtx)
	hs.Process = handlers.NewProcessHandlers(s.Runtime, s.AppCtx, s.Logger())
	hs.Model = handlers.NewModelHandlers(s.Runtime, s.AppCtx)
	hs.Proxy = handlers.NewProxyHandlers(s.Runtime)
	// External /v1 callers go through the model-residency gate: a request that
	// would evict the model a run is using waits or is refused instead of
	// killing the run. Policy comes from the live scheduler settings.
	if s.Lane() != nil {
		hs.Proxy.SetInboundGate(s.gate())
	}
	if s.modelStats != nil {
		hs.Proxy.SetUsageCounter(s.modelStats)
	}
	if disp != nil {
		wsSvc := handlers.NewWorkspaceService(s.Persistence())
		hs.Dispatcher = handlers.NewDispatcherHandlers(disp, wsSvc, s.logger).WithProfiles(s.Profiles())
	}
	hs.Grants = handlers.NewGrantHandlers(handlers.NewWorkspaceService(s.Persistence()), func() tools.GrantRules {
		return grantRulesFor(storage.NewPathResolver(s.AppCtx.RootDir(), s.AppCtx.WorkspacesDir(), s.AppCtx.MetadataDir()), nil)
	}, filepath.Join(s.AppCtx.RootDir(), GrantsMovedFile)).WithConfinement(s.AppCtx.filesConfined)
	hs.Capability = handlers.NewCapabilityHandlers(capabilityFacts(s, handlers.NewWorkspaceService(s.Persistence())), s.Persistence().WorkspaceExists)
	hs.Profiles = handlers.NewProfileHandlers(s.Profiles())
	hs.Helpers = handlers.NewHelpersHandlers(s)
	hs.Netaudit = handlers.NewNetauditHandlers(s.netaudit.Scope, s.netaudit.Readiness, s.Persistence(), s.netaudit.Acks).WithFixes(s.netaudit.Fixes).WithExpectations(s.netaudit.Expectations).WithDeepChecks(s.netaudit.Deep).WithLife(s.Persistence()).WithRecheck(s.netaudit.Recheck).WithGuides(s.netauditGuides())
	hs.KnownBad = handlers.NewNetauditKnownBadHandlers(s.netaudit.KnownBadList)
	hs.DestOwners = handlers.NewNetauditDestinationDataHandlers(s.netaudit.DestinationOwners, "iptoasn.com")
	hs.DestPlaces = handlers.NewNetauditDestinationDataHandlers(s.netaudit.DestinationPlaces, "db-ip.com")
	hs.RouteTrace = handlers.NewNetauditRouteTraceHandlers(s.netaudit.RouteTrace)
	hs.Lookups = handlers.NewNetauditLookupsHandlers(s.NetauditDeviceLookups)
	hs.RouterConn = handlers.NewNetauditRouterConnHandlers(func() handlers.RouterConnControl {
		if s.netaudit == nil || s.netaudit.RouterConn == nil {
			return nil
		}
		return s.netaudit.RouterConn
	})
	hs.Footprint = handlers.NewNetauditFootprintHandlers(s.netaudit.Footprint)
	hs.Weather = handlers.NewWeatherHandlers(s.weather)
	hs.FollowUps = handlers.NewFollowUpHandlers(s.followUpControl)
	hs.Goals = handlers.NewGoalHandlers(s.goalControl, s.goalGrants)
	hs.Attention = handlers.NewAttentionHandlers(s.attentionView)
	hs.Stacks = handlers.NewStackHandlers(s.netaudit.Stacks, s.stalledMonitors)
	hs.VulnData = handlers.NewVulnDataHandlers(s.netaudit.Vulns)
	hs.ModelHub = s.modelHubHandlers()
	hs.ModelTune = s.modelTuneHandlers()
	hs.Lab = s.labHandlers()
	hs.Decoys = handlers.NewNetauditDecoyHandlers(s.netaudit.DecoyConfig, s.netaudit.Decoys, s.netaudit.DecoyStore)
	hs.ScanProfiles = handlers.NewNetauditProfileHandlers(s.netaudit.Scope)
	hs.RouterLog = handlers.NewNetauditRouterLogHandlers(s.netaudit.RouterLogConfig, s.netaudit.RouterLog)
	hs.Wifi = handlers.NewNetauditWifiHandlers(s.netaudit.Wifi, s.netaudit.Wifi, s.netaudit.WifiReady)
	hs.OutsideLook = handlers.NewNetauditOutsideLookupHandlers(s.netaudit.OutsideLookupConfig, s.netaudit.Exposure)
	hs.Nearby = handlers.NewNetauditNearbyHandlers(s.netaudit.NearbyConfig, s.netaudit.NearbyLooks)
	hs.Alerts = handlers.NewNetauditAlertHandlers(s.netaudit.Alerts)
	hs.Lockdown = handlers.NewLockdownHandlers(s.AppCtx.Lockdown())
	hs.Dashboard = handlers.NewDashboardHandlers(s.AppCtx.Dashboard())
	hs.Helper = newHelperRoutes(s.AppCtx, scopePolicy(s), helperSinks{Probes: s.netaudit.Inventory, Captures: newCaptureStore(s.AppCtx), Traffic: newHostTrafficStore(s.AppCtx), Owners: s.netaudit.currentOwners, Self: trafficSelf(s.netaudit.Scope, func() string { return bindAddress(s.AppCtx.dataMgr.System().Get()) })})
	if s.netaudit.RadioPrivileged != nil {
		s.netaudit.RadioPrivileged.Set(hs.Helper.StackPrivileged("radio"))
	}
	hs.Hosted = append(hs.Hosted, s.netaudit.hostedStacks()...)
	hs.Discovery6 = handlers.NewNetauditDiscovery6Handlers(s.netaudit.Discovery6, s.netaudit.Inventory)
	hs.Devices = handlers.NewNetauditDevicesHandlers(s.netaudit.Inventory, netauditPresence{s.netaudit.PresenceConfig, s.netaudit.Presence}).WithSuggestions(s.netaudit.Names).WithPorts(s.netaudit.Ports).WithVendors(cardMakerOf).WithDNSSilence(dnsSilence{source: s.NetauditPhoneHome}).WithAir(s.netaudit.Join)
	hs.Summary = handlers.NewNetauditSwitchHandlers(s.netaudit.Summary)
	hs.DeviceNames = handlers.NewNetauditSwitchHandlers(s.netaudit.NamesConfig)
	hs.FollowUp = handlers.NewNetauditSwitchHandlers(s.netaudit.FollowUpConfig)
	hs.CheckIn = handlers.NewNetauditSwitchHandlers(s.netaudit.CheckInConfig)
	hs.UbuntuData = handlers.NewUbuntuDataHandlers(s.netaudit.Ubuntu)
	hs.Activity = handlers.NewNetauditActivityHandlers(s.netaudit.Inventory, s.netaudit.Alerts, s.netaudit.History, s.Persistence()).WithLife(s.Persistence())
	hs.Timeline = handlers.NewNetauditSummaryHandlers(hs.Activity, hs.Turns, s.modelIsLocal)
	hs.Overview = handlers.NewNetauditOverviewHandlers(s.netaudit.Inventory, netauditPresence{s.netaudit.PresenceConfig, s.netaudit.Presence}, s.netaudit.History, s.Persistence()).WithAttackPaths(s.netaudit.AttackPathsConfig.Enabled, s.netaudit.DecoyStore)

	// Register recording routes unconditionally. The handler safely returns
	// enabled:false when no --record is configured.
	hs.Recordings = handlers.NewRecordingHandlers(s.RecordingStore, s.RecordDir(), tools.RedactForRecording)
	if s.modelStats != nil {
		hs.ModelStats = handlers.NewModelStatsHandlers(s.modelStats.Snapshot)
	}

	if store := s.AppCtx.MemoryStore(); store != nil {
		hs.Memory = handlers.NewMemoryHandlers(store).WithModelResolver(s.ModelConfig).WithSessionRetention(s.AppCtx.SessionRetention)
	}

	commTools := communicationTools(s.ToolProvider())

	registry := buildCommands(s, disp)
	hs.Commands = handlers.NewCommandHandlers(registry, ownerZone)
	hs.Admin.Commands = registry // Register also sets the Telegram command menu from these
	hs.Admin.Activity = webhookActivity
	var automationEvents *eventbus.Bus
	if disp != nil {
		automationEvents = disp.Events()
	}
	hs.ConnectorTest = &handlers.ConnectorTestHandler{Registry: s.AppCtx.GetRegistry, CommTools: commTools}
	hs.Webhook = &handlers.WebhookHandler{
		Activity:         webhookActivity,
		OwnerSeen:        func(name string) { s.presence.Note(name) },
		Commands:         registry,
		Registry:         s.AppCtx.GetRegistry,
		Persistence:      s.Persistence(),
		Events:           s.Events(),
		CommTools:        commTools,
		AutomationEvents: automationEvents,
		Turns:            hs.Turns,
		Logger:           s.Logger(),
		Limiter:          ratelimiter.NewLimiter(utils.NewRealClock()),
		// Connector messages carry no browser timezone; the owner's configured zone
		// keeps "tomorrow morning" meaning the owner's morning.
		OwnerTimezone: ownerZone,
		LockedDown:    s.AppCtx.LockedDown,
		Root:          s.AppCtx.RootContext,
	}
	hs.Webhook.Approvals = s.buttonPresses()

	return hs
}

func buildHTTP(s *AppServices, disp *automation.Dispatcher, buildInfo *buildinfo.Info) http.Handler {
	hs := wireHandlers(s, disp, buildInfo)

	// Register the clear-runtime-data active-work guard: refuse to clear runtime
	// state while any assistant run or automation is executing (Phase 10). The
	// checker fails closed if workspaces cannot be enumerated.
	if disp != nil {
		s.AppCtx.SetActiveWorkChecker(activeWorkChecker(workProbe{
			listWorkspaces: func() ([]string, error) {
				workspaces, err := s.Persistence().ListWorkspaces()
				ids := make([]string, 0, len(workspaces))
				for _, ws := range workspaces {
					ids = append(ids, ws.ID)
				}
				return ids, err
			},
			assistantBusy:  func(id string) bool { return hs.Turns.Running(id) || hs.Turns.Queued(id) },
			automationBusy: disp.IsAutomationRunning,
			// Queued lane entries are active work too: the lanes are in-memory, so clearing runtime data with a
			// queued run would silently drop it.
			laneQueued: func() bool {
				for _, lane := range disp.LaneSnapshot().Lanes {
					if len(lane.Queued) > 0 {
						return true
					}
				}
				return false
			},
		}))
	}

	hostname, _ := os.Hostname()
	var inner http.Handler = buildRouter(hs)
	if s.auth != nil {
		inner = api.AuthenticateWith(inner, s.auth, stackStepUpRoutes(hs.Hosted))
	}
	return api.Guard(api.CompressJSON(inner), api.GuardConfig{
		Hostname:     hostname,
		AllowedHosts: func() []string { return s.AppCtx.GetSystem().Server.AllowedHosts },
	})
}

// stackStepUpRoutes are the writes the hosted stacks declare with the step-up access, checked exactly as the core's own table is.
func stackStepUpRoutes(stacks []stacksdk.Stack) []api.StepUpRoute {
	var out []api.StepUpRoute
	for _, st := range stacks {
		out = append(out, api.StackStepUpRoutes(st.Manifest())...)
	}
	return out
}

func buildRouter(hs *HandlerSet) http.Handler {

	router := api.NewRouter()

	jsonMethodNotAllowed := api.WithMethodNotAllowed(http.HandlerFunc(api.MethodNotAllowedJSON))
	textMethodNotAllowed := api.WithMethodNotAllowed(http.HandlerFunc(api.MethodNotAllowedText))

	// Admin — state, page, balance, webhook
	router.Get("/admin/api/state", hs.Admin.AdminStateHandler, textMethodNotAllowed)
	router.Get("/admin/api/orchestrator/balance", hs.Admin.AdminICUBalanceHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/connectors/{name}/webhook", hs.Admin.AdminConnectorWebhookHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/connectors/{name}/test", hs.ConnectorTest.ServeHTTP, jsonMethodNotAllowed)
	router.Get(api.WidgetFramePath, api.WidgetFrameHandler, jsonMethodNotAllowed)
	router.Get(api.WidgetProbePath, api.WidgetProbeHandler, jsonMethodNotAllowed)
	router.Get("/admin/", hs.Admin.AdminPageHandler, textMethodNotAllowed)

	// System — version, config, host, terminal, restart
	router.Get("/admin/api/version", hs.System.AdminVersionHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/health", hs.System.AdminHealthHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/config", hs.System.AdminConfigHandler, jsonMethodNotAllowed)
	router.Put("/admin/api/config", hs.System.AdminConfigUpdateHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/system", hs.System.AdminSystemHandler, jsonMethodNotAllowed)
	router.Put("/admin/api/system", hs.System.AdminSystemPutHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/system/restart", hs.System.AdminRestartHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/system/storage", hs.Storage.Get, jsonMethodNotAllowed)
	router.Post("/admin/api/system/backup", hs.Storage.Backup, jsonMethodNotAllowed)
	router.Get("/admin/api/system/restore", hs.Storage.PendingRestore, jsonMethodNotAllowed)
	router.Post("/admin/api/system/restore", hs.Storage.Restore, jsonMethodNotAllowed)
	router.Delete("/admin/api/system/restore", hs.Storage.CancelRestore, jsonMethodNotAllowed)
	router.Post("/admin/api/system/factory-reset", hs.System.AdminFactoryResetHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/system/clear-runtime-data", hs.System.AdminClearRuntimeDataHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/system/wipeout", hs.System.AdminWipeoutHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/helper", hs.Helper.status, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/capture-window", hs.Helper.capture, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/host-traffic", hs.Helper.traffic, jsonMethodNotAllowed)
	router.Get(api.HelperSessionsPath, hs.Helper.sessionList, jsonMethodNotAllowed)
	router.Post(api.HelperSessionsPath, hs.Helper.sessionBegin, jsonMethodNotAllowed)
	router.Delete(api.HelperSessionsPath, hs.Helper.sessionEndAll, jsonMethodNotAllowed)
	router.Delete(api.HelperSessionPath, hs.Helper.sessionEnd, jsonMethodNotAllowed)
	for _, rt := range api.HelperRoutes() {
		router.Post(rt.Path, hs.Helper.handlers[rt.Path], jsonMethodNotAllowed)
	}
	router.Get("/admin/api/host", hs.System.AdminHostSettingsHandler, jsonMethodNotAllowed)
	router.Put("/admin/api/host", hs.System.AdminHostSettingsPutHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/host/terminal/reset", hs.System.AdminTerminalResetHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/host/terminal/sessions", hs.System.AdminTerminalSessionsHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/logs", hs.Process.AdminLogsHandler, jsonMethodNotAllowed)
	router.Delete("/admin/api/logs", hs.Process.AdminLogsClearHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/log-level", hs.Process.AdminLogLevelHandler, jsonMethodNotAllowed)
	router.Put("/admin/api/log-level", hs.Process.AdminLogLevelUpdateHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/app-logs", hs.Process.AdminAppLogsHandler, textMethodNotAllowed)
	router.Delete("/admin/api/app-logs", hs.Process.AdminAppLogsClearHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/app-logs/tail", hs.Process.AdminAppLogsTailHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/metrics", hs.Process.AdminMetricsHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/metrics/footprint", hs.Process.AdminFootprintHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/start", hs.Process.AdminStartHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/stop", hs.Process.AdminStopHandler, textMethodNotAllowed)
	router.Get("/admin/api/runtime/processes", hs.Process.AdminProcessesHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/runtime/processes/{pid}/stop", hs.Process.AdminProcessKillHandler, jsonMethodNotAllowed)

	router.Get("/admin/api/providers/models", hs.Model.AdminListProviderModelsHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/providers/manifests", hs.Model.AdminListProviderManifestsHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/providers/test", hs.Model.AdminTestProviderConnectionHandler, jsonMethodNotAllowed)

	// Model registry — CRUD + registry view
	router.Get("/admin/api/engine", hs.Model.EngineHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/models/values", hs.Model.ValuesHandler, jsonMethodNotAllowed)
	if hs.ModelTune != nil {
		router.Get("/admin/api/models/tune", hs.ModelTune.Get, jsonMethodNotAllowed)
		router.Post("/admin/api/models/tune", hs.ModelTune.Start, jsonMethodNotAllowed)
		router.Delete("/admin/api/models/tune", hs.ModelTune.Stop, jsonMethodNotAllowed)
	}
	router.Post("/admin/api/models", hs.Model.AdminAddModelHandler, jsonMethodNotAllowed)
	router.Put("/admin/api/models", hs.Model.AdminUpdateModelHandler, jsonMethodNotAllowed)
	router.Delete("/admin/api/models", hs.Model.AdminDeleteModelHandler, jsonMethodNotAllowed)
	router.Delete("/admin/api/models/all", hs.Model.AdminDeleteAllModelsHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/modelhub", hs.ModelHub.Overview, jsonMethodNotAllowed)
	router.Get("/admin/api/modelhub/search", hs.ModelHub.Search, jsonMethodNotAllowed)
	router.Get("/admin/api/modelhub/model", hs.ModelHub.Repo, jsonMethodNotAllowed)
	router.Get("/admin/api/modelhub/downloads", hs.ModelHub.List, jsonMethodNotAllowed)
	router.Post("/admin/api/modelhub/downloads", hs.ModelHub.Start, jsonMethodNotAllowed)
	router.Delete("/admin/api/modelhub/downloads", hs.ModelHub.ClearFinished, jsonMethodNotAllowed)
	router.Post("/admin/api/modelhub/downloads/pause", hs.ModelHub.PauseAll, jsonMethodNotAllowed)
	router.Post("/admin/api/modelhub/downloads/resume", hs.ModelHub.ResumeAll, jsonMethodNotAllowed)
	router.Get("/admin/api/modelhub/downloads/speed", hs.ModelHub.Speed, jsonMethodNotAllowed)
	router.Put("/admin/api/modelhub/downloads/speed", hs.ModelHub.SetSpeed, jsonMethodNotAllowed)
	router.Get("/admin/api/modelhub/account", hs.ModelHub.AccountStatus, jsonMethodNotAllowed)
	router.Put("/admin/api/modelhub/account", hs.ModelHub.Connect, jsonMethodNotAllowed)
	router.Delete("/admin/api/modelhub/account", hs.ModelHub.Disconnect, jsonMethodNotAllowed)
	router.Post("/admin/api/modelhub/downloads/{id}/pause", hs.ModelHub.Pause, jsonMethodNotAllowed)
	router.Post("/admin/api/modelhub/downloads/{id}/resume", hs.ModelHub.Resume, jsonMethodNotAllowed)
	router.Delete("/admin/api/modelhub/downloads/{id}", hs.ModelHub.Remove, jsonMethodNotAllowed)
	router.Get("/admin/api/modelhub/downloads/{id}/file", hs.ModelHub.Model, jsonMethodNotAllowed)
	router.Delete("/admin/api/modelhub/downloads/{id}/file", hs.ModelHub.DeleteModel, jsonMethodNotAllowed)
	router.Get("/admin/api/registry", hs.Model.AdminRegistryHandler, jsonMethodNotAllowed)
	router.Put("/admin/api/registry", hs.Model.AdminRegistryPutHandler, jsonMethodNotAllowed)

	// Templates
	router.Get("/admin/api/templates", hs.Admin.ListTemplatesHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/templates/", hs.Admin.GetTemplateHandler, jsonMethodNotAllowed)

	// Secrets — whether they can be read, and the way out when they cannot
	router.Get("/admin/api/secrets/status", hs.Secrets.StatusHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/secrets/start-again", hs.Secrets.StartAgainHandler, jsonMethodNotAllowed)

	// Secrets — provider API keys
	router.Get("/admin/api/secrets/keys", hs.Secrets.AdminProviderKeysHandler, jsonMethodNotAllowed)
	router.Put("/admin/api/secrets/keys", hs.Secrets.AdminProviderKeysPutHandler, jsonMethodNotAllowed)
	router.Delete("/admin/api/secrets/keys", hs.Secrets.AdminProviderKeyDeleteHandler, jsonMethodNotAllowed)

	// Secrets — tool secrets (search, communication, etc.)
	router.Get("/admin/api/secrets/tools", hs.Secrets.AdminToolSecretHandler, jsonMethodNotAllowed)
	router.Put("/admin/api/secrets/tools", hs.Secrets.AdminToolSecretPutHandler, jsonMethodNotAllowed)
	router.Delete("/admin/api/secrets/tools", hs.Secrets.AdminToolSecretDeleteHandler, jsonMethodNotAllowed)

	// Recordings
	if hs.Recordings != nil {
		router.Get("/admin/api/recordings", hs.Recordings.List, jsonMethodNotAllowed)
		router.Get("/admin/api/recordings/status", hs.Recordings.Status, jsonMethodNotAllowed)
		router.Get("/admin/api/recordings/content/{id...}", hs.Recordings.Content, jsonMethodNotAllowed)
		router.Get("/admin/api/recordings/{id}", hs.Recordings.Get, jsonMethodNotAllowed)
		router.Delete("/admin/api/recordings/{id}", hs.Recordings.Delete, jsonMethodNotAllowed)
	}

	// Model use counts (ADR-0085)
	if hs.ModelStats != nil {
		router.Get("/admin/api/model-stats", hs.ModelStats.AdminModelStatsHandler, jsonMethodNotAllowed)
	}

	// Dispatcher
	if hs.Dispatcher != nil {
		router.Get("/admin/api/dispatcher/automations", hs.Dispatcher.ListAutomations, jsonMethodNotAllowed)
		router.Post("/admin/api/dispatcher/trigger/{"+models.WorkspaceIDParam+"}/{automation}", hs.Dispatcher.TriggerAutomation, jsonMethodNotAllowed)
		router.Delete("/admin/api/dispatcher/queue/{"+models.WorkspaceIDParam+"}/{automation}", hs.Dispatcher.CancelQueuedHandler, jsonMethodNotAllowed)
		router.Post("/admin/api/dispatcher/stop/{"+models.WorkspaceIDParam+"}", hs.Dispatcher.StopAutomation, jsonMethodNotAllowed)
		router.Post("/admin/api/dispatcher/schedule/preview", hs.Dispatcher.PreviewSchedule, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/metrics", hs.Dispatcher.GetDispatcherMetrics, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/activity", hs.Dispatcher.GetGlobalActivity, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/activity/{run}", hs.Dispatcher.GetActivityRun, jsonMethodNotAllowed)

		router.Get("/admin/api/dispatcher/workspaces", hs.Dispatcher.ListWorkspaces, jsonMethodNotAllowed)
		router.Post("/admin/api/dispatcher/workspaces", hs.Dispatcher.CreateWorkspace, jsonMethodNotAllowed)
		router.Post("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/automations", hs.Dispatcher.CreateAutomation, jsonMethodNotAllowed)
		router.Put("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/automations/{automation}", hs.Dispatcher.UpdateAutomation, jsonMethodNotAllowed)
		router.Delete("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/automations/{automation}", hs.Dispatcher.DeleteAutomation, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/automations/{automation}/journal", hs.Dispatcher.GetAutomationJournal, jsonMethodNotAllowed)
		router.Delete("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/automations/{automation}/journal", hs.Dispatcher.ClearAutomationJournal, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/automations/{automation}/reports", hs.Dispatcher.GetAutomationReports, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/tree", hs.Dispatcher.ListWorkspaceTree, jsonMethodNotAllowed)
		// {file...} matches nested workspace-relative paths (plan D4).
		router.Get("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/files/{file...}", hs.Dispatcher.ReadWorkspaceFile, jsonMethodNotAllowed)
		router.Put("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/files/{file...}", hs.Dispatcher.WriteWorkspaceFile, jsonMethodNotAllowed)
		router.Delete("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/files/{file...}", hs.Dispatcher.DeleteWorkspaceFile, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/state", hs.Dispatcher.GetWorkspaceState, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/config", hs.Dispatcher.GetWorkspaceConfig, jsonMethodNotAllowed)
		router.Put("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/config", hs.Dispatcher.UpdateWorkspaceConfig, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/heartbeat", hs.Dispatcher.GetHeartbeat, jsonMethodNotAllowed)
		router.Put("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/heartbeat", hs.Dispatcher.PutHeartbeat, jsonMethodNotAllowed)
		router.Get("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/live", hs.Dispatcher.StreamWorkspaceEvents, textMethodNotAllowed)
		router.Get("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}/processlogs", hs.Process.AdminWorkspaceProcessLogsHandler, jsonMethodNotAllowed)
		router.Delete("/admin/api/dispatcher/workspaces/{"+models.WorkspaceIDParam+"}", hs.Dispatcher.DeleteWorkspace, jsonMethodNotAllowed)
		router.Delete("/admin/api/dispatcher/runs/{"+models.WorkspaceIDParam+"}/run/{run}", hs.Dispatcher.DeleteRun, jsonMethodNotAllowed)
		router.Delete("/admin/api/dispatcher/runs/{"+models.WorkspaceIDParam+"}/{automation}", hs.Dispatcher.DeleteAutomationRuns, jsonMethodNotAllowed)
	}

	router.Get("/admin/", hs.Admin.AdminPageHandler, textMethodNotAllowed)

	// Proxy
	router.Any("/v1/chat/completions", http.HandlerFunc(hs.Proxy.EnsureModelProxyHandler))
	// Out-of-band cancel for a caller whose request is held waiting for the
	// local model; the key is returned in the busy/queued answer.
	router.Delete("/v1/queue/{"+handlers.QueueKeyParam+"}", http.HandlerFunc(hs.Proxy.ServeQueueCancel), jsonMethodNotAllowed)
	// OpenAI-compatible model catalogue for external OpenAI-format clients
	// pointed at this proxy (metadata discovery; see ProxyHandlers.ModelsListHandler).
	router.Get("/v1/models", http.HandlerFunc(hs.Proxy.ModelsListHandler), jsonMethodNotAllowed)

	registerLabRoutes(router, hs.Lab, jsonMethodNotAllowed)

	// Conversation API
	router.Any("/admin/api/conversation/message", hs.Assistant)
	router.Post("/admin/api/conversation/cancel", hs.Assistant.CancelAssistantHandler, jsonMethodNotAllowed)
	router.Post("/admin/api/conversation/guardrail-decision", hs.Assistant.GuardrailDecisionHandler, jsonMethodNotAllowed)
	router.Get("/admin/api/conversation/sessions/{"+models.WorkspaceIDParam+"}", hs.Assistant.ListSessions, jsonMethodNotAllowed)
	router.Get("/admin/api/conversation/sessions/{"+models.WorkspaceIDParam+"}/{session}", hs.Assistant.GetSession, jsonMethodNotAllowed)
	router.Delete("/admin/api/conversation/sessions/{"+models.WorkspaceIDParam+"}/{session}", hs.Assistant.DeleteSession, jsonMethodNotAllowed)
	router.Delete("/admin/api/conversation/sessions/{"+models.WorkspaceIDParam+"}", hs.Assistant.DeleteAllSessions, jsonMethodNotAllowed)
	router.Patch("/admin/api/conversation/sessions/{"+models.WorkspaceIDParam+"}/{session}", hs.Assistant.RenameSession, jsonMethodNotAllowed)
	router.Post("/admin/api/conversation/sessions/{"+models.WorkspaceIDParam+"}/{session}/memory-review", hs.Assistant.ReviewMemories, jsonMethodNotAllowed)
	router.Post("/admin/api/conversation/sessions/{"+models.WorkspaceIDParam+"}/{session}/automation-draft", hs.Assistant.DraftAutomation, jsonMethodNotAllowed)
	router.Post("/admin/api/conversation/sessions/{"+models.WorkspaceIDParam+"}/{session}/goal-draft", hs.Assistant.DraftGoal, jsonMethodNotAllowed)
	router.Get("/admin/api/workspaces/{"+models.WorkspaceIDParam+"}/active-runs", hs.ActiveRuns.ServeHTTP, jsonMethodNotAllowed)
	// Workspace-independent lane state for the always-visible header indicator.
	router.Get("/admin/api/active-runs", hs.ActiveRuns.ServeGlobalHTTP, jsonMethodNotAllowed)
	// Operator actions on a queued inbound caller: serve it now (cancelling the
	// run holding the model) or drop it.
	router.Post("/admin/api/queue/{queue_key}/promote", hs.ActiveRuns.ServePromoteHTTP, jsonMethodNotAllowed)
	router.Post("/admin/api/queue/{queue_key}/cancel", hs.ActiveRuns.ServeCancelHTTP, jsonMethodNotAllowed)

	router.Get("/admin/api/profiles", hs.Profiles.List, jsonMethodNotAllowed)
	router.Get("/admin/api/profile-schema", hs.Profiles.Schema, jsonMethodNotAllowed)
	router.Get("/admin/api/profiles/{id}", hs.Profiles.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/profiles/{id}", hs.Profiles.Put, jsonMethodNotAllowed)
	router.Delete("/admin/api/profiles/{id}", hs.Profiles.Delete, jsonMethodNotAllowed)
	router.Get("/admin/api/helpers", hs.Helpers.Status, jsonMethodNotAllowed)
	router.Get("/admin/api/weather/search", hs.Weather.Search, jsonMethodNotAllowed)
	router.Post("/admin/api/weather/test", hs.Weather.Test, jsonMethodNotAllowed)
	router.Get("/admin/api/weather", hs.Weather.Current, jsonMethodNotAllowed)
	router.Get("/admin/api/followups", hs.FollowUps.List, jsonMethodNotAllowed)
	router.Get("/admin/api/attention/held", hs.Attention.Held, jsonMethodNotAllowed)
	router.Post("/admin/api/followups/{id}/cancel", hs.FollowUps.Cancel, jsonMethodNotAllowed)
	router.Post("/admin/api/followups/{id}/snooze", hs.FollowUps.Snooze, jsonMethodNotAllowed)
	router.Delete("/admin/api/followups/{id}", hs.FollowUps.Delete, jsonMethodNotAllowed)
	router.Post("/admin/api/followups/clear-finished", hs.FollowUps.ClearFinished, jsonMethodNotAllowed)
	router.Get("/admin/api/goals", hs.Goals.List, jsonMethodNotAllowed)
	router.Post("/admin/api/goals", hs.Goals.Create, jsonMethodNotAllowed)
	router.Get("/admin/api/goals/{id}", hs.Goals.Get, jsonMethodNotAllowed)
	router.Post("/admin/api/goals/{id}/steer", hs.Goals.Steer, jsonMethodNotAllowed)
	for _, a := range []goals.Action{goals.ActionPause, goals.ActionResume, goals.ActionAbandon, goals.ActionConfirm, goals.ActionReopen, goals.ActionApprove, goals.ActionDismiss} {
		router.Post("/admin/api/goals/{id}/"+string(a), hs.Goals.Act(a), jsonMethodNotAllowed)
	}
	router.Get("/admin/api/netaudit/footprint", hs.Footprint.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/footprint", hs.Footprint.Put, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/footprint/key", hs.Footprint.PutKey, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/footprint/key", hs.Footprint.DeleteKey, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/footprint/check", hs.Footprint.Check, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/known-bad", hs.KnownBad.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/known-bad/key", hs.KnownBad.PutAddress, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/known-bad/key", hs.KnownBad.DeleteAddress, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/known-bad/download", hs.KnownBad.Download, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/destination-data", hs.DestOwners.Get, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/destination-data/download", hs.DestOwners.Download, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/destination-data", hs.DestOwners.Delete, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/destination-places", hs.DestPlaces.Get, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/destination-places/download", hs.DestPlaces.Download, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/destination-places", hs.DestPlaces.Delete, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/route-trace", hs.RouteTrace.Get, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/route-trace", hs.RouteTrace.Start, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/device-lookups", hs.Lookups.Get, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/router-connections", hs.RouterConn.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/router-connections", hs.RouterConn.PutTarget, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/router-connections/key", hs.RouterConn.PutKey, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/router-connections/key", hs.RouterConn.DeleteKey, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/router-connections/fingerprint", hs.RouterConn.Fingerprint, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/router-connections/pin", hs.RouterConn.Pin, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/router-connections/read", hs.RouterConn.Read, jsonMethodNotAllowed)
	router.Get("/admin/api/stacks", hs.Stacks.List, jsonMethodNotAllowed)
	router.Get("/admin/api/stacks/{stack}", hs.Stacks.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/stacks/{stack}/modules/{id}", hs.Stacks.PutModule, jsonMethodNotAllowed)
	router.Post("/admin/api/stacks/{stack}/off", hs.Stacks.PostOff, jsonMethodNotAllowed)
	router.Post("/admin/api/stacks/{stack}/on", hs.Stacks.PostOn, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/scope", hs.Netaudit.GetScope, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/scope", hs.Netaudit.PutScope, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/scope/preview", hs.Netaudit.PreviewScope, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/targets/check", hs.Netaudit.CheckTargets, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/readiness", hs.Netaudit.GetReadiness, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/vulndata", hs.VulnData.Get, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/vulndata", hs.VulnData.Clear, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/vulndata/download", hs.VulnData.Download, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/vulndata/cancel", hs.VulnData.Cancel, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/vulndata/import", hs.VulnData.Import, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/overview", hs.Overview.Get, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/activity", hs.Activity.Get, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/ubuntu-data", hs.UbuntuData.Get, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/ubuntu-data", hs.UbuntuData.Clear, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/ubuntu-data/update", hs.UbuntuData.Update, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/activity/summary", hs.Timeline.Post, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/weekly-summary", hs.Summary.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/weekly-summary", hs.Summary.Put, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/device-names", hs.DeviceNames.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/device-names", hs.DeviceNames.Put, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/follow-up-scan", hs.FollowUp.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/follow-up-scan", hs.FollowUp.Put, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/daily-check-in", hs.CheckIn.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/daily-check-in", hs.CheckIn.Put, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/devices", hs.Devices.List, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/devices/{mac}", hs.Devices.Update, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/devices/{mac}", hs.Devices.Forget, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/devices/{mac}/dismiss-suggestion", hs.Devices.DismissSuggestion, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/devices/gateway/confirm", hs.Devices.ConfirmGateway, jsonMethodNotAllowed)
	router.Get("/admin/api/capabilities", hs.Capability.Get, jsonMethodNotAllowed)
	router.Get("/admin/api/grants", hs.Grants.Get, jsonMethodNotAllowed)
	router.Post("/admin/api/grants/preview", hs.Grants.Preview, jsonMethodNotAllowed)
	router.Put("/admin/api/grants", hs.Grants.Put, jsonMethodNotAllowed)
	router.Post("/admin/api/grants/narrow", hs.Grants.Narrow, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/profiles", hs.ScanProfiles.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/profiles", hs.ScanProfiles.Put, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/decoys", hs.Decoys.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/decoys", hs.Decoys.Put, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/decoys/touches", hs.Decoys.Clear, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/router-log", hs.RouterLog.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/router-log", hs.RouterLog.Put, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/wifi", hs.Wifi.Get, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/wifi/look", hs.Wifi.Look, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/wifi/networks", hs.Wifi.AddNetwork, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/wifi/networks", hs.Wifi.RemoveNetwork, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/wifi/confirm", hs.Wifi.Confirm, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/outside-lookup", hs.OutsideLook.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/outside-lookup", hs.OutsideLook.Put, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/nearby", hs.Nearby.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/nearby", hs.Nearby.Put, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/nearby/look", hs.Nearby.Look, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/alerts", hs.Alerts.Events, jsonMethodNotAllowed)
	router.Get("/admin/api/dashboard", hs.Dashboard.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/dashboard", hs.Dashboard.Put, jsonMethodNotAllowed)
	router.Delete("/admin/api/dashboard", hs.Dashboard.Delete, jsonMethodNotAllowed)
	router.Get("/admin/api/lockdown", hs.Lockdown.Get, jsonMethodNotAllowed)
	router.Post("/admin/api/lockdown", hs.Lockdown.Engage, jsonMethodNotAllowed)
	router.Delete("/admin/api/lockdown", hs.Lockdown.Release, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/ipv6-discovery", hs.Discovery6.Get, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/ipv6-discovery", hs.Discovery6.Put, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/presence", hs.Devices.GetPresence, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/presence", hs.Devices.PutPresence, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/findings", hs.Netaudit.GetFindings, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/acks", hs.Netaudit.ListAcks, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/acks", hs.Netaudit.AcceptFinding, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/acks", hs.Netaudit.RevokeAck, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/fixes", hs.Netaudit.MarkFixed, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/fixes", hs.Netaudit.UnmarkFixed, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/recheck", hs.Netaudit.RecheckFinding, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/deep", hs.Netaudit.ListDeepChecks, jsonMethodNotAllowed)
	router.Post("/admin/api/netaudit/deep", hs.Netaudit.RunDeepCheck, jsonMethodNotAllowed)
	router.Get("/admin/api/netaudit/expectations", hs.Netaudit.ListExpectations, jsonMethodNotAllowed)
	router.Put("/admin/api/netaudit/expectations", hs.Netaudit.SetExpectation, jsonMethodNotAllowed)
	router.Delete("/admin/api/netaudit/expectations", hs.Netaudit.RemoveExpectation, jsonMethodNotAllowed)

	router.Get("/admin/api/commands", hs.Commands.List, jsonMethodNotAllowed)
	router.Post("/admin/api/commands/run", hs.Commands.Run, jsonMethodNotAllowed)
	router.Post("/admin/api/commands/preview", hs.Commands.Preview, jsonMethodNotAllowed)

	// Memory API
	if hs.Memory != nil {
		router.Get("/admin/api/memory/{"+models.WorkspaceIDParam+"}", hs.Memory.ListMemories, jsonMethodNotAllowed)
		router.Post("/admin/api/memory/{"+models.WorkspaceIDParam+"}", hs.Memory.CreateMemory, jsonMethodNotAllowed)
		router.Get("/admin/api/memory/{"+models.WorkspaceIDParam+"}/injection-preview", hs.Memory.InjectionPreview, jsonMethodNotAllowed)
		router.Get("/admin/api/memory/{"+models.WorkspaceIDParam+"}/stale", hs.Memory.ListStale, jsonMethodNotAllowed)
		router.Get("/admin/api/memory/{"+models.WorkspaceIDParam+"}/archived", hs.Memory.ListArchived, jsonMethodNotAllowed)
		router.Post("/admin/api/memory/{"+models.WorkspaceIDParam+"}/archive", hs.Memory.ArchiveStale, jsonMethodNotAllowed)
		router.Get("/admin/api/memory/{"+models.WorkspaceIDParam+"}/duplicates", hs.Memory.ListDuplicates, jsonMethodNotAllowed)
		router.Post("/admin/api/memory/{"+models.WorkspaceIDParam+"}/archive-duplicates", hs.Memory.ArchiveDuplicates, jsonMethodNotAllowed)
		router.Post("/admin/api/memory/{"+models.WorkspaceIDParam+"}/keep", hs.Memory.KeepFacts, jsonMethodNotAllowed)
		router.Post("/admin/api/memory/{"+models.WorkspaceIDParam+"}/archive/restore", hs.Memory.RestoreArchived, jsonMethodNotAllowed)
		router.Get("/admin/api/memory/{"+models.WorkspaceIDParam+"}/export", hs.Memory.ExportMemory, jsonMethodNotAllowed)
		router.Post("/admin/api/memory/{"+models.WorkspaceIDParam+"}/import", hs.Memory.ImportMemory, jsonMethodNotAllowed)
		router.Get("/admin/api/memory/{"+models.WorkspaceIDParam+"}/notes", hs.Memory.GetNotes, jsonMethodNotAllowed)
		router.Put("/admin/api/memory/{"+models.WorkspaceIDParam+"}/notes", hs.Memory.PutNotes, jsonMethodNotAllowed)
		router.Post("/admin/api/memory/{"+models.WorkspaceIDParam+"}/search", hs.Memory.SearchMemories, jsonMethodNotAllowed)
		router.Get("/admin/api/memory/{"+models.WorkspaceIDParam+"}/{id}", hs.Memory.GetMemory, jsonMethodNotAllowed)
		router.Put("/admin/api/memory/{"+models.WorkspaceIDParam+"}/{id}", hs.Memory.UpdateMemory, jsonMethodNotAllowed)
		router.Delete("/admin/api/memory/{"+models.WorkspaceIDParam+"}/{id}", hs.Memory.DeleteMemory, jsonMethodNotAllowed)
		router.Delete("/admin/api/memory/{"+models.WorkspaceIDParam+"}", hs.Memory.ClearWorkspace, jsonMethodNotAllowed)
	}

	// Sign-in. Only status, setup, login and logout are open to someone not signed in (api.Authenticate decides that from
	// the path); the rest need a session, and creating a token needs the passphrase again.
	if hs.Auth != nil {
		router.Get("/admin/api/auth/status", hs.Auth.Status, jsonMethodNotAllowed)
		router.Post("/admin/api/auth/setup", hs.Auth.Setup, jsonMethodNotAllowed)
		router.Post("/admin/api/auth/login", hs.Auth.Login, jsonMethodNotAllowed)
		router.Post("/admin/api/auth/logout", hs.Auth.Logout, jsonMethodNotAllowed)
		router.Post("/admin/api/auth/reauth", hs.Auth.Reauth, jsonMethodNotAllowed)
		router.Get("/admin/api/auth/sessions", hs.Auth.Sessions, jsonMethodNotAllowed)
		router.Delete("/admin/api/auth/sessions", hs.Auth.RevokeSession, jsonMethodNotAllowed)
		router.Post("/admin/api/auth/sessions/revoke-all", hs.Auth.RevokeAllSessions, jsonMethodNotAllowed)
		router.Post("/admin/api/auth/passphrase", hs.Auth.ChangePassphrase, jsonMethodNotAllowed)
		router.Get("/admin/api/auth/tokens", hs.Auth.Tokens, jsonMethodNotAllowed)
		router.Post("/admin/api/auth/tokens", hs.Auth.CreateToken, jsonMethodNotAllowed)
		router.Delete("/admin/api/auth/tokens", hs.Auth.RevokeToken, jsonMethodNotAllowed)
		router.Get("/admin/api/auth/events", hs.Auth.Events, jsonMethodNotAllowed)
		router.Get("/admin/api/auth/exposure", hs.Exposure.Get, jsonMethodNotAllowed)
		router.Post("/admin/api/auth/exposure/trust-proxy", hs.Exposure.TrustProxy, jsonMethodNotAllowed)
		router.Post("/admin/api/auth/exposure/allowed-hosts", hs.Exposure.AddAllowedHost, jsonMethodNotAllowed)
		router.Get("/admin/api/auth/session-length", hs.Auth.SessionLength, jsonMethodNotAllowed)
		router.Put("/admin/api/auth/session-length", hs.Auth.SetSessionLength, jsonMethodNotAllowed)
	}

	// Public webhooks — external platforms POST here (no admin auth)
	if hs.Webhook != nil {
		router.Post("/api/v1/webhooks/{connector_name}", hs.Webhook.ServeHTTP, jsonMethodNotAllowed)
	}

	for _, st := range hs.Hosted {
		if err := api.MountStackRoutes(router, st, nil); err != nil {
			panic(fmt.Sprintf("stack %q: %v", st.Manifest().ID, err)) // a manifest that cannot be mounted is a programming error, caught by the tests
		}
	}

	return router
}

// workProbe is how the runtime-data guard asks what is running; it is narrow so the guard can be tested without handlers.
type workProbe struct {
	listWorkspaces func() ([]string, error)
	assistantBusy  func(workspaceID string) bool
	automationBusy func(workspaceID string) bool
	laneQueued     func() bool
}

// activeWorkChecker reports whether any assistant run or automation is executing or queued, and fails closed (busy) when
// the workspaces cannot be listed.
func activeWorkChecker(p workProbe) func() bool {
	return func() bool {
		ids, err := p.listWorkspaces()
		if err != nil {
			return true
		}
		for _, id := range ids {
			if p.assistantBusy(id) || p.automationBusy(id) {
				return true
			}
		}
		return p.laneQueued()
	}
}

// warnInvalidTrustedProxies names the server.trusted_proxies entries that are neither an address nor a range: they trust
// nothing, which would otherwise look like a working proxy setting that has no effect.
func warnInvalidTrustedProxies(entries []string) {
	if bad := api.InvalidProxyEntries(entries); len(bad) > 0 {
		logging.Warn("server.trusted_proxies has entries that are not an address or a range; they are ignored", "entries", bad)
	}
}
