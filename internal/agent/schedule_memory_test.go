package agent

import (
	"context"
	"testing"
	"time"

	"localcode/internal/provider"
)

// heldIn is how many sessions the loop still holds a history for.
func heldIn(l *Loop) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return max(len(l.messages), len(l.turnCheckpoints))
}

// A run the retention cap deletes goes from memory with its session. Only
// the session went: a repeat left one history behind for every run it
// had ever pruned, and deleting the conversation did not find them.
func TestAPrunedRunLeavesNothingInMemory(t *testing.T) {
	for _, keep := range []int{0, 2} {
		sched, _, sid, id := repeatingSetup(t, hourly(keep))
		l := sched.loop
		for range 8 {
			sched.fire(sid, id)
		}
		if n := heldIn(l); n != keep {
			t.Errorf("keep=%d: the loop holds %d histories after 8 runs", keep, n)
		}
		if n := len(sched.runs); n != 0 {
			t.Errorf("keep=%d: %d runs still on the books", keep, n)
		}
	}
}

// A run whose background task is still going is left for the next prune:
// the cap is on transcripts, and is no reason to stop work.
func TestPruningLeavesARunWhoseTaskIsGoing(t *testing.T) {
	sched, _, sid, id := repeatingSetup(t, hourly(1))
	l := sched.loop
	l.Tasks = NewTaskManager(context.Background(), l, 1)
	sched.fire(sid, id)
	first := runSessionID(sid, id, 1)
	if _, err := l.Store.CreateSession("task-1", first, "general-purpose", false); err != nil {
		t.Fatal(err)
	}
	l.Tasks.mu.Lock()
	l.Tasks.cancels["task-1"] = func() { t.Error("the task was stopped") }
	l.Tasks.mu.Unlock()

	sched.fire(sid, id)
	if _, err := l.Store.Get(first); err != nil {
		t.Fatal("the run was pruned under its task")
	}
	if e, _ := sched.Get(sid, id); len(e.History) != 2 || e.History[0] != first {
		t.Fatalf("history %v, want the run kept in it to be tried again", e.History)
	}

	l.Tasks.mu.Lock()
	delete(l.Tasks.cancels, "task-1")
	l.Tasks.mu.Unlock()
	sched.fire(sid, id)
	for _, gone := range []string{first, "task-1", runSessionID(sid, id, 2)} {
		if _, err := l.Store.Get(gone); err == nil {
			t.Errorf("%s is still there once the task ended", gone)
		}
	}
	if e, _ := sched.Get(sid, id); len(e.History) != 1 {
		t.Errorf("history %v, want the last run alone", e.History)
	}
}

// heldProvider answers no turn: it says when one asked, and how the ask
// ended.
type heldProvider struct {
	asked chan struct{}
	ended chan error
}

func (p *heldProvider) Chat(ctx context.Context, _ provider.ChatRequest) (<-chan provider.StreamEvent, error) {
	p.asked <- struct{}{}
	<-ctx.Done()
	p.ended <- ctx.Err()
	return nil, ctx.Err()
}

// Deleting a conversation stops the scheduled run going in it and waits
// for it, as it does for a background task. The run went on working, and
// put its history back in memory when it ended.
func TestDeletingAConversationStopsItsScheduledRun(t *testing.T) {
	for _, keep := range []int{0, 5} {
		p := &heldProvider{asked: make(chan struct{}, 1), ended: make(chan error, 1)}
		l := loopWithProvider(t, p)
		l.Tasks = NewTaskManager(context.Background(), l, 1)
		if _, err := l.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
			t.Fatal(err)
		}
		sched := NewScheduler(context.Background(), l)
		e, err := sched.Add("s1", "general-purpose", "go", time.Now().Add(time.Hour), hourly(keep))
		if err != nil {
			t.Fatal(err)
		}
		fired := make(chan struct{})
		go func() { sched.fire("s1", e.ID); close(fired) }()
		<-p.asked

		stopped := make(chan struct{})
		go func() {
			_, release := l.StopSessionTree("s1")
			select {
			case <-p.ended:
			default:
				t.Errorf("keep=%d: the delete went on while the run was still asking the model", keep)
			}
			_ = l.Store.DeleteTree("s1")
			sched.ForgetSession("s1")
			release()
			close(stopped)
		}()
		select {
		case <-stopped:
		case <-time.After(10 * time.Second):
			t.Fatalf("keep=%d: the delete never ended", keep)
		}
		<-fired
		if n := len(l.Store.AllSessions()); n != 0 {
			t.Errorf("keep=%d: %d sessions left", keep, n)
		}
		if n := heldIn(l); n != 0 {
			t.Errorf("keep=%d: the loop holds %d histories of a deleted conversation", keep, n)
		}
		sched.mu.Lock()
		if len(sched.timers) != 0 || len(sched.entries) != 0 || len(sched.runs) != 0 {
			t.Errorf("keep=%d: the scheduler holds %d timers, %d bookings, %d runs", keep, len(sched.timers), len(sched.entries), len(sched.runs))
		}
		sched.mu.Unlock()
	}
}

// A moment that comes while the conversation is being deleted or archived
// starts nothing: the session of a run made then was in no tree the delete
// had read. The booking waits, for an archive that is refused.
func TestARunDoesNotStartInAConversationBeingPutAway(t *testing.T) {
	sched, p, sid, id := repeatingSetup(t, hourly(5))
	l := sched.loop
	_, release := l.ClaimSessionTree(sid)
	sched.fire(sid, id)
	if n := len(l.Store.AllSessions()); n != 1 || p.count() != 0 {
		t.Fatalf("a run started under the claim: %d sessions, %d model calls", n, p.count())
	}
	if e, _ := sched.Get(sid, id); e.Status != SchedulePending || e.Error != "" {
		t.Fatalf("the booking is %q (%s), want it waiting", e.Status, e.Error)
	}
	sched.mu.Lock()
	armed := sched.timers[key(sid, id)] != nil
	sched.mu.Unlock()
	if !armed {
		t.Fatal("nothing is armed to try again")
	}
	release()
	deadline := time.Now().Add(10 * time.Second)
	for p.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if p.count() == 0 {
		t.Fatal("the run was lost to an archive that was refused")
	}
	// The run under way reads the store the test is about to close.
	for time.Now().Before(deadline) {
		if e, _ := sched.Get(sid, id); e.Runs == 1 && e.Status == SchedulePending {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the run did not end")
}
