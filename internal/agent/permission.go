package agent

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/session"
	"localcode/internal/tools"
)

type ctxKey int

const sessionIDKey ctxKey = 0

func WithSessionID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, sessionIDKey, id)
}

func SessionIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(sessionIDKey).(string)
	return v, ok
}

// Permission scopes an approval can carry, answering "and don't ask me
// again for..." with three different amounts of again.
const (
	// ScopeOnce approves exactly this call. The default, and what a bare
	// allow with no scope means.
	ScopeOnce = "once"
	// ScopeSession approves matching calls for the rest of this session,
	// in memory only. Forgotten on daemon restart.
	ScopeSession = "session"
	// ScopeAlways approves matching calls permanently by writing a rule
	// into config.json, and also covers the current session.
	ScopeAlways = "always"

	// The two answers a workspace-boundary question accepts, and the
	// reason it is a different question from every other one.
	//
	// An ordinary permission asks about a tool call. This one asks about
	// a place, and a place is answered at one of two sizes: this
	// directory, or anywhere. Offering only "once" and "for the session"
	// would have made the useful answer impossible to give — a model told
	// to read the sibling repository reads forty files in it, and forty
	// prompts is one decision and thirty-nine keystrokes, which is how a
	// permission prompt stops being read.
	//
	// ScopeOutsideDir remembers the directory for the rest of the
	// session, in memory. ScopeOutsideAll turns this session's read- or
	// write-outside switch on, which is the same thing the Permissions
	// window and /read-outside do, so the answer is visible afterwards
	// rather than being an invisible state only the broker knows about.
	ScopeOutsideDir = "outside-dir"
	ScopeOutsideAll = "outside-all"
)

// PermissionBroker turns a blocking tool-permission check into a
// request/response pair of session events (permission.request /
// permission.resolved), so any subscribed client (TUI, web) can answer it.
// The tool call goroutine blocks on Func's returned call until Resolve is
// invoked with the matching id, or the context is cancelled.
type PermissionBroker struct {
	store *session.Store

	// ConfigPath is where ScopeAlways writes its rule. Empty disables
	// permanent approvals, leaving only once and session, which is the
	// right behavior when the daemon was started against a config file it
	// has no business rewriting.
	ConfigPath string

	mu      sync.Mutex
	counter int
	// idPrefix makes this daemon's question ids its own. Counted from 1
	// alone, the first question of every daemon was p1, and a question a
	// stopped daemon left in a log shared its id with a live one.
	idPrefix string
	pending  map[string]chan resolution
	// shownIn is the sessions each pending question was put in front of:
	// the one asking, and the conversations it is mirrored into. See
	// ShownIn.
	shownIn map[string][]string
	// asking counts the unanswered questions showing in each session, so
	// a client can mark the conversations that are stopped waiting for a
	// person rather than working.
	//
	// A count, not a flag: one session can hold several at once — a
	// conversation with three background tasks collects all three of
	// their questions — and a flag cleared by the first answer would
	// unmark a session that is still blocked on the other two.
	//
	// Keyed by the session the question is *shown* in, which for a task
	// is the conversation that spawned it. That is the session someone
	// can answer from, and the task's own is not in any list.
	asking map[string]int
	// granted remembers ScopeSession (and ScopeAlways) approvals, keyed by
	// session, then by the rule pattern that was approved. Keeping it here
	// rather than in the config Resolver is deliberate: these grants are
	// per session and must not leak into other sessions or outlive the
	// process.
	granted map[string]map[string]bool
	// hydrated marks the sessions whose granted and outside entries have
	// been rebuilt from the log. See hydrate.
	hydrated map[string]bool
	// hydrating is the read of a session's log under way, which the
	// lookups arriving during it wait for. See hydrate.
	hydrating map[string]*hydration
	// rereads counts each session's Reread calls, so a hydrate that read
	// the log before one installs nothing after it.
	rereads map[string]int
	// outside remembers the directories a session has approved leaving
	// the workspace for, per class. Separate from granted because it is
	// matched by containment rather than by an exact pattern, and keyed
	// by class rather than by tool: approving a directory for reading
	// approves it for read_file, grep and glob alike, since what was
	// approved is the place, not the tool that happened to reach it.
	//
	// In memory, and per session, like every other session-scoped grant.
	// A directory approved for one conversation is not approved for the
	// next one, and nothing here survives a restart.
	outside map[string]map[tools.OutsideClass][]string
	// policy is consulted for the "yes, anywhere" answer, which turns a
	// session switch on rather than remembering something privately.
	policy *PermissionPolicy
	// onChanged, if set, tells the daemon a session's switches moved, so
	// a window showing them follows an answer given at the prompt.
	onChanged func(sessionID string)
	// onAsking, if set, is told each session that has just started or
	// stopped holding a question, so a session list can mark it without
	// reloading. See OnAskingChanged.
	onAsking func(sessionID string)
}

// mark and unmark move a session in and out of "waiting for an answer".
//
// Paired around the wait rather than around the event append, so the flag
// covers exactly the span in which somebody could answer: it goes up
// before the question is written and comes down on every way out — an
// answer, the unattended timeout, and a cancelled turn — since a session
// left marked would sit showing a light for a question nobody can see.
func (b *PermissionBroker) mark(sessions []string) {
	b.mu.Lock()
	for _, id := range sessions {
		b.asking[id]++
	}
	fn := b.onAsking
	b.mu.Unlock()
	notifyAsking(fn, sessions)
}

func (b *PermissionBroker) unmark(sessions []string) {
	b.mu.Lock()
	for _, id := range sessions {
		if b.asking[id] <= 1 {
			delete(b.asking, id)
			continue
		}
		b.asking[id]--
	}
	fn := b.onAsking
	b.mu.Unlock()
	notifyAsking(fn, sessions)
}

// OnAskingChanged registers fn to be told each session that has just
// started or stopped holding a question. Called outside the broker's lock:
// the daemon fans the news out to every client.
func (b *PermissionBroker) OnAskingChanged(fn func(sessionID string)) {
	b.mu.Lock()
	b.onAsking = fn
	b.mu.Unlock()
}

// notifyAsking tells fn about each session once, in order.
func notifyAsking(fn func(string), sessions []string) {
	if fn == nil {
		return
	}
	seen := map[string]bool{}
	for _, id := range sessions {
		if !seen[id] {
			seen[id] = true
			fn(id)
		}
	}
}

// Asking reports which sessions are holding a question for the person.
//
// A snapshot, copied under the lock: the caller is an HTTP handler
// building a list, and handing it the live map would be a race the
// compiler cannot see.
func (b *PermissionBroker) Asking() map[string]bool {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.asking) == 0 {
		return nil
	}
	out := make(map[string]bool, len(b.asking))
	for id, n := range b.asking {
		if n > 0 {
			out[id] = true
		}
	}
	return out
}

// resolution is one answer to a permission request: whether to allow, and
// how long that answer lasts.
type resolution struct {
	allow bool
	scope string
}

func NewPermissionBroker(store *session.Store) *PermissionBroker {
	var nonce [3]byte
	_, _ = rand.Read(nonce[:])
	return &PermissionBroker{
		idPrefix:  "p" + hex.EncodeToString(nonce[:]) + "-",
		store:     store,
		pending:   map[string]chan resolution{},
		shownIn:   map[string][]string{},
		asking:    map[string]int{},
		hydrated:  map[string]bool{},
		hydrating: map[string]*hydration{},
		rereads:   map[string]int{},
		granted:   map[string]map[string]bool{},
		outside:   map[string]map[tools.OutsideClass][]string{},
	}
}

// SetPolicy gives the broker the session switches, so a "yes, anywhere"
// answer can turn one on. onChanged is told which session moved.
func (b *PermissionBroker) SetPolicy(p *PermissionPolicy, onChanged func(sessionID string)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.policy = p
	b.onChanged = onChanged
}

func (b *PermissionBroker) Func() tools.PermissionFunc {
	return func(ctx context.Context, ask tools.Ask) (bool, error) {
		toolName, subject, description := ask.Tool, ask.Subject, ask.Description
		// What the person reads, with every character a screen would act
		// on written as an escape instead. Here rather than in each tool or
		// each client, so a tool added later is covered. See
		// events.VisibleText.
		description = events.VisibleText(description)
		sessionID, ok := SessionIDFromContext(ctx)
		if !ok {
			return false, fmt.Errorf("permission check has no session context")
		}

		// An earlier "allow for this session" (or "always") already covers
		// this call, so don't ask again. Not a question asked every time:
		// its answer covers one use, and so does nothing remembered. A
		// write into .git is one (tools.Outcome.GitDir), and a grant for
		// "notes.txt" must not cover notes.txt once it is a link into .git.
		//
		// Never a boundary question. It is asked "whatever the tool's rules
		// allow", and a grant for notes.txt covered notes.txt once it was
		// a link out of the workspace, and a path in the workspace a
		// conversation had moved away from. (Found by review.)
		rule := config.PermissionRuleFor(toolName, subject)
		if !ask.Once && ask.Outside == tools.OutsideNone && b.coveredBySession(ctx, sessionID, toolName, subject, rule) {
			return true, nil
		}
		// A directory this conversation already approved leaving the
		// workspace for. Checked before anything is written to the log,
		// so a remembered answer produces no prompt and no event at all.
		if ask.Outside != tools.OutsideNone && b.outsideGranted(sessionID, ask.Outside, ask.Subject, ask.Dir) {
			return true, nil
		}

		// Where this question has to appear for someone to answer it. For
		// an ordinary session that is the session itself; for a background
		// task it is also the conversation that spawned it, since nothing
		// streams a task's own log.
		where := b.audience(sessionID)
		alike := alikeKey(toolName, subject, description, rule.Match, ask)

		b.mu.Lock()
		b.counter++
		id := fmt.Sprintf("%s%d", b.idPrefix, b.counter)
		ch := make(chan resolution, 1)
		b.pending[id] = ch
		b.shownIn[id] = where.all()
		b.mu.Unlock()
		defer func() {
			b.mu.Lock()
			delete(b.shownIn, id)
			b.mu.Unlock()
		}()

		b.mark(where.all())
		defer b.unmark(where.all())

		request := map[string]any{
			"id":          id,
			"tool":        toolName,
			"description": description,
			// The pattern a session/always approval would grant, so clients
			// can show what is actually being widened rather than making
			// the user guess.
			"rule": rule.Match,
			// No "always" for a question about something that ends with
			// this daemon (tools.Ask.Ephemeral), nor for a boundary
			// question, whose answers are about a place (applyScope).
			"can_always": canAlways(b.ConfigPath, ask),
			// Only this use can be approved: clients offer allow and deny.
			"once": ask.Once,
			// Equal for requests that say and grant the same thing, so a
			// client can offer one answer for all of them. See alikeKey.
			"alike": alike,
		}
		if config.IsShellTool(toolName) {
			// The line itself is granted too (see lineKey), so a restart
			// rebuilds that grant from here.
			request["line"] = strings.TrimSpace(subject)
		}
		if ask.Ephemeral {
			// So a restart's replay grants nothing from it (replay).
			request["ephemeral"] = true
		}
		// The asking session's copy first, and nothing more if it fails. A
		// mirror written ahead of a failed write was a question in the
		// conversation that nothing would ever resolve, and the pending
		// entry outlived the call.
		if _, err := b.store.Append(sessionID, events.TypePermissionRequest, outsideFields(ask, request)); err != nil {
			b.mu.Lock()
			delete(b.pending, id)
			b.mu.Unlock()
			return false, err
		}
		for _, target := range where.mirrors {
			b.store.Append(target, events.TypePermissionRequest, outsideFields(ask, map[string]any{
				"id":   id,
				"tool": toolName,
				// Prefixed rather than carried in a separate field so both
				// clients say where it came from without needing to know
				// about tasks: the request is for work the user started
				// but is not watching, and answering it as if it came from
				// the conversation on screen would be misleading.
				"description":  fmt.Sprintf("[background task %s] %s", sessionID, description),
				"rule":         rule.Match,
				"can_always":   canAlways(b.ConfigPath, ask),
				"once":         ask.Once,
				"ephemeral":    ask.Ephemeral,
				"task_session": sessionID,
				// The asking copy's key, not one of the prefixed text: four
				// tasks asking the same thing are alike in the conversation
				// that shows all four.
				"alike": alike,
			}))
		}

		// A turn nobody is watching cannot wait forever, and until this
		// existed it did: a request has no timeout, so a scheduled turn
		// that asked at three in the morning blocked on a channel nothing
		// would ever send to, held its session busy, and was found having
		// done nothing. Not zero, because the common case is that
		// somebody is at the desk and the question is mirrored into the
		// conversation that booked the work.
		var giveUp <-chan time.Time
		if Unattended(ctx) {
			t := time.NewTimer(unattendedPermissionWait)
			defer t.Stop()
			giveUp = t.C
		}

		select {
		case res := <-ch:
			if ask.Once {
				// Whatever the client sent: a client that predates the
				// field offers "always", and the API takes any scope.
				// Recorded as once too, so a restart's replay grants
				// nothing either.
				res.scope = ScopeOnce
			}
			if ask.Ephemeral && res.scope == ScopeAlways {
				// Nothing is written to config.json about something
				// that ends with this daemon, whatever the client sent.
				res.scope = ScopeSession
			}
			if ask.Outside != tools.OutsideNone && (res.scope == ScopeSession || res.scope == ScopeAlways) {
				// A boundary question offers neither. Taken from a
				// client anyway, they granted a tool rule for the path
				// and wrote it to config.json. (Found by review.)
				res.scope = ScopeOnce
			}
			if res.allow {
				b.applyScope(sessionID, toolName, rule, ask, res.scope)
			}
			for _, target := range where.all() {
				b.store.Append(target, events.TypePermissionResolved, map[string]any{
					"id": id, "allow": res.allow, "scope": res.scope,
				})
			}
			return res.allow, nil
		case <-giveUp:
			b.mu.Lock()
			delete(b.pending, id)
			b.mu.Unlock()
			// The question goes off screen with the same event an answer
			// produces, so a mirrored prompt does not sit in the parent
			// conversation refusing every message for a turn that has
			// already moved on.
			for _, target := range where.all() {
				b.store.Append(target, events.TypePermissionResolved, map[string]any{
					"id": id, "allow": false, "scope": ScopeOnce, "unanswered": true,
				})
			}
			return false, &tools.RefusedError{Reason: unattendedRefusal(ask)}
		case <-ctx.Done():
			b.mu.Lock()
			delete(b.pending, id)
			b.mu.Unlock()
			// The question is gone, so the modal asking it has to go too —
			// otherwise cancelling a stuck task leaves its request on
			// screen in the parent conversation, refusing every message
			// for a task that no longer exists.
			for _, target := range where.all() {
				b.store.Append(target, events.TypePermissionResolved, map[string]any{
					"id": id, "allow": false, "scope": ScopeOnce, "cancelled": true,
				})
			}
			return false, ctx.Err()
		}
	}
}

// canAlways is whether a question offers "always": there is a file to
// write it to, and the question is not one answered for this use only,
// about something that ends with this daemon, or about leaving the
// workspace.
func canAlways(configPath string, ask tools.Ask) bool {
	return configPath != "" && !ask.Once && !ask.Ephemeral && ask.Outside == tools.OutsideNone
}

// applyScope is what an allow means beyond this one call.
//
// Split out because there are five answers now and the branching had
// outgrown the select. The two boundary answers are handled first and
// exclusively: a question raised by the boundary is about a place, so
// answering it must not also widen a tool rule that was never the
// subject. "Allow reads under /Users/me/other" is not "allow read_file
// /Users/me/other/x.go for the session", and granting both would leave a
// rule behind that outlives the reason it was written.
func (b *PermissionBroker) applyScope(sessionID, toolName string, rule config.PermissionRule, ask tools.Ask, scope string) {
	if ask.Outside != tools.OutsideNone {
		switch scope {
		case ScopeOutsideDir:
			b.rememberOutside(sessionID, ask.Outside, ask.Dir)
			return
		case ScopeOutsideAll:
			b.allowOutside(sessionID, ask.Outside)
			return
		}
	}
	if scope == ScopeOnce {
		return
	}
	b.grant(sessionID, toolName, rule.Match)
	if config.IsShellTool(toolName) && strings.TrimSpace(ask.Subject) != "" {
		b.grant(sessionID, toolName, lineKey(ask.Subject))
	}
	if scope == ScopeAlways {
		if err := b.persist(toolName, rule); err != nil {
			// The approval still stands for this session; only the
			// permanence failed, which is worth logging but not worth
			// refusing the tool call the user just approved.
			log.Printf("permission: could not persist %q rule %q: %v", toolName, rule.Match, err)
		}
	}
}

// outsideFields adds what a boundary question needs to explain itself,
// and nothing at all to an ordinary one, so a client can tell the two
// apart by whether "outside" is there.
func outsideFields(ask tools.Ask, data map[string]any) map[string]any {
	if ask.Outside == tools.OutsideNone {
		return data
	}
	data["outside"] = ask.Outside.String()
	data["outside_dir"] = ask.Dir
	data["workspace"] = ask.Workspace
	return data
}

// audience is where one permission request has to be written: the
// session that raised it, plus any session a person is actually looking
// at.
type audience struct {
	origin  string
	mirrors []string
}

func (a audience) all() []string { return append([]string{a.origin}, a.mirrors...) }

// maxParentWalk bounds the climb from a task to the conversation that
// started it. Task delegation is capped at three levels, so this is
// already generous; it exists so a corrupted parent chain cannot loop
// forever inside a tool call.
const maxParentWalk = 8

// audience finds the user-facing session above sessionID, if it is not
// one itself.
//
// A background task is a session with no client attached to it: the
// parent's log gets task.spawned and task.status, and nothing else. A
// permission request raised inside one was therefore written somewhere
// nobody reads, and the tool call blocked on an answer that could not
// arrive — indefinitely, since a request has no timeout. The task held
// one of the TaskManager's concurrency slots the whole time, and the only
// visible symptom was "1 background task" that never finished.
//
// The ids the broker hands out are process-global, so a mirrored request
// is answerable from wherever it is shown, with no routing: the resolve
// endpoint looks the id up in one table.
func (b *PermissionBroker) audience(sessionID string) audience {
	a := audience{origin: sessionID}
	id := sessionID
	for range maxParentWalk {
		sess, err := b.store.Get(id)
		if err != nil || sess.ParentID == "" {
			break
		}
		id = sess.ParentID
		if id == sessionID {
			break // a cycle; the origin already has it
		}
		// Only sessions someone can open. An intermediate task in a chain
		// of delegations is as unwatched as the one that asked, so writing
		// the request there would add log noise and no answer.
		if parent, err := b.store.Get(id); err == nil && parent.Visible {
			a.mirrors = append(a.mirrors, id)
		}
	}
	return a
}

// alikeKey is the same for two requests when a person answering one has
// read and would grant exactly what the other asks: the tool, the subject
// a grant is matched against, the text shown, the rule "for this session"
// and "always" would grant, and for a boundary question the place. The
// asking session is not in it. An orchestration fanout runs its units in
// sessions of their own, each asking for itself, and four units asking
// to run the same line are the case this exists for (IMPROVEMENTS item
// 36). A client offers one answer for the requests on its screen whose
// keys match, and sends that answer to each by id, so nothing is answered
// that the client was not shown and the daemon checks each as it would a
// single answer.
func alikeKey(tool, subject, description, rule string, ask tools.Ask) string {
	h := sha256.New()
	for _, f := range []string{tool, subject, description, rule, ask.Outside.String(), ask.Dir, ask.Workspace, fmt.Sprint(ask.Once), fmt.Sprint(ask.Ephemeral)} {
		fmt.Fprintf(h, "%d:%s\x00", len(f), f)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// grantKey namespaces a remembered approval by tool, so allowing the bash
// pattern "npm *" never also allows a write_file path that happens to
// glob the same way.
func grantKey(toolName, pattern string) string { return toolName + "\x00" + pattern }

func (b *PermissionBroker) grant(sessionID, toolName, pattern string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.granted[sessionID] == nil {
		b.granted[sessionID] = map[string]bool{}
	}
	b.granted[sessionID][grantKey(toolName, pattern)] = true
}

// coveredBySession reports whether earlier "allow for this session" or
// "always" answers in this session cover a call. A bash line is covered
// only when each of its commands is, by that command's own rule: the rule
// a line generalizes to names its first command, and matching the whole
// line against it let "ls -la && rm -rf ~" run on a grant for "ls -la".
// See config.GrantSegmentsFor for the lines no grant covers. ctx says
// which shell an ssh line is for.
func (b *PermissionBroker) coveredBySession(ctx context.Context, sessionID, toolName, subject string, rule config.PermissionRule) bool {
	if !config.IsShellTool(toolName) || subject == "" {
		return b.isGranted(sessionID, toolName, rule.Match)
	}
	// The line that was answered, exactly, is what the person approved,
	// substitutions, pipes and redirects included.
	if b.isGranted(sessionID, toolName, lineKey(subject)) {
		return true
	}
	readings, ok := config.GrantSegmentsFor(ctx, toolName, subject)
	if !ok {
		return false
	}
	for _, reading := range readings {
		if !b.isGranted(sessionID, toolName, config.PermissionRuleFor(toolName, reading).Match) {
			return false
		}
	}
	return true
}

// lineKey is the grant pattern for one bash line answered "allow for this
// session" or "always", which covers that line again exactly. A rule's
// pattern never starts with a NUL, so the two cannot be mistaken for each
// other: a line that is literally "cd *" must not grant the rule "cd *".
func lineKey(line string) string { return "\x00line\x00" + strings.TrimSpace(line) }

func (b *PermissionBroker) isGranted(sessionID, toolName, pattern string) bool {
	b.hydrate(sessionID)
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.granted[sessionID][grantKey(toolName, pattern)]
}

// hydrate rebuilds what a session approved from its log, once.
//
// granted and outside are memory, and memory is the wrong place for an
// answer somebody gave: "allow for this session" used to hold until the
// process ended and not a moment longer, so a restart — an update, a
// crash, the daemon being handed to a newer version of itself — had the
// model asking again for a directory it was told it could read an hour
// ago. The log already had everything needed to say otherwise. A request
// records the tool and the rule a session approval would grant, and for
// a path outside the workspace the directory; the answer records the
// scope. Pairing them by id is the whole of it.
//
// Lazily, at the first lookup for a session rather than at construction,
// because the broker serves every session on the daemon and most of them
// are not open. Read-only: nothing here writes an event, which matters
// because the callers are the checks that run *before* a question is
// asked, and a remembered answer has to stay silent.
//
// Replayed in log order, so a forget that came after a remember clears
// it, and one that came before does not.
//
// Replayed into a broker of its own and installed in one step, and not at
// all once the session has been re-read since the log was: what it read
// is the copy Reread was called to replace, a directory forgotten since
// included. The next lookup reads the session again.
//
// Marked hydrated when what was read is installed, not before the read.
// Marked first, a second lookup arriving during the read found the mark,
// read the still empty grants and asked again; and a read that failed
// left the mark, so nothing was read again. A lookup that finds a read
// under way waits for it, and one that finds the session unmarked after
// it reads the log itself. (Found by review.)
func (b *PermissionBroker) hydrate(sessionID string) {
	for {
		b.mu.Lock()
		if b.hydrated[sessionID] {
			b.mu.Unlock()
			return
		}
		// Waited for only when it began after the last Reread. One a
		// Reread overtook installs nothing, so this reads the log itself
		// rather than wait for it.
		if h, ok := b.hydrating[sessionID]; ok && h.reread == b.rereads[sessionID] {
			b.mu.Unlock()
			<-h.done
			// Installed, or failed, or overtaken by a Reread: look again.
			// A caller reads the log itself at most once, so a log that
			// cannot be read does not loop.
			continue
		}
		if b.hydrating == nil {
			b.hydrating = map[string]*hydration{}
		}
		h := &hydration{done: make(chan struct{}), reread: b.rereads[sessionID]}
		b.hydrating[sessionID] = h
		b.mu.Unlock()

		b.readGrants(sessionID, h.reread)

		b.mu.Lock()
		if b.hydrating[sessionID] == h {
			delete(b.hydrating, sessionID)
		}
		close(h.done)
		b.mu.Unlock()
		return
	}
}

// hydration is a read of a session's log under way: closed when it ends,
// and the Reread count it began at.
type hydration struct {
	done   chan struct{}
	reread int
}

// readGrants is one read of the log for hydrate, installed and marked
// under the lock, unless a Reread came first.
func (b *PermissionBroker) readGrants(sessionID string, reread int) {
	evs, err := b.store.Events(sessionID, 0)
	if err != nil {
		return
	}
	if hydrateBarrier != nil {
		hydrateBarrier()
	}
	read := &PermissionBroker{
		granted: map[string]map[string]bool{},
		outside: map[string]map[tools.OutsideClass][]string{},
	}
	read.replay(sessionID, evs)

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.rereads[sessionID] != reread {
		return
	}
	b.hydrated[sessionID] = true
	for k := range read.granted[sessionID] {
		if b.granted[sessionID] == nil {
			b.granted[sessionID] = map[string]bool{}
		}
		b.granted[sessionID][k] = true
	}
	for class, dirs := range read.outside[sessionID] {
		for _, dir := range dirs {
			b.rememberOutsideLocked(sessionID, class, dir)
		}
	}
}

// hydrateBarrier is test-only. It fires inside hydrate, after the log has
// been read and before anything from it is installed.
var hydrateBarrier func()

// replay is hydrate's reading of the log, into b.
func (b *PermissionBroker) replay(sessionID string, evs []events.Event) {
	requests := map[string]map[string]any{}
	for _, ev := range evs {
		switch ev.Type {
		case events.TypePermissionRequest:
			if id := dataString(ev.Data, "id"); id != "" {
				requests[id] = ev.Data
			}
		case events.TypePermissionResolved:
			allow, _ := ev.Data["allow"].(bool)
			req, ok := requests[dataString(ev.Data, "id")]
			if !allow || !ok {
				continue
			}
			// A mirrored copy of another session's question is a record
			// that it was shown here, not that this session granted
			// anything: the answer belongs to the task that asked.
			if task := dataString(req, "task_session"); task != "" && task != sessionID {
				continue
			}
			// An answer about something that ended with the daemon that
			// asked: the same words would name something else now.
			if ephemeral, _ := req["ephemeral"].(bool); ephemeral {
				continue
			}
			switch dataString(ev.Data, "scope") {
			case ScopeSession, ScopeAlways:
				// ScopeAlways also wrote a rule to config.json, which the
				// resolver reads on its own; the session grant is what
				// covers the interval before that file is re-read.
				if tool, rule := dataString(req, "tool"), dataString(req, "rule"); tool != "" && rule != "" {
					b.grant(sessionID, tool, rule)
				}
				if tool, line := dataString(req, "tool"), dataString(req, "line"); tool != "" && line != "" {
					b.grant(sessionID, tool, lineKey(line))
				}
			case ScopeOutsideDir:
				if class, ok := tools.ParseOutsideClass(dataString(req, "outside")); ok {
					b.rememberOutside(sessionID, class, dataString(req, "outside_dir"))
				}
			}
		case events.TypePermissionForgotten:
			if class, ok := tools.ParseOutsideClass(dataString(ev.Data, "class")); ok {
				b.dropOutside(sessionID, class)
			}
		}
	}
}

// rememberOutside records a directory this session may leave the
// workspace for. Idempotent, and it drops a directory that is already
// covered by one remembered earlier, so approving a tree and then a leaf
// inside it does not grow the list with an entry that changes nothing.
func (b *PermissionBroker) rememberOutside(sessionID string, class tools.OutsideClass, dir string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rememberOutsideLocked(sessionID, class, dir)
}

// rememberOutsideLocked is rememberOutside with b.mu already held.
func (b *PermissionBroker) rememberOutsideLocked(sessionID string, class tools.OutsideClass, dir string) {
	if dir == "" {
		return
	}
	if b.outside[sessionID] == nil {
		b.outside[sessionID] = map[tools.OutsideClass][]string{}
	}
	for _, had := range b.outside[sessionID][class] {
		if tools.UnderDir(had, dir) {
			return
		}
	}
	b.outside[sessionID][class] = append(b.outside[sessionID][class], dir)
}

// outsideGranted reports whether this session, or a conversation above
// it, has already approved the directory a call is reaching into.
//
// The walk up matches the switches (see PermissionPolicy): a background
// task works in its parent's project on work the parent authorized, so a
// directory the parent approved is one the task may use. Asking again
// would put the question in a log nobody is reading.
func (b *PermissionBroker) outsideGranted(sessionID string, class tools.OutsideClass, subject, dir string) bool {
	target := dir
	if target == "" {
		target = subject
	}
	if target == "" {
		return false
	}
	id := sessionID
	for range maxParentWalk {
		// Each session on the walk, not only the first: a task's own log
		// is short and the directory it is allowed into was usually
		// approved in the conversation that spawned it.
		b.hydrate(id)
		b.mu.Lock()
		dirs := append([]string(nil), b.outside[id][class]...)
		b.mu.Unlock()
		for _, had := range dirs {
			if tools.UnderDir(had, target) {
				return true
			}
		}
		sess, err := b.store.Get(id)
		if err != nil || sess.ParentID == "" || sess.ParentID == sessionID {
			return false
		}
		id = sess.ParentID
	}
	return false
}

// RememberedOutside lists the directories a session has approved, for a
// client that wants to show what it is currently trusting.
func (b *PermissionBroker) RememberedOutside(sessionID string, class tools.OutsideClass) []string {
	b.hydrate(sessionID)
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.outside[sessionID][class]...)
}

// ForgetOutside drops a session's remembered directories for one class —
// what "/read-outside mem-clear" does.
//
// Its own operation rather than a side effect of turning a switch off,
// because the two are different retractions: the switch is about the
// blanket answer, and this is about the individual places. Somebody who
// approved one directory by mistake needs a way to take that back
// without also changing a switch they never touched.
func (b *PermissionBroker) ForgetOutside(sessionID string, class tools.OutsideClass) int {
	// Hydrated first, or the count answers for the memory of a process
	// that may have started a minute ago rather than for the session.
	b.hydrate(sessionID)
	n := b.dropOutside(sessionID, class)
	// Written down, because the remembered directories are rebuilt from
	// the log and a forget that lived only in memory would be undone by
	// the next restart. The event goes in regardless of n: forgetting a
	// list that is already empty still records that it is meant to be.
	b.store.Append(sessionID, events.TypePermissionForgotten, map[string]any{"class": class.String()})
	return n
}

// dropOutside is the in-memory half of a forget, shared by the live path
// and the replay of a forget from the log.
func (b *PermissionBroker) dropOutside(sessionID string, class tools.OutsideClass) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(b.outside[sessionID][class])
	if b.outside[sessionID] != nil {
		delete(b.outside[sessionID], class)
		if len(b.outside[sessionID]) == 0 {
			delete(b.outside, sessionID)
		}
	}
	return n
}

// allowOutside is the "yes, anywhere" answer: it turns this session's own
// switch on, the same one the Permissions window and /read-outside set.
//
// Through the session rather than into a private map, so the answer is
// visible afterwards. An approval that only the broker knew about would
// be a setting with no off switch and nowhere to see it.
func (b *PermissionBroker) allowOutside(sessionID string, class tools.OutsideClass) {
	b.mu.Lock()
	policy, onChanged := b.policy, b.onChanged
	b.mu.Unlock()
	sw, ok := OutsideSwitch(class)
	if !ok || policy == nil {
		return
	}
	yes := true
	if err := policy.Set(sessionID, sw, &yes); err != nil {
		log.Printf("permission: could not set %s for session %s: %v", sw, sessionID, err)
		return
	}
	if onChanged != nil {
		onChanged(sessionID)
	}
}

func (b *PermissionBroker) persist(toolName string, rule config.PermissionRule) error {
	if b.ConfigPath == "" {
		return fmt.Errorf("no config path configured for permanent permissions")
	}
	return config.AddPermissionRuleToFile(b.ConfigPath, toolName, rule)
}

// Reread drops what the broker has read from a session's log, so the next
// lookup reads it again: for a daemon taking the session over from the
// one it replaced, which went on writing it after this one loaded it.
//
// A session is read once, at its first lookup. When that was during the
// drain (a client opening the session's permissions does it), an "allow
// for this session" answered in the retiring daemon afterwards was never
// read, and the next call asked again.
//
// Everything is dropped, not only the mark: the log holds every answer
// these were built from, so the next read rebuilds them whole.
func (b *PermissionBroker) Reread(sessionID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.hydrated, sessionID)
	delete(b.granted, sessionID)
	delete(b.outside, sessionID)
	b.rereads[sessionID]++
}

// ForgetSession drops a session's remembered approvals, so a deleted
// session doesn't keep granting permissions to an id that could later be
// reused, and so the map doesn't grow forever.
//
// The session stays marked as read, so nothing reads its log again: what
// was forgotten stays forgotten. A read under way is overtaken as a
// Reread overtakes it, so it installs nothing after this. Finishing after
// it, such a read put the deleted session's grants back, for an id used
// again to inherit. (Found by review.)
func (b *PermissionBroker) ForgetSession(sessionID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.granted, sessionID)
	delete(b.outside, sessionID)
	b.hydrated[sessionID] = true
	if _, reading := b.hydrating[sessionID]; reading {
		b.rereads[sessionID]++
	} else {
		delete(b.rereads, sessionID)
	}
}

// ShownIn reports whether the question id is waiting on an answer and was
// put in front of sessionID. Ids are this daemon's own (see idPrefix), and
// this is the second guard: an answer posted to one session never answers
// a question another session is showing.
func (b *PermissionBroker) ShownIn(sessionID, id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.pending[id]; !ok {
		return false
	}
	for _, s := range b.shownIn[id] {
		if s == sessionID {
			return true
		}
	}
	return false
}

// Resolve answers a pending permission request. It is a no-op if id is
// unknown (already resolved or timed out). scope is one of ScopeOnce,
// ScopeSession, or ScopeAlways; anything else is treated as ScopeOnce, so
// an older client that only sends {"allow":true} keeps working unchanged.
// Resolve answers a pending request and reports whether there was one.
//
// The answer matters to the caller: an id that is unknown or already
// answered used to be reported as a success, so a client resolving a
// stale prompt — a replayed one, or a second client a moment late — was
// told it worked while nothing happened.
func (b *PermissionBroker) Resolve(id string, allow bool, scope string) bool {
	switch scope {
	case ScopeSession, ScopeAlways, ScopeOutsideDir, ScopeOutsideAll:
	default:
		scope = ScopeOnce
	}

	b.mu.Lock()
	ch, ok := b.pending[id]
	if ok {
		delete(b.pending, id)
	}
	b.mu.Unlock()
	if ok {
		ch <- resolution{allow: allow, scope: scope}
	}
	return ok
}
