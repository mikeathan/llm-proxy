package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"

	assistantPkg "llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/core/netaudit/findingstool"
	"llm-proxy/internal/core/netaudit/hostchecktool"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// workspaceOnlyProvider lists host_check only when the context names a workspace, as the real tool does until a workspace has an audit.
type workspaceOnlyProvider struct{ assistantPkg.ToolProvider }

func (workspaceOnlyProvider) ListTools(ctx context.Context) ([]proxy.Tool, error) {
	if models.GetWorkspaceID(ctx) == "" {
		return nil, nil
	}
	return []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{Name: models.ToolHostCheck}}}, nil
}
func (workspaceOnlyProvider) UseNativeTools() bool { return false }

type grantsWorkspaces struct{ handlers.WorkspaceService }

func (grantsWorkspaces) GetConfig(string) (*models.WorkspaceConfig, error) {
	return &models.WorkspaceConfig{Grants: []models.FolderGrant{{Path: "/data/notes", Mode: models.GrantRead}}}, nil
}

// The panel must say what the chat is shown, not what the registry holds: the chat lists tools with the run's workspace on the context.
func TestCapabilityFacts_AreWhatTheChatIsShownForThatWorkspace(t *testing.T) {
	s := &AppServices{toolProvider: workspaceOnlyProvider{}}
	facts, err := capabilityFacts(s, grantsWorkspaces{})(context.Background(), "workspace-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if !facts.Visible[models.ToolHostCheck] || facts.Visible[models.ToolFileRead] {
		t.Fatalf("visible = %v, want only host_check", facts.Visible)
	}
	if len(facts.GrantedFolders) != 1 || facts.GrantedFolders[0] != "/data/notes" {
		t.Fatalf("folders = %v", facts.GrantedFolders)
	}
	panel := capabilities.BuildPanel(facts)
	var read capabilities.Item
	for _, a := range panel.Areas {
		for _, it := range a.Items {
			if it.Tool == models.ToolFileRead && a.ID == "files" && it.Label == "Read and change files in the workspace" {
				read = it
			}
		}
	}
	if read.Status == capabilities.StatusReady {
		t.Fatalf("file tools are not shown to this chat, yet the panel says %+v", read)
	}
}

// The Build area's automation examples follow what an unattended run is offered, the same offers draft_setup checks: the findings tool
// runs unattended, host_check only in the owner's own chat, so its example would be refused every time.
func TestCapabilityFacts_UnattendedIsWhatDraftSetupAccepts(t *testing.T) {
	audits := func(string) []string { return []string{"home"} }
	reg := toolregistry.NewLocalToolRegistry(nil, nil, nil, nil, nil, nil).Use(findingstool.Module(nil, audits)).Use(hostchecktool.Module(nil, audits))
	facts, err := capabilityFacts(&AppServices{toolProvider: toolregistry.NewMultiToolProvider(true, reg)}, grantsWorkspaces{})(context.Background(), "workspace-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if !facts.Unattended[models.ToolNetworkFindings] || facts.Unattended[models.ToolHostCheck] {
		t.Fatalf("unattended = %v", facts.Unattended)
	}
	if !facts.Visible[models.ToolHostCheck] {
		t.Fatalf("the chat itself still has host_check: %v", facts.Visible)
	}
}

// The grouped answer is cut to what the chat is shown: a tool the workspace has but this chat's profile hides is not ready (ADR-0107).
func TestCapabilityAreasOf_CutToTheToolsTheChatIsShown(t *testing.T) {
	facts := func(context.Context, string, string) (capabilities.Facts, error) {
		return capabilities.Facts{Visible: map[string]bool{models.ToolTopProcesses: true, models.ToolHostCheck: true}, Fixes: map[string]string{}, FixTos: map[string]string{}}, nil
	}
	build := capabilityAreasOf(facts)
	all, err := build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := build(models.WithShownTools(context.Background(), map[string]bool{models.ToolTopProcesses: true}))
	if err != nil {
		t.Fatal(err)
	}
	if narrow.Ready >= all.Ready {
		t.Errorf("a tool the chat is not shown must not read as ready: %d ready of the workspace's %d", narrow.Ready, all.Ready)
	}
}

// A tool the workspace has but a small-window chat is not shown says the window is the reason, and how to widen it, not "ask the owner to
// enable it" (vertex 2026-12-05: Qwen at --ctx-size 8192 lost weather and told the person to switch it on). A profile's hiding says so too.
func TestCapabilityAreasOf_NamesTheSmallWindowAsTheReason(t *testing.T) {
	facts := func(context.Context, string, string) (capabilities.Facts, error) {
		return capabilities.Facts{Visible: map[string]bool{models.ToolWeather: true, models.ToolTopProcesses: true}, Fixes: map[string]string{}, FixTos: map[string]string{}}, nil
	}
	fixOf := func(ctx context.Context, tool string) string {
		t.Helper()
		p, err := capabilityAreasOf(facts)(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range p.Areas {
			for _, it := range a.Items {
				if it.Tool == tool {
					return it.Fix
				}
			}
		}
		t.Fatalf("no line for %s", tool)
		return ""
	}
	shown := models.WithShownTools(context.Background(), map[string]bool{models.ToolTopProcesses: true})
	if got := fixOf(models.WithSmallWindow(shown), models.ToolWeather); !strings.Contains(got, "context window") || !strings.Contains(got, "--ctx-size") {
		t.Errorf("a small window hid weather, the fix says %q", got)
	}
	if got := fixOf(shown, models.ToolWeather); !strings.Contains(got, "agent profile") {
		t.Errorf("not a small window, so the profile is the reason; the fix says %q", got)
	}
}

// A read the chat found too large reaches next steps as a cut read (ADR-0106).
func TestStepServices_CarryTheCutReads(t *testing.T) {
	stack := toolregistry.NewStackTools()
	stack.Set(cutSource{})
	got := AppServices{dynamicTools: stack}.StepServices(context.Background())
	if len(got) != 1 || len(got[0].Cut) != 1 || got[0].Cut[0] != "movies" || len(got[0].Reads) != 2 {
		t.Fatalf("step services = %+v", got)
	}
}

// cutSource is a stack with one ready source whose movies read was cut.
type cutSource struct{}

func (cutSource) ListTools(context.Context) ([]stacksdk.DynamicTool, error) { return nil, nil }
func (cutSource) CallDynamic(context.Context, string, json.RawMessage) (stacksdk.ToolResult, error) {
	return stacksdk.ToolResult{}, nil
}
func (cutSource) Services(context.Context) ([]stacksdk.Service, error) {
	return []stacksdk.Service{{Kind: stacksdk.ServiceHTTP, Name: "jellyfin", Tool: "source__jellyfin", Status: stacksdk.ServiceReady,
		Parts: []stacksdk.ServicePart{{Name: "items"}, {Name: "movies", Cut: true}}}}, nil
}

// An HTTP source's parts are its reads, behind its one tool; an MCP server's parts are its tools.
func TestServiceFact_SourcesAndServers(t *testing.T) {
	src := serviceFact(stacksdk.Service{Kind: stacksdk.ServiceHTTP, Name: "jellyfin", Status: stacksdk.ServiceReady, Tool: "source__jellyfin", Parts: []stacksdk.ServicePart{{Name: "counts"}}})
	if len(src.Tools) != 1 || src.Tools[0].Name != "source__jellyfin" || len(src.Reads) != 1 || src.Reads[0].Name != "counts" {
		t.Fatalf("source: %+v", src)
	}
	srv := serviceFact(stacksdk.Service{Kind: stacksdk.ServiceMCP, Name: "nh", Status: stacksdk.ServiceReady, Ask: true, Parts: []stacksdk.ServicePart{{Name: "mcp__nh__q", About: "q"}}})
	if len(srv.Tools) != 1 || srv.Tools[0].About != "q" || len(srv.Reads) != 0 || !srv.Ask {
		t.Fatalf("server: %+v", srv)
	}
}

// The reads the stack says a script may be built over reach the menu as they are.
func TestServiceFact_CarriesTheScriptReads(t *testing.T) {
	got := serviceFact(stacksdk.Service{Kind: stacksdk.ServiceMCP, Name: "nh", Status: stacksdk.ServiceReady, Panel: true,
		ScriptReads: []stacksdk.ServicePart{{Name: "devices", About: "each device", Fields: []string{"Name"}}}})
	if len(got.ScriptReads) != 1 || got.ScriptReads[0].Name != "devices" || got.ScriptReads[0].About != "each device" || len(got.ScriptReads[0].Fields) != 1 {
		t.Fatalf("%+v", got.ScriptReads)
	}
}
