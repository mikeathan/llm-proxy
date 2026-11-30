package app

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/buildinfo"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/modelstats"
	"llm-proxy/internal/platform/paths"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/internal/testing/mocks"
	"llm-proxy/internal/testing/utils"
	"llm-proxy/models"
	realutils "llm-proxy/utils"
)

func TestBuildAppServices_UsesRuntimeProvider(t *testing.T) {
	utils.SetRequiredEnv(t)

	logger := &mocks.MockLogger{}
	dataMgr := minimalDataManager(t)

	container := bootstrap(dataMgr, logger, false, false)
	services := container.BuildAppServices()

	if _, ok := services.ClientProvider().(*proxy.RuntimeClientProvider); !ok {
		t.Fatalf("expected RuntimeClientProvider")
	}
}

// The app's services carry the sub-agent runner, which stays off until a sub-agent model is named.
func TestBuildAppServices_WiresTheSubRunner(t *testing.T) {
	utils.SetRequiredEnv(t)
	container := bootstrap(minimalDataManager(t), &mocks.MockLogger{}, false, false)
	services := container.BuildAppServices()
	if services.SubRunner() == nil {
		t.Fatal("AppServices.SubRunner() is nil: chats could never delegate")
	}
	if services.SubRunner().Enabled() {
		t.Error("delegation must be off while no sub-agent model is set")
	}
}

// The run scheduler must reach AppServices.Lane(): the assistant handler takes
// its lane from there, and a nil lane silently disables chat admission. Chat
// runs would then never record a lane holder — so the header run indicator
// stays hidden during a chat and preempt/queue-between-chats never happens.
// Automations are unaffected (they use Container.RunLane), which is exactly why
// the omission stayed invisible.
func TestBuildAppServices_WiresRunLane(t *testing.T) {
	utils.SetRequiredEnv(t)

	logger := &mocks.MockLogger{}
	dataMgr := minimalDataManager(t)

	container := bootstrap(dataMgr, logger, false, false)
	services := container.BuildAppServices()

	if container.RunLane == nil {
		t.Fatal("container.RunLane is nil")
	}
	if services.Lane() == nil {
		t.Fatal("AppServices.Lane() is nil — chat runs bypass the run scheduler")
	}
	if services.Lane() != container.RunLane {
		t.Fatal("AppServices.Lane() must be the same scheduler as Container.RunLane")
	}
}

func minimalDataManager(t *testing.T) *storage.DataManager {
	dir := t.TempDir()

	// Pre-create config.json so NewDataManager doesn't fail if it expects it
	cfg := &models.Config{
		Server: models.ServerConfig{
			Bind:            ":0",
			ModelHost:       "http://localhost",
			IdleTimeoutSecs: 10,
		},
		Models: []models.ModelConfig{},
	}

	data, _ := json.Marshal(cfg)
	_ = os.WriteFile(filepath.Join(dir, "config.json"), data, 0644)

	mgr, err := storage.NewDataManager(seededPaths(t, dir))
	if err != nil {
		t.Fatalf("NewDataManager: %v", err)
	}

	if err := mgr.LoadAll(); err != nil {
		// If files don't exist, LoadAll might fail, but NewDataManager should have created them
		// if they follow the "create if not exist" pattern.
		// Actually, storage.Store.Load() usually returns error if file not found.
		t.Logf("LoadAll failed (expected if empty): %v", err)
	}

	return mgr
}

// seededPaths returns a collapse-mode Paths over an isolated temp dir with a
// seeded master key (mirrors the helper in app_context_test.go, which lives in
// the external app_test package).
func seededPaths(t *testing.T, dir string) paths.Paths {
	t.Helper()
	p := paths.Paths{ConfigDir: dir, DataDir: dir}
	if err := p.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults: %v", err)
	}
	return p
}

func TestLimiter_IsSingleton(t *testing.T) {
	utils.SetRequiredEnv(t)
	logger := &mocks.MockLogger{}
	clock := realutils.NewRealClock()

	dir := t.TempDir()
	dataMgr, _ := storage.NewDataManager(seededPaths(t, dir))

	appCtx := NewServer(nil, dataMgr)

	// Enable sandboxing so bootstrap doesn't fatal
	settings := appCtx.HostSettings()
	settings.Sandboxing.Enabled = true
	_ = appCtx.UpdateHostSettings(settings)

	c := &Container{
		Core: Core{
			AppCtx: appCtx,
		},
		Infra: Infra{
			Logger: logger,
			Clock:  clock,
		},
	}

	services := c.BuildAppServices()

	l1 := services.Limiter()
	l2 := services.Limiter()

	if l1 == nil {
		t.Fatal("Limiter should not be nil")
	}

	if l1 != l2 {
		t.Errorf("Limiter should be a singleton, but got different instances: %p vs %p", l1, l2)
	}
}

func TestApp_ServerTimeouts(t *testing.T) {
	utils.SetRequiredEnv(t)

	dataMgr := minimalDataManager(t)

	// Enable sandboxing for bootstrap
	appCtx := NewServer(nil, dataMgr)
	settings := appCtx.HostSettings()
	settings.Sandboxing.Enabled = true
	_ = appCtx.UpdateHostSettings(settings)

	a := New(context.Background(), dataMgr, &mocks.MockLogger{}, &buildinfo.Info{}, false, false)

	if a.server.ReadTimeout == 0 {
		t.Error("expected ReadTimeout to be set")
	}
	if a.server.WriteTimeout == 0 {
		t.Error("expected WriteTimeout to be set")
	}
	if a.server.IdleTimeout == 0 {
		t.Error("expected IdleTimeout to be set")
	}
	if a.server.ReadHeaderTimeout == 0 {
		t.Error("expected ReadHeaderTimeout to be set")
	}
}

func TestApp_ShutdownCancelsBaseContext(t *testing.T) {
	utils.SetRequiredEnv(t)

	dataMgr := minimalDataManager(t)
	appCtx := NewServer(nil, dataMgr)
	settings := appCtx.HostSettings()
	settings.Sandboxing.Enabled = true
	_ = appCtx.UpdateHostSettings(settings)

	a := New(context.Background(), dataMgr, &mocks.MockLogger{}, &buildinfo.Info{}, false, false)

	// BaseContext must be set
	baseCtx := a.server.BaseContext(nil)
	if baseCtx == nil {
		t.Fatal("BaseContext returned nil")
	}
	if baseCtx.Err() != nil {
		t.Error("BaseContext should not be cancelled before Shutdown")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a.Shutdown(shutdownCtx)

	if baseCtx.Err() == nil {
		t.Error("BaseContext should be cancelled after Shutdown")
	}
}

// A connector added in Settings, or a token changed, is used without a restart: report delivery (connectorNotifier)
// and the agent tool share one connector set that bootstrap rebuilds on registry and secrets changes.
func TestBuildAppServices_ConnectorChangesApplyLive(t *testing.T) {
	utils.SetRequiredEnv(t)
	dataMgr := minimalDataManager(t)
	services := bootstrap(dataMgr, &mocks.MockLogger{}, false, false).BuildAppServices()
	comm := communicationTools(services.ToolProvider())
	if comm == nil {
		t.Fatal("no connector set in the tool provider")
	}
	if _, ok := comm.GetByName("tg"); ok {
		t.Fatal("setup: no connector should exist yet")
	}

	if err := dataMgr.Secrets().SetSecret("connector", "tg", "111:first"); err != nil {
		t.Fatal(err)
	}
	if err := dataMgr.Registry().Update(func(reg *models.RegistryData) error {
		reg.Communication.Connectors = map[string]models.ConnectorConfig{
			"tg": {Type: "telegram", Enabled: true, Settings: map[string]string{"chat_id": "1"}, SecretRef: "tg"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	first := eventuallyConnector(t, comm, "tg", "a connector added to the config was not picked up")

	if err := dataMgr.Secrets().SetSecret("connector", "tg", "222:second"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if now, _ := comm.GetByName("tg"); now != first {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a changed connector token was not picked up")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func eventuallyConnector(t *testing.T, comm interface {
	GetByName(string) (tools.Connector, bool)
}, name, msg string) tools.Connector {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if conn, ok := comm.GetByName(name); ok {
			return conn
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(msg)
	return nil
}

// Run logging writes each run's recording.jsonl into its run folder whether or not --record is on, but the store that lists
// recordings used to exist only with the flag, so the API said "enabled: false" and listed nothing. The store now covers
// the runs directory, while RecordDir (what the executor uses for recording references) stays the flag's.
func TestBuildAppServices_ListsRunRecordingsWithoutTheRecordFlag(t *testing.T) {
	utils.SetRequiredEnv(t)
	dir := t.TempDir()
	dataMgr, _ := storage.NewDataManager(seededPaths(t, dir))
	appCtx := NewServer(nil, dataMgr)
	settings := appCtx.HostSettings()
	settings.Sandboxing.Enabled = true
	_ = appCtx.UpdateHostSettings(settings)

	runDir := filepath.Join(appCtx.RootDir(), "runs", "workspace-1", "model-a", "conv_1", "20261020T190000Z_abc123")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "recording.jsonl"), []byte(`{"type":"request"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	c := &Container{Core: Core{AppCtx: appCtx}, Infra: Infra{Logger: &mocks.MockLogger{}, Clock: realutils.NewRealClock()}}
	services := c.BuildAppServices()

	if services.RecordingStore == nil {
		t.Fatal("the recordings store must exist without --record")
	}
	if got := services.RecordingStore.RecordDir(); got != filepath.Join(appCtx.RootDir(), "runs") {
		t.Errorf("store directory = %q, want the runs directory", got)
	}
	if list := services.RecordingStore.List(); len(list) != 1 || filepath.Base(list[0].FilePath) != "recording.jsonl" {
		t.Errorf("the run's recording must be listed: %+v", list)
	}
	if got := services.RecordDir(); got != "" {
		t.Errorf("RecordDir is the --record directory and must stay empty without the flag, got %q", got)
	}
}

func TestBuildAppServices_RecordDirIsTheFlagsDirectory(t *testing.T) {
	utils.SetRequiredEnv(t)
	dir := t.TempDir()
	dataMgr, _ := storage.NewDataManager(seededPaths(t, dir))
	appCtx := NewServer(nil, dataMgr)
	settings := appCtx.HostSettings()
	settings.Sandboxing.Enabled = true
	_ = appCtx.UpdateHostSettings(settings)

	recordDir := t.TempDir()
	c := &Container{Core: Core{AppCtx: appCtx}, Infra: Infra{Logger: &mocks.MockLogger{}, Clock: realutils.NewRealClock()}, RecordDir: recordDir}
	services := c.BuildAppServices()
	if services.RecordDir() != recordDir || services.RecordingStore.RecordDir() != recordDir {
		t.Errorf("with the flag both must be the record directory: %q / %q", services.RecordDir(), services.RecordingStore.RecordDir())
	}
}

// What the client factory builds is the one place a recorder is created, so it is where masking must be wired.
func TestClientFactory_MasksSecretsInTheRecording(t *testing.T) {
	recordDir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer server.Close()

	c := &Container{RecordDir: recordDir}
	client := c.newClientFactory(models.NewWorkloadClassifier("", nil), nil)(server.URL, "model-a", nil, true)

	secret := "sk-" + strings.Repeat("a1", 20)
	if _, err := client.Chat(context.Background(), proxy.ChatRequest{Model: "model-a", Messages: []proxy.Message{{Role: "user", Content: "my key is " + secret}}}); err != nil {
		t.Fatal(err)
	}
	if closer, ok := client.(interface{ Stop() }); ok {
		closer.Stop()
	}
	var found bool
	_ = filepath.WalkDir(recordDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		found = true
		raw, _ := os.ReadFile(path)
		if strings.Contains(string(raw), secret) {
			t.Errorf("the key reached the recording: %s", raw)
		}
		if !strings.Contains(string(raw), "[REDACTED]") {
			t.Errorf("expected a mask in the recording: %s", raw)
		}
		return nil
	})
	if !found {
		t.Error("no recording was written")
	}
}

func egressServices(t *testing.T, port int) *AppServices {
	t.Helper()
	utils.SetRequiredEnv(t)
	dataMgr, _ := storage.NewDataManager(seededPaths(t, t.TempDir()))
	appCtx := NewServer(nil, dataMgr)
	settings := appCtx.HostSettings()
	settings.Sandboxing.Enabled = true
	settings.Sandboxing.EgressProxy = port
	_ = appCtx.UpdateHostSettings(settings)
	return &AppServices{AppCtx: appCtx}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback listener")
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestStartEgressProxy_DisabledInvalidAndEnabled(t *testing.T) {
	if u, env, err := startEgressProxy(egressServices(t, 0)); u != nil || env != nil || err != nil {
		t.Errorf("port 0 means disabled: url=%v env set=%v err=%v", u, env != nil, err)
	}
	if _, _, err := startEgressProxy(egressServices(t, 70000)); err == nil || !strings.Contains(err.Error(), "invalid egress_proxy port") {
		t.Errorf("a port past 65535 must be refused: %v", err)
	}

	s := egressServices(t, freePort(t))
	u, env, err := startEgressProxy(s)
	if err != nil || u == nil || env == nil {
		t.Fatalf("enabled: url=%v env set=%v err=%v", u, env != nil, err)
	}
	defer s.egressCancel()
	token, _ := u.User.Password()
	if u.Hostname() != "127.0.0.1" || u.User.Username() != egressProxyUser || token == "" {
		t.Errorf("the proxy is loopback-only and carries the shared secret: %v", u)
	}
	joined := strings.Join(env(), "\n")
	for _, want := range []string{"HTTP_PROXY=http://" + egressProxyUser + ":" + token + "@", "https_proxy=", "NO_PROXY=127.0.0.1,localhost,::1"} {
		if !strings.Contains(joined, want) {
			t.Errorf("env missing %q:\n%s", want, joined)
		}
	}
}

type countSink struct{ calls []modelstats.Call }

func (c *countSink) Record(call modelstats.Call) { c.calls = append(c.calls, call) }

// A client the factory builds counts its calls when a sink is given, calls the model by the name it was built for, and still answers like the real client.
func TestNewClientFactory_CountsCallsWhenGivenASinkAndStaysLocalWhenTheModelIs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":12,"completion_tokens":3}}`))
	}))
	defer server.Close()
	sink := &countSink{}
	c := &Container{}
	client := c.newClientFactory(models.NewWorkloadClassifier("", nil), sink)(server.URL, "model-a", nil, true)
	if _, err := client.Chat(context.Background(), proxy.ChatRequest{Messages: []proxy.Message{{Role: "user", Content: "hi"}}}); err != nil {
		t.Fatal(err)
	}
	if len(sink.calls) != 1 || sink.calls[0].Model != "model-a" || !sink.calls[0].Local || sink.calls[0].PromptTokens != 12 || sink.calls[0].CompletionTokens != 3 {
		t.Errorf("counted: %+v", sink.calls)
	}
	if !proxy.IsLocalClient(client) {
		t.Error("the wrapped client no longer reads as local")
	}
}

// The client the provider hands out is the factory's wrapped one (counter, recorder); the session header OpenCode Go
// demands must still reach the inner client. A test on a bare client missed this (400 MissingSessionID in the assistant).
func TestClientFactory_SessionHeaderSurvivesTheWrappers(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("x-opencode-session")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer server.Close()
	c := &Container{}
	client := c.newClientFactory(models.NewWorkloadClassifier("", nil), &countSink{})(server.URL, "glm", nil, false)
	s, ok := client.(interface{ SetSessionHeader(string) })
	if !ok {
		t.Fatal("the wrapped client cannot take a session header")
	}
	s.SetSessionHeader("x-opencode-session")
	if _, err := client.Chat(context.Background(), proxy.ChatRequest{Messages: []proxy.Message{{Role: "user", Content: "hi"}}}); err != nil {
		t.Fatal(err)
	}
	if got == "" {
		t.Fatal("no x-opencode-session header reached the provider")
	}
}
