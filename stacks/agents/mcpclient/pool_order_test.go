package mcpclient

import (
	"slices"
	"testing"
)

// readyPool builds a pool whose servers are already ready with the given tools, inserted in the given order. It touches no network.
func readyPool(order []string, tools map[string][]ToolInfo) *Pool {
	p := NewPool(nil, nil, nil, fastTiming())
	for _, name := range order {
		c := newConn(entry(name, "http://unused.invalid"), nil, nil, nil, fastTiming())
		c.state = State{Status: StatusReady, Tools: tools[name]}
		p.conns[name] = c
	}
	return p
}

func toolNames(p *Pool) []string {
	var names []string
	for _, tl := range p.Tools() {
		names = append(names, tl.Name)
	}
	return names
}

// The tool list is the front of every request a model server caches, so what the pool offers must be a function of the
// servers and their tools alone: the same whatever order the servers were added in and whatever order a server listed its
// tools in on this connection (a server that builds its list from a map answers in a different order each time).
func TestPool_ToolsAreOfferedInOneOrderWhateverOrderTheyArrivedIn(t *testing.T) {
	a := []ToolInfo{{Name: "alpha"}, {Name: "beta"}, {Name: "gamma"}}
	reversed := []ToolInfo{{Name: "gamma"}, {Name: "alpha"}, {Name: "beta"}}
	b := []ToolInfo{{Name: "list"}, {Name: "query"}}

	first := toolNames(readyPool([]string{"files", "devices"}, map[string][]ToolInfo{"files": a, "devices": b}))
	second := toolNames(readyPool([]string{"devices", "files"}, map[string][]ToolInfo{"files": reversed, "devices": {b[1], b[0]}}))

	if !slices.Equal(first, second) {
		t.Errorf("the offered tools changed with the order they arrived in:\n first  %v\n second %v", first, second)
	}
	want := []string{"mcp__devices__list", "mcp__devices__query", "mcp__files__alpha", "mcp__files__beta", "mcp__files__gamma"}
	if !slices.Equal(first, want) {
		t.Errorf("tools are offered by server name, then tool name:\n got  %v\n want %v", first, want)
	}
}
