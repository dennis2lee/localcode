// Package config loads and validates the JSON configuration that maps
// agent/task types to model profiles and provider connection details.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"localcode/internal/egress"
	"localcode/internal/hooks"
	"localcode/internal/provider"
)

// Config is the root of ~/.localcode/config.json (global) merged with
// .localcode/config.json (project-local override, same shape).
type Config struct {
	Providers          map[string]ProviderConfig  `json:"providers,omitempty"`
	Profiles           map[string]Profile         `json:"profiles,omitempty"`
	Agents             map[string]AgentConfig     `json:"agents,omitempty"`
	DefaultProfile     string                     `json:"default_profile,omitempty"`
	DefaultAgent       string                     `json:"default_agent,omitempty"`
	MaxConcurrentTasks int                        `json:"max_concurrent_tasks,omitempty"`
	SubagentDepth      *int                       `json:"subagent_depth,omitempty"`
	MCPServers         map[string]MCPServerConfig `json:"mcp_servers,omitempty"`
	Instructions       []string                   `json:"instructions,omitempty"`

	// Include lists files written for another program that this file
	// asks to have read: opencode's opencode.json or opencode.jsonc,
	// Claude Code's .mcp.json or ~/.claude.json. localcode reads no such
	// file unless one is named here. An entry is a path: "~/" means the
	// home directory, a relative path is relative to the directory of the
	// file that names it, and an entry that is empty after {env:} is
	// replaced is skipped, so "{env:OPENCODE_CONFIG:-}" names opencode's
	// override file only when the variable is set.
	//
	// Each file is laid under the file that names it, in the order listed,
	// so nothing read this way can change what this file already says. A
	// listed file that is missing, cannot be parsed, or carries a key
	// localcode cannot honour is said out loud and set aside, and localcode
	// starts without it. This is the loader's input and not a setting: it
	// is consumed when the file is read, and a merged Config carries none.
	Include []string `json:"include,omitempty"`

	// Shell is the program every bash tool call, hook and custom command
	// runs under. Empty is the default: sh on macOS and Linux, and on
	// Windows whichever POSIX sh is installed, falling back to cmd.exe.
	//
	// Naming one that is not a POSIX shell changes more than the syntax
	// the model has to write. A bash permission rule is decided by
	// splitting the command at POSIX operators and requiring every piece
	// to be permitted, and that split is only the shell's where the shell
	// reads them the POSIX way — so under any other shell an "allow"
	// becomes an "ask". See resolveShellCommandUnder.
	Shell string `json:"shell,omitempty"`

	// DefaultWorkspace is the directory the desktop window starts in: its
	// first conversation's workspace, and the project its configuration,
	// skills and commands are read from. An absolute path, or one that
	// starts with "~/" for the home directory. Empty: the directory the
	// window was started in, except that a window macOS started in "/"
	// (the Dock, Finder, a login item) starts in the home directory.
	//
	// Read from the person's own config file (or the one --config names)
	// before anything else, by the desktop window only. A project's
	// config is read after the window is in its workspace, so it cannot
	// move the window anywhere, and the terminal modes start where the
	// terminal is. See cmd/localcode enterGUIWorkspace.
	DefaultWorkspace string `json:"default_workspace,omitempty"`

	// WindowListen is the address the desktop window serves on, host:port,
	// for a browser on another device to open the same daemon. Empty: a
	// loopback port of the window's own, which nothing else reaches. An
	// address that is not loopback turns off what only somebody at this
	// computer may use, as --listen does for the other modes.
	//
	// Read from the person's own config file (or the one --config names)
	// only, by the desktop window only, as default_workspace is: a
	// project's config must not be able to put an API that runs commands
	// on the network. See WindowListenIn and cmd/localcode windowListen.
	WindowListen string `json:"window_listen,omitempty"`

	// AutoMemoryEnabled toggles Claude Code-style auto memory (the model
	// accumulating its own notes across sessions under a per-project
	// memory directory — see internal/memory). A nil pointer means
	// unset, which defaults to enabled.
	AutoMemoryEnabled *bool `json:"auto_memory_enabled,omitempty"`

	// MemoryRetireDays is how long a project or reference note may go
	// unused, alongside 30 conversations, before it is moved to the
	// memory archive. A pointer so that 0, which turns retirement off,
	// is a value a project file can set rather than the same thing as
	// leaving it out. Nil means memory.DefaultRetireDays.
	MemoryRetireDays *int `json:"memory_retire_days,omitempty"`

	// Permissions holds opencode-style fine-grained allow/ask/deny rules,
	// keyed by tool name (or "*" for a fallback applied to every tool).
	// See ResolvePermission.
	Permissions map[string]ToolPermission `json:"permission,omitempty"`

	// AutoCompactEnabled toggles automatically summarizing a session's
	// history once its context window usage crosses the threshold
	// (AutoCompactPercent, 50 by default), freeing up space to keep the
	// conversation going. A nil pointer means unset, defaulting to
	// enabled. Also runtime-toggleable via "/auto-compact".
	AutoCompactEnabled *bool `json:"auto_compact_enabled,omitempty"`

	// AutoCompactPercent is the context-window fill percentage that
	// triggers auto-compaction. Zero means unset, defaulting to 50.
	// Settable at runtime with "/auto-compact <percent>".
	AutoCompactPercent int `json:"auto_compact_percent,omitempty"`

	// KeepGoingEnabled gates the carry-on nudge for models known to stop
	// mid-task (see internal/agent/keep_going.go). A nil pointer means
	// unset, defaulting to enabled. It only ever applies to models whose
	// id contains "muse"; on everything else the nudge never fires
	// regardless of this switch. Toggleable via "/keep-going" and the
	// settings window.
	KeepGoingEnabled *bool `json:"keep_going,omitempty"`

	// RepeatLimit is how many steps in a row a turn may spend repeating
	// tool calls it has already made before the turn is ended (see
	// maxRepeatSteps in internal/agent/keep_going.go for what a repeat
	// is). A nil pointer means unset, which is off. A number turns the
	// guard on at that ceiling; "/repeat-limit on" is 3. Toggleable via
	// "/repeat-limit" and the settings window.
	//
	// Off by default, which was a decision made at the keyboard rather
	// than in this file. The guard has two failure modes and only one is
	// visible from inside localcode: a model that will not stop, which
	// any small number catches, and a model that thinks by re-reading the
	// same two places, which the same number cuts off as it was about to
	// act. The person watching a local model saw the second often enough
	// to want the guard opt-in. The cost is the first case: with the
	// guard off, a model that repeats one call forever runs until
	// somebody stops it. The runaway that first motivated the guard, a
	// reviewer calling Verdict after its verdict, is caught separately
	// by that tool ending the turn.
	RepeatLimitSteps *int `json:"repeat_limit,omitempty"`

	// ShowTPS toggles whether a tokens-per-second figure is included in
	// usage events for clients to display. A nil pointer means unset,
	// defaulting to enabled. Also runtime-toggleable via "/config".
	ShowTPS *bool `json:"show_tps,omitempty"`

	// ShowThinking toggles whether a client paints the model's reasoning
	// while it arrives. Nil means unset, defaulting to enabled, which is
	// what every build before this did.
	//
	// A setting rather than a per-client preference, for the reason
	// show_tps is one: two clients watching the same conversation
	// showing different amounts of it is a difference nobody asked for,
	// and a preference kept in a browser is lost on the next machine.
	// Turning it off hides reasoning rather than deleting anything: a
	// folding block is logged while FoldThinking is on, whatever this
	// says, and reasoning a profile keeps open never is.
	ShowThinking *bool `json:"show_thinking,omitempty"`

	// FoldThinking draws a model's reasoning as a block of its own:
	// labelled, timed, and folded away once the answer starts, in the Web
	// UI and in the TUI. Nil means unset, defaulting to enabled.
	//
	// A reasoning model often starts by restating the question, and an
	// unlabelled block of that sitting open above the reply read as part
	// of it. Every model's reasoning folds, except a profile's that sets
	// its own fold_thinking to false (Profile.FoldThinking).
	// show_thinking still decides whether reasoning is drawn at all.
	// While it is on, each block is also written to the session log
	// whole, so a reload draws it again; the model is never sent it.
	// Toggleable via "/fold-thinking" and the settings window.
	FoldThinking *bool `json:"fold_thinking,omitempty"`

	// ShowTimestamps toggles a time beside each message. Nil means
	// unset, defaulting to OFF: a transcript is read as a conversation,
	// and a column of times down the side of one is noise until the
	// question is "when did this happen", which is the question this
	// exists for.
	ShowTimestamps *bool `json:"show_timestamps,omitempty"`

	// Mouse hands the mouse to the TUI running on this machine: a
	// scrollbar down the transcript's right edge, driven by clicking
	// rather than by the wheel. Nil means unset, defaulting to OFF,
	// because while it is on the terminal no longer makes a native
	// text selection on drag (hold Shift instead).
	//
	// Read only by the TUI client, never by the daemon: with --server
	// pointed at another machine, that machine's config must not
	// decide whether this terminal gives up its mouse.
	Mouse *bool `json:"mouse,omitempty"`

	// Hooks holds Claude Code-style lifecycle hooks (shell commands run at
	// pre_tool_use/post_tool_use/user_prompt_submit/stop/session_start),
	// keyed by event name. See internal/hooks.
	Hooks hooks.Config `json:"hooks,omitempty"`

	// Network bounds where localcode itself connects. Absent — every
	// configuration written before this existed — nothing is checked.
	Network *NetworkConfig `json:"network,omitempty"`

	// AutoDelegate routes matching prompts to a cheaper agent instead of
	// the session's own. Off unless configured. Also runtime-toggleable
	// via "/config auto_delegate on|off".
	AutoDelegate *AutoDelegateConfig `json:"auto_delegate,omitempty"`

	// SmartAgent turns on the Smart Agent bundle: a roster of built-in
	// specialist sub-agents (explore, librarian, oracle, plan, implement,
	// verify), the orchestration prompt that tells the session's own model
	// when to hand work to them, and the background delegation tools that
	// let it run several at once. See internal/smart.
	//
	// A nil pointer means unset, which defaults to OFF, and that default
	// is deliberate rather than cautious. With it on, one request can
	// become half a dozen model calls against half a dozen contexts, which
	// is the point of it and is also a bill nobody agreed to. Also
	// runtime-toggleable via "/config smart_agent on|off" and from the
	// settings panel.
	SmartAgent *bool `json:"smart_agent,omitempty"`

	// Browser gives the model a web browser to work in, shown in the GUI's
	// browser panel: Chrome (or Edge) started by localcode with no window,
	// on a profile copied from the person's own. Offered only to a
	// conversation open in a GUI window. Off unless set; toggled from the
	// settings window and "/browser on|off". See internal/browser.
	Browser *bool `json:"browser,omitempty"`

	// BrowserRestore opens each conversation's browser tabs again when
	// localcode starts again, as a window shows its browser panel. Nil
	// means unset, which is ON. Toggled from the settings window and
	// "/browser restore on|off". See internal/daemon's restore.go.
	BrowserRestore *bool `json:"browser_restore,omitempty"`

	// BrowserPath is the browser to run instead of the Chrome or Edge
	// localcode finds in the usual places.
	BrowserPath string `json:"browser_path,omitempty"`

	// SSH gives the model SSH connections to work in, shown in the SSH
	// panel of the desktop window and the Web UI, where the person can
	// watch and type too. Off unless set; toggled from the settings window
	// and "/ssh on|off". See internal/sshterm.
	SSH *bool `json:"ssh,omitempty"`

	// SSHRestore brings each conversation's SSH terminals back when
	// localcode starts again: the connections, each in the directory its
	// shell was in. Nil means unset, which is ON. Toggled from the
	// settings window and "/ssh restore on|off". See internal/daemon's
	// restore.go.
	SSHRestore *bool `json:"ssh_restore,omitempty"`

	// PowerShell gives the model PowerShell terminals on this computer to
	// work in, shown in the PowerShell panel, where the person can watch
	// and type too. Windows only, and off unless set; toggled from the
	// settings window and "/powershell on|off". See internal/sshterm's
	// local.go.
	PowerShell *bool `json:"powershell,omitempty"`

	// Translate is the Translate item of the right-click menu: which
	// agent's model translates a selection, and the language it is
	// translated into. See TranslateLive.
	Translate *TranslateConfig `json:"translate,omitempty"`

	// RDP gives the model remote desktops to work in, shown in the
	// remote desktop panel of the desktop window on Windows, where the
	// person can watch and work too. Windows' own Remote Desktop client
	// does the connecting; off unless set; toggled from the settings
	// window and "/rdp on|off". See internal/rdp.
	RDP *bool `json:"rdp,omitempty"`

	// Apps lets the model read and operate application windows on the
	// computer the daemon runs on, each one connected to a conversation
	// by the person. Windows only, and off unless set; toggled from the
	// settings window and "/apps on|off". See internal/appctl.
	Apps *bool `json:"apps,omitempty"`

	// PowerShellPath is the shell the PowerShell panel starts:
	// powershell.exe (Windows PowerShell, the default), pwsh.exe
	// (PowerShell 7), or a full path to either.
	PowerShellPath string `json:"powershell_path,omitempty"`

	// Orchestrate turns on the Orchestrate tool: a plan of delegated
	// stages, authored by filling in that tool's input schema and run by a
	// Go loop rather than by the model deciding one step at a time. See
	// internal/agent/orchestrate.go.
	//
	// Its own switch rather than part of Smart Agent, although it needs
	// that roster to have anywhere to delegate to, because the thing being
	// opted into is a different size. A Task call is one extra model turn;
	// a run is up to thirty-two, and somebody who wants the specialists
	// without that should be able to have exactly that.
	//
	// Nil means unset, which is OFF, for the reason smart_agent is: it
	// spends money the ordinary path does not. Also runtime-toggleable via
	// "/orchestrate on|off".
	Orchestrate *bool `json:"orchestrate,omitempty"`

	// ModelInvocable is the switch over all of it: whether the model may
	// run commands at all.
	//
	// Two levels, because they answer different questions. This one is
	// whether the capability is on, and it moves at runtime like Smart
	// Agent's does. The other is which commands — model_commands below
	// for the built-ins, model_invocable in a file's own frontmatter for
	// a custom command or a skill. Turning this off leaves every one of
	// those opt-ins written down and inert, which is what makes it safe
	// to turn off in a hurry.
	//
	// Nil means unset, which is OFF.
	ModelInvocable *bool `json:"model_invocable,omitempty"`

	// ModelCommands names the built-in commands the model may run itself,
	// each with its leading slash: ["/compact", "/usage"].
	//
	// Built-ins are listed here because they have no file to opt in from.
	// A custom command or a skill opts itself in with model_invocable in
	// its own frontmatter, which is the better place for it: that file is
	// text the person wrote, and this list is the product's own commands.
	//
	// There is no wildcard, on purpose. The list includes
	// "/permission-skip-all" if somebody writes it, and that is a
	// deliberate act with a name in a file rather than something a "*"
	// could sweep in — a model reads files, command output and whatever
	// an MCP server returned, so anything it can trigger is reachable
	// from text it did not write. Empty, which is the default, means the
	// model may run no built-in command at all.
	ModelCommands []string `json:"model_commands,omitempty"`

	// TraceMaxAgeDays and TraceMaxTotalMB bound the structured turn log
	// under ~/.localcode/trace/. Unset means the default age (30 days)
	// and no size cap; the age cannot be turned off, because a log that
	// grows forever is the defect the bound exists to fix.
	TraceMaxAgeDays int `json:"trace_max_age_days,omitempty"`
	TraceMaxTotalMB int `json:"trace_max_total_mb,omitempty"`

	// SnapshotMaxAgeDays is how long the browser's and the remote
	// desktop's snapshots (.localcode/snapshots/ under each
	// conversation's working directory) are kept. Unset, or zero or
	// below, is 30 days; as with TraceMaxAgeDays it cannot be turned
	// off. See internal/agent's snapshots.go.
	SnapshotMaxAgeDays int `json:"snapshot_max_age_days,omitempty"`

	// SkipPermissions turns every "ask" decision into "allow" — the
	// equivalent of Claude Code's --dangerously-skip-permissions. A nil
	// pointer means unset, which defaults to OFF: it has to be opted into
	// deliberately, because with it on the model writes files and runs
	// shell commands with no confirmation at all.
	//
	// Explicit "deny" rules still deny. Skipping the prompts is a
	// convenience; silently overriding a rule someone wrote specifically
	// to forbid something would be a different, much worse promise.
	SkipPermissions *bool `json:"skip_permissions,omitempty"`

	// AutoUpdate toggles installing a newer release at startup, before
	// anything is served and before any conversation is opened.
	//
	// Startup is the moment with nothing to lose: no turn is in flight,
	// no background task is running, and the exec that follows costs the
	// same terminal a moment rather than costing somebody their work. It
	// is the only moment localcode replaces itself without being asked,
	// which is why the switch is here and why turning it off is one line.
	//
	// A nil pointer means unset, defaulting to on.
	AutoUpdate *bool `json:"auto_update,omitempty"`

	// UpdateURL, when set, is where the update button looks instead of
	// GitHub: one http or https address at any host (over http nothing
	// authenticates the host, which the panel says on every check), at
	// which the current installers are published, side by side, named
	// the way localcode names them.
	//
	// It exists for a machine that cannot reach github.com, or an
	// organisation that would rather its own build were the one installed
	// — an internal Bitbucket, an artifact server, a file share. The
	// version is read out of the filenames, because on a directory of
	// files that is the only place it is written down. See
	// internal/update/mirror.go.
	UpdateURL string `json:"update_url,omitempty"`

	// VerifyCommand is the one command this project can be checked with:
	// its tests, its build, its linter. It backs the `check` tool, which
	// runs exactly this and takes no arguments.
	//
	// Declared here rather than composed by a model, which is the whole
	// of why it exists. A debate reviewer is read-only and must stay that
	// way — a reviewer with a shell is a second author — but a reviewer
	// that cannot find out whether the code runs is judging by reading
	// alone, which is the weaker half of a review. One fixed command the
	// person wrote settles both: the model chooses whether to run it and
	// never what it is.
	//
	// Empty means the tool is not registered at all, rather than
	// registered and always failing.
	VerifyCommand string `json:"verify_command,omitempty"`

	// The other three switches, and what all four are: the daemon's
	// defaults. A session answers these questions for itself (see
	// session.Permissions); these are what a session that has not been
	// asked follows, and what a new one starts with.
	//
	// SkipToolPermissions is the useful middle. It allows every tool
	// prompt the way SkipPermissions does and stops at the edge of the
	// project: a shell command, a write, an edit, all without asking, and
	// still a question before anything reaches outside the workspace.
	// Someone working head-down in one repository wants exactly that, and
	// before this the only way to stop being interrupted was to turn off
	// the guard that matters most.
	SkipToolPermissions *bool `json:"skip_tool_permissions,omitempty"`

	// ReadOutsideWorkspace and WriteOutsideWorkspace allow the two halves
	// of leaving the project without being asked. Separate, because they
	// are not the same risk: reading a header in /usr/include is ordinary
	// work, and writing to a directory this conversation was never told
	// about is the failure a boundary exists to catch.
	//
	// Nil means unset, which defaults to OFF, which means "ask". That is
	// the whole point of the feature: the model leaving the project is a
	// question, and the two switches are how someone answers it once
	// instead of every time.
	ReadOutsideWorkspace  *bool `json:"read_outside_workspace,omitempty"`
	WriteOutsideWorkspace *bool `json:"write_outside_workspace,omitempty"`

	// delegateMu guards AutoDelegate against the daemon's settings endpoint
	// rewriting the agent or match patterns while a turn on another
	// goroutine is deciding whether to delegate. Read unlocked at load time,
	// before the daemon exists to race with — see AutoDelegateSnapshot in
	// runtime.go.
	delegateMu sync.RWMutex

	// mcpMu guards MCPServers against "/reset-mcp" replacing the map
	// while another goroutine reads it. Its own lock rather than permMu,
	// because it protects different state with a different lifetime: the
	// permission switches move from settings endpoints, this map moves
	// from a config re-read, and sharing one mutex would serialize
	// unrelated operations for no reason. See MCPServersSnapshot and
	// SetMCPServersRuntime in runtime.go.
	mcpMu sync.RWMutex

	// permMu guards SkipPermissions and Permissions against the daemon's
	// permission-settings endpoints changing them at runtime (a client
	// toggling skip_permissions, or adding/removing a rule) while a tool
	// call on another goroutine is resolving a decision. Both are read
	// unlocked at load time, before the daemon exists to race with. See
	permMu sync.RWMutex
}

// UnmarshalJSON unmarshals Config from JSON data, delegating the "permission"
// key to the named Permissions map type. This allows "permission" to accept
// either an opencode bare decision string (e.g. "ask", expanding to a "*"
// fallback rule) or a full map of tool rules, while preserving Config.Permissions
// as map[string]ToolPermission so load.go's generic mergeMap can merge configs
// without type mismatch.
func (c *Config) UnmarshalJSON(data []byte) error {
	type Alias Config
	aux := struct {
		Permissions Permissions     `json:"permission,omitempty"`
		AutoUpdate  json.RawMessage `json:"autoupdate,omitempty"`
		*Alias
	}{
		Alias: (*Alias)(c),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if aux.Permissions != nil {
		c.Permissions = aux.Permissions
	}
	// null is unset, as for every other key. Read as false, it turned
	// updates off. (Found by review.)
	if len(aux.AutoUpdate) > 0 && !isJSONNull(aux.AutoUpdate) {
		v, err := readAutoupdate(aux.AutoUpdate)
		if err != nil {
			return err
		}
		if c.AutoUpdate != nil && *c.AutoUpdate != v {
			return fmt.Errorf("auto_update is %v and autoupdate is %s, which disagree; keep one of them",
				*c.AutoUpdate, strings.TrimSpace(string(aux.AutoUpdate)))
		}
		c.AutoUpdate = &v
	}
	return nil
}

// isJSONNull reports whether raw is the JSON null.
func isJSONNull(raw []byte) bool { return bytes.Equal(bytes.TrimSpace(raw), []byte("null")) }

// readAutoupdate reads opencode's spelling of auto_update.
//
// The spelling is worth accepting because of which way it fails when it is
// not: AutoUpdate is a *bool where nil means on, so an opencode file
// saying "autoupdate": false left it nil and localcode replaced its own
// binary at the next start — a file whose entire purpose was to say do not
// do that. A pinned build or an air-gapped install is exactly where that
// file gets written.
//
// opencode's third value is "notify", which shows a notice and installs
// nothing. localcode has no notice to show, so the half of it that can be
// honoured is the half that matters: it does not install.
func readAutoupdate(raw []byte) (bool, error) {
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && s == "notify" {
		return false, nil
	}
	return false, fmt.Errorf("autoupdate is %s (want true, false, or \"notify\")", strings.TrimSpace(string(raw)))
}

// AutoDelegateConfig sends small, mechanical prompts to a named agent
// running its own (typically cheaper) model, in its own session, instead
// of the session's main agent.
//
// The motivation is prompt-cache economics rather than raw model price.
// A cache read costs about a tenth of base input; a cache write costs
// 1.25x (or 2x on the 1h TTL). Because a cache entry is keyed by model as
// well as by prompt bytes, switching the *session's* model part-way
// through throws away the whole cached prefix — tools, system prompt, and
// every prior turn — and re-writes it at the write premium. On a long
// coding session that prefix is the expensive part.
//
// Delegating sidesteps that: the sub-agent's model runs against its own
// separate session, so the main session's model and prefix never change
// and its cache survives intact.
type AutoDelegateConfig struct {
	// Enabled is the configured default. Runtime toggling goes through
	// the loop's live setting, not this field.
	Enabled bool `json:"enabled,omitempty"`

	// Agent names which entry in Agents handles delegated prompts. It
	// must exist in the agents map.
	Agent string `json:"agent"`

	// Match is a list of opencode-style globs ("*" for any run of
	// characters, "?" for one) tried case-insensitively against the whole
	// trimmed prompt. A prompt matching any one of them is delegated. An
	// empty list delegates nothing, so a half-written config is inert
	// rather than silently routing every prompt to the cheap model.
	Match []string `json:"match,omitempty"`
}

// DelegateEnabled reports the configured default for auto-delegation. It
// is off unless a valid block turns it on, so adding the feature changes
// nothing for existing configs.
func (c *Config) DelegateEnabled() bool {
	return c.AutoDelegate != nil && c.AutoDelegate.Enabled
}

// MatchesPrompt reports whether text should be delegated. Matching is
// case-insensitive because these are natural-language prompts, not paths.
func (a *AutoDelegateConfig) MatchesPrompt(text string) bool {
	if a == nil {
		return false
	}
	subject := strings.ToLower(strings.TrimSpace(text))
	for _, pattern := range a.Match {
		if globMatch(strings.ToLower(pattern), subject) {
			return true
		}
	}
	return false
}

// MemoryEnabled reports whether auto memory is on — the default when
// AutoMemoryEnabled is unset.
func (c *Config) MemoryEnabled() bool {
	return c.AutoMemoryEnabled == nil || *c.AutoMemoryEnabled
}

// DefaultMemoryRetireDays is MemoryRetireDays when unset. The same number
// as memory.DefaultRetireDays, which this package cannot import.
const DefaultMemoryRetireDays = 90

// MemoryRetireAfterDays is MemoryRetireDays with its default applied: 0
// means retirement is off.
func (c *Config) MemoryRetireAfterDays() int {
	if c.MemoryRetireDays == nil {
		return DefaultMemoryRetireDays
	}
	return *c.MemoryRetireDays
}

// CompactEnabled reports whether auto-compaction is on — the default
// when AutoCompactEnabled is unset.
func (c *Config) CompactEnabled() bool {
	return c.AutoCompactEnabled == nil || *c.AutoCompactEnabled
}

// DefaultRepeatLimit is what an unset repeat_limit means: off.
const DefaultRepeatLimit = 0

// RepeatLimitOn is the ceiling "/repeat-limit on" and a ticked checkbox
// with no number mean. Small on purpose: a step that repeats every call
// it has already made has changed nothing, so the next one has the same
// input. See maxRepeatSteps in internal/agent.
const RepeatLimitOn = 3

// MaxRepeatLimit caps repeat_limit. Past this the guard is off in all but
// name, and off is a setting with its own spelling.
const MaxRepeatLimit = 50

// RepeatLimit reports the repeat guard's ceiling: the default when unset,
// zero when the guard is off, and never above MaxRepeatLimit.
func (c *Config) RepeatLimit() int {
	if c.RepeatLimitSteps == nil {
		return DefaultRepeatLimit
	}
	n := *c.RepeatLimitSteps
	if n < 0 {
		return 0
	}
	if n > MaxRepeatLimit {
		return MaxRepeatLimit
	}
	return n
}

// AutoUpdateEnabled reports whether localcode installs a newer release at
// startup — the default when AutoUpdate is unset.
func (c *Config) AutoUpdateEnabled() bool {
	return c.AutoUpdate == nil || *c.AutoUpdate
}

// DefaultCompactPercent is the context-window fill that triggers
// auto-compaction when no threshold is configured.
const DefaultCompactPercent = 50

// CompactPercent reports the auto-compaction threshold, clamped to a
// range where it can still mean something: below 10 would compact almost
// every turn, and 100 or above would never fire, which is what the off
// switch is for.
func (c *Config) CompactPercent() int {
	p := c.AutoCompactPercent
	if p == 0 {
		return DefaultCompactPercent
	}
	if p < 10 {
		return 10
	}
	if p > 95 {
		return 95
	}
	return p
}

// KeepGoing reports whether the carry-on nudge is enabled — the default
// when KeepGoingEnabled is unset. Whether it applies to a given model is
// a separate question; see internal/agent/keep_going.go.
func (c *Config) KeepGoing() bool {
	return c.KeepGoingEnabled == nil || *c.KeepGoingEnabled
}

// TPSEnabled reports whether tokens-per-second display is on — the
// default when ShowTPS is unset.
func (c *Config) TPSEnabled() bool {
	return c.ShowTPS == nil || *c.ShowTPS
}

// ShowThinkingEnabled reports whether reasoning is painted while it
// arrives. Enabled when unset.
func (c *Config) ShowThinkingEnabled() bool {
	return c.ShowThinking == nil || *c.ShowThinking
}

// FoldThinkingEnabled reports whether a model's reasoning is drawn as a
// labelled block that folds once the answer starts. Enabled when unset.
func (c *Config) FoldThinkingEnabled() bool {
	return c.FoldThinking == nil || *c.FoldThinking
}

// ShowTimestampsEnabled reports whether a time is shown beside each
// message. Off when unset.
func (c *Config) ShowTimestampsEnabled() bool {
	return c.ShowTimestamps != nil && *c.ShowTimestamps
}

// SmartAgentEnabled reports the configured default for Smart Agent. Unset
// is off, so adding the feature changes nothing for an existing config.
func (c *Config) SmartAgentEnabled() bool {
	return c.SmartAgent != nil && *c.SmartAgent
}

// ProviderConfig describes how to reach a model backend.
// Type selects which concrete client to construct (see provider.Provider).
type ProviderConfig struct {
	Type ProviderType `json:"type"` // "bedrock" | "openai-compat" | "anthropic"

	Region  string `json:"region,omitempty"`  // bedrock
	Profile string `json:"profile,omitempty"` // bedrock: AWS named profile to use (e.g. one set up by `localcode login bedrock`); empty uses the default credential chain

	BaseURL string `json:"base_url,omitempty"` // openai-compat (required); anthropic (optional override, e.g. an enterprise proxy — defaults to api.anthropic.com)

	// APIKey is used by openai-compat directly, and by anthropic as a
	// fallback: if empty, the anthropic provider reads the key saved by
	// `localcode login anthropic` from ~/.localcode/credentials.json
	// instead — so a project-local config.json naming an "anthropic"
	// provider doesn't need to embed the key itself.
	APIKey string `json:"api_key,omitempty"`

	// Headers are sent on every HTTP request this provider makes, beside
	// the ones localcode sets itself: for a gateway that wants a second
	// credential next to the bearer token, or a header that routes the
	// request. openai-compat and anthropic only. Bedrock's requests are
	// built by the AWS SDK, so a headers block on a bedrock provider is
	// refused at load rather than accepted and never sent.
	//
	// The values are treated as secrets, the way api_key is: trimmed like
	// it, never printed by check-jwt-key or /llm-doctor, redacted in a
	// debug log, and withheld from a redirect to another host. Validated
	// at load (see validateProviderHeaders), and read through SentHeaders.
	Headers map[string]string `json:"headers,omitempty"`

	// MaxConcurrentTasks caps how many background tasks may run against
	// this endpoint at once. Zero, the default, means no lane: this
	// provider is bounded only by the daemon-wide max_concurrent_tasks,
	// which is exactly what it was before this field existed.
	//
	// Deliberately the same name as the top-level setting, one scope
	// down, because it is the same quantity: that one bounds tasks on the
	// daemon, this one bounds tasks at one endpoint. Contention is not a
	// single global integer. One local model on one GPU serves one
	// request at a time whatever the daemon-wide number says, so eight
	// background tasks against it are a queue however they were admitted,
	// while a hosted provider on the same daemon is held to the same
	// small number for no reason.
	//
	// Read once, when the task manager is built, like the daemon-wide one
	// beside it. A provider block already needs a restart to take effect,
	// since the clients themselves are constructed at startup.
	MaxConcurrentTasks int `json:"max_concurrent_tasks,omitempty"`
}

// SentHeaders is Headers as a request carries them: each value trimmed of
// the spaces and line ends around it, the way api_key is, and a value that
// is empty after that left out, the way an empty api_key sends no
// Authorization. So "{env:NAME:-}" leaves the header off when the variable
// is unset. Nil when there is nothing to send.
func (p ProviderConfig) SentHeaders() map[string]string {
	var out map[string]string
	for k, v := range p.Headers {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if out == nil {
			out = make(map[string]string, len(p.Headers))
		}
		out[k] = v
	}
	return out
}

// headersLocalcodeSets are the request headers a provider client sets
// itself, by provider type, lower-cased. A configured header of the same
// name would be overwritten on every request, or replace the credential,
// so it is refused at load with what to write instead.
var headersLocalcodeSets = map[ProviderType]map[string]string{
	ProviderOpenAICompat: {
		"authorization": "localcode sends api_key in it as a bearer token; put the token in api_key instead",
		"content-type":  "localcode sets it on every request it sends; remove it from headers",
	},
	ProviderAnthropic: {
		"authorization":     "the anthropic provider sends its key from api_key, as x-api-key; put the key in api_key instead",
		"x-api-key":         "localcode sends api_key in it; put the key in api_key instead",
		"anthropic-version": "localcode sets it on every request it sends; remove it from headers",
		"content-type":      "localcode sets it on every request it sends; remove it from headers",
	},
}

// connectionHeaders are the ones Go's HTTP client writes from the request
// itself or refuses to send, lower-cased. Configured, they would be dropped
// without a word or make every request fail, and an HTTP/2 refusal quotes
// the value it refused, which would put it in an error message.
//
// Accept-Encoding with them: Go asks for gzip itself and unpacks the
// answer only when it did the asking, so one set here had every reply
// arrive compressed and read as no text at all. "identity", which asks
// for no compression, is the one value that cannot do that, and is let
// through.
var connectionHeaders = map[string]bool{
	"host": true, "content-length": true, "transfer-encoding": true, "trailer": true,
	"connection": true, "keep-alive": true, "proxy-connection": true, "upgrade": true, "te": true,
	"accept-encoding": true,
}

// validateProviderHeaders checks one provider's headers block. Every error
// names the provider and the header, and none quotes a value: the values
// are secrets, and an error is printed. header is the one the error is
// about, or "" for the block.
func validateProviderHeaders(name string, p ProviderConfig) (header string, err error) {
	if len(p.Headers) == 0 {
		return "", nil
	}
	if p.Type == ProviderBedrock {
		return "", fmt.Errorf("provider %q: headers is not supported on a bedrock provider: the AWS SDK builds its requests and localcode adds nothing to them. Remove the headers block", name)
	}
	seen := map[string]string{}
	for _, h := range sortedKeys(p.Headers) {
		lower := strings.ToLower(h)
		switch {
		case h == "":
			return "", fmt.Errorf("provider %q: headers has an entry with an empty name", name)
		case !isHTTPToken(h):
			return h, fmt.Errorf("provider %q: header name %q is not a valid HTTP header name: it may hold only letters, digits and !#$%%&'*+-.^_`|~", name, h)
		case seen[lower] != "":
			return h, fmt.Errorf("provider %q: headers names %q and %q, which are the same header (names are not case-sensitive); keep one of them", name, seen[lower], h)
		case lower == "accept-encoding" && strings.EqualFold(strings.TrimSpace(p.Headers[h]), "identity"):
		case connectionHeaders[lower]:
			return h, fmt.Errorf("provider %q: header %q is written by the HTTP client from the request itself and cannot be set in headers; remove it", name, h)
		}
		if why, ok := headersLocalcodeSets[p.Type][lower]; ok {
			return h, fmt.Errorf("provider %q: header %q is one localcode sets: %s", name, h, why)
		}
		seen[lower] = h
		// Trimmed first, as SentHeaders sends it: a newline at the end of
		// a pasted value is taken off rather than refused.
		v := strings.TrimSpace(p.Headers[h])
		if strings.ContainsAny(v, "\r\n") {
			return h, fmt.Errorf("provider %q: the value of header %q has a line break in it, which a header cannot carry", name, h)
		}
		if strings.IndexFunc(v, func(r rune) bool { return r != '\t' && (r < 0x20 || r == 0x7f) }) >= 0 {
			return h, fmt.Errorf("provider %q: the value of header %q has a control character in it, which a header cannot carry", name, h)
		}
	}
	return "", nil
}

// isHTTPToken reports whether s is a token in RFC 9110's sense, which is
// what a header name has to be.
func isHTTPToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0:
		default:
			return false
		}
	}
	return true
}

type ProviderType string

const (
	ProviderBedrock      ProviderType = "bedrock"
	ProviderOpenAICompat ProviderType = "openai-compat"
	ProviderAnthropic    ProviderType = "anthropic"
)

// Profile pins a concrete provider+model combination.
// TranslateConfig is the translate block: the agent whose model
// translates, and the language every translation is into, whatever
// language the selection is in. Either left empty takes its default:
// the default agent, and English.
type TranslateConfig struct {
	Agent  string `json:"agent,omitempty"`
	Target string `json:"target,omitempty"`
}

// DefaultTranslateTarget is the language a translation is into when
// none is set.
const DefaultTranslateTarget = "English"

type Profile struct {
	Provider    string  `json:"provider"` // key into Config.Providers
	Model       string  `json:"model"`
	MaxTokens   int     `json:"max_tokens,omitempty"`
	Temperature float64 `json:"temperature,omitempty"`

	// TopP and TopK are the rest of the sampling family, and the reason
	// they are here is that a recipe names all three together. muse's
	// vLLM recipe is temperature 1.0 with top_p 0.95 and top_k 64;
	// "/llm-doctor" could set them because it writes its own request
	// bodies, and a profile could not, so the one model this project
	// tunes hardest against could not be configured the way its authors
	// describe it.
	//
	// Pointers rather than plain numbers because zero is a value here
	// and not a default: top_p 0 is a degenerate request and top_k 0
	// means "no limit" on vLLM, so "unset" has to be distinguishable
	// from either. Nil sends nothing, which is what every profile
	// written before this does.
	//
	// Where each one reaches: top_p is a first-class field on all three
	// backends. top_k is native on Anthropic, travels in
	// additionalModelRequestFields on Bedrock, and is not in the OpenAI
	// schema at all — it is a vLLM extension, sent only when a profile
	// asked for it, on the same reasoning "reasoning_effort" is sent on:
	// a server that has not heard of it ignores it, and one that refuses
	// it only ever sees it from somebody who set it on purpose.
	TopP *float64 `json:"top_p,omitempty"`
	TopK *int     `json:"top_k,omitempty"`

	// ContextWindow is the model's total input+output token limit. Zero
	// means "look it up from the model name", which is a guess: a local
	// server can host anything under any name, and the guess for an
	// unrecognised one is 128k. Guessing high is the harmful direction —
	// the whole point of knowing this number is to keep a request inside
	// the limit, and a request built against a window larger than the real
	// one is refused outright by the server.
	ContextWindow int `json:"context_window,omitempty"`

	// Effort is how hard this model is asked to think: "off", "low",
	// "medium", "high" or "xhigh". Empty, the default, says nothing at
	// all and leaves the request exactly as it has always been.
	//
	// One word over several wires, and what it reaches depends on the
	// model. An OpenAI-compatible server is sent "reasoning_effort",
	// which is the spelling local servers use, so a muse or a gemma that
	// supports reasoning takes the level and one that does not ignores
	// the field. Anthropic's API is sent extended thinking: the newest
	// Claude families decide the amount themselves and every level maps
	// to the same switch there, while an older one gets a token budget
	// per level. Bedrock carries the same thinking object inside
	// additionalModelRequestFields, which is where its native parameters
	// travel. Converse has no first-class field for reasoning, so
	// leaving it out would run a cheaper turn than the one asked for.
	// See internal/provider.
	//
	// Off by default on purpose: this changes what a model does with a
	// request and what it costs, so nothing happens to anybody who has
	// not asked for it.
	Effort string `json:"effort,omitempty"`

	// Fallback names other profiles to try, in order, when a request to
	// this one fails for a reason another model could survive: a rate
	// limit, a provider outage, a model that is not there, an expired
	// credential. Empty, the default, means a failure is a failure.
	//
	// Model failure is an ordinary condition in a long agent session
	// rather than an exception, and the failures worth naming here are the
	// ones that are about the endpoint rather than about the request: a
	// conversation too long for the window is not one of them (it is
	// summarized and retried on the same model, which is the right
	// answer), and neither is a refused tool call.
	//
	// The chain is flat. A fallback's own Fallback list is not followed,
	// so a chain cannot loop and its length is what it says it is.
	//
	// Read only when Smart Agent is on. Switching models mid-session is a
	// visible change in who is answering, and it is part of the bundle
	// that a user opts into rather than something that starts happening
	// after an update.
	Fallback []string `json:"fallback,omitempty"`

	// KeepGoing is how many times one turn may be told to carry on after
	// the model has stopped and, asked whether the task is complete, has
	// answered that steps remain. 0, the default, defers to
	// the model: families known to stall get a small budget out of the
	// box (see modelKeepGoing in internal/agent), everything else gets
	// none. -1 forces it off whatever the model.
	//
	// This exists for a habit the strong hosted models do not have and
	// several local ones do: after a tool result, the model writes down
	// what still needs doing — "global_init.cpp also has to be updated" —
	// and ends its turn instead of doing it. Typing "carry on" makes it
	// pick up again, every time, which is a person acting as the model's
	// own loop.
	//
	// Per profile because it is a property of the model, not of the work:
	// a turn that ends after tool use looks the same whether the model
	// finished or gave up, which is why the model is asked, with the tools
	// out of reach, before any carry-on is sent — and why the default
	// budget for unrecognised models is zero: on a model that stops when
	// it is done, even the question is a request spent after every task.
	KeepGoing int `json:"keep_going,omitempty"`

	// Vision says whether this model is sent images: the ones a person
	// pastes, the ones already in the conversation, and view_image's,
	// which it is offered only when this is true. A model that is not
	// sent images gets a note where each one was. Nil means "a Claude
	// model can, and any other is asked"; see VisionSetting.
	//
	// Not a guess from the name for anything else, because an image sent
	// to a model that cannot take one is not a wrong answer, it is a
	// request the server refuses, and the image stays in the history, so
	// every request after it is refused too. Local servers name their
	// models whatever they like, and a name says nothing about whether the
	// weights behind it were trained on images. Unset, such a model is
	// shown a test image once (see provider.ProbeVision), and this setting
	// is how a person overrules what it answered.
	Vision *bool `json:"vision,omitempty"`

	// FoldThinking says whether this profile's reasoning is drawn as a
	// block that folds when the answer starts, while the daemon-wide
	// fold_thinking switch is on. Nil means it folds, as true does; false
	// keeps this profile's reasoning open, drawn as it arrives.
	//
	// Per profile, not by model name, because a model behind a gateway is
	// named whatever the gateway calls it, an alias such as "reasoning"
	// among them. The daemon-wide switch off folds nothing, whatever this
	// says.
	FoldThinking *bool `json:"fold_thinking,omitempty"`
}

// ViewsImages reports whether this profile's model is sent images, as far
// as the profile alone can say: false for a model it leaves to be asked.
// The agent loop asks that model; see VisionSetting.
func (p Profile) ViewsImages() bool {
	sees, _ := p.VisionSetting()
	return sees
}

// VisionSetting is what the profile says about whether its model is sent
// images, and whether it says anything at all.
//
// "vision" set is the answer. Unset, a Claude model is sent images, which
// every Claude model since the third generation takes, through every
// provider localcode reaches it by. Any other model is not known from
// here: known is false, and the caller asks the model itself.
func (p Profile) VisionSetting() (sees, known bool) {
	if p.Vision != nil {
		return *p.Vision, true
	}
	if IsClaudeModel(p.Model) {
		return true, true
	}
	return false, false
}

// IsClaudeModel reports whether a model id names a Claude model, through
// any provider's spelling of it.
func IsClaudeModel(model string) bool {
	return strings.Contains(strings.ToLower(model), "claude")
}

// maxKeepGoing caps keep_going. Ten is already far past the point where a
// model that has not finished is going to.
const maxKeepGoing = 10

// maxProviderConcurrency caps a provider's own max_concurrent_tasks. The
// number is not the interesting part: what matters is that the field is
// bounded at load, so a typo is a startup error naming the provider rather
// than a lane the width of an int.
const maxProviderConcurrency = 64

// AgentConfig defines one named agent role: which model profile it runs
// on, and optionally a scoped system prompt, restricted tool set, permission
// rules, and iteration cap — matching opencode's per-agent configuration.
type AgentConfig struct {
	Profile string `json:"profile"` // key into Config.Profiles

	// Description is shown to the model (via the Task tool) when deciding
	// which agent to delegate a piece of work to.
	Description string `json:"description,omitempty"`

	// Prompt, if set, is appended to the base system prompt for turns run
	// as this agent — e.g. "You are the review agent: look for bugs, do
	// not edit files."
	Prompt string `json:"prompt,omitempty"`

	// Tools, if non-empty, restricts this agent to only these tool names
	// (both which tools the model sees and, as defense in depth, which it
	// can actually call). Empty/absent means no restriction — every
	// registered tool is available, matching prior behavior.
	Tools []string `json:"tools,omitempty"`

	// ToolSwitches holds opencode-style per-tool boolean switches:
	// {"write": false, "skill": false}. Unnamed tools remain enabled.
	// Parsed from the "tools" JSON key when it is an object rather than
	// an array.
	ToolSwitches map[string]bool `json:"-"`

	// Permission holds opencode-style fine-grained allow/ask/deny rules
	// scoped to this agent alone. See ResolvePermissionFor.
	Permission Permissions `json:"permission,omitempty"`

	// Steps caps the number of agentic tool-using iterations for this agent
	// before forcing a text-only response. Zero means unset (unlimited).
	Steps int `json:"steps,omitempty"`
}

// UnmarshalJSON unmarshals an AgentConfig from JSON data.
// It decides whether "tools" is an allowlist or an object of switches by
// inspecting its JSON shape: an array is the allowlist localcode has always
// had, while an object is opencode's switches. Both in one agent is refused.
// It also accepts "maxSteps" as an alias for "steps", refusing if both are
// present and disagree.
func (a *AgentConfig) UnmarshalJSON(data []byte) error {
	type Alias AgentConfig
	aux := struct {
		ToolsRaw json.RawMessage `json:"tools,omitempty"`
		StepsRaw json.RawMessage `json:"steps,omitempty"`
		MaxSteps json.RawMessage `json:"maxSteps,omitempty"`
		*Alias
	}{
		Alias: (*Alias)(a),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	// Scan top-level keys of data to detect duplicate "tools" keys.
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err == nil {
		if delim, ok := tok.(json.Delim); ok && delim == '{' {
			toolsCount := 0
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					break
				}
				if keyStr, ok := keyTok.(string); ok && keyStr == "tools" {
					toolsCount++
				}
				var discard json.RawMessage
				if err := dec.Decode(&discard); err != nil {
					break
				}
			}
			if toolsCount > 1 {
				return fmt.Errorf("tools specified multiple times; keep one of array allowlist or boolean switches")
			}
		}
	}

	if len(aux.ToolsRaw) > 0 && !isJSONNull(aux.ToolsRaw) {
		trimmed := bytes.TrimSpace(aux.ToolsRaw)
		switch {
		case len(trimmed) > 0 && trimmed[0] == '[':
			var list []string
			if err := json.Unmarshal(trimmed, &list); err != nil {
				return fmt.Errorf("agent tools allowlist must be an array of tool names: %w", err)
			}
			a.Tools = list
		case len(trimmed) > 0 && trimmed[0] == '{':
			var switches map[string]bool
			if err := json.Unmarshal(trimmed, &switches); err != nil {
				return fmt.Errorf("agent tools switches must be an object of booleans: %w", err)
			}
			a.ToolSwitches = switches
		default:
			return fmt.Errorf("agent tools must be an array of tool names or an object of booleans")
		}
	}

	var stepsVal *int
	if len(aux.StepsRaw) > 0 && !isJSONNull(aux.StepsRaw) {
		var n int
		if err := json.Unmarshal(aux.StepsRaw, &n); err != nil {
			return fmt.Errorf("steps must be an integer: %w", err)
		}
		stepsVal = &n
	}
	var maxStepsVal *int
	if len(aux.MaxSteps) > 0 && !isJSONNull(aux.MaxSteps) {
		var n int
		if err := json.Unmarshal(aux.MaxSteps, &n); err != nil {
			return fmt.Errorf("maxSteps must be an integer: %w", err)
		}
		maxStepsVal = &n
	}
	if stepsVal != nil && maxStepsVal != nil && *stepsVal != *maxStepsVal {
		return fmt.Errorf("steps is %d and maxSteps is %d, which disagree; keep one of them", *stepsVal, *maxStepsVal)
	}
	if stepsVal != nil {
		a.Steps = *stepsVal
	} else if maxStepsVal != nil {
		a.Steps = *maxStepsVal
	}

	return nil
}

// NetworkConfig is the egress half of "which tool, on which path" — the
// question permission rules do not answer.
//
// It covers this process's own connections and says so: the model
// providers, remote MCP servers, the update check. A shell command is a
// separate process with its own sockets and is not bounded by anything
// here; see internal/egress for why refusing to run commands that look
// networked would be theatre rather than a control.
type NetworkConfig struct {
	Egress *EgressConfig `json:"egress,omitempty"`
}

// EgressConfig is the destination allow list.
type EgressConfig struct {
	// Enforced turns the list on. Off, the list is inert — which is what
	// makes it safe to write one down and try it before relying on it.
	Enforced bool `json:"enforced,omitempty"`
	// Allow is the destinations permitted: a bare host name, or "*.base"
	// for any sub-domain of base and base itself. Loopback is always
	// allowed and does not need listing.
	Allow []string `json:"allow,omitempty"`
}

// EgressPolicy is this config's egress rule, in the form the enforcing
// package takes. Zero when nothing is configured, which permits
// everything — the behaviour of every build before this existed.
func (c *Config) EgressPolicy() egress.Policy {
	if c == nil || c.Network == nil || c.Network.Egress == nil {
		return egress.Policy{}
	}
	e := c.Network.Egress
	return egress.Policy{Allow: append([]string(nil), e.Allow...), Enforced: e.Enforced}
}

// opencodeProfileHint follows a reference to a profile that is not there,
// when the name is one localcode writes out of an opencode file. Those
// profiles exist only while such a file is read, and a file is read only
// when a config.json lists it under "include". It used to be read on every
// start, so a default_profile or an agent written against one of them
// worked, and the same line now fails with a name that looks like a typo.
func opencodeProfileHint(name string) string {
	if !strings.HasPrefix(name, reservedProfilePrefix) {
		return ""
	}
	return `. Profiles named "opencode:" are written from an opencode file, and an opencode file is read only when a config.json lists it under "include"`
}

// Validate checks that all cross-references (agent -> profile -> provider)
// resolve, so the daemon fails fast at startup rather than mid-task.
//
// Every problem is reported, not the first: each one used to cost a
// restart to find. Each carries the key path it is about, which the
// loader turns into a file and a line (see ValidationError).
func (c *Config) Validate() error {
	var v validation
	if c.DefaultProfile != "" {
		if _, ok := c.Profiles[c.DefaultProfile]; !ok {
			v.add("default_profile", "default_profile %q not found in profiles%s", c.DefaultProfile, opencodeProfileHint(c.DefaultProfile))
		}
	}

	if c.DefaultAgent != "" && c.DefaultAgent != "general-purpose" {
		if _, ok := c.Agents[c.DefaultAgent]; !ok {
			v.add("default_agent", "default_agent %q not found in agents", c.DefaultAgent)
		}
	}

	if c.Shell != "" && strings.TrimSpace(c.Shell) == "" {
		v.add("shell", "shell is blank; leave it out to use the default")
	}

	if c.SubagentDepth != nil && *c.SubagentDepth < 0 {
		v.add("subagent_depth", "subagent_depth is %d, which is negative", *c.SubagentDepth)
	}

	if c.MemoryRetireDays != nil && *c.MemoryRetireDays < 0 {
		v.add("memory_retire_days", "memory_retire_days is %d, which is negative (0 turns retirement off)", *c.MemoryRetireDays)
	}

	for i, inst := range c.Instructions {
		if why := instructionsProblem(inst); why != "" {
			v.add(indexPath("instructions", i), "instructions entry %q %s", inst, why)
		}
	}

	// Bounded where it is read, for the reason keep_going is: a stray
	// number here is not one anybody meant, and failing at load says so at
	// the moment it can still be fixed rather than in the middle of a
	// fan-out.
	for _, name := range sortedKeys(c.Providers) {
		p := c.Providers[name]
		at := joinPath("providers", name)
		// An empty type is said where the provider is built, as it always
		// was; a type that is written and wrong is said here, with its line.
		switch p.Type {
		case "", ProviderBedrock, ProviderOpenAICompat, ProviderAnthropic:
		default:
			v.add(joinPath(at, "type"), "provider %q has unknown type %q (want one of %s, %s, %s)",
				name, p.Type, ProviderAnthropic, ProviderBedrock, ProviderOpenAICompat)
		}
		if p.MaxConcurrentTasks < 0 || p.MaxConcurrentTasks > maxProviderConcurrency {
			v.add(joinPath(at, "max_concurrent_tasks"), "provider %q: max_concurrent_tasks is %d, outside 0..%d (0 means no per-provider limit)",
				name, p.MaxConcurrentTasks, maxProviderConcurrency)
		}
		if h, err := validateProviderHeaders(name, p); err != nil {
			// At the header, which the file may write in a block other
			// than the one the rest came from.
			if h != "" {
				v.addErr(joinPath(joinPath(at, "headers"), h), err)
			} else {
				v.addErr(joinPath(at, "headers"), err)
			}
		}
	}

	// Bounded at load: a rule with a scheme or a port in it looks like it
	// works and silently matches nothing, which is the worst shape a
	// security control can take.
	if c.Network != nil && c.Network.Egress != nil {
		for i, rule := range c.Network.Egress.Allow {
			r := strings.TrimSpace(rule)
			at := indexPath("network.egress.allow", i)
			switch {
			case r == "":
				v.add(at, "network.egress.allow has an empty entry")
			case strings.Contains(r, "/"), strings.Contains(r, ":"):
				v.add(at, "network.egress.allow entry %q looks like a URL; it takes host names, as in api.example.com or *.example.com", rule)
			case strings.Contains(r, "*") && !strings.HasPrefix(r, "*."),
				// "*.*.example.com", "*.", "*..example.com": past the
				// leading "*." a host name, or the entry matches nothing.
				// (Found by review.)
				strings.HasPrefix(r, "*.") && (strings.Contains(r[2:], "*") || r[2:] == "" || strings.HasPrefix(r[2:], ".")):
				v.add(at, "network.egress.allow entry %q: the only wildcard is a leading \"*.\" before a host name", rule)
			}
		}
		if c.Network.Egress.Enforced && len(c.Network.Egress.Allow) == 0 {
			v.add("network.egress.enforced", "network.egress is enforced with an empty allow list, which would refuse every model provider; list the hosts to permit, or set enforced to false")
		}
	}

	for _, name := range sortedKeys(c.Profiles) {
		profile := c.Profiles[name]
		at := joinPath("profiles", name)
		if _, ok := c.Providers[profile.Provider]; !ok {
			if strings.HasPrefix(name, reservedProfilePrefix) {
				// The profile localcode wrote for itself out of a model
				// string, so the person is looking at "openai/gpt-5" in
				// their file rather than at a profile they named.
				v.add(at, "model %q names provider %q, which no configuration file defines. "+
					"opencode resolves that name against its own catalogue; localcode never reaches one, so it has no "+
					"endpoint, no credential and no limits for it — write a providers.%q block giving its type, base_url and key",
					profile.Provider+"/"+profile.Model, profile.Provider, profile.Provider)
			} else {
				v.add(joinPath(at, "provider"), "profile %q references unknown provider %q", name, profile.Provider)
			}
		}
		// The provider named twice, which is what an opencode model id
		// looks like when it is pasted in here. opencode writes one string,
		// "anthropic/claude-sonnet-4-5", and resolves the left half against
		// its own catalogue; localcode splits the two, and the model id is
		// whatever the provider itself calls the model. Left alone the
		// slashed form loads, validates, and is sent verbatim, so the first
		// request fails with a provider error that mentions neither the
		// config file nor the slash.
		//
		// Only when the prefix names a provider this config defines. A
		// slash is ordinary in a model id on an OpenAI-compatible server —
		// "google/gemma-3n-e4b" and "account/muse-glimmer-30b" are how
		// those servers name their own models — and refusing every slash
		// would reject configs that are right.
		if before, _, found := strings.Cut(profile.Model, "/"); found {
			if _, isProvider := c.Providers[before]; isProvider {
				v.add(joinPath(at, "model"), "profile %q: model is %q, which names the provider twice — %q is already provider %q, "+
					"so model should be just %q (opencode writes them as one string; localcode keeps them apart)",
					name, profile.Model, before, profile.Provider, strings.TrimPrefix(profile.Model, before+"/"))
			}
		}
		// Bounded at the point it is read rather than wherever it is used.
		// This number multiplies turns, and a typo in it — a stray zero —
		// is a session that keeps prompting itself.
		if profile.Effort != "" && !provider.ValidEffort(profile.Effort) {
			v.add(joinPath(at, "effort"), "profile %q: effort is %q, which is not one of off, low, medium, high, xhigh",
				name, profile.Effort)
		}
		// Bounded here for the same reason: a sampling number outside its
		// range is refused by the server in the middle of a turn, which
		// is a worse place to read about a typo than the moment of load.
		if profile.TopP != nil && (*profile.TopP <= 0 || *profile.TopP > 1) {
			v.add(joinPath(at, "top_p"), "profile %q: top_p is %v, which is outside 0..1 (leave it out to say nothing)",
				name, *profile.TopP)
		}
		if profile.TopK != nil && *profile.TopK < 0 {
			v.add(joinPath(at, "top_k"), "profile %q: top_k is %d, which is negative (0 means no limit; leave it out to say nothing)",
				name, *profile.TopK)
		}
		if profile.KeepGoing < -1 || profile.KeepGoing > maxKeepGoing {
			v.add(joinPath(at, "keep_going"), "profile %q: keep_going is %d, which is outside -1..%d (-1 means never, 0 means the model's own default)",
				name, profile.KeepGoing, maxKeepGoing)
		}
		// Checked at load rather than at the moment of a failure. A
		// fallback chain is read exactly when something has already gone
		// wrong, which is the worst possible time to discover a typo in
		// it.
		for i, fb := range profile.Fallback {
			if fb == name {
				v.add(indexPath(joinPath(at, "fallback"), i), "profile %q lists itself in fallback, which would retry the endpoint that just failed", name)
			} else if _, ok := c.Profiles[fb]; !ok {
				v.add(indexPath(joinPath(at, "fallback"), i), "profile %q has fallback %q, which is not a profile%s", name, fb, opencodeProfileHint(fb))
			}
		}
	}

	for _, name := range sortedKeys(c.Agents) {
		agent := c.Agents[name]
		at := joinPath("agents", name)
		if len(agent.Tools) > 0 && len(agent.ToolSwitches) > 0 {
			v.add(joinPath(at, "tools"), "agent %q has both tools allowlist and tool switches; specify only one", name)
		}
		if agent.Steps < 0 {
			v.add(joinPath(at, "steps"), "agent %q: steps is %d, which is negative", name, agent.Steps)
		}
		for _, tool := range sortedKeys(agent.Permission) {
			tp := agent.Permission[tool]
			pat := joinPath(joinPath(at, "permission"), tool)
			if !ValidPermissionKey(tool) {
				v.add(pat, "agent %q permission %q: unknown tool (want one of %s)", name, tool, AcceptedPermissionKeys())
			}
			if tp.Flat != "" && !ValidDecision(tp.Flat) {
				v.add(pat, "agent %q permission %q: unknown decision %q (want one of %s)", name, tool, tp.Flat, DecisionNames())
			}
			for _, r := range tp.Rules {
				if !ValidDecision(r.Decision) {
					v.add(pat, "agent %q permission %q match %q: unknown decision %q (want one of %s)", name, tool, r.Match, r.Decision, DecisionNames())
				}
			}
		}

		// An agent that names no profile takes the default, which is what
		// ResolveProfile already does for it at every call site — the
		// fallback there is not conditional on this check passing.
		//
		// Said no profile, rather than said one that is not there. A typo
		// is a name, and a name that resolves to nothing stays a refusal;
		// this is the agent that only carried a prompt, which is most of
		// them in an opencode file. Refusing those meant an ordinary
		// opencode repository could not be read at all, with a message
		// about an empty profile name nobody had written.
		if agent.Profile == "" {
			if c.DefaultProfile == "" {
				v.add(at, "agent %q names no profile and there is no default_profile to fall back to", name)
			}
			continue
		}
		if _, ok := c.Profiles[agent.Profile]; !ok {
			v.add(joinPath(at, "profile"), "agent %q references unknown profile %q%s", name, agent.Profile, opencodeProfileHint(agent.Profile))
		}
	}

	for _, event := range sortedKeys(c.Hooks) {
		if !hooks.KnownEvents[event] {
			v.add(joinPath("hooks", event), "hooks: unknown event %q (want one of %s)", event, strings.Join(hooks.AllEvents, ", "))
		}
	}

	// Policed the way hook events are above. An unknown decision used to
	// fall through the registry's switch to execution, so a typo'd
	// prohibition ("denied") silently allowed; failing at load says so
	// where it can still be fixed.
	//
	// Permission keys fall into three distinct categories:
	//
	// 1. Enforced localcode tools, alias keys, "*", and "mcp__*" patterns:
	//    tools localcode can actually execute, either directly or mapped
	//    through the alias table (e.g. "read" -> read_file, "edit" -> edit,
	//    write_file). Rules for these are resolved on tool calls.
	//
	// 2. Known opencode tools localcode does not have (IgnoredOpencodeTools):
	//    tools like webfetch or doom_loop from opencode. A rule for a tool
	//    that does not exist and cannot be invoked is vacuous: it cannot
	//    grant or leak permissions. Rejecting them would prevent valid
	//    opencode configurations from loading for no security benefit, so
	//    we accept them at load time and ignore them during resolution.
	//
	// 3. Unknown keys (e.g. typos like "bashh" or "editt"):
	//    a typo in a security rule (like denying "bashh" instead of "bash")
	//    fails open if ignored silently. Refusing unknown keys with a clear
	//    message listing what is accepted catches misconfigurations at startup.
	//
	// These are three categories rather than two because collapsing (2) into
	// (3) would break compatibility with real opencode.json configs, while
	// collapsing (2) into (1) would suggest localcode enforces tools it does
	// not have.
	for _, tool := range sortedKeys(c.Permissions) {
		tp := c.Permissions[tool]
		at := joinPath("permission", tool)
		if !ValidPermissionKey(tool) {
			v.add(at, "permission %q: unknown tool (want one of %s)", tool, AcceptedPermissionKeys())
		}
		if tp.Flat != "" && !ValidDecision(tp.Flat) {
			v.add(at, "permission %q: unknown decision %q (want one of %s)", tool, tp.Flat, DecisionNames())
		}
		for _, r := range tp.Rules {
			if !ValidDecision(r.Decision) {
				v.add(at, "permission %q match %q: unknown decision %q (want one of %s)", tool, r.Match, r.Decision, DecisionNames())
			}
		}
	}

	for _, name := range sortedKeys(c.MCPServers) {
		if err := c.MCPServers[name].Validate(); err != nil {
			v.add(joinPath("mcp_servers", name), "mcp_servers %q: %v", name, err)
		}
	}

	// An auto_delegate block with no agent delegates nothing, and is what
	// the settings panel writes for "(no agent chosen)" and what
	// "/auto-delegate on" writes into a file with no block. Refusing it
	// here made that one choice in the panel stop the next start.
	if c.AutoDelegate != nil && c.AutoDelegate.Agent != "" {
		if _, ok := c.Agents[c.AutoDelegate.Agent]; !ok {
			v.add("auto_delegate.agent", "auto_delegate references unknown agent %q", c.AutoDelegate.Agent)
		}
	}

	return v.err()
}

// instructionsProblem says why an instructions entry may not be used, or
// "" when it may.
//
// It takes the entry and nothing else, and that is the point. This started
// as a check against a project directory the Config carried in an
// unexported field, which meant the same file validated differently
// depending on which loader had filled it in — LoadMerged set the project,
// Load set the config file's own directory, and a Config built in a test
// set neither and got the weaker of two rules. A rule about what a person
// may point at is not a rule that should have two readings.
//
// Every entry is relative to the project, so an absolute path is refused
// rather than resolved: it is either inside the project, in which case the
// relative spelling says the same thing, or outside it, which is the case
// this exists to refuse. An instruction file is text the model follows,
// and reading one from anywhere on the disk because a config said so is a
// decision nobody made.
func instructionsProblem(entry string) string {
	trimmed := strings.TrimSpace(entry)
	switch {
	case trimmed == "":
		return "is empty"
	case strings.HasPrefix(trimmed, "http://"), strings.HasPrefix(trimmed, "https://"):
		return "names a URL, and localcode does not fetch instructions over the network"
	case absolutePath(trimmed):
		return "is an absolute path; instructions are read relative to the project"
	case escapesUpward(trimmed):
		return "escapes the project directory"
	}
	return ""
}

// ResolveProfile returns the profile to use for a given agent/task type,
// falling back to DefaultProfile when the agent has no explicit mapping.
// If agentName is empty, DefaultAgent is resolved first.
func (c *Config) ResolveProfile(agentName string) (Profile, error) {
	if agentName == "" && c.DefaultAgent != "" {
		agentName = c.DefaultAgent
	}
	if agent, ok := c.Agents[agentName]; ok {
		if p, ok := c.Profiles[agent.Profile]; ok {
			return p, nil
		}
	}
	if c.DefaultProfile == "" {
		return Profile{}, fmt.Errorf("no profile for agent %q and no default_profile set", agentName)
	}
	return c.Profiles[c.DefaultProfile], nil
}

// DefaultSubagentDepth is the built-in delegation limit when subagent_depth
// is unset, preserving existing behavior where delegated agents can delegate.
const DefaultSubagentDepth = 3

// SubagentDepthLimit returns the effective maximum subagent delegation depth.
func (c *Config) SubagentDepthLimit() int {
	if c == nil || c.SubagentDepth == nil {
		return DefaultSubagentDepth
	}
	if *c.SubagentDepth < 0 {
		return 0
	}
	return *c.SubagentDepth
}

// ResolveProvider returns the provider config backing a profile.
func (c *Config) ResolveProvider(profile Profile) (ProviderConfig, error) {
	pc, ok := c.Providers[profile.Provider]
	if !ok {
		return ProviderConfig{}, fmt.Errorf("unknown provider %q", profile.Provider)
	}
	return pc, nil
}
