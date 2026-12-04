package daemon

import (
	"context"
	"net/http"
	"testing"
	"time"

	"localcode/internal/agent"
	"localcode/internal/events"
)

// Deleting a repeat from the panel deletes every run transcript it kept,
// and the tasks those runs started. It deleted only the latest: a repeat
// keeps several, and the older ones stayed on disk where nothing listed
// them. The conversation and its other children stay. A turn the person
// started in one of the runs refuses it.
func TestDeletingARepeatDeletesEveryRunItKept(t *testing.T) {
	d, srv := archiveDaemon(t)
	d.Loop.Schedules = agent.NewScheduler(context.Background(), d.Loop)
	t.Cleanup(func() { d.Loop.Schedules.Disarm() })
	store := d.Loop.Store

	if _, err := store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	runs := []string{"s1-sched-1-run1", "s1-sched-1-run2", "s1-sched-1-run3"}
	for _, id := range append(append([]string(nil), runs...), "s1-other") {
		if _, err := store.CreateSession(id, "s1", "general-purpose", false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.CreateSession("s1-sched-1-run1-task", runs[0], "general-purpose", false); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Append("s1", events.TypeScheduleCreated, map[string]any{
		"id": "sched-1", "at": time.Now().Add(-3 * time.Hour).Format(time.RFC3339), "prompt": "check the queue",
		"agent": "general-purpose", "repeat_every": 1, "repeat_unit": "hour", "keep": -1,
	}); err != nil {
		t.Fatal(err)
	}
	for i, run := range runs {
		if _, err := store.Append("s1", events.TypeScheduleStatus, map[string]any{
			"id": "sched-1", "status": "done", "run_session": run, "runs": i + 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Append("s1", events.TypeScheduleStatus, map[string]any{
		"id": "sched-1", "status": "pending", "at": time.Now().Add(time.Hour).Format(time.RFC3339), "runs": 3,
	}); err != nil {
		t.Fatal(err)
	}
	d.Loop.Schedules.Restore([]string{"s1"}, time.Now())
	if e, ok := d.Loop.Schedules.Get("s1", "sched-1"); !ok || len(e.History) != 3 {
		t.Fatalf("the booking was rebuilt as %+v", e)
	}

	// A turn the person started in an older run refuses the delete, and
	// nothing goes.
	if !d.turns.begin(runs[0], func() {}) {
		t.Fatal("begin")
	}
	if code, body := deleteRequest(t, srv.URL+"/api/sessions/s1/schedules/sched-1"); code != http.StatusConflict {
		t.Fatalf("delete during a turn in a run: %d %s", code, body)
	}
	for _, id := range runs {
		if _, err := store.Get(id); err != nil {
			t.Fatalf("%s went while a turn ran in %s", id, runs[0])
		}
	}
	if _, ok := d.Loop.Schedules.Get("s1", "sched-1"); !ok {
		t.Fatal("the booking went")
	}
	d.turns.end(runs[0])
	// And one in a task a run started.
	if !d.turns.begin("s1-sched-1-run1-task", func() {}) {
		t.Fatal("begin")
	}
	if code, body := deleteRequest(t, srv.URL+"/api/sessions/s1/schedules/sched-1"); code != http.StatusConflict {
		t.Fatalf("delete during a turn in a run's task: %d %s", code, body)
	}
	if _, err := store.Get("s1-sched-1-run1-task"); err != nil {
		t.Fatal("the task went while a turn ran in it")
	}
	d.turns.end("s1-sched-1-run1-task")

	if code, body := deleteRequest(t, srv.URL+"/api/sessions/s1/schedules/sched-1"); code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", code, body)
	}
	for _, id := range append(append([]string(nil), runs...), "s1-sched-1-run1-task") {
		if _, err := store.Get(id); err == nil {
			t.Errorf("%s is still there", id)
		}
	}
	for _, id := range []string{"s1", "s1-other"} {
		if _, err := store.Get(id); err != nil {
			t.Errorf("%s was deleted: %v", id, err)
		}
	}
}

// A run is claimed once however often the booking's history names it. A
// run that failed before its session was made is recorded with the run
// before it, and the delete then claimed that run twice and refused
// itself for good.
func TestABookingsRunsAreEachNamedOnce(t *testing.T) {
	got := scheduleRuns(agent.Scheduled{History: []string{"r1", "r1", "r2"}, RunSession: "r2"})
	if len(got) != 2 || got[0] != "r1" || got[1] != "r2" {
		t.Errorf("runs %v, want [r1 r2]", got)
	}
}
