package agent

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"localcode/internal/config"
	"localcode/internal/events"
)

// The reasoning block.
//
// A reasoning model thinks before it answers, and on the servers that
// run one the reasoning arrives on a channel of its own: LM Studio sends
// it as reasoning_content, vLLM with a reasoning parser as reasoning,
// the Anthropic and Bedrock APIs as thinking blocks. localcode always
// kept the two apart. What did not keep them apart was the drawing: an
// unlabelled block of reasoning, often starting by restating the
// question, sat open above the reply, and read as the first half of it.
//
// So the clients draw the reasoning as a block of its own, labelled with
// its running time, and fold it to one line when the answer starts. It
// began with the muse family, whose reasoning is the longest, and a
// model behind a gateway alias then needed a profile setting to reach
// it; folding is now what every model gets unless its profile says
// otherwise. The daemon decides whether a stream gets that and says so
// on each thinking event, which keeps the rule in one place rather than
// in three clients.

// foldsThinking reports whether a stream from profile p has its
// reasoning drawn as a folding block: the daemon-wide switch is on, and
// the profile folds (profileFolds).
func (l *Loop) foldsThinking(p config.Profile) bool {
	return l.FoldThinkingEnabled() && profileFolds(p)
}

// profileFolds is the profile's own "fold_thinking" when it sets one, and
// otherwise true: every model's reasoning folds unless its profile keeps
// it open.
//
// It decides only the drawing, so it is not the muse family rule
// (museModel) and does not take on the family's other treatment (keep
// going, the inline reasoning hint).
func profileFolds(p config.Profile) bool {
	if p.FoldThinking != nil {
		return *p.FoldThinking
	}
	return true
}

// OpenProfiles names the configured profiles whose own "fold_thinking":
// false keeps their reasoning open, sorted, for the settings window to
// say which the switch does not reach.
func (l *Loop) OpenProfiles() []string {
	names := []string{}
	if l.Config == nil {
		return names
	}
	for name, p := range l.Config.Profiles {
		if !profileFolds(p) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// MuseProfiles names the configured profiles that run a muse model,
// sorted, for the settings window to say whether its Muse group reaches
// anything in this config.
func (l *Loop) MuseProfiles() []string {
	names := []string{}
	if l.Config == nil {
		return names
	}
	for name, p := range l.Config.Profiles {
		if museModel(p.Model) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// routeFoldThinking answers "/fold-thinking [on|off]".
func (l *Loop) routeFoldThinking(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/fold-thinking")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.FoldThinkingEnabled())
	if !valid {
		return true, l.replyText(sessionID, "usage: /fold-thinking [on|off]")
	}
	l.SetFoldThinkingEnabled(want)

	var b strings.Builder
	fmt.Fprintf(&b, "fold_thinking: %s", onOff(want))
	// The scope first, as /keep-going says it: the switch is daemon-wide,
	// and a profile can keep its own model's reasoning out of it.
	b.WriteString("\nApplies to every model's reasoning: it is drawn as a labelled block that folds to one line when the answer starts. " +
		"A profile that sets \"fold_thinking\": false keeps its reasoning open.")
	// The model the next turn will run, resolved the way the turn
	// resolves it: a conversation's own choice, then a Smart Agent
	// specialist's lane, then the agent's profile.
	_, next, _ := l.profileFor(l.pinSmart(context.Background()), sessionID, l.sessionAgent(sessionID))
	switch model := next.Model; {
	case model == "":
	case profileFolds(next):
		fmt.Fprintf(&b, "\nThis conversation is on %s, which the switch applies to.", model)
	default:
		fmt.Fprintf(&b, "\nThis conversation is on %s, whose profile sets \"fold_thinking\": false, so nothing changes here.", model)
	}
	if !l.ShowThinking() {
		b.WriteString("\nshow_thinking is off, so no reasoning is drawn either way; /thinking on draws it again.")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetFoldThinkingInFile(path, want) }))

	l.announceSettings()
	return true, l.replyText(sessionID, b.String())
}
