//go:build darwin

package appctl

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The person comes first, menus, the drag release, and what a connection
// turns on in an app, on the fake bindings of input_fake_darwin_test.go.
// First found by a delegated review (round 3, 2026-12-04), each test
// failing against the code it reviewed.

// frontSwitch makes the fake act as macOS does when an app is made
// frontmost through AXFrontmost: the system's focused application becomes
// it. It answers the system-wide element and the apps made frontmost, in
// order; appFor gives the application element of other pids.
func frontSwitch(t *testing.T, w *fakeMac, appFor map[int32]uintptr) (sys uintptr, fronted *[]uintptr) {
	t.Helper()
	sys = axCreateSystemWide()
	t.Cleanup(func() { release(sys) })
	log := &[]uintptr{}
	fakeSwap(t, &axSetAttributeValue, func(el, a, v uintptr) int32 {
		if goStr(a) == "AXFrontmost" && v == cfBooleanTrue {
			*log = append(*log, el)
			w.attrs[sys]["AXFocusedApplication"] = el
		}
		return axSuccess
	})
	fakeSwap(t, &axCreateApplication, func(pid int32) uintptr {
		if a, ok := appFor[pid]; ok {
			return cfRetain(a)
		}
		return cfRetain(w.target.app)
	})
	return sys, log
}

// otherFront has another app (pid 1) in front with the keyboard.
func otherFront(t *testing.T, w *fakeMac) (sys, other uintptr, fronted *[]uintptr) {
	other = w.element("AXApplication")
	w.pids[other] = 1
	sys, fronted = frontSwitch(t, w, map[int32]uintptr{1: other})
	w.attrs[sys]["AXFocusedApplication"] = other
	return sys, other, fronted
}

// A key the person holds (autorepeat is not counted as input, so a key
// held past the quiet time is seen only as held) keeps the front where
// it is.
func TestFakeMacHeldKeyTakesNoFront(t *testing.T) {
	w := newFakeMac(t)
	_, _, fronted := otherFront(t, w)
	fakeSwap(t, &cgEventSourceKeyState, func(_ int32, code uint16) bool { return code == 0x33 })
	if _, err := w.target.Type(context.Background(), Keys{Text: "x"}, true); !errors.Is(err, ErrBusy) {
		t.Fatalf("a held key: %v", err)
	}
	if len(*fronted) != 0 || len(w.posted) != 0 {
		t.Errorf("the front was taken %d times, %d events posted", len(*fronted), len(w.posted))
	}
}

// Input the presence watch has not looked at yet (it looks every 50 ms)
// is the person's, now.
func TestFakeMacFrontSeesInputTheWatchHasNotLookedAt(t *testing.T) {
	w := newFakeMac(t)
	_, _, fronted := otherFront(t, w)
	tg := w.target
	tg.b.watch.mu.Lock()
	tg.b.watch.count, tg.b.watch.in = 0, map[uint32]time.Time{}
	tg.b.watch.mu.Unlock()
	w.count = 2
	if _, err := tg.Type(context.Background(), Keys{Text: "x"}, true); !errors.Is(err, ErrBusy) {
		t.Errorf("input the watch has not seen: %v", err)
	}
	if len(*fronted) != 0 {
		t.Errorf("the front was taken %d times", len(*fronted))
	}
	if err := tg.personWorking(); !errors.Is(err, ErrBusy) {
		t.Errorf("working in the window, unseen: %v", err)
	}
}

// When the window does not come to the front (the app keeps a panel
// key), the app that had the keyboard gets it back.
func TestFakeMacFailedFrontIsGivenBack(t *testing.T) {
	w := newFakeMac(t)
	sys, other, _ := otherFront(t, w)
	tg := w.target
	panel := w.element("AXWindow")
	w.attrs[panel]["AXParent"] = tg.app
	w.attrs[tg.app]["AXFocusedWindow"] = panel
	if _, err := tg.Type(context.Background(), Keys{Text: "x"}, true); !errors.Is(err, ErrBusy) {
		t.Fatalf("the front should fail: %v", err)
	}
	if w.attrs[sys]["AXFocusedApplication"] != other {
		t.Error("the person's app did not get the keyboard back")
	}
}

// When another window of the same app had the keyboard, it gets it back
// after the action.
func TestFakeMacSameAppWindowIsGivenBack(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	mine := w.element("AXWindow")
	w.attrs[mine]["AXParent"] = tg.app
	w.attrs[tg.app]["AXFocusedWindow"] = mine
	fakeSwap(t, &axSetAttributeValue, func(el, a, v uintptr) int32 {
		if goStr(a) == "AXMain" && v == cfBooleanTrue {
			w.attrs[tg.app]["AXFocusedWindow"] = el
		}
		return axSuccess
	})
	if _, err := tg.Type(context.Background(), Keys{Text: "x"}, true); err != nil || len(w.posted) == 0 {
		t.Fatalf("typing: %v, %d events", err, len(w.posted))
	}
	if w.attrs[tg.app]["AXFocusedWindow"] != mine {
		t.Error("the person's window did not get the keyboard back")
	}
}

// What a part of a menu's walk is cannot be told when its role does not
// read: it could be another window.
func TestFakeMacRoleReadErrorIsOutside(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	other, button, menu, item := w.element("AXWindow"), w.element("AXPopUpButton"), w.element("AXMenu"), w.element("AXMenuItem")
	w.attrs[other]["AXParent"] = tg.app
	w.attrs[button]["AXParent"] = other
	w.attrs[button]["AXWindow"] = other
	w.attrs[menu]["AXParent"] = button
	w.attrs[item]["AXParent"] = menu
	w.hit = item
	tg.b.noteActed(tg, time.Now())
	read := axCopyAttributeValue
	code := int32(axErrFailure)
	fakeSwap(t, &axCopyAttributeValue, func(el, a uintptr, out *uintptr) int32 {
		if el == other && goStr(a) == "AXRole" {
			return code
		}
		return read(el, a, out)
	})
	if in, err := tg.inWindow(item); err != nil || in {
		t.Errorf("a role that fails to read: in %v, %v", in, err)
	}
	if _, err := tg.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false); err == nil || len(w.posted) != 0 {
		t.Errorf("click: %v, %d events", err, len(w.posted))
	}
	code = axErrCannotComplete
	if _, err := tg.inWindow(item); !errors.Is(err, ErrNotResponding) {
		t.Errorf("a role that does not answer: %v", err)
	}
}

// A context menu hangs off the app, with nothing saying over which window
// it opened: one the person opened on another window of the app is not
// the connected window's, for a click or for keys.
func TestFakeMacContextMenuOfAnotherWindowIsOutside(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	other := w.element("AXWindow")
	w.attrs[other]["AXParent"] = tg.app
	menu, item := w.element("AXMenu"), w.element("AXMenuItem")
	w.attrs[menu]["AXParent"] = tg.app
	w.attrs[item]["AXParent"] = menu
	w.hit = item
	if _, err := tg.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false); err == nil || len(w.posted) != 0 {
		t.Errorf("click: %v, %d events", err, len(w.posted))
	}
	w.attrs[tg.app]["AXFocusedUIElement"] = item
	if _, err := tg.Type(context.Background(), Keys{Combo: "enter"}, false); err == nil || len(w.posted) != 0 {
		t.Errorf("Return: %v, %d events", err, len(w.posted))
	}
	// Opened by the model's own right-click, it is the window's.
	w.attrs[tg.app]["AXFocusedUIElement"] = 0
	w.hit = w.attrs[tg.win]["AXChildren"]
	text := w.element("AXTextArea")
	w.attrs[text]["AXWindow"] = tg.win
	w.hit = text
	if _, err := tg.Pointer(context.Background(), Pointer{Kind: "click", Button: "right", X: 20, Y: 20}, false); err != nil {
		t.Fatalf("right-click: %v", err)
	}
	w.hit = item
	if _, err := tg.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false); err != nil {
		t.Errorf("a click on the menu the model opened: %v", err)
	}
}

// A drag is let go with a release made before the press, so a stop can
// always let go, even when no event can be made then.
func TestFakeMacDragReleaseIsMadeBeforeThePress(t *testing.T) {
	for fail := 1; fail <= 4; fail++ {
		w := newFakeMac(t)
		w.afterPost = func(e macEvent) {
			if e.mouse && e.typ == evLeftDown {
				w.count++
			}
		}
		w.failCreate = fail
		_, err := w.target.Pointer(context.Background(), Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false)
		held := false
		for _, e := range w.posted {
			switch e.typ {
			case evLeftDown:
				held = true
			case evLeftUp:
				held = false
			}
		}
		if held {
			t.Errorf("creation %d failing: the button was left down (%v, %d events)", fail, err, len(w.posted))
		}
	}
}

// A drag stopped because another app came over its path is let go back
// at its start, which is still the window's: letting go is a drop.
func TestFakeMacStoppedDragIsLetGoInTheWindow(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	intruder, cover := w.element("AXApplication"), w.element("AXWindow")
	w.pids[intruder], w.pids[cover] = 1, 1
	w.attrs[cover]["AXParent"] = intruder
	area := w.hit
	covered := false
	fakeSwap(t, &axCopyElementAtPosition, func(_ uintptr, x, _ float32, out *uintptr) int32 {
		el := area
		if covered && x > 100 {
			el = cover
		}
		*out = cfRetain(el)
		return axSuccess
	})
	steps := 0
	w.afterPost = func(e macEvent) {
		if e.mouse && e.typ == evLeftDragged {
			if steps++; steps == 3 {
				covered = true
			}
		}
	}
	if _, err := tg.Pointer(context.Background(), Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false); err == nil {
		t.Fatal("the drag was not stopped")
	}
	ups := 0
	for _, e := range w.posted {
		if e.typ == evLeftUp {
			ups++
			if e.at.X > 100 {
				t.Errorf("let go at (%.0f, %.0f), over the app that came forward", e.at.X, e.at.Y)
			}
		}
	}
	if ups != 1 {
		t.Errorf("%d releases", ups)
	}
}

// lifeBackend is a backend over the fake bindings as one run of the
// daemon makes it; the presence watch is not started.
func lifeBackend(w *fakeMac, bundle string) *backend {
	tg := w.target
	b := &backend{secret: []byte(fmt.Sprintf("run-%p", w)), ownUID: uint32(os.Geteuid()), src: 1,
		inputLock: make(chan struct{}, 1), logf: func(string, ...any) {},
		live: map[*target]struct{}{}, bundles: map[string]string{}, names: []string{"fake-host"}, namesAt: time.Now()}
	b.holderOnce.Do(func() { b.holder = "fake" })
	b.watchOnce.Do(func() {})
	b.bundles[fmt.Sprintf("%d:%d", tg.pid, tg.created)] = bundle
	return b
}

// switchLog records what is set of the two tree switches on the fake app.
func switchLog(t *testing.T, w *fakeMac) func() string {
	app := w.target.app
	var sets []string
	fakeSwap(t, &axSetAttributeValue, func(el, attr, v uintptr) int32 {
		name := goStr(attr)
		if el == app && (name == "AXEnhancedUserInterface" || name == "AXManualAccessibility") {
			sets = append(sets, fmt.Sprintf("%s=%v", name, v == cfBooleanTrue))
			w.attrs[app][name] = v
		}
		return axSuccess
	})
	return func() string { return strings.Join(sets, " ") }
}

// Both tree switches a connection to Chrome turns on are turned off when
// it closes, by Close or by a connect the person's rule refused; closing
// every connection (localcode stopping) does it before it returns.
func TestFakeMacTreeSwitchesAreTurnedOff(t *testing.T) {
	const want = "AXManualAccessibility=true AXEnhancedUserInterface=true AXManualAccessibility=false AXEnhancedUserInterface=false"
	attach := func(t *testing.T, w *fakeMac, b *backend) *target {
		w.attrs[w.target.app]["AXWindows"] = w.arr(w.target.win)
		tok := SignToken(b.secret, WindowID{Handle: 1, PID: uint32(w.target.pid), Created: w.target.created})
		got, err := b.Attach(context.Background(), tok)
		if err != nil {
			t.Fatalf("Attach: %v", err)
		}
		return got.(*target)
	}
	t.Run("Close", func(t *testing.T) {
		w := newFakeMac(t)
		sets := switchLog(t, w)
		tg := attach(t, w, lifeBackend(w, "com.google.chrome"))
		tg.Close()
		if got := sets(); got != want {
			t.Errorf("%s", got)
		}
	})
	t.Run("a refused connect", func(t *testing.T) {
		w := newFakeMac(t)
		sets := switchLog(t, w)
		b := lifeBackend(w, "com.google.chrome")
		w.attrs[w.target.app]["AXWindows"] = w.arr(w.target.win)
		b.watch.mu.Lock()
		b.watch.last = time.Now()
		b.watch.mu.Unlock()
		m := NewManager(b)
		m.SetListen("127.0.0.1", true)
		tok := SignToken(b.secret, WindowID{Handle: 1, PID: uint32(w.target.pid), Created: w.target.created})
		deny := errors.New("a permission rule denies it")
		if _, err := m.Connect(context.Background(), "s1", tok, func(Window) error { return deny }); !errors.Is(err, deny) {
			t.Fatalf("Connect: %v", err)
		}
		if got := sets(); got != want {
			t.Errorf("%s", got)
		}
	})
	t.Run("CloseAll", func(t *testing.T) {
		w := newFakeMac(t)
		sets := switchLog(t, w)
		b := lifeBackend(w, "com.google.chrome")
		w.attrs[w.target.app]["AXWindows"] = w.arr(w.target.win)
		b.watch.mu.Lock()
		b.watch.last = time.Now()
		b.watch.mu.Unlock()
		m := NewManager(b)
		m.SetListen("127.0.0.1", true)
		tok := SignToken(b.secret, WindowID{Handle: 1, PID: uint32(w.target.pid), Created: w.target.created})
		if _, err := m.Connect(context.Background(), "s1", tok, nil); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		m.CloseAll()
		if got := sets(); got != want {
			t.Errorf("%s", got)
		}
	})
}

// A run of the app that ended is not the one under its pid now: its last
// connection closing leaves the new run's tree alone.
func TestFakeMacTreeOfANewRunUnderThePidIsLeftAlone(t *testing.T) {
	w := newFakeMac(t)
	sets := switchLog(t, w)
	b := lifeBackend(w, "com.google.chrome")
	app := w.target.app
	old := procKey{w.target.pid, w.target.created - 1}
	if !b.enhance(app, old, enhancedUI) {
		t.Fatal("not turned on")
	}
	b.unenhance(app, old)
	if got := sets(); got != "AXEnhancedUserInterface=true" {
		t.Errorf("%s", got)
	}
}

// A switch the app does not answer for is left alone: it could be a
// screen reader's.
func TestFakeMacTreeSwitchNotAnsweredIsLeftAlone(t *testing.T) {
	w := newFakeMac(t)
	sets := switchLog(t, w)
	b := lifeBackend(w, "com.google.chrome")
	read := axCopyAttributeValue
	fakeSwap(t, &axCopyAttributeValue, func(el, a uintptr, out *uintptr) int32 {
		if goStr(a) == "AXEnhancedUserInterface" {
			return axErrCannotComplete
		}
		return read(el, a, out)
	})
	if b.enhance(w.target.app, procKey{w.target.pid, w.target.created}, enhancedUI) || sets() != "" {
		t.Errorf("set: %s", sets())
	}
}

// The window's number not answered is the app not answering, not the
// window gone.
func TestFakeMacWindowNumberNotAnsweredIsNotGone(t *testing.T) {
	w := newFakeMac(t)
	fakeSwap(t, &axGetWindow, func(uintptr, *uint32) int32 { return axErrCannotComplete })
	if _, err := w.target.Info(context.Background()); !errors.Is(err, ErrNotResponding) {
		t.Errorf("%v", err)
	}
}

// USAGE.md lists the Ctrl and function keys KeyRefusalMac refuses.
func TestUsageListsTheRefusedCtrlFunctionKeysMac(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "USAGE.md"))
	if err != nil {
		t.Fatal(err)
	}
	var line string
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(l, "* Refused keys on macOS:") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("no macOS refused keys line")
	}
	for n := 1; n <= 12; n++ {
		refused := KeyRefusalMac(KeyCombo{Ctrl: true, Key: fmt.Sprintf("f%d", n)}, false) != ""
		if listed := strings.Contains(line, fmt.Sprintf("**Ctrl+F%d**", n)); refused != listed {
			t.Errorf("ctrl+f%d: refused %v, listed %v", n, refused, listed)
		}
	}
}

// A browser's web apps, and Chrome for Testing, are browsers: their
// pages are checked and the developer tools refused.
func TestFakeMacWebAppsAreBrowsers(t *testing.T) {
	for _, bundle := range []string{
		"com.google.Chrome.app.ahiigpfcghkbjfcibpojancebdfjmoop",
		"com.microsoft.edgemac.app.ahiigpfcghkbjfcibpojancebdfjmoop",
		"com.brave.Browser.app.ahiigpfcghkbjfcibpojancebdfjmoop",
		"com.apple.Safari.WebApp.5A1B2C3D-0000-4000-8000-000000000000",
		"com.google.chrome.for.testing",
	} {
		if !IsBrowserMac(bundle) || WarnTextMac(bundle) == "" {
			t.Errorf("%s: browser %v, warning %q", bundle, IsBrowserMac(bundle), WarnTextMac(bundle))
		}
	}
	for _, bundle := range []string{"com.example.app.thing", "com.google.chromex.app.x"} {
		if IsBrowserMac(bundle) {
			t.Errorf("%s is a browser", bundle)
		}
	}
	w := newFakeMac(t)
	fakeSwap(t, &nsRunningApplication, 0)
	w.layout(map[uint16]uint16{0x22: 'i'}, map[uint16]uint16{0x22: 'I'})
	tg := w.target
	tg.bundle = "com.google.Chrome.app.ahiigpfcghkbjfcibpojancebdfjmoop"
	tg.browser = IsBrowserMac(tg.bundle)
	w.kids(tg.win, w.page("http://127.0.0.1:7777/"))
	if err := tg.checkURL(); !errors.Is(err, ErrRefused) {
		t.Errorf("a page on 127.0.0.1: %v", err)
	}
	if _, err := tg.Type(context.Background(), Keys{Combo: "cmd+option+i"}, false); !errors.Is(err, ErrRefused) || len(w.posted) != 0 {
		t.Errorf("cmd+option+i: %v, %d events", err, len(w.posted))
	}
}

// A page whose place cannot be read could be anywhere in the window: it
// refuses, as an element that cannot be read does.
func TestFakeMacFramelessPageRefuses(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	tg.browser = true
	local := w.element("AXWebArea")
	w.attrs[local]["AXURL"] = w.str("http://127.0.0.1:7777/")
	w.kids(local, w.element("AXButton"))
	w.kids(tg.win, w.page("https://192.0.2.1/"), local)
	if err := tg.checkURL(); !errors.Is(err, ErrRefused) {
		t.Errorf("%v", err)
	}
}
