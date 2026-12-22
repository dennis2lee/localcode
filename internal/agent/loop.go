// Package agent implements the core agent loop: send a user message, stream
// the model's response into the session's event log, execute any requested
// tool calls, and repeat until the model stops asking for tools.
package agent

import (
	"context"
	"sync"

	"localcode/internal/appctl"
	"localcode/internal/commands"
	"localcode/internal/config"
	"localcode/internal/prompt"
	"localcode/internal/provider"
	"localcode/internal/session"
	"localcode/internal/skills"
	"localcode/internal/sshterm"
	"localcode/internal/tools"
	"localcode/internal/trace"
)

const defaultSystemPrompt = "You are a helpful coding assistant with access to file and shell tools. Use them when needed; otherwise answer directly."

const defaultMaxTokens = 4096

// liveSettings are the process-global toggles "/config" flips at runtime —
// auto_compact, show_tps, auto_delegate. Kept under their own lock rather
// than Loop.mu: they are unrelated to per-session conversation history and
// usage, and sharing a mutex with those only happened because all of it
// once lived directly on Loop.
type liveSettings struct {
	mu          sync.Mutex
	autoCompact bool
	// autoCompactPercent is the context fill that triggers it.
	autoCompactPercent int
	showTPS            bool
	showThinking       bool
	// foldThinking draws a model's reasoning as a labelled block that
	// folds once the answer starts. Daemon-wide like keepGoing; a
	// profile can keep its model out of it: see foldsThinking.
	foldThinking   bool
	showTimestamps bool
	autoDelegate   bool
	// keepGoing gates the carry-on nudge. The switch is daemon-wide;
	// whether it applies to a model at all is decided in keep_going.go,
	// and only ever for one family.
	keepGoing bool
	// repeatLimit is the repeat guard's ceiling; zero is off. See
	// maxRepeatSteps for what a repeat is and config.RepeatLimit for
	// why a person gets to move it.
	repeatLimit int
	// debugLog writes every model exchange to a file per prompt. Runtime
	// only and never read from config.json: see internal/debuglog.
	debugLog bool
}

func (s *liveSettings) AutoCompact() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.autoCompact
}

func (s *liveSettings) SetAutoCompact(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoCompact = v
}

func (s *liveSettings) CompactPercent() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.autoCompactPercent
}

func (s *liveSettings) SetCompactPercent(v int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoCompactPercent = v
}

func (s *liveSettings) KeepGoing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keepGoing
}

func (s *liveSettings) SetKeepGoing(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keepGoing = v
}

func (s *liveSettings) DebugLog() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.debugLog
}

func (s *liveSettings) SetDebugLog(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.debugLog = v
}

func (s *liveSettings) RepeatLimit() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repeatLimit
}

func (s *liveSettings) SetRepeatLimit(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.repeatLimit = n
}

func (s *liveSettings) ShowTPS() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.showTPS
}

func (s *liveSettings) SetShowTPS(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.showTPS = v
}

func (s *liveSettings) ShowThinking() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.showThinking
}

func (s *liveSettings) SetShowThinking(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.showThinking = v
}

func (s *liveSettings) FoldThinking() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.foldThinking
}

func (s *liveSettings) SetFoldThinking(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.foldThinking = v
}

func (s *liveSettings) ShowTimestamps() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.showTimestamps
}

func (s *liveSettings) SetShowTimestamps(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.showTimestamps = v
}

func (s *liveSettings) AutoDelegate() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.autoDelegate
}

func (s *liveSettings) SetAutoDelegate(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoDelegate = v
}

// Loop wires a session store, tool registry, and the set of configured
// model providers together. One Loop instance is shared across sessions;
// per-session conversation history is kept in memory.
type Loop struct {
	// said remembers the one-off lines already printed about this
	// configuration — a tool switch naming nothing, and whatever joins
	// it — so a fact that does not change is not reported on every turn
	// that reads it. See sayOnce.
	saidMu sync.Mutex
	said   map[string]bool

	Store *session.Store
	// Input carries a mid-turn question to whoever is watching a session
	// and blocks until they answer. Nil in a run with nobody at the
	// keyboard, which is what makes the ask_user tool refuse there.
	Input        *InputBroker
	Tools        *tools.Registry
	Providers    map[string]provider.Provider // provider config key -> client
	Config       *config.Config
	SystemPrompt string
	// Skills backs the /skill slash command (list / load by name). It's
	// separate from the Skill *tool* the model can call on its own —
	// this is the same skill set, just also reachable directly by the
	// user typing a command instead of waiting on the model to decide to
	// use it.
	Skills []skills.Skill

	// Commands backs custom user-defined slash commands ("/<name>"),
	// loaded from .localcode/commands/*.md (project) and
	// ~/.localcode/commands/*.md (global) — see internal/commands.
	Commands []commands.Command

	// ProjectDir is the working directory custom commands resolve
	// "!`shell`" and "@file" expansions against.
	ProjectDir string

	// OnSettingsChanged, if set, is called after a toggle command moves
	// one of the daemon-wide switches. The daemon wires it to a
	// broadcast; without it a switch flipped at one prompt was invisible
	// to every client not looking at that same conversation.
	//
	// A hook rather than a direct call, for the same reason PickDirectory
	// is one: the agent loop does not know what a subscriber is, and the
	// daemon is the thing that has them.
	OnSettingsChanged func()

	// OnProjectDirChanged, if set, is called after SetProjectDir moves
	// the default workspace to a different directory. The wiring layer
	// sets it to reload the project skills and custom commands, which
	// are read from the default workspace: without it a workspace the
	// desktop client names after startup would keep serving the
	// directory the daemon started in until a manual "/reset-skills".
	//
	// A hook for the same reason ReloadSkills is one: the skill and
	// command directories live above this package. It runs without the
	// loop lock held, so it may call back into the loop, and only when
	// the directory actually changed.
	OnProjectDirChanged func()

	// Permissions answers and changes the four per-session permission
	// switches. Built in New from the same store and config the tool
	// registry's policy uses, so a command and a tool call cannot
	// disagree about what a session has said.
	Permissions *PermissionPolicy

	// Schedules holds work booked for later. Nil for a Loop built
	// without a scheduler, the same way Tasks is.
	Schedules *Scheduler

	// OnPermissionsChanged is OnSettingsChanged for the per-session ones,
	// and separate for the reason they are per session: a client showing
	// another conversation must not repaint its switches because this one
	// changed.
	OnPermissionsChanged func(sessionID string)

	// ForgetOutside backs "/read-outside mem-clear": drop the directories
	// a session has approved leaving the workspace for. The memory lives
	// in the permission broker, which is above this package.
	ForgetOutside func(sessionID string, class tools.OutsideClass) int

	// BrowserViewing reports whether a GUI window is showing this
	// conversation's browser panel right now. The browser tool is offered
	// only then: see hiddenTools. Nil (no daemon, no GUI) means never.
	BrowserViewing func(sessionID string) bool
	// BrowserWindowOpen reports whether a GUI window shows the browser
	// panel of any conversation. A turn that started with the browser
	// keeps it while one does: see browserUsable. Nil means never.
	BrowserWindowOpen func() bool
	// CloseSSH closes every SSH connection, for "/ssh off". Nil when
	// there is no SSH manager.
	CloseSSH func()
	// SSH holds the conversations' SSH terminals. Nil when there is none.
	SSH *sshterm.Manager
	// SetSSHRestore tells the daemon "/ssh restore on|off" moved the
	// setting, so it starts or stops keeping the terminals for a restart.
	// Nil when there is no daemon.
	SetSSHRestore func(bool)
	// RDP is the remote desktop panel of a desktop window on Windows. Nil
	// where there is none: the rdp tool is then never offered.
	RDP RDPPanel
	// CloseRDP closes every remote desktop connection, for "/rdp off".
	// Nil when there is no remote desktop panel.
	CloseRDP func()
	// Apps is the application windows on this computer the person
	// connected to conversations. Nil where there is no daemon (a run):
	// the apps tool is then never offered.
	Apps *appctl.Manager
	// AppsSnapshots is the directory the apps tool keeps its pictures in,
	// one directory per conversation below it. Empty keeps none.
	AppsSnapshots string
	// CloseApps disconnects every app, for "/apps off". Nil when there is
	// no daemon.
	CloseApps func()
	// ClosePowerShell closes every PowerShell terminal, for
	// "/powershell off". Nil when there is no PowerShell manager.
	ClosePowerShell func()
	// PowerShell holds the conversations' PowerShell terminals. Nil where
	// there is none, which is everywhere but Windows.
	PowerShell *sshterm.Manager
	// SetBrowserRestore tells the daemon "/browser restore on|off" moved
	// the setting. Nil when there is no daemon.
	SetBrowserRestore func(bool)
	// CloseBrowser quits the browser, for "/browser off". Nil when there
	// is none.
	CloseBrowser func()

	// SetSkills replaces the skill list and its prompt index together,
	// under the loop's own lock, which matters now that "/reset-skills"
	// can swap them while turns are running. The exported fields stay as
	// the wiring surface; these are how running code reads and writes
	// them.

	// ReloadMCP and ReloadSkills, if set, back "/reset-mcp" and
	// "/reset-skills": apply an edited configuration without restarting
	// the daemon. Hooks for the same reason OnSettingsChanged is one —
	// everything they touch (the MCP manager, the skill directories,
	// the registry swap) lives above this package, and the wiring layer
	// is the one place that has it all.
	ReloadMCP    func() (string, error)
	ReloadSkills func() (string, error)
	// RetryMCP, if set, backs "/reset-mcp <server>": reconnect one server
	// with the configuration it is running and replace its tools, leaving
	// the others connected. The same hook shape and the same reason.
	RetryMCP func(server string) (string, error)

	// MCPStates, if set, reports every configured MCP server and whether
	// it is working, for "/status". A hook for the reason the two above
	// are: the manager lives above this package, and "/reset-mcp" can
	// replace it while the loop is running, so this reads whichever one
	// is current rather than closing over one.
	//
	// Nil means no server is configured, or nothing wired it — "/status"
	// says none either way, which is true of both.
	MCPStates func() []IntegrationState

	// SelfUpdate, if set, backs "/update": install the newest release and
	// bring localcode back on it. Wired by the daemon for the same reason
	// the two above are — everything it needs (which sessions have a turn
	// in flight, whether this process is one that may replace its own
	// binary, how to restart) lives above this package.
	//
	// It takes the session that asked so it can leave that session's own
	// turn out of "is anything running": the turn recorded against it is
	// this command.
	SelfUpdate func(sessionID string) (string, error)

	// Version is the running localcode's version, for the report that
	// compares a run with an earlier one ("/llm-doctor"): a client that
	// changed between two runs is a variable the report has to name.
	Version string

	// DoctorDir is where "/llm-doctor" keeps its runs and baselines.
	// Empty means ~/.localcode/doctor.
	DoctorDir string

	// ConfigPath is the config.json the toggle commands write to, so a
	// switch flipped at the prompt survives a restart the way the same
	// switch flipped in the settings window does. Empty means there is
	// no file to write, and those commands then say the change is for
	// this run only rather than pretending it was saved.
	ConfigPath string

	// PendingInput, if set, is asked at every tool boundary inside a turn
	// whether the user has typed anything since the turn began, and
	// returns one such message at a time until it reports false.
	//
	// This is what lets someone redirect a long job without stopping it —
	// "actually, skip the tests" lands at the model's next step instead of
	// waiting for the whole turn to finish. The daemon owns the queue
	// itself (see turnTracker), because only it knows whether a turn is
	// still registered as running.
	PendingInput func(sessionID string) (string, bool)

	// UserWaiting, if set, reports whether the user has typed something
	// that has not reached the model yet. Only keep_going reads it: when
	// the person has already said what should happen next, saying "carry
	// on" for them talks over them, and their message is one turn away
	// anyway. Nil simply means "not known", which is the same answer as
	// no.
	UserWaiting func(sessionID string) bool

	// Tasks runs sub-agents in their own sessions. Set by NewTaskManager,
	// so a Loop built without one (a bare Loop in a test) simply has no
	// delegation rather than a nil dereference.
	Tasks *TaskManager

	// ProbeContextWindow, if set, asks a provider's server how big a
	// context window it is actually serving for a model — see
	// (*Loop).contextWindow and provider.OpenAICompat.ContextWindow.
	//
	// A hook rather than something this package does for itself, for the
	// same reason PickDirectory is one: it puts a request on the wire, and
	// what that costs depends on which provider is behind it. The daemon
	// wires it for the openai-compatible providers, where GET /v1/models
	// is free and is the only source that knows what a local server
	// actually loaded. Left nil, nothing is asked and the window is
	// guessed from the model name exactly as before.
	ProbeContextWindow func(ctx context.Context, providerKey, model string) (int, bool)

	// ProbeVision, if set, shows a model a test image and reports what it
	// did with it — see (*Loop).seesImages and provider.ProbeVision. Asked
	// only for a model whose profile does not set "vision" and that is
	// not a Claude model, once per provider and model.
	//
	// A hook for the same reason ProbeContextWindow is one: it is a
	// request on the wire, one small image and a one-word answer. The
	// daemon wires it for every provider (see ProbeVisionWith). Left nil,
	// nothing is asked and such a model is not sent images, as before.
	ProbeVision func(ctx context.Context, providerKey, model string) (provider.VisionProbe, error)

	// WorkspaceRules, if set, returns the AGENTS.md/CLAUDE.md section for a
	// directory, and is asked once per turn for the directory the session
	// is actually working in — see internal/rules.
	//
	// A hook rather than a string baked into SystemPrompt, because the
	// answer is not a property of the daemon. Rules used to be loaded once
	// at startup from the process's own working directory, so a session
	// working in another project was told that project's rules did not
	// exist and the startup directory's did — and a desktop build launched
	// from Finder, whose working directory is "/", had no project rules at
	// all no matter which workspace was open.
	//
	// Left nil, no project rules are added, which is what a bare Loop in a
	// test wants.
	WorkspaceRules func(dir string) string

	// Trace, if set, is where the structured record of what each turn did
	// is written — see internal/trace. Only written to while Smart Agent
	// is on (see Loop.tracer), and every call is nil-safe, so a Loop built
	// without one simply records nothing.
	Trace *trace.Writer

	// lifecycle is the boundary between admitting work into a session
	// tree and deleting one. See lifecycle.go.
	lifecycle *lifecycle

	// Memory turns auto memory on: the memory tools, the policy, each
	// session's recalled notes and its session notes. Nil is off. See
	// memory.go.
	Memory *MemoryConfig
	// memory is the per-session bookkeeping behind it.
	memory memState

	// mu guards per-session state: conversation history and both usage
	// views (see usage.go), plus ProjectDir. Process-global runtime
	// settings ("/config" toggles) live in settings instead, below —
	// unrelated state that happened to share this lock only because it
	// used to live directly on Loop.
	mu       sync.Mutex
	messages map[string][]provider.Message // sessionID -> history
	// inUse is the sessions a SendMessage is going in. See use.
	inUse map[string]*sessionUse
	usage map[string]sessionUsage // sessionID -> latest known usage
	// asked is the one-question-per-turn budget for ask_user, keyed by
	// session and cleared when the turn ends. See claimAsk.
	asked           map[string]bool
	cumulativeUsage map[string]map[string]modelTotals // sessionID -> model -> running totals, see /usage
	turnRate        map[string]turnRate               // sessionID -> this turn's tokens/generation time

	// compactFailed is the last automatic compaction that failed, per
	// session, until the history is replaced. See maybeAutoCompact.
	compactFailed map[string]compactFailure
	// pendingCommand holds a command the Command tool asked for, until
	// the turn that asked has finished. See command_run.go.
	pendingCommand map[string]string
	// resuming is the runs a /workflow resume is resuming right now, so two
	// clients asking at once cannot run the same units twice.
	resuming map[string]bool

	// turnCheckpoints is which paths this turn has already taken a copy
	// of, per session — the dedupe behind "one pre-image per path per
	// turn". Reset when a turn opens; see beginTurn in checkpoint.go.
	turnCheckpoints map[string]map[string]bool

	// pendingDebate holds a debate the Debate tool asked for, until the
	// turn that asked is over. See DebateTool.Execute: a debate runs turns
	// in the session it belongs to, and the tool call is itself inside one
	// of those, so it cannot start there without two writers appending to
	// one conversation at once.
	pendingDebate map[string]debateRun

	// probedWindows caches what a provider's server said its context
	// window is, keyed by provider+model. A zero value means "asked, and
	// it did not say" — recorded so a server that has no answer is not
	// asked again on every turn.
	probedWindows map[string]int

	// visionCache is what each model did with the test image, keyed by
	// provider+model, and visionInflight the probes running now. Both
	// under mu. See vision.go.
	visionCache    map[string]visionEntry
	visionInflight map[string]chan struct{}

	// imageLimits is the most images each model's server takes in one
	// request, keyed by provider+model, where it has said so. Under mu.
	// See image_limit.go.
	imageLimits map[string]int

	// SkillsSection is the startup-loaded half of the prompt that used
	// to be folded into SystemPrompt before the Loop ever saw it. A field
	// of its own because it is an asset of its own: a skill index is
	// user-installed procedure, and an inventory that lists it as "the
	// base prompt" cannot answer questions about it. The memory sections
	// that once sat beside it are per session now; see memory.go.
	SkillsSection string

	// Manifests is where assembly manifests are kept so a trace line's
	// manifest id can still be resolved after the call: identities,
	// hashes, reasons, exclusions, warnings and lowering, never bodies.
	// Nil is safe and simply records nothing.
	Manifests *prompt.Store

	// promptReg is the declared prompt surface (see prompt_assets.go),
	// built on first use and immutable after. Shared across turns on
	// purpose: an asset ID has to mean the same thing in every request
	// or the manifests cannot be compared.
	promptOnce sync.Once
	promptReg  *prompt.Registry

	settings liveSettings
}

func New(store *session.Store, reg *tools.Registry, providers map[string]provider.Provider, cfg *config.Config) *Loop {
	return &Loop{
		Store:        store,
		Tools:        reg,
		Providers:    providers,
		Config:       cfg,
		Permissions:  NewPermissionPolicy(store, cfg),
		SystemPrompt: defaultSystemPrompt,
		settings: liveSettings{
			autoCompact:        cfg.CompactEnabled(),
			autoCompactPercent: cfg.CompactPercent(),
			showTPS:            cfg.TPSEnabled(),
			showThinking:       cfg.ShowThinkingEnabled(),
			foldThinking:       cfg.FoldThinkingEnabled(),
			showTimestamps:     cfg.ShowTimestampsEnabled(),
			autoDelegate:       cfg.DelegateEnabled(),
			keepGoing:          cfg.KeepGoing(),
			repeatLimit:        cfg.RepeatLimit(),
		},
		messages:        map[string][]provider.Message{},
		inUse:           map[string]*sessionUse{},
		usage:           map[string]sessionUsage{},
		cumulativeUsage: map[string]map[string]modelTotals{},
		turnRate:        map[string]turnRate{},
		pendingDebate:   map[string]debateRun{},
		probedWindows:   map[string]int{},
		lifecycle:       newLifecycle(),
	}
}

// sessionUse is the turns going in one session, and what dropping its
// state was asked for meanwhile.
type sessionUse struct {
	turns  int
	then   func(sessionID string)
	recall sync.Once // see recall
}

// use marks sessionID as having a turn going, until the returned function
// is called.
//
// What the loop holds for a session is dropped when its conversation is
// archived or deleted, and a turn can be going in it then: a task's
// session a person typed in, a run whose booking was cancelled. Dropped
// under it, the rest of the turn went to the model without what it had
// been asked. So the turn keeps it, and it goes when the turn ends.
func (l *Loop) use(sessionID string) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	u := l.inUse[sessionID]
	if u == nil {
		if l.inUse == nil {
			l.inUse = map[string]*sessionUse{}
		}
		u = &sessionUse{}
		l.inUse[sessionID] = u
	}
	u.turns++
	return func() {
		l.mu.Lock()
		u.turns--
		var then func(string)
		if u.turns == 0 {
			delete(l.inUse, sessionID)
			then = u.then
		}
		l.mu.Unlock()
		if then != nil {
			then(sessionID)
		}
	}
}

// waitForTurn reports whether sessionID has a turn going, and has then
// called when it ends. Called with mu held, and what then drops is dropped
// under the same lock, so a turn that starts finds all of it or none.
func (l *Loop) waitForTurn(sessionID string, then func(string)) bool {
	u := l.inUse[sessionID]
	if u != nil {
		u.then = then
	}
	return u != nil
}

// anyInUse reports whether a turn is going in any of the sessions.
func (l *Loop) anyInUse(sessionIDs []string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, id := range sessionIDs {
		if l.inUse[id] != nil {
			return true
		}
	}
	return false
}

// ClearSessionState drops all in-memory state Loop keeps for sessionID
// (conversation history, usage snapshot, cumulative per-model totals) —
// called when a session is deleted, so its memory isn't retained forever.
// With a turn going in it, when that ends.
func (l *Loop) ClearSessionState(sessionID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.waitForTurn(sessionID, l.ClearSessionState) {
		return
	}
	l.dropSessionMemory(sessionID)
	delete(l.messages, sessionID)
	delete(l.usage, sessionID)
	delete(l.cumulativeUsage, sessionID)
	delete(l.turnRate, sessionID)
	delete(l.pendingDebate, sessionID)
	// And these, which outlived the session they were kept for. (Found
	// by review.)
	delete(l.turnCheckpoints, sessionID)
	delete(l.compactFailed, sessionID)
	// And the files it read. Not on an archive: a conversation retrieved
	// is still told of a file that changed under it.
	if l.Tools != nil {
		if g, ok := l.Tools.Files.(interface{ Forget(string) }); ok {
			g.Forget(sessionID)
		}
	}
	if l.Tasks != nil {
		// Background tasks launched from this session and never collected
		// hold their answers in the manager, not in the session log. The
		// session is going away, so nobody is coming for them.
		l.Tasks.forgetSession(sessionID)
	}
}

// claimSessionTree takes the deletion claim on sessionID and everything
// below it, and returns the ids it claimed plus the release.
//
// Two things happen here that the caller cannot do afterwards. The claim
// closes admission into the tree, and it waits for admissions already in
// flight, so the tree read after it is one nothing is still being added
// to. The loop is what covers the second level: a descendant that was not
// claimed yet could admit a child of its own between the read and the
// claim, so the set is re-read until it stops growing. It always does,
// because every pass claims strictly more and nothing can be added under
// what is already claimed.
//
// The claim is released by the caller, after the sessions are gone.
// Releasing it any earlier reopens admission into a tree that is
// half-deleted, which is the same defect one step later.
func (l *Loop) claimSessionTree(sessionID string) ([]string, func()) {
	lc := l.lifecycle
	if lc == nil {
		// A Loop built without the constructor. Nothing to claim, and no
		// reason to fail a delete over it.
		ids := []string{sessionID}
		if l.Store != nil {
			ids = append(l.Store.Descendants(sessionID), sessionID)
		}
		return ids, func() {}
	}

	claimed := map[string]bool{sessionID: true}
	order := []string{sessionID}
	lc.claim(order)

	for l.Store != nil {
		var fresh []string
		for _, id := range l.Store.Descendants(sessionID) {
			if !claimed[id] {
				claimed[id] = true
				fresh = append(fresh, id)
			}
		}
		if len(fresh) == 0 {
			break
		}
		lc.claim(fresh)
		order = append(order, fresh...)
	}

	return order, func() { lc.release(order) }
}

// StopSessionTree claims sessionID and its descendants, stops every
// background task in that tree, waits for each to unwind, and clears the
// loop state each of those sessions was holding.
//
// It returns the claimed ids and the release. The caller deletes the
// sessions and then releases: the claim has to outlive the removal, or an
// admission slips into the window between the last task stopping and the
// records going away.
//
// Deleting a conversation used to remove one record and leave the work:
// the tasks it had launched kept running, in sessions nothing lists,
// writing to a parent that no longer existed. See TaskManager.StopSession.
func (l *Loop) StopSessionTree(sessionID string) ([]string, func()) {
	return l.StopSessionTrees([]string{sessionID})
}

// StopSessionTrees is StopSessionTree for several trees at once: every
// tree is claimed first, then every task in all of them is told to stop,
// and only then is each waited for. Deleting a conversation's background
// tasks one tree at a time made the wait the sum of every task's
// unwinding rather than the longest of them.
func (l *Loop) StopSessionTrees(roots []string) ([]string, func()) {
	ids, release := l.ClaimSessionTrees(roots)
	l.StopClaimed(ids)
	return ids, release
}

// ClaimSessionTrees is the claim StopSessionTrees takes, and nothing
// more: admission into every tree is closed and the ids are returned,
// and nothing is stopped. For a caller that may still refuse once it
// knows the whole tree (a turn running in one of its sessions), and then
// releases with nothing changed. StopClaimed does the rest.
func (l *Loop) ClaimSessionTrees(roots []string) ([]string, func()) {
	var ids []string
	releases := make([]func(), 0, len(roots))
	for _, root := range roots {
		tree, release := l.claimSessionTree(root)
		ids = append(ids, tree...)
		releases = append(releases, release)
	}
	return ids, func() {
		for _, release := range releases {
			release()
		}
	}
}

// StopClaimed stops the background tasks and the scheduled runs of
// sessions ClaimSessionTrees claimed, waits for them, and clears the loop
// state each was holding.
func (l *Loop) StopClaimed(ids []string) {
	// Told to stop before the wait for its tasks: a run waiting on one
	// carries on when it ends.
	runsEnded := l.Schedules.stopRuns(ids)
	if l.Tasks != nil {
		l.Tasks.StopSession(ids)
	}
	runsEnded()
	for _, id := range ids {
		l.ClearSessionState(id)
	}
}

// StopEverything is StopSessionTree for the whole daemon: it refuses every
// admission anywhere, including new sessions and new top-level turns,
// stops all background work, and returns the release.
//
// Delete-all needs the barrier up before it checks whether anything is
// busy, not after. Checking first and stopping second left the interval
// between them open, and a turn that started in it had its session log
// removed while it was still writing to it.
func (l *Loop) StopEverything(ids []string) func() {
	if l.lifecycle == nil {
		if l.Tasks != nil {
			l.Tasks.StopSession(ids)
		}
		return func() {}
	}
	l.lifecycle.claimAll()
	if l.Tasks != nil {
		l.Tasks.StopSession(ids)
	}
	for _, id := range ids {
		l.ClearSessionState(id)
	}
	return l.lifecycle.releaseAll
}

// SessionsClosing reports whether a delete-all is in progress.
//
// Kept for reporting, not for deciding. Reading it and then acting is the
// check-then-act this whole boundary exists to remove: the answer can stop
// being true between the two. Anything that is about to start a top-level
// turn or create a conversation calls AdmitTopLevel instead, which decides
// and registers in one step.
// Drain refuses every new turn, delegation and scheduled run, then waits
// for the ones already going, until ctx ends.
//
// What StopEverything does without the stopping. That one is for
// deleting: the records the work writes to are going away, so the work
// has to go too. This one is for handing the work to another process —
// nothing is being deleted, and the whole point is that the turn in
// flight finishes where it started, in the process that has its
// history and its cache, rather than being cut off and re-run.
//
// Reports whether everything ended in time. The refusal is not lifted
// on a timeout: a daemon that has begun handing over must not start
// taking new work again, and what to do with a turn that would not end
// is the caller's decision.
func (l *Loop) Drain(ctx context.Context) bool {
	if l.lifecycle == nil {
		return true
	}
	done := l.lifecycle.claimAllUntil(ctx)
	if l.Tasks != nil {
		l.Tasks.Drain(ctx)
		done = done && ctx.Err() == nil
	}
	return done
}

func (l *Loop) SessionsClosing() bool {
	return l.lifecycle != nil && l.lifecycle.closingAll()
}

// AdmitTopLevel opens an admission window for starting a top-level turn or
// creating a conversation, or reports false if delete-all holds the
// daemon. The caller must call the returned release, and must hold the
// window until the thing it is admitting has committed: a turn until it is
// registered with the turn tracker, a session until it and its first log
// writes exist.
//
// The point is that delete-all cannot pass its busy check or take its
// cleanup snapshot while one of these is open. It either drains the
// admission and sees what it committed, or the admission is refused before
// it can commit. A read of SessionsClosing followed by a commit gives
// neither, because delete-all can claim the daemon in between.
func (l *Loop) AdmitTopLevel() (func(), bool) {
	if l.lifecycle == nil {
		return func() {}, true
	}
	if !l.lifecycle.admitTop() {
		return func() {}, false
	}
	var once sync.Once
	return func() { once.Do(l.lifecycle.admittedTop) }, true
}

// AutoCompactEnabled reports whether auto-compaction is currently on —
// process-global, toggleable live via "/config auto_compact on|off".
func (l *Loop) AutoCompactEnabled() bool { return l.settings.AutoCompact() }

// SetAutoCompactEnabled changes the live auto-compaction setting.
func (l *Loop) SetAutoCompactEnabled(v bool) { l.settings.SetAutoCompact(v) }

// CompactPercent is the context-window fill that triggers
// auto-compaction, settable live with "/auto-compact <percent>".
func (l *Loop) CompactPercent() int     { return l.settings.CompactPercent() }
func (l *Loop) SetCompactPercent(v int) { l.settings.SetCompactPercent(v) }

// KeepGoingEnabled gates the carry-on nudge daemon-wide. Whether it
// applies to a model at all is keep_going.go's question, and the answer
// is only ever yes for one family.
func (l *Loop) KeepGoingEnabled() bool     { return l.settings.KeepGoing() }
func (l *Loop) SetKeepGoingEnabled(v bool) { l.settings.SetKeepGoing(v) }

// RepeatLimit is the repeat guard's ceiling for every turn on this
// daemon, and SetRepeatLimit moves it; zero turns the guard off.
func (l *Loop) RepeatLimit() int     { return l.settings.RepeatLimit() }
func (l *Loop) SetRepeatLimit(n int) { l.settings.SetRepeatLimit(n) }

// DebugLogEnabled reports whether every model exchange is being written
// to a file per prompt, and SetDebugLogEnabled moves it. Runtime only:
// it writes the whole conversation into the workspace, which is a thing
// to switch on for a question rather than to leave in a config file.
func (l *Loop) DebugLogEnabled() bool     { return l.settings.DebugLog() }
func (l *Loop) SetDebugLogEnabled(v bool) { l.settings.SetDebugLog(v) }

// ShowTPS reports whether usage events should carry a tokens-per-second
// figure for display — process-global, toggleable live via "/config
// show_tps on|off".
func (l *Loop) ShowTPS() bool { return l.settings.ShowTPS() }

// SetShowTPS changes the live TPS-display setting.
func (l *Loop) SetShowTPS(v bool) { l.settings.SetShowTPS(v) }

// ShowThinking reports whether a client should paint reasoning while it
// arrives, and ShowTimestamps whether a time goes beside each message.
// Both live, both read by the clients rather than acted on here: what
// they change is how a transcript is drawn, and localcode does not draw
// one.
func (l *Loop) ShowThinking() bool       { return l.settings.ShowThinking() }
func (l *Loop) SetShowThinking(v bool)   { l.settings.SetShowThinking(v) }
func (l *Loop) ShowTimestamps() bool     { return l.settings.ShowTimestamps() }
func (l *Loop) SetShowTimestamps(v bool) { l.settings.SetShowTimestamps(v) }

// FoldThinkingEnabled reports the daemon-wide switch for the reasoning
// block. Whether it reaches a given stream is foldsThinking's question,
// which also asks the stream's profile.
func (l *Loop) FoldThinkingEnabled() bool     { return l.settings.FoldThinking() }
func (l *Loop) SetFoldThinkingEnabled(v bool) { l.settings.SetFoldThinking(v) }

// AutoDelegateEnabled reports whether prompts matching the auto_delegate
// rules are routed to the configured sub-agent — process-global,
// toggleable live via "/config auto_delegate on|off".
func (l *Loop) AutoDelegateEnabled() bool { return l.settings.AutoDelegate() }

// SetAutoDelegateEnabled changes the live auto-delegation setting. It has
// no effect when the config has no auto_delegate block to say which agent
// to delegate to — see delegateTarget.
func (l *Loop) SetAutoDelegateEnabled(v bool) { l.settings.SetAutoDelegate(v) }

// GetProjectDir reads ProjectDir under the same lock SetProjectDir writes
// it with — the daemon's workspace-switch endpoint changes it at runtime,
// so a concurrent "!`shell`"/"@file" expansion (see handleConfigCommand)
// must not observe a half-written value.
func (l *Loop) GetProjectDir() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ProjectDir
}

// SetSkills replaces the loaded skills and the prompt index built from
// them, atomically, so a turn assembling its prompt sees a list and an
// index from the same load.
func (l *Loop) SetSkills(list []skills.Skill, section string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Skills = list
	l.SkillsSection = section
}

// SkillList reads the loaded skills under the same lock SetSkills writes
// them with.
func (l *Loop) SkillList() []skills.Skill {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.Skills
}

// SkillIndex reads the skill prompt section the same way.
func (l *Loop) SkillIndex() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.SkillsSection
}

// SetProjectDir changes the default project directory — the one a session
// with no directory of its own works in. It no longer touches the
// process's working directory: each turn carries its session's directory
// on the context instead (see SessionDir and tools.WithWorkingDir), which
// is what lets two sessions work in two different projects at once.
//
// When the directory actually changed, OnProjectDirChanged runs after the
// lock is released, so the hook may call back into the loop. Moving to
// the same directory is a no-op and runs nothing.
func (l *Loop) SetProjectDir(dir string) {
	l.mu.Lock()
	changed := l.ProjectDir != dir
	l.ProjectDir = dir
	hook := l.OnProjectDirChanged
	l.mu.Unlock()
	if changed && hook != nil {
		hook()
	}
}

// SetCommands replaces the loaded custom commands, under the same lock
// SetSkills uses for the skill list: a workspace switch can swap them
// while turns are running, and a turn matching "/<name>" must see one
// list or the other rather than a half-written one.
func (l *Loop) SetCommands(list []commands.Command) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Commands = list
}

// CommandList reads the loaded custom commands under the lock SetCommands
// writes them with. "/reset-skills" swaps the list while other
// conversations' turns read it; read bare, that was a data race on the
// slice. (Found by review.)
func (l *Loop) CommandList() []commands.Command {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.Commands
}

// SessionDir is the directory sessionID's tools work in: the workspace
// stamped on the session, or the daemon's default when it has none.
//
// A session records its workspace at creation and whenever it is moved, so
// this survives a restart — which is the other half of the reason it is
// per-session. Before, reopening yesterday's session put its files
// wherever the daemon happened to be started today.
func (l *Loop) SessionDir(sessionID string) string {
	if sessionID != "" && l.Store != nil {
		if sess, err := l.Store.Get(sessionID); err == nil && sess.Workspace != "" {
			return sess.Workspace
		}
	}
	return l.GetProjectDir()
}

func (l *Loop) appendHistory(sessionID string, msg provider.Message) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.messages[sessionID] = append(l.messages[sessionID], msg)
}

func (l *Loop) history(sessionID string) []provider.Message {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]provider.Message, len(l.messages[sessionID]))
	copy(out, l.messages[sessionID])
	return out
}

// setHistory replaces a session's history, and drops the provider's
// token count with it.
//
// The count describes the messages it was given. A replaced history is
// not those messages, so what the count says about it is fiction:
// inputEstimate would size the next request against a conversation that
// no longer exists, and on a compaction or a debate collapse the
// fiction is several times the truth.
//
// Here rather than at the call sites, because it is a property of
// replacing a history and not of any one reason for doing it. It was at
// the call sites, and the one that collapses a debate did not have it.
// Growing a history is appendHistory, which leaves the count alone: the
// count still describes what it described, and inputEstimate adds an
// estimate of the rest.
func (l *Loop) setHistory(sessionID string, msgs []provider.Message) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.messages[sessionID] = msgs
	// Deleted here rather than through a helper, which would take this
	// same lock.
	delete(l.usage, sessionID)
	// A history replaced (compacted, cleared, rewound) is not the one an
	// automatic compaction failed on.
	delete(l.compactFailed, sessionID)
}

// ClaimSessionTree is claimSessionTree for a caller outside this package
// that needs the tree held still without stopping anything in it.
//
// Archiving is the case. It is not a delete: nothing is being removed, and
// the work already running is deliberately left alone and refused rather
// than killed. What it does need is the same guarantee the delete path
// gets, that no admission slips in between reading the tree and acting on
// it, and that is exactly what the claim is.
//
// The caller must hold the release until it has finished writing, for the
// reason StopSessionTree's does: releasing between the read and the write
// reopens admission into a tree that is half changed.
func (l *Loop) ClaimSessionTree(sessionID string) ([]string, func()) {
	return l.claimSessionTree(sessionID)
}

// ReleaseSessionMemory drops what this process is holding for a session
// that has been put away, without touching anything that cannot be rebuilt.
//
// Deliberately not ClearSessionState, which is the delete path's and also
// calls Tasks.forgetSession: that discards the answers of background tasks
// that finished and were never collected, and those exist nowhere else.
// Archiving is reversible, so it must not be the thing that loses them.
//
// Everything dropped here comes back from the event log if the
// conversation is ever retrieved. See RehydrateSession, and recall for the
// sessions under it. With a turn going in the session, it is dropped when
// that ends.
func (l *Loop) ReleaseSessionMemory(sessionID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.waitForTurn(sessionID, l.ReleaseSessionMemory) {
		return
	}
	l.dropSessionMemory(sessionID)
	delete(l.messages, sessionID)
	delete(l.usage, sessionID)
	delete(l.cumulativeUsage, sessionID)
	delete(l.turnRate, sessionID)
	delete(l.pendingDebate, sessionID)
	delete(l.compactFailed, sessionID)
	delete(l.turnCheckpoints, sessionID)
}
