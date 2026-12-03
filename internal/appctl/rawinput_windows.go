//go:build windows

package appctl

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The person's own input, told apart from the model's.
//
// Windows delivers every key and pointer event, from any device, to a
// window registered for raw input with RIDEV_INPUTSINK, whichever app
// has the front. Each event's header names the device it came from; an
// event injected with SendInput (ours, or any other program's) names
// none. So an event with a device is the person's, and the time of the
// last one says whether they are at the computer and working.
//
// Recorded per event: the time, and the window in front then (its root
// owner, so a dialog counts as its app). Never which key or where the
// pointer was: this is presence, not a key logger.
//
// GetLastInputInfo is no substitute: it counts injected input as input,
// so the model's own typing would read as the person. A low-level hook
// would also tell injected input apart, but Windows removes a hook
// silently when it is slow once, and security software treats one as a
// key logger.
//
// One sink per process: Windows keeps one raw input registration per
// device class per process, the last one made.

const (
	ridevInputSink = 0x00000100
	ridHeader      = 0x10000005
	hwndMessage    = ^uintptr(2) // (HWND)-3
)

type rawInputDevice struct {
	usagePage uint16
	usage     uint16
	flags     uint32
	target    uintptr
}

type rawInputHeader struct {
	typ    uint32
	size   uint32
	device uintptr
	wParam uintptr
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

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

// rawSink records the person's input.
type rawSink struct {
	mu     sync.Mutex
	last   time.Time
	byRoot map[uintptr]time.Time

	physical atomic.Uint64
	injected atomic.Uint64

	hwnd uintptr
	err  error
}

var (
	sinkOnce sync.Once
	theSink  *rawSink
	// sinkProc is made once: Windows keeps a callback for the life of
	// the process, and there are only so many.
	sinkProc = syscall.NewCallback(sinkWndProc)
)

// inputSink starts the process's sink on first use.
func inputSink(logf func(string, ...any)) *rawSink {
	sinkOnce.Do(func() {
		theSink = &rawSink{byRoot: map[uintptr]time.Time{}}
		theSink.err = theSink.start()
		if theSink.err != nil {
			logf("apps: the input watcher could not start: %v", theSink.err)
		}
	})
	return theSink
}

func (s *rawSink) start() error {
	ready := make(chan error, 1)
	go func() {
		// The sink's window lives on this thread, and its messages are
		// read here, for as long as the process runs.
		runtime.LockOSThread()
		inst, _, _ := procGetModuleHandleW.Call(0)
		cls, _ := windows.UTF16PtrFromString("LocalcodeAppsInputSink")
		wc := wndClassEx{proc: sinkProc, instance: inst, className: cls}
		wc.size = uint32(unsafe.Sizeof(wc))
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		hwnd, _, cerr := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, inst, 0)
		if hwnd == 0 {
			ready <- fmt.Errorf("its window: %v", cerr)
			return
		}
		s.hwnd = hwnd
		devs := []rawInputDevice{
			{usagePage: 0x01, usage: 0x06, flags: ridevInputSink, target: hwnd}, // keyboard
			{usagePage: 0x01, usage: 0x02, flags: ridevInputSink, target: hwnd}, // mouse
		}
		if r, _, rerr := procRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&devs[0])), uintptr(len(devs)), unsafe.Sizeof(devs[0])); r == 0 {
			ready <- fmt.Errorf("RegisterRawInputDevices: %v", rerr)
			return
		}
		// Touch and pen, where there are any. Registered apart, so a
		// machine without them still has the keyboard and mouse.
		for _, usage := range []uint16{0x04, 0x02, 0x05} {
			d := rawInputDevice{usagePage: 0x0D, usage: usage, flags: ridevInputSink, target: hwnd}
			procRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&d)), 1, unsafe.Sizeof(d))
		}
		ready <- nil
		var m winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	select {
	case err := <-ready:
		return err
	case <-time.After(5 * time.Second):
		return errors.New("it did not start within 5 seconds")
	}
}

func sinkWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if msg == wmInput && theSink != nil {
		var h rawInputHeader
		size := uint32(unsafe.Sizeof(h))
		r, _, _ := procGetRawInputData.Call(lParam, ridHeader, uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(h))
		if uint32(r) != ^uint32(0) && uint32(r) >= uint32(unsafe.Sizeof(h)) {
			if h.device != 0 {
				theSink.physical.Add(1)
				theSink.note(time.Now(), ancestor(foreground(), gaRootOwner))
			} else {
				theSink.injected.Add(1)
			}
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// note records physical input at t while root was in front.
func (s *rawSink) note(t time.Time, root uintptr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = t
	if root != 0 {
		s.byRoot[root] = t
	}
	// Keep the table small: what matters is the last few seconds.
	if len(s.byRoot) > 256 {
		for h, at := range s.byRoot {
			if t.Sub(at) > time.Minute {
				delete(s.byRoot, h)
			}
		}
	}
}

// lastPhysical is the time of the person's last input anywhere.
func (s *rawSink) lastPhysical() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// lastIn is the time of the person's last input while root was in front.
func (s *rawSink) lastIn(root uintptr) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byRoot[root]
}
