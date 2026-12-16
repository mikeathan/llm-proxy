package app

import (
	"encoding/json"
	"reflect"
	"testing"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/agents/valuewatch"
	"llm-proxy/models"
)

// The Agents stack saves its sources and panels through the core's AgentsConfig. A field the stack has and the core's copy lacks would be
// dropped on the next save, so every field of both goes through the core's shape and back unchanged.
func TestAgentsSettings_SourcesAndPanelsRoundTripThroughTheCore(t *testing.T) {
	doc := map[string]any{
		"sources_off": true,
		"mcp_servers": []mcpclient.Server{{
			Name: "nh", URL: "http://192.168.50.241/api/mcp", Enabled: true, Trust: mcpclient.TrustAsk,
			Auth: mcpclient.Auth{Kind: mcpclient.AuthBasic, Sealed: "sealed"}, CACert: "/etc/ca.pem",
			CertPEM:       "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n",
			DisabledTools: []string{"rm"}, PanelTools: []string{"query_device"},
		}},
		"panels_off":    true,
		"value_watches": []valuewatch.Watch{{ID: "disk", Label: "Disk used", Source: "pihole", Read: "summary", Field: "Blocked", Op: valuewatch.OpAbove, Value: 80.5, Every: 600, Enabled: true}},
		"http_sources": []sources.Source{{
			Name: "pihole", About: "Ad blocking", URL: "http://192.168.50.2", Enabled: true,
			Auth:    mcpclient.Auth{Kind: mcpclient.AuthHeader, Header: "X-Api-Key", Sealed: "sealed"},
			CertPEM: "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n",
			Reads: []sources.Read{{Name: "summary", Path: "/api?x=1", About: "today", Fields: []sources.Field{{Label: "Blocked", Path: "a.b[0]", Unit: "q"}}},
				{Name: "detail", From: "summary", Path: "/api/{Blocked}"}},
		}, {
			Name: "router", URL: "http://192.168.1.1", Enabled: true, Auth: mcpclient.Auth{Kind: mcpclient.AuthBasic, Sealed: "sealed"},
			Reads: []sources.Read{{Name: "status", Path: "/api/status"}},
		}, {
			Name: "plex", URL: "http://192.168.1.3:32400", Enabled: true, Auth: mcpclient.Auth{Kind: mcpclient.AuthQuery, Header: "X-Plex-Token", Sealed: "sealed"},
			Reads: []sources.Read{{Name: "series", Method: "POST", Path: "/graphql", Body: `{"query":"{ series { title } }"}`}},
		}, {
			Name: "garmin", URL: "https://personal.connectapi.garmin.com", Enabled: true, Every: 900, PanelsOnly: true, Category: "health",
			Auth:  mcpclient.Auth{Kind: mcpclient.AuthExchange, TokenPath: "/token", Scheme: "ApiKey", Sealed: "sealed"},
			Reads: []sources.Read{{Name: "today", Path: "/daily?date={date:today}"}},
		}},
		"panels": []panels.Panel{{
			ID: "garden", Title: "Garden", Every: 60, Manual: true, Pieces: []panels.Piece{{
				Kind: panels.KindTable, Title: "All", Tool: "mcp__nh__query", Args: json.RawMessage(`{"a":1,"b":["x"]}`),
				Path: "data", Unit: "u", Good: []string{"ok"}, Label: "l", Value: "v", X: "x", Time: "t",
				Columns: []panels.Column{{Label: "Metric", Path: "expose", Unit: "c"}},
			}},
			Actions: []panels.Action{{Label: "Restart", Tool: "mcp__nh__restart", Args: json.RawMessage(`{"target":"plug"}`),
				Inputs: []panels.Input{{Name: "delay", Label: "Delay", Kind: panels.InputNumber}}}},
		}},
	}
	in, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var core models.AgentsConfig
	if err := json.Unmarshal(in, &core); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(core)
	if err != nil {
		t.Fatal(err)
	}
	type stackSide struct {
		SourcesOff bool               `json:"sources_off"`
		MCPServers []mcpclient.Server `json:"mcp_servers"`
		PanelsOff  bool               `json:"panels_off"`
		Sources    []sources.Source   `json:"http_sources"`
		Panels     []panels.Panel     `json:"panels"`
		Watches    []valuewatch.Watch `json:"value_watches"`
	}
	var want, got stackSide
	if err := json.Unmarshal(in, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lost in the core's copy:\n got %+v\nwant %+v", got, want)
	}
	// The round trip proves only the fields the fixture sets: a field added to a source or its sign-in must be set here too, or a save drops
	// it unseen (the exchange sign-in's token path, the floor and panels-only were lost that way).
	auths := make([]mcpclient.Auth, 0, len(want.Sources))
	for _, src := range want.Sources {
		auths = append(auths, src.Auth)
	}
	assertEveryFieldSet(t, want.Sources)
	assertEveryFieldSet(t, auths)
}

// assertEveryFieldSet fails for each field of T that no item of the list sets.
func assertEveryFieldSet[T any](t *testing.T, list []T) {
	t.Helper()
	typ := reflect.TypeFor[T]()
	for i := range typ.NumField() {
		set := false
		for _, it := range list {
			if !reflect.ValueOf(it).Field(i).IsZero() {
				set = true
				break
			}
		}
		if !set {
			t.Errorf("no fixture sets %s.%s: add it so the round trip covers it", typ.Name(), typ.Field(i).Name)
		}
	}
}
