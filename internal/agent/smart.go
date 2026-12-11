package agent

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"localcode/internal/config"
	"localcode/internal/smart"
	"localcode/internal/tools"
)

// Smart Agent, from the loop's side.
//
// internal/smart owns what the specialists are; this file owns when they
// exist. The distinction matters because the setting is live: someone can
// turn Smart Agent on in the middle of a session and the next turn has to
// see six new agents and two new tools, without the daemon restarting and
// without the config on disk being rewritten underneath a turn already in
// flight. So nothing is merged into Config at startup. The roster is
// derived per turn from a boolean, and turning the boolean off puts every
// one of them away again.

// SmartAgentEnabled reports whether Smart Agent is on — process-global,
// toggleable live via "/config smart_agent on|off" and from the settings
// panel.
// Held on Config rather than in Loop.settings beside the other live
// toggles, because permission resolution needs it too and runs with a
// *Config and no Loop in sight (see cmd/localcode/wire.go). One switch,
// one place, read under one lock.
func (l *Loop) SmartAgentEnabled() bool { return l.Config.SmartAgentLive() }

// smartOn is the setting this unit of work runs under: the value pinned
// when the turn or the delegation was admitted, and only failing back to
// the live switch for callers that have no turn behind them.
//
// Everything inside a turn goes through this rather than through
// SmartAgentEnabled, so a turn cannot be half enabled: the roster it
// resolved, the tools it was offered, the fallback chain it holds, the
// cache markers on its requests, the guards on its tool calls and the
// records in its trace are all one answer. See config.WithSmartAgent.
func (l *Loop) smartOn(ctx context.Context) bool { return l.Config.SmartAgentFor(ctx) }

// pinSmart pins the current setting to ctx if nothing has pinned it yet.
//
// "If nothing has" is the load-bearing half. A sub-agent's turn and a
// background task both arrive with their parent's snapshot already on the
// context, and re-reading the switch there is exactly the bug: work that
// was admitted as a read-only specialist would resolve again, minutes
// later, against a roster that no longer contains it.
//
// Three keys are set, not one, and they are set here and nowhere else,
// which is the whole reason there can be more than one of them. A second
// setter is how they would come apart.
//
//   - The config-side Smart Agent pin, read by the roster, the fallback
//     chain and the guards.
//   - The tools-side one, read by the agent-computer interface, which
//     exists separately only because internal/tools does not import
//     internal/config. A turn whose tools were advertised with paging and
//     windows must not execute them without.
//   - The orchestration pin, read by the Orchestrate tool and by every
//     stage inside a run. A thirty-minute run must not have the switch
//     move underneath it in the middle of a fanout.
func (l *Loop) pinSmart(ctx context.Context) context.Context {
	on, pinned := config.SmartAgentPinned(ctx)
	if !pinned {
		on = l.Config.SmartAgentLive()
		ctx = config.WithSmartAgent(ctx, on)
	}
	if _, pinned := config.OrchestratePinned(ctx); !pinned {
		ctx = config.WithOrchestrate(ctx, l.Config.OrchestrateLive())
	}
	return tools.WithSmartAgent(ctx, on)
}

// OrchestrateEnabled reports whether the Orchestrate tool is on, and
// SetOrchestrateEnabled changes it. Live, like Smart Agent, and pinned per
// turn by pinSmart above.
func (l *Loop) OrchestrateEnabled() bool     { return l.Config.OrchestrateLive() }
func (l *Loop) SetOrchestrateEnabled(v bool) { l.Config.SetOrchestrateRuntime(v) }

// SetSmartAgentEnabled changes the live Smart Agent setting. It takes
// effect on the next turn.
func (l *Loop) SetSmartAgentEnabled(v bool) { l.Config.SetSmartAgentRuntime(v) }

// orchestrating is the orchestration setting this unit of work runs
// under, pinned at admission the way smartOn is.
func (l *Loop) orchestrating(ctx context.Context) bool { return config.OrchestrateFor(ctx, l.Config) }

// specialists is the built-in roster as it stands right now: empty when
// orchestration is off, and never containing a name the user's own config
// already defines.
//
// Orchestration's, not Smart Agent's. Smart Agent is how one agent works:
// the prompts it is given, the tools it holds, what happens when its model
// will not answer. Handing work to other agents is orchestration, and it
// has its own switch. The roster used to come with Smart Agent, and with it
// a prompt telling the model it was "the orchestrator" of a team, so
// turning on a better way of working also turned on delegation that
// nobody had asked for.
func (l *Loop) specialists(ctx context.Context) map[string]config.AgentConfig {
	if !l.orchestrating(ctx) {
		return nil
	}
	return smart.Agents(l.Config)
}

// DelegatableAgents is every agent the Task tools may target: the user's
// own, plus the built-in specialists when orchestration is on.
//
// Exported because the Task tool asks for it on every call rather than
// being handed a snapshot at startup — that snapshot is exactly what
// would go stale the moment the setting is flipped, leaving the tool
// advertising an enum of agents that no longer exist.
// The context decides which answer it gives: inside a turn or a
// delegation that is the setting pinned when the work was admitted, and
// everywhere else the live one. A tool rendering its own description for a
// listing has no turn behind it and wants the live roster; the same tool
// validating a call has the caller's context and must use the roster that
// call was admitted under.
func (l *Loop) DelegatableAgents(ctx context.Context) map[string]config.AgentConfig {
	return l.delegatableAgents(ctx)
}

func (l *Loop) delegatableAgents(ctx context.Context) map[string]config.AgentConfig {
	smartOnes := l.specialists(ctx)
	if len(smartOnes) == 0 {
		return l.Config.Agents
	}
	out := make(map[string]config.AgentConfig, len(l.Config.Agents)+len(smartOnes))
	for name, a := range l.Config.Agents {
		out[name] = a
	}
	for name, a := range smartOnes {
		out[name] = a
	}
	return out
}

// agentConfig is the config for a named agent, user-defined first. A name
// that is neither returns the zero value, which is the no-op it has
// always been: no extra prompt, no tool restriction.
func (l *Loop) agentConfig(ctx context.Context, agentName string) config.AgentConfig {
	if a, ok := l.Config.Agents[agentName]; ok {
		return a
	}
	return l.specialists(ctx)[agentName]
}

// profileFor resolves the model profile a turn running as agentName uses.
//
// Config.ResolveProfile cannot answer for a built-in specialist: those
// are not in Config.Agents, so it would fall through to the default
// profile and every specialist would run on the session's own model —
// which is most of the cost of Smart Agent and none of the benefit.
// The profile's name comes back with it because a fallback chain is
// looked up by name (see fallback.go), and because the trace records
// which profile answered rather than only which model.
func (l *Loop) profileFor(ctx context.Context, sessionID, agentName string) (string, config.Profile, error) {
	// A model this conversation chose for this agent wins over the
	// agent's own. It is a whole profile rather than a model id, so the
	// provider, the ceiling and the window come with it — see
	// session.Session.Profiles — and the agent keeps its prompt, tools
	// and permissions, which is what separates choosing a model from
	// switching agent.
	//
	// Ahead of the Smart Agent branch below: a specialist is still an
	// agent, and somebody who said which model this conversation answers
	// on meant it for whoever is answering.
	if l.Store != nil && sessionID != "" {
		if name := l.Store.ProfileFor(sessionID, agentName); name != "" {
			if p, ok := l.Config.Profiles[name]; ok {
				return name, p, nil
			}
			// Named a profile the config no longer has: fall through to
			// the agent's own rather than failing the turn. A config
			// edited under a running conversation is ordinary.
		}
	}
	if _, mine := l.Config.Agents[agentName]; !mine {
		if sa, ok := l.specialists(ctx)[agentName]; ok {
			if p, ok := l.Config.Profiles[sa.Profile]; ok {
				return sa.Profile, p, nil
			}
		}
	}
	p, err := l.Config.ResolveProfile(agentName)
	return l.profileName(agentName), p, err
}

// profileName is the key in Config.Profiles that ResolveProfile would land
// on for an agent: the agent's own, or the default.
func (l *Loop) profileName(agentName string) string {
	if a, ok := l.Config.Agents[agentName]; ok {
		if _, ok := l.Config.Profiles[a.Profile]; ok {
			return a.Profile
		}
	}
	return l.Config.DefaultProfile
}

// toolsForTurn is the tool allowlist for this turn: the agent's own
// restriction if it has one, otherwise everything the registry holds
// minus the delegation tools that would be noise right now.
//
// Returning a concrete list rather than a "hide these" set keeps one
// mechanism instead of two — the specs the model is shown and the check
// in runTools both already speak allowlist, and both get this same slice,
// so a tool hidden from the model is also refused if it is called anyway.
// noToolOffered is an allowlist entry no tool is called, for a turn that
// is offered no tool at all: an empty allowlist is no restriction.
const noToolOffered = "(none)"

func (l *Loop) toolsForTurn(ctx context.Context, agentCfg config.AgentConfig) []string {
	// A debate reviewer's allowlist is not the agent's own. It reads and
	// it reports, whatever that agent is permitted to do when somebody
	// talks to it directly — a reviewer that can write is not reviewing,
	// it is a second author editing the same files from the other side.
	// See reviewerToolNames, which has already intersected this with the
	// agent's own restriction.
	if forced, reviewing := reviewerTools(ctx); reviewing {
		return forced
	}
	hidden := l.hiddenTools(ctx)
	if len(agentCfg.Tools) > 0 {
		// An agent's own list is its own, less what this turn hides from
		// everyone: the browser is offered by where the conversation is
		// shown, not by who runs it, and naming it does not put a desktop
		// window in front of anyone. Likewise ssh, session_read in a
		// sub-agent, delegation with orchestration off, and a question
		// nobody can answer. Naming one did not get round its reason.
		// (Found by review.)
		//
		// Except view_image: named for a model that cannot see, it is
		// offered and refuses, sends no image, and says how to turn
		// vision on. See TestAModelThatCannotSeeIsNotSentAnImage.
		out := make([]string, 0, len(agentCfg.Tools))
		for _, name := range agentCfg.Tools {
			if !hidden[name] || name == tools.ViewImageName {
				out = append(out, name)
			}
		}
		if len(out) == 0 {
			// Everything the agent named is hidden here. An empty list
			// means no restriction at all, so the agent would get every
			// tool there is; this one matches none.
			return []string{noToolOffered}
		}
		return out
	}
	if l.Tools == nil {
		return nil
	}
	names := l.Tools.Names()
	if len(agentCfg.ToolSwitches) > 0 {
		matchedSwitches := make(map[string]bool)
		disabled := make(map[string]bool)
		for _, name := range names {
			for sw, val := range agentCfg.ToolSwitches {
				if matchToolSwitch(sw, name) {
					matchedSwitches[sw] = true
					if !val {
						disabled[name] = true
					}
				}
			}
		}

		// A switch naming a tool that does not exist is not an error — it
		// is opencode's file naming opencode's tool — but it is worth
		// saying, because a person who switched something off is entitled
		// to know nothing was switched.
		//
		// Once each, not once a turn. This runs on every turn of every
		// session, and a line repeated on each of them is one people stop
		// reading, which is the same as not printing it.
		var unknown []string
		for sw := range agentCfg.ToolSwitches {
			if !matchedSwitches[sw] {
				unknown = append(unknown, sw)
			}
		}
		sort.Strings(unknown)
		agentName, _ := config.AgentPinned(ctx)
		for _, sw := range unknown {
			where := "agent." + sw
			if agentName != "" {
				where = "agent." + agentName + ".tools." + sw
			}
			if l.sayOnce(where) {
				fmt.Fprintf(os.Stderr, "config: %s names no tool localcode has, so nothing was switched off by it\n", where)
			}
		}

		out := make([]string, 0, len(names))
		for _, name := range names {
			if !hidden[name] && !disabled[name] {
				out = append(out, name)
			}
		}
		if len(out) == 0 {
			// Every tool switched off. An empty allowlist is no
			// restriction, which gave such an agent every tool there is.
			// (Found by review.)
			return []string{noToolOffered}
		}
		return out
	}

	if len(hidden) == 0 {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if !hidden[name] {
			out = append(out, name)
		}
	}
	return out
}

// matchToolSwitch checks whether switchName applies to registeredTool.
// In opencode, tool names match case-insensitively, and opencode's "write"
// matches localcode's "write_file", "read" matches "read_file", and "task"
// matches Task / TaskBackground / TaskCollect.
// sayOnce reports whether this is the first time the loop has been asked
// about key, so a line about a static fact of the configuration is
// printed once rather than on every turn that reads it.
func (l *Loop) sayOnce(key string) bool {
	l.saidMu.Lock()
	defer l.saidMu.Unlock()
	if l.said[key] {
		return false
	}
	if l.said == nil {
		l.said = map[string]bool{}
	}
	l.said[key] = true
	return true
}

// matchToolSwitch reports whether an opencode tool switch covers one of
// localcode's registered tools.
//
// Through config.ToolSwitchNames, which is the tools-block vocabulary —
// not the permission one, where "edit" means every file modification and
// there is no "write" at all. This used to be a third copy, written by
// hand here; it happened to agree, and nothing made it keep agreeing.
func matchToolSwitch(switchName, registeredTool string) bool {
	if strings.EqualFold(switchName, registeredTool) {
		return true
	}
	for _, covered := range config.ToolsSwitchedBy(switchName) {
		if covered == registeredTool {
			return true
		}
	}
	return false
}

// hiddenTools names the tools that should not be offered on this turn.
//
// The reasons hide different amounts. Among them:
//
//   - Orchestration off. Every delegation tool is hidden: handing work to
//     another agent is what that switch opts into, and nothing else
//     turns it on. See specialists.
//   - Nowhere to delegate. A config with one agent has no second role to
//     hand work to, so Task would be an expensive way for a model to call
//     itself. This is the pre-existing rule, which used to be enforced by
//     simply not registering the tool.
//   - Smart Agent off. The checklist and the mid-turn question are ways
//     of working, and the bundle is where ways of working live.
//   - Always, for the verdict. It belongs to one role in one situation:
//     the reviewer in a debate, which is given it explicitly. Offered to
//     anyone else it is a model handed a way to declare its own work
//     approved, which is the one thing a review must not be.
func (l *Loop) hiddenTools(ctx context.Context) map[string]bool {
	hidden := map[string]bool{verdictToolName: true}
	// A server this conversation has turned off. Read from the store
	// rather than pinned at turn start, for the reason the permission
	// switches are: it is a switch somebody flips between turns, and the
	// next request is where they expect it to land. See mcps.go.
	for name := range l.hiddenMCPTools(ctx) {
		hidden[name] = true
	}
	// A debate can only be started from a conversation somebody is having.
	// The tool would refuse anyway, and an offered tool that always refuses
	// is a call the model spends a turn discovering it cannot make.
	//
	// debateRefusal names three turns that are not a conversation somebody
	// is having, and only one of the three was being kept out of the
	// offering. Unattended is the omission that mattered: a scheduled run
	// and a one-shot in a pipe are both unattended, and both were handed a
	// tool that could only say no. The third — a delegated session — is
	// below, where the session is already being looked up.
	if inDebate(ctx) || Unattended(ctx) {
		hidden[debateToolName] = true
	}
	if !l.smartOn(ctx) {
		// A checklist is a way of working rather than a capability, and
		// the bundle is where ways of working live.
		hidden[updatePlanToolName] = true
		hidden[askUserToolName] = true
	}
	// Delegation is orchestration. With it off the model does the work
	// itself, whatever agents config.json declares. See specialists.
	if !l.orchestrating(ctx) {
		for _, name := range smart.DelegationTools {
			hidden[name] = true
		}
	}
	// A question needs somebody to answer it. A scheduled run and a
	// one-shot in a pipe have nobody at the keyboard, and a delegated
	// sub-agent has a model rather than a person: in all three the tool
	// could only block until the turn gave up.
	if Unattended(ctx) || l.Input == nil {
		hidden[askUserToolName] = true
	}
	// Orchestration asks for permission on every call, and a run is up to
	// 32 agent turns and half an hour. Unattended there is nobody to
	// answer the prompt, so the model builds a whole plan and discovers
	// at the last step that it cannot be started — which is the same
	// waste debate was hidden to avoid, arriving by a different route.
	//
	// Asked of the resolver rather than assumed, which is the part that
	// was missing: skip_all, skip_tools or an allow rule all authorize
	// the call, and a turn that has one of those can orchestrate
	// unattended perfectly well. Only a turn that would have to ask, with
	// nobody to ask, loses the tool.
	// Offered unattended only when it is already authorized: anything
	// else — a prompt nobody can answer, or a rule that denies — ends the
	// same way, with the plan built and the run refused.
	if Unattended(ctx) && l.Tools != nil && l.Tools.Decide(ctx, orchestrateToolName) != tools.DecisionAllow {
		hidden[orchestrateToolName] = true
	}
	// An image in the history of a model that cannot take one is a request
	// its server refuses, and every request after it. See view_image.go.
	if !viewsImages(ctx) {
		hidden[tools.ViewImageName] = true
	}
	// The browser is for a conversation somebody is watching in the GUI,
	// where the panel shows it and they can take it over. Off, or with no
	// GUI window on this conversation, the tool is not offered: a page the
	// model works in where nobody can see it is not what was asked for.
	if !l.browserTurnOffered(ctx) {
		hidden[BrowserToolName] = true
	}
	// SSH while it is on and the turn has somebody to answer a host key
	// or a password.
	if !l.sshOffered(ctx) {
		hidden[SSHToolName] = true
	}
	// PowerShell likewise, and only where there is one.
	if !l.powershellOffered(ctx) {
		hidden[PowerShellToolName] = true
	}
	// Remote desktops while a desktop window on Windows shows the
	// conversation, for the same reason as the browser, and with somebody
	// to answer Windows' questions, as for SSH. By the turn's start, as
	// for the browser: see rdpTurnOffered.
	if !l.rdpTurnOffered(ctx) {
		hidden[RDPToolName] = true
	}
	// Apps on this computer while a client on this computer shows the
	// conversation, for the same reason, and only in a turn somebody is
	// in: the person answers its questions and can hold it. By the
	// turn's start: see appsReach.
	if !l.appsTurnOffered(ctx) {
		hidden[AppsToolName] = true
	}
	// Answer belongs to one role in one situation: a stage that declared
	// what it returns, which is given it explicitly through the pinned
	// allowlist. Offered to anyone else it is a tool that can only refuse.
	hidden[answerToolName] = true
	// Reading another conversation belongs to the conversation a person
	// is in, not to work delegated out of one.
	//
	// This is what keeps a "#<name>" reference non-transitive. Resolution
	// already skips a delegated turn, so a model cannot reach another
	// conversation by writing the token into a sub-agent's prompt — but a
	// sub-agent holding session_read could call it by name and get there
	// anyway, which would make the resolution guard decorative. Both
	// halves have to hold for either to mean anything.
	if id, ok := SessionIDFromContext(ctx); ok && l.Store != nil {
		if sess, err := l.Store.Get(id); err == nil && sess.ParentID != "" {
			hidden[sessionReadToolName] = true
			// A sub-agent's "person" is the model that delegated to it,
			// which is not somebody who can answer a design question.
			hidden[askUserToolName] = true
			// The third of the three above: a sub-agent starting a debate
			// of its own is a tree of them nobody asked for, which
			// debateRefusal already turns down.
			hidden[debateToolName] = true
		}
	}
	// The Command tool needs both halves: the switch on, and something
	// opted in for it to run. Offered with an empty list it is a tool
	// whose enum has no members, which is a call that can only fail — and
	// offered with the switch off it would be a capability nobody turned
	// on. Hidden inside a command run as well, where the tool itself
	// refuses: an offered tool that always refuses is a turn spent
	// finding that out.
	if !l.Config.ModelInvocableLive() || inCommandRun(ctx) || len(l.modelCommands()) == 0 {
		hidden[commandToolName] = true
	}
	// Orchestrate is off unless its own switch is on, and never inside a
	// run: a plan that can run plans turns a ceiling into an exponent.
	if !config.OrchestrateFor(ctx, l.Config) || inOrchestration(ctx) {
		hidden[orchestrateToolName] = true
	}
	// And for a delegated turn whose roster is only the agents already
	// working on its task: every name it could pick would be refused.
	if roster := l.delegatableAgents(ctx); len(roster) < 2 || len(offeredAgents(ctx, roster)) == 0 {
		for _, name := range smart.DelegationTools {
			hidden[name] = true
		}
	}
	return hidden
}

// orchestrationFor returns the orchestration prompt for this turn, or ""
// when this turn is not an orchestrator.
//
// Three things disqualify a turn, and each is a real case rather than a
// precaution:
//
//   - It is running as one of the specialists. A sub-agent told to
//     decompose and delegate is the recursive-explosion problem, and it
//     is already denied the tools to do it; giving it the prompt as well
//     would just have it narrate an orchestration it cannot perform.
//   - It is a child session. Task and auto-delegation both run in child
//     sessions, so this catches a user's own agent being run as somebody
//     else's sub-agent, which the check above cannot see.
//   - There is nobody to delegate to. Without a second agent the prompt
//     describes a Task tool the model has not been given.
func (l *Loop) orchestrationFor(ctx context.Context, sessionID, agentName, model string) string {
	if !l.orchestrating(ctx) {
		return ""
	}
	if _, specialist := l.specialists(ctx)[agentName]; specialist {
		return ""
	}
	if l.Store != nil {
		if sess, err := l.Store.Get(sessionID); err == nil && sess.ParentID != "" {
			return ""
		}
	}
	if len(l.delegatableAgents(ctx)) < 2 {
		return ""
	}
	// The roster's shape, not just the model's family: on a roster where
	// every specialist resolves to this same model, delegation is the
	// model handing work to itself. See smart.Solo.
	return smart.OrchestrationPrompt(model, smart.Solo(l.Config))
}

// workPolicyFor is Smart Agent's own prompt for the turn a person is
// having: the order to work in, with no delegation in it. "" when Smart
// Agent is off, for a delegated turn, and for a turn that orchestrates,
// whose policy already states the same order with delegation added.
func (l *Loop) workPolicyFor(ctx context.Context, sessionID, agentName, model string) string {
	if !l.smartOn(ctx) {
		return ""
	}
	if _, specialist := l.specialists(ctx)[agentName]; specialist {
		return ""
	}
	if l.Store != nil {
		if sess, err := l.Store.Get(sessionID); err == nil && sess.ParentID != "" {
			return ""
		}
	}
	if l.orchestrationFor(ctx, sessionID, agentName, model) != "" {
		return ""
	}
	return smart.WorkPolicy(model)
}

// planPolicyFor is what this turn is told about the Orchestrate tool, or
// "" when it is not offered one.
//
// The conditions are the tool's own, restated: a switch, somebody to
// delegate to, and a turn that is not itself a stage. Restated rather
// than shared, because these two answer different questions — hiddenTools
// decides what the request carries, this decides what the prompt says
// about it — and the failure worth avoiding is a prompt that describes a
// tool the model was not given.
//
// A capability nothing tells the model when to use is one it reaches for
// by accident or not at all, and the second is the quiet failure: a run
// that never happens looks exactly like a switch nobody turned on.
func (l *Loop) planPolicyFor(ctx context.Context, sessionID, agentName, model string) string {
	if !config.OrchestrateFor(ctx, l.Config) || inOrchestration(ctx) {
		return ""
	}
	if _, specialist := l.specialists(ctx)[agentName]; specialist {
		return ""
	}
	if l.Store != nil {
		if sess, err := l.Store.Get(sessionID); err == nil && sess.ParentID != "" {
			return ""
		}
	}
	if len(l.delegatableAgents(ctx)) < 2 {
		return ""
	}
	return smart.PlanPolicy(model, smart.Solo(l.Config))
}
