package mcp

import (
	"context"
	"strings"
	"sync"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"localcode/internal/config"
)

// "/reset-mcp" with no name closes the manager and deregisters every
// mcp__ tool, and localcode stopping closes it too. A call in flight then
// finds its session closed and reconnects. A closed manager takes no
// session again and reports no status: nobody holds it, a session put in
// it would be a process nothing stops, and a newer manager may be
// reporting for the same servers. Found in the third v0.184.0 review
// (agy); the gap was older than the release, which states the rule it
// broke (a connected server has its tools registered).

// A reconnect after Close neither dials nor installs.
func TestAReconnectAfterCloseNeitherDialsNorInstalls(t *testing.T) {
	srv, _ := newHeldServer(t, nil, nil)
	ctx := context.Background()
	m, tools, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	t.Cleanup(func() {
		// Clean up any session leaked after Close().
		m.Close()
	})
	if len(warnings) != 0 || len(tools) != 1 {
		t.Fatalf("connect: %d tools, warnings %v", len(tools), warnings)
	}
	old := m.session("s")

	// ReloadMCP closes the old manager and deregisters all mcp__* tools.
	m.Close()

	// An in-flight tool call that held old gets ErrConnectionClosed and
	// invokes reconnect(ctx, "s", old) on the closed manager.
	got, err := m.reconnect(ctx, "s", old)
	if got != nil || err == nil {
		t.Errorf("reconnect on a closed manager returned session=%p, err=%v; want nil session and an error", got, err)
	}
	// The call is told why: stopped, not being retried.
	if err == nil || !strings.Contains(err.Error(), "was stopped") {
		t.Errorf("the reconnect's error %v does not say the server was stopped", err)
	}
	if _, err := m.Retry(ctx, "s"); err == nil || !strings.Contains(err.Error(), "was stopped") {
		t.Errorf("a retry on a closed manager: %v, want it refused as stopped", err)
	}
	if s := m.session("s"); s != nil {
		t.Errorf("closed manager has a live session installed after Close(): %p (session starts = %d, want 1)", s, srv.attempts.Load())
	}
	if n := srv.attempts.Load(); n != 1 {
		t.Errorf("closed manager dialled again after Close(): %d session starts, want 1", n)
	}
}

// A reconnect already dialling when Close runs closes what it connected.
func TestAReconnectDiallingAcrossCloseDoesNotInstall(t *testing.T) {
	release := make(chan struct{})
	srv, started := newHeldServer(t, map[int32]chan struct{}{2: release}, nil)
	ctx := context.Background()
	m, _, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	t.Cleanup(func() {
		m.Close()
	})
	if len(warnings) != 0 {
		t.Fatalf("connect warnings: %v", warnings)
	}
	old := m.session("s")

	type result struct {
		s   *mcpsdk.ClientSession
		err error
	}
	rec := make(chan result, 1)
	go func() {
		s, err := m.reconnect(ctx, "s", old)
		rec <- result{s, err}
	}()
	<-started[2]

	// ReloadMCP closes the old manager while reconnect is mid-dial.
	m.Close()
	close(release)
	got := <-rec

	if got.s != nil || got.err == nil {
		t.Errorf("reconnect that finished after Close() returned %p, %v; want refusal", got.s, got.err)
	}
	if s := m.session("s"); s != nil {
		t.Errorf("closed manager has a live session installed by post-Close reconnect: %p", s)
	}
}

// A closed manager tells nobody about its status.
func TestAClosedManagerReportsNoStatus(t *testing.T) {
	srv, _ := newHeldServer(t, nil, map[int32]bool{2: true})
	ctx := context.Background()
	m, _, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 {
		t.Fatalf("connect warnings: %v", warnings)
	}
	old := m.session("s")

	var mu sync.Mutex
	var postCloseNotifications [][]ServerState
	closed := false
	m.OnStatusChange(func(states []ServerState) {
		mu.Lock()
		if closed {
			postCloseNotifications = append(postCloseNotifications, states)
		}
		mu.Unlock()
	})

	mu.Lock()
	closed = true
	mu.Unlock()
	m.Close()

	_, _ = m.reconnect(ctx, "s", old)

	mu.Lock()
	got := len(postCloseNotifications)
	mu.Unlock()
	if got != 0 {
		t.Errorf("closed manager fired OnStatusChange %d time(s) after Close(): %+v", got, postCloseNotifications)
	}
}

// A reconnect that started before a retry and fails after the retry
// failed leaves the retry's reason on the server. Found in the third
// v0.184.0 review: it wrote its own error over it.
func TestAFailedReconnectLeavesARetrysReason(t *testing.T) {
	release := make(chan struct{})
	srv, started := newHeldServer(t, map[int32]chan struct{}{2: release}, map[int32]bool{3: true})
	ctx := context.Background()
	m, _, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 {
		t.Fatalf("connect warnings: %v", warnings)
	}
	old := m.session("s")

	recCtx, cancelRec := context.WithCancel(ctx)
	recDone := make(chan error, 1)
	go func() {
		_, err := m.reconnect(recCtx, "s", old)
		recDone <- err
	}()
	<-started[2]

	res, err := m.Retry(ctx, "s")
	if err != nil || res.State.Status != StatusDisconnected {
		cancelRec()
		close(release)
		t.Fatalf("retry: %+v, %v; want disconnected", res.State, err)
	}
	retryDetail := res.State.Detail

	cancelRec()
	close(release)
	<-recDone

	got := m.States()[0]
	if got.Detail != retryDetail {
		t.Errorf("stale pre-retry reconnect overwrote Retry's detail:\n got: %q\nwant: %q", got.Detail, retryDetail)
	}
	if strings.Contains(got.Detail, "context canceled") {
		t.Errorf("status detail holds stale reconnect's cancellation instead of Retry's failure: %q", got.Detail)
	}
}
