package mcp

import (
	"context"
	"encoding/json"
	"net"
	"slices"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"localcode/internal/config"
)

// A server's state names the tools its listing registered, so "/mcps off
// a" can tell server a's "mcp__a__b__z" from server a__b's. A copy: the
// caller cannot change the manager's record.
func TestAServersStateNamesTheToolsItsListingRegistered(t *testing.T) {
	bin := buildEchoServer(t)
	m, tools, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{
		"s": {Command: bin},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 || len(tools) == 0 {
		t.Fatalf("connect: %d tools, warnings %v", len(tools), warnings)
	}
	var want []string
	for _, tl := range tools {
		want = append(want, tl.Name())
	}
	got := m.States()[0].Tools
	if !slices.Equal(got, want) {
		t.Fatalf("state's tools %v, want %v", got, want)
	}
	got[0] = "changed"
	if m.States()[0].Tools[0] == "changed" {
		t.Error("the state shares the manager's record")
	}
}

// A server a tool call reconnects stays connected after the call: the SSE
// transport reads its event stream under the context it connected with,
// and that was the call's, which ends when the call returns. The next call
// found the session closed and dialled again, every time.
func TestAnSSEServerReconnectedByACallOutlivesTheCall(t *testing.T) {
	url := startRemoteServer(t, "--transport", "sse")
	m, toolList, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{
		"remote": {Type: config.MCPTransportSSE, URL: url},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 || len(toolList) != 1 {
		t.Fatalf("connect: %d tools, warnings %v", len(toolList), warnings)
	}
	// What the health check does to a session it finds closed.
	m.mu.Lock()
	old := m.servers["remote"].session
	m.servers["remote"].session = nil
	m.mu.Unlock()
	_ = old.Close()

	cctx, cancel := context.WithCancel(context.Background())
	if r := toolList[0].Execute(cctx, json.RawMessage(`{"text":"again"}`)); r.IsError {
		t.Fatalf("the call that reconnects failed: %s", r.Content)
	}
	cancel()
	time.Sleep(300 * time.Millisecond)
	s := m.session("remote")
	if s == nil {
		t.Fatal("no session after the reconnect")
	}
	ctx, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	if _, err := s.CallTool(ctx, &mcpsdk.CallToolParams{Name: "echo", Arguments: map[string]any{"text": "later"}}); err != nil {
		t.Fatalf("the reconnected session died with the call that made it: %v", err)
	}
}

// The call ending abandons a reconnect's dial: the dial no longer runs
// under the call's context, and a server that never answers held the
// call past its end.
func TestACallThatEndsAbandonsItsReconnect(t *testing.T) {
	url := startRemoteServer(t, "--transport", "sse")
	m, toolList, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{
		"remote": {Type: config.MCPTransportSSE, URL: url},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 || len(toolList) != 1 {
		t.Fatalf("connect: %d tools, warnings %v", len(toolList), warnings)
	}
	// A server that takes the connection and never answers.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	m.mu.Lock()
	e := m.servers["remote"]
	old := e.session
	e.session = nil
	e.config = config.MCPServerConfig{Type: config.MCPTransportSSE, URL: "http://" + ln.Addr().String() + "/sse"}
	m.mu.Unlock()
	_ = old.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	done := make(chan bool, 1)
	go func() { done <- toolList[0].Execute(ctx, json.RawMessage(`{"text":"x"}`)).IsError }()
	select {
	case isErr := <-done:
		if !isErr {
			t.Error("a call to a server that never answered succeeded")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the call is still waiting on a reconnect 15s after its context ended")
	}
}
