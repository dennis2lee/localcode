package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/session"
	"localcode/internal/trace"
)

// TaskManager spawns and tracks background agent sessions ("tasks") on
// behalf of a parent session. Each task is itself a session (visible:false)
// running the same Loop concurrently, bounded by a semaphore so a burst of
// spawns can't overrun provider rate limits. Status changes are mirrored
// into the parent session's event log (task.spawned / task.status) so any
// client watching the parent sees background progress without polling.
type TaskManager struct {
	loop    *Loop
	sem     chan struct{}
	rootCtx context.Context

	// lanes is the per-provider bound, taken before sem. Nil when no
	// provider declared one, which is every configuration that existed
	// before the field did. See lanes.go.
	lanes lanes

	mu      sync.Mutex
	counter int
	cancels map[string]context.CancelFunc

	// Background bookkeeping — see background.go. A task spawned by the
	// model rather than by a client is one somebody intends to come back
	// for, so its answer has to still be there when they do: the parent's
	// event log records that it finished, not what it said.
	waiters map[string]chan struct{}
	results map[string]taskOutcome
	pending map[string][]string

	// done is closed when a task's goroutine has unwound, for every task
	// rather than only the collectable ones. Deleting a session has to
	// wait for its background work to actually stop before the session's
	// files go away, and "the cancel func is gone" is not that signal:
	// the cancel is removed on the way out, while the turn may still be
	// finishing a tool call and appending to the log.
	done map[string]chan struct{}

	// detach is how a synchronous sub-agent is let go: closing the
	// channel unblocks the parent turn that is waiting on it and leaves
	// the child running as an ordinary background task.
	//
	// It exists because a synchronous delegation had exactly two
	// endings, finish or be killed, and the common third case had
	// neither: the sub-agent is doing something useful and slow, and the
	// person wants their own turn back. Stopping it threw the work away.
	//
	// syncParent is the other half, so "let go of whatever is blocking
	// this conversation" can be asked without knowing a task id — which
	// is how it is actually asked, since the id is on a line that has
	// scrolled away.
	detach     map[string]chan struct{}
	syncParent map[string]string
	// letGoCount counts, per conversation, the lets go that let go of
	// something. A synchronous child that was on its way to being
	// registered when one happened, still in a delegate hook, starts out
	// let go: it is part of what the person asked to be given back, and
	// a debate reviewer missed that way kept the turn waiting on its
	// whole review.
	letGoCount map[string]int
	// ending is the synchronous children recording their end. Detach
	// refuses them: a child that has answered is not let go, and the
	// turn gets the answer.
	ending map[string]bool

	// owner is the conversation each running task counts for: the
	// top-level session at the root of its chain of parents, from the
	// moment it is spawned until its goroutine has unwound, whether it
	// runs in the background or a turn is waiting on it. A session list
	// marks a conversation as working while any of them runs, and that
	// is the session someone can see, not the task's own. See RunningFor.
	owner map[string]string
	// bgParent is the conversation each running background task reports
	// to, collectable or not. pending holds only the collectable ones, so
	// a task a client started was missing from RunningParents. (Found by
	// review.)
	bgParent map[string]string
	// onTasksChanged, if set, is told the session whose count of running
	// tasks just changed.
	onTasksChanged func(sessionID string)
}

func NewTaskManager(rootCtx context.Context, loop *Loop, maxConcurrent int) *TaskManager {
	if maxConcurrent <= 0 {
		maxConcurrent = 1
	}
	tm := &TaskManager{
		loop:       loop,
		sem:        make(chan struct{}, maxConcurrent),
		lanes:      newLanes(loop.Config),
		rootCtx:    rootCtx,
		cancels:    map[string]context.CancelFunc{},
		detach:     map[string]chan struct{}{},
		syncParent: map[string]string{},
		letGoCount: map[string]int{},
		ending:     map[string]bool{},
		waiters:    map[string]chan struct{}{},
		results:    map[string]taskOutcome{},
		pending:    map[string][]string{},
		done:       map[string]chan struct{}{},
		owner:      map[string]string{},
		bgParent:   map[string]string{},
	}
	// Back-reference so the loop can delegate a turn on its own (see
	// Loop.delegatePrompt) rather than only when the model calls the Task
	// tool. Loop.Tasks stays nil for a Loop built without a task manager.
	loop.Tasks = tm
	return tm
}

func (tm *TaskManager) nextTaskID() string {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.counter++
	return fmt.Sprintf("task-%d-%d", time.Now().UnixNano(), tm.counter)
}

// Spawn creates a child session under parentSessionID and runs agentName's
// profile against prompt in the background. It returns immediately with the
// new session's id; progress is reported via task.status events appended to
// the parent session.
func (tm *TaskManager) Spawn(parentSessionID, agentName, prompt string) (string, error) {
	if !tm.loop.lifecycle.admit(parentSessionID) {
		return "", errSessionClosing(parentSessionID)
	}
	defer tm.loop.lifecycle.admitted(parentSessionID)
	return tm.spawn(context.Background(), parentSessionID, agentName, prompt, "", false)
}

// spawn is Spawn for a launch that came from inside a turn.
//
// launchCtx is the launching turn's context. The child does not run under
// it — a background task deliberately outlives the turn that started it,
// and inheriting its cancellation would end the task the moment the turn
// did — so what the child gets is a fresh context off rootCtx carrying the
// two things that must survive the handover:
//
//   - The delegation depth. It used to be left behind, which made
//     background delegation the way around the depth limit: every
//     generation started at zero, so an agent with unrestricted tools
//     could launch a child that launched a child, without bound. The
//     eight-task ceiling is per parent session and does not bound a tree.
//   - The Smart Agent snapshot, taken here at admission rather than when
//     the task is dequeued. A task waiting on the semaphore used to
//     resolve its agent again on the way in, so an "explore" specialist
//     admitted as read-only started with the full tool set if the switch
//     had gone off in between.
//
// traceID travels as a value for the same handover reason. Empty means
// "start a new trace", which is what a client-initiated task is.
// The caller must already hold an admission window for parentSessionID
// (lifecycle.admit). Everything from the parent check to registering the
// goroutine happens inside it, which is what makes a delete either see
// this child or refuse it, and never neither.
func (tm *TaskManager) spawn(launchCtx context.Context, parentSessionID, agentName, prompt, traceID string, collectable bool) (string, error) {
	childCtx := tm.childContext(launchCtx, traceID)

	// A hook for the tests that force the interleaving this admission
	// window exists to close: a spawn that has passed the parent check but
	// has not yet registered its goroutine. Nil in every build that is not
	// running those tests.
	if spawnBarrier != nil {
		spawnBarrier()
	}

	// Checked before anything is created. The child session used to be
	// created first, so spawning against a parent that does not exist
	// failed at the append and left the child behind — invisible (tasks
	// are not listed) and permanent, once per attempt.
	if _, err := tm.loop.Store.Get(parentSessionID); err != nil {
		return "", fmt.Errorf("spawn task: %w", err)
	}

	if blocked, reason := tm.loop.delegateBlocked(childCtx, parentSessionID, agentName, prompt); blocked {
		return "", fmt.Errorf("delegation to %q was refused: %s", agentName, reason)
	}

	taskID := tm.nextTaskID()
	if _, err := tm.loop.Store.CreateSessionIn(taskID, parentSessionID, agentName, tm.childWorkspace(parentSessionID), false); err != nil {
		return "", fmt.Errorf("create task session: %w", err)
	}

	if _, err := tm.loop.Store.Append(parentSessionID, events.TypeTaskSpawned, map[string]any{
		"task_id": taskID,
		"agent":   agentName,
		"prompt":  prompt,
	}); err != nil {
		// Nothing is watching this child and nothing ever will be.
		tm.loop.Store.Delete(taskID)
		return "", fmt.Errorf("append task.spawned: %w", err)
	}
	tm.loop.traceSpan(childCtx, traceID, parentSessionID, trace.SpanDelegate, trace.Record{
		Agent: agentName, Detail: "background -> " + taskID + ", " + describeTask(prompt),
	})

	ctx, cancel := context.WithCancel(childCtx)
	owner := tm.topLevel(parentSessionID)
	tm.mu.Lock()
	tm.done[taskID] = make(chan struct{})
	tm.owner[taskID] = owner
	tm.bgParent[taskID] = parentSessionID
	tm.cancels[taskID] = cancel
	// Only a task somebody can come back for gets result bookkeeping. A
	// client-spawned task reads its answer out of the child session's own
	// durable log and never calls Wait, so keeping a second copy in memory
	// was a copy with no reader and no deletion: a long-running daemon
	// grew one per task it had ever run.
	if collectable {
		tm.waiters[taskID] = make(chan struct{})
	}
	tm.mu.Unlock()
	tm.tasksChanged(owner)

	go tm.run(ctx, taskID, parentSessionID, agentName, prompt)

	return taskID, nil
}

// RunningFor counts the tasks running for sessionID: spawned under it or
// under one of its tasks, at any depth, and not yet unwound.
func (tm *TaskManager) RunningFor(sessionID string) int {
	if tm == nil {
		return 0
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	n := 0
	for _, owner := range tm.owner {
		if owner == sessionID {
			n++
		}
	}
	return n
}

// OnTasksChanged registers fn to be told the session whose count of
// running tasks has just changed. Called outside the manager's lock.
func (tm *TaskManager) OnTasksChanged(fn func(sessionID string)) {
	tm.mu.Lock()
	tm.onTasksChanged = fn
	tm.mu.Unlock()
}

func (tm *TaskManager) tasksChanged(sessionID string) {
	tm.mu.Lock()
	fn := tm.onTasksChanged
	tm.mu.Unlock()
	if fn != nil && sessionID != "" {
		fn(sessionID)
	}
}

// track counts work this manager does not run as running for
// parentSessionID's conversation, until the returned function is called:
// a scheduled run, which the scheduler runs itself in a session of its
// own. Started by the conversation that booked it, and as much its work
// as a task it spawned.
func (tm *TaskManager) track(id, parentSessionID string) func() {
	owner := tm.topLevel(parentSessionID)
	tm.mu.Lock()
	tm.owner[id] = owner
	tm.mu.Unlock()
	tm.tasksChanged(owner)
	return func() {
		tm.mu.Lock()
		delete(tm.owner, id)
		tm.mu.Unlock()
		tm.tasksChanged(owner)
	}
}

func (tm *TaskManager) topLevel(id string) string {
	return tm.loop.TopLevelSession(id)
}

// TopLevelSession is the session at the root of id's chain of parents:
// the conversation a task's or a scheduled run's work belongs to, which a
// nested task's own parent, another task, is not. Bounded, so a parent
// chain that loops cannot hang a caller.
func (l *Loop) TopLevelSession(id string) string {
	for i := 0; i < 32; i++ {
		s, err := l.Store.Get(id)
		if err != nil || s.ParentID == "" {
			return id
		}
		id = s.ParentID
	}
	return id
}

// childContext is what a background child runs under: rooted in the
// manager's own context rather than in the launching turn's, and carrying
// forward the two things that must survive that handover.
//
// Separate from spawn so the handover can be asserted directly. What it
// carries is easy to state and was easy to lose.
// spawnBarrier is test-only. See spawn.
var spawnBarrier func()

func (tm *TaskManager) childContext(launchCtx context.Context, traceID string) context.Context {
	ctx := trace.WithID(tm.rootCtx, traceID)
	ctx = withTaskDepth(ctx, taskDepthFromContext(launchCtx)+1)
	// And who launched it, for the same reason as the depth: without it a
	// background child could hand its task straight back to its parent.
	ctx = withChainFrom(ctx, launchCtx)
	// The orchestration pin as well as Smart Agent's: the specialist
	// roster follows orchestration, and a task queued as a read-only
	// specialist must start as one even if the switch moved meanwhile.
	ctx = config.WithOrchestrate(ctx, config.OrchestrateFor(launchCtx, tm.loop.Config))
	// A task a scheduled run launched has nobody to answer an SSH host
	// key or password either (see sshOffered).
	if Unattended(launchCtx) || launchedUnattended(launchCtx) {
		ctx = withLaunchedUnattended(ctx)
	}
	return config.WithSmartAgent(ctx, tm.loop.Config.SmartAgentFor(launchCtx))
}

// launchedUnattendedKey marks a background task launched, at any depth,
// from a turn nobody watches. The task runs under a context of its own
// (childContext), so Unattended does not reach it; the ssh tool reads
// this instead.
type launchedUnattendedKey struct{}

func withLaunchedUnattended(ctx context.Context) context.Context {
	return context.WithValue(ctx, launchedUnattendedKey{}, true)
}

func launchedUnattended(ctx context.Context) bool {
	v, _ := ctx.Value(launchedUnattendedKey{}).(bool)
	return v
}

// taskTurnKey marks a turn the task manager started in a task's own
// session, carrying that session's id. Its end ends the terminals the task
// opened (endTaskTerminals), so ssh is offered in a task's session only
// under it: a turn started there another way (a message sent to the
// session after the task ended) has nothing to end them.
type taskTurnKey struct{}

func withTaskTurn(ctx context.Context, taskID string) context.Context {
	return context.WithValue(ctx, taskTurnKey{}, taskID)
}

func taskTurn(ctx context.Context) string {
	v, _ := ctx.Value(taskTurnKey{}).(string)
	return v
}

// endTaskTerminals ends the SSH connections task taskID opened, when its
// work is over: done, failed or stopped. Their tabs stay in the panel,
// ended, so the person can read what the task did there.
func (l *Loop) endTaskTerminals(taskID string) {
	if l.SSH != nil {
		l.SSH.EndOwner(taskID, "task "+taskID+" ended")
	}
}

// childWorkspace is the directory a task works in: the one its parent is
// working in, resolved at spawn and stamped onto the child session.
//
// The third thing that has to survive the handover, and the one that was
// being dropped. A task session was created with no workspace at all, so
// SessionDir fell through to the daemon's default for every one of them,
// and that default is wherever the daemon was started. The moment a
// conversation was anywhere else — a workspace switched from the header, a
// session reopened in the project it was created in, a second client on
// the same daemon working in a second checkout — the agents it delegated
// to read and wrote in a different project from the one that asked. The
// implement agent is the sharp end of it: told to change a file it
// resolves by relative path, it changed the other project's copy, and
// reported back that it was done.
//
// Resolved now rather than looked up per turn on the parent, because a
// task is given its instructions in a particular directory and should
// finish them there: the parent moving afterwards moves the parent, and
// the child goes on working where it was sent. Stamping is also what
// makes it survive a restart, and what makes nesting need no code of its
// own, since a task that delegates is by then a parent with a workspace
// of its own to pass down.
func (tm *TaskManager) childWorkspace(parentSessionID string) string {
	return tm.loop.SessionDir(parentSessionID)
}

func (tm *TaskManager) run(ctx context.Context, taskID, parentSessionID, agentName, prompt string) {
	// Registered first so it runs last: everything below has finished,
	// including the terminal outcome, by the time this closes. That is
	// what StopSession waits on before a session's files are removed, so
	// it has to mean the goroutine is done writing, not merely done
	// running. "The cancel func is gone" would not mean that.
	defer func() {
		tm.mu.Lock()
		if ch, ok := tm.done[taskID]; ok {
			close(ch)
			delete(tm.done, taskID)
		}
		owner := tm.owner[taskID]
		delete(tm.owner, taskID)
		delete(tm.bgParent, taskID)
		tm.mu.Unlock()
		tm.tasksChanged(owner)
	}()

	// Every way out of this function is terminal for the task, so every
	// way out has to wake whoever is waiting for it. finish is
	// first-call-wins (it takes the waiter with it), so the normal path's
	// own call still decides the outcome and this only covers the exits
	// that had none.
	//
	// The exit that had none was cancellation before a semaphore slot came
	// free: the parent's log said "cancelled", the panel showed the task
	// as finished, and TaskCollect went on blocking on a channel nothing
	// would ever close.
	defer tm.finish(taskID, "", nil, context.Canceled)

	defer func() {
		tm.mu.Lock()
		cancel := tm.cancels[taskID]
		delete(tm.cancels, taskID)
		tm.mu.Unlock()
		// Called, not merely dropped: a context with a live cancel func
		// stays attached to its parent, so a long-running daemon
		// accumulated one per task it had ever run.
		if cancel != nil {
			cancel()
		}
	}()

	// The endpoint's lane first, then the daemon's slot.
	//
	// That order is the point of having two. A task waiting on a busy local
	// server must not be holding a global slot while it waits, or one
	// saturated endpoint bounds every other provider on the machine: the
	// hosted task that could have run right now queues behind a local one
	// that cannot. See lanes.go.
	releaseLane, ok := tm.lanes.take(ctx, tm.loop.providerFor(ctx, agentName))
	if !ok {
		tm.loop.Store.Append(parentSessionID, events.TypeTaskStatus, map[string]any{
			"task_id": taskID,
			"status":  "cancelled",
		})
		return
	}
	defer releaseLane()

	select {
	case tm.sem <- struct{}{}:
		defer func() { <-tm.sem }()
	case <-ctx.Done():
		tm.loop.Store.Append(parentSessionID, events.TypeTaskStatus, map[string]any{
			"task_id": taskID,
			"status":  "cancelled",
		})
		return
	}

	tm.loop.Store.Append(parentSessionID, events.TypeTaskStatus, map[string]any{
		"task_id": taskID,
		"status":  "running",
	})

	stopMirror := tm.mirrorProgress(taskID, parentSessionID)
	err := tm.loop.SendMessage(withDelegatedTask(withTaskTurn(ctx, taskID), agentName, prompt), taskID, agentName, prompt)
	stopMirror()
	tm.loop.endTaskTerminals(taskID)

	// Recorded before the status event goes out, so anything woken by that
	// event finds the answer already there rather than racing it.
	tm.finish(taskID, lastAssistantText(tm.loop.Store, taskID), err, ctx.Err())

	data := map[string]any{"task_id": taskID, "status": "completed"}
	switch {
	case ctx.Err() != nil:
		// Stopped on purpose. Reporting that as "failed" with a
		// context-cancelled error underneath made a deliberate stop look
		// like something had gone wrong.
		data["status"] = "cancelled"
	case err != nil:
		data["status"] = "failed"
		data["error"] = err.Error()
	}
	tm.loop.Store.Append(parentSessionID, events.TypeTaskStatus, data)
}

// mirrorProgress echoes what a task is doing into the conversation that
// started it, and returns a function that stops doing so.
//
// A background task's own log is a session nothing lists and nothing
// opens, so the parent's only news of it was three words — "spawned",
// "running", "completed". A task that spends twenty minutes in tools
// looked exactly like a task that was wedged, which is how "1 background
// task" that never finishes came to be the whole progress report.
//
// Broadcast, not Append: this is true only at the moment it is sent, and
// writing a line per tool call into the parent's log would bury the
// conversation it is mirrored into. Clients that are not looking simply
// miss it, which is correct for a progress indicator.
func (tm *TaskManager) mirrorProgress(taskID, parentSessionID string) func() {
	ch, _, unsub, err := tm.loop.Store.Subscribe(taskID)
	if err != nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ev := range ch {
			doing := ""
			switch ev.Type {
			case events.TypeToolStart:
				name, _ := ev.Data["name"].(string)
				doing = name
			case events.TypeMessagePartEnd:
				doing = "thinking"
			default:
				continue
			}
			tm.loop.Store.Broadcast(parentSessionID, events.TypeTaskProgress, map[string]any{
				"task_id": taskID,
				"doing":   doing,
			})
		}
	}()
	return func() {
		// unsub closes the channel, which ends the goroutine above; waiting
		// for it means no progress line can land after the task's final
		// status and leave the panel claiming it is still working.
		unsub()
		<-done
	}
}

// taskDepthKey tracks how many levels deep a chain of synchronous Task
// delegations (agent A delegates to B, which delegates to C, ...) has
// gone, so TaskTool can refuse to go past maxTaskDepth and guard against a
// misconfigured agent delegating to itself forever.
type taskDepthKey struct{}

const maxTaskDepth = 3

func withTaskDepth(ctx context.Context, depth int) context.Context {
	return context.WithValue(ctx, taskDepthKey{}, depth)
}

func taskDepthFromContext(ctx context.Context) int {
	d, _ := ctx.Value(taskDepthKey{}).(int)
	return d
}

func (tm *TaskManager) subagentDepthLimit() int {
	if tm == nil || tm.loop == nil || tm.loop.Config == nil {
		return maxTaskDepth
	}
	return tm.loop.Config.SubagentDepthLimit()
}

// SpawnSync runs agentName synchronously in a new child session under
// parentSessionID and returns its final answer text once the turn
// completes. Unlike Spawn (fire-and-forget, polled via task.status
// events), this blocks the caller — it's what backs the Task tool, where
// the delegating agent's own turn needs the sub-agent's answer before it
// can continue.
func (tm *TaskManager) SpawnSync(ctx context.Context, parentSessionID, agentName, prompt string) (string, error) {
	_, text, err := tm.spawnSync(ctx, parentSessionID, agentName, prompt)
	return text, err
}

// SpawnSyncInto is SpawnSync for a sub-agent session that already exists:
// another turn in the same child, which still has everything it said
// before. childID may be "", which creates one and returns its id.
//
// A debate is what needs it. A reviewer handed a fresh session every
// round reads the work from scratch every round, and cannot say "the
// second thing I raised is still not fixed" — which is the difference
// between a review and a debate. Reusing the session is also what keeps
// the per-round prompt small: its own findings are already in its
// history, so they are not sent again.
//
// A child let go of returns errLetGo with the note, unlike SpawnSync: a
// debate reads what comes back as a review, and the note is not one.
func (tm *TaskManager) SpawnSyncInto(ctx context.Context, parentSessionID, childID, agentName, prompt string) (string, string, error) {
	return tm.spawnSyncWork(ctx, parentSessionID, childID, agentName, prompt, nil, nil, nil)
}

func (tm *TaskManager) spawnSync(ctx context.Context, parentSessionID, agentName, prompt string) (string, string, error) {
	id, text, err := tm.spawnSyncWork(ctx, parentSessionID, "", agentName, prompt, nil, nil, nil)
	if errors.Is(err, errLetGo) {
		// A delegating turn is told in words, and goes on: the note is
		// its answer.
		err = nil
	}
	return id, text, err
}

// errLetGo is what a synchronous child returns when its turn let go of it:
// not a failure, and not an answer either. The note that comes with it
// says what happened. Callers that write a reply of their own (a run a
// person started) need to tell the two apart; the Task tool does not.
var errLetGo = errors.New("let go: it goes on in the background")

// SpawnUnit is a synchronous sub-agent whose own records carry more: spawned
// is added to its task.spawned record in the parent, and what finished
// returns to the status the parent records when it completes. An
// orchestration run keeps its journal this way, in the run session's own
// log, on the records every task already has.
func (tm *TaskManager) SpawnUnit(ctx context.Context, parentSessionID, agentName, prompt string, spawned map[string]any, finished func(taskID string) map[string]any) (string, string, error) {
	return tm.spawnSyncWork(ctx, parentSessionID, "", agentName, prompt, spawned, nil, finished)
}

// syncWork is what a synchronous child does in place of a model turn,
// given its own context and its own task id. It returns the child's
// answer, which on an error is whatever it got done before stopping.
type syncWork func(ctx context.Context, taskID string) (string, error)

// SpawnRun starts an orchestration run as a synchronous child of
// parentSessionID: a session of its own, with work in place of a model
// turn, and with every unit the run launches underneath it.
//
// A child rather than a loop inside the tool call, because everything
// that stops, deletes, archives, drains or lets go of work here does it
// by session id. A run that was only a loop was invisible to all of
// them, and letting go during one let go of whichever of its units the
// map happened to yield first. spawned is added to the parent's
// task.spawned record.
func (tm *TaskManager) SpawnRun(ctx context.Context, parentSessionID, prompt string, spawned map[string]any, work syncWork) (string, string, error) {
	return tm.spawnSyncWork(ctx, parentSessionID, "", runSessionAgent, prompt, spawned, work, nil)
}

func (tm *TaskManager) spawnSyncWork(ctx context.Context, parentSessionID, childID, agentName, prompt string, spawned map[string]any, work syncWork, finished func(taskID string) map[string]any) (string, string, error) {
	// Pinned here rather than relying on the caller, because the callers
	// are not all turns: the Task tool arrives with its parent's pin and
	// keeps it, but a direct SpawnSync from the API or from an embedding
	// program does not have one, and this call can wait on the semaphore
	// for as long as the queue takes before the child reads the setting.
	// Admission is when the delegation was accepted, so admission is what
	// it runs under.
	ctx = tm.loop.pinSmart(ctx)
	tm.mu.Lock()
	letGoBefore := tm.letGoCount[parentSessionID]
	tm.mu.Unlock()

	// A run is not a delegation to an agent, and its units are each
	// checked by this hook when they are spawned.
	if work == nil {
		if blocked, reason := tm.loop.delegateBlocked(ctx, parentSessionID, agentName, prompt); blocked {
			return "", "", fmt.Errorf("delegation to %q was refused: %s", agentName, reason)
		}
	}

	// Admission, the same window the background path takes, for the same
	// reason and one more. The same: a parent being deleted must not
	// acquire a new child. The one more: this path is reachable directly
	// from the API and from an embedding program, so unlike the Task tool
	// it has no turn holding the session for it.
	if !tm.loop.lifecycle.admit(parentSessionID) {
		return "", "", errSessionClosing(parentSessionID)
	}

	// Checked before anything is created, and rolled back if the parent
	// stops accepting between the two. The background path has done this
	// since the same bug was found there: creating the child first meant a
	// spawn against a parent that does not exist failed at the append and
	// left the child behind, invisible (tasks are not listed) and
	// permanent, once per attempt. The synchronous path had neither half,
	// and "the Task tool always has a valid parent" is not an invariant
	// this function can rely on.
	if _, err := tm.loop.Store.Get(parentSessionID); err != nil {
		tm.loop.lifecycle.admitted(parentSessionID)
		return "", "", fmt.Errorf("spawn task: %w", err)
	}

	taskID := childID
	switch {
	case taskID == "":
		taskID = tm.nextTaskID()
		if _, err := tm.loop.Store.CreateSessionIn(taskID, parentSessionID, agentName, tm.childWorkspace(parentSessionID), false); err != nil {
			tm.loop.lifecycle.admitted(parentSessionID)
			return "", "", fmt.Errorf("create task session: %w", err)
		}
		record := map[string]any{
			"task_id": taskID,
			"agent":   agentName,
			"prompt":  prompt,
		}
		for k, v := range spawned {
			record[k] = v
		}
		if _, err := tm.loop.Store.Append(parentSessionID, events.TypeTaskSpawned, record); err != nil {
			// Nothing is watching this child and nothing ever will be.
			tm.loop.Store.Delete(taskID)
			tm.loop.lifecycle.admitted(parentSessionID)
			return "", "", fmt.Errorf("append task.spawned: %w", err)
		}
	default:
		// Resuming a child that already exists: no second task.spawned,
		// because the row a client is already showing is this one, and a
		// second spawn event would give one sub-agent two of them. It is
		// checked rather than assumed — the caller holds an id from an
		// earlier call, and the session behind it can have been deleted
		// since.
		if _, err := tm.loop.Store.Get(taskID); err != nil {
			tm.loop.lifecycle.admitted(parentSessionID)
			return "", "", fmt.Errorf("resume task session: %w", err)
		}
	}
	// The parent's record of what it delegated. On the delegate span
	// rather than in the parent's prompt manifest: the task text is not
	// in the parent's next request, and a manifest entry claiming it was
	// would describe a request nobody sent. The child's own manifest is
	// where the text is named, because the child's request is where the
	// text is.
	tm.loop.traceSpan(ctx, trace.ID(ctx), parentSessionID, trace.SpanDelegate, trace.Record{
		Agent: agentName, Detail: "synchronous -> " + taskID + ", " + describeTask(prompt),
	})

	// Registered like a background task, even though this one runs on the
	// caller's own goroutine, so a deletion can cancel it and wait for it
	// rather than only knowing about the tasks it launched itself. The
	// registration is the last thing inside the admission window: after
	// this the child is visible to a claim.
	// The child runs under a context of its own rather than the caller's,
	// and the link to the caller is a goroutine rather than the context
	// tree. That is what makes letting go possible at all: a context
	// cannot change parents once it is built, so a child derived from the
	// parent turn dies with the parent turn and could never outlive it.
	//
	// While it is attached the watcher below reproduces exactly the old
	// behaviour — the parent turn ending or being cancelled cancels the
	// child. Once it is let go, the watcher stops watching and the child
	// carries on as an ordinary background task.
	parentCtx := ctx
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	// Set when the parent's deadline passed (a stage unit's time): the
	// child then failed rather than being stopped.
	var timedOut atomic.Bool
	// Still under the manager's own context, as a background task is: let
	// go, the child had no link left to anything that ends. (Found by
	// review.)
	stopRoot := func() bool { return false }
	if tm.rootCtx != nil {
		stopRoot = context.AfterFunc(tm.rootCtx, cancel)
	}
	syncDone := make(chan struct{})
	detached := make(chan struct{})
	owner := tm.topLevel(parentSessionID)
	tm.mu.Lock()
	tm.cancels[taskID] = cancel
	tm.done[taskID] = syncDone
	tm.owner[taskID] = owner
	tm.detach[taskID] = detached
	tm.syncParent[taskID] = parentSessionID
	if tm.letGoCount[parentSessionID] != letGoBefore {
		close(detached) // see letGoCount
	}
	tm.mu.Unlock()
	tm.tasksChanged(owner)
	tm.loop.lifecycle.admitted(parentSessionID)

	release := func() {
		tm.mu.Lock()
		delete(tm.cancels, taskID)
		delete(tm.done, taskID)
		delete(tm.owner, taskID)
		delete(tm.detach, taskID)
		delete(tm.syncParent, taskID)
		delete(tm.ending, taskID)
		tm.mu.Unlock()
		stopRoot()
		cancel()
		close(syncDone)
		tm.tasksChanged(owner)
	}

	// No semaphore here, deliberately.
	//
	// It used to take a slot and hold it for the whole child turn, which
	// deadlocks the moment that child delegates synchronously again: the
	// grandchild waits for a slot its own ancestor is holding while that
	// ancestor waits for the grandchild. At the documented default of one
	// slot this is not a race, it is certain, and the depth limit does not
	// help — it permits three levels and the semaphore stops at two.
	//
	// The right fix is not a bigger default. What the semaphore bounds is
	// a burst of spawns overrunning a provider's rate limit, and a
	// synchronous delegation cannot burst: its caller is blocked at the
	// tool boundary, so one turn has at most one synchronous child at a
	// time and a chain is at most maxTaskDepth deep, with only the
	// deepest link actually calling a model. The concurrency that reaches
	// the provider is therefore the number of concurrent top-level turns,
	// which was never gated by this semaphore either. Background
	// delegation is the one that fans out, and it still queues here.
	// The status before the release, as on every other way out: the
	// release is what a deletion waits on, and a status written after it
	// lands behind the deletion's own record and brings the row back.
	if err := parentCtx.Err(); err != nil {
		tm.loop.Store.Append(parentSessionID, events.TypeTaskStatus, map[string]any{"task_id": taskID, "status": "cancelled"})
		release()
		return taskID, "", err
	}

	tm.loop.Store.Append(parentSessionID, events.TypeTaskStatus, map[string]any{"task_id": taskID, "status": "running"})

	// The parent's cancellation, carried by hand for as long as this
	// child is still the parent's to cancel.
	go func() {
		select {
		case <-parentCtx.Done():
			select {
			case <-detached:
				// Let go first. The parent's turn ending is no longer
				// anything to do with this child.
			default:
				timedOut.Store(errors.Is(parentCtx.Err(), context.DeadlineExceeded))
				cancel()
			}
		case <-detached:
		case <-syncDone:
		}
	}()

	type syncResult struct {
		text string
		err  error
	}
	answered := make(chan syncResult, 1)
	// The child's end and a let go are decided in one place. Once the
	// child begins to record its end, Detach refuses it (see ending), so
	// a child that answered is neither named as let go nor recorded as
	// "detached". A let go that came first is recorded first: the end
	// waits for the caller's "detached" record, which is closed recorded.
	// Let go landing between the child's end and its release used to
	// write "detached" after "completed", and both clients showed a
	// finished child working in the background for good.
	recorded := make(chan struct{})
	end := func(status map[string]any) {
		tm.mu.Lock()
		tm.ending[taskID] = true
		tm.mu.Unlock()
		select {
		case <-detached:
			<-recorded
		default:
		}
		tm.loop.Store.Append(parentSessionID, events.TypeTaskStatus, status)
	}
	// Recorded, then released, then handed back, in that order. Released
	// before the caller has the answer, so a caller that acts on it at
	// once (resumes the run, or asks to let go) never finds the finished
	// child still registered: let go would release a child that had
	// already answered, and a resume would call a finished run running.
	go func() {
		var text string
		var err error
		tctx := withTaskTurn(ctx, taskID)
		if work != nil {
			text, err = work(tctx, taskID)
		} else {
			// The task travels with the child's own turn, so the request
			// that actually contains it is the one whose manifest names it.
			err = tm.loop.SendMessage(withDelegatedTask(tctx, agentName, prompt), taskID, agentName, prompt)
		}
		tm.loop.endTaskTerminals(taskID)
		if err == nil && ctx.Err() != nil {
			// A turn cut off part way through its answer ends without an
			// error and with the half it had written. That is not an
			// answer: recorded as completed, an orchestration resume would
			// reuse it and a stage would keep it.
			err = ctx.Err()
		}
		if err != nil && ctx.Err() != nil && timedOut.Load() {
			// The parent's deadline, as the record says it: "context
			// canceled" is the stop that ended the child.
			err = parentCtx.Err()
		}
		if err != nil {
			status := map[string]any{"task_id": taskID, "status": "failed", "error": err.Error()}
			if ctx.Err() != nil && !timedOut.Load() {
				// Stopped on purpose, as run records it. (Found by
				// review.) A unit that ran out of its time was stopped by
				// nobody: it failed.
				status = map[string]any{"task_id": taskID, "status": "cancelled"}
			}
			end(status)
			release()
			answered <- syncResult{text: text, err: err}
			return
		}
		done := map[string]any{"task_id": taskID, "status": "completed"}
		if finished != nil {
			for k, v := range finished(taskID) {
				done[k] = v
			}
		}
		end(done)
		if work == nil {
			text = lastAssistantText(tm.loop.Store, taskID)
		}
		release()
		answered <- syncResult{text: text}
	}()

	select {
	case r := <-answered:
		return taskID, r.text, r.err
	case <-detached:
		// The caller gets its turn back and the child keeps working. What
		// it eventually says is read the way every other background
		// task's answer is — "/tasks <id>", the task panel — rather than
		// spliced into a conversation that has moved on without it.
		tm.loop.Store.Append(parentSessionID, events.TypeTaskStatus, map[string]any{
			"task_id": taskID, "status": "detached",
		})
		close(recorded)
		return taskID, detachedNote(taskID, agentName), errLetGo
	}
}

// detachedNote is what the model is told in place of the answer it was
// waiting for.
//
// It says the work is still happening rather than that it failed,
// because a model handed "the task was cancelled" reasonably starts it
// again — which is two sub-agents doing the same job, one of them
// invisible.
func detachedNote(taskID, agentName string) string {
	return fmt.Sprintf("The %s sub-agent for this step is still working; it was moved into the background as %s "+
		"so this turn could carry on. Do not start it again. Its answer will be readable with \"/tasks %s\" "+
		"when it finishes.", agentName, taskID, taskID)
}

// Detach lets go of one synchronous sub-agent, and reports whether there
// was one to let go of.
func (tm *TaskManager) Detach(taskID string) bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.detachLocked(taskID)
}

// detachLocked is Detach for a caller already holding tm.mu.
func (tm *TaskManager) detachLocked(taskID string) bool {
	ch, ok := tm.detach[taskID]
	if !ok || tm.ending[taskID] {
		return false
	}
	select {
	case <-ch:
		// Already let go. Closing it twice would panic, and asking twice
		// is what a person does when the first one looked like nothing.
		return false
	default:
		close(ch)
	}
	return true
}

// LetGo reports whether a synchronous task has been let go: its parent turn
// is no longer waiting on it. False for a task that is still attached, and
// for one this manager does not know.
func (tm *TaskManager) LetGo(taskID string) bool {
	tm.mu.Lock()
	ch, ok := tm.detach[taskID]
	tm.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// DetachChildOf lets go of whatever synchronous sub-agents are blocking
// one conversation, and names them.
//
// By conversation rather than by task id, because that is how it is
// asked: the id was printed on a line that has scrolled away, and the
// question a person has is "give me my turn back".
//
// Every one of them, not one: a debate's reviewers are the turn's
// children all at once, and letting go of one left the turn waiting on
// the others.
func (tm *TaskManager) DetachChildOf(parentSessionID string) ([]string, bool) {
	// Asked from inside an orchestration run, it is the run that is let
	// go. Its units are let go with it or not at all: one let go on its
	// own outlives Esc and the run's deadline, and a resume would start it
	// again beside itself.
	if s, err := tm.loop.Store.Get(parentSessionID); err == nil && s.Agent == runSessionAgent {
		if !tm.Detach(parentSessionID) {
			return nil, false // finished, or let go already
		}
		return []string{parentSessionID}, true
	}
	// The scan, the lets go and the count in one hold of the lock: a
	// child registering between them would be neither let go nor see
	// the count raised, and the turn would wait on it. See letGoCount.
	tm.mu.Lock()
	defer tm.mu.Unlock()
	var blocking []string
	for id, parent := range tm.syncParent {
		if parent != parentSessionID {
			continue
		}
		// One already let go stays registered until it ends, which for
		// a run is up to half an hour; it is not what is blocking the
		// turn now, so letting go must not stop at it.
		select {
		case <-tm.detach[id]:
			continue
		default:
		}
		blocking = append(blocking, id)
	}
	sort.Strings(blocking)
	var letGo []string
	for _, id := range blocking {
		// A child that is recording its end is not let go: only what was
		// is named.
		if tm.detachLocked(id) {
			letGo = append(letGo, id)
		}
	}
	if len(letGo) > 0 {
		tm.letGoCount[parentSessionID]++
	}
	return letGo, len(letGo) > 0
}

// lastAssistantText finds the most recent message.part.end event in a
// session's log and returns its accumulated text — the sub-agent's final
// answer for the turn that just completed.
func lastAssistantText(store *session.Store, sessionID string) string {
	all, err := store.Events(sessionID, 0)
	if err != nil {
		return ""
	}
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Type == events.TypeMessagePartEnd {
			text, _ := all[i].Data["text"].(string)
			return text
		}
	}
	return ""
}

// Cancel stops a running task, if it's still running. Returns false if the
// task id is unknown (already finished or never existed).
func (tm *TaskManager) Cancel(taskID string) bool {
	tm.mu.Lock()
	cancel, ok := tm.cancels[taskID]
	tm.mu.Unlock()
	if !ok {
		return false
	}
	cancel()
	return true
}

// List returns the child task sessions spawned under parentSessionID.
func (tm *TaskManager) List(parentSessionID string) []SessionSummary {
	children := tm.loop.Store.Children(parentSessionID)
	out := make([]SessionSummary, 0, len(children))
	for _, c := range children {
		out = append(out, SessionSummary{
			ID:        c.ID,
			Agent:     c.Agent,
			CreatedAt: c.CreatedAt,
		})
	}
	return out
}

// SessionSummary is the daemon/client-facing view of a task's session
// metadata (deliberately narrower than session.Session to keep the API
// surface stable if internal fields change).
type SessionSummary struct {
	ID        string    `json:"id"`
	Agent     string    `json:"agent"`
	CreatedAt time.Time `json:"created_at"`
}

// describeTask says what a delegation handed over without writing the
// text into a trace file.
//
// Identity and size, the same shape a manifest entry carries and for the
// same reason: a task is written by a model that has been reading tool
// output, and a turn log is not where that belongs. The hash is what
// makes "the same task, twice" answerable, and the size is what makes a
// runaway one visible.
func describeTask(task string) string {
	sum := sha256.Sum256([]byte(task))
	return fmt.Sprintf("task %s, %d chars", hex.EncodeToString(sum[:4]), len([]rune(task)))
}

// childAgent names the agent a task ran as, for a record that has only
// the task id. Falls back to the id itself, because a record naming the
// task is still better than one naming nothing.
func (tm *TaskManager) childAgent(taskID string) string {
	if agent := tm.loop.sessionAgent(taskID); agent != "" {
		return agent
	}
	return taskID
}
