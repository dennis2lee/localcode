package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"localcode/internal/events"
)

// Handing a daemon to a newer version of itself, without the TUI on top
// of it noticing.
//
// The TUI is an HTTP client, even in the default mode where it shares a
// process with the daemon: it dials the loopback address like any other
// client. So the daemon under it can be replaced the way a web server is
// replaced without dropping connections — the new one is started with
// the listening socket already open, begins accepting, and the old one
// stops accepting and finishes what it was doing. The screen never
// clears, because nothing that draws it was replaced.
//
// The one thing two daemons must never do is write the same session at
// the same time. Each keeps the log in memory and hands out sequence
// numbers from a counter, so a second writer would either collide on a
// number or append to a copy the first one no longer has. The old daemon
// therefore publishes which sessions it is still writing — the ones with
// a turn or a background task — and the new one refuses those with the
// same 409 the clients already queue on, until the old one releases
// them. A released session is re-read from disk before the new daemon
// writes it, because its copy dates from before the old one finished.

// handoffFile is the manifest, in the sessions directory so both
// processes find it by the one path they share.
const handoffFile = ".handoff.json"

// handoffManifest is what the retiring daemon publishes while it drains.
type handoffManifest struct {
	// PID is the retiring daemon's, so a stale file from a process that
	// died mid-drain does not lock its sessions forever.
	PID int `json:"pid"`
	// Sessions it is still writing.
	Sessions []string `json:"sessions"`
}

// ErrOwnedElsewhere says a session is still being written by the daemon
// this one replaced.
var ErrOwnedElsewhere = errors.New("still being finished by the previous localcode")

// OwnedSessions reports every session this daemon is still writing: one
// with a turn in flight, one with a background task, and one a task
// will report back to when it ends.
func (d *Daemon) OwnedSessions() []string {
	set := map[string]bool{}
	for _, id := range d.turns.running() {
		set[id] = true
	}
	if d.Tasks != nil {
		for _, id := range d.Tasks.Running() {
			set[id] = true
		}
		for _, id := range d.Tasks.RunningParents() {
			set[id] = true
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (d *Daemon) handoffPath() string {
	dir := d.Loop.Store.Dir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, handoffFile)
}

// publishOwned writes the manifest, or removes it when nothing is owned.
// Written whole and renamed into place, so the other daemon never reads
// half a list.
//
// Removed and renamed with a retry while the file is held: the other
// daemon reads it on every check, and on Windows a file another process
// has open cannot be removed or replaced (a sharing violation, seen in a
// test on the Windows runner). The last publish of a retiring daemon that
// failed so left its sessions listed for the successor, which refused to
// write them while the old process lived.
func (d *Daemon) publishOwned() error {
	path := d.handoffPath()
	if path == "" {
		return nil
	}
	owned := d.OwnedSessions()
	if len(owned) == 0 {
		err := removeHeld(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	data, err := json.Marshal(handoffManifest{PID: os.Getpid(), Sessions: owned})
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return renameHeld(tmp, path)
}

// ownedElsewhere reports whether the daemon this one replaced is still
// writing the session. Read from disk on every call: the file is tiny,
// it changes as the other daemon finishes turns, and caching it would be
// caching the one fact that is supposed to change.
func (d *Daemon) ownedElsewhere(sessionID string) bool {
	return d.sessionsOwnedElsewhere()[sessionID]
}

// sessionsOwnedElsewhere is every session the daemon this one replaced
// is still writing, read once. See ownedElsewhere.
func (d *Daemon) sessionsOwnedElsewhere() map[string]bool {
	path := d.handoffPath()
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m handoffManifest
	if json.Unmarshal(data, &m) != nil || m.PID == os.Getpid() {
		return nil
	}
	if !pidAlive(m.PID) {
		// A retiring daemon that died mid-drain. Its sessions are nobody's
		// now, and a file that says otherwise would lock them forever.
		_ = os.Remove(path)
		return nil
	}
	owned := make(map[string]bool, len(m.Sessions))
	for _, id := range m.Sessions {
		owned[id] = true
	}
	return owned
}

// takeOwnership is what the new daemon does the first time it is about
// to write a session the old one has released: read the session again,
// because the copy it loaded at startup predates the old daemon's last
// writes to it, and rebuild the model's history from what was read.
// Clearing the session's state and re-reading only the log left the next
// turn sending the model none of the conversation.
//
// Once per session, tracked in memory. The manifest going away is the
// signal that the old daemon is done with all of them; a session it
// never listed needs no reload.
//
// A write that arrives while the re-read is running waits for it, and is
// told what it came to. The session used to be marked taken over before
// it was read, so a send that arrived during the read was let straight
// through and started a turn on the history the read had just cleared:
// the model was sent the new message and nothing before it. Marked only
// once the read has succeeded, so a failed one is tried again by the
// next write rather than written over.
func (d *Daemon) takeOwnership(sessionID string) error {
	d.takeoverMu.Lock()
	// Sessions the retiring daemon never listed were not being written
	// after this daemon loaded them, so their copies are current and
	// there is nothing to re-read.
	if !d.ownedAtStart[sessionID] || d.tookOver[sessionID] {
		d.takeoverMu.Unlock()
		return nil
	}
	if t := d.takingOver[sessionID]; t != nil {
		d.takeoverMu.Unlock()
		<-t.done
		return t.err
	}
	// The error stands until the re-read returns, so one that panics
	// (net/http recovers it) is not recorded as done, and the writes
	// waiting on it are let go rather than left waiting for good.
	t := &takeover{done: make(chan struct{}), err: errTakeoverUnfinished}
	if d.takingOver == nil {
		d.takingOver = map[string]*takeover{}
	}
	d.takingOver[sessionID] = t
	d.takeoverMu.Unlock()
	defer func() {
		d.takeoverMu.Lock()
		delete(d.takingOver, sessionID)
		if t.err == nil {
			if d.tookOver == nil {
				d.tookOver = map[string]bool{}
			}
			d.tookOver[sessionID] = true
		}
		d.takeoverMu.Unlock()
		close(t.done)
	}()

	// Outside the lock: a reload reads a file, and the gate runs this on
	// every write to every session.
	t.err = d.reread(sessionID)
	return t.err
}

// errTakeoverUnfinished is what the writes waiting on a takeover are told
// when its re-read never returned.
var errTakeoverUnfinished = errors.New("the session could not be re-read")

// takeover is one session's re-read while it runs: done closes when it
// ends, and err is what it came to.
type takeover struct {
	done chan struct{}
	err  error
}

// reread builds again, from the session's log as it is now, everything
// this daemon built from the copy it loaded at startup: the log itself,
// the model's history, the session's bookings, and the grants its
// answers made.
//
// Each was read once and kept, so each missed what the retiring daemon
// wrote during the drain. A booking made then was not listed and never
// fired here, and one cancelled then stayed armed. An "allow for this
// session" answered then was lost whenever a client had opened the
// session's permissions during the drain, because that read the grants
// from the older copy and they are not read twice.
func (d *Daemon) reread(sessionID string) error {
	if err := d.Loop.Store.Reload(sessionID); err != nil {
		return err
	}
	if takeoverBarrier != nil {
		takeoverBarrier()
	}
	d.Loop.ClearSessionState(sessionID)
	d.Loop.RehydrateSession(sessionID)
	if d.Loop.Schedules != nil {
		d.Loop.Schedules.Reread(sessionID, time.Now())
	}
	if d.Broker != nil {
		d.Broker.Reread(sessionID)
	}
	return nil
}

// takeoverBarrier is test-only. It fires inside a takeover, after the
// log has been re-read and before anything is built from it.
var takeoverBarrier func()

// noteOwnedAtStart records which sessions a daemon the manifest names is
// still writing, as construction finds them, so takeOwnership treats
// them as suspect. NoteTakeover adds what it reads later: a session
// released between the two reads was still being written after this
// daemon loaded it.
func (d *Daemon) noteOwnedAtStart() {
	owned := d.sessionsOwnedElsewhere()
	if len(owned) > 0 {
		d.takeoverMu.Lock()
		if d.ownedAtStart == nil {
			d.ownedAtStart = map[string]bool{}
		}
		for id := range owned {
			d.ownedAtStart[id] = true
		}
		d.takeoverMu.Unlock()
	}
}

// NoteTakeover records, at startup, which sessions the retiring daemon
// was still writing, so takeOwnership knows which copies are suspect.
// Called by the process that was started with an inherited listener,
// before it serves anything.
func (d *Daemon) NoteTakeover() {
	path := d.handoffPath()
	if path == "" {
		return
	}
	// Gone or unreadable reads as nothing listed: what construction
	// recorded still has to be watched.
	var m handoffManifest
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	d.takeoverMu.Lock()
	// Added to what construction found owned, not in place of it: a
	// session the old daemon released between the two reads was still
	// being written after this daemon loaded it, so its copy is suspect
	// all the same.
	if d.ownedAtStart == nil {
		d.ownedAtStart = map[string]bool{}
	}
	for _, id := range m.Sessions {
		d.ownedAtStart[id] = true
	}
	watch := len(d.ownedAtStart) > 0
	d.takeoverMu.Unlock()
	if watch {
		go d.watchTakeover()
	}
}

// takeoverPoll is how often a daemon that took over looks at the
// retiring one's manifest. The retiring daemon rewrites it at about the
// same rate as its sessions finish. A variable so tests need not wait.
var takeoverPoll = 250 * time.Millisecond

// watchTakeover follows the retiring daemon's manifest until it has let
// go of every session it listed at startup, and acts on each release
// the moment it happens rather than at the next write to the session.
//
// Two things were left undone until then. GET /api/sessions lists an
// owned session as busy, and nothing said when that stopped: a client
// that loaded the list went on showing it running. And a stream that had
// reconnected to this daemon during the drain never got what the old one
// wrote after this one loaded the session, its turn.done included, so a
// client waiting on that turn waited for good. A release now re-reads
// the session (takeOwnership, which ends its streams so they resume
// against the whole log) and tells every client it is idle.
//
// It ends when nothing is left owned. The retiring daemon exits after
// its drain deadline at the latest, and a manifest whose pid is gone
// counts as released, so this does not outlive the handoff.
func (d *Daemon) watchTakeover() {
	d.takeoverMu.Lock()
	waiting := make(map[string]bool, len(d.ownedAtStart))
	for id := range d.ownedAtStart {
		waiting[id] = true
	}
	d.takeoverMu.Unlock()
	for len(waiting) > 0 {
		time.Sleep(takeoverPoll)
		owned := d.sessionsOwnedElsewhere()
		for id := range waiting {
			if owned[id] {
				continue
			}
			delete(waiting, id)
			if err := d.takeOwnership(id); err != nil {
				fmt.Fprintf(os.Stderr, "handoff: could not re-read session %s: %v\n", id, err)
			}
			// Not when a turn has already begun here: a write to the
			// session claims it the moment the old daemon lets go, which
			// can be before this poll sees the release, and that turn
			// announced itself busy when it began.
			if len(d.turns.anyBusy([]string{id})) > 0 {
				continue
			}
			d.announceActivity(id)
		}
	}
}

// claimSession is the check every write path to a session goes through
// on a daemon that took over: refuse while the old daemon still owns it,
// and re-read it the first time it is free.
func (d *Daemon) claimSession(sessionID string) error {
	if d.ownedElsewhere(sessionID) {
		return ErrOwnedElsewhere
	}
	return d.takeOwnership(sessionID)
}

// Retire is the retiring daemon's half: stop taking work, finish what is
// going, and say so on every stream.
//
// The listener has already been handed to the new daemon and closed
// here by the time this runs, so no new connection reaches this process;
// what remains is the turns and tasks already inside it, and the streams
// clients are holding. Those get one event naming the replacement, so a
// client reconnects now rather than at its next retry, and then the
// streams end the way a lagging one does. The manifest is rewritten as
// each owned session finishes, so the new daemon can start on it without
// waiting for the whole drain.
//
// Reports whether everything finished before ctx ended.
// PublishOwned writes what this daemon is still working on, for the
// successor to read before it starts serving.
//
// Called before the successor is spawned, which is the only ordering that
// works. The successor reads the file in NoteTakeover, on its way up and
// before it announces itself; the parent used to write it in Retire,
// which runs after the parent has waited for that announcement. The read
// strictly preceded the write, every time, so the successor always
// started believing nothing was owned — and then never re-read a session
// the old daemon had gone on writing after the handoff began. Everything
// typed while the new version was starting disappeared from the
// conversation, and the successor's next append reused sequence numbers
// already in the file, which breaks `since=` replay and Last-Event-ID
// resume for that session permanently.
func (d *Daemon) PublishOwned() error { return d.publishOwned() }

func (d *Daemon) Retire(ctx context.Context, newVersion string, newPID int) bool {
	if d.Loop.Schedules != nil {
		d.Loop.Schedules.Disarm()
	}
	if err := d.publishOwned(); err != nil {
		fmt.Fprintf(os.Stderr, "handoff: could not publish owned sessions: %v\n", err)
	}
	d.daemonEvents.send(events.Event{
		Type: events.TypeDaemonReplaced,
		Data: map[string]any{"version": newVersion, "pid": newPID},
	})

	// Re-publish as sessions finish. The tracker's change hook is the
	// natural place, but it is one function and it is already taken, so
	// a short poll does the same job with nothing to unwire afterwards.
	stopWatch := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stopWatch:
				return
			case <-tick.C:
				_ = d.publishOwned()
			}
		}
	}()

	done := d.Loop.Drain(ctx)

	// Drain is not the whole of "nothing is still running".
	//
	// It waits on admission windows and background tasks, and a turn's
	// admission window closes the moment the turn is registered:
	// handleSendMessage releases it, answers 202, and leaves the turn to a
	// goroutine. So Drain returned in under a millisecond with a reply
	// still being written, and everything below ran underneath it.
	//
	// Two things followed, and both were reported. The session stayed in
	// .handoff.json — the re-publish loop was stopped right here and
	// nothing else ever writes that file — so the successor answered 409
	// "still being finished by the previous localcode" for that
	// conversation for the life of the window, forever rather than "in a
	// moment". And once the store below was closed under the running
	// turn, the model's answer was appended to a nil file handle and
	// dropped without a word.
	turnsDone := d.waitForTurns(ctx)

	// The SSH terminals and browser tabs go to the successor now, and not
	// before: a turn that was draining may have been working in one.
	// Released first, so the successor's watch takes them, then closed,
	// so the two daemons do not hold the same shells for longer than it
	// takes to reconnect, and the successor can start its own browser on
	// the profile this one's holds.
	d.ReleaseRestore()
	if d.SSH != nil {
		d.SSH.CloseAll("localcode restarted for an update", true)
	}
	if d.Browser != nil {
		d.Browser.Close()
	}

	close(stopWatch)
	wg.Wait()
	if err := d.publishOwned(); err != nil {
		fmt.Fprintf(os.Stderr, "handoff: could not clear owned sessions: %v\n", err)
	}
	d.Loop.Store.EndAllStreams()
	// And let go of the session logs.
	//
	// A daemon used to own its files for as long as it ran, and that was
	// true until a handoff made two daemons exist at once. After one, the
	// retiring daemon is still a live process — the window, or the
	// terminal the TUI is in — holding every sessions/*.jsonl open, while
	// the successor is the one being asked to write and delete them. On
	// Windows a file cannot be removed while another process has it open,
	// so "delete session" answered:
	//
	//   remove ...\sessions\s-1788558914648805100.jsonl: The process
	//   cannot access the file because it is being used by another process
	//
	// Nothing is lost by closing here. The work has drained, the streams
	// have ended, and what this daemon owned has been published to the
	// successor; an append after this point would be a second writer on a
	// file the new daemon owns, which is worse than the event going
	// nowhere.
	//
	// Only when everything really finished. Giving up on a turn and then
	// closing the log under it is the silent-loss case above; a session
	// file left open costs a delete on Windows, which says so out loud.
	if turnsDone {
		d.Loop.Store.Close()
		// And of the conversations themselves. This daemon is not the one
		// anybody talks to from here on, and its process outlives it: the
		// window, or the terminal the TUI is in. The log of every
		// conversation and the history rebuilt from each stayed in that
		// process until it was closed. What still asks this daemon is
		// answered from the files, where the successor writes.
		for _, s := range d.Loop.Store.AllSessions() {
			d.Loop.ReleaseSessionMemory(s.ID)
		}
		d.Loop.Store.PutAway()
	} else {
		fmt.Fprintf(os.Stderr,
			"handoff: %d session(s) were still running at the deadline, so their logs stay open here\n",
			len(d.OwnedSessions()))
	}
	return done && turnsDone
}

// waitForTurns blocks until this daemon owns nothing that is still
// running, or ctx gives up.
//
// Separate from Loop.Drain because it asks a different question. Drain
// asks whether the parts of the daemon that take a claim have let go;
// this asks whether any conversation is still being written, which is
// what the successor needs to know before it takes one over and what this
// process needs to know before it closes the files.
func (d *Daemon) waitForTurns(ctx context.Context) bool {
	// Short, because this is the tail of an update somebody is watching,
	// and the manifest is kept current by the caller's own ticker.
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		if len(d.OwnedSessions()) == 0 {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}
	}
}

// handleShutdown stops this daemon at a client's request.
//
// It exists for one client: the TUI that used to be this daemon's own
// process and now is not, because the daemon under it was replaced. When
// that TUI exits, the daemon it left behind would otherwise run on with
// nothing attached to it. The same guard as installing: only where the
// client and the daemon share a machine.
func (d *Daemon) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if !d.AllowUpdateInstall {
		writeError(w, http.StatusForbidden, fmt.Errorf("this daemon is not one a client may stop"))
		return
	}
	if d.Shutdown == nil {
		writeError(w, http.StatusNotImplemented, fmt.Errorf("this daemon has no shutdown wired"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stopping": true})
	go func() {
		time.Sleep(restartDelay)
		d.Shutdown()
	}()
}

// ownershipGate refuses, with the 409 both clients queue on, any write to
// a session the daemon this one replaced is still finishing — and reads
// such a session again the first time it is free.
//
// In front of the mux rather than in each handler, because the rule is
// about the session and not about what is being done to it: renaming,
// archiving, booking work, answering a prompt and sending a message all
// append to the same log, and a handler added next month must not be the
// one that forgot. Reads are let through: the copy this daemon holds is
// complete up to the moment it started, which is what a client scrolling
// back is looking at, and the stream reconnects on its own once the
// session changes hands.
//
// The path is parsed here because the mux has not matched yet. Every
// session route is "/api/sessions/{id}" or "/api/sessions/{id}/..."; the
// list route has no id and is not a write to any one session.
func (d *Daemon) ownershipGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if id := sessionIDInPath(r.URL.EscapedPath()); id != "" {
				if err := d.claimSession(id); err != nil {
					if errors.Is(err, ErrOwnedElsewhere) {
						writeJSON(w, http.StatusConflict, map[string]any{
							"error": fmt.Sprintf("session %s is %v; it will be free in a moment", id, err),
						})
						return
					}
					writeError(w, http.StatusInternalServerError, fmt.Errorf("take over session %s: %w", id, err))
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sessionIDInPath is the {id} of a session route, or "" for any other
// path.
//
// Given the escaped path, which is what the mux routes on, and unescaped
// here. Read from the decoded path, "/api/sessions%2Fparent/rename" named
// session "parent" while the mux had no route for it: a write answered
// 404 still took that session over. (Found by review.)
func sessionIDInPath(path string) string {
	const prefix = "/api/sessions/"
	if !strings.HasPrefix(path, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(path, prefix)
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	id, err := url.PathUnescape(rest)
	if err != nil {
		return ""
	}
	return id
}
