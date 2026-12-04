//go:build darwin

package appctl

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The macOS frameworks, reached from pure Go through purego: every C
// function is declared once here, with fixed-width types, and called
// through that declaration. Nothing here holds Go memory past a call.
//
// Ownership follows Core Foundation's rule: what a Create or Copy
// function returns is released by the caller (cfRelease); what a Get
// function returns is not. The helpers say which they return.

// Library paths, loaded once by absolute path; the handles stay open for
// the life of the process.
const (
	libCoreFoundation = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	libAppServices    = "/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices"
	libCoreGraphics   = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	libHIToolbox      = "/System/Library/Frameworks/Carbon.framework/Frameworks/HIToolbox.framework/HIToolbox"
	libCoreServices   = "/System/Library/Frameworks/CoreServices.framework/CoreServices"
	libSystem         = "/usr/lib/libSystem.B.dylib"
	libObjC           = "/usr/lib/libobjc.A.dylib"
	libAppKit         = "/System/Library/Frameworks/AppKit.framework/AppKit"
)

// cgPoint, cgSize and cgRect are CGPoint, CGSize and CGRect: doubles, so
// no padding.
type cgPoint struct{ X, Y float64 }
type cgSize struct{ W, H float64 }
type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

// Core Foundation.
var (
	cfRelease                    func(cf uintptr)
	cfRetain                     func(cf uintptr) uintptr
	cfGetTypeID                  func(cf uintptr) uint64
	cfHash                       func(cf uintptr) uint64
	cfEqual                      func(a, b uintptr) uint8
	cfStringGetTypeID            func() uint64
	cfNumberGetTypeID            func() uint64
	cfBooleanGetTypeID           func() uint64
	cfArrayGetTypeID             func() uint64
	cfDictionaryGetTypeID        func() uint64
	cfStringCreateWithBytes      func(alloc uintptr, bytes unsafe.Pointer, n int64, enc uint32, external uint8) uintptr
	cfStringGetLength            func(s uintptr) int64
	cfStringGetMaximumSize       func(length int64, enc uint32) int64
	cfStringGetCString           func(s uintptr, buf unsafe.Pointer, size int64, enc uint32) uint8
	cfArrayGetCount              func(a uintptr) int64
	cfArrayGetValueAtIndex       func(a uintptr, i int64) uintptr
	cfArrayCreate                func(alloc uintptr, values unsafe.Pointer, n int64, callbacks uintptr) uintptr
	cfDictionaryGetValue         func(d, key uintptr) uintptr
	cfDictionaryCreate           func(alloc uintptr, keys, values unsafe.Pointer, n int64, keyCB, valueCB uintptr) uintptr
	cfNumberGetValue             func(n uintptr, typ int64, out unsafe.Pointer) uint8
	cfNumberCreate               func(alloc uintptr, typ int64, value unsafe.Pointer) uintptr
	cfBooleanGetValue            func(b uintptr) uint8
	cfURLCreateFromFileSystemRep func(alloc uintptr, path unsafe.Pointer, n int64, dir uint8) uintptr
	cfBundleCreate               func(alloc, url uintptr) uintptr
	cfBundleGetIdentifier        func(b uintptr) uintptr
	cfURLGetString               func(u uintptr) uintptr
	cfURLGetTypeID               func() uint64
	cfDataGetBytePtr             func(d uintptr) *byte

	cfBooleanTrue, cfBooleanFalse                                 uintptr
	cfTypeArrayCallBacks, cfTypeDictKeyCallBacks, cfTypeDictValCB uintptr
)

// Accessibility (HIServices, through ApplicationServices).
var (
	axIsProcessTrusted            func() uint8
	axIsProcessTrustedWithOptions func(opts uintptr) uint8
	axCreateApplication           func(pid int32) uintptr
	axCreateSystemWide            func() uintptr
	axCopyAttributeValue          func(el, attr uintptr, out *uintptr) int32
	axCopyMultipleAttributeValues func(el, attrs uintptr, opts uint32, out *uintptr) int32
	axCopyActionNames             func(el uintptr, out *uintptr) int32
	axIsAttributeSettable         func(el, attr uintptr, out *uint8) int32
	axSetAttributeValue           func(el, attr, value uintptr) int32
	axPerformAction               func(el, action uintptr) int32
	axCopyElementAtPosition       func(el uintptr, x, y float32, out *uintptr) int32
	axGetPid                      func(el uintptr, out *int32) int32
	axSetMessagingTimeout         func(el uintptr, seconds float32) int32
	axUIElementGetTypeID          func() uint64
	axValueGetTypeID              func() uint64
	axValueGetType                func(v uintptr) uint32
	axValueGetValue               func(v uintptr, typ uint32, out unsafe.Pointer) uint8
	// axGetWindow is the private _AXUIElementGetWindow, nil when this
	// macOS does not have it.
	axGetWindow func(el uintptr, out *uint32) int32

	axTrustedCheckOptionPrompt uintptr
)

// Core Graphics.
var (
	cgWindowListCopyWindowInfo  func(opt, rel uint32) uintptr
	cgRectMakeWithDictionary    func(d uintptr, out *cgRect) uint8
	cgImageGetWidth             func(img uintptr) uint64
	cgImageGetHeight            func(img uintptr) uint64
	cgColorSpaceCreateDeviceRGB func() uintptr
	cgBitmapContextCreate       func(data unsafe.Pointer, w, h, bpc, bpr uint64, cs uintptr, info uint32) uintptr
	cgBitmapContextGetData      func(ctx uintptr) *byte
	cgContextDrawImage          func(ctx uintptr, r cgRect, img uintptr)
	cgPreflightScreenCapture    func() bool
	cgRequestScreenCapture      func() bool
	cgSessionCopyCurrentDict    func() uintptr
	cgEventSourceCreate         func(state int32) uintptr
	cgEventSourceCounter        func(state int32, typ uint32) uint32
	cgEventSourceKeyState       func(state int32, key uint16) bool
	cgEventSourceButtonState    func(state int32, button uint32) bool
	cgEventSourceSetSuppression func(src uintptr, seconds float64)
	cgEventCreate               func(src uintptr) uintptr
	cgEventGetLocation          func(ev uintptr) cgPoint
	cgEventCreateMouseEvent     func(src uintptr, typ uint32, at cgPoint, button uint32) uintptr
	cgEventCreateKeyboardEvent  func(src uintptr, code uint16, down bool) uintptr
	cgEventCreateScrollWheel2   func(src uintptr, units, count uint32, w1, w2, w3 int32) uintptr
	cgEventSetFlags             func(ev uintptr, flags uint64)
	cgEventSetIntegerField      func(ev uintptr, field uint32, value int64)
	cgEventSetLocation          func(ev uintptr, at cgPoint)
	cgEventKeyboardSetUnicode   func(ev uintptr, n uint64, s *uint16)
	cgEventPost                 func(tap uint32, ev uintptr)
	cgWarpMouseCursorPosition   func(at cgPoint) int32
	// cgWindowListCreateImage is nil when this macOS no longer has it;
	// pictures are then unavailable and reading still works.
	cgWindowListCreateImage func(r cgRect, opt, wid, imgOpt uint32) uintptr

	cgWindowNumber, cgWindowLayer, cgWindowBounds, cgWindowOwnerPID, cgWindowIsOnscreen uintptr
	cgWindowAlpha                                                                       uintptr
)

// The keys of CGSessionCopyCurrentDictionary, which CGSession.h defines
// as string literals rather than exports.
var (
	cgSessionOnConsoleKey = newConst("kCGSSessionOnConsoleKey")
	cgSessionLockedKey    = newConst("CGSSessionScreenIsLocked")
)

// HIToolbox and CoreServices: the keyboard layout and Secure Input.
var (
	isSecureEventInputEnabled func() uint8
	tisCopyASCIICapableLayout func() uintptr
	tisGetInputSourceProperty func(src, key uintptr) uintptr
	lmGetKbdType              func() uint8
	ucKeyTranslate            func(layout *byte, code, action uint16, mods, kbd, opts uint32, dead *uint32, max uint64, n *uint64, out *uint16) int32

	tisPropertyUnicodeKeyLayoutData uintptr
)

// libproc.
var procPidpath func(pid int32, buf unsafe.Pointer, size uint32) int32

var (
	macOnce sync.Once
	macErr  error
)

// macLoad loads every library and function once. An error is a macOS
// without one of them: the backend is then unavailable, with the reason.
func macLoad() error {
	macOnce.Do(func() { macErr = macLoadAll() })
	return macErr
}

func macLoadAll() (err error) {
	defer func() {
		// RegisterLibFunc panics on a missing symbol.
		if r := recover(); r != nil {
			err = fmt.Errorf("a macOS function localcode needs is missing: %v", r)
		}
	}()
	open := func(path string) uintptr {
		h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			panic(fmt.Sprintf("%s: %v", path, err))
		}
		return h
	}
	cf := open(libCoreFoundation)
	as := open(libAppServices)
	cg := open(libCoreGraphics)
	hi := open(libHIToolbox)
	cs := open(libCoreServices)
	sys := open(libSystem)
	reg := purego.RegisterLibFunc
	// data reads the value of an exported constant (a CFStringRef, a
	// CFBooleanRef); addr is the address of one (a callbacks struct).
	data := func(h uintptr, name string) uintptr {
		p, err := purego.Dlsym(h, name)
		if err != nil {
			panic(name + ": " + err.Error())
		}
		// p is the address of the constant, which lives in the library
		// for the life of the process.
		return **(**uintptr)(unsafe.Pointer(&p))
	}
	addr := func(h uintptr, name string) uintptr {
		p, err := purego.Dlsym(h, name)
		if err != nil {
			panic(name + ": " + err.Error())
		}
		return p
	}

	reg(&cfRelease, cf, "CFRelease")
	reg(&cfRetain, cf, "CFRetain")
	reg(&cfGetTypeID, cf, "CFGetTypeID")
	reg(&cfHash, cf, "CFHash")
	reg(&cfEqual, cf, "CFEqual")
	reg(&cfStringGetTypeID, cf, "CFStringGetTypeID")
	reg(&cfNumberGetTypeID, cf, "CFNumberGetTypeID")
	reg(&cfBooleanGetTypeID, cf, "CFBooleanGetTypeID")
	reg(&cfArrayGetTypeID, cf, "CFArrayGetTypeID")
	reg(&cfDictionaryGetTypeID, cf, "CFDictionaryGetTypeID")
	reg(&cfStringCreateWithBytes, cf, "CFStringCreateWithBytes")
	reg(&cfStringGetLength, cf, "CFStringGetLength")
	reg(&cfStringGetMaximumSize, cf, "CFStringGetMaximumSizeForEncoding")
	reg(&cfStringGetCString, cf, "CFStringGetCString")
	reg(&cfArrayGetCount, cf, "CFArrayGetCount")
	reg(&cfArrayGetValueAtIndex, cf, "CFArrayGetValueAtIndex")
	reg(&cfArrayCreate, cf, "CFArrayCreate")
	reg(&cfDictionaryGetValue, cf, "CFDictionaryGetValue")
	reg(&cfDictionaryCreate, cf, "CFDictionaryCreate")
	reg(&cfNumberGetValue, cf, "CFNumberGetValue")
	reg(&cfNumberCreate, cf, "CFNumberCreate")
	reg(&cfBooleanGetValue, cf, "CFBooleanGetValue")
	reg(&cfURLCreateFromFileSystemRep, cf, "CFURLCreateFromFileSystemRepresentation")
	reg(&cfBundleCreate, cf, "CFBundleCreate")
	reg(&cfBundleGetIdentifier, cf, "CFBundleGetIdentifier")
	reg(&cfURLGetString, cf, "CFURLGetString")
	reg(&cfURLGetTypeID, cf, "CFURLGetTypeID")
	reg(&cfDataGetBytePtr, cf, "CFDataGetBytePtr")
	cfBooleanTrue = data(cf, "kCFBooleanTrue")
	cfBooleanFalse = data(cf, "kCFBooleanFalse")
	cfTypeArrayCallBacks = addr(cf, "kCFTypeArrayCallBacks")
	cfTypeDictKeyCallBacks = addr(cf, "kCFTypeDictionaryKeyCallBacks")
	cfTypeDictValCB = addr(cf, "kCFTypeDictionaryValueCallBacks")

	reg(&axIsProcessTrusted, as, "AXIsProcessTrusted")
	reg(&axIsProcessTrustedWithOptions, as, "AXIsProcessTrustedWithOptions")
	reg(&axCreateApplication, as, "AXUIElementCreateApplication")
	reg(&axCreateSystemWide, as, "AXUIElementCreateSystemWide")
	reg(&axCopyAttributeValue, as, "AXUIElementCopyAttributeValue")
	reg(&axCopyMultipleAttributeValues, as, "AXUIElementCopyMultipleAttributeValues")
	reg(&axCopyActionNames, as, "AXUIElementCopyActionNames")
	reg(&axIsAttributeSettable, as, "AXUIElementIsAttributeSettable")
	reg(&axSetAttributeValue, as, "AXUIElementSetAttributeValue")
	reg(&axPerformAction, as, "AXUIElementPerformAction")
	reg(&axCopyElementAtPosition, as, "AXUIElementCopyElementAtPosition")
	reg(&axGetPid, as, "AXUIElementGetPid")
	reg(&axSetMessagingTimeout, as, "AXUIElementSetMessagingTimeout")
	reg(&axUIElementGetTypeID, as, "AXUIElementGetTypeID")
	reg(&axValueGetTypeID, as, "AXValueGetTypeID")
	reg(&axValueGetType, as, "AXValueGetType")
	reg(&axValueGetValue, as, "AXValueGetValue")
	if p, err := purego.Dlsym(as, "_AXUIElementGetWindow"); err == nil && p != 0 {
		purego.RegisterFunc(&axGetWindow, p)
	}
	axTrustedCheckOptionPrompt = data(as, "kAXTrustedCheckOptionPrompt")

	reg(&cgWindowListCopyWindowInfo, cg, "CGWindowListCopyWindowInfo")
	reg(&cgRectMakeWithDictionary, cg, "CGRectMakeWithDictionaryRepresentation")
	reg(&cgImageGetWidth, cg, "CGImageGetWidth")
	reg(&cgImageGetHeight, cg, "CGImageGetHeight")
	reg(&cgColorSpaceCreateDeviceRGB, cg, "CGColorSpaceCreateDeviceRGB")
	reg(&cgBitmapContextCreate, cg, "CGBitmapContextCreate")
	reg(&cgBitmapContextGetData, cg, "CGBitmapContextGetData")
	reg(&cgContextDrawImage, cg, "CGContextDrawImage")
	reg(&cgPreflightScreenCapture, cg, "CGPreflightScreenCaptureAccess")
	reg(&cgRequestScreenCapture, cg, "CGRequestScreenCaptureAccess")
	reg(&cgSessionCopyCurrentDict, cg, "CGSessionCopyCurrentDictionary")
	reg(&cgEventSourceCreate, cg, "CGEventSourceCreate")
	reg(&cgEventSourceCounter, cg, "CGEventSourceCounterForEventType")
	reg(&cgEventSourceKeyState, cg, "CGEventSourceKeyState")
	reg(&cgEventSourceButtonState, cg, "CGEventSourceButtonState")
	reg(&cgEventSourceSetSuppression, cg, "CGEventSourceSetLocalEventsSuppressionInterval")
	reg(&cgEventCreate, cg, "CGEventCreate")
	reg(&cgEventGetLocation, cg, "CGEventGetLocation")
	reg(&cgEventCreateMouseEvent, cg, "CGEventCreateMouseEvent")
	reg(&cgEventCreateKeyboardEvent, cg, "CGEventCreateKeyboardEvent")
	reg(&cgEventCreateScrollWheel2, cg, "CGEventCreateScrollWheelEvent2")
	reg(&cgEventSetFlags, cg, "CGEventSetFlags")
	reg(&cgEventSetIntegerField, cg, "CGEventSetIntegerValueField")
	reg(&cgEventSetLocation, cg, "CGEventSetLocation")
	reg(&cgEventKeyboardSetUnicode, cg, "CGEventKeyboardSetUnicodeString")
	reg(&cgEventPost, cg, "CGEventPost")
	reg(&cgWarpMouseCursorPosition, cg, "CGWarpMouseCursorPosition")
	if p, err := purego.Dlsym(cg, "CGWindowListCreateImage"); err == nil && p != 0 {
		purego.RegisterFunc(&cgWindowListCreateImage, p)
	}
	cgWindowNumber = data(cg, "kCGWindowNumber")
	cgWindowLayer = data(cg, "kCGWindowLayer")
	cgWindowBounds = data(cg, "kCGWindowBounds")
	cgWindowOwnerPID = data(cg, "kCGWindowOwnerPID")
	cgWindowIsOnscreen = data(cg, "kCGWindowIsOnscreen")
	cgWindowAlpha = data(cg, "kCGWindowAlpha")

	reg(&isSecureEventInputEnabled, hi, "IsSecureEventInputEnabled")
	reg(&tisCopyASCIICapableLayout, hi, "TISCopyCurrentASCIICapableKeyboardLayoutInputSource")
	reg(&tisGetInputSourceProperty, hi, "TISGetInputSourceProperty")
	reg(&lmGetKbdType, hi, "LMGetKbdType")
	tisPropertyUnicodeKeyLayoutData = data(hi, "kTISPropertyUnicodeKeyLayoutData")
	reg(&ucKeyTranslate, cs, "UCKeyTranslate")

	reg(&procPidpath, sys, "proc_pidpath")

	// NSRunningApplication, through the Objective-C runtime: the bundle
	// of a running app as macOS knows it. Optional: without it the
	// bundle is read from the program's path.
	if objc, err := purego.Dlopen(libObjC, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
		if _, err := purego.Dlopen(libAppKit, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			reg(&objcGetClass, objc, "objc_getClass")
			reg(&selRegisterName, objc, "sel_registerName")
			reg(&objcMsgSendPID, objc, "objc_msgSend")
			reg(&objcMsgSend, objc, "objc_msgSend")
			reg(&objcPoolPush, objc, "objc_autoreleasePoolPush")
			reg(&objcPoolPop, objc, "objc_autoreleasePoolPop")
			selRunningAppWithPID = selRegisterName("runningApplicationWithProcessIdentifier:")
			selBundleIdentifier = selRegisterName("bundleIdentifier")
			nsRunningApplication = objcGetClass("NSRunningApplication")
		}
	}
	return nil
}

// Objective-C, for runningBundleID.
var (
	objcGetClass                              func(name string) uintptr
	selRegisterName                           func(name string) uintptr
	objcMsgSendPID                            func(recv, sel uintptr, pid int32) uintptr
	objcMsgSend                               func(recv, sel uintptr) uintptr
	objcPoolPush                              func() uintptr
	objcPoolPop                               func(pool uintptr)
	nsRunningApplication                      uintptr
	selRunningAppWithPID, selBundleIdentifier uintptr
)

// runningBundleID is the bundle identifier macOS has for the running app
// with this process id, "" when it has none or cannot be asked. It holds
// where the program's path does not: Chrome runs from a copy of itself in
// the temporary folder (its code sign clone).
func runningBundleID(pid int32) string {
	if nsRunningApplication == 0 {
		return ""
	}
	// The pool is pushed and popped on one thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objcPoolPush()
	defer objcPoolPop(pool)
	app := objcMsgSendPID(nsRunningApplication, selRunningAppWithPID, pid)
	if app == 0 {
		return ""
	}
	// An NSString is a CFString.
	id := objcMsgSend(app, selBundleIdentifier)
	if id == 0 {
		return ""
	}
	return goStr(id)
}

// ---- Core Foundation helpers -----------------------------------------

const (
	cfStringEncodingUTF8 uint32 = 0x08000100
	cfNumberSInt64Type   int64  = 4
	cfNumberFloat64Type  int64  = 13
)

// cfStr makes a CFString of s; the caller releases it.
func cfStr(s string) uintptr {
	b := []byte(s)
	var p unsafe.Pointer
	if len(b) > 0 {
		p = unsafe.Pointer(&b[0])
	}
	r := cfStringCreateWithBytes(0, p, int64(len(b)), cfStringEncodingUTF8, 0)
	runtime.KeepAlive(b)
	return r
}

// cfConst is a CFString made once and kept: an attribute or action name.
type cfConst struct {
	once sync.Once
	s    string
	ref  uintptr
}

func (c *cfConst) get() uintptr {
	c.once.Do(func() { c.ref = cfStr(c.s) })
	return c.ref
}

func newConst(s string) *cfConst { return &cfConst{s: s} }

// goStr is a CFString's text, "" for anything that is not one. It does
// not release s.
func goStr(s uintptr) string {
	if s == 0 || cfGetTypeID(s) != cfStringGetTypeID() {
		return ""
	}
	n := cfStringGetLength(s)
	if n <= 0 {
		return ""
	}
	size := cfStringGetMaximumSize(n, cfStringEncodingUTF8) + 1
	if size <= 1 || size > 64<<20 {
		return ""
	}
	buf := make([]byte, size)
	if cfStringGetCString(s, unsafe.Pointer(&buf[0]), size, cfStringEncodingUTF8) == 0 {
		return ""
	}
	for i, c := range buf {
		if c == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}

// cfInt is a CFNumber's value as an int64, and whether it was one.
func cfInt(n uintptr) (int64, bool) {
	if n == 0 || cfGetTypeID(n) != cfNumberGetTypeID() {
		return 0, false
	}
	var v int64
	ok := cfNumberGetValue(n, cfNumberSInt64Type, unsafe.Pointer(&v)) != 0
	return v, ok
}

// cfFloat is a CFNumber's value as a float64, and whether it was one.
func cfFloat(n uintptr) (float64, bool) {
	if n == 0 || cfGetTypeID(n) != cfNumberGetTypeID() {
		return 0, false
	}
	var v float64
	ok := cfNumberGetValue(n, cfNumberFloat64Type, unsafe.Pointer(&v)) != 0
	return v, ok && !math.IsNaN(v)
}

// cfBool is a CFBoolean's value; a CFNumber counts as true when nonzero.
func cfBool(b uintptr) (bool, bool) {
	if b == 0 {
		return false, false
	}
	switch cfGetTypeID(b) {
	case cfBooleanGetTypeID():
		return cfBooleanGetValue(b) != 0, true
	case cfNumberGetTypeID():
		v, ok := cfInt(b)
		return v != 0, ok
	}
	return false, false
}

// cfArray is a CFArray's values, not retained (they live as long as the
// array does); nil for anything that is not an array.
func cfArray(a uintptr) []uintptr {
	if a == 0 || cfGetTypeID(a) != cfArrayGetTypeID() {
		return nil
	}
	n := cfArrayGetCount(a)
	out := make([]uintptr, 0, n)
	for i := int64(0); i < n; i++ {
		out = append(out, cfArrayGetValueAtIndex(a, i))
	}
	return out
}

// cfArrayOf makes a CFArray of refs (retained by the array); the caller
// releases it.
func cfArrayOf(refs []uintptr) uintptr {
	var p unsafe.Pointer
	if len(refs) > 0 {
		p = unsafe.Pointer(&refs[0])
	}
	a := cfArrayCreate(0, p, int64(len(refs)), cfTypeArrayCallBacks)
	runtime.KeepAlive(refs)
	return a
}

// cfDict makes a one-entry CFDictionary; the caller releases it.
func cfDict(key, value uintptr) uintptr {
	k, v := []uintptr{key}, []uintptr{value}
	d := cfDictionaryCreate(0, unsafe.Pointer(&k[0]), unsafe.Pointer(&v[0]), 1, cfTypeDictKeyCallBacks, cfTypeDictValCB)
	runtime.KeepAlive(k)
	runtime.KeepAlive(v)
	return d
}

// urlString is a CFURL's address, "" for anything that is not one. It
// does not release u.
func urlString(u uintptr) string {
	if u == 0 || cfGetTypeID(u) != cfURLGetTypeID() {
		return ""
	}
	return goStr(cfURLGetString(u))
}

// dictInt and dictBool read one value of a CFDictionary.
func dictInt(d, key uintptr) (int64, bool) { return cfInt(cfDictionaryGetValue(d, key)) }
func dictBool(d, key uintptr) bool {
	v, _ := cfBool(cfDictionaryGetValue(d, key))
	return v
}

// dictFloat reads one number of a CFDictionary as a float64.
func dictFloat(d, key uintptr) (float64, bool) { return cfFloat(cfDictionaryGetValue(d, key)) }

// release releases a Core Foundation object that may be nil.
func release(cf uintptr) {
	if cf != 0 {
		cfRelease(cf)
	}
}
