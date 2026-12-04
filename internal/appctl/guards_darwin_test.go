//go:build darwin

package appctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Guards of the input, page and refusal rules, each held by a test of its
// own: every test here fails when its guard is deleted or loosened. They
// run on the fake harness (input_fake_darwin_test.go), on pure functions,
// or on processes they read or start themselves; nothing posts input,
// takes a picture or asks for a permission.

// guardOtherApp makes another process (pid 1) the app with the keyboard.
func guardOtherApp(w *fakeMac) {
	front := w.element("AXApplication")
	w.pids[front] = 1
	sys := axCreateSystemWide()
	w.attrs[sys]["AXFocusedApplication"] = front
	release(sys)
}

// guardAfterFirst runs fn once, after the first event is posted.
func guardAfterFirst(w *fakeMac, fn func()) {
	done := false
	w.afterPost = func(macEvent) {
		if !done {
			done = true
			fn()
		}
	}
}

// guardTwoChunks is text typed in two chunks: 32 units (4 events), then
// 8 (2 events).
var guardTwoChunks = strings.Repeat("a", 40)

const guardFirstChunkEvents = 4

// ---- inWindow ---------------------------------------------------------

// An element of the app outside every window and menu (the app element
// itself, which a hit test can answer) is not in the window; nor is an
// element whose parents end without reaching it, nor one in a parent
// cycle.
func TestMacGuardInWindowOutsideEveryWindow(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	in := func(el uintptr) bool {
		t.Helper()
		ok, err := tg.inWindow(el)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if in(tg.app) {
		t.Error("the app element is in the window")
	}
	group := w.element("AXGroup")
	w.attrs[group]["AXParent"] = tg.app
	if in(group) {
		t.Error("an element hanging off the app, not in a menu, is in the window")
	}
	lone := w.element("AXButton")
	if in(lone) {
		t.Error("an element with no parent and no window is in the window")
	}
	a, b := w.element("AXGroup"), w.element("AXGroup")
	w.attrs[a]["AXParent"] = b
	w.attrs[b]["AXParent"] = a
	if in(a) {
		t.Error("an element in a parent cycle is in the window")
	}
	// And a click the hit test answers with the app element is refused.
	w.hit = tg.app
	if got, err := tg.over(cgPoint{20, 20}); err != nil || got == "" {
		t.Errorf("a click the app element takes: %q, %v", got, err)
	}
}

// ---- beforeChunk, between chunks ---------------------------------------

// What every chunk checks is checked again before the second chunk of
// text: each change after the first chunk stops the rest.
func TestMacGuardEachChunkIsChecked(t *testing.T) {
	cases := []struct {
		name   string
		change func(w *fakeMac)
		want   error
	}{
		{"another app took the keyboard", func(w *fakeMac) { guardOtherApp(w) }, ErrBusy},
		{"the window is another process's now", func(w *fakeMac) {
			w.windowList = w.arr(w.window(1, 1, 0, cgRect{Size: cgSize{W: 800, H: 600}}))
		}, ErrGone},
		{"the process started again", func(w *fakeMac) { w.target.created++ }, ErrGone},
		{"the window left the screen", func(w *fakeMac) {
			b := w.dict(map[uintptr]uintptr{w.str("fake-bounds"): w.num(1)})
			w.bounds[b] = cgRect{Size: cgSize{W: 800, H: 600}}
			w.windowList = w.arr(w.dict(map[uintptr]uintptr{
				cgWindowNumber: w.num(1), cgWindowOwnerPID: w.num(int64(w.target.pid)), cgWindowLayer: w.num(0),
				cgWindowBounds: b, cgWindowIsOnscreen: cfBooleanFalse, cgWindowAlpha: w.num(1),
			}))
		}, ErrBusy},
		{"the screen locked", func(w *fakeMac) {
			locked := w.dict(map[uintptr]uintptr{cgSessionOnConsoleKey.get(): cfBooleanTrue, cgSessionLockedKey.get(): cfBooleanTrue})
			fakeSwap(w.t, &cgSessionCopyCurrentDict, func() uintptr { return cfRetain(locked) })
		}, ErrUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newFakeMac(t)
			guardAfterFirst(w, func() { c.change(w) })
			_, err := w.target.Type(context.Background(), Keys{Text: guardTwoChunks}, false)
			if !errors.Is(err, c.want) {
				t.Errorf("err %v, want %v", err, c.want)
			}
			if len(w.posted) != guardFirstChunkEvents {
				t.Errorf("%d events posted, want the first chunk's %d", len(w.posted), guardFirstChunkEvents)
			}
		})
	}
}

// Keys are refused when the keyboard focus cannot be read with an error
// other than "none": the focus could be anywhere.
func TestMacGuardFocusReadErrorRefusesKeys(t *testing.T) {
	w := newFakeMac(t)
	app := w.target.app
	copyAttr := axCopyAttributeValue
	fakeSwap(t, &axCopyAttributeValue, func(el, a uintptr, out *uintptr) int32 {
		if el == app && goStr(a) == "AXFocusedUIElement" {
			return axErrFailure
		}
		return copyAttr(el, a, out)
	})
	if _, err := w.target.Type(context.Background(), Keys{Text: "secret"}, false); err == nil {
		t.Error("typed while the focus could not be read")
	}
	if len(w.posted) != 0 {
		t.Errorf("%d events posted", len(w.posted))
	}
}

// Secure keyboard entry, and a key or button the person holds, refuse
// the action before anything is posted.
func TestMacGuardHeldAndSecureInputRefuse(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(w *fakeMac)
	}{
		{"secure input", func(w *fakeMac) { fakeSwap(w.t, &isSecureEventInputEnabled, func() uint8 { return 1 }) }},
		{"Option held", func(w *fakeMac) {
			fakeSwap(w.t, &cgEventSourceKeyState, func(_ int32, code uint16) bool { return code == macKeyOption })
		}},
		{"Shift held", func(w *fakeMac) {
			fakeSwap(w.t, &cgEventSourceKeyState, func(_ int32, code uint16) bool { return code == macKeyShift })
		}},
		{"middle button held", func(w *fakeMac) {
			fakeSwap(w.t, &cgEventSourceButtonState, func(_ int32, b uint32) bool { return b == 2 })
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newFakeMac(t)
			c.set(w)
			_, err := w.target.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false)
			if !errors.Is(err, ErrBusy) {
				t.Errorf("click: %v", err)
			}
			if len(w.posted) != 0 {
				t.Errorf("%d events posted", len(w.posted))
			}
		})
	}
}

// ---- pointer --------------------------------------------------------------

// A drag's steps are hit tested: a step over another app stops the drag,
// and the button is let go where the last step put the pointer.
func TestMacGuardDragStepOverAnotherApp(t *testing.T) {
	w := newFakeMac(t)
	other := w.element("AXButton")
	w.pids[other] = 1
	fakeSwap(t, &axCopyElementAtPosition, func(_ uintptr, x, _ float32, out *uintptr) int32 {
		if x >= 300 {
			*out = cfRetain(other)
		} else {
			*out = cfRetain(w.hit)
		}
		return axSuccess
	})
	_, err := w.target.Pointer(context.Background(), Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false)
	if !errors.Is(err, ErrBusy) {
		t.Errorf("a drag across another app: %v", err)
	}
	if n := len(w.posted); n == 0 || w.posted[n-1].typ != evLeftUp || w.posted[n-1].at != (cgPoint{292, 212}) {
		t.Errorf("not let go at the last step (292, 212): %+v", w.posted)
	}
}

// Stopped after its third step, the drag lets go at the third step.
func TestMacGuardDragStoppedMidwayLetsGoAtTheStep(t *testing.T) {
	w := newFakeMac(t)
	steps := 0
	w.afterPost = func(e macEvent) {
		if e.mouse && e.typ == evLeftDragged {
			if steps++; steps == 3 {
				w.count++
			}
		}
	}
	_, err := w.target.Pointer(context.Background(), Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false)
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("the drag was not stopped: %v", err)
	}
	last := w.posted[len(w.posted)-1]
	if last.typ != evLeftUp || last.at != (cgPoint{224, 164}) {
		t.Errorf("let go with %+v, not at the third step (224, 164)", last)
	}
}

// What the move to the point reveals (a hover menu, another app's
// window) is checked before the press.
func TestMacGuardClickCheckedAgainAfterTheMove(t *testing.T) {
	w := newFakeMac(t)
	other := w.element("AXButton")
	w.pids[other] = 1
	w.afterPost = func(e macEvent) {
		if e.mouse && e.typ == evMoved {
			w.hit = other
		}
	}
	_, err := w.target.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false)
	if !errors.Is(err, ErrBusy) {
		t.Errorf("click: %v", err)
	}
	for _, e := range w.posted {
		if e.typ != evMoved {
			t.Errorf("posted %+v after the move revealed another app", e)
		}
	}
}

// A move that does not reach its point presses nothing.
func TestMacGuardClickWaitsForThePointer(t *testing.T) {
	w := newFakeMac(t)
	w.afterPost = func(e macEvent) {
		if e.mouse && e.typ == evMoved {
			w.cursor = cgPoint{500, 500}
		}
	}
	if _, err := w.target.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false); err == nil {
		t.Error("clicked with the pointer elsewhere")
	}
	for _, e := range w.posted {
		if e.typ != evMoved {
			t.Errorf("posted %+v with the pointer elsewhere", e)
		}
	}
}

// A panic in a check between a drag's press and its release is an error,
// and the button is let go.
func TestMacGuardPanicMidDragLetsGo(t *testing.T) {
	w := newFakeMac(t)
	calls := 0
	fakeSwap(t, &axCopyElementAtPosition, func(_ uintptr, _, _ float32, out *uintptr) int32 {
		if calls++; calls == 3 {
			panic("a check panicked")
		}
		*out = cfRetain(w.hit)
		return axSuccess
	})
	var err error
	escaped := func() (p any) {
		defer func() { p = recover() }()
		_, err = w.target.Pointer(context.Background(), Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false)
		return nil
	}()
	if escaped != nil {
		t.Errorf("the panic escaped: %v", escaped)
	}
	if escaped == nil && err == nil {
		t.Error("no error")
	}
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
		t.Errorf("the button was left down: %+v", w.posted)
	}
}

// A panic while a chunk is being posted lets go of every button and key
// it holds down, whichever event it stopped at: a drag's press, a click's
// press before its release, a key combination's modifier. The panic is
// the action's error.
func TestMacGuardPanicInsideAChunkLetsGo(t *testing.T) {
	for _, c := range []struct {
		name  string
		panic func(macEvent) bool
		act   func(w *fakeMac) error
	}{
		{"a drag's press", func(e macEvent) bool { return e.mouse && e.typ == evLeftDown }, func(w *fakeMac) error {
			_, err := w.target.Pointer(context.Background(), Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false)
			return err
		}},
		{"a right click's press", func(e macEvent) bool { return e.mouse && e.typ == evRightDown }, func(w *fakeMac) error {
			_, err := w.target.Pointer(context.Background(), Pointer{Kind: "click", Button: "right", X: 20, Y: 20}, false)
			return err
		}},
		{"a combination's Command", func(e macEvent) bool { return !e.mouse && e.stroke.Down && e.stroke.Code == macKeyCommand }, func(w *fakeMac) error {
			_, err := w.target.Type(context.Background(), Keys{Combo: "cmd+shift+a"}, false)
			return err
		}},
		{"a combination's key", func(e macEvent) bool { return !e.mouse && e.stroke.Down && e.stroke.Code == macNamedKeys["f5"] }, func(w *fakeMac) error {
			_, err := w.target.Type(context.Background(), Keys{Combo: "ctrl+option+f5"}, false)
			return err
		}},
		// Stopped after a release in the chunk: what is still down is let
		// go; a release of what is up changes nothing.
		{"a combination's Shift, let go", func(e macEvent) bool { return !e.mouse && !e.stroke.Down && e.stroke.Code == macKeyShift }, func(w *fakeMac) error {
			_, err := w.target.Type(context.Background(), Keys{Combo: "cmd+shift+a"}, false)
			return err
		}},
		{"a double click's second press", func() func(macEvent) bool {
			presses := 0
			return func(e macEvent) bool {
				if e.mouse && e.typ == evLeftDown {
					presses++
				}
				return presses == 2
			}
		}(), func(w *fakeMac) error {
			_, err := w.target.Pointer(context.Background(), Pointer{Kind: "double", X: 20, Y: 20}, false)
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newFakeMac(t)
			fired := false
			w.afterPost = func(e macEvent) {
				if !fired && c.panic(e) {
					fired = true
					panic("posting panicked after the press")
				}
			}
			var err error
			escaped := func() (p any) {
				defer func() { p = recover() }()
				err = c.act(w)
				return nil
			}()
			if !fired {
				t.Fatalf("the press was never posted: %+v", w.posted)
			}
			if escaped != nil {
				t.Errorf("the panic escaped: %v", escaped)
			} else if err == nil {
				t.Error("no error")
			}
			buttons := map[uint32]bool{}
			keys := map[uint16]bool{}
			for _, e := range w.posted {
				switch {
				case e.mouse:
					switch e.typ {
					case evLeftDown, evRightDown, evOtherDown:
						buttons[e.button] = true
					case evLeftUp, evRightUp, evOtherUp:
						buttons[e.button] = false
					}
				default:
					keys[e.stroke.Code] = e.stroke.Down
				}
			}
			for b, down := range buttons {
				if down {
					t.Errorf("button %d was left down: %+v", b, w.posted)
				}
			}
			for k, down := range keys {
				if down {
					t.Errorf("key %#x was left down: %+v", k, w.posted)
				}
			}
		})
	}
}

// ---- the front --------------------------------------------------------

// The app is brought to the front only when the caller allows it, and
// only after the person left the computer alone for frontQuiet.
func TestMacGuardFrontIsTakenOnlyWhenAllowedAndQuiet(t *testing.T) {
	for _, c := range []struct {
		name  string
		front bool
		quiet bool
	}{
		{"not allowed", false, true},
		{"allowed, the person typed a moment ago", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newFakeMac(t)
			tg := w.target
			guardOtherApp(w)
			if !c.quiet {
				tg.b.watch.mu.Lock()
				tg.b.watch.last = time.Now()
				tg.b.watch.mu.Unlock()
			}
			fronted := false
			fakeSwap(t, &axSetAttributeValue, func(el, a, _ uintptr) int32 {
				if goStr(a) == "AXFrontmost" || goStr(a) == "AXMain" {
					fronted = true
				}
				return axSuccess
			})
			if _, err := tg.Type(context.Background(), Keys{Text: "x"}, c.front); !errors.Is(err, ErrBusy) {
				t.Errorf("%v", err)
			}
			if fronted {
				t.Error("the app was brought to the front")
			}
			if len(w.posted) != 0 {
				t.Errorf("%d events posted", len(w.posted))
			}
		})
	}
}

// The person working in the app holds both input and actions back.
func TestMacGuardPersonWorkingHoldsInputAndActions(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	tg.b.watch.mu.Lock()
	tg.b.watch.in = map[uint32]time.Time{1: time.Now()}
	tg.b.watch.mu.Unlock()
	if _, err := tg.Type(context.Background(), Keys{Text: "x"}, false); !errors.Is(err, ErrBusy) || len(w.posted) != 0 {
		t.Errorf("type: %v, %d events", err, len(w.posted))
	}
	performed := guardTrackPerform(t)
	id := guardName(w, w.hit, "AXTextArea")
	if _, err := tg.Act(context.Background(), "invoke", id, ""); !errors.Is(err, ErrBusy) || *performed {
		t.Errorf("act: %v, performed %v", err, *performed)
	}
}

func guardName(w *fakeMac, el uintptr, role string) string {
	return w.target.ids.name(w.target.keyOf(el), "", MacControlType(role, ""), cfRetain(el))
}

// guardTrackPerform makes every element pressable and reports whether
// an action was performed.
func guardTrackPerform(t *testing.T) *bool {
	performed := false
	fakeSwap(t, &axCopyActionNames, func(_ uintptr, out *uintptr) int32 {
		press := cfStr("AXPress")
		*out = cfArrayOf([]uintptr{press})
		release(press)
		return axSuccess
	})
	fakeSwap(t, &axPerformAction, func(uintptr, uintptr) int32 { performed = true; return axSuccess })
	return &performed
}

// ---- browser pages around input and actions --------------------------

func guardBrowser(w *fakeMac, url string) uintptr {
	w.target.browser = true
	p := w.page(url)
	w.kids(w.target.win, p)
	return p
}

func TestMacGuardBrowserPagesAroundInput(t *testing.T) {
	t.Run("a local page before", func(t *testing.T) {
		w := newFakeMac(t)
		guardBrowser(w, "http://127.0.0.1/")
		if _, err := w.target.Type(context.Background(), Keys{Text: "x"}, false); !errors.Is(err, ErrRefused) || len(w.posted) != 0 {
			t.Errorf("%v, %d events", err, len(w.posted))
		}
	})
	t.Run("the page moved to this computer between chunks", func(t *testing.T) {
		w := newFakeMac(t)
		p := guardBrowser(w, "https://192.0.2.1/")
		guardAfterFirst(w, func() { w.attrs[p]["AXURL"] = w.str("http://127.0.0.1/") })
		if _, err := w.target.Type(context.Background(), Keys{Text: guardTwoChunks}, false); !errors.Is(err, ErrRefused) {
			t.Errorf("%v", err)
		}
		if len(w.posted) != guardFirstChunkEvents {
			t.Errorf("%d events posted, want the first chunk's %d", len(w.posted), guardFirstChunkEvents)
		}
	})
	t.Run("the page moved to this computer during the action", func(t *testing.T) {
		w := newFakeMac(t)
		p := guardBrowser(w, "https://192.0.2.1/")
		guardAfterFirst(w, func() { w.attrs[p]["AXURL"] = w.str("http://127.0.0.1/") })
		if _, err := w.target.Type(context.Background(), Keys{Combo: "enter"}, false); !errors.Is(err, ErrRefused) {
			t.Errorf("%v", err)
		}
	})
}

func TestMacGuardBrowserPagesAroundActionsAndReads(t *testing.T) {
	t.Run("act on a local page", func(t *testing.T) {
		w := newFakeMac(t)
		guardBrowser(w, "http://127.0.0.1/")
		performed := guardTrackPerform(t)
		id := guardName(w, w.hit, "AXTextArea")
		if _, err := w.target.Act(context.Background(), "invoke", id, ""); !errors.Is(err, ErrRefused) || *performed {
			t.Errorf("%v, performed %v", err, *performed)
		}
	})
	t.Run("the action moved the page to this computer", func(t *testing.T) {
		w := newFakeMac(t)
		p := guardBrowser(w, "https://192.0.2.1/")
		guardTrackPerform(t)
		fakeSwap(t, &axPerformAction, func(uintptr, uintptr) int32 {
			w.attrs[p]["AXURL"] = w.str("http://127.0.0.1/")
			return axSuccess
		})
		id := guardName(w, w.hit, "AXTextArea")
		if _, err := w.target.Act(context.Background(), "invoke", id, ""); !errors.Is(err, ErrRefused) {
			t.Errorf("%v", err)
		}
	})
	t.Run("read a local page", func(t *testing.T) {
		w := newFakeMac(t)
		guardBrowser(w, "http://127.0.0.1/")
		if nodes, err := w.target.Read(context.Background(), ReadOptions{MaxNodes: 10}); !errors.Is(err, ErrRefused) {
			t.Errorf("%d nodes, %v", len(nodes), err)
		}
	})
}

// ---- element ids -----------------------------------------------------------

// An id whose element is now in another window resolves to nothing.
func TestMacGuardIDOutsideTheWindowIsStale(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	field := w.element("AXTextField")
	id := guardName(w, field, "AXTextField")
	other := w.element("AXWindow")
	w.attrs[other]["AXParent"] = tg.app
	w.attrs[field]["AXWindow"] = other
	performed := guardTrackPerform(t)
	if _, err := tg.Act(context.Background(), "invoke", id, ""); !errors.Is(err, ErrStale) || *performed {
		t.Errorf("%v, performed %v", err, *performed)
	}
}

// A password field's text is never read.
func TestMacGuardPasswordTextIsNeverRead(t *testing.T) {
	w := newFakeMac(t)
	field := w.element("AXTextField")
	w.attrs[field]["AXSubrole"] = w.str("AXSecureTextField")
	w.attrs[field]["AXValue"] = w.str("hunter2")
	w.attrs[field]["AXWindow"] = w.target.win
	id := w.target.ids.name(w.target.keyOf(field), "", MacControlType("AXTextField", "AXSecureTextField"), cfRetain(field))
	text, err := w.target.Text(context.Background(), id)
	if !errors.Is(err, ErrRefused) || strings.Contains(text, "hunter2") {
		t.Errorf("%q, %v", text, err)
	}
}

// ---- measure ---------------------------------------------------------------

// Every call checks the window is still the one connected.
func TestMacGuardMeasureIdentity(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(w *fakeMac)
	}{
		{"the window number is another process's", func(w *fakeMac) {
			w.windowList = w.arr(w.window(1, 1, 0, cgRect{Size: cgSize{W: 800, H: 600}}))
		}},
		{"the Accessibility window names another number", func(w *fakeMac) {
			fakeSwap(w.t, &axGetWindow, func(_ uintptr, out *uint32) int32 { *out = 2; return axSuccess })
		}},
		{"the process started again", func(w *fakeMac) { w.target.created++ }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newFakeMac(t)
			c.change(w)
			if _, err := w.target.Read(context.Background(), ReadOptions{MaxNodes: 10}); !errors.Is(err, ErrGone) {
				t.Errorf("%v", err)
			}
		})
	}
}

// ---- backend ---------------------------------------------------------------

func guardAttach(t *testing.T, w *fakeMac, bundle string, created uint64) (*target, error) {
	t.Helper()
	b := w.target.b
	b.secret = []byte("guard-secret")
	b.watchOnce.Do(func() {})
	w.attrs[w.target.app]["AXWindows"] = w.arr(w.target.win)
	b.bundles[fmt.Sprintf("%d:%d", w.target.pid, w.target.created)] = bundle
	tok := SignToken(b.secret, WindowID{Handle: 1, PID: uint32(w.target.pid), Created: created})
	tg, err := b.Attach(context.Background(), tok)
	if err != nil {
		return nil, err
	}
	return tg.(*target), nil
}

func TestMacGuardAttachRefusesAndChecks(t *testing.T) {
	for _, bundle := range []string{"com.apple.Terminal", "COM.APPLE.TERMINAL", "com.apple.keychainaccess"} {
		w := newFakeMac(t)
		if tg, err := guardAttach(t, w, bundle, w.target.created); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: %v", bundle, err)
			if tg != nil {
				tg.Close()
				waitReleased(t, tg)
			}
		}
	}
	w := newFakeMac(t)
	if tg, err := guardAttach(t, w, "com.apple.TextEdit", w.target.created+1); !errors.Is(err, ErrGone) {
		t.Errorf("a token of an earlier run of the process: %v", err)
		if tg != nil {
			tg.Close()
			waitReleased(t, tg)
		}
	}
}

// A browser connected through Attach has its pages checked, gets its
// full tree turned on (not Safari), and turned off again at Close.
func TestMacGuardAttachBrowser(t *testing.T) {
	for _, c := range []struct {
		bundle string
		sets   string
	}{
		{"com.google.Chrome", "[true false]"},
		{"com.apple.Safari", "[]"},
	} {
		t.Run(c.bundle, func(t *testing.T) {
			w := newFakeMac(t)
			app := w.target.app
			var sets []bool
			fakeSwap(t, &axSetAttributeValue, func(el, a, v uintptr) int32 {
				if el == app && goStr(a) == "AXEnhancedUserInterface" {
					sets = append(sets, v == cfBooleanTrue)
				}
				return axSuccess
			})
			tg, err := guardAttach(t, w, c.bundle, w.target.created)
			if err != nil {
				t.Fatal(err)
			}
			tg.docWaited = true
			w.kids(tg.win, w.page("http://127.0.0.1/"))
			if _, err := tg.Read(context.Background(), ReadOptions{MaxNodes: 10}); !errors.Is(err, ErrRefused) {
				t.Errorf("read of a local page: %v", err)
			}
			tg.Close()
			waitReleased(t, tg)
			if fmt.Sprint(sets) != c.sets {
				t.Errorf("AXEnhancedUserInterface set %v, want %s", sets, c.sets)
			}
		})
	}
}

// The window list marks Finder as asking every time and a browser as a
// browser.
func TestMacGuardWindowMarks(t *testing.T) {
	w := newFakeMac(t)
	b := w.target.b
	if got := b.window(facts{bundle: "com.apple.finder", exe: "Finder"}); !got.AskEach {
		t.Error("Finder does not ask each time")
	}
	if got := b.window(facts{bundle: "com.google.Chrome", exe: "Google Chrome"}); !got.Browser {
		t.Error("Chrome is not a browser")
	}
}

// The permission prompt is offered only where the person can answer it
// and it is all that is missing; the backend is what offers it.
func TestMacGuardCanRequestAccess(t *testing.T) {
	w := newFakeMac(t)
	b := w.target.b
	fakeSwap(t, &axIsProcessTrusted, func() uint8 { return 0 })
	if !b.CanRequestAccess() {
		t.Error("untrusted on the screen: not offered")
	}
	m := NewManager(b)
	m.SetListen("127.0.0.1", true)
	if !m.CanRequestAccess() {
		t.Error("the manager does not see the backend's offer")
	}
	locked := w.dict(map[uintptr]uintptr{cgSessionOnConsoleKey.get(): cfBooleanTrue, cgSessionLockedKey.get(): cfBooleanTrue})
	fakeSwap(t, &cgSessionCopyCurrentDict, func() uintptr { return cfRetain(locked) })
	if b.CanRequestAccess() {
		t.Error("offered while the screen is locked")
	}
	away := w.dict(map[uintptr]uintptr{cgSessionOnConsoleKey.get(): cfBooleanFalse})
	fakeSwap(t, &cgSessionCopyCurrentDict, func() uintptr { return cfRetain(away) })
	if b.CanRequestAccess() {
		t.Error("offered to a session not on the screen")
	}
}

// This computer's names and addresses are what a page's host is refused
// by.
func TestMacGuardLocalNames(t *testing.T) {
	w := newFakeMac(t)
	b := w.target.b
	b.names, b.namesAt = nil, time.Time{}
	got := b.localNames()
	if h, err := os.Hostname(); err == nil && h != "" && !slices.Contains(got, h) {
		t.Errorf("%v lacks the host name %s", got, h)
	}
	var lan netip.Addr
	for _, a := range LocalAddresses() {
		if !slices.Contains(got, a.String()) {
			t.Errorf("%v lacks the address %s", got, a)
		}
		if a.Is4() && !a.IsLoopback() && !lan.IsValid() {
			lan = a
		}
	}
	if !lan.IsValid() {
		t.Log("no IPv4 address but loopback here; the page check is skipped")
		return
	}
	w.target.browser = true
	w.kids(w.target.win, w.page("http://"+lan.String()+"/"))
	if err := w.target.checkURL(); !errors.Is(err, ErrRefused) {
		t.Errorf("a page at this computer's address %s: %v", lan, err)
	}
}

const guardTerminalPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.apple.Terminal</string>
<key>CFBundleExecutable</key><string>Terminal</string>
</dict></plist>`

func guardApp(t *testing.T, dir, name, plist string) string {
	t.Helper()
	exe := filepath.Join(dir, name, "Contents", "MacOS", "x")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if plist != "" {
		if err := os.WriteFile(filepath.Join(dir, name, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

// bundleFor keeps an answer for one run of a process: another process
// given the same pid is read again. And macOS's own answer for a running
// app comes before the program's path.
func TestMacGuardBundleFor(t *testing.T) {
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	b := &backend{bundles: map[string]string{}}
	pid := int32(os.Getpid())
	const textEdit = "/System/Applications/TextEdit.app/Contents/MacOS/TextEdit"
	if _, err := os.Stat(textEdit); err != nil {
		t.Skip("no TextEdit here")
	}
	if got := b.bundleFor(pid, 1, textEdit); got != "com.apple.TextEdit" {
		t.Fatalf("first run: %q", got)
	}
	term := guardApp(t, t.TempDir(), "Term.app", guardTerminalPlist)
	if got := b.bundleFor(pid, 2, term); got != "com.apple.Terminal" {
		t.Errorf("a later process with the same pid: %q, want com.apple.Terminal", got)
	}
	if out, err := exec.Command("pgrep", "-x", "Finder").Output(); err == nil {
		var finder int32
		fmt.Sscan(strings.Fields(string(out))[0], &finder)
		p, _ := procInfo(finder)
		if got := b.bundleFor(finder, p.created, "/nowhere/Gone"); got != "com.apple.finder" {
			t.Errorf("Finder with its program path unreadable: %q", got)
		}
	}
}

// A program inside apps nested in each other is judged by the outermost
// app: a helper inside Terminal.app is Terminal.
func TestMacGuardAppDirIsTheOutermost(t *testing.T) {
	if got := appDir("/A/Outer.app/Contents/Helpers/Inner.app/Contents/MacOS/x"); got != "/A/Outer.app" {
		t.Errorf("appDir = %q", got)
	}
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	guardApp(t, dir, "Term.app", guardTerminalPlist)
	inner := guardApp(t, filepath.Join(dir, "Term.app", "Contents", "Helpers"), "Helper.app",
		strings.Replace(guardTerminalPlist, "com.apple.Terminal", "com.example.helper", 1))
	if got := bundleOf(inner); got != "com.apple.Terminal" {
		t.Errorf("bundleOf(a helper inside Terminal) = %q", got)
	}
}

// TestMacGuardHelperSleep is the child process of
// TestMacGuardMeasureFlags: it waits to be measured.
func TestMacGuardHelperSleep(t *testing.T) {
	if os.Getenv("LOCALCODE_TEST_GUARD_SLEEP") != "1" {
		t.Skip("child process only")
	}
	time.Sleep(60 * time.Second)
}

// measure flags what makes a window refused.
func TestMacGuardMeasureFlags(t *testing.T) {
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	self := int32(os.Getpid())
	exe, _ := os.Executable()
	exe, _ = filepath.EvalSymlinks(exe)
	b := &backend{ownUID: uint32(os.Geteuid()), bundles: map[string]string{}}

	// Another run of localcode's own program.
	b.ownPath = exe
	if f := b.measure(cgWindow{pid: self, onscreen: true}, axWindow{}, false); f.flags&FlagOwn == 0 {
		t.Errorf("a process of localcode's own program: flags %b", f.flags)
	}
	b.ownPath = ""
	// Another user's process.
	if f := b.measure(cgWindow{pid: 1, onscreen: true}, axWindow{}, false); f.flags&FlagTokenUnreadable == 0 {
		t.Errorf("a root process: flags %b", f.flags)
	}
	// Neither on the screen nor minimized: another Space.
	if f := b.measure(cgWindow{pid: self}, axWindow{}, false); f.flags&FlagCloaked == 0 {
		t.Errorf("off the screen: flags %b", f.flags)
	}
	if f := b.measure(cgWindow{pid: self}, axWindow{minimized: true}, false); f.flags&FlagCloaked != 0 {
		t.Errorf("minimized: flags %b", f.flags)
	}

	// A program inside a .app whose bundle cannot be read.
	dir := filepath.Join(t.TempDir(), "Nameless.app", "Contents", "MacOS")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(dir, "nameless")
	src, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	dst, err := os.OpenFile(child, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(dst, src)
	src.Close()
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(child, "-test.run=^TestMacGuardHelperSleep$")
	cmd.Env = append(os.Environ(), "LOCALCODE_TEST_GUARD_SLEEP=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	var p proc
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if p, _ = procInfo(int32(cmd.Process.Pid)); strings.HasSuffix(p.path, "/nameless") {
			break
		}
	}
	if !strings.HasSuffix(p.path, "/nameless") {
		t.Fatalf("the child's path is %q", p.path)
	}
	f := b.measure(cgWindow{pid: int32(cmd.Process.Pid), onscreen: true}, axWindow{}, false)
	if f.bundle != "" || f.flags&FlagUnresolvedApp == 0 || f.refused() == "" {
		t.Errorf("an app with no bundle id: bundle %q, flags %b, refused %q", f.bundle, f.flags, f.refused())
	}
}

// ---- keys --------------------------------------------------------------------

// Every key KeyRefusalMac's rules name is refused, with the modifiers
// the person's shortcut adds.
func TestMacGuardKeyRefusalMacEveryRule(t *testing.T) {
	for _, c := range []struct {
		keys    string
		browser bool
	}{
		{"ctrl+down", false}, {"ctrl+left", false},
		{"ctrl+f1", false}, {"ctrl+f4", false}, {"ctrl+f7", false}, {"ctrl+f8", false},
		{"cmd+shift+6", false},
		{"cmd+shift+`", false},
		{"cmd+option+shift+q", false},
		{"cmd+option+shift+esc", false},
		{"ctrl+option+cmd+q", false},
		{"cmd+option+v", false},
		{"cmd+shift+f5", false},
		{"cmd+option+shift+h", false},
		{"cmd+option+shift+d", false},
		{"cmd+option+c", true}, {"cmd+option+k", true}, {"cmd+option+e", true},
		{"cmd+shift+i", true}, {"cmd+shift+j", true},
		{"cmd+f12", true},
	} {
		k, err := ParseKeys(c.keys)
		if err != nil {
			t.Fatalf("%q: %v", c.keys, err)
		}
		if why := KeyRefusalMac(k, c.browser); why == "" {
			t.Errorf("%q (browser %v) is let through", c.keys, c.browser)
		}
	}
}

// A sheet is the connected window's own only when it hangs off it: the
// key window being a sheet of another window refuses input.
func TestMacGuardSheetOfAnotherWindowIsNotIt(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	other, sheet := w.element("AXWindow"), w.element("AXSheet")
	w.attrs[other]["AXParent"] = tg.app
	w.attrs[sheet]["AXParent"] = other
	w.attrs[tg.app]["AXFocusedWindow"] = sheet
	if _, err := tg.Type(context.Background(), Keys{Text: "x"}, false); !errors.Is(err, ErrBusy) || len(w.posted) != 0 {
		t.Errorf("%v, %d events", err, len(w.posted))
	}
}

// A minimized window gets no input.
func TestMacGuardMinimizedRefusesInput(t *testing.T) {
	w := newFakeMac(t)
	w.attrs[w.target.win]["AXMinimized"] = cfBooleanTrue
	if _, err := w.target.Type(context.Background(), Keys{Text: "x"}, false); !errors.Is(err, ErrRefused) || len(w.posted) != 0 {
		t.Errorf("%v, %d events", err, len(w.posted))
	}
}
