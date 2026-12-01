package mcp

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"localcode/internal/config"
)

// copyExecutable puts the fixture at dst, so a server configured with a
// command that did not exist at startup can be made to exist before a
// retry.
func copyExecutable(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if err := os.WriteFile(dst, data, 0o755); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
}

// A server that failed at startup comes up on a retry, with its tools,
// and the server that was working is left as it was: same session, no
// tools replaced. That is the difference from "/reset-mcp", which stops
// every server to bring back one.
func TestRetryBringsUpOneServerAndLeavesTheOthers(t *testing.T) {
	bin := buildEchoServer(t)
	late := filepath.Join(t.TempDir(), helperExeName("late", runtime.GOOS))
	m, tools, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{
		"steady": {Command: bin},
		"late":   {Command: late},
	}, "", nil)
	defer m.Close()
	if len(tools) != 1 || len(warnings) != 1 {
		t.Fatalf("startup gave tools %v and warnings %v, want steady's one tool and late's failure", tools, warnings)
	}
	steady := m.session("steady")

	var mu sync.Mutex
	var seen [][]ServerState
	m.OnStatusChange(func(s []ServerState) {
		mu.Lock()
		seen = append(seen, s)
		mu.Unlock()
	})

	copyExecutable(t, bin, late)
	res, err := m.Retry(context.Background(), "late")
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if res.State.Status != StatusConnected {
		t.Fatalf("late is %+v after the retry, want connected", res.State)
	}
	if len(res.Tools) != 1 || res.Tools[0].Name() != "mcp__late__echo" {
		t.Fatalf("retry gave tools %v, want mcp__late__echo", res.Tools)
	}
	if len(res.Stale) != 0 {
		t.Errorf("a server that never listed tools has stale tools %v", res.Stale)
	}
	if m.session("steady") != steady {
		t.Error("retrying late replaced steady's session")
	}
	mu.Lock()
	notified := len(seen)
	mu.Unlock()
	if notified == 0 {
		t.Error("the retry changed late's status and told nobody")
	}
}

// A connected server retried gets a new session and a new listing, and
// the names it hands back to remove are its own only: "a" is a prefix of
// "a__b" in the registry's mcp__<server>__<tool> names.
func TestRetryingAConnectedServerReplacesItsOwnToolsOnly(t *testing.T) {
	bin := buildEchoServer(t)
	m, tools, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{
		"a":    {Command: bin},
		"a__b": {Command: bin},
	}, "", nil)
	defer m.Close()
	if len(tools) != 2 || len(warnings) != 0 {
		t.Fatalf("startup gave tools %v and warnings %v", tools, warnings)
	}
	before := m.session("a")
	other := m.session("a__b")

	res, err := m.Retry(context.Background(), "a")
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if strings.Join(res.Stale, ",") != "mcp__a__echo" {
		t.Errorf("stale tools %v, want a's own mcp__a__echo and not a__b's", res.Stale)
	}
	if len(res.Tools) != 1 || res.Tools[0].Name() != "mcp__a__echo" {
		t.Errorf("retry gave tools %v, want mcp__a__echo", res.Tools)
	}
	if now := m.session("a"); now == nil || now == before {
		t.Error("a still has its old session after a retry")
	}
	if m.session("a__b") != other {
		t.Error("retrying a touched a__b's session")
	}

	// The new listing is what the next retry replaces.
	again, err := m.Retry(context.Background(), "a")
	if err != nil {
		t.Fatalf("second retry: %v", err)
	}
	if strings.Join(again.Stale, ",") != "mcp__a__echo" {
		t.Errorf("second retry's stale tools %v, want mcp__a__echo", again.Stale)
	}
}

// A server still down after a retry says why, and has no tools to add.
func TestARetryThatFailsSaysWhy(t *testing.T) {
	m, _, _ := Connect(context.Background(), map[string]config.MCPServerConfig{
		"broken": {Command: "definitely-not-a-real-command-localcode-test"},
	}, "", nil)
	defer m.Close()
	res, err := m.Retry(context.Background(), "broken")
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if res.State.Status != StatusDisconnected || res.State.Detail == "" {
		t.Errorf("state %+v, want disconnected with the reason", res.State)
	}
	if len(res.Tools) != 0 || len(res.Warnings) == 0 {
		t.Errorf("tools %v warnings %v, want no tools and the failure", res.Tools, res.Warnings)
	}
}

// A name no server has is refused, naming the ones there are.
func TestRetryRefusesAnUnknownServer(t *testing.T) {
	m, _, _ := Connect(context.Background(), map[string]config.MCPServerConfig{
		"broken": {Command: "definitely-not-a-real-command-localcode-test"},
	}, "", nil)
	defer m.Close()
	_, err := m.Retry(context.Background(), "nope")
	if err == nil || !strings.Contains(err.Error(), `"nope"`) || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("retry of an unknown server: %v, want a refusal naming it and the running ones", err)
	}
}
