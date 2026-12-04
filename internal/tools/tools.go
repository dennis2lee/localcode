// Package tools implements the small set of built-in tools (file I/O, shell,
// search) the agent loop exposes to the model, plus a permission gate for
// side-effecting ones.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"localcode/internal/hooks"
	"localcode/internal/provider"
	"strings"
	"sync"
)

// CancelledResult is what a tool returns for work the person stopped.
//
// One sentence in one place. The agent loop writes it for a tool it
// never started, and a search writes it for one it abandoned part way,
// and a transcript that reads two different ways depending on where the
// stop landed is a transcript that invites the question.
func CancelledResult() Result {
	return Result{Content: "not run: the turn was cancelled", IsError: true}
}

// Result is what a tool execution produces; Content goes back to the model
// as a tool_result block.
type Result struct {
	Content string
	IsError bool
	// Refused marks a call that did not run because someone said no — a
	// deny rule, a blocking hook, or the person at the keyboard clicking
	// Deny. It is a different kind of failure from a command that ran and
	// failed, and the difference matters to anything deciding whether to
	// carry on: after a refusal, a model that stops has stopped for the
	// right reason.
	Refused bool
	// EndsTurn marks a tool whose call is the end of the work, so the
	// loop stops instead of asking the model what to do next.
	//
	// A few tools are terminal by definition: a debate reviewer that has
	// recorded its verdict has nothing left to say, and an orchestration
	// stage that has answered in its declared shape is done. Both used to
	// say so in the result text — "the debate ends here; nothing further
	// is needed from you" — which is a request, and a model that does not
	// take it calls the same tool again on the next iteration, and the
	// one after that. The turn loop has no other reason to stop, so the
	// session stayed busy and every message typed afterwards was injected
	// into the turn that would not end.
	//
	// Set by the tool rather than inferred from its name, because whether
	// a call is terminal can depend on the call: a verdict recorded with
	// no findings is not, and asks to be called again.
	EndsTurn bool
	// Sources names the material inside Content that came from
	// somewhere other than this tool, with the span of Content each one
	// occupies.
	//
	// It exists because "who wrote this result" cannot be answered from
	// the tool's name. Two of the delegation tools return a sub-agent's
	// own words and one returns a sentence localcode wrote saying the
	// work has started; classifying by tool name made that
	// acknowledgement a report from a child that had not said anything
	// yet. A tool that carries somebody else's material says so here,
	// and a tool that does not say so is answering for itself.
	//
	// Spans rather than copies, so a collection of four answers is
	// described by four spans of one string instead of four copies of
	// all four. That is also what makes a per-child hash cover that
	// child's words and nothing else.
	//
	// Free-form identities, interpreted by whoever recorded them. The
	// tools package does not know what a sub-agent is and does not need
	// to.
	Sources []ResultSource
	// Images go to the model after the tool results of the step that
	// produced them, as image blocks, the way a pasted image goes with
	// the message it was pasted into. A tool result itself carries only
	// text on one of the three wires (OpenAI's), so the images ride
	// beside the results rather than inside one. See view_image.go.
	Images []provider.Block
	// Snapshot is an image file this call saved that the transcript
	// shows under the call, for the person to see what the model saw.
	// The browser tool's captures. Recorded in the tool's end event, so it
	// is shown again after a restart.
	Snapshot string
	// Before is what a file held before this call replaced it, for the
	// clients to draw the change: write_file's input carries only the new
	// text. Nil when nothing was replaced, or the old text was too large
	// or not text (see beforeText in write.go). For the person only: it
	// is recorded in the tool's end event and never sent to the model,
	// whose result says what it needs to know.
	Before *string
}

// ResultSource is one contributor's material inside a Result's Content:
// who it came from, and where in Content it is. From and To are byte
// offsets, half-open, as a slice expression takes them.
type ResultSource struct {
	ID   string
	From int
	To   int
}

// Tool is one callable capability exposed to the model.
type Tool interface {
	Name() string
	Description() string
	InputSchema() json.RawMessage
	// RequiresPermission reports whether this call needs interactive
	// approval before running (e.g. writing a file, running a shell
	// command). input is provided so permission text can describe exactly
	// what's about to happen.
	RequiresPermission(input json.RawMessage) bool
	Execute(ctx context.Context, input json.RawMessage) Result
}

// Contextual is implemented by a tool whose description or input schema
// depends on the turn it is being offered to, rather than being the same
// for the life of the process.
//
// The delegation tools are the case this exists for. Their schema carries
// an enum of the agents that may be delegated to, and that roster depends
// on whether Smart Agent was on when the turn was admitted. Rendering it
// from the live setting instead let a turn advertise one roster to the
// model and accept a different one at execution: the switch flipped
// mid-turn, the next round's schema lost six names the running turn would
// still have honoured, and the tool-schema half of the cached prefix
// changed underneath a turn that was marking it as stable.
//
// A tool that does not implement this is asked through Description and
// InputSchema as before, which is nearly all of them.
type Contextual interface {
	DescriptionFor(ctx context.Context) string
	InputSchemaFor(ctx context.Context) json.RawMessage
}

// PermissionFunc is asked to approve a side-effecting tool call before it
// runs.
type PermissionFunc func(ctx context.Context, ask Ask) (bool, error)

// RefusedError is a refusal that carries its own explanation.
//
// An ordinary false from a PermissionFunc means somebody said no, and
// "denied by user" is the right thing to tell the model. A turn nobody is
// watching can also be refused because nobody answered, and reporting
// that as a denial would tell the model something untrue about what
// happened. So the reason travels with the refusal.
type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return e.Reason }

// Ask is one question put to the person at the keyboard.
type Ask struct {
	Tool string
	// Subject is the same pattern-matchable string PermissionSubject
	// exposes ("" if the tool has none), so an "always allow" decision
	// knows what pattern it is actually granting.
	Subject string
	// Description is human-readable ("run: rm -rf build/").
	Description string
	// Outside, Dir and Workspace are set only when the workspace boundary
	// is what raised this question, and they are what lets the prompt say
	// so. A question that cannot say why it is being asked is one people
	// answer without reading: "write_file /Users/me/other/x.go" looks
	// like every other write until something points out that it is not in
	// this project.
	//
	// Dir is what an "allow this directory" answer covers. See OutsideDir.
	Outside   OutsideClass
	Dir       string
	Workspace string
	// Once marks a question whose answer covers this one use only: no
	// "for this session", no "always". For a decision about the state
	// of the workspace now, which an answer given last week knows nothing
	// about. The broker enforces it whatever a client sends.
	Once bool
	// Ephemeral marks a question about something that ends with this
	// daemon, such as an app window connected to a conversation: "for
	// this session" is offered and "always" is not, and an answer for the
	// session is kept in memory only, not rebuilt from the log when the
	// daemon starts again, where the same words could name something
	// else. The broker enforces it whatever a client sends.
	Ephemeral bool
}

// Decision is a resolved permission outcome for one tool call — mirrors
// config.Decision (same underlying string values: "allow"/"ask"/"deny")
// without this package importing internal/config, so the two stay
// decoupled; Loop is what bridges them via Resolver.
type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionAsk   Decision = "ask"
	DecisionDeny  Decision = "deny"
)

// AllDecisions is this package's half of the roster config.Decision holds,
// in the same order. The two are joined by a bare string conversion at the
// wiring (see cmd/localcode, which hands the registry a resolver built from
// the config), so nothing in the type system says they still agree — a
// guard test there compares them, and the switch in Call fails closed for
// anything neither knows.
var AllDecisions = []Decision{
	DecisionAllow,
	DecisionAsk,
	DecisionDeny,
}

// DecisionNames renders AllDecisions for "want one of" error text.
func DecisionNames() string {
	names := make([]string, len(AllDecisions))
	for i, d := range AllDecisions {
		names[i] = string(d)
	}
	return strings.Join(names, ", ")
}

// PermissionResolver decides allow/ask/deny for a call to toolName given
// subject (see PermissionSubject) and the tool's own static default
// (staticRequiresPermission, from Tool.RequiresPermission). A Registry
// with no Resolver set falls back to exactly that static default (ask iff
// RequiresPermission, else allow) — today's pre-permission-config
// behavior.
//
// ctx is passed because a decision can depend on where the call is
// happening as well as what it is: the workspace this turn belongs to
// rides on the context (see workdir.go), and "is this path outside the
// project?" is not answerable without it.
type PermissionResolver func(ctx context.Context, q Query) Outcome

// Describer is implemented by a tool that can say what one call of it
// will do, in a sentence a person can answer.
//
// Without it a permission prompt reads "Schedule {\"when\":\"내일
// 아침에\",\"prompt\":\"...\"}" — the raw arguments, which is the
// model's reading of the request rather than what localcode is about to
// do with it. For anything whose arguments need interpreting before they
// mean something, that is a question nobody can answer properly.
type Describer interface {
	Describe(input json.RawMessage) string
}

// PermissionSubject is implemented by tools whose input has a natural
// pattern-matchable "subject" — a shell command for Bash, a file path for
// WriteFile/Edit — so permission rules can match against it (e.g. allow
// "git *" but ask for everything else). Tools that don't implement it
// only match a rule's "*" pattern.
type PermissionSubject interface {
	Subject(input json.RawMessage) string
}

// Registry holds the tools available to an agent loop and mediates
// permission checks around execution.
type Registry struct {
	// mu guards tools and order. Registration used to happen only at
	// startup, before anything could race it; "/reset-mcp" and
	// "/reset-skills" now swap tools while turns are running, and a
	// turn's SpecsFor iterating order during a swap is exactly the race
	// the map would lose.
	mu         sync.RWMutex
	tools      map[string]Tool
	order      []string
	permission PermissionFunc

	// Resolver, if set, is consulted before the static
	// Tool.RequiresPermission check — see PermissionResolver.
	Resolver PermissionResolver

	// Hooks, if set, runs pre_tool_use (can block the call outright,
	// before permission is even considered) and post_tool_use (fire-and-
	// forget, e.g. auto-formatting a file after an edit — its block
	// decision is a no-op since the tool has already run) around Call.
	Hooks hooks.Config

	// BeforeWrite, if set, is told the resolved path a file-editing tool
	// is about to change, just before it changes it. It is how "/rewind"
	// takes a copy of what was there.
	//
	// Here rather than inside write_file and edit because the path they
	// act on is the resolved one, and resolve is unexported: only code in
	// this package can produce the path the write actually lands on, and
	// a checkpoint of a different path is worse than none. Called after
	// the pre_tool_use hook and after the permission decision, so a call
	// that was blocked or denied leaves nothing behind to "restore".
	//
	// Two tool names, deliberately, and not a capability check: bash can
	// change a file too, and this must not appear to cover it. See the
	// limits in docs/USAGE.md, which are Claude Code's own.
	BeforeWrite func(ctx context.Context, tool, path string)

	// Files, if set, refuses write_file and edit on a file that changed
	// since the conversation last saw it, and is told what read_file
	// read and what a write left. See staleguard.go.
	Files FileGuard
}

// writeTools are the tools BeforeWrite is called for.
//
// A fixed set rather than an interface a tool can implement, because the
// point is the boundary: something that opts in later, quietly, would
// widen what "/rewind" claims to cover without anybody deciding to.
var writeTools = map[string]bool{"write_file": true, "edit": true}

func NewRegistry(permission PermissionFunc) *Registry {
	return &Registry{tools: map[string]Tool{}, permission: permission}
}

func (r *Registry) Register(t Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[t.Name()]; !exists {
		r.order = append(r.order, t.Name())
	}
	r.tools[t.Name()] = t
}

// Deregister removes a tool by name. A no-op for a name that is not
// registered, so a reload can hand it yesterday's list without checking.
//
// It exists for "/reset-mcp": a server removed from the configuration
// has to take its tools with it, or the model goes on being offered
// calls that can only fail.
func (r *Registry) Deregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[name]; !exists {
		return
	}
	delete(r.tools, name)
	for i, n := range r.order {
		if n == name {
			r.order = append(r.order[:i], r.order[i+1:]...)
			break
		}
	}
}

// Specs returns provider-facing tool specs in registration order, for
// inclusion in a ChatRequest.
func (r *Registry) Specs(ctx context.Context) []provider.Tool {
	return r.SpecsFor(ctx, nil)
}

// SpecsFor is like Specs but restricted to the named tools, preserving
// registration order. A nil/empty allowed list means no restriction (same
// as Specs). Unknown names are silently skipped — an agent config
// referencing a typo'd tool name just gets fewer tools, not a crash.
// ctx is the turn's, so a Contextual tool renders the same schema for
// every round of one turn.
// NamesFor is the names SpecsFor would advertise, in the same order.
//
// It exists so the prompt assembly can be told which tools the model
// will actually be offered without building the schemas twice. A nil
// allowlist means everything, which is why this cannot be answered by
// looking at the allowlist alone: nil reads as zero tools, and the
// request has all of them.
func (r *Registry) NamesFor(ctx context.Context, allowed []string) []string {
	specs := r.SpecsFor(ctx, allowed)
	out := make([]string, len(specs))
	for i, s := range specs {
		out[i] = s.Name
	}
	return out
}

func (r *Registry) SpecsFor(ctx context.Context, allowed []string) []provider.Tool {
	allowSet := toSet(allowed)
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]provider.Tool, 0, len(r.order))
	for _, name := range r.order {
		if allowSet != nil && !allowSet[name] {
			continue
		}
		t := r.tools[name]
		spec := provider.Tool{Name: t.Name()}
		if c, ok := t.(Contextual); ok {
			spec.Description = c.DescriptionFor(ctx)
			spec.InputSchema = c.InputSchemaFor(ctx)
		} else {
			spec.Description = t.Description()
			spec.InputSchema = t.InputSchema()
		}
		out = append(out, spec)
	}
	return out
}

// AllowedNames is the tools this call may actually reach, in registration
// order.
//
// NamesFor answers the same question by building every tool's description
// and schema and then throwing all but the name away, which is the right
// shape when the specs are wanted anyway and the wrong one here: this is
// called once per tool call, and a turn making ten of them would rebuild
// every schema ten times to look up a list of strings.
func (r *Registry) AllowedNames(allowed []string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.order))
	for _, name := range r.order {
		if IsAllowed(allowed, name) {
			out = append(out, name)
		}
	}
	return out
}

// Names lists every registered tool, in registration order.
//
// Used to turn "everything except these" into a concrete allowlist, which
// is the only shape the rest of the code understands: an agent's Tools
// field, the specs the model is shown, and the check in runTools are all
// allowlists, and a single subtractive case is not worth a second
// mechanism running beside them.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]string(nil), r.order...)
}

// Decide answers what a call to name would meet, before it is made.
//
// The same question Call asks the resolver, asked early. It exists for
// the turn that cannot answer a prompt at all — a scheduled run, a
// one-shot in a pipe — where offering a tool whose permission can only
// be refused costs the model a whole plan before it finds out. Debate
// was kept out of those turns by hiding it; this is how a tool whose
// answer depends on the rules rather than on the situation can be kept
// out too.
//
// Asked with no input, so it speaks for the tool rather than for one
// call. That is the right granularity here: what is being decided is
// whether to offer the tool at all.
func (r *Registry) Decide(ctx context.Context, name string) Decision {
	r.mu.RLock()
	t, ok := r.tools[name]
	resolver := r.Resolver
	r.mu.RUnlock()
	if !ok {
		return DecisionDeny
	}
	static := t.RequiresPermission(nil)
	if resolver == nil {
		if static {
			return DecisionAsk
		}
		return DecisionAllow
	}
	return resolver(ctx, Query{Tool: name, Static: static, Class: ClassOf(t)}).Decision
}

// IsAllowed reports whether name is permitted under an allowed list from
// an agent's Tools restriction. A nil/empty list means unrestricted.
func IsAllowed(allowed []string, name string) bool {
	if len(allowed) == 0 {
		return true
	}
	return toSet(allowed)[name]
}

func toSet(names []string) map[string]bool {
	if len(names) == 0 {
		return nil
	}
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	return set
}

// Call runs a tool by name, first resolving allow/ask/deny (via Resolver
// if set, else the tool's own static RequiresPermission default) and
// gating on the permission broker if the resolution is "ask". describe, if
// non-empty, overrides the default permission prompt text.
func (r *Registry) Call(ctx context.Context, name string, input json.RawMessage, describe string) Result {
	r.mu.RLock()
	t, ok := r.tools[name]
	r.mu.RUnlock()
	if !ok {
		return Result{Content: fmt.Sprintf("unknown tool %q", name), IsError: true}
	}

	if len(r.Hooks) > 0 {
		// The same directory the tool itself is about to resolve paths
		// against: a hook that checks or formats what a tool is doing has
		// to be looking at the same project the tool is.
		blocked, reason, _ := hooks.Run(ctx, r.Hooks, hooks.EventPreToolUse, WorkingDir(ctx), map[string]any{
			"tool_name":  name,
			"tool_input": json.RawMessage(input),
		})
		if blocked {
			return Result{Content: fmt.Sprintf("blocked by pre_tool_use hook: %s", reason), IsError: true, Refused: true}
		}
	}

	subject := ""
	if ps, ok := t.(PermissionSubject); ok {
		subject = ps.Subject(input)
	}

	if refusal := r.gate(ctx, name, t, input, subject, describe, false, false); refusal != nil {
		return *refusal
	}

	// After the permission question, which can wait minutes, so a write
	// waiting on a person holds nobody else's write to the same file.
	// Before the checkpoint, so a refused write leaves none.
	ctx = withFileGuard(ctx, r.Files)
	wrote := false
	if r.Files != nil && writeTools[name] && subject != "" {
		release, refusal := r.Files.Hold(ctx, resolve(ctx, subject))
		if refusal != "" {
			return Result{Content: refusal, IsError: true}
		}
		// Deferred, so it runs after the post_tool_use hooks below: what
		// a formatter makes of the write is what is recorded as seen.
		defer func() { release(wrote) }()
	}

	// The last moment at which the file is still as it was. Everything
	// that could have stopped this call — the hook, a deny rule, an
	// unanswered permission question — is above.
	if r.BeforeWrite != nil && writeTools[name] && subject != "" {
		r.BeforeWrite(ctx, name, resolve(ctx, subject))
	}

	result := t.Execute(ctx, input)
	wrote = !result.IsError

	if len(r.Hooks) > 0 {
		// post_tool_use is fire-and-forget: the tool has already run, so
		// there's nothing left to block — a "block" decision here is
		// simply ignored. This is the hook point for side effects like
		// auto-formatting a file right after an edit.
		hooks.Run(ctx, r.Hooks, hooks.EventPostToolUse, WorkingDir(ctx), map[string]any{
			"tool_name":   name,
			"tool_input":  json.RawMessage(input),
			"tool_output": result.Content,
			"is_error":    result.IsError,
		})
	}

	return result
}

// gate is the permission half of Call: allow, deny or ask, for one call of
// t with input. Nil means go ahead; otherwise the result is the refusal to
// return in place of running the tool.
func (r *Registry) gate(ctx context.Context, name string, t Tool, input json.RawMessage, subject, describe string, once, ephemeral bool) *Result {
	outcome := Outcome{Decision: DecisionAsk}
	if !t.RequiresPermission(input) {
		outcome.Decision = DecisionAllow
	}
	if r.Resolver != nil {
		outcome = r.Resolver(ctx, Query{
			Tool:    name,
			Subject: subject,
			Static:  t.RequiresPermission(input),
			// Asked of the tool, so a tool that touches paths cannot be
			// left out of the boundary by forgetting to list it here.
			Class: ClassOf(t),
		})
	}

	switch outcome.Decision {
	case DecisionDeny:
		return &Result{Content: fmt.Sprintf("tool %q is denied by permission policy", name), IsError: true, Refused: true}

	case DecisionAsk:
		if r.permission == nil {
			return &Result{Content: fmt.Sprintf("tool %q requires permission but no permission handler is configured", name), IsError: true}
		}
		if describe == "" {
			if d, ok := t.(Describer); ok {
				describe = d.Describe(input)
			} else {
				describe = fmt.Sprintf("%s %s", name, string(input))
			}
		}
		if outcome.Reason != "" {
			describe += "\n" + outcome.Reason
		}
		allowed, err := r.permission(ctx, Ask{
			Tool:        name,
			Subject:     subject,
			Description: describe,
			Outside:     outcome.Outside,
			Dir:         outcome.Dir,
			Workspace:   outcome.Workspace,
			Once:        once || outcome.GitDir,
			Ephemeral:   ephemeral,
		})
		var refused *RefusedError
		if errors.As(err, &refused) {
			// A refusal that knows why it happened. Marked Refused like
			// any other, so the carry-on nudge treats it as a stop
			// rather than as work still to do.
			return &Result{Content: refused.Reason, IsError: true, Refused: true}
		}
		if err != nil {
			return &Result{Content: fmt.Sprintf("permission check failed: %v", err), IsError: true}
		}
		if !allowed {
			return &Result{Content: "denied by user", IsError: true, Refused: true}
		}
	case DecisionAllow:
		// Proceeds to execution.
	default:
		// Fail closed: a decision nobody taught the registry (a typo'd
		// rule that survived load and API validation, e.g. "denied")
		// refuses rather than falling through to execution. Deny rather
		// than ask, because ask is downgraded to allow by
		// skip_permissions, which would reopen the hole.
		return &Result{Content: fmt.Sprintf("tool %q has unknown permission decision %q (want one of %s)", name, outcome.Decision, DecisionNames()), IsError: true, Refused: true}
	}
	return nil
}

// Permit asks the permission question for one use of the named tool that
// the registry will not execute itself: the same rules, the same prompt,
// the same session and always approvals, with subject naming exactly what
// is being approved and describe the question shown. It returns whether to
// go ahead and, when not, why.
//
// For work started by a person rather than by a model's tool call, which
// still spends what the tool would: a saved workflow from a project file
// runs the same plan the Orchestrate tool would, and the question it asks
// has to be the one a rule or an earlier "always" already answers.
func (r *Registry) Permit(ctx context.Context, name, subject, describe string) (bool, string) {
	return r.permit(ctx, name, subject, describe, false)
}

// PermitEachTime is Permit for a question that is asked every time: its
// answer covers this use and no other (see Ask.Once). A rule in config
// still answers it, because a rule is the person deciding in advance.
func (r *Registry) PermitEachTime(ctx context.Context, name, subject, describe string) (bool, string) {
	return r.permit(ctx, name, subject, describe, true)
}

func (r *Registry) permit(ctx context.Context, name, subject, describe string, once bool) (bool, string) {
	r.mu.RLock()
	t, ok := r.tools[name]
	r.mu.RUnlock()
	if !ok {
		return false, fmt.Sprintf("unknown tool %q", name)
	}
	if refusal := r.gate(ctx, name, t, nil, subject, describe, once, false); refusal != nil {
		return false, refusal.Content
	}
	return true, ""
}

// PermitNamed asks the permission question under name, a rule name that
// need not be a registered tool: the ssh tool asks about connecting
// ("ssh_connect") and typing ("ssh_input") under names of their own, and
// about its remote commands ("ssh") with the command as the subject. The
// question is asked as a tool that requires permission does: a rule, a
// session or always approval, or the person answers it. once asks it for
// this use only (see Ask.Once).
func (r *Registry) PermitNamed(ctx context.Context, name, subject, describe string, once bool) (bool, string) {
	if refusal := r.gate(ctx, name, askOnly{name}, nil, subject, describe, once, false); refusal != nil {
		return false, refusal.Content
	}
	return true, ""
}

// PermitEphemeral is PermitNamed for a question about something that
// ends with this daemon (see Ask.Ephemeral): an answer for the session
// lasts while the daemon runs, and "always" is not offered.
func (r *Registry) PermitEphemeral(ctx context.Context, name, subject, describe string) (bool, string) {
	if refusal := r.gate(ctx, name, askOnly{name}, nil, subject, describe, false, true); refusal != nil {
		return false, refusal.Content
	}
	return true, ""
}

// askOnly stands for a question PermitNamed asks: it requires permission
// and runs nothing.
type askOnly struct{ name string }

func (a askOnly) Name() string                                  { return a.name }
func (askOnly) Description() string                             { return "" }
func (askOnly) InputSchema() json.RawMessage                    { return nil }
func (askOnly) RequiresPermission(json.RawMessage) bool         { return true }
func (askOnly) Execute(context.Context, json.RawMessage) Result { return Result{IsError: true} }

func schema(properties string, required ...string) json.RawMessage {
	req, _ := json.Marshal(required)
	return json.RawMessage(fmt.Sprintf(`{"type":"object","properties":%s,"required":%s}`, properties, req))
}
