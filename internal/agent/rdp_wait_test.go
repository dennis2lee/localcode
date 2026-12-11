package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"localcode/internal/rdp"
	"localcode/internal/tools"
)

// A remote desktop call whose conversation is not shown, in a turn that
// started with the tool, waits for it to be shown again while a window on
// screen says it waits: Windows draws nothing for a connection that is
// not on screen, so the work cannot go on out of sight.

func (f *fakeRDP) setViewing(s string, on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.viewing[s] = on
}

func (f *fakeRDP) setWatching(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.watching = on
}

func (f *fakeRDP) isWaiting(s string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.waiting[s]
}

func (f *fakeRDP) everWaited() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.waited...)
}

// untilWaiting returns once the conversation is marked waiting, failing
// the test after two seconds.
func untilWaiting(t *testing.T, f *fakeRDP, s string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !f.isWaiting(s) {
		if time.Now().After(deadline) {
			t.Fatalf("%s never marked waiting", s)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func rdpFastWait(t *testing.T) {
	oldMax, oldPoll := rdpWaitMax, rdpWaitPoll
	rdpWaitMax, rdpWaitPoll = 5*time.Second, 5*time.Millisecond
	t.Cleanup(func() { rdpWaitMax, rdpWaitPoll = oldMax, oldPoll })
}

// rdpTurnCtx is a turn's context pinned at its start, as Run pins it.
func rdpTurnCtx(t *testing.T, loop *Loop) context.Context {
	return loop.pinRDP(rdpCtx(t), "s1")
}

func TestAPinnedRDPCallWaitsForItsConversationToBeShown(t *testing.T) {
	rdpFastWait(t)
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	turn := rdpTurnCtx(t, loop)
	offered := func(ctx context.Context) bool { return !loop.hiddenTools(ctx)[RDPToolName] }

	f.setViewing("s1", false)
	// With no window on screen to say it waits, it is refused at once.
	res := execRDP(t, loop, turn, map[string]any{"action": "list"})
	if !res.Refused || !strings.Contains(res.Content, "no desktop window shows this conversation") {
		t.Fatalf("no strip: %+v", res)
	}
	if w := f.everWaited(); len(w) != 0 {
		t.Errorf("marked waiting with no window to say so: %v", w)
	}
	if !offered(turn) {
		t.Error("the turn lost the tool at the switch")
	}

	f.setWatching(true)
	done := make(chan tools.Result, 1)
	go func() { done <- execRDP(t, loop, turn, map[string]any{"action": "list"}) }()
	untilWaiting(t, f, "s1")
	select {
	case res := <-done:
		t.Fatalf("returned while not shown: %+v", res)
	case <-time.After(30 * time.Millisecond):
	}
	f.setViewing("s1", true)
	select {
	case res := <-done:
		if res.IsError || !strings.Contains(res.Content, "r1") {
			t.Errorf("after the conversation was shown: %+v", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("still waiting after the conversation was shown")
	}
	if f.isWaiting("s1") {
		t.Error("still marked waiting after it went on")
	}

	// A turn that started out of sight does not wait.
	f.setViewing("s1", false)
	fresh := rdpTurnCtx(t, loop)
	before := len(f.everWaited())
	res = execRDP(t, loop, fresh, map[string]any{"action": "list"})
	if !res.Refused || !strings.Contains(res.Content, "no desktop window shows this conversation") {
		t.Errorf("a turn that started out of sight: %+v", res)
	}
	if offered(fresh) {
		t.Error("a turn that started out of sight is offered the tool")
	}
	// Nor a call without a turn's pin, nor one under another
	// conversation's.
	if res := execRDP(t, loop, rdpCtx(t), map[string]any{"action": "list"}); !res.Refused {
		t.Errorf("a call outside a turn: %+v", res)
	}
	if _, err := loop.Store.CreateSession("s2", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if res := execRDP(t, loop, WithSessionID(turn, "s2"), map[string]any{"action": "list"}); !res.Refused {
		t.Errorf("another conversation's call under the pin: %+v", res)
	}
	if got := len(f.everWaited()); got != before {
		t.Errorf("%d calls that may not wait waited", got-before)
	}
}

func TestAnRDPWaitEndsWithAReason(t *testing.T) {
	rdpFastWait(t)
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	turn := rdpTurnCtx(t, loop)
	f.setViewing("s1", false)
	f.setWatching(true)

	wait := func(ctx context.Context, end func()) tools.Result {
		t.Helper()
		done := make(chan tools.Result, 1)
		go func() { done <- execRDP(t, loop, ctx, map[string]any{"action": "list"}) }()
		untilWaiting(t, f, "s1")
		end()
		select {
		case res := <-done:
			if f.isWaiting("s1") {
				t.Error("still marked waiting after the wait ended")
			}
			return res
		case <-time.After(2 * time.Second):
			t.Fatal("the wait did not end")
		}
		return tools.Result{}
	}

	// The last window saying it waits goes.
	res := wait(turn, func() { f.setWatching(false) })
	if !res.Refused || !strings.Contains(res.Content, "no desktop window shows this conversation") {
		t.Errorf("the strip gone: %+v", res)
	}
	f.setWatching(true)
	// The setting turned off.
	res = wait(turn, func() { loop.Config.SetRDPRuntime(false) })
	if !res.Refused || !strings.Contains(res.Content, "remote desktops are off") {
		t.Errorf("the setting off: %+v", res)
	}
	loop.Config.SetRDPRuntime(true)
	// The turn stopped.
	ctx, cancel := context.WithCancel(turn)
	res = wait(ctx, cancel)
	if !res.IsError || res.Content != tools.CancelledResult().Content {
		t.Errorf("the turn stopped: %+v", res)
	}
	// Too long.
	rdpWaitMax = 50 * time.Millisecond
	res = execRDP(t, loop, turn, map[string]any{"action": "list"})
	if !res.Refused || !strings.Contains(res.Content, "no desktop window shows this conversation") || !strings.Contains(res.Content, "waited 50ms") {
		t.Errorf("waited too long: %+v", res)
	}
	if f.isWaiting("s1") {
		t.Error("still marked waiting after it gave up")
	}
}

func TestInputWhoseQuestionOutlivedTheSwitchWaitsToo(t *testing.T) {
	rdpFastWait(t)
	during := func() {}
	loop, f := rdpLoop(t, func(tools.Ask) bool { during(); return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	turn := rdpTurnCtx(t, loop)
	f.setWatching(true)
	// The person switches away while the question is open, and comes
	// back.
	during = func() {
		f.setViewing("s1", false)
		go func() {
			untilWaiting(t, f, "s1")
			f.setViewing("s1", true)
		}()
	}
	res := execRDP(t, loop, turn, map[string]any{"action": "key", "keys": "Enter"})
	if res.IsError {
		t.Fatalf("input after the conversation was shown again: %+v", res)
	}
	f.mu.Lock()
	sent := len(f.input)
	f.mu.Unlock()
	if sent != 1 {
		t.Errorf("sent %d inputs", sent)
	}
	if w := f.everWaited(); len(w) != 1 || w[0] != "s1" {
		t.Errorf("waited %v", w)
	}
}
