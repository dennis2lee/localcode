// Package daemon exposes the core agent loop over HTTP + Server-Sent
// Events, so the TUI and a Web UI can be equal, independent clients of the
// same running session instead of the TUI calling agent.Loop in-process.
//
// Session state lives entirely on the server: clients never hold
// conversation history themselves, only a `since` sequence number they use
// to resume the event stream.
package daemon

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"

	"localcode/internal/agent"
	"localcode/internal/appctl"
	"localcode/internal/browser"
	"localcode/internal/events"
	"localcode/internal/mcp"
	"localcode/internal/provider"
	"localcode/internal/rdp"
	"localcode/internal/sshterm"
	"strconv"
	"sync"
	"time"
)

type Daemon struct {
	Loop    *agent.Loop
	Broker  *agent.PermissionBroker
	Tasks   *agent.TaskManager
	Version string

	// Browser is the browser the model works in, shown in the GUI's
	// browser panel. Nil when the daemon was built without one.
	Browser        *browser.Manager
	browserViewers browserViewers
	browserStreams browserStreams
	// SSH holds the conversations' SSH terminals, shown in the SSH panel.
	// Nil when the daemon was built without one.
	SSH *sshterm.Manager
	// PowerShell holds the conversations' PowerShell terminals, shown in
	// the PowerShell panel. Nil where there is none (anywhere but Windows).
	PowerShell *sshterm.Manager
	// RDP is the desktop window's remote desktop connections, shown in its
	// remote desktop panel. Nil unless the daemon is behind a desktop
	// window on Windows (rdp.go).
	RDP      rdp.Host
	rdpPanel rdpPanelState
	// Apps is the application windows on this computer connected to
	// conversations (apps.go). Nil in a daemon built without them.
	Apps *appctl.Manager
	// SSHRestoreDir and BrowserRestoreDir are where each conversation's
	// SSH terminals and browser tabs are kept for a restart to bring back
	// (restore.go). Empty keeps nothing of that kind.
	SSHRestoreDir     string
	BrowserRestoreDir string
	// SweepSnapshots removes the snapshots past their age (see internal/
	// agent's snapshots.go). StartRestore runs it a minute after the
	// daemon begins serving and once a day after. Nil runs nothing,
	// which is every test's daemon: a sweep reads the home directory.
	SweepSnapshots  func()
	restoreMu       sync.Mutex
	restoreStarted  bool
	restoreReleased bool
	sshKeeper       *restoreKeeper[sshterm.SavedConv]
	browserKeeper   *restoreKeeper[browser.SavedTabs]
	// browserPending is each conversation's tabs taken from a restart and
	// not opened yet: they open when a window shows its browser panel.
	browserPendingMu sync.Mutex
	browserPending   map[string]browser.SavedTabs
	browserOpening   map[string]bool
	// browserGen counts, per conversation, the times its waiting tabs
	// were dropped, so an open under way can tell its list from a new one.
	browserGen map[string]uint64
	// ListenHost is the host name the daemon was started to listen on,
	// which every route accepts as well as an address and localhost
	// (RefuseOtherSites).
	ListenHost string
	// updateConfirm is when "/update" last refused for open SSH
	// connections: a second "/update" soon after goes ahead.
	updateConfirm time.Time

	// mcpMu guards MCP, which "/reset-mcp" can swap while requests are
	// reading it.
	mcpMu sync.Mutex
	// MCP is nil when no MCP servers are configured — handleListMCPServers
	// reports an empty list in that case rather than requiring callers to
	// special-case it.
	MCP *mcp.Manager

	// AllowUpdateInstall lets this daemon download a new release and start
	// the platform's installer. Set only where the daemon and the person
	// clicking share a machine — the desktop window — for the same reason
	// PickDirectory is: over --server, the button would replace the program
	// on the *server*, at the request of a browser somewhere else. Checking
	// for a release is not gated; only installing one is.
	AllowUpdateInstall bool
	// DesktopWindow says this daemon serves the native desktop window in
	// this process. Only the window's install reply promises a return:
	// the installer starts when the window closes, and the window opens
	// again when the installer has finished. Everywhere else the reply
	// tells the person to quit, because a new console is not theirs.
	DesktopWindow bool
	// Restart brings this program back up on the binary that has just
	// replaced it. Nil where that cannot be done — a daemon someone
	// reached over the network is not one to restart from a browser, and
	// on Windows the installer owns the replacement — and where it is nil
	// the update is reported as installed with a restart left to the user,
	// which is what every install did before this existed.
	//
	// It is called after the response has gone out, because on Unix it
	// replaces this process image and nothing after it runs.
	Restart func()

	// Shutdown, if set, stops this daemon's process. Wired for the daemon
	// that took over an address from an older one: the TUI that stayed
	// behind in the old process asks this when it exits, so a daemon with
	// nothing attached does not run on. See handleShutdown.
	Shutdown func()

	// Handoff, if set, replaces this daemon with the binary now on disk
	// without stopping the process: the new one takes the listener, this
	// one finishes its turns. Wired by the process that owns the listener,
	// which is why it is a hook. It takes the version being handed to,
	// for the event the streams get.
	Handoff func(version, binary string) error

	// The daemon this one replaced may still be writing some sessions.
	// ownedAtStart is which ones it listed when this daemon started;
	// tookOver marks each as re-read once the old daemon let go of it,
	// and takingOver holds each whose re-read is running, for the writes
	// that have to wait for it. See handoff.go.
	takeoverMu   sync.Mutex
	ownedAtStart map[string]bool
	tookOver     map[string]bool
	takingOver   map[string]*takeover
	// UpdateAPI overrides GitHub's API address for the update check. Empty
	// in every real build; set by tests.
	UpdateAPI string
	// UpdateWeb overrides github.com's address, which the check reads
	// instead when the API gets no answer. Empty in every real build; set
	// by tests. With UpdateAPI set and this empty there is no fallback,
	// so a test pointed at a dead API never reaches the real github.com.
	UpdateWeb string

	// ConfigPath is the config.json settings changes are written to, or
	// "" when this daemon was started without one. Empty is not an
	// error: a live setting still applies for as long as the process
	// runs, and a panel that says so is better than a control that
	// silently forgets.
	ConfigPath string

	// WindowStatePath is the file the desktop window's page keeps its own
	// settings in (see windowstate.go), or "" for a daemon that keeps
	// none. windowStateMu is held across a read and the write after it.
	WindowStatePath string
	windowStateMu   sync.Mutex

	// UploadsDir holds the files dropped on the prompt box, a directory
	// per conversation (uploads.go). Only a daemon given one removes a
	// deleted conversation's files (uploads_sweep.go); one that is not
	// keeps them under the home directory and removes none.
	UploadsDir string
	// uploadsMu is held by a sweep of deleted conversations' uploads,
	// and read-held by a fork while it copies a log that may name them.
	uploadsMu   sync.RWMutex
	uploadSweep uploadSweep

	// PickDirectory opens a native folder picker on the machine the daemon
	// runs on, and is nil unless that machine is also the one looking at
	// the screen — i.e. only the desktop-window mode sets it. A daemon
	// reached over the network must never set it: the dialog would open on
	// the server, where nobody can answer it, and block a request until it
	// was cancelled. Clients read GET /api/workspace's "can_browse" to know
	// whether to offer the button at all.
	//
	// It returns dialog.ErrCancelled when the user dismisses the dialog.
	PickDirectory func(ctx context.Context, startDir string) (string, error)

	// RevealDirectory opens a directory in the machine's file manager. Set
	// and left nil under exactly the same rule as PickDirectory, and for
	// the same reason: a window opened on a machine nobody is looking at
	// helps nobody. Clients read "can_reveal" from GET /api/workspace.
	RevealDirectory func(ctx context.Context, dir string) error

	// Policy answers the four permission switches for a session. Built
	// here from the loop's own store and config, so the daemon and the
	// tool registry cannot disagree about what a session has said.
	Policy *agent.PermissionPolicy

	mux *http.ServeMux

	// turns tracks which sessions currently have a turn in flight and how
	// to cancel each one — see turns.go.
	turns turnTracker

	// workAnnounce is the announcement each session has coming for work
	// that happened in it (workHappened), so a burst is told once.
	workMu       sync.Mutex
	workAnnounce map[string]bool
	// activityMu orders session.activity announcements. See
	// announceActivity.
	activityMu sync.Mutex

	// settingsMu numbers the daemon-wide settings: settingsSeq is the
	// number the last settings.changed carried. See settingsChanged.
	//
	// settingsEpoch names this daemon's count, and is new at every start.
	// A page keeps the number it has drawn across a reconnect, and a
	// daemon that replaced the one it was talking to (a restart, an
	// update's handover) counts from the start again: compared as numbers
	// alone, the page would draw none of its changes. The page compares
	// numbers within one epoch and takes a new one as current. A count
	// from the clock instead failed with a clock set back between the two
	// starts. Found by review.
	settingsMu    sync.Mutex
	settingsSeq   uint64
	settingsEpoch string

	// daemonEvents fans out events that belong to the daemon rather than
	// to a conversation (MCP status), which is why they bypass the
	// session event log entirely — see broadcast.go.
	daemonEvents *broadcaster

	// msiNoticeMu serializes the failed-install check-and-mark in
	// maybeMSINotice, so two streams opening at once cannot both draw
	// it. See sse.go.
	msiNoticeMu sync.Mutex
}

// New builds the daemon's HTTP handler. webFS, if non-nil, is served at "/"
// (the embedded Web UI); pass nil to run headless (TUI-only). version is
// reported back to clients via GET /api/version (e.g. for the /version
// prompt command) — it identifies the *daemon's* build, which matters when
// a TUI is attached to a remote core over --server. mcpManager may be nil
// (no MCP servers configured).
func New(loop *agent.Loop, broker *agent.PermissionBroker, tasks *agent.TaskManager, mcpManager *mcp.Manager, webFS fs.FS, version string) *Daemon {
	d := &Daemon{
		Loop:          loop,
		Broker:        broker,
		Tasks:         tasks,
		MCP:           mcpManager,
		Version:       version,
		mux:           http.NewServeMux(),
		turns:         newTurnTracker(),
		daemonEvents:  newBroadcaster(),
		settingsEpoch: newSettingsEpoch(),
	}
	// The agent loop asks for mid-turn input at every tool call; the queue
	// itself lives here, because only the daemon knows whether a turn is
	// still registered as running. Wired at construction so no path can
	// build a daemon whose loop silently ignores what someone typed.
	loop.PendingInput = d.turns.takeOne
	loop.UserWaiting = d.turns.hasPending
	loop.TurnIn = func(ids []string) bool { return len(d.turns.anyBusy(ids)) > 0 }

	// The broker needs the switches for the "allow anywhere outside this
	// project" answer, which turns one on rather than remembering
	// something only it can see, and the daemon needs to be told so a
	// window showing the switches follows an answer given at the prompt.
	d.Policy = agent.NewPermissionPolicy(loop.Store, loop.Config)
	broker.SetPolicy(d.Policy, d.announceSessionPermissions)
	loop.OnPermissionsChanged = d.announceSessionPermissions
	loop.ForgetOutside = broker.ForgetOutside
	if loop.Store != nil {
		d.noteOwnedAtStart()
	}

	d.routes(webFS)
	// Every status change becomes one live event carrying the whole list.
	// Registered here rather than by the caller so no wiring path can
	// forget it and leave clients with an indicator that never moves.
	// One event per session whose turn starts or ends, so the session
	// list can show which conversations are working without polling —
	// and, more to the point, which one is holding up a workspace change.
	//
	// The event carries everything the session is doing, not only its
	// turn, and so it is sent from every place one of those things
	// changes: a turn starting or ending, a task it started starting or
	// unwinding, and a question for a person going up or coming down.
	d.turns.onChange = func(sessionID string, _ bool) { d.announceActivity(sessionID) }
	if tasks != nil {
		tasks.OnTasksChanged(d.announceActivity)
	}
	// And work in it, which moves the time the list shows: a message
	// sent as well as a turn ended.
	if loop.Store != nil {
		loop.Store.OnWork(d.workHappened)
	}
	if broker != nil {
		broker.OnAskingChanged(d.announceActivity)
	}
	if loop != nil && loop.Input != nil {
		loop.Input.OnAskingChanged(d.announceActivity)
	}
	// One place every switch change becomes an event, wired here so no
	// path that changes a setting can forget it: the toggle commands
	// call the loop's hook, and the settings endpoints call this method
	// directly.
	loop.OnSettingsChanged = d.announceSettings
	// "/status" asks the daemon what is attached, because the manager
	// lives here and "/reset-mcp" replaces it. Reading it through
	// mcpManager() rather than closing over the argument is what makes a
	// reset visible to the command instead of leaving it describing
	// servers that are no longer running.
	loop.MCPStates = func() []agent.IntegrationState {
		m := d.mcpManager()
		if m == nil {
			return nil
		}
		return integrationStates(m.States())
	}
	if mcpManager != nil {
		d.watchMCP(mcpManager)
	}
	return d
}

func (d *Daemon) Handler() http.Handler {
	return refuseTheModelsBrowser(RefuseOtherSites(func() string { return d.ListenHost }, CanonicalWrites(d.ownershipGate(d.appsSettleGate(d.mux)))))
}

func (d *Daemon) routes(webFS fs.FS) {
	d.mux.HandleFunc("GET /api/version", d.handleVersion)
	d.mux.HandleFunc("POST /api/daemon/shutdown", d.handleShutdown)
	d.mux.HandleFunc("GET /api/update", d.handleUpdateCheck)
	d.mux.HandleFunc("POST /api/update/install", d.handleUpdateInstall)
	d.mux.HandleFunc("GET /api/trace", d.handleTrace)
	d.mux.HandleFunc("GET /api/usage", d.handleUsage)
	d.mux.HandleFunc("GET /api/settings", d.handleGetSettings)
	d.mux.HandleFunc("GET /api/window/state", d.handleGetWindowState)
	d.mux.HandleFunc("PUT /api/window/state", d.handleSetWindowState)
	d.mux.HandleFunc("POST /api/settings/auto-delegate", d.handleSetAutoDelegate)
	d.mux.HandleFunc("POST /api/settings/smart-agent", d.handleSetSmartAgent)
	d.mux.HandleFunc("POST /api/settings/ssh", d.handleSetSSH)
	d.mux.HandleFunc("POST /api/settings/ssh-restore", d.handleSetSSHRestore)
	d.mux.HandleFunc("GET /api/ssh", d.on(sshRoutes, d.handleTermLive))
	d.mux.HandleFunc("GET /api/sessions/{id}/ssh", d.on(sshRoutes, d.handleTermState))
	d.mux.HandleFunc("GET /api/sessions/{id}/ssh/stream", d.on(sshRoutes, d.handleTermStream))
	d.mux.HandleFunc("POST /api/sessions/{id}/ssh/connect", d.handleSSHConnect)
	d.mux.HandleFunc("POST /api/sessions/{id}/ssh/{term}/input", d.on(sshRoutes, d.handleTermInput))
	d.mux.HandleFunc("POST /api/sessions/{id}/ssh/{term}/size", d.on(sshRoutes, d.handleTermSize))
	d.mux.HandleFunc("POST /api/sessions/{id}/ssh/{term}/hold", d.on(sshRoutes, d.handleTermHold))
	d.mux.HandleFunc("POST /api/sessions/{id}/ssh/{term}/answer", d.on(sshRoutes, d.handleTermAnswer))
	d.mux.HandleFunc("POST /api/sessions/{id}/ssh/{term}/reconnect", d.on(sshRoutes, d.handleTermReconnect))
	d.mux.HandleFunc("DELETE /api/sessions/{id}/ssh/{term}", d.on(sshRoutes, d.handleTermClose))
	// The PowerShell panel: the same routes over the PowerShell terminals,
	// and open in place of connect. See ssh.go.
	d.mux.HandleFunc("POST /api/settings/powershell", d.handleSetPowerShell)
	d.mux.HandleFunc("GET /api/powershell", d.on(powershellRoutes, d.handleTermLive))
	d.mux.HandleFunc("GET /api/sessions/{id}/powershell", d.on(powershellRoutes, d.handleTermState))
	d.mux.HandleFunc("GET /api/sessions/{id}/powershell/stream", d.on(powershellRoutes, d.handleTermStream))
	d.mux.HandleFunc("POST /api/sessions/{id}/powershell/open", d.handlePowerShellOpen)
	d.mux.HandleFunc("POST /api/sessions/{id}/powershell/{term}/input", d.on(powershellRoutes, d.handleTermInput))
	d.mux.HandleFunc("POST /api/sessions/{id}/powershell/{term}/size", d.on(powershellRoutes, d.handleTermSize))
	d.mux.HandleFunc("POST /api/sessions/{id}/powershell/{term}/hold", d.on(powershellRoutes, d.handleTermHold))
	d.mux.HandleFunc("POST /api/sessions/{id}/powershell/{term}/reconnect", d.on(powershellRoutes, d.handleTermReconnect))
	d.mux.HandleFunc("DELETE /api/sessions/{id}/powershell/{term}", d.on(powershellRoutes, d.handleTermClose))
	// The right-click menu's Translate, and its setting. See translate.go.
	d.mux.HandleFunc("POST /api/translate", d.handleTranslate)
	d.mux.HandleFunc("POST /api/settings/translate", d.handleSetTranslate)
	// The remote desktop panel: the desktop window's connections, on
	// Windows. See rdp.go.
	d.mux.HandleFunc("POST /api/settings/rdp", d.handleSetRDP)
	d.mux.HandleFunc("GET /api/sessions/{id}/rdp", d.handleRDPState)
	d.mux.HandleFunc("POST /api/sessions/{id}/rdp/connect", d.handleRDPConnect)
	d.mux.HandleFunc("POST /api/sessions/{id}/rdp/{conn}/hold", d.handleRDPHold)
	d.mux.HandleFunc("DELETE /api/sessions/{id}/rdp/{conn}", d.handleRDPClose)
	// Apps on this computer: windows the person connects to a
	// conversation. See apps.go.
	d.mux.HandleFunc("POST /api/settings/apps", d.handleSetApps)
	d.mux.HandleFunc("GET /api/apps", d.handleAppsLive)
	// What the model does in conversations a window does not show: see
	// away.go.
	d.mux.HandleFunc("GET /api/away", d.handleAway)
	d.mux.HandleFunc("GET /api/apps/windows", d.handleAppsWindows)
	d.mux.HandleFunc("GET /api/sessions/{id}/apps", d.handleAppsState)
	d.mux.HandleFunc("POST /api/sessions/{id}/apps/connect", d.handleAppsConnect)
	d.mux.HandleFunc("POST /api/sessions/{id}/apps/{app}/hold", d.handleAppsHold)
	d.mux.HandleFunc("DELETE /api/sessions/{id}/apps/{app}", d.handleAppsDisconnect)
	d.mux.HandleFunc("POST /api/settings/browser", d.handleSetBrowser)
	d.mux.HandleFunc("POST /api/settings/browser-restore", d.handleSetBrowserRestore)
	d.mux.HandleFunc("POST /api/browser/import", d.handleBrowserImport)
	d.mux.HandleFunc("GET /api/sessions/{id}/browser", d.handleBrowserState)
	d.mux.HandleFunc("GET /api/sessions/{id}/browser/stream", d.handleBrowserStream)
	d.mux.HandleFunc("POST /api/browser/release", d.handleBrowserRelease)
	d.mux.HandleFunc("POST /api/sessions/{id}/browser/size", d.handleBrowserSize)
	d.mux.HandleFunc("POST /api/sessions/{id}/browser/navigate", d.handleBrowserNavigate)
	d.mux.HandleFunc("POST /api/sessions/{id}/browser/input", d.handleBrowserInput)
	d.mux.HandleFunc("GET /api/sessions/{id}/browser/selection", d.handleBrowserSelection)
	d.mux.HandleFunc("POST /api/sessions/{id}/browser/tabs", d.handleBrowserNewTab)
	d.mux.HandleFunc("POST /api/sessions/{id}/browser/tabs/{tab}/activate", d.handleBrowserActivateTab)
	d.mux.HandleFunc("DELETE /api/sessions/{id}/browser/tabs/{tab}", d.handleBrowserCloseTab)
	d.mux.HandleFunc("GET /api/sessions/{id}/snapshots/{name}", d.handleSnapshot)
	d.mux.HandleFunc("POST /api/settings/orchestrate", d.handleSetOrchestrate)
	d.mux.HandleFunc("POST /api/settings/model-invocable", d.handleSetModelInvocable)
	d.mux.HandleFunc("POST /api/settings/keep-going", d.handleSetKeepGoing)
	d.mux.HandleFunc("POST /api/settings/fold-thinking", d.handleSetFoldThinking)
	d.mux.HandleFunc("POST /api/settings/repeat-limit", d.handleSetRepeatLimit)
	d.mux.HandleFunc("POST /api/permissions/skip", d.handleSetSkipPermissions)
	d.mux.HandleFunc("POST /api/permissions/rules", d.handleAddPermissionRule)
	d.mux.HandleFunc("POST /api/permissions/rules/remove", d.handleRemovePermissionRule)
	d.mux.HandleFunc("GET /api/workspace", d.handleGetWorkspace)
	d.mux.HandleFunc("POST /api/workspace", d.handleSetWorkspace)
	d.mux.HandleFunc("POST /api/workspace/browse", d.handleBrowseWorkspace)
	d.mux.HandleFunc("POST /api/workspace/reveal", d.handleRevealWorkspace)
	d.mux.HandleFunc("GET /api/mcp-servers", d.handleListMCPServers)
	d.mux.HandleFunc("GET /api/agents", d.handleListAgents)
	d.mux.HandleFunc("GET /api/commands", d.handleListCommands)
	d.mux.HandleFunc("GET /api/skills", d.handleListSkills)
	d.mux.HandleFunc("GET /api/slash-commands", d.handleListSlashCommands)
	d.mux.HandleFunc("POST /api/sessions", d.handleCreateSession)
	d.mux.HandleFunc("GET /api/sessions", d.handleListSessions)
	d.mux.HandleFunc("GET /api/sessions/{id}", d.handleGetSession)
	d.mux.HandleFunc("DELETE /api/sessions/{id}", d.handleDeleteSession)
	d.mux.HandleFunc("DELETE /api/sessions", d.handleDeleteAllSessions)
	d.mux.HandleFunc("POST /api/sessions/order", d.handleReorderSessions)
	d.mux.HandleFunc("GET /api/sessions/groups", d.handleGetGroups)
	d.mux.HandleFunc("POST /api/sessions/groups", d.handleSetGroups)
	d.mux.HandleFunc("POST /api/sessions/{id}/group", d.handleSetSessionGroup)
	d.mux.HandleFunc("POST /api/sessions/{id}/agent", d.handleSwitchAgent)
	d.mux.HandleFunc("POST /api/sessions/{id}/rename", d.handleRenameSession)
	d.mux.HandleFunc("POST /api/sessions/{id}/fork", d.handleForkSession)
	d.mux.HandleFunc("POST /api/sessions/{id}/archive", d.handleArchiveSession)
	d.mux.HandleFunc("POST /api/sessions/{id}/retrieve", d.handleRetrieveSession)
	d.mux.HandleFunc("POST /api/sessions/{id}/messages", d.handleSendMessage)
	d.mux.HandleFunc("POST /api/sessions/{id}/uploads", d.handleUploadFile)
	d.mux.HandleFunc("GET /api/sessions/{id}/events", d.handleEvents)
	d.mux.HandleFunc("GET /api/sessions/{id}/usage", d.handleSessionUsage)
	// The four switches, per session. Registered before the pattern that
	// takes a {permId}, which they cannot collide with (Go's mux matches
	// the more specific literal), but read together they are two
	// different things at one path: one answers a pending question, the
	// other configures which questions get asked.
	// Work booked for later. The list on open, then the schedule.*
	// events on this conversation's own stream.
	d.mux.HandleFunc("GET /api/sessions/{id}/schedules", d.handleListSchedules)
	d.mux.HandleFunc("POST /api/sessions/{id}/schedules", d.handleBookSchedule)
	d.mux.HandleFunc("POST /api/schedules/preview", d.handlePreviewSchedule)
	d.mux.HandleFunc("POST /api/sessions/{id}/schedules/{sid}/seen", d.handleSeenSchedule)
	d.mux.HandleFunc("POST /api/sessions/{id}/schedules/{sid}/rename", d.handleRenameSchedule)
	d.mux.HandleFunc("DELETE /api/sessions/{id}/schedules/{sid}", d.handleDeleteSchedule)
	d.mux.HandleFunc("GET /api/sessions/{id}/effort", d.handleGetSessionEffort)
	d.mux.HandleFunc("POST /api/sessions/{id}/effort", d.handleSetSessionEffort)
	d.mux.HandleFunc("GET /api/sessions/{id}/model", d.handleGetSessionModel)
	d.mux.HandleFunc("POST /api/sessions/{id}/model", d.handleSetSessionModel)
	d.mux.HandleFunc("GET /api/sessions/{id}/permissions", d.handleGetSessionPermissions)
	d.mux.HandleFunc("POST /api/sessions/{id}/permissions", d.handleSetSessionPermission)
	d.mux.HandleFunc("POST /api/sessions/{id}/permissions/forget", d.handleForgetSessionOutside)
	d.mux.HandleFunc("POST /api/sessions/{id}/permissions/{permId}", d.handleResolvePermission)
	d.mux.HandleFunc("POST /api/sessions/{id}/input/{askId}", d.handleResolveInput)
	d.mux.HandleFunc("POST /api/sessions/{id}/tasks", d.handleSpawnTask)
	d.mux.HandleFunc("GET /api/sessions/{id}/tasks", d.handleListTasks)
	d.mux.HandleFunc("DELETE /api/sessions/{id}/tasks", d.handleDeleteTasks)
	d.mux.HandleFunc("DELETE /api/sessions/{id}/tasks/{taskId}", d.handleDeleteTask)
	d.mux.HandleFunc("POST /api/sessions/{id}/cancel", d.handleCancelTurn)
	d.mux.HandleFunc("POST /api/sessions/{id}/detach", d.handleDetachChild)
	d.mux.HandleFunc("POST /api/tasks/{taskId}/cancel", d.handleCancelTask)
	d.mux.HandleFunc("GET /api/tasks/{taskId}/output", d.handleTaskOutput)

	if webFS != nil {
		d.mux.Handle("/", http.FileServerFS(webFS))
	}
}

// announceSettings tells every connected client what the daemon-wide
// switches are now, whoever just moved one.
//
// A snapshot of all of them rather than the one that changed, so a
// client applies a state instead of merging a sequence and cannot end up
// half-updated by an event it missed. On the broadcast rather than in a
// session's log, because a setting belongs to the daemon and not to any
// one conversation; a client that was not connected re-reads
// GET /api/settings on load, which is the same shape.
func (d *Daemon) announceSettings() { d.settingsChanged() }

// settingsChanged announces the settings and returns the number the
// announcement carries and the snapshot it carried.
//
// Numbered, because a client hears of one change twice, by two routes
// that keep no order between them: the answer to the request that made
// it, and settings.changed on the broadcast. A page that compared values
// took its own announcement, arriving after the answer to its next
// change, for a move made somewhere else, and an answer arriving after
// the announcement of a later change was drawn over it. Each
// announcement now carries the next number, and so do the answer to the
// change that caused it and GET /api/settings: a client drops whatever
// is numbered lower than what it has drawn.
//
// The number, the snapshot and the send are taken under one lock, so the
// announcements go out in the order they are numbered and a higher number
// is always a later read. A handler answers from the snapshot its own
// announcement carried, not from its request, so an answer and the
// announcement with its number say the same.
func (d *Daemon) settingsChanged() (uint64, map[string]any) {
	d.settingsMu.Lock()
	defer d.settingsMu.Unlock()
	d.settingsSeq++
	held := d.settingsSnapshot()
	data := make(map[string]any, len(held)+1)
	for k, v := range held {
		data[k] = v
	}
	data["seq"] = d.settingsSeq
	data["epoch"] = d.settingsEpoch
	d.daemonEvents.send(events.Event{Type: events.TypeSettingsChanged, Data: data})
	return d.settingsSeq, held
}

// newSettingsEpoch is a name no earlier start of a daemon has used.
func newSettingsEpoch() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}

// settingsSnapshot is what settings.changed carries.
func (d *Daemon) settingsSnapshot() map[string]any {
	agent, match := d.autoDelegateTarget()
	appsOK, appsWhy := d.appsAvailability()
	return map[string]any{
		"auto_compact_enabled": d.Loop.AutoCompactEnabled(),
		"show_tps":             d.Loop.ShowTPS(),
		"auto_delegate":        d.Loop.AutoDelegateEnabled(),
		// The target with the switch, so the answer to a delegation
		// change can be taken from the same snapshot as the rest.
		"auto_delegate_agent":  agent,
		"auto_delegate_match":  match,
		"smart_agent":          d.Loop.SmartAgentEnabled(),
		"browser":              d.Loop.Config.BrowserLive(),
		"browser_restore":      d.Loop.Config.BrowserRestoreLive(),
		"ssh":                  d.Loop.Config.SSHLive(),
		"ssh_restore":          d.Loop.Config.SSHRestoreLive(),
		"powershell":           d.Loop.Config.PowerShellLive(),
		"rdp":                  d.Loop.Config.RDPLive(),
		"apps":                 d.Loop.Config.AppsLive(),
		"apps_available":       appsOK,
		"apps_reason":          appsWhy,
		"apps_supported":       d.appsSupported(),
		"apps_requestable":     d.appsRequestable(),
		"translate_agent":      d.Loop.TranslateAgent(),
		"translate_target":     translateTarget(d),
		"skip_permissions":     d.Loop.Config.PermissionsSkipped(),
		"keep_going":           d.Loop.KeepGoingEnabled(),
		"fold_thinking":        d.Loop.FoldThinkingEnabled(),
		"repeat_limit":         d.Loop.RepeatLimit(),
		"auto_compact_percent": d.Loop.CompactPercent(),
		// The display and orchestration switches, which the clients
		// already apply from here and which were never sent: a
		// "/thinking off" typed in the TUI left an open Web UI
		// painting reasoning until it was reloaded.
		"show_thinking":   d.Loop.ShowThinking(),
		"show_timestamps": d.Loop.ShowTimestamps(),
		"orchestrate":     d.Loop.OrchestrateEnabled(),
		// Announced by its own endpoint and missing from what was
		// announced, so a second window kept showing the old state.
		"model_invocable": d.Loop.ModelInvocableEnabled(),
	}
}

// watchMCP forwards a manager's status changes to every connected
// client. Split out of New because "/reset-mcp" builds a new manager
// mid-run, and the new one needs the same wiring or the indicator stops
// moving exactly when somebody is watching it.
func (d *Daemon) watchMCP(m *mcp.Manager) {
	m.OnStatusChange(func([]mcp.ServerState) { d.forwardMCPStatus(m) })
}

// forwardMCPStatus tells every client what m reports now, while m is the
// manager this daemon serves.
//
// A manager "/reset-mcp" has replaced can still report: its callback was
// read before it was closed, and runs after. What it says then is about
// servers that are stopped, and a client would show it until the next
// change, which for a healthy new manager may never come. So it is
// dropped. The check and the send are under the lock SwapMCP announces
// under, so a report that passed the check is out before the new
// manager's announcement. And the state sent is read here rather than
// taken from the callback, so two reports racing each other both carry
// the newest state, and an older one cannot arrive last.
func (d *Daemon) forwardMCPStatus(m *mcp.Manager) {
	d.mcpMu.Lock()
	defer d.mcpMu.Unlock()
	if d.MCP != m || m == nil {
		return
	}
	d.daemonEvents.send(events.Event{
		Type: events.TypeMCPStatus,
		Data: map[string]any{"servers": m.States()},
	})
}

// SwapMCP replaces the manager "/reset-mcp" just rebuilt, wires its
// status changes to clients, and announces the new state so every
// indicator moves without being asked. Wired before it is current, so a
// change in between is not lost: it is forwarded once it is current, by
// the announcement made here under the same lock.
func (d *Daemon) SwapMCP(m *mcp.Manager) {
	if m != nil {
		d.watchMCP(m)
	}
	d.mcpMu.Lock()
	d.MCP = m
	d.mcpMu.Unlock()
	d.forwardMCPStatus(m)
}

// mcpManager reads the current manager under the same lock SwapMCP
// writes it with.
func (d *Daemon) mcpManager() *mcp.Manager {
	d.mcpMu.Lock()
	defer d.mcpMu.Unlock()
	return d.MCP
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (d *Daemon) handleVersion(w http.ResponseWriter, r *http.Request) {
	// The pid is how a client tells one daemon from the one that replaced
	// it on the same address.
	writeJSON(w, http.StatusOK, map[string]any{"version": d.Version, "pid": os.Getpid()})
}

// handleListMCPServers reports every configured MCP server and its
// current state (an empty list if none are configured, or MCP itself is
// nil). Servers that failed to come up are included, as disconnected —
// leaving them out made a broken server indistinguishable from one nobody
// had configured, which is the opposite of what an indicator is for.
//
// This is the load-time read; changes after that arrive as
// events.TypeMCPStatus on the session event stream.
func (d *Daemon) handleListMCPServers(w http.ResponseWriter, r *http.Request) {
	states := []mcp.ServerState{}
	if m := d.mcpManager(); m != nil {
		states = m.States()
	}
	writeJSON(w, http.StatusOK, states)
}

//go:embed all:static
var embeddedWebFS embed.FS

// WebFS returns the embedded Web UI's filesystem rooted at the static
// directory (so "/" maps to static/index.html).
func WebFS() fs.FS {
	sub, err := fs.Sub(embeddedWebFS, "static")
	if err != nil {
		panic(err) // programmer error: static/ must exist at build time
	}
	return sub
}

// maxJSONBody caps a JSON request body.
//
// A prompt is the largest thing that legitimately arrives here, and a
// megabyte of it is far beyond any conversation — the file-attach path
// has its own, larger limit and does not come through these handlers.
//
// The cap matters because `--listen` can bind something other than
// loopback: without it, `POST /api/sessions/{id}/messages` with a
// multi-gigabyte "text" is allocated in full before the empty check, and
// on success it is written into the session log. uploads.go already
// capped its own, so this was an inconsistency rather
// than a decision.
const maxJSONBody = 1 << 20

// jsonBody wraps a request body in that cap. Reading past it fails the
// decode, which every caller already handles as a bad request.
func jsonBody(w http.ResponseWriter, r *http.Request) io.Reader {
	return http.MaxBytesReader(w, r.Body, maxJSONBody)
}

// maxMessageBody is the cap on a message, which carries pasted images as
// base64: the 10 MB of images one message may hold, encoded, plus the
// ordinary cap for the text and the JSON around it. Under maxJSONBody a
// message failed to decode once its images passed about 768 KB, so the
// 10 MB limit the page checks and the daemon names could not be reached,
// and an ordinary screenshot was refused as "request body too large".
const maxMessageBody = maxJSONBody + (provider.MaxImageBytesPerMessage+2)/3*4

// messageBody is jsonBody for the messages route.
func messageBody(w http.ResponseWriter, r *http.Request) io.Reader {
	return http.MaxBytesReader(w, r.Body, maxMessageBody)
}

// httpError carries a status alongside a message, so work done inside a
// closure (see turnTracker.whileSessionIdle) can still choose the response
// it would have written itself.
type httpError struct {
	status  int
	message string
}

func (e *httpError) Error() string { return e.message }

func writeHTTPError(w http.ResponseWriter, err error) {
	var he *httpError
	if errors.As(err, &he) {
		http.Error(w, he.message, he.status)
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

// logAppend reports an event that could not be recorded.
//
// These appends shape what clients show — the TUI takes the current agent
// only from the event, not from the HTTP reply — so one that silently
// fails leaves the footer naming an agent the daemon is no longer using,
// with nothing anywhere to say so. Not fatal: the change itself has
// already happened, and refusing the request afterwards would be a
// second, invented failure. But it must not be invisible.
func logAppend(sessionID string, typ events.Type, err error) {
	if err != nil {
		log.Printf("session %s: could not record %s: %v", sessionID, typ, err)
	}
}

// integrationStates is the manager's server states as the loop reads them,
// each with the tool names its listing registered: "/mcps off" hides
// those and no others.
func integrationStates(states []mcp.ServerState) []agent.IntegrationState {
	out := make([]agent.IntegrationState, 0, len(states))
	for _, s := range states {
		out = append(out, agent.IntegrationState{
			Name: s.Name, Status: string(s.Status), Detail: s.Detail, Tools: s.Tools,
		})
	}
	return out
}
