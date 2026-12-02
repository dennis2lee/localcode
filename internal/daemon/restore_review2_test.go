package daemon

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"localcode/internal/browser"
	"localcode/internal/sshterm"
)

// The cases the second review of v0.185.0 reproduced against the first
// fix, kept.

// A daemon that restarted by exec (the same pid) finds the release mark it
// wrote before the exec. Left there, its next update's successor stopped
// watching at it before the drain had released anything.
func TestAMarkFromBeforeAnExecDoesNotEndTheNextSuccessorsWatch(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)

	// Simulate process P running before execSelf, stopping cleanly (writing
	// released.<P>), and exec'ing into a new daemon with the SAME PID P.
	predPID := liveProcess(t)
	var beforeState stringKeeper
	beforeExec := newRestoreKeeper(dir, beforeState.snapshot, beforeState.restore)
	beforeExec.pid = predPID
	beforeExec.start(func() bool { return true }, 0)
	beforeExec.release()

	marker := filepath.Join(dir, "released."+strconv.Itoa(predPID))
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("expected release marker before exec: %v", err)
	}

	// New daemon starts in the SAME PID predPID after execSelf, with an open
	// terminal in s1.
	afterExec := newRestoreKeeper(dir, func() map[string]sshterm.SavedConv {
		return map[string]sshterm.SavedConv{"s1": savedOne(addr)}
	}, func(string, sshterm.SavedConv) {})
	afterExec.pid = predPID
	afterExec.start(func() bool { return true }, 0)
	defer afterExec.release()

	waitUntil(t, "afterExec writes its unreleased file", func() bool {
		return len(recordFiles(t, dir, "s1")) == 1
	})

	// Now afterExec updates via handoff to a successor daemon (which runs in
	// os.Getpid() != predPID and watches predPID).
	succ := restoreDaemon(t, dir)
	succ.StartRestore(predPID)

	// Let succ's watch run while afterExec is still draining.
	time.Sleep(5 * restoreWatchEvery)

	// Now afterExec finishes draining and retires (releases its file + marker).
	afterExec.release()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if len(succ.SSH.List("s1")) == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("successor never restored predecessor's terminal after release: got %d terminals (stale released.%d ended watch early)", len(succ.SSH.List("s1")), predPID)
}

// A release that comes before the keeper starts leaves the files on disk:
// the start takes nothing it would not write back.
func TestAReleaseBeforeTheStartLeavesTheFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "restore")
	writeRecord(t, dir, "s1", restoreRecord[string]{
		Owner: restoreOwner{PID: goneProcess(t), Token: "prev", Released: true},
		State: "kept",
	})

	var s stringKeeper
	k := newRestoreKeeper(dir, s.snapshot, s.restore)
	k.release()
	k.start(func() bool { return true }, 0)

	files := recordFiles(t, dir, "s1")
	if len(files) != 1 || s.count() != 0 {
		t.Fatalf("files %v, restored %v: the start took a file after the release", files, s.restored)
	}
	var rec restoreRecord[string]
	readFile(t, files[0], &rec)
	if rec.Owner.Token != "prev" || !rec.Owner.Released || rec.State != "kept" {
		t.Fatalf("the file changed: %+v", rec)
	}
}

// A daemon stopped before it began serving starts nothing afterwards: no
// file is taken and no connection is opened by a daemon that is going.
func TestADaemonStoppedBeforeItServesStartsNothing(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	path := writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{Released: true, Token: "prev"}, State: savedOne(addr)})
	d := restoreDaemon(t, dir)
	d.ReleaseRestore()
	d.StartRestore(0)
	if n := len(d.SSH.List("s1")); n != 0 {
		t.Fatalf("%d terminals opened by a stopped daemon", n)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the file was taken: %v", err)
	}
}

// A stop while the daemon starts (a window closed while the daemon behind
// it was still starting) loses no file, whichever comes first.
func TestAStopWhileTheDaemonStartsLosesNoFile(t *testing.T) {
	fastRestoreKeeping(t)
	gone := goneProcess(t)
	for trial := 0; trial < 200; trial++ {
		browserDir := filepath.Join(t.TempDir(), "browser")
		writeRecord(t, browserDir, "b1", tabsRec{
			Owner: restoreOwner{PID: gone, Token: "prevb", Released: true},
			State: browser.SavedTabs{Tabs: []browser.SavedTab{{URL: "https://example.com/kept"}}},
		})

		d := pendingDaemon(t)
		d.BrowserRestoreDir = browserDir

		// Spin in another goroutine so ReleaseRestore fires as soon as
		// StartRestore unlocks restoreMu, racing tabs.start.
		spinning := make(chan struct{})
		doneRelease := make(chan struct{})
		go func() {
			close(spinning)
			for {
				d.restoreMu.Lock()
				ready := d.restoreStarted
				d.restoreMu.Unlock()
				if ready {
					d.ReleaseRestore()
					close(doneRelease)
					return
				}
			}
		}()
		<-spinning
		d.StartRestore(0)
		<-doneRelease

		browserFiles := recordFiles(t, browserDir, "b1")
		if len(browserFiles) == 0 {
			t.Fatalf("trial %d: ReleaseRestore during StartRestore permanently lost browser restore file", trial)
		}
	}
}

// Waiting tabs dropped because the browser went off, or the conversation
// was archived, are dropped as turning restore off drops them: an open
// under way takes nothing off what is queued after.
func TestWaitingTabsDroppedForAnyReasonKeepWhatIsQueuedAfter(t *testing.T) {
	cases := map[string]func(t *testing.T, d *Daemon){
		"browser off and on": func(t *testing.T, d *Daemon) {
			d.Loop.Config.SetBrowserRuntime(false)
			d.browserRestorable()
			d.Loop.Config.SetBrowserRuntime(true)
		},
		"archived and retrieved": func(t *testing.T, d *Daemon) {
			if _, err := d.Loop.Store.Archive("b1"); err != nil {
				t.Fatal(err)
			}
			d.browserRestorable()
			if _, err := d.Loop.Store.Retrieve("b1"); err != nil {
				t.Fatal(err)
			}
		},
	}

	for name, cycle := range cases {
		t.Run(name, func(t *testing.T) {
			// No window shows the panel: the open is called here, and a
			// queued tab starts no second one in the background, which
			// would read the barrier as the test puts it away.
			d := pendingDaemon(t)

			var once sync.Once
			restoredTabBarrier = func(url string) {
				if url != "about:blank#first" {
					return
				}
				once.Do(func() {
					cycle(t, d)
					d.queueBrowserConv("b1", browser.SavedTabs{
						Tabs: []browser.SavedTab{{URL: "https://example.com/kept"}},
					})
				})
			}
			t.Cleanup(func() { restoredTabBarrier = nil })

			d.browserPendingMu.Lock()
			d.browserPending = map[string]browser.SavedTabs{
				"b1": {Tabs: []browser.SavedTab{{URL: "about:blank#first"}, {URL: "about:blank#second"}}},
			}
			d.browserPendingMu.Unlock()

			d.openBrowserPending("b1")

			d.browserPendingMu.Lock()
			got := d.browserPending["b1"].Tabs
			d.browserPendingMu.Unlock()
			if len(got) != 1 || got[0].URL != "https://example.com/kept" {
				t.Fatalf("newly queued tab was dropped by in-flight open: waiting=%+v", got)
			}
		})
	}
}
