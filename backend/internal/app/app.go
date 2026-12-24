package app

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"llm-proxy/internal/buildinfo"
	"llm-proxy/internal/core/automation"
	"llm-proxy/internal/core/runlane"
	"llm-proxy/internal/platform/lifecycle"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/internal/platform/network"
	"llm-proxy/internal/platform/rundir"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

type App struct {
	server       *http.Server
	services     *AppServices
	dispatcher   *automation.Dispatcher
	runLane      *runlane.Scheduler
	serverCancel context.CancelFunc
	// exit ends the app's context on a Restart request and keeps the code the process leaves with.
	exit *lifecycle.Exit
	done <-chan struct{}
}

// Done is closed when the app should shut down: the process was signalled, or something asked to exit (Restart).
func (a *App) Done() <-chan struct{} {
	return a.done
}

// ExitCode is the code the process should leave with after Shutdown: 0 on a signal, the asked code otherwise.
func (a *App) ExitCode() int {
	return a.exit.Code()
}

// HealthCheck reports whether the service can do its work (AppContext.HealthCheck): the watchdog asks it before each ping.
func (a *App) HealthCheck(ctx context.Context) error {
	return a.services.AppCtx.HealthCheck(ctx)
}

func (a *App) Handler() http.Handler {
	return a.server.Handler
}

func (a *App) ListenAndServe() error {
	return a.server.ListenAndServe()
}

func (a *App) Shutdown(ctx context.Context) error {
	logging.Info("Shutting down application...")

	// Cancel server base context first to immediately signal all active
	// handlers (including SSE connections) so server.Shutdown can close
	// connections without waiting for the 15s timeout.
	if a.serverCancel != nil {
		a.serverCancel()
	}

	// 1. Shutdown HTTP server
	if err := a.server.Shutdown(ctx); err != nil {
		logging.Error("HTTP server shutdown error", "error", err)
	}

	// 2. Stop dispatcher (bounded by ctx so in-flight cron jobs cannot stall
	//    shutdown past the deadline)
	if a.dispatcher != nil {
		logging.Info("Stopping automation dispatcher...")
		a.dispatcher.Stop(ctx)
	}

	// 2.4 Runs have stopped recording: write the pending memory usage counts now,
	// synchronously, rather than trusting a background goroutine to finish before
	// the process exits.
	a.flushMemoryUsage(ctx)

	// 2.5 Close the run scheduler: cancels run contexts and drains the lanes
	// before the shell pool / runtime are torn down (bounded by ctx).
	if a.runLane != nil {
		logging.Info("Closing run scheduler...")
		if err := a.runLane.Close(ctx); err != nil {
			logging.Warn("run scheduler close incomplete", "error", err)
		}
	}

	// 3. Cleanup services (kills local models, shell sessions; bounded by ctx)
	a.services.Shutdown(ctx)

	return nil
}

// InitializeData prepares the data manager by loading stores and starting the
// watcher, tethered to ctx so the watcher goroutine has an explicit
// termination path (Constitution II.2 / II.14).
func InitializeData(ctx context.Context, dataMgr *storage.DataManager) error {
	// 1. Load all data (3-tier)
	if err := dataMgr.LoadAll(); err != nil {
		logging.Warn("could not load existing data stores (expected on first run)", "error", err)
	}

	// 2. Start auto-reload watcher for config files
	if err := dataMgr.Watch(ctx); err != nil {
		logging.Error("failed to start config watcher", "error", err)
		return err
	}

	return nil
}

// ResolveBindAddr determines the server binding address from configuration.
func ResolveBindAddr(dataMgr *storage.DataManager) string {
	return bindAddress(dataMgr.System().Get())
}

// bindAddress is the address the server listens on for these settings: the configured one, else every interface on the
// default port.
func bindAddress(sys models.SystemConfig) string {
	if sys.Server.Bind == "" {
		return network.JoinDefault(models.AddrAllInterfaces)
	}
	return sys.Server.Bind
}

func New(ctx context.Context, dataMgr *storage.DataManager, logger logging.Logger, buildInfo *buildinfo.Info, recordEnabled bool, enableRuns bool) *App {
	// Everything below is tethered to this context, so a Restart request ends it like a signal does, and Serve then
	// runs the normal Shutdown (lifecycle package).
	ctx, exit := lifecycle.WithExit(ctx)
	// Before the connectors are built, so their startup webhook re-registration carries any secret created here.
	ensureWebhookSecrets(dataMgr)
	container := bootstrap(dataMgr, logger, recordEnabled, enableRuns)
	svc := container.BuildAppServices()

	// Run-dir retention: prune completed run directories older than the
	// retention window so a long-lived scheduled service does not fill the
	// disk with per-run events/recordings (runs are created for every
	// automation run and every assistant message).
	go rundir.NewRunReaper(
		filepath.Join(dataMgr.RootDir(), "runs"),
		rundir.DefaultRunReaperInterval,
		rundir.DefaultRunRetention,
	).Start(ctx)

	startMemoryJobs(ctx, svc.AppCtx.MemoryStore)

	// An OpenAI-style model whose server listing identifies llama.cpp is a local
	// workload; models saved before the listing said so are marked here, off the
	// startup path, tethered to the app context.
	if rt := container.Core.Runtime; rt != nil {
		go rt.RefreshServingFingerprints(ctx)
	}

	// Tether the watcher restarted after factory reset to the app lifecycle
	// (Constitution II.2/II.14) instead of an untethered context.
	svc.AppCtx.SetRootContext(ctx)
	// The vulnerability-data download, when the operator starts one, ends with the application (II.2/II.14).
	if svc.netaudit != nil && svc.netaudit.Vulns != nil {
		svc.netaudit.Vulns.Attach(ctx)
	}
	// A model download, when the owner starts one, ends with the application and goes on at its next start (II.2/II.14).
	if svc.modelHub != nil {
		svc.modelHub.downloads.Attach(ctx)
	}
	// The tune of a local model: one loop, idle until the owner starts one, which goes on after a restart (II.2/II.14).
	if svc.modelTune != nil {
		svc.modelTune.Attach(ctx)
	}
	// The presence check: one loop, tethered to the app context, doing nothing while the operator has it switched off.
	svc.StartNetauditPresence(ctx)
	// The attention policy's digest loop: tethered to the app context, idle while no message is held.
	svc.StartAttention(ctx)
	// The goals' timer check: one loop, tethered to the app context, that sets a lost timer again.
	svc.StartGoals(ctx)

	// Start the run scheduler before anything can admit runs (Constitution
	// II.14: tethered to the app root context).
	container.RunLane.Start(ctx)

	// Build new dispatcher with AssistantService for LLM execution
	disp, err := container.BuildDispatcher(svc)
	if err != nil {
		logging.Error("Failed to build dispatcher", "error", err)
	} else {
		container.Dispatcher = disp
		svc.SetDispatcher(disp)
		// The agent security record reads the events the dispatcher's bus publishes.
		svc.AttachAgentWatch(disp.Events())
		// Blocked tool calls go to the owner's phone when a connector opts in; its button presses reach the webhook handler.
		svc.AttachRemoteApprovals(ctx, disp.Events())
		// Start dispatcher in background, tethered to app context
		go disp.Start(ctx)
	}

	svc.requestExit = exit.Request
	router := buildHTTP(svc, container.Dispatcher, buildInfo)
	bindAddr := ResolveBindAddr(dataMgr)

	serverCtx, serverCancel := context.WithCancel(context.Background())

	return &App{
		server: &http.Server{
			Addr:              bindAddr,
			Handler:           router,
			BaseContext:       func(_ net.Listener) context.Context { return serverCtx },
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Minute,
			IdleTimeout:       120 * time.Second,
		},
		services:     svc,
		dispatcher:   container.Dispatcher,
		runLane:      container.RunLane,
		serverCancel: serverCancel,
		exit:         exit,
		done:         ctx.Done(),
	}
}

// startMemoryJobs starts the memory store's background jobs, tethered to ctx
// (Constitution II.2/II.14):
//   - the expiry reaper deletes facts whose expiry has passed (session facts, which unattended runs write by default,
//     and facts that were given a date); facts without an expiry are never deleted by age;
//   - the usage flusher writes the in-memory use counts to the database off the
//     run path, and once more on shutdown.
//
// Providers, not values: the store is replaced on factory reset and may be nil
// when the database failed to open.
func startMemoryJobs(ctx context.Context, store func() *memory.Store) {
	go memory.NewExpiryReaper(store, memory.DefaultExpiryReaperInterval).Start(ctx)
	go memory.NewUsageFlusher(store, memory.DefaultUsageFlushInterval).Start(ctx)
}

// flushMemoryUsage writes pending memory usage counts. Nil-safe: the app may
// have no services or no memory store (database failed to open).
func (a *App) flushMemoryUsage(ctx context.Context) {
	if a.services == nil || a.services.AppCtx == nil {
		return
	}
	store := a.services.AppCtx.MemoryStore()
	if store == nil {
		return
	}
	if err := store.FlushUsage(ctx); err != nil {
		logging.Warn("memory usage flush on shutdown failed", "error", err)
	}
}
