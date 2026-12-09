package agent

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/provider"
	"localcode/internal/session"
	"localcode/internal/tools"
)

// The agent of a conversation can be switched between turns. The history
// stays and the next request's tools change, and the model used to be told
// nothing: in a session log it believed an earlier tool error listing
// another agent's four tools over the tool list in front of it, and did
// not call the browser it had been given back. The first turn after a
// switch now says which agent it runs as and which tools it has.

// switchLoop is a loop with two agents on one model: "wide", with the
// tools alpha and beta, and "narrow", with alpha only.
func switchLoop(t *testing.T, p *scriptedProvider) (*Loop, *session.Store, string) {
	t.Helper()
	store, err := session.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(store.Close)
	const sid = "session-agent-switch"
	if _, err := store.CreateSession(sid, "", "wide", true); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	cfg := &config.Config{
		Providers: map[string]config.ProviderConfig{"mock": {Type: config.ProviderOpenAICompat}},
		Profiles:  map[string]config.Profile{"default": {Provider: "mock", Model: "mock-model"}},
		Agents: map[string]config.AgentConfig{
			"wide":   {Profile: "default", Tools: []string{"alpha", "beta"}},
			"narrow": {Profile: "default", Tools: []string{"alpha"}},
		},
		DefaultProfile: "default",
	}
	reg := tools.NewRegistry(nil)
	reg.Register(namedTool("alpha"))
	reg.Register(namedTool("beta"))
	return New(store, reg, map[string]provider.Provider{"mock": p}, cfg), store, sid
}

func replies(n int) *scriptedProvider {
	p := &scriptedProvider{}
	for i := 0; i < n; i++ {
		p.turns = append(p.turns, []provider.StreamEvent{
			{Type: provider.EventTextDelta, TextDelta: "ok"},
			{Type: provider.EventMessageStop, StopReason: "end_turn"},
		})
	}
	return p
}

// switchAgent does what the daemon's switch does to the log.
func switchAgent(t *testing.T, store *session.Store, sid, agent string) {
	t.Helper()
	if _, err := store.SetAgent(sid, agent); err != nil {
		t.Fatalf("SetAgent: %v", err)
	}
	if _, err := store.Append(sid, events.TypeAgentSwitched, map[string]any{"agent": agent}); err != nil {
		t.Fatalf("Append: %v", err)
	}
}

// lastUserText is the text of the last user message of request i.
func lastUserText(t *testing.T, p *scriptedProvider, i int) string {
	t.Helper()
	reqs := p.sentRequests()
	if i >= len(reqs) {
		t.Fatalf("request %d was not sent; %d were", i, len(reqs))
	}
	msgs := reqs[i].Messages
	for j := len(msgs) - 1; j >= 0; j-- {
		if msgs[j].Role == provider.RoleUser {
			var b strings.Builder
			for _, blk := range msgs[j].Content {
				b.WriteString(blk.Text)
			}
			return b.String()
		}
	}
	t.Fatalf("request %d has no user message", i)
	return ""
}

func TestTheFirstTurnAfterASwitchIsToldTheAgentAndItsTools(t *testing.T) {
	p := replies(4)
	loop, store, sid := switchLoop(t, p)
	ctx := context.Background()

	if err := loop.SendMessage(ctx, sid, "wide", "first"); err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	if got := lastUserText(t, p, 0); got != "first" {
		t.Errorf("a turn with no switch before it carried %q", got)
	}

	switchAgent(t, store, sid, "narrow")
	if err := loop.SendMessage(ctx, sid, "narrow", "second"); err != nil {
		t.Fatalf("turn 2: %v", err)
	}
	want := "second\n\n" + agentSwitchNotice("narrow", []string{"alpha"})
	if got := lastUserText(t, p, 1); got != want {
		t.Errorf("the turn after the switch carried\n%q\nwant\n%q", got, want)
	}
	if !strings.Contains(want, `"narrow" agent`) || !strings.Contains(want, "tools in this turn: alpha.") {
		t.Errorf("the notice does not name the agent and its one tool: %q", want)
	}

	if err := loop.SendMessage(ctx, sid, "narrow", "third"); err != nil {
		t.Fatalf("turn 3: %v", err)
	}
	if got := lastUserText(t, p, 2); got != "third" {
		t.Errorf("the second turn on the same agent carried the notice again: %q", got)
	}

	// Back to an agent with both tools: the notice lists both.
	switchAgent(t, store, sid, "wide")
	if err := loop.SendMessage(ctx, sid, "wide", "fourth"); err != nil {
		t.Fatalf("turn 4: %v", err)
	}
	if got, want := lastUserText(t, p, 3), "fourth\n\n"+agentSwitchNotice("wide", []string{"alpha", "beta"}); got != want {
		t.Errorf("switched back, the turn carried\n%q\nwant\n%q", got, want)
	}
}

// The person's words are what the transcript shows; the notice is in the
// message the model was sent, with a span on it, and a restarted daemon
// sends the same bytes.
func TestTheNoticeIsLoggedAsModelTextAndRebuiltTheSame(t *testing.T) {
	p := replies(2)
	loop, store, sid := switchLoop(t, p)
	ctx := context.Background()
	if err := loop.SendMessage(ctx, sid, "wide", "first"); err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	switchAgent(t, store, sid, "narrow")
	if err := loop.SendMessage(ctx, sid, "narrow", "두 번째"); err != nil {
		t.Fatalf("turn 2: %v", err)
	}

	evs, err := store.Events(sid, 0)
	if err != nil {
		t.Fatal(err)
	}
	var opening events.Event
	for _, ev := range evs {
		if ev.Type == events.TypeUserMessage {
			opening = ev
		}
	}
	if got := dataString(opening.Data, "text"); got != "두 번째" {
		t.Errorf("the logged text is %q, want the person's words alone", got)
	}
	modelText := dataString(opening.Data, "model_text")
	notice := agentSwitchNotice("narrow", []string{"alpha"})
	if modelText != "두 번째\n\n"+notice {
		t.Errorf("model_text is %q", modelText)
	}
	spans := dataSpans(opening.Data, "sources")
	if len(spans) != 1 || spans[0].ID != agentSwitchSource || spanOf(modelText, spans[0]) != notice {
		t.Errorf("the logged spans %+v do not cover exactly the notice", spans)
	}

	restored := New(store, loop.Tools, map[string]provider.Provider{"mock": p}, loop.Config)
	restored.RehydrateAll()
	if got, want := restored.history(sid), loop.history(sid); !reflect.DeepEqual(got, want) {
		t.Errorf("rebuilt history differs from the one sent:\n got %+v\nwant %+v", got, want)
	}
}

// What counts as "since the last turn", on the log alone.
func TestASwitchCountsOnlyAfterAnEarlierTurn(t *testing.T) {
	user := func(extra map[string]any) eventSpec {
		d := map[string]any{"text": "hi"}
		for k, v := range extra {
			d[k] = v
		}
		return eventSpec{events.TypeUserMessage, d}
	}
	opening := user(nil)
	switched := eventSpec{events.TypeAgentSwitched, map[string]any{"agent": "narrow"}}
	cleared := eventSpec{events.TypeCleared, map[string]any{}}
	done := eventSpec{events.TypeTurnDone, map[string]any{}}

	cases := []struct {
		name string
		log  []eventSpec
		want bool
	}{
		{"an empty log", nil, false},
		{"a switch before the first message", []eventSpec{switched}, false},
		{"a turn and no switch", []eventSpec{opening, done}, false},
		{"a switch after a turn", []eventSpec{opening, done, switched}, true},
		{"two switches after a turn", []eventSpec{opening, done, switched, switched}, true},
		{"a switch made while the turn ran", []eventSpec{opening, switched, done}, true},
		{"a turn after the switch", []eventSpec{opening, switched, opening, done}, false},
		{"a local command after the switch", []eventSpec{opening, done, switched, user(map[string]any{"local": true})}, true},
		{"text typed into a running turn after the switch", []eventSpec{opening, switched, user(map[string]any{"injected": true}), done}, true},
		{"localcode's own nudge after the switch", []eventSpec{opening, done, switched, user(map[string]any{"auto": true}), done}, true},
		{"a clear after the switch", []eventSpec{opening, done, switched, cleared}, false},
		{"a switch after a clear", []eventSpec{opening, done, cleared, switched}, false},
		{"only local commands before the switch", []eventSpec{user(map[string]any{"local": true}), switched}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			loop, store, sid := switchLoop(t, replies(0))
			for _, e := range c.log {
				if _, err := store.Append(sid, e.typ, e.data); err != nil {
					t.Fatal(err)
				}
			}
			if got := loop.agentSwitchedSinceLastTurn(sid); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

type eventSpec struct {
	typ  events.Type
	data map[string]any
}

// localcode's own messages and delegated tasks are not where the model
// should first hear of a switch; the next message the person sends is.
func TestAMessageLocalcodeSendsCarriesNoNotice(t *testing.T) {
	p := replies(3)
	loop, store, sid := switchLoop(t, p)
	ctx := context.Background()
	if err := loop.SendMessage(ctx, sid, "wide", "first"); err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	switchAgent(t, store, sid, "narrow")
	if err := loop.sendWithModelText(ctx, sid, "narrow", "nudge", "nudge", "", "", messageOrigin{source: "reminder.keep_going", auto: true}); err != nil {
		t.Fatalf("auto turn: %v", err)
	}
	if got := lastUserText(t, p, 1); got != "nudge" {
		t.Errorf("localcode's own message carried %q", got)
	}
	dctx := withDelegatedTask(ctx, "narrow", "delegated")
	if err := loop.sendWithModelText(dctx, sid, "narrow", "delegated", "delegated", "", ""); err != nil {
		t.Fatalf("delegated turn: %v", err)
	}
	if got := lastUserText(t, p, 2); got != "delegated" {
		t.Errorf("a delegated task carried %q", got)
	}
}

func TestTheNoticeKeepsTheSpansItWasGiven(t *testing.T) {
	given := []provider.BlockSource{{ID: "skill.body.x", From: 0, To: 6}}
	keep := append([]provider.BlockSource(nil), given...)
	for _, text := range []string{"", "plain", "스킬 본문 텍스트"} {
		got, spans := withAgentSwitchNotice(text, given, "narrow", []string{"alpha"})
		notice := agentSwitchNotice("narrow", []string{"alpha"})
		if !strings.HasSuffix(got, notice) || (text != "" && !strings.HasPrefix(got, text+"\n\n")) || (text == "" && got != notice) {
			t.Errorf("%q: got %q", text, got)
		}
		if len(spans) != 2 || spans[0] != given[0] {
			t.Errorf("%q: the spans given were not kept first and unchanged: %+v", text, spans)
		}
		if spanOf(got, spans[1]) != notice || spans[1].ID != agentSwitchSource {
			t.Errorf("%q: the notice's span covers %q", text, spanOf(got, spans[1]))
		}
	}
	if !reflect.DeepEqual(given, keep) {
		t.Errorf("the caller's spans were written to: %+v", given)
	}
}

func TestTheNoticeListsTheToolsSortedAndCapped(t *testing.T) {
	if got := agentSwitchNotice("a", nil); !strings.Contains(got, "It has no tools in this turn.") {
		t.Errorf("no tools: %q", got)
	}
	if got := agentSwitchNotice("a", []string{"zeta", "alpha"}); !strings.Contains(got, "tools in this turn: alpha, zeta.") {
		t.Errorf("two tools: %q", got)
	}
	var many []string
	for i := 0; i < agentSwitchShown+1; i++ {
		many = append(many, "t"+string(rune('a'+i/26))+string(rune('a'+i%26)))
	}
	got := agentSwitchNotice("a", many)
	if !strings.Contains(got, "Its 41 tools in this turn begin: ") || strings.Contains(got, many[agentSwitchShown]) {
		t.Errorf("41 tools: %q", got)
	}
}
