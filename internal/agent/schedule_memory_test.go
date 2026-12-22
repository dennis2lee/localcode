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

// And so is one a person has a turn going in.
func TestPruningLeavesARunSomebodyIsTypingIn(t *testing.T) {
	sched, _, sid, id := repeatingSetup(t, hourly(1))
	first := runSessionID(sid, id, 1)
	sched.fire(sid, id)
	ended := sched.loop.use(first)
	sched.fire(sid, id)
	if _, err := sched.loop.Store.Get(first); err != nil {
		t.Fatal("the run was pruned under a turn")
	}
	ended()
	sched.fire(sid, id)
	if _, err := sched.loop.Store.Get(first); err == nil {
		t.Error("the run is still there once the turn ended")
	}
}

// And so is one with a run going that a task of it booked. What such a
// task had booked goes with it.
func TestPruningLeavesARunWithAnotherGoingUnderIt(t *testing.T) {
	sched, _, sid, id := repeatingSetup(t, hourly(1))
	l := sched.loop
	sched.fire(sid, id)
	first := runSessionID(sid, id, 1)
	for _, s := range [][2]string{{"task-1", first}, {"task-1-s1-run1", "task-1"}} {
		if _, err := l.Store.CreateSession(s[0], s[1], "general-purpose", false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sched.Add("task-1", "general-purpose", "later", time.Now().Add(time.Hour), RepeatOptions{}); err != nil {
		t.Fatal(err)
	}
	_, nested := sched.beginRun(context.Background(), "task-1-s1-run1")
	sched.fire(sid, id)
	if _, err := l.Store.Get("task-1-s1-run1"); err != nil {
		t.Fatal("a run was deleted while it was going")
	}
	sched.endRun("task-1-s1-run1", nested)
	sched.fire(sid, id)
	if _, err := l.Store.Get(first); err == nil {
		t.Error("the run is still there once the one under it ended")
	}
	if left := sched.List("task-1"); len(left) != 0 {
		t.Errorf("bookings of a deleted task left: %+v", left)
	}
}

// The row links to a transcript that is there. With none kept, a run left
// for its task stays while the newer one goes, and the link was to that.
func TestTheRowLinksToARunThatIsThere(t *testing.T) {
	sched, _, sid, id := repeatingSetup(t, hourly(0))
	l := sched.loop
	first := runSessionID(sid, id, 1)
	var ended func()
	runBarrier = func() {
		runBarrier = nil
		ended = l.use(first) // somebody opens the run at once
	}
	t.Cleanup(func() { runBarrier = nil })
	sched.fire(sid, id)
	sched.fire(sid, id)
	if e, _ := sched.Get(sid, id); e.RunSession != first || len(e.History) != 1 {
		t.Errorf("linked to %q with %v kept", e.RunSession, e.History)
	}
	ended()
	sched.fire(sid, id)
	if e, _ := sched.Get(sid, id); e.RunSession != "" || len(e.History) != 0 {
		t.Errorf("linked to %q with %v kept", e.RunSession, e.History)
	}
}

// What a background task booked is missed when its conversation is
// archived, as what the conversation booked is. Only the conversation
// carries the flag, and the task's prompt ran.
func TestATasksBookingIsMissedInAnArchivedConversation(t *testing.T) {
	sched, p, sid, _ := repeatingSetup(t, hourly(1))
	l := sched.loop
	if _, err := l.Store.CreateSession("task-1", sid, "general-purpose", false); err != nil {
		t.Fatal(err)
	}
	e, err := sched.Add("task-1", "general-purpose", "later", time.Now().Add(time.Hour), RepeatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Store.Archive(sid); err != nil {
		t.Fatal(err)
	}
	sched.fire("task-1", e.ID)
	if got, _ := sched.Get("task-1", e.ID); got.Status != ScheduleMissed || p.count() != 0 {
		t.Errorf("%q after %d model calls", got.Status, p.count())
	}
}

// heldProvider answers no turn: it says when one asked, and how the ask
// ended.
type heldProvider struct {
	asked chan struct{}
	ended chan error
}

// heldRun is conversation s1 with a run of a booking asking the model.
// The run is let go at the end of the test, whatever stopped it or did not.
func heldRun(t *testing.T, opts RepeatOptions) (l *Loop, p *heldProvider, id string, fired chan struct{}) {
	t.Helper()
	p = &heldProvider{asked: make(chan struct{}, 1), ended: make(chan error, 1)}
	l = loopWithProvider(t, p)
	l.Tasks = NewTaskManager(context.Background(), l, 1)
	if _, err := l.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	sched := NewScheduler(ctx, l)
	e, err := sched.Add("s1", "general-purpose", "go", time.Now().Add(time.Hour), opts)
	if err != nil {
		t.Fatal(err)
	}
	fired = make(chan struct{})
	go func() { sched.fire("s1", e.ID); close(fired) }()
	t.Cleanup(func() { cancel(); <-fired; sched.Disarm() })
	select {
	case <-p.asked:
	case <-time.After(10 * time.Second):
		t.Fatal("the run never asked the model")
	}
	return l, p, e.ID, fired
}

// endedBy fails the test when done is not closed soon.
func endedBy(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s never ended", what)
	}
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
		l, p, _, fired := heldRun(t, hourly(keep))
		sched := l.Schedules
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
		endedBy(t, "the delete", stopped)
		endedBy(t, "the run", fired)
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

// Deleting a run's own session, and nothing else, is no failure of its
// booking: a repeat goes on to its next run with its count of failures as
// it was, and neither links to the transcript that went.
func TestDeletingARunIsNoFailureOfItsBooking(t *testing.T) {
	for _, repeats := range []bool{true, false} {
		var opts RepeatOptions
		if repeats {
			opts = hourly(5)
		}
		l, _, id, fired := heldRun(t, opts)
		run := runSessionID("s1", id, 1)
		_, release := l.StopSessionTree(run)
		if err := l.Store.DeleteTree(run); err != nil {
			t.Fatal(err)
		}
		release()
		endedBy(t, "the run", fired)
		e, _ := l.Schedules.Get("s1", id)
		want := ScheduleFailed
		if repeats {
			want = SchedulePending
		}
		if e.Status != want || e.Error != "the run was deleted while it was going" || e.RunSession != "" || e.Fails != 0 || len(e.History) != 0 {
			t.Errorf("repeats=%v: %+v", repeats, e)
		}
		l.Schedules.mu.Lock()
		if armed := l.Schedules.timers[key("s1", id)] != nil; armed != repeats {
			t.Errorf("repeats=%v: next run armed %v", repeats, armed)
		}
		l.Schedules.mu.Unlock()
		// The same from the log, at the next start.
		l.Schedules.Disarm()
		again := NewScheduler(context.Background(), l)
		again.Restore([]string{"s1"}, time.Now())
		r, _ := again.Get("s1", id)
		again.Disarm()
		if r.Status != want || r.Error != e.Error || r.RunSession != "" || len(r.History) != 0 || (repeats && (r.Fails != 0 || !r.At.Equal(e.At.Truncate(time.Second)))) {
			t.Errorf("repeats=%v, after a restart: %+v, was %+v", repeats, r, e)
		}
	}
}

// A delete that begins while a run is starting waits until it has a
// session, and stops it. It read the tree before, did not find the run,
// and left it going in a session under nothing.
func TestADeleteWaitsForARunThatIsStarting(t *testing.T) {
	sched, p, sid, id := repeatingSetup(t, hourly(5))
	l := sched.loop
	stopped := make(chan struct{})
	runBarrier = func() {
		runBarrier = nil
		go func() {
			_, release := l.StopSessionTree(sid)
			_ = l.Store.DeleteTree(sid)
			sched.ForgetSession(sid)
			release()
			close(stopped)
		}()
		select {
		case <-stopped:
			t.Error("the delete went past a run that was starting")
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Cleanup(func() { runBarrier = nil })
	sched.fire(sid, id)
	endedBy(t, "the delete", stopped)
	if n := len(l.Store.AllSessions()); n != 0 || heldIn(l) != 0 {
		t.Errorf("%d sessions and %d histories left; %d model calls", n, heldIn(l), p.count())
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

// The run after a deleted one has its session id, and waits until the
// delete is done with it. Its moment came while the delete still waited for
// a task of the deleted run, and it failed: the session was already there.
func TestTheNextRunWaitsForTheDeleteOfTheLast(t *testing.T) {
	sched, p, sid, id := repeatingSetup(t, hourly(5))
	l := sched.loop
	_, release := l.ClaimSessionTree(runSessionID(sid, id, 1))
	sched.fire(sid, id)
	e, _ := sched.Get(sid, id)
	if p.count() != 0 || e.Status != SchedulePending || e.Fails != 0 || e.Runs != 0 {
		t.Fatalf("%d model calls, booking %+v", p.count(), e)
	}
	// And the conversation is not left admitted into.
	claimed := make(chan struct{})
	go func() {
		_, done := l.ClaimSessionTree(sid)
		done()
		close(claimed)
	}()
	endedBy(t, "a claim on the conversation", claimed)
	release()
	sched.mu.Lock()
	again := sched.timers[key(sid, id)]
	sched.mu.Unlock()
	if again == nil || !again.Stop() {
		t.Fatal("nothing is armed to try again")
	}
	sched.fire(sid, id)
	if e, _ := sched.Get(sid, id); e.Runs != 1 || e.Fails != 0 {
		t.Errorf("after the delete: %+v", e)
	}
}

// A history is read from the log once for the turns going in a session: a
// second turn starting beside the first replaced what that had begun.
func TestAHistoryIsReadOnceForTheTurnsGoing(t *testing.T) {
	sched, _, sid, _ := repeatingSetup(t, hourly(1))
	l := sched.loop
	if err := l.SendMessage(t.Context(), sid, "general-purpose", "hello"); err != nil {
		t.Fatal(err)
	}
	l.ReleaseSessionMemory(sid)
	first := l.use(sid)
	l.recall(sid)
	if heldIn(l) != 1 {
		t.Fatal("the history did not come back")
	}
	l.mu.Lock()
	delete(l.messages, sid) // seen gone by the second, whatever it is
	l.mu.Unlock()
	second := l.use(sid)
	l.recall(sid)
	l.mu.Lock()
	again := len(l.messages[sid])
	l.mu.Unlock()
	if again != 0 {
		t.Error("the second turn read it again")
	}
	second()
	first()
	defer l.use(sid)()
	if l.recall(sid); heldIn(l) != 1 {
		t.Error("the next turn did not read it")
	}
}

// A message to a session that was deleted starts nothing. The turn went to
// the model, and what it said stayed for a session nobody has.
func TestADeletedSessionTakesNoMessage(t *testing.T) {
	sched, p, sid, _ := repeatingSetup(t, hourly(1))
	l := sched.loop
	if err := l.Store.DeleteTree(sid); err != nil {
		t.Fatal(err)
	}
	if err := l.SendMessage(t.Context(), sid, "general-purpose", "hello"); err == nil {
		t.Error("a deleted session took a message")
	}
	if p.count() != 0 || heldIn(l) != 0 || l.anyInUse([]string{sid}) {
		t.Errorf("%d model calls, %d histories", p.count(), heldIn(l))
	}
}

// What is dropped while a turn is going goes when the turn ends, and the
// turn keeps it until then: whoever started it, and whatever dropped it.
func TestATurnKeepsItsHistory(t *testing.T) {
	for _, c := range []struct {
		name string
		drop func(l *Loop, id string)
	}{
		{"archive", (*Loop).ReleaseSessionMemory},
		{"delete", (*Loop).ClearSessionState},
		{"archive, then delete", func(l *Loop, id string) { l.ReleaseSessionMemory(id); l.ClearSessionState(id) }},
	} {
		sched, _, sid, _ := repeatingSetup(t, hourly(1))
		l := sched.loop
		if err := l.SendMessage(t.Context(), sid, "general-purpose", "hello"); err != nil {
			t.Fatal(err)
		}
		outer := l.use(sid)
		inner := l.use(sid) // a command that sends a message
		c.drop(l, sid)
		inner()
		if heldIn(l) != 1 || !l.anyInUse([]string{"other", sid}) {
			t.Errorf("%s: the history went under a turn", c.name)
		}
		outer()
		if heldIn(l) != 0 || l.anyInUse([]string{sid}) {
			t.Errorf("%s: the history stayed after the turn", c.name)
		}
		c.drop(l, sid)
		l.use(sid)()
		if heldIn(l) != 0 {
			t.Errorf("%s: a session nobody uses holds a history", c.name)
		}
	}
}
