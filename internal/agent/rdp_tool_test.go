package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/config"
	"localcode/internal/rdp"
	"localcode/internal/tools"
)

// The rdp tool's offer, what it asks under which rule, and when it acts.
// The connections are the window's to test (internal/rdp, and the Windows
// workflow with Windows' own client); here a fake window stands in for
// both the panel and its connections.

type fakeRDP struct {
	mu      sync.Mutex
	conns   []*rdp.Conn
	viewing map[string]bool
	held    map[string]bool
	shows   []string
	// showMoves is whether a request to show a connection puts it on
	// screen, as a window showing the conversation does.
	showMoves bool
	// signIn is the state a new connection reaches, and why it ended.
	signIn, ended string
	input         [][]rdp.Event
	connects      []rdp.ConnectRequest
	closed        []string
	noHost        bool
	next          int
	// watching is whether a window on screen tells the person a turn
	// waits; waiting is each conversation marked waiting, and waited
	// every one ever marked.
	watching bool
	waiting  map[string]bool
	waited   []string
	// noPark is a window of an older localcode, which cannot park;
	// parks is each connection parked, and using each mark of a
	// conversation working out of sight.
	noPark bool
	parks  []string
	using  []string
	// iconic is the desktop window minimized: nothing is drawn.
	iconic bool
	// stateErr is what the window's state answers, when it fails.
	stateErr error
}

func newFakeRDP() *fakeRDP {
	return &fakeRDP{viewing: map[string]bool{"s1": true}, held: map[string]bool{}, showMoves: true, signIn: rdp.StateConnected}
}

func (f *fakeRDP) Host() rdp.Host {
	if f.noHost {
		return nil
	}
	return f
}

func (f *fakeRDP) Viewing(s string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.viewing[s]
}

func (f *fakeRDP) Show(s, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shows = append(f.shows, id)
	if !f.showMoves {
		return
	}
	for _, c := range f.conns {
		if c.Session == s {
			c.Shown = c.ID == id
		}
	}
}

func (f *fakeRDP) Watching() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.watching
}

func (f *fakeRDP) Waiting(s string, on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.waiting == nil {
		f.waiting = map[string]bool{}
	}
	if on {
		f.waited = append(f.waited, s)
		f.waiting[s] = true
		return
	}
	delete(f.waiting, s)
}

func (f *fakeRDP) Using(s, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.using = append(f.using, s+"/"+id)
}

// Park draws a connection out of sight, as the window does: one on
// screen is answered as it is.
func (f *fakeRDP) Park(_ context.Context, id string) (rdp.Conn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.noPark {
		return rdp.Conn{}, rdp.ErrUnsupported
	}
	for _, c := range f.conns {
		if c.ID == id {
			if !c.Shown && !c.Parked {
				c.Parked = true
				f.parks = append(f.parks, id)
			}
			return *c, nil
		}
	}
	return rdp.Conn{}, rdp.ErrNoConn
}

func (f *fakeRDP) Held(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.held[id]
}

func (f *fakeRDP) State(context.Context) (rdp.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stateErr != nil {
		return rdp.State{}, f.stateErr
	}
	st := rdp.State{Version: rdp.ProtocolVersion, Parks: !f.noPark}
	for _, c := range f.conns {
		st.Conns = append(st.Conns, *c)
	}
	return st, nil
}

func (f *fakeRDP) Connect(_ context.Context, req rdp.ConnectRequest) (rdp.Conn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connects = append(f.connects, req)
	f.next++
	port := req.Port
	if port == 0 {
		port = rdp.DefaultPort
	}
	c := &rdp.Conn{ID: fmt.Sprintf("r%d", f.next), Session: req.Session, Host: req.Host, Port: port, User: req.User, By: req.By, State: f.signIn, Ended: f.ended, Width: 1024, Height: 700}
	f.conns = append(f.conns, c)
	return *c, nil
}

func (f *fakeRDP) Close(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, id)
	return nil
}

func (f *fakeRDP) CloseSession(context.Context, string) error { return nil }
func (f *fakeRDP) CloseAll(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, "all")
	return nil
}

func (f *fakeRDP) Screenshot(_ context.Context, id string) (rdp.Shot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		if c.ID == id {
			if !c.Shown && !c.Parked || f.iconic {
				return rdp.Shot{}, rdp.ErrHidden
			}
			return rdp.Shot{PNG: []byte("\x89PNG fake " + id), Width: c.Width, Height: c.Height}, nil
		}
	}
	return rdp.Shot{}, rdp.ErrNoConn
}

func (f *fakeRDP) Input(_ context.Context, id string, events []rdp.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.input = append(f.input, events)
	return nil
}

// add puts a connection in the fake window.
func (f *fakeRDP) add(c rdp.Conn) *rdp.Conn {
	f.mu.Lock()
	defer f.mu.Unlock()
	cc := c
	f.conns = append(f.conns, &cc)
	return &cc
}

func (f *fakeRDP) set(id string, change func(*rdp.Conn)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		if c.ID == id {
			change(c)
		}
	}
}

// rdpLoop is a loop with the rdp tool, a fake window, and a registry
// whose questions are answered by asked.
func rdpLoop(t *testing.T, asked func(tools.Ask) bool) (*Loop, *fakeRDP) {
	t.Helper()
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	f := newFakeRDP()
	loop.RDP = f
	loop.CloseRDP = func() { _ = f.CloseAll(context.Background()) }
	reg := tools.NewRegistry(func(_ context.Context, a tools.Ask) (bool, error) { return asked(a), nil })
	reg.Resolver = tools.ComposeResolver(
		func(ctx context.Context, toolName, subject string, static bool) tools.Decision {
			return tools.Decision(loop.Config.ResolvePermissionFor(ctx, toolName, subject, static))
		},
		NewPermissionPolicy(loop.Store, loop.Config).ToolsPolicy(),
	)
	reg.Register(NewRDPTool(loop))
	loop.Tools = reg
	if _, err := loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	loop.Config.SetRDPRuntime(true)
	old := rdpShowWait
	rdpShowWait = 300 * time.Millisecond
	t.Cleanup(func() { rdpShowWait = old })
	return loop, f
}

func execRDP(t *testing.T, loop *Loop, ctx context.Context, in map[string]any) tools.Result {
	t.Helper()
	b, _ := json.Marshal(in)
	return loop.Tools.Call(ctx, RDPToolName, b, "")
}

func rdpCtx(t *testing.T) context.Context {
	return tools.WithWorkingDir(WithSessionID(context.Background(), "s1"), t.TempDir())
}

func TestRDPIsOfferedWhileOnToAWindowShowingTheConversation(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	ctx := WithSessionID(context.Background(), "s1")
	offered := func(ctx context.Context) bool { return !loop.hiddenTools(ctx)[RDPToolName] }
	if !offered(ctx) {
		t.Fatal("not offered with the setting on and a window showing the conversation")
	}
	loop.Config.SetRDPRuntime(false)
	if offered(ctx) {
		t.Error("offered with the setting off")
	}
	loop.Config.SetRDPRuntime(true)
	if offered(WithUnattended(ctx)) {
		t.Error("offered to an unattended turn")
	}
	if _, err := loop.Store.CreateSession("child", "s1", "general-purpose", false); err != nil {
		t.Fatal(err)
	}
	if offered(WithSessionID(context.Background(), "child")) {
		t.Error("offered to a sub-agent, whose connections no panel shows")
	}
	f.viewing["s1"] = false
	if offered(ctx) {
		t.Error("offered with no window showing the conversation")
	}
	res := execRDP(t, loop, ctx, map[string]any{"action": "list"})
	if !res.Refused || !strings.Contains(res.Content, "not available") {
		t.Errorf("a call with no window: %+v", res)
	}
	f.viewing["s1"] = true
	f.noHost = true
	if offered(ctx) {
		t.Error("offered with no remote desktop host")
	}
	loop.RDP = nil
	if offered(ctx) {
		t.Error("offered with no remote desktop panel at all")
	}
}

// The model passes a refusal on to the person, so the window switching
// to another conversation must read apart from the setting turned off,
// and must not read as the connections gone: they stay open.
func TestARefusalSaysWhyTheRemoteDesktopIsNotAvailable(t *testing.T) {
	const switched, stayOpen, off = "no desktop window shows this conversation", "does not close its connections", "remote desktops are off"
	says := func(t *testing.T, what string, res tools.Result, want, not string) {
		t.Helper()
		if !res.Refused || !strings.Contains(res.Content, want) || strings.Contains(res.Content, not) {
			t.Errorf("%s: want a refusal saying %q and not %q, got %+v", what, want, not, res)
		}
	}
	during := func(tools.Ask) {}
	loop, f := rdpLoop(t, func(a tools.Ask) bool { during(a); return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	ctx := rdpCtx(t)

	f.viewing["s1"] = false
	res := execRDP(t, loop, ctx, map[string]any{"action": "list"})
	says(t, "a call after the window switched away", res, switched, off)
	says(t, "a call after the window switched away", res, stayOpen, off)

	loop.Config.SetRDPRuntime(false)
	says(t, "a call with the setting off and no window", execRDP(t, loop, ctx, map[string]any{"action": "list"}), off, switched)
	f.viewing["s1"] = true
	says(t, "a call with the setting off", execRDP(t, loop, ctx, map[string]any{"action": "list"}), off, switched)
	loop.Config.SetRDPRuntime(true)

	during = func(tools.Ask) { f.mu.Lock(); f.viewing["s1"] = false; f.mu.Unlock() }
	res = execRDP(t, loop, ctx, map[string]any{"action": "key", "keys": "Enter"})
	says(t, "input whose question outlived the window showing the conversation", res, "not available any more: "+switched, off)
	if len(f.input) != 0 {
		t.Errorf("input sent after the window switched away: %v", f.input)
	}

	f.viewing["s1"] = true
	res = execRDP(t, loop, ctx, map[string]any{"action": "connect", "host": "elsewhere"})
	says(t, "a connect whose question outlived the window showing the conversation", res, "not available any more: "+switched, off)
	if len(f.connects) != 0 {
		t.Errorf("connected after the window switched away: %v", f.connects)
	}

	// Each check after a question gives its own reason, not the switch's.
	f.viewing["s1"] = true
	during = func(tools.Ask) { loop.Config.SetRDPRuntime(false) }
	res = execRDP(t, loop, ctx, map[string]any{"action": "key", "keys": "Enter"})
	says(t, "input whose question outlived the setting", res, "not available any more: "+off, switched)
	loop.Config.SetRDPRuntime(true)
	res = execRDP(t, loop, ctx, map[string]any{"action": "connect", "host": "elsewhere"})
	says(t, "a connect whose question outlived the setting", res, "not available any more: "+off, switched)
	loop.Config.SetRDPRuntime(true)
	if len(f.input) != 0 || len(f.connects) != 0 {
		t.Errorf("sent after the setting went off: input %v, connected %v", f.input, f.connects)
	}

	during = func(tools.Ask) {}
	says(t, "an unattended turn", execRDP(t, loop, WithUnattended(ctx), map[string]any{"action": "list"}), "nobody is watching", switched)
	if _, err := loop.Store.CreateSession("child", "s1", "general-purpose", false); err != nil {
		t.Fatal(err)
	}
	f.viewing["child"] = true
	says(t, "a sub-agent", execRDP(t, loop, tools.WithWorkingDir(WithSessionID(context.Background(), "child"), t.TempDir()), map[string]any{"action": "list"}), "not to delegated work", switched)
	f.noHost = true
	says(t, "no remote desktop panel", execRDP(t, loop, ctx, map[string]any{"action": "list"}), "no remote desktop panel", switched)
}

func TestConnectAsksByWhereItGoesAndWaitsForTheSignIn(t *testing.T) {
	var asks []tools.Ask
	loop, f := rdpLoop(t, func(a tools.Ask) bool { asks = append(asks, a); return true })
	ctx := rdpCtx(t)
	res := execRDP(t, loop, ctx, map[string]any{"action": "connect", "host": "build-01:4000", "user": `CORP\me`})
	if res.IsError || !strings.Contains(res.Content, "Connected: connection r1 to build-01:4000") {
		t.Fatalf("%+v", res)
	}
	if len(asks) != 1 || asks[0].Tool != config.RDPConnectToolName || asks[0].Subject != `CORP\me@build-01:4000` {
		t.Fatalf("asked %+v", asks)
	}
	if len(f.connects) != 1 || f.connects[0].By != rdp.ByModel || f.connects[0].Host != "build-01" || f.connects[0].Port != 4000 || f.connects[0].Session != "s1" {
		t.Fatalf("connected %+v", f.connects)
	}
	if len(f.shows) == 0 || f.shows[0] != "r1" {
		t.Errorf("the panel was not asked to show the new connection: %v", f.shows)
	}
}

func TestConnectRefusalsComeBeforeAnyConnection(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return false })
	ctx := rdpCtx(t)
	if res := execRDP(t, loop, ctx, map[string]any{"action": "connect", "host": "pc"}); !res.Refused {
		t.Errorf("a connection the person refused: %+v", res)
	}
	for _, in := range []map[string]any{
		{"action": "connect", "host": ""},
		{"action": "connect", "host": "피씨"},
		{"action": "connect", "host": "pc name"},
		{"action": "connect", "host": "pc:4000", "port": 5000},
		{"action": "connect", "host": "pc", "port": 70000},
		{"action": "connect", "host": "pc", "user": "a\nb"},
	} {
		if res := execRDP(t, loop, ctx, in); !res.IsError {
			t.Errorf("%v: %+v", in, res)
		}
	}
	if len(f.connects) != 0 {
		t.Errorf("connected anyway: %+v", f.connects)
	}
}

func TestADenyRuleForRDPConnectRefusesTheConnectionUnasked(t *testing.T) {
	asked := 0
	loop, f := rdpLoop(t, func(tools.Ask) bool { asked++; return true })
	loop.Config.AddPermissionRuleRuntime(config.RDPConnectToolName, config.PermissionRule{Match: "*prod*", Decision: "deny"})
	ctx := rdpCtx(t)
	res := execRDP(t, loop, ctx, map[string]any{"action": "connect", "host": "db-prod-1"})
	if !res.Refused || asked != 0 || len(f.connects) != 0 {
		t.Fatalf("%+v asked=%d connects=%v", res, asked, f.connects)
	}
	// And a connection the person opened to such a host is out of the
	// model's reach too.
	f.add(rdp.Conn{ID: "r9", Session: "s1", Host: "db-prod-2", Port: 3389, By: rdp.ByPerson, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	res = execRDP(t, loop, ctx, map[string]any{"action": "screenshot"})
	if !res.Refused || !strings.Contains(res.Content, "denies") {
		t.Errorf("a screenshot of a denied host: %+v", res)
	}
}

func TestASignInThatEndsSaysWhy(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	f.signIn, f.ended = rdp.StateEnded, "The logon attempt failed."
	res := execRDP(t, loop, rdpCtx(t), map[string]any{"action": "connect", "host": "pc"})
	if !res.IsError || !strings.Contains(res.Content, "The logon attempt failed.") {
		t.Errorf("%+v", res)
	}
}

func TestAScreenshotIsSavedAndAsksNothing(t *testing.T) {
	asked := 0
	loop, f := rdpLoop(t, func(tools.Ask) bool { asked++; return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 1024, Height: 700})
	work := t.TempDir()
	ctx := tools.WithWorkingDir(WithSessionID(context.Background(), "s1"), work)
	res := execRDP(t, loop, ctx, map[string]any{"action": "screenshot"})
	if res.IsError || asked != 0 {
		t.Fatalf("%+v asked=%d", res, asked)
	}
	if !strings.Contains(res.Content, "1024x700") || res.Snapshot == "" {
		t.Fatalf("%+v", res)
	}
	data, err := os.ReadFile(res.Snapshot)
	if err != nil || string(data) != "\x89PNG fake r1" {
		t.Fatalf("%q %v", data, err)
	}
	if filepath.Dir(res.Snapshot) != filepath.Join(work, ".localcode", "snapshots") {
		t.Errorf("saved in %s", res.Snapshot)
	}
	if !strings.Contains(res.Content, "not sent images") || len(res.Images) != 0 {
		t.Errorf("a model that is not sent images got one: %+v", res)
	}
	res = execRDP(t, loop, withViewsImages(ctx, true), map[string]any{"action": "screenshot"})
	if len(res.Images) != 1 {
		t.Errorf("a model that is sent images did not get it: %+v", res)
	}
}

func TestAPointNeedsAScreenshotOfTheViewAsItIs(t *testing.T) {
	var asks []tools.Ask
	loop, f := rdpLoop(t, func(a tools.Ask) bool { asks = append(asks, a); return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 1024, Height: 700})
	ctx := rdpCtx(t)
	click := map[string]any{"action": "click", "x": 10, "y": 20}
	if res := execRDP(t, loop, ctx, click); !res.Refused || !strings.Contains(res.Content, "screenshot") {
		t.Fatalf("a click before any screenshot: %+v", res)
	}
	if res := execRDP(t, loop, ctx, map[string]any{"action": "screenshot"}); res.IsError {
		t.Fatal(res.Content)
	}
	asks = nil
	res := execRDP(t, loop, ctx, click)
	if res.IsError || res.Content != "Clicked at (10, 20)." {
		t.Fatalf("%+v", res)
	}
	if len(asks) != 1 || asks[0].Tool != config.RDPInputToolName || asks[0].Subject != "pc:3389" {
		t.Errorf("asked %+v", asks)
	}
	if got := f.input[len(f.input)-1]; len(got) != 1 || got[0].Kind != "click" || got[0].X != 10 || got[0].Count != 1 {
		t.Errorf("sent %+v", got)
	}
	// The panel was resized: the picture's points are not where they were.
	f.set("r1", func(c *rdp.Conn) { c.Width = 900 })
	if res := execRDP(t, loop, ctx, click); !res.Refused || !strings.Contains(res.Content, "900x700") {
		t.Errorf("a click after the view changed size: %+v", res)
	}
	// Keys and text have no point, and need no screenshot.
	if res := execRDP(t, loop, ctx, map[string]any{"action": "type", "text": "dir\n"}); res.IsError {
		t.Errorf("type: %+v", res)
	}
	if res := execRDP(t, loop, ctx, map[string]any{"action": "key", "keys": "ctrl+a"}); res.IsError || res.Content != "Pressed ctrl+a." {
		t.Errorf("key: %+v", res)
	}
}

func TestInputTheModelMayNotSendIsRefusedBeforeAsking(t *testing.T) {
	asked := 0
	loop, f := rdpLoop(t, func(tools.Ask) bool { asked++; return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 100, Height: 100})
	ctx := rdpCtx(t)
	for _, in := range []map[string]any{
		{"action": "key", "keys": "hyper+x"},
		{"action": "key", "keys": ""},
		{"action": "type", "text": ""},
		{"action": "type", "text": strings.Repeat("x", rdpTextLimit+1)},
		{"action": "click", "x": 1},
		{"action": "drag", "x": 1, "y": 1},
		{"action": "scroll", "x": 1, "y": 1, "direction": "sideways"},
		{"action": "scroll", "x": 1, "y": 1, "amount": 21},
	} {
		if res := execRDP(t, loop, ctx, in); !res.IsError {
			t.Errorf("%v: %+v", in, res)
		}
	}
	if asked != 0 || len(f.input) != 0 {
		t.Errorf("asked %d, sent %v", asked, f.input)
	}
}

func TestTheModelWorksOnlyInAConnectionOnScreen(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Width: 640, Height: 480})
	ctx := rdpCtx(t)
	// Not on screen, and the window does not bring it: refused, having
	// asked the panel for it.
	f.showMoves = false
	res := execRDP(t, loop, ctx, map[string]any{"action": "screenshot", "connection": "r1"})
	if !res.Refused || !strings.Contains(res.Content, "not on screen") {
		t.Fatalf("%+v", res)
	}
	if len(f.shows) != 1 || f.shows[0] != "r1" {
		t.Errorf("the panel was asked for %v", f.shows)
	}
	// The window brings it: the action goes ahead.
	f.showMoves = true
	if res := execRDP(t, loop, ctx, map[string]any{"action": "screenshot", "connection": "r1"}); res.IsError {
		t.Errorf("%+v", res)
	}
}

func TestTheModelStaysOutWhileThePersonHasTheConnection(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 640, Height: 480})
	ctx := rdpCtx(t)
	shot := map[string]any{"action": "screenshot"}
	cases := []struct {
		name  string
		set   func()
		reset func()
		want  string
	}{
		{"held", func() { f.held["r1"] = true }, func() { delete(f.held, "r1") }, "holds"},
		{"working", func() { f.set("r1", func(c *rdp.Conn) { c.PersonAt = time.Now().UnixMilli() }) }, func() { f.set("r1", func(c *rdp.Conn) { c.PersonAt = 0 }) }, "working in"},
		{"a Windows dialog", func() { f.set("r1", func(c *rdp.Conn) { c.Prompt = true }) }, func() { f.set("r1", func(c *rdp.Conn) { c.Prompt = false }) }, "asking the user"},
		{"signing in", func() { f.set("r1", func(c *rdp.Conn) { c.State = rdp.StateConnecting }) }, func() { f.set("r1", func(c *rdp.Conn) { c.State = rdp.StateConnected }) }, "signing in"},
	}
	for _, c := range cases {
		c.set()
		if res := execRDP(t, loop, ctx, shot); !res.Refused || !strings.Contains(res.Content, c.want) {
			t.Errorf("%s: %+v", c.name, res)
		}
		c.reset()
	}
	// A while after the person stopped, the model may act again.
	f.set("r1", func(c *rdp.Conn) { c.PersonAt = time.Now().Add(-rdpPersonQuiet - time.Second).UnixMilli() })
	if res := execRDP(t, loop, ctx, shot); res.IsError {
		t.Errorf("after the person stopped: %+v", res)
	}
	f.set("r1", func(c *rdp.Conn) { c.State = rdp.StateEnded; c.Ended = "The remote session was ended." })
	if res := execRDP(t, loop, ctx, shot); !res.IsError || !strings.Contains(res.Content, "The remote session was ended.") {
		t.Errorf("ended: %+v", res)
	}
}

func TestListAndClose(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	ctx := rdpCtx(t)
	if res := execRDP(t, loop, ctx, map[string]any{"action": "list"}); res.Content != "This conversation has no remote desktop connection." {
		t.Errorf("%+v", res)
	}
	if res := execRDP(t, loop, ctx, map[string]any{"action": "screenshot"}); !res.IsError || !strings.Contains(res.Content, "connect first") {
		t.Errorf("%+v", res)
	}
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, User: "me", By: rdp.ByPerson, State: rdp.StateConnected, Shown: true, Width: 640, Height: 480})
	f.add(rdp.Conn{ID: "r2", Session: "other", Host: "elsewhere", Port: 3389, State: rdp.StateConnected})
	f.held["r1"] = true
	res := execRDP(t, loop, ctx, map[string]any{"action": "list"})
	if !strings.Contains(res.Content, "r1: pc:3389 as me, connected, on screen at 640x480, held by the user, opened by the person") || strings.Contains(res.Content, "elsewhere") {
		t.Errorf("%q", res.Content)
	}
	if res := execRDP(t, loop, ctx, map[string]any{"action": "close", "connection": "r2"}); !res.IsError {
		t.Errorf("closed another conversation's connection: %+v", res)
	}
	// Not the model's to close, as an SSH or PowerShell terminal is not:
	// one the person holds, and one the person opened.
	if res := execRDP(t, loop, ctx, map[string]any{"action": "close"}); !res.Refused || !strings.Contains(res.Content, "holds") {
		t.Errorf("closed a connection the person holds: %+v", res)
	}
	delete(f.held, "r1")
	if res := execRDP(t, loop, ctx, map[string]any{"action": "close"}); !res.Refused || !strings.Contains(res.Content, "opened by the user") {
		t.Errorf("closed a connection the person opened: %+v", res)
	}
	if len(f.closed) != 0 {
		t.Fatalf("closed %v", f.closed)
	}
	// One the model opened closes, held by nobody, ended or not.
	f.add(rdp.Conn{ID: "r3", Session: "s1", Host: "pc2", Port: 3389, By: rdp.ByModel, State: rdp.StateEnded, Ended: "the server ended it"})
	if res := execRDP(t, loop, ctx, map[string]any{"action": "close", "connection": "r3"}); res.IsError || len(f.closed) != 1 || f.closed[0] != "r3" {
		t.Errorf("%+v %v", res, f.closed)
	}
	f.held["r4"] = true
	f.add(rdp.Conn{ID: "r4", Session: "s1", Host: "pc3", Port: 3389, By: rdp.ByModel, State: rdp.StateConnected})
	if res := execRDP(t, loop, ctx, map[string]any{"action": "close", "connection": "r4"}); !res.Refused || len(f.closed) != 1 {
		t.Errorf("closed a connection it opened that the person holds: %+v %v", res, f.closed)
	}
}

func TestTheRDPCommand(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	loop.Config.SetRDPRuntime(false)
	sid := "s1"
	if out := replyTo(t, loop, sid, "/rdp on"); !strings.Contains(out, "rdp: on") || !strings.Contains(out, "remote desktop panel") {
		t.Errorf("/rdp on said %q", out)
	}
	if !loop.Config.RDPLive() {
		t.Error("/rdp on left it off")
	}
	if out := replyTo(t, loop, sid, "/rdp"); !strings.Contains(out, "rdp: off") || !strings.Contains(out, "closed") {
		t.Errorf("/rdp said %q", out)
	}
	if len(f.closed) != 1 || f.closed[0] != "all" {
		t.Errorf("off did not close every connection: %v", f.closed)
	}
	if out := replyTo(t, loop, sid, "/rdp maybe"); !strings.Contains(out, "usage") {
		t.Errorf("/rdp maybe said %q", out)
	}
	loop.RDP = nil
	if out := replyTo(t, loop, sid, "/rdp on"); !strings.Contains(out, "does nothing here") {
		t.Errorf("/rdp on with no panel said %q", out)
	}
}

func TestADenyRuleForRDPOnEverythingKeepsTheModelOut(t *testing.T) {
	loop, f := rdpLoop(t, func(tools.Ask) bool { return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 640, Height: 480})
	loop.Config.AddPermissionRuleRuntime(RDPToolName, config.PermissionRule{Match: "*", Decision: "deny"})
	ctx := rdpCtx(t)
	for _, in := range []map[string]any{{"action": "list"}, {"action": "screenshot"}, {"action": "connect", "host": "pc2"}} {
		if res := execRDP(t, loop, ctx, in); !res.Refused {
			t.Errorf("%v: %+v", in, res)
		}
	}
	if len(f.connects) != 0 {
		t.Errorf("connected: %v", f.connects)
	}
}

// What a question was for can change while it is open. Found by review:
// both of these went ahead with the answer.
func TestAnAnswerDoesNotOutliveWhatItWasFor(t *testing.T) {
	var loop *Loop
	var f *fakeRDP
	during := func(tools.Ask) {}
	loop, f = rdpLoop(t, func(a tools.Ask) bool { during(a); return true })
	f.add(rdp.Conn{ID: "r1", Session: "s1", Host: "pc", Port: 3389, State: rdp.StateConnected, Shown: true, Width: 800, Height: 600})
	ctx := rdpCtx(t)

	during = func(tools.Ask) {
		loop.Config.AddPermissionRuleRuntime(config.RDPConnectToolName, config.PermissionRule{Match: "pc:3389", Decision: "deny"})
	}
	if res := execRDP(t, loop, ctx, map[string]any{"action": "key", "keys": "Enter"}); !res.Refused || len(f.input) != 0 {
		t.Errorf("input after a deny rule for its host came in: %+v, sent %v", res, f.input)
	}

	during = func(tools.Ask) { loop.Config.SetRDPRuntime(false) }
	if res := execRDP(t, loop, ctx, map[string]any{"action": "connect", "host": "elsewhere"}); !res.Refused || len(f.connects) != 0 {
		t.Errorf("a connection after the setting went off: %+v, connected %v", res, f.connects)
	}

	loop.Config.SetRDPRuntime(true)
	during = func(tools.Ask) {
		loop.Config.AddPermissionRuleRuntime(config.RDPConnectToolName, config.PermissionRule{Match: "late*", Decision: "deny"})
	}
	if res := execRDP(t, loop, ctx, map[string]any{"action": "connect", "host": "late-host"}); !res.Refused || len(f.connects) != 0 {
		t.Errorf("a connection a deny rule added during its question covers: %+v, connected %v", res, f.connects)
	}
}
