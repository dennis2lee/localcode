package tui

import (
	tea "charm.land/bubbletea/v2"
	"errors"
	"strings"
	"testing"

	"localcode/internal/events"
)

// Final review of the fixes (handleQuestionAnswered). The answer reaches
// the daemon, which resolves the question and ends the turn; both events
// are applied here. Then the request reports a failure (its response was
// lost: a timeout, a dropped connection). The question is put back,
// although its resolution was already seen, and the next message typed is
// sent as its answer instead of as a prompt.
func TestAnAnswerThatFailsAfterItsQuestionWasResolvedIsNotRestored(t *testing.T) {
	m := a09Sized(t, 100, 30)
	m, _ = pressEnterWith(t, m, "go")
	m = a09Event(m, events.TypeUserMessage, map[string]any{"text": "go"})
	m = a09Event(m, events.TypeInputRequest, map[string]any{"id": "q1", "question": "Which branch?", "options": []any{"main", "dev"}})
	m, cmd := pressEnterWith(t, m, "use dev")
	if m.asking != nil || cmd == nil {
		t.Fatalf("the answer was not sent: asking %v", m.asking)
	}
	// The daemon took it: the question is resolved and the turn ends.
	m = a09Event(m, events.TypeInputResolved, map[string]any{"id": "q1", "answer": "use dev"})
	m = a09Event(m, events.TypeTurnDone, map[string]any{})
	// The response to the request never arrived.
	u, _ := m.Update(questionAnsweredMsg{session: m.sessionID, ask: pendingAsk{id: "q1", question: "Which branch?", options: []string{"main", "dev"}}, answer: "use dev", typed: true, err: errors.New("Post http://127.0.0.1:1/api/sessions/s1/input/q1: context deadline exceeded")})
	m = u.(Model)
	if m.asking != nil {
		t.Errorf("a question already resolved is back on screen: %q; box %q", m.asking.question, m.input.Value())
	}
	// And the next prompt is taken as its answer.
	before := len(m.transcript)
	m, _ = pressEnterWith(t, m, "now run the tests")
	sent := false
	for _, e := range m.transcript[before:] {
		if e.kind == entryPending && strings.Contains(e.text, "now run the tests") {
			sent = true
		}
	}
	if !sent {
		t.Errorf("the next prompt was not sent as a prompt (waiting %v, box %q)", m.waiting, m.input.Value())
	}
}

// Final review of the fixes. Reasoning, tool, local and sent lines went
// through events.VisibleText, which writes every variation selector and
// zero-width joiner as an escape. An emoji written with U+FE0F (a warning
// sign, a check mark, a keycap) in the model's reasoning, or in the
// person's own message handed to a running turn, is drawn with the
// selector spelled out after it.
func TestAnEmojiInReasoningAndASentLineIsDrawnAsOne(t *testing.T) {
	sel := string(rune(0xfe0f))
	spelled := string(rune(0x5c)) + "ufe0f"
	m := a09Sized(t, 100, 30)
	m, _ = pressEnterWith(t, m, "go")
	m = a09Event(m, events.TypeUserMessage, map[string]any{"text": "go"})
	m = a09Event(m, events.TypeThinkingDelta, map[string]any{"fold": true, "show_thinking": true, "text": "careful " + string(rune(0x26a0)) + sel + " the tests fail"})
	if got := renderTranscript(m.transcript, 100); strings.Contains(got, spelled) {
		i := strings.Index(got, "careful")
		t.Errorf("the reasoning is drawn with the selector as text: %q", got[i:i+36])
	}
	// The person's own message, handed to the running turn.
	m, _ = pressEnterWith(t, m, "ok "+string(rune(0x2714))+sel+" go on")
	if got := renderTranscript(m.transcript, 100); strings.Contains(got, spelled+" go on") {
		i := strings.Index(got, "ok ")
		t.Errorf("the person's own line is drawn with the selector as text: %q", got[i:i+20])
	}
}

// screenText keeps what is drawn as part of a character and escapes what
// a terminal acts on.
func TestScreenTextEscapesOnlyWhatATerminalActsOn(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"family \U0001F468\u200d\U0001F469\u200d\U0001F467", "family \U0001F468\u200d\U0001F469\u200d\U0001F467"},
		{"warn \u26a0\ufe0f", "warn \u26a0\ufe0f"},
		{"\u0645\u06cc\u200c\u062e\u0648\u0627\u0645", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0645"},
		{"a\x1b[31mb", `a\x1b[31mb`},
		{"a\rb", `a\rb`},
		{"a\u202eb", `a\u202eb`},
		{"a\u2066b", `a\u2066b`},
		{"a\u2028b", `a\u2028b`},
		{"a\u0085b", `a\u0085b`},
		{"a\x7fb", `a\x7fb`},
		{"a\xffb", `a\xffb`},
		{"line\n\tnext", "line\n\tnext"},
	} {
		if got := screenText(c.in); got != c.want {
			t.Errorf("screenText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A paste into a picker's filter is drawn with what a terminal acts on as
// its escapes, in the title and in "nothing matches".
func TestAPastedPickerFilterIsDrawnEscaped(t *testing.T) {
	m := sized(t, 80, 20)
	m.openPicker(&picker{
		title: "Sessions",
		all:   []pickerItem{{id: "s1", label: "Session 1"}},
		items: []pickerItem{{id: "s1", label: "Session 1"}},
	}, "empty")
	u, _ := m.Update(tea.PasteMsg{Content: "x\x1b]8;;http://example.invalid\x07y"})
	m = u.(Model)
	view := m.View().Content
	if strings.Contains(view, "\x1b]8;;") {
		t.Errorf("the pasted escape reached the screen: %q", view)
	}
	if !strings.Contains(view, `x\x1b]8;;http://example.invalid\x07y`) {
		t.Errorf("the filter is not shown with its escapes: %q", view)
	}
}
