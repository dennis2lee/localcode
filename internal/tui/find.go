package tui

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Finding a word in the conversation: Ctrl+F, as in the Web UI.
//
// Not "/", which the IMPROVEMENTS note first proposed: every slash command
// starts on an empty prompt with "/", and a search on that key took the
// first character of each one. Ctrl+R's history search moved off "/" for
// that reason. Ctrl+F is the key the Web UI and the desktop window find
// with, and nothing in the terminal used it.
//
// It searches what the transcript shows, line by line as it is drawn at
// the terminal's width, case ignored. A word the width broke across two
// rows is not found, and folded reasoning is not searched until Ctrl+O
// opens it. The marks are drawn at display time only: the stored
// transcript never holds styling (TestStylingNeverReachesTheStoredTranscript).
//
// Backwards, as the Web UI's: the first match is the newest, Enter and Up
// go to older ones, Down to newer, round at either end.

// findState is the open find: what is typed, where it matched in the
// transcript as last drawn, and which match is current.
type findState struct {
	query   string
	matches []findMatch
	// at is the current match's place, kept across a redraw so a
	// streaming reply does not move the reader to another match. Nil
	// before the first match is chosen, which picks the newest.
	at *findMatch
}

// findMatch is one occurrence: the transcript row, and the cells it takes
// on that row.
type findMatch struct {
	line, col, width int
}

// The marks: every match underlined, the current one reversed. Each turns
// its attribute on and off and nothing else, so the row's own colour and
// weight carry on under it. A lipgloss style would end with a full reset,
// and draws an underline one character at a time.
const (
	findMarkOn     = "\x1b[4m"
	findMarkOff    = "\x1b[24m"
	findCurrentOn  = "\x1b[7m"
	findCurrentOff = "\x1b[27m"
)

// openFind starts a find with nothing typed.
func (m *Model) openFind() {
	m.find = &findState{}
	m.resizeLayout()
	m.refreshViewport()
}

// closeFind puts the find away and takes its marks with it.
func (m *Model) closeFind() {
	if m.find == nil {
		return
	}
	m.find = nil
	m.resizeLayout()
	m.refreshViewport()
}

// handleFindKey takes every key while the find is open, so nothing typed
// for it lands in the prompt box. The scroll keys keep scrolling.
func (m Model) handleFindKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := m.find
	switch msg.String() {
	case "esc", "ctrl+c":
		// Ctrl+C too: with a find open it is the way out of the find, not
		// out of the program.
		m.closeFind()
		return m, nil
	case "enter", "up", "ctrl+f":
		m.stepFind(-1)
		return m, nil
	case "down", "shift+enter":
		m.stepFind(+1)
		return m, nil
	case "backspace":
		if r := []rune(f.query); len(r) > 0 {
			m.setFindQuery(string(r[:len(r)-1]))
		}
		return m, nil
	case "pgup", "pgdown", "shift+up", "shift+down":
		model, cmd, _ := m.handleKey(msg)
		return model, cmd
	}
	if key, ok := msg.(tea.KeyPressMsg); ok && key.Text != "" && key.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		m.setFindQuery(f.query + key.Text)
	}
	return m, nil
}

// setFindQuery searches for q from the newest end.
func (m *Model) setFindQuery(q string) {
	m.find.query = q
	m.find.at = nil
	m.refreshViewport()
	m.showFindMatch()
}

// stepFind moves to the next older (-1) or newer (+1) match, round at
// either end.
func (m *Model) stepFind(dir int) {
	f := m.find
	n := len(f.matches)
	if n == 0 {
		return
	}
	i := f.index()
	i = ((i+dir)%n + n) % n
	at := f.matches[i]
	f.at = &at
	m.refreshViewport()
	m.showFindMatch()
}

// index is the current match's place in matches.
func (f *findState) index() int {
	if f.at == nil {
		return len(f.matches) - 1
	}
	for i, mt := range f.matches {
		if mt == *f.at {
			return i
		}
	}
	return len(f.matches) - 1
}

// apply finds the query in content, as the viewport is about to show it,
// keeps the current match where it was when it is still there (the newest
// one at or before it when it is not), and returns content with every
// match underlined and the current one reversed.
func (f *findState) apply(content string) string {
	f.matches = findMatches(content, f.query)
	if len(f.matches) == 0 {
		f.at = nil
		return content
	}
	if f.at != nil {
		keep := -1
		for i, mt := range f.matches {
			if mt.line < f.at.line || (mt.line == f.at.line && mt.col <= f.at.col) {
				keep = i
			}
		}
		if keep < 0 {
			keep = len(f.matches) - 1
		}
		at := f.matches[keep]
		f.at = &at
	} else {
		at := f.matches[len(f.matches)-1]
		f.at = &at
	}
	return highlightMatches(content, f.matches, *f.at)
}

// findMatches is every occurrence of query in content's rows, case
// ignored, in the order the rows are drawn. Rune by rune rather than
// through strings.ToLower, which can change a string's length and with it
// every offset after the change.
func findMatches(content, query string) []findMatch {
	q := foldRunes(query)
	if len(q) == 0 {
		return nil
	}
	var out []findMatch
	for li, row := range strings.Split(content, "\n") {
		text := []rune(ansi.Strip(row))
		folded := foldRunes(string(text))
		for i := 0; i+len(q) <= len(folded); i++ {
			if !runesEqual(folded[i:i+len(q)], q) {
				continue
			}
			col := ansi.StringWidth(string(text[:i]))
			out = append(out, findMatch{line: li, col: col, width: ansi.StringWidth(string(text[i : i+len(q)]))})
			i += len(q) - 1
		}
	}
	return out
}

func foldRunes(s string) []rune {
	r := []rune(s)
	for i := range r {
		r[i] = unicode.ToLower(r[i])
	}
	return r
}

func runesEqual(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// highlightMatches draws the marks into content's rows. The text of a
// match is drawn in the style the row had where it starts; what follows
// it keeps its own, because TruncateLeft keeps every escape it passes.
func highlightMatches(content string, matches []findMatch, current findMatch) string {
	rows := strings.Split(content, "\n")
	byLine := map[int][]findMatch{}
	for _, mt := range matches {
		byLine[mt.line] = append(byLine[mt.line], mt)
	}
	for li, ms := range byLine {
		row := rows[li]
		plain := ansi.Strip(row)
		// From the right, so the cells of the matches to the left are
		// where they were found.
		for k := len(ms) - 1; k >= 0; k-- {
			mt := ms[k]
			on, off := findMarkOn, findMarkOff
			if mt == current {
				on, off = findCurrentOn, findCurrentOff
			}
			word := ansi.Cut(plain, mt.col, mt.col+mt.width)
			row = ansi.Truncate(row, mt.col, "") + on + word + off + ansi.TruncateLeft(row, mt.col+mt.width, "")
			plain = ansi.Strip(row)
		}
		rows[li] = row
	}
	return strings.Join(rows, "\n")
}

// showFindMatch scrolls the transcript to the current match when it is
// off screen, a third of the way down, so the lines before it show too.
func (m *Model) showFindMatch() {
	f := m.find
	if f == nil || f.at == nil {
		return
	}
	top := m.viewport.YOffset()
	h := m.viewport.Height()
	if f.at.line >= top && f.at.line < top+h {
		return
	}
	m.viewport.SetYOffset(max(0, f.at.line-h/3))
}

// findLine is the row the find takes under the prompt box.
func (m Model) findLine() string {
	f := m.find
	var where string
	switch {
	case f.query == "":
		where = "type to find in this conversation"
	case len(f.matches) == 0:
		where = "no match"
	default:
		where = fmt.Sprintf("%d of %d", f.index()+1, len(f.matches))
	}
	return statusStyle.Render(fmt.Sprintf("find: %s▏  %s · Enter or ↑ older · ↓ newer · Esc closes", escapeBreaks(f.query), where))
}
