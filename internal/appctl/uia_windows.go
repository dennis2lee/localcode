//go:build windows

package appctl

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

// UI Automation's client interfaces, by slot. The numbers are positions
// in the vtables UIAutomationClient.h declares (Windows SDK 10.0.26100):
// IUnknown's three methods first, then each interface's in declaration
// order, an interface that extends another continuing after it. They are
// pinned on Windows by TestAppsUIASlots (e2e_windows_test.go), which calls
// every slot this file uses on classic Notepad and checks each answer
// against another way of reading the same thing.

var (
	clsidCUIAutomation8 = mustGUID("{E22AD333-B25F-460C-83D0-0581107395C9}")
	iidIUIAutomation2   = mustGUID("{34723AFF-0C9D-49D0-9896-7AB52DF8CD8A}")
	iidIUIAutomation    = mustGUID("{30CBE57D-D9D0-452A-AB13-7AC5AC4825EE}")

	iidInvokePattern         = mustGUID("{FB377FBE-8EA6-46D5-9C73-6499642D3059}")
	iidValuePattern          = mustGUID("{A94CD8B1-0844-4CD6-9D2D-640537AB39E9}")
	iidTogglePattern         = mustGUID("{94CF8058-9B8D-4AB9-8BFD-4CD0A33C8C70}")
	iidExpandCollapsePattern = mustGUID("{619BE086-1F4E-4EE4-BAFA-210128738730}")
	iidSelectionItemPattern  = mustGUID("{A8EFA66A-0FDA-421A-9194-38021F3578EA}")
	iidScrollPattern         = mustGUID("{88F4D42A-E881-459D-A77C-73BBBB7E02DC}")
	iidTextPattern           = mustGUID("{32EBA289-3583-42C9-9C59-3B6D9A1E9B6A}")
)

// IUIAutomation (and IUIAutomation2, which continues it).
const (
	slotCompareElements             = 3
	slotElementFromHandle           = 6
	slotGetFocusedElement           = 8
	slotElementFromHandleBuildCache = 10
	slotGetFocusedElementBuildCache = 12
	slotGetControlViewWalker        = 14
	slotCreateCacheRequest          = 20
	slotGetAutoSetFocus             = 58
	slotPutAutoSetFocus             = 59
	slotGetConnectionTimeout        = 60
	slotPutConnectionTimeout        = 61
	slotGetTransactionTimeout       = 62
	slotPutTransactionTimeout       = 63
)

// IUIAutomationTreeWalker.
const (
	slotWalkerGetParent                = 3
	slotWalkerGetFirstChild            = 4
	slotWalkerGetNextSibling           = 6
	slotWalkerGetParentBuildCache      = 9
	slotWalkerGetFirstChildBuildCache  = 10
	slotWalkerGetNextSiblingBuildCache = 12
)

// IUIAutomationCacheRequest.
const (
	slotCacheAddProperty  = 3
	slotCacheGetTreeScope = 6
	slotCachePutTreeScope = 7
)

// IUIAutomationElement.
const (
	slotElemSetFocus                = 3
	slotElemBuildUpdatedCache       = 9
	slotElemGetCurrentPropertyValue = 10
	slotElemGetCachedPropertyValue  = 12
	slotElemGetCurrentPattern       = 16
	slotElemCurrentProcessID        = 20
	slotElemCurrentControlType      = 21
	slotElemCurrentName             = 23
	slotElemCurrentHasKeyboardFocus = 26
	slotElemCurrentIsEnabled        = 28
	slotElemCurrentIsPassword       = 35
	slotElemCurrentNativeWindow     = 36
	slotElemCurrentIsOffscreen      = 38
	slotElemCurrentFrameworkID      = 40
	slotElemCurrentBoundingRect     = 43
	slotElemCachedControlType       = 53
	slotElemCachedName              = 55
	slotElemCachedHasKeyboardFocus  = 58
	slotElemCachedIsEnabled         = 60
	slotElemCachedClassName         = 62
	slotElemCachedIsPassword        = 67
	slotElemCachedNativeWindow      = 68
	slotElemCachedIsOffscreen       = 70
	slotElemCachedFrameworkID       = 72
	slotElemCachedBoundingRect      = 75
)

// Patterns.
const (
	slotInvoke             = 3
	slotValueSetValue      = 3
	slotValueCurrentValue  = 4
	slotValueIsReadOnly    = 5
	slotToggle             = 3
	slotExpand             = 3
	slotCollapse           = 4
	slotSelect             = 3
	slotScroll             = 3
	slotTextRangeFromChild = 4
	slotTextDocumentRange  = 7
	slotRangeGetText       = 12
)

// Pattern ids.
const (
	patInvoke         = 10000
	patValue          = 10002
	patScroll         = 10004
	patExpandCollapse = 10005
	patSelectionItem  = 10010
	patText           = 10014
	patToggle         = 10015
)

// Property ids.
const (
	propRuntimeID           = 30000
	propBoundingRectangle   = 30001
	propProcessID           = 30002
	propControlType         = 30003
	propName                = 30005
	propHasKeyboardFocus    = 30008
	propIsKeyboardFocusable = 30009
	propIsEnabled           = 30010
	propClassName           = 30012
	propIsPassword          = 30019
	propNativeWindowHandle  = 30020
	propIsOffscreen         = 30022
	propFrameworkID         = 30024
	propCanExpandCollapse   = 30028
	propCanInvoke           = 30031
	propCanScroll           = 30034
	propCanSelectionItem    = 30036
	propCanText             = 30040
	propCanToggle           = 30041
	propCanValue            = 30043
	propValueValue          = 30045
	propValueIsReadOnly     = 30046
)

const (
	treeScopeElement = 1

	// ScrollAmount.
	scrollLargeDecrement = 0
	scrollSmallDecrement = 1
	scrollNoAmount       = 2
	scrollLargeIncrement = 3
	scrollSmallIncrement = 4

	hrElementNotAvailable = 0x80040201
	hrUIATimeout          = 0x80131505
	hrNoInterface         = 0x80004002
)

// readProps are cached for a read: what a node shows, and which actions
// it supports. A value is not among them: reading every value would read
// a password field's too, so values are read per node, after IsPassword
// says it may be.
var readProps = []int32{
	propRuntimeID, propBoundingRectangle, propControlType, propName,
	propHasKeyboardFocus, propIsKeyboardFocusable, propIsEnabled,
	propClassName, propIsPassword, propIsOffscreen, propFrameworkID, propNativeWindowHandle,
	propCanExpandCollapse, propCanInvoke, propCanScroll,
	propCanSelectionItem, propCanText, propCanToggle, propCanValue,
	propValueIsReadOnly,
}

// smallProps are cached for checks and fingerprints: what an element is,
// and where.
var smallProps = []int32{
	propRuntimeID, propBoundingRectangle, propControlType, propName,
	propClassName, propIsOffscreen, propIsPassword, propNativeWindowHandle,
}

// uiaState is one worker thread's UI Automation client and what it has
// named. Everything in it belongs to that thread.
type uiaState struct {
	auto   uintptr // IUIAutomation2
	walker uintptr // the control view's tree walker
	full   uintptr // cache request: readProps
	small  uintptr // cache request: smallProps
	ids    *elementIDs[uintptr]
	// docWaited: the first search for a Chromium document on this
	// worker waited for accessibility to come on; later ones do not.
	docWaited bool
	// timeouts counts walker steps that timed out in the current call.
	timeouts int
	// ctx is the current call's context, set by do for the call's
	// length: a long walk ends when the call is stopped (a hold, a
	// disconnect, a turn cancelled), not when it is done.
	ctx context.Context
}

// callCtx is the current call's context.
func (s *uiaState) callCtx() context.Context {
	if s.ctx == nil {
		return context.Background()
	}
	return s.ctx
}

// maxElementIDs bounds the elements one connection keeps named. Each is
// a reference into the app; past this the oldest go, and their ids read
// as gone.
const maxElementIDs = 4000

func uiaErr(what string, hr uintptr) error {
	switch uint32(hr) {
	case hrElementNotAvailable:
		return fmt.Errorf("%w (%s)", ErrStale, what)
	case hrUIATimeout:
		return fmt.Errorf("%w: %s timed out", ErrNotResponding, what)
	}
	return fmt.Errorf("%s: hr=%#x", what, uint32(hr))
}

// newUIA makes the client: CUIAutomation8 through IUIAutomation2, which
// is the one that can be told not to move the focus. By default UI
// Automation sets the focus on an element before some calls, which would
// pull the person's keyboard into the app under them.
func newUIA() (*uiaState, error) {
	s := &uiaState{}
	r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidCUIAutomation8)), 0, clsctxInprocServer, uintptr(unsafe.Pointer(&iidIUIAutomation2)), uintptr(unsafe.Pointer(&s.auto)))
	if failed(r) || s.auto == 0 {
		return nil, fmt.Errorf("UI Automation could not start (CUIAutomation8: hr=%#x)", uint32(r))
	}
	if hr := comCall(s.auto, slotPutAutoSetFocus, 0); failed(hr) {
		s.close()
		return nil, fmt.Errorf("UI Automation: AutoSetFocus: hr=%#x", uint32(hr))
	}
	comCall(s.auto, slotPutConnectionTimeout, 2000)
	comCall(s.auto, slotPutTransactionTimeout, 5000)
	if hr := comCall(s.auto, slotGetControlViewWalker, uintptr(unsafe.Pointer(&s.walker))); failed(hr) || s.walker == 0 {
		s.close()
		return nil, fmt.Errorf("UI Automation: control view walker: hr=%#x", uint32(hr))
	}
	var err error
	if s.full, err = s.cacheRequest(readProps); err != nil {
		s.close()
		return nil, err
	}
	if s.small, err = s.cacheRequest(smallProps); err != nil {
		s.close()
		return nil, err
	}
	s.ids = newElementIDs(maxElementIDs, release)
	return s, nil
}

func (s *uiaState) cacheRequest(props []int32) (uintptr, error) {
	var cr uintptr
	if hr := comCall(s.auto, slotCreateCacheRequest, uintptr(unsafe.Pointer(&cr))); failed(hr) || cr == 0 {
		return 0, fmt.Errorf("UI Automation: cache request: hr=%#x", uint32(hr))
	}
	for _, p := range props {
		if hr := comCall(cr, slotCacheAddProperty, uintptr(p)); failed(hr) {
			release(cr)
			return 0, fmt.Errorf("UI Automation: cache property %d: hr=%#x", p, uint32(hr))
		}
	}
	// TreeScope_Element: each element's own properties. The walker
	// fetches the elements one by one, so a large tree never arrives
	// as one cross-process answer.
	comCall(cr, slotCachePutTreeScope, treeScopeElement)
	return cr, nil
}

func (s *uiaState) close() {
	if s.ids != nil {
		s.ids.clear()
	}
	release(s.small)
	release(s.full)
	release(s.walker)
	release(s.auto)
	*s = uiaState{}
}

// fromHandle is the window's element with cache's properties.
func (s *uiaState) fromHandle(hwnd, cache uintptr) (uintptr, error) {
	var el uintptr
	if hr := comCall(s.auto, slotElementFromHandleBuildCache, hwnd, cache, uintptr(unsafe.Pointer(&el))); failed(hr) || el == 0 {
		return 0, uiaErr("the window's element", hr)
	}
	return el, nil
}

// firstChild, nextSibling and parent walk the control view, with cache's
// properties. Zero is none (or an element that went away meanwhile). A
// step that timed out is counted, and every step after it in the same
// call answers none at once: an app that stops answering mid-walk would
// otherwise cost a transaction timeout per step on the way out.
func (s *uiaState) firstChild(el, cache uintptr) uintptr {
	return s.step(slotWalkerGetFirstChildBuildCache, el, cache)
}

func (s *uiaState) nextSibling(el, cache uintptr) uintptr {
	return s.step(slotWalkerGetNextSiblingBuildCache, el, cache)
}

func (s *uiaState) parent(el, cache uintptr) uintptr {
	return s.step(slotWalkerGetParentBuildCache, el, cache)
}

func (s *uiaState) step(slot int, el, cache uintptr) uintptr {
	if s.timeouts > 0 {
		return 0
	}
	var c uintptr
	if hr := comCall(s.walker, slot, el, cache, uintptr(unsafe.Pointer(&c))); failed(hr) {
		if uint32(hr) == hrUIATimeout {
			s.timeouts++
		}
		return 0
	}
	return c
}

// focused is the element with the keyboard focus anywhere on the
// desktop, with the small cache.
func (s *uiaState) focused() uintptr {
	var el uintptr
	if hr := comCall(s.auto, slotGetFocusedElementBuildCache, s.small, uintptr(unsafe.Pointer(&el))); failed(hr) {
		return 0
	}
	return el
}

// updated is el with its cache refreshed now, as a new reference. An
// element that is gone answers ErrStale.
func (s *uiaState) updated(el, cache uintptr) (uintptr, error) {
	var u uintptr
	if hr := comCall(el, slotElemBuildUpdatedCache, cache, uintptr(unsafe.Pointer(&u))); failed(hr) || u == 0 {
		if hr == 0 {
			hr = hrElementNotAvailable
		}
		return 0, uiaErr("the element", hr)
	}
	return u, nil
}

// Cached getters. Each reads what the element's cache request fetched.

func cachedInt(el uintptr, slot int) int32 {
	var v int32
	if hr := comCall(el, slot, uintptr(unsafe.Pointer(&v))); failed(hr) {
		return 0
	}
	return v
}

func cachedBool(el uintptr, slot int) bool { return cachedInt(el, slot) != 0 }

func cachedString(el uintptr, slot int) string {
	var b uintptr
	if hr := comCall(el, slot, uintptr(unsafe.Pointer(&b))); failed(hr) {
		return ""
	}
	s := bstrString(b)
	freeBSTR(b)
	return s
}

// cachedHandle is the element's own window handle, cached; zero for an
// element that has none (most of a web page, a WinUI control).
func cachedHandle(el uintptr) uintptr {
	var h uintptr
	if hr := comCall(el, slotElemCachedNativeWindow, uintptr(unsafe.Pointer(&h))); failed(hr) {
		return 0
	}
	return h
}

func cachedRect(el uintptr) rect {
	var r rect
	if hr := comCall(el, slotElemCachedBoundingRect, uintptr(unsafe.Pointer(&r))); failed(hr) {
		return rect{}
	}
	return r
}

func currentRect(el uintptr) (rect, error) {
	var r rect
	if hr := comCall(el, slotElemCurrentBoundingRect, uintptr(unsafe.Pointer(&r))); failed(hr) {
		return rect{}, uiaErr("the element's place", hr)
	}
	return r, nil
}

// cachedFlag reads a cached boolean property by id, false when the
// element does not have it.
func cachedFlag(el uintptr, prop int32) bool {
	var v variant
	if hr := comCall(el, slotElemGetCachedPropertyValue, uintptr(prop), uintptr(unsafe.Pointer(&v))); failed(hr) {
		return false
	}
	ok := v.vt == vtBool && uint16(v.val) != 0
	variantClear(&v)
	return ok
}

// runtimeID is the element's cached runtime id: unique on the desktop
// while the element exists.
func runtimeID(el uintptr) []int32 {
	var v variant
	if hr := comCall(el, slotElemGetCachedPropertyValue, propRuntimeID, uintptr(unsafe.Pointer(&v))); failed(hr) {
		return nil
	}
	var out []int32
	if v.vt == vtArray|vtI4 {
		out = int32s(uintptr(v.val))
	}
	variantClear(&v)
	return out
}

// currentString reads a string property now, "" when the element has no
// such property.
func currentString(el uintptr, prop int32) (string, error) {
	var v variant
	if hr := comCall(el, slotElemGetCurrentPropertyValue, uintptr(prop), uintptr(unsafe.Pointer(&v))); failed(hr) {
		return "", uiaErr("a property", hr)
	}
	s := ""
	if v.vt == vtBSTR {
		s = bstrString(uintptr(v.val))
	}
	variantClear(&v)
	return s, nil
}

// pattern is the element's control pattern id, as its interface, or zero
// when the element does not support it. GetCurrentPattern hands back
// IUnknown; asking it for the pattern's interface is what the
// documentation says to do. Should that ask fail (an IID here wrong), the
// IUnknown is the pattern object's single interface in UI Automation's
// own implementation, and is used as it is; TestAppsUIASlots fails on
// that case so it does not stay unnoticed.
func pattern(el uintptr, id int32, iid *windows.GUID) (uintptr, error) {
	var unk uintptr
	if hr := comCall(el, slotElemGetCurrentPattern, uintptr(id), uintptr(unsafe.Pointer(&unk))); failed(hr) {
		return 0, uiaErr("the control pattern", hr)
	}
	if unk == 0 {
		return 0, nil
	}
	p, _ := qi(unk, iid)
	if p == 0 {
		patternQIFailures.Add(1)
		return unk, nil
	}
	release(unk)
	return p, nil
}

// props are what a read shows of one element, from its cache.
type props struct {
	ct        int32
	name      string
	class     string
	framework string
	r         rect
	focused   bool
	focusable bool
	enabled   bool
	password  bool
	offscreen bool
	can       []string
	canValue  bool
	readOnly  bool
	rid       []int32
}

func readCached(el uintptr, full bool) props {
	p := props{
		ct:        cachedInt(el, slotElemCachedControlType),
		name:      cachedString(el, slotElemCachedName),
		class:     cachedString(el, slotElemCachedClassName),
		r:         cachedRect(el),
		offscreen: cachedBool(el, slotElemCachedIsOffscreen),
		password:  cachedBool(el, slotElemCachedIsPassword),
		rid:       runtimeID(el),
	}
	if !full {
		return p
	}
	p.framework = cachedString(el, slotElemCachedFrameworkID)
	p.focused = cachedBool(el, slotElemCachedHasKeyboardFocus)
	p.enabled = cachedBool(el, slotElemCachedIsEnabled)
	p.focusable = cachedFlag(el, propIsKeyboardFocusable)
	if cachedFlag(el, propCanInvoke) {
		p.can = append(p.can, "invoke")
	}
	if cachedFlag(el, propCanValue) {
		p.canValue = true
		p.readOnly = cachedFlag(el, propValueIsReadOnly)
		if !p.readOnly {
			p.can = append(p.can, "set_value")
		}
	}
	if cachedFlag(el, propCanToggle) {
		p.can = append(p.can, "toggle")
	}
	if cachedFlag(el, propCanExpandCollapse) {
		p.can = append(p.can, "expand", "collapse")
	}
	if cachedFlag(el, propCanSelectionItem) {
		p.can = append(p.can, "select")
	}
	if cachedFlag(el, propCanScroll) {
		p.can = append(p.can, "scroll")
	}
	if cachedFlag(el, propCanText) {
		p.can = append(p.can, "text")
	}
	if p.focusable {
		p.can = append(p.can, "focus")
	}
	return p
}

// patternQIFailures counts patterns whose interface could not be asked
// for by IID, for TestAppsUIASlots.
var patternQIFailures atomic.Int64

// textOf reads up to max characters of text: the element's own
// document when it has the Text pattern, else its part of the nearest
// ancestor's document (a list inside a web page), else nothing.
func (s *uiaState) textOf(el uintptr, max int) (string, bool, error) {
	tp, err := pattern(el, patText, &iidTextPattern)
	if err != nil {
		return "", false, err
	}
	var rng uintptr
	if tp != 0 {
		hr := comCall(tp, slotTextDocumentRange, uintptr(unsafe.Pointer(&rng)))
		release(tp)
		if failed(hr) || rng == 0 {
			return "", false, uiaErr("the text", hr)
		}
	} else {
		// The nearest ancestor with the Text pattern, then the range
		// that covers el inside it.
		cur := el
		addRef(cur)
		for i := 0; i < 40 && rng == 0; i++ {
			p := s.parent(cur, s.small)
			release(cur)
			if p == 0 {
				return "", false, nil
			}
			cur = p
			tp, err := pattern(cur, patText, &iidTextPattern)
			if err != nil || tp == 0 {
				continue
			}
			hr := comCall(tp, slotTextRangeFromChild, el, uintptr(unsafe.Pointer(&rng)))
			release(tp)
			if failed(hr) {
				rng = 0
				break
			}
		}
		release(cur)
		if rng == 0 {
			return "", false, nil
		}
	}
	defer release(rng)
	var b uintptr
	if hr := comCall(rng, slotRangeGetText, uintptr(int32(max)), uintptr(unsafe.Pointer(&b))); failed(hr) {
		return "", false, uiaErr("the text", hr)
	}
	text := bstrString(b)
	freeBSTR(b)
	return text, true, nil
}

// cut shortens s to at most n characters, marking the cut.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}

// isChromiumClass reports whether a window class is Chromium's: Chrome,
// Edge, every Electron app, and WebView2 hosts' content.
func isChromiumClass(class string) bool {
	return strings.HasPrefix(class, "Chrome_WidgetWin_")
}
