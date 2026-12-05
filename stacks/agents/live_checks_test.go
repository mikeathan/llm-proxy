package agents

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// The Tier A handoff (2026-12-02) listed three owner checks that no test ran against a stand-in service. Each is a test here, so the check does
// not wait for a visit to the real one: they cover the stack's behaviour (the service's own answers are the stand-in's).

const jellyfinMoviesPath = "/Items?IncludeItemTypes=Movie&Recursive=true&SortBy=SortName&EnableImages=false&EnableUserData=false"

// Check 17: "list all movies in jellyfin" when the source has no read for movies. The saved source says (before its reads) that a missing read is
// drafted and never fetched another way; the draft adds the read and keeps the others and the sign-in kind; saving it without typing a key keeps
// the sealed key; and the new read, with the path the handoff names, reaches the service with the key and picks the titles.
func TestLiveCheck17_AReadForMoviesIsDraftedAndKeepsTheSignIn(t *testing.T) {
	var gotQuery, gotPath atomic.Value
	var token atomic.Value
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token.Store(r.Header.Get("X-Emby-Token"))
		gotPath.Store(r.URL.Path)
		gotQuery.Store(r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/Items" {
			_, _ = w.Write([]byte(`{"Items":[{"Name":"Alien"},{"Name":"Brazil"}],"TotalRecordCount":2}`))
			return
		}
		_, _ = w.Write([]byte(`{"MovieCount":2,"SeriesCount":1}`))
	}))
	t.Cleanup(fake.Close)
	s, _ := startedStack(t)
	counts := `{"name":"counts","path":"/Items/Counts","fields":[{"label":"Movies","path":"MovieCount"}]}`
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"jellyfin","url":"`+fake.URL+`","auth_kind":"header","auth_header":"X-Emby-Token","secret":"k1","reads":[`+counts+`]}`); status != http.StatusCreated {
		t.Fatalf("save: %d %v", status, out)
	}

	tools, _ := s.ListTools(t.Context())
	var desc string
	for _, tl := range tools {
		if tl.Name == "source__jellyfin" {
			desc = tl.Description
		}
	}
	if !strings.Contains(desc, "propose_source") || !strings.Contains(desc, "Never reach this address another way, such as with fetch_url") || strings.Index(desc, "propose_source") > strings.Index(desc, "one of:") {
		t.Fatalf("the source tool must say to draft the missing read, never to fetch the address: %s", desc)
	}

	movies := `{"name":"movies","path":"` + jellyfinMoviesPath + `","fields":[{"label":"Title","path":"Items[*].Name"}]}`
	res, err := s.CallDynamic(t.Context(), ProposeSourceTool, json.RawMessage(`{"name":"jellyfin","url":"`+fake.URL+`","reads":[`+movies+`]}`))
	if err != nil || res.IsError {
		t.Fatalf("draft: %v %+v", err, res)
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
	if !card.Changes || len(card.Reads) != 2 || card.Reads[0].Name != "counts" || card.Reads[1].Name != "movies" || card.Reads[1].Path != jellyfinMoviesPath ||
		card.AuthKind != "header" || card.AuthHeader != "X-Emby-Token" || card.HasSecret || strings.Contains(string(res.Card.Data), "k1") {
		t.Fatalf("the card is a change to the saved source: the old read, the new one, the same sign-in, no key: %+v", card)
	}

	// "Set it up" opens the form with this content and the key box empty: saving it keeps the sealed key because the host is the same.
	body, _ := json.Marshal(map[string]any{"name": "jellyfin", "url": fake.URL, "auth_kind": card.AuthKind, "auth_header": card.AuthHeader, "reads": card.Reads})
	if status, out := call(t, s, http.MethodPut, RouteSources, string(body)); status != http.StatusOK || out["has_secret"] != true {
		t.Fatalf("saving the form with no key typed: %d %v", status, out)
	}
	_, out := call(t, s, http.MethodPost, RouteSourcesTest, string(body)[:len(body)-1]+`,"read":"movies"}`)
	if out["ok"] != true {
		t.Fatalf("test of the new read: %v", out)
	}
	read, err := s.CallDynamic(t.Context(), "source__jellyfin", json.RawMessage(`{"read":"movies"}`))
	if err != nil || read.IsError || !strings.Contains(read.Text, "Alien") || !strings.Contains(read.Text, "Brazil") {
		t.Fatalf("read: %v %+v", err, read)
	}
	if token.Load() != "k1" || gotPath.Load() != "/Items" {
		t.Errorf("the service saw token %v on %v", token.Load(), gotPath.Load())
	}
	q, _ := gotQuery.Load().(string)
	for _, want := range []string{"IncludeItemTypes=Movie", "Recursive=true", "SortBy=SortName", "EnableImages=false", "EnableUserData=false"} {
		if !strings.Contains(q, want) {
			t.Errorf("query %q lacks %s", q, want)
		}
	}
}

// Check 10 (example 32): a source on the GitHub API with one read for each repository's latest release and the value tag_name, then a panel of
// the versions. The stand-in answers like api.github.com (the same paths and the key names), including a 404 for a repository that has no release.
func TestLiveCheck10_AGitHubReleasesPanelShowsEachVersion(t *testing.T) {
	var needsUA atomic.Bool
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			needsUA.Store(true) // api.github.com refuses a request with none
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/jellyfin/jellyfin/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v10.9.11","name":"10.9.11","draft":false}`))
		case "/repos/immich-app/immich/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v1.118.2","name":"v1.118.2"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		}
	}))
	t.Cleanup(fake.Close)
	s, _ := startedStack(t)
	read := func(name, repo string) string {
		return `{"name":"` + name + `","path":"/repos/` + repo + `/releases/latest","fields":[{"label":"Version","path":"tag_name"}]}`
	}
	reads := strings.Join([]string{read("jellyfin", "jellyfin/jellyfin"), read("immich", "immich-app/immich"), read("ghost", "nobody/nothing")}, ",")
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"github","about":"Latest releases","url":"`+fake.URL+`","reads":[`+reads+`]}`); status != http.StatusCreated {
		t.Fatalf("save: %d %v", status, out)
	}
	_, out := call(t, s, http.MethodPost, RouteSourcesTest, `{"name":"github","url":"`+fake.URL+`","read":"jellyfin","reads":[`+reads+`]}`)
	if out["ok"] != true || !strings.Contains(out["sample"].(string), "v10.9.11") {
		t.Fatalf("test of one read: %v", out)
	}
	piece := func(title, readName string) string {
		return `{"kind":"text","title":"` + title + `","tool":"source__github","args":{"read":"` + readName + `"},"path":"values[0].value"}`
	}
	panel := `{"title":"Releases","pieces":[` + strings.Join([]string{piece("Jellyfin", "jellyfin"), piece("Immich", "immich"), piece("Ghost", "ghost")}, ",") + `]}`
	if status, out := call(t, s, http.MethodPost, RoutePanels, panel); status != http.StatusCreated {
		t.Fatalf("panel: %d %v", status, out)
	}
	_, view := call(t, s, http.MethodGet, RoutePanelData+"?id=releases", "")
	pieces, _ := view["pieces"].([]any)
	if len(pieces) != 3 {
		t.Fatalf("pieces: %v", view)
	}
	get := func(i int, key string) string { m, _ := pieces[i].(map[string]any); v, _ := m[key].(string); return v }
	if get(0, "value") != "v10.9.11" || get(1, "value") != "v1.118.2" {
		t.Errorf("the versions: %v", view)
	}
	if get(2, "value") != "" || !strings.Contains(get(2, "problem"), "404") {
		t.Errorf("a repository with no release shows its own problem and the others still draw: %v", pieces[2])
	}
	if needsUA.Load() {
		t.Error("api.github.com refuses a request without a User-Agent: every read must send one")
	}
}

// Check 14: pressing a panel button twice at once. The second press must say to wait and must not run the tool. A double click arrives as two
// requests together, so this presses from many goroutines: exactly one runs.
func TestLiveCheck14_ADoublePressRunsTheToolOnce(t *testing.T) {
	mcpTS := startMCPServer(t, "")
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteMCPServers, `{"name":"files","url":"`+mcpTS.URL+`/mcp"}`)
	waitFor(t, "the tool to be offered", func() bool { tools, _ := s.ListTools(t.Context()); return countMCP(tools) == 1 })
	src, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+src.URL+`","reads":[`+summaryRead+`]}`)
	piece := `{"kind":"number","title":"Blocked","tool":"source__pihole","args":{"read":"summary"},"path":"values[0].value"}`
	if status, out := call(t, s, http.MethodPost, RoutePanels, `{"title":"Ads","pieces":[`+piece+`],"actions":[{"label":"Say hi","tool":"mcp__files__echo","args":{"text":"hi"}}]}`); status != http.StatusCreated {
		t.Fatalf("panel: %d %v", status, out)
	}
	const presses = 8
	var ran, waited, other atomic.Int32
	var start, done sync.WaitGroup
	start.Add(1)
	for i := 0; i < presses; i++ {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			resp, err := s.Handle(t.Context(), stacksdk.Request{Method: http.MethodPost, Path: RoutePanelAction, Body: []byte(`{"id":"ads","action":0}`), ContentType: "application/json"})
			switch {
			case err != nil:
				other.Add(1)
			case resp.Status == http.StatusOK:
				ran.Add(1)
			case resp.Status == http.StatusTooManyRequests && strings.Contains(string(resp.Body), "wait"):
				waited.Add(1)
			default:
				other.Add(1)
			}
		}()
	}
	start.Done()
	done.Wait()
	if ran.Load() != 1 || waited.Load() != presses-1 || other.Load() != 0 {
		t.Fatalf("ran %d, told to wait %d, other %d: exactly one press runs and the rest say to wait", ran.Load(), waited.Load(), other.Load())
	}
	waitFor(t, "the one press to be recorded", func() bool { return strings.Count(string(h.files[File]), `"panel_action"`) >= 1 })
	if n := strings.Count(string(h.files[File]), `"panel_action"`); n != 1 {
		t.Errorf("the record holds %d presses, want 1", n)
	}
}
