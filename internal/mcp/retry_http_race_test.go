package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"localcode/internal/config"
)

// newHTTPMCPHandler is an MCP server over streamable HTTP with one tool,
// echo, so a test can hold or fail a chosen initialize.
func newHTTPMCPHandler() http.Handler {
	return mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server {
		srv := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
		type args struct {
			Text string `json:"text"`
		}
		mcpsdk.AddTool(srv, &mcpsdk.Tool{Name: "echo", Description: "echo"},
			func(_ context.Context, _ *mcpsdk.CallToolRequest, a args) (*mcpsdk.CallToolResult, any, error) {
				return &mcpsdk.CallToolResult{
					Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "echo: " + a.Text}},
				}, nil, nil
			})
		return srv
	}, nil)
}

// heldServer is an MCP server whose n-th session start (initialize) is
// held until its release channel closes and then fails or goes on.
type heldServer struct {
	*httptest.Server
	attempts atomic.Int32
}

func newHeldServer(t *testing.T, hold map[int32]chan struct{}, fail map[int32]bool) (*heldServer, map[int32]chan struct{}) {
	t.Helper()
	started := map[int32]chan struct{}{}
	for n := range hold {
		started[n] = make(chan struct{})
	}
	h := &heldServer{}
	base := newHTTPMCPHandler()
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.Header.Get("Mcp-Session-Id") == "" {
			n := h.attempts.Add(1)
			if ch, ok := hold[n]; ok {
				close(started[n])
				<-ch
			}
			if fail[n] {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		base.ServeHTTP(w, r)
	}))
	t.Cleanup(h.Close)
	return h, started
}

// While a retry runs, a call's reconnect leaves it to the retry: it does
// not dial, and returns at once. A retry that fails leaves the server
// disconnected with no session and its tools handed back to remove, so a
// connected server always has its tools. Found in the second v0.184.0
// review (agy): a reconnect that finished after a failed retry left a
// connected server with no tools, and the Web UI no retry button for it.
func TestAReconnectDuringARetryLeavesItToTheRetry(t *testing.T) {
	release := make(chan struct{})
	srv, started := newHeldServer(t, map[int32]chan struct{}{2: release}, map[int32]bool{2: true})
	ctx := context.Background()
	m, tools, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 || len(tools) != 1 {
		t.Fatalf("connect: %d tools, warnings %v", len(tools), warnings)
	}
	old := m.session("s")

	done := make(chan RetryResult, 1)
	go func() {
		res, _ := m.Retry(ctx, "s")
		done <- res
	}()
	<-started[2]

	got, err := m.reconnect(ctx, "s", old)
	if got != nil || err == nil || !strings.Contains(err.Error(), "/reset-mcp s") {
		t.Errorf("a reconnect during the retry returned %p, %v; want an error naming /reset-mcp s", got, err)
	}
	if n := srv.attempts.Load(); n != 2 {
		t.Errorf("%d session starts, want 2: the reconnect dialled beside the retry", n)
	}

	close(release)
	res := <-done
	if res.State.Status != StatusDisconnected || m.session("s") != nil {
		t.Fatalf("after the failed retry: %+v, session %p; want disconnected with none", res.State, m.session("s"))
	}
	if strings.Join(res.Stale, ",") != "mcp__s__echo" || len(res.Tools) != 0 {
		t.Errorf("the failed retry hands back stale %v and tools %v, want the echo tool to remove and none to add", res.Stale, res.Tools)
	}

	// Still not a reconnect's to bring back: only a retry lists the tools.
	if got, err := m.reconnect(ctx, "s", nil); got != nil || err == nil {
		t.Errorf("a reconnect after the failed retry returned %p, %v; want a refusal", got, err)
	}
	again, err := m.Retry(ctx, "s")
	if err != nil || again.State.Status != StatusConnected || len(again.Tools) != 1 {
		t.Errorf("the next retry: %+v, %d tools, %v; want connected with the echo tool", again.State, len(again.Tools), err)
	}
}

// A reconnect that was dialling when a retry started does not install
// what it connected: the retry has taken the listing away, and its own
// dial decides. Without this, a retry that failed meanwhile left a
// connected server with no tools.
func TestAReconnectDiallingWhenARetryStartsDoesNotInstall(t *testing.T) {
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

	res, err := m.Retry(ctx, "s")
	if err != nil || res.State.Status != StatusDisconnected {
		t.Fatalf("retry: %+v, %v; want it to fail", res.State, err)
	}
	close(release)
	got := <-rec
	if got.s != nil || got.err == nil {
		t.Errorf("the reconnect returned %p, %v after the retry failed; want a refusal", got.s, got.err)
	}
	if m.session("s") != nil || m.States()[0].Status != StatusDisconnected {
		t.Errorf("the reconnect installed a session beside the failed retry: %p, %+v", m.session("s"), m.States()[0])
	}
}
