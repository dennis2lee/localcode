package daemon

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"localcode/internal/browser"
	"localcode/internal/sshterm"
)

// Bringing a conversation's SSH terminals and browser tabs back after a
// restart (the "ssh_restore" and "browser_restore" settings, each on
// unless set off).
//
// What each conversation needs to come back is kept on disk while the
// daemon runs: for SSH, where each terminal connects, who opened it, what
// was approved for it and the directory its shell last reported
// (sshterm.SavedConv); for the browser, each tab's address and which one
// is in front (browser.SavedTabs). One file per conversation, kind and
// daemon, in that kind's directory, rewritten within a second of a
// change: two daemons with terminals in one conversation never write
// over each other (see the names below). Kept
// current rather than written at the end, because the end is not always
// one that runs anything: a quit from the Dock, a terminal tab closed
// under the TUI, a crash. A clean stop writes each file one last time,
// marked released.
//
// Each file names the daemon that wrote it: its pid and a token of its
// own. A daemon that begins serving (StartRestore) takes every file no
// running daemon holds: released by a clean stop, written by a process
// that is gone, or written by this process before it exec'd a new
// version. Taking is a rename, so two daemons starting at once never both
// restore one. What it takes it restores when the kind and its restore
// setting are on and the conversation is still there and not archived;
// the rest it drops. A file another running daemon holds is left alone.
//
// SSH terminals are opened again at once. Browser tabs wait until a
// window shows the conversation's browser panel: the browser is only ever
// used from one, and starting it for every conversation that had a tab
// would load every page with nobody to look at them. Until then they are
// kept on disk as this daemon's.
//
// An update's successor starts while the old daemon still runs, and the
// old one keeps its terminals and tabs while it drains, since a turn in
// flight may be working in one. Retire releases and closes them once the
// drain is over, and marks that it has; the successor watches its
// predecessor's files, takes them as they are released, and stops at the
// mark. A take runs under the keeper's lock, so a stop waits for one under
// way and writes down what it brought back.

// restoreKeepEvery is how often the files are brought up to date; a test
// shortens it.
var restoreKeepEvery = time.Second

// restoreWatchEvery is how often a successor looks for its predecessor's
// released files, and restoreWatchFor how long it looks: the drain's own
// limit and a minute more.
var (
	restoreWatchEvery = time.Second
	restoreWatchFor   = 31 * time.Minute
)

// restoreRecord is one conversation's file.
type restoreRecord[T any] struct {
	Owner restoreOwner `json:"owner"`
	State T            `json:"state"`
}

// restoreOwner is the daemon that wrote a file.
type restoreOwner struct {
	PID   int    `json:"pid"`
	Token string `json:"token"`
	// Released is a daemon that stopped cleanly, or handed its terminals
	// and tabs to its successor: the file is for whoever starts next.
	Released bool `json:"released,omitempty"`
}

// The files in a keeper's directory, by name:
//
//   - <conv>.<writer>.json: what daemon <writer> (its token) has for
//     conversation <conv>. Each daemon writes its own, so two daemons
//     with terminals in one conversation never write over each other.
//   - <conv>.<writer>.json.taken.<pid>.<taker>: such a file a daemon has
//     renamed to take it, named for the taker's process: it is the
//     taker's until that process has gone.
//   - released.<pid>: daemon <pid> has released everything of this kind
//     it will (Retire, a clean stop). Its successor stops watching at it.
var (
	restoreRecordName = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9_-]{0,127})\.([0-9a-f]{16})\.json$`)
	restoreTakenName  = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9_-]{0,127})\.([0-9a-f]{16})\.json\.taken\.([0-9]+)\.([0-9a-f]{16})$`)
	restoreMarkerName = regexp.MustCompile(`^released\.([0-9]+)$`)
	// restoreConvFile is a conversation id that can be in a file name: the
	// store's own ids are, and anything else is not written.
	restoreConvFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)
)

// restoreKeeper keeps one daemon's files of one kind.
type restoreKeeper[T any] struct {
	dir   string
	token string
	pid   int
	// snapshot is what this daemon has now, by conversation; restore
	// brings a taken file's state back. restore is called with mu held,
	// so a release waits for one under way and writes what it brought.
	snapshot func() map[string]T
	restore  func(string, T)
	// readFile is os.ReadFile; a test makes a read fail as Windows does.
	readFile func(string) ([]byte, error)

	// keepEvery, watchEvery and watchFor are the clocks above, read once
	// when the keeper is made, so its goroutines never read a variable a
	// test changes.
	keepEvery, watchEvery, watchFor time.Duration

	mu       sync.Mutex
	enabled  bool
	released bool
	// written is what this daemon last wrote for each conversation.
	written map[string][]byte
	stop    chan struct{}
}

func newRestoreKeeper[T any](dir string, snapshot func() map[string]T, restore func(string, T)) *restoreKeeper[T] {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return &restoreKeeper[T]{
		dir: dir, token: hex.EncodeToString(b[:]), pid: os.Getpid(),
		snapshot: snapshot, restore: restore, readFile: os.ReadFile,
		keepEvery: restoreKeepEvery, watchEvery: restoreWatchEvery, watchFor: restoreWatchFor,
		written: map[string][]byte{}, stop: make(chan struct{}),
	}
}

// start takes what no running daemon holds, keeps this daemon's own from
// now on when on, and, given the daemon this one replaced, takes its
// files as it releases them.
//
// The take, turning it on and the first write are one hold of mu: a
// release that comes first leaves the files on disk (nothing is taken),
// and one that comes after writes down what was taken. Split, a stop
// while the daemon started removed the files and wrote nothing back.
//
// Whether it is on is read under the same hold (on), not passed in: a
// value read before the lock was taken could undo a toggle that came
// between.
func (k *restoreKeeper[T]) start(on func() bool, predecessor int) {
	k.mu.Lock()
	if k.released {
		k.mu.Unlock()
		return
	}
	k.take(k.free)
	k.enabled = on()
	if k.enabled {
		k.sync(false)
	}
	k.mu.Unlock()
	go k.loop()
	if predecessor > 0 && predecessor != k.pid {
		go k.watch(predecessor)
	}
}

// watch takes the files of the daemon this one replaced as it releases
// them, until it says it has released all it will (its marker), it is
// gone, or the drain's limit has passed. Not until it holds no file: one
// it opens while it drains, or opened a moment before the update and has
// not written yet, comes to disk only at its release.
func (k *restoreKeeper[T]) watch(pred int) {
	deadline := time.Now().Add(k.watchFor)
	marker := filepath.Join(k.dir, "released."+strconv.Itoa(pred))
	for {
		// Looked at before the files: a release writes the files, then the
		// marker, so files the marker follows are there to take.
		_, err := os.Stat(marker)
		done := err == nil
		alive := pidAlive(pred)
		k.mu.Lock()
		if k.released {
			k.mu.Unlock()
			return
		}
		k.take(func(o restoreOwner) bool {
			return o.PID == pred && (o.Released || !alive)
		})
		k.mu.Unlock()
		if done || !alive || time.Now().After(deadline) {
			_ = os.Remove(marker)
			return
		}
		select {
		case <-k.stop:
			return
		case <-time.After(k.watchEvery):
		}
	}
}

// free is a file no running daemon holds.
func (k *restoreKeeper[T]) free(o restoreOwner) bool {
	switch {
	case o.Released || o.PID <= 0:
		return true
	case o.PID == k.pid:
		// This process wrote it before an exec, as another daemon: the
		// one that wrote it is gone. This daemon's own are not taken.
		return o.Token != k.token
	default:
		return !pidAlive(o.PID)
	}
}

// gone is a process that no longer runs as the daemon it was: not alive,
// or this process under another token (before an exec).
func (k *restoreKeeper[T]) gone(pid int, token string) bool {
	if pid == k.pid {
		return token != k.token
	}
	return !pidAlive(pid)
}

// take takes every file want accepts, among the files written and the
// files a taker that has gone left half taken, and restores each. A
// released marker of a process that has gone goes too. Called with mu
// held.
func (k *restoreKeeper[T]) take(want func(restoreOwner) bool) {
	entries, err := os.ReadDir(k.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		path := filepath.Join(k.dir, name)
		if m := restoreMarkerName.FindStringSubmatch(name); m != nil {
			// This process's own is from before an exec: this daemon has
			// released nothing yet, and left there, the next update's
			// successor would stop watching at it before the drain.
			if pid, _ := strconv.Atoi(m[1]); pid == k.pid || !pidAlive(pid) {
				_ = os.Remove(path)
			}
			continue
		}
		var conv, base string
		if m := restoreTakenName.FindStringSubmatch(name); m != nil {
			// Taken by a daemon that stopped before it finished; one still
			// running is still at it, however old the file.
			if pid, _ := strconv.Atoi(m[3]); !k.gone(pid, m[4]) {
				continue
			}
			conv, base = m[1], m[1]+"."+m[2]
		} else if m := restoreRecordName.FindStringSubmatch(name); m != nil {
			if m[2] == k.token {
				continue
			}
			conv, base = m[1], m[1]+"."+m[2]
		} else {
			continue
		}
		rec, err := k.read(path)
		if err == nil && !want(rec.Owner) {
			continue
		}
		// Unreadable is taken too, and dropped: nothing else would ever
		// remove it.
		k.takeOne(conv, base, path, want)
	}
}

// takeOne renames a file to take it, reads it, removes it, and restores
// it when want still accepts it. Lost to another daemon's rename, it does
// nothing; no longer wanted once read (its writer rewrote it), it is put
// back.
func (k *restoreKeeper[T]) takeOne(conv, base, path string, want func(restoreOwner) bool) {
	taken := filepath.Join(k.dir, base+".json.taken."+strconv.Itoa(k.pid)+"."+k.token)
	if err := renameHeld(path, taken); err != nil {
		return
	}
	rec, err := k.read(taken)
	if err == nil && !want(rec.Owner) {
		if _, serr := os.Stat(path); errors.Is(serr, os.ErrNotExist) {
			_ = renameHeld(taken, path)
		} else {
			_ = removeHeld(taken)
		}
		return
	}
	_ = removeHeld(taken)
	if err == nil {
		k.restore(conv, rec.State)
	}
}

// read reads a file, tried again for a moment while it is held, as
// renameHeld and removeHeld are: on Windows a file another daemon is
// renaming or replacing cannot be opened until it is done. Two daemons
// renaming one file at once can both be told they succeeded there, the
// second moving the first one's claim to its own name; the first then
// failed to read its claim while the second's rename held it, took that
// for an unreadable file, and deleted it. Both doing so lost the file
// (seen on the Windows runner). Read again, the claim is either there or
// gone to the other daemon, which restores it.
func (k *restoreKeeper[T]) read(path string) (restoreRecord[T], error) {
	var rec restoreRecord[T]
	var data []byte
	err := heldRetry(func() (err error) {
		data, err = k.readFile(path)
		return err
	})
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, err
	}
	return rec, nil
}

// own is the path of this daemon's file for conv.
func (k *restoreKeeper[T]) own(conv string) string {
	return filepath.Join(k.dir, conv+"."+k.token+".json")
}

// loop brings the files up to date until the keeper is released.
func (k *restoreKeeper[T]) loop() {
	tick := time.NewTicker(k.keepEvery)
	defer tick.Stop()
	for {
		select {
		case <-k.stop:
			return
		case <-tick.C:
		}
		k.mu.Lock()
		if k.enabled && !k.released {
			k.sync(false)
		}
		k.mu.Unlock()
	}
}

// setEnabled starts or stops keeping the files. Off removes this
// daemon's own.
func (k *restoreKeeper[T]) setEnabled(on bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.released {
		return
	}
	k.enabled = on
	if on {
		k.sync(false)
		return
	}
	for conv := range k.written {
		_ = removeHeld(k.own(conv))
	}
	k.written = map[string][]byte{}
}

// release writes the files one last time, released, says so in its
// marker for a successor watching, and stops.
func (k *restoreKeeper[T]) release() {
	k.mu.Lock()
	if k.released {
		k.mu.Unlock()
		return
	}
	if k.enabled {
		k.sync(true)
	}
	k.released = true
	if os.MkdirAll(k.dir, 0o700) == nil {
		_ = writeFileAtomic(filepath.Join(k.dir, "released."+strconv.Itoa(k.pid)), nil)
	}
	k.mu.Unlock()
	close(k.stop)
}

// sync writes each conversation whose state changed, and removes this
// daemon's file of one that has none left. Called with mu held.
func (k *restoreKeeper[T]) sync(released bool) {
	snap := k.snapshot()
	if len(snap) > 0 || len(k.written) > 0 {
		if err := os.MkdirAll(k.dir, 0o700); err != nil {
			return
		}
	}
	for conv, state := range snap {
		if !restoreConvFile.MatchString(conv) {
			continue
		}
		path := k.own(conv)
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			// Not there (a first write, or removed under this daemon):
			// written whatever was written before.
			delete(k.written, conv)
		}
		data, err := json.Marshal(restoreRecord[T]{
			Owner: restoreOwner{PID: k.pid, Token: k.token, Released: released},
			State: state,
		})
		if err != nil || bytes.Equal(k.written[conv], data) {
			continue
		}
		if writeFileAtomic(path, data) == nil {
			k.written[conv] = data
		}
	}
	for conv := range k.written {
		if _, ok := snap[conv]; !ok {
			_ = removeHeld(k.own(conv))
			delete(k.written, conv)
		}
	}
}

// writeFileAtomic writes data whole, readable by this user only.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, 0o600)
	}
	if werr == nil {
		werr = renameHeld(name, path)
	}
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
}

// renameHeld and removeHeld are os.Rename and os.Remove, tried again for
// a moment while the file is open elsewhere: on Windows a file another
// process is reading cannot be renamed or removed (a sharing violation),
// where elsewhere it can. Two daemons taking files at once each read
// files the other was renaming, and both let go of the ones they met
// that way: the files stayed for the next start (seen on the Windows
// runner). A file that is not there is final at once.
func renameHeld(from, to string) error {
	return heldRetry(func() error { return os.Rename(from, to) })
}

func removeHeld(path string) error {
	return heldRetry(func() error { return os.Remove(path) })
}

func heldRetry(op func() error) error {
	var err error
	for i := 0; i < 40; i++ {
		if err = op(); err == nil || errors.Is(err, os.ErrNotExist) {
			return err
		}
		time.Sleep(25 * time.Millisecond)
	}
	return err
}

// StartRestore takes and restores what no running daemon holds, and
// starts keeping this daemon's terminals and tabs on disk. Each startup
// mode calls it as it begins serving, after any startup update: a daemon
// built and thrown away for an update must neither take nor keep
// anything. predecessor is the pid of the daemon this one replaced in an
// update, whose files are taken when it releases them; 0 when there is
// none.
func (d *Daemon) StartRestore(predecessor int) {
	d.restoreMu.Lock()
	if d.restoreStarted || d.restoreReleased {
		// Started, or stopped already: a window closed while the daemon
		// behind it was still starting takes nothing it would not write
		// back.
		d.restoreMu.Unlock()
		return
	}
	d.restoreStarted = true
	// The same moment starts the snapshot sweep: a daemon that has begun
	// serving, and not one built and thrown away for an update.
	if d.SweepSnapshots != nil {
		go func() {
			time.Sleep(time.Minute)
			for {
				d.SweepSnapshots()
				time.Sleep(24 * time.Hour)
			}
		}()
	}
	var ssh *restoreKeeper[sshterm.SavedConv]
	var tabs *restoreKeeper[browser.SavedTabs]
	if d.SSH != nil && d.SSHRestoreDir != "" {
		ssh = newRestoreKeeper(d.SSHRestoreDir, d.SSH.Restorable, d.restoreSSHConv)
		d.sshKeeper = ssh
	}
	if d.Browser != nil && d.BrowserRestoreDir != "" {
		tabs = newRestoreKeeper(d.BrowserRestoreDir, d.browserRestorable, d.queueBrowserConv)
		d.browserKeeper = tabs
	}
	d.restoreMu.Unlock()
	if ssh != nil {
		ssh.start(d.Loop.Config.SSHRestoreLive, predecessor)
	}
	if tabs != nil {
		tabs.start(d.Loop.Config.BrowserRestoreLive, predecessor)
	}
}

// ReleaseRestore writes this daemon's terminals and tabs one last time,
// released for the next daemon to take, and stops keeping them. Called
// before they are closed, by a clean stop and by Retire. Nothing when
// keeping never began.
func (d *Daemon) ReleaseRestore() {
	d.restoreMu.Lock()
	d.restoreReleased = true
	ssh, tabs := d.sshKeeper, d.browserKeeper
	d.restoreMu.Unlock()
	if ssh != nil {
		ssh.release()
	}
	if tabs != nil {
		tabs.release()
	}
	// Written down, released: none of the tabs still waiting opens in a
	// daemon that is stopping.
	d.dropBrowserPending()
}

// restoreIsReleased is ReleaseRestore having run.
func (d *Daemon) restoreIsReleased() bool {
	d.restoreMu.Lock()
	defer d.restoreMu.Unlock()
	return d.restoreReleased
}

// SetSSHRestore and SetBrowserRestore turn keeping the files on or off as
// the setting moves. Off removes the ones this daemon wrote.
func (d *Daemon) SetSSHRestore(on bool) {
	d.restoreMu.Lock()
	k := d.sshKeeper
	d.restoreMu.Unlock()
	if k != nil {
		k.setEnabled(on)
	}
}

func (d *Daemon) SetBrowserRestore(on bool) {
	d.restoreMu.Lock()
	k := d.browserKeeper
	d.restoreMu.Unlock()
	if !on {
		d.dropBrowserPending()
	}
	if k != nil {
		k.setEnabled(on)
	}
}

// restorable reports whether a conversation's state is to be restored:
// it is still there and not archived.
func (d *Daemon) restorable(conv string) bool {
	sess, err := d.Loop.Store.Get(conv)
	return err == nil && sess != nil && sess.ArchivedAt == nil
}

// restoreSSHConv opens a conversation's terminals again, when everything
// still says to.
func (d *Daemon) restoreSSHConv(conv string, sc sshterm.SavedConv) {
	if !d.Loop.Config.SSHLive() || !d.Loop.Config.SSHRestoreLive() || !d.restorable(conv) {
		return
	}
	if _, err := d.SSH.Restore(conv, sc); err != nil {
		fmt.Fprintf(os.Stderr, "ssh restore, conversation %s: %v\n", conv, err)
	}
}

func mergeTabs(ours, theirs browser.SavedTabs) browser.SavedTabs {
	if len(ours.Tabs) == 0 {
		return theirs
	}
	ours.Tabs = append(ours.Tabs, theirs.Tabs...)
	return ours
}

// browserRestorable is the browser's tabs as a restart would open them
// again, and after them the ones taken from the last restart that no
// window has shown yet: those are this daemon's to keep until then. Tabs
// waiting for a conversation that has gone, or with the browser or its
// restore turned off, are dropped here.
func (d *Daemon) browserRestorable() map[string]browser.SavedTabs {
	out := d.Browser.Restorable()
	on := d.Loop.Config.BrowserLive() && d.Loop.Config.BrowserRestoreLive()
	d.browserPendingMu.Lock()
	defer d.browserPendingMu.Unlock()
	for conv, st := range d.browserPending {
		if !on || !d.restorable(conv) {
			// Dropped as dropBrowserPending drops them: an open under way
			// takes nothing more off what is queued after.
			delete(d.browserPending, conv)
			d.bumpBrowserGen(conv)
			continue
		}
		out[conv] = mergeTabs(out[conv], st)
	}
	return out
}

// queueBrowserConv keeps a conversation's tabs taken from a restart until
// a window shows its browser panel, and opens them now if one does.
func (d *Daemon) queueBrowserConv(conv string, st browser.SavedTabs) {
	if len(st.Tabs) == 0 || !d.Loop.Config.BrowserLive() || !d.Loop.Config.BrowserRestoreLive() || !d.restorable(conv) {
		return
	}
	d.browserPendingMu.Lock()
	if d.browserPending == nil {
		d.browserPending = map[string]browser.SavedTabs{}
	}
	d.browserPending[conv] = mergeTabs(d.browserPending[conv], st)
	d.browserPendingMu.Unlock()
	if d.browserViewers.watching(conv) {
		go d.openBrowserPending(conv)
	}
}

// dropBrowserPending forgets every tab waiting to be opened: the setting
// was turned off. The generation moves, so an open under way takes
// nothing more off a list that is now another one.
func (d *Daemon) dropBrowserPending() {
	d.browserPendingMu.Lock()
	for conv := range d.browserPending {
		d.bumpBrowserGen(conv)
	}
	d.browserPending = nil
	d.browserPendingMu.Unlock()
}

// bumpBrowserGen moves conv's generation: its waiting list is another
// one from here. Per conversation, so dropping one conversation's list
// does not make an open under way for another take its tab again. Called
// with browserPendingMu.
func (d *Daemon) bumpBrowserGen(conv string) {
	if d.browserGen == nil {
		d.browserGen = map[string]uint64{}
	}
	d.browserGen[conv]++
}

// openBrowserPending opens a conversation's tabs taken from a restart,
// one at a time, in their order, and puts the one that was in front in
// front again. Each is read off the list as it is opened, so tabs queued
// while this runs are opened too, and each stays on the list until its
// tab is open, so a stop in the middle keeps the rest. A tab a deny rule
// blocks, or whose address is not one to open, is dropped; a browser that
// will not start leaves them all waiting for the next time a window shows
// the panel.
func (d *Daemon) openBrowserPending(conv string) {
	d.browserPendingMu.Lock()
	if d.browserOpening[conv] || len(d.browserPending[conv].Tabs) == 0 {
		d.browserPendingMu.Unlock()
		return
	}
	if d.browserOpening == nil {
		d.browserOpening = map[string]bool{}
	}
	d.browserOpening[conv] = true
	d.browserPendingMu.Unlock()

	front := ""
	for {
		on := d.Loop.Config.BrowserLive() && d.Loop.Config.BrowserRestoreLive() && !d.restoreIsReleased()
		d.browserPendingMu.Lock()
		st := d.browserPending[conv]
		if !on || len(st.Tabs) == 0 {
			// Ended under the same lock that queues: a tab queued after
			// this finds nothing opening, and starts another.
			delete(d.browserOpening, conv)
			d.browserPendingMu.Unlock()
			break
		}
		tab, isFront, gen := st.Tabs[0], st.Active == 0, d.browserGen[conv]
		d.browserPendingMu.Unlock()

		if restoredTabBarrier != nil {
			restoredTabBarrier(tab.URL)
		}
		id, err := d.openRestoredTab(conv, tab.URL)
		if err != nil && id == "" && !errors.Is(err, browser.ErrBlocked) && browserReopenable(tab.URL) {
			// No tab at all: the browser did not start, or went away.
			fmt.Fprintf(os.Stderr, "browser restore, conversation %s: %v\n", conv, err)
			d.browserPendingMu.Lock()
			delete(d.browserOpening, conv)
			d.browserPendingMu.Unlock()
			return
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "browser restore, conversation %s, %s: %v\n", conv, tab.URL, err)
		}
		if isFront && id != "" {
			front = id
		}
		d.browserPendingMu.Lock()
		if cur := d.browserPending[conv]; d.browserGen[conv] == gen && len(cur.Tabs) > 0 {
			// The same list: nothing but this takes from its front, and
			// what was queued since is behind it.
			cur.Tabs = cur.Tabs[1:]
			switch {
			case isFront:
				// Opened: none of the rest is the one in front (-1).
				cur.Active = -1
			case cur.Active > 0:
				cur.Active--
			}
			if len(cur.Tabs) == 0 {
				delete(d.browserPending, conv)
			} else {
				d.browserPending[conv] = cur
			}
		}
		d.browserPendingMu.Unlock()
	}
	if front != "" {
		_ = d.Browser.ActivateTab(conv, front)
	}
}

// restoredTabBarrier is test-only. It runs as a restored tab is about to
// be opened, after it was read off the list.
var restoredTabBarrier func(url string)

// browserStartWait is how long a restored tab waits for a browser that is
// still starting, while a window shows the panel: a first start on a
// fresh machine has taken over a minute (browser.ErrStarting).
var browserStartWait = 3 * time.Minute

// openRestoredTab opens one restored tab, waiting for a browser that is
// still starting for as long as a window shows the panel.
func (d *Daemon) openRestoredTab(conv, url string) (string, error) {
	deadline := time.Now().Add(browserStartWait)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		id, err := d.Browser.OpenURL(ctx, conv, url)
		cancel()
		if !errors.Is(err, browser.ErrStarting) || time.Now().After(deadline) || !d.browserViewers.watching(conv) {
			return id, err
		}
		time.Sleep(time.Second)
	}
}

// browserReopenable is an address a restart opens: http or https.
func browserReopenable(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}
