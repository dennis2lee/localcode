//go:build windows

// Command hungapp is a window that stops answering, for
// internal/appctl/e2e_windows_test.go: it shows a window titled
// apps-e2e-hung, says READY in its log, and after -hang-after its UI
// thread sleeps for two minutes without reading a message, as an app
// stuck in a long handler does. Windows reports such a window as not
// responding five seconds later.
//
// A program of its own because a window hosted in powershell.exe is
// refused as a shell before any test of hanging could start.
package main

import (
	"flag"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procRegisterClass = user32.NewProc("RegisterClassExW")
	procCreateWindow  = user32.NewProc("CreateWindowExW")
	procDefWindowProc = user32.NewProc("DefWindowProcW")
	procGetMessage    = user32.NewProc("GetMessageW")
	procTranslate     = user32.NewProc("TranslateMessage")
	procDispatch      = user32.NewProc("DispatchMessageW")
	procSetTimer      = user32.NewProc("SetTimer")
	procKillTimer     = user32.NewProc("KillTimer")
	procPostQuit      = user32.NewProc("PostQuitMessage")
	procGetModule     = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmDestroy    = 0x0002
	wmTimer      = 0x0113
	wsOverlapped = 0x00CF0000 // WS_OVERLAPPEDWINDOW
	wsVisible    = 0x10000000
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      [2]int32
}

var logPath string

func logLine(s string) {
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(s + "\r\n")
	_ = f.Close()
}

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	switch m {
	case wmTimer:
		procKillTimer.Call(hwnd, 1)
		logLine("HANGING")
		time.Sleep(2 * time.Minute)
		logLine("WOKE")
		return 0
	case wmDestroy:
		procPostQuit.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, m, wp, lp)
	return r
}

func main() {
	flag.StringVar(&logPath, "log", "hungapp.log", "where to say READY and HANGING")
	hangAfter := flag.Duration("hang-after", 3*time.Second, "how long the window answers before it stops")
	flag.Parse()
	runtime.LockOSThread()

	inst, _, _ := procGetModule.Call(0)
	class, _ := syscall.UTF16PtrFromString("AppsE2EHung")
	title, _ := syscall.UTF16PtrFromString("apps-e2e-hung")
	wc := wndClassEx{
		WndProc:    syscall.NewCallback(wndProc),
		Instance:   inst,
		ClassName:  class,
		Background: 6, // COLOR_WINDOW + 1
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClass.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		logLine("register: " + err.Error())
		os.Exit(1)
	}
	hwnd, _, err := procCreateWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		wsOverlapped|wsVisible, 700, 80, 360, 220, 0, 0, inst, 0)
	if hwnd == 0 {
		logLine("create: " + err.Error())
		os.Exit(1)
	}
	procSetTimer.Call(hwnd, 1, uintptr(hangAfter.Milliseconds()), 0)
	logLine("READY")
	var m msg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procTranslate.Call(uintptr(unsafe.Pointer(&m)))
		procDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
