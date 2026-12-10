package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"localcode/internal/client"
)

// A question the model asked mid-turn, and the numbered answers to it.
//
// Numbered rather than lettered, and answered by typing the digit, for
// the same reason the permission modal takes single letters: the person
// is watching a turn run and the cheapest possible answer is one
// keystroke. Anything they type instead is sent as the answer in their
// own words, which is the escape hatch that keeps a badly-framed
// question from being a dead end.
type pendingAsk struct {
	id       string
	question string
	options  []string
}

// handleQuestionAnswered settles an answer to the model's question. One
// that failed puts the question back while the daemon may still be
// waiting on it, as a permission answer does (restorePermission), and a
// typed answer goes back in an empty box. The question and the answer
// were both gone, and the turn waited until Esc. Not when the daemon says
// nobody is waiting, nor once the conversation was left or another
// question took the place, nor once its resolution arrived (the request
// failed after the daemon took the answer). Found by review.
func (m Model) handleQuestionAnswered(msg questionAnsweredMsg) (tea.Model, tea.Cmd) {
	if msg.err == nil {
		return m, nil
	}
	m.errMsg = msg.err.Error()
	if msg.session != m.sessionID || client.IsNotPending(msg.err) || m.asking != nil || m.resolvedAsks[msg.ask.id] {
		return m, nil
	}
	ask := msg.ask
	m.asking = &ask
	if msg.typed && strings.TrimSpace(m.input.Value()) == "" {
		m.setInputTo(msg.answer)
	}
	return m, nil
}

// prompt renders the question and its answers.
func (a pendingAsk) prompt(typing bool) string {
	var b strings.Builder
	b.WriteString("The model is asking: " + a.question)
	for i, opt := range a.options {
		fmt.Fprintf(&b, "\n  %d. %s", i+1, opt)
	}
	if typing {
		// The digits are ordinary characters while there is a message in
		// the box, and nothing on screen would otherwise say so.
		b.WriteString("\n(press enter to send what you have typed as the answer, " +
			"or clear the box to answer by number)")
	} else {
		b.WriteString("\n(press a number, or type your own answer and press enter)")
	}
	return b.String()
}

// answerFor maps a keystroke to the option it names, or "" when the key
// is not one of them.
func (a pendingAsk) answerFor(key string) string {
	for i := range a.options {
		if key == fmt.Sprintf("%d", i+1) {
			return a.options[i]
		}
	}
	return ""
}
