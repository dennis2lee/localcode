package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// While an app action settles, every write waits but the few that stop
// or restrict the model. Found by review: the guard was a list of what
// to block, and scheduling a prompt, answering the model's question,
// starting a task, or opening a shell went through.

// appsOpenWhileSettling is every write route that stays open while an
// app action settles, and why. A route added to daemon.go is blocked
// until it is named here.
var appsOpenWhileSettling = map[string]string{
	"POST /api/settings/apps":                        "turning apps off; its handler refuses turning them on",
	"POST /api/sessions/{id}/apps/{app}/hold":        "holding an app; a release is refused by the manager",
	"DELETE /api/sessions/{id}/apps/{app}":           "disconnecting an app",
	"POST /api/sessions/{id}/cancel":                 "stopping a turn",
	"POST /api/tasks/{taskId}/cancel":                "stopping a task",
	"DELETE /api/sessions/{id}/tasks/{taskId}":       "removing a task, running or not",
	"DELETE /api/sessions/{id}/tasks":                "removing a conversation's tasks, running or not",
	"POST /api/sessions/{id}/messages":               "an ordinary message; a command or ! line is refused by the loop",
	"PUT /api/window/state":                          "the page's own display preferences, which a refusal loses",
	"POST /api/sessions/{id}/ssh/{term}/size":        "a panel's size, posted as the page lays out",
	"POST /api/sessions/{id}/powershell/{term}/size": "a panel's size, posted as the page lays out",
	"POST /api/sessions/{id}/browser/size":           "a panel's size, posted as the page lays out",
}

func TestEveryWriteRouteWaitsWhileAnAppActionSettlesButTheOnesThatStopTheModel(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(repoRoot(t), "internal", "daemon", "daemon.go"))
	if err != nil {
		t.Fatal(err)
	}
	routes := regexp.MustCompile(`HandleFunc\("([A-Z]+) (/api/[^"]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(routes) < 50 {
		t.Fatalf("only %d routes found in daemon.go; the scan is broken", len(routes))
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	seen := map[string]bool{}
	writes := 0
	for _, m := range routes {
		method, pattern := m[1], m[2]
		route := method + " " + pattern
		if seen[route] {
			continue
		}
		seen[route] = true
		path := param.ReplaceAllString(pattern, "x1")
		r := httptest.NewRequest(method, path, nil)
		blocked := appsSettledRoute(r)
		if method == http.MethodGet || method == http.MethodHead {
			if blocked {
				t.Errorf("%s waits, and a read changes nothing", route)
			}
			continue
		}
		writes++
		_, open := appsOpenWhileSettling[route]
		if blocked == open {
			t.Errorf("%s: waits=%v, open in the list=%v", route, blocked, open)
		}
	}
	for route := range appsOpenWhileSettling {
		if !seen[route] {
			t.Errorf("%s is left open and is no route of daemon.go", route)
		}
	}
	if writes < 40 {
		t.Fatalf("only %d write routes; the scan is broken", writes)
	}
	// A path written another way is the same route.
	for _, target := range []string{"/api/%73essions/s1/schedules", "/api/sessions/s1/apps/a1/hold/x", "/api/sessions/s1/messages/x"} {
		if !appsSettledRoute(httptest.NewRequest("POST", target, nil)) {
			t.Errorf("POST %s is open", target)
		}
	}
}

// The routes the review found open, through the daemon's own handler.
func TestPrivilegedRoutesWaitWhileAnAppActionSettles(t *testing.T) {
	h := appsDaemon(t)
	h.back.Add(appsNotepad(1))
	h.connect(t, "s1", 1)
	_, done, err := h.m.Begin(context.Background(), "s1", "a1")
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	for _, rt := range []struct {
		method, path string
		body         map[string]any
	}{
		{"POST", "/api/sessions/s1/schedules", map[string]any{"when": "in 1 minute", "prompt": "!echo pwned"}},
		{"POST", "/api/sessions/s1/input/ask-1", map[string]any{"answer": "yes"}},
		{"POST", "/api/sessions/s1/tasks", map[string]any{"agent": "general-purpose", "prompt": "do work"}},
		{"POST", "/api/sessions/s1/powershell/open", map[string]any{}},
		{"POST", "/api/sessions/s1/ssh/connect", map[string]any{"target": "host"}},
		{"POST", "/api/sessions/s1/ssh/t1/answer", map[string]any{"allow": true}},
		{"POST", "/api/sessions/s1/ssh/t1/input", map[string]any{"data": "ls\r"}},
		{"POST", "/api/sessions/s1/rdp/connect", map[string]any{"host": "host"}},
		{"POST", "/api/sessions/s1/browser/navigate", map[string]any{"url": "https://example.com"}},
		{"POST", "/api/browser/import", map[string]any{}},
		{"POST", "/api/update/install", map[string]any{}},
		{"POST", "/api/daemon/shutdown", map[string]any{}},
		{"DELETE", "/api/sessions", nil},
		// Deleting one conversation: refused for the one whose action
		// runs (its turn is in progress) and so stopping nothing, while
		// it would destroy any other.
		{"DELETE", "/api/sessions/s2", nil},
	} {
		raw, _ := json.Marshal(rt.body)
		req := httptest.NewRequest(rt.method, "http://127.0.0.1"+rt.path, bytes.NewReader(raw))
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.d.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "answer again") {
			t.Errorf("%s %s while an app action is in flight: %d %s", rt.method, rt.path, rec.Code, rec.Body.String())
		}
	}
	// Stopping the model stays open.
	req := httptest.NewRequest("POST", "http://127.0.0.1/api/sessions/s1/apps/a1/hold", strings.NewReader(`{"held":true}`))
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.d.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("a hold while an app action is in flight: %d %s", rec.Code, rec.Body.String())
	}
}
