//go:build windows

package appctl

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Windows functions the backend calls, and COM by hand, as
// internal/rdp and internal/gui drive it: a method is a slot in the
// object's table. Pure Go, no CGo.

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	oleaut32 = windows.NewLazySystemDLL("oleaut32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	wtsapi32 = windows.NewLazySystemDLL("wtsapi32.dll")

	procEnumWindows              = user32.NewProc("EnumWindows")
	procEnumChildWindows         = user32.NewProc("EnumChildWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindow                 = user32.NewProc("IsWindow")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsIconic                 = user32.NewProc("IsIconic")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetAncestor              = user32.NewProc("GetAncestor")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procGetGUIThreadInfo         = user32.NewProc("GetGUIThreadInfo")
	procWindowFromPoint          = user32.NewProc("WindowFromPoint")
	procIsHungAppWindow          = user32.NewProc("IsHungAppWindow")
	procSendMessageTimeoutW      = user32.NewProc("SendMessageTimeoutW")
	procSendInput                = user32.NewProc("SendInput")
	procSetCursorPos             = user32.NewProc("SetCursorPos")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procPrintWindow              = user32.NewProc("PrintWindow")
	procGetDC                    = user32.NewProc("GetDC")
	procReleaseDC                = user32.NewProc("ReleaseDC")
	procOpenInputDesktop         = user32.NewProc("OpenInputDesktop")
	procCloseDesktop             = user32.NewProc("CloseDesktop")
	procGetUserObjectInformation = user32.NewProc("GetUserObjectInformationW")
	procRegisterRawInputDevices  = user32.NewProc("RegisterRawInputDevices")
	procGetRawInputData          = user32.NewProc("GetRawInputData")
	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procSetThreadDpiAwareness    = user32.NewProc("SetThreadDpiAwarenessContext")
	procGetWindow                = user32.NewProc("GetWindow")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")

	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")

	procSysAllocString        = oleaut32.NewProc("SysAllocString")
	procSysFreeString         = oleaut32.NewProc("SysFreeString")
	procVariantClear          = oleaut32.NewProc("VariantClear")
	procSafeArrayGetLBound    = oleaut32.NewProc("SafeArrayGetLBound")
	procSafeArrayGetUBound    = oleaut32.NewProc("SafeArrayGetUBound")
	procSafeArrayAccessData   = oleaut32.NewProc("SafeArrayAccessData")
	procSafeArrayUnaccessData = oleaut32.NewProc("SafeArrayUnaccessData")
	procSafeArrayDestroy      = oleaut32.NewProc("SafeArrayDestroy")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procGetDIBits              = gdi32.NewProc("GetDIBits")

	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")

	procWTSQuerySessionInformationW = wtsapi32.NewProc("WTSQuerySessionInformationW")
	procWTSFreeMemory               = wtsapi32.NewProc("WTSFreeMemory")
)

const (
	gaRoot      = 2
	gaRootOwner = 3

	gwOwner = 4

	wmNull  = 0x0000
	wmInput = 0x00FF

	smtoAbortIfHung = 0x0002

	dwmwaExtendedFrameBounds = 9
	dwmwaCloaked             = 14

	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2: coordinates in and out
	// of every call on the thread are the screen's own pixels.
	dpiPerMonitorV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4

	coinitMultithreaded = 0x0
	clsctxInprocServer  = 0x1
)

type rect struct{ Left, Top, Right, Bottom int32 }

func (r rect) w() int { return int(r.Right - r.Left) }
func (r rect) h() int { return int(r.Bottom - r.Top) }

type point struct{ X, Y int32 }

// comCall calls method slot of a COM object. The directive keeps an
// argument that is the address of a local (an out parameter) alive and
// in place for the call, as internal/rdp's does.
//
//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	table := *(*uintptr)(at(obj))
	fn := *(*uintptr)(unsafe.Add(at(table), slot*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// at is an address Windows handed over as an integer (a COM object, a
// BSTR, a SAFEARRAY's data) as a pointer. The memory is Windows' own,
// never memory the Go collector moves; reading the integer's bits as a
// pointer says that, where converting it would read to go vet as an
// address computed and lost.
func at(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

func failed(hr uintptr) bool { return int32(hr) < 0 }

func release(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

func addRef(obj uintptr) {
	if obj != 0 {
		comCall(obj, 1)
	}
}

func qi(obj uintptr, iid *windows.GUID) (uintptr, uintptr) {
	var out uintptr
	hr := comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if failed(hr) {
		return 0, hr
	}
	return out, hr
}

func mustGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic("appctl: bad GUID constant " + s + ": " + err.Error())
	}
	return g
}

func sysAllocString(s string) uintptr {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return 0
	}
	r, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(p)))
	return r
}

func freeBSTR(b uintptr) {
	if b != 0 {
		procSysFreeString.Call(b)
	}
}

// bstrString reads a BSTR by the length stored before it, so a string
// with a NUL inside is read whole.
func bstrString(b uintptr) string {
	if b == 0 {
		return ""
	}
	n := *(*uint32)(unsafe.Add(at(b), -4)) / 2
	return windows.UTF16ToString(unsafe.Slice((*uint16)(at(b)), n))
}

// variant is VARIANT on amd64 and arm64: 24 bytes.
type variant struct {
	vt   uint16
	r1   uint16
	r2   uint16
	r3   uint16
	val  uint64
	val2 uint64
}

const (
	vtEmpty   = 0
	vtI4      = 3
	vtBSTR    = 8
	vtBool    = 11
	vtUnknown = 13
	vtArray   = 0x2000
)

func variantClear(v *variant) { procVariantClear.Call(uintptr(unsafe.Pointer(v))) }

// int32s reads a one-dimensional SAFEARRAY of VT_I4, as UI Automation's
// runtime ids are. The array stays the caller's to free.
func int32s(sa uintptr) []int32 {
	if sa == 0 {
		return nil
	}
	var lo, hi int32
	if r, _, _ := procSafeArrayGetLBound.Call(sa, 1, uintptr(unsafe.Pointer(&lo))); failed(r) {
		return nil
	}
	if r, _, _ := procSafeArrayGetUBound.Call(sa, 1, uintptr(unsafe.Pointer(&hi))); failed(r) {
		return nil
	}
	n := int(hi - lo + 1)
	if n <= 0 || n > 64 {
		return nil
	}
	var data uintptr
	if r, _, _ := procSafeArrayAccessData.Call(sa, uintptr(unsafe.Pointer(&data))); failed(r) || data == 0 {
		return nil
	}
	out := append([]int32(nil), unsafe.Slice((*int32)(at(data)), n)...)
	procSafeArrayUnaccessData.Call(sa)
	return out
}

// Small window helpers.

func isWindow(h uintptr) bool {
	r, _, _ := procIsWindow.Call(h)
	return r != 0
}

func isVisible(h uintptr) bool {
	r, _, _ := procIsWindowVisible.Call(h)
	return r != 0
}

func isIconic(h uintptr) bool {
	r, _, _ := procIsIconic.Call(h)
	return r != 0
}

func isCloaked(h uintptr) bool {
	var v uint32
	r, _, _ := procDwmGetWindowAttribute.Call(h, dwmwaCloaked, uintptr(unsafe.Pointer(&v)), 4)
	return r == 0 && v != 0
}

func windowPID(h uintptr) (pid, tid uint32) {
	t, _, _ := procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	return pid, uint32(t)
}

func windowText(h uintptr) string {
	n, _, _ := procGetWindowTextLengthW.Call(h)
	if n == 0 {
		return ""
	}
	if n > 4096 {
		n = 4096
	}
	buf := make([]uint16, n+1)
	r, _, _ := procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:r])
}

func className(h uintptr) string {
	var buf [256]uint16
	r, _, _ := procGetClassNameW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:r])
}

func ancestor(h uintptr, flag uintptr) uintptr {
	r, _, _ := procGetAncestor.Call(h, flag)
	return r
}

func foreground() uintptr {
	r, _, _ := procGetForegroundWindow.Call()
	return r
}

func windowRect(h uintptr) (rect, bool) {
	var r rect
	ok, _, _ := procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}

// frameBounds is the window's visible frame: the window rectangle without
// the invisible borders Windows 10 and later draw outside it for
// resizing.
func frameBounds(h uintptr) (rect, bool) {
	var r rect
	if hr, _, _ := procDwmGetWindowAttribute.Call(h, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); hr == 0 && r.w() > 0 && r.h() > 0 {
		return r, true
	}
	return windowRect(h)
}

// responding sends the window a message that does nothing and waits up to
// timeout for it to be taken. A window whose thread is stuck is reported
// at once (SMTO_ABORTIFHUNG) or after the wait.
func responding(h uintptr, timeoutMS uint32) bool {
	if r, _, _ := procIsHungAppWindow.Call(h); r != 0 {
		return false
	}
	var res uintptr
	r, _, _ := procSendMessageTimeoutW.Call(h, wmNull, 0, 0, smtoAbortIfHung, uintptr(timeoutMS), uintptr(unsafe.Pointer(&res)))
	return r != 0
}

func cursorPos() (point, bool) {
	var p point
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p, r != 0
}

func setCursorPos(x, y int) bool {
	r, _, _ := procSetCursorPos.Call(uintptr(int32(x)), uintptr(int32(y)))
	return r != 0
}

// windowFromPoint is the window at a screen point. POINT goes by value:
// on amd64 an 8-byte struct is one register; on arm64 too.
func windowFromPoint(x, y int) uintptr {
	v := uint64(uint32(int32(x))) | uint64(uint32(int32(y)))<<32
	r, _, _ := procWindowFromPoint.Call(uintptr(v))
	return r
}

func setThreadPerMonitorDPI() bool {
	if procSetThreadDpiAwareness.Find() != nil {
		return false
	}
	r, _, _ := procSetThreadDpiAwareness.Call(dpiPerMonitorV2)
	return r != 0
}
