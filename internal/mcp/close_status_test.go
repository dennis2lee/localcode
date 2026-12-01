package mcp

import (
	"context"
	"strings"
	"testing"

	"localcode/internal/config"
)

// A closed manager's servers read disconnected, "stopped": a status of
// connected or degraded is only for a server holding a session. Found in
// the fourth v0.184.0 review (muse).
func TestAClosedManagersServersReadStopped(t *testing.T) {
	bin := buildEchoServer(t)
	ctx := context.Background()
	m, tools, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Command: bin},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 || len(tools) != 1 {
		t.Fatalf("connect: %d tools, warnings %v", len(tools), warnings)
	}
	if got := m.States()[0]; got.Status != StatusConnected {
		t.Fatalf("before Close: %+v, want connected", got)
	}
	m.Close()
	m.mu.Lock()
	sess := m.servers["s"].session
	listing := m.servers["s"].tools
	m.mu.Unlock()
	if sess != nil {
		t.Fatalf("after Close: session %p, want nil", sess)
	}
	if listing != nil {
		t.Fatalf("after Close: listing %v, want nil", listing)
	}
	if got := m.States()[0]; got.Status != StatusDisconnected {
		t.Errorf("after Close: status %q with no session (listing %v); want disconnected", got.Status, listing)
	}
}

// On a closed manager the answer is "stopped" whatever the name, as Retry
// gives it. Found in the fourth v0.184.0 review (muse).
func TestAClosedManagerAnswersStoppedForAnyName(t *testing.T) {
	bin := buildEchoServer(t)
	ctx := context.Background()
	m, _, _ := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Command: bin},
	}, "", nil)
	defer m.Close()
	m.Close()
	_, err := m.reconnect(ctx, "nope", nil)
	if err == nil || !strings.Contains(err.Error(), "was stopped") {
		t.Errorf("reconnect of unknown server on closed manager returned %v; want errClosed", err)
	}
}
