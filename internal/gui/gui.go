//go:build gui

// Package gui opens a native desktop window rendering the same Web UI the
// daemon already serves, so localcode can be a single double-clickable app
// instead of "start a server, then open a browser".
//
// It is behind the "gui" build tag on purpose. The window is a native OS
// webview (WKWebView on macOS, WebView2 on Windows) reached through CGo,
// which the default pure-Go builds — the ones the release pipeline
// cross-compiles from one machine — deliberately leave out. Only a build
// made with `-tags gui`, on the target OS itself, links it. See stub.go
// for what a non-gui build gets instead.
package gui

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	webview "github.com/webview/webview_go"
)

// Launch opens the window first and does the slow work behind it.
//
// start is called on its own goroutine once the window is up and its
// address is bound: listen when it is set (window_listen or --listen),
// else a loopback port of the window's own. It reports what it is doing
// through the progress func it is given — each call replaces the splash
// screen's status line — and returns the handler to show when it is
// finished. Only then is the window pointed at it, and its own port
// remembered.
//
// The order is the point. Building a daemon means reading config,
// opening providers, loading every session from disk and handshaking
// with each configured MCP server, which together can run to several
// seconds. Doing that before creating the window meant several seconds
// in which the app had produced nothing at all — no window, no error,
// nothing to distinguish "working" from "failed to start". The obvious
// response is to launch it again, and then two are starting.
//
// setVersion writes the version onto the splash, which starts without
// one. The window used to show its own to begin with, and its own is the
// wrong answer whenever it is not what will serve: after a startup
// handoff the daemon about to serve is a different build, so the label
// everybody reads to see whether the update took named the copy being
// replaced. Nothing is shown until a handoff knows what is coming up,
// which is the only moment a number there means anything.
//
// reload is handed to start as well, for later: after a handoff the
// daemon behind the window is a newer version and the page it is showing
// is the old one's, and the only way to the new interface is to load it
// again. It is safe to call at any time after the page is up.
//
// Blocks until the window is closed. If start fails, the error is shown
// in the window (this binary has no console to print it to) and returned
// once the user closes it.
func Launch(title, listen string, start func(progress func(string), setVersion func(string), reload func()) (http.Handler, error)) error {
	w := webview.New(false)
	defer w.Destroy()
	w.SetTitle(title)
	// A link asking for a window of its own opens in the system's default
	// browser, not in a popup of this window's runtime. See newwindow.go.
	routeNewWindows(w)
	// The right-click menu's Translate item, on Windows and macOS: see
	// translatemenu.go and translatemenu_darwin.go.
	installTranslateMenu(w)
	setWindowIcon(uintptr(w.Window()))
	hideTitleBar(uintptr(w.Window()))
	// The Edit menu the macOS window needs for Cmd+C and Cmd+V. A no-op
	// everywhere else, which is where the editing bindings already exist.
	installEditMenu()

	// Where the OS frame has been taken away, the page draws the buttons
	// that went with it and works them through here. Bound before the
	// first navigation, and re-injected by webview on every document
	// after it, which is also how the page knows to draw them at all: it
	// checks whether this function exists.
	if cmd := windowControls(uintptr(w.Window())); cmd != nil {
		w.Bind("lcWindowCommand", cmd)
	}
	// Every page this window loads knows it is in the desktop window, which
	// is the one place the Web UI draws the browser panel: the browser is
	// a GUI feature, shown beside the conversation it works for. Not
	// lcWindowCommand, which a window that keeps its OS frame never binds.
	w.Init("window.lcGUI = true;")
	// The remote desktop panel's connections, Windows' own client hosted
	// in this window, and the page's binding that places one over the
	// panel. Windows only; nothing elsewhere. See rdp_windows.go.
	startRDP(w)
	// The system clipboard for the terminal panels, for the window's own
	// pages only: see clipboard.go.
	clipToken := newClipboardToken()
	if clipboardAvailable {
		w.Bind("lcClipboardRead", func(token string) (string, error) {
			if !clipboardAllowed(clipToken, token) {
				return "", errors.New("refused")
			}
			return clipboardRead()
		})
		w.Bind("lcClipboardWrite", func(token, text string) error {
			if !clipboardAllowed(clipToken, token) {
				return errors.New("refused")
			}
			return clipboardWrite(text)
		})
	}
	// The splash, after every Bind and Init above: it draws the window's
	// buttons only where lcWindowCommand is bound, and it can only see a
	// binding made before it loads.
	w.Navigate(dataURL(splashHTML()))

	// Written by the start goroutine, read after Run returns — the window
	// closing is what synchronizes them, since Run does not return until
	// the message loop is finished with the goroutine's last Dispatch.
	var startErr error

	// What the splash says, kept here as well as sent to it, and sent
	// again every splashResend until the start is over.
	//
	// A call into the page is lost when it lands before the page's own
	// script has run: WebView2 runs a script sent during a navigation
	// before the new page's scripts, and one sent before the navigation
	// starts in the blank page it replaces. The first splash of a new
	// install was still white 4 seconds after the window opened (Windows
	// runner), and a start that fails at once sends everything it has to
	// say in that time: a person on Windows saw "starting" and nothing
	// after it. Sent again, the page shows the step it is on within
	// splashResend of loading. A failure is not sent this way: it is a
	// page of its own (failedHTML), and splashFinal stops the resending
	// before it is shown, so a step sent late cannot write over it.
	launched := time.Now()
	var (
		splashMu      sync.Mutex
		splashStatus  string
		splashVersion string
		splashFinal   bool
	)
	// toWindow is Dispatch for the goroutines below, and does nothing once
	// the window's loop has ended. The window is destroyed after that, and
	// a Dispatch to it reaches freed memory; the start, and the resending,
	// can outlive a window closed in the middle of them.
	var (
		windowMu   sync.Mutex
		windowGone bool
	)
	toWindow := func(f func()) {
		windowMu.Lock()
		defer windowMu.Unlock()
		if !windowGone {
			w.Dispatch(f)
		}
	}
	sendSplash := func() {
		splashMu.Lock()
		status, ver, final := splashStatus, splashVersion, splashFinal
		splashMu.Unlock()
		if final {
			return
		}
		if ver != "" {
			w.Eval(jsCall("lcVersion", ver))
		}
		if status != "" {
			w.Eval(jsCall("lcStatus", status))
		}
	}
	startDone := make(chan struct{})
	go func() {
		t := time.NewTicker(splashResend)
		defer t.Stop()
		for {
			select {
			case <-startDone:
				return
			case <-t.C:
				toWindow(sendSplash)
			}
		}
	}()
	// showFailure shows why the start failed, on a page of its own.
	showFailure := func(err error) {
		startLog("start: failed after %d ms: %v", time.Since(launched).Milliseconds(), err)
		splashMu.Lock()
		splashFinal = true
		ver := splashVersion
		splashMu.Unlock()
		page := dataURL(failedHTML(err.Error(), ver))
		toWindow(func() { w.Navigate(page) })
	}

	go func() {
		defer close(startDone)
		progress := func(msg string) {
			startLog("start: %s (%d ms)", msg, time.Since(launched).Milliseconds())
			splashMu.Lock()
			splashStatus = msg
			splashMu.Unlock()
			toWindow(sendSplash)
		}
		setVersion := func(v string) {
			if v == "" {
				return
			}
			splashMu.Lock()
			splashVersion = "v" + v
			splashMu.Unlock()
			toWindow(sendSplash)
		}
		reload := func() {
			toWindow(func() { w.Eval("location.reload()") })
		}
		// With no address set: the port the window last used, then any
		// free one.
		//
		// Port 0 alone was the whole of this, and it made every launch a
		// different origin. Browser storage is partitioned by origin
		// including the port, so everything the page remembers for itself
		// — the zoom somebody set with ctrl+wheel, the widths they
		// dragged the panels to — came back empty every time the window
		// was closed and opened, which reads as the settings not being
		// saved at all.
		//
		// Remembered rather than fixed: a fixed 4096 would collide with a
		// separately running daemon, and this falls back to 0 whenever
		// the remembered one is taken, so a collision costs a preference
		// rather than a window that will not open. Loopback only either
		// way, so nothing is exposed off the machine.
		//
		// It no longer costs a preference either. The remembered port is
		// lost for good whenever another program has it, the system has
		// reserved it, or a second window is open, and each of those was
		// measured to bring the settings back at their defaults. The page
		// now keeps them in a file as well (internal/daemon/windowstate.go),
		// so this is only what keeps the address the same when it can be.
		//
		// Bound before the daemon starts, not after: an address somebody
		// set is often taken (a localcode --headless already on it), and a
		// daemon started first would run behind the error screen, beside
		// the one on the port and over the same ~/.localcode, with any
		// successor a startup update had spawned for it.
		lns, origin, remember, lerr := bindWindow(listen)
		if lerr != nil {
			startErr = lerr
			showFailure(lerr)
			return
		}
		handler, err := start(progress, setVersion, reload)
		if err != nil {
			closeListeners(lns)
			startErr = err
			// Left on screen rather than exiting: a window that appears
			// and vanishes is indistinguishable from a crash, and the
			// message is the only copy of the reason this build produces.
			showFailure(err)
			return
		}
		remember()
		splashMu.Lock()
		splashFinal = true
		splashMu.Unlock()
		startLog("start: serving after %d ms", time.Since(launched).Milliseconds())
		for _, ln := range lns {
			go func() { _ = http.Serve(ln, handler) }()
		}
		toWindow(func() {
			if clipboardAvailable {
				w.Init(clipboardInit(origin, clipToken))
			}
			w.Navigate(origin)
		})
	}()

	// The window size is applied from inside the message loop, not before
	// Run(), and that ordering is the fix for a Windows startup bug: the
	// window opened with everything drawn far too large, and stayed that
	// way until the user resized it by hand, at which point it snapped to
	// the right size.
	//
	// The cause is that WebView2 latches a rasterization scale when its
	// controller is created — which webview_go does inside New(), while the
	// window is still at its built-in 640x480 default — and the library
	// never calls put_RasterizationScale or enables monitor-scale
	// detection. On a laptop running at 150% or 200% display scaling the
	// latched scale is wrong, and the only thing that makes WebView2
	// recompute it is a WM_SIZE reaching the widget. Calling SetSize before
	// Run() does resize the window, but it happens before the loop is
	// pumping, so the resulting re-layout uses the stale scale; the first
	// manual drag is what finally corrects it.
	//
	// Dispatch runs this on the UI thread once the loop is live, so the
	// 640x480 -> 1100x800 change is a real resize that WebView2 sees and
	// responds to. Not a no-op guard: the size genuinely differs from the
	// default, which is why it must NOT also be set before Run() — with
	// both, the dispatched call would be a same-size SetWindowPos and
	// might not produce a WM_SIZE at all.
	//
	// macOS is unaffected (WKWebView takes its backing scale from the
	// screen), and the dispatched resize is harmless there.
	w.Dispatch(func() {
		w.SetSize(winW, winH, webview.HintNone)
	})
	nudgeScale(w)

	w.Run() // blocks until the window is closed
	windowMu.Lock()
	windowGone = true
	windowMu.Unlock()
	return startErr
}

const (
	winW = 1100
	winH = 800
)

// splashResend is how often the splash is told again what it says: the
// longest a step can go unshown after the splash has loaded.
const splashResend = 500 * time.Millisecond

// windowPortFile is where the last port is kept: beside the config, not
// in it, because it is a fact about this machine's last run rather than
// anything somebody chose.
func windowPortFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".localcode", "window-port")
}

// loopbackBesideWildcard says whether this system lets a socket bind
// 127.0.0.1 on a port a wildcard socket holds. Measured on CI runners
// (2026-12-10): macOS and Windows yes, Linux no, in one process and
// across two.
const loopbackBesideWildcard = runtime.GOOS != "linux"

func closeListeners(lns []net.Listener) {
	for _, ln := range lns {
		ln.Close()
	}
}

// bindWindow binds where the window serves and says where it loads its
// page from. remember writes down the port, to be called once the
// daemon has started: a window whose start fails, while another window
// has the remembered port, would otherwise replace it with one nobody
// serves on. Only the loopback port it picked itself is remembered: an
// address somebody set is in their config already, and writing it down
// would bring it back as the loopback port after they took it out.
func bindWindow(listen string) (lns []net.Listener, origin string, remember func(), err error) {
	lns, err = listenWindow(listen)
	if err != nil {
		return nil, "", nil, err
	}
	bound := lns[0].Addr().String()
	remember = func() {}
	if listen == "" {
		remember = func() { rememberPort(bound) }
	}
	return lns, windowOrigin(bound), remember, nil
}

// listenWindow binds where the window serves: listen when it is set,
// else the remembered loopback port. An address somebody set is not
// replaced by another when it cannot be bound: the devices meant to
// reach it would find nothing there while the window looked fine.
//
// A wildcard address (0.0.0.0, ::, or no host) is bound on 127.0.0.1 as
// well, the same port, which is where the window loads its page
// (windowOrigin). On macOS and Windows a wildcard bind does not keep
// another program off 127.0.0.1 on the same port, and the more specific
// bind is the one that gets this computer's connections: measured on
// macOS, a terminal localcode on its default 127.0.0.1:4096 bound beside
// a window on 0.0.0.0:4096, and the window would have reloaded into that
// daemon. Held here, that bind fails, and the terminal attaches or moves
// to another port as it does for any daemon in its way. Already held by
// another program, the window's page would be that program's, so the
// window does not start.
//
// Linux refuses 127.0.0.1 on a port a wildcard socket holds, to this
// process as to any other, and refuses the wildcard when 127.0.0.1 is
// held, so there the wildcard bind is the whole of it.
func listenWindow(listen string) ([]net.Listener, error) {
	if listen == "" {
		ln, err := listenRemembered()
		if err != nil {
			return nil, fmt.Errorf("bind loopback port: %w", err)
		}
		return []net.Listener{ln}, nil
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", listen, err)
	}
	// The address bound, not the one written: "0:4096", or a name that
	// resolves to 0.0.0.0, is a wildcard too.
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	if ip := net.ParseIP(host); !loopbackBesideWildcard || ip == nil || !ip.IsUnspecified() {
		return []net.Listener{ln}, nil
	}
	lo, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		ln.Close()
		return nil, fmt.Errorf("listen on %s: the window loads its page from 127.0.0.1:%s, and another program has it: %w", listen, port, err)
	}
	return []net.Listener{lo, ln}, nil
}

// windowOrigin is the address the window loads its page from, given the
// one it is bound to. A wildcard bind (0.0.0.0, ::, or no host) is
// reached on 127.0.0.1, which every wildcard socket also answers; an
// address of one interface is reached on that address, which is the
// only one it answers.
func windowOrigin(bound string) string {
	host, port, err := net.SplitHostPort(bound)
	if err != nil {
		return "http://" + bound
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	// As the page's location.origin says it, which clipboardInit compares
	// with: no :80, and an IPv6 zone escaped as %25.
	hostport := net.JoinHostPort(host, port)
	if port == "80" {
		hostport = strings.TrimSuffix(hostport, ":80")
	}
	return (&url.URL{Scheme: "http", Host: hostport}).String()
}

// listenRemembered binds the port the window used last, or any free one.
func listenRemembered() (net.Listener, error) {
	if path := windowPortFile(); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			if port, perr := strconv.Atoi(strings.TrimSpace(string(data))); perr == nil && port > 0 && port < 65536 {
				if ln, lerr := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); lerr == nil {
					return ln, nil
				}
			}
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

// rememberPort writes down what the window ended up on, best effort: a
// port that cannot be written down costs a preference, not a window.
func rememberPort(addr string) {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return
	}
	path := windowPortFile()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(path, []byte(port), 0o644)
}

// nudgeScale re-sends WM_SIZE to the window a couple of times after the
// message loop has started.
//
// The dispatched SetSize above was supposed to be enough, and on some
// machines it is, but it is a race we do not control: the callback runs on
// the first turn of the loop, which can still be ahead of WebView2
// finishing its own asynchronous controller setup. Lose that race and the
// resize lands on a widget that is not yet listening, the stale scale
// survives, and the window opens with everything drawn far too large —
// exactly the bug the dispatch was added to fix, just less often. The user
// then drags the window border, WebView2 finally sees a WM_SIZE, and the
// text snaps to the right size.
//
// So instead of assuming a single well-timed resize, send more of them,
// spread out past any plausible initialization. Each one is a real size
// change (one pixel taller, then back) because a same-size SetWindowPos
// can be optimized into producing no WM_SIZE at all, which is the failure
// mode this is working around in the first place. The one-pixel bounce is
// not visible; a window that renders at 150% scale is.
//
// A cleaner fix is to call put_RasterizationScale on the WebView2
// controller, but webview_go does not expose the controller, so it is not
// reachable from here without forking the binding.
//
// Windows only: WKWebView takes its backing scale from the screen and has
// never shown this, and there is no reason to make a mac window twitch.
func nudgeScale(w webview.WebView) {
	if runtime.GOOS != "windows" {
		return
	}
	go func() {
		for _, d := range []time.Duration{300 * time.Millisecond, 1500 * time.Millisecond} {
			time.Sleep(d)
			w.Dispatch(func() {
				w.SetSize(winW, winH+1, webview.HintNone)
				w.SetSize(winW, winH, webview.HintNone)
			})
		}
	}()
}

// Unavailable reports why this build cannot open a window. It returns the
// empty string here because a build with the "gui" tag has desktop window
// support and nothing to explain.
func Unavailable() string { return "" }

// Available reports whether this build can open a window.
func Available() bool { return true }
