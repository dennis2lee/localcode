package agent

import (
	"context"
	"strings"
	"testing"
	"time"
)

// The window's startup update stands this daemon's bookings down before
// the new version starts, so a booking due while the new one starts runs
// once. When the new one does not start, this daemon goes on serving and
// Rearm puts the bookings back: one whose moment passed while nothing was
// armed is missed, with the reason, and one still ahead runs. (Found by
// review.)
func TestRearmPutsTheBookingsBackAfterANewVersionDidNotStart(t *testing.T) {
	loop := scheduleLoop(t)
	const sid = "s1"
	if _, err := loop.Store.CreateSession(sid, "", "general-purpose", true); err != nil {
		t.Fatalf("create session: %v", err)
	}
	sched := NewScheduler(context.Background(), loop)
	t.Cleanup(func() { sched.Disarm() })
	// Far enough ahead that neither fires before Disarm, however slow the
	// machine; which of them has passed is decided by the moment handed to
	// Rearm, not by the clock. On whole seconds, because the log keeps
	// whole seconds and Rearm reads the moments back from it.
	passed, err := sched.Add(sid, "general-purpose", "run the tests", time.Now().Add(2*time.Second).Truncate(time.Second), RepeatOptions{})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	ahead, err := sched.Add(sid, "general-purpose", "run them again", passed.At.Add(time.Second), RepeatOptions{})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	sched.Disarm()
	if e, _ := sched.Get(sid, passed.ID); e.Status != SchedulePending {
		t.Fatalf("a booking ran before the stand-down: %q", e.Status)
	}
	// Rearmed after the first booking's moment and before the second's.
	sched.Rearm(passed.At.Add(500 * time.Millisecond))

	e, _ := sched.Get(sid, passed.ID)
	if e.Status != ScheduleMissed || !strings.Contains(e.Error, "being updated") {
		t.Errorf("the booking whose moment passed is %q (%q), want %q with the reason", e.Status, e.Error, ScheduleMissed)
	}
	if e, _ := sched.Get(sid, ahead.ID); e.Status != SchedulePending {
		t.Errorf("the booking still ahead is %q after Rearm, want %q", e.Status, SchedulePending)
	}
	waitForStatus(t, sched, sid, ahead.ID, ScheduleDone)
	// The one booking that ran is the one still ahead: the passed one was
	// not run late.
	if n := len(loop.Store.Children(sid)); n != 1 {
		t.Errorf("%d runs after Rearm, want 1: a booking whose moment passed was run late", n)
	}
}
