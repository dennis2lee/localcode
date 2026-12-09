package agent

import (
	"fmt"
	"sort"
	"strings"

	"localcode/internal/events"
	"localcode/internal/provider"
)

// The notice a turn carries when the conversation's agent was switched
// since the last turn.
//
// A switch keeps the history and changes the system prompt and the tools
// of the next request. Nothing in the conversation said so, and a model
// believes the conversation over the request. Seen in a session log: an
// agent without the browser tool was asked for the browser, got a tool
// error listing its four tools, and told the person the browser was gone
// for good. Switched back to an agent that has it, the model was offered
// the browser again and did not call it. It repeated its own earlier
// claim.
//
// Appended after the person's text, with a span, rather than in front of
// it: a span offset in the message (a skill's, a command's) stays where it
// is. Persisted as the message's model_text, so a rebuilt history sends
// the same bytes.
const agentSwitchSource = "reminder.agent_switch"

// agentSwitchShown caps the tool names the notice lists, as the unknown
// tool error does (tools.NoSuchTool): an agent with sixty MCP tools would
// otherwise spend the notice on a list.
const agentSwitchShown = 40

// agentSwitchedSinceLastTurn reports whether the conversation's agent was
// switched after the last message that opened a turn.
//
// A message that opened no turn of its own is passed over, as /rewind
// passes over it (see lastTurnStart): one answered without a model call,
// one typed while a turn ran, localcode's own nudge. A log with no
// opening at all has no earlier turn to correct, and a clear after the
// switch left nothing behind it. A switch made while a turn ran counts
// too: that turn kept the agent it started with.
func (l *Loop) agentSwitchedSinceLastTurn(sessionID string) bool {
	switched, opened := false, false
	err := l.Store.EventsBack(sessionID, func(ev events.Event) bool {
		switch ev.Type {
		case events.TypeAgentSwitched:
			switched = true
		case events.TypeCleared:
			return false
		case events.TypeUserMessage:
			if isTrue(ev.Data["local"]) || isTrue(ev.Data["injected"]) || isTrue(ev.Data["auto"]) {
				return true
			}
			opened = true
			return false
		}
		return true
	})
	return err == nil && switched && opened
}

// agentSwitchNotice is the text the model is given, naming the agent and
// the tools this turn offers.
func agentSwitchNotice(agent string, tools []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[localcode, not the user: this conversation was switched to the %q agent since the last turn, and this turn runs as it.", agent)
	names := append([]string(nil), tools...)
	sort.Strings(names)
	switch {
	case len(names) == 0:
		b.WriteString(" It has no tools in this turn.")
	case len(names) > agentSwitchShown:
		fmt.Fprintf(&b, " Its %d tools in this turn begin: %s.", len(names), strings.Join(names[:agentSwitchShown], ", "))
	default:
		fmt.Fprintf(&b, " Its tools in this turn: %s.", strings.Join(names, ", "))
	}
	b.WriteString(" Earlier tool errors and earlier statements in this conversation about which tools exist may describe the agent before; do not rely on them.]")
	return b.String()
}

// withAgentSwitchNotice appends the notice to a turn's opening text and
// returns the text and its spans with the notice's span added. The spans
// passed in are copied, not appended to: they belong to the caller's
// origin.
func withAgentSwitchNotice(text string, spans []provider.BlockSource, agent string, tools []string) (string, []provider.BlockSource) {
	sep := "\n\n"
	if text == "" {
		sep = ""
	}
	notice := agentSwitchNotice(agent, tools)
	from := len(text) + len(sep)
	out := append(append([]provider.BlockSource(nil), spans...),
		provider.BlockSource{ID: agentSwitchSource, From: from, To: from + len(notice)})
	return text + sep + notice, out
}
