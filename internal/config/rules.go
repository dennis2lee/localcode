package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Decision is a resolved permission outcome for one tool call: run it
// without asking, ask the user, or refuse outright. Values match
// opencode's own "permission" vocabulary.
type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionAsk   Decision = "ask"
	DecisionDeny  Decision = "deny"
)

// AllDecisions lists every valid Decision, in definition order. Error
// messages derive from it rather than restating the roster, so adding a
// fourth decision without teaching the validator is a drift a test catches
// rather than a hole nobody notices. See the hooks package's AllEvents,
// which exists for the same reason.
var AllDecisions = []Decision{
	DecisionAllow,
	DecisionAsk,
	DecisionDeny,
}

// DecisionNames renders AllDecisions for "want one of" error text, so the
// message and the roster cannot drift apart.
func DecisionNames() string {
	names := make([]string, len(AllDecisions))
	for i, d := range AllDecisions {
		names[i] = string(d)
	}
	return strings.Join(names, ", ")
}

// ValidDecision reports whether d is one of the three known decisions.
// Matching is exact: a near-miss ("denied"), a case difference ("DENY")
// or padding ("deny ") is not a decision, it is a typo, and silently
// folding it into a valid one would rewrite a prohibition the user wrote
// into whatever the fold happened to pick.
func ValidDecision(d Decision) bool {
	// Derived from AllDecisions rather than restating the three values,
	// so the roster and the predicate cannot drift apart: teaching a new
	// decision to one teaches it to the other.
	for _, known := range AllDecisions {
		if d == known {
			return true
		}
	}
	return false
}

// PermissionRule pattern-matches a call's "subject" (a bash command, a
// file path — whatever a tool exposes as pattern-matchable; see
// tools.PermissionSubject) against Match using localcode's globMatch.
// Note that Match is NOT an opencode-style or standard doublestar glob:
// here, "*" matches any run of characters INCLUDING the path separator "/",
// while "?" matches exactly one character. Localcode's secret guard
// (secretPatterns) strictly depends on "*" crossing path separators (e.g.,
// "*.env" catching "config/.env", "*.ssh/*" catching nested ssh keys);
// changing this to doublestar semantics would disable shipped secret guards.
type PermissionRule struct {
	Match    string   `json:"match"`
	Decision Decision `json:"decision"`
	// Literal compares the subject by equality instead of as a glob.
	Literal bool `json:"literal,omitempty"`
}

// ToolPermission is the value of one entry in Config.Permissions. Its JSON
// form can be a bare decision string (applies to every call of that tool),
// an array of PermissionRule matched in array order with last match winning,
// or an opencode-style object of pattern:decision rules (e.g.
// {"src/*.go": "allow", "*": "deny"}).
type ToolPermission struct {
	Flat  Decision
	Rules []PermissionRule
}

// decodePatternObject walks raw JSON bytes of an object-of-patterns using
// json.Decoder to preserve source file order rather than decoding into a
// Go map (which randomizes key order). OpenCode's own documentation establishes
// that pattern rules are evaluated with last-matching-rule-winning precedence,
// matching localcode's array semantics; preserving file order therefore maintains
// exact semantic equivalence.
func decodePatternObject(data []byte) ([]PermissionRule, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil, fmt.Errorf("expected '{'")
	}
	var rules []PermissionRule
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		pattern, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("expected string pattern key")
		}
		var decision string
		if err := dec.Decode(&decision); err != nil {
			return nil, err
		}
		rules = append(rules, PermissionRule{
			Match:    pattern,
			Decision: Decision(decision),
		})
	}
	tok, err = dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok = tok.(json.Delim)
	if !ok || delim != '}' {
		return nil, fmt.Errorf("expected '}'")
	}
	if dec.More() {
		return nil, fmt.Errorf("unexpected trailing data")
	}
	return rules, nil
}

func (t *ToolPermission) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		t.Flat = Decision(s)
		return nil
	}
	var rules []PermissionRule
	if err := json.Unmarshal(data, &rules); err == nil {
		t.Rules = rules
		return nil
	}
	if objRules, err := decodePatternObject(data); err == nil {
		t.Rules = objRules
		return nil
	}
	return fmt.Errorf("permission rule must be a decision string or an array of {\"match\",\"decision\"}: invalid permission %s", string(data))
}

// Permissions is the named map type for Config.Permissions. It accepts
// either a full object mapping tool names (or aliases, "*", or "mcp__*" glob)
// to ToolPermission, or a bare decision string ("ask", "allow", "deny") which
// localcode expands into a single "*" fallback entry. Any other shape errors.
type Permissions map[string]ToolPermission

func (p *Permissions) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*p = Permissions{
			"*": ToolPermission{Flat: Decision(s)},
		}
		return nil
	}
	var m map[string]ToolPermission
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("permission must be a decision string or an object of tool rules: %w", err)
	}
	*p = Permissions(m)
	return nil
}

// MarshalJSON writes a ToolPermission back in whichever of its two shapes
// it holds, so round-tripping config.json through AddPermissionRuleToFile
// doesn't rewrite a plain "allow" string as a one-element array.
func (t ToolPermission) MarshalJSON() ([]byte, error) {
	if t.Flat != "" {
		return json.Marshal(string(t.Flat))
	}
	return json.Marshal(t.Rules)
}

// resolve returns the decision this ToolPermission implies for subject,
// and whether it had an opinion at all (false if it's an empty rule list
// that never matched, or a zero-value ToolPermission).
func (t ToolPermission) resolve(subject string) (Decision, bool) {
	return t.resolveFor(subject, subject)
}

// resolveFor is resolve with the text a literal rule is compared with
// given apart from the text a glob is matched against. The two differ for
// a bash command, whose globs are tried on it as written and with its
// quoting removed; a literal rule is only ever the command as written.
// See shellSegmentKey.
func (t ToolPermission) resolveFor(subject, literal string) (Decision, bool) {
	if t.Flat != "" {
		return t.Flat, true
	}
	var last Decision
	matched := false
	for _, r := range t.Rules {
		if (r.Literal && r.Match == literal) || (!r.Literal && globMatch(r.Match, subject)) {
			last = r.Decision
			matched = true
		}
	}
	return last, matched
}

// foldsCase reports a tool whose rules match in any case (resolveCase):
// powershell, which finds New-Item as new-item; apps_input, whose
// program name is in lower case while a rule names it as the system
// shows it ("TextEdit *", "WINWORD.EXE *"); and rdp_connect and
// rdp_input, whose computer and user names Windows reads in any case.
func foldsCase(toolName string) bool {
	switch toolName {
	case PowerShellToolName, AppsInputToolName, RDPConnectToolName, RDPInputToolName:
		return true
	}
	return false
}

// resolveCase is resolveFor, or, when folded, resolveFor with a glob
// matched in any case. A literal rule still compares as written.
func (t ToolPermission) resolveCase(subject, literal string, folded bool) (Decision, bool) {
	if !folded {
		return t.resolveFor(subject, literal)
	}
	if t.Flat != "" {
		return t.Flat, true
	}
	var last Decision
	matched := false
	lower := strings.ToLower(subject)
	for _, r := range t.Rules {
		if (r.Literal && r.Match == literal) || (!r.Literal && globMatch(strings.ToLower(r.Match), lower)) {
			last = r.Decision
			matched = true
		}
	}
	return last, matched
}

// addRule appends rule to m[tool], first promoting a legacy flat decision
// to an explicit "*" rule, and refusing an exact duplicate so repeated
// approvals don't grow the list forever. Shared by the runtime
// (AddPermissionRuleRuntime) and file (AddPermissionRuleToFile) writers, so
// the two can never drift apart on what "add a rule" means.
func addRule(m map[string]ToolPermission, tool string, rule PermissionRule) {
	tp := m[tool]
	if tp.Flat != "" {
		tp.Rules = []PermissionRule{{Match: "*", Decision: tp.Flat}}
		tp.Flat = ""
	}
	for _, existing := range tp.Rules {
		if existing == rule {
			return // already covered, don't grow the file on every approval
		}
	}
	tp.Rules = append(tp.Rules, rule)
	m[tool] = tp
}

// removeRule removes every rule matching (Match, Decision), regardless of
// Literal: Web UI and daemon removal requests carry no literal flag. Removing
// an allow rule only makes localcode ask more. It drops the tool's key once
// its last rule is gone rather than leaving an empty array behind.
// Shared by the runtime
// (RemovePermissionRuleRuntime) and file (RemovePermissionRuleFromFile)
// writers.
func removeRule(m map[string]ToolPermission, tool string, rule PermissionRule) {
	tp, ok := m[tool]
	if !ok {
		return
	}
	if tp.Flat != "" {
		if tp.Flat == rule.Decision && rule.Match == "*" {
			delete(m, tool)
		}
		return
	}
	// A fresh slice rather than filtering tp.Rules in place: the in-place
	// filter (tp.Rules[:0]) aliases the caller's backing array, which for
	// the runtime path is the live config's — anything else holding that
	// slice (e.g. a snapshot taken before this call) would see it mutated
	// out from under it.
	kept := make([]PermissionRule, 0, len(tp.Rules))
	for _, existing := range tp.Rules {
		if existing.Match == rule.Match && existing.Decision == rule.Decision {
			continue
		}
		kept = append(kept, existing)
	}
	if len(kept) == 0 {
		delete(m, tool)
	} else {
		tp.Rules = kept
		m[tool] = tp
	}
}

// decodePermissions parses a "permission" block's individual per-tool keys
// out of the surrounding raw JSON object into typed ToolPermission values.
func decodePermissions(block map[string]json.RawMessage) (map[string]ToolPermission, error) {
	perms := map[string]ToolPermission{}
	for tool, raw := range block {
		var tp ToolPermission
		if err := json.Unmarshal(raw, &tp); err != nil {
			return nil, err
		}
		perms[tool] = tp
	}
	return perms, nil
}

// encodePermissions writes perms back into block, replacing its previous
// contents entirely (a removed tool must disappear, not just go unwritten).
func encodePermissions(block map[string]json.RawMessage, perms map[string]ToolPermission) error {
	for k := range block {
		delete(block, k)
	}
	for tool, tp := range perms {
		encoded, err := json.Marshal(tp)
		if err != nil {
			return fmt.Errorf("marshal permission for %q: %w", tool, err)
		}
		block[tool] = encoded
	}
	return nil
}

// RegisteredToolNames lists localcode's registered tool names exactly, so
// Validate can tell a permission rule for a tool from a typo.
//
// A copy, and it has to be one: the tools live in internal/tools and
// internal/agent, and both of those import this package, so reading the
// real registry from here is a cycle. What keeps a copy honest is a test
// in the one package that imports both — see
// cmd/localcode/release_permission_roster_test.go, which builds the
// daemon's registry and fails when a tool it registers is not a
// permission key this package accepts. Without that, adding a tool
// tomorrow makes a correct rule for it a startup error.
var RegisteredToolNames = []string{
	"bash",
	"check",
	"edit",
	"glob",
	"grep",
	"read_file",
	"view_image",
	"write_file",
	"Skill",
	"Task",
	"TaskBackground",
	"TaskCollect",
	"Schedule",
	"Orchestrate",
	"Answer",
	"session_read",
	"Command",
	"Verdict",
	"browser",
	"ssh",
	"powershell",
	"rdp",
	"apps",
	"Debate",
	"update_plan",
	"ask_user",
	"memory_save",
	"memory_read",
	"memory_search",
	"memory_forget",
}

// RuleOnlyKeys are permission keys that name no tool of their own: the
// ssh tool asks about connecting and about typing under these names, so
// a rule can be written for each apart from the rules for its commands,
// the rdp tool about connecting and about working in a desktop, and the
// apps tool about connecting and working in a window.
var RuleOnlyKeys = []string{SSHConnectToolName, SSHInputToolName, PowerShellInputToolName, RDPConnectToolName, RDPInputToolName, AppsInputToolName}

// IgnoredOpencodeTools lists opencode tools that localcode does not
// implement. A rule for one of these is vacuous in localcode because
// the tool cannot be called; accepting them allows an opencode.json
// configuration to load without error.
var IgnoredOpencodeTools = []string{
	"webfetch",
	"websearch",
	"todowrite",
	"question",
	"lsp",
	"doom_loop",
	"external_directory",
	"list",
}

// ToolAliases maps an opencode permission key to the localcode tool names
// it covers. Opencode groups permissions broadly (e.g. "edit" covers all
// file modifications, which in localcode are split between "edit" and
// "write_file").
var ToolAliases = map[string][]string{
	"edit": {"edit", "write_file"},
	// opencode's read opens images as well as text, which localcode
	// splits between read_file and view_image.
	"read":  {"read_file", "view_image"},
	"task":  {"Task", "TaskBackground", "TaskCollect"},
	"skill": {"Skill"},
	"bash":  {"bash"},
	"glob":  {"glob"},
	"grep":  {"grep"},
}

// ToolSwitchNames is the OTHER opencode vocabulary: the names in a "tools"
// block, mapped to the localcode tools each one is.
//
// Two tables because opencode has two vocabularies, which is a fact about
// opencode rather than a shortcut here. In a permission block "edit" is
// the file-modification permission and there is no "write" key at all; in
// a tools block "write" and "edit" are separate tools, and its own
// documentation switches both off together to make a review-only agent,
// with the comment "Disable file modification tools". Folding them into
// one table makes a tools block deny more than the file asked, and
// folding the other way makes a permission rule allow more.
//
// Beside ToolAliases so that the day they are made one by accident, the
// two paragraphs are in the same screen.
var ToolSwitchNames = map[string][]string{
	"write": {"write_file"},
	"edit":  {"edit"},
	// opencode's patch tool edits an existing file, which is localcode's
	// edit. Its older spelling is apply_patch.
	"patch":       {"edit"},
	"apply_patch": {"edit"},
	"read":        {"read_file", "view_image"},
	"task":        {"Task", "TaskBackground", "TaskCollect"},
	"skill":       {"Skill"},
	"bash":        {"bash"},
	"glob":        {"glob"},
	"grep":        {"grep"},
}

// ToolsSwitchedBy is the localcode tools an opencode tools-block name
// stands for. Sorted; the name itself when the table has no entry, since
// a name localcode already knows is its own.
func ToolsSwitchedBy(name string) []string {
	if covered, ok := ToolSwitchNames[strings.ToLower(name)]; ok {
		out := append([]string(nil), covered...)
		sort.Strings(out)
		return out
	}
	return []string{name}
}

// ToolsCoveredBy is the localcode tool names a permission key stands for:
// itself, plus whatever the opencode alias table adds. Sorted, so a
// message built from it reads the same every time.
//
// Exported because two places decide what an opencode name covers — a
// permission rule here, and a per-agent tool switch in internal/agent —
// and they were not allowed to be two tables. The second one was written
// by hand and disagreed: it read opencode's "edit" as localcode's edit
// alone, leaving write_file offered to an agent whose file had switched
// editing off. That is the same failure the alias table exists to
// prevent, one package over.
func ToolsCoveredBy(key string) []string {
	if covered, ok := ToolAliases[key]; ok {
		out := append([]string(nil), covered...)
		sort.Strings(out)
		return out
	}
	return []string{key}
}

// aliasesFor returns all opencode permission keys in ToolAliases that cover
// localcode's toolName.
func aliasesFor(toolName string) []string {
	var aliases []string
	for alias, tools := range ToolAliases {
		for _, t := range tools {
			if t == toolName {
				aliases = append(aliases, alias)
				break
			}
		}
	}
	return aliases
}

// stricterDecision returns the stricter of two decisions:
// deny > ask > allow.
func stricterDecision(a, b Decision) Decision {
	if a == DecisionDeny || b == DecisionDeny {
		return DecisionDeny
	}
	if a == DecisionAsk || b == DecisionAsk {
		return DecisionAsk
	}
	return DecisionAllow
}

// ValidPermissionKey reports whether name is an accepted permission key:
// a registered localcode tool name, an alias table key, "*", an "mcp__*"
// pattern, or a known-but-unimplemented opencode tool.
func ValidPermissionKey(name string) bool {
	if name == "*" || strings.HasPrefix(name, "mcp__") {
		return true
	}
	for _, tool := range RegisteredToolNames {
		if name == tool {
			return true
		}
	}
	for _, key := range RuleOnlyKeys {
		if name == key {
			return true
		}
	}
	if _, ok := ToolAliases[name]; ok {
		return true
	}
	for _, ignored := range IgnoredOpencodeTools {
		if name == ignored {
			return true
		}
	}
	return false
}

// AcceptedPermissionKeys returns a comma-separated list of all accepted
// permission keys for error messages.
func AcceptedPermissionKeys() string {
	seen := make(map[string]bool)
	var list []string
	for _, name := range RegisteredToolNames {
		if !seen[name] {
			seen[name] = true
			list = append(list, name)
		}
	}
	for _, name := range RuleOnlyKeys {
		if !seen[name] {
			seen[name] = true
			list = append(list, name)
		}
	}
	for name := range ToolAliases {
		if !seen[name] {
			seen[name] = true
			list = append(list, name)
		}
	}
	for _, name := range IgnoredOpencodeTools {
		if !seen[name] {
			seen[name] = true
			list = append(list, name)
		}
	}
	list = append(list, "*", "mcp__*")
	return strings.Join(list, ", ")
}

// BashToolName is the one tool whose subject is a shell command rather
// than a plain string, so its permission subject needs to be taken apart
// before matching. See ResolvePermission.
const BashToolName = "bash"

// The ssh tool's rule names. SSHToolName's subject is a command for the
// remote shell, resolved as a bash line is: segment by segment, with the
// same grants. SSHConnectToolName's is where a connection goes, and
// SSHInputToolName's is text or keys typed into whatever runs there.
const (
	SSHToolName        = "ssh"
	SSHConnectToolName = "ssh_connect"
	SSHInputToolName   = "ssh_input"
)

// The powershell tool's rule names. PowerShellToolName's subject is a
// command for a PowerShell on this computer. It is decided as a command
// for a shell that does not split lines as bash does: a deny rule found
// in any part of the line denies it, and an allow that splitting would
// decide is asked instead. PowerShellInputToolName's is text or keys
// typed into whatever runs there, asked every time as ssh_input is.
const (
	PowerShellToolName      = "powershell"
	PowerShellInputToolName = "powershell_input"
)

// The rdp tool's rule names. RDPConnectToolName's subject is where a
// connection goes, as "host:port" with "user@" before it when a user is
// named. RDPInputToolName's is the connection's "host:port": clicks,
// keys and text sent to a remote desktop are asked about by where they
// go, so an answer for the session covers working in that desktop. A
// deny rule for rdp_connect also keeps the model out of a connection the
// person opened to a host it names. Both match in any case (foldsCase):
// "*prod*" covers DB-PROD-1.
const (
	RDPToolName        = "rdp"
	RDPConnectToolName = "rdp_connect"
	RDPInputToolName   = "rdp_input"
)

// The apps tool's rule names. AppsInputToolName's subject is the
// window's image name in lower case, the action, and for type, set_value
// and key the text or keys: "notepad.exe connect", "msedge.exe click",
// "notepad.exe type hello". Its rules match in any case (foldsCase), so
// "TextEdit *" and "WINWORD.EXE *" cover them. A deny rule refuses the connect and every
// action, reads included; an allow rule skips the question; an ask rule
// asks every time. With no rule, the first action in a window asks, and
// an answer for the session covers that connection (subject "<image>
// window <app id>", with no "always", kept while the daemon runs); type
// and set_value ask every time with the text, and every action in File
// Explorer asks every time.
const (
	AppsToolName      = "apps"
	AppsInputToolName = "apps_input"
)

// IsShellTool reports a tool whose subject is a shell command line.
func IsShellTool(name string) bool {
	return name == BashToolName || name == SSHToolName || name == PowerShellToolName
}

// shellToolKey carries which shell tool a line is being resolved for, so
// the segment and deny-reach checks look up that tool's rules. Bash when
// absent.
type shellToolKey struct{}

func shellToolOf(ctx context.Context) string {
	if v, ok := ctx.Value(shellToolKey{}).(string); ok {
		return v
	}
	return BashToolName
}

// remoteShellKey carries whether the remote shell a line is for splits
// commands as a POSIX shell does (bash or zsh, as its integration said).
type remoteShellKey struct{}

// WithRemoteShell marks ctx as resolving a command for a remote shell
// that is POSIX or not. Without it a remote shell is taken as not, and an
// allow decided by splitting the line becomes ask.
func WithRemoteShell(ctx context.Context, posix bool) context.Context {
	return context.WithValue(ctx, remoteShellKey{}, posix)
}

// ResolvePermission decides whether a call to toolName is allowed
// automatically, must ask the user, or is denied outright. subject is
// whatever pattern-matchable string the tool exposes for this call (e.g.
// the bash command, or a file path) — "" if the tool has none. Precedence:
// an exact rule for toolName, then any opencode aliases covering toolName
// (strictest decision wins), then a "*" fallback rule, then Smart Agent's
// secretGuard, then builtinDefault, then staticRequiresPermission (the tool's
// own hardcoded default), preserving exactly today's behavior for anyone with
// no "permission" config at all.
//
// The bash tool is special-cased: its subject is a shell command, so one
// "subject" can actually be several commands glued together, and matching
// the raw string against a glob would let anything ride along behind an
// allowed prefix. See resolveShellCommand.
func (c *Config) ResolvePermission(toolName, subject string, staticRequiresPermission bool) Decision {
	return c.ResolvePermissionFor(context.Background(), toolName, subject, staticRequiresPermission)
}

// ResolvePermissionFor is ResolvePermission for a call that belongs to a
// unit of work. It is the same decision, taken against that work's pinned
// Smart Agent setting rather than against whatever the switch says at the
// moment the tool happens to run. See config.WithSmartAgent.
//
// Every tool call has a context, so this is the one the running agent
// uses. ResolvePermission remains for the callers that have no unit of
// work to speak of.
func (c *Config) ResolvePermissionFor(ctx context.Context, toolName, subject string, staticRequiresPermission bool) Decision {
	if toolName == BashToolName && subject != "" {
		return c.resolveShellCommand(ctx, subject, staticRequiresPermission)
	}
	if toolName == SSHToolName {
		if subject == "" {
			// The ssh tool's call itself: it asks inside, under this name
			// with the command, or under ssh_connect and ssh_input. Here
			// only a deny decides.
			if d := c.resolveOne(ctx, toolName, subject, false); d == DecisionDeny {
				return DecisionDeny
			}
			return DecisionAllow
		}
		posix, _ := ctx.Value(remoteShellKey{}).(bool)
		return c.resolveShellCommandUnder(context.WithValue(ctx, shellToolKey{}, SSHToolName), subject, staticRequiresPermission, posix)
	}
	if toolName == PowerShellToolName {
		if subject == "" {
			// As for ssh: the tool asks inside, and here only a deny
			// decides.
			if d := c.resolveOne(ctx, toolName, subject, false); d == DecisionDeny {
				return DecisionDeny
			}
			return DecisionAllow
		}
		// Never POSIX: PowerShell's ";", "|", "&&" and "&" are not bash's,
		// and its quoting is its own. A deny is also looked for where
		// PowerShell starts a command and bash does not (powershellPieces).
		pctx := context.WithValue(ctx, shellToolKey{}, PowerShellToolName)
		if c.powershellDenied(pctx, subject) {
			return DecisionDeny
		}
		return c.resolveShellCommandUnder(pctx, subject, staticRequiresPermission, false)
	}
	return c.resolveOne(ctx, toolName, subject, staticRequiresPermission)
}

func (c *Config) resolveOne(ctx context.Context, toolName, subject string, staticRequiresPermission bool) Decision {
	d := c.resolveOneStrict(ctx, toolName, subject, staticRequiresPermission)
	// skip_all (the asking conversation's, see WithSkipAll) downgrades
	// "ask" to "allow" but never touches "deny": a rule written
	// specifically to forbid something keeps forbidding it. Skipping
	// confirmations is a convenience; overriding an explicit prohibition
	// would be a different, much worse promise.
	if d == DecisionAsk && c.promptsSkipped(ctx) {
		return DecisionAllow
	}
	return d
}

// DeniedAnywhere reports whether a rule denies subject for toolName at the
// top level or in any agent's own permission block. It is the answer for
// something every agent shares, such as the one browser all conversations
// use, where a request cannot be told apart by the agent it acts for: what
// any rule denies stays denied, and an agent's allow does not lift a
// top-level deny there.
//
// Of an agent's block, only rules that name toolName count. A persona
// shut down with "*": "deny" keeps itself from the tool, which it is
// refused anyway; it does not close the shared thing for every agent.
func (c *Config) DeniedAnywhere(toolName, subject string) bool {
	c.permMu.RLock()
	denied := false
	for _, agentCfg := range c.Agents {
		tp, ok := agentCfg.Permission[toolName]
		if !ok {
			continue
		}
		if d, matched := tp.resolveCase(subject, subject, foldsCase(toolName)); matched && d == DecisionDeny {
			denied = true
			break
		}
	}
	c.permMu.RUnlock()
	return denied || c.ResolvePermission(toolName, subject, false) == DecisionDeny
}

// resolveRules resolves toolName and subject against a permissions map,
// following the exact precedence: an exact rule for toolName first, then
// for an MCP tool any "mcp__" glob key matching it (strictest decision
// wins), then any aliases covering toolName (strictest decision wins),
// then a "*" fallback rule. It reports whether any rule matched; if none did, the caller
// moves to the next precedence tier. literal is what a literal rule is
// compared with; see resolveFor.
func resolveRules(perms map[string]ToolPermission, toolName, subject, literal string) (Decision, bool) {
	if len(perms) == 0 {
		return "", false
	}
	// The tool's own name first, and it wins outright when it matches:
	// somebody who wrote "write_file" meant write_file, whatever an
	// opencode key covering it also says.
	if tp, ok := perms[toolName]; ok {
		if d, matched := tp.resolveCase(subject, literal, foldsCase(toolName)); matched {
			return d, true
		}
	}
	// Then an "mcp__" key with a glob in it, for an MCP tool it matches:
	// "mcp__github__*" covers one server's tools and "mcp__*" every MCP
	// tool. ValidPermissionKey has always accepted such keys and its error
	// text names "mcp__*", while this lookup took exact names only, so a
	// rule written that way was accepted and did nothing. Several matching
	// keys give the strictest decision, as aliases do.
	if strings.HasPrefix(toolName, "mcp__") {
		var (
			globDecision Decision
			hasGlobMatch bool
		)
		for key, tp := range perms {
			if key == toolName || !strings.HasPrefix(key, "mcp__") || !strings.ContainsAny(key, "*?") || !globMatch(key, toolName) {
				continue
			}
			if d, matched := tp.resolveFor(subject, literal); matched {
				if !hasGlobMatch {
					globDecision, hasGlobMatch = d, true
				} else {
					globDecision = stricterDecision(globDecision, d)
				}
			}
		}
		if hasGlobMatch {
			return globDecision, true
		}
	}
	var (
		aliasDecision Decision
		hasAliasMatch bool
	)
	for _, alias := range aliasesFor(toolName) {
		if atp, hasAlias := perms[alias]; hasAlias {
			if d, matched := atp.resolveFor(subject, literal); matched {
				if !hasAliasMatch {
					aliasDecision, hasAliasMatch = d, true
				} else {
					aliasDecision = stricterDecision(aliasDecision, d)
				}
			}
		}
	}
	if hasAliasMatch {
		return aliasDecision, true
	}
	// In any case for a tool whose own key is, as powershellNamedDeny
	// reads "*" for powershell.
	if fallback, hasFallback := perms["*"]; hasFallback {
		if d, matched := fallback.resolveCase(subject, literal, foldsCase(toolName)); matched {
			return d, true
		}
	}
	return "", false
}

func (c *Config) resolveOneStrict(ctx context.Context, toolName, subject string, staticRequiresPermission bool) Decision {
	c.permMu.RLock()
	defer c.permMu.RUnlock()

	literal := subject
	if segment, ok := ctx.Value(shellSegmentKey{}).(string); ok && toolName == shellToolOf(ctx) {
		literal = segment
	}

	// 1. The running agent's own rule, when it matches — including through
	// the alias table and "*".
	//
	// The agent's rule wins even over a global deny. That is opencode's
	// documented rule ("Agent permissions are merged with the global config,
	// and agent rules take precedence") and it is the only reading that makes
	// a restricted persona possible: a global deny with a per-agent allow
	// is how somebody gives one agent a key the others do not have.
	agentName := c.AgentFor(ctx)
	if agentName != "" && c.Agents != nil {
		if agentCfg, ok := c.Agents[agentName]; ok && len(agentCfg.Permission) > 0 {
			if d, matched := resolveRules(agentCfg.Permission, toolName, subject, literal); matched {
				return d
			}
		}
	}

	// 2. Then everything the top-level block does today, unchanged and in
	// its current definition order: exact tool match, aliases (strictest),
	// and "*" fallback.
	if d, matched := resolveRules(c.Permissions, toolName, subject, literal); matched {
		return d
	}

	// Smart Agent's shipped guards, after the user's own rules so any of
	// them can be turned off by writing a rule for the same tool, and
	// before the ordinary builtins because they are the stricter answer.
	if c.smartAgentForLocked(ctx) {
		if d, matched := secretGuard(toolName, subject); matched {
			return d
		}
	}
	if d, matched := builtinDefault(toolName, subject); matched {
		return d
	}
	if staticRequiresPermission {
		return DecisionAsk
	}
	return DecisionAllow
}

// builtinRules are shipped defaults that apply when nothing in the user's
// own "permission" config has an opinion. They exist so the common case
// works without configuration; any rule in config.json for the same tool
// takes precedence, so setting e.g. {"bash": [{"match":"*","decision":"ask"}]}
// turns them all back off.
//
// git is allowed outright because an agent that has to ask before every
// "git status" is unusable. That rests on two checks in
// resolveShellCommand. Matched against the raw command string, "git *"
// would also green-light "git status && rm -rf ~", so each segment is
// decided on its own. And git runs other programs on request (an alias
// starting with "!", core.fsmonitor, rebase --exec, submodule foreach), so
// a line that asks it to is asked whatever allowed it; see
// lineRunsGitCommand.
//
// What neither check sees is what git reads from the repository: a
// .git/config or a hook the model wrote runs on an ordinary "git status"
// or "git commit". docs/USAGE.md lists that and the rest of what is left.
var builtinRules = map[string][]PermissionRule{
	BashToolName: {
		{Match: "git", Decision: DecisionAllow},
		{Match: "git *", Decision: DecisionAllow},
	},
}

// secretPatterns are the paths an agent has no business reading or
// writing on its own.
//
// The threat is the ordinary one and it does not need a malicious model to
// happen: a summarised repository, a pasted stack trace, a "what is in
// this directory" that walks into ~/.aws. Once a credential is in a
// context it has been sent to a provider, and there is no taking it back.
//
// Deny rather than ask, because "may I read your SSH private key?" is a
// question with one right answer and asking it teaches people to click
// yes. Any rule in config.json for the same tool overrides these, which is
// how somebody who genuinely needs the agent to edit a .env says so.
//
// Matched against the path as the model wrote it, with "*" matching any
// run of characters including "/" — so "*.env" catches ".env",
// "config/.env" and "/home/u/app/.env" alike.
//
// Every pattern is written so that "*" can match nothing, which is the
// relative spelling. The list used to say "*/.npmrc", and "*" matching
// any run of characters still leaves the "/" a literal one must match:
// "/home/u/.npmrc" was denied and ".npmrc" in the workspace root was
// allowed. The path arrives as the model wrote it, and a model asked for
// a file in the directory it is working in writes the relative form, so
// the guarded spelling was the one that almost never arrived. Whoever
// wrote the list saw it for two entries — ".env" and ".netrc" are listed
// bare beside their prefixed forms — and the other seven were not.
var secretPatterns = []string{
	"*.env", "*.env.*", ".env", ".env.*",
	"*id_rsa*", "*id_ed25519*", "*id_ecdsa*", "*id_dsa*",
	"*.pem", "*.key", "*.p12", "*.pfx", "*.keystore",
	"*.ssh/*", "*.aws/credentials", "*.aws/config",
	"*.gnupg/*", "*.kube/config", "*.docker/config.json",
	"*credentials.json", "*.netrc", "*.htpasswd",
	"*.npmrc", "*.pypirc", "*service-account*.json",
}

// secretGuardedTools are the tools that take a path and can therefore be
// checked. bash is deliberately not one of them: a shell command is not a
// path, and pattern-matching "cat .env" out of an arbitrary command line
// is the kind of guard that catches the honest case and misses every other
// one. The shell is governed by its own rules, which is what
// resolveShellCommand is for.
var secretGuardedTools = map[string]bool{
	"read_file": true, "write_file": true, "edit": true, "view_image": true,
}

// secretGuard reports a shipped deny for a path that looks like a secret.
func secretGuard(toolName, subject string) (Decision, bool) {
	if subject == "" || !secretGuardedTools[toolName] {
		return "", false
	}
	lowered := strings.ToLower(subject)
	for _, pattern := range secretPatterns {
		if globMatch(pattern, lowered) {
			return DecisionDeny, true
		}
	}
	return "", false
}

func builtinDefault(toolName, subject string) (Decision, bool) {
	rules, ok := builtinRules[toolName]
	if !ok {
		return "", false
	}
	return ToolPermission{Rules: rules}.resolve(subject)
}

// PermissionRuleFor proposes the rule that "always allow" should write for
// one tool call. For bash it generalizes to the command's first word
// ("npm *" from "npm test"), because approving a shell command usually
// means approving that program rather than that exact argument list. Every
// other tool keeps the exact subject, since a file path approval that
// silently widened to a whole directory would be a nasty surprise.
//
// Callers show this pattern to the user before writing it, so the scope
// being granted is visible rather than inferred.
func PermissionRuleFor(toolName, subject string) PermissionRule {
	if subject == "" {
		return PermissionRule{Match: "*", Decision: DecisionAllow}
	}
	if IsShellTool(toolName) {
		fields := strings.Fields(subject)
		if len(fields) > 0 {
			if strings.ContainsAny(fields[0], "*?") {
				return literalPermissionRule(strings.TrimSpace(subject))
			}
			if len(fields) == 1 {
				return literalPermissionRule(fields[0])
			}
			// "CGO_ENABLED=0 go test" is go, run with a variable set.
			// "CGO_ENABLED=0 *" allowed every command run with it set,
			// rm included. (Found by review.)
			if tooWideToGeneralize(fields[0]) || isAssignment(fields[0]) {
				// The whole command, not the program plus a wildcard.
				// See tooWideToGeneralize.
				return literalPermissionRule(strings.TrimSpace(subject))
			}
			return PermissionRule{Match: fields[0] + " *", Decision: DecisionAllow}
		}
	}
	return literalPermissionRule(subject)
}

// isAssignment reports whether a command's first word sets a variable
// for it, as in NAME=value.
func isAssignment(word string) bool {
	name, _, ok := strings.Cut(word, "=")
	if !ok || name == "" {
		return false
	}
	for i, c := range name {
		if c != '_' && !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') && (i == 0 || !(c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

// literalPermissionRule preserves the subject and disables glob matching only
// when it contains wildcard characters.
func literalPermissionRule(subject string) PermissionRule {
	return PermissionRule{
		Match: subject, Decision: DecisionAllow,
		Literal: strings.ContainsAny(subject, "*?"),
	}
}

// tooWideToGeneralize names the programs for which "<program> *" is a
// worse rule than the person thinks they are approving.
//
// The default generalization is the useful one: somebody who approves
// "cargo test" means cargo, and "cargo *" saves them the next twenty
// prompts. It is wrong for two families.
//
// An interpreter takes its program as an argument, so "python3 *" and
// "sh *" are not permissions to run a command — they are permissions to
// run any code at all, written later, by a model reading a file it did
// not write. Codex's own escalation prompt bans exactly these as
// suggested prefixes for the same reason.
//
// A destructive command differs from its own neighbours in the argument
// rather than the program: "rm -rf build" and "rm -rf ~" are one rule
// apart under "rm *", and the person approving the first is not
// approving the second. Same for the privilege ones, where the argument
// is the entire question.
//
// For both, the persisted rule is the exact command. That keeps
// "always" available — a repeated "rm -rf build" still stops asking —
// while making the approval mean what it said.
func tooWideToGeneralize(program string) bool {
	return wideProgramNames[normalizeProgram(program)]
}

// normalizeProgram is the program as the table spells it: no directory, no
// case, and no executable extensions (.exe, .com, .bat, .cmd).
//
// The trim is the part that was missing. Without it "rm.exe -rf build"
// answered false and persisted "rm.exe *" — a wildcard grant for every
// rm on the machine, from an approval that named one command. Trimming
// covers cmd.exe and PowerShell executable extensions (.com, .bat, .cmd)
// as well so "format.com C:" normalizes to "format" and keeps its exact
// command. Lowercasing has to come first, the way internal/shell does it:
// "FORMAT.COM" trims to "format" only in that order.
func normalizeProgram(program string) string {
	base := strings.ToLower(baseName(program))
	for _, ext := range []string{".exe", ".com", ".bat", ".cmd"} {
		if strings.HasSuffix(base, ext) {
			return strings.TrimSuffix(base, ext)
		}
	}
	return base
}

// baseName is the program without its directory, so "/usr/bin/sudo" and
// "sudo" are the same answer.
func baseName(program string) string {
	if i := strings.LastIndexAny(program, `/\`); i >= 0 {
		return program[i+1:]
	}
	return program
}

var wideProgramNames = map[string]bool{
	// Interpreters and shells: the program is not the command.
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true,
	"fish": true, "csh": true, "tcsh": true,
	"python": true, "python2": true, "python3": true, "py": true,
	"perl": true, "ruby": true, "node": true, "deno": true, "bun": true,
	"php": true, "lua": true, "osascript": true,
	"powershell": true, "pwsh": true,
	"cmd": true, "wscript": true, "cscript": true,
	"eval": true, "exec": true, "xargs": true, "env": true,
	"start": true, "start-process": true, "saps": true, "call": true,
	"invoke-expression": true, "iex": true, "invoke-command": true, "icm": true,
	// Dot-sourcing runs what follows it: ". .\helper.ps1" granted as
	// ". *" covered ". New-Item marker".
	".": true, "source": true, "start-job": true, "sajb": true,
	"import-module": true, "ipmo": true,
	"wsl": true, "mshta": true, "rundll32": true, "regsvr32": true,
	"forfiles": true, "wmic": true, "schtasks": true, "msiexec": true,
	"invoke-item": true, "ii": true,
	// Privilege: the argument is the whole question.
	"sudo": true, "doas": true, "su": true, "runas": true,
	"reg": true, "sc": true, "net": true, "shutdown": true,
	"set-itemproperty": true, "sp": true, "new-itemproperty": true,
	"remove-itemproperty": true, "rp": true,
	"set-service": true, "stop-service": true, "spsv": true, "remove-service": true,
	"stop-computer": true, "restart-computer": true, "set-executionpolicy": true,
	"netsh": true, "bcdedit": true, "wevtutil": true,
	"set-mppreference": true, "add-mppreference": true, "remove-mppreference": true,
	"set-netfirewallprofile": true, "new-netfirewallrule": true,
	"set-netfirewallrule": true, "remove-netfirewallrule": true,
	"new-service": true, "start-service": true, "set-item": true,
	// Destructive: neighbours differ in the argument, not the program.
	"rm": true, "rmdir": true, "del": true, "erase": true, "rd": true,
	"remove-item": true, "ri": true, "robocopy": true,
	"dd": true, "shred": true, "truncate": true, "clear-content": true, "clc": true,
	"mkfs": true, "format": true, "diskpart": true, "cipher": true, "vssadmin": true,
	"chmod": true, "chown": true, "chgrp": true,
	"icacls": true, "takeown": true, "cacls": true, "attrib": true,
	"kill": true, "killall": true, "pkill": true,
	"taskkill": true, "stop-process": true, "spps": true,
}
