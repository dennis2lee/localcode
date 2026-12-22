package daemon

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/agent"
	"localcode/internal/session"
	"localcode/internal/tools"
	"localcode/internal/when"
)

// Deleting stops the scheduled run going in a conversation, through each
// of the ways to delete one. It answered at once and the run went on
// asking the model and using its tools for a conversation that was gone.
func TestDeletingStopsAScheduledRun(t *testing.T) {
	for _, c := range []struct {
		name, path string
		left       int // sessions
	}{
		{"the conversation", "/api/sessions/s1", 0},
		{"every conversation", "/api/sessions", 0},
		{"the booking", "/api/sessions/s1/schedules/", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			model, calls, release := heldModelServer(t)
			defer model.Close()
			defer release()
			d := newTestDaemon(t, model.URL)
			srv := httptest.NewServer(d.Handler())
			defer srv.Close()
			sched := agent.NewScheduler(context.Background(), d.Loop)
			defer sched.Disarm()
			if _, err := d.Loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
				t.Fatal(err)
			}
			e, err := sched.Add("s1", "general-purpose", "go", time.Now().Add(20*time.Millisecond),
				agent.RepeatOptions{Rule: when.Repeat{Every: 1, Unit: when.UnitHour}, Keep: 3})
			if err != nil {
				t.Fatal(err)
			}
			waitFor(t, func() bool { return calls.Load() > 0 })

			path := c.path
			if strings.HasSuffix(path, "/") {
				path += e.ID
			}
			if code, body := deleteRequest(t, srv.URL+path); code != http.StatusNoContent {
				t.Fatalf("delete: %d %s", code, body)
			}
			if n := d.Tasks.RunningFor("s1"); n != 0 {
				t.Errorf("%d runs still counted as going once the delete answered", n)
			}
			if n := len(d.Loop.Store.AllSessions()); n != c.left {
				t.Errorf("%d sessions left, want %d", n, c.left)
			}
			before := calls.Load()
			release()
			time.Sleep(150 * time.Millisecond)
			if after := calls.Load(); after != before {
				t.Errorf("the run made %d more model calls after the delete", after-before)
			}
		})
	}
}

// tree is conversation s1 with a finished background task in it, both with
// something said, in a store on disk. A prompt with HOLD in it is answered
// once held is closed.
type tree struct {
	*Daemon
	srv  *httptest.Server
	held chan struct{}

	mu    sync.Mutex
	asked []string
}

func (tr *tree) lastAsked() string {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return tr.asked[len(tr.asked)-1]
}

// inMemory is what the loop holds for a session: each of its maps that has
// the session's id in it.
func (tr *tree) inMemory(id string) []string {
	var held []string
	loop := reflect.ValueOf(tr.Loop).Elem()
	for i := range loop.NumField() {
		f := loop.Field(i)
		if f.Kind() == reflect.Map && f.Type().Key().Kind() == reflect.String && f.MapIndex(reflect.ValueOf(id)).IsValid() {
			held = append(held, loop.Type().Field(i).Name)
		}
	}
	return held
}

func treeOf(t *testing.T) *tree {
	t.Helper()
	tr := &tree{held: make(chan struct{})}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		tr.mu.Lock()
		tr.asked = append(tr.asked, string(b))
		tr.mu.Unlock()
		if strings.Contains(string(b), "HOLD") {
			select {
			case <-tr.held:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"the answer\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(model.Close)
	store, err := session.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	tr.Daemon = newTestDaemonOver(t, store, model.URL)
	tr.srv = httptest.NewServer(tr.Handler())
	t.Cleanup(tr.srv.Close)
	for _, s := range []struct{ id, parent string }{{"s1", ""}, {"task-1", "s1"}} {
		if _, err := store.CreateSession(s.id, s.parent, "general-purpose", s.parent == ""); err != nil {
			t.Fatal(err)
		}
		if err := tr.Loop.SendMessage(context.Background(), s.id, "general-purpose", "question for "+s.id); err != nil {
			t.Fatal(err)
		}
	}
	return tr
}

// Archiving lets go of what the background tasks of a conversation said,
// as it does of the conversation, and retrieving brings both back. Only
// the conversation's went, and only its came back after a restart.
func TestArchivingReleasesTheTasksToo(t *testing.T) {
	d := treeOf(t)
	srv := d.srv
	if !slices.Contains(d.inMemory("task-1"), "messages") {
		t.Fatalf("the task holds %v before archiving", d.inMemory("task-1"))
	}
	if resp := post(t, srv, "/api/sessions/s1/archive", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("archive: %d", resp.StatusCode)
	}
	for _, id := range []string{"s1", "task-1"} {
		if held := d.inMemory(id); len(held) != 0 {
			t.Errorf("%s: %v still held after archiving", id, held)
		}
	}
	if resp := post(t, srv, "/api/sessions/s1/retrieve", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("retrieve: %d", resp.StatusCode)
	}
	if err := d.Loop.SendMessage(context.Background(), "task-1", "general-purpose", "and then?"); err != nil {
		t.Fatal(err)
	}
	if last := d.lastAsked(); !strings.Contains(last, "question for task-1") || !strings.Contains(last, "the answer") {
		t.Errorf("the task forgot what it had said: %s", last)
	}
}

// Archiving is refused while something in the tree uses what archiving
// lets go of: a turn in a task's own session, and a run a task booked.
func TestArchivingIsRefusedWhileATaskIsInUse(t *testing.T) {
	d := treeOf(t)
	srv := d.srv
	refused := func(what, want string) {
		t.Helper()
		resp := post(t, srv, "/api/sessions/s1/archive", "")
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), want) {
			t.Errorf("%s: %d %s", what, resp.StatusCode, body)
		}
	}
	if !d.turns.begin("task-1", func() {}) {
		t.Fatal("begin")
	}
	refused("a turn in a task", "task-1")
	d.turns.end("task-1")

	sched := agent.NewScheduler(context.Background(), d.Loop)
	defer sched.Disarm()
	if _, err := sched.Add("task-1", "general-purpose", "HOLD", time.Now().Add(20*time.Millisecond), agent.RepeatOptions{}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(d.lastAsked(), "HOLD") })
	refused("a run a task booked", `"schedules"`)
	close(d.held)
	waitFor(t, func() bool { return len(sched.RunningIn("task-1")) == 0 && d.Tasks.RunningFor("s1") == 0 })
	if !slices.Contains(d.inMemory("task-1"), "messages") {
		t.Error("a refused archive let the task's history go")
	}

	if resp := post(t, srv, "/api/sessions/s1/archive", ""); resp.StatusCode != http.StatusOK {
		t.Errorf("with nothing going: %d", resp.StatusCode)
	}
}

// A background task that ended and was never collected holds nothing up:
// nobody writes to its conversation any more. Counted as work, it kept an
// in-place update waiting for the whole of its timeout, with the
// conversation refused all the while.
func TestAnUncollectedTaskDoesNotHoldAnUpdate(t *testing.T) {
	d := treeOf(t)
	id, err := d.Tasks.SpawnBackground(context.Background(), "s1", "general-purpose", "look", "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return !slices.Contains(d.Tasks.Running(), id) && d.Tasks.RunningFor("s1") == 0 })
	if owned := d.OwnedSessions(); len(owned) != 0 {
		t.Errorf("an update would wait for %v", owned)
	}
}

// Deleting a conversation forgets the files it read.
func TestDeletingForgetsTheFilesRead(t *testing.T) {
	d := treeOf(t)
	srv := d.srv
	forgot := map[string]int{}
	d.Loop.Tools.Files = guardSpy{tools.NewFileGuard(agent.SessionIDFromContext), forgot}
	if resp := post(t, srv, "/api/sessions/s1/archive", ""); resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	if len(forgot) != 0 {
		t.Errorf("archiving forgot the files of %v: a retrieved conversation is not told what changed", forgot)
	}
	deleteSession(t, srv.URL, "s1")
	if forgot["s1"] == 0 || forgot["task-1"] == 0 {
		t.Errorf("deleted, and forgot only %v", forgot)
	}
}

type guardSpy struct {
	tools.FileGuard
	forgot map[string]int
}

func (g guardSpy) Forget(id string) {
	g.forgot[id]++
	g.FileGuard.(interface{ Forget(string) }).Forget(id)
}
