//go:build gui

package gui

import (
	"sync"
	"sync/atomic"
	"time"

	"localcode/internal/starthelp"
)

// windowCalls is the one way into the window from outside its own thread.
//
// webview_go's Dispatch is not safe for two callers at once: it picks a
// free slot under its lock and reads the slot's index again after letting
// the lock go (webview.go, Dispatch), so two calls at the same moment can
// post one index twice. One function then never runs and the second
// delivery calls a nil one. The start, the splash's resending, nudgeScale
// and the remote desktop host all call from goroutines of their own, so
// every call takes one lock first. Bind reads the same index the same way
// and does not take this lock. That holds because every Bind runs on the
// window's thread before anything can post: those in Launch,
// routeNewWindows and installTranslateMenu before Launch starts its first
// goroutine, and startRDP's before it publishes the token its server
// needs to be asked anything.
//
// And nothing is posted once the window's loop has ended. The window is
// destroyed after that, and a post then reads freed memory. A function
// posted before the end and run after it, which the window's destructor
// does with what is still queued, does nothing either: on Windows it would
// call into a webview the destructor has already released.
type windowCalls struct {
	post func(func())

	mu   sync.Mutex // one post at a time, and end after any in flight
	gone atomic.Bool
}

func (c *windowCalls) dispatch(f func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gone.Load() {
		return
	}
	// Read again where it runs, without the lock: on the window's thread,
	// after end, the window is on its way out.
	c.post(func() {
		if !c.gone.Load() {
			f()
		}
	})
}

// end is called when the window's loop has returned, before the window is
// destroyed.
func (c *windowCalls) end() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gone.Store(true)
}

// splashState is what the start has told the splash, kept here as well as
// sent, so it can be sent again.
//
// A call into the page does nothing when it runs before the page's own
// script has. WebView2 runs a script sent after a navigation has started
// in the new document around the time of its ContentLoading event, before
// the page's scripts (ICoreWebView2::ExecuteScript), and one sent before
// that in the page being replaced. With a new WebView2 data folder the
// first splash was still white 4 seconds after the window opened (on a
// GitHub Windows runner), and a start that fails at once sends everything
// it has to say in that time. Sent again every splashResend, the page shows
// the step it is on within that time of loading.
//
// A failure is not sent this way: it is a page of its own (failedHTML).
// fail and over set final before anything else is posted, and send reads
// it on the window's thread, so a resend posted before either does nothing
// once it runs.
type splashState struct {
	dispatch func(func()) // windowCalls.dispatch
	eval     func(string) // w.Eval, on the window's thread
	navigate func(string) // w.Navigate, on the window's thread

	mu      sync.Mutex
	status  string
	version string
	final   bool
	// folder is the folder the failure on screen offers to open.
	folder string
}

// step is the start's progress: what it is doing now.
func (s *splashState) step(msg string) {
	s.mu.Lock()
	s.status = msg
	s.mu.Unlock()
	s.dispatch(s.send)
}

// setVersion is the version about to serve, once a handoff knows it.
func (s *splashState) setVersion(v string) {
	if v == "" {
		return
	}
	s.mu.Lock()
	s.version = "v" + v
	s.mu.Unlock()
	s.dispatch(s.send)
}

// resend tells the splash again what it already should be saying.
func (s *splashState) resend() { s.dispatch(s.send) }

// send runs on the window's thread.
func (s *splashState) send() {
	s.mu.Lock()
	status, version, final := s.status, s.version, s.final
	s.mu.Unlock()
	if final {
		return
	}
	if version != "" {
		s.eval(jsCall("lcVersion", version))
	}
	if status != "" {
		s.eval(jsCall("lcStatus", status))
	}
}

// fail shows why the start failed, on a page of its own, with the version
// a handoff had shown, and what to do about it when help is not nil.
func (s *splashState) fail(reason string, help *starthelp.Help) {
	s.mu.Lock()
	s.final = true
	version := s.version
	s.folder = ""
	if help != nil {
		s.folder = help.Folder
	}
	s.mu.Unlock()
	page := dataURL(failedHTML(reason, version, help))
	s.dispatch(func() { s.navigate(page) })
}

// again is the splash back for another start, after a failure.
func (s *splashState) again() {
	s.mu.Lock()
	s.final = false
	s.status = ""
	s.folder = ""
	version := s.version
	s.mu.Unlock()
	page := dataURL(splashDoc("starting", version, false, nil))
	s.dispatch(func() { s.navigate(page) })
}

// folderToOpen is the folder the failure on screen offers to open.
func (s *splashState) folderToOpen() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.folder
}

// over is a start that has succeeded: the window is about to leave the
// splash for the Web UI, and nothing more is sent to it.
func (s *splashState) over() {
	s.mu.Lock()
	s.final = true
	s.mu.Unlock()
}

// keepTelling resends every period until stop is closed.
func (s *splashState) keepTelling(every time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.resend()
		}
	}
}
