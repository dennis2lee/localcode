//go:build !windows

package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"localcode/internal/config"
	"localcode/internal/tools"
)

// The health check finds a server closed and clears its session before the
// model calls it. docs/USAGE.md: "A connected server's session dies | The
// next call reconnects once".
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA14ACallAfterTheHealthCheckFoundTheServerClosedReconnects(t *testing.T) {
	bin := buildEchoServer(t)
	ctx := context.Background()
	m, tl, warnings := Connect(ctx, map[string]config.MCPServerConfig{"echo": {Command: bin}}, "", nil)
	defer m.Close()
	if len(warnings) != 0 {
		t.Fatalf("warnings: %v", warnings)
	}
	if err := m.session("echo").Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	m.CheckHealth(ctx)
	if m.session("echo") != nil {
		t.Fatal("the health check left the closed session in place; this test needs it cleared")
	}
	input, _ := json.Marshal(map[string]string{"text": "hi"})
	if res := tl[0].Execute(ctx, input); res.IsError || res.Content != "echo: hi" {
		t.Errorf("the call after the health check: IsError=%v %q", res.IsError, res.Content)
	}
	if s := m.States()[0]; s.Status != StatusConnected {
		t.Errorf("after the reconnect the server is %s", s.Status)
	}
}

// A server that never answers its handshake. The daemon passes its own
// lifetime to Connect, so startup waited for good.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA14AServerThatNeverAnswersIsSkipped(t *testing.T) {
	bin := buildEchoServer(t)
	was := handshakeTimeout
	handshakeTimeout = 500 * time.Millisecond
	defer func() { handshakeTimeout = was }()
	done := make(chan struct{})
	var m *Manager
	var warnings []error
	go func() {
		defer close(done)
		m, _, warnings = Connect(context.Background(), map[string]config.MCPServerConfig{
			"mute": {Command: bin, Args: []string{"--silent"}},
			"echo": {Command: bin},
		}, "", nil)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("Connect still waits on a server that never answers")
	}
	defer m.Close()
	if len(warnings) != 1 || !strings.Contains(warnings[0].Error(), "no answer to the handshake in 500ms") {
		t.Errorf("warnings: %v", warnings)
	}
	if got := m.Servers(); len(got) != 1 || got[0] != "echo" {
		t.Errorf("connected servers: %v, want the one that answers", got)
	}
}

// A bound that passes as the listing comes back has cancelled the context
// the SSE transport reads its stream under, so the session is not kept.
func TestA14ABoundThatPassesAsTheListingComesBackDropsTheSession(t *testing.T) {
	bin := buildEchoServer(t)
	was := handshakeTimeout
	handshakeTimeout = time.Second
	handshakeProbe = func() { time.Sleep(1500 * time.Millisecond) }
	defer func() { handshakeTimeout, handshakeProbe = was, nil }()
	m, tl, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{"echo": {Command: bin}}, "", nil)
	defer m.Close()
	if len(tl) != 0 || len(warnings) != 1 || !strings.Contains(warnings[0].Error(), "no answer to the handshake in 1s") {
		t.Errorf("tools %d, warnings %v; want the server skipped", len(tl), warnings)
	}
}

// A server's own timeout, when longer, is the handshake's bound.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA14AServerWithALongerTimeoutGetsItForTheHandshake(t *testing.T) {
	bin := buildEchoServer(t)
	was := handshakeTimeout
	handshakeTimeout = time.Nanosecond
	defer func() { handshakeTimeout = was }()
	m, tl, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{
		"echo": {Command: bin, Timeout: 60000},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 || len(tl) != 1 {
		t.Errorf("a server with timeout 60000 did not connect under a 1ns default: %v", warnings)
	}
}

// Server "a" with a tool "b__c" and server "a__b" with a tool "c" are both
// mcp__a__b__c. The registry kept one, so a rule for one ran the other.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA14TwoServersToolsDoNotShareOneName(t *testing.T) {
	bin := buildEchoServer(t)
	m, tl, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{
		"a":    {Command: bin, Args: []string{"--tool-name=b__c"}},
		"a__b": {Command: bin, Args: []string{"--tool-name=c"}},
	}, "", nil)
	defer m.Close()
	seen := map[string]int{}
	for _, tool := range tl {
		seen[tool.Name()]++
	}
	if seen["mcp__a__b__c"] != 1 {
		t.Errorf("tools named mcp__a__b__c: %d, want 1", seen["mcp__a__b__c"])
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0].Error(), `which is server "a"'s tool`) {
		t.Errorf("warnings: %v", warnings)
	}
}

// A result with no text block reached the model as an empty success.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA14AResultWithNoTextSaysWhatWasLeftOut(t *testing.T) {
	bin := buildEchoServer(t)
	m, tl, warnings := Connect(context.Background(), map[string]config.MCPServerConfig{
		"s": {Command: bin, Args: []string{"--bare-results"}},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 || len(tl) != 1 {
		t.Fatalf("warnings %v, tools %d", warnings, len(tl))
	}
	for text, want := range map[string]string{
		"image":      "[The server also sent an image (image/png), which localcode does not pass to the model.]",
		"structured": `{"rows":3}`,
		"plain":      "echo: plain",
	} {
		input, _ := json.Marshal(map[string]string{"text": text})
		if res := tl[0].Execute(context.Background(), input); res.IsError || res.Content != want {
			t.Errorf("%s: IsError=%v %q, want %q", text, res.IsError, res.Content, want)
		}
	}
}

// The redirect guard compared the host only, so a redirect from https to
// http on the same host kept the configured Authorization header.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA14ConfiguredHeadersDoNotFollowADowngradeToHTTP(t *testing.T) {
	c := httpClientFor(map[string]string{"Authorization": "Bearer secret"})
	send := func(from, to string) string {
		first, _ := http.NewRequest("POST", from, nil)
		next, _ := http.NewRequest("POST", to, nil)
		if err := c.CheckRedirect(next, []*http.Request{first}); err != nil {
			t.Fatalf("CheckRedirect: %v", err)
		}
		var sent http.Header
		ht := c.Transport.(headerTransport)
		ht.base = a14RoundTrip(func(r *http.Request) (*http.Response, error) {
			sent = r.Header.Clone()
			return &http.Response{StatusCode: 200, Body: http.NoBody, Header: http.Header{}}, nil
		})
		if _, err := ht.RoundTrip(next); err != nil {
			t.Fatal(err)
		}
		return sent.Get("Authorization")
	}
	if got := send("https://mcp.example.com/mcp", "http://mcp.example.com/mcp"); got != "" {
		t.Errorf("Authorization %q went to http after a redirect from https", got)
	}
	if got := send("https://mcp.example.com/mcp", "https://mcp.example.com/v2"); got != "Bearer secret" {
		t.Errorf("a redirect on the same https host lost the header: %q", got)
	}
	if got := send("http://localhost:3000/mcp", "http://localhost:3000/v2"); got != "Bearer secret" {
		t.Errorf("a redirect on the same http host lost the header: %q", got)
	}
}

type a14RoundTrip func(*http.Request) (*http.Response, error)

func (f a14RoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var _ tools.Tool = mcpTool{}
