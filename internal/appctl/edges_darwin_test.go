//go:build darwin

package appctl

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// The rules at their edges: a menu the person opened mid-action, two
// windows of one app, a field whose kind does not read, the front while
// the person moves on, a panic mid-chunk, a stopped drag, shutdown with a
// call under way, and Safari. Every test runs on the fake harness.

// A context menu the person opened while the model's typing went on (their
// right-click stopped it) is theirs: the model's input counts from when
// its last chunk began, not from when the action ended.
func TestFakeMacMenuOpenedDuringTheModelsInputIsThePersons(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	tg.b.watch.mu.Lock()
	tg.b.watch.count = 0
	tg.b.watch.in = map[uint32]time.Time{}
	tg.b.watch.mu.Unlock()

	// The person right-clicks during a multi-chunk Type, after chunk 0 posts;
	// the presence watch records the person's input before chunk 1 stops.
	personActed := false
	w.afterPost = func(macEvent) {
		if !personActed {
			personActed = true
			w.count++
			tg.b.watch.look()
		}
	}
	_, err := tg.Type(context.Background(), Keys{Text: guardTwoChunks}, false)
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy when person interrupted Type, got %v", err)
	}

	// An app-level context menu opened by the person's right-click.
	menu, item := w.element("AXMenu"), w.element("AXMenuItem")
	w.attrs[menu]["AXParent"] = tg.app
	w.attrs[item]["AXParent"] = menu
	w.hit = item
	w.posted = nil

	if in, err := tg.inWindow(item); err != nil {
		t.Fatalf("inWindow: %v", err)
	} else if in {
		t.Errorf("inWindow returned true for a context menu opened by the person's interrupting input (acted=%v, watch.last=%v)", tg.b.actedAt(tg), tg.b.watch.lastAny())
	}

	// Clear the workingQuiet window so only ownMenus/inWindow guards the click.
	tg.b.watch.mu.Lock()
	tg.b.watch.in = map[uint32]time.Time{}
	tg.b.watch.mu.Unlock()
	if _, err := tg.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false); !errors.Is(err, ErrBusy) || len(w.posted) != 0 {
		t.Errorf("click on person's context menu should be refused with 0 events; got err=%v, posted=%d", err, len(w.posted))
	}
}

// A context menu the person opened while the model's action was being
// carried out is theirs: the action counts from when it began.
func TestFakeMacMenuOpenedDuringTheModelsActionIsThePersons(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	tg.b.watch.mu.Lock()
	tg.b.watch.in = map[uint32]time.Time{}
	tg.b.watch.mu.Unlock()
	guardTrackPerform(t)
	fakeSwap(t, &axPerformAction, func(uintptr, uintptr) int32 {
		// The person right-clicks while the app carries out the press.
		w.count++
		tg.b.watch.look()
		return axSuccess
	})
	id := guardName(w, w.hit, "AXTextArea")
	if _, err := tg.Act(context.Background(), "invoke", id, ""); err != nil {
		t.Fatal(err)
	}
	menu, item := w.element("AXMenu"), w.element("AXMenuItem")
	w.attrs[menu]["AXParent"] = tg.app
	w.attrs[item]["AXParent"] = menu
	if in, err := tg.inWindow(item); err != nil || in {
		t.Errorf("inWindow: %v, %v (acted %v, the person %v)", in, err, tg.b.actedAt(tg), tg.b.watch.lastAny())
	}
}

// With two windows of one app connected, an app-level context menu the
// model opened on one is not the other's.
func TestFakeMacMenuOfAnotherConnectedWindowIsOutside(t *testing.T) {
	w := newFakeMac(t)
	t1 := w.target
	t1.b.watch.mu.Lock()
	t1.b.watch.count = 0
	t1.b.watch.in = map[uint32]time.Time{}
	t1.b.watch.mu.Unlock()

	win2 := w.element("AXWindow")
	w.attrs[win2]["AXMinimized"] = cfBooleanFalse
	w.attrs[win2]["AXTitle"] = w.str("second window")
	w.attrs[win2]["AXParent"] = t1.app
	text2 := w.element("AXTextArea")
	w.attrs[text2]["AXWindow"] = win2
	w.attrs[text2]["AXParent"] = win2

	w.windowList = w.arr(
		w.window(1, t1.pid, 0, cgRect{Size: cgSize{W: 800, H: 600}}),
		w.window(2, t1.pid, 0, cgRect{Size: cgSize{W: 800, H: 600}}),
	)
	fakeSwap(t, &axGetWindow, func(el uintptr, out *uint32) int32 {
		switch el {
		case t1.win:
			*out = 1
			return axSuccess
		case win2:
			*out = 2
			return axSuccess
		}
		return axErrInvalidUIElement
	})

	t2 := &target{
		b: t1.b, pid: t1.pid, created: t1.created, wid: 2, win: win2, app: t1.app,
		exe: "fake", docWaited: true, shown: FrameFor(0, 0, 800, 600),
		ids: newElementIDs[uintptr](4000, release),
	}
	t.Cleanup(func() { t2.ids.clear() })

	// Step 1: model acts on window 1.
	if _, err := t1.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false); err != nil {
		t.Fatalf("t1 click: %v", err)
	}
	// Step 2: model right-clicks on window 2, opening an app-level context menu on window 2.
	w.attrs[t1.app]["AXFocusedWindow"] = win2
	w.hit = text2
	if _, err := t2.Pointer(context.Background(), Pointer{Kind: "click", Button: "right", X: 20, Y: 20}, false); err != nil {
		t.Fatalf("t2 right-click: %v", err)
	}

	// Step 3: window 1 is focused again; an app-level context menu from window 2
	// sits under (20, 20). Window 1 must not treat window 2's menu as its own.
	menu, item := w.element("AXMenu"), w.element("AXMenuItem")
	w.attrs[menu]["AXParent"] = t1.app
	w.attrs[item]["AXParent"] = menu
	w.attrs[t1.app]["AXFocusedWindow"] = t1.win
	w.hit = item
	w.posted = nil

	if in, err := t1.inWindow(item); err != nil {
		t.Fatalf("inWindow: %v", err)
	} else if in {
		t.Errorf("t1.inWindow returned true for an app-level context menu opened on t2")
	}
	if _, err := t1.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false); !errors.Is(err, ErrBusy) || len(w.posted) != 0 {
		t.Errorf("t1 click on t2's context menu should be refused with 0 events; got err=%v, posted=%d", err, len(w.posted))
	}
}

// A text field whose subrole does not read is taken for a password field:
// Read, Text and set_value neither show nor change its value.
func TestFakeMacFieldOfUnreadKindIsAPasswordField(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	pw := w.element("AXTextField")
	w.attrs[pw]["AXSubrole"] = w.str("AXSecureTextField")
	w.attrs[pw]["AXTitle"] = w.str("Password")
	w.attrs[pw]["AXValue"] = w.str("s3cr3t-pass")
	w.attrs[pw]["AXWindow"] = tg.win
	w.attrs[pw]["AXParent"] = tg.win
	w.kids(tg.win, pw)

	// Initial clean read produces an element ID for the password field.
	nodes, err := tg.Read(context.Background(), ReadOptions{})
	if err != nil {
		t.Fatalf("initial Read: %v", err)
	}
	var pwID string
	for _, n := range nodes {
		if n.Name == "Password" {
			if !n.Password || n.Value != "" {
				t.Fatalf("initial Read leaked or misclassified password: %+v", n)
			}
			pwID = n.ID
		}
	}
	if pwID == "" {
		t.Fatal("password node not found in initial Read")
	}

	// Now AXSubrole fails with a per-attribute AXError in readMulti.
	w.attrError(pw, "AXSubrole", axErrFailure)

	t.Run("Read leaks password value", func(t *testing.T) {
		nodes, err := tg.Read(context.Background(), ReadOptions{})
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		for _, n := range nodes {
			if n.Name == "Password" && n.Value != "" {
				t.Errorf("Read returned password field value %q (Password=%v)", n.Value, n.Password)
			}
		}
	})

	t.Run("Text leaks password value", func(t *testing.T) {
		got, err := tg.Text(context.Background(), pwID)
		if !errors.Is(err, ErrRefused) {
			t.Errorf("Text on password field with AXSubrole error: got %q, err=%v; want ErrRefused", got, err)
		}
	})

	t.Run("Act set_value writes password field", func(t *testing.T) {
		fakeSwap(t, &axIsAttributeSettable, func(_, a uintptr, out *uint8) int32 {
			if goStr(a) == "AXValue" {
				*out = 1
			}
			return axSuccess
		})
		wrote := false
		fakeSwap(t, &axSetAttributeValue, func(el, a, _ uintptr) int32 {
			if el == pw && goStr(a) == "AXValue" {
				wrote = true
			}
			return axSuccess
		})
		if _, err := tg.Act(context.Background(), "set_value", pwID, "new-secret"); !errors.Is(err, ErrRefused) || wrote {
			t.Errorf("Act set_value on password field with AXSubrole error: err=%v, wrote=%v; want ErrRefused and wrote=false", err, wrote)
		}
	})
}

// While the model waits for its window to come to the front, the person
// moving to another app keeps the front there: nothing is given back over
// it.
func TestFakeMacFrontWaitLeavesThePersonsAppInFront(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	appA := w.element("AXApplication")
	appC := w.element("AXApplication")
	w.pids[appA], w.pids[appC] = 1, 3
	sys, fronted := frontSwitch(t, w, map[int32]uintptr{1: appA, 3: appC})
	w.attrs[sys]["AXFocusedApplication"] = appA

	// Keep tg.keyWindow() false so ensureFront times out.
	panel := w.element("AXWindow")
	w.attrs[panel]["AXParent"] = tg.app
	w.attrs[tg.app]["AXFocusedWindow"] = panel

	// As soon as ensureFront tries to bring tg.app forward, the person switches
	// to appC and starts typing (incrementing inputCount).
	origSet := axSetAttributeValue
	switched := false
	fakeSwap(t, &axSetAttributeValue, func(el, a, v uintptr) int32 {
		code := origSet(el, a, v)
		if !switched && el == tg.app && goStr(a) == "AXFrontmost" && v == cfBooleanTrue {
			switched = true
			w.attrs[sys]["AXFocusedApplication"] = appC
			w.count++
		}
		return code
	})

	_, err := tg.Type(context.Background(), Keys{Text: "x"}, true)
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy, got %v", err)
	}
	if got := w.attrs[sys]["AXFocusedApplication"]; got != appC {
		t.Errorf("ensureFront timeout stole focus from appC (focused=%v, appA=%v, appC=%v, fronted=%v)", got, appA, appC, *fronted)
	}
}

// An app macOS put in front during the front wait, with no input of the
// person's (a system prompt), stays in front: the timeout gives the front
// back only while it is still the connected app's.
func TestFakeMacFrontWaitLeavesAnAppThatCameForward(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	sys, other, fronted := otherFront(t, w)
	prompt := w.element("AXApplication")
	w.pids[prompt] = 3
	panel := w.element("AXWindow")
	w.attrs[panel]["AXParent"] = tg.app
	w.attrs[tg.app]["AXFocusedWindow"] = panel
	set := axSetAttributeValue
	fakeSwap(t, &axSetAttributeValue, func(el, a, v uintptr) int32 {
		code := set(el, a, v)
		if el == tg.app && goStr(a) == "AXFrontmost" && v == cfBooleanTrue {
			w.attrs[sys]["AXFocusedApplication"] = prompt
		}
		return code
	})
	if _, err := tg.Type(context.Background(), Keys{Text: "x"}, true); !errors.Is(err, ErrBusy) {
		t.Fatalf("err %v, want busy", err)
	}
	if got := w.attrs[sys]["AXFocusedApplication"]; got != prompt {
		t.Errorf("the app in front is %v, not the one that came forward (%v); fronted %v, the app before %v", got, prompt, *fronted, other)
	}
}

// The person's input during the front wait stops it at once, also when
// it lands in the connected app itself: nothing is given back over where
// they work.
func TestFakeMacFrontWaitStopsOnThePersonsInput(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	_, other, fronted := otherFront(t, w)
	// The connected window never becomes the key window: another panel of
	// the app has the keyboard.
	panel := w.element("AXWindow")
	w.attrs[panel]["AXParent"] = tg.app
	w.attrs[tg.app]["AXFocusedWindow"] = panel
	set := axSetAttributeValue
	fakeSwap(t, &axSetAttributeValue, func(el, a, v uintptr) int32 {
		code := set(el, a, v)
		if el == tg.app && goStr(a) == "AXFrontmost" && v == cfBooleanTrue {
			// The person clicks in the app as it comes forward.
			w.count++
		}
		return code
	})
	start := time.Now()
	_, err := tg.Type(context.Background(), Keys{Text: "x"}, true)
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("err %v, want busy", err)
	}
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("stopped after %v: the wait ran on past the person's input", took)
	}
	for _, el := range *fronted {
		if el == other {
			t.Errorf("the other app was brought back over the person's work: %v", *fronted)
		}
	}
	if len(w.posted) != 0 {
		t.Errorf("%d events posted", len(w.posted))
	}
}

// A panic in posting before a release went out leaves nothing held, and
// the releases are made before anything is posted, so making one cannot
// fail mid-chunk.
func TestFakeMacPostPanicBeforeAReleaseLetsGo(t *testing.T) {
	t.Run("click panic before evLeftUp", func(t *testing.T) {
		w := newFakeMac(t)
		origPost := cgEventPost
		panicked := false
		fakeSwap(t, &cgEventPost, func(tap uint32, p uintptr) {
			e := w.events[p]
			if !panicked && e.mouse && e.typ == evLeftUp {
				panicked = true
				panic("boom before mouse up")
			}
			origPost(tap, p)
		})
		_, err := w.target.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false)
		if err == nil {
			t.Fatal("expected error from panic")
		}
		downs, ups := 0, 0
		for _, e := range w.posted {
			if e.typ == evLeftDown {
				downs++
			}
			if e.typ == evLeftUp {
				ups++
			}
		}
		if downs != 1 || ups != 1 {
			t.Errorf("left button held down after panic before evLeftUp: downs=%d ups=%d posted=%+v", downs, ups, w.posted)
		}
	})

	t.Run("key combo panic before modifier up", func(t *testing.T) {
		w := newFakeMac(t)
		origPost := cgEventPost
		panicked := false
		fakeSwap(t, &cgEventPost, func(tap uint32, p uintptr) {
			e := w.events[p]
			if !panicked && !e.mouse && !e.scroll && !e.stroke.Down && e.stroke.Code == macKeyCommand {
				panicked = true
				panic("boom before cmd up")
			}
			origPost(tap, p)
		})
		_, err := w.target.Type(context.Background(), Keys{Combo: "cmd+enter"}, false)
		if err == nil {
			t.Fatal("expected error from panic")
		}
		cmdHeld := false
		for _, e := range w.posted {
			if !e.mouse && !e.scroll && e.stroke.Code == macKeyCommand {
				cmdHeld = e.stroke.Down
			}
		}
		if cmdHeld {
			t.Errorf("Command key left held down after panic before cmd up: posted=%+v", w.posted)
		}
	})

	t.Run("drag press panic with event creation failure", func(t *testing.T) {
		w := newFakeMac(t)
		origPost := cgEventPost
		panicked := false
		fakeSwap(t, &cgEventPost, func(tap uint32, p uintptr) {
			e := w.events[p]
			origPost(tap, p)
			if !panicked && e.mouse && e.typ == evLeftDown {
				panicked = true
				// Fail the next event creation (inside post's letGo), simulating
				// the exact condition held was pre-created to survive.
				w.failCreate = w.createCount + 1
				panic("boom after drag press")
			}
		})
		_, err := w.target.Pointer(context.Background(), Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false)
		if err == nil {
			t.Fatal("expected error from panic")
		}
		downs, ups := 0, 0
		for _, e := range w.posted {
			if e.typ == evLeftDown {
				downs++
			}
			if e.typ == evLeftUp {
				ups++
			}
		}
		if downs != 1 || ups != 1 {
			t.Errorf("drag button left held down despite pre-made held event: downs=%d ups=%d", downs, ups)
		}
	})
}

// A drag stopped by its context is let go at its start when another app
// covers where it is, also when the start is on the window's sheet: the
// walk that decides runs to its end though the action was stopped.
func TestFakeMacStoppedDragLetsGoOnTheSheet(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target

	// Drag starts on a sheet attached to tg.win (resolved via AXParent walk).
	sheet, sheetArea := w.element("AXSheet"), w.element("AXTextArea")
	w.attrs[sheet]["AXParent"] = tg.win
	w.attrs[sheetArea]["AXWindow"] = sheet

	intruder, cover := w.element("AXApplication"), w.element("AXWindow")
	w.pids[intruder], w.pids[cover] = 1, 1
	w.attrs[cover]["AXParent"] = intruder

	covered := false
	fakeSwap(t, &axCopyElementAtPosition, func(_ uintptr, x, _ float32, out *uintptr) int32 {
		el := sheetArea
		if covered && x > 100 {
			el = cover
		}
		*out = cfRetain(el)
		return axSuccess
	})

	ctx, cancel := context.WithCancel(context.Background())
	steps := 0
	w.afterPost = func(e macEvent) {
		if e.mouse && e.typ == evLeftDragged {
			if steps++; steps == 3 {
				covered = true
				cancel()
			}
		}
	}

	_, err := tg.Pointer(ctx, Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false)
	if err == nil {
		t.Fatal("expected drag to stop")
	}
	for _, e := range w.posted {
		if e.typ == evLeftUp && e.at.X > 100 {
			t.Errorf("drag dropped at (%.0f, %.0f) over covering app even though drag start (20, 20) is uncovered on the window's sheet", e.at.X, e.at.Y)
		}
	}
}

// CloseAll, which localcode calls before it exits, returns after the
// switches a connection turned on are off, also when a call was under
// way on it.
func TestFakeMacCloseAllWaitsForACallUnderWay(t *testing.T) {
	w := newFakeMac(t)
	sets := switchLog(t, w)
	b := lifeBackend(w, "com.google.chrome")
	w.attrs[w.target.app]["AXWindows"] = w.arr(w.target.win)
	w.kids(w.target.win, w.page("https://192.0.2.1/"))
	b.watch.mu.Lock()
	b.watch.last = time.Now()
	b.watch.mu.Unlock()

	m := NewManager(b)
	m.SetListen("127.0.0.1", true)
	tok := SignToken(b.secret, WindowID{Handle: 1, PID: uint32(w.target.pid), Created: w.target.created})
	info, err := m.Connect(context.Background(), "s1", tok, nil)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}

	// Start an in-flight Wait call (as the tool does via BeginRead + Get)
	// that holds t.mu while sleeping 300ms.
	_, tg, err := m.Get("s1", info.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	rctx, endRead, err := m.BeginRead(context.Background(), "s1", info.ID)
	if err != nil {
		t.Fatalf("BeginRead: %v", err)
	}
	inCall := make(chan struct{})
	origMulti := axCopyMultipleAttributeValues
	signaled := false
	fakeSwap(t, &axCopyMultipleAttributeValues, func(el, a uintptr, opts uint32, out *uintptr) int32 {
		if !signaled && el == w.target.win {
			signaled = true
			close(inCall)
		}
		return origMulti(el, a, opts, out)
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer endRead()
		_, _ = tg.Wait(rctx, 5*time.Second)
	}()
	<-inCall
	// Give Wait a moment to enter its 300ms sleep while holding t.mu.
	time.Sleep(20 * time.Millisecond)

	// Daemon shutdown calls CloseAll and exits right after.
	m.CloseAll()
	got := sets()
	<-done

	const want = "AXManualAccessibility=true AXEnhancedUserInterface=true AXManualAccessibility=false AXEnhancedUserInterface=false"
	if got != want {
		t.Errorf("right after CloseAll returned (when daemon exits), switches were %q, want %q", got, want)
	}
}

// A window number answered with an error other than "no window" is that
// error, not a closed window.
func TestFakeMacWindowNumberErrorIsNotGone(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int32
	}{
		{"axErrAPIDisabled", axErrAPIDisabled},
		{"axErrFailure", axErrFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newFakeMac(t)
			fakeSwap(t, &axGetWindow, func(uintptr, *uint32) int32 { return tc.code })
			_, err := w.target.Info(context.Background())
			if errors.Is(err, ErrGone) {
				t.Errorf("Info with windowNumber=%s returned ErrGone (%v) on a live window", tc.name, err)
			}
		})
	}
}

// Safari gets neither accessibility switch.
func TestFakeMacSafariGetsNoSwitch(t *testing.T) {
	w := newFakeMac(t)
	sets := switchLog(t, w)
	b := lifeBackend(w, "com.apple.Safari")
	w.attrs[w.target.app]["AXWindows"] = w.arr(w.target.win)
	tok := SignToken(b.secret, WindowID{Handle: 1, PID: uint32(w.target.pid), Created: w.target.created})
	got, err := b.Attach(context.Background(), tok)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	got.Close()
	if s := sets(); strings.Contains(s, "AXManualAccessibility") || strings.Contains(s, "AXEnhancedUserInterface") {
		t.Errorf("Safari had accessibility switches toggled despite docs excluding Safari: %s", s)
	}
}
