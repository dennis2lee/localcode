// Two state objects with explicit ownership, instead of one flat bag of
// module-level `let`s: `app` is app-scoped and outlives a session switch
// (the agent catalog, the session list, MCP servers, settings read once at
// startup); `session` is per-conversation and gets wiped by resetSession on
// every switch. Both are exported as `const` and mutated in place — nothing
// here ever reassigns the exported binding, only its properties, so every
// importer's reference stays valid across a reset.

// VIEWER names this page to the daemon. The terminal panels send it with
// their size: the smallest visible panel showing a terminal sets it. The
// browser panel sends it with its frame stream: the daemon keeps one
// stream open for a page, because WebKit never ends one the page dropped.
export const VIEWER = 'v' + Math.random().toString(36).slice(2, 10);

export const app = {
  // turnSends moves on every prompt this page sends, and turnMoves at
  // every turn boundary the stream shows: a prompt arriving from
  // anywhere, a turn ending. Page-wide rather than per conversation, so
  // leaving a conversation and coming back does not put either back
  // where a lost-turn check started from. See resyncAfterReconnect.
  turnSends: 0,
  turnMoves: 0,
  // Set when the daemon behind this page says it is handing over, and
  // acted on when a stream next opens: see resyncAfterReconnect. Page-wide,
  // because the event is daemon-wide and the interface is the page's: kept
  // per conversation, a switch during the handover cleared it, and the page
  // went on running the replaced daemon's interface. Found by review.
  daemonReplaced: false,
  // The conversations this page is deleting, '*' for delete all: the page
  // moves off one of those itself, and session.deleted leaves it alone.
  // Ids rather than a count, because a delete of another conversation
  // under way left the page on its own conversation deleted elsewhere.
  // See the session.deleted handler.
  deletingHere: new Set(),
  agents: [],           // [{name, description, model}]
  customCommands: [],   // [{name, description}]
  skills: [],            // [{name, description}], for completing "/<skill name>"
  slashCommands: [],     // [{name, description, usage}] the daemon answers itself
  // The two display switches, daemon-wide. Defaults match the daemon's:
  // reasoning shown, times not.
  showThinking: true,
  showTimestamps: false,
  sessions: [],          // cached list rendered in the aside
  sessionGroups: [],     // ordered list of group names
  // The session panel's filter text, typed into the box above the list.
  // App-scoped rather than per session: it describes which rows are
  // shown, not what any conversation contains, so switching sessions
  // must not clear what somebody is looking for.
  sessionFilter: '',
  mcpServers: [],
  workspacePath: '',
  canBrowseWorkspace: false, // true only in the desktop-window mode
  canRevealWorkspace: false, // likewise: a file-manager window needs a screen
  // Sessions that finished a turn while you were somewhere else, and so
  // are holding an answer nobody has looked at yet. Cleared by opening
  // the session. Not persisted: "unread" means since this page loaded,
  // which is the only span in which it can be true of *you*.
  unreadSessions: new Set(),
  // What session.activity has said about each session, and when, by a
  // counter rather than a clock. A session list asked for before an event
  // and answered after it describes the moment it was asked, and painting
  // it whole would undo the event: loadSessions lays the newer fields back
  // over it. See noteActivity.
  activityTick: 0,
  liveActivity: new Map(),
  // The number of the daemon-wide settings this page has drawn: the
  // highest a settings.changed, an answer to a change, or
  // GET /api/settings carried, and the daemon count it is in. See
  // settingsCurrent.
  settingsSeq: 0,
  settingsEpoch: '',
  settingsLeftEpochs: new Set(),
  autoCompactEnabled: true,
  showTPS: true,
  autoDelegate: false,
  autoDelegateAgent: '',      // '' when config.json has no auto_delegate block
  autoDelegateMatch: [],      // glob patterns that qualify a prompt for delegation
  smartAgent: false,
  // The browser setting: whether the model may use the browser shown in
  // the desktop window's browser panel. See browser.js.
  browser: false,
  // Whether the daemon found a Chrome or Edge to run, and what the last
  // copy of the person's profile did (from, profile, skipped), or null.
  browserAvailable: true,
  browserImport: null,
  // Whether a restart opens each conversation's browser tabs again, as a
  // window shows its panel. On unless set off.
  browserRestore: true,
  // The SSH setting: whether the model may open SSH connections, shown in
  // the SSH panel. See ssh.js.
  ssh: false,
  sshAvailable: true,
  // Whether a restart opens each conversation's SSH connections again,
  // in the directory each shell was in. On unless set off.
  sshRestore: true,
  // The PowerShell setting: whether the model may work in PowerShell on
  // this computer, shown in the PowerShell panel. See powershell.js.
  // Available only where the daemon has PowerShell (Windows): false until
  // the daemon says otherwise.
  powershell: false,
  powershellAvailable: false,
  // The remote desktop setting: whether the model may work in other
  // Windows computers, shown in the remote desktop panel. See rdp.js.
  // Available only where the daemon reaches a desktop window's
  // connections (on Windows): false until the daemon says otherwise.
  rdp: false,
  rdpAvailable: false,
  // Apps on this computer: whether the model may read and work in the
  // application windows the person connects to a conversation, listed in
  // the right panel's Apps section. See apps.js. Available only where the
  // daemon can reach this computer's windows (Windows, loopback, not
  // elevated, an unlocked desktop): false until the daemon says so, and
  // appsReason says why not when it does not.
  apps: false,
  appsAvailable: false,
  appsReason: '',
  // appsSupported: this computer has apps at all (Windows, macOS), so the
  // settings say why they cannot work now. appsRequestable: turning them
  // on has the system ask the person for the permission they lack
  // (macOS's Accessibility), so the switch can be turned on before they
  // can work.
  appsSupported: false,
  appsRequestable: false,
  // Translate: the agent whose model translates a selection, and the
  // language every translation is into. See translate.js.
  translateAgent: '',
  translateTarget: 'English',
  orchestrate: false,         // the Orchestrate tool, a separate switch
  modelInvocable: false,      // whether the model may run this session's commands
  modelCommands: [],          // which ones it may run, with their slashes
  // The archive, kept apart from app.sessions rather than flagged inside
  // it. Four places read app.sessions as "a conversation you can be in",
  // and a flag would need a filter added to each of them, one of which
  // would be forgotten. Loaded lazily, when the section is first opened.
  archivedSessions: [],
  archiveOpen: false,
  orchestrateRoster: [],      // the specialist names the daemon build ships
  // The daemon default for skip_all, from config.json. What a new
  // conversation starts with; see sessionPermissions for the open one.
  skipPermissions: false,
  keepGoing: true,       // the carry-on nudge for muse models
  foldThinking: true,    // a model's reasoning drawn as a labelled block that folds
  museProfiles: [],      // the profiles in this config that run a muse model
  openProfiles: null,    // the profiles whose own fold_thinking false keeps reasoning open; null from a daemon that does not say
  repeatLimit: 0,        // nothing-new steps that end a turn; 0 (the default) is off
  zoom: 1,               // the page's own ctrl+wheel zoom, restored across reloads
  autoCompactPercent: 50,
  permissionRules: {},        // tool -> [{match, decision}]
  // What GET /api/usage answered for the usage window: {scope, models,
  // sessions, unread, note?}, each model carrying calls and the token
  // kinds usage.js's KINDS table names. The same figures /usage all
  // prints. App-scoped rather than per session because it is a fact about
  // the daemon, not about the open conversation, and cleared on every
  // opening, so a viewing never shows the previous answer while the new
  // one is on its way.
  usageSummary: null,
  // The four switches as they apply to the open conversation, plus where
  // each answer came from ('session' | 'parent' | 'default') and the
  // directories this conversation has approved leaving the project for.
  // Per session, so this is refreshed on every switch and by the
  // permissions.changed event.
  sessionPermissions: { skip_all: false, skip_tools: false, read_outside: false, write_outside: false },
  permissionSource: {},
  rememberedOutside: { read: [], write: [] },
  canEditPermissions: false,  // false when the daemon has no config.json path to persist to
};

// freshSessionState is everything that belongs to one conversation and MUST
// reset on session switch — the object being the reset unit is the point: a
// new field added here is automatically cleared by resetSession, instead of
// depending on someone remembering to add a line to a manual per-field reset.
export function freshSessionState(id) {
  return {
    sessionID: id,
    currentAgent: null,
    // connected tracks the SSE stream to the daemon, which is this client's
    // only channel to the model: while it's down, nothing typed here can
    // reach one, so it's what the status light reports as "connected".
    connected: false,
    waiting: false,
    tasks: new Map(),
    // Work booked for later in this conversation, id -> entry. Per
    // session like the tasks are, and reloaded on a switch.
    schedules: new Map(), // task_id -> {agent, status}
    lastUsage: null,   // {input_tokens, output_tokens, cached_input_tokens, cache_read_tokens, cache_write_tokens, measured, measured_images, max_context, percent, tps, show_tps, model}
    // The model this conversation chose apart from its agent, or '' when
    // the agent's own is answering. Per session and cleared on a switch
    // like everything else here: a choice made in one conversation is not
    // a fact about the next one.
    chosenModel: '',
    // Which agent the choice above was made for. The server keeps one
    // choice per agent, so a cached choice only names the next turn's
    // model while this still names the current agent — the renderer
    // ignores it otherwise, which is what stops a switch from showing
    // the agent just left.
    chosenModelAgent: '',
    runningTool: '',   // tool currently executing, shown in the status bar
    // tool_use_id -> the transcript row for that call, so tool.end can find
    // the row tool.start created and fill in its result.
    toolRows: new Map(),
    promptQueue: [],   // plain prompts submitted while a turn is in flight
    // Up/Down prompt recall, mirroring the TUI. Client-side and in-memory:
    // a typing convenience, not session state that outlives the tab.
    // The array itself belongs to the session (see promptHistories) and is
    // reattached by resetSession, so switching away and back finds the same
    // prompts rather than an empty list.
    history: [],       // this session's prompts, oldest first
    historyIdx: 0,      // === history.length means "not navigating"
    historyDraft: '',   // text stashed when recall started
    // How hard the model is asked to think, as the daemon last reported
    // it: {model, agent, level, source, levels, note}. Per session and
    // per model, so it is fetched on a switch rather than kept in app.
    effort: null,
    pendingPermission: null,
    pendingPermissionID: null,
    answeringPermissions: new Map(),
    // Requests waiting behind the one on screen, oldest first. An
    // Orchestrate fanout raises up to four at once and the broker keeps
    // one question per waiter, so a single slot would show the newest
    // arrival over the oldest unanswered one and strand the turn behind
    // it. The screen always holds the oldest unresolved request.
    pendingPermissionQueue: [],
    pendingPermissionCanAlways: false,
  // The id of a question the model asked mid-turn, or null. The next
  // message typed into the box answers it instead of starting a prompt.
  pendingAsk: null,
  // Whether the last message this page sent here was a /rewind. Only the
  // rewind it asked for gives its prompt back to the box: the log keeps
  // every rewound event, and the replay that opens the conversation put
  // an old one's prompt in the box, for the next Enter to send. Found by
  // review.
  rewindAsked: false,
  // {inFlight, stale} by question id, for each answer typed here, from
  // when it is sent until what became of its question is known. A failure
  // puts the question back while the daemon may still be waiting on it,
  // as a permission request is put back; once nobody is (stale), its line
  // says it was left unanswered. By id, since an answer to an older
  // question can still be on its way when a newer one is answered. See
  // sendMessage and askNobodyWaiting.
  answeringAsks: new Map(),
    // Model output streams as markdown, so it renders as one growing bubble
    // per model message rather than raw text nodes: currentModelEl is that
    // bubble, currentModelBuffer the raw markdown accumulated for it so far.
    currentModelEl: null,
    currentModelBuffer: '',
  };
}

export const session = freshSessionState(null);

// turnInFlight answers "is the model working on this conversation right
// now" from both things that know something about it.
//
// session.waiting is this client's own belief, set when it sends a prompt
// and cleared on turn.done. It can be wrong in the middle of a turn: a
// reload or a session switch starts it at false while a turn is still
// running, and any path that clears it early (an error the loop recovered
// from, an optimistic Esc) leaves it false with the model still going.
//
// The session listing's `busy` flag is the daemon's own answer, kept
// current by session.activity events — it is what the blinking dot in the
// session panel reads. Taking either as "working" is what stops the light
// under the prompt from sitting solid while the light in the panel, three
// inches away, blinks about the same turn.
// sessionWorking is what the session panel's blinking light means: the
// model is working in the conversation, in its own turn or in a task it
// started that is still running after the turn ended. A turn alone was
// the old test, and a conversation whose turn had finished with a task
// still working drew as finished.
export function sessionWorking(s) {
  return !!(s && (s.busy || s.tasks > 0));
}

// noteActivity records what a session.activity said, field by field, for
// loadSessions to lay over a list that was asked for before it.
export function noteActivity(d) {
  app.activityTick++;
  const cur = app.liveActivity.get(d.session) || {};
  const next = { ...cur, tick: app.activityTick, busy: !!d.busy };
  if (typeof d.tasks === 'number') next.tasks = d.tasks;
  if (typeof d.asking === 'boolean') next.asking = d.asking;
  app.liveActivity.set(d.session, next);
}

// overlayActivity puts onto a freshly listed session what an activity
// event said about it after the list was asked for.
export function overlayActivity(s, askedAt) {
  const live = app.liveActivity.get(s.id);
  if (!live || live.tick <= askedAt) return;
  s.busy = live.busy;
  if (typeof live.tasks === 'number') s.tasks = live.tasks;
  if (typeof live.asking === 'boolean') s.asking = live.asking;
}

export function currentSessionBusy() {
  const s = (app.sessions || []).find(x => x.id === session.sessionID);
  return !!(s && s.busy);
}

export function turnInFlight() {
  return session.waiting || currentSessionBusy();
}

// tasksInFlight reports whether a background task launched from this
// conversation is still going.
//
// A separate question from turnInFlight, because a background task
// deliberately outlives the turn that launched it: it does not hold the
// session's turn slot, so the daemon's busy flag goes false the moment the
// launching turn ends while several agents are still working. The light
// then said "idle" about a conversation with four models running in it.
//
// spawned as well as running: a task waiting on the concurrency lane has
// not started yet, and it is still work in flight from the reader's side.
export function tasksInFlight() {
  for (const t of session.tasks.values()) {
    if (t.status === 'spawned' || t.status === 'running') return true;
  }
  return false;
}

// Prompt recall is per conversation, and outlives a switch away from it.
//
// It used to live entirely inside the per-session state, which resetSession
// wipes — so opening another session and coming back left Up recalling
// nothing, and the prompts of the session you were in were gone for good.
// Recall is most useful exactly there: the last thing you asked in *this*
// project, after a detour through another one.
//
// Still in memory only. These are the prompts of this page's lifetime plus
// whatever the transcript replayed when the session opened (see
// recordHistoryEntry), which is what makes a reloaded session's history
// come back without anything being persisted client-side.
const promptHistories = new Map(); // sessionID -> [prompts, oldest first]

// historyLimit caps one session's recall list. The transcript tail is 400
// events, so a busy session can seed a few hundred entries; past this many
// the list has stopped being something anyone walks through with an arrow
// key and is just memory held by a page that never reloads.
export const historyLimit = 200;

export function historyFor(id) {
  if (!id) return [];
  let h = promptHistories.get(id);
  if (!h) {
    h = [];
    promptHistories.set(id, h);
  }
  return h;
}

export function forgetHistory(id) {
  promptHistories.delete(id);
  promptHistorySeqs.delete(id);
}

// The newest prompt event each recall list has taken, by its sequence.
// The replay that opens a conversation again carries prompts the list
// already holds, and each return to the conversation appended them a
// second time, until older prompts fell off the end. Found by review.
const promptHistorySeqs = new Map(); // sessionID -> seq

export function historySeq(id) {
  return promptHistorySeqs.get(id) || 0;
}

export function noteHistorySeq(id, seq) {
  promptHistorySeqs.set(id, seq);
}

// A prompt half typed belongs to the conversation it was typed in.
//
// There is one prompt box and many conversations, and switching rebuilds
// everything around the box — transcript, tasks, permission switches,
// booked work — so leaving the text in it was the one thing that followed
// you out. A sentence composed in one project arrived in another, where
// the next Enter would have sent it to a different model in a different
// directory.
//
// Stashed rather than dropped, for the same reason recall is kept per
// session: the detour into another conversation is exactly when a half
// written prompt is worth still having when you come back.
//
// In memory only, like the recall lists. A reload is not a switch.
const drafts = new Map(); // sessionID -> text typed but not sent

export function stashDraft(id, text) {
  if (!id) return;
  if (text) drafts.set(id, text);
  else drafts.delete(id);
}

export function draftFor(id) {
  return (id && drafts.get(id)) || '';
}

// returnToDraft puts a prompt nobody took back in the box of the
// conversation it was typed into, ahead of what that box holds: it was
// typed first. For a prompt still queued when the page moves to another
// conversation, and a send refused after it did, whose queue it would
// otherwise have gone into and been sent to. Text only: images attached
// to it are not kept.
export function returnToDraft(id, text) {
  if (!id || !text) return;
  const held = draftFor(id);
  stashDraft(id, held ? `${text}\n${held}` : text);
}

export function forgetDraft(id) {
  drafts.delete(id);
}

export function resetSession(id) {
  Object.assign(session, freshSessionState(id));
  // The array is shared with promptHistories rather than copied: everything
  // appended while this session is open is still there when it is reopened.
  session.history = historyFor(id);
  session.historyIdx = session.history.length;
}

// settingsCurrent says whether a state of the daemon-wide settings (an
// announcement, an answer, a read, each with its seq and epoch) is at
// least as new as what this page has drawn, and records it when it is.
//
// The page hears of a change twice, by the answer to the request that
// made it and by settings.changed, and the two keep no order between
// them. The daemon numbers each change and gives the answer and the
// announcement the same number (settingsChanged in the daemon), so what
// is older than what is drawn is told apart and not drawn. Equal is
// current: an answer and its own announcement carry the same values.
//
// Numbers are compared within one epoch, which names a daemon's count
// and is new at every start. Another epoch is a daemon that replaced the
// one this page was talking to (a restart, an update's handover), whose
// count starts again: it is current, and its count is the one compared
// from then on. Found by review: a count from the clock, compared across
// daemons, dropped everything a daemon started with its clock set back
// announced, for good.
//
// An epoch the page has left is not drawn again. During an update's
// handover the page keeps its stream to the daemon being replaced until
// that daemon has finished, and a slow answer of its, or the announcement
// of a command still running in it, can arrive after the page has taken
// the new daemon's epoch. Taken as current, it put the replaced daemon's
// state back over the new one's. A daemon the page has left does not come
// back: an epoch is new at every start, and a reload starts over. Found by
// review.
//
// Something with no number is current, as before numbers: an answer from
// a route that does not carry one.
export function settingsCurrent(m) {
  const n = m && m.seq;
  if (typeof n !== 'number') return true;
  const epoch = typeof m.epoch === 'string' ? m.epoch : '';
  if (epoch === app.settingsEpoch) {
    if (n < app.settingsSeq) return false;
  } else {
    if (app.settingsLeftEpochs.has(epoch)) return false;
    if (app.settingsEpoch) app.settingsLeftEpochs.add(app.settingsEpoch);
    app.settingsEpoch = epoch;
  }
  app.settingsSeq = n;
  return true;
}
