package daemon

import (
	"context"
	"testing"
	"time"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/mcp"
)

// A manager "/reset-mcp" has replaced tells no client anything: what it
// reports is about servers that are stopped, and a client showed it until
// the next change, which a healthy new manager may never make. The
// current manager's reports go out, each with the state it holds when
// sent. Found by codex, consulted on the fourth v0.184.0 review: the
// callback was read before Close and run after it.
func TestOnlyTheCurrentMCPManagersStatusReachesClients(t *testing.T) {
	d := newTestDaemon(t, "http://127.0.0.1:1")
	ctx := context.Background()
	broken := func(name string) *mcp.Manager {
		m, _, _ := mcp.Connect(ctx, map[string]config.MCPServerConfig{
			name: {Command: "definitely-not-a-real-command-localcode-test"},
		}, "", nil)
		t.Cleanup(m.Close)
		return m
	}
	old, current := broken("old"), broken("current")
	d.SwapMCP(old)
	d.SwapMCP(current)

	announced, unsub := d.daemonEvents.subscribe()
	defer unsub()
	d.forwardMCPStatus(old)
	d.forwardMCPStatus(current)

	select {
	case ev := <-announced:
		if ev.Type != events.TypeMCPStatus {
			t.Fatalf("got %s, want an MCP status", ev.Type)
		}
		servers, _ := ev.Data["servers"].([]mcp.ServerState)
		if len(servers) != 1 || servers[0].Name != "current" {
			t.Errorf("clients were told %+v, want the current manager's one server", ev.Data["servers"])
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the current manager's status never went out")
	}
	select {
	case ev := <-announced:
		t.Errorf("a second report went out: %+v", ev.Data)
	case <-time.After(100 * time.Millisecond):
	}

	// With no manager at all (a reset that left none configured), the
	// replaced one is still silent.
	d.SwapMCP(nil)
	d.forwardMCPStatus(current)
	select {
	case ev := <-announced:
		t.Errorf("a replaced manager reported after the reset left none: %+v", ev.Data)
	case <-time.After(100 * time.Millisecond):
	}
}
