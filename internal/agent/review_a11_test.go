package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"localcode/internal/config"
	"localcode/internal/rdp"
	"localcode/internal/sshterm"
	"localcode/internal/tools"
)

// Review A11.

// Windows reads computer names in any case, and so do rdp_connect rules:
// "*prod*" refuses DB-PROD-1, the model's connect and the person's
// connection alike.
func TestAnRDPRuleCoversTheComputerInAnyCase(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	loop.Config.AddPermissionRuleRuntime(config.RDPConnectToolName, config.PermissionRule{Match: "*prod*", Decision: "deny"})
	ctx := rdpCtx(t)
	for _, host := range []string{"db-prod-1", "DB-PROD-1", "Db-Prod-1"} {
		if res := execRDP(t, loop, ctx, map[string]any{"action": "connect", "host": host}); !res.Refused {
			t.Errorf("connect to %s: %q", host, res.Content)
		}
	}
	if len(f.connects) != 0 {
		t.Errorf("connects: %+v", f.connects)
	}
	f.add(rdp.Conn{ID: "r9", Session: "s1", Host: "DB-PROD-2", Port: 3389, By: rdp.ByPerson, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	res := execRDP(t, loop, ctx, map[string]any{"action": "screenshot", "connection": "r9"})
	if !res.Refused || !strings.Contains(res.Content, "denies") {
		t.Errorf("a screenshot of the person's connection to DB-PROD-2: refused=%v %q", res.Refused, res.Content)
	}
}

// A port given for a bare IPv6 address goes after it in brackets.
func TestConnectPutsABareIPv6AddressInBrackets(t *testing.T) {
	loop := sshLoop(t)
	loop.Config.SetSSHRuntime(true)
	var asks []tools.Ask
	reg := tools.NewRegistry(func(_ context.Context, a tools.Ask) (bool, error) { asks = append(asks, a); return false, nil })
	reg.Register(NewSSHTool(loop))
	loop.Tools = reg
	if _, err := loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	ctx := WithSessionID(context.Background(), "s1")
	for _, c := range []struct {
		host, user string
		want       string
	}{
		{"::1", "me", "me@[::1]:2222"},
		{"me@fe80::1", "", "me@[fe80::1]:2222"},
		{"[::1]", "me", "me@[::1]:2222"},
		{"host.example", "me", "me@host.example:2222"},
	} {
		asks = nil
		execSSH(t, loop, ctx, map[string]any{"action": "connect", "host": c.host, "user": c.user, "port": 2222})
		if len(asks) != 1 || asks[0].Subject != c.want {
			t.Errorf("connect host %q user %q port 2222 asks %+v, want %q", c.host, c.user, asks, c.want)
		}
	}
}

// toolServer answers every request at once, and records the tools each
// offered, by the text of its last user message.
func toolServer(t *testing.T) (*httptest.Server, func(prompt string) []string) {
	t.Helper()
	var mu sync.Mutex
	seen := map[string][]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
			Tools    []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		last := ""
		for _, m := range body.Messages {
			if s, ok := m["content"].(string); ok && m["role"] == "user" {
				last = s
			}
		}
		names := []string{}
		for _, tl := range body.Tools {
			names = append(names, tl.Function.Name)
		}
		mu.Lock()
		seen[last] = names
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"done\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		w.(http.Flusher).Flush()
	}))
	t.Cleanup(srv.Close)
	return srv, func(p string) []string {
		mu.Lock()
		defer mu.Unlock()
		return seen[p]
	}
}

// ssh is offered in a task's session in the turns the task manager starts,
// background and synchronous, whose end ends the task's terminals. A turn
// started there another way, a message sent to the session after the task
// ended, is not offered it: nothing would end what it opened, and the
// conversation's model may not close a task's terminal.
func TestSSHIsOfferedInATasksSessionOnlyToTheTasksTurn(t *testing.T) {
	srv, toolsFor := toolServer(t)
	loop, tasks := newBackgroundLoop(t, srv.URL)
	home := t.TempDir()
	loop.SSH = sshterm.NewManager(sshterm.Options{Home: home, DataDir: filepath.Join(home, "data"), LocalUser: "me"})
	t.Cleanup(func() { loop.SSH.CloseAll("test over", true) })
	loop.Config.SetSSHRuntime(true)
	loop.Tools.Register(NewSSHTool(loop))
	// An agent of the person's own with no tool list: every tool its turn
	// is offered goes to the model.
	loop.Config.Agents = map[string]config.AgentConfig{"worker": {Description: "does the work"}}
	if _, err := loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	ctx := WithSessionID(context.Background(), "s1")
	if res := launch(t, loop.Tools, ctx, "worker", "background turn"); res.IsError {
		t.Fatal(res.Content)
	}
	taskID := spawnedTask(t, loop, "s1")
	waitForTaskStatus(t, loop, "s1", taskID)
	if got := toolsFor("background turn"); !slices.Contains(got, SSHToolName) {
		t.Errorf("a background task's turn was offered %v, without ssh", got)
	}
	if _, err := tasks.SpawnSync(ctx, "s1", "worker", "sync turn"); err != nil {
		t.Fatal(err)
	}
	if got := toolsFor("sync turn"); !slices.Contains(got, SSHToolName) {
		t.Errorf("a sub-agent's turn was offered %v, without ssh", got)
	}
	if err := loop.SendMessage(WithSessionID(context.Background(), taskID), taskID, "worker", "later turn"); err != nil {
		t.Fatal(err)
	}
	got := toolsFor("later turn")
	if got == nil {
		t.Fatal("the later turn never reached the model")
	}
	if slices.Contains(got, SSHToolName) {
		t.Errorf("a turn in ended task %s's session was offered ssh", taskID)
	}
}

// rdp_input rules too: a deny written "PC-PROD:*" refuses a click in a
// connection to pc-prod.
func TestAnRDPInputRuleCoversTheComputerInAnyCase(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	loop.Config.AddPermissionRuleRuntime(config.RDPInputToolName, config.PermissionRule{Match: "PC-PROD:*", Decision: "deny"})
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc-prod", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 1024, Height: 700})
	ctx := rdpCtx(t)
	if res := execRDP(t, loop, ctx, map[string]any{"action": "screenshot"}); res.IsError {
		t.Fatal(res.Content)
	}
	if res := execRDP(t, loop, ctx, map[string]any{"action": "click", "x": 10, "y": 20}); !res.Refused {
		t.Errorf("a click in pc-prod under rdp_input deny PC-PROD:*: %q", res.Content)
	}
	if len(f.input) != 0 {
		t.Errorf("sent %+v", f.input)
	}
}
