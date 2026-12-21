package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"localcode/internal/agent"
	"localcode/internal/appctl"
	"localcode/internal/browser"
	"localcode/internal/commands"
	"localcode/internal/config"
	"localcode/internal/credentials"
	"localcode/internal/daemon"
	"localcode/internal/egress"
	mcpclient "localcode/internal/mcp"
	"localcode/internal/memory"
	"localcode/internal/prompt"
	"localcode/internal/provider"
	"localcode/internal/rules"
	"localcode/internal/session"
	"localcode/internal/shell"
	"localcode/internal/skills"
	"localcode/internal/sshterm"
	"localcode/internal/tools"
	"localcode/internal/trace"
	"localcode/internal/userdirs"
	"strings"
	"sync"
	"time"
)

// env is the ambient machine state every builder below needs, resolved
// exactly once at startup and passed down. Each of these used to be
// re-derived — with its own error handling — at three or four separate call
// sites, which meant a build could half-succeed against two different
// answers if the process ever changed directory mid-startup.
type env struct {
	home string
	cwd  string
}

func resolveEnv() (env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return env{}, fmt.Errorf("resolve home dir: %w", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return env{}, fmt.Errorf("resolve working dir: %w", err)
	}
	return env{home: home, cwd: cwd}, nil
}

// buildDaemon wires config -> providers -> tools -> agent.Loop -> Task
// Manager -> daemon.Daemon. Shared by both --headless and the default
// embedded-daemon path.
//
// The returned cleanup func must be called when the daemon is done with —
// it shuts down any MCP server subprocesses this build started. It is never
// nil, so callers can defer it unconditionally.
//
// progress, when non-nil, is called as each step starts. This takes long
// enough to be worth narrating — several seconds is normal with a few
// MCP servers configured — and the GUI shows it on a startup screen so
// the wait reads as work rather than as a hang. nil is the right value
// for every mode that has a terminal to log to instead.
func buildDaemon(ctx context.Context, configPath string, progress func(string)) (*daemon.Daemon, func(), error) {
	if progress == nil {
		progress = func(string) {}
	}

	e, err := resolveEnv()
	if err != nil {
		return nil, nil, err
	}

	progress("reading configuration")
	cfg, err := loadConfig(configPath, e)
	if err != nil {
		return nil, nil, configLoadError{err}
	}

	// Before any client is built, because it works by replacing the
	// transport every one of them ends up using. Installed once per
	// process: a "/reset-mcp" that re-reads the config must not wrap the
	// transport a second time, and egress.Install is idempotent for that
	// reason.
	egress.Install(cfg.EgressPolicy())

	// Before anything runs a command, and before the first permission is
	// decided: whether the shell is POSIX is what decides whether a bash
	// allow rule can be trusted, and a rule resolved against the wrong
	// answer is the failure this exists to prevent.
	shell.Configure(cfg.Shell)

	progress("opening model providers")
	providers, err := buildProviders(ctx, cfg, e)
	if err != nil {
		return nil, nil, err
	}

	progress("loading sessions")
	sessionDir := filepath.Join(e.home, ".localcode", "sessions")
	store, sessionWarnings, err := session.LoadAllFromDisk(sessionDir)
	if err != nil {
		return nil, nil, err
	}
	for _, w := range sessionWarnings {
		log.Printf("session restore: %v", w)
	}

	broker := agent.NewPermissionBroker(store)
	input := agent.NewInputBroker(store)
	configFilePath := ""
	if path, err := resolvedConfigPath(configPath); err != nil {
		// Not fatal: "always allow" just falls back to session-only
		// approvals (ConfigPath == "" disables persisting), same as
		// today's behavior before this feature existed.
		log.Printf("permission: could not resolve a config.json path for \"always allow\", falling back to session-only approvals: %v", err)
	} else {
		broker.ConfigPath = path
		// The same file the toggle commands persist to. One resolution,
		// so "always allow" and "/smart-agent on" cannot end up writing
		// to two different config.json files.
		configFilePath = path
	}
	registry, err := buildRegistry(cfg, broker, store)
	if err != nil {
		return nil, nil, err
	}

	// The default workspace: the directory this process started in. It is
	// the only project known this early — no session exists yet and no
	// workspace switch has named another — and every session created
	// later inherits it, so it is also what loop.GetProjectDir returns
	// until the first switch. Passed explicitly rather than re-derived
	// inside the loaders, so startup and every later reload resolve the
	// project root the same way.
	projectDir := e.cwd

	progress("loading skills and commands")
	skillsSection, skillList, cmdList, err := buildSystemPrompt(cfg, registry, projectDir, e.home)
	if err != nil {
		return nil, nil, err
	}
	if cfg.MemoryEnabled() {
		// Notes an earlier version kept for a start directory that is
		// not a repository were every project's notes, so they become
		// user memory, once. See memory.AdoptStartDirectory. A desktop
		// window moved to its workspace (enterGUIWorkspace) looks first
		// in the directory it was started in, where an earlier version
		// kept them: "/", for a window macOS started.
		starts := []string{projectDir}
		if guiStartedIn != "" && guiStartedIn != projectDir {
			starts = []string{guiStartedIn, projectDir}
		}
		for _, start := range starts {
			if adopted, err := memory.AdoptStartDirectory(start, e.home); err != nil {
				log.Printf("memory: carrying the notes of %s into user memory: %v", memory.Dir(start, e.home), err)
			} else if adopted {
				log.Printf("memory: the notes of %s are now user memory too, in %s", memory.Dir(start, e.home), memory.UserDir(e.home))
			}
		}
	}

	cleanup := func() {}
	var mcpManager *mcpclient.Manager
	if len(cfg.MCPServers) > 0 {
		// A server that fails to connect or list tools is skipped (logged as
		// a warning), not fatal: one bad MCP server shouldn't take down the
		// whole daemon. The Manager is kept both for GET /api/mcp-servers and
		// for the cleanup func — closing it is what stops the child MCP
		// server processes, which otherwise linger until this process exits.
		var mcpTools []tools.Tool
		var warnings []error
		// Named one at a time rather than as a count: connecting means
		// spawning a subprocess and waiting for a handshake, so a server
		// that is slow or dead is what the whole startup is stuck behind,
		// and its name is the useful thing to be showing while that
		// happens.
		// The pin file is the trust audit: each server's advertised tool
		// surface is fingerprinted, and a change since the last run is a
		// warning naming the server. See internal/mcp/pins.go.
		mcpManager, mcpTools, warnings = mcpclient.Connect(ctx, cfg.MCPServers, filepath.Join(e.home, ".localcode", "mcp-pins.json"), func(name string) {
			progress("connecting to MCP server " + name)
		})
		for _, w := range warnings {
			log.Printf("mcp: %v", w)
		}
		for _, t := range mcpTools {
			registry.Register(t)
		}
		if mcpManager != nil {
			// A server can die at any point in a long session, and a tool
			// call is the only other thing that would notice — which only
			// happens when the model reaches for it. Without this poll an
			// idle client's indicator would keep claiming a long-dead
			// server was fine.
			mcpManager.StartHealthChecks(ctx)
			// Shutdown goes through currentMCP below, which "/reset-mcp"
			// updates, so the servers closed are the ones actually
			// running rather than the ones that were at startup.
		}
	}

	loop := agent.New(store, registry, providers, cfg)
	loop.SkillsSection = skillsSection
	loop.Skills = skillList
	loop.Commands = cmdList
	loop.ProjectDir = projectDir
	loop.ConfigPath = configFilePath
	loop.Memory = memoryConfig(cfg, e.home, true)
	loop.Version = version
	loop.Input = input
	// "/rewind" needs a copy of a file as it was before the turn changed
	// it, and the only place the resolved path exists is inside
	// internal/tools. Wired here rather than in buildOneShot: a run prints
	// one answer and exits, so there is no later turn to rewind from, and
	// its store keeps nothing on disk for a pre-image to live beside.
	registry.BeforeWrite = loop.CheckpointWrite
	// The structured turn log. Opened whatever the setting says, because
	// the setting is live and a daemon started with Smart Agent off can
	// have it turned on ten minutes later; nothing is written until then
	// (see Loop.tracer), and the file itself is not created until the
	// first record.
	if tw, err := trace.Open(filepath.Join(e.home, ".localcode", "trace")); err != nil {
		log.Printf("trace: %v (turn tracing is off for this run)", err)
	} else {
		// Retention is applied at open and at each day rotation, so a
		// daemon left running for months does not accumulate a file per
		// day forever. See trace.SetRetention for the defaults.
		tw.SetRetention(cfg.TraceMaxAgeDays, cfg.TraceMaxTotalMB)
		// The manifest store sits beside the trace and is bounded by the
		// same two settings: a manifest whose trace line has been
		// pruned is not worth keeping, and one whose trace line
		// survives has to be resolvable or the id in that line is
		// decoration. It used to take the age bound only, which left
		// the size bound applying to one of the two files a diagnostic
		// reads together.
		if ms, merr := prompt.OpenStore(filepath.Join(e.home, ".localcode", "manifests")); merr == nil {
			ms.SetRetention(cfg.TraceMaxAgeDays, cfg.TraceMaxTotalMB)
			loop.Manifests = ms
		}
		loop.Trace = tw
	}
	// Per turn, for the directory that turn is working in — see
	// Loop.WorkspaceRules. e.home is the only thing fixed at startup here.
	loop.WorkspaceRules = workspaceRules(e, cfg)
	// Ask the server how big a window it is serving, rather than guessing
	// from the model's name. Only the openai-compatible clients implement
	// it: a hosted model's name identifies it exactly, while a local
	// server serves whatever was loaded — usually with a smaller window
	// than the model supports, since the window is what costs VRAM, which
	// no name can express. Anything that does not answer falls back to the
	// name-based guess.
	loop.ProbeContextWindow = func(ctx context.Context, providerKey, model string) (int, bool) {
		prober, ok := providers[providerKey].(interface {
			ContextWindow(context.Context, string) (int, bool)
		})
		if !ok {
			return 0, false
		}
		return prober.ContextWindow(ctx, model)
	}
	// Ask a model whether it can see when its profile does not say and it
	// is not a Claude model: shown a test image once, through the
	// provider its turns use. See agent.ProbeVisionWith.
	loop.ProbeVision = agent.ProbeVisionWith(providers)
	// Restores conversation history and /usage totals for every session
	// just loaded from disk — the event log survives a restart on its
	// own, but Loop's in-memory history/usage maps don't, so without this
	// a resumed session would replay its old transcript on screen while
	// the model itself had no memory of any of it.
	progress("restoring conversation history")
	loop.RehydrateAll()
	tasks := agent.NewTaskManager(ctx, loop, cfg.MaxConcurrentTasks)
	// Work booked for later. Restored from the session logs, which is
	// what makes a row survive a restart; only the ones whose moment has
	// not yet come are re-armed, and the rest are marked missed rather
	// than fired late. See agent.Scheduler.Restore.
	scheduler := agent.NewScheduler(ctx, loop)
	// The model's way in: a request for later becomes a booking rather
	// than work done now. Registered after the scheduler exists, because
	// the tool is useless without one.
	registry.Register(agent.NewScheduleTool(loop))
	// Nothing under an archived conversation has its books rebuilt here,
	// and that is what keeps those logs on disk: reading a session's
	// schedule rows means reading its whole log, which is the cost
	// archiving is supposed to have put away. The tasks that ran inside
	// the conversation count as much as the conversation — they book
	// work of their own, under their own session ids — so the store's
	// own answer is used rather than a parent check here.
	//
	// Retrieving rebuilds them, and marks anything whose moment passed
	// on the shelf as missed at that point. See handleRetrieveSession.
	shelved := store.ShelvedIDs()
	var sessionIDs []string
	for _, sess := range store.AllSessions() {
		if shelved[sess.ID] {
			continue
		}
		sessionIDs = append(sessionIDs, sess.ID)
	}
	scheduler.Restore(sessionIDs, time.Now())

	// A debate reviewer's only way to answer. Registered unconditionally
	// and hidden from every turn that is not a review, which is the same
	// pattern the delegation tools use and for a sharper reason: a model
	// that could call this on its own work would be marking its own
	// homework. See Loop.hiddenTools and agent.reviewerToolNames.
	registry.Register(agent.VerdictTool{})

	// The natural-language way into a debate: the model separates who
	// reviews, how many rounds and the work, and localcode runs the loop.
	// Registered after the task manager, which the debate needs to give a
	// reviewer a session of its own.
	registry.Register(agent.NewDebateTool(loop))
	registry.Register(agent.NewUpdatePlanTool(loop))
	registry.Register(agent.NewAskUserTool(loop))
	registerMemoryTools(loop, registry)

	// The delegation tools. Registered unconditionally, and hidden per
	// turn instead — see Loop.hiddenTools. They used to be
	// registered only when the config had more than one agent, which was
	// the same rule read at the only moment it could not change; Smart
	// Agent moves that rule to turn time, because turning it on adds six
	// agents to a config that has none and has to take effect on the next
	// message rather than the next restart.
	//
	// Registered after the TaskManager exists (they need one), but registry
	// is a live pointer already shared with loop, so this still takes
	// effect before any SendMessage call.
	registry.Register(agent.NewTaskTool(tasks, loop.DelegatableAgents))
	registry.Register(agent.NewTaskBackgroundTool(tasks, loop.DelegatableAgents))
	registry.Register(agent.NewTaskCollectTool(tasks))
	// The orchestrator and the tool a stage answers with. Registered
	// unconditionally, like the delegation tools beside them: whether they
	// are offered is a per-turn question (see Loop.hiddenTools), and a
	// registry read at startup cannot answer a switch that moves.
	registry.Register(agent.NewOrchestrateTool(loop))
	registry.Register(agent.NewAnswerTool())
	// Reading another conversation. Registered unconditionally, like the
	// tools beside it: whether it is offered is a per-turn question, and a
	// registry read at startup cannot answer a roster that moves.
	registry.Register(agent.NewSessionReadTool(loop))
	// The model running a command. Registered unconditionally, like the
	// tools beside it, and hidden per turn: whether it is offered depends
	// on a switch that moves and on a list of opt-ins that a
	// "/reset-skills" can change, neither of which a registry read at
	// startup can answer. See Loop.hiddenTools.
	registry.Register(agent.NewCommandTool(loop))
	// The browser shown in the GUI's right panel. Registered
	// unconditionally and hidden per turn, like the tools above: whether
	// it is offered depends on a setting that moves and on a GUI window
	// showing the conversation. Nothing starts until it is used.
	//
	// Block is the browser's own guard: a page the "browser" deny rules
	// name is never loaded, whatever led there (a redirect, a click, a
	// frame, the panel's address bar).
	browserManager := browser.NewManager(browser.Options{
		ChromePath: cfg.BrowserPath,
		DataDir:    filepath.Join(e.home, ".localcode", "browser"),
		Block:      agent.BrowserBlock(loop),
		// A file page may load the files of its conversation's workspace.
		FileRoot: loop.SessionDir,
	})
	registry.Register(agent.NewBrowserTool(loop, browserManager))

	d := daemon.New(loop, broker, tasks, mcpManager, daemon.WebFS(), version)
	d.Browser = browserManager
	loop.BrowserViewing = d.BrowserViewing
	loop.BrowserWindowOpen = d.BrowserWindowOpen
	loop.CloseBrowser = browserManager.Close
	// Where each conversation's tabs are kept for a restart to open again.
	// Nothing is read or written until the daemon begins serving
	// (StartRestore).
	d.BrowserRestoreDir = filepath.Join(e.home, ".localcode", "restore", "browser")
	d.SweepSnapshots = func() { loop.PruneAllSnapshots(time.Now(), e.home) }
	loop.SetBrowserRestore = d.SetBrowserRestore

	// SSH connections the model and the person work in, shown in the SSH
	// panel. Registered unconditionally and hidden per turn: it is offered
	// while the setting is on. Nothing connects until it is used.
	sshManager := sshterm.NewManager(sshterm.Options{
		Home:      e.home,
		DataDir:   filepath.Join(e.home, ".localcode", "ssh"),
		SystemDir: sshSystemDir(),
		LocalUser: localUserName(),
		Agent:     sshterm.DefaultAgent(os.Getenv),
		Env:       sshterm.LocaleEnv(os.Environ()),
		Permits:   cfg.EgressPolicy().Permits,
		// A connection the model asked for is checked again where it
		// resolved to, just before it is made: ~/.ssh/config can change
		// between the question and the dial.
		CheckTarget: func(conv string, by sshterm.Opener, r sshterm.Route, approved string) error {
			if by != sshterm.ByModel {
				return nil
			}
			subject := agent.SSHConnectSubject(r)
			if loop.Config.DeniedAnywhere(config.SSHConnectToolName, subject) {
				return fmt.Errorf("a permission rule for %q denies %s", config.SSHConnectToolName, r.Target.Host)
			}
			if approved != "" && subject != approved {
				return fmt.Errorf("~/.ssh/config changed after the connection was approved: it was approved for %s and now goes to %s; connect again", approved, subject)
			}
			return nil
		},
		OnAsking: d.AnnounceActivity,
	})
	registry.Register(agent.NewSSHTool(loop))
	d.SSH = sshManager
	loop.SSH = sshManager
	loop.CloseSSH = func() { sshManager.CloseAll("SSH was turned off", false) }
	// Where each conversation's terminals are kept for a restart to bring
	// back. Nothing is read or written until the daemon begins serving
	// (StartRestore), so a daemon built and thrown away for a startup
	// update leaves it alone.
	d.SSHRestoreDir = filepath.Join(e.home, ".localcode", "restore", "ssh")
	loop.SetSSHRestore = d.SetSSHRestore

	// PowerShell on this computer, shown in the PowerShell panel. The
	// same terminals as SSH's, started under a pseudo console instead of
	// over a connection, so Windows only: elsewhere there is no manager,
	// the tool is never offered and the panel is never drawn. Each starts
	// in its conversation's working directory.
	registry.Register(agent.NewPowerShellTool(loop))
	if runtime.GOOS == "windows" {
		psPath := cfg.PowerShellPath
		if psPath == "" {
			psPath = "powershell.exe"
		}
		psManager := sshterm.NewManager(sshterm.Options{
			Local:    &sshterm.LocalShell{Path: psPath, Dir: loop.SessionDir},
			OnAsking: d.AnnounceActivity,
		})
		d.PowerShell = psManager
		loop.PowerShell = psManager
		loop.ClosePowerShell = func() { psManager.CloseAll("PowerShell was turned off", false) }
	}

	// Remote desktops, in the desktop window's remote desktop panel on
	// Windows: the window's own connections, or the window's host API
	// for a daemon started behind it. Registered unconditionally and
	// hidden per turn; nowhere else is there a host, and the tool is
	// never offered.
	registry.Register(agent.NewRDPTool(loop))
	if host := rdpHost(); host != nil {
		d.RDP = host
		loop.RDP = d.RDPPanel()
		loop.CloseRDP = d.CloseRDP
	}

	// Apps on this computer: windows the person connects to a
	// conversation, read and operated through the platform's backend (UI
	// Automation and Windows' input on Windows, the Accessibility API and
	// posted events on macOS; elsewhere a backend that is never
	// available). Registered unconditionally and hidden per turn, like
	// the panels above: whether it is offered depends on a setting that
	// moves, on the backend being able to work now (the desktop can be
	// locked), on the listener (SetAppsListen, from the mode that binds
	// it) and on a client on this computer showing the conversation.
	// The picker's tokens are signed with a secret of this start's own,
	// so a token outlives neither the daemon nor its windows.
	registry.Register(agent.NewAppsTool(loop))
	appsSecret := make([]byte, 32)
	// crypto/rand.Read does not return an error since Go 1.24: it
	// crashes the program rather than hand back a weak secret.
	_, _ = rand.Read(appsSecret)
	appsManager := appctl.NewManager(appctl.New(appctl.Options{Secret: appsSecret, Logf: log.Printf}))
	d.Apps = appsManager
	loop.Apps = appsManager
	loop.AppsSnapshots = filepath.Join(e.home, ".localcode", "snapshots", "apps")
	loop.CloseApps = d.CloseApps

	// "/update": the same install the settings window's button performs,
	// reached from the prompt box so the TUI has it too. The daemon owns
	// it because everything the refusal is made of is the daemon's — which
	// sessions have a turn in flight, which have a background task, and
	// whether this process is one that may replace its own binary.
	loop.SelfUpdate = d.SelfUpdate

	// "/reset-skills": reload from disk, against the *live* workspace
	// rather than the directory the daemon started in, which is itself a
	// small fix — a workspace switched at runtime used to keep serving
	// the old project's skills until a restart.
	//
	// Custom commands come along: they are read from the same two roots,
	// so a switch that fixed skills and left commands stale would be the
	// same bug one directory over.
	loop.ReloadSkills = func() (string, error) {
		// The live workspace, not the one the daemon started in, so the
		// chain is re-run against the project actually being worked on.
		return reloadProjectAssets(loop, registry, loop.GetProjectDir(), e.home)
	}

	// The moment the real project becomes known on the desktop: the
	// daemon starts in its install directory and the client names the
	// project afterwards with POST /api/workspace, which lands in
	// SetProjectDir. Reloading there means the project's skills and
	// commands are loaded without anyone typing "/reset-skills".
	//
	// Never fatal: the switch itself already succeeded, so a reload
	// failure is a log line rather than an error for anyone to handle.
	loop.OnProjectDirChanged = func() {
		report, err := loop.ReloadSkills()
		if err != nil {
			log.Printf("skills and commands: reload after workspace change failed: %v", err)
			return
		}
		log.Printf("skills and commands: %s", report)
	}

	// "/reset-mcp": stop the servers, re-read their configuration from
	// disk, and reconnect. The whole point is picking up an edited
	// config.json without restarting, so the config is read fresh rather
	// than reusing the one this process started with.
	//
	// currentMCP is what cleanup closes, through the pointer, so a
	// daemon shut down after a reload stops the servers that are
	// actually running rather than the ones that were.
	currentMCP := mcpManager
	var mcpReloadMu sync.Mutex
	loop.ReloadMCP = func() (string, error) {
		mcpReloadMu.Lock()
		defer mcpReloadMu.Unlock()

		fresh, err := loadConfig(configPath, e)
		if err != nil {
			return "", fmt.Errorf("re-read config: %w", err)
		}

		// The old servers go first: two managers running the same
		// stdio server would be two child processes fighting over one
		// configuration.
		if currentMCP != nil {
			currentMCP.Close()
		}
		// And their tools go with them, so a server removed from the
		// config takes its tools out of the model's hands rather than
		// leaving calls that can only fail.
		for _, name := range registry.Names() {
			if strings.HasPrefix(name, "mcp__") {
				registry.Deregister(name)
			}
		}

		var report strings.Builder
		if len(fresh.MCPServers) == 0 {
			currentMCP = nil
			d.SwapMCP(nil)
			loop.Config.SetMCPServersRuntime(fresh.MCPServers)
			return "MCP reset: no servers configured", nil
		}
		manager, mcpTools, warnings := mcpclient.Connect(ctx, fresh.MCPServers,
			filepath.Join(e.home, ".localcode", "mcp-pins.json"), nil)
		for _, t := range mcpTools {
			registry.Register(t)
		}
		for _, w := range warnings {
			fmt.Fprintf(&report, "warning: %v\n", w)
		}
		if manager != nil {
			manager.StartHealthChecks(ctx)
		}
		currentMCP = manager
		d.SwapMCP(manager)
		loop.Config.SetMCPServersRuntime(fresh.MCPServers)
		fmt.Fprintf(&report, "MCP reset: %d server(s) connected, %d tool(s) registered", len(fresh.MCPServers), len(mcpTools))
		return report.String(), nil
	}
	// "/reset-mcp <server>": the same lock, so a retry never runs into a
	// reload replacing the manager under it, and one server's tools are
	// replaced while the others stay registered and connected.
	loop.RetryMCP = func(server string) (string, error) {
		mcpReloadMu.Lock()
		defer mcpReloadMu.Unlock()
		if currentMCP == nil {
			return "", fmt.Errorf("no MCP server is running; /reset-mcp reads config.json and starts the ones configured")
		}
		res, err := currentMCP.Retry(ctx, server)
		if err != nil {
			return "", err
		}
		for _, name := range res.Stale {
			registry.Deregister(name)
		}
		for _, t := range res.Tools {
			registry.Register(t)
		}
		var report strings.Builder
		for _, w := range res.Warnings {
			fmt.Fprintf(&report, "warning: %v\n", w)
		}
		if res.State.Status != mcpclient.StatusConnected {
			fmt.Fprintf(&report, "MCP server %q: still %s", server, res.State.Status)
			if res.State.Detail != "" {
				fmt.Fprintf(&report, ": %s", res.State.Detail)
			}
			return report.String(), nil
		}
		fmt.Fprintf(&report, "MCP server %q: connected, %d tool(s) registered", server, len(res.Tools))
		return report.String(), nil
	}
	// One shutdown for everything, whatever has changed since startup:
	// the MCP servers running *now* (a reload may have replaced or first
	// created them), then the trace file.
	// Published so a handoff can stop the servers before the successor
	// starts its own: see the note at the call site in handoff.go.
	closeMCPServers = func() {
		mcpReloadMu.Lock()
		defer mcpReloadMu.Unlock()
		if currentMCP != nil {
			currentMCP.Close()
			currentMCP = nil
		}
	}

	cleanup = func() {
		// Everything this daemon holds that outlives it if nobody says
		// otherwise. Two of these were added because a startup update
		// throws a fully built daemon away — runGUI builds one before it
		// knows whether a newer binary is waiting — and "throws away"
		// only ever meant the MCP servers and the trace file.
		//
		// The scheduler: still armed, in a process that goes on running
		// as the window. Every prompt booked for later then fired twice,
		// once in the discarded daemon and once in the successor.
		//
		// The session logs: still open, in that same process. On Windows
		// a file another process holds cannot be removed, so deleting a
		// conversation failed — the same fault as the one Retire now
		// avoids, by the other route into it.
		if loop.Schedules != nil {
			loop.Schedules.Disarm()
		}
		// The browser's tabs and the SSH connections are written down
		// first, released, for the next daemon to bring back: closed
		// first, there would be nothing left to write.
		d.ReleaseRestore()
		// The browser is a child process, and one left running holds its
		// profile directory locked against the next daemon's.
		browserManager.Close()
		// SSH connections end with the daemon that holds them.
		sshManager.CloseAll("localcode stopped", true)
		// So do the apps: closing one also turns off what it turned on in
		// the app (a browser's full Accessibility tree), which outlives
		// the daemon otherwise.
		appsManager.CloseAll()
		if loop.PowerShell != nil {
			loop.PowerShell.CloseAll("localcode stopped", true)
		}
		closeMCPServers()
		if loop.Trace != nil {
			loop.Trace.Close()
		}
		store.Close()
	}

	// The same path "always allow" persists to, and for the same reason:
	// a settings change the user makes should still be there next time.
	if path, err := resolvedConfigPath(configPath); err == nil {
		d.ConfigPath = path
	}
	// What the desktop window's page remembers for itself, beside the
	// config and not in it. Every daemon gets the path: the one behind a
	// window after an update is a successor that does not know there is
	// a window, and only a window's page ever asks.
	d.WindowStatePath = filepath.Join(e.home, ".localcode", "window-state.json")
	d.UploadsDir = filepath.Join(e.home, ".localcode", "uploads")

	return d, cleanup, nil
}

// buildRegistry constructs the tool registry and registers every built-in
// tool, wiring the permission broker and per-tool decision resolver from
// cfg.
func buildRegistry(cfg *config.Config, broker *agent.PermissionBroker, store *session.Store) (*tools.Registry, error) {
	registry := tools.NewRegistry(broker.Func())
	// A write refused on a file changed since its conversation last saw
	// it, in a daemon and a one-shot run alike.
	registry.Files = tools.NewFileGuard(agent.SessionIDFromContext)
	// The pipeline's order lives in ComposeResolver, where it is a
	// stated contract with its own test: rules and guards, then the
	// workspace boundary, then the two skips. The four switches are
	// per session, so the policy takes the session off the context and
	// falls back to this config's defaults.
	//
	// The rules are read with the asking conversation's own skip_all,
	// which config.json only defaults.
	policy := agent.NewPermissionPolicy(store, cfg).ToolsPolicy()
	registry.Resolver = tools.ComposeResolver(
		func(ctx context.Context, toolName, subject string, staticRequiresPermission bool) tools.Decision {
			ctx = config.WithSkipAll(ctx, policy.SkipAll(ctx))
			return tools.Decision(cfg.ResolvePermissionFor(ctx, toolName, subject, staticRequiresPermission))
		},
		policy,
	)
	registry.Hooks = cfg.Hooks
	registry.Register(tools.ReadFile{})
	registry.Register(tools.WriteFile{})
	registry.Register(tools.Edit{})
	registry.Register(tools.Bash{})
	registry.Register(tools.Glob{})
	registry.Register(tools.Grep{})
	// Offered per turn, only to a model that is sent images: see
	// hiddenTools and config.Profile.Vision.
	registry.Register(tools.ViewImage{})
	// Only when the project has said how it is checked. Registering it
	// regardless would advertise a tool whose every call is an error, and
	// the model would keep trying it.
	if strings.TrimSpace(cfg.VerifyCommand) != "" {
		registry.Register(tools.NewCheck(func() string { return cfg.VerifyCommand }))
	}
	return registry, nil
}

// buildSystemPrompt loads skills, custom commands, project rules, and the
// auto-memory section, registers the Skill tool if any skills were found,
// and returns the combined text to append to Loop.SystemPrompt alongside
// the loaded skills/commands/memory-dir Loop needs directly.
//
// projectDir is the project the assets are read for — the daemon's
// default workspace at startup, the live one on every reload — passed in
// rather than re-derived from the process, so a daemon started in one
// directory and working in another reads the project it works in.
func buildSystemPrompt(cfg *config.Config, registry *tools.Registry, projectDir, home string) (skillsSection string, skillList []skills.Skill, cmdList []commands.Command, err error) {
	// Said whenever a directory outside .localcode is in play: that is the
	// case where "where did this skill come from" has an answer worth
	// giving, and on a machine with only .localcode it would be a line
	// about the default on every start.
	if dirs := existingDirs(userdirs.SkillDirs(projectDir, home)); !allUnderLocalcode(dirs) {
		log.Printf("skills: reading %s", strings.Join(dirs, ", "))
	}
	if dirs := existingDirs(userdirs.CommandDirs(projectDir, home)); !allUnderLocalcode(dirs) {
		log.Printf("commands: reading %s", strings.Join(dirs, ", "))
	}
	// Global rules are the one thing still taken from a single root, and
	// an empty winner still wins, so "where did my rules go" is answered
	// by the log rather than by reading internal/userdirs.
	if global := userdirs.At(home); global.Chosen != ".localcode" {
		log.Printf("global rules: reading %s (config.json is always ~/.localcode/config.json)", global.Path)
	}

	skillList, err = loadSkills(projectDir, home)
	if err != nil {
		return "", nil, nil, err
	}
	skillsSection = setSkillAssets(nil, registry, skillList)

	cmdList, err = loadCommands(projectDir, home)
	if err != nil {
		return "", nil, nil, err
	}

	// Project rules are deliberately NOT folded in here. They depend on
	// which directory a turn runs in, and this prompt is built once for the
	// whole daemon — see Loop.WorkspaceRules.

	// Memory is not here any more. Each session reads its own, from its
	// own workspace, at its first turn; see agent.MemoryConfig and
	// memoryConfig below.

	return skillsSection, skillList, cmdList, nil
}

// memoryConfig turns auto memory on for a loop, or returns nil when the
// config turns it off. countSessions is false for a one-shot run, whose
// turns do not count toward retirement.
func memoryConfig(cfg *config.Config, home string, countSessions bool) *agent.MemoryConfig {
	if !cfg.MemoryEnabled() {
		return nil
	}
	return &agent.MemoryConfig{
		Home:          home,
		RetireDays:    cfg.MemoryRetireAfterDays(),
		CountSessions: countSessions,
		KnownSecrets:  func() []string { return configuredSecrets(cfg) },
	}
}

// configuredSecrets are the credentials the config holds, which a memory
// note must never copy: every provider's API key and header values.
func configuredSecrets(cfg *config.Config) []string {
	var out []string
	for _, p := range cfg.Providers {
		if p.APIKey != "" {
			out = append(out, p.APIKey)
		}
		for _, v := range p.Headers {
			out = append(out, v)
		}
	}
	return out
}

// registerMemoryTools offers the memory tools to a loop with memory on.
func registerMemoryTools(loop *agent.Loop, registry *tools.Registry) {
	if loop.Memory == nil {
		return
	}
	for _, t := range agent.NewMemoryTools(loop) {
		registry.Register(t)
	}
}

// loadSkills reads the skills of every root under the project and under the
// home, the project's first, so a project can override a same-named global
// skill. Which directories those are is internal/userdirs's to say.
func loadSkills(projectDir, home string) ([]skills.Skill, error) {
	return skills.LoadAll(userdirs.SkillDirs(projectDir, home)...)
}

// loadCommands reads the custom commands of every root under the project
// and under the home, highest first, the way loadSkills reads skills.
func loadCommands(projectDir, home string) ([]commands.Command, error) {
	return commands.LoadAll(userdirs.CommandDirs(projectDir, home)...)
}

// existingDirs is the directories of dirs that exist, which is what
// anything is actually loaded from.
func existingDirs(dirs []string) []string {
	var out []string
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			out = append(out, dir)
		}
	}
	return out
}

// allUnderLocalcode reports whether every directory is localcode's own,
// which is also true of none at all.
func allUnderLocalcode(dirs []string) bool {
	for _, dir := range dirs {
		if filepath.Base(filepath.Dir(dir)) != ".localcode" {
			return false
		}
	}
	return true
}

// reloadProjectAssets re-reads the project skills and custom commands for
// one project directory plus the global ones, and swaps them into the
// loop: the one answer both startup (through buildSystemPrompt) and
// "/reset-skills" use, so the two cannot drift. It reports what it read
// and where from: every skills and commands directory, highest first.
func reloadProjectAssets(loop *agent.Loop, registry *tools.Registry, projectDir, home string) (string, error) {
	skillDirs := userdirs.SkillDirs(projectDir, home)
	skillList, err := skills.LoadAll(skillDirs...)
	if err != nil {
		return "", err
	}
	cmdDirs := userdirs.CommandDirs(projectDir, home)
	cmdList, err := commands.LoadAll(cmdDirs...)
	if err != nil {
		return "", err
	}
	setSkillAssets(loop, registry, skillList)
	loop.SetCommands(cmdList)
	return assetsReport(skillList, cmdList, skillDirs, cmdDirs), nil
}

// setSkillAssets swaps the loop's skills and the Skill tool behind them.
// A nil loop means startup, where there is nothing to swap yet — only the
// registry half applies, and the prompt section is returned for the
// caller to keep.
func setSkillAssets(loop *agent.Loop, registry *tools.Registry, skillList []skills.Skill) string {
	section := ""
	if len(skillList) > 0 {
		section = skills.SystemPromptSection(skillList)
		registry.Register(tools.NewSkillTool(skillList))
	} else {
		// No skills means no Skill tool: offering the model a tool
		// with nothing behind it is a call that can only fail.
		registry.Deregister("Skill")
	}
	if loop != nil {
		loop.SetSkills(skillList, section)
	}
	return section
}

// assetsReport says what a reload read and where it read it from. Every
// skills and commands directory is named, whether or not it exists,
// because the answer to "where do I put one" is the list, highest first.
func assetsReport(skillList []skills.Skill, cmdList []commands.Command, skillDirs, cmdDirs []string) string {
	skillNames := make([]string, len(skillList))
	for i, sk := range skillList {
		skillNames[i] = sk.Name
	}
	cmdNames := make([]string, len(cmdList))
	for i, cmd := range cmdList {
		cmdNames[i] = cmd.Name
	}
	return fmt.Sprintf("skills and commands reloaded: %d skill(s) (%s) from %s, %d command(s) (%s) from %s",
		len(skillList), strings.Join(skillNames, ", "), strings.Join(skillDirs, ", "),
		len(cmdList), strings.Join(cmdNames, ", "), strings.Join(cmdDirs, ", "))
}

// resolvedConfigPath is where an "always allow" permission decision gets
// written: the explicit --config file if one was given (that's the only
// config in play, so there's no ambiguity about which file "always" means),
// otherwise the global ~/.localcode/config.json — not the project-local
// override — so an approval survives switching projects, matching what
// "always" reads like to someone answering the prompt.
func resolvedConfigPath(explicitPath string) (string, error) {
	if explicitPath != "" {
		return explicitPath, nil
	}
	return config.DefaultGlobalPath()
}

func loadConfig(explicitPath string, e env) (*config.Config, error) {
	var cfg *config.Config
	var notes []string
	var err error
	if explicitPath != "" {
		cfg, notes, err = config.Load(explicitPath)
	} else {
		cfg, notes, err = config.LoadMerged(e.cwd)
	}
	if err != nil {
		return nil, err
	}
	if len(notes) > 0 {
		// One per line. They are sentences — a key that was accepted and
		// not acted on, or a whole file that was set aside — and joining
		// sentences with commas reads as a list of key names, which is
		// what it used to say it was.
		for _, note := range notes {
			fmt.Fprintf(os.Stderr, "config: %s\n", note)
		}
	}
	return cfg, nil
}

// localMouseEnabled reports whether the TUI on this machine takes the
// mouse for its scrollbar. Read from the config on this machine rather
// than from the daemon the TUI attaches to: with --server pointed at
// another machine, that daemon's config must not decide whether this
// terminal gives up drag-to-select. Anything unreadable means off.
func localMouseEnabled(configPath string) bool {
	e, err := resolveEnv()
	if err != nil {
		return false
	}
	cfg, err := loadConfig(configPath, e)
	if err != nil {
		return false
	}
	return cfg.Mouse != nil && *cfg.Mouse
}

func newAnthropic(apiKey, baseURL string, headers map[string]string) *provider.AnthropicDirect {
	ad := provider.NewAnthropicDirect(apiKey)
	if baseURL != "" {
		ad.BaseURL = baseURL
	}
	ad.Headers = headers
	return ad
}

// newOpenAICompat builds an openai-compat provider from its config block:
// the key, and the headers it sends on every request.
//
// The key is trimmed, as a key pasted into config.json often carries a
// newline or a space: Go refuses to send a header with a newline in it,
// and a server reads a trailing space as part of the key. The headers are
// SentHeaders, trimmed the same way.
//
// One function for the daemon, "localcode run" and "localcode
// check-jwt-key", so the check sends exactly what a turn sends.
func newOpenAICompat(pc config.ProviderConfig) *provider.OpenAICompat {
	p := provider.NewOpenAICompat(pc.BaseURL, strings.TrimSpace(pc.APIKey))
	p.Headers = pc.SentHeaders()
	return p
}

// keylessAnthropic is an anthropic provider declared with no api_key. It
// reads the key `localcode login anthropic` saves when a request needs
// one, so logging in from another terminal is enough, and says how to get
// one when there is none. Built like Bedrock, whose AWS setup also waits
// for the first request: a provider nobody uses must not stop a daemon.
//
// Read on every request rather than once: the file is small, and a key
// saved again, rotated, is then the key the next request carries. The
// client is rebuilt only when the key has changed.
type keylessAnthropic struct {
	name, home, baseURL string
	headers             map[string]string

	mu    sync.Mutex
	key   string
	ready *provider.AnthropicDirect
}

func (k *keylessAnthropic) Chat(ctx context.Context, req provider.ChatRequest) (<-chan provider.StreamEvent, error) {
	creds, err := credentials.Load(k.home)
	if err != nil {
		return nil, fmt.Errorf("anthropic provider %q: %w. Run `localcode login anthropic` to write the key again", k.name, err)
	}
	key := strings.TrimSpace(creds.AnthropicAPIKey)
	if key == "" {
		return nil, fmt.Errorf("provider %q (anthropic) has no API key: run `localcode login anthropic`, "+
			"or set \"api_key\" on the provider in config.json", k.name)
	}
	k.mu.Lock()
	if k.ready == nil || k.key != key {
		k.key, k.ready = key, newAnthropic(key, k.baseURL, k.headers)
	}
	ready := k.ready
	k.mu.Unlock()
	return ready.Chat(ctx, req)
}

func buildProviders(ctx context.Context, cfg *config.Config, e env) (map[string]provider.Provider, error) {
	out := map[string]provider.Provider{}
	for name, pc := range cfg.Providers {
		switch pc.Type {
		case config.ProviderBedrock:
			// AWS configuration is intentionally deferred until the first
			// request through this provider. Config files are merged, so an
			// unused Bedrock entry inherited from the other scope must not
			// make a local-only daemon depend on ~/.aws or an AWS profile.
			out[name] = provider.NewBedrock(pc.Region, pc.Profile)
		case config.ProviderOpenAICompat:
			out[name] = newOpenAICompat(pc)
		case config.ProviderAnthropic:
			if key := strings.TrimSpace(pc.APIKey); key != "" {
				out[name] = newAnthropic(key, pc.BaseURL, pc.SentHeaders())
				continue
			}
			// No key in the config: the one `localcode login anthropic`
			// saved is looked for when a request needs it, not here. A
			// key missing at startup stopped localcode for everyone whose
			// config named the provider, including people who only ever
			// use a local model and copied config.example.json, which
			// names all three.
			out[name] = &keylessAnthropic{name: name, home: e.home, baseURL: pc.BaseURL, headers: pc.SentHeaders()}
		default:
			return nil, fmt.Errorf("provider %q has unknown type %q", name, pc.Type)
		}
	}
	return out, nil
}

// workspaceRules is the AGENTS.md/CLAUDE.md and instructions loader a Loop is given.
//
// Named rather than written inline at each call site, because there are
// two of them now — the daemon and "localcode run" — and "what the
// project's rules are" must not be able to differ between them.
//
// cfg is a parameter rather than something this reads for itself, for the
// same reason. The config carries the instructions list, and a version of
// this that re-read the file when it was not handed one would give the two
// call sites two answers — which is the one thing the paragraph above says
// must not happen — and would re-parse the config on every turn besides.
func workspaceRules(e env, cfg *config.Config) func(string) string {
	return func(dir string) string { return loadWorkspaceRules(dir, e.home, cfg) }
}

// loadWorkspaceRules reads base project/user rules via rules.Load and appends
// any configured instruction files or patterns in order.
func loadWorkspaceRules(dir, home string, cfg *config.Config) string {
	baseRules := rules.Load(dir, home)
	if cfg == nil || len(cfg.Instructions) == 0 {
		return baseRules
	}

	var contents []string
	for _, entry := range cfg.Instructions {
		pattern := entry
		if !filepath.IsAbs(pattern) {
			pattern = filepath.Join(dir, pattern)
		}
		matches, err := filepath.Glob(pattern)
		if err != nil {
			log.Printf("instructions: pattern %q: %v", entry, err)
			continue
		}
		if len(matches) == 0 {
			// Literal file path without glob magic might still exist
			if info, serr := os.Stat(pattern); serr == nil && !info.IsDir() {
				matches = []string{pattern}
			} else {
				log.Printf("instructions: pattern %q matched no files in %s", entry, dir)
				continue
			}
		}
		for _, m := range matches {
			info, err := os.Stat(m)
			if err != nil || info.IsDir() {
				continue
			}
			data, err := os.ReadFile(m)
			if err != nil {
				log.Printf("instructions: read %s: %v", m, err)
				continue
			}
			text := strings.TrimSpace(string(data))
			if text != "" {
				contents = append(contents, text)
			}
		}
	}

	if len(contents) == 0 {
		return baseRules
	}
	instructionsBlock := strings.Join(contents, "\n\n")
	if baseRules == "" {
		return "Project/user rules:\n\n" + instructionsBlock + "\n"
	}
	return strings.TrimRight(baseRules, "\n") + "\n\n" + instructionsBlock + "\n"
}
