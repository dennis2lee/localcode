package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/events"
	"localcode/internal/sshterm"
)

// A task works over SSH in terminals of its own, in the SSH panel of the
// conversation that started it. It sees only those; the conversation's
// model reads them and does not type in them; they end when the task does.

// taskSessions makes conversation s1, its task task-1, and task-1's own
// task task-2.
func taskSessions(t *testing.T, loop *Loop) {
	t.Helper()
	for _, s := range [][2]string{{"s1", ""}, {"task-1", "s1"}, {"task-2", "task-1"}} {
		if _, err := loop.Store.CreateSessionIn(s[0], s[1], "", "", s[1] == ""); err != nil {
			t.Fatal(err)
		}
	}
}

// taskTurnCtx is a turn the task manager started in task id's session.
func taskTurnCtx(id string) context.Context {
	return withTaskTurn(WithSessionID(context.Background(), id), id)
}

// silentServer accepts TCP connections and never says anything, so a
// terminal opened to it stays connecting until it is ended.
func silentServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		mu.Lock()
		for _, c := range conns {
			c.Close()
		}
		mu.Unlock()
	})
	return "me@" + ln.Addr().String()
}

func TestATaskIsOfferedSSHUnderAConversationSomebodyWatches(t *testing.T) {
	loop := sshLoop(t)
	loop.Config.SetSSHRuntime(true)
	taskSessions(t, loop)
	offered := func(ctx context.Context) bool { return !loop.hiddenTools(ctx)[SSHToolName] }

	for _, id := range []string{"s1", "task-1", "task-2"} {
		if !offered(taskTurnCtx(id)) {
			t.Errorf("not offered to %s", id)
		}
	}
	if offered(withLaunchedUnattended(taskTurnCtx("task-1"))) {
		t.Error("offered to a task a scheduled run launched")
	}
	// A turn in a task's session that the task manager did not start (a
	// message sent to it after the task ended): nothing would end the
	// terminals it opened.
	if offered(WithSessionID(context.Background(), "task-1")) {
		t.Error("offered to a turn in task-1's session the task manager did not start")
	}
	if offered(withTaskTurn(WithSessionID(context.Background(), "task-2"), "task-1")) {
		t.Error("offered in task-2's session under task-1's turn")
	}
	if !offered(WithSessionID(context.Background(), "s1")) {
		t.Error("not offered to the conversation's own turn")
	}
	// A chain that cannot be followed to the conversation at its top.
	if _, err := loop.Store.CreateSessionIn("orphan", "gone", "", "", false); err != nil {
		t.Fatal(err)
	}
	if offered(WithSessionID(context.Background(), "orphan")) {
		t.Error("offered to a task whose conversation cannot be found")
	}
	if s, ok := loop.sshScope("task-2"); !ok || s.panel != "s1" || s.owner != "task-2" {
		t.Errorf("task-2's scope %+v %v, want panel s1 owned by task-2", s, ok)
	}
	if s, ok := loop.sshScope("s1"); !ok || s.panel != "s1" || s.owner != "" {
		t.Errorf("s1's scope %+v %v", s, ok)
	}
}

func TestABackgroundTaskOfAnUnattendedTurnIsMarkedAtAnyDepth(t *testing.T) {
	srv := backgroundServer(t)
	defer srv.Close()
	_, tasks := newBackgroundLoop(t, srv.URL)
	attended := WithSessionID(context.Background(), "s1")
	if launchedUnattended(tasks.childContext(attended, "")) {
		t.Fatal("a task of an attended turn is marked unattended")
	}
	child := tasks.childContext(WithUnattended(attended), "")
	if !launchedUnattended(child) {
		t.Fatal("a task of a scheduled run is not marked")
	}
	if !launchedUnattended(tasks.childContext(child, "")) {
		t.Fatal("that task's own task is not marked")
	}
}

func TestATaskWorksOnlyInTerminalsItOpened(t *testing.T) {
	loop := sshLoop(t)
	allowAll(loop)
	loop.Config.SetSSHRuntime(true)
	taskSessions(t, loop)
	addr := silentServer(t)
	theirs, err := loop.SSH.Open("s1", addr, sshterm.ByModel)
	if err != nil {
		t.Fatal(err)
	}
	ctx := taskTurnCtx("task-1")

	if res := execSSH(t, loop, ctx, map[string]any{"action": "list"}); res.Content != "No SSH terminals of this task." {
		t.Fatalf("list before connecting: %q", res.Content)
	}
	res := execSSH(t, loop, ctx, map[string]any{"action": "read", "terminal": theirs.ID})
	if !res.IsError || !strings.Contains(res.Content, `no terminal "`+theirs.ID+`" of this task`) {
		t.Fatalf("the conversation's terminal by id: %+v", res)
	}
	if res := execSSH(t, loop, ctx, map[string]any{"action": "read"}); !res.IsError || !strings.Contains(res.Content, "this task has no SSH terminal") {
		t.Fatalf("the default with none of its own: %+v", res)
	}

	// connect opens it in the conversation's panel, owned by the task.
	cctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	execSSH(t, loop, cctx, map[string]any{"action": "connect", "host": strings.TrimPrefix(addr, "me@"), "user": "me"})
	if got := loop.SSH.List("task-1"); len(got) != 0 {
		t.Fatalf("%d terminals in the task's own session, which no panel shows", len(got))
	}
	// The connect was stopped by its deadline, which removes the
	// terminal; open one as connect does, to go on.
	mine, err := loop.SSH.OpenOwned("s1", "task-1", addr, sshterm.ByModel, "")
	if err != nil {
		t.Fatal(err)
	}
	list := execSSH(t, loop, ctx, map[string]any{"action": "list"}).Content
	if !strings.HasPrefix(list, mine.ID+",") || strings.Contains(list, theirs.ID+",") || strings.Contains(list, "opened by task") {
		t.Fatalf("the task's list: %q", list)
	}
	if res := execSSH(t, loop, ctx, map[string]any{"action": "read"}); res.IsError || !strings.HasPrefix(res.Content, mine.ID+",") {
		t.Fatalf("the task's default: %+v", res)
	}
	// Another task's terminal is no more the task's than the
	// conversation's is.
	if res := execSSH(t, loop, taskTurnCtx("task-2"), map[string]any{"action": "read", "terminal": mine.ID}); !res.IsError {
		t.Fatalf("task-2 read task-1's terminal: %q", res.Content)
	}
}

func TestAConnectFromATaskOpensInTheConversationsPanel(t *testing.T) {
	loop := sshLoop(t)
	allowAll(loop)
	loop.Config.SetSSHRuntime(true)
	taskSessions(t, loop)
	addr := silentServer(t)
	ctx := taskTurnCtx("task-2")

	done := make(chan struct{})
	go func() {
		defer close(done)
		execSSH(t, loop, ctx, map[string]any{"action": "connect", "host": strings.TrimPrefix(addr, "me@"), "user": "me"})
	}()
	var term *sshterm.Terminal
	deadline := time.Now().Add(5 * time.Second)
	for term == nil && time.Now().Before(deadline) {
		if got := loop.SSH.List("s1"); len(got) == 1 {
			term = got[0]
		}
		time.Sleep(10 * time.Millisecond)
	}
	if term == nil {
		t.Fatal("no terminal in the conversation's panel")
	}
	if term.Owner != "task-2" {
		t.Fatalf("owner %q, want task-2", term.Owner)
	}
	loop.endTaskTerminals("task-2")
	<-done
}

func TestTheConversationReadsATasksTerminalAndDoesNotTypeInIt(t *testing.T) {
	loop := sshLoop(t)
	allowAll(loop)
	loop.Config.SetSSHRuntime(true)
	taskSessions(t, loop)
	theirs, err := loop.SSH.OpenOwned("s1", "task-1", silentServer(t), sshterm.ByModel, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithSessionID(context.Background(), "s1")

	list := execSSH(t, loop, ctx, map[string]any{"action": "list"}).Content
	if !strings.Contains(list, theirs.ID+",") || !strings.Contains(list, "opened by task task-1: read and wait work in it, input does not") {
		t.Fatalf("the conversation's list: %q", list)
	}
	for _, in := range []map[string]any{
		{"action": "run", "command": "true"},
		{"action": "type", "text": "x"},
		{"action": "key", "keys": "ctrl+c"},
		{"action": "close"},
	} {
		in["terminal"] = theirs.ID
		res := execSSH(t, loop, ctx, in)
		if !res.IsError || !res.Refused || !strings.Contains(res.Content, "was opened by task task-1") {
			t.Errorf("%s in a task's terminal: %+v", in["action"], res)
		}
	}
	if theirs.Info().State == sshterm.StateEnded {
		t.Fatal("the conversation's close ended the task's terminal")
	}
	if res := execSSH(t, loop, ctx, map[string]any{"action": "read", "terminal": theirs.ID}); res.IsError {
		t.Fatalf("read of a task's terminal: %q", res.Content)
	}
	// Its default is never the task's terminal.
	if res := execSSH(t, loop, ctx, map[string]any{"action": "read"}); !res.IsError || !strings.Contains(res.Content, "this conversation has no SSH terminal") {
		t.Fatalf("the conversation's default with only a task's terminal: %+v", res)
	}
}

// holdingServer answers every request at once, except a task's "say
// hold", which it answers only after release is closed; arrived gets one
// value when that request comes.
func holdingServer(t *testing.T, arrived chan<- struct{}, release <-chan struct{}) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if s, ok := m["content"].(string); ok && m["role"] == "user" && s == "say hold" {
				select {
				case arrived <- struct{}{}:
				default:
				}
				<-release
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"done\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		w.(http.Flusher).Flush()
	}))
	t.Cleanup(srv.Close)
	return srv
}

func spawnedTask(t *testing.T, loop *Loop, parent string) string {
	t.Helper()
	all, err := loop.Store.Events(parent, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range all {
		if ev.Type == events.TypeTaskSpawned {
			id, _ := ev.Data["task_id"].(string)
			return id
		}
	}
	t.Fatal("no task.spawned")
	return ""
}

func TestATasksEndEndsItsTerminals(t *testing.T) {
	for _, background := range []bool{true, false} {
		t.Run(fmt.Sprintf("background=%v", background), func(t *testing.T) {
			arrived, release := make(chan struct{}, 1), make(chan struct{})
			srv := holdingServer(t, arrived, release)
			loop, tasks := newBackgroundLoop(t, srv.URL)
			home := t.TempDir()
			loop.SSH = sshterm.NewManager(sshterm.Options{Home: home, DataDir: filepath.Join(home, "data"), LocalUser: "me"})
			t.Cleanup(func() { loop.SSH.CloseAll("test over", true) })
			if _, err := loop.Store.CreateSession("s1", "", "explore", true); err != nil {
				t.Fatal(err)
			}
			ctx := WithSessionID(context.Background(), "s1")

			syncDone := make(chan struct{})
			if background {
				close(syncDone)
				if res := launch(t, loop.Tools, ctx, "explore", "say hold"); res.IsError {
					t.Fatal(res.Content)
				}
			} else {
				go func() {
					defer close(syncDone)
					if _, err := tasks.SpawnSync(ctx, "s1", "explore", "say hold"); err != nil {
						t.Error(err)
					}
				}()
			}
			select {
			case <-arrived:
			case <-time.After(5 * time.Second):
				t.Fatal("the task's turn never reached the model")
			}
			taskID := spawnedTask(t, loop, "s1")
			term, err := loop.SSH.OpenOwned("s1", taskID, silentServer(t), sshterm.ByModel, "")
			if err != nil {
				t.Fatal(err)
			}
			mine, err := loop.SSH.Open("s1", silentServer(t), sshterm.ByModel)
			if err != nil {
				t.Fatal(err)
			}
			if term.Info().State == sshterm.StateEnded {
				t.Fatal("ended before the task did")
			}
			close(release)
			<-syncDone
			waitForTaskStatus(t, loop, "s1", taskID)
			if got := term.Info(); got.State != sshterm.StateEnded || got.Reason != "task "+taskID+" ended" {
				t.Fatalf("the task's terminal after its end: %s (%s)", got.State, got.Reason)
			}
			if len(loop.SSH.List("s1")) != 2 {
				t.Fatal("the ended task's terminal left the panel")
			}
			if mine.Info().State == sshterm.StateEnded {
				t.Fatal("the task's end ended the conversation's own terminal")
			}
		})
	}
}
