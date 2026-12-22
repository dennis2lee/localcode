package daemon

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/agent"
	"localcode/internal/events"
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

// Deleting only the run that is going answers that it is deleted, and
// tells every client, whatever the booking keeps.
func TestDeletingAGoingRunSaysSo(t *testing.T) {
	for _, keep := range []int{0, 3} {
		model, calls, release := heldModelServer(t)
		d := newTestDaemon(t, model.URL)
		srv := httptest.NewServer(d.Handler())
		sched := agent.NewScheduler(context.Background(), d.Loop)
		if _, err := d.Loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
			t.Fatal(err)
		}
		e, err := sched.Add("s1", "general-purpose", "go", time.Now().Add(20*time.Millisecond),
			agent.RepeatOptions{Rule: when.Repeat{Every: 1, Unit: when.UnitHour}, Keep: keep})
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return calls.Load() > 0 })
		told, unsub := d.daemonEvents.subscribe()
		heard := make(chan bool, 1)
		go func() { // read as it comes: a full buffer drops events
			yes := false
			for ev := range told {
				yes = yes || ev.Type == events.TypeSessionDeleted && ev.Data["session"] == "s1-"+e.ID+"-run1"
			}
			heard <- yes
		}()
		run := "s1-" + e.ID + "-run1"
		if code, body := deleteRequest(t, srv.URL+"/api/sessions/"+run); code != http.StatusNoContent {
			t.Errorf("keep=%d: %d %s", keep, code, body)
		}
		unsub()
		if !<-heard {
			t.Errorf("keep=%d: no client was told", keep)
		}
		if code, _ := deleteRequest(t, srv.URL+"/api/sessions/"+run); code != http.StatusNotFound {
			t.Errorf("keep=%d: deleting it again: %d", keep, code)
		}
		sched.Disarm()
		release()
		srv.Close()
		model.Close()
	}
}

// Deleting a conversation is refused while a turn somebody started runs
// in one of its tasks, and nothing goes.
func TestDeletingIsRefusedWhileATaskHasATurn(t *testing.T) {
	d := treeOf(t)
	if !d.turns.begin("task-1", func() {}) {
		t.Fatal("begin")
	}
	if code, body := deleteRequest(t, d.srv.URL+"/api/sessions/s1"); code != http.StatusConflict || !strings.Contains(body, "task-1") {
		t.Errorf("%d %s", code, body)
	}
	if n := len(d.Loop.Store.AllSessions()); n != 2 {
		t.Errorf("%d sessions left by a refused delete", n)
	}
	d.turns.end("task-1")
	deleteSession(t, d.srv.URL, "s1")
	if n := len(d.turns.running()); n != 0 {
		t.Errorf("%d turn slots still held after the delete", n)
	}
}

// A message sent to a task while its conversation is being deleted is
// refused. It started a turn that nothing stopped and nothing cleared.
func TestATaskTakesNoMessageWhileItIsBeingDeleted(t *testing.T) {
	d := treeOf(t)
	if _, err := d.Tasks.Spawn("s1", "general-purpose", "HOLD"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(d.lastAsked(), "HOLD") })
	letGo, busy := d.turns.holdUnder("s1", []string{"s1", "task-1"})
	if busy != "" {
		t.Fatal(busy)
	}
	resp := post(t, d.srv, "/api/sessions/task-1/messages", `{"text":"more"}`)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("a message to a held session: %d", resp.StatusCode)
	}
	if _, busy := d.turns.holdUnder("s1", []string{"other", "task-1"}); busy != "task-1" {
		t.Errorf("held twice, busy %q", busy)
	}
	letGo()
	if n := len(d.turns.anyBusy([]string{"s1", "task-1"})); n != 0 {
		t.Error("the slot was not let go")
	}
	deleteSession(t, d.srv.URL, "s1")
}

// tree is conversation s1 with a finished background task in it, both with
// something said, in a store on disk. A prompt with HOLD in it is answered
// once held is closed.
type tree struct {
	*Daemon
	srv      *httptest.Server
	modelURL string
	held     chan struct{}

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
	tr.modelURL = model.URL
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

// A task goes on from what it had said while its conversation is still
// archived, and in a daemon that started with it archived.
func TestATaskRemembersWhereverItsConversationIs(t *testing.T) {
	d := treeOf(t)
	if resp := post(t, d.srv, "/api/sessions/s1/archive", ""); resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	remembers := func(when string) {
		t.Helper()
		if last := d.lastAsked(); !strings.Contains(last, "question for task-1") || !strings.Contains(last, "the answer") {
			t.Errorf("%s: the task forgot what it had said: %s", when, last)
		}
	}
	if err := d.Loop.SendMessage(context.Background(), "task-1", "general-purpose", "while archived"); err != nil {
		t.Fatal(err)
	}
	remembers("archived")

	again, warnings, err := session.LoadAllFromDisk(d.Loop.Store.Dir())
	if err != nil || len(warnings) != 0 {
		t.Fatal(err, warnings)
	}
	defer again.Close()
	d2 := newTestDaemonOver(t, again, d.modelURL)
	d2.Loop.RehydrateAll()
	srv := httptest.NewServer(d2.Handler())
	defer srv.Close()
	if resp := post(t, srv, "/api/sessions/s1/retrieve", ""); resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	if err := d2.Loop.SendMessage(context.Background(), "task-1", "general-purpose", "after a restart"); err != nil {
		t.Fatal(err)
	}
	remembers("restarted")
}

// Retrieving a conversation leaves a turn going in one of its tasks as it
// is. The turn's history was built again from the log, which did not have
// its call to a tool yet, and the model was sent a result of no call.
func TestRetrievingLeavesATasksTurnAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.txt")
	var mu sync.Mutex
	var second string
	mock := mockModelServer(t, path)
	defer mock.Close()
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"role":"tool"`) {
			mu.Lock()
			second = string(b)
			mu.Unlock()
		}
		resp, err := http.Post(mock.URL, "application/json", bytes.NewReader(b))
		if err != nil {
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "text/event-stream")
		io.Copy(w, resp.Body)
	}))
	defer model.Close()
	d := newTestDaemon(t, model.URL)
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()
	for _, s := range []struct{ id, parent string }{{"s1", ""}, {"task-1", "s1"}} {
		if _, err := d.Loop.Store.CreateSession(s.id, s.parent, "general-purpose", s.parent == ""); err != nil {
			t.Fatal(err)
		}
	}
	ended := make(chan error, 1)
	go func() { ended <- d.Loop.SendMessage(context.Background(), "task-1", "general-purpose", "write it") }()
	perm := ""
	waitFor(t, func() bool {
		_ = d.Loop.Store.EventsBack("task-1", func(ev events.Event) bool {
			if ev.Type == events.TypePermissionRequest {
				perm, _ = ev.Data["id"].(string)
			}
			return perm == ""
		})
		return perm != ""
	})
	if resp := post(t, srv, "/api/sessions/s1/retrieve", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("retrieve: %d", resp.StatusCode)
	}
	d.Broker.Resolve(perm, true, "")
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(second, `"tool_calls"`) {
		t.Errorf("the model was sent a tool's result and no call: %s", second)
	}
}

// Archiving a conversation with a run still going in it, one whose booking
// was cancelled, leaves the run what it was asked, and frees it when the
// run ends. The next request to the model had the prompt no more.
func TestArchivingLeavesARunWhatItWasAsked(t *testing.T) {
	d := treeOf(t)
	sched := agent.NewScheduler(context.Background(), d.Loop)
	defer sched.Disarm()
	e, err := sched.Add("s1", "general-purpose", "HOLD this", time.Now().Add(20*time.Millisecond), agent.RepeatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(d.lastAsked(), "HOLD") })
	run := "s1-" + e.ID + "-run1"
	if !sched.Cancel("s1", e.ID) {
		t.Fatal("cancel")
	}
	if resp := post(t, d.srv, "/api/sessions/s1/archive", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("archive: %d", resp.StatusCode)
	}
	if _, err := d.Loop.Store.Get(run); err != nil {
		t.Fatal(err)
	}
	close(d.held)
	waitFor(t, func() bool { return d.Tasks.RunningFor("s1") == 0 })
	if held := d.inMemory(run); len(held) != 0 {
		t.Errorf("%v still held once the run ended", held)
	}
	if n := strings.Count(d.lastAsked(), "HOLD this"); n != 1 {
		t.Errorf("the run's last request has its prompt %d times: %s", n, d.lastAsked())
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
