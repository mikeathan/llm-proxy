package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

type fakeReportWriter struct {
	calls              int
	workspace, auto    string
	runID, content, at string
	err                error
	extras             []models.ReportFile
}

func (f *fakeReportWriter) WriteReport(workspaceID, automation, runID string, at time.Time, content string, extras ...models.ReportFile) (string, error) {
	f.calls++
	f.extras = extras
	f.workspace, f.auto, f.runID, f.content, f.at = workspaceID, automation, runID, content, at.UTC().Format(time.RFC3339)
	return "reports/x/y.md", f.err
}

func reportOutcome() runOutcome {
	return runOutcome{
		req:       ExecuteRequest{WorkspaceID: "ws1", AutomationName: "daily-news"},
		resp:      &ExecuteResponse{Report: "# News\n- item"},
		runID:     "run_7",
		startTime: time.Date(2026, 10, 21, 7, 0, 0, 0, time.UTC),
	}
}

func TestSaveFinalReport_SavesTheReportOfASuccessfulRun(t *testing.T) {
	w := &fakeReportWriter{}
	path, err := saveFinalReport(w, reportOutcome(), "# News\n- item")
	if err != nil || path != "reports/x/y.md" {
		t.Fatalf("path %q, err %v", path, err)
	}
	if w.workspace != "ws1" || w.auto != "daily-news" || w.runID != "run_7" || w.at != "2026-10-21T07:00:00Z" || w.content != "# News\n- item" {
		t.Errorf("wrote %+v", w)
	}
}

// Nothing is saved when there is nothing worth keeping: no reply from the agent, or a heartbeat that found nothing.
func TestSaveFinalReport_SkipsWhatIsNotAReport(t *testing.T) {
	quiet := reportOutcome()
	quiet.resp.Report = heartbeatOKMarker
	cases := map[string]struct {
		outcome runOutcome
		report  string
	}{
		"empty reply":     {reportOutcome(), ""},
		"blank reply":     {reportOutcome(), " \n\t"},
		"quiet heartbeat": {quiet, heartbeatOKMarker},
	}
	for name, c := range cases {
		w := &fakeReportWriter{}
		path, err := saveFinalReport(w, c.outcome, c.report)
		if path != "" || err != nil || w.calls != 0 {
			t.Errorf("%s: path %q err %v calls %d", name, path, err, w.calls)
		}
	}
}

// A secret the model quoted from a page is masked before the report is written to a new file.
func TestSaveFinalReport_MasksSecrets(t *testing.T) {
	w := &fakeReportWriter{}
	secret := "sk-" + strings.Repeat("a1B2", 8)
	if _, err := saveFinalReport(w, reportOutcome(), "key is "+secret+" ok"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(w.content, secret) || !strings.Contains(w.content, "[REDACTED]") {
		t.Errorf("content not masked: %q", w.content)
	}
}

func TestSaveFinalReport_ReportsAWriteFailure(t *testing.T) {
	w := &fakeReportWriter{err: errors.New("disk full")}
	if _, err := saveFinalReport(w, reportOutcome(), "body"); err == nil {
		t.Fatal("want the write error")
	}
}

// reportSvc is the service stub with a real workspace store, so a finished run's report lands in a temp workspace.
type reportSvc struct {
	mockSvc
	store *persistence.WorkspaceManager
}

func (s *reportSvc) Persistence() *persistence.WorkspaceManager { return s.store }
func (s *reportSvc) Events() assistant.EventPublisher           { return noopPublisher{} }
func (s *reportSvc) ProcessLogger(string) logging.Logger        { return logging.NewNopLogger() }

func finishRun(t *testing.T, reply string, outcome runOutcome) (*persistence.WorkspaceManager, *ExecuteResponse) {
	t.Helper()
	tmp := t.TempDir()
	store := persistence.NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))
	e := &LLMTaskExecutor{svc: &reportSvc{store: store}}
	outcome.resp = &ExecuteResponse{State: &models.AgentState{}}
	resp, err := e.handleAgentSuccess(context.Background(), outcome, reply, nil)
	if err != nil {
		t.Fatalf("handleAgentSuccess: %v", err)
	}
	return store, resp
}

// A finished run leaves its report in the workspace, and a second run of the same automation leaves a second file
// beside it instead of replacing the first.
func TestHandleAgentSuccess_KeepsEachRunsReport(t *testing.T) {
	tmp := t.TempDir()
	store := persistence.NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))
	e := &LLMTaskExecutor{svc: &reportSvc{store: store}}
	for i, reply := range []string{"first report", "second report"} {
		outcome := reportOutcome()
		outcome.runID = fmt.Sprintf("run_%d", i)
		outcome.resp = &ExecuteResponse{State: &models.AgentState{}}
		if _, err := e.handleAgentSuccess(context.Background(), outcome, reply, nil); err != nil {
			t.Fatal(err)
		}
	}
	tree, err := store.ListTree("ws1")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, f := range tree.Entries {
		if f.Type == models.TreeEntryFile && strings.HasPrefix(f.Path, "reports/daily-news/") {
			found = append(found, f.Path)
		}
	}
	if len(found) != 2 {
		t.Fatalf("want two reports under reports/daily-news/, got %v (tree %+v)", found, tree.Entries)
	}
	for i, want := range []string{"first report", "second report"} {
		got, _ := store.ReadTaskFile("ws1", found[i])
		if !strings.Contains(got, want) {
			t.Errorf("%s holds %q, want %q", found[i], got, want)
		}
	}
}

func TestHandleAgentSuccess_NoReplyLeavesNoReportFile(t *testing.T) {
	store, _ := finishRun(t, "", reportOutcome())
	tree, _ := store.ListTree("ws1")
	for _, f := range tree.Entries {
		if strings.HasPrefix(f.Path, "reports/") {
			t.Errorf("unexpected %s for a run with no reply", f.Path)
		}
	}
}

// The report file holds the agent's report as the UI shows it: a reply wrapped whole in a markdown code fence is
// unwrapped, and the saved text carries no run header.
func TestHandleAgentSuccess_SavedReportIsTheUnwrappedReply(t *testing.T) {
	store, resp := finishRun(t, "```markdown\n# Title\nbody\n```", reportOutcome())
	rel, err := store.ReadTaskFile("ws1", findReport(t, store))
	if err != nil || rel != "# Title\nbody" {
		t.Fatalf("saved %q, %v", rel, err)
	}
	if !strings.Contains(resp.Output, "### Final Report") || resp.Report != "# Title\nbody" {
		t.Errorf("response changed: report %q", resp.Report)
	}
}

// An agent that ran tools but gave no summary still finishes with a message for the history, and no report file.
func TestHandleAgentSuccess_NoSummaryMessagesAndNoFile(t *testing.T) {
	tmp := t.TempDir()
	store := persistence.NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))
	e := &LLMTaskExecutor{svc: &reportSvc{store: store}}
	outcome := reportOutcome()
	state := &models.AgentState{}
	outcome.resp = &ExecuteResponse{State: state}
	history := []proxy.Message{{Role: "system"}, {Role: "assistant", ToolCalls: []proxy.ToolCall{{}, {}}}}
	if _, err := e.handleAgentSuccess(context.Background(), outcome, "", history); err != nil {
		t.Fatal(err)
	}
	if got := state.History[0].Output; !strings.Contains(got, "Agent executed 2 tool call(s) but returned no final summary.") {
		t.Errorf("history output %q", got)
	}
	outcome.resp = &ExecuteResponse{State: state}
	if _, err := e.handleAgentSuccess(context.Background(), outcome, "", []proxy.Message{{Role: "system"}, {Role: "assistant"}}); err != nil {
		t.Fatal(err)
	}
	if got := state.History[1].Output; !strings.Contains(got, "returned an empty response.") {
		t.Errorf("history output %q", got)
	}
	if tree, _ := store.ListTree("ws1"); len(tree.Entries) != 0 {
		t.Errorf("a run with no reply left files: %+v", tree.Entries)
	}
}

// A heartbeat that found nothing is not a report: no file, so a check every half hour does not fill the folder.
func TestHandleAgentSuccess_QuietHeartbeatLeavesNoFile(t *testing.T) {
	store, _ := finishRun(t, heartbeatOKMarker, reportOutcome())
	if tree, _ := store.ListTree("ws1"); len(tree.Entries) != 0 {
		t.Errorf("quiet heartbeat left files: %+v", tree.Entries)
	}
}

// findReport returns the one saved report's path.
func findReport(t *testing.T, store *persistence.WorkspaceManager) string {
	t.Helper()
	tree, err := store.ListTree("ws1")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range tree.Entries {
		if e.Type == models.TreeEntryFile && strings.HasPrefix(e.Path, "reports/") {
			return e.Path
		}
	}
	t.Fatalf("no report saved: %+v", tree.Entries)
	return ""
}

// The run's history entry names its saved report, so the UI can link to the file; a run without one names nothing.
func TestHandleAgentSuccess_RecordsTheReportPathOnTheRun(t *testing.T) {
	tmp := t.TempDir()
	store := persistence.NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))
	e := &LLMTaskExecutor{svc: &reportSvc{store: store}}

	state := &models.AgentState{}
	outcome := reportOutcome()
	outcome.resp = &ExecuteResponse{State: state}
	if _, err := e.handleAgentSuccess(context.Background(), outcome, "# Body", nil); err != nil {
		t.Fatal(err)
	}
	want := "reports/daily-news/20261021T070000Z-run_7/report.md"
	if got := state.History[0].ReportPath; got != want {
		t.Errorf("report path %q, want %q", got, want)
	}
	if got := state.LastRuns["daily-news"].ReportPath; got != want {
		t.Errorf("latest run report path %q, want %q", got, want)
	}

	outcome.resp = &ExecuteResponse{State: state}
	if _, err := e.handleAgentSuccess(context.Background(), outcome, "", nil); err != nil {
		t.Fatal(err)
	}
	if got := state.History[1].ReportPath; got != "" {
		t.Errorf("a run with no reply names a report: %q", got)
	}
}

// fakeHook adds a fixed line to the report and records what it was asked.
type fakeHook struct {
	began      bool
	workspace  string
	automation string
	given      string
}

type hookKey struct{}

func (f *fakeHook) Summary(context.Context) string { return "SUMMARY: 1 new" }

func (f *fakeHook) Files(context.Context) []models.ReportFile {
	return []models.ReportFile{{Name: "audit.json", Content: `{"ok":true}`}}
}

func (f *fakeHook) Begin(ctx context.Context) context.Context {
	f.began = true
	return context.WithValue(ctx, hookKey{}, "collecting")
}

func (f *fakeHook) Augment(ctx context.Context, workspaceID, automation, report string) string {
	f.workspace, f.automation, f.given = workspaceID, automation, report
	return "OBSERVED BY CODE\n\n" + report + "\n(collector: " + fmt.Sprint(ctx.Value(hookKey{})) + ")"
}

// A report hook sees the run's context and the agent's report, and what it returns is what every copy of the report
// carries: the response, the saved file and the run history.
func TestHandleAgentSuccess_TheReportHookShapesEveryCopyOfTheReport(t *testing.T) {
	tmp := t.TempDir()
	store := persistence.NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))
	hook := &fakeHook{}
	e := &LLMTaskExecutor{svc: &reportSvc{store: store}}
	e.SetReportHook(hook)

	outcome := reportOutcome()
	outcome.resp = &ExecuteResponse{State: &models.AgentState{}}
	ctx := hook.Begin(context.Background())
	resp, err := e.handleAgentSuccess(ctx, outcome, "the model's words", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Summary != "SUMMARY: 1 new" {
		t.Errorf("the hook's summary must reach the response, got %q", resp.Summary)
	}
	if hook.workspace != "ws1" || hook.automation != "daily-news" || hook.given != "the model's words" {
		t.Errorf("hook saw %+v", hook)
	}
	want := "OBSERVED BY CODE\n\nthe model's words\n(collector: collecting)"
	if resp.Report != want || !strings.Contains(resp.Output, want) {
		t.Errorf("response report = %q", resp.Report)
	}
	if runs := resp.State.History; len(runs) != 1 || !strings.Contains(runs[0].Output, want) {
		t.Errorf("run history = %+v", runs)
	}
	tree, err := store.ListTree("ws1")
	if err != nil {
		t.Fatal(err)
	}
	var saved []byte
	for _, f := range tree.Entries {
		if f.Type == models.TreeEntryFile && strings.HasPrefix(f.Path, "reports/daily-news/") {
			saved, _ = os.ReadFile(filepath.Join(tmp, "workspaces", "ws1", f.Path))
			if saved == nil {
				saved, _ = os.ReadFile(filepath.Join(tmp, "ws1", f.Path))
			}
		}
	}
	if !strings.Contains(string(saved), "OBSERVED BY CODE") {
		t.Errorf("the saved report file must carry the observed section, got %q", saved)
	}
}

func TestHandleAgentSuccess_WithoutAHookTheReportIsTheAgentsOwn(t *testing.T) {
	_, resp := finishRun(t, "plain report", reportOutcome())
	if resp.Report != "plain report" {
		t.Errorf("report = %q", resp.Report)
	}
}

// What the report hook offers to keep beside the report goes into the run's folder, masked like the report is.
func TestSaveFinalReport_KeepsTheHooksFilesBesideTheReportAndMasksThem(t *testing.T) {
	w := &fakeReportWriter{}
	secret := "sk-" + strings.Repeat("a", 40)
	if _, err := saveFinalReport(w, reportOutcome(), "# R", models.ReportFile{Name: "audit.json", Content: `{"note":"` + secret + `"}`}); err != nil {
		t.Fatal(err)
	}
	if len(w.extras) != 1 || w.extras[0].Name != "audit.json" || strings.Contains(w.extras[0].Content, secret) {
		t.Errorf("extras = %+v: the file is kept, and a secret-shaped text is masked", w.extras)
	}
}

// A run keeps the tokens its provider reported, on its history entry, so the cost of an automation can be read later.
func TestHandleAgentSuccess_KeepsTheTokensTheProviderReported(t *testing.T) {
	ctx := usage.WithTracker(context.Background())
	tr := usage.FromContext(ctx)
	tr.AddReportedUsage(1200, 80)
	tr.AddReportedUsage(300, 20)
	tr.AddCachedTokens(900)
	outcome := reportOutcome()
	outcome.resp = &ExecuteResponse{State: &models.AgentState{}}
	tmp := t.TempDir()
	e := &LLMTaskExecutor{svc: &reportSvc{store: persistence.NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))}}
	resp, err := e.handleAgentSuccess(ctx, outcome, "report", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := models.RunTokens{Prompt: 1500, Completion: 100, Cached: 900}
	if runs := resp.State.History; len(runs) != 1 || runs[0].Tokens != want {
		t.Fatalf("tokens = %+v, want %+v", runs, want)
	}
}

// A provider that reports nothing leaves zeros, and the entry then carries no tokens field at all.
func TestRunHistoryEntryWithoutReportedTokensOmitsThem(t *testing.T) {
	b, _ := json.Marshal(models.AutomationRun{ID: "r"})
	if strings.Contains(string(b), "tokens") {
		t.Fatalf("an unreported run must not grow a tokens field: %s", b)
	}
}

func TestHandleAgentError_KeepsTheTokensToo(t *testing.T) {
	ctx := usage.WithTracker(context.Background())
	usage.FromContext(ctx).AddReportedUsage(50, 5)
	outcome := reportOutcome()
	outcome.resp = &ExecuteResponse{State: &models.AgentState{}}
	tmp := t.TempDir()
	e := &LLMTaskExecutor{svc: &reportSvc{store: persistence.NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))}}
	_, _ = e.handleAgentError(ctx, outcome, errors.New("boom"))
	if runs := outcome.resp.State.History; len(runs) != 1 || runs[0].Tokens != (models.RunTokens{Prompt: 50, Completion: 5}) {
		t.Fatalf("history = %+v", runs)
	}
}
