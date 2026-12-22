package toolregistry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/isolation"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

func TestLocalToolRegistry_Discovery(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, tools.NewFileSystemTools(func(ctx context.Context) models.FileSystemGuardrailsConfig {
		return models.FileSystemGuardrailsConfig{}
	}), nil, nil)
	toolsList, err := r.ListTools(context.Background())
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}

	// Should have terminal, communication, search, and fs tools
	if len(toolsList) < 6 {
		t.Errorf("expected at least 6 tool definitions, got %d", len(toolsList))
	}
}

func TestLocalToolRegistry_TerminalExecution(t *testing.T) {
	term := tools.NewTerminalTools(tools.TerminalToolsDeps{
		ConfigProvider: func(ctx context.Context) models.TerminalGuardrailsConfig {
			return models.TerminalGuardrailsConfig{
				Enabled:         true,
				AllowedCommands: []string{"echo"},
				TimeoutSeconds:  10,
			}
		},
	})

	r := NewLocalToolRegistry(term, nil, nil, tools.NewFileSystemTools(func(ctx context.Context) models.FileSystemGuardrailsConfig {
		return models.FileSystemGuardrailsConfig{}
	}), nil, nil)

	call := proxy.ToolCall{
		Function: proxy.FunctionCall{
			Name:      models.ToolTerminalExecute,
			Arguments: `{"command": "echo hello"}`,
		},
	}

	result, err := r.ExecuteTool(context.Background(), call)
	if err != nil {
		t.Fatalf("ExecuteTool failed: %v", err)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}
}

// write_file repairs entity-escaped markup it can prove valid, writes the raw file, and says so in the result the model reads.
func TestLocalToolRegistry_WriteFileRepairsEscapedMarkup(t *testing.T) {
	wsDir := t.TempDir()
	r := NewLocalToolRegistry(nil, nil, nil, tools.NewFileSystemTools(func(ctx context.Context) models.FileSystemGuardrailsConfig {
		return models.FileSystemGuardrailsConfig{Enabled: true, AllowedPaths: []string{wsDir}}
	}), nil, nil)
	call := func(content string) proxy.ToolCall {
		args, _ := json.Marshal(map[string]string{"path": "plan.svg", "content": content})
		return proxy.ToolCall{Function: proxy.FunctionCall{Name: models.ToolFileWrite, Arguments: string(args)}}
	}

	result, err := r.ExecuteTool(context.Background(), call("&lt;svg&gt;&lt;circle r=\"5\"/&gt;&lt;/svg&gt;"))
	if err != nil {
		t.Fatalf("a repairable write should succeed: %v", err)
	}
	if s, _ := result.(string); !strings.Contains(s, "File written successfully") || !strings.Contains(s, "entities") {
		t.Errorf("the result must report success and the repair, got %q", s)
	}
	b, _ := os.ReadFile(filepath.Join(wsDir, "plan.svg"))
	if string(b) != "<svg><circle r=\"5\"/></svg>" {
		t.Errorf("file on disk = %q, want raw markup", b)
	}

	if _, err := r.ExecuteTool(context.Background(), call("&lt;svg&gt;&lt;g&gt;&lt;/svg&gt;")); err == nil || !strings.Contains(err.Error(), "raw < and > characters") {
		t.Errorf("an unrepairable write must be refused with the fix named, got %v", err)
	}
}

// TestLocalToolRegistry_WriteErrorIsTruthful verifies write_file/append_file
// report failures as errors, never as their success string. Previously the
// handlers returned ("File written successfully", err), and
// executeSingleToolStep preferred the non-empty string — so failed writes were
// recorded as successes while the run still errored.
func TestLocalToolRegistry_WriteErrorIsTruthful(t *testing.T) {
	wsDir := t.TempDir()
	r := NewLocalToolRegistry(nil, nil, nil, tools.NewFileSystemTools(func(ctx context.Context) models.FileSystemGuardrailsConfig {
		return models.FileSystemGuardrailsConfig{
			Enabled:      true,
			AllowedPaths: []string{wsDir},
		}
	}), nil, nil)

	writeCall := func(path string) proxy.ToolCall {
		return proxy.ToolCall{Function: proxy.FunctionCall{
			Name:      models.ToolFileWrite,
			Arguments: fmt.Sprintf(`{"path": %q, "content": "x"}`, path),
		}}
	}

	t.Run("write to directory fails without success string", func(t *testing.T) {
		result, err := r.ExecuteTool(context.Background(), writeCall(wsDir))
		if err == nil {
			t.Fatal("expected write to a directory to fail")
		}
		if s, ok := result.(string); ok && s == "File written successfully" {
			t.Fatal("write failure must not be reported as the success string")
		}
	})

	t.Run("write success returns success string", func(t *testing.T) {
		result, err := r.ExecuteTool(context.Background(), writeCall("ok.txt"))
		if err != nil {
			t.Fatalf("expected write to succeed: %v", err)
		}
		if s, ok := result.(string); !ok || s != "File written successfully" {
			t.Errorf("expected success string, got %v", result)
		}
	})

	t.Run("append to missing file fails without success string", func(t *testing.T) {
		call := proxy.ToolCall{Function: proxy.FunctionCall{
			Name:      models.ToolFileAppend,
			Arguments: `{"path": "missing.txt", "content": "x"}`,
		}}
		result, err := r.ExecuteTool(context.Background(), call)
		if err == nil {
			t.Fatal("expected append to a missing file to fail")
		}
		if s, ok := result.(string); ok && s == "Content appended successfully" {
			t.Fatal("append failure must not be reported as the success string")
		}
	})
}

// TestLocalToolRegistry_SearchNilIsRecordAndContinue verifies the nil-safe
// search tool path: a registry wired without a search provider still executes
// internet_search and returns ErrSearchNotConfigured (record-and-continue)
// instead of panicking or raising an approval prompt.
func TestLocalToolRegistry_SearchNilIsRecordAndContinue(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, tools.NewFileSystemTools(func(ctx context.Context) models.FileSystemGuardrailsConfig {
		return models.FileSystemGuardrailsConfig{}
	}), nil, nil)

	call := proxy.ToolCall{Function: proxy.FunctionCall{
		Name:      models.ToolInternetSearch,
		Arguments: `{"query": "weather"}`,
	}}
	_, err := r.ExecuteTool(context.Background(), call)
	if !errors.Is(err, tools.ErrSearchNotConfigured) {
		t.Fatalf("ExecuteTool() err = %v, want ErrSearchNotConfigured", err)
	}
}

func TestInitializeAgentStack_Structure(t *testing.T) {
	// verify that InitializeAgentStack returns working objects
	provider, engine, guardrails := InitializeAgentStack(&mockAppContext{}, NewStackTools(), AgentStackDeps{})

	if provider == nil || engine == nil || guardrails == nil {
		t.Fatal("InitializeAgentStack returned nil component")
	}

	_, ok := provider.(*MultiToolProvider)
	if !ok {
		t.Error("provider is not a MultiToolProvider")
	}
}

func TestInitializeAgentStack_FileSystemIsolation(t *testing.T) {
	workspacesDir := "/tmp/proxy-workspaces"
	appCtx := &mockAppContextWithDirs{
		workspacesDir: workspacesDir,
	}

	// 1. Initialize the stack
	provider, _, _ := InitializeAgentStack(appCtx, NewStackTools(), AgentStackDeps{})

	// 2. Access the MultiToolProvider
	multiProvider := provider.(*MultiToolProvider)

	// 3. Find the LocalToolRegistry (it's the first provider in InitializeAgentStack)
	localRegistry := multiProvider.Providers[0].(*LocalToolRegistry)

	// 4. Inspect its FileSystem configuration via the public method
	fsCfg := localRegistry.FileSystem.Config(context.Background())

	// VERIFY: The root workspaces directory MUST NOT be in allowed_paths.
	for _, path := range fsCfg.AllowedPaths {
		if path == workspacesDir {
			t.Errorf("SECURITY FAILURE: root workspaces directory %q was found in allowed_paths.", workspacesDir)
		}
	}
}

func TestInitializeAgentStack_ContextualSecurity(t *testing.T) {
	// 1. Setup temporary test environment
	tmpRoot, err := os.MkdirTemp("", "proxy-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpRoot)

	wsDir := filepath.Join(tmpRoot, "workspaces")
	os.MkdirAll(wsDir, 0755)

	resolver := storage.NewPathResolver(tmpRoot, wsDir, wsDir)
	manager := persistence.NewWorkspaceManager(resolver)

	// 2. Create a workspace with specific overrides
	wsID := "test-vault"
	customTimeout := 123

	// Prepare a config with a custom timeout and a custom allowed path
	wsCfg := models.WorkspaceConfig{
		Guardrails: &models.AgentGuardrailsConfig{
			Terminal: models.TerminalGuardrailsConfig{
				Enabled:        true,
				TimeoutSeconds: customTimeout,
			},
			FileSystem: models.FileSystemGuardrailsConfig{Enabled: true},
		},
		Grants: []models.FolderGrant{{Path: "/tmp/custom-authorized-path", Mode: models.GrantWrite}},
	}

	// Write the config to the workspace's .internal directory
	if err := manager.WriteConfig(wsID, &wsCfg); err != nil {
		t.Fatalf("failed to write workspace config: %v", err)
	}

	// 3. Initialize the Agent Stack
	appCtx := &mockAppContextWithDirs{workspacesDir: wsDir}
	provider, _, _ := InitializeAgentStack(appCtx, NewStackTools(), AgentStackDeps{Persistence: manager})

	// Access the internal registry
	multiProvider := provider.(*MultiToolProvider)
	localRegistry := multiProvider.Providers[0].(*LocalToolRegistry)

	// ========================================================================
	// Scenario A: Default context (no workspace ID)
	// ========================================================================
	t.Run("Default_Context_Should_Use_Global_Manifests", func(t *testing.T) {
		ctx := context.Background()

		termCfg := localRegistry.Terminal.Config(ctx)
		if termCfg.TimeoutSeconds == customTimeout {
			t.Errorf("expected default timeout, but got workspace override %d", termCfg.TimeoutSeconds)
		}

		fsCfg := localRegistry.FileSystem.Config(ctx)
		for _, p := range fsCfg.AllowedPaths {
			if p == "/tmp/custom-authorized-path" {
				t.Errorf("expected global allowed paths, but found workspace override path")
			}
		}
	})

	// ========================================================================
	// Scenario B: Context with workspace ID
	// ========================================================================
	t.Run("Workspace_Context_Should_Apply_Overrides", func(t *testing.T) {
		// Inject workspace ID into context
		ctx := models.WithWorkspaceID(context.Background(), wsID)

		// 1. Verify Terminal Timeout Override
		termCfg := localRegistry.Terminal.Config(ctx)
		if termCfg.TimeoutSeconds != customTimeout {
			t.Errorf("Terminal override failed! Expected timeout %d, got %d", customTimeout, termCfg.TimeoutSeconds)
		}

		// 2. Verify FileSystem AllowedPaths Merging + Jaling
		fsCfg := localRegistry.FileSystem.Config(ctx)

		foundCustom := false
		foundJail := false
		expectedJail := resolver.WorkspaceDir(wsID)

		for _, p := range fsCfg.AllowedPaths {
			if p == "/tmp/custom-authorized-path" {
				foundCustom = true
			}
			if p == expectedJail {
				foundJail = true
			}
		}

		if !foundCustom {
			t.Error("FileSystem override failed! Custom allowed path not found")
		}
		if !foundJail {
			t.Errorf("Dynamic jailing failed! Expected jail path %s not found in allowed_paths", expectedJail)
		}
	})
}

func TestInitializeAgentStack_NetworkGuardrails(t *testing.T) {
	tmpRoot, _ := os.MkdirTemp("", "proxy-test-net-*")
	defer os.RemoveAll(tmpRoot)
	wsDir := filepath.Join(tmpRoot, "workspaces")
	resolver := storage.NewPathResolver(tmpRoot, wsDir, wsDir)
	manager := persistence.NewWorkspaceManager(resolver)

	wsID := "net-workspace"
	wsCfg := models.WorkspaceConfig{
		Guardrails: &models.AgentGuardrailsConfig{
			Network: models.NetworkGuardrailsConfig{
				Enabled:        true,
				AllowLanAccess: true,
			},
		},
	}
	manager.WriteConfig(wsID, &wsCfg)

	appCtx := &mockAppContextWithDirs{workspacesDir: wsDir}
	provider, _, _ := InitializeAgentStack(appCtx, NewStackTools(), AgentStackDeps{Persistence: manager})
	multiProvider := provider.(*MultiToolProvider)
	localRegistry := multiProvider.Providers[0].(*LocalToolRegistry)

	t.Run("Should apply network overrides", func(t *testing.T) {
		ctx := models.WithWorkspaceID(context.Background(), wsID)
		netCfg := localRegistry.Network.Config(ctx)
		if !netCfg.AllowLanAccess {
			t.Error("Network override failed! Expected AllowLanAccess to be true")
		}
	})

	t.Run("Should use defaults for no workspace", func(t *testing.T) {
		ctx := context.Background()
		netCfg := localRegistry.Network.Config(ctx)
		if netCfg.AllowLanAccess {
			t.Error("Expected default network config (LanAccess=false), but got true")
		}
	})
}

type mockAppContext struct{}

func (m *mockAppContext) GetRegistry() models.RegistryData {
	return models.RegistryData{}
}
func (m *mockAppContext) GetGuardrails() models.AgentGuardrailsConfig {
	return models.AgentGuardrailsConfig{}
}
func (m *mockAppContext) Resolver() storage.Resolver {
	return storage.NewPathResolver("", "", "")
}
func (m *mockAppContext) Secrets() models.SecretsStore {
	return stubSearchSecrets{}
}
func (m *mockAppContext) MemoryStore() *memory.Store            { return nil }
func (m *mockAppContext) SessionRetention() time.Duration       { return 0 }
func (m *mockAppContext) SetSandboxProvider(isolation.Provider) {}
func (m *mockAppContext) LockedDown() bool                      { return false }

// HostSettings returns the LEGACY posture (sandboxing section zero → network
// undecided → allowed) so registry wiring tests behave like a pre-change
// install and the host gate stays inert.
func (m *mockAppContext) HostSettings() models.HostSettings {
	return models.HostSettings{}
}

type mockAppContextWithDirs struct {
	workspacesDir string
}

func (m *mockAppContextWithDirs) GetRegistry() models.RegistryData { return models.RegistryData{} }
func (m *mockAppContextWithDirs) GetGuardrails() models.AgentGuardrailsConfig {
	return models.AgentGuardrailsConfig{}
}
func (m *mockAppContextWithDirs) RootDir() string              { return "" }
func (m *mockAppContextWithDirs) Secrets() models.SecretsStore { return stubSearchSecrets{} }
func (m *mockAppContextWithDirs) Resolver() storage.Resolver {
	return storage.NewPathResolver("", m.workspacesDir, m.workspacesDir)
}
func (m *mockAppContextWithDirs) MemoryStore() *memory.Store            { return nil }
func (m *mockAppContextWithDirs) SessionRetention() time.Duration       { return 0 }
func (m *mockAppContextWithDirs) SetSandboxProvider(isolation.Provider) {}
func (m *mockAppContextWithDirs) LockedDown() bool                      { return false }

// HostSettings: legacy posture (network undecided → allowed); host gate inert.
func (m *mockAppContextWithDirs) HostSettings() models.HostSettings {
	return models.HostSettings{}
}

func TestFileSystem_IsSecurePath(t *testing.T) {
	allowed := []string{"/tmp/test_workspace"}

	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{
			name:    "Allowed subfolder",
			path:    "/tmp/test_workspace/reports/scan.txt",
			wantErr: false,
		},
		{
			name:    "Forbidden path",
			path:    "/etc/passwd",
			wantErr: true,
		},
		{
			name:    "Traversal attempt",
			path:    "/tmp/test_workspace/../passwd",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tools.IsSecurePath(tt.path, allowed)
			if (err != nil) != tt.wantErr {
				t.Errorf("IsSecurePath() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// stubSearchSecrets is a minimal models.SecretsStore whose only meaningful
// method is GetSecret — all the search wiring reads. (The mocks package cannot
// be used here: it imports this package, which would be a test import cycle.)
type stubSearchSecrets struct{ key string }

func (s stubSearchSecrets) GetSecret(string, string) string                 { return s.key }
func (stubSearchSecrets) SetSecret(string, string, string) error            { return nil }
func (stubSearchSecrets) DeleteSecret(string, string) error                 { return nil }
func (stubSearchSecrets) MaskedSecret(string, string) string                { return "" }
func (stubSearchSecrets) GetProviderKeys(string) []models.APIKeyItem        { return nil }
func (stubSearchSecrets) SetProviderKeys(string, []models.APIKeyItem) error { return nil }
func (stubSearchSecrets) DeleteProviderKey(string, string) error            { return nil }
func (stubSearchSecrets) DeleteAllProviderKeys(string) error                { return nil }
func (stubSearchSecrets) MaskedProviderKeys(string) []models.APIKeyItem     { return nil }
func (stubSearchSecrets) GetResolvedProviderKey(string, string) (string, error) {
	return "", nil
}
func (stubSearchSecrets) GetResolvedProviderKeyInfo(string, string) (*models.ResolvedProviderKeyInfo, error) {
	return nil, nil
}
func (stubSearchSecrets) ResolveMaskedKey(string, string) (string, error) { return "", nil }
func (stubSearchSecrets) Status() models.SecretsStatus                    { return models.SecretsStatus{} }
func (stubSearchSecrets) StartAgain() (string, error)                     { return "", nil }

func TestConfigCache_EvictsOnMaxSize(t *testing.T) {
	cache := core.NewTTLCache[string, *workspaceConfigEntry](100, time.Hour, nil)

	const n = 101
	ids := make([]string, n)
	for i := 0; i < n; i++ {
		ids[i] = "ws-" + string(rune('a'+i%26)) + "-" + string(rune('0'+i/26))
	}
	for _, id := range ids {
		cache.Put(id, &workspaceConfigEntry{config: &models.WorkspaceConfig{}})
	}

	if got := cache.Len(); got != 100 {
		t.Errorf("expected cache bounded at 100 entries, got %d", got)
	}
}

func TestConfigCache_EvictsOnTTL(t *testing.T) {
	cache := core.NewTTLCache[string, *workspaceConfigEntry](100, time.Millisecond, nil)
	wsID := "ws-ttl"
	first := &workspaceConfigEntry{config: &models.WorkspaceConfig{}}
	cache.Put(wsID, first)

	time.Sleep(5 * time.Millisecond)

	reloaded, err := cache.Get(wsID, func() (*workspaceConfigEntry, error) {
		return &workspaceConfigEntry{config: &models.WorkspaceConfig{}}, nil
	})
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !cache.Contains(wsID) {
		t.Error("expected entry present after reload")
	}
	if reloaded == first {
		t.Error("expected a fresh entry after TTL expiry, got the same pointer (stale entry retained)")
	}
}

func TestGuardrailValidation_UsesCachedConfig(t *testing.T) {
	calls := 0
	cache := core.NewTTLCache[string, *workspaceConfigEntry](100, time.Hour, nil)
	for i := 0; i < 3; i++ {
		cache.Get("ws-cached", func() (*workspaceConfigEntry, error) {
			calls++
			return &workspaceConfigEntry{config: &models.WorkspaceConfig{}}, nil
		})
	}
	if calls != 1 {
		t.Errorf("cache should serve from memory on subsequent hits: got %d loads", calls)
	}
}

// fakeSearchAppCtx is the minimal appCtx the search wiring needs.
type fakeSearchAppCtx struct {
	reg models.RegistryData
	sec models.SecretsStore
}

func (f fakeSearchAppCtx) GetRegistry() models.RegistryData { return f.reg }
func (f fakeSearchAppCtx) Secrets() models.SecretsStore     { return f.sec }

func TestSearchTarget(t *testing.T) {
	secrets := func(key string) models.SecretsStore {
		return stubSearchSecrets{key: key}
	}
	reg := func(provider models.SearchProvider, max int) func() models.RegistryData {
		return func() models.RegistryData {
			return models.RegistryData{Search: models.SearchConfig{Provider: provider, MaxResults: max}}
		}
	}

	tests := []struct {
		name     string
		registry func() models.RegistryData
		secrets  models.SecretsStore
		wantOK   bool
		wantProv models.SearchProvider
		wantMax  int
	}{
		{name: "unset provider defaults to tavily with key", registry: reg("", 0), secrets: secrets("k"), wantOK: true, wantProv: models.SearchProviderTavily},
		{name: "unknown provider is unavailable", registry: reg("bogus", 5), secrets: secrets("k"), wantOK: false},
		{name: "missing key is unavailable", registry: reg(models.SearchProviderBrave, 5), secrets: secrets(""), wantOK: false},
		{name: "selected provider with key is available", registry: reg(models.SearchProviderBrave, 9), secrets: secrets("k"), wantOK: true, wantProv: models.SearchProviderBrave, wantMax: 9},
		{name: "nil registry falls back to the default", registry: nil, secrets: secrets("k"), wantOK: true, wantProv: models.SearchProviderTavily, wantMax: models.DefaultSearchMaxResults},
		{name: "nil secrets is unavailable for a key-requiring provider", registry: reg(models.SearchProviderTavily, 5), secrets: nil, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sel := searchTarget(tt.registry, tt.secrets)
			if sel.ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", sel.ok, tt.wantOK)
			}
			if !tt.wantOK {
				return
			}
			if sel.provider != tt.wantProv {
				t.Errorf("provider = %q, want %q", sel.provider, tt.wantProv)
			}
			if sel.max != tt.wantMax {
				t.Errorf("max = %d, want %d", sel.max, tt.wantMax)
			}
		})
	}
}

func TestInitSearchTools_AvailabilityGatesResidualCalls(t *testing.T) {
	network := tools.NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig {
		return models.NetworkGuardrailsConfig{}
	}, nil)

	withKey := fakeSearchAppCtx{
		reg: models.RegistryData{Search: models.SearchConfig{Provider: models.SearchProviderTavily, MaxResults: 3}},
		sec: stubSearchSecrets{key: "k"},
	}
	internet, available := initSearchTools(withKey, network)
	if internet == nil {
		t.Fatal("initSearchTools returned a nil tool")
	}
	if !available() {
		t.Error("availability predicate = false, want true with a stored key")
	}

	withoutKey := fakeSearchAppCtx{
		reg: withKey.reg,
		sec: stubSearchSecrets{},
	}
	internet, available = initSearchTools(withoutKey, network)
	if available() {
		t.Error("availability predicate = true, want false without a key")
	}
	// A residual call (schema-hide is the only gate) must reach the tool and
	// return a clear error, never panic or hit the network.
	if _, err := internet.Search(context.Background(), "query", ""); !errors.Is(err, tools.ErrSearchNotConfigured) {
		t.Fatalf("residual Search() err = %v, want ErrSearchNotConfigured", err)
	}
}

type journalStoreStub struct{ content string }

func (s *journalStoreStub) WriteJournal(_, _, content string) error {
	s.content = content
	return nil
}

func listedToolNames(t *testing.T, r *LocalToolRegistry, ctx context.Context) []string {
	t.Helper()
	list, err := r.ListTools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(list))
	for _, tool := range list {
		names = append(names, tool.Function.Name)
	}
	return names
}

func TestLocalToolRegistry_JournalToolIsRunScoped(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	store := &journalStoreStub{}
	r.WithJournal(store)

	journalCtx := models.WithTaskName(models.WithWorkspaceID(models.WithJournalRun(context.Background()), "ws"), "nightly")
	plainCtx := models.WithTaskName(models.WithWorkspaceID(context.Background(), "ws"), "nightly")

	t.Run("listed only for a journal run", func(t *testing.T) {
		if !slices.Contains(listedToolNames(t, r, journalCtx), models.ToolAutomationJournal) {
			t.Error("journal run must see the journal tool")
		}
		if slices.Contains(listedToolNames(t, r, plainCtx), models.ToolAutomationJournal) {
			t.Error("a run without the journal (and chat) must not see the journal tool")
		}
		if slices.Contains(listedToolNames(t, r, context.Background()), models.ToolAutomationJournal) {
			t.Error("a bare context must not see the journal tool")
		}
	})

	t.Run("executes for a journal run and is refused otherwise", func(t *testing.T) {
		call := proxy.ToolCall{Function: proxy.FunctionCall{Name: models.ToolAutomationJournal, Arguments: `{"content":"notes"}`}}
		if _, err := r.ExecuteTool(journalCtx, call); err != nil || store.content != "notes" {
			t.Fatalf("journal run: err=%v stored=%q", err, store.content)
		}
		store.content = ""
		if _, err := r.ExecuteTool(plainCtx, call); err == nil || store.content != "" {
			t.Errorf("plain run must be refused without writing: err=%v stored=%q", err, store.content)
		}
	})
}

type rangeRecordingProvider struct{ got []tools.SearchTimeRange }

func (p *rangeRecordingProvider) Search(_ context.Context, _ string, r tools.SearchTimeRange) ([]tools.SearchResult, error) {
	p.got = append(p.got, r)
	return nil, nil
}

func TestLocalToolRegistry_SearchToolTimeRange(t *testing.T) {
	p := &rangeRecordingProvider{}
	internet := tools.NewInternetTools(func(context.Context) (tools.SearchProvider, error) { return p, nil })
	r := NewLocalToolRegistry(nil, nil, internet, nil, nil, nil)
	call := func(args string) error {
		_, err := r.ExecuteTool(context.Background(), proxy.ToolCall{Function: proxy.FunctionCall{Name: models.ToolInternetSearch, Arguments: args}})
		return err
	}

	if err := call(`{"query":"llm news","time_range":"Day"}`); err != nil {
		t.Fatalf("valid range: %v", err)
	}
	if err := call(`{"query":"llm news"}`); err != nil {
		t.Fatalf("omitted range: %v", err)
	}
	if len(p.got) != 2 || p.got[0] != tools.SearchRangeDay || p.got[1] != tools.SearchRangeAny {
		t.Fatalf("ranges reaching the provider = %v, want [day, any]", p.got)
	}
	if err := call(`{"query":"llm news","time_range":"fortnight"}`); err == nil {
		t.Fatal("an unknown range must be rejected, not silently searched unfiltered")
	}
	if len(p.got) != 2 {
		t.Fatalf("provider ran for an invalid range: %v", p.got)
	}
}

type reminderServiceStub struct{ got tools.ReminderRequest }

func (s *reminderServiceStub) Schedule(_ context.Context, req tools.ReminderRequest) (string, error) {
	s.got = req
	return "Reminder 1 set for the time the stack resolved", nil
}
func (s *reminderServiceStub) Cancel(context.Context, int64) (string, error) { return "", nil }
func (s *reminderServiceStub) List(context.Context) (string, error)          { return "", nil }

func TestLocalToolRegistry_ReminderToolsRegisteredAndCallable(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	svc := &reminderServiceStub{}
	r.WithReminders(svc, func() bool { return true })

	names := listedToolNames(t, r, context.Background())
	for _, want := range []string{models.ToolScheduleReminder, models.ToolListReminders, models.ToolCancelReminder} {
		if !slices.Contains(names, want) {
			t.Errorf("%s not listed", want)
		}
	}
	call := proxy.ToolCall{Function: proxy.FunctionCall{Name: models.ToolScheduleReminder,
		Arguments: `{"message":"call bank","when":"2026-10-12T09:00:00+01:00","timezone":"Europe/London"}`}}
	out, err := r.ExecuteTool(context.Background(), call)
	if err != nil {
		t.Fatalf("ExecuteTool: %v", err)
	}
	if svc.got.Message != "call bank" || svc.got.When != "2026-10-12T09:00:00+01:00" || svc.got.Timezone != "Europe/London" {
		t.Fatalf("request = %+v", svc.got)
	}
	if !strings.Contains(fmt.Sprint(out), "Reminder 1 set") {
		t.Errorf("result = %v", out)
	}
}

// An unattended run may be steered by content it read (a web page, a file), so it
// must not be able to schedule messages to the owner.
func TestLocalToolRegistry_ReminderToolsHiddenFromUnattendedRuns(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	svc := &reminderServiceStub{}
	r.WithReminders(svc, func() bool { return true })

	unattended := models.WithUnattendedRun(context.Background())
	for _, name := range []string{models.ToolScheduleReminder, models.ToolListReminders, models.ToolCancelReminder} {
		if slices.Contains(listedToolNames(t, r, unattended), name) {
			t.Errorf("%s must not be listed to an unattended run", name)
		}
	}
	call := proxy.ToolCall{Function: proxy.FunctionCall{Name: models.ToolScheduleReminder,
		Arguments: `{"message":"x","when":"2030-01-01T09:00:00Z"}`}}
	if _, err := r.ExecuteTool(unattended, call); err == nil || svc.got.Message != "" {
		t.Errorf("an unattended run must be refused without scheduling: err=%v got=%+v", err, svc.got)
	}
	if !slices.Contains(listedToolNames(t, r, context.Background()), models.ToolScheduleReminder) {
		t.Error("an attended chat must still see the tool")
	}
}

type sessionsStub struct{ listed int }

func (s *sessionsStub) RecentSessionIDs(string, int) []string {
	s.listed++
	return nil
}
func (s *sessionsStub) ReadSession(string, string) (*models.AssistantSession, error) {
	return nil, nil
}

// The owner's past conversations are not for an unattended run or a connector chat to read: session_search is listed and callable only in
// the operator's own chat.
func TestLocalToolRegistry_SessionSearchOnlyInTheOperatorsOwnChat(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	store := &sessionsStub{}
	r.WithSessions(store)
	call := proxy.ToolCall{Function: proxy.FunctionCall{Name: models.ToolSessionSearch, Arguments: `{"query":"router"}`}}
	for name, ctx := range map[string]context.Context{
		"an unattended run": models.WithUnattendedRun(context.Background()),
		"a connector chat":  models.WithOriginConnector(context.Background(), "telegram"),
	} {
		if slices.Contains(listedToolNames(t, r, ctx), models.ToolSessionSearch) {
			t.Errorf("session_search must not be listed to %s", name)
		}
		if _, err := r.ExecuteTool(ctx, call); err == nil || store.listed != 0 {
			t.Errorf("%s must be refused without reading: err=%v listed=%d", name, err, store.listed)
		}
	}
	if !slices.Contains(listedToolNames(t, r, context.Background()), models.ToolSessionSearch) {
		t.Error("an attended chat must see the tool")
	}
}

// The model reaches the rest of a long file through read_file's offset and limit; models differ in whether they send
// those as numbers or as text, and the schema the model is shown must offer them.
func TestLocalToolRegistry_ReadFileInPieces(t *testing.T) {
	wsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(wsDir, "doc.txt"), []byte("0123456789abcdefghij"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := NewLocalToolRegistry(nil, nil, nil, tools.NewFileSystemTools(func(ctx context.Context) models.FileSystemGuardrailsConfig {
		return models.FileSystemGuardrailsConfig{Enabled: true, AllowedPaths: []string{wsDir}}
	}), nil, nil)

	for _, args := range []string{
		`{"path":"doc.txt","offset":5,"limit":10}`,
		`{"path":"doc.txt","offset":"5","limit":"10"}`,
	} {
		got, err := r.ExecuteTool(context.Background(), proxy.ToolCall{Function: proxy.FunctionCall{Name: models.ToolFileRead, Arguments: args}})
		if err != nil {
			t.Fatalf("%s: %v", args, err)
		}
		if text, _ := got.(string); !strings.HasPrefix(text, "[bytes 5-15 of 20]\n56789abcde") {
			t.Errorf("%s: got %q", args, got)
		}
	}

	toolsList, err := r.ListTools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, tl := range toolsList {
		if tl.Function.Name != models.ToolFileRead {
			continue
		}
		schema, _ := json.Marshal(tl.Function.Parameters)
		if !strings.Contains(string(schema), `"offset"`) || !strings.Contains(string(schema), `"limit"`) {
			t.Errorf("read_file schema does not offer offset and limit: %s", schema)
		}
		// What the model is sent lists the arguments as the manifest does: with path last (alphabetical) a 16k local model
		// left offset out 9 times in 10.
		wire, _ := json.Marshal(tl)
		text := string(wire)
		if !(strings.Index(text, `"path"`) < strings.Index(text, `"offset"`) && strings.Index(text, `"offset"`) < strings.Index(text, `"limit"`)) {
			t.Errorf("read_file arguments are not in manifest order on the wire: %s", text)
		}
		return
	}
	t.Error("read_file is not listed")
}

// While the Reminders module is off the model is not offered the tools.
func TestLocalToolRegistry_ReminderToolsHiddenWhileTheModuleIsOff(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	on := false
	r.WithReminders(&reminderServiceStub{}, func() bool { return on })
	for _, name := range []string{models.ToolScheduleReminder, models.ToolListReminders, models.ToolCancelReminder} {
		if slices.Contains(listedToolNames(t, r, context.Background()), name) {
			t.Errorf("%s must not be listed while the module is off", name)
		}
	}
	on = true
	if !slices.Contains(listedToolNames(t, r, context.Background()), models.ToolScheduleReminder) {
		t.Error("switching the module on lists the tools again")
	}
}

// A removed or disabled connector's password must stop being scrubbed-as-held: the rebuild forgets every connector that is
// no longer built, so the exact-value scrubber does not keep stale secrets until a restart.
func TestBuildConnectors_ForgetsTheSecretOfAConnectorThatIsGone(t *testing.T) {
	const pw = "stale-connector-pw-99"
	tools.RegisterExactSecret(tools.ConnectorSecretOwner("gone"), pw)
	t.Cleanup(func() { tools.UnregisterExactSecret(tools.ConnectorSecretOwner("gone")) })
	if got := tools.RedactExact(pw); got == pw {
		t.Fatal("setup: not registered")
	}

	buildConnectors(fakeSearchAppCtx{reg: models.RegistryData{}, sec: stubSearchSecrets{}}, nil)

	if got := tools.RedactExact(pw); got != pw {
		t.Fatalf("the removed connector's secret is still held: %q", got)
	}
}
