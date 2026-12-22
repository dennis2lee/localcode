// Package events defines the append-only event log that both the TUI and
// (later) a web client consume to render a session and stay in sync.
package events

import "time"

type Type string

const (
	// TypeUserMessage records what the user typed: {"text", "model_text",
	// "local", "images"}. "model_text", if present, is what the model
	// actually received when it differs from the displayed "text" (e.g.
	// "/skill foo" expands to that skill's full body). "local": true
	// marks a message answered without any model call (/usage, /compact,
	// /config, /memory, a blocked/unknown command, ...), its paired
	// reply is a display-only echo, not something the model ever said,
	// and both are skipped when reconstructing model history from the
	// log (see agent.rehydrateHistory). "images", if present, carries
	// attached images as [{"media_type", "data"}], where data is base64
	// encoded in the JSON log.
	TypeUserMessage      Type = "message.user"
	TypeMessagePartDelta Type = "message.part.delta"
	// "message.part.end" carries the finished reply as "text". "failed":
	// true closes a reply whose stream died before it finished: the text
	// is on the record because the model said it, and it is not in the
	// history, live or rebuilt from the log, because a failed response
	// is not a turn. Its "text" is empty when the stream died after a
	// tool call and before any text; the calls a failed reply started
	// never ran. "shell_command", if present, names the "!" command
	// whose output "text" is; clients draw it as command output, and it
	// rebuilds into the history as the reply it stands for.
	TypeMessagePartEnd     Type = "message.part.end"
	TypeToolStart          Type = "tool.start"
	TypeToolEnd            Type = "tool.end"
	TypePermissionRequest  Type = "permission.request"
	TypePermissionResolved Type = "permission.resolved"
	TypeTaskSpawned        Type = "task.spawned"
	TypeTaskStatus         Type = "task.status"
	// TypeTaskProgress reports what a background task is doing right now,
	// mirrored into the parent conversation: {"task_id", "doing"}.
	//
	// Transient (broadcast, never written to a log): it is true only at
	// the moment it is sent, and a line per tool call would bury the
	// conversation it is mirrored into. A status of "running" for twenty
	// minutes says nothing about whether anything is happening; the name
	// of the tool the task is in says a great deal.
	TypeTaskProgress  Type = "task.progress"
	TypeAgentSwitched Type = "agent.switched"

	// The model's own reasoning, while it is happening:
	// {"text","fold","show_thinking"} on each delta, and
	// {"fold","elapsed_ms"?} when a block ends. Both broadcast, never
	// logged: a delta is worth watching live, and a client that is not
	// looking misses it.
	//
	// "fold" is true when the block is to be drawn labelled and folded
	// once the answer starts: the fold_thinking switch is on and the
	// model is a muse. "show_thinking" rides along with the delta, which
	// is always current because it is never replayed. "elapsed_ms" is
	// the time from the block's first delta to its end.
	TypeThinkingDelta Type = "thinking.delta"
	TypeThinkingEnd   Type = "thinking.end"
	// TypeThinkingBlock is a fold block as the record keeps it,
	// {"text","elapsed_ms"}: the whole of the reasoning and its time,
	// logged when the block ends (or when the stream stops with it
	// open), just before the broadcast thinking.end. A client folds the
	// live block on it, taking the text as authoritative the way
	// message.part.end is for a reply, and on a reload or reconnect draws
	// the block folded from it. Only fold blocks are logged; other
	// models' reasoning stays broadcast only. Never rebuilt into the
	// history the model is sent.
	TypeThinkingBlock Type = "thinking.block"
	// TypeError is {"error","recovered"?,"history_replaced"?,"fallback"?,
	// "model"?, "input_tokens"?, ...}.
	// "recovered": true is a notice from a turn that carries on.
	// "model" and the token counts of a usage event are on the error of a
	// summarization that was billed and failed (its summary came back
	// empty): the error is that call's record, and usage totals read it.
	// "fallback" names the model the turn moved to, on the notice that
	// reports the switch.
	// "history_replaced": true marks the trim that dropped the oldest
	// messages to fit the window: the daemon's usage count went with
	// them, and a client's context gauge has to let go of its reading.
	TypeError Type = "error"

	// TypeMCPStatus reports the state of every configured MCP server:
	// {"servers":[{"name","status","detail"}]}, status being one of
	// connected/degraded/disconnected. Unlike every other type here it is
	// daemon-wide rather than per-conversation, and is never written to a
	// session's event log — it describes the present moment, so replaying
	// an hour-old sequence of it to a reconnecting client would be worse
	// than useless. It is fanned out live (see daemon.broadcaster) and
	// carries the complete list every time, so a client that missed one
	// is corrected by the next.
	TypeMCPStatus Type = "mcp.status"

	// TypeSessionActivity reports that one session started or stopped
	// working. Daemon-wide, not part of any session's log: it is a fact
	// about right now, and replaying an hour of light changes to a
	// reconnecting client would be worse than useless. Clients showing a
	// per-session indicator read the current state from the session list
	// on load and keep it current from these.
	TypeSessionActivity Type = "session.activity"

	// TypeSessionArchived reports that a conversation moved between the
	// active list and the archive, in either direction: archived is the
	// flag, so one type covers both the way session.activity does.
	//
	// Daemon-wide rather than an entry in the session's own log, because
	// the clients that need it are the ones whose session list is about
	// to change, and a session-log event reaches only those already
	// looking at the conversation that is leaving the list. A client that
	// missed one is corrected by re-reading the list.
	TypeSessionArchived Type = "session.archived"

	// TypeSessionDeleted reports that a conversation is gone. Daemon-wide
	// for the same reason as the archive above: the clients that need to
	// know are the ones whose session list is about to change, and the
	// conversation's own log cannot carry the news because it has just
	// been removed. Without it a delete from another window, the TUI, or
	// this page's own "delete all" left the row in every other client's
	// sidebar until something else happened to reload the list.
	TypeSessionDeleted Type = "session.deleted"

	// TypeSettingsChanged reports the daemon-wide switches after one of
	// them moved, whoever moved it: a toggle typed at a prompt, the
	// settings window, another client entirely.
	//
	// Daemon-wide, so it goes out on the broadcast rather than into a
	// session's log. A setting is not part of any conversation, and the
	// session-scoped TypeConfigChanged could only reach clients that
	// happened to be looking at the session the command was typed in,
	// which is why a second window went on showing the old state.
	//
	// It carries every switch rather than the one that moved, so a
	// client applies a snapshot instead of merging a sequence and cannot
	// end up half-updated by a missed event. Fan-out only, no history: a
	// client that was not connected re-reads GET /api/settings on load,
	// which is where it gets these in the first place.
	TypeSettingsChanged Type = "settings.changed"

	// TypeWorkspaceChanged reports that a session moved to another
	// directory: {"path"}.
	//
	// Per session, unlike the switches above, because a workspace is: two
	// clients on one daemon can be looking at two conversations in two
	// projects, and a client repainting its workspace button because the
	// other conversation moved would be naming a directory this one does
	// not work in.
	TypeWorkspaceChanged Type = "workspace.changed"

	// TypeUsage reports the latest known token usage/context-window fill
	// for a turn: {"input_tokens","output_tokens","cached_input_tokens",
	// "cache_read_tokens","cache_write_tokens","measured","measured_images","max_context",
	// "percent","tps","show_tps","model"}. The two cache keys split
	// cached_input_tokens the way it is billed; logs written before them
	// carry cached_input_tokens alone.
	TypeUsage Type = "usage"
	// TypeCompacted marks that compaction replaced a session's in-memory
	// history with a summary: {"summary_length","manual","summary",
	// "model","input_tokens","output_tokens","cache_read_tokens",
	// "cache_write_tokens"} (the last five are omitted if the compaction
	// call didn't report usage). "summary" carries the
	// full text (not just its length) so a restart can restore the exact
	// post-compaction history — see agent.rehydrateHistory.
	TypeCompacted Type = "compacted"

	// The two ways a conversation's history is cut back on purpose, both
	// of them markers rather than edits: the log is append-only and the
	// record survives until the session is deleted. What changes is what
	// the model is sent, which is a different thing from what happened.
	//
	// TypeCleared marks "/clear": the model remembers nothing from here
	// back. No payload — the absence is the whole message, and a summary
	// would be an invented one. Deliberately not TypeCompacted with an
	// empty summary: rehydrateHistory only treats that as a barrier when
	// the summary is non-empty, so an empty one is skipped and a restart
	// replays the entire log, which is the failure the barrier exists to
	// prevent.
	TypeCleared Type = "cleared"

	// TypeRewound marks "/rewind": {"from_seq","turn_text","restored",
	// "skipped","created"}. from_seq is the sequence of the user message
	// that opened the undone turn, so replay can drop exactly the events
	// from there up to this marker — see agent.applyRewinds. The rest is
	// what the reader needs and cannot get anywhere else: the first line
	// of the prompt that was undone, and how many files were put back,
	// removed, or left alone.
	TypeRewound Type = "rewound"

	// TypeRedone marks "/redo": {"rewind_seq","turn_text","written",
	// "skipped"}. rewind_seq names the TypeRewound it cancels, so
	// applyRewinds can stop filtering that turn out — the same
	// append-only shape the rewind itself uses, where nothing is edited
	// and what the model is sent is a reading of the log.
	TypeRedone Type = "redone"

	// TypeCheckpoint records one file as it stood before a turn changed
	// it: {"tool","path","sha256","mode","existed","too_large"}. Written
	// by the write_file/edit path, once per path per turn, and read only
	// by "/rewind".
	//
	// The bytes are not here. A session's whole log is held in memory and
	// replayed to every reconnecting client, so a file's contents in an
	// event would be paid for on every reconnect; the content lives
	// content-addressed beside the log and this names it by hash.
	// "existed" false means the turn created the path, which restores as
	// a deletion rather than as a write of nothing.
	TypeCheckpoint Type = "checkpoint"
	// TypeConfigChanged reports a live settings change from "/config":
	// {"auto_compact_enabled","show_tps"}.
	TypeConfigChanged Type = "config.changed"
	// The scheduled-task events. Written to the conversation a task was
	// booked in, which is what makes its row in the panel survive a
	// reload — the same reason a background task's row is built from
	// task.spawned rather than from whatever the client happens to hold.
	//
	// TypeScheduleCreated: {"id","at","prompt","agent","by"}. "by" is
	// "person" or "model", whose words the prompt holds; absent in a log
	// written before it existed, and read as a person's.
	// TypeScheduleStatus: {"id","status","run_session","error"}. An empty
	// "run_session" says the run was deleted; one left out says nothing.
	// TypeScheduleSeen: {"id"} — somebody read the result, which is the
	// third state of the row's light.
	// TypeScheduleRenamed: {"id","name"} — cosmetic, like a session's
	// title. An empty name clears it and the row goes back to showing the
	// prompt.
	// TypeScheduleRemoved: {"id"}.
	TypeScheduleCreated Type = "schedule.created"
	TypeScheduleStatus  Type = "schedule.status"
	TypeScheduleSeen    Type = "schedule.seen"
	TypeScheduleRenamed Type = "schedule.renamed"
	TypeScheduleRemoved Type = "schedule.removed"

	// The debate events: one agent doing the work, another reviewing it,
	// round after round, with localcode counting.
	//
	// TypeDebateStarted: {"author","reviewer","model","rounds","task"} —
	// written before the first turn, so a client can say what is about to
	// happen rather than explaining it afterwards.
	// TypeDebateReview: {"round","rounds","reviewer","model","text",
	// "approved","session"}. The review itself, carried here rather than
	// as an ordinary message because it is neither the person speaking
	// nor this session's model: it is another agent's words, and a client
	// that paints it as either is lying about who said it. "session" is
	// the reviewer's own session, so the row can be opened and read.
	// TypeDebateEnded: {"reason","rounds","approved","note","collapsed"},
	// reason being one of approved / rounds / stalled / stopped / failed.
	// "note" is the sentence to show; it rides on the event rather than
	// being written as a reply, because a reply with no user message
	// before it rehydrates as a second assistant message in a row.
	// "collapsed" says the debate's rounds were taken out of the history:
	// the daemon's usage count went with them, and a client's context
	// gauge has to let go of its reading too. Logs written before the key
	// existed do not carry it.
	// TypeInputRequest is a question the model put to the person in the
	// middle of a turn: {"id", "question", "options": [...]}. The turn is
	// blocked until TypeInputResolved carries {"id","answer"} back, or
	// {"id","cancelled":true} when the turn ended first.
	//
	// A replay can carry "stale": true on this and on permission.request:
	// a question the serving daemon is not waiting on, which nothing
	// after it answers. It is never in the log. See markStaleQuestions in
	// internal/daemon. A resuming stream is also sent resolutions with
	// "stale": true and no seq, for such questions before its resume
	// point; see staleResolutions there.
	//
	// Distinct from permission.request, which looks similar and is not:
	// that answer is a policy decision with a scope and a persisted
	// rule, and this is one reply to one question.
	TypeInputRequest  Type = "input.request"
	TypeInputResolved Type = "input.resolved"

	// TypePlanUpdated is the model's own checklist for the work it is
	// doing itself: {"plan": [{"step","status"}], "explanation"?}.
	//
	// Logged rather than transient, unlike task.progress. A plan is what
	// the work was going to be, and reading it back beside what happened
	// is most of the value: a session that ends with two steps still
	// pending says so in the transcript, and says it after a restart.
	TypePlanUpdated Type = "plan.updated"

	// TypeMemorySession is a note the model saved for this conversation
	// alone, with memory_save in session scope: {"name","content"}, or
	// {"name","forgotten":true} when memory_forget took it back.
	//
	// Logged, because the log is where a conversation's state lives:
	// replaying it rebuilds the notes after a restart, a rewind takes back
	// the notes of the turns it undoes, a fork keeps them, and /clear
	// starts the notes over with the history. Forgetting one takes it out
	// of what the model is shown; the event that saved it stays in the
	// log like every other event.
	TypeMemorySession Type = "memory.session"

	TypeDebateStarted Type = "debate.started"
	TypeDebateReview  Type = "debate.review"
	TypeDebateEnded   Type = "debate.ended"

	// TypePermissionsChanged reports this session's four permission
	// switches after one of them moved, along with the directories it
	// currently remembers approving outside the workspace.
	//
	// Its own event rather than a field on config.changed, because these
	// are per session and that one is about the daemon: a client showing
	// conversation A must not repaint its switches because conversation B
	// answered a prompt.
	TypePermissionsChanged Type = "permissions.changed"
	// TypeEffortChanged reports how hard the model is being asked to
	// think in this conversation, on the model it is on: {"model",
	// "agent", "level", "source", "levels", "note"}. Written to the log
	// rather than only broadcast, so a client that opens the
	// conversation later replays it instead of asking.
	TypeEffortChanged Type = "effort.changed"

	// TypeModelChanged reports which model a conversation answers on:
	// {"agent","profile","model","provider","source","choices"}.
	//
	// Separate from agent.switched because the two are now separate
	// choices: an agent carries a prompt and a tool allowlist as well as
	// a model, and a conversation can keep the agent while answering on
	// another model. Carries the whole list for the same reason
	// effort.changed does — a client applies a snapshot rather than
	// merging a sequence.
	TypeModelChanged Type = "model.changed"
	// TypePermissionForgotten records "/read-outside mem-clear" and its
	// write twin: {"class": "read"|"write"}. The remembered directories
	// are rebuilt from the log when a session is next looked at, and
	// without this event a forget would be undone by the next restart.
	TypePermissionForgotten Type = "permission.forgotten"
	// TypeDaemonReplaced is sent on every stream by a daemon that has
	// handed its address to a newer version of itself and is about to
	// stop serving: {"version": the new one, "pid": its process id}. A
	// client reconnects at once rather than a second later.
	TypeDaemonReplaced Type = "daemon.replaced"
	// TypeSessionRenamed reports a session's title changing: {"title"}.
	TypeSessionRenamed Type = "session.renamed"
	// TypeSessionForked opens the log of a session created by forking
	// another, naming what it was forked from: {"from", "from_title",
	// "copied"}. "copied" is how many events after this one are the copy
	// of the source's log, so a total across conversations counts the
	// calls in them once, under the conversation that made them.
	//
	// A fork is a copy of a conversation, so the two transcripts are
	// identical and nothing in either one says which is which. "Is 'fork
	// of X' the copy or the original?" is then a fair question with no
	// answer on screen — this is the answer, written where it is read.
	// Purely a note for the reader: rehydration ignores it, so the model
	// is not told it is talking to a copy.
	TypeSessionForked Type = "session.forked"
	// TypeSessionScheduled opens the log of a session created by a
	// scheduled task, naming which one and which run:
	// {"schedule","name","run","run_total","at","repeat","from"}.
	//
	// The same job session.forked does, for the same reason. Opened on
	// its own — from the session list, or from the run before it in a
	// repeating series — a run session is a conversation that begins with
	// an instruction nobody in it typed, at a moment nobody was there
	// for. This says where it came from, written where it is read.
	// Rehydration ignores it, so the model is not told about it.
	TypeSessionScheduled Type = "session.scheduled"
	// TypeDelegated marks a turn answered by a sub-agent on its own model
	// instead of the session's own: {"agent", "prompt"}. Clients show it so
	// a cheaper model answering is visible rather than silent.
	TypeDelegated Type = "delegated"
	// TypeTurnDone marks the real end of a turn: every model message,
	// tool call, and follow-up response has finished and the daemon has
	// already cleared the session's turn registration, so a message sent
	// on seeing this event cannot hit 409 (the session.activity that says
	// the session is idle comes after this event). Clients gate their
	// "waiting" state and prompt-queue drain on this, not on
	// message.part.end — that one fires per model message, and a turn
	// with tool calls has several. It is written before the next turn in
	// the session can begin, so every event of that turn comes after it
	// in the log: a question still held when it arrives was not asked by
	// a later turn.
	TypeTurnDone Type = "turn.done"
	// TypeTurnCancelled marks a turn stopped on purpose by the user
	// (Esc in the TUI, POST /api/sessions/{id}/cancel), as opposed to
	// TypeError which means something went wrong. Clients use it to stop
	// showing a spinner without printing a scary message. Written before
	// the next turn can begin, as TypeTurnDone is.
	TypeTurnCancelled Type = "turn.cancelled"
)

// Event is one entry in a session's append-only log. Seq is monotonically
// increasing per session; clients poll/subscribe with `since=<seq>`.
type Event struct {
	Seq       uint64         `json:"seq"`
	Session   string         `json:"session"`
	Type      Type           `json:"type"`
	Timestamp time.Time      `json:"timestamp"`
	Data      map[string]any `json:"data,omitempty"`
}

// Image records one image attached to a user message.
// In the JSON log, Data is base64 encoded by encoding/json.
type Image struct {
	MediaType string `json:"media_type"`
	Data      []byte `json:"data"`
}
