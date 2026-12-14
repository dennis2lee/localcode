//go:build windows

package appctl

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Windows backend: the window list, connecting, and what is known of
// the person at the computer.

// allowElevatedForTest lets the end-to-end test run on a CI runner, whose
// processes run as administrator; a person's daemon never sets it. It
// lifts only what an administrator's level would be refused for (see
// hostState).
var allowElevatedForTest atomic.Bool

type backend struct {
	secret []byte
	logf   func(string, ...any)
	sink   *rawSink
	ownPID uint32
	ownExe string // lower-case image path of this program

	mu   sync.Mutex
	live map[*target]struct{}

	// inputLock is the daemon-wide input lock: one app acts at a time,
	// so two connections never interleave keys in whichever is in front.
	// It is taken on the worker that sends the input, not by the caller:
	// a job the watchdog gave up on still holds it until it ends, so the
	// next action cannot type beside it.
	inputLock chan struct{}

	ownIL   uint32
	ownILOK bool

	namesMu sync.Mutex
	names   []string
	namesAt time.Time
}

// New returns the Windows backend. Its input watcher starts here, so the
// person's presence is known from the start.
func New(opts Options) Backend {
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	secret := append([]byte(nil), opts.Secret...)
	if len(secret) == 0 {
		// A backend without a secret still signs its tokens, with one
		// nobody else knows.
		secret = make([]byte, 32)
		_, _ = rand.Read(secret)
	}
	b := &backend{
		secret: secret,
		logf:   logf,
		ownPID: windows.GetCurrentProcessId(),
		ownExe: ownImagePath(),
		live:   map[*target]struct{}{},

		inputLock: make(chan struct{}, 1),
	}
	b.ownIL, b.ownILOK = ownIntegrity()
	b.sink = inputSink(logf)
	return b
}

func (b *backend) Available() (bool, string) {
	h := hostState(allowElevatedForTest.Load())
	if b.sink.err != nil {
		h.SinkErr = b.sink.err.Error()
	}
	if why := AvailabilityReason(h); why != "" {
		return false, why
	}
	return true, ""
}

func (b *backend) available() error {
	if ok, why := b.Available(); !ok {
		return fmt.Errorf("%w: %s", ErrUnavailable, why)
	}
	return nil
}

// facts is one window measured.
type facts struct {
	hwnd    uintptr
	pid     uint32
	created uint64
	class   string
	title   string
	path    string
	exe     string
	// appPID and appCreated are the process of a Store app inside an
	// ApplicationFrameWindow and its start; pid and created otherwise.
	appPID     uint32
	appCreated uint64
	minimized  bool
	flags      WindowFlags
}

func (f facts) refused() string { return RefuseReason(f.exe, f.class, f.flags) }

// measure reads a window's facts and its refusal flags now.
func (b *backend) measure(hwnd uintptr) (facts, bool) {
	if !isWindow(hwnd) {
		return facts{}, false
	}
	f := facts{hwnd: hwnd, class: className(hwnd), title: windowText(hwnd), minimized: isIconic(hwnd)}
	f.pid, _ = windowPID(hwnd)
	f.appPID = f.pid
	p, ok := processInfo(f.pid)
	if !ok {
		// The process is gone, or will not even say its name.
		f.flags |= FlagNoPath | FlagTokenUnreadable
		return f, true
	}
	f.created = p.created
	f.appCreated = p.created
	f.path, f.exe = p.path, p.exe
	if strings.EqualFold(f.class, "ApplicationFrameWindow") {
		// A Store app draws in a CoreWindow of its own process inside
		// the frame host's window; the app is that process.
		if app, ok := storeApp(hwnd, f.pid); ok {
			f.appPID, f.appCreated = app, 0
			if ap, ok := processInfo(app); ok {
				f.appCreated = ap.created
				f.path, f.exe = ap.path, ap.exe
				p.integrity, p.tokenOK = ap.integrity, ap.tokenOK
			} else {
				// An app that will not even be opened to be named runs
				// as someone else or above localcode; it is not the
				// frame host it sits in.
				p.tokenOK = false
			}
		} else {
			f.flags |= FlagUnresolvedApp
		}
	}
	if f.pid == b.ownPID || f.appPID == b.ownPID || (b.ownExe != "" && strings.EqualFold(f.path, b.ownExe)) {
		f.flags |= FlagOwn
	}
	if !isVisible(hwnd) {
		f.flags |= FlagInvisible
	}
	if isCloaked(hwnd) {
		f.flags |= FlagCloaked
	}
	if f.path == "" {
		f.flags |= FlagNoPath
	}
	switch {
	case !p.tokenOK:
		f.flags |= FlagTokenUnreadable
	case !b.ownILOK || p.integrity > b.ownIL:
		f.flags |= FlagHigherIntegrity
	}
	return f, true
}

var (
	enumMu    sync.Mutex
	enumFound []uintptr
	enumProc  = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		enumFound = append(enumFound, hwnd)
		return 1
	})
	childMu    sync.Mutex
	childFound []uintptr
	childProc  = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		childFound = append(childFound, hwnd)
		return 1
	})
)

func topWindows() []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumFound = nil
	procEnumWindows.Call(enumProc, 0)
	out := enumFound
	enumFound = nil
	return out
}

func childWindows(parent uintptr) []uintptr {
	childMu.Lock()
	defer childMu.Unlock()
	childFound = nil
	procEnumChildWindows.Call(parent, childProc, 0)
	out := childFound
	childFound = nil
	return out
}

// storeApp is the process of the Store app a frame window hosts.
func storeApp(frame uintptr, framePID uint32) (uint32, bool) {
	for _, c := range childWindows(frame) {
		if className(c) != "Windows.UI.Core.CoreWindow" {
			continue
		}
		if pid, _ := windowPID(c); pid != 0 && pid != framePID {
			return pid, true
		}
	}
	return 0, false
}

// supported: Windows has a backend.
const supported = true

func (b *backend) window(f facts) Window {
	w := Window{
		Token:     SignToken(b.secret, WindowID{Handle: uint64(f.hwnd), PID: f.pid, Created: f.created}),
		Handle:    uint64(f.hwnd),
		PID:       f.pid,
		Exe:       f.exe,
		Path:      f.path,
		Title:     CleanTitle(f.title),
		Class:     f.class,
		Minimized: f.minimized,
		Refused:   f.refused(),
		Browser:   IsBrowserImage(f.exe),
		AskEach:   AsksEach(f.exe),
	}
	if w.Refused == "" {
		w.Warn = WarnText(f.exe)
	}
	return w
}

// Windows lists the windows a person can pick: visible, on this desktop,
// with a title, and not owned by another window (an app's dialogs are
// reached through the app). Refused windows are listed with the reason.
func (b *backend) Windows(ctx context.Context) ([]Window, error) {
	if err := b.available(); err != nil {
		return nil, err
	}
	return onShared(b.logf, func(w *worker) ([]Window, error) {
		var out []Window
		for _, h := range topWindows() {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			w.alive()
			if !isVisible(h) || isCloaked(h) || ancestor(h, gaRootOwner) != h {
				continue
			}
			if r, ok := frameBounds(h); !ok || r.w() <= 1 || r.h() <= 1 {
				continue
			}
			f, ok := b.measure(h)
			if !ok || strings.TrimSpace(f.title) == "" {
				continue
			}
			out = append(out, b.window(f))
		}
		return out, nil
	})
}

// Attach connects the window a token names, after checking it is still
// that window (the same handle, process and process start) and still
// allowed.
func (b *backend) Attach(ctx context.Context, token string) (Target, error) {
	if err := b.available(); err != nil {
		return nil, err
	}
	id, err := ParseToken(b.secret, token)
	if err != nil {
		return nil, err
	}
	f, err := onShared(b.logf, func(*worker) (facts, error) {
		f, ok := b.measure(uintptr(id.Handle))
		if !ok || f.pid != id.PID || f.created != id.Created {
			return facts{}, fmt.Errorf("%w: the window closed", ErrGone)
		}
		return f, nil
	})
	if err != nil {
		return nil, err
	}
	if why := f.refused(); why != "" {
		return nil, fmt.Errorf("%w: %s", ErrRefused, why)
	}
	t := &target{
		b:          b,
		hwnd:       f.hwnd,
		pid:        f.pid,
		appPID:     f.appPID,
		appCreated: f.appCreated,
		created:    f.created,
		class:      f.class,
		exe:        f.exe,
		path:       f.path,
		browser:    IsBrowserImage(f.exe),
		chromium:   isChromiumClass(f.class),
	}
	t.w = startWorker("app "+f.exe, b.logf)
	b.mu.Lock()
	b.live[t] = struct{}{}
	b.mu.Unlock()
	return t, nil
}

func (b *backend) forget(t *target) {
	b.mu.Lock()
	delete(b.live, t)
	b.mu.Unlock()
}

// Presence is the person's last physical input, anywhere and in each
// connected window.
func (b *backend) Presence() Presence {
	p := Presence{LastInput: b.sink.lastPhysical(), LastInputIn: map[uint64]time.Time{}}
	b.mu.Lock()
	defer b.mu.Unlock()
	for t := range b.live {
		if at := b.sink.lastIn(t.hwnd); !at.IsZero() {
			p.LastInputIn[uint64(t.hwnd)] = at
		}
	}
	return p
}

// localNames are this machine's names, refused as a browser's host: its
// host name, short and full.
func (b *backend) localNames() []string {
	b.namesMu.Lock()
	defer b.namesMu.Unlock()
	if time.Since(b.namesAt) < time.Minute && b.names != nil {
		return b.names
	}
	var names []string
	if h, err := os.Hostname(); err == nil && h != "" {
		names = append(names, h)
		if short, _, ok := strings.Cut(h, "."); ok {
			names = append(names, short)
		}
	}
	if n := computerName(computerNameDNSFullyQualified); n != "" {
		names = append(names, n)
	}
	if n := computerName(computerNameNetBIOS); n != "" {
		names = append(names, n)
	}
	// And its addresses: a page this computer serves on any of them can
	// be another localcode's, or another local service's, signed in as
	// the person.
	for _, a := range LocalAddresses() {
		names = append(names, a.String())
	}
	b.names, b.namesAt = names, time.Now()
	return names
}

const (
	computerNameNetBIOS           = 0
	computerNameDNSFullyQualified = 3
)

var procGetComputerNameExW = kernel32.NewProc("GetComputerNameExW")

func computerName(kind uintptr) string {
	var buf [256]uint16
	n := uint32(len(buf))
	if r, _, _ := procGetComputerNameExW.Call(kind, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
