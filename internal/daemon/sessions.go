package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"localcode/internal/agent"
	"localcode/internal/events"
	"localcode/internal/hooks"
	"localcode/internal/session"
)

// admitTopLevel is the one door every top-level admission goes through:
// starting a turn, creating a conversation, forking one. It decides and
// registers in a single step, so delete-all cannot slip between the
// decision and the commit.
//
// One helper rather than the same flag read in each endpoint, because the
// endpoints are where this gets forgotten. Fork is the proof: it creates a
// user-visible conversation and had no check at all.
//
// Returns a release the caller must call, and false when the request was
// already answered with a 409.
func (d *Daemon) admitTopLevel(w http.ResponseWriter) (func(), bool) {
	release, ok := d.Loop.AdmitTopLevel()
	if !ok {
		writeError(w, http.StatusConflict, fmt.Errorf("every session is being deleted; try again in a moment"))
		return nil, false
	}
	// A hook for the tests that force the gap this window closes: the
	// moment after admission succeeds and before the thing being admitted
	// has committed. Nil in every build not running those tests.
	if topAdmitBarrier != nil {
		topAdmitBarrier()
	}
	return release, true
}

// topAdmitBarrier is test-only. See admitTopLevel.
var topAdmitBarrier func()

// forkSnapshotBarrier is test-only. It fires inside a fork's admission
// window, after the source snapshot has been read and before the
// destination is created. See handleForkSession.
var forkSnapshotBarrier func()

func (d *Daemon) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Agent string `json:"agent"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Agent == "" {
		req.Agent = "general-purpose"
	}
	// Delete-all is removing every session there is. Held open across the
	// creation rather than checked before it, so a delete cannot claim the
	// daemon in between and hand back an id it is about to remove.
	release, ok := d.admitTopLevel(w)
	if !ok {
		return
	}
	defer release()

	id := newSessionID()
	// Stamped with the workspace live at creation time. Switching the
	// workspace later doesn't rewrite existing sessions: the point of the
	// field is to say which project a conversation belongs to, which is
	// exactly what would be lost by keeping them all in sync.
	sess, err := d.Loop.Store.CreateSessionIn(id, "", req.Agent, d.Loop.GetProjectDir(), true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	if len(d.Loop.Config.Hooks) > 0 {
		// Fire-and-forget: session_start is purely a notification point
		// (e.g. log/announce a new session starting) — nothing to block.
		hooks.Run(r.Context(), d.Loop.Config.Hooks, hooks.EventSessionStart, sess.Workspace, map[string]any{
			"session_id": id,
			"agent":      req.Agent,
		})
	}

	writeJSON(w, http.StatusCreated, sess)
}

// handleForkSession starts a new session carrying a copy of another
// session's conversation, so a promising thread can be taken in two
// directions without either branch disturbing the other.
//
// The copy is the event log, verbatim: it is the single source of both
// what a client replays into the transcript and what RehydrateSession
// rebuilds the model's history from, so copying it gets both at once and
// keeps them consistent by construction.
//
// Refused while the source has a turn in flight. That is not politeness:
// a log caught mid-turn can end after a tool call was requested but
// before its result was recorded, and a history with a dangling tool call
// is one the provider rejects outright on the fork's very first message.
func (d *Daemon) handleForkSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	// A fork is a top-level conversation like any other, so it goes
	// through the same door — and it goes through *before* reading the
	// source, not just before creating the destination. The fork depends
	// on state: a window opened after the snapshot would let delete-all
	// run to completion against the source and then watch a conversation
	// reappear, copied from a log that no longer exists. Admission-first
	// gives the whole fork one linearization point: either it reads the
	// source inside the window and delete-all waits (and then removes the
	// fork too), or delete-all wins and the fork is refused before it has
	// read anything.
	release, ok := d.admitTopLevel(w)
	if !ok {
		return
	}
	defer release()
	// The copy names the source's dropped files, and a sweep of deleted
	// conversations' uploads waits for it to be on the fork's log.
	d.uploadsMu.RLock()
	defer d.uploadsMu.RUnlock()

	src, err := d.Loop.Store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	// The log is read with turns held off, not merely after a check that
	// none was running: a turn starting in that gap appends a tool call
	// whose result is not there yet, and a history with a dangling tool
	// call is exactly what this guard exists to keep out of the fork.
	var evs []events.Event
	busy, err := d.turns.whileSessionIdle(id, func() error {
		var err error
		evs, err = d.Loop.Store.Events(id, 0)
		return err
	})
	if busy {
		http.Error(w, "a turn is in progress; cancel or wait for it before forking", http.StatusConflict)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	// A hook for the test that forces the state-dependence gap: the
	// snapshot is captured, the destination does not exist yet. Nil in
	// every build not running that test.
	if forkSnapshotBarrier != nil {
		forkSnapshotBarrier()
	}

	// ParentID is deliberately left empty rather than pointing at the
	// source. It marks a background task's session, and anything with one
	// is filtered out of ListVisible — a fork is a top-level conversation
	// and has to appear in the list.
	newID := newSessionID()
	sess, err := d.Loop.Store.CreateSessionIn(newID, "", src.Agent, src.Workspace, true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// A fork is a verbatim copy, and how hard the model is asked to think
	// is part of what it is copying: agent and workspace already come
	// over, and a fork that quietly reasons less than the conversation it
	// was taken from is a difference nobody asked for and nothing shows.
	// Both shapes, because a conversation that set a level before it was
	// per model carries it in the old field. The levels came through
	// SetSessionEffort when they were set, so nothing here bypasses a
	// check.
	for model, level := range src.Efforts {
		if _, err := d.Loop.Store.SetEffort(newID, model, level); err != nil {
			break
		}
	}
	if src.Effort != "" {
		_, _ = d.Loop.Store.SetEffort(newID, "", src.Effort)
	}
	// And which model it answers on, for exactly the same reason: a fork
	// that quietly went back to the agent's own model would be answering
	// as something else, with nothing on screen saying so.
	for agentName, profile := range src.Profiles {
		if _, err := d.Loop.Store.SetSessionProfile(newID, agentName, profile); err != nil {
			break
		}
	}

	// The first line of the fork's transcript says what it is.
	//
	// A fork is a verbatim copy, so the two conversations read identically
	// and neither says which is which — "is 'fork of X' the copy or the
	// original?" is a fair question with nothing on screen to answer it.
	// It goes in ahead of the copied events so it reads as a heading, and
	// rehydration ignores it, so the model is not told it is a copy.
	sourceName := src.Title
	if sourceName == "" {
		sourceName = src.ID
	}
	// "copied" is how many events after this one are the copy, so a total
	// across conversations counts the calls in them once, under the
	// conversation that made them.
	copied := 0
	for _, ev := range evs {
		if ev.Type != events.TypeSessionRenamed {
			copied++
		}
	}
	if _, err := d.Loop.Store.Append(newID, events.TypeSessionForked, map[string]any{
		"from":       src.ID,
		"from_title": sourceName,
		"copied":     copied,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("record the fork: %w", err))
		return
	}

	var seqs agent.SeqMap
	for _, ev := range evs {
		// session.renamed describes the *source's* title, which the fork
		// does not share — copying it would put a claim in the fork's log
		// that it had been renamed to the original's name, and make every
		// client reload the session list on replay for nothing. It is
		// metadata about a session, not part of the conversation.
		if ev.Type == events.TypeSessionRenamed {
			continue
		}
		// Seq is reassigned by Append; the fork's log is its own sequence
		// starting at 1, which is what its clients' resume logic expects.
		// What a rewind or a redo names is reassigned with it; see
		// agent.SeqMap.
		copied, err := d.Loop.Store.Append(newID, ev.Type, agent.ForkData(ev, &seqs))
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Errorf("copy event log: %w", err))
			return
		}
		seqs.Add(ev.Seq, copied.Seq)
	}

	if title := forkTitle(src); title != "" {
		if updated, err := d.Loop.Store.SetTitle(newID, title); err == nil {
			sess = updated
		}
	}

	// Without this the fork would show the whole conversation in its
	// transcript while the model had never heard any of it — the exact
	// split-brain a restart used to cause before rehydration existed.
	d.Loop.RehydrateSession(newID)

	writeJSON(w, http.StatusCreated, sess)
}

// forkTitle names the copy after its source without stacking a prefix per
// fork, so forking a fork stays readable instead of growing
// "fork of fork of fork of ...".
func forkTitle(src *session.Session) string {
	base := src.Title
	if base == "" {
		base = src.ID
	}
	if strings.HasPrefix(base, "fork of ") {
		return base
	}
	return "fork of " + base
}

// askingSessions is every session stopped for a person. Asking is the
// other half of "what is this session doing". Busy says the model is
// working; asking says it stopped and is waiting for a person, which is
// the one state a client should draw differently because it is the one
// the person can do something about.
func (d *Daemon) askingSessions() map[string]bool {
	asking := d.Broker.Asking()
	// The model's own question stops a session for a person as much as a
	// permission request does, and draws the same.
	for id := range d.Loop.Input.Asking() {
		if asking == nil {
			asking = map[string]bool{}
		}
		asking[id] = true
	}
	// So does an SSH terminal waiting for a host key or a password.
	if d.SSH != nil {
		for id := range d.SSH.Asking() {
			if asking == nil {
				asking = map[string]bool{}
			}
			asking[id] = true
		}
	}
	return asking
}

// handleListSessions returns every top-level (visible) session, newest
// first, so a client can offer "resume an existing session" instead of
// always starting a new one.
// handleListSessions lists the visible sessions, each decorated with
// whether a turn is running in it.
//
// Decorated here rather than stored on the session, because "is it
// working right now" is a fact about this process and not about the
// conversation — it must not be persisted, and it must be right on a
// fresh page load, which is what a client cannot get from the live
// activity events alone.
func (d *Daemon) handleListSessions(w http.ResponseWriter, r *http.Request) {
	busy := map[string]bool{}
	for _, id := range d.turns.running() {
		busy[id] = true
	}
	// A session the daemon this one replaced is still finishing a turn
	// in is busy too, although no turn runs here. Answering idle for it
	// told a client whose stream had reconnected to this daemon that its
	// turn was lost, while the old one was still writing the answer.
	for id := range d.sessionsOwnedElsewhere() {
		busy[id] = true
		// And the conversation it works for, when it is a task's: see
		// ownedElsewhereFor.
		busy[d.Loop.TopLevelSession(id)] = true
	}
	asking := d.askingSessions()
	type listed struct {
		session.Session
		Busy   bool `json:"busy"`
		Asking bool `json:"asking"`
		// Tasks counts the tasks still running for the session, which
		// is working while any is, whether or not its own turn is.
		Tasks int `json:"tasks"`
	}
	// ?archived=1 asks for the other list. One handler and one row shape,
	// so there is one place membership is decided and a client cannot get
	// two answers that disagree about what a session is. Nothing is ever
	// busy in the archive, and saying so costs nothing.
	sessions := d.Loop.Store.ListVisible()
	if r.URL.Query().Get("archived") != "" {
		sessions = d.Loop.Store.ListArchived()
	}
	out := make([]listed, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, listed{Session: s, Busy: busy[s.ID], Asking: asking[s.ID], Tasks: d.Tasks.RunningFor(s.ID)})
	}
	writeJSON(w, http.StatusOK, out)
}

// Archiving and retrieving.
//
// The order below is the whole of the correctness, and every step of it is
// a claim rather than a check. Deciding that nothing is running and then
// archiving leaves an interval a turn can start inside, which is the shape
// of defect internal/agent/lifecycle.go exists to have removed.
//
//  1. admitTopLevel, so an archive cannot interleave with delete-all and
//     write a meta file for a session whose files have just been removed.
//     restoreOne opens the log with O_CREATE, so such a file comes back at
//     the next restart as an empty conversation.
//  2. beginExclusive, which takes the session's turn slot and refuses
//     injection, so no turn can start and no message can be queued for a
//     turn that will never exist.
//  3. ClaimSessionTree, so a spawn already past its parent check cannot be
//     missed, and released only after the flag is written.
//  4. and 5. Refuse, rather than stop, while a background task or a
//     scheduled run is going. Delete kills that work because the records
//     are about to go away; archiving has no such excuse, and killing work
//     nobody asked to kill is exactly the silent side effect this codebase
//     refuses elsewhere.
func (d *Daemon) handleArchiveSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	release, ok := d.admitTopLevel(w)
	if !ok {
		return
	}
	defer release()

	_, cancel := context.WithCancel(r.Context())
	defer cancel()
	if !d.turns.beginExclusive(id, cancel) {
		writeError(w, http.StatusConflict, fmt.Errorf(
			"session %s has a turn in progress; answer or cancel it first", id))
		return
	}
	defer d.turns.end(id)

	ids, releaseTree := d.Loop.ClaimSessionTree(id)
	defer releaseTree()

	if d.Tasks != nil {
		if running := d.Tasks.RunningIn(ids); len(running) > 0 {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error": fmt.Sprintf("session %s has %d background task(s) still running; "+
					"wait for them or cancel them first", id, len(running)),
				"tasks": running,
			})
			return
		}
	}
	// A turn somebody started in the session of a task or of a scheduled
	// run: what the session holds in memory is released below, and the
	// turn is using it.
	if busy := d.busyUnder(id, ids); busy != "" {
		writeError(w, http.StatusConflict, fmt.Errorf(
			"%s, a background task or scheduled run of session %s, has a turn in progress; answer or cancel it first", busy, id))
		return
	}
	if d.Loop.Schedules != nil {
		// A background task can book work of its own.
		var running []string
		for _, sid := range ids {
			running = append(running, d.Loop.Schedules.RunningIn(sid)...)
		}
		if len(running) > 0 {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error": fmt.Sprintf("session %s has %d scheduled run(s) in progress; "+
					"wait for them to finish", id, len(running)),
				"schedules": running,
			})
			return
		}
	}

	sess, err := d.Loop.Store.Archive(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeError(w, http.StatusBadRequest, err)
		return
	}

	// The memory an idle conversation was holding, and its background
	// tasks' and scheduled runs', whose logs the store has just put away.
	// Recoverable: a history is replayed from the event log when the
	// conversation is retrieved, or a message is sent to the task.
	for _, sid := range ids {
		d.Loop.ReleaseSessionMemory(sid)
	}
	// Its browser tabs, and those of everything under it, are not kept:
	// a page left running on the shelf goes on loading, timing out and
	// holding its logins for a conversation nobody is in. Retrieving it
	// starts with no tab, as a new conversation does.
	d.closeBrowserTabs(ids)
	// Its SSH connections close too: a shell kept open on another machine
	// for a conversation on the shelf is a login nobody is watching.
	d.closeSSH(ids, "the conversation was archived")
	d.closeRDP(ids)
	// And its apps: a window the model can work in, for a conversation
	// nobody is in.
	d.closeApps(ids, false)
	// The timers are left alone on purpose. A booking has never run a
	// turn in an archived conversation — Scheduler.fire looks at the
	// parent and marks the row missed on sight — so an armed timer on
	// the shelf is harmless, and it is what writes that row at the
	// moment it was booked for, which is the accurate one. Taking the
	// timers away here would move the row to whenever somebody happens
	// to retrieve the conversation, and give a conversation nobody
	// retrieves no row at all.
	//
	// What does change is a restart: startup no longer walks the shelf,
	// so a booking archived before it is not armed again and its moment
	// passes unmarked until the conversation comes back. See
	// handleRetrieveSession.
	d.announceArchived(id, true)
	writeJSON(w, http.StatusOK, sess)
}

// busyUnder is a session of ids other than id with a turn going that
// somebody started in it, or "". ids is id's claimed tree.
func (d *Daemon) busyUnder(id string, ids []string) string {
	for _, busy := range d.turns.anyBusy(ids) {
		if busy != id {
			return busy
		}
	}
	return ""
}

func (d *Daemon) handleRetrieveSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	release, ok := d.admitTopLevel(w)
	if !ok {
		return
	}
	defer release()

	// Nothing can be running in an archived session, so this is not
	// guarding against a turn. It serialises against a concurrent archive,
	// which costs one mutex and removes the only way the two could cross.
	_, cancel := context.WithCancel(r.Context())
	defer cancel()
	if !d.turns.beginExclusive(id, cancel) {
		writeError(w, http.StatusConflict, fmt.Errorf("session %s is busy", id))
		return
	}
	defer d.turns.end(id)

	sess, err := d.Loop.Store.Retrieve(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	// The history archiving released. Rebuilt from the event log, which is
	// why releasing it was safe. This is also the read that a shelved
	// log has been waiting for: nothing has touched it since the
	// daemon started.
	//
	// Its background tasks' come back with the next message sent to one
	// (Loop.recall). Not here: a turn can be running in a task, and it was
	// left with a history the log did not have all of yet.
	d.Loop.RehydrateSession(id)
	// And the books, from the same log. Startup skips the shelf, so for
	// a conversation archived before the last restart this is the only
	// place its rows come back — and a moment that passed while it was
	// on the shelf is marked missed here, with the reason it was.
	//
	// The whole tree, because a background task can book work of its
	// own and its rows are keyed by the child's session id.
	if d.Loop.Schedules != nil {
		ids, releaseTree := d.Loop.ClaimSessionTree(id)
		d.Loop.Schedules.RestoreRetrieved(ids, time.Now())
		releaseTree()
	}
	d.announceArchived(id, false)
	writeJSON(w, http.StatusOK, sess)
}

// announceArchived tells every client that a conversation moved between
// the two lists.
//
// Daemon-wide rather than an entry in the session's own log, because the
// clients that need to know are the ones whose session list is about to
// change, and a session-log event reaches only those already looking at
// the conversation that is disappearing from it.
func (d *Daemon) announceArchived(id string, archived bool) {
	d.daemonEvents.send(events.Event{
		Type: events.TypeSessionArchived,
		Data: map[string]any{"session": id, "archived": archived},
	})
}

// announceDeleted tells every client a conversation is gone, for the same
// reason announceArchived exists: the list that has to change is on
// clients that may not be looking at it.
func (d *Daemon) announceDeleted(ids ...string) {
	for _, id := range ids {
		d.daemonEvents.send(events.Event{
			Type: events.TypeSessionDeleted,
			Data: map[string]any{"session": id},
		})
	}
}

func (d *Daemon) handleGetSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, err := d.Loop.Store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

// handleDeleteSession removes a session, everything it launched, and all
// of their persisted logs.
//
// The contract is the whole tree, and it is the tree because that is what
// the user is pointing at. A background task runs in a session of its
// own, invisible and unlisted, and deleting only the conversation left
// every one of those behind: still running, still able to edit files, and
// still on disk, one log per task per delete, unreachable through any
// list. "Delete this conversation" now means the conversation and the work
// it started.
//
// The order matters and is the reverse of what it was. Stop first, wait
// for it, and only then remove the records, so nothing is still writing
// to a log that has just been closed.
//
// Two guards, because they cover different things. Claiming the session
// as busy refuses a delete while a turn is in flight, and stops one from
// starting during the delete; that covers the visible session's own turn
// and any synchronous delegation underneath it, which runs inside that
// same turn. StopSessionTree covers the background children, which outlive
// turns by design and which no turn registry knows about.
//
// The session is claimed rather than held under the tracker's mutex,
// because stopping a background task means waiting for a model turn to
// unwind. Holding that mutex for the length of a provider call would
// freeze every other session's turn on the daemon.
func (d *Daemon) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	// Nothing is going to run under this cancel func; it is here because
	// claiming the session is what the tracker's turn slot means, and a
	// claim nobody can cancel would strand the session if this handler
	// died. The deferred end releases it either way.
	//
	// Exclusive, as archive's is: a message arriving during the delete is
	// refused, where a plain claim accepted it for a turn that would never
	// run and answered 202. (Found by review.)
	_, cancel := context.WithCancel(r.Context())
	defer cancel()
	if !d.turns.beginExclusive(id, cancel) {
		writeError(w, http.StatusConflict, fmt.Errorf("session %s has a turn in progress", id))
		return
	}
	defer d.turns.end(id)

	// Read before the delete, because after it there is nothing to read.
	// A background task's session is a child, and its parent's log is
	// where the row in the task panel comes from.
	sess, err := d.Loop.Store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	parentID := sess.ParentID

	// Claim the tree, stop the work, wait for it, and only then remove
	// what it was writing to. The claim is released last, after the
	// records are gone: releasing it between the last task stopping and
	// the sessions being deleted would reopen admission into a tree that
	// is half deleted.
	//
	// Refused, before anything is stopped, while a turn somebody started
	// runs in a session under this one, as archiving and deleting a
	// booking are: nothing here stops that turn, and it went on in a
	// conversation that was gone.
	ids, release := d.Loop.ClaimSessionTree(id)
	defer release()
	if busy := d.busyUnder(id, ids); busy != "" {
		writeError(w, http.StatusConflict, fmt.Errorf("%s, a background task or scheduled run of session %s, has a turn in progress", busy, id))
		return
	}
	d.Loop.StopClaimed(ids)

	// Gone already is gone: a scheduled run that ends by itself while this
	// waits for it is deleted by its booking, when that keeps none.
	if err := d.Loop.Store.DeleteTree(id); err != nil && !strings.Contains(err.Error(), "not found") {
		writeError(w, http.StatusNotFound, err)
		return
	}

	// Tell the parent its task is gone.
	//
	// The panel's rows are built from the parent's own task.spawned and
	// task.status events, which is what makes them survive a reload. So
	// deleting the child alone removes the conversation and leaves the
	// row: it would come back on the next replay, pointing at a session
	// that no longer exists. Recording the removal where the row comes
	// from is what makes it stay gone.
	//
	// A status rather than a new event type, because every client already
	// reads task.status and an unknown status is ignored by one that has
	// not learned this one.
	if parentID != "" {
		d.Loop.Store.Append(parentID, events.TypeTaskStatus, map[string]any{
			"task_id": id,
			"status":  "deleted",
		})
	}
	d.forgetDeleted(ids)
	w.WriteHeader(http.StatusNoContent)
}

// forgetDeleted drops what the daemon still holds for sessions that have
// just been deleted, and tells every client. A session can have
// unanswered permission prompts of its own, and work booked for later
// that must not fire into a conversation that is gone.
func (d *Daemon) forgetDeleted(ids []string) {
	for _, sid := range ids {
		d.Broker.ForgetSession(sid)
		if d.Loop.Schedules != nil {
			d.Loop.Schedules.ForgetSession(sid)
		}
	}
	d.closeBrowserTabs(ids)
	d.closeSSH(ids, "the conversation was deleted")
	d.closeRDP(ids)
	d.closeApps(ids, true)
	d.forgetUploads(ids)
	d.announceDeleted(ids...)
}

// closeBrowserTabs closes the browser tabs of every session in ids. Each
// close waits its turn behind its own session's browser work, in the
// background: the handler that deletes or archives waits on no page, and
// a page slow to close in one session holds up none of the others.
func (d *Daemon) closeBrowserTabs(ids []string) {
	if d.Browser == nil {
		return
	}
	for _, sid := range ids {
		d.Browser.CloseTab(sid)
	}
}

// handleDeleteAllSessions wipes every session (visible and background-task
// children alike) — the "delete all" bulk action. Refuses if ANY session
// has a turn in-flight, same guard as a single delete, so a running turn
// never writes to a session whose file handle just got closed out from
// under it.
func (d *Daemon) handleDeleteAllSessions(w http.ResponseWriter, r *http.Request) {
	sessions := d.Loop.Store.AllSessions()

	ids := make([]string, len(sessions))
	for i, s := range sessions {
		ids[i] = s.ID
	}
	// The barrier goes up before the busy check, not after.
	//
	// It used to be the other way round: check nothing is busy, release
	// the tracker lock, then spend however long it takes to stop the
	// background work, then delete. A message arriving in that interval
	// started a turn the check had already passed, and DeleteAll closed
	// its log while it was still writing to it. Claiming first means the
	// check answers a question that stays answered: nothing new can start
	// anywhere until this returns.
	release := d.Loop.StopEverything(nil)
	defer release()

	// A hook for the test that pins the ordering above: it runs at the
	// moment the busy check is evaluated and asserts the barrier is
	// already up. Nil in every build that is not running that test.
	if deleteAllProbe != nil {
		deleteAllProbe()
	}

	if busyIDs := d.turns.anyBusy(ids); len(busyIDs) > 0 {
		writeError(w, http.StatusConflict, fmt.Errorf("sessions with a turn in progress: %v", busyIDs))
		return
	}

	// Re-read under the claim rather than trusting the snapshot taken
	// before it: a session created between the two is one DeleteAll would
	// remove and this cleanup would miss.
	current := d.Loop.Store.AllSessions()
	currentIDs := make([]string, len(current))
	for i, s := range current {
		currentIDs[i] = s.ID
	}
	d.Loop.StopClaimed(currentIDs)

	if err := d.Loop.Store.DeleteAll(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for _, sid := range currentIDs {
		d.Broker.ForgetSession(sid)
		if d.Loop.Schedules != nil {
			d.Loop.Schedules.ForgetSession(sid)
		}
	}
	d.closeBrowserTabs(currentIDs)
	d.closeSSH(currentIDs, "the conversation was deleted")
	d.closeRDP(currentIDs)
	d.closeApps(currentIDs, true)
	d.forgetUploads(currentIDs)
	d.announceDeleted(currentIDs...)
	w.WriteHeader(http.StatusNoContent)
}

// deleteAllProbe is test-only. See handleDeleteAllSessions.
var deleteAllProbe func()

// handleReorderSessions records the order the session panel was dragged
// into. Cosmetic, and persisted with the rest of a session's metadata, so
// an arrangement survives a restart — an order that had to be redone every
// time the daemon came back would not be worth making.
func (d *Daemon) handleReorderSessions(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := d.Loop.Store.SetOrder(req.IDs); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleSwitchAgent changes which agent a session sends future messages
// as — mid-conversation history is untouched, only the model/system
// prompt/tool scope used for the *next* message changes. This is what
// backs Tab-cycling in the TUI (plan -> build) or the Web UI's agent
// selector, and the /agent slash command in both.
func (d *Daemon) handleSwitchAgent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, err := d.Loop.Store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if refuseArchived(w, sess) {
		return
	}

	var req struct {
		Agent string `json:"agent"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// Against the same set the listing offers, so a name a client was
	// just shown can actually be chosen. Checking Config.Agents alone is
	// what made the specialists visible to delegation and unreachable by
	// hand.
	if _, ok := d.selectableAgents(r.Context())[req.Agent]; !ok {
		writeError(w, http.StatusBadRequest, fmt.Errorf("unknown agent %q", req.Agent))
		return
	}

	sess, err = d.Loop.Store.SetAgent(id, req.Agent)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	_, appendErr := d.Loop.Store.Append(id, events.TypeAgentSwitched, map[string]any{"agent": req.Agent})
	logAppend(id, events.TypeAgentSwitched, appendErr)
	// A different agent is usually a different profile, and a different
	// profile is a different model — and the reasoning level is kept per
	// model, with a list of levels that is also per model. Announced from
	// here so every client redraws from one place: without it the control
	// went on showing the level and the steps of the model it had just
	// left, which on a family with one switch is a dial that does
	// nothing.
	d.announceEffort(id)
	// The model this conversation answers on is kept per agent too, and
	// the status lines name it next to the agent — so the new agent's
	// view is announced from the same place, for the same reason. The
	// view carries which agent it belongs to, which is what lets each
	// client tell a stale cached choice from the one in force.
	d.Loop.AnnounceModel(id)

	writeJSON(w, http.StatusOK, sess)
}

// handleRenameSession sets a session's cosmetic Title (session picker
// display only — resolution/resumption is always by ID).
func (d *Daemon) handleRenameSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := d.Loop.Store.Get(id); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}

	var req struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	sess, err := d.Loop.Store.SetTitle(id, req.Title)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	_, appendErr := d.Loop.Store.Append(id, events.TypeSessionRenamed, map[string]any{"title": req.Title})
	logAppend(id, events.TypeSessionRenamed, appendErr)

	writeJSON(w, http.StatusOK, sess)
}

// refuseArchived answers a request aimed at a conversation that has been
// put away, and reports whether it did.
//
// 403 and never 409, which is the whole reason this is one function rather
// than five copies of a status code. Both clients key on the status alone:
// client.IsBusy and the Web UI's api.js both read 409 as "a turn is
// running", and both respond by queueing the prompt and waiting for a
// turn.done that an archived session will never produce. A 409 here would
// reproduce a defect this changelog already records once.
func refuseArchived(w http.ResponseWriter, sess *session.Session) bool {
	if sess == nil || sess.ArchivedAt == nil {
		return false
	}
	writeError(w, http.StatusForbidden,
		fmt.Errorf("this conversation is archived; retrieve it before working in it"))
	return true
}
