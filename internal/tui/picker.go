package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// A picker is the TUI's answer to the two things the Web UI has had all
// along and this client did not: a way to see what you can switch to
// before you switch to it.
//
// Both existed here only as a name you had to already know. "/agent
// <name>" needs the name; sessions could be chosen once, on the listing
// printed before the program starts, and never again. So the ways to
// change either were "type it exactly" and "restart", which is a fair
// description of the gap between this client and the other one.
//
// It draws over the transcript rather than under the prompt box. The
// permission prompt and the busy line live in the band below, and they
// are one line each about something happening right now; a list you are
// choosing from wants the room, and taking the transcript's space for
// the moment you are choosing costs nothing, since the transcript is
// still there when you come back.

// pickerItem is one selectable row: what to do with it, what to show,
// and a dimmer second column for the detail that helps you choose.
type pickerItem struct {
	id     string
	label  string
	detail string
	// match is more text the filter matches and the row does not show:
	// the full path of a window's program, which would push everything
	// else off the line.
	match string
	// disabled is why the row cannot be picked, or "" when it can. Such
	// a row is still listed, greyed, so a person looking for it learns
	// why rather than wondering where it went; Enter on it does nothing.
	disabled string
}

// picker is an open selection list. A nil *picker means no picker, which
// is what every other part of Model tests.
type picker struct {
	title string
	// items is what is on screen: all of them, or the ones matching
	// filter. all is the source it is narrowed from.
	items []pickerItem
	all   []pickerItem
	// filter is what has been typed to narrow the list. Every key was
	// already swallowed by the picker and did nothing, so typing into
	// one costs no keystroke that meant something else.
	//
	// Plain case-insensitive substring, not fuzzy matching: a session
	// list is chosen from by recognising a title, and a fuzzy match that
	// accepts letters in order surfaces rows a person cannot see the
	// reason for.
	filter string
	idx    int
	// onPick is what selecting a row does. Returning a tea.Cmd rather
	// than performing the switch here keeps the picker a widget: it
	// knows how to choose, not what choosing means.
	onPick func(m *Model, it pickerItem) tea.Cmd
	// onDelete is what deleting a row does, or nil where rows cannot
	// be deleted. Only the session picker sets it: the startup picker
	// is still the only other place a conversation can be thrown away
	// from, and the other lists have nothing worth deleting.
	onDelete func(m *Model, it pickerItem) tea.Cmd
	// confirmID is the row a first ctrl+d marked for deletion, waiting
	// on a second one. Empty means no deletion is armed.
	confirmID string
}

// applyFilter narrows items to the rows matching filter and keeps the
// selection inside them.
func (p *picker) applyFilter() {
	if p.all == nil {
		p.all = p.items
	}
	if p.filter == "" {
		p.items = p.all
	} else {
		needle := strings.ToLower(p.filter)
		matched := make([]pickerItem, 0, len(p.all))
		for _, it := range p.all {
			if strings.Contains(strings.ToLower(it.label+" "+it.detail+" "+it.match), needle) {
				matched = append(matched, it)
			}
		}
		p.items = matched
	}
	if p.idx > len(p.items)-1 {
		p.idx = len(p.items) - 1
	}
	if p.idx < 0 {
		p.idx = 0
	}
}

// selectFirstEnabled puts the selection on the first row that can be
// picked, where there is one, so Enter on a freshly opened list does
// something.
func (p *picker) selectFirstEnabled() {
	for i, it := range p.items {
		if it.disabled == "" {
			p.idx = i
			return
		}
	}
}

// pickerVisibleRows bounds how many rows are drawn at once. A session
// list can be long, and a list taller than the terminal is not a list.
const pickerVisibleRows = 12

// move steps the selection, stopping at the ends rather than wrapping.
// Wrapping is right for Tab cycling through two or three agents and
// wrong here: jumping from the last session to the first looks like the
// list moved rather than the cursor.
func (p *picker) move(delta int) {
	p.idx += delta
	if p.idx < 0 {
		p.idx = 0
	}
	if p.idx > len(p.items)-1 {
		p.idx = len(p.items) - 1
	}
}

// window returns the slice of items to draw and the index of the
// selected one within it, scrolling only when the selection would leave
// the visible rows.
func (p *picker) window(height int) ([]pickerItem, int) {
	if height <= 0 || len(p.items) <= height {
		return p.items, p.idx
	}
	start := p.idx - height/2
	if start < 0 {
		start = 0
	}
	if start > len(p.items)-height {
		start = len(p.items) - height
	}
	return p.items[start : start+height], p.idx - start
}

// openPicker installs a picker, or reports why there is nothing to pick
// from. The message goes to the transcript rather than the error line
// because it is an answer to what was just typed, not a fault.
func (m *Model) openPicker(p *picker, empty string) tea.Cmd {
	if len(p.items) == 0 {
		m.appendLocal(empty)
		return nil
	}
	p.all = p.items
	m.picker = p
	return nil
}

// handlePickerKey is the whole keyboard while a picker is open. Every
// key is consumed, including the ones that would otherwise type into the
// prompt box: the box is not what has focus, and letters landing in it
// behind a list is the kind of thing you only discover after sending
// them.
func (m Model) handlePickerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	switch key := msg.String(); key {
	case "esc", "ctrl+c":
		// An armed deletion is undone first, before the narrowing and
		// before the list: Esc means keep the row, whatever else was
		// typed on the way there.
		if m.picker.confirmID != "" {
			m.picker.confirmID = ""
			return m, nil, true
		}
		// Esc undoes the narrowing before it closes the list, so a
		// mistyped filter costs one key rather than the whole picker.
		if m.picker.filter != "" {
			m.picker.filter = ""
			m.picker.applyFilter()
			return m, nil, true
		}
		m.picker = nil
		return m, nil, true
	case "ctrl+d":
		// Delete the selected row, but only where something said what
		// deleting means: only the session picker sets onDelete. A
		// plain "d" could never be the key — the default branch below
		// swallows every printable character into the filter — so it
		// is ctrl+d.
		//
		// Two presses, because a list you arrow through is easy to be
		// one row off in, and unlike /delete there is no command line
		// saying which conversation is about to go. The first press
		// only marks the row; moving, typing, or Esc unmarks it.
		if m.picker.onDelete == nil || len(m.picker.items) == 0 {
			return m, nil, true
		}
		it := m.picker.items[m.picker.idx]
		if m.picker.confirmID != "" && m.picker.confirmID == it.id {
			p := m.picker
			m.picker = nil
			return m, p.onDelete(&m, it), true
		}
		m.picker.confirmID = it.id
		return m, nil, true
	case "backspace":
		m.picker.confirmID = ""
		if f := m.picker.filter; f != "" {
			r := []rune(f)
			m.picker.filter = string(r[:len(r)-1])
			m.picker.applyFilter()
		}
		return m, nil, true
	case "up", "ctrl+p":
		m.picker.confirmID = ""
		m.picker.move(-1)
		return m, nil, true
	case "down", "ctrl+n":
		m.picker.confirmID = ""
		m.picker.move(1)
		return m, nil, true
	case "pgup":
		m.picker.confirmID = ""
		m.picker.move(-pickerVisibleRows)
		return m, nil, true
	case "pgdown":
		m.picker.confirmID = ""
		m.picker.move(pickerVisibleRows)
		return m, nil, true
	case "home":
		m.picker.confirmID = ""
		m.picker.idx = 0
		return m, nil, true
	case "end":
		m.picker.confirmID = ""
		m.picker.idx = len(m.picker.items) - 1
		return m, nil, true
	case "enter":
		p := m.picker
		if len(p.items) == 0 {
			// Nothing matches what was typed, so there is nothing to
			// pick. The list stays open with the filter visible.
			return m, nil, true
		}
		it := p.items[p.idx]
		if it.disabled != "" {
			// A row that cannot be picked. Its reason is on the row;
			// the list stays open for another one.
			return m, nil, true
		}
		m.picker = nil
		return m, p.onPick(&m, it), true
	default:
		// One printable character narrows the list. Everything else is
		// swallowed, which is what this picker already did with it.
		// Typing also unmarks a row armed for deletion: the selection
		// it was armed on may no longer be under the cursor.
		m.picker.confirmID = ""
		// The space bar arrives named, not as the character. Found by
		// review.
		if key == "space" {
			key = " "
		}
		if r := []rune(key); len(r) == 1 && r[0] >= ' ' && r[0] != 0x7f {
			m.picker.filter += key
			m.picker.applyFilter()
		}
		return m, nil, true
	}
}

// pickerView renders the list into exactly height rows, so the frame it
// replaces keeps its shape and nothing below it moves.
func (m Model) pickerView(width, height int) string {
	p := m.picker
	if width <= 0 {
		width = 40
	}
	lines := make([]string, 0, height)
	title := p.title
	if p.filter != "" {
		// A paste reaches the filter as it is. (Found by review.)
		title += "  /" + screenText(p.filter)
	}
	lines = append(lines, modalStyle.Render(title))
	hint := "↑/↓ to choose, Enter to select, type to filter, Esc to cancel"
	if p.onDelete != nil {
		hint = "↑/↓ to choose, Enter to select, type to filter, ctrl+d deletes, Esc to cancel"
	}
	lines = append(lines, statusStyle.Render(hint))
	if p.confirmID != "" {
		// The armed row, named rather than pointed at: the whole
		// reason for confirming is that the highlight may be one row
		// off, so the question says which conversation would go.
		// Replaces the blank spacer rather than adding a line, so the
		// frame below does not move between the two presses.
		name := p.confirmID
		for _, it := range p.all {
			if it.id == p.confirmID {
				name = it.label
				break
			}
		}
		lines = append(lines, modalStyle.Render("Delete "+truncate(name, width-4)+"?  ctrl+d again to confirm, Esc to keep"))
	} else {
		lines = append(lines, "")
	}
	if len(p.items) == 0 {
		lines = append(lines, statusStyle.Render("  nothing matches "+screenText(p.filter)))
		for len(lines) < height {
			lines = append(lines, "")
		}
		return strings.Join(lines[:height], "\n")
	}

	rows := height - len(lines) - 1
	if rows > pickerVisibleRows {
		rows = pickerVisibleRows
	}
	items, sel := p.window(rows)
	for i, it := range items {
		text := it.label
		if it.detail != "" {
			text += "  " + it.detail
		}
		if it.disabled != "" {
			// Marked as well as dimmed, since a faint row is what every
			// row not under the cursor already is.
			text = truncate("× "+text, width-4)
			if i == sel {
				lines = append(lines, statusStyle.Render("> "+text))
			} else {
				lines = append(lines, "  "+statusStyle.Render(text))
			}
			continue
		}
		text = truncate(text, width-4)
		if i == sel {
			lines = append(lines, userStyle.Render("> "+text))
			continue
		}
		lines = append(lines, "  "+toolStyle.Render(text))
	}
	if len(p.items) > rows {
		lines = append(lines, statusStyle.Render(fmt.Sprintf("  (%d of %d)", p.idx+1, len(p.items))))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines[:height], "\n")
}

// truncate cuts a row to fit, counting runes rather than bytes so a
// Korean or Japanese label is not cut mid-character. It does not account
// for double-width cells, so a full-width line can still overrun by a
// column or two; that is a display nicety, and cutting a character in
// half is not.
// shortenPath cuts a long path from the front, keeping the tail.
//
// The mirror of shortenPath in the Web UI's format.js, and for the same
// reason its stylesheet gives: the tail is the project directory, which
// is the part that identifies a session. The picker's own truncate cuts
// from the right, so a raw absolute path put in a row's detail loses
// exactly the half worth having — and, before that, pushes whatever
// follows it off the line.
func shortenPath(path string, max int) string {
	r := []rune(path)
	if len(r) <= max {
		return path
	}
	tail := string(r[len(r)-(max-1):])
	// Prefer starting at a separator so the result reads as a path rather
	// than a word chopped in half.
	if cut := strings.IndexByte(tail, '/'); cut > 0 && cut < 8 {
		tail = tail[cut:]
	}
	return "…" + tail
}

func truncate(s string, width int) string {
	if width <= 1 {
		return ""
	}
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	return string(r[:width-1]) + "…"
}
