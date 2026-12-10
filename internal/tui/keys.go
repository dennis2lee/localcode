package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// handleKey is the tea.KeyMsg case of Update. Most keys either return
// immediately or fall out to the bottom of Update, which forwards the
// keypress to the textarea — "up"/"down" at a history boundary and "y/n/s/a/d"
// with no pending permission are the two that deliberately fall through
// (returning a zero tea.Cmd here is what signals "let the caller pass this
// on"), so typing the letter y or moving within a multi-line prompt still
// works normally.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	switch msg.String() {
	case "ctrl+c":
		// A half-written prompt is not thrown away by the key people
		// press to stop things. The first Ctrl+C clears the line, the
		// way a shell prompt does; the second leaves. Before this the
		// message and the program went together, and there was no way
		// to discard a draft without also quitting.
		//
		// Every other way out is still one keypress: exit, :q, /exit,
		// /quit, /q, and Ctrl+C itself on an empty prompt.
		if strings.TrimSpace(m.input.Value()) != "" {
			m.input.Reset()
			m.resizeLayout()
			m.appendLocal("Prompt cleared. Ctrl+C again to leave.")
			return m, nil, true
		}
		return m, tea.Quit, true

	case "ctrl+b":
		// Let go of the sub-agent this turn is waiting on, so the turn
		// carries on and the sub-agent keeps working. Esc is the other
		// answer to the same moment and throws the work away; this one
		// is for a sub-agent that is doing something useful and slow.
		return m, m.detachChild(), true

	case "ctrl+e":
		// One key steps to the next level this model tells apart.
		// "/effort-set" opens the same list; this is for dialling it up
		// and down as a job goes on, which is the thing a list in the
		// way makes tedious.
		if next, ok := m.nextEffort(); ok {
			return m, m.setEffort(next), true
		}
		m.appendLocal("This model has no reasoning level to set.")
		return m, nil, true

	case "ctrl+o":
		// Every folded reasoning block opens, or every one closes. One
		// key for all of them rather than a cursor to pick one: a
		// terminal transcript has nothing to point at, and the question
		// being asked is usually "what was it thinking", not "what was
		// it thinking three answers ago".
		if m.toggleThinkingBlocks() {
			m.refreshViewport()
			return m, nil, true
		}
		m.appendLocal("No folded reasoning in this transcript. A model's reasoning folds here once its answer starts; /fold-thinking turns that on or off.")
		return m, nil, true

	case "esc":
		// Esc stops whatever is running. Queued prompts go with it: the
		// whole point of cancelling is to stop, so letting the queue
		// immediately fire the next message would be the opposite of what
		// was asked for.
		// Sent whether or not this client thinks a turn is running.
		// It often is when m.waiting is false: attaching to a session
		// mid-turn never sets it, and another client's turn.done clears
		// it. Esc then did nothing at all while output streamed in, with
		// the "esc to cancel" hint hidden too. The daemon answers
		// "nothing was running" harmlessly when there is nothing to stop.
		m.queue = nil
		return m, m.cancelTurn(), true

	case "1", "2", "3", "4":
		// One keystroke answers the model's question, but only when the
		// box is empty: a digit typed into a half-written message is a
		// digit, and answering with it would eat the keystroke and the
		// question at once.
		if m.asking != nil && strings.TrimSpace(m.input.Value()) == "" {
			if answer := m.asking.answerFor(msg.String()); answer != "" {
				ask := *m.asking
				m.asking = nil
				return m, m.answerQuestion(ask, answer, false), true
			}
		}
		return m, nil, false

	case "y", "n", "s", "a", "d", "Y", "N", "S", "A", "D":
		if m.pending != nil && m.canAnswerPermission() {
			id := m.pending.id
			canAlways := m.pending.canAlways
			once := m.pending.once
			// A boundary question takes a different set of answers: see
			// pendingPermission.prompt. "d" only exists there, and "s"
			// and "a" mean something else.
			outside := m.pending.outside != ""
			key := msg.String()
			// Upper case is the same answer for the identical requests
			// waiting behind this one (see alikeWaiting), and only offered
			// while there are some: with none it stays the letter it was.
			var alike []*pendingPermission
			if lower := strings.ToLower(key); lower != key {
				if alike = m.alikeWaiting(); len(alike) == 0 {
					return m, nil, false
				}
				key = lower
			}
			if key == "d" && !outside {
				return m, nil, false // an ordinary letter everywhere else
			}
			if once && (key == "s" || key == "a") {
				// Not offered: this question is asked every time, and the
				// question stays on screen for a y or an n.
				return m, nil, true
			}
			var allow bool
			var scope string
			switch key {
			case "n":
			case "d":
				allow, scope = true, "outside-dir"
			case "s":
				allow, scope = true, "session"
				if outside {
					scope = "outside-all"
				}
			case "a":
				if outside || !canAlways {
					// Not offered: a boundary question is answered by
					// place, and "always" would write a tool rule that
					// outlives the reason it was written.
					return m, nil, true
				}
				allow, scope = true, "always"
			default: // "y"
				allow = true
			}
			// Answered here, so the next queued request comes up now
			// rather than waiting for this answer's own resolved event
			// to arrive — that event then matches nothing and is
			// ignored, which is exactly what an answer already given
			// should do.
			m.settlePermission(id)
			cmds := []tea.Cmd{m.resolvePermission(id, allow, scope)}
			// Each identical request is answered by its own id, as if its
			// key had been pressed when it came up: held as answering, so
			// a failed answer puts it back, and settled from the queue.
			for _, q := range alike {
				m.answering[q.id] = q
				m.settlePermission(q.id)
				cmds = append(cmds, m.resolvePermission(q.id, allow, scope))
			}
			return m, tea.Batch(cmds...), true
		}
		// Either there is no pending request, or answering is not armed
		// yet / the prompt box has text in it. Let the letter reach the
		// textarea, which is what someone typing wanted from it.
		return m, nil, false

	// Reading back through the conversation.
	//
	// Until these existed there was no way to do it at all. The viewport
	// holds the whole transcript, but Update was never called on it, so
	// its own key bindings — the ones bubbles ships for exactly this —
	// never saw a keypress; and the frame sets AltScreen, which takes
	// away the terminal's own scrollback as well. Between them, anything
	// that had scrolled off the top was gone for the life of the process
	// while sitting in memory the whole time.
	//
	// PgUp/PgDn and shift+arrows, because those are the keys with nothing
	// else to do here. Plain Up and Down belong to history recall and the
	// prompt box, and taking them would trade a thing people do every
	// minute for one they do occasionally.
	case "pgup":
		m.viewport.PageUp()
		return m, nil, true

	case "pgdown":
		m.viewport.PageDown()
		return m, nil, true

	case "shift+up":
		m.viewport.ScrollUp(1)
		return m, nil, true

	case "shift+down":
		m.viewport.ScrollDown(1)
		return m, nil, true

	case "up":
		// Recall only when the cursor can't move any further up inside the
		// box, so Up still navigates a multi-line prompt normally and only
		// reaches for history at the boundary.
		if m.pending == nil && m.atInputTop() && m.historyPrev() {
			return m, nil, true
		}
		return m, nil, false

	case "down":
		if m.pending == nil && m.atInputBottom() && m.historyNext() {
			return m, nil, true
		}
		return m, nil, false

	case "ctrl+f":
		// Find a word in the conversation, as the Web UI's Ctrl+F does.
		// Never over a permission or a question, where the keyboard
		// belongs to answering. See find.go.
		if m.pending == nil && m.asking == nil {
			m.openFind()
			return m, nil, true
		}
		return m, nil, false

	case "ctrl+r":
		// Search the recall history, the missing half of Up/Down, which
		// can only walk one entry at a time. This used to be "/" on an
		// empty prompt, and that stole the first character of every
		// slash command: once any history existed, "/help" opened the
		// search instead of reaching the box, because every command
		// starts on an empty prompt. Ctrl+R is the shell's key for
		// exactly this (reverse-i-search) and collides with nothing
		// here: no other binding uses it, and being non-printable it
		// can never be the start of a command. Only on an empty
		// prompt, so choosing a row cannot silently discard composed
		// text (the picker's Enter overwrites the box with no draft
		// to come back to). Only with something to search, and never
		// over a permission or a question, where the keyboard already
		// belongs to answering.
		if m.pending == nil && m.asking == nil &&
			strings.TrimSpace(m.input.Value()) == "" && len(m.history) > 0 {
			m.openHistoryPicker()
			return m, nil, true
		}
		return m, nil, false

	case "right":
		// Completion, but only where the key has nothing else to do:
		// the cursor at the end of a word. Inside one Right moves the
		// cursor, which is what it is for.
		if m.pending == nil && m.cursorCompletable() {
			if next, at, ok := m.nextCompletion(m.input.Value(), m.cursorRune()); ok {
				m.setInputAt(next, at)
				return m, nil, true
			}
		}
		return m, nil, false

	case "tab":
		if next, ok := m.nextAgent(); ok {
			return m, m.switchAgent(next), true
		}
		return m, nil, true

	case "enter":
		model, cmd := handleEnter(m)
		return model, cmd, true
	}

	return m, nil, false
}
