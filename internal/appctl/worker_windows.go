//go:build windows

package appctl

import (
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

// Every call into another application runs on a worker: one OS thread,
// locked, in COM's multithreaded apartment, per-monitor DPI aware.
//
// One worker per connected window, because a UI Automation call into an
// app whose UI thread is stuck blocks until the app answers or the
// transaction timeout, and a stuck app must not hold up the others.
// Multithreaded apartment, because UI Automation's client objects are
// free-threaded there and nothing on the thread pumps messages; the
// desktop window's own thread is a single-threaded apartment that must
// never wait on another app. Per-monitor DPI aware, because the daemon's
// process is not (it has no manifest saying so), and on a thread that is
// not every coordinate Windows hands over or takes (window rectangles,
// UI Automation's bounding rectangles, the cursor) is scaled for a
// display at 96 DPI and lands in the wrong place on any other.
//
// A watchdog marks a worker stuck when its job shows no progress for
// watchdogAfter. The worker is abandoned: the next call starts a new one
// with its own COM objects, and the old thread, if its call ever
// returns, releases what it held and ends. COM objects are only ever
// released on the thread that made them, and never from a finalizer.

// watchdogAfter is how long a job may go without progress. UI
// Automation's own timeouts (2 s to connect, 5 s for a call) end a
// single call before it.
const watchdogAfter = 8 * time.Second

// errStuck is a worker abandoned by the watchdog.
var errStuck = fmt.Errorf("%w: the app did not answer for %v", ErrNotResponding, watchdogAfter)

type worker struct {
	name string
	logf func(string, ...any)
	jobs chan *job
	// beat is the time of the last sign of progress, in Unix nanoseconds.
	beat atomic.Int64
	dead atomic.Bool
	// dpiAware: the thread could be made per-monitor DPI aware.
	dpiAware bool
	// uia is this thread's UI Automation client, made on first use.
	// Touched only on the worker's own thread.
	uia *uiaState
}

type job struct {
	fn   func(w *worker) error
	done chan error
}

func startWorker(name string, logf func(string, ...any)) *worker {
	w := &worker{name: name, logf: logf, jobs: make(chan *job)}
	ready := make(chan struct{})
	go w.loop(ready)
	<-ready
	return w
}

func (w *worker) loop(ready chan struct{}) {
	// Locked for good: a goroutine that ends locked takes its thread
	// with it, which is how an abandoned worker's thread, and its COM
	// apartment, end.
	runtime.LockOSThread()
	comErr := windows.CoInitializeEx(0, coinitMultithreaded)
	w.dpiAware = setThreadPerMonitorDPI()
	if comErr != nil {
		w.logf("apps: %s: CoInitializeEx: %v", w.name, comErr)
	}
	if !w.dpiAware {
		w.logf("apps: %s: the thread could not be made per-monitor DPI aware; coordinates are wrong on a scaled display", w.name)
	}
	close(ready)
	for j := range w.jobs {
		w.alive()
		j.done <- w.run(j)
		if w.dead.Load() {
			break
		}
	}
	if w.uia != nil {
		w.uia.close()
		w.uia = nil
	}
	if comErr == nil {
		procCoUninitialize.Call()
	}
}

func (w *worker) run(j *job) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("apps: %s: %v", w.name, r)
		}
	}()
	return j.fn(w)
}

// alive tells the watchdog the job is making progress. A job that walks
// a large tree calls it per element.
func (w *worker) alive() { w.beat.Store(time.Now().UnixNano()) }

// do runs fn on the worker's thread and waits for it, or until the
// watchdog gives up on it.
func (w *worker) do(fn func(w *worker) error) error {
	if w.dead.Load() {
		return errStuck
	}
	j := &job{fn: fn, done: make(chan error, 1)}
	w.alive()
	select {
	case w.jobs <- j:
	case <-time.After(watchdogAfter):
		w.dead.Store(true)
		return errStuck
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-j.done:
			return err
		case <-tick.C:
			if time.Since(time.Unix(0, w.beat.Load())) > watchdogAfter {
				w.dead.Store(true)
				w.logf("apps: %s: abandoned after %v without progress", w.name, watchdogAfter)
				return errStuck
			}
		}
	}
}

// stop ends an idle worker. Its thread releases its COM objects on the
// way out.
func (w *worker) stop() {
	if !w.dead.Swap(true) {
		close(w.jobs)
	}
}

// automation is the thread's UI Automation client, made on first use.
func (w *worker) automation() (*uiaState, error) {
	if w.uia != nil {
		return w.uia, nil
	}
	s, err := newUIA()
	if err != nil {
		return nil, err
	}
	w.uia = s
	return s, nil
}

// The shared worker: window listing and the checks Attach makes, on a
// DPI aware thread of their own, without UI Automation.
var (
	sharedWorker   *worker
	sharedWorkerMu = make(chan struct{}, 1)
)

// onShared runs fn on the shared worker and hands back what it made only
// when it finished, as callTarget does for a connection: a listing the
// watchdog gave up on runs on, and must not write into a caller that
// has moved on. fn calls w.alive per window, so a long listing is not
// taken for a stuck one.
func onShared[T any](logf func(string, ...any), fn func(w *worker) (T, error)) (T, error) {
	sharedWorkerMu <- struct{}{}
	if sharedWorker == nil || sharedWorker.dead.Load() {
		sharedWorker = startWorker("windows", logf)
	}
	w := sharedWorker
	<-sharedWorkerMu
	res := make(chan T, 1)
	err := w.do(func(w *worker) error {
		v, err := fn(w)
		res <- v
		return err
	})
	var v T
	select {
	case v = <-res:
	default:
	}
	if errors.Is(err, errStuck) {
		return v, fmt.Errorf("listing windows: %w", err)
	}
	return v, err
}
