package mcp

import (
	"context"
	"errors"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"localcode/internal/config"
)

// A retry closes the session every call in flight is using, and those
// calls reconnect. Each of the three ways back into the entry must leave
// a session installed since alone. Found in the v0.184.0 review: a
// reconnect that failed after a retry had connected wrote nil over the
// retry's session, which leaked it and left the server's tools failing
// with "not connected" until the next retry.

// A reconnect whose dial fails after a retry connected keeps the retry's
// session and hands it back.
func TestAFailedReconnectKeepsASessionARetryInstalled(t *testing.T) {
	bin := buildEchoServer(t)
	ctx := context.Background()
	m, _, _ := Connect(ctx, map[string]config.MCPServerConfig{"s": {Command: bin}}, "", nil)
	defer m.Close()
	dead := m.session("s")
	if dead == nil {
		t.Fatal("no live session after connect")
	}

	// The reconnect alone dials a command that hangs, so it is still
	// dialling when the retry finishes.
	m.mu.Lock()
	m.servers["s"].config = config.MCPServerConfig{Command: "sleep", Args: []string{"30"}}
	m.mu.Unlock()
	rctx, cancel := context.WithCancel(ctx)
	type result struct {
		s   *mcpsdk.ClientSession
		err error
	}
	rdone := make(chan result, 1)
	go func() {
		s, err := m.reconnect(rctx, "s", dead)
		rdone <- result{s, err}
	}()
	deadline := time.Now().Add(10 * time.Second)
	for m.session("s") != nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if m.session("s") != nil {
		cancel()
		t.Fatal("the reconnect never cleared the entry")
	}

	m.mu.Lock()
	m.servers["s"].config = config.MCPServerConfig{Command: bin}
	m.mu.Unlock()
	res, err := m.Retry(ctx, "s")
	if err != nil || res.State.Status != StatusConnected {
		cancel()
		t.Fatalf("retry: %+v, %v", res.State, err)
	}
	fresh := m.session("s")

	cancel()
	var got result
	select {
	case got = <-rdone:
	case <-time.After(90 * time.Second):
		t.Fatal("the reconnect did not return after its context was cancelled")
	}
	if now := m.session("s"); now != fresh {
		t.Fatalf("the entry holds %p after the failed reconnect, want the retry's %p", now, fresh)
	}
	if got.err != nil || got.s != fresh {
		t.Errorf("the failed reconnect returned %p, %v; want the retry's session to make the call on", got.s, got.err)
	}
	if st := m.States(); st[0].Status != StatusConnected {
		t.Errorf("the failed reconnect darkened the server: %+v", st[0])
	}
}

// A call that finds its session closed after a retry replaced it goes on
// with the retry's session, and does not close it to dial another.
func TestAReconnectForAReplacedSessionUsesTheNewOne(t *testing.T) {
	bin := buildEchoServer(t)
	ctx := context.Background()
	m, _, _ := Connect(ctx, map[string]config.MCPServerConfig{"s": {Command: bin}}, "", nil)
	defer m.Close()
	dead := m.session("s")
	if _, err := m.Retry(ctx, "s"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	fresh := m.session("s")
	got, err := m.reconnect(ctx, "s", dead)
	if err != nil || got != fresh {
		t.Fatalf("reconnect returned %p, %v; want the retry's %p", got, err, fresh)
	}
	if m.session("s") != fresh {
		t.Fatal("reconnect replaced the retry's session")
	}
	if _, err := fresh.ListTools(ctx, &mcpsdk.ListToolsParams{}); err != nil {
		t.Errorf("the retry's session no longer answers: %v", err)
	}
}

// A health probe of a session a retry has since replaced changes nothing:
// the session it probed is closed, the one in the entry is not.
func TestAProbeOfAReplacedSessionChangesNothing(t *testing.T) {
	bin := buildEchoServer(t)
	ctx := context.Background()
	m, _, _ := Connect(ctx, map[string]config.MCPServerConfig{"s": {Command: bin}}, "", nil)
	defer m.Close()
	dead := m.session("s")
	if _, err := m.Retry(ctx, "s"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	fresh := m.session("s")
	if changed := m.probeSession(ctx, "s", dead); changed {
		t.Error("a probe of the closed session moved the status")
	}
	if m.session("s") != fresh {
		t.Error("a probe of the closed session cleared the retry's")
	}
	if st := m.States(); st[0].Status != StatusConnected {
		t.Errorf("status %+v after probing the closed session", st[0])
	}
}

// A probe that found the entry empty, answered after a retry or a
// reconnect connected, changes nothing either. Found in the second
// v0.184.0 review: the empty branch marked a live server disconnected.
func TestAProbeThatFoundNoSessionLeavesOneInstalledSince(t *testing.T) {
	bin := buildEchoServer(t)
	ctx := context.Background()
	m, _, _ := Connect(ctx, map[string]config.MCPServerConfig{"s": {Command: bin}}, "", nil)
	defer m.Close()
	live := m.session("s")
	if changed := m.probeSession(ctx, "s", nil); changed {
		t.Error("a probe that found no session moved the status of a live server")
	}
	if m.session("s") != live || m.States()[0].Status != StatusConnected {
		t.Errorf("after the probe: session kept %v, state %+v", m.session("s") == live, m.States()[0])
	}
}

// A call failure is marked on the session it failed on. One a retry has
// replaced, or a server with no session, is left as it is. Found in the
// second v0.184.0 review: a late failure turned a disconnected server
// "degraded" and darkened the session a retry had just installed.
func TestACallFailureIsMarkedOnItsOwnSessionOnly(t *testing.T) {
	bin := buildEchoServer(t)
	ctx := context.Background()
	m, _, _ := Connect(ctx, map[string]config.MCPServerConfig{"s": {Command: bin}}, "", nil)
	defer m.Close()
	old := m.session("s")
	if _, err := m.Retry(ctx, "s"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	m.markDegraded("s", old, errors.New("late failure on the replaced session"))
	m.markDegraded("s", nil, errors.New("no session"))
	if st := m.States()[0]; st.Status != StatusConnected {
		t.Errorf("a failure on another session moved the status: %+v", st)
	}
	m.markDegraded("s", m.session("s"), errors.New("this session's failure"))
	if st := m.States()[0]; st.Status != StatusDegraded {
		t.Errorf("a failure on the entry's own session: %+v, want degraded", st)
	}
}
