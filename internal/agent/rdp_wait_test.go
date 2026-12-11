package agent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/config"
	"localcode/internal/rdp"
	"localcode/internal/tools"
)

// A remote desktop call whose conversation is not shown, in a turn that
// started with the tool, while a window on screen draws the strip: it
// goes on in a connection drawn out of sight (rdp.Host.Park). A new
// connection, and every call where the window cannot park one (an older
// localcode's), waits for the conversation to be shown again.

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
	f.noPark = true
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
	go func() { done <- execRDP(t, loop, turn, map[string]any{"action": "screenshot"}) }()
	untilWaiting(t, f, "s1")
	select {
	case res := <-done:
		t.Fatalf("returned while not shown: %+v", res)
	case <-time.After(30 * time.Millisecond):
	}
	f.setViewing("s1", true)
	select {
	case res := <-done:
		if res.IsError || !strings.Contains(res.Content, "Screenshot of connection r1") {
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
	f.noPark = true
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	turn := rdpTurnCtx(t, loop)
	f.setViewing("s1", false)
	f.setWatching(true)

	wait := func(ctx context.Context, end func()) tools.Result {
		t.Helper()
		done := make(chan tools.Result, 1)
		go func() { done <- execRDP(t, loop, ctx, map[string]any{"action": "screenshot"}) }()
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
	res = execRDP(t, loop, turn, map[string]any{"action": "screenshot"})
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
	f.noPark = true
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

// On the window of an older localcode, which cannot park, a call out of
// sight waits before anything else, as it did before: nothing is asked
// or marked as using a remote desktop out of sight, nothing is refused
// for what the connection was doing at the switch, and every check is
// made after the wait.
func TestOnAnOlderWindowACallWaitsBeforeAnythingElse(t *testing.T) {
	rdpFastWait(t)
	var mu sync.Mutex
	askedAway := 0
	var f *fakeRDP
	var loop *Loop
	loop, f = rdpLoop(t, func(tools.Ask) bool {
		if !f.Viewing("s1") {
			mu.Lock()
			askedAway++
			mu.Unlock()
		}
		return true
	})
	f.noPark = true
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600, PersonAt: time.Now().UnixMilli()})
	turn := rdpTurnCtx(t, loop)
	f.setViewing("s1", false)
	f.setWatching(true)

	// The person had just worked in it: the call waits, not refused.
	ctx, cancel := context.WithCancel(turn)
	done := make(chan tools.Result, 1)
	go func() { done <- execRDP(t, loop, ctx, map[string]any{"action": "screenshot"}) }()
	untilWaiting(t, f, "s1")
	cancel()
	if res := <-done; !strings.Contains(res.Content, "cancelled") {
		t.Errorf("a screenshot: %+v", res)
	}

	// Input: no question out of sight, and a deny rule added during the
	// wait refuses it.
	f.mu.Lock()
	f.conns[0].PersonAt = 0
	f.waited = nil
	f.mu.Unlock()
	go func() { done <- execRDP(t, loop, turn, map[string]any{"action": "key", "keys": "Enter"}) }()
	untilWaiting(t, f, "s1")
	loop.Config.AddPermissionRuleRuntime(config.RDPConnectToolName, config.PermissionRule{Match: "pc:3389", Decision: "deny"})
	f.setViewing("s1", true)
	select {
	case res := <-done:
		if !res.Refused {
			t.Errorf("input to a host denied during the wait: %+v", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("still waiting after the conversation was shown")
	}
	parks, _, using, inputs := f.record()
	mu.Lock()
	asked := askedAway
	mu.Unlock()
	if asked != 0 || len(using) != 0 || len(parks) != 0 || inputs != 0 {
		t.Errorf("asked out of sight %d times, marked using %v, parked %v, sent %d inputs", asked, using, parks, inputs)
	}
}

// A window that cannot say whether it parks fails the call at once, as
// it did before the question was asked: the call does not wait for a
// conversation it could go on without.
func TestOutOfSightAFailedStateIsReportedNotWaitedOut(t *testing.T) {
	rdpFastWait(t)
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	turn := rdpTurnCtx(t, loop)
	f.switchAway()
	f.setWatching(true)
	f.mu.Lock()
	f.stateErr = errors.New("the window did not answer")
	f.mu.Unlock()
	res := execRDP(t, loop, turn, map[string]any{"action": "screenshot"})
	if !res.IsError || !strings.Contains(res.Content, "the window did not answer") {
		t.Errorf("a failed state: %+v", res)
	}
	if w := f.everWaited(); len(w) != 0 {
		t.Errorf("waited %v", w)
	}
}

func (f *fakeRDP) record() (parks, shows, using []string, inputs int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.parks...), append([]string(nil), f.shows...), append([]string(nil), f.using...), len(f.input)
}

// switchAway is the window showing another conversation: the panel no
// longer shows s1's connections.
func (f *fakeRDP) switchAway() {
	f.setViewing("s1", false)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		if c.Session == "s1" {
			c.Shown = false
		}
	}
}

func TestAPinnedRDPCallGoesOnOutOfSightInAParkedConnection(t *testing.T) {
	rdpFastWait(t)
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	turn := rdpTurnCtx(t, loop)
	f.switchAway()
	f.setWatching(true)
	if res := execRDP(t, loop, turn, map[string]any{"action": "screenshot"}); res.IsError || !strings.Contains(res.Content, "Screenshot of connection r1") {
		t.Fatalf("a screenshot out of sight: %+v", res)
	}
	if res := execRDP(t, loop, turn, map[string]any{"action": "click", "x": 10, "y": 20}); res.IsError {
		t.Fatalf("a click out of sight: %+v", res)
	}
	if res := execRDP(t, loop, turn, map[string]any{"action": "list"}); res.IsError || !strings.Contains(res.Content, "r1") {
		t.Fatalf("a list out of sight: %+v", res)
	}
	parks, shows, using, inputs := f.record()
	if len(parks) != 1 || parks[0] != "r1" {
		t.Errorf("parked %v", parks)
	}
	// The panel shows another conversation: nothing asks it to show s1's.
	if len(shows) != 0 {
		t.Errorf("asked the panel to show %v", shows)
	}
	if inputs != 1 {
		t.Errorf("sent %d inputs", inputs)
	}
	// Each call marks the conversation, and the connection once picked;
	// input again after its question.
	if strings.Join(using, " ") != "s1/ s1/r1 s1/ s1/r1 s1/ s1/r1 s1/" {
		t.Errorf("marked %v", using)
	}
	if w := f.everWaited(); len(w) != 0 {
		t.Errorf("waited %v", w)
	}
	// Without the strip, nothing goes on.
	f.setWatching(false)
	if res := execRDP(t, loop, turn, map[string]any{"action": "screenshot"}); !res.Refused || !strings.Contains(res.Content, "no desktop window shows this conversation") {
		t.Errorf("without the strip: %+v", res)
	}
}

// A new connection waits, before its question too: Windows asks the
// person for its password, so they are asked about it with the
// conversation in front of them. A switch during the question waits
// the same way.
func TestANewConnectionWaitsForItsConversationToBeShown(t *testing.T) {
	rdpFastWait(t)
	var mu sync.Mutex
	asks := 0
	during := func() {}
	loop, f := rdpLoop(t, func(tools.Ask) bool {
		mu.Lock()
		asks++
		mu.Unlock()
		during()
		return true
	})
	turn := rdpTurnCtx(t, loop)
	f.switchAway()
	f.setWatching(true)
	done := make(chan tools.Result, 1)
	go func() { done <- execRDP(t, loop, turn, map[string]any{"action": "connect", "host": "pc"}) }()
	untilWaiting(t, f, "s1")
	f.mu.Lock()
	connects := len(f.connects)
	f.mu.Unlock()
	mu.Lock()
	asked := asks
	mu.Unlock()
	if connects != 0 || asked != 0 {
		t.Fatalf("out of sight: connected %d times, asked %d times", connects, asked)
	}
	f.setViewing("s1", true)
	select {
	case res := <-done:
		if res.IsError {
			t.Errorf("after the conversation was shown: %+v", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("still waiting after the conversation was shown")
	}

	// Switched away while the question is open: it waits again.
	f.mu.Lock()
	f.connects = nil
	f.waited = nil
	f.mu.Unlock()
	during = func() {
		during = func() {}
		f.switchAway()
	}
	go func() { done <- execRDP(t, loop, turn, map[string]any{"action": "connect", "host": "pc2"}) }()
	untilWaiting(t, f, "s1")
	f.mu.Lock()
	connects = len(f.connects)
	f.mu.Unlock()
	if connects != 0 {
		t.Fatal("connected after a switch during its question")
	}
	f.setViewing("s1", true)
	select {
	case res := <-done:
		if res.IsError {
			t.Errorf("after the conversation was shown: %+v", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("still waiting after the conversation was shown")
	}
}

// Out of sight the person's hold and their own work keep the model out
// before anything is parked, and a picture of a parked connection while
// the desktop window is minimized is refused for that reason.
func TestOutOfSightTheModelStaysOutOfWhatThePersonHas(t *testing.T) {
	rdpFastWait(t)
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	turn := rdpTurnCtx(t, loop)
	f.switchAway()
	f.setWatching(true)
	f.mu.Lock()
	f.held["r1"] = true
	f.mu.Unlock()
	if res := execRDP(t, loop, turn, map[string]any{"action": "screenshot"}); !res.Refused || !strings.Contains(res.Content, "the user holds connection r1") {
		t.Errorf("held: %+v", res)
	}
	f.mu.Lock()
	f.held["r1"] = false
	f.mu.Unlock()
	f.set("r1", func(c *rdp.Conn) { c.PersonAt = time.Now().UnixMilli() })
	if res := execRDP(t, loop, turn, map[string]any{"action": "screenshot"}); !res.Refused || !strings.Contains(res.Content, "the user is working in connection r1") {
		t.Errorf("the person working in it: %+v", res)
	}
	if parks, _, _, _ := f.record(); len(parks) != 0 {
		t.Errorf("parked %v for a connection the person has", parks)
	}
	f.set("r1", func(c *rdp.Conn) { c.PersonAt = 0 })
	f.mu.Lock()
	f.iconic = true
	f.mu.Unlock()
	if res := execRDP(t, loop, turn, map[string]any{"action": "screenshot"}); !res.Refused || !strings.Contains(res.Content, "the desktop window is minimized") {
		t.Errorf("minimized: %+v", res)
	}
}

// A switch while the question was open: the input goes on out of sight.
func TestInputWhoseQuestionOutlivedTheSwitchGoesOnOutOfSight(t *testing.T) {
	rdpFastWait(t)
	during := func() {}
	loop, f := rdpLoop(t, func(tools.Ask) bool { during(); return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	turn := rdpTurnCtx(t, loop)
	f.setWatching(true)
	during = f.switchAway
	res := execRDP(t, loop, turn, map[string]any{"action": "key", "keys": "Enter"})
	if res.IsError {
		t.Fatalf("input after a switch during its question: %+v", res)
	}
	parks, _, using, inputs := f.record()
	if inputs != 1 || len(parks) != 1 {
		t.Errorf("sent %d inputs, parked %v", inputs, parks)
	}
	if strings.Join(using, " ") != "s1/ s1/r1" {
		t.Errorf("marked %v", using)
	}
	if w := f.everWaited(); len(w) != 0 {
		t.Errorf("waited %v", w)
	}
}
