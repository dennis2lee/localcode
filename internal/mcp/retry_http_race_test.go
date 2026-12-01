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
// echo, so a test can make a chosen initialize fail.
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

// A retry whose dial fails after a tool call's reconnect connected leaves
// the reconnect's session in place and the server lit. Found in the
// v0.184.0 review (agy): the failed dial marked the server disconnected
// while its session was live. RetryMCP reads the state it returns.
func TestAFailedRetryKeepsASessionAReconnectInstalled(t *testing.T) {
	base := newHTTPMCPHandler()
	var attempts atomic.Int32
	retryStarted := make(chan struct{})
	releaseRetry := make(chan struct{})

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.Header.Get("Mcp-Session-Id") == "" {
			n := attempts.Add(1)
			if n == 2 {
				// 2nd initialize: from Retry/dial. Pause until reconnect succeeds, then fail.
				close(retryStarted)
				<-releaseRetry
				http.Error(w, "transient retry failure", http.StatusServiceUnavailable)
				return
			}
		}
		base.ServeHTTP(w, r)
	}))
	defer ts.Close()

	m, _, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: ts.URL},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 {
		t.Fatalf("Connect warnings: %v", warnings)
	}

	// Start Retry() in background; it clears e.session and blocks in dial/connectOne (attempt #2).
	retryDone := make(chan RetryResult, 1)
	go func() {
		res, _ := m.Retry(context.Background(), "s")
		retryDone <- res
	}()
	<-retryStarted

	// While Retry is blocked in dial, reconnect() succeeds (attempt #3) and installs a live session.
	liveSess, err := m.reconnect(context.Background(), "s", nil)
	if err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	if liveSess == nil || m.session("s") != liveSess {
		t.Fatal("reconnect did not install live session")
	}

	// Now Retry's dial fails.
	close(releaseRetry)
	res := <-retryDone

	gotSession := m.session("s")
	states := m.States()
	if gotSession != liveSess {
		t.Fatalf("the entry holds %p after the failed retry, want the reconnect's %p", gotSession, liveSess)
	}
	if states[0].Status != StatusConnected || res.State.Status != StatusConnected {
		t.Fatalf("the failed retry darkened a server with a live session: %+v (retry said %+v)", states[0], res.State)
	}
	// And its tools stay: they work through the reconnect's session, and a
	// retry that brought nothing up has nothing to replace them with.
	if len(res.Stale) != 0 || len(res.Tools) != 0 {
		t.Errorf("the failed retry hands back stale %v and tools %v, want neither", res.Stale, res.Tools)
	}
	if again, err := m.Retry(context.Background(), "s"); err != nil || strings.Join(again.Stale, ",") != "mcp__s__echo" {
		t.Errorf("the next retry has stale %v (%v), want the server's echo tool still on record", again.Stale, err)
	}
}
