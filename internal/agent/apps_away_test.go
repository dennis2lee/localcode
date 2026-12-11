package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/appctl"
	"localcode/internal/appctl/appctltest"
	"localcode/internal/provider"
	"localcode/internal/tools"
)

// A turn that started with apps keeps them when the window switches to
// another conversation, while a window on this computer draws the strip
// of work out of sight (Manager.Watching); and input that takes the
// front waits for the person to leave the keyboard and mouse alone.

// callTurn is a call in a turn's own context, which a test pins as the
// turn's start does, without stamping the conversation shown.
func (w *appsWorld) callTurn(t *testing.T, ctx context.Context, in map[string]any) tools.Result {
	t.Helper()
	b, _ := json.Marshal(in)
	return w.loop.Tools.Call(ctx, AppsToolName, b, "")
}

// switchAway moves the clock past the conversation's last poll, as a
// window that switched to another conversation leaves it.
func (w *appsWorld) switchAway() {
	w.clk.add(appctl.ViewingFresh + time.Second)
}

const appsNoStrip = "no localcode window on this computer is on screen"

func TestATurnKeepsAppsAfterASwitchWhileAWindowShowsTheStrip(t *testing.T) {
	w := newAppsWorld(t)
	tg := w.connect(t, notepadWin(1))
	w.setAnswer(true, ScopeSession)
	old := appsAwayWait
	appsAwayWait = 0
	t.Cleanup(func() { appsAwayWait = old })
	offered := func(ctx context.Context) bool { return !w.loop.hiddenTools(ctx)[AppsToolName] }

	w.m.SetViewing("s1")
	turn := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
	click := map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4}
	if res := w.callTurn(t, turn, click); res.IsError {
		t.Fatalf("a click while shown: %+v", res)
	}
	if got := w.m.Aways(); len(got) != 0 {
		t.Errorf("a call while shown marked the conversation away: %+v", got)
	}

	w.switchAway()
	// With no window drawing the strip, nothing goes on out of sight.
	if res := w.callTurn(t, turn, map[string]any{"action": "list"}); !res.Refused || !strings.Contains(res.Content, appsNoStrip) {
		t.Fatalf("a list after the switch, no strip: %+v", res)
	}
	if res := w.callTurn(t, turn, click); !res.Refused || !strings.Contains(res.Content, appsNoStrip) {
		t.Fatalf("a click after the switch, no strip: %+v", res)
	}
	// The turn is still offered the tool: it keeps what it started with.
	if !offered(turn) {
		t.Error("the turn lost the tool at the switch")
	}
	// A new turn is not.
	fresh := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
	if offered(fresh) {
		t.Error("a turn that started after the switch is offered apps")
	}

	w.m.SetWatching()
	if res := w.callTurn(t, turn, map[string]any{"action": "list"}); res.IsError {
		t.Fatalf("a list after the switch, the strip drawn: %+v", res)
	}
	if got := w.m.Aways(); len(got) != 1 || got[0].Session != "s1" || got[0].App != "" {
		t.Errorf("after a list out of sight: %+v", got)
	}
	// A read names its app too.
	if res := w.callTurn(t, turn, map[string]any{"action": "read", "app": "a1"}); res.IsError {
		t.Fatalf("a read after the switch, the strip drawn: %+v", res)
	}
	if got := w.m.Aways(); len(got) != 1 || got[0].App != "a1" {
		t.Errorf("after a read out of sight: %+v", got)
	}
	// Shown and switched away again, so the click below marks afresh.
	w.m.SetViewing("s1")
	w.switchAway()
	w.m.SetWatching()
	before := len(tg.Did("pointer"))
	if res := w.callTurn(t, turn, click); res.IsError {
		t.Fatalf("a click after the switch, the strip drawn: %+v", res)
	}
	if got := len(tg.Did("pointer")); got != before+1 {
		t.Errorf("the click out of sight sent %d", got-before)
	}
	if got := w.m.Aways(); len(got) != 1 || got[0].App != "a1" {
		t.Errorf("after a click out of sight: %+v", got)
	}
	// A turn that started after the switch is refused, strip or not.
	if res := w.callTurn(t, fresh, map[string]any{"action": "list"}); !res.Refused || !strings.Contains(res.Content, appsNotShown) {
		t.Errorf("a turn that started out of sight: %+v", res)
	}
	// A pin is for its own conversation.
	if _, err := w.loop.Store.CreateSession("s2", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if res := w.callTurn(t, WithSessionID(turn, "s2"), map[string]any{"action": "list"}); !res.Refused || !strings.Contains(res.Content, appsNotShown) {
		t.Errorf("another conversation's call under the pin: %+v", res)
	}
	// What the setting and the rest decide still decides.
	w.loop.Config.SetAppsRuntime(false)
	if res := w.callTurn(t, turn, click); !res.Refused || !strings.Contains(res.Content, "/apps on") {
		t.Errorf("apps turned off: %+v", res)
	}
	// The tool list goes by the turn's start, one answer a turn, as the
	// browser's does; the call is what refuses.
	if !offered(turn) {
		t.Error("the turn's tool list changed in the turn")
	}
	w.loop.Config.SetAppsRuntime(true)
	if res := w.callTurn(t, WithUnattended(turn), click); !res.Refused {
		t.Errorf("an unattended call: %+v", res)
	}
	// Shown again: the mark goes, and nothing is away.
	w.m.SetViewing("s1")
	if got := w.m.Aways(); len(got) != 0 {
		t.Errorf("after the conversation is shown again: %+v", got)
	}
}

func TestOutOfSightInputWaitsForThePersonToLeaveTheKeyboard(t *testing.T) {
	w := newAppsWorld(t)
	tg := w.connect(t, notepadWin(1))
	w.setAnswer(true, ScopeSession)
	old := appsAwayWait
	appsAwayWait = 0
	t.Cleanup(func() { appsAwayWait = old })
	w.m.SetViewing("s1")
	turn := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
	w.switchAway()
	w.m.SetWatching()

	// The person typed a moment ago, in another app.
	w.back.Touch(w.clk.now().Add(-(appsAwayQuiet - time.Second)))
	for _, in := range []map[string]any{
		{"action": "click", "app": "a1", "x": 3, "y": 4},
		{"action": "type", "app": "a1", "text": "hi"},
		{"action": "key", "app": "a1", "keys": "ctrl+s"},
		{"action": "focus", "app": "a1", "element": "e1"},
	} {
		res := w.callTurn(t, turn, in)
		if !res.Refused || !strings.Contains(res.Content, "the user is using this computer") || !strings.Contains(res.Content, "10 seconds") {
			t.Errorf("%v a second short of the quiet: %+v", in["action"], res)
		}
	}
	if got := tg.Did("pointer"); len(got) != 0 {
		t.Errorf("sent while the person was at the keyboard: %v", got)
	}
	// Reading does not take the front, and does not wait.
	if res := w.callTurn(t, turn, map[string]any{"action": "read", "app": "a1"}); res.IsError {
		t.Errorf("a read a second short of the quiet: %+v", res)
	}
	// Ten seconds of quiet, and it goes.
	w.clk.add(2 * time.Second)
	if res := w.callTurn(t, turn, map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4}); res.IsError {
		t.Errorf("a click after the quiet: %+v", res)
	}
	// Input waits for the quiet, up to appsAwayWait, before it is
	// refused.
	appsAwayWait = 1500 * time.Millisecond
	w.back.Touch(w.clk.now().Add(-(appsAwayQuiet - time.Second)))
	start := time.Now()
	if res := w.callTurn(t, turn, map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4}); !res.Refused {
		t.Errorf("a click a second short of the quiet, the clock still: %+v", res)
	}
	if waited := time.Since(start); waited < time.Second {
		t.Errorf("refused after %s: it did not wait for the quiet", waited)
	}
	appsAwayWait = 0
	// While shown, the quiet is the usual three seconds.
	w.m.SetViewing("s1")
	w.back.Touch(w.clk.now().Add(-(appsFrontQuiet + time.Second)))
	if res := w.callTurn(t, turn, map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4}); res.IsError {
		t.Errorf("a click while shown, four seconds after the person: %+v", res)
	}
}

func TestOutOfSightWorkStopsWhenTheStripGoesDuringAQuestion(t *testing.T) {
	w := newAppsWorld(t)
	w.connect(t, notepadWin(1))
	w.m.SetViewing("s1")
	turn := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
	w.switchAway()
	w.m.SetWatching()
	// The question is open while the last window with the strip goes
	// away (closed, or out of sight).
	w.setDuring(func() { w.clk.add(appctl.ViewingFresh + time.Second) })
	res := w.callTurn(t, turn, map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4})
	if !res.Refused || !strings.Contains(res.Content, "not any more") || !strings.Contains(res.Content, appsNoStrip) {
		t.Errorf("the strip gone during the question: %+v", res)
	}
}

// turnProbe stands in for a tool call later in a turn: the window has
// switched to another conversation by the time it runs.
type turnProbe struct{ run func(ctx context.Context) }

func (turnProbe) Name() string                            { return "probe" }
func (turnProbe) Description() string                     { return "probe" }
func (turnProbe) InputSchema() json.RawMessage            { return json.RawMessage(`{"type":"object"}`) }
func (turnProbe) RequiresPermission(json.RawMessage) bool { return false }
func (p turnProbe) Execute(ctx context.Context, _ json.RawMessage) tools.Result {
	p.run(ctx)
	return tools.Result{Content: "ok"}
}

// A turn's start records that it has apps and remote desktops, for the
// calls the model makes in it after a switch.
func TestATurnRecordsAtItsStartThatItHasAppsAndRemoteDesktops(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	prov := a03Provider(func(context.Context, provider.ChatRequest) ([]provider.StreamEvent, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			return a03Call("c1", "probe", `{}`, "tool_use"), nil
		}
		return a03Text("done"), nil
	})
	loop, _ := a03Loop(t, context.Background(), a03Config(nil, nil), prov)
	m := appctl.NewManager(appctltest.New())
	clk := &appsClock{t: time.Now()}
	m.SetClock(clk.now)
	m.SetListen("127.0.0.1", true)
	loop.Apps = m
	loop.Config.SetAppsRuntime(true)
	f := newFakeRDP()
	f.watching = true
	loop.RDP = f
	loop.Config.SetRDPRuntime(true)
	if _, err := loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	m.SetViewing("s1")
	var appsOK, appsAway, rdpWaits bool
	loop.Tools.Register(turnProbe{run: func(ctx context.Context) {
		clk.add(appctl.ViewingFresh + time.Second)
		m.SetWatching()
		f.setViewing("s1", false)
		appsOK, appsAway, _ = loop.appsReach(ctx)
		rdpWaits = loop.rdpWaits(ctx)
	}})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := loop.SendMessage(ctx, "s1", "general-purpose", "tidy the sheet"); err != nil {
		t.Fatal(err)
	}
	if calls < 2 {
		t.Fatalf("the probe was not called: %d model calls", calls)
	}
	if !appsOK || !appsAway {
		t.Errorf("apps after the switch, in a turn that started with them: ok %v, away %v", appsOK, appsAway)
	}
	if !rdpWaits {
		t.Error("a remote desktop call after the switch, in a turn that started with the tool, would not wait")
	}
}

// A click the model asks for in a conversation that switched away while
// its question was open is marked, so the strip names it.
func TestWorkAdmittedAfterASwitchMidCallIsMarked(t *testing.T) {
	w := newAppsWorld(t)
	w.connect(t, notepadWin(1))
	w.m.SetViewing("s1")
	turn := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
	w.setDuring(func() {
		w.switchAway()
		w.m.SetWatching()
	})
	if res := w.callTurn(t, turn, map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4}); res.IsError {
		t.Fatalf("a click after the switch, the strip drawn: %+v", res)
	}
	if got := w.m.Aways(); len(got) != 1 || got[0].Session != "s1" || got[0].App != "a1" {
		t.Errorf("work admitted out of sight is not marked: %+v", got)
	}
}

// The person's quiet is asked right before the input, after the page
// check, which can take seconds.
func TestOutOfSightInputAsksForTheQuietRightBeforeItIsSent(t *testing.T) {
	w := newAppsWorld(t)
	win := appsWin(9, "msedge.exe", "Example - Edge")
	win.Browser = true
	tg := w.connect(t, win)
	w.setAnswer(true, ScopeSession)
	old := appsAwayWait
	appsAwayWait = 0
	t.Cleanup(func() { appsAwayWait = old })
	w.m.SetViewing("s1")
	turn := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
	w.switchAway()
	w.m.SetWatching()
	click := map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4}
	// The pages are checked before the question, and twice before the
	// input: once waiting for the front and once holding the input lock.
	var order []string
	tg.Set(func(t *appctltest.Target) {
		t.Address = "https://example.com/"
		t.OnCall = func(call string) { order = append(order, call) }
	})
	if res := w.callTurn(t, turn, click); res.IsError {
		t.Fatalf("a click after the quiet: %+v", res)
	}
	last := -1
	for i, c := range order {
		if c == "addresses" && i < len(order)-1 && strings.HasPrefix(order[i+1], "pointer") {
			last = i
		}
	}
	if last < 0 {
		t.Fatalf("no page check right before the input: %v", order)
	}
	n, at := 0, 0
	for _, c := range order[:last+1] {
		if c == "addresses" {
			at++
		}
	}
	// The person types while the last page check runs.
	tg.Set(func(t *appctltest.Target) {
		t.OnCall = func(call string) {
			if call == "addresses" {
				n++
				if n == at {
					w.back.Touch(w.clk.now())
				}
			}
		}
	})
	before := len(tg.Did("pointer"))
	res := w.callTurn(t, turn, click)
	if !res.Refused || !strings.Contains(res.Content, "the user is using this computer") {
		t.Errorf("a click the person typed during the page check of: %+v", res)
	}
	if got := len(tg.Did("pointer")); got != before {
		t.Errorf("sent %d clicks the person typed during the page check of", got-before)
	}
}

// Nothing that can wait comes between the person's quiet and the input:
// the person typing while the last check before the input runs is seen.
func TestNothingThatCanWaitComesBetweenTheQuietAndTheInput(t *testing.T) {
	w := newAppsWorld(t)
	tg := w.connect(t, notepadWin(1))
	w.setAnswer(true, ScopeSession)
	old := appsAwayWait
	appsAwayWait = 0
	t.Cleanup(func() { appsAwayWait = old })
	w.m.SetViewing("s1")
	turn := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
	w.switchAway()
	w.m.SetWatching()
	click := map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4}
	var mu sync.Mutex
	var order []string
	note := func(c string) { mu.Lock(); order = append(order, c); mu.Unlock() }
	w.back.OnAvailable = func() { note("available") }
	tg.Set(func(t *appctltest.Target) { t.OnCall = note })
	if res := w.callTurn(t, turn, click); res.IsError {
		t.Fatalf("a click after the quiet: %+v", res)
	}
	// The last check before the input reads whether apps are available.
	at := 0
	for _, c := range order {
		if strings.HasPrefix(c, "pointer") {
			break
		}
		if c == "available" {
			at++
		}
	}
	if at == 0 {
		t.Fatalf("no check before the input: %v", order)
	}
	n := 0
	w.back.OnAvailable = func() {
		n++
		if n == at {
			w.back.Touch(w.clk.now())
		}
	}
	tg.Set(func(t *appctltest.Target) { t.OnCall = nil })
	before := len(tg.Did("pointer"))
	res := w.callTurn(t, turn, click)
	if !res.Refused || !strings.Contains(res.Content, "the user is using this computer") {
		t.Errorf("a click the person typed during the last check before: %+v", res)
	}
	if got := len(tg.Did("pointer")); got != before {
		t.Errorf("sent %d clicks the person typed during the last check before", got-before)
	}
}

// The strip going during the last page check before the input stops it.
func TestOutOfSightInputStopsWhenTheStripGoesDuringThePageCheck(t *testing.T) {
	w := newAppsWorld(t)
	win := appsWin(9, "msedge.exe", "Example - Edge")
	win.Browser = true
	tg := w.connect(t, win)
	w.setAnswer(true, ScopeSession)
	w.m.SetViewing("s1")
	turn := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
	w.switchAway()
	w.m.SetWatching()
	click := map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4}
	var order []string
	tg.Set(func(t *appctltest.Target) {
		t.Address = "https://example.com/"
		t.OnCall = func(call string) { order = append(order, call) }
	})
	if res := w.callTurn(t, turn, click); res.IsError {
		t.Fatalf("a click with the strip drawn: %+v", res)
	}
	at := 0
	for _, c := range order {
		if strings.HasPrefix(c, "pointer") {
			break
		}
		if c == "addresses" {
			at++
		}
	}
	n := 0
	tg.Set(func(t *appctltest.Target) {
		t.OnCall = func(call string) {
			if call == "addresses" {
				n++
				if n == at {
					w.clk.add(appctl.ViewingFresh + time.Second)
				}
			}
		}
	})
	before := len(tg.Did("pointer"))
	res := w.callTurn(t, turn, click)
	if !res.Refused || !strings.Contains(res.Content, appsNoStrip) {
		t.Errorf("a click whose strip went during the last page check: %+v", res)
	}
	if got := len(tg.Did("pointer")); got != before {
		t.Errorf("sent %d clicks with no strip drawn", got-before)
	}
}

// A click refused for the person's quiet out of sight has its row, so
// Hold is there before the model tries again: out of sight from its
// start, or from a switch while its question was open.
func TestARefusedOutOfSightInputIsMarked(t *testing.T) {
	for _, midCall := range []bool{false, true} {
		w := newAppsWorld(t)
		tg := w.connect(t, notepadWin(1))
		w.setAnswer(true, ScopeSession)
		old := appsAwayWait
		appsAwayWait = 0
		t.Cleanup(func() { appsAwayWait = old })
		w.m.SetViewing("s1")
		turn := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
		away := func() {
			w.switchAway()
			w.m.SetWatching()
			w.back.Touch(w.clk.now())
		}
		if midCall {
			w.setDuring(away)
		} else {
			away()
		}
		res := w.callTurn(t, turn, map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4})
		if !res.Refused || !strings.Contains(res.Content, "the user is using this computer") {
			t.Fatalf("mid-call %v: a click the person typed before: %+v", midCall, res)
		}
		if got := len(tg.Did("pointer")); got != 0 {
			t.Errorf("mid-call %v: sent %d clicks", midCall, got)
		}
		if got := w.m.Aways(); len(got) != 1 || got[0].Session != "s1" || got[0].App != "a1" {
			t.Errorf("mid-call %v: marks %+v", midCall, got)
		}
	}
}

// The backend is asked for the out-of-sight quiet where it takes the
// front, after its own checks, which can take seconds: input out of
// sight carries it, input in sight and actions that do not take the
// front do not.
func TestOutOfSightInputCarriesItsQuietToTheBackend(t *testing.T) {
	w := newAppsWorld(t)
	tg := w.connect(t, notepadWin(1))
	w.setAnswer(true, ScopeSession)
	old := appsAwayWait
	appsAwayWait = 0
	t.Cleanup(func() { appsAwayWait = old })
	var mu sync.Mutex
	var quiet []time.Duration
	tg.Set(func(t *appctltest.Target) {
		t.During = func(ctx context.Context) {
			mu.Lock()
			quiet = append(quiet, appctl.FrontQuietOf(ctx))
			mu.Unlock()
		}
	})
	got := func() time.Duration {
		mu.Lock()
		defer mu.Unlock()
		if len(quiet) == 0 {
			return -1
		}
		q := quiet[len(quiet)-1]
		quiet = nil
		return q
	}
	w.m.SetViewing("s1")
	turn := w.loop.pinApps(WithSessionID(context.Background(), "s1"), "s1")
	click := map[string]any{"action": "click", "app": "a1", "x": 3, "y": 4}
	if res := w.callTurn(t, turn, click); res.IsError {
		t.Fatalf("a click in sight: %+v", res)
	}
	if q := got(); q < 0 || q >= appsAwayQuiet {
		t.Errorf("a click in sight asked the backend for %s of quiet", q)
	}
	w.switchAway()
	w.m.SetWatching()
	for _, in := range []map[string]any{
		click,
		{"action": "type", "app": "a1", "text": "hi"},
		{"action": "focus", "app": "a1", "element": "e1"},
	} {
		if res := w.callTurn(t, turn, in); res.IsError {
			t.Fatalf("%v out of sight: %+v", in["action"], res)
		}
		if q := got(); q != appsAwayQuiet {
			t.Errorf("%v out of sight asked the backend for %s of quiet, not %s", in["action"], q, appsAwayQuiet)
		}
	}
	if res := w.callTurn(t, turn, map[string]any{"action": "invoke", "app": "a1", "element": "e1"}); res.IsError {
		t.Fatalf("an invoke out of sight: %+v", res)
	}
	if q := got(); q >= appsAwayQuiet {
		t.Errorf("an invoke, which does not take the front, asked for %s of quiet", q)
	}
}
