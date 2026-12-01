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
// is in front (browser.SavedTabs). One file per conversation and kind, in
// that kind's directory, rewritten within a second of a change. Kept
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
// drain is over; the successor watches its predecessor's files and takes
// them then.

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

// restoreConvFile is a conversation id that can be a file name: the
// store's own ids are, and anything else is not written.
var restoreConvFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// restoreTakenSuffix marks a file a daemon has renamed to take it.
const restoreTakenSuffix = ".taken."

// restoreKeeper keeps one daemon's files of one kind.
type restoreKeeper[T any] struct {
	dir   string
	token string
	pid   int
	// snapshot is what this daemon has now, by conversation; restore
	// brings a taken file's state back; merge puts another daemon's state
	// beside this one's, for a file this one writes over at its stop.
	snapshot func() map[string]T
	restore  func(string, T)
	merge    func(ours, theirs T) T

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

func newRestoreKeeper[T any](dir string, snapshot func() map[string]T, restore func(string, T), merge func(T, T) T) *restoreKeeper[T] {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return &restoreKeeper[T]{
		dir: dir, token: hex.EncodeToString(b[:]), pid: os.Getpid(),
		snapshot: snapshot, restore: restore, merge: merge,
		keepEvery: restoreKeepEvery, watchEvery: restoreWatchEvery, watchFor: restoreWatchFor,
		written: map[string][]byte{}, stop: make(chan struct{}),
	}
}

// start takes what no running daemon holds, keeps this daemon's own from
// now on when on, and, given the daemon this one replaced, takes its
// files as it releases them.
func (k *restoreKeeper[T]) start(on bool, predecessor int) {
	k.take(k.free)
	k.setEnabled(on)
	go k.loop()
	if predecessor > 0 && predecessor != k.pid {
		go k.watch(predecessor)
	}
}

// watch takes the files of the daemon this one replaced as it releases
// them, until none of its files is still held, it is gone, or the drain's
// limit has passed.
func (k *restoreKeeper[T]) watch(pred int) {
	deadline := time.Now().Add(k.watchFor)
	for {
		alive := pidAlive(pred)
		k.take(func(o restoreOwner) bool {
			return o.PID == pred && (o.Released || !alive)
		})
		if !alive || !k.holds(pred) || time.Now().After(deadline) {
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

// holds reports whether daemon pid still holds a file it has not released.
func (k *restoreKeeper[T]) holds(pid int) bool {
	entries, err := os.ReadDir(k.dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		conv, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !restoreConvFile.MatchString(conv) {
			continue
		}
		if rec, err := k.read(filepath.Join(k.dir, e.Name())); err == nil && rec.Owner.PID == pid && !rec.Owner.Released {
			return true
		}
	}
	return false
}

// take takes every file want accepts, and every file a daemon took and
// never finished with, and restores each.
func (k *restoreKeeper[T]) take(want func(restoreOwner) bool) {
	entries, err := os.ReadDir(k.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		path := filepath.Join(k.dir, name)
		if conv, _, ok := strings.Cut(name, ".json"+restoreTakenSuffix); ok && restoreConvFile.MatchString(conv) {
			// Taken by a daemon that stopped before it removed it.
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Minute {
				k.takeOne(conv, path, func(restoreOwner) bool { return true })
			}
			continue
		}
		conv, ok := strings.CutSuffix(name, ".json")
		if !ok || !restoreConvFile.MatchString(conv) {
			continue
		}
		rec, err := k.read(path)
		if err == nil && !want(rec.Owner) {
			continue
		}
		// Unreadable is taken too, and dropped: nothing else would ever
		// remove it.
		k.takeOne(conv, path, want)
	}
}

// takeOne renames a file to take it, reads it, removes it, and restores
// it when want still accepts it. Lost to another daemon's rename, it does
// nothing; rewritten by its owner between the read and the rename, it is
// put back.
func (k *restoreKeeper[T]) takeOne(conv, path string, want func(restoreOwner) bool) {
	taken := filepath.Join(k.dir, conv+".json"+restoreTakenSuffix+k.token)
	if err := os.Rename(path, taken); err != nil {
		return
	}
	rec, err := k.read(taken)
	if err == nil && !want(rec.Owner) {
		if _, serr := os.Stat(path); errors.Is(serr, os.ErrNotExist) {
			_ = os.Rename(taken, path)
		} else {
			_ = os.Remove(taken)
		}
		return
	}
	_ = os.Remove(taken)
	if err == nil {
		k.restore(conv, rec.State)
	}
}

func (k *restoreKeeper[T]) read(path string) (restoreRecord[T], error) {
	var rec restoreRecord[T]
	data, err := os.ReadFile(path)
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, err
	}
	return rec, nil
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
		k.removeOwn(conv)
	}
	k.written = map[string][]byte{}
}

// release writes the files one last time, released, and stops.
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
	k.mu.Unlock()
	close(k.stop)
}

// sync writes each conversation whose state changed, and removes the file
// of one that has none left. Called with mu held.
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
		path := filepath.Join(k.dir, conv+".json")
		rec, rerr := k.read(path)
		switch {
		case rerr == nil && rec.Owner.Token != k.token && k.free(rec.Owner):
			// Another daemon released this conversation's file, or left
			// it behind, and this one is about to write over it. Its state
			// is kept rather than lost: brought back here while this
			// daemon runs, written beside this one's own at its stop.
			if released {
				state = k.merge(state, rec.State)
			} else {
				k.takeOne(conv, path, k.free)
			}
			delete(k.written, conv)
		case errors.Is(rerr, os.ErrNotExist):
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
			k.removeOwn(conv)
			delete(k.written, conv)
		}
	}
}

// removeOwn removes a conversation's file if this daemon wrote it last.
func (k *restoreKeeper[T]) removeOwn(conv string) {
	path := filepath.Join(k.dir, conv+".json")
	if rec, err := k.read(path); err == nil && rec.Owner.Token == k.token {
		_ = os.Remove(path)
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
		werr = os.Rename(name, path)
	}
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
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
	if d.restoreStarted {
		d.restoreMu.Unlock()
		return
	}
	d.restoreStarted = true
	var ssh *restoreKeeper[sshterm.SavedConv]
	var tabs *restoreKeeper[browser.SavedTabs]
	if d.SSH != nil && d.SSHRestoreDir != "" {
		ssh = newRestoreKeeper(d.SSHRestoreDir, d.SSH.Restorable, d.restoreSSHConv, mergeSSH)
		d.sshKeeper = ssh
	}
	if d.Browser != nil && d.BrowserRestoreDir != "" {
		tabs = newRestoreKeeper(d.BrowserRestoreDir, d.browserRestorable, d.queueBrowserConv, mergeTabs)
		d.browserKeeper = tabs
	}
	d.restoreMu.Unlock()
	if ssh != nil {
		ssh.start(d.Loop.Config.SSHRestoreLive(), predecessor)
	}
	if tabs != nil {
		tabs.start(d.Loop.Config.BrowserRestoreLive(), predecessor)
	}
}

// ReleaseRestore writes this daemon's terminals and tabs one last time,
// released for the next daemon to take, and stops keeping them. Called
// before they are closed, by a clean stop and by Retire. Nothing when
// keeping never began.
func (d *Daemon) ReleaseRestore() {
	d.restoreMu.Lock()
	ssh, tabs := d.sshKeeper, d.browserKeeper
	d.restoreMu.Unlock()
	if ssh != nil {
		ssh.release()
	}
	if tabs != nil {
		tabs.release()
	}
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

func mergeSSH(ours, theirs sshterm.SavedConv) sshterm.SavedConv {
	ours.Terminals = append(ours.Terminals, theirs.Terminals...)
	return ours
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
			delete(d.browserPending, conv)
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
// was turned off.
func (d *Daemon) dropBrowserPending() {
	d.browserPendingMu.Lock()
	d.browserPending = nil
	d.browserPendingMu.Unlock()
}

// openBrowserPending opens a conversation's tabs taken from a restart,
// one at a time, in their order, and puts the one that was in front in
// front again. Each stays waiting until its tab is open, so a stop in the
// middle keeps the rest. A tab a deny rule blocks, or whose address is
// not one to open, is dropped; a browser that will not start leaves them
// all waiting for the next time a window shows the panel.
func (d *Daemon) openBrowserPending(conv string) {
	d.browserPendingMu.Lock()
	st, ok := d.browserPending[conv]
	if !ok || d.browserOpening[conv] {
		d.browserPendingMu.Unlock()
		return
	}
	if d.browserOpening == nil {
		d.browserOpening = map[string]bool{}
	}
	d.browserOpening[conv] = true
	d.browserPendingMu.Unlock()
	defer func() {
		d.browserPendingMu.Lock()
		delete(d.browserOpening, conv)
		d.browserPendingMu.Unlock()
	}()

	front := ""
	for i, tab := range st.Tabs {
		if !d.Loop.Config.BrowserLive() || !d.Loop.Config.BrowserRestoreLive() {
			return
		}
		id, err := d.openRestoredTab(conv, tab.URL)
		if err != nil && id == "" && !errors.Is(err, browser.ErrBlocked) && browserReopenable(tab.URL) {
			// No tab at all: the browser did not start, or went away.
			fmt.Fprintf(os.Stderr, "browser restore, conversation %s: %v\n", conv, err)
			return
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "browser restore, conversation %s, %s: %v\n", conv, tab.URL, err)
		}
		if i == st.Active && id != "" {
			front = id
		}
		d.browserPendingMu.Lock()
		cur, ok := d.browserPending[conv]
		if !ok || len(cur.Tabs) == 0 {
			d.browserPendingMu.Unlock()
			return
		}
		cur.Tabs = cur.Tabs[1:]
		cur.Active = max(cur.Active-1, 0)
		if len(cur.Tabs) == 0 {
			delete(d.browserPending, conv)
		} else {
			d.browserPending[conv] = cur
		}
		d.browserPendingMu.Unlock()
	}
	if front != "" {
		_ = d.Browser.ActivateTab(conv, front)
	}
}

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
