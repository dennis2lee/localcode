package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/agent"
	"localcode/internal/client"
	"localcode/internal/commands"
	"localcode/internal/config"
	"localcode/internal/dialog"
	"localcode/internal/events"
	"localcode/internal/hooks"
	"localcode/internal/provider"
	"localcode/internal/session"
	"localcode/internal/skills"
	"localcode/internal/tools"
)

// mockModelServer scripts a two-turn OpenAI-compat conversation: first turn
// asks to run write_file against writePath (so the test also exercises the
// permission broker over HTTP), second turn answers with plain text.
func mockModelServer(t *testing.T, writePath string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		hasToolResult := false
		for _, m := range body.Messages {
			if m["role"] == "tool" {
				hasToolResult = true
			}
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)

		var chunks []string
		if !hasToolResult {
			// The arguments field is a JSON string holding JSON, so a
			// path needs escaping twice. Hand-escaping got one of the two
			// levels: a Windows path arrived as {"path":"C:\Users\..."}
			// and the inner parser stopped at `\U` with "invalid
			// character 'U' in string escape code". Marshalling twice is
			// the same operation done by something that counts.
			inner, err := json.Marshal(map[string]string{"path": writePath, "content": "hi"})
			if err != nil {
				t.Fatalf("marshal tool arguments: %v", err)
			}
			argsField, err := json.Marshal(string(inner))
			if err != nil {
				t.Fatalf("marshal the arguments string: %v", err)
			}
			chunks = []string{
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"write_file","arguments":""}}]}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":` + string(argsField) + `}}]}}]}`,
				`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
			}
		} else {
			chunks = []string{
				`{"choices":[{"delta":{"content":"done."}}]}`,
				`{"choices":[{"delta":{},"finish_reason":"stop"}]}`,
			}
		}
		for _, c := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", c)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
}

func newTestDaemon(t *testing.T, modelURL string) *Daemon {
	t.Helper()

	store, err := session.NewStore("")
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(store.Close)
	return newTestDaemonOver(t, store, modelURL)
}

// newTestDaemonOver is newTestDaemon over a store the test built.
func newTestDaemonOver(t *testing.T, store *session.Store, modelURL string) *Daemon {
	t.Helper()
	broker := agent.NewPermissionBroker(store)
	registry := tools.NewRegistry(broker.Func())
	registry.Register(tools.WriteFile{})
	registry.Register(tools.Glob{})

	cfg := &config.Config{
		Providers: map[string]config.ProviderConfig{
			"local": {Type: config.ProviderOpenAICompat, BaseURL: modelURL},
		},
		Profiles: map[string]config.Profile{
			"balanced": {Provider: "local", Model: "test-model"},
		},
		Agents: map[string]config.AgentConfig{
			"general-purpose": {Profile: "balanced"},
			"plan":            {Profile: "balanced", Description: "Read-only planning.", Tools: []string{"glob"}},
			"build":           {Profile: "balanced", Description: "Implements changes."},
		},
		DefaultProfile:     "balanced",
		MaxConcurrentTasks: 2,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("invalid config: %v", err)
	}

	providers := map[string]provider.Provider{"local": provider.NewOpenAICompat(modelURL, "")}
	loop := agent.New(store, registry, providers, cfg)
	// As wire.go sets it: the model's own questions to a person.
	loop.Input = agent.NewInputBroker(store)
	tasks := agent.NewTaskManager(context.Background(), loop, cfg.MaxConcurrentTasks)

	return New(loop, broker, tasks, nil, nil, "test-version")
}

// TestDaemonEndToEnd drives the daemon purely over HTTP via internal/client,
// the same way the TUI (or a Web UI) would: create a session, subscribe to
// its SSE stream, send a message that triggers a permission-gated tool
// call, approve it over HTTP, and confirm the final answer arrives.
func TestDaemonEndToEnd(t *testing.T) {
	writePath := filepath.Join(t.TempDir(), "out.txt")
	model := mockModelServer(t, writePath)
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	// A dedicated, cancellable context for the long-lived SSE connection:
	// httptest.Server.Close() waits for all connections to end, so this
	// must be cancelled (closing the connection) before the deferred
	// server Close() runs. Deferring it here, after the server's own
	// defer, makes it run first (LIFO).
	evCtx, cancelEvents := context.WithCancel(ctx)
	defer cancelEvents()

	evCh, err := c.SubscribeEvents(evCtx, sess.ID, 0)
	if err != nil {
		t.Fatalf("SubscribeEvents: %v", err)
	}

	var permissionID string
	done := make(chan struct{})
	var sawToolStart, sawToolEnd bool
	var finalText strings.Builder

	go func() {
		defer close(done)
		for ev := range evCh {
			switch ev.Type {
			case events.TypePermissionRequest:
				permissionID, _ = ev.Data["id"].(string)
				if err := c.ResolvePermission(ctx, sess.ID, permissionID, true, ""); err != nil {
					t.Errorf("ResolvePermission: %v", err)
				}
			case events.TypeToolStart:
				sawToolStart = true
			case events.TypeToolEnd:
				sawToolEnd = true
				if isErr, _ := ev.Data["is_error"].(bool); isErr {
					t.Errorf("tool_end is_error: %v", ev.Data["content"])
				}
			case events.TypeMessagePartDelta:
				if text, ok := ev.Data["text"].(string); ok {
					finalText.WriteString(text)
				}
				if finalText.String() == "done." {
					return
				}
			}
		}
	}()

	if _, err := c.SendMessage(ctx, sess.ID, "write a file"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for turn to complete")
	}

	if !sawToolStart || !sawToolEnd {
		t.Errorf("expected tool_start/tool_end, got start=%v end=%v", sawToolStart, sawToolEnd)
	}
	if permissionID == "" {
		t.Error("expected a permission.request event")
	}
	if got := finalText.String(); got != "done." {
		t.Errorf("final text = %q, want %q", got, "done.")
	}
}

// TestDaemonListSessions confirms visible (top-level) sessions show up
// for resuming, newest first, while background task sessions (visible:
// false) are excluded.
func TestDaemonListSessions(t *testing.T) {
	textOnly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
	}))
	defer textOnly.Close()

	d := newTestDaemon(t, textOnly.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	first, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	time.Sleep(2 * time.Millisecond) // ensure distinct CreatedAt for ordering
	second, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if _, err := c.SpawnTask(ctx, second.ID, "general-purpose", "background work"); err != nil {
		t.Fatalf("SpawnTask: %v", err)
	}

	list, err := c.ListSessions(ctx)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 visible sessions (task session excluded), got %d: %+v", len(list), list)
	}
	if list[0].ID != second.ID || list[1].ID != first.ID {
		t.Errorf("expected newest-first order [%s, %s], got [%s, %s]", second.ID, first.ID, list[0].ID, list[1].ID)
	}
}

// TestDaemonBackgroundTask exercises the Task Manager over HTTP: spawn a
// background task from a parent session and poll until it completes.
func TestDaemonBackgroundTask(t *testing.T) {
	// A model server that never asks for tools, so the task finishes in
	// one turn.
	textOnly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer textOnly.Close()

	d := newTestDaemon(t, textOnly.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	parent, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	taskID, err := c.SpawnTask(ctx, parent.ID, "general-purpose", "do something in the background")
	if err != nil {
		t.Fatalf("SpawnTask: %v", err)
	}
	if taskID == "" {
		t.Fatal("expected a non-empty task id")
	}

	deadline := time.Now().Add(15 * time.Second)
	for {
		tasks, err := c.ListTasks(ctx, parent.ID)
		if err != nil {
			t.Fatalf("ListTasks: %v", err)
		}
		found := false
		for _, ts := range tasks {
			if ts.ID == taskID {
				found = true
			}
		}
		if !found {
			t.Fatalf("spawned task %s not found in parent's task list", taskID)
		}

		// Short-lived per-iteration context: each poll opens its own SSE
		// connection and must close it again (rather than leaking one per
		// iteration) so httptest.Server.Close() doesn't hang at the end
		// waiting for dangling connections to end.
		pollCtx, cancelPoll := context.WithTimeout(ctx, 150*time.Millisecond)
		evCh, err := c.SubscribeEvents(pollCtx, parent.ID, 0)
		if err != nil {
			// The poll's 150 ms include the connect, which on a loaded
			// machine took longer (macOS CI, twice): poll again.
			late := errors.Is(pollCtx.Err(), context.DeadlineExceeded)
			cancelPoll()
			if late && time.Now().Before(deadline) {
				continue
			}
			t.Fatalf("SubscribeEvents: %v", err)
		}
		completed := false
	drain:
		for {
			select {
			case ev, ok := <-evCh:
				if !ok {
					break drain
				}
				if ev.Type == events.TypeTaskStatus && ev.Data["task_id"] == taskID && ev.Data["status"] == "completed" {
					completed = true
				}
			case <-pollCtx.Done():
				break drain
			}
		}
		cancelPoll()
		if completed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for background task to complete")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestDaemonVersion confirms GET /api/version reports back whatever
// version string the daemon was constructed with — this is what backs the
// /version prompt command in the TUI and Web UI.
func TestDaemonVersion(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	v, err := c.Version(context.Background())
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if v != "test-version" {
		t.Errorf("version = %q, want %q", v, "test-version")
	}
}

// TestDaemonListAgents confirms GET /api/agents reports every configured
// agent, sorted, with its description — the picker Tab-cycling and the
// Web UI's agent selector are built from this.
func TestDaemonListAgents(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	agents, err := c.ListAgents(context.Background())
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}

	if len(agents) != 3 {
		t.Fatalf("expected 3 agents, got %d: %+v", len(agents), agents)
	}
	names := []string{agents[0].Name, agents[1].Name, agents[2].Name}
	want := []string{"build", "general-purpose", "plan"} // alphabetical
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("agents[%d].Name = %q, want %q (sorted order)", i, names[i], want[i])
		}
	}
	for _, a := range agents {
		if a.Name == "plan" && a.Description != "Read-only planning." {
			t.Errorf("plan agent description = %q, want %q", a.Description, "Read-only planning.")
		}
		if a.Model != "test-model" {
			t.Errorf("agent %q Model = %q, want %q (resolved from its profile)", a.Name, a.Model, "test-model")
		}
	}
}

// An agent whose profile key is missing or unknown still answers — the
// turn falls back to default_profile — so the listing has to report that
// same model rather than nothing. Reporting nothing is worse than it
// sounds: the Web UI status bar then falls back to whatever model last
// reported usage, which after a Tab switch is the *previous* agent's.
func TestDaemonListAgentsFallsBackToTheDefaultProfile(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	d.Loop.Config.Agents["explore"] = config.AgentConfig{Profile: "no-such-profile"}
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	agents, err := client.New(httpSrv.URL).ListAgents(context.Background())
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}
	var found bool
	for _, a := range agents {
		if a.Name != "explore" {
			continue
		}
		found = true
		if a.Model != "test-model" {
			t.Errorf("explore Model = %q, want %q (the default profile's, which is what the turn would use)", a.Model, "test-model")
		}
	}
	if !found {
		t.Fatalf("explore missing from the listing: %+v", agents)
	}
}

// TestDaemonListCommands confirms GET /api/commands reports the custom
// commands loaded on the daemon's Loop, sorted by name.
func TestDaemonListCommands(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	d.Loop.Commands = []commands.Command{
		{Name: "zzz-last", Description: "sorts last"},
		{Name: "aaa-first", Description: "sorts first"},
	}
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	got, err := c.ListCommands(context.Background())
	if err != nil {
		t.Fatalf("ListCommands: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 commands, got %d: %+v", len(got), got)
	}
	if got[0].Name != "aaa-first" || got[1].Name != "zzz-last" {
		t.Errorf("commands = %+v, want sorted by name", got)
	}
	if got[0].Description != "sorts first" {
		t.Errorf("Description = %q, want %q", got[0].Description, "sorts first")
	}
}

// TestDaemonListSkills confirms GET /api/skills reports the installed
// skills, sorted by name and without their bodies.
//
// The endpoint exists so a client can complete "/<skill name>" without
// already knowing it. Neither client had any way to ask: "/skill" is
// answered on the daemon and arrives as transcript text, which is a
// thing to read rather than a thing to complete against.
func TestDaemonListSkills(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	d.Loop.Skills = []skills.Skill{
		{Name: "pptx", Description: "slide decks", Body: "# a long body nobody completing a name needs"},
		{Name: "pdf-tools", Description: "work with PDFs", Body: "# another"},
	}
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	got, err := c.ListSkills(context.Background())
	if err != nil {
		t.Fatalf("ListSkills: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 skills, got %d: %+v", len(got), got)
	}
	if got[0].Name != "pdf-tools" || got[1].Name != "pptx" {
		t.Errorf("skills = %+v, want sorted by name", got)
	}
	if got[0].Description != "work with PDFs" {
		t.Errorf("Description = %q", got[0].Description)
	}

	// The body is what a skill says, and a listing is not the place for
	// it: it can be thousands of words, and every client asks for this
	// at startup.
	resp, err := http.Get(httpSrv.URL + "/api/skills")
	if err != nil {
		t.Fatalf("GET /api/skills: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(raw), "long body") {
		t.Errorf("the listing carries skill bodies: %s", raw)
	}
}

// TestDaemonGetSettings confirms GET /api/settings reflects the Loop's
// live "/config" toggles, both defaults and after they're changed.
func TestDaemonGetSettings(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	got, err := c.GetSettings(context.Background())
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if !got.AutoCompactEnabled || !got.ShowTPS {
		t.Errorf("Settings = %+v, want both true by default", got)
	}

	d.Loop.SetAutoCompactEnabled(false)
	got, err = c.GetSettings(context.Background())
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if got.AutoCompactEnabled {
		t.Error("expected AutoCompactEnabled=false to be reflected after SetAutoCompactEnabled(false)")
	}
}

// TestDaemonSessionStartHookFires confirms creating a session runs any
// configured session_start hooks (fire-and-forget — verified here via a
// side effect, since the API response doesn't carry hook results).
func TestDaemonSessionStartHookFires(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	dir := t.TempDir()
	marker := filepath.Join(dir, "started")

	d := newTestDaemon(t, model.URL)
	// Forward slashes, because the command goes to a shell rather than to
	// the filesystem API. internal/shell prefers sh on Windows, where a
	// backslash is an escape character, so a native path pasted into the
	// command comes out mangled and the redirect writes somewhere else.
	d.Loop.Config.Hooks = hooks.Config{hooks.EventSessionStart: {{Command: "echo started > " + filepath.ToSlash(marker)}}}
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	if _, err := c.CreateSession(context.Background(), "general-purpose"); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	// The hook runs synchronously inside handleCreateSession before the
	// HTTP response is written, so no polling/sleep is needed here.
	if _, err := os.Stat(marker); err != nil {
		t.Error("expected the session_start hook to have run")
	}
}

// TestDaemonUploadFile confirms POST /api/sessions/{id}/uploads saves the
// file under ~/.localcode/uploads/<session-id>/<filename> and returns that
// absolute path, with content intact.
func TestDaemonUploadFile(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	// os.UserHomeDir reads USERPROFILE on Windows, so isolating HOME
	// alone leaves the test reading the real home there.
	t.Setenv("USERPROFILE", fakeHome)

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	path, err := c.UploadFile(ctx, sess.ID, "notes.txt", strings.NewReader("hello upload"))
	if err != nil {
		t.Fatalf("UploadFile: %v", err)
	}

	wantPath := filepath.Join(fakeHome, ".localcode", "uploads", sess.ID, "notes.txt")
	if path != wantPath {
		t.Errorf("path = %q, want %q", path, wantPath)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read uploaded file: %v", err)
	}
	if string(data) != "hello upload" {
		t.Errorf("uploaded content = %q, want %q", data, "hello upload")
	}
	// Readable by a program the model hands the file to that runs as
	// another user, as it was before uploads went through a temporary file.
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o644 {
			t.Errorf("uploaded file mode = %v, want 0644", perm)
		}
	}
}

func TestDaemonUploadFileUnknownSession(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()
	home := t.TempDir()
	t.Setenv("HOME", home)
	// os.UserHomeDir reads USERPROFILE on Windows, so isolating HOME
	// alone leaves the test reading the real home there. One directory,
	// not two: t.TempDir() makes a fresh one on every call.
	t.Setenv("USERPROFILE", home)

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	if _, err := c.UploadFile(context.Background(), "does-not-exist", "x.txt", strings.NewReader("x")); err == nil {
		t.Error("expected an error uploading to an unknown session")
	}
}

// TestDaemonUploadFileSanitizesPathTraversal confirms a filename with
// directory-traversal components can't escape the session's uploads dir.
func TestDaemonUploadFileSanitizesPathTraversal(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	// os.UserHomeDir reads USERPROFILE on Windows, so isolating HOME
	// alone leaves the test reading the real home there.
	t.Setenv("USERPROFILE", fakeHome)

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	path, err := c.UploadFile(ctx, sess.ID, "../../../etc/evil.txt", strings.NewReader("x"))
	if err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	wantDir := filepath.Join(fakeHome, ".localcode", "uploads", sess.ID)
	if filepath.Dir(path) != wantDir {
		t.Errorf("saved to %q, want it confined to %q", path, wantDir)
	}
	if filepath.Base(path) != "evil.txt" {
		t.Errorf("filename = %q, want traversal components stripped to \"evil.txt\"", filepath.Base(path))
	}
}

// TestDaemonListMCPServersEmptyWhenNilManager confirms GET /api/mcp-servers
// returns an empty (not null) array when no MCP servers are configured —
// the daemon's MCP field is nil in that case.
func TestDaemonListMCPServersEmptyWhenNilManager(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	got, err := c.ListMCPServers(context.Background())
	if err != nil {
		t.Fatalf("ListMCPServers: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("ListMCPServers() = %v, want empty", got)
	}
}

// TestDaemonSwitchAgent confirms switching a session's agent mid-
// conversation updates the session (visible via GET /api/sessions/{id})
// and emits an agent.switched event, without touching anything else about
// the session.
func TestDaemonSwitchAgent(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "plan")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if sess.Agent != "plan" {
		t.Fatalf("expected session to start as \"plan\", got %q", sess.Agent)
	}

	updated, err := c.SwitchAgent(ctx, sess.ID, "build")
	if err != nil {
		t.Fatalf("SwitchAgent: %v", err)
	}
	if updated.Agent != "build" {
		t.Errorf("SwitchAgent returned Agent = %q, want %q", updated.Agent, "build")
	}

	got, err := d.Loop.Store.Get(sess.ID)
	if err != nil {
		t.Fatalf("re-fetch session: %v", err)
	}
	if got.Agent != "build" {
		t.Errorf("session Agent after switch = %q, want %q", got.Agent, "build")
	}

	all, err := d.Loop.Store.Events(sess.ID, 0)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	sawSwitch := false
	for _, ev := range all {
		if ev.Type == events.TypeAgentSwitched {
			sawSwitch = true
			if ev.Data["agent"] != "build" {
				t.Errorf("agent.switched event data = %+v, want agent=build", ev.Data)
			}
		}
	}
	if !sawSwitch {
		t.Error("expected an agent.switched event")
	}
}

func TestDaemonSwitchAgentUnknownAgent(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "plan")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if _, err := c.SwitchAgent(ctx, sess.ID, "does-not-exist"); err == nil {
		t.Error("expected an error switching to an unconfigured agent name")
	}
}

// TestDaemonRenameSession confirms POST /api/sessions/{id}/rename sets the
// session's Title (visible via GET /api/sessions/{id}) and emits a
// session.renamed event.
func TestDaemonRenameSession(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	updated, err := c.RenameSession(ctx, sess.ID, "My renamed session")
	if err != nil {
		t.Fatalf("RenameSession: %v", err)
	}
	if updated.Title != "My renamed session" {
		t.Errorf("RenameSession returned Title = %q, want %q", updated.Title, "My renamed session")
	}

	got, err := d.Loop.Store.Get(sess.ID)
	if err != nil {
		t.Fatalf("re-fetch session: %v", err)
	}
	if got.Title != "My renamed session" {
		t.Errorf("session Title after rename = %q, want %q", got.Title, "My renamed session")
	}

	all, err := d.Loop.Store.Events(sess.ID, 0)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	var sawRenamed bool
	for _, ev := range all {
		if ev.Type == events.TypeSessionRenamed {
			sawRenamed = true
			if ev.Data["title"] != "My renamed session" {
				t.Errorf("session.renamed event data = %+v, want title=\"My renamed session\"", ev.Data)
			}
		}
	}
	if !sawRenamed {
		t.Error("expected a session.renamed event")
	}
}

func TestDaemonRenameSessionUnknownSession(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	if _, err := c.RenameSession(context.Background(), "does-not-exist", "x"); err == nil {
		t.Error("expected an error renaming an unknown session")
	}
}

// TestDaemonDeleteSession confirms DELETE /api/sessions/{id} removes the
// session — a subsequent GET 404s.
func TestDaemonDeleteSession(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if err := c.DeleteSession(ctx, sess.ID); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}

	if _, err := d.Loop.Store.Get(sess.ID); err == nil {
		t.Error("expected the session to be gone after DeleteSession")
	}
}

func TestDaemonDeleteSessionUnknownSession(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	if err := c.DeleteSession(context.Background(), "does-not-exist"); err == nil {
		t.Error("expected an error deleting an unknown session")
	}
}

// TestDaemonDeleteSessionRefusesWhileBusy confirms a session with a turn
// in progress can't be deleted out from under it (409, not deleted).
func TestDaemonDeleteSessionRefusesWhileBusy(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	d.turns.begin(sess.ID, func() {})

	if err := c.DeleteSession(ctx, sess.ID); err == nil {
		t.Error("expected an error deleting a session with a turn in progress")
	}

	if _, err := d.Loop.Store.Get(sess.ID); err != nil {
		t.Error("expected the session to still exist after a refused delete")
	}
}

func TestDaemonDeleteAllSessions(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	s1, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	s2, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if err := c.DeleteAllSessions(ctx); err != nil {
		t.Fatalf("DeleteAllSessions: %v", err)
	}

	for _, id := range []string{s1.ID, s2.ID} {
		if _, err := d.Loop.Store.Get(id); err == nil {
			t.Errorf("expected session %s to be gone after DeleteAllSessions", id)
		}
	}
}

// TestDaemonDeleteAllSessionsRefusesWhileAnyBusy confirms a single busy
// session blocks the whole bulk delete — nothing gets deleted, not even
// the sessions that weren't busy.
func TestDaemonDeleteAllSessionsRefusesWhileAnyBusy(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	idle, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	busySess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	d.turns.begin(busySess.ID, func() {})

	if err := c.DeleteAllSessions(ctx); err == nil {
		t.Error("expected an error when any session has a turn in progress")
	}

	if _, err := d.Loop.Store.Get(idle.ID); err != nil {
		t.Error("expected the idle session to still exist after a refused bulk delete")
	}
	if _, err := d.Loop.Store.Get(busySess.ID); err != nil {
		t.Error("expected the busy session to still exist after a refused bulk delete")
	}
}

func TestDaemonDeleteAllSessionsOnEmptyStoreIsNoop(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	if err := c.DeleteAllSessions(context.Background()); err != nil {
		t.Errorf("DeleteAllSessions on an empty daemon should not error, got %v", err)
	}
}

// slowModelServer streams a token every 100ms until the request context
// dies, so a test can cancel mid-stream and observe that the turn actually
// stops rather than running to completion.
func slowModelServer(t *testing.T, started chan<- struct{}) *httptest.Server {
	t.Helper()
	var once sync.Once
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		once.Do(func() { close(started) })
		for i := 0; i < 100; i++ {
			select {
			case <-r.Context().Done():
				return
			default:
			}
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"tok \"}}]}\n\n")
			flusher.Flush()
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
}

// TestCancelTurnStopsAStreamingTurn is the Esc-key path end to end: start a
// turn against a model that streams forever, cancel it over HTTP, and
// confirm a turn.cancelled event lands and the session stops being busy so
// the next message is accepted rather than 409'd.
func TestCancelTurnStopsAStreamingTurn(t *testing.T) {
	started := make(chan struct{})
	model := slowModelServer(t, started)
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()
	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := c.SendMessage(ctx, sess.ID, "hello"); err != nil {
		t.Fatalf("send message: %v", err)
	}

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("model was never called")
	}

	if err := c.CancelTurn(ctx, sess.ID); err != nil {
		t.Fatalf("cancel turn: %v", err)
	}

	// The turn goroutine records turn.cancelled and clears the busy flag.
	deadline := time.Now().Add(5 * time.Second)
	var sawCancelled bool
	for time.Now().Before(deadline) {
		evs, err := d.Loop.Store.Events(sess.ID, 0)
		if err != nil {
			t.Fatalf("events: %v", err)
		}
		for _, ev := range evs {
			if ev.Type == events.TypeTurnCancelled {
				sawCancelled = true
			}
		}
		if sawCancelled {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !sawCancelled {
		t.Fatal("no turn.cancelled event after cancelling")
	}

	// Busy must be cleared, otherwise the session is wedged and every
	// later message 409s.
	for time.Now().Before(deadline) {
		if _, err := c.SendMessage(ctx, sess.ID, "again"); err == nil {
			c.CancelTurn(ctx, sess.ID)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("session still busy after the turn was cancelled")
}

// TestCancelTurnOnIdleSessionIsNotAnError covers mashing Esc at an idle
// prompt: nothing is running, so it reports cancelled=false rather than
// failing.
func TestCancelTurnOnIdleSessionIsNotAnError(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()
	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if err := c.CancelTurn(ctx, sess.ID); err != nil {
		t.Errorf("cancelling an idle session should be a no-op, got %v", err)
	}
}

// TestTurnDoneMarksTheRealTurnBoundary is the daemon half of the
// typing-during-tool-execution 409 fix. A turn with a tool call streams
// two message.part.end events (the pre-tool text and the post-tool
// answer), so clients cannot use part.end as the turn boundary. The
// daemon must emit exactly one turn.done, after everything else, and by
// the time a client observes it the busy flag must already be clear —
// meaning a send fired the instant turn.done arrives can never 409.
func TestTurnDoneMarksTheRealTurnBoundary(t *testing.T) {
	writePath := filepath.Join(t.TempDir(), "out.txt")
	model := mockModelServer(t, writePath)
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	evCtx, cancelEvents := context.WithCancel(ctx)
	defer cancelEvents()
	evCh, err := c.SubscribeEvents(evCtx, sess.ID, 0)
	if err != nil {
		t.Fatalf("SubscribeEvents: %v", err)
	}

	var order []events.Type
	var sendAfterTurnDone error
	sent := false
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ev := range evCh {
			switch ev.Type {
			case events.TypePermissionRequest:
				id, _ := ev.Data["id"].(string)
				if err := c.ResolvePermission(ctx, sess.ID, id, true, ""); err != nil {
					t.Errorf("ResolvePermission: %v", err)
				}
			case events.TypeMessagePartEnd, events.TypeTurnDone:
				order = append(order, ev.Type)
			}
			if ev.Type == events.TypeTurnDone && !sent {
				sent = true
				// The property under test: react to turn.done with an
				// immediate send. If busy were cleared after the event,
				// this would intermittently 409.
				_, sendAfterTurnDone = c.SendMessage(ctx, sess.ID, "follow-up")
				return
			}
		}
	}()

	if _, err := c.SendMessage(ctx, sess.ID, "write the file"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("never saw turn.done")
	}

	if sendAfterTurnDone != nil {
		t.Errorf("send fired on seeing turn.done failed: %v — busy must be cleared before the event is appended", sendAfterTurnDone)
	}

	// Exactly one turn.done for the first turn, strictly after both of the
	// turn's message.part.end events.
	var partEnds, turnDones int
	for _, typ := range order {
		switch typ {
		case events.TypeMessagePartEnd:
			if turnDones > 0 {
				continue // the follow-up turn's events, not the first turn's
			}
			partEnds++
		case events.TypeTurnDone:
			turnDones++
		}
	}
	if partEnds < 2 {
		t.Errorf("saw %d message.part.end before turn.done, want at least 2 (pre-tool text + post-tool answer) — the premise of the bug", partEnds)
	}
	if turnDones != 1 {
		t.Errorf("saw %d turn.done for one turn, want exactly 1", turnDones)
	}
	if len(order) > 0 && order[len(order)-1] != events.TypeTurnDone {
		t.Errorf("event order = %v, want turn.done last", order)
	}
}

// TestDaemonSetAutoDelegate covers the endpoint behind the GUI's
// auto-delegate pill: the change has to take effect on the running loop
// immediately (not at the next restart) *and* land in config.json.
func TestDaemonSetAutoDelegate(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"auto_delegate":{"enabled":false,"agent":"plan","match":["what is *"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d.Broker.ConfigPath = cfgPath
	d.Loop.Config.AutoDelegate = &config.AutoDelegateConfig{Agent: "plan", Match: []string{"what is *"}}

	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	if d.Loop.AutoDelegateEnabled() {
		t.Fatal("auto-delegate started enabled, so this test would prove nothing")
	}

	post := func(enabled bool) {
		t.Helper()
		body := strings.NewReader(fmt.Sprintf(`{"enabled":%t}`, enabled))
		resp, err := http.Post(httpSrv.URL+"/api/settings/auto-delegate", "application/json", body)
		if err != nil {
			t.Fatalf("POST auto-delegate: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST auto-delegate status = %d, want 200", resp.StatusCode)
		}
		// The answer is the whole setting as the daemon now holds it:
		// the switch that was sent, and the target that was not.
		var answered map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&answered); err != nil {
			t.Fatalf("decode the answer: %v", err)
		}
		if answered["auto_delegate"] != enabled || answered["applied"] != true || answered["persisted"] != true {
			t.Errorf("answered %v, want auto_delegate %t applied and persisted", answered, enabled)
		}
		if match, _ := answered["auto_delegate_match"].([]any); answered["auto_delegate_agent"] != "plan" || len(match) != 1 || match[0] != "what is *" {
			t.Errorf("answered %v, want the target the switch left alone", answered)
		}
		if _, said := answered["error"]; said {
			t.Errorf("a save that worked carries an error: %v", answered["error"])
		}
	}

	post(true)
	if !d.Loop.AutoDelegateEnabled() {
		t.Error("the running loop still reports auto-delegate off after enabling it")
	}
	saved, err := config.LoadFile(cfgPath)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if saved.AutoDelegate == nil || !saved.AutoDelegate.Enabled {
		t.Errorf("config.json auto_delegate = %+v, want enabled", saved.AutoDelegate)
	}
	if saved.AutoDelegate.Agent != "plan" {
		t.Errorf("config.json agent = %q, want it preserved", saved.AutoDelegate.Agent)
	}

	post(false)
	if d.Loop.AutoDelegateEnabled() {
		t.Error("the running loop still reports auto-delegate on after disabling it")
	}

	// The setting is also what GET /api/settings reports, which is how a
	// second client (or a reloaded page) picks up the change.
	c := client.New(httpSrv.URL)
	if _, err := c.GetSettings(context.Background()); err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
}

// TestDaemonCreatedSessionRecordsWorkspace pins that a session created over
// the API is stamped with the daemon's current workspace, which is what the
// Web UI's session panel shows per row.
func TestDaemonCreatedSessionRecordsWorkspace(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	workspace := t.TempDir()
	d.Loop.SetProjectDir(workspace)

	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if sess.Workspace != workspace {
		t.Errorf("new session workspace = %q, want %q", sess.Workspace, workspace)
	}

	// Moving the daemon's directory on its own touches no session: the
	// field follows a session only when a client switches the workspace
	// *for* that session, naming it in the request (see the test below).
	// Anything else — another client's switch, a direct SetProjectDir —
	// leaves this session's record where it was.
	elsewhere := t.TempDir()
	d.Loop.SetProjectDir(elsewhere)
	listed, err := c.ListSessions(ctx)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("listed %d sessions, want 1", len(listed))
	}
	if listed[0].Workspace != workspace {
		t.Errorf("workspace = %q after switching the daemon workspace, want the original %q", listed[0].Workspace, workspace)
	}
}

// Regression: switching the workspace changed the daemon's directory but
// left the session's record pointing at wherever it was created. The
// session panel went on naming the old directory, and re-selecting the
// session put the workspace back — which made a switch the user had
// actually made look like it had never taken.
func TestDaemonSetWorkspaceRecordsItOnTheNamedSession(t *testing.T) {
	// Belt and braces, and no longer describing the handler.
	//
	// handleSetWorkspace used to call os.Chdir, which is process-wide, so
	// this restore was load-bearing: every later test in this package that
	// resolves a relative path (webui_test.go finds test/webui that way)
	// would have looked for it under this test's temp dir. The workspace
	// became per-session in v0.39.0 and the handler chdirs nothing now, so
	// this guards against a future one rather than against the current one.
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })

	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	start := t.TempDir()
	d.Loop.SetProjectDir(start)

	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	moved := t.TempDir()
	body := fmt.Sprintf(`{"path":%q,"session_id":%q}`, moved, sess.ID)
	resp, err := http.Post(httpSrv.URL+"/api/workspace", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /api/workspace: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	listed, err := c.ListSessions(ctx)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("listed %d sessions, want 1", len(listed))
	}
	if listed[0].Workspace != moved {
		t.Errorf("session workspace = %q after the switch, want %q", listed[0].Workspace, moved)
	}
}

// An unknown session id is now a genuine 404, and this is a deliberate
// change of meaning.
//
// It used to have to succeed: the directory was process-wide and had
// already moved by the time the session was looked up, so failing would
// have reported a switch that in fact happened as an error. Recording it
// on the session was bookkeeping.
//
// The session *is* the thing being moved now. There is no global
// directory that changed underneath, so there is nothing to report as
// having succeeded, and answering 200 would claim a session was moved
// that does not exist.
func TestDaemonSetWorkspaceOnAnUnknownSessionIs404(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	before := d.Loop.GetProjectDir()
	moved := t.TempDir()
	body := fmt.Sprintf(`{"path":%q,"session_id":"no-such-session"}`, moved)
	resp, err := http.Post(httpSrv.URL+"/api/workspace", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /api/workspace: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	// And nothing moved as a side effect of the failed request.
	if got := d.Loop.GetProjectDir(); got != before {
		t.Errorf("default dir = %q, want it untouched at %q", got, before)
	}
}

// Omitting the session id sets the default a new session starts in, which
// is the only daemon-wide meaning the workspace still has.
func TestDaemonSetWorkspaceWithNoSessionSetsTheDefault(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	moved := t.TempDir()
	body := fmt.Sprintf(`{"path":%q}`, moved)
	resp, err := http.Post(httpSrv.URL+"/api/workspace", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /api/workspace: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := d.Loop.GetProjectDir(); got != moved {
		t.Errorf("default dir = %q, want %q", got, moved)
	}
}

// TestDaemonBrowseWorkspace covers the folder-picker endpoint's three
// outcomes without opening a real dialog: a chosen path, a dismissed
// dialog, and a daemon that has no picker at all (every mode except the
// desktop window, where opening one would put it in front of nobody).
func TestDaemonBrowseWorkspace(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	browse := func(body string) *http.Response {
		t.Helper()
		resp, err := http.Post(httpSrv.URL+"/api/workspace/browse", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST browse: %v", err)
		}
		return resp
	}

	// No picker configured: the route exists but reports it is unavailable,
	// rather than 500ing on a nil func.
	resp := browse(`{}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status with no picker = %d, want 404", resp.StatusCode)
	}
	// ...and GET /api/workspace says so, which is what makes the client
	// fall back to the typed-path modal instead of offering a dead button.
	wsResp, err := http.Get(httpSrv.URL + "/api/workspace")
	if err != nil {
		t.Fatalf("GET workspace: %v", err)
	}
	var ws struct {
		Path      string `json:"path"`
		CanBrowse bool   `json:"can_browse"`
	}
	if err := json.NewDecoder(wsResp.Body).Decode(&ws); err != nil {
		t.Fatalf("decode workspace: %v", err)
	}
	wsResp.Body.Close()
	if ws.CanBrowse {
		t.Error("can_browse = true with no picker configured")
	}

	// A picker that returns a path.
	var gotStart string
	d.PickDirectory = func(ctx context.Context, startDir string) (string, error) {
		gotStart = startDir
		return "/chosen/dir", nil
	}
	resp = browse(`{"start":"/where/i/am"}`)
	var picked struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&picked); err != nil {
		t.Fatalf("decode picked: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || picked.Path != "/chosen/dir" {
		t.Errorf("browse = %d %q, want 200 /chosen/dir", resp.StatusCode, picked.Path)
	}
	if gotStart != "/where/i/am" {
		t.Errorf("picker opened at %q, want the caller's start directory", gotStart)
	}

	// A dismissed dialog is 204, not an error — cancelling a picker is a
	// normal thing to do, and the client treats it as "change nothing".
	d.PickDirectory = func(ctx context.Context, startDir string) (string, error) {
		return "", dialog.ErrCancelled
	}
	resp = browse(`{}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status for a cancelled dialog = %d, want 204", resp.StatusCode)
	}

	// Browsing never changes the workspace by itself; applying is a
	// separate POST, so a picked directory can still be refused mid-turn.
	if d.Loop.GetProjectDir() == "/chosen/dir" {
		t.Error("browsing changed the workspace on its own")
	}
}

// TestDaemonSetAutoDelegateTarget covers the settings panel's side of the
// endpoint: choosing which agent answers delegated prompts and which
// prompts qualify, each independently of the on/off switch.
func TestDaemonSetAutoDelegateTarget(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	d.Broker.ConfigPath = cfgPath

	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	post := func(body string) int {
		t.Helper()
		resp, err := http.Post(httpSrv.URL+"/api/settings/auto-delegate", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST auto-delegate: %v", err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	// A config with no auto_delegate block at all can be configured from
	// scratch — that's the case a fresh install is in.
	if got := post(`{"agent":"plan","match":["what is *","where is *"]}`); got != http.StatusOK {
		t.Fatalf("configuring the target = %d, want 200", got)
	}
	block := d.Loop.Config.AutoDelegateSnapshot()
	if block == nil || block.Agent != "plan" {
		t.Fatalf("live block = %+v, want agent plan", block)
	}
	if len(block.Match) != 2 {
		t.Errorf("live match = %v, want 2 patterns", block.Match)
	}
	saved, err := config.LoadFile(cfgPath)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if saved.AutoDelegate == nil || saved.AutoDelegate.Agent != "plan" || len(saved.AutoDelegate.Match) != 2 {
		t.Errorf("config.json auto_delegate = %+v, want the target persisted", saved.AutoDelegate)
	}

	// An unknown agent is refused, and refused *before* anything is applied
	// — a typo must not leave the setting half-changed.
	if got := post(`{"agent":"does-not-exist"}`); got != http.StatusBadRequest {
		t.Errorf("unknown agent = %d, want 400", got)
	}
	if block := d.Loop.Config.AutoDelegateSnapshot(); block.Agent != "plan" {
		t.Errorf("agent = %q after a rejected change, want it untouched", block.Agent)
	}

	// Sending only "enabled" must not disturb the target, and vice versa:
	// the pill and the panel post different subsets of the same endpoint.
	if got := post(`{"enabled":true}`); got != http.StatusOK {
		t.Fatalf("enabling = %d, want 200", got)
	}
	if block := d.Loop.Config.AutoDelegateSnapshot(); block.Agent != "plan" || len(block.Match) != 2 {
		t.Errorf("target = %+v after an enabled-only patch, want it untouched", block)
	}
	if !d.Loop.AutoDelegateEnabled() {
		t.Error("the loop still reports auto-delegate off after enabling it")
	}
	if got := post(`{"match":["only this *"]}`); got != http.StatusOK {
		t.Fatalf("changing match = %d, want 200", got)
	}
	if !d.Loop.AutoDelegateEnabled() {
		t.Error("a match-only patch turned the switch off")
	}
	if block := d.Loop.Config.AutoDelegateSnapshot(); len(block.Match) != 1 || block.Agent != "plan" {
		t.Errorf("block = %+v, want just the new pattern and the same agent", block)
	}
}

// MCP status rides the session event stream but is not part of the
// session's log: it describes the present moment, so replaying an
// hour-old sequence of light changes to a reconnecting client would be
// worse than useless. This checks it reaches a live client and, crucially,
// that it never lands in the persisted log.
func TestDaemonMCPStatusReachesClientsWithoutTouchingTheLog(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	evCtx, cancelEvents := context.WithCancel(ctx)
	defer cancelEvents()
	evCh, err := c.SubscribeEvents(evCtx, sess.ID, 0)
	if err != nil {
		t.Fatalf("SubscribeEvents: %v", err)
	}

	got := make(chan events.Event, 1)
	go func() {
		for ev := range evCh {
			if ev.Type == events.TypeMCPStatus {
				select {
				case got <- ev:
				default:
				}
				return
			}
		}
	}()

	// A moment for the subscription to be registered before broadcasting;
	// this stream has no backlog to fall back on, by design.
	time.Sleep(50 * time.Millisecond)
	d.daemonEvents.send(events.Event{
		Type: events.TypeMCPStatus,
		Data: map[string]any{"servers": []map[string]any{{"name": "filesystem", "status": "degraded"}}},
	})

	select {
	case ev := <-got:
		servers, _ := ev.Data["servers"].([]any)
		if len(servers) != 1 {
			t.Fatalf("servers = %+v, want one entry", ev.Data["servers"])
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for the mcp.status event")
	}

	// The session's own log must be untouched by it.
	logged, err := d.Loop.Store.Events(sess.ID, 0)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	for _, ev := range logged {
		if ev.Type == events.TypeMCPStatus {
			t.Errorf("mcp.status was written to the session log: %+v", ev)
		}
	}
}

// A fork has to carry both halves of a conversation: the event log a
// client replays into the transcript, and the model history the next turn
// is built from. Copying the log gets both, since the log is what
// rehydration reads — a fork that showed the conversation while the model
// had never heard it would be the exact split-brain a restart used to
// cause.
func TestDaemonForkCopiesTheConversation(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	workspace := t.TempDir()
	d.Loop.SetProjectDir(workspace)

	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	src, err := c.CreateSession(ctx, "plan")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if _, err := c.RenameSession(ctx, src.ID, "the original"); err != nil {
		t.Fatalf("RenameSession: %v", err)
	}

	// A minimal but complete exchange, written straight to the log.
	d.Loop.Store.Append(src.ID, events.TypeUserMessage, map[string]any{"text": "what is 2+2?"})
	d.Loop.Store.Append(src.ID, events.TypeMessagePartEnd, map[string]any{"text": "4"})

	resp, err := http.Post(httpSrv.URL+"/api/sessions/"+src.ID+"/fork", "application/json", nil)
	if err != nil {
		t.Fatalf("POST fork: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	var forked session.Session
	if err := json.NewDecoder(resp.Body).Decode(&forked); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if forked.ID == src.ID {
		t.Fatal("fork reused the source session's id")
	}
	if forked.Agent != "plan" {
		t.Errorf("fork agent = %q, want the source's %q", forked.Agent, "plan")
	}
	if forked.Workspace != workspace {
		t.Errorf("fork workspace = %q, want the source's %q", forked.Workspace, workspace)
	}
	if forked.Title != "fork of the original" {
		t.Errorf("fork title = %q, want it named after the source", forked.Title)
	}

	// The transcript half.
	evs, err := d.Loop.Store.Events(forked.ID, 0)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(evs) != 3 {
		t.Fatalf("fork log has %d events, want the fork marker plus the 2 conversation ones (the source's rename is not part of the conversation): %+v", len(evs), evs)
	}
	// And the marker says how many events after it are the copy, the
	// rename left out, so a total across conversations skips exactly the
	// copy and counts the fork's own calls.
	if got := fmt.Sprint(evs[0].Data["copied"]); got != fmt.Sprint(len(evs)-1) {
		t.Errorf("session.forked says %s events are the copy, want %d (the source's rename is not copied)", got, len(evs)-1)
	}
	if evs[0].Seq != 1 {
		t.Errorf("fork log starts at seq %d, want its own sequence from 1", evs[0].Seq)
	}
	// A fork is a verbatim copy, so the two transcripts read identically
	// and neither says which is which. This line is the answer to "is
	// 'fork of X' the copy or the original?", written where it is read.
	if evs[0].Type != events.TypeSessionForked {
		t.Errorf("the fork's log opens with %v, not a note saying it is a fork", evs[0].Type)
	}
	if got := evs[0].Data["from_title"]; got != "the original" {
		t.Errorf("the fork names its source as %q, want %q", got, "the original")
	}
	if got := evs[0].Data["from"]; got != src.ID {
		t.Errorf("the fork names its source id as %q, want %q", got, src.ID)
	}

	// Both sessions are top-level and listed; the source is untouched.
	listed, err := c.ListSessions(ctx)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("listed %d sessions, want the original and the fork: %+v", len(listed), listed)
	}
	srcEvents, _ := d.Loop.Store.Events(src.ID, 0)
	if len(srcEvents) != 3 {
		t.Errorf("source log has %d events after the fork, want it untouched at 3 (rename + the 2 conversation events)", len(srcEvents))
	}
}

// Forking mid-turn could copy a log that ends after a tool call was
// requested but before its result was recorded, and a history with a
// dangling tool call is rejected by the provider on the fork's very first
// message. Refusing is the cheap way to make that unreachable.
func TestDaemonForkRefusedWhileTheSourceIsBusy(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	src, err := c.CreateSession(context.Background(), "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !d.turns.begin(src.ID, cancel) {
		t.Fatal("could not mark the session busy")
	}

	resp, err := http.Post(httpSrv.URL+"/api/sessions/"+src.ID+"/fork", "application/json", nil)
	if err != nil {
		t.Fatalf("POST fork: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("status = %d, want 409 while a turn is running", resp.StatusCode)
	}
}

// The half a log copy alone would miss: the model's own memory. Asserted
// through what the fork actually sends the provider on its next message,
// rather than by reaching into Loop's internals — the request is the
// thing that matters, and it stays true however history is stored.
func TestDaemonForkCarriesHistoryIntoTheNextRequest(t *testing.T) {
	var mu sync.Mutex
	var lastMessages []map[string]any
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		lastMessages = body.Messages
		mu.Unlock()

		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		w.(http.Flusher).Flush()
	}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	src, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	d.Loop.Store.Append(src.ID, events.TypeUserMessage, map[string]any{"text": "remember the number 41"})
	d.Loop.Store.Append(src.ID, events.TypeMessagePartEnd, map[string]any{"text": "noted: 41"})

	resp, err := http.Post(httpSrv.URL+"/api/sessions/"+src.ID+"/fork", "application/json", nil)
	if err != nil {
		t.Fatalf("POST fork: %v", err)
	}
	var forked session.Session
	_ = json.NewDecoder(resp.Body).Decode(&forked)
	resp.Body.Close()

	if _, err := c.SendMessage(ctx, forked.ID, "what number?"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	// The turn runs on its own goroutine, so wait for the request rather
	// than reading whatever happens to be there.
	var seen string
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		msgs := lastMessages
		mu.Unlock()
		if len(msgs) > 0 {
			// Marshalled whole rather than picking at "content": the
			// provider sends structured blocks, not a plain string, and
			// this assertion is about what reached the wire.
			raw, _ := json.Marshal(msgs)
			seen = string(raw)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	if !strings.Contains(seen, "remember the number 41") {
		t.Errorf("the fork's first request does not carry the copied conversation:\n%s", seen)
	}
	if !strings.Contains(seen, "noted: 41") {
		t.Errorf("the fork's first request is missing the model's own reply:\n%s", seen)
	}
}

// waitForSettings reads the stream until a settings.changed arrives, or
// gives up. Every switch is in every event, so a test asserts on a
// snapshot rather than on which field moved.
func waitForSettings(t *testing.T, evCh <-chan events.Event) map[string]any {
	t.Helper()
	got := make(chan map[string]any, 1)
	go func() {
		for ev := range evCh {
			if ev.Type == events.TypeSettingsChanged {
				select {
				case got <- ev.Data:
				default:
				}
				return
			}
		}
	}()
	select {
	case d := <-got:
		return d
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for a settings.changed event")
		return nil
	}
}

// A switch is a fact about the daemon, not about a conversation, so a
// client looking at any session has to learn when one moves.
//
// It did not. The toggle commands wrote a session-scoped config.changed,
// which only reached clients attached to the session the command was
// typed in, and the settings endpoints wrote nothing at all, so the
// window that changed a switch was the only thing that knew. A second
// window went on showing the old state until it was reloaded.
func TestASwitchChangedAnywhereReachesEveryClient(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	watched, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	// The command is typed in a different conversation from the one being
	// watched, which is the case that used to be missed entirely.
	other, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	evCtx, cancelEvents := context.WithCancel(ctx)
	defer cancelEvents()
	evCh, err := c.SubscribeEvents(evCtx, watched.ID, 0)
	if err != nil {
		t.Fatalf("SubscribeEvents: %v", err)
	}
	// This stream has no backlog by design, so the subscription has to be
	// registered before anything is sent.
	time.Sleep(100 * time.Millisecond)

	// A daemon-wide switch. The four permission ones are per session as
	// of v0.63.0 and announce on their own session instead, which is the
	// scope of what they changed.
	if _, err := c.SendMessage(ctx, other.ID, "/smart-agent on"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	data := waitForSettings(t, evCh)
	if data["smart_agent"] != true {
		t.Errorf("smart_agent = %v, want true", data["smart_agent"])
	}
	// The whole snapshot, so a client applies a state rather than merging
	// a sequence and cannot end up half-updated by an event it missed.
	for _, k := range []string{"smart_agent", "auto_delegate", "show_tps", "auto_compact_enabled"} {
		if _, ok := data[k]; !ok {
			t.Errorf("the event omits %s, so a client would have to merge rather than apply", k)
		}
	}
}

// And the other direction: the settings window changing a switch has to
// reach the prompt somebody else is typing at.
func TestTheSettingsEndpointsAlsoAnnounce(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	evCtx, cancelEvents := context.WithCancel(ctx)
	defer cancelEvents()
	evCh, err := c.SubscribeEvents(evCtx, sess.ID, 0)
	if err != nil {
		t.Fatalf("SubscribeEvents: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	resp, err := http.Post(httpSrv.URL+"/api/settings/smart-agent", "application/json",
		strings.NewReader(`{"enabled":true}`))
	if err != nil {
		t.Fatalf("POST smart-agent: %v", err)
	}
	resp.Body.Close()

	if data := waitForSettings(t, evCh); data["smart_agent"] != true {
		t.Errorf("smart_agent = %v, want true", data["smart_agent"])
	}

	// Every switch the settings window has an endpoint for is in what it
	// announces. model_invocable was announced and left out, so a second
	// window went on showing the old state.
	resp, err = http.Post(httpSrv.URL+"/api/settings/model-invocable", "application/json",
		strings.NewReader(`{"enabled":true}`))
	if err != nil {
		t.Fatalf("POST model-invocable: %v", err)
	}
	resp.Body.Close()
	if data := waitForSettings(t, evCh); data["model_invocable"] != true {
		t.Errorf("model_invocable = %v, want true", data["model_invocable"])
	}
}

// A background task's row in the panel is built from the parent's own
// task.spawned event, which is what makes it survive a reload. Deleting
// the child alone therefore removed the conversation and left the row:
// it came back on the next replay, pointing at a session that no longer
// existed. The removal has to be recorded where the row comes from.
func TestDeletingATaskTellsItsParent(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	parent, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	// A task is a session with a parent, which is the whole of what makes
	// it a task rather than a conversation.
	const taskID = "task-under-test"
	if _, err := d.Loop.Store.CreateSession(taskID, parent.ID, "explore", false); err != nil {
		t.Fatalf("create task session: %v", err)
	}

	if err := c.DeleteSession(ctx, taskID); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}

	evs, err := d.Loop.Store.Events(parent.ID, 0)
	if err != nil {
		t.Fatalf("parent events: %v", err)
	}
	var told bool
	for _, ev := range evs {
		if ev.Type == events.TypeTaskStatus && ev.Data["task_id"] == taskID && ev.Data["status"] == "deleted" {
			told = true
		}
	}
	if !told {
		t.Error("the task's conversation was deleted and its parent was not told, so the row comes back on the next reload")
	}

	// And the conversation really is gone, not merely marked.
	if _, err := d.Loop.Store.Get(taskID); err == nil {
		t.Error("the task session still exists after being deleted")
	}
}

// Deleting an ordinary conversation has no parent to tell, and must not
// invent one.
func TestDeletingAConversationTellsNobody(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	other, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	doomed, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	before, _ := d.Loop.Store.Events(other.ID, 0)

	if err := c.DeleteSession(ctx, doomed.ID); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}

	after, _ := d.Loop.Store.Events(other.ID, 0)
	if len(after) != len(before) {
		t.Errorf("deleting one conversation wrote %d events into another", len(after)-len(before))
	}
}

// The keep-going switch is one switch with two homes, a checkbox and a
// command, and they have to be the same switch: flipped in either, the
// other has to hear about it.
func TestKeepGoingSyncsBetweenTheCommandAndTheCheckbox(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	evCtx, cancelEvents := context.WithCancel(ctx)
	defer cancelEvents()
	evCh, err := c.SubscribeEvents(evCtx, sess.ID, 0)
	if err != nil {
		t.Fatalf("SubscribeEvents: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	// The checkbox's endpoint moves the switch and every client hears.
	status, answered := postSetting(t, httpSrv.URL+"/api/settings/keep-going", `{"enabled":false}`)
	// No config.json in this daemon, so there was nothing to fail to save.
	if status != http.StatusOK || answered["keep_going"] != false || answered["applied"] != true || answered["persisted"] != true {
		t.Errorf("POST keep-going answered %d %v, want 200 with the switch off and applied", status, answered)
	}
	if data := waitForSettings(t, evCh); data["keep_going"] != false {
		t.Errorf("keep_going = %v after the checkbox turned it off", data["keep_going"])
	}
	if d.Loop.KeepGoingEnabled() {
		t.Error("the daemon still has the switch on")
	}

	// And GET /api/settings is where a client that just opened reads it.
	var got map[string]any
	r2, err := http.Get(httpSrv.URL + "/api/settings")
	if err != nil {
		t.Fatalf("GET settings: %v", err)
	}
	defer r2.Body.Close()
	if err := json.NewDecoder(r2.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["keep_going"] != false {
		t.Errorf("GET /api/settings keep_going = %v", got["keep_going"])
	}
	if _, ok := got["auto_compact_percent"]; !ok {
		t.Error("GET /api/settings omits auto_compact_percent")
	}
}

// "/reset-skills" through a real daemon: install a skill after startup,
// reset, and the skill is listable and completable without a restart.
func TestResetSkillsAppliesWithoutARestart(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer model.Close()

	d := newTestDaemon(t, model.URL)
	// The daemon's own wiring is in cmd/localcode; this test wires the
	// same shape against a temp dir, which is the contract the command
	// depends on: the hook reloads, the daemon serves the new list.
	skillDir := t.TempDir()
	d.Loop.ReloadSkills = func() (string, error) {
		list, err := skills.LoadAll(skillDir)
		if err != nil {
			return "", err
		}
		section := ""
		if len(list) > 0 {
			section = skills.SystemPromptSection(list)
		}
		d.Loop.SetSkills(list, section)
		return fmt.Sprintf("skills reloaded: %d", len(list)), nil
	}
	httpSrv := httptest.NewServer(d.Handler())
	defer httpSrv.Close()

	c := client.New(httpSrv.URL)
	ctx := context.Background()
	before, err := c.ListSkills(ctx)
	if err != nil {
		t.Fatalf("ListSkills: %v", err)
	}
	if len(before) != 0 {
		t.Fatalf("expected no skills to start, got %d", len(before))
	}

	// A skill installed while the daemon is running.
	if err := os.MkdirAll(filepath.Join(skillDir, "late-arrival"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "late-arrival", "SKILL.md"),
		[]byte("---\nname: late-arrival\ndescription: installed after startup\n---\n# Late\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sess, err := c.CreateSession(ctx, "general-purpose")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if _, err := c.SendMessage(ctx, sess.ID, "/reset-skills"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	// The send is a 202 and the command runs on the turn's own goroutine,
	// so the listing is polled rather than read once.
	deadline := time.Now().Add(3 * time.Second)
	for {
		after, err := c.ListSkills(ctx)
		if err != nil {
			t.Fatalf("ListSkills: %v", err)
		}
		if len(after) == 1 && after[0].Name == "late-arrival" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("skills after reset = %+v, want the one installed mid-run", after)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
