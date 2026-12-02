package app

import (
	"context"
	"errors"
	"net"
	"testing"

	"llm-proxy/internal/core/lockdown"
)

// While lock down is on the Agents stack reaches nothing: no MCP server, no HTTP source, and so no panel refresh or preview. The dial is the one
// place every one of them goes through.
func TestRefuseWhileLockedDown_TheAgentsStackDialsNothing(t *testing.T) {
	locked := true
	dialled := 0
	dial := refuseWhileLockedDown(func(context.Context, string, string) (net.Conn, error) {
		dialled++
		return nil, errors.New("dialled")
	}, func() bool { return locked })
	if _, err := dial(context.Background(), "tcp", "10.0.0.2:80"); !errors.Is(err, lockdown.ErrLockedDown) || dialled != 0 {
		t.Fatalf("locked: err %v, dialled %d", err, dialled)
	}
	locked = false
	if _, err := dial(context.Background(), "tcp", "10.0.0.2:80"); err == nil || err.Error() != "dialled" || dialled != 1 {
		t.Fatalf("open: err %v, dialled %d", err, dialled)
	}
}
