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
	"context"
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

	"localcode/internal/dialog"
	"localcode/internal/starthelp"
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
//
// prepare runs before each start and gives the address to serve on (""
// for the window's own choice): it is where the caller reads what the
// config says about where to start, so that a start after Try again reads
// it again as a new start would.
func Launch(title string, prepare func() (string, error), start func(progress func(string), setVersion func(string), reload func()) (http.Handler, error)) error {
	// The start of the window, which the start's lines in gui-frame.log
	// count from: before WebView2 is made, which on a new install is most
	// of the wait.
	launched := time.Now()
	w := webview.New(false)
	if madeNothing(w) {
		// No window to run, and nothing has started yet.
		startLog("window: %v, after %d ms", errNoWindow, time.Since(launched).Milliseconds())
		return errNoWindow
	}
	defer w.Destroy()
	// Every call into the window from another goroutine: see windowCalls.
	calls := &windowCalls{post: w.Dispatch}
	// What the splash says, sent again until the start is over: see
	// splashState.
	splash := &splashState{dispatch: calls.dispatch, eval: w.Eval, navigate: w.Navigate}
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
	startRDP(w, calls.dispatch)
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
	// What a failure's help offers (starthelp): starting again in this
	// window, and opening the folder the config file is in. Both return at
	// once: a bound function runs on the window's thread, and opening a
	// folder waits on Explorer or Finder.
	retry := make(chan struct{}, 1)
	w.Bind("lcStartAgain", func() {
		select {
		case retry <- struct{}{}:
		default:
		}
	})
	w.Bind("lcOpenFolder", func() {
		if dir := splash.folderToOpen(); dir != "" {
			go openFolder(dir)
		}
	})
	// The splash, after every Bind and Init above: it draws the window's
	// buttons only where lcWindowCommand is bound, and it can only see a
	// binding made before it loads.
	w.Navigate(dataURL(splashHTML()))

	// The last start's error, read after Run returns. Under a lock: with
	// Try again, a start can still be running when the window is closed.
	var startMu sync.Mutex
	var startErr error
	setStartErr := func(err error) {
		startMu.Lock()
		startErr = err
		startMu.Unlock()
	}
	// Closed once the window has: a failure waiting for Try again stops
	// waiting.
	ended := make(chan struct{})

	startDone := make(chan struct{})
	go splash.keepTelling(splashResend, startDone)
	// failed shows why the start failed, on a page of its own, and says
	// whether to wait for Try again.
	failed := func(err error) bool {
		setStartErr(err)
		startLog("start: failed after %d ms: %v", time.Since(launched).Milliseconds(), err)
		help, ok := starthelp.Of(err)
		if !ok {
			splash.fail(err.Error(), nil)
			return false
		}
		splash.fail(err.Error(), &help)
		return help.Retry
	}
	again := func() {
		// A window closed during this attempt is a start that did not
		// end, as it was before the first failure: not that failure.
		setStartErr(nil)
		startLog("start: again after %d ms", time.Since(launched).Milliseconds())
		splash.again()
	}

	go func() {
		defer close(startDone)
		progress := func(msg string) {
			startLog("start: %s (%d ms)", msg, time.Since(launched).Milliseconds())
			splash.step(msg)
		}
		setVersion := splash.setVersion
		reload := func() {
			calls.dispatch(func() { w.Eval("location.reload()") })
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
		attempt := func() error {
			listen, err := prepare()
			if err != nil {
				return err
			}
			lns, origin, remember, err := bindWindow(listen)
			if err != nil {
				return err
			}
			handler, err := start(progress, setVersion, reload)
			if err != nil {
				closeListeners(lns)
				return err
			}
			setStartErr(nil)
			remember()
			splash.over()
			startLog("start: serving after %d ms", time.Since(launched).Milliseconds())
			for _, ln := range lns {
				go func() { _ = http.Serve(ln, handler) }()
			}
			calls.dispatch(func() {
				if clipboardAvailable {
					w.Init(clipboardInit(origin, clipToken))
				}
				w.Navigate(origin)
			})
			return nil
		}
		// A failure is left on screen rather than exiting: a window that
		// appears and vanishes is indistinguishable from a crash, and the
		// message is the only copy of the reason this build produces.
		startLoop(attempt, failed, again, retry, ended)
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
	calls.dispatch(func() {
		w.SetSize(winW, winH, webview.HintNone)
	})
	nudgeScale(w, calls.dispatch)

	w.Run() // blocks until the window is closed
	calls.end()
	close(ended)
	startMu.Lock()
	defer startMu.Unlock()
	return startErr
}

// startLoop runs attempt until it succeeds, or fails where failed says not
// to wait, or the window ends while it waits. After a failure it waits for
// Try again (retry), and runs again before the next attempt. A press left
// over from before the failure is dropped first, so it cannot start an
// attempt nobody asked for.
func startLoop(attempt func() error, failed func(error) bool, again func(), retry <-chan struct{}, ended <-chan struct{}) {
	for {
		err := attempt()
		if err == nil {
			return
		}
		select {
		case <-retry:
		default:
		}
		if !failed(err) {
			return
		}
		select {
		case <-retry:
			// A press and the window's end at once: the end wins.
			select {
			case <-ended:
				return
			default:
			}
			again()
		case <-ended:
			return
		}
	}
}

// openFolder opens dir in Explorer or Finder, making it first: the folder
// a config file is to be written in may not be there yet.
func openFolder(dir string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		startLog("open folder: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := revealFolder(ctx, dir); err != nil {
		startLog("open folder: %v", err)
	}
}

// revealFolder is dialog.RevealDirectory, behind a variable so a test can
// see what openFolder hands it without a window opening.
var revealFolder = dialog.RevealDirectory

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
func nudgeScale(w webview.WebView, dispatch func(func())) {
	if runtime.GOOS != "windows" {
		return
	}
	go func() {
		for _, d := range []time.Duration{300 * time.Millisecond, 1500 * time.Millisecond} {
			time.Sleep(d)
			dispatch(func() {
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
