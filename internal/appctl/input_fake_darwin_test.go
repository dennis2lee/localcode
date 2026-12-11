//go:build darwin

package appctl

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

// The backend's checks and input paths run against fake bindings: every
// Accessibility call, the window list, the event source and the posting
// of events are replaced, so nothing here reads a real app, posts input,
// moves the pointer, takes a picture or asks for a permission. The Core
// Foundation objects are real. Not parallel: the bindings are package
// variables, put back by Cleanup.
//
// First found by a delegated review (codex, 2026-12-04), each test failing
// against the code it reviewed.

func fakeSwap[T any](t *testing.T, dst *T, value T) {
	old := *dst
	*dst = value
	t.Cleanup(func() { *dst = old })
}

type fakeMac struct {
	t      *testing.T
	target *target
	// attrs are each fake element's attributes; an element is a CFString
	// with a name of its own.
	attrs  map[uintptr]map[string]uintptr
	bounds map[uintptr]cgRect
	// windowList is what the window server lists, front first.
	windowList uintptr
	// hit is the element a hit test at any point answers; pids gives an
	// element a process other than the target's.
	hit  uintptr
	pids map[uintptr]int32
	// posted are the events posted, in order.
	posted []macEvent
	events map[uintptr]macEvent
	cursor cgPoint
	// count is the person's input count; failCreate fails the event
	// creation with this number (from 1).
	count       uint32
	createCount int
	failCreate  int
	afterPost   func(macEvent)
	// errs are the Accessibility errors attributes answer (attrError),
	// by the number that stands for each.
	errs map[int64]int32
}

// attrError has el answer attr with the Accessibility error code, as an
// AXValue holding it inside a multiple-attribute read.
func (w *fakeMac) attrError(el uintptr, attr string, code int32) {
	n := int64(200000 + len(w.errs))
	w.errs[n] = code
	w.attrs[el][attr] = w.num(n)
}

func (w *fakeMac) keep(p uintptr) uintptr    { w.t.Cleanup(func() { release(p) }); return p }
func (w *fakeMac) str(s string) uintptr      { return w.keep(cfStr(s)) }
func (w *fakeMac) arr(xs ...uintptr) uintptr { return w.keep(cfArrayOf(xs)) }

func (w *fakeMac) num(n int64) uintptr {
	return w.keep(cfNumberCreate(0, cfNumberSInt64Type, unsafe.Pointer(&n)))
}

func (w *fakeMac) dict(m map[uintptr]uintptr) uintptr {
	var keys, vals []uintptr
	for k, v := range m {
		keys = append(keys, k)
		vals = append(vals, v)
	}
	return w.keep(cfDictionaryCreate(0, unsafe.Pointer(&keys[0]), unsafe.Pointer(&vals[0]), int64(len(keys)), cfTypeDictKeyCallBacks, cfTypeDictValCB))
}

func (w *fakeMac) element(role string) uintptr {
	p := w.str(fmt.Sprintf("fake-element-%d", len(w.attrs)))
	w.attrs[p] = map[string]uintptr{"AXRole": w.str(role)}
	return p
}

func (w *fakeMac) kids(p uintptr, xs ...uintptr) { w.attrs[p]["AXChildren"] = w.arr(xs...) }

// page is a web page with this address ("" for none) and some content.
func (w *fakeMac) page(url string) uintptr {
	p := w.element("AXWebArea")
	w.attrs[p]["AXPosition"] = w.num(fakePoint)
	w.attrs[p]["AXSize"] = w.num(fakeSize)
	if url != "" {
		w.attrs[p]["AXURL"] = w.str(url)
	}
	w.kids(p, w.element("AXStaticText"))
	return p
}

// AXValue stand-ins: a number that the fake AXValue functions read as a
// point at (10, 10) or a size of 400 by 300.
const (
	fakePoint = 100001
	fakeSize  = 100002
)

func (w *fakeMac) window(id uint32, pid int32, layer int64, r cgRect) uintptr {
	b := w.dict(map[uintptr]uintptr{w.str("fake-bounds"): w.num(int64(id))})
	w.bounds[b] = r
	return w.dict(map[uintptr]uintptr{
		cgWindowNumber: w.num(int64(id)), cgWindowOwnerPID: w.num(int64(pid)), cgWindowLayer: w.num(layer),
		cgWindowBounds: b, cgWindowIsOnscreen: cfBooleanTrue, cgWindowAlpha: w.num(1),
	})
}

func (w *fakeMac) event(e macEvent) uintptr {
	w.createCount++
	if w.createCount == w.failCreate {
		return 0
	}
	p := cfStr(fmt.Sprintf("event-%d", w.createCount))
	w.events[p] = e
	return p // post releases what it made
}

// newFakeMac is a connected window 1 of this process, 800 by 600 at the
// screen's top left, in front with the keyboard, with a text area that
// every hit test answers.
func newFakeMac(t *testing.T) *fakeMac {
	t.Helper()
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	w := &fakeMac{t: t, attrs: map[uintptr]map[string]uintptr{}, bounds: map[uintptr]cgRect{},
		events: map[uintptr]macEvent{}, pids: map[uintptr]int32{}, errs: map[int64]int32{}}
	pid := int32(os.Getpid())
	p, ok := procInfo(pid)
	if !ok {
		t.Fatal("this process could not be read")
	}
	app, win, sys := w.element("AXApplication"), w.element("AXWindow"), w.element("AXSystemWide")
	w.attrs[app]["AXFocusedWindow"] = win
	w.attrs[app]["AXHidden"] = cfBooleanFalse
	w.attrs[sys]["AXFocusedApplication"] = app
	w.attrs[win]["AXMinimized"] = cfBooleanFalse
	w.attrs[win]["AXTitle"] = w.str("fake window")
	w.attrs[win]["AXParent"] = app
	text := w.element("AXTextArea")
	w.attrs[text]["AXWindow"] = win
	w.attrs[text]["AXParent"] = win
	w.hit = text
	w.windowList = w.arr(w.window(1, pid, 0, cgRect{Size: cgSize{W: 800, H: 600}}))
	b := &backend{ownUID: uint32(os.Geteuid()), src: 1, inputLock: make(chan struct{}, 1), logf: func(string, ...any) {},
		live: map[*target]struct{}{}, bundles: map[string]string{}, names: []string{"fake-host"}, namesAt: time.Now()}
	b.holderOnce.Do(func() { b.holder = "fake" })
	tg := &target{b: b, pid: pid, created: p.created, wid: 1, win: win, app: app, exe: "fake",
		docWaited: true, shown: FrameFor(0, 0, 800, 600)}
	tg.ids = newElementIDs[uintptr](4000, release)
	t.Cleanup(func() { tg.ids.clear() })
	w.target = tg

	fakeSwap(t, &axUIElementGetTypeID, cfStringGetTypeID)
	fakeSwap(t, &axGetPid, func(el uintptr, out *int32) int32 {
		*out = pid
		if other, ok := w.pids[el]; ok {
			*out = other
		}
		return axSuccess
	})
	fakeSwap(t, &axGetWindow, func(el uintptr, out *uint32) int32 {
		if el != win {
			return axErrInvalidUIElement
		}
		*out = 1
		return axSuccess
	})
	fakeSwap(t, &axCopyAttributeValue, func(el, a uintptr, out *uintptr) int32 {
		v := w.attrs[el][goStr(a)]
		if v == 0 {
			return axErrNoValue
		}
		*out = cfRetain(v)
		return axSuccess
	})
	fakeSwap(t, &axCopyMultipleAttributeValues, func(el, a uintptr, _ uint32, out *uintptr) int32 {
		if w.attrs[el] == nil {
			return axErrInvalidUIElement
		}
		var vals []uintptr
		for _, key := range cfArray(a) {
			v := w.attrs[el][goStr(key)]
			if v == 0 {
				v = cfBooleanFalse
			}
			vals = append(vals, v)
		}
		*out = cfArrayOf(vals)
		return axSuccess
	})
	fakeSwap(t, &axValueGetTypeID, cfNumberGetTypeID)
	fakeSwap(t, &axValueGetType, func(v uintptr) uint32 {
		n, _ := cfInt(v)
		switch {
		case n == fakePoint:
			return axValueTypeCGPoint
		case n == fakeSize:
			return axValueTypeCGSize
		case w.errs[n] != 0:
			return axValueTypeAXError
		}
		return 0
	})
	fakeSwap(t, &axValueGetValue, func(v uintptr, typ uint32, out unsafe.Pointer) uint8 {
		if typ == axValueTypeAXError {
			n, _ := cfInt(v)
			*(*int32)(out) = w.errs[n]
			return 1
		}
		if typ == axValueTypeCGPoint {
			*(*cgPoint)(out) = cgPoint{10, 10}
		} else {
			*(*cgSize)(out) = cgSize{400, 300}
		}
		return 1
	})
	fakeSwap(t, &axCopyActionNames, func(_ uintptr, out *uintptr) int32 { *out = cfArrayOf(nil); return axSuccess })
	fakeSwap(t, &axIsAttributeSettable, func(_, _ uintptr, out *uint8) int32 { *out = 0; return axSuccess })
	fakeSwap(t, &axCreateSystemWide, func() uintptr { return cfRetain(sys) })
	fakeSwap(t, &axCreateApplication, func(int32) uintptr { return cfRetain(app) })
	fakeSwap(t, &axSetAttributeValue, func(uintptr, uintptr, uintptr) int32 { return axSuccess })
	fakeSwap(t, &axPerformAction, func(uintptr, uintptr) int32 { return axSuccess })
	fakeSwap(t, &axCopyElementAtPosition, func(_ uintptr, _, _ float32, out *uintptr) int32 {
		if w.hit == 0 {
			return axErrNoValue
		}
		*out = cfRetain(w.hit)
		return axSuccess
	})
	fakeSwap(t, &axIsProcessTrusted, func() uint8 { return 1 })
	session := w.dict(map[uintptr]uintptr{cgSessionOnConsoleKey.get(): cfBooleanTrue})
	fakeSwap(t, &cgSessionCopyCurrentDict, func() uintptr { return cfRetain(session) })
	fakeSwap(t, &cgWindowListCopyWindowInfo, func(uint32, uint32) uintptr { return cfRetain(w.windowList) })
	fakeSwap(t, &cgRectMakeWithDictionary, func(d uintptr, out *cgRect) uint8 { *out = w.bounds[d]; return 1 })
	fakeSwap(t, &isSecureEventInputEnabled, func() uint8 { return 0 })
	fakeSwap(t, &cgEventSourceCounter, func(_ int32, typ uint32) uint32 {
		if typ == 10 {
			return w.count
		}
		return 0
	})
	fakeSwap(t, &cgEventSourceKeyState, func(int32, uint16) bool { return false })
	fakeSwap(t, &cgEventSourceButtonState, func(int32, uint32) bool { return false })
	fakeSwap(t, &cgEventCreate, func(uintptr) uintptr { return cfStr("cursor") })
	fakeSwap(t, &cgEventGetLocation, func(uintptr) cgPoint { return w.cursor })
	fakeSwap(t, &cgEventCreateMouseEvent, func(_ uintptr, typ uint32, at cgPoint, button uint32) uintptr {
		return w.event(macEvent{mouse: true, typ: typ, at: at, button: button})
	})
	fakeSwap(t, &cgEventCreateKeyboardEvent, func(_ uintptr, code uint16, down bool) uintptr {
		return w.event(macEvent{stroke: MacStroke{Code: code, Down: down}})
	})
	fakeSwap(t, &cgEventCreateScrollWheel2, func(_ uintptr, _, _ uint32, dy, dx, _ int32) uintptr {
		return w.event(macEvent{scroll: true, dy: dy, dx: dx})
	})
	fakeSwap(t, &cgEventSetFlags, func(p uintptr, f uint64) {
		e := w.events[p]
		e.stroke.Flags = MacFlags(f)
		w.events[p] = e
	})
	fakeSwap(t, &cgEventSetIntegerField, func(uintptr, uint32, int64) {})
	fakeSwap(t, &cgEventKeyboardSetUnicode, func(uintptr, uint64, *uint16) {})
	fakeSwap(t, &cgEventSetLocation, func(p uintptr, at cgPoint) {
		e := w.events[p]
		e.at = at
		w.events[p] = e
	})
	fakeSwap(t, &cgEventPost, func(_ uint32, p uintptr) {
		e := w.events[p]
		w.posted = append(w.posted, e)
		if e.mouse {
			w.cursor = e.at
		}
		if w.afterPost != nil {
			w.afterPost(e)
		}
	})
	fakeSwap(t, &cgWarpMouseCursorPosition, func(p cgPoint) int32 { w.cursor = p; return 0 })
	fakeSwap(t, &cgRequestScreenCapture, func() bool { panic("a fake test asked for Screen Recording") })
	fakeSwap(t, &axIsProcessTrustedWithOptions, func(uintptr) uint8 { panic("a fake test asked for Accessibility") })
	fakeSwap(t, &cgWindowListCreateImage, func(cgRect, uint32, uint32, uint32) uintptr { panic("a fake test took a picture") })
	return w
}

func TestFakeMacBrowserPagesAreChecked(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	tg.browser = true
	w.kids(tg.win, w.page("https://192.0.2.1/"))
	if err := tg.checkURL(); err != nil {
		t.Fatalf("one page on another computer: %v", err)
	}
	w.kids(tg.win, w.page("https://192.0.2.1/"), w.page("http://127.0.0.1/"))
	if err := tg.checkURL(); !errors.Is(err, ErrRefused) {
		t.Fatalf("a page on this computer beside it: %v", err)
	}
	w.kids(tg.win, w.page(""))
	if err := tg.checkURL(); !errors.Is(err, ErrRefused) {
		t.Fatalf("a page with no address: %v", err)
	}
	w.kids(tg.win, w.element("AXGroup"))
	if err := tg.checkURL(); !errors.Is(err, ErrRefused) {
		t.Fatalf("no page: %v", err)
	}
}

func TestFakeMacBrowserSearchCutShortRefuses(t *testing.T) {
	for _, mode := range []string{"siblings", "depth", "visits"} {
		t.Run(mode, func(t *testing.T) {
			w := newFakeMac(t)
			tg := w.target
			tg.browser = true
			safe, local := w.page("https://192.0.2.1/"), w.page("http://127.0.0.1/")
			switch mode {
			case "siblings":
				kids := []uintptr{safe}
				for len(kids) < maxSiblings {
					kids = append(kids, w.element("AXGroup"))
				}
				w.kids(tg.win, append(kids, local)...)
			case "depth":
				parent := w.element("AXGroup")
				w.kids(tg.win, safe, parent)
				for i := 1; i < maxDocumentDepth; i++ {
					next := w.element("AXGroup")
					w.kids(parent, next)
					parent = next
				}
				w.kids(parent, local)
			case "visits":
				groups := []uintptr{safe}
				for i := 0; i < 4; i++ {
					g := w.element("AXGroup")
					var kids []uintptr
					for j := 0; j < 499; j++ {
						kids = append(kids, w.element("AXGroup"))
					}
					if i == 3 {
						kids = append(kids, local)
					}
					w.kids(g, kids...)
					groups = append(groups, g)
				}
				w.kids(tg.win, groups...)
			}
			if err := tg.checkURL(); !errors.Is(err, errDocumentsCut) {
				t.Errorf("a search cut short by %s, with a page on this computer past the cut: %v", mode, err)
			}
		})
	}
}

func TestFakeMacInWindow(t *testing.T) {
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
	if !in(w.hit) {
		t.Error("an element of the window is not in it")
	}
	// A menu of the app's own, outside any window: the window's only when
	// the model acted on the window after the person last did, as when it
	// right-clicked there.
	menu, item := w.element("AXMenu"), w.element("AXMenuItem")
	w.attrs[item]["AXParent"] = menu
	if in(item) {
		t.Error("an app menu is in the window before the model acted")
	}
	for _, parent := range []uintptr{0, tg.app} {
		if parent != 0 {
			w.attrs[menu]["AXParent"] = parent
		}
		tg.b.noteActed(tg, time.Now())
		if !in(item) {
			t.Errorf("an item of the app's menu (parent %v) is not in the window after the model acted", parent != 0)
		}
		tg.b.watch.mu.Lock()
		tg.b.watch.last = time.Now().Add(time.Millisecond)
		tg.b.watch.mu.Unlock()
		if in(item) {
			t.Errorf("an item of the app's menu (parent %v) is in the window after the person used the computer", parent != 0)
		}
		tg.b.watch.mu.Lock()
		tg.b.watch.last = time.Time{}
		tg.b.watch.mu.Unlock()
	}
	// An element of another window of the same app, under a menu.
	other, omenu, oitem := w.element("AXWindow"), w.element("AXMenu"), w.element("AXMenuItem")
	w.attrs[oitem]["AXWindow"] = other
	w.attrs[oitem]["AXParent"] = omenu
	w.attrs[omenu]["AXParent"] = other
	if in(oitem) {
		t.Error("an element whose window is another one, under a menu, is in the connected window")
	}
	// A sheet on the connected window names its own window.
	sheet, button := w.element("AXSheet"), w.element("AXButton")
	w.attrs[sheet]["AXParent"] = tg.win
	w.attrs[button]["AXWindow"] = sheet
	if !in(button) {
		t.Error("a button of a sheet on the window is not in it")
	}
	w.pids[w.hit] = 1
	if in(w.hit) {
		t.Error("an element of another process is in the window")
	}
}

func TestFakeMacPartialPostReleases(t *testing.T) {
	for _, kind := range []string{"key", "click"} {
		t.Run(kind, func(t *testing.T) {
			w := newFakeMac(t)
			var err error
			if kind == "key" {
				w.failCreate = 2
				_, err = w.target.Type(context.Background(), Keys{Combo: "cmd+enter"}, false)
			} else {
				w.failCreate = 3
				_, err = w.target.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false)
			}
			if err == nil {
				t.Fatal("the failed event creation was not reached")
			}
			held := false
			for _, e := range w.posted {
				switch {
				case kind == "key" && e.stroke.Code == macKeyCommand:
					held = e.stroke.Down
				case kind == "click" && e.typ == evLeftDown:
					held = true
				case kind == "click" && e.typ == evLeftUp:
					held = false
				}
			}
			if held {
				t.Errorf("%s left down after %v (%d events posted)", kind, err, len(w.posted))
			}
		})
	}
}

func TestFakeMacInterruptedDragReleasesWhereThePointerIs(t *testing.T) {
	w := newFakeMac(t)
	// The person's input arrives as the button goes down.
	w.afterPost = func(e macEvent) {
		if e.mouse && e.typ == evLeftDown {
			w.count++
		}
	}
	_, err := w.target.Pointer(context.Background(), Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false)
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("the drag was not stopped: %v", err)
	}
	ups := 0
	for _, e := range w.posted {
		if e.typ == evLeftUp {
			ups++
			if e.at != (cgPoint{20, 20}) {
				t.Errorf("stopped before its first step, the drag let go at (%g, %g), not where it pressed", e.at.X, e.at.Y)
			}
		}
	}
	if ups != 1 {
		t.Errorf("%d releases posted", ups)
	}

	// Stopped after its third step, it lets go there, inside the window.
	w = newFakeMac(t)
	steps := 0
	w.afterPost = func(e macEvent) {
		if e.mouse && e.typ == evLeftDragged {
			if steps++; steps == 3 {
				w.count++
			}
		}
	}
	if _, err := w.target.Pointer(context.Background(), Pointer{Kind: "drag", X: 20, Y: 20, ToX: 700, ToY: 500}, false); !errors.Is(err, ErrBusy) {
		t.Fatalf("the drag was not stopped: %v", err)
	}
	last := cgPoint{}
	for _, e := range w.posted {
		switch e.typ {
		case evLeftDragged:
			last = e.at
		case evLeftUp:
			if e.at != last {
				t.Errorf("stopped after a step, the drag let go at (%g, %g), not at the step's (%g, %g)", e.at.X, e.at.Y, last.X, last.Y)
			}
		}
	}
}

func TestFakeMacClickTarget(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	pid := tg.pid
	// The Dock's window spans the screen at layer 20 and lets clicks
	// through: the hit test answers the window below.
	w.windowList = w.arr(w.window(7, 1, 20, cgRect{Size: cgSize{W: 1024, H: 768}}), w.window(1, pid, 0, cgRect{Size: cgSize{W: 800, H: 600}}))
	if got, err := tg.over(cgPoint{20, 20}); err != nil || got != "" {
		t.Errorf("a click the window takes, under the Dock's window: %q, %v", got, err)
	}
	// Another window of the same app over the point.
	other, field := w.element("AXWindow"), w.element("AXTextField")
	w.attrs[other]["AXParent"] = tg.app
	w.attrs[field]["AXWindow"] = other
	w.hit = field
	if got, err := tg.over(cgPoint{20, 20}); err != nil || got == "" {
		t.Errorf("a click another window of the app takes: %q, %v", got, err)
	}
	// Another app's element.
	w.hit = w.element("AXButton")
	w.pids[w.hit] = 1
	if got, err := tg.over(cgPoint{20, 20}); err != nil || got == "" {
		t.Errorf("a click another app takes: %q, %v", got, err)
	}
	// Nothing macOS can name.
	w.hit = 0
	if got, err := tg.over(cgPoint{20, 20}); err != nil || got == "" {
		t.Errorf("a click macOS cannot say the target of: %q, %v", got, err)
	}
}

func TestFakeMacClickPosts(t *testing.T) {
	w := newFakeMac(t)
	if _, err := w.target.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false); err != nil {
		t.Fatal(err)
	}
	var types []uint32
	for _, e := range w.posted {
		types = append(types, e.typ)
	}
	if fmt.Sprint(types) != fmt.Sprint([]uint32{evMoved, evLeftDown, evLeftUp}) {
		t.Errorf("posted %v", types)
	}
}

// layout makes the keyboard layout the one whose keys type plain, and
// shifted with Shift.
func (w *fakeMac) layout(plain, shifted map[uint16]uint16) {
	source, data := w.str("layout-source"), w.str("layout-data")
	fakeSwap(w.t, &tisCopyASCIICapableLayout, func() uintptr { return cfRetain(source) })
	fakeSwap(w.t, &tisGetInputSourceProperty, func(uintptr, uintptr) uintptr { return data })
	fakeSwap(w.t, &cfDataGetBytePtr, func(uintptr) *byte { return nil })
	fakeSwap(w.t, &lmGetKbdType, func() uint8 { return 0 })
	fakeSwap(w.t, &ucKeyTranslate, func(_ *byte, code, _ uint16, mods, _, _ uint32, _ *uint32, _ uint64, n *uint64, out *uint16) int32 {
		*n = 0
		m := plain
		if mods == ucShiftState {
			m = shifted
		}
		if c := m[code]; c != 0 {
			*n, *out = 1, c
		}
		return 0
	})
}

func TestFakeMacShiftedCharacterIsJudgedAsItsKey(t *testing.T) {
	w := newFakeMac(t)
	// A US layout: these characters are Shift and a digit or `.
	w.layout(
		map[uint16]uint16{0x14: '3', 0x15: '4', 0x17: '5', 0x16: '6', 0x32: '`', 0x00: 'a'},
		map[uint16]uint16{0x14: '#', 0x15: '$', 0x17: '%', 0x16: '^', 0x32: '~', 0x00: 'A'})
	for _, s := range []string{"cmd+#", "cmd+$", "cmd+%", "cmd+^", "cmd+~"} {
		_, err := w.target.Type(context.Background(), Keys{Combo: s}, false)
		if !errors.Is(err, ErrRefused) {
			t.Errorf("%s (Command, Shift and a refused key): %v", s, err)
		}
	}
	if len(w.posted) != 0 {
		t.Errorf("%d events posted", len(w.posted))
	}
	if _, err := w.target.Type(context.Background(), Keys{Combo: "cmd+a"}, false); err != nil {
		t.Errorf("cmd+a: %v", err)
	}
	if len(w.posted) == 0 {
		t.Error("cmd+a posted nothing")
	}
}

// On a layout whose digit keys type other characters, and the digits
// with Shift (French AZERTY), a refused key is refused by the key it is
// on: Command, Shift and the 3 key take a picture of the screen whether
// it is asked for as cmd+3 or as the 3 key's own character.
func TestFakeMacKeysAreJudgedByTheKeyTheyAreOn(t *testing.T) {
	azerty := func(t *testing.T) *fakeMac {
		w := newFakeMac(t)
		w.layout(
			map[uint16]uint16{0x14: '"', 0x15: '\'', 0x17: '(', 0x16: '-', 0x00: 'q'},
			map[uint16]uint16{0x14: '3', 0x15: '4', 0x17: '5', 0x16: '6', 0x00: 'Q'})
		return w
	}
	for _, combo := range []string{`cmd+shift+"`, `cmd+shift+'`, `cmd+shift+(`, "cmd+3", "cmd+4", "cmd+5"} {
		w := azerty(t)
		if _, err := w.target.Type(context.Background(), Keys{Combo: combo}, false); !errors.Is(err, ErrRefused) {
			t.Errorf("%s on AZERTY: %v", combo, err)
		}
		if len(w.posted) != 0 {
			t.Errorf("%s on AZERTY: %d events posted", combo, len(w.posted))
		}
	}
	w := azerty(t)
	if _, err := w.target.Type(context.Background(), Keys{Combo: "cmd+q"}, false); err != nil || len(w.posted) == 0 {
		t.Errorf("cmd+q on AZERTY: %v, %d events", err, len(w.posted))
	}

	// Dvorak types "." on the key of the US V, and ">" with Shift: the key
	// is judged by its US place too, which shortcuts bound to a key (and
	// Dvorak's QWERTY-with-Command variant) go by.
	for _, combo := range []string{"cmd+.", "cmd+>", "cmd+v"} {
		w := newFakeMac(t)
		w.layout(map[uint16]uint16{0x09: '.', 0x2F: 'v'}, map[uint16]uint16{0x09: '>', 0x2F: 'V'})
		if _, err := w.target.Type(context.Background(), Keys{Combo: combo}, false); !errors.Is(err, ErrRefused) || len(w.posted) != 0 {
			t.Errorf("%s on Dvorak: %v, %d events", combo, err, len(w.posted))
		}
	}

	// And by every character it types: a key that types "!" and, with
	// Shift, "3" is a picture of the screen with Command and Shift; one
	// that types "v" and, with Shift, "?" is pasting.
	for _, combo := range []string{"cmd+shift+!", "cmd+?"} {
		w := newFakeMac(t)
		w.layout(map[uint16]uint16{0x00: '!', 0x01: 'v'}, map[uint16]uint16{0x00: '3', 0x01: '?'})
		if _, err := w.target.Type(context.Background(), Keys{Combo: combo}, false); !errors.Is(err, ErrRefused) || len(w.posted) != 0 {
			t.Errorf("%s: %v, %d events", combo, err, len(w.posted))
		}
	}

	// A UK layout types # on its own key: Command and that key is not a
	// picture of the screen, while cmd+3 (its key's plain digit with
	// Shift) on US is.
	uk := newFakeMac(t)
	uk.layout(map[uint16]uint16{0x14: '3', 0x2A: '#'}, map[uint16]uint16{0x14: 0x00A3, 0x2A: '~'})
	if _, err := uk.target.Type(context.Background(), Keys{Combo: "cmd+#"}, false); err != nil || len(uk.posted) == 0 {
		t.Errorf("cmd+# on UK: %v, %d events", err, len(uk.posted))
	}
}

func TestFakeMacCtrlFunctionKeysAreRefused(t *testing.T) {
	for _, combo := range []string{"ctrl+f2", "ctrl+f3", "ctrl+f6"} {
		w := newFakeMac(t)
		if _, err := w.target.Type(context.Background(), Keys{Combo: combo}, false); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: %v", combo, err)
		}
		if len(w.posted) != 0 {
			t.Errorf("%s: %d events posted", combo, len(w.posted))
		}
	}
}

// Keys go to the app's focused element, which can be in another window
// of the app while the connected one is still its focused window.
func TestFakeMacKeysNeedTheFocusInTheWindow(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	other := w.element("AXWindow")
	field := w.element("AXTextField")
	w.attrs[other]["AXParent"] = tg.app
	w.attrs[field]["AXWindow"] = other
	w.attrs[field]["AXParent"] = other
	w.attrs[tg.app]["AXFocusedUIElement"] = field
	if _, err := tg.Type(context.Background(), Keys{Text: "secret"}, false); !errors.Is(err, ErrBusy) {
		t.Errorf("focus in another window: %v", err)
	}
	if len(w.posted) != 0 {
		t.Errorf("focus in another window: %d events posted", len(w.posted))
	}

	mine := w.element("AXTextArea")
	w.attrs[mine]["AXWindow"] = tg.win
	w.attrs[mine]["AXParent"] = tg.win
	w.attrs[tg.app]["AXFocusedUIElement"] = mine
	if _, err := tg.Type(context.Background(), Keys{Text: "ok"}, false); err != nil || len(w.posted) == 0 {
		t.Errorf("focus in the window: %v, %d events", err, len(w.posted))
	}
}

// The menu bar's menus, and a menu another window of the app opened, are
// outside the window: AppKit's menu items have no AXWindow, so only the
// walk up their parents tells.
func TestFakeMacMenusOutsideTheWindow(t *testing.T) {
	t.Run("menu bar", func(t *testing.T) {
		w := newFakeMac(t)
		tg := w.target
		bar, title, menu, item := w.element("AXMenuBar"), w.element("AXMenuBarItem"), w.element("AXMenu"), w.element("AXMenuItem")
		w.attrs[bar]["AXParent"] = tg.app
		w.attrs[title]["AXParent"] = bar
		w.attrs[menu]["AXParent"] = title
		w.attrs[item]["AXParent"] = menu
		w.hit = item
		if in, err := tg.inWindow(item); err != nil || in {
			t.Errorf("inWindow: %v, %v", in, err)
		}
		if _, err := tg.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, false); !errors.Is(err, ErrBusy) {
			t.Errorf("click: %v", err)
		}
		if len(w.posted) != 0 {
			t.Errorf("%d events posted", len(w.posted))
		}
	})
	t.Run("another window's pop-up menu", func(t *testing.T) {
		w := newFakeMac(t)
		tg := w.target
		other, button, menu, item := w.element("AXWindow"), w.element("AXPopUpButton"), w.element("AXMenu"), w.element("AXMenuItem")
		w.attrs[other]["AXParent"] = tg.app
		w.attrs[button]["AXParent"] = other
		w.attrs[button]["AXWindow"] = other
		w.attrs[menu]["AXParent"] = button
		w.attrs[item]["AXParent"] = menu
		w.hit = item
		if in, err := tg.inWindow(item); err != nil || in {
			t.Errorf("inWindow: %v, %v", in, err)
		}
		if why, err := tg.over(cgPoint{20, 20}); err != nil || why == "" {
			t.Errorf("over: %q, %v", why, err)
		}
		// Also after the model acted: the menu hangs off another window,
		// not off the app.
		tg.b.noteActed(tg, time.Now())
		if !tg.ownMenus() {
			t.Fatal("the model's action does not count")
		}
		if in, err := tg.inWindow(item); err != nil || in {
			t.Errorf("inWindow after the model acted: %v, %v", in, err)
		}
	})
}

// A part of a browser window that cannot be read fails the page check:
// a local page could be in it.
func TestFakeMacUnreadablePagePartRefuses(t *testing.T) {
	t.Run("one attribute does not answer", func(t *testing.T) {
		w := newFakeMac(t)
		tg := w.target
		tg.browser = true
		pane := w.element("AXGroup")
		w.kids(tg.win, w.page("https://192.0.2.1/"), pane)
		w.attrError(pane, "AXChildren", axErrCannotComplete)
		if err := tg.checkURL(); err == nil {
			t.Error("the page check passed")
		}
	})
	t.Run("one attribute fails", func(t *testing.T) {
		w := newFakeMac(t)
		tg := w.target
		tg.browser = true
		pane := w.element("AXGroup")
		w.kids(tg.win, w.page("https://192.0.2.1/"), pane)
		w.attrError(pane, "AXChildren", axErrFailure)
		if err := tg.checkURL(); !errors.Is(err, ErrRefused) {
			t.Errorf("the page check: %v", err)
		}
	})
	t.Run("the part fails", func(t *testing.T) {
		w := newFakeMac(t)
		tg := w.target
		tg.browser = true
		pane := w.element("AXGroup")
		w.kids(tg.win, w.page("https://192.0.2.1/"), pane)
		multi := axCopyMultipleAttributeValues
		fakeSwap(t, &axCopyMultipleAttributeValues, func(el, a uintptr, opts uint32, out *uintptr) int32 {
			if el == pane {
				return axErrFailure
			}
			return multi(el, a, opts, out)
		})
		if err := tg.checkURL(); err == nil {
			t.Error("the page check passed")
		}
	})
}

// Focusing brings the window's app to the front, which waits for the
// person to stop using the computer, as every other bringing to the front.
func TestFakeMacFocusWaitsForQuiet(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	front := w.element("AXApplication")
	w.pids[front] = 1
	sys := axCreateSystemWide()
	w.attrs[sys]["AXFocusedApplication"] = front
	release(sys)
	tg.b.watch.mu.Lock()
	tg.b.watch.last = time.Now()
	tg.b.watch.mu.Unlock()
	field := w.hit
	id := tg.ids.name(tg.keyOf(field), "", MacControlType("AXTextArea", ""), cfRetain(field))
	fakeSwap(t, &axIsAttributeSettable, func(_, _ uintptr, out *uint8) int32 { *out = 1; return axSuccess })
	if _, err := tg.Act(context.Background(), "focus", id, ""); !errors.Is(err, ErrBusy) {
		t.Errorf("focus while the person is typing elsewhere: %v", err)
	}
	// Quiet, with a key held down: it waits too.
	tg.b.watch.mu.Lock()
	tg.b.watch.last = time.Time{}
	tg.b.watch.mu.Unlock()
	fakeSwap(t, &cgEventSourceKeyState, func(_ int32, code uint16) bool { return code == macKeyShift })
	if _, err := tg.Act(context.Background(), "focus", id, ""); !errors.Is(err, ErrBusy) {
		t.Errorf("focus while the person holds Shift: %v", err)
	}
	// Five seconds after the person: the usual quiet has passed, the
	// quiet the action asked for has not.
	fakeSwap(t, &cgEventSourceKeyState, func(int32, uint16) bool { return false })
	tg.b.watch.mu.Lock()
	tg.b.watch.last = time.Now().Add(-5 * time.Second)
	tg.b.watch.mu.Unlock()
	if _, err := tg.Act(WithFrontQuiet(context.Background(), PersonQuiet), "focus", id, ""); !errors.Is(err, ErrBusy) {
		t.Errorf("focus five seconds after the person, ten asked for: %v", err)
	}
	if _, err := tg.Act(context.Background(), "focus", id, ""); err != nil {
		t.Errorf("focus five seconds after the person, the usual quiet: %v", err)
	}
}

// The system's permission prompt is offered only where apps would then
// work: not while localcode listens beyond this computer.
func TestFakeMacNoAccessRequestOffLoopback(t *testing.T) {
	w := newFakeMac(t)
	fakeSwap(t, &axIsProcessTrusted, func() uint8 { return 0 })
	m := NewManager(w.target.b)
	m.SetListen("0.0.0.0", false)
	if m.CanRequestAccess() {
		t.Error("offered while listening beyond this computer")
	}
}

// waitReleased waits for Close's release, which runs on its own
// goroutine once the call in flight is done.
func waitReleased(t *testing.T, tg *target) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		tg.mu.Lock()
		done := tg.app == 0
		tg.mu.Unlock()
		if done {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("Close did not release the window")
		}
	}
}

// Close releases the window and app while a read and Info may be in
// flight; under -race this also checks the locking.
func TestFakeMacCloseDuringCalls(t *testing.T) {
	for range 20 {
		w := newFakeMac(t)
		tg := w.target
		// Close releases these once; the harness releases its own too.
		tg.win = cfRetain(tg.win)
		tg.app = cfRetain(tg.app)
		var wg sync.WaitGroup
		wg.Add(3)
		go func() { defer wg.Done(); _, _ = tg.Read(context.Background(), ReadOptions{MaxNodes: 10}) }()
		go func() { defer wg.Done(); _, _ = tg.Info(context.Background()) }()
		go func() { defer wg.Done(); tg.Close() }()
		wg.Wait()
		waitReleased(t, tg)
	}
}

// A browser's full Accessibility tree is turned on by the first
// connection to it and off by the last to close; one a screen reader
// turned on is left on.
func TestFakeMacEnhancedTreeIsTurnedOffByTheLastClose(t *testing.T) {
	w := newFakeMac(t)
	b, app := w.target.b, w.target.app
	var sets []bool
	fakeSwap(t, &axSetAttributeValue, func(el, a, v uintptr) int32 {
		if el == app && goStr(a) == "AXEnhancedUserInterface" {
			sets = append(sets, v == cfBooleanTrue)
			w.attrs[app]["AXEnhancedUserInterface"] = v
		}
		return axSuccess
	})
	k := procKey{w.target.pid, w.target.created}
	if !b.enhance(app, k, enhancedUI) || !b.enhance(app, k, enhancedUI) {
		t.Fatal("not counted as turned on")
	}
	b.unenhance(app, k)
	if fmt.Sprint(sets) != "[true]" {
		t.Errorf("after one of two closes: %v", sets)
	}
	b.unenhance(app, k)
	if fmt.Sprint(sets) != "[true false]" {
		t.Errorf("after the last close: %v", sets)
	}

	sets = nil
	w.attrs[app]["AXEnhancedUserInterface"] = cfBooleanTrue
	if b.enhance(app, k, enhancedUI) || len(sets) != 0 {
		t.Errorf("a tree already on: %v, %v", b.enhanced, sets)
	}

	// Close does the turning off.
	w.attrs[app]["AXEnhancedUserInterface"] = cfBooleanFalse
	tg := w.target
	tg.app, tg.win = cfRetain(tg.app), cfRetain(tg.win)
	tg.enhanced = b.enhance(tg.app, k, enhancedUI)
	tg.Close()
	waitReleased(t, tg)
	if fmt.Sprint(sets) != "[true false]" || len(b.enhanced) != 0 {
		t.Errorf("Close: %v, %v", sets, b.enhanced)
	}
}

// A read of the window goes on past an attribute an element answers with
// an error (TextEdit's text view, Finder's list): the element is there,
// without that value. The window's own measure does not.
func TestFakeMacReadKeepsAnElementWithAnAttributeError(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	area := w.hit
	w.attrs[area]["AXTitle"] = w.str("notes")
	w.kids(tg.win, area)
	w.attrError(area, "AXPlaceholderValue", axErrFailure)
	r, err := tg.Read(context.Background(), ReadOptions{MaxNodes: 50})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmt.Sprintf("%+v", r), "notes") {
		t.Errorf("the text area is missing from the read: %+v", r)
	}

	w.attrError(tg.win, "AXMinimized", axErrFailure)
	if _, err := tg.Read(context.Background(), ReadOptions{MaxNodes: 50}); err == nil {
		t.Error("a window whose state could not be read was read")
	}
}

// Brought to the front, the window is first answered as the key window,
// and only then stacked over the window that was in front: the click
// waits for the stacking rather than meeting that window.
func TestFakeMacBroughtForwardWaitsForTheStacking(t *testing.T) {
	w := newFakeMac(t)
	tg := w.target
	otherApp, otherCell := w.element("AXApplication"), w.element("AXCell")
	w.pids[otherApp], w.pids[otherCell] = 1, 1
	sys := axCreateSystemWide()
	defer release(sys)
	w.attrs[sys]["AXFocusedApplication"] = otherApp
	r := cgRect{Size: cgSize{W: 800, H: 600}}
	behind := w.arr(w.window(2, 1, 0, r), w.window(1, tg.pid, 0, r))
	ahead := w.arr(w.window(1, tg.pid, 0, r), w.window(2, 1, 0, r))
	w.windowList = behind
	lists, stacked := 0, false
	fakeSwap(t, &cgWindowListCopyWindowInfo, func(uint32, uint32) uintptr {
		if w.attrs[sys]["AXFocusedApplication"] == tg.app {
			if lists++; lists >= 3 {
				stacked, w.windowList = true, ahead
			}
		}
		return cfRetain(w.windowList)
	})
	fakeSwap(t, &axSetAttributeValue, func(el, a, _ uintptr) int32 {
		if el == tg.app && goStr(a) == "AXFrontmost" {
			w.attrs[sys]["AXFocusedApplication"] = tg.app
		}
		return axSuccess
	})
	area := w.hit
	fakeSwap(t, &axCopyElementAtPosition, func(_ uintptr, _, _ float32, out *uintptr) int32 {
		el := otherCell
		if stacked {
			el = area
		}
		*out = cfRetain(el)
		return axSuccess
	})
	if _, err := tg.Pointer(context.Background(), Pointer{Kind: "click", X: 20, Y: 20}, true); err != nil {
		t.Fatalf("click after bringing the window forward: %v", err)
	}
	if len(w.posted) == 0 {
		t.Error("nothing posted")
	}
}
