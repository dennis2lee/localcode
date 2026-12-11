//go:build windows

package rdp

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// COM, by hand, as internal/gui does it: a method is a slot in the
// object's table. The Remote Desktop control's dual interfaces are driven
// through IDispatch by name, and its non-scriptable ones by slot; the
// slots are from the type library inside mstscax.dll, read on Windows
// Server 2025 (diag/rdp-tlb).

var (
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	oleaut32 = windows.NewLazySystemDLL("oleaut32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	atl      = windows.NewLazySystemDLL("atl.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procOleInitialize      = ole32.NewProc("OleInitialize")
	procCoCreateInstance   = ole32.NewProc("CoCreateInstance")
	procSysAllocString     = oleaut32.NewProc("SysAllocString")
	procSysFreeString      = oleaut32.NewProc("SysFreeString")
	procVariantClear       = oleaut32.NewProc("VariantClear")
	procAtlAxWinInit       = atl.NewProc("AtlAxWinInit")
	procAtlAxAttachControl = atl.NewProc("AtlAxAttachControl")

	procCreateWindowEx      = user32.NewProc("CreateWindowExW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procPostMessage         = user32.NewProc("PostMessageW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procEnumChildWindows    = user32.NewProc("EnumChildWindows")
	procGetClassName        = user32.NewProc("GetClassNameW")
	procGetClientRect       = user32.NewProc("GetClientRect")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procIsIconic            = user32.NewProc("IsIconic")
	procIsChild             = user32.NewProc("IsChild")
	procPrintWindow         = user32.NewProc("PrintWindow")
	procGetDC               = user32.NewProc("GetDC")
	procReleaseDC           = user32.NewProc("ReleaseDC")
	procGetFocus            = user32.NewProc("GetFocus")
	procSetFocus            = user32.NewProc("SetFocus")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetLastInputInfo    = user32.NewProc("GetLastInputInfo")
	procClientToScreen      = user32.NewProc("ClientToScreen")
	procGetDpiForWindow     = user32.NewProc("GetDpiForWindow")
	procGetModuleHandle     = kernel32.NewProc("GetModuleHandleW")
	procGetTickCount        = kernel32.NewProc("GetTickCount")
	procGetCurrentThreadID  = kernel32.NewProc("GetCurrentThreadId")
	procGetWindow           = user32.NewProc("GetWindow")
	procGetWindowLongPtr    = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr    = user32.NewProc("SetWindowLongPtrW")
	procSetParent           = user32.NewProc("SetParent")
	procRegisterClassEx     = user32.NewProc("RegisterClassExW")
	procDefWindowProc       = user32.NewProc("DefWindowProcW")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
)

// comCall calls method slot of a COM object. See internal/gui's comCall
// for why the directive is there: an argument may be the address of a
// local the method writes through.
//
//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	table := *(*uintptr)(at(obj))
	fn := *(*uintptr)(unsafe.Add(at(table), slot*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// at is an address Windows handed over as an integer (a COM object, a
// BSTR, an argument of a callback) as a pointer. The memory is Windows'
// own or one of the package's pinned objects, never memory the Go
// collector moves; reading the integer's bits as a pointer says that,
// where converting it would read to go vet as an address computed and
// lost.
func at(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

func failed(hr uintptr) bool { return int32(hr) < 0 }

func mustGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic("rdp: bad GUID constant " + s + ": " + err.Error())
	}
	return g
}

var (
	iidIUnknown     = mustGUID("{00000000-0000-0000-C000-000000000046}")
	iidIDispatch    = mustGUID("{00020400-0000-0000-C000-000000000046}")
	iidNull         = windows.GUID{}
	iidCPContainer  = mustGUID("{B196B284-BAB4-101A-B69C-00AA00341D07}")
	diidTscAxEvents = mustGUID("{336D5562-EFA8-482E-8CB3-C5C0FC7A7DB6}")
	// IMsRdpClientNonScriptable5: through it the slots of 3, 4 and 5,
	// which it inherits, are reached as well.
	iidNonScriptable5 = mustGUID("{4F6996D5-D7B1-412C-B0FF-063718566907}")
	iidExtendedSet    = mustGUID("{302D8188-0052-4807-806A-362B628F9AC5}")
)

// The control's classes, newest first. On Windows Server 2025
// (mstscax 10.0.26100) MsRdpClient12NotSafeForScripting is registered and
// not creatable (CLASS_E_CLASSNOTAVAILABLE); 11 is, and 10 to 8 are the
// same class. "Not safe for scripting" is the variant that takes settings
// a web page must not, such as asking Windows for the password.
var controlClasses = []string{
	"{1DF7C823-B2D4-4B54-975A-F2AC5D7CF8B8}", // MsRdpClient11NotSafeForScripting
	"{A0C63C30-F08D-4AB4-907C-34905D770C7D}", // MsRdpClient10NotSafeForScripting
	"{8B918B82-7985-4C24-89DF-C33AD2BBFBCD}", // MsRdpClient9NotSafeForScripting
	"{A3BC03A0-041D-42E3-AD22-882B7865C9C5}", // MsRdpClient8NotSafeForScripting
}

// Slots of IMsRdpClientNonScriptable5 and the interfaces it extends.
const (
	slotEnableCredSspSupport         = 23
	slotPromptForCredentials         = 19
	slotAllowCredentialSaving        = 45
	slotPromptForCredsOnClient       = 47
	slotAllowPromptingForCredentials = 63
	slotExtendedSettingsPut          = 3
	variantTrue                      = 0xFFFF
)

func qi(obj uintptr, iid *windows.GUID) (uintptr, error) {
	var out uintptr
	if hr := comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))); failed(hr) {
		return 0, fmt.Errorf("QueryInterface %v: hr=%#x", iid, uint32(hr))
	}
	return out, nil
}

func release(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

func bstr(s string) uintptr {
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
	vtI4       = 3
	vtBSTR     = 8
	vtDispatch = 9
	vtBool     = 11
	vtUI4      = 19
	vtUINT     = 23
)

func vI4(v int32) variant    { return variant{vt: vtI4, val: uint64(uint32(v))} }
func vUI4(v uint32) variant  { return variant{vt: vtUI4, val: uint64(v)} }
func vUINT(v uint32) variant { return variant{vt: vtUINT, val: uint64(v)} }
func vBool(b bool) variant {
	if b {
		return variant{vt: vtBool, val: variantTrue}
	}
	return variant{vt: vtBool}
}
func vStr(s string) variant { return variant{vt: vtBSTR, val: uint64(bstr(s))} }

type dispParams struct {
	args   uintptr
	named  uintptr
	cArgs  uint32
	cNamed uint32
}

const (
	dispatchMethod      = 1
	dispatchPropertyGet = 2
	dispatchPropertyPut = 4
	dispidPropertyPut   = -3
	localeUS            = 0x0409
)

func dispID(disp uintptr, name string) (int32, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	var id int32
	names := []*uint16{p}
	if hr := comCall(disp, 5, uintptr(unsafe.Pointer(&iidNull)), uintptr(unsafe.Pointer(&names[0])), 1, localeUS, uintptr(unsafe.Pointer(&id))); failed(hr) {
		return 0, fmt.Errorf("%s: no such member (hr=%#x)", name, uint32(hr))
	}
	return id, nil
}

// invoke calls name on disp with args in their natural order. A BSTR
// argument is freed after the call; the result is the caller's to clear.
func invoke(disp uintptr, name string, flags uint16, args ...variant) (variant, error) {
	var res variant
	id, err := dispID(disp, name)
	if err != nil {
		for _, a := range args {
			if a.vt == vtBSTR {
				freeBSTR(uintptr(a.val))
			}
		}
		return res, err
	}
	rev := make([]variant, len(args))
	for i := range args {
		rev[len(args)-1-i] = args[i]
	}
	var dp dispParams
	if len(rev) > 0 {
		dp.args = uintptr(unsafe.Pointer(&rev[0]))
		dp.cArgs = uint32(len(rev))
	}
	named := int32(dispidPropertyPut)
	if flags == dispatchPropertyPut {
		dp.named = uintptr(unsafe.Pointer(&named))
		dp.cNamed = 1
	}
	var excep [64]byte
	var argErr uint32
	hr := comCall(disp, 6, uintptr(id), uintptr(unsafe.Pointer(&iidNull)), localeUS, uintptr(flags), uintptr(unsafe.Pointer(&dp)), uintptr(unsafe.Pointer(&res)), uintptr(unsafe.Pointer(&excep[0])), uintptr(unsafe.Pointer(&argErr)))
	for i := range rev {
		if rev[i].vt == vtBSTR {
			freeBSTR(uintptr(rev[i].val))
		}
	}
	if failed(hr) {
		return res, fmt.Errorf("%s: hr=%#x", name, uint32(hr))
	}
	return res, nil
}

func put(disp uintptr, name string, v variant) error {
	_, err := invoke(disp, name, dispatchPropertyPut, v)
	return err
}

func getDispatch(disp uintptr, name string) (uintptr, error) {
	r, err := invoke(disp, name, dispatchPropertyGet)
	if err != nil {
		return 0, err
	}
	if r.vt != vtDispatch || r.val == 0 {
		procVariantClear.Call(uintptr(unsafe.Pointer(&r)))
		return 0, fmt.Errorf("%s: not an object (vt=%d)", name, r.vt)
	}
	return uintptr(r.val), nil
}

func getString(disp uintptr, name string, args ...variant) string {
	r, err := invoke(disp, name, dispatchMethod|dispatchPropertyGet, args...)
	if err != nil || r.vt != vtBSTR {
		return ""
	}
	s := bstrString(uintptr(r.val))
	procVariantClear.Call(uintptr(unsafe.Pointer(&r)))
	return s
}

func getInt(disp uintptr, name string) int32 {
	r, err := invoke(disp, name, dispatchPropertyGet)
	if err != nil {
		return 0
	}
	return int32(uint32(r.val))
}

type wndClassEx struct {
	size       uint32
	style      uint32
	proc       uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}
