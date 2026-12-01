package mcp

import (
	"context"
	"strings"
	"sync"
	"testing"

	"localcode/internal/config"
)

// Three edges of a manager used on its own, outside the lock RetryMCP,
// "/reset-mcp" and the shutdown share. Found in the fourth v0.184.0
// review (agy). None is reachable through cmd/localcode; each keeps the
// manager right without it.

// A retry whose dial fails after Close is refused as stopped, and the
// failure is not written into the stopped manager.
func TestARetryWhoseDialFailsAfterCloseIsRefusedAsStopped(t *testing.T) {
	release := make(chan struct{})
	srv, started := newHeldServer(t, map[int32]chan struct{}{2: release}, map[int32]bool{2: true})
	ctx := context.Background()
	m, _, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 {
		t.Fatalf("connect warnings: %v", warnings)
	}
	type out struct {
		res RetryResult
		err error
	}
	done := make(chan out, 1)
	go func() {
		res, err := m.Retry(ctx, "s")
		done <- out{res, err}
	}()
	<-started[2]
	m.Close()
	close(release)
	got := <-done
	if got.err == nil || !strings.Contains(got.err.Error(), "was stopped") {
		t.Errorf("the retry returned %v, %+v; want it refused as stopped", got.err, got.res)
	}
	if st := m.States()[0]; st.Detail != "stopped" {
		t.Errorf("the failed dial wrote into the stopped manager: %+v", st)
	}
}

// A closed manager takes no status callback and checks nothing.
func TestAClosedManagerTakesNoCallbackAndChecksNothing(t *testing.T) {
	srv, _ := newHeldServer(t, nil, nil)
	ctx := context.Background()
	m, _, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	if len(warnings) != 0 {
		t.Fatalf("connect warnings: %v", warnings)
	}
	m.Close()
	var mu sync.Mutex
	calls := 0
	m.OnStatusChange(func([]ServerState) {
		mu.Lock()
		calls++
		mu.Unlock()
	})
	m.StartHealthChecks(ctx)
	m.CheckHealth(ctx)
	mu.Lock()
	defer mu.Unlock()
	if calls != 0 {
		t.Errorf("a closed manager reported %d time(s)", calls)
	}
	m.mu.Lock()
	running := m.stopHealth != nil
	m.mu.Unlock()
	if running {
		t.Error("a closed manager started health checks")
	}
}

// A second retry of a server while one dials is refused, and the first
// ends as it would alone. Two running together each took the other's
// listing for theirs to replace, and one session was left open.
func TestASecondRetryOfTheSameServerIsRefused(t *testing.T) {
	release := make(chan struct{})
	srv, started := newHeldServer(t, map[int32]chan struct{}{2: release}, nil)
	ctx := context.Background()
	m, _, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 {
		t.Fatalf("connect warnings: %v", warnings)
	}
	done := make(chan RetryResult, 1)
	go func() {
		res, _ := m.Retry(ctx, "s")
		done <- res
	}()
	<-started[2]
	if _, err := m.Retry(ctx, "s"); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Errorf("a second retry while one dials: %v, want it refused", err)
	}
	close(release)
	first := <-done
	if first.State.Status != StatusConnected || len(first.Tools) != 1 || strings.Join(first.Stale, ",") != "mcp__s__echo" {
		t.Errorf("the first retry: %+v, %d tools, stale %v", first.State, len(first.Tools), first.Stale)
	}
	if n := srv.attempts.Load(); n != 2 {
		t.Errorf("%d session starts, want 2: the refused retry dialled", n)
	}
	if _, err := m.Retry(ctx, "s"); err != nil {
		t.Errorf("a retry after the first ended: %v", err)
	}
}
