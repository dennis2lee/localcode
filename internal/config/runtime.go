package config

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file holds the mutex-guarded surface of Config that changes at
// runtime — a daemon settings endpoint flipping skip_permissions, adding or
// removing a permission rule, or repointing auto_delegate — as opposed to
// config.go's static DTO shape and load.go's read-from-disk path.

// PermissionsSkipped reports whether permission prompts are suppressed —
// false unless skip_permissions is explicitly true.
func (c *Config) PermissionsSkipped() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.SkipPermissions != nil && *c.SkipPermissions
}

// skipAllKey carries one permission decision's own skip_all answer.
type skipAllKey struct{}

// WithSkipAll gives the permission decisions made under ctx the skip_all
// answer of the conversation that asks: its own, its parent's, or the
// default. Without it a decision follows skip_permissions, the default.
//
// The skip downgrade is made here as well as after the workspace boundary
// (see tools.ComposeResolver), and here it read only the default: with
// skip_permissions true, a conversation that turned its own skip_all off
// was still allowed every tool prompt.
func WithSkipAll(ctx context.Context, on bool) context.Context {
	return context.WithValue(ctx, skipAllKey{}, on)
}

// promptsSkipped is the skip_all answer for one decision: the one ctx
// carries (WithSkipAll), or the default.
func (c *Config) promptsSkipped(ctx context.Context) bool {
	if on, ok := ctx.Value(skipAllKey{}).(bool); ok {
		return on
	}
	return c.PermissionsSkipped()
}

// ToolPermissionsSkipped, ReadOutsideAllowed and WriteOutsideAllowed are
// the daemon defaults for the other three switches — what a session that
// has not answered the question for itself follows. All three default to
// off, which for the two boundary ones means "ask".
func (c *Config) ToolPermissionsSkipped() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.SkipToolPermissions != nil && *c.SkipToolPermissions
}

func (c *Config) ReadOutsideAllowed() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.ReadOutsideWorkspace != nil && *c.ReadOutsideWorkspace
}

func (c *Config) WriteOutsideAllowed() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.WriteOutsideWorkspace != nil && *c.WriteOutsideWorkspace
}

// SetSkipPermissionsRuntime changes the live skip_permissions setting —
// the in-memory counterpart to SetSkipPermissionsInFile, which persists it.
func (c *Config) SetSkipPermissionsRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.SkipPermissions = &v
}

// AddPermissionRuleRuntime mirrors AddPermissionRuleToFile's rule-append
// logic against the in-memory config, so a rule just persisted to disk also
// takes effect immediately rather than only after a restart.
func (c *Config) AddPermissionRuleRuntime(toolName string, rule PermissionRule) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	if c.Permissions == nil {
		c.Permissions = map[string]ToolPermission{}
	}
	addRule(c.Permissions, toolName, rule)
}

// SetAgentsRuntime replaces the agent table under the permission lock.
// Rules are resolved under that lock from any goroutine, the browser's
// request guard among them, for every request a page makes. Nothing in the
// daemon changes the agents after startup; this is how a test changes an
// agent's rules while a browser is running without racing that guard.
// Other readers of the table (ResolveProfile) take no lock, so it is for
// a test with no turn running, not for the daemon.
func (c *Config) SetAgentsRuntime(agents map[string]AgentConfig) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.Agents = agents
}

// RemovePermissionRuleRuntime mirrors RemovePermissionRuleFromFile against
// the in-memory config.
func (c *Config) RemovePermissionRuleRuntime(toolName string, rule PermissionRule) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	removeRule(c.Permissions, toolName, rule)
}

// PermissionsSnapshot returns the current skip_permissions state and a copy
// of every configured rule, tool by tool, for a client to display (e.g. a
// settings panel). It does not include the built-in defaults (see
// builtinRules) since those aren't something a user wrote and can't be
// removed the same way.
func (c *Config) PermissionsSnapshot() (skip bool, rules map[string][]PermissionRule) {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	skip = c.SkipPermissions != nil && *c.SkipPermissions
	rules = map[string][]PermissionRule{}
	for tool, tp := range c.Permissions {
		if tp.Flat != "" {
			rules[tool] = []PermissionRule{{Match: "*", Decision: tp.Flat}}
			continue
		}
		cp := make([]PermissionRule, len(tp.Rules))
		copy(cp, tp.Rules)
		rules[tool] = cp
	}
	return skip, rules
}

// AutoDelegateSnapshot returns a copy of the auto_delegate block, or nil if
// there is none. A copy rather than the live pointer because the daemon's
// settings endpoint can rewrite the agent and patterns at runtime while a
// turn on another goroutine is deciding whether to delegate — the caller
// gets one coherent view instead of a half-updated one.
func (c *Config) AutoDelegateSnapshot() *AutoDelegateConfig {
	c.delegateMu.RLock()
	defer c.delegateMu.RUnlock()
	if c.AutoDelegate == nil {
		return nil
	}
	cp := *c.AutoDelegate
	cp.Match = append([]string(nil), c.AutoDelegate.Match...)
	return &cp
}

// SetAutoDelegateRuntime replaces which agent handles delegated prompts and
// which prompts qualify, taking effect on the very next turn. The in-memory
// counterpart to SetAutoDelegateTargetInFile, which persists it.
//
// It creates the block if there wasn't one, so a config that never mentioned
// auto_delegate can be configured entirely from a client.
func (c *Config) SetAutoDelegateRuntime(agent string, match []string) {
	c.delegateMu.Lock()
	defer c.delegateMu.Unlock()
	if c.AutoDelegate == nil {
		c.AutoDelegate = &AutoDelegateConfig{}
	}
	c.AutoDelegate.Agent = agent
	c.AutoDelegate.Match = append([]string(nil), match...)
}

// SmartAgentLive reports whether Smart Agent is on right now.
//
// The live view rather than the file's, because the switch is flipped at
// runtime and read from three places that cannot share a copy: the agent
// loop deciding what a turn looks like, the daemon answering a settings
// request, and permission resolution, which runs on a tool call's own
// goroutine while any of the others might be writing.
func (c *Config) SmartAgentLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.SmartAgent != nil && *c.SmartAgent
}

// SetSmartAgentRuntime changes the live Smart Agent setting. The in-memory
// counterpart to SetSmartAgentInFile, which persists it.
func (c *Config) SetSmartAgentRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.SmartAgent = &v
}

// BrowserLive reports whether the browser is on right now, read the same
// way and for the same reasons as SmartAgentLive.
func (c *Config) BrowserLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.Browser != nil && *c.Browser
}

// SetBrowserRuntime changes the live browser setting. The in-memory
// counterpart to SetBrowserInFile.
func (c *Config) SetBrowserRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.Browser = &v
}

// BrowserRestoreLive reports whether browser tabs are opened again after
// a restart. Unset is on.
func (c *Config) BrowserRestoreLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.BrowserRestore == nil || *c.BrowserRestore
}

// SetBrowserRestoreRuntime changes the live setting. The in-memory
// counterpart to SetBrowserRestoreInFile.
func (c *Config) SetBrowserRestoreRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.BrowserRestore = &v
}

// SSHLive reports whether SSH is on right now.
func (c *Config) SSHLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.SSH != nil && *c.SSH
}

// SetSSHRuntime changes the live SSH setting. The in-memory counterpart
// to SetSSHInFile.
func (c *Config) SetSSHRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.SSH = &v
}

// SSHRestoreLive reports whether SSH terminals are restored after a
// restart. Unset is on.
func (c *Config) SSHRestoreLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.SSHRestore == nil || *c.SSHRestore
}

// SetSSHRestoreRuntime changes the live setting. The in-memory
// counterpart to SetSSHRestoreInFile.
func (c *Config) SetSSHRestoreRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.SSHRestore = &v
}

// TranslateLive is the translate setting right now: the agent whose
// model translates ("" for the default agent) and the target language,
// English when none is set.
func (c *Config) TranslateLive() (agent, target string) {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	if c.Translate != nil {
		agent, target = c.Translate.Agent, strings.TrimSpace(c.Translate.Target)
	}
	// The language goes into the translation's instructions, so one the
	// settings could not have saved (a config.json written by hand, a
	// project's) is not used: the default is.
	if ValidTranslateTarget(target) != nil {
		target = DefaultTranslateTarget
	}
	return agent, target
}

// MaxTranslateTarget is the longest language name the translate setting
// takes, in characters.
const MaxTranslateTarget = 40

// ValidTranslateTarget checks a language name for the translate setting:
// not empty, at most MaxTranslateTarget characters, and one line of
// letters, marks, digits, punctuation, symbols and spaces. It goes into
// a model's instructions, so a line break of any kind (U+2028 and U+2029
// included) or another invisible character is refused.
func ValidTranslateTarget(s string) error {
	if s == "" {
		return errors.New("name the language to translate into")
	}
	if utf8.RuneCountInString(s) > MaxTranslateTarget {
		return errors.New("a language name is at most 40 characters")
	}
	for _, r := range s {
		if !unicode.IsGraphic(r) || (unicode.IsSpace(r) && r != ' ') {
			return errors.New("a language name is one line of text")
		}
	}
	return nil
}

// SetTranslateRuntime changes the live translate setting. The in-memory
// counterpart to SetTranslateInFile.
func (c *Config) SetTranslateRuntime(agent, target string) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.Translate = &TranslateConfig{Agent: agent, Target: target}
}

// RDPLive reports whether the remote desktop panel is on right now.
func (c *Config) RDPLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.RDP != nil && *c.RDP
}

// SetRDPRuntime changes the live remote desktop setting. The in-memory
// counterpart to SetRDPInFile.
func (c *Config) SetRDPRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.RDP = &v
}

// AppsLive reports whether apps on this computer are on right now.
func (c *Config) AppsLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.Apps != nil && *c.Apps
}

// SetAppsRuntime changes the live apps setting. The in-memory
// counterpart to SetAppsInFile.
func (c *Config) SetAppsRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.Apps = &v
}

// PowerShellLive reports whether the PowerShell panel is on right now.
func (c *Config) PowerShellLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.PowerShell != nil && *c.PowerShell
}

// SetPowerShellRuntime changes the live PowerShell setting. The in-memory
// counterpart to SetPowerShellInFile.
func (c *Config) SetPowerShellRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.PowerShell = &v
}

// OrchestrateLive reports whether the Orchestrate tool is on right now,
// read the same way and for the same reasons as SmartAgentLive.
func (c *Config) OrchestrateLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.Orchestrate != nil && *c.Orchestrate
}

// SetOrchestrateRuntime changes the live setting. The in-memory
// counterpart to SetOrchestrateInFile.
func (c *Config) SetOrchestrateRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.Orchestrate = &v
}

// MCPServersSnapshot returns a copy of the MCP server map, so a reader on
// one goroutine never shares the map "/reset-mcp" replaces on another. A
// copy rather than the live map because a Go map race is undefined
// behaviour rather than a stale read: sharing it would make a future
// reader a data race the moment it arrived.
func (c *Config) MCPServersSnapshot() map[string]MCPServerConfig {
	c.mcpMu.RLock()
	defer c.mcpMu.RUnlock()
	out := make(map[string]MCPServerConfig, len(c.MCPServers))
	for name, server := range c.MCPServers {
		out[name] = server
	}
	return out
}

// SetMCPServersRuntime replaces the live MCP server map after "/reset-mcp"
// re-reads the configuration from disk. The single write path, the way the
// other runtime setters are: every replacement goes through this lock, so
// no reader can ever observe a half-written map header. Copied on the way
// in, the way SetAutoDelegateRuntime copies its slice: the re-read config
// is discarded after the reset, and nothing else may hold the live map.
func (c *Config) SetMCPServersRuntime(servers map[string]MCPServerConfig) {
	c.mcpMu.Lock()
	defer c.mcpMu.Unlock()
	out := make(map[string]MCPServerConfig, len(servers))
	for name, server := range servers {
		out[name] = server
	}
	c.MCPServers = out
}

// ModelCommandNames is the built-in commands the model may run, each with
// its leading slash and normalised to carry exactly one.
//
// Normalised rather than validated, because the alternative is a config
// that loads and silently does nothing: somebody writing "compact" meant
// the command, and refusing the file over a slash would be pedantry with
// a cost. What is not normalised is the list itself — a name that is not
// a command is simply never matched, and the tool says what it does have.
func (c *Config) ModelCommandNames() []string {
	out := make([]string, 0, len(c.ModelCommands))
	for _, name := range c.ModelCommands {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		out = append(out, "/"+strings.TrimPrefix(name, "/"))
	}
	return out
}

// ModelInvocableLive reports whether the model may run commands right
// now, read the same way and for the same reasons as SmartAgentLive.
func (c *Config) ModelInvocableLive() bool {
	c.permMu.RLock()
	defer c.permMu.RUnlock()
	return c.ModelInvocable != nil && *c.ModelInvocable
}

// SetModelInvocableRuntime changes the live setting. The in-memory
// counterpart to SetModelInvocableInFile.
func (c *Config) SetModelInvocableRuntime(v bool) {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	c.ModelInvocable = &v
}
