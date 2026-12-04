//go:build darwin

package appctl

import (
	"fmt"
	"strings"
	"sync"
	"unsafe"
)

// The Accessibility API: attribute names, errors, and the reads and
// writes the backend makes on an element. An element is an AXUIElementRef
// (uintptr); whoever holds one releases it.

// AXError values (AXError.h).
const (
	axSuccess                 int32  = 0
	axErrFailure              int32  = -25200
	axErrIllegalArgument      int32  = -25201
	axErrInvalidUIElement     int32  = -25202
	axErrCannotComplete       int32  = -25204
	axErrAttributeUnsupported int32  = -25205
	axErrActionUnsupported    int32  = -25206
	axErrNotImplemented       int32  = -25208
	axErrAPIDisabled          int32  = -25211
	axErrNoValue              int32  = -25212
	axErrNotEnoughPrecision   int32  = -25214
	axErrParameterizedUnsupp  int32  = -25213
	axValueTypeCGPoint        uint32 = 1
	axValueTypeCGSize         uint32 = 2
	axValueTypeAXError        uint32 = 5
)

// axMessagingTimeout bounds one Accessibility call into an app: an app
// that does not answer in this long is not responding.
const axMessagingTimeout = 1.5

var (
	attrRole            = newConst("AXRole")
	attrSubrole         = newConst("AXSubrole")
	attrTitle           = newConst("AXTitle")
	attrDescription     = newConst("AXDescription")
	attrValue           = newConst("AXValue")
	attrPlaceholder     = newConst("AXPlaceholderValue")
	attrPosition        = newConst("AXPosition")
	attrSize            = newConst("AXSize")
	attrEnabled         = newConst("AXEnabled")
	attrFocused         = newConst("AXFocused")
	attrChildren        = newConst("AXChildren")
	attrParent          = newConst("AXParent")
	attrWindows         = newConst("AXWindows")
	attrWindow          = newConst("AXWindow")
	attrMinimized       = newConst("AXMinimized")
	attrHidden          = newConst("AXHidden")
	attrFrontmost       = newConst("AXFrontmost")
	attrMain            = newConst("AXMain")
	attrFocusedWindow   = newConst("AXFocusedWindow")
	attrFocusedApp      = newConst("AXFocusedApplication")
	attrFocusedElement  = newConst("AXFocusedUIElement")
	attrSelected        = newConst("AXSelected")
	attrExpanded        = newConst("AXExpanded")
	attrDisclosing      = newConst("AXDisclosing")
	attrURL             = newConst("AXURL")
	attrNumberOfChars   = newConst("AXNumberOfCharacters")
	attrIdentifier      = newConst("AXIdentifier")
	attrSelectedText    = newConst("AXSelectedText")
	actionPress         = newConst("AXPress")
	actionConfirm       = newConst("AXConfirm")
	actionPick          = newConst("AXPick")
	actionShowMenu      = newConst("AXShowMenu")
	actionCancel        = newConst("AXCancel")
	actionRaise         = newConst("AXRaise")
	actionScrollToShown = newConst("AXScrollToVisible")
)

// attrSet is a list of attributes read in one call, as the CFArray the
// call takes, made once.
type attrSet struct {
	once  sync.Once
	attrs []*cfConst
	arr   uintptr
}

func newAttrSet(attrs ...*cfConst) *attrSet { return &attrSet{attrs: attrs} }

func (a *attrSet) get() uintptr {
	a.once.Do(func() {
		refs := make([]uintptr, len(a.attrs))
		for i, c := range a.attrs {
			refs[i] = c.get()
		}
		a.arr = cfArrayOf(refs)
	})
	return a.arr
}

// nodeAttrs are the attributes a read takes of every element, in one call.
var nodeAttrs = newAttrSet(attrRole, attrSubrole, attrTitle, attrDescription, attrValue, attrPlaceholder, attrPosition, attrSize, attrEnabled, attrFocused, attrChildren)

const (
	naRole = iota
	naSubrole
	naTitle
	naDescription
	naValue
	naPlaceholder
	naPosition
	naSize
	naEnabled
	naFocused
	naChildren
)

// axErr is a failed call as an error the backend returns: an app that did
// not answer is not responding; an element that went is stale.
func axErr(app, what string, code int32) error {
	switch code {
	case axErrCannotComplete:
		return fmt.Errorf("%w: %s did not answer (%s)", ErrNotResponding, app, what)
	case axErrInvalidUIElement:
		return fmt.Errorf("%w (%s)", ErrStale, what)
	case axErrAPIDisabled:
		return fmt.Errorf("%w: macOS turned the Accessibility API off for localcode", ErrUnavailable)
	}
	return fmt.Errorf("%s: Accessibility error %d", what, code)
}

// copyAttr is one attribute's value, owned by the caller, or 0 and the
// error code.
func copyAttr(el uintptr, attr *cfConst) (uintptr, int32) {
	var out uintptr
	code := axCopyAttributeValue(el, attr.get(), &out)
	if code != axSuccess {
		return 0, code
	}
	return out, axSuccess
}

// attrString is a string attribute, "" when it has none.
func attrString(el uintptr, attr *cfConst) string {
	s, _ := attrStringCode(el, attr)
	return s
}

// attrStringCode is a string attribute, and the error reading it.
func attrStringCode(el uintptr, attr *cfConst) (string, int32) {
	v, code := copyAttr(el, attr)
	if code != axSuccess {
		return "", code
	}
	defer release(v)
	return goStr(v), axSuccess
}

// attrBool is a boolean attribute, and whether it was read.
func attrBool(el uintptr, attr *cfConst) (bool, int32) {
	v, code := copyAttr(el, attr)
	if code != axSuccess {
		return false, code
	}
	defer release(v)
	b, ok := cfBool(v)
	if !ok {
		return false, axErrNoValue
	}
	return b, axSuccess
}

// attrElement is an element attribute (AXParent, AXFocusedWindow), owned
// by the caller, or 0.
func attrElement(el uintptr, attr *cfConst) (uintptr, int32) {
	v, code := copyAttr(el, attr)
	if code != axSuccess {
		return 0, code
	}
	if cfGetTypeID(v) != axUIElementGetTypeID() {
		release(v)
		return 0, axErrNoValue
	}
	return v, axSuccess
}

// attrElements is an array-of-elements attribute (AXWindows, AXChildren),
// each retained for the caller, who releases them.
func attrElements(el uintptr, attr *cfConst) ([]uintptr, int32) {
	v, code := copyAttr(el, attr)
	if code != axSuccess {
		return nil, code
	}
	defer release(v)
	return retainedElements(v), axSuccess
}

// retainedElements is the elements in a CFArray, each retained.
func retainedElements(a uintptr) []uintptr {
	var out []uintptr
	for _, e := range cfArray(a) {
		if e != 0 && cfGetTypeID(e) == axUIElementGetTypeID() {
			out = append(out, cfRetain(e))
		}
	}
	return out
}

// releaseAll releases every element of els.
func releaseAll(els []uintptr) {
	for _, e := range els {
		release(e)
	}
}

// axPoint and axSize read an AXValue holding a CGPoint or a CGSize.
func axPoint(v uintptr) (cgPoint, bool) {
	var p cgPoint
	if v == 0 || cfGetTypeID(v) != axValueGetTypeID() || axValueGetType(v) != axValueTypeCGPoint {
		return p, false
	}
	return p, axValueGetValue(v, axValueTypeCGPoint, unsafe.Pointer(&p)) != 0
}

func axSize(v uintptr) (cgSize, bool) {
	var s cgSize
	if v == 0 || cfGetTypeID(v) != axValueGetTypeID() || axValueGetType(v) != axValueTypeCGSize {
		return s, false
	}
	return s, axValueGetValue(v, axValueTypeCGSize, unsafe.Pointer(&s)) != 0
}

// axFrame is an element's frame in screen points: its AXPosition and
// AXSize, read now.
func axFrame(el uintptr) (cgRect, int32) {
	pv, code := copyAttr(el, attrPosition)
	if code != axSuccess {
		return cgRect{}, code
	}
	defer release(pv)
	sv, code := copyAttr(el, attrSize)
	if code != axSuccess {
		return cgRect{}, code
	}
	defer release(sv)
	p, ok1 := axPoint(pv)
	s, ok2 := axSize(sv)
	if !ok1 || !ok2 {
		return cgRect{}, axErrNoValue
	}
	return cgRect{Origin: p, Size: s}, axSuccess
}

// settable reports whether attr of el can be set.
func settable(el uintptr, attr *cfConst) bool {
	var ok uint8
	return axIsAttributeSettable(el, attr.get(), &ok) == axSuccess && ok != 0
}

// actionNames are the actions el supports.
func actionNames(el uintptr) []string {
	var a uintptr
	if axCopyActionNames(el, &a) != axSuccess {
		return nil
	}
	defer release(a)
	var out []string
	for _, s := range cfArray(a) {
		out = append(out, goStr(s))
	}
	return out
}

// elementPID is the process an element belongs to.
func elementPID(el uintptr) (int32, bool) {
	var pid int32
	return pid, axGetPid(el, &pid) == axSuccess
}

// windowNumber is the window server's number for an AX window element,
// through the private _AXUIElementGetWindow, and the error where it is
// missing or fails.
func windowNumber(el uintptr) (uint32, int32) {
	if axGetWindow == nil || el == 0 {
		return 0, axErrFailure
	}
	var wid uint32
	if code := axGetWindow(el, &wid); code != axSuccess {
		return 0, code
	}
	if wid == 0 {
		return 0, axErrNoValue
	}
	return wid, axSuccess
}

// multi is one element's nodeAttrs, read in one call. Each value is
// owned by the multi until close.
type multi struct {
	arr  uintptr
	vals []uintptr
	// failed is the first error an attribute was answered with, other
	// than its absence; that attribute's value is 0.
	failed int32
	// unread has bit i set for each attribute so answered.
	unread uint64
}

// readMulti reads the attributes of set of el, in one call; an attribute
// el lacks is 0. The values are indexed as set lists them. An attribute
// the app answered with an error (it did not answer in time, or failed)
// is 0 too, and m.failed holds the first such error: a read of what the
// window shows goes on without it (TextEdit's text view and Finder's
// list answer one of nodeAttrs so), while a check that must see all of
// the window (the page search) and the window's own measure treat it as
// a read that failed. A value left out is not a value that is not there.
func readMulti(el uintptr, set *attrSet) (multi, int32) {
	var out uintptr
	code := axCopyMultipleAttributeValues(el, set.get(), 0, &out)
	if code != axSuccess {
		return multi{}, code
	}
	vals := cfArray(out)
	m := multi{arr: out, vals: make([]uintptr, len(set.attrs))}
	for i := range m.vals {
		if i >= len(vals) {
			break
		}
		v := vals[i]
		// Each attribute's error comes back as an AXValue holding it.
		if v != 0 && cfGetTypeID(v) == axValueGetTypeID() && axValueGetType(v) == axValueTypeAXError {
			code := axErrFailure
			axValueGetValue(v, axValueTypeAXError, unsafe.Pointer(&code))
			switch code {
			case axErrNoValue, axErrAttributeUnsupported, axErrNotImplemented:
			default:
				if m.failed == 0 {
					m.failed = code
				}
				m.unread |= 1 << i
			}
			v = 0
		}
		m.vals[i] = v
	}
	return m, axSuccess
}

// isUnread reports whether attribute i was answered with an error, so
// its value is not known.
func (m multi) isUnread(i int) bool { return i < 64 && m.unread&(1<<i) != 0 }

// unreadNames names the attributes of set m holds no answer for.
func (m multi) unreadNames(set *attrSet) string {
	var names []string
	for i, a := range set.attrs {
		if m.isUnread(i) {
			names = append(names, a.s)
		}
	}
	return strings.Join(names, ", ")
}

func (m *multi) close() {
	release(m.arr)
	*m = multi{}
}

func (m multi) str(i int) string {
	if i >= len(m.vals) {
		return ""
	}
	return goStr(m.vals[i])
}

func (m multi) boolean(i int) bool {
	if i >= len(m.vals) {
		return false
	}
	b, _ := cfBool(m.vals[i])
	return b
}

// has reports whether attribute i was there.
func (m multi) has(i int) bool { return i < len(m.vals) && m.vals[i] != 0 }

func (m multi) frame() (cgRect, bool) {
	p, ok1 := axPoint(m.vals[naPosition])
	s, ok2 := axSize(m.vals[naSize])
	return cgRect{Origin: p, Size: s}, ok1 && ok2
}

// children are the element's children, retained for the caller.
func (m multi) children() []uintptr { return retainedElements(m.vals[naChildren]) }

// valueText is the element's AXValue as text: a string as it is, a
// number written out; "" for anything else.
func (m multi) valueText() string {
	v := m.vals[naValue]
	if v == 0 {
		return ""
	}
	switch cfGetTypeID(v) {
	case cfStringGetTypeID():
		return goStr(v)
	case cfNumberGetTypeID():
		if i, ok := cfInt(v); ok {
			if f, ok := cfFloat(v); ok && float64(i) != f {
				return fmt.Sprintf("%g", f)
			}
			return fmt.Sprintf("%d", i)
		}
	}
	return ""
}
