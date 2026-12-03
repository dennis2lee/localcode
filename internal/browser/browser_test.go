package browser

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"localcode/internal/browser/browsertest"
	"localcode/internal/cdp"
)

// testManager runs a real browser on a fresh profile directory, never the
// person's: the profile name file is written first, so nothing is imported.
func testManager(t *testing.T) *Manager {
	t.Helper()
	if testing.Short() {
		t.Skip("starts a browser")
	}
	if _, err := Find(""); err != nil {
		t.Skip("no Chrome or Edge here")
	}
	// The directory first: its removal is to come after the browser's
	// close, and cleanups run last one first.
	m := NewManager(Options{DataDir: browsertest.ProfileDir(t)})
	t.Cleanup(m.Close)
	return m
}

// The name the shared helper writes is the one this package reads: with
// another, a test's browser would start on a copy of the person's profile.
func TestTheTestProfileIsNamedAsThisPackageReadsIt(t *testing.T) {
	if browsertest.ProfileNameFile != profileNameFile {
		t.Fatalf("browsertest writes %q and this package reads %q", browsertest.ProfileNameFile, profileNameFile)
	}
	dir := browsertest.ProfileDir(t)
	// Read here first: ensureProfile, finding no name, would go on to
	// copy the person's own profile, which this test is to rule out.
	data, err := os.ReadFile(filepath.Join(dir, profileNameFile))
	if err != nil || strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0]) != "Default" {
		t.Fatalf("a test's profile directory names no profile: %q, %v", data, err)
	}
	name, imported, err := NewManager(Options{}).ensureProfile(Install{}, dir)
	if err != nil || name != "Default" || imported {
		t.Errorf("a test's profile is %q, imported %v, %v; want Default, not imported", name, imported, err)
	}
}

// A browser that was killed is waited for until it has exited, past the
// three seconds a stop used to give it: on Windows a killed browser holds
// its profile's files until the system has finished ending it.
func TestAKilledBrowserIsWaitedForUntilItHasExited(t *testing.T) {
	if testing.Short() {
		t.Skip("waits past three seconds")
	}
	p := &process{exited: make(chan struct{})}
	returned := make(chan struct{})
	go func() {
		p.kill()
		close(returned)
	}()
	select {
	case <-returned:
		t.Fatal("kill returned and the browser has not exited")
	case <-time.After(3500 * time.Millisecond):
	}
	close(p.exited)
	select {
	case <-returned:
	case <-time.After(10 * time.Second):
		t.Fatal("kill went on waiting after the browser exited")
	}
}

const formPage = `<!doctype html><title>Form</title>
<input id=name placeholder="Your name">
<input id=pw type=password placeholder="Password">
<button id=go onclick="document.getElementById('out').textContent = 'hello ' + document.getElementById('name').value">Greet</button>
<p id=out>nothing yet</p>
<a href="/second" target="_blank">open second</a>
<form onsubmit="document.title='submitted'; return false"><input id=q name=q placeholder="Search"></form>`

func testSite(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/second":
			fmt.Fprint(w, `<!doctype html><title>Second</title><p>the second page</p>`)
		default:
			fmt.Fprint(w, formPage)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// ctxFor bounds a test's call. A minute past startFor: whichever test
// starts the browser first on a fresh runner meets the machine's first
// start, which took up to 73 seconds there, and a minute failed it with
// ErrStarting (internal/browser on Windows, v0.188.1's CI).
func ctxFor(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), startFor+time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func refNamed(t *testing.T, s Snapshot, name string) int {
	t.Helper()
	for _, e := range s.Elements {
		if e.Name == name {
			return e.Ref
		}
	}
	t.Fatalf("no element named %q in %+v", name, s.Elements)
	return 0
}

// The model's whole loop on one page: read it, click by number, type,
// press a key, and see the result.
func TestTheModelWorksAPage(t *testing.T) {
	m := testManager(t)
	ctx := ctxFor(t)
	site := testSite(t)
	tab, err := m.Tab(ctx, "conv1")
	if err != nil {
		t.Fatal(err)
	}
	if err := tab.Navigate(ctx, site); err != nil {
		t.Fatal(err)
	}
	snap, err := tab.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Title != "Form" || !strings.Contains(snap.Text, "nothing yet") {
		t.Fatalf("snapshot = %+v", snap)
	}
	if err := tab.ClickRef(ctx, refNamed(t, snap, "Your name")); err != nil {
		t.Fatal(err)
	}
	if err := tab.Type(ctx, "Ada"); err != nil {
		t.Fatal(err)
	}
	if err := tab.ClickRef(ctx, refNamed(t, snap, "Greet")); err != nil {
		t.Fatal(err)
	}
	snap, _ = tab.Read(ctx)
	if !strings.Contains(snap.Text, "hello Ada") {
		t.Errorf("after typing and clicking, the page says %q", snap.Text)
	}

	// Select all replaces what is in the field, by Ctrl and by Cmd, on
	// every platform: the key carries the editing command, which is what
	// the browser on macOS acts on.
	for _, c := range []struct{ combo, name string }{{"ctrl+a", "Grace"}, {"cmd+a", "Lin"}} {
		if err := tab.ClickRef(ctx, refNamed(t, snap, "Your name")); err != nil {
			t.Fatal(err)
		}
		if err := tab.Press(ctx, c.combo); err != nil {
			t.Fatal(err)
		}
		tab.Type(ctx, c.name)
		snap, _ = tab.Read(ctx)
		for _, e := range snap.Elements {
			if e.Name == "Your name" && e.Value != c.name {
				t.Errorf("after %s and typing %q the field holds %q", c.combo, c.name, e.Value)
			}
		}
	}

	// A password is typed like anything else, and never read back.
	if err := tab.ClickRef(ctx, refNamed(t, snap, "Password")); err != nil {
		t.Fatal(err)
	}
	tab.Type(ctx, "s3cret")
	snap, _ = tab.Read(ctx)
	for _, e := range snap.Elements {
		if e.Kind == "input[password]" && e.Value != "(filled)" {
			t.Errorf("password field reads back as %q", e.Value)
		}
	}

	// Enter submits a form.
	tab.ClickRef(ctx, refNamed(t, snap, "Search"))
	tab.Type(ctx, "x")
	if err := tab.Press(ctx, "Enter"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if loc, _ := tab.Location(ctx); loc.Title != "submitted" {
		t.Errorf("after Enter the title is %q", loc.Title)
	}

	png, err := tab.Screenshot(ctx)
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Errorf("screenshot: %d bytes, %v", len(png), err)
	}
}

// A link that opens a new tab moves the conversation to it, and the old
// one comes back when the new one closes.
func TestAConversationFollowsANewTab(t *testing.T) {
	m := testManager(t)
	ctx := ctxFor(t)
	site := testSite(t)
	tab, err := m.Tab(ctx, "conv1")
	if err != nil {
		t.Fatal(err)
	}
	tab.Navigate(ctx, site)
	snap, _ := tab.Read(ctx)
	if err := tab.ClickRef(ctx, refNamed(t, snap, "open second")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	var cur *Tab
	for time.Now().Before(deadline) {
		if cur = m.Existing("conv1"); cur != tab {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if cur == tab || cur == nil {
		t.Fatal("the conversation did not move to the tab the link opened")
	}
	cur.waitLoaded(ctx, 10*time.Second)
	if loc, _ := cur.Location(ctx); loc.Title != "Second" {
		t.Errorf("new tab is at %+v", loc)
	}
	// Closed in the browser, as the page closing itself would be.
	closeTarget(cur.conn, cur.targetID)
	for time.Now().Before(deadline) {
		if m.Existing("conv1") == tab {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Error("closing the new tab did not bring the conversation back to its first")
}

// Two conversations have two tabs, and the panel's stream shows frames.
func TestTabsAreSeparateAndStream(t *testing.T) {
	m := testManager(t)
	ctx := ctxFor(t)
	site := testSite(t)
	a, err := m.Tab(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Tab(ctx, "b")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("two conversations share a tab")
	}
	a.Navigate(ctx, site)
	b.Navigate(ctx, site+"/second")
	if la, _ := a.Location(ctx); la.Title != "Form" {
		t.Errorf("a is at %+v", la)
	}

	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	got := make(chan []byte, 1)
	go m.Watch(wctx, "a", func(f []byte) {
		select {
		case got <- f:
		default:
		}
	})
	a.Navigate(ctx, site) // a repaint, so a frame comes even if the first was missed
	select {
	case f := <-got:
		if !bytes.HasPrefix(f, []byte{0xFF, 0xD8}) {
			t.Errorf("frame is not a JPEG: % x", f[:4])
		}
	case <-wctx.Done():
		t.Fatal("no frame within 10s")
	}
}

func TestParseKeys(t *testing.T) {
	for combo, want := range map[string]struct {
		key  string
		mods int
		text string
	}{
		"Enter":     {"Enter", 0, "\r"},
		"ctrl+a":    {"a", ModCtrl, ""},
		"shift+Tab": {"Tab", ModShift, ""},
		"cmd+l":     {"l", ModMeta, ""},
		"x":         {"x", 0, "x"},
		"F5":        {"F5", 0, ""},
		// The plus key is the key after the last "+".
		"+":            {"+", 0, "+"},
		"ctrl++":       {"+", ModCtrl, ""},
		"ctrl+shift++": {"+", ModCtrl | ModShift, ""},
		"ctrl+plus":    {"+", ModCtrl, ""},
		"plus":         {"+", 0, "+"},
		"cmd+minus":    {"-", ModMeta, ""},
		// With Ctrl, Cmd or Alt a key types nothing; with Shift it does.
		"ctrl+Enter":  {"Enter", ModCtrl, ""},
		"cmd+Enter":   {"Enter", ModMeta, ""},
		"alt+space":   {" ", ModAlt, ""},
		"shift+Enter": {"Enter", ModShift, "\r"},
	} {
		def, mods, err := parseKeys(combo)
		if err != nil || def.key != want.key || mods != want.mods || def.text != want.text {
			t.Errorf("parseKeys(%q) = %+v, %d, %v", combo, def, mods, err)
		}
	}
	for _, bad := range []string{"hyper+a", "nosuchkey", "ctrl+", "ctrl+++", "+a", "++", ""} {
		if _, _, err := parseKeys(bad); err == nil {
			t.Errorf("parseKeys(%q) accepted", bad)
		}
	}
}

// A key that is neither a letter nor a digit carries where it is on the
// keyboard, as a letter does: a page that takes Ctrl+/ or Ctrl+plus as a
// shortcut reads the key code, and a key with none was not one it knew.
func TestAPunctuationKeyCarriesItsKeyCode(t *testing.T) {
	for combo, want := range map[string]keyPlace{
		"ctrl+=": {"Equal", 187}, "ctrl++": {"Equal", 187}, "ctrl+plus": {"Equal", 187},
		"ctrl+-": {"Minus", 189}, "ctrl+minus": {"Minus", 189}, "ctrl+/": {"Slash", 191},
		"cmd+.": {"Period", 190}, "ctrl+[": {"BracketLeft", 219}, "?": {"Slash", 191},
		"ctrl+shift+!": {"Digit1", 49}, "ctrl+1": {"Digit1", 49}, "ctrl+a": {"KeyA", 65},
	} {
		def, _, err := parseKeys(combo)
		if err != nil || def.code != want.code || def.keyCode != want.keyCode {
			t.Errorf("parseKeys(%q) is the key %q, %d (%v), want %q, %d", combo, def.code, def.keyCode, err, want.code, want.keyCode)
		}
	}
}

// A browser a dead daemon left running on the profile is closed by the
// next start, which would otherwise hand itself over to it and exit.
//
// What the start has to do is two things, and the test holds it to both.
// The second start works, which it cannot while the earlier browser
// holds the profile: a browser started on a profile in use exits at once
// (status 21). And the earlier browser stops answering on its debugging
// port, which says it was told to close and did, not only that the lock
// came free.
//
// When its process exits is not asked. Measured on the macOS runner
// beside the gate (diag/left-exit, 240 runs): the port and the profile
// lock went within 2.1 seconds every time, and the process exited up to
// 107 seconds after the second start, once not within 120. A process that
// slow had no threads left (sample found none), a name ps showed in
// parentheses, and children it had not reaped: it was the system ending
// it. A fixed 10 seconds for that failed the gate.
func TestAStartClosesTheBrowserAnEarlierRunLeft(t *testing.T) {
	first := testManager(t)
	ctx := ctxFor(t)
	if _, err := first.Tab(ctx, "c"); err != nil {
		t.Fatal(err)
	}
	// The daemon that owned it is gone without closing it: nothing calls
	// first.Close, and its browser goes on running.
	left := first.proc
	t.Cleanup(left.kill) // whatever the outcome, no browser outlives the test
	url, ok := readPortFile(filepath.Join(first.opts.DataDir, "DevToolsActivePort"))
	if !ok {
		t.Fatal("the earlier browser wrote no debugging port")
	}
	first.mu.Lock()
	first.proc = nil
	first.mu.Unlock()

	second := NewManager(Options{DataDir: first.opts.DataDir})
	defer second.Close()
	if _, err := second.Tab(ctx, "c"); err != nil {
		t.Fatalf("the second start failed: %v", err)
	}
	// The start waits for the port to stop answering before it starts
	// the new browser (closeStale), so it is gone by now; the loop is for
	// a dial that is itself slow on a loaded machine.
	for deadline := time.Now().Add(10 * time.Second); ; {
		c, err := cdp.DialTimeout(url, time.Second)
		if err != nil {
			break
		}
		c.Close()
		if time.Now().After(deadline) {
			t.Fatal("the browser the earlier run left still answers on its debugging port: it was not closed")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// A start of the browser is the browser's, not the caller's. A caller
// that stops waiting is told the browser is still starting, the start
// goes on, and the next caller gets the browser it started, with no
// second start. Bound to the caller, a start that outlasted it was
// killed: the first start on a busy machine took up to 73 seconds, the
// panel's request gives up after 45, and every click started the browser
// again from the beginning.
func TestAStartOutlastsTheCallerThatAskedForIt(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the slow browser is a shell script")
	}
	install, err := Find("")
	if err != nil {
		t.Skip("no Chrome or Edge here")
	}
	// The browser, two seconds late to start, counting its starts.
	starts := filepath.Join(t.TempDir(), "starts")
	slow := filepath.Join(t.TempDir(), "slow-browser")
	script := fmt.Sprintf("#!/bin/sh\necho start >> '%s'\nsleep 2\nexec '%s' \"$@\"\n", starts, install.Path)
	if err := os.WriteFile(slow, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	m := NewManager(Options{ChromePath: slow, DataDir: browsertest.ProfileDir(t)})
	t.Cleanup(m.Close)

	impatient, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := m.Tab(impatient, "c1"); !errors.Is(err, ErrStarting) {
		t.Fatalf("a caller that stopped waiting was told %v, want that the browser is still starting", err)
	}
	if _, err := m.Tab(ctxFor(t), "c1"); err != nil {
		t.Fatalf("the next caller: %v", err)
	}
	data, _ := os.ReadFile(starts)
	if n := strings.Count(string(data), "start"); n != 1 {
		t.Errorf("the browser was started %d times, want once", n)
	}
}

// A shortcut the model presses carries its editing command, Ctrl or Cmd
// alike, since the browser on macOS does not act on Cmd+A from the key
// alone; anything with Alt held, or no shortcut modifier, carries none.
func TestAShortcutCarriesItsEditingCommand(t *testing.T) {
	for _, c := range []struct {
		combo string
		want  string
	}{
		{"ctrl+a", "selectAll"}, {"cmd+a", "selectAll"}, {"ctrl+c", "copy"},
		{"cmd+x", "cut"}, {"ctrl+z", "undo"}, {"ctrl+shift+z", "redo"}, {"ctrl+y", "redo"},
		{"a", ""}, {"shift+a", ""}, {"ctrl+alt+a", ""}, {"ctrl+b", ""},
		// With Shift held as well, only Z is an editing shortcut.
		{"ctrl+shift+a", ""}, {"ctrl+shift+c", ""}, {"cmd+shift+x", ""}, {"ctrl+shift+y", ""}, {"cmd+shift+z", "redo"},
	} {
		def, mods, err := parseKeys(c.combo)
		if err != nil {
			t.Fatalf("parseKeys(%q): %v", c.combo, err)
		}
		got := commandsFor(def.key, mods)
		if (c.want == "" && len(got) != 0) || (c.want != "" && (len(got) != 1 || got[0] != c.want)) {
			t.Errorf("%s carries %v, want %q", c.combo, got, c.want)
		}
	}
}

// The panel's key events carry only editing commands, so a request that
// names some other command of the browser's is refused before it is sent.
func TestAKeyEventCarriesOnlyEditingCommands(t *testing.T) {
	tab := &Tab{}
	err := tab.KeyEvent(context.Background(), KeyEvent{Type: "rawKeyDown", Key: "a", Commands: []string{"insertHTML"}})
	if err == nil || !strings.Contains(err.Error(), "insertHTML") {
		t.Errorf("a key event with an unknown command: %v", err)
	}
}
