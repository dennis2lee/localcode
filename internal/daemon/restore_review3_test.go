package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"localcode/internal/browser"
)

// From the third review of v0.185.0: browserRestorable bumps a single global d.browserGen when dropping
// an archived/deleted conversation's pending tabs. An in-flight
// openBrowserPending for a DIFFERENT conversation sees d.browserGen != gen,
// skips popping its just-opened tab, and opens that tab a second time.
func TestArchivingAnotherConversationDoesNotDuplicateInFlightBrowserRestore(t *testing.T) {
	d := pendingDaemon(t)
	if _, err := d.Loop.Store.CreateSessionIn("b2", "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	d.browserViewers.add("b1", 1)
	defer d.browserViewers.add("b1", -1)

	var mu sync.Mutex
	var opened []string
	var once sync.Once
	restoredTabBarrier = func(url string) {
		mu.Lock()
		opened = append(opened, url)
		mu.Unlock()
		if url == "about:blank#first" {
			once.Do(func() {
				// Archive an unrelated conversation b2 and run the keeper's
				// snapshot callback (browserRestorable), as the 1s tick does.
				if _, err := d.Loop.Store.Archive("b2"); err != nil {
					t.Errorf("archive b2: %v", err)
				}
				d.browserRestorable()
			})
		}
	}
	t.Cleanup(func() { restoredTabBarrier = nil })

	d.browserPendingMu.Lock()
	d.browserPending = map[string]browser.SavedTabs{
		"b1": {Tabs: []browser.SavedTab{{URL: "about:blank#first"}, {URL: "about:blank#second"}}},
		"b2": {Tabs: []browser.SavedTab{{URL: "https://example.com/unrelated"}}},
	}
	d.browserPendingMu.Unlock()

	d.openBrowserPending("b1")

	mu.Lock()
	defer mu.Unlock()
	if len(opened) != 2 || opened[0] != "about:blank#first" || opened[1] != "about:blank#second" {
		t.Fatalf("archiving unrelated b2 caused b1 to re-open its tab: opened=%v", opened)
	}
}

// From the third review of v0.185.0: StartRestore publishes d.sshKeeper / d.browserKeeper before
// k.start(on, predecessor) acquires k.mu, and evaluates *RestoreLive() outside
// k.mu. If SetSSHRestore / SetBrowserRestore runs before k.start acquires k.mu,
// k.start unconditionally overwrites k.enabled = on with the stale value, so
// later terminals opened while the setting is on are never written or released.
func TestKeeperStartDoesNotOverwritePriorSetEnabled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "restore")
	state := &stringKeeper{state: map[string]string{}}
	k := newRestoreKeeper(dir, state.snapshot, state.restore)

	// The setting is turned on after StartRestore published the keeper and
	// before its start took the lock: the setting first, then the keeper,
	// as the route and the command do. The start reads the setting under
	// its lock, and finds it on.
	live := true
	k.setEnabled(true)
	k.start(func() bool { return live }, 0)

	// A terminal is opened while the setting is on, then the daemon stops cleanly.
	state.mu.Lock()
	state.state["s1"] = "live-term"
	state.mu.Unlock()
	k.release()

	files := recordFiles(t, dir, "s1")
	if len(files) != 1 {
		t.Fatalf("the start turned keeping off after a toggle turned it on: ReleaseRestore wrote %d files for s1 (want 1)", len(files))
	}
}

// From the third review of v0.185.0: ReleaseRestore does not drop d.browserPending and
// openBrowserPending does not check d.restoreReleased. If ReleaseRestore runs
// while openBrowserPending is between tabs (or before a queued open runs),
// openBrowserPending keeps calling openRestoredTab / Browser.OpenURL in the
// stopping daemon after ReleaseRestore has completed.
func TestReleaseRestoreStopsInFlightAndSubsequentBrowserPendingOpens(t *testing.T) {
	d := pendingDaemon(t)
	d.BrowserRestoreDir = filepath.Join(t.TempDir(), "browser")
	d.StartRestore(0)
	d.browserViewers.add("b1", 1)
	defer d.browserViewers.add("b1", -1)

	var mu sync.Mutex
	var openedAfterRelease []string
	var released bool
	var once sync.Once

	restoredTabBarrier = func(url string) {
		mu.Lock()
		wasReleased := released
		if wasReleased {
			openedAfterRelease = append(openedAfterRelease, url)
		}
		mu.Unlock()
		if url == "about:blank#first" {
			once.Do(func() {
				d.ReleaseRestore()
				mu.Lock()
				released = true
				mu.Unlock()
			})
		}
	}
	t.Cleanup(func() { restoredTabBarrier = nil })

	d.browserPendingMu.Lock()
	d.browserPending = map[string]browser.SavedTabs{
		"b1": {Tabs: []browser.SavedTab{{URL: "about:blank#first"}, {URL: "about:blank#second"}}},
	}
	d.browserPendingMu.Unlock()

	d.openBrowserPending("b1")

	mu.Lock()
	defer mu.Unlock()
	if len(openedAfterRelease) != 0 {
		t.Fatalf("openBrowserPending kept restoring tabs after ReleaseRestore completed: %v", openedAfterRelease)
	}
}

// A file this daemon has taken (renamed to its claim) and cannot read for
// a moment is read again, not dropped. On Windows two daemons renaming one
// file at once can both succeed, the second moving the first one's claim
// to its own name, and the first's read of its claim then meets the
// second's rename still holding it: a sharing violation. Read as
// unreadable, the claim was deleted and nothing restored, so with both
// takers doing that a terminal or a set of tabs was lost (seen on the
// Windows runner, one file in five).
func TestAClaimHeldForAMomentIsRestoredNotDropped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "restore")
	writeRecord(t, dir, "s1", restoreRecord[string]{Owner: restoreOwner{PID: goneProcess(t), Token: "crashed"}, State: "x"})
	var s stringKeeper
	k := newRestoreKeeper(dir, s.snapshot, s.restore)
	held := 0
	k.readFile = func(path string) ([]byte, error) {
		if strings.Contains(filepath.Base(path), ".taken.") && held == 0 {
			held++
			return nil, &os.PathError{Op: "open", Path: path, Err: errors.New("the process cannot access the file because it is being used by another process")}
		}
		return os.ReadFile(path)
	}
	k.mu.Lock()
	k.take(k.free)
	k.mu.Unlock()
	if held != 1 {
		t.Fatalf("precondition: the claim was held %d times", held)
	}
	if n := s.count(); n != 1 {
		t.Errorf("%d restores of a claim that could be read a moment later, want 1", n)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
}

// A file that stays unreadable is still dropped: nothing else would ever
// remove it.
func TestAClaimThatStaysUnreadableIsDropped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "restore")
	writeRecord(t, dir, "s1", restoreRecord[string]{Owner: restoreOwner{PID: goneProcess(t), Token: "crashed"}, State: "x"})
	var s stringKeeper
	k := newRestoreKeeper(dir, s.snapshot, s.restore)
	k.readFile = func(path string) ([]byte, error) {
		return nil, &os.PathError{Op: "open", Path: path, Err: errors.New("access is denied")}
	}
	k.mu.Lock()
	k.take(k.free)
	k.mu.Unlock()
	if n := s.count(); n != 0 {
		t.Errorf("%d restores of a file nobody could read", n)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
}
