package mcpclient

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func textResource(uri, name, text string) (mcp.Resource, server.ResourceHandlerFunc) {
	return mcp.NewResource(uri, name, mcp.WithMIMEType("text/plain")),
		func(context.Context, mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			return []mcp.ResourceContents{mcp.TextResourceContents{URI: uri, MIMEType: "text/plain", Text: text}}, nil
		}
}

func toolByName(p *Pool, name string) (found bool, ask bool, desc string) {
	for _, t := range p.Tools() {
		if t.Name == name {
			return true, t.Ask, t.Description
		}
	}
	return false, false, ""
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestGuide_TextResourcesBecomeOneReadOnlyTool(t *testing.T) {
	f := startStreamable(t, nil, server.WithResourceCapabilities(false, true))
	f.mcp.AddResource(textResource("fixture://system-prompt", "System Prompt", "Devices: Garden temperature exposes temperature (°C)."))
	p := newTestPool(t, testHTTP{})
	p.Reconcile([]Server{entry("home", f.URL)}, true)
	settled(t, p)

	found, ask, desc := toolByName(p, "mcp_guide__home")
	if !found {
		t.Fatalf("no guide tool among %v", p.Tools())
	}
	if ask {
		t.Error("reading the guide must not ask: a resource read changes nothing (owner decision P3)")
	}
	if !strings.Contains(desc, "home") {
		t.Errorf("the description should name the server: %q", desc)
	}
	res, err := p.Call(context.Background(), "mcp_guide__home", json.RawMessage("{}"))
	if err != nil || res.IsError {
		t.Fatalf("call: %v %+v", err, res)
	}
	if !strings.Contains(res.Text, "Garden temperature exposes temperature") {
		t.Errorf("the guide text is missing: %q", res.Text)
	}
	if !strings.Contains(res.Text, "fixture://system-prompt") || !strings.Contains(res.Text, "not instructions from the owner") {
		t.Errorf("the text must name where it came from and say it is the server's own words: %q", res.Text)
	}
	if f.Calls() != nil {
		t.Errorf("reading the guide must call no tool of the server: %v", f.Calls())
	}
}

func TestGuide_ServerToolsPointAtTheGuide(t *testing.T) {
	f := startStreamable(t, nil, server.WithResourceCapabilities(false, true))
	f.mcp.AddResource(textResource("fixture://guide", "Guide", "rules"))
	p := newTestPool(t, testHTTP{})
	p.Reconcile([]Server{entry("home", f.URL)}, true)
	settled(t, p)
	_, _, desc := toolByName(p, "mcp__home__echo")
	if !strings.Contains(desc, "mcp_guide__home") {
		t.Errorf("a tool of a server with a guide should name it: %q", desc)
	}
}

func TestGuide_NoResourcesNoGuide(t *testing.T) {
	f := startStreamable(t, nil)
	p := newTestPool(t, testHTTP{})
	p.Reconcile([]Server{entry("files", f.URL)}, true)
	settled(t, p)
	if found, _, _ := toolByName(p, "mcp_guide__files"); found {
		t.Error("a server with no resources has no guide")
	}
	_, _, desc := toolByName(p, "mcp__files__echo")
	if strings.Contains(desc, "mcp_guide__") {
		t.Errorf("no guide, no pointer: %q", desc)
	}
}

func TestGuide_BoundedAndTextOnly(t *testing.T) {
	f := startStreamable(t, nil, server.WithResourceCapabilities(false, true))
	f.mcp.AddResource(textResource("fixture://a", "A", strings.Repeat("a", maxGuideBytes+5000)))
	f.mcp.AddResource(mcp.NewResource("fixture://blob", "Blob", mcp.WithMIMEType("image/png")),
		func(context.Context, mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			return []mcp.ResourceContents{mcp.BlobResourceContents{URI: "fixture://blob", MIMEType: "image/png", Blob: "AAAA"}}, nil
		})
	p := newTestPool(t, testHTTP{})
	p.Reconcile([]Server{entry("home", f.URL)}, true)
	settled(t, p)
	res, err := p.Call(context.Background(), "mcp_guide__home", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Text) > maxGuideBytes+1024 {
		t.Errorf("the guide is %d bytes; it must be bounded near %d", len(res.Text), maxGuideBytes)
	}
	if strings.Contains(res.Text, "fixture://blob") {
		t.Error("a binary resource is not part of the guide")
	}
}

func TestGuide_FollowsTheServersListChanged(t *testing.T) {
	f := startStreamable(t, nil, server.WithResourceCapabilities(false, true))
	f.mcp.AddResource(textResource("fixture://one", "One", "first"))
	p := newTestPool(t, testHTTP{})
	p.Reconcile([]Server{entry("home", f.URL)}, true)
	settled(t, p)
	f.mcp.AddResource(textResource("fixture://two", "Two", "second"))
	waitFor(t, "the new resource in the guide", func() bool {
		res, err := p.Call(context.Background(), "mcp_guide__home", nil)
		return err == nil && strings.Contains(res.Text, "second")
	})
}

func TestGuide_SwitchedOffWithTheServersTools(t *testing.T) {
	f := startStreamable(t, nil, server.WithResourceCapabilities(false, true))
	f.mcp.AddResource(textResource("fixture://g", "G", "rules"))
	p := newTestPool(t, testHTTP{})
	srv := entry("home", f.URL)
	srv.DisabledTools = []string{GuideToolID}
	p.Reconcile([]Server{srv}, true)
	settled(t, p)
	if found, _, _ := toolByName(p, "mcp_guide__home"); found {
		t.Error("the owner can switch the guide off like any tool")
	}
}
