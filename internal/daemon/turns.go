package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"unicode"

	"localcode/internal/agent"
	"localcode/internal/events"
	"localcode/internal/provider"
)

// turnTracker records which sessions currently have a turn in flight and
// how to cancel each one. A session is busy iff it has a cancel func
// registered — the previous design kept a separate `busy map[string]bool`
// alongside `cancels map[string]context.CancelFunc`, both under one lock,
// with a documented invariant that the two must never disagree about
// whether a turn is running. Folding "busy" into "has a cancel registered"
// makes that invariant true by construction instead of by convention.
type turnTracker struct {
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	// pending holds messages typed while a turn was running, in the order
	// they were sent. Under the same lock as cancels on purpose: "is a
	// turn running" and "can this text still be handed to it" have to be
	// answered together, or a message accepted a moment after the turn
	// decided to finish would sit in the queue forever.
	pending map[string][]string

	// noInject names the sessions whose slot is held by something that is
	// not a turn: an archive, and in time anything else that needs the
	// session to itself for a moment.
	//
	// It exists because inject is the fallback when begin loses, and a
	// message handed to a holder that will never run it is a message
	// dropped in silence. Under the same lock as cancels for the reason
	// pending is: "who holds this" and "may text be given to them" are one
	// question.
	noInject map[string]bool

	// ending names the sessions whose turn has given up its registration
	// and is writing its end (turn.done or turn.cancelled) into the log.
	// The channel is closed once the end is written. begin waits on it,
	// so the next turn's first event comes after the end of the one
	// before.
	//
	// Clients read a turn's end as the end of the turn that came before
	// it in the log: they put away a question still held at that point,
	// and the Web UI takes a stopped turn's permission request down. A
	// turn that began in the gap between giving up the registration and
	// writing the end could ask its own question first, and the end
	// written after it took that live question off screen.
	ending map[string]chan struct{}

	// onChange is called when a session starts or stops being busy, so
	// clients can show which conversations are working without polling.
	// Set once at construction; nil in tests that only exercise the
	// bookkeeping.
	onChange func(sessionID string, busy bool)
}

func newTurnTracker() turnTracker {
	return turnTracker{
		cancels:  map[string]context.CancelFunc{},
		pending:  map[string][]string{},
		noInject: map[string]bool{},
		ending:   map[string]chan struct{}{},
	}
}

// begin registers a turn for id and reports true, or reports false (and
// registers nothing) when one is already running — the caller turns that
// into a 409. A turn that is writing its end is waited for, not refused:
// the session is idle, and the wait lasts one log write.
func (t *turnTracker) begin(id string, cancel context.CancelFunc) bool {
	t.mu.Lock()
	t.awaitEnd(id)
	if _, running := t.cancels[id]; running {
		t.mu.Unlock()
		return false
	}
	t.cancels[id] = cancel
	t.mu.Unlock()
	t.changed(id, true)
	return true
}

// beginExclusive takes the session's slot for something that is not a
// turn, so nothing else can start one while it runs.
//
// Deciding and registering in one step, which is the whole point: asking
// "is a turn running" and then archiving is the check-then-act interval a
// turn can start inside. The caller must call end.
//
// Unlike begin, the slot refuses injection. A message arriving while an
// archive holds it must not be queued for a turn that will never exist;
// the caller answers it properly instead.
func (t *turnTracker) beginExclusive(id string, cancel context.CancelFunc) bool {
	t.mu.Lock()
	t.awaitEnd(id)
	if _, held := t.cancels[id]; held {
		t.mu.Unlock()
		return false
	}
	t.cancels[id] = cancel
	t.noInject[id] = true
	t.mu.Unlock()
	t.changed(id, true)
	return true
}

// holdUnder is beginExclusive for every session of ids but id, which the
// caller holds already: all of them, or none and one that has a turn
// going. The caller calls letGo either way.
//
// One held already by something that is no turn, a task being deleted from
// the panel, is passed over: no turn can start in it, and it is going too.
//
// Nothing is announced. These are the sessions under a conversation, which
// no client lists, and a conversation can have hundreds.
func (t *turnTracker) holdUnder(id string, ids []string) (letGo func(), busy string) {
	var held []string
	letGo = func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		for _, h := range held {
			delete(t.cancels, h)
			delete(t.noInject, h)
			delete(t.pending, h)
		}
	}
	for _, sid := range ids {
		if sid == id {
			continue
		}
		t.mu.Lock()
		t.awaitEnd(sid)
		_, taken := t.cancels[sid]
		exclusive := t.noInject[sid]
		if !taken {
			t.cancels[sid], t.noInject[sid] = func() {}, true
			held = append(held, sid)
		}
		t.mu.Unlock()
		if taken && !exclusive {
			return letGo, sid
		}
	}
	return letGo, ""
}

// changed announces that a session started or stopped being busy.
//
// Called outside the lock: the notifier fans out to every connected
// client, and holding the tracker's mutex across that would let one slow
// socket block every other session's turn from starting.
func (t *turnTracker) changed(id string, busy bool) {
	if t.onChange != nil {
		t.onChange(id, busy)
	}
}

// end clears id's registration once its turn is over, dropping anything
// still queued for it — used on the paths that abandon the turn
// (cancellation, a failed request), where nothing is left to deliver the
// queue to. The ordinary end of a turn goes through finishOrTake instead,
// which does not throw the queue away.
func (t *turnTracker) end(id string) { t.endWriting(id, nil) }

// endWriting is end for a turn that records its end: write appends
// turn.done or turn.cancelled, and nothing can begin in the session until
// it has. See ending.
func (t *turnTracker) endWriting(id string, write func()) {
	t.mu.Lock()
	delete(t.cancels, id)
	delete(t.noInject, id)
	delete(t.pending, id)
	t.writeEnd(id, write)
}

// writeEnd finishes a turn whose registration has just been cleared. It
// is entered with t.mu held and returns with it released. write, when
// there is one, runs outside the lock (it is a log write, and the lock is
// every session's), with id marked as ending so begin waits for it.
//
// Busy is announced false after the end is written. A client that sends
// its next message on seeing the end, or on seeing the session idle,
// reaches a begin that no longer waits.
func (t *turnTracker) writeEnd(id string, write func()) {
	if write != nil {
		done := make(chan struct{})
		t.ending[id] = done
		t.mu.Unlock()
		write()
		t.mu.Lock()
		delete(t.ending, id)
		close(done)
	}
	t.mu.Unlock()
	t.changed(id, false)
}

// awaitEnd returns once no turn of id is writing its end. It is entered
// with t.mu held and returns with it held; the lock is released while it
// waits.
func (t *turnTracker) awaitEnd(id string) {
	for {
		done, writing := t.ending[id]
		if !writing {
			return
		}
		t.mu.Unlock()
		<-done
		t.mu.Lock()
	}
}

// inject hands text to the turn currently running for id, to be picked up
// at its next tool call. Reports false when no turn is running, which
// means the caller should just start one.
//
// taken, when there is one, runs once the text is queued, before the lock
// is released: the turn holding it is still registered, so its end is not
// written yet, and every earlier end in the session was written before it
// began. handleSendMessage reads the log's last seq there for its reply.
func (t *turnTracker) inject(id, text string, taken func()) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, running := t.cancels[id]; !running {
		return false
	}
	// The slot is held by something that is not a turn, so there is nobody
	// to hand this to. Reporting false sends the caller back to its own
	// refusal, which knows what is actually going on.
	if t.noInject[id] {
		return false
	}
	t.pending[id] = append(t.pending[id], text)
	if taken != nil {
		taken()
	}
	return true
}

// takeOne pops the next queued message for id, if any. This is what the
// agent loop calls between tool calls.
func (t *turnTracker) takeOne(id string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	q := t.pending[id]
	if len(q) == 0 {
		return "", false
	}
	text := q[0]
	if len(q) == 1 {
		delete(t.pending, id)
	} else {
		t.pending[id] = q[1:]
	}
	return text, true
}

// hasPending reports whether anything is queued for id, without taking
// it. The agent loop asks before deciding to carry a stalled turn on by
// itself: a message the user has already typed is a better continuation
// than one localcode invents, and it is delivered the moment this turn
// ends (see finishOrTake).
func (t *turnTracker) hasPending(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.pending[id]) > 0
}

// finishOrTake ends a turn, atomically: either there is still something
// queued — return it, and stay registered as running so a further message
// keeps queueing rather than racing a second turn into existence — or
// there is not, and the registration is cleared here, under the same lock
// inject checks. That is what closes the window where a message accepted
// microseconds before a turn ended would never be answered by anyone.
//
// With nothing queued, write records the turn's end before anything can
// begin in the session (see ending). A message that inject turns away in
// the meantime begins a turn of its own once write returns.
func (t *turnTracker) finishOrTake(id string, write func()) (string, bool) {
	t.mu.Lock()
	if q := t.pending[id]; len(q) > 0 {
		text := q[0]
		if len(q) == 1 {
			delete(t.pending, id)
		} else {
			t.pending[id] = q[1:]
		}
		t.mu.Unlock()
		return text, true
	}
	delete(t.cancels, id)
	delete(t.noInject, id)
	delete(t.pending, id)
	t.writeEnd(id, write)
	return "", false
}

// cancel stops id's turn if one is running, and reports whether it was —
// the endpoint behind Esc in the clients. The turn's own goroutine (see
// handleSendMessage) clears the registration and records the
// turn.cancelled event, so this only has to pull the trigger.
func (t *turnTracker) cancel(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	c, running := t.cancels[id]
	// Stopping the turn drops what was queued for it. Someone who hits
	// stop wants the work to end, not for the messages they typed while
	// waiting to be picked up and acted on afterwards.
	delete(t.pending, id)
	// Under the lock, with the queue: a turn that ends after this sees its
	// context cancelled and writes turn.cancelled (see finishTurn), and
	// one that ended before it is not running here. Every func registered
	// is a context's cancel, which neither blocks nor calls back in.
	if running {
		c()
	}
	return running
}

// anyBusy filters ids down to the ones with a turn currently in flight —
// used by bulk operations (delete-all) that must refuse if any of a set of
// sessions is mid-turn.
func (t *turnTracker) anyBusy(ids []string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var busyIDs []string
	for _, id := range ids {
		if _, running := t.cancels[id]; running {
			busyIDs = append(busyIDs, id)
		}
	}
	return busyIDs
}

// running lists the sessions with a turn registered, sorted so the answer
// is stable — what handleListSessions decorates the session list with, so
// a client reloading the page can show which conversations are working
// without waiting for the next activity event.
func (t *turnTracker) running() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	ids := make([]string, 0, len(t.cancels))
	for id := range t.cancels {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// whileSessionIdle runs fn with the guarantee that this one session has no
// turn in flight and none can start until it returns, or reports that it
// does without running fn at all.
//
// Checking and then acting are two different moments, and this closes the
// gap between them: a turn that began in that gap would run its first
// relative-path write against whichever directory won the race (see
// handleSetWorkspace). It used to guard the whole daemon rather than one
// session — the process had one working directory, so a turn anywhere at
// all had to block a move — until workspaces became per-session in
// v0.39.0 and the guard could narrow to match (see turnTracker.anyBusy
// for the one bulk operation, delete-all, that still spans sessions).
//
// fn runs under the tracker's lock, so it must not block: a stat and a
// store write, not a network call.
func (t *turnTracker) whileSessionIdle(id string, fn func() error) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, running := t.cancels[id]; running {
		return true, nil
	}
	return false, fn()
}

// sendRetries bounds how many times one request will re-attempt to start
// a turn after losing the begin/inject race. Each loss means a turn ended
// in a window of a few instructions, so more than a couple of rounds is a
// pathology rather than contention.
const sendRetries = 3

func (d *Daemon) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	// A turn started while delete-all is running is a turn whose log is
	// removed underneath it, and a turn is far too long to make a delete
	// wait for. So it is refused for the duration, with the same 409 a
	// busy session already gives.
	//
	// The window is held until the turn is registered with the tracker,
	// not merely until the check has been read. Once it is registered,
	// delete-all's own busy check can see it; before that it is invisible
	// to everything, and a delete claiming the daemon in that gap would
	// close the session log under a turn about to start.
	release, ok := d.admitTopLevel(w)
	if !ok {
		return
	}
	defer release()

	sess, err := d.Loop.Store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	// Cheap and early, so an ordinary client that has not refreshed gets
	// the right answer without the daemon doing any work. It is not the
	// authoritative one: the flag can move between here and the claim
	// below, which is why it is asked again after.
	if refuseArchived(w, sess) {
		return
	}

	var req struct {
		Text   string `json:"text"`
		Images []struct {
			MediaType string `json:"media_type"`
			Data      []byte `json:"data"`
		} `json:"images"`
	}
	if err := json.NewDecoder(messageBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Text == "" && len(req.Images) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("text is required"))
		return
	}
	// The body's larger cap is room for images. The text keeps the cap
	// every other body has: it goes into the session log whole.
	if len(req.Text) > maxJSONBody {
		writeError(w, http.StatusBadRequest, fmt.Errorf("the message text is over the %d MB limit", maxJSONBody>>20))
		return
	}

	var imgBlocks []provider.Block
	var totalImageBytes int
	for _, img := range req.Images {
		if !provider.SupportedImageMediaType(img.MediaType) {
			writeError(w, http.StatusBadRequest, fmt.Errorf("unsupported image media type %q: only PNG, JPEG, GIF, and WEBP are supported", img.MediaType))
			return
		}
		// Refused here rather than sent: a server refuses an image past
		// these, and an image it refuses stays in the conversation and
		// fails every request after it. The Web UI scales a pasted image
		// down to fit before it gets here.
		if why := provider.ImageTooBig(img.Data); why != "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("image not attached: %s; send a smaller copy", why))
			return
		}
		totalImageBytes += len(img.Data)
		imgBlocks = append(imgBlocks, provider.ImageBlock(img.MediaType, img.Data))
	}
	if totalImageBytes > provider.MaxImageBytesPerMessage {
		writeError(w, http.StatusBadRequest, fmt.Errorf("images in one message total %d bytes, over the 10MB limit (%d bytes)",
			totalImageBytes, provider.MaxImageBytesPerMessage))
		return
	}

	// Deliberately rooted at context.Background(), not r.Context(): the HTTP
	// request returns immediately (202) and must not cancel the turn when
	// the client disconnects. It is cancellable only on purpose, via
	// handleCancelTurn.
	turnCtx, cancel := context.WithCancel(context.Background())
	// A command that only somebody at this computer may give says so
	// itself: "/apps on". (Found by review.)
	if !loopbackClient(r) {
		turnCtx = agent.WithRemoteClient(turnCtx)
	}

	// Two outcomes are ordinary here — starting a turn, and handing the
	// text to one already running — and one is a race that used to be
	// reported as if it were the second.
	//
	// A turn already running is not refused: the text goes to that turn,
	// which the agent loop picks up at its next tool call, so a
	// correction lands mid job rather than after it. But the turn can
	// also end in the gap between begin and inject, and then neither
	// applied and the answer was a 409 reading "already processing a
	// message" — about a session that had just gone idle. The client
	// cannot tell that apart from the ordinary busy 409, so the TUI
	// queued the prompt and waited for a turn.done that had already been
	// appended: the message sat there, unsent, with the spinner running,
	// until the user typed something else.
	//
	// Retrying is the whole fix. Nothing is running at that point, so the
	// next begin is the one that should have happened.
	// Two commands must not ride in on the injection path. A message
	// typed mid-turn is handed to the running turn as trailing text and
	// never walks the command table, so "/clear" would reach the model as
	// a prompt that says "/clear", and "/rewind" would arrive as a
	// suggestion to undo the very turn that is writing the files it would
	// restore. Decided here rather than before the loop, so it is the
	// same begin that answers "is anything running" for both.
	held := heldUntilIdle(req.Text)

	started := false
	for range sendRetries {
		if d.turns.begin(id, cancel) {
			started = true
			break
		}
		if held != "" {
			cancel()
			// "held", so a client can tell this 409 from the ordinary
			// one. They are answered oppositely and the status alone
			// cannot say which: an ordinary 409 means "a turn is
			// running, queue this and send it when the turn ends", and
			// both clients do exactly that — which is how a person who
			// typed /clear during a long turn saw nothing happen, and
			// then saw it happen minutes later against a conversation
			// they had stopped thinking about. This one has to be shown.
			writeJSON(w, http.StatusConflict, map[string]any{
				"held": held,
				"error": held + " decides what this conversation is, so it does not go to a turn already running. " +
					"Stop the turn, or send it again once it has finished.",
			})
			return
		}
		var seq uint64
		var seqErr error
		if len(imgBlocks) == 0 && d.turns.inject(id, req.Text, func() { seq, seqErr = d.Loop.Store.LastSeq(id) }) {
			cancel()
			writeJSON(w, http.StatusAccepted, sendReceipt("injected", seq, seqErr))
			return
		}
	}

	// The authoritative read. An archive holds the session's slot for its
	// whole duration and refuses injection, so losing the loop above can
	// mean an archive rather than a turn, and the flag can have moved
	// since the early check either way. Asked after the claim is settled,
	// which is the only point at which the answer stops changing.
	//
	// Or it was deleted, while the request was read.
	if fresh, err := d.Loop.Store.Get(id); err != nil || fresh.ArchivedAt != nil {
		if started {
			d.turns.end(id)
		}
		cancel()
		release()
		if err != nil {
			writeError(w, http.StatusNotFound, err)
		} else {
			refuseArchived(w, fresh)
		}
		return
	}
	// Committed, or not starting. Either way the window is done with; the
	// turn itself runs long after this returns and is covered from here on
	// by the tracker, which is what delete-all checks.
	release()

	if !started {
		cancel()
		// Losing the race this many times in a row means turns are
		// starting and ending faster than this handler can observe, which
		// is not something to keep retrying inside a request.
		writeError(w, http.StatusConflict, fmt.Errorf("session %s is already processing a message", id))
		return
	}

	// writeEnd is the turn's last event, written by the tracker before it
	// lets the next turn begin.
	writeEnd := func(typ events.Type) func() {
		return func() {
			_, err := d.Loop.Store.Append(id, typ, map[string]any{})
			logAppend(id, typ, err)
		}
	}

	// Read before the turn starts, so nothing of it is in the log yet, and
	// after begin, which waited for the end of the turn before it.
	seq, seqErr := d.Loop.Store.LastSeq(id)

	go func() {
		text := req.Text
		agent := sess.Agent
		images := imgBlocks
		for {
			// The agent is read fresh for every turn, not once at
			// handler entry: a switch can land while a turn is
			// running (or in the gap before the first send), and
			// the message queued behind it is a turn of its own
			// that has to run as the current agent. A failed
			// read keeps the last agent rather than killing the
			// turn over a message that was already accepted.
			if fresh, err := d.Loop.Store.Get(id); err == nil {
				agent = fresh.Agent
			}
			err := d.Loop.SendMessage(turnCtx, id, agent, text, images...)
			images = nil

			// Read the cancellation state BEFORE calling cancel() below —
			// cancel() makes turnCtx.Err() non-nil unconditionally, so
			// checking it afterwards would classify every successful turn
			// as user-cancelled.
			wasCancelled := turnCtx.Err() != nil

			// A cancelled turn is a user action, not a failure: record it
			// as its own event so clients can drop the spinner without
			// showing an error. Checking the context rather than the
			// error keeps this correct no matter which layer noticed the
			// cancellation first.
			if wasCancelled {
				cancel()
				d.turns.endWriting(id, writeEnd(events.TypeTurnCancelled))
				return
			}
			if err != nil {
				log.Printf("session %s: SendMessage: %v", id, err)
				cancel()
				d.turns.endWriting(id, writeEnd(events.TypeTurnDone))
				return
			}

			// A message can arrive after the model's last tool call — while
			// it was writing its closing reply, or in the instant before
			// this line. The loop consumed everything queued up to its
			// final step; whatever came after is still owed an answer, and
			// gets one as a turn of its own rather than being dropped.
			//
			// finishOrTake also clears the registration when there is
			// nothing left, and does it under the same lock inject checks:
			// that is what makes "nothing queued" and "no longer running"
			// a single decision, with no window in between for a message
			// to fall into.
			//
			// The turn boundary clients act on is appended after the
			// registration is cleared. Clients send their next message the
			// moment they see it, so the other order is a race: event
			// observed, still registered as busy, 409. finishOrTake holds
			// off the next turn until it is written, so nothing of that
			// turn comes before it in the log.
			next, more := d.finishTurn(id, turnCtx)
			if !more {
				cancel()
				return
			}
			text = next
		}
	}()

	writeJSON(w, http.StatusAccepted, sendReceipt("accepted", seq, seqErr))
}

// finishTurn ends id's turn after a step its stop did not catch, or takes
// the next message queued for it (see finishOrTake).
//
// A stop can land after the turn read its context and before this.
// turnTracker.cancel then drops the queue and cancels the context, and the
// end is turn.cancelled: a client takes only that to have dropped what it
// sent into the turn. Read when the end is written. cancel does both under
// the lock finishOrTake takes to clear the registration, so a stop
// honoured before that is seen here, and none is honoured after it.
func (d *Daemon) finishTurn(id string, turnCtx context.Context) (string, bool) {
	return d.turns.finishOrTake(id, func() {
		typ := events.TypeTurnDone
		if turnCtx.Err() != nil {
			typ = events.TypeTurnCancelled
		}
		_, err := d.Loop.Store.Append(id, typ, map[string]any{})
		logAppend(id, typ, err)
	})
}

// sendReceipt is the 202 for a message the daemon took. seq is the log's
// last seq at the moment it was taken. The end of a turn that drops the
// message is written after that, so its seq is larger; the end of a turn
// that ended before the message was taken is at or below it. A client
// tells a prompt a stop dropped from one that raced it by that alone (see
// docs/API.md). It holds while one daemon writes the log: seqs are handed
// out per process (see the note in sse.go).
//
// No seq when the log could not be read: a client then takes any stop to
// have dropped the message, as it did before there was one.
func sendReceipt(status string, seq uint64, err error) map[string]any {
	out := map[string]any{"status": status}
	if err == nil {
		out["seq"] = seq
	}
	return out
}

// handleCancelTurn stops the turn currently running for a session, the
// endpoint behind Esc in the clients. Cancelling when nothing is running
// is not an error, just {"cancelled": false} — a user mashing Esc at an
// idle prompt should not see a failure.
func (d *Daemon) handleCancelTurn(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	running := d.turns.cancel(id)
	writeJSON(w, http.StatusOK, map[string]bool{"cancelled": running})
}

// handleDetachChild lets go of the synchronous sub-agent blocking this
// conversation, so the turn waiting on it gets on with the rest of its
// work while the sub-agent keeps going in the background.
//
// Its own endpoint rather than a slash command, and that is forced: this
// is only ever pressed while a turn is running, and a message sent then
// is handed to that turn as trailing text rather than executed. The same
// reason cancel is an endpoint.
func (d *Daemon) handleDetachChild(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if d.Tasks == nil {
		writeJSON(w, http.StatusOK, map[string]any{"detached": false})
		return
	}
	// task_ids, since a debate's reviewers are let go of together;
	// task_id is the first of them, for a client that reads only that.
	taskIDs, ok := d.Tasks.DetachChildOf(id)
	first := ""
	if len(taskIDs) > 0 {
		first = taskIDs[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{"detached": ok, "task_id": first, "task_ids": taskIDs})
}

// heldUntilIdle names the command in text that must not be injected into
// a running turn, or "".
//
// Only these four. Every other local command either reads something
// ("/usage") or flips a switch the next turn will notice, and arriving as
// trailing text is a harmless oddity. These rewrite what the model is
// holding, or the ground it is standing on: two write to the working tree
// — the tree the turn in progress is still editing — "/compact" replaces
// the history the turn in progress is still answering from, and
// "/workspace" moves which tree that is, so a relative path resolved
// either side of it would land in a different project.
func heldUntilIdle(text string) string {
	// A shell escape appends history outside any turn, so it must not
	// ride into one already running as trailing model text. The escaped
	// form is an ordinary message and injects like any other.
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "!!") {
		return ""
	}
	if strings.HasPrefix(trimmed, "!") {
		return "!"
	}
	// At the first whitespace of any kind: the router takes "/workflow"
	// followed by a line break as the command, so this must too, or the
	// line is injected into the turn it should have waited for.
	first, rest := trimmed, ""
	if i := strings.IndexFunc(trimmed, unicode.IsSpace); i >= 0 {
		first, rest = trimmed[:i], trimmed[i:]
	}
	// In any case, as the router reads a command: "/REWIND" typed during
	// a turn is the same command as "/rewind".
	first = strings.ToLower(first)
	switch first {
	case "/clear":
		return "/clear"
	case "/rewind":
		return "/rewind"
	case "/redo":
		return "/redo"
	case "/compact":
		// With or without instructions: "/compact keep only the file
		// paths" summarizes with different words, but it is the same
		// replacement of the history either way, so the held marker
		// names the command and not the argument.
		return "/compact"
	case "/workflow":
		// The forms that write: a run appends its line and its report
		// to the history outside any turn, as "!" does, and save and
		// delete write the workspace a running turn may be editing.
		// Listing and showing only read.
		if words := strings.Fields(rest); len(words) > 0 {
			switch strings.ToLower(words[0]) {
			case "run", "resume", "save", "delete":
				return "/workflow"
			}
		}
	case "/workspace":
		// Only the form that moves it. Bare "/workspace" reads the
		// directory back, and refusing a read because a turn is running
		// would be a refusal with nothing behind it.
		if strings.TrimSpace(rest) != "" {
			return "/workspace"
		}
	}
	return ""
}
