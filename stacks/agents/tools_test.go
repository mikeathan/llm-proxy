package agents

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

func jsonServer(t *testing.T, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("X-Api-Key") != "" && r.Header.Get("X-Api-Key") != "k1" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	return ts, &hits
}

func toolNames(tools []stacksdk.DynamicTool) []string {
	out := make([]string, 0, len(tools))
	for _, tl := range tools {
		out = append(out, tl.Name)
	}
	return out
}

func TestSources_AddTestReadRemove(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, h := startedStack(t)

	status, out := call(t, s, http.MethodPost, RouteSourcesTest, `{"url":"`+ts.URL+`","auth_kind":"header","auth_header":"X-Api-Key","secret":"k1","reads":[`+summaryRead+`]}`)
	if status != http.StatusOK || out["ok"] != true || !strings.Contains(out["sample"].(string), "1234") || out["read"] != "summary" || out["answer"] == nil || out["warning"] != nil {
		t.Fatalf("test: %d %v", status, out)
	}
	_, out = call(t, s, http.MethodPost, RouteSourcesTest, `{"url":"`+ts.URL+`","reads":[{"name":"x","path":"/","fields":[{"label":"Gone","path":"nope"}]}]}`)
	if out["ok"] != true || out["warning"] == nil {
		t.Errorf("a read that answered without any of its values warns: %v", out)
	}
	if strings.Contains(h.doc(), "http_sources") {
		t.Error("a test saves nothing")
	}
	status, out = call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","about":"Ad blocking","url":"`+ts.URL+`","auth_kind":"header","auth_header":"X-Api-Key","secret":"k1","reads":[`+summaryRead+`]}`)
	if status != http.StatusCreated || out["has_secret"] != true || out["tool"] != "source__pihole" {
		t.Fatalf("add: %d %v", status, out)
	}
	if !strings.Contains(h.doc(), "sealed[sources]:k1") {
		t.Error("the key is stored sealed under the sources' own purpose, never in the clear")
	}
	tools, _ := s.ListTools(t.Context())
	if !strings.Contains(strings.Join(toolNames(tools), ","), "source__pihole") {
		t.Fatalf("the source is offered: %v", toolNames(tools))
	}
	res, err := s.CallDynamic(t.Context(), "source__pihole", json.RawMessage(`{"read":"summary"}`))
	if err != nil || res.IsError || !strings.Contains(res.Text, "1234") {
		t.Fatalf("read: %v %+v", err, res)
	}
	if res, _ := s.CallDynamic(t.Context(), "source__pihole", json.RawMessage(`{"read":"../admin"}`)); !res.IsError || !strings.Contains(res.Text, "summary") {
		t.Errorf("an unsaved read is refused with the saved names: %+v", res)
	}
	status, _ = call(t, s, http.MethodPost, RouteSources, `{"name":"bad","url":"`+ts.URL+`","reads":[{"name":"a","path":"/x?apikey=x"}]}`)
	if status != http.StatusBadRequest {
		t.Errorf("a key in the address is refused: %d", status)
	}
	status, _ = call(t, s, http.MethodDelete, RouteSources+"?name=pihole", "")
	if status != http.StatusNoContent {
		t.Fatalf("remove: %d", status)
	}
	if _, err := s.CallDynamic(t.Context(), "source__pihole", nil); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Errorf("a removed source is not offered: %v", err)
	}
}

// summaryRead is one read of a test source.
const summaryRead = `{"name":"summary","path":"/api","fields":[{"label":"Blocked","path":"ads_blocked_today"}]}`

func TestSources_ChangeKeepsTheKeyOnlyForTheSameHost(t *testing.T) {
	ts, _ := jsonServer(t, `{}`)
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","auth_kind":"bearer","secret":"k1","reads":[`+summaryRead+`]}`)
	status, out := call(t, s, http.MethodPut, RouteSources, `{"name":"a","url":"`+ts.URL+`/other","auth_kind":"bearer","reads":[`+summaryRead+`,{"name":"more","path":"/more"}]}`)
	if status != http.StatusOK || out["has_secret"] != true {
		t.Errorf("same host keeps the key, with reads added: %d %v", status, out)
	}
	_, out = call(t, s, http.MethodPost, RouteSourcesTest, `{"name":"a","url":"`+ts.URL+`","auth_kind":"bearer","read":"more","reads":[`+summaryRead+`,{"name":"more","path":"/more"}]}`)
	if out["ok"] != true || out["read"] != "more" {
		t.Errorf("testing an edit with the key box empty uses the stored key: %v", out)
	}
	status, _ = call(t, s, http.MethodPut, RouteSources, `{"name":"a","url":"http://elsewhere.example","auth_kind":"bearer","reads":[`+summaryRead+`]}`)
	if status != http.StatusBadRequest {
		t.Errorf("another host needs the key again: %d", status)
	}

	// A test of the saved name at another address (a drafted source, say) must never carry the stored key there.
	other, otherHits := jsonServer(t, `{}`)
	status, out = call(t, s, http.MethodPost, RouteSourcesTest, `{"name":"a","url":"`+other.URL+`","auth_kind":"bearer","reads":[`+summaryRead+`]}`)
	if status != http.StatusBadRequest || otherHits.Load() != 0 {
		t.Errorf("a test at another host is refused before anything is sent: %d %v, %d hits", status, out, otherHits.Load())
	}
}

func TestSources_SwitchedOff(t *testing.T) {
	ts, _ := jsonServer(t, `{}`)
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	h.set("sources_off", "true")
	tools, _ := s.ListTools(t.Context())
	for _, n := range toolNames(tools) {
		if strings.HasPrefix(n, "source__") || n == ProposePanelTool || n == ProposeSourceTool {
			t.Errorf("nothing is offered from a switched-off module: %v", n)
		}
	}
	if _, err := s.CallDynamic(t.Context(), "source__a", nil); stacksdk.CodeOf(err) != stacksdk.CodeUnavailable {
		t.Errorf("a call is refused: %v", err)
	}
}

const panelBody = `{"title":"Ads","pieces":[{"kind":"number","title":"Blocked","tool":"source__pihole","args":{"read":"summary"},"path":"values[0].value"}]}`

func TestPanels_ProposeAddDataRemove(t *testing.T) {
	ts, hits := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)

	tools, _ := s.ListTools(t.Context())
	if !strings.Contains(strings.Join(toolNames(tools), ","), ProposePanelTool) {
		t.Fatalf("propose_panel is offered when something can be read: %v", toolNames(tools))
	}
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(panelBody))
	if err != nil || res.IsError || res.Card.Kind != PanelCardKind || !strings.Contains(string(res.Card.Data), `"id":"ads"`) {
		t.Fatalf("propose: %v %+v", err, res)
	}
	bad, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"x","pieces":[{"kind":"number","title":"t","tool":"execute_terminal_command"}]}`))
	if !bad.IsError || bad.Card.Kind != "" {
		t.Errorf("a panel naming another tool is refused with words and no card: %+v", bad)
	}

	status, out := call(t, s, http.MethodPost, RoutePanelPreview, panelBody)
	if status != http.StatusOK || !strings.Contains(mustJSON(out), "1234") {
		t.Fatalf("preview: %d %v", status, out)
	}
	status, _ = call(t, s, http.MethodPost, RoutePanels, panelBody)
	if status != http.StatusCreated {
		t.Fatalf("add: %d", status)
	}
	before := hits.Load()
	for range 3 {
		status, out = call(t, s, http.MethodGet, RoutePanelData+"?id=ads", "")
	}
	if status != http.StatusOK || !strings.Contains(mustJSON(out), "1234") {
		t.Fatalf("data: %d %v", status, out)
	}
	if hits.Load()-before > 1 {
		t.Errorf("three screens share one refresh: %d requests", hits.Load()-before)
	}
	if res, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(panelBody)); !strings.Contains(string(res.Card.Data), `"id":"ads-2"`) {
		t.Errorf("a draft never takes a saved panel's id: %s", res.Card.Data)
	}
	status, _ = call(t, s, http.MethodDelete, RoutePanels+"?id=ads", "")
	if status != http.StatusNoContent {
		t.Fatalf("remove: %d", status)
	}
	status, _ = call(t, s, http.MethodGet, RoutePanelData+"?id=ads", "")
	if status != http.StatusNotFound {
		t.Errorf("a removed panel has no data: %d", status)
	}
}

// Saving or previewing a panel and pressing its button ask for the passphrase again (a piece or a button calls a tool with arguments fixed at
// save); saving, testing and finding the reads of a source, and removing a panel, are ordinary signed-in writes (ADR-0150).
func TestPanels_OnlyWhatChoosesAToolCallIsStepUp(t *testing.T) {
	m := New().Manifest()
	want := map[string]bool{
		"POST " + RouteSources: false, "PUT " + RouteSources: false, "DELETE " + RouteSources: false, "POST " + RouteSourcesTest: false,
		"POST " + RoutePanels: true, "PUT " + RoutePanels: true, "DELETE " + RoutePanels: false, "POST " + RoutePanelPreview: true,
		"POST " + RoutePanelAction: true, "POST " + RouteWidgets: false, "POST " + RouteWidgetChange: false, "POST " + RouteWidgetRetry: false, "POST " + RouteWidgetReadings: true, "POST " + RouteWidgetAllow: true, "POST " + RouteSourcesDiscover: false,
		"GET " + RouteSources: false, "GET " + RoutePanels: false, "GET " + RoutePanelData: false,
	}
	for _, r := range m.Routes {
		if stepUp, ok := want[r.Method+" "+r.Path]; ok && stepUp != (r.Access == stacksdk.AccessStepUp) {
			t.Errorf("%s %s: step-up %v", r.Method, r.Path, r.Access)
		}
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// A panel calls its tools without asking, so it may read only tools that never ask: an HTTP source, or a tool of a server set to Allow. A guide
// is words for the model, not data.
func TestReadable_OnlyToolsThatNeverAsk(t *testing.T) {
	got := readable([]stacksdk.DynamicTool{
		{Name: "mcp__files__read", Ask: true},
		{Name: "mcp__home__query"},
		{Name: "source__pihole"},
		{Name: mcpclient.GuideToolName("home")},
	}, nil)
	if len(got) != 2 || !got["mcp__home__query"] || !got["source__pihole"] {
		t.Fatalf("readable = %v", got)
	}
}

// A panel that names a tool of a server that asks first is refused with the way to allow it, not as a tool that does not exist.
func TestPanelProblem_AnAskToolSaysHowToAllowIt(t *testing.T) {
	data := []stacksdk.DynamicTool{{Name: "mcp__files__read", Ask: true, Source: "files"}, {Name: "source__pihole"}}
	p := panels.Panel{Title: "Files", Pieces: []panels.Piece{{Kind: panels.KindText, Title: "Read", Tool: "mcp__files__read"}}}.Normalize()
	msg := panelProblem(p, data, nil)
	if !strings.Contains(msg, "mcp__files__read") || !strings.Contains(msg, "Allow") || !strings.Contains(msg, "panels read this tool") {
		t.Fatalf("message = %q", msg)
	}
	p.Pieces[0].Tool = "source__pihole"
	if msg := panelProblem(p, data, nil); msg != "" {
		t.Fatalf("a source is readable: %q", msg)
	}
}

// The owner may let panels read one tool of a server that asks first (Server.PanelTools): that tool is readable, the server's others are
// not, and a chat still asks before each call (the tool keeps Ask).
func TestReadable_PanelToolsOfAnAskServer(t *testing.T) {
	servers := []mcpclient.Server{{Name: "files", Trust: mcpclient.TrustAsk, PanelTools: []string{"read"}}}
	data := []stacksdk.DynamicTool{{Name: "mcp__files__read", Ask: true, Source: "files"}, {Name: "mcp__files__rm", Ask: true, Source: "files"}}
	got := readable(data, servers)
	if len(got) != 1 || !got["mcp__files__read"] {
		t.Fatalf("readable = %v", got)
	}
	p := panels.Panel{Title: "Files", Pieces: []panels.Piece{{Kind: panels.KindText, Title: "Read", Tool: "mcp__files__read"}}}.Normalize()
	if msg := panelProblem(p, data, servers); msg != "" {
		t.Fatalf("a tool panels may read is accepted: %q", msg)
	}
	p.Pieces[0].Tool = "mcp__files__rm"
	if msg := panelProblem(p, data, servers); !strings.Contains(msg, "Allow") {
		t.Fatalf("another tool of the server is still refused: %q", msg)
	}
	other := []mcpclient.Server{{Name: "other", PanelTools: []string{"read"}}}
	if got := readable(data, other); len(got) != 0 {
		t.Fatalf("a switch on one server lets nothing of another through: %v", got)
	}
}

// A draft whose piece shows nothing goes back to the model with the start of the answer, and no card is shown.
func TestPanels_ProposeRunsTheDraftOnce(t *testing.T) {
	ts, _ := jsonServer(t, `{"data":[{"values":[]}]}`)
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"tv","url":"`+ts.URL+`","reads":[{"name":"power","path":"/p"}]}`)
	res, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"TV","pieces":[{"kind":"number","title":"Power","tool":"source__tv","args":{"read":"power"},"path":"answer.data[0].values[0].value"},{"kind":"list","title":"All","tool":"source__tv","args":{"read":"power"},"path":"answer.data[0].values","label":"value"}]}`))
	if !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, `Piece 1 "Power"`) || strings.Contains(res.Text, "Piece 2") || !strings.Contains(res.Text, `"values":[]`) {
		t.Fatalf("result: %+v", res)
	}
}

// A redraft names the saved panel it replaces and keeps its id; an unknown id is refused with the saved ones.
func TestPanels_ProposeReplaces(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	call(t, s, http.MethodPost, RoutePanels, panelBody)
	tools, _ := s.ListTools(t.Context())
	for _, tl := range tools {
		if tl.Name == ProposePanelTool && (!strings.Contains(tl.Description, `ads ("Ads")`) || len(tl.Description) > stacksdk.MaxDynamicToolDescription) {
			t.Errorf("the description names the saved panels within the bound: %d %q", len(tl.Description), tl.Description)
		}
	}
	redraft := strings.Replace(panelBody, `{"title":"Ads",`, `{"title":"Ads today","replaces":"ads",`, 1)
	res, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(redraft))
	if res.IsError || !strings.Contains(string(res.Card.Data), `"id":"ads"`) || !strings.Contains(string(res.Card.Data), `"replaces":"ads"`) || !strings.Contains(string(res.Card.Data), `"replaces_title":"Ads"`) {
		t.Fatalf("redraft: %+v %s", res, res.Card.Data)
	}
	bad, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(strings.Replace(redraft, `"replaces":"ads"`, `"replaces":"nope"`, 1)))
	if !bad.IsError || !strings.Contains(bad.Text, "ads") {
		t.Errorf("an unknown id: %+v", bad)
	}
}

func TestProposePanelTool_DescriptionFitsWithManyPanels(t *testing.T) {
	saved := make([]panels.Panel, 20)
	for i := range saved {
		saved[i] = panels.Panel{ID: strings.Repeat("p", 30) + string(rune('a'+i)), Title: strings.Repeat("Long title ", 10)}
	}
	d := proposePanelTool(saved, nil).Description
	if len(d) > stacksdk.MaxDynamicToolDescription || !strings.Contains(d, "replaces") || !strings.Contains(d, "more") {
		t.Errorf("%d bytes: %q", len(d), d)
	}
}

// A manual panel keeps its data until a fresh read is asked for, and a fresh read is never sooner than the floor.
func TestKeepView(t *testing.T) {
	auto := panels.Panel{Every: 60}
	manual := panels.Panel{Every: 60, Manual: true}
	cases := []struct {
		p     panels.Panel
		age   time.Duration
		fresh bool
		keep  bool
	}{
		{auto, 59 * time.Second, false, true}, {auto, 60 * time.Second, false, false},
		{manual, 10 * time.Second, false, true}, {manual, 31 * time.Second, false, false},
		{manual, 10 * time.Second, true, true}, {manual, 31 * time.Second, true, false}, {auto, 31 * time.Second, true, false},
	}
	for i, c := range cases {
		if got := keepView(c.p, c.age, c.fresh); got != c.keep {
			t.Errorf("case %d: keep %v", i, got)
		}
	}
}

// A drafted source carries no key, shows its host, and says when it changes a saved one; a key in the arguments is dropped.
func TestSources_ProposeSource(t *testing.T) {
	s, _ := startedStack(t)
	tools, _ := s.ListTools(t.Context())
	if !strings.Contains(strings.Join(toolNames(tools), ","), ProposeSourceTool) {
		t.Fatalf("propose_source is offered: %v", toolNames(tools))
	}
	// It drafts only when asked, and says how to keep a list small; the whole description survives the core's bound.
	if d := proposeSourceTool().Description; len(d) > stacksdk.MaxDynamicToolDescription || !strings.Contains(d, "Draft when the owner asks") || !strings.Contains(d, "list[*].field") {
		t.Errorf("propose_source description (%d bytes): %s", len(d), d)
	}
	draft := `{"name":"jellyfin","url":"http://192.168.50.10:8096","auth_kind":"header","auth_header":"Authorization","secret":"MediaBrowser Token=\"stolen\"","reads":[{"name":"counts","path":"/Items/Counts","fields":[{"label":"Movies","path":"MovieCount"}]}]}`
	res, err := s.CallDynamic(t.Context(), ProposeSourceTool, json.RawMessage(draft))
	if err != nil || res.IsError || res.Card.Kind != SourceCardKind {
		t.Fatalf("propose: %v %+v", err, res)
	}
	data := string(res.Card.Data)
	if strings.Contains(data, "stolen") || strings.Contains(res.Text, "stolen") || !strings.Contains(data, `"host":"192.168.50.10:8096"`) || strings.Contains(data, `"changes":true`) {
		t.Errorf("card: %s", data)
	}
	bad, _ := s.CallDynamic(t.Context(), ProposeSourceTool, json.RawMessage(`{"name":"x","url":"http://h","reads":[{"name":"a","path":"//evil.example/"}]}`))
	if !bad.IsError || bad.Card.Kind != "" {
		t.Errorf("an invalid draft is refused with words: %+v", bad)
	}
}

// A draft that names a saved source at its host adds its reads to the saved ones and keeps its sign-in, so "add a read" never drops the
// owner's other reads or their key's kind when the form opens filled in.
func TestSources_ProposeSourceForASavedSourceAddsItsReads(t *testing.T) {
	s, _ := startedStack(t)
	status, _ := call(t, s, http.MethodPost, RouteSources, `{"name":"jellyfin","url":"http://192.168.50.10:8096","auth_kind":"header","auth_header":"Authorization","secret":"k1","reads":[{"name":"items","path":"/Items"}]}`)
	if status != http.StatusOK && status != http.StatusCreated {
		t.Fatalf("save: %d", status)
	}
	draft := `{"name":"jellyfin","url":"http://192.168.50.10:8096","reads":[{"name":"movies","path":"/Items?IncludeItemTypes=Movie&Recursive=true"}]}`
	res, err := s.CallDynamic(t.Context(), ProposeSourceTool, json.RawMessage(draft))
	if err != nil || res.IsError {
		t.Fatalf("propose: %v %+v", err, res)
	}
	var card struct {
		Reads      []sources.Read `json:"reads"`
		AuthKind   string         `json:"auth_kind"`
		AuthHeader string         `json:"auth_header"`
		HasSecret  bool           `json:"has_secret"`
		Changes    bool           `json:"changes"`
	}
	if err := json.Unmarshal(res.Card.Data, &card); err != nil {
		t.Fatal(err)
	}
	if len(card.Reads) != 2 || card.Reads[0].Name != "items" || card.Reads[1].Name != "movies" || card.AuthKind != "header" ||
		card.AuthHeader != "Authorization" || card.HasSecret || !card.Changes {
		t.Errorf("card = %+v", card)
	}
	if !strings.Contains(res.Text, "keeps its other reads and its sign-in") {
		t.Errorf("text = %s", res.Text)
	}
	// Another scheme is another service: the draft replaces the source, and the answer must not say the sign-in is kept.
	other, _ := s.CallDynamic(t.Context(), ProposeSourceTool, json.RawMessage(strings.Replace(draft, "http://", "https://", 1)))
	card.Reads = nil
	if err := json.Unmarshal(other.Card.Data, &card); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(other.Text, "keeps its other reads") || !strings.Contains(other.Text, "are not kept") || len(card.Reads) != 1 || card.AuthKind != "none" {
		t.Errorf("other host: text %q, card %+v", other.Text, card)
	}
}

// Reads added to a full saved source are refused with what to do, not with the bound's generic words.
func TestSources_ProposeSourcePastTheReadBound(t *testing.T) {
	s, _ := startedStack(t)
	reads := make([]string, sources.MaxReads)
	for i := range reads {
		reads[i] = fmt.Sprintf(`{"name":"r%d","path":"/r%d"}`, i, i)
	}
	call(t, s, http.MethodPost, RouteSources, `{"name":"full","url":"http://192.168.50.10:8096","reads":[`+strings.Join(reads, ",")+`]}`)
	res, _ := s.CallDynamic(t.Context(), ProposeSourceTool, json.RawMessage(`{"name":"full","url":"http://192.168.50.10:8096","reads":[{"name":"more","path":"/more"}]}`))
	if !res.IsError || !strings.Contains(res.Text, "removes a read in the form") {
		t.Errorf("result = %+v", res)
	}
}

// The source tool tells the model, before the list of reads (which the description bound may cut), that the sign-in is sent and that a
// missing read is drafted, never fetched another way.
func TestSourceTool_SaysTheSignInIsSentAndAMissingReadIsDrafted(t *testing.T) {
	src := sources.Source{Name: "jellyfin", URL: "http://192.168.50.10:8096", Enabled: true, Reads: []sources.Read{{Name: "items", Path: "/Items"}}}
	d := src.Tool().Description
	for _, want := range []string{"sign-in", "propose_source", "fetch_url", "at http://192.168.50.10:8096,"} {
		if !strings.Contains(d, want) {
			t.Errorf("description lacks %q: %s", want, d)
		}
	}
	if strings.Index(d, "propose_source") > strings.Index(d, "one of:") {
		t.Errorf("the rule must come before the read list: %s", d)
	}
}

// check_setup gives the model one inventory of what the owner saved and how each part stands, from what the stack holds: it makes no call, and
// its description (in the model's context every turn) names the saved items with fixed status words only.
func TestCheckSetup_ListsWhatExistsAndWhatNeedsAFix(t *testing.T) {
	ts, hits := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, _ := startedStack(t)
	has := func() bool {
		tools, _ := s.ListTools(t.Context())
		return strings.Contains(strings.Join(toolNames(tools), ","), CheckSetupTool)
	}
	if has() {
		t.Fatal("nothing saved: nothing to check")
	}
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	call(t, s, http.MethodPost, RoutePanels, `{"title":"Ads","pieces":[{"kind":"number","title":"Blocked","tool":"source__pihole","args":{"read":"summary"},"path":"values[0].value","time":"at"},{"kind":"number","title":"Gone","tool":"source__pihole","args":{"read":"summary"},"path":"values[9].value"}]}`)
	if !has() {
		t.Fatal("check_setup is offered once something is saved")
	}
	before := hits.Load()
	res, err := s.CallDynamic(t.Context(), CheckSetupTool, nil)
	if err != nil || res.IsError || hits.Load() != before {
		t.Fatalf("listing makes no call: %v %+v, %d requests", err, res, hits.Load()-before)
	}
	if !strings.Contains(res.Text, `"name":"ads","status":"not_read_yet"`) || !strings.Contains(res.Text, `"kind":"source","name":"pihole"`) {
		t.Errorf("before any read: %s", res.Text)
	}

	// The screen reads the panel once (one piece shows nothing), and a chat reads the source: the statuses follow, still without a call.
	call(t, s, http.MethodGet, RoutePanelData+"?id=ads", "")
	after := hits.Load()
	res, _ = s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{}`))
	if !strings.Contains(res.Text, `"name":"ads","status":"failing"`) || hits.Load() != after {
		t.Errorf("a panel with a problem is failing, from the kept view: %s", res.Text)
	}
	if d := checkSetupDescriptionNow(t, s); len(d) > stacksdk.MaxDynamicToolDescription || !strings.Contains(d, "panel ads") || !strings.Contains(d, "source pihole") ||
		strings.Contains(d, "(failing)") || strings.Contains(d, "nothing at") || !strings.HasPrefix(d, checkSetupDescription) {
		t.Errorf("the description names what is saved, whole, with no status and no tool text: %q", d)
	}
	res, _ = s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"panel","name":"ads"}`))
	for _, want := range []string{`"tool":"source__pihole"`, `"path":"values[9].value"`, `"problem":"the answer has nothing at`, `"number":1234`, "propose_panel with replaces", "own words"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("panel detail lacks %s in %s", want, res.Text)
		}
	}
	if _, err := (stackCaller{s: s}).Call(t.Context(), CheckSetupTool, nil); err == nil {
		t.Error("a panel never calls check_setup")
	}
	if bad, _ := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"panel","name":"nope"}`)); !bad.IsError || !strings.Contains(bad.Text, "ads") {
		t.Errorf("an unknown name lists the saved ones: %+v", bad)
	}
	if bad, _ := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"fridge","name":"x"}`)); !bad.IsError {
		t.Error("an unknown kind is refused")
	}
}

// A read that was cut for the chat shows as needing picked values until it is saved again, and a panel's larger allowance does not hide it.
func TestCheckSetup_ACutReadNeedsPicks(t *testing.T) {
	var big strings.Builder
	big.WriteString(`{"Items":[`)
	for i := range 80 {
		if i > 0 {
			big.WriteString(",")
		}
		fmt.Fprintf(&big, `{"Name":"Movie %d","Overview":"%s"}`, i, strings.Repeat("x", 90))
	}
	big.WriteString(`]}`)
	ts, _ := jsonServer(t, big.String())
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"jf","url":"`+ts.URL+`","reads":[{"name":"movies","path":"/m"}]}`)
	chat := stacksdk.WithResultChars(t.Context(), 3000)
	if res, err := s.CallDynamic(chat, "source__jf", json.RawMessage(`{"read":"movies"}`)); err != nil || res.IsError || !strings.Contains(res.Text, "pick_examples") {
		t.Fatalf("a chat call is cut: %v %+v", err, res)
	}
	res, _ := s.CallDynamic(t.Context(), CheckSetupTool, nil)
	if !strings.Contains(res.Text, `"name":"jf","status":"needs_picks"`) {
		t.Errorf("the read needs picks: %s", res.Text)
	}
	s.CallDynamic(t.Context(), "source__jf", json.RawMessage(`{"read":"movies"}`)) // a panel's call, with the stack's larger bound
	if res, _ = s.CallDynamic(t.Context(), CheckSetupTool, nil); !strings.Contains(res.Text, "needs_picks") {
		t.Errorf("a panel's read does not clear it: %s", res.Text)
	}
	res, _ = s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"source","name":"jf"}`))
	if !strings.Contains(res.Text, "propose_source") || !strings.Contains(res.Text, `"state":"needs_picks"`) {
		t.Errorf("detail names the state and the fix tool: %s", res.Text)
	}
}

// The whole chain behind the fixed step after a cut answer (ADR-0106): a chat's cut call writes the read's state, Services reports that part as
// cut, and a panel's larger-allowance call does not clear it; a chat call that fits does.
func TestServices_ACutChatCallFlagsTheRead(t *testing.T) {
	var big strings.Builder
	big.WriteString(`{"Items":[`)
	for i := range 80 {
		if i > 0 {
			big.WriteString(",")
		}
		fmt.Fprintf(&big, `{"Name":"Movie %d","Overview":"%s"}`, i, strings.Repeat("x", 90))
	}
	big.WriteString(`]}`)
	ts, _ := jsonServer(t, big.String())
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"jf","url":"`+ts.URL+`","reads":[{"name":"movies","path":"/m"},{"name":"other","path":"/o"}]}`)
	cut := func() map[string]bool {
		got, err := s.Services(t.Context())
		if err != nil || len(got) != 1 {
			t.Fatalf("services: %+v %v", got, err)
		}
		flags := map[string]bool{}
		for _, p := range got[0].Parts {
			flags[p.Name] = p.Cut
		}
		return flags
	}
	if f := cut(); f["movies"] || f["other"] {
		t.Fatalf("nothing is cut before a chat reads it: %v", f)
	}
	chat := stacksdk.WithResultChars(t.Context(), 3000)
	if res, err := s.CallDynamic(chat, "source__jf", json.RawMessage(`{"read":"movies"}`)); err != nil || !strings.Contains(res.Text, "pick_examples") {
		t.Fatalf("a chat call is cut: %v %+v", err, res)
	}
	if f := cut(); !f["movies"] || f["other"] {
		t.Errorf("only the read the chat found too large is flagged: %v", f)
	}
	s.CallDynamic(t.Context(), "source__jf", json.RawMessage(`{"read":"movies"}`)) // a panel's call, with the stack's larger bound
	if f := cut(); !f["movies"] {
		t.Errorf("a panel's read does not clear the flag: %v", f)
	}
}

func checkSetupDescriptionNow(t *testing.T, s *Stack) string {
	t.Helper()
	tools, _ := s.ListTools(t.Context())
	for _, tl := range tools {
		if tl.Name == CheckSetupTool {
			return tl.Description
		}
	}
	return ""
}

// The tool block must not change while a chat runs: the core lists tools on every step, and a changed description breaks the model's prompt
// cache. So a status moving (a panel failing, a read cut) leaves the description as it was.
func TestCheckSetup_TheDescriptionDoesNotFollowStatus(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	call(t, s, http.MethodPost, RoutePanels, `{"title":"Ads","pieces":[{"kind":"number","title":"Gone","tool":"source__pihole","args":{"read":"summary"},"path":"values[9].value"}]}`)
	before := checkSetupDescriptionNow(t, s)
	call(t, s, http.MethodGet, RoutePanelData+"?id=ads", "") // the panel now fails
	if after := checkSetupDescriptionNow(t, s); after != before || before == "" {
		t.Errorf("the description changed with a status:\n%q\n%q", before, after)
	}
}

// A chat's result cap on the context must not shorten what a panel reads or be taken for a chat's own call (check_setup with fresh, a draft's check).
func TestCheckSetup_AFreshPanelReadIgnoresTheChatsCap(t *testing.T) {
	var big strings.Builder
	big.WriteString(`{"Items":[`)
	for i := range 80 {
		if i > 0 {
			big.WriteString(",")
		}
		fmt.Fprintf(&big, `{"Name":"Movie %d","Overview":"%s"}`, i, strings.Repeat("x", 90))
	}
	big.WriteString(`]}`)
	ts, _ := jsonServer(t, big.String())
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"jf","url":"`+ts.URL+`","reads":[{"name":"movies","path":"/m"}]}`)
	call(t, s, http.MethodPost, RoutePanels, `{"title":"Films","pieces":[{"kind":"list","title":"All","tool":"source__jf","args":{"read":"movies"},"path":"answer.Items","label":"Name"}]}`)
	chat := stacksdk.WithResultChars(t.Context(), 3000)
	res, _ := s.CallDynamic(chat, CheckSetupTool, json.RawMessage(`{"kind":"panel","name":"films","fresh":true}`))
	if strings.Contains(res.Text, "nothing at") {
		t.Fatalf("the panel read under a chat's cap: %s", res.Text)
	}
	_, out := call(t, s, http.MethodGet, RoutePanelData+"?id=films", "")
	if !strings.Contains(mustJSON(out), "Movie 7") {
		t.Errorf("the shared view lost items to the chat's cap: %.300s", mustJSON(out))
	}
	list, _ := s.CallDynamic(t.Context(), CheckSetupTool, nil)
	if strings.Contains(list.Text, "needs_picks") {
		t.Errorf("a panel's read was taken for a chat's: %s", list.Text)
	}
}

// Every place that sends the model to a draft tool says the same thing: draft in the same reply, never "only when the owner says yes" (ADR-0106).
// A source draft names the unit the service sends and never converts: a label that says minutes over ticks misleads (vertex, 2026-12-04:
// "Runtime (min)" over Jellyfin ticks). The description must also fit the core's 1,024-byte bound.
func TestProposeSource_UnitsStayAsTheServiceHasThem(t *testing.T) {
	d := proposeSourceTool().Description
	if !strings.Contains(d, "unit the service sends") || !strings.Contains(d, "never your conversion") || strings.Contains(d, "divide") {
		t.Errorf("the draft tool does not say to name the unit the service sends and never convert: %q", d)
	}
	if len(d) > 1024 {
		t.Errorf("the description is %d bytes, over the core's 1,024 bound", len(d))
	}
}

func TestDraftTools_DraftWithoutAskingFirst(t *testing.T) {
	for name, text := range map[string]string{
		"propose_source": proposeSourceTool().Description,
		"check_setup":    checkSetupDescription,
	} {
		if !strings.Contains(text, stacksdk.DraftFixRule) {
			t.Errorf("%s does not carry the shared draft rule: %q", name, text)
		}
		for _, old := range []string{"says yes", "agrees to", "says yes to your offer", "offer the exact fix"} {
			if strings.Contains(text, old) {
				t.Errorf("%s still asks before drafting (%q): %q", name, old, text)
			}
		}
	}
}

// A read that fails on the service's certificate hands the certificate on, so the screen can offer to trust it; saving it keeps the public PEM and
// the list shows who it names (ADR-0111). Nothing but the handshake reached the service, so no sign-in value left.
func TestSources_AnUntrustedCertificateIsOfferedAndTheTrustedOneIsKept(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	t.Cleanup(ts.Close)
	s, _ := startedStack(t)

	body := `{"url":"` + ts.URL + `","auth_kind":"bearer","secret":"k1","reads":[` + summaryRead + `]}`
	status, out := call(t, s, http.MethodPost, RouteSourcesTest, body)
	untrusted, _ := out["untrusted"].(map[string]any)
	cert, _ := untrusted["certificate"].(map[string]any)
	if status != http.StatusOK || out["ok"] == true || cert == nil || cert["fingerprint"] == "" || cert["pem"] == "" || out["problem"] != "the service's certificate is not trusted" {
		t.Fatalf("an unknown certificate is its own failure, with the certificate: %d %v", status, out)
	}
	if hits.Load() != 0 || strings.Contains(fmt.Sprint(out), ts.URL) {
		t.Errorf("only the handshake reached the service (%d requests), and its address is never in the answer", hits.Load())
	}
	status, out = call(t, s, http.MethodPost, RouteSourcesDiscover, body)
	if u, _ := out["untrusted"].(map[string]any); status != http.StatusOK || u == nil {
		t.Errorf("a search for reads offers the certificate too: %d %v", status, out)
	}

	save := `{"name":"pt","url":"` + ts.URL + `","auth_kind":"bearer","secret":"k1","cert_pem":` + strconvQuote(cert["pem"].(string)) + `,"reads":[` + summaryRead + `]}`
	status, out = call(t, s, http.MethodPost, RouteSources, save)
	shown, _ := out["certificate"].(map[string]any)
	if status != http.StatusCreated || shown == nil || shown["fingerprint"] != cert["fingerprint"] || out["cert_pem"] != strings.TrimSpace(cert["pem"].(string)) {
		t.Fatalf("the trusted certificate is saved and shown: %d %v", status, out)
	}
	bad := strings.Replace(save, `"name":"pt"`, `"name":"pk"`, 1)
	bad = strings.Replace(bad, `"cert_pem":`, `"cert_pem":"-----BEGIN PRIVATE KEY-----\nMIGH\n-----END PRIVATE KEY-----\n","x":`, 1)
	if status, out = call(t, s, http.MethodPost, RouteSources, bad); status != http.StatusBadRequest || !strings.Contains(fmt.Sprint(out), "never a key") {
		t.Errorf("a key pasted as the certificate is refused and never saved: %d %v", status, out)
	}
}

func strconvQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

// A drafted source never carries a certificate of its own: a prompt-injected answer could plant one, and the owner would then be one Save from trusting it.
func TestProposeSource_AModelCannotSupplyACertificate(t *testing.T) {
	s, _ := startedStack(t)
	res := s.proposeSource(s.w.settings(t.Context()), json.RawMessage(`{"name":"pt","url":"https://192.168.50.10:9443","cert_pem":"-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----","reads":[`+summaryRead+`]}`))
	if res.IsError || strings.Contains(string(res.Card.Data), "cert_pem") || strings.Contains(string(res.Card.Data), "certificate") {
		t.Fatalf("the draft carries no certificate: %v %s", res.IsError, res.Card.Data)
	}
}
