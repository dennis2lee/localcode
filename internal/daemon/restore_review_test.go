package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"localcode/internal/browser"
	"localcode/internal/sshterm"
)

// The cases the v0.185.0 review reproduced against the first design, kept:
// a file taken twice, a file written over, a watch that stopped early,
// restored tabs stranded or dropped, and a stop that lost a file a watch
// had just taken.

// stringKeeper is a keeper of strings by conversation, recording what it
// restores.
type stringKeeper struct {
	mu       sync.Mutex
	state    map[string]string
	restored []string
}

func (s *stringKeeper) snapshot() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for k, v := range s.state {
		out[k] = v
	}
	return out
}

func (s *stringKeeper) restore(conv, v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.restored = append(s.restored, conv+":"+v)
	if s.state == nil {
		s.state = map[string]string{}
	}
	s.state[conv] = v
}

func (s *stringKeeper) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.restored)
}

func TestTwoStartsAtOnceRestoreEachFileOnce(t *testing.T) {
	live := liveProcess(t)
	for trial := 0; trial < 20; trial++ {
		dir := filepath.Join(t.TempDir(), "restore")
		gone := goneProcess(t)
		for i := 0; i < 5; i++ {
			writeRecord(t, dir, "s"+strconv.Itoa(i), restoreRecord[string]{Owner: restoreOwner{PID: gone, Token: "crashed"}, State: "x"})
			old := time.Now().Add(-time.Hour)
			for _, f := range recordFiles(t, dir, "s"+strconv.Itoa(i)) {
				os.Chtimes(f, old, old)
			}
		}
		var a, b stringKeeper
		ka := newRestoreKeeper(dir, a.snapshot, a.restore)
		kb := newRestoreKeeper(dir, b.snapshot, b.restore)
		// Two daemons are two processes. Two keepers of one process are
		// one daemon before and after an exec, whose claims the later one
		// takes over: the second is given a process of its own.
		kb.pid = live
		var wg sync.WaitGroup
		for _, k := range []*restoreKeeper[string]{ka, kb} {
			wg.Add(1)
			go func(k *restoreKeeper[string]) {
				defer wg.Done()
				k.mu.Lock()
				k.take(k.free)
				k.mu.Unlock()
			}(k)
		}
		wg.Wait()
		if n := a.count() + b.count(); n != 5 {
			t.Fatalf("trial %d: %d restores of 5 files (%v, %v)", trial, n, a.restored, b.restored)
		}
	}
}

// A file a taker that has gone left half taken is taken only by a take
// that wants it: a successor's watch is for its predecessor's files.
func TestAHalfTakenFileIsTakenOnlyByATakeThatWantsIt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "restore")
	path := writeRecord(t, dir, "s1", restoreRecord[string]{Owner: restoreOwner{PID: goneProcess(t), Token: "unrelated"}, State: "x"})
	half := fmt.Sprintf("%s.taken.%d.%s", path, goneProcess(t), fileToken("taker"))
	if err := os.Rename(path, half); err != nil {
		t.Fatal(err)
	}
	var s stringKeeper
	k := newRestoreKeeper(dir, s.snapshot, s.restore)
	k.mu.Lock()
	k.take(func(o restoreOwner) bool { return o.PID == 777777 })
	k.mu.Unlock()
	if s.count() != 0 {
		t.Fatalf("restored %v", s.restored)
	}
	k.mu.Lock()
	k.take(k.free)
	k.mu.Unlock()
	if s.count() != 1 {
		t.Fatalf("restored %v, want the file", s.restored)
	}
}

// During an update's drain the person opens and closes a terminal in a
// conversation on the new daemon: the old daemon's terminals in it are
// still taken when it releases them.
func TestASuccessorUsingTheConversationStillTakesThePredecessors(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	pred := liveProcess(t)
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: pred, Token: "pred"}, State: savedOne(addr)})
	succ := restoreDaemon(t, dir)
	succ.StartRestore(pred)
	term, err := succ.SSH.Open("s1", "me@"+addr, sshterm.ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "written", func() bool { return len(recordFiles(t, dir, "s1")) == 2 })
	succ.SSH.Remove("s1", term.ID, "closed")
	waitUntil(t, "removed", func() bool { return len(recordFiles(t, dir, "s1")) == 1 })
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: pred, Token: "pred", Released: true}, State: savedOne(addr)})
	waitUntil(t, "the predecessor's terminal restored", func() bool { return len(succ.SSH.List("s1")) == 1 })
}

// The predecessor has no file when the successor starts (a terminal its
// draining turn opens later, or one opened a moment before the update and
// not written yet): the watch goes on until the predecessor says it has
// released all it will.
func TestASuccessorWatchesUntilThePredecessorIsDone(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	pred := liveProcess(t)
	succ := restoreDaemon(t, dir)
	succ.StartRestore(pred)
	time.Sleep(5 * restoreWatchEvery)
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: pred, Token: "pred", Released: true}, State: savedOne(addr)})
	marker := filepath.Join(dir, "released."+strconv.Itoa(pred))
	os.WriteFile(marker, nil, 0o600)
	waitUntil(t, "restored", func() bool { return len(succ.SSH.List("s1")) == 1 })
	waitUntil(t, "the watch ended and took its marker", func() bool { _, err := os.Stat(marker); return os.IsNotExist(err) })
}

// A release marks itself, and a start removes the marks of processes
// that have gone.
func TestAReleaseIsMarkedAndAStartClearsMarksOfGoneProcesses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "restore")
	var s stringKeeper
	k := newRestoreKeeper(dir, s.snapshot, s.restore)
	k.start(func() bool { return true }, 0)
	k.release()
	mine := filepath.Join(dir, "released."+strconv.Itoa(os.Getpid()))
	if _, err := os.Stat(mine); err != nil {
		t.Fatalf("no marker: %v", err)
	}
	stale := filepath.Join(dir, "released."+strconv.Itoa(goneProcess(t)))
	os.WriteFile(stale, nil, 0o600)
	live := filepath.Join(dir, "released."+strconv.Itoa(liveProcess(t)))
	os.WriteFile(live, nil, 0o600)
	next := newRestoreKeeper(dir, s.snapshot, s.restore)
	next.start(func() bool { return true }, 0)
	defer next.release()
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("a gone process's marker stayed: %v", err)
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatalf("a running process's marker went: %v", err)
	}
}

// A stop while a watch is restoring what it took waits for it, and
// writes it down released: the file is not lost.
func TestAStopWaitsForATakeUnderWayAndKeepsWhatItTook(t *testing.T) {
	oldKeep, oldWatch := restoreKeepEvery, restoreWatchEvery
	restoreKeepEvery, restoreWatchEvery = time.Hour, 5*time.Millisecond
	t.Cleanup(func() { restoreKeepEvery, restoreWatchEvery = oldKeep, oldWatch })
	dir := filepath.Join(t.TempDir(), "restore")
	pred := liveProcess(t)
	var s stringKeeper
	entered, proceed := make(chan struct{}), make(chan struct{})
	k := newRestoreKeeper(dir, s.snapshot, func(conv, v string) {
		close(entered)
		<-proceed
		s.restore(conv, v)
	})
	k.start(func() bool { return true }, pred)
	writeRecord(t, dir, "s1", restoreRecord[string]{Owner: restoreOwner{PID: pred, Token: "pred", Released: true}, State: "term"})
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the watch never took the file")
	}
	released := make(chan struct{})
	go func() { k.release(); close(released) }()
	select {
	case <-released:
		t.Fatal("the stop did not wait for the take under way")
	case <-time.After(50 * time.Millisecond):
	}
	close(proceed)
	<-released
	files := recordFiles(t, dir, "s1")
	if len(files) != 1 {
		t.Fatalf("files %v", files)
	}
	var rec restoreRecord[string]
	readFile(t, files[0], &rec)
	if !rec.Owner.Released || rec.State != "term" || rec.Owner.Token != k.token {
		t.Fatalf("record %+v", rec)
	}
}

func pendingDaemon(t *testing.T) *Daemon {
	t.Helper()
	d := newTestDaemon(t, "http://127.0.0.1:1")
	d.Browser = browser.NewManager(browser.Options{ChromePath: "/no/such/chrome", DataDir: t.TempDir()})
	t.Cleanup(d.Browser.Close)
	d.Loop.Config.SetBrowserRuntime(true)
	if _, err := d.Loop.Store.CreateSessionIn("b1", "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	return d
}

// Tabs queued while the waiting ones are being opened are opened too.
// Addresses that are not http are dropped without starting a browser.
func TestTabsQueuedWhileOpeningAreOpenedToo(t *testing.T) {
	// No window shows the panel: the open is called here, and a tab queued
	// starts no second one in the background to read the barrier as the
	// test puts it away.
	d := pendingDaemon(t)
	var once sync.Once
	restoredTabBarrier = func(url string) {
		if url == "about:blank#first" {
			once.Do(func() {
				d.queueBrowserConv("b1", browser.SavedTabs{Tabs: []browser.SavedTab{{URL: "about:blank#late"}}})
			})
		}
	}
	var opened []string
	var mu sync.Mutex
	prev := restoredTabBarrier
	restoredTabBarrier = func(url string) {
		mu.Lock()
		opened = append(opened, url)
		mu.Unlock()
		prev(url)
	}
	t.Cleanup(func() { restoredTabBarrier = nil })
	d.browserPendingMu.Lock()
	d.browserPending = map[string]browser.SavedTabs{"b1": {Tabs: []browser.SavedTab{{URL: "about:blank#first"}, {URL: "about:blank#second"}}}}
	d.browserPendingMu.Unlock()
	d.openBrowserPending("b1")
	d.browserPendingMu.Lock()
	left, opening := len(d.browserPending["b1"].Tabs), d.browserOpening["b1"]
	d.browserPendingMu.Unlock()
	mu.Lock()
	defer mu.Unlock()
	if left != 0 || opening || len(opened) != 3 || opened[2] != "about:blank#late" {
		t.Fatalf("left %d, opening %v, opened %v", left, opening, opened)
	}
}

// Restore turned off and on while a tab opens, and a tab queued after:
// the open under way takes nothing off the new list, so that tab is still
// waiting (the browser will not start here).
func TestAnOpenUnderWayDropsNothingQueuedAfterRestoreWasTurnedOffAndOn(t *testing.T) {
	// No window shows the panel: the open is called here, and a tab queued
	// starts no second one in the background to read the barrier as the
	// test puts it away.
	d := pendingDaemon(t)
	var once sync.Once
	restoredTabBarrier = func(url string) {
		if url != "about:blank#first" {
			return
		}
		once.Do(func() {
			d.Loop.Config.SetBrowserRestoreRuntime(false)
			d.SetBrowserRestore(false)
			d.Loop.Config.SetBrowserRestoreRuntime(true)
			d.SetBrowserRestore(true)
			d.queueBrowserConv("b1", browser.SavedTabs{Tabs: []browser.SavedTab{{URL: "https://example.com/kept"}}})
		})
	}
	t.Cleanup(func() { restoredTabBarrier = nil })
	d.browserPendingMu.Lock()
	d.browserPending = map[string]browser.SavedTabs{"b1": {Tabs: []browser.SavedTab{{URL: "about:blank#first"}, {URL: "about:blank#second"}}}}
	d.browserPendingMu.Unlock()
	d.openBrowserPending("b1")
	d.browserPendingMu.Lock()
	got := d.browserPending["b1"].Tabs
	d.browserPendingMu.Unlock()
	if len(got) != 1 || got[0].URL != "https://example.com/kept" {
		t.Fatalf("waiting %+v", got)
	}
}
