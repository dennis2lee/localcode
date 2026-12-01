package tui

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi/parser"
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
	// cur is the current match's place in matches, or -1 before one is
	// chosen, which picks the newest. A place in the list rather than a
	// row and column: the transcript is drawn again at another width (the
	// scrollbar takes a column once the text overflows, a resize, a
	// streaming reply), which moves rows, and the n-th match is still the
	// n-th. A reply streaming in below adds matches after it.
	cur int
}

// findMatch is one occurrence: the transcript row, and the runes it takes
// on that row as visibleRunes counts them.
type findMatch struct {
	line, start, end int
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
	m.find = &findState{cur: -1}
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
	m.find.cur = -1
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
	f.cur = ((f.index()+dir)%n + n) % n
	m.refreshViewport()
	m.showFindMatch()
}

// index is the current match's place in matches: the newest before one is
// chosen, and the last when the matches have become fewer than it.
func (f *findState) index() int {
	if f.cur < 0 || f.cur >= len(f.matches) {
		return len(f.matches) - 1
	}
	return f.cur
}

// apply finds the query in content, as the viewport is about to show it,
// keeps the current match's place, and returns content with every match
// underlined and the current one reversed.
func (f *findState) apply(content string) string {
	f.matches = findMatches(content, f.query)
	if len(f.matches) == 0 {
		return content
	}
	f.cur = f.index()
	return highlightMatches(content, f.matches, f.cur)
}

// visibleRunes is what a drawn row shows, rune by rune, with the byte
// offsets each rune starts and ends at in the row. It walks the row with
// the state machine ansi.Strip uses, so what it calls visible is what
// Strip keeps: printable characters, control characters such as a tab,
// and whole UTF-8 runes, with escape sequences skipped. (On bytes that
// are not UTF-8 the two part: Strip collects a rune's length of bytes
// blindly. The transcript holds none, since every event arrives as JSON.)
// Matching and
// marking both count in these runes. Cell widths are not used: a tab is
// no cells wide to ansi.StringWidth and is still a byte of the row, which
// is how measuring in cells and cutting in bytes came apart.
func visibleRunes(row string) (runes []rune, starts, ends []int) {
	pstate := parser.GroundState
	for i := 0; i < len(row); {
		state, action := parser.Table.Transition(pstate, row[i])
		switch {
		case state == parser.Utf8State:
			r, size := utf8.DecodeRuneInString(row[i:])
			runes = append(runes, r)
			starts = append(starts, i)
			ends = append(ends, i+size)
			i += size
			pstate = parser.GroundState
			continue
		case action == parser.PrintAction || action == parser.ExecuteAction:
			runes = append(runes, rune(row[i]))
			starts = append(starts, i)
			ends = append(ends, i+1)
		}
		pstate = state
		i++
	}
	return runes, starts, ends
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
		text, _, _ := visibleRunes(row)
		folded := foldRunes(string(text))
		for i := 0; i+len(q) <= len(folded); i++ {
			if !runesEqual(folded[i:i+len(q)], q) {
				continue
			}
			out = append(out, findMatch{line: li, start: i, end: i + len(q)})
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

// highlightMatches puts the marks into content's rows, around the bytes
// each match takes, which stay as they were: the row's own escapes are all
// kept, so what follows a mark has the style it had, and nothing is reset.
// An escape inside a match (a style changing within the word) is kept too,
// with the mark put back after it, in case it ended the mark's attribute.
func highlightMatches(content string, matches []findMatch, current int) string {
	rows := strings.Split(content, "\n")
	byLine := map[int][]int{}
	for i, mt := range matches {
		byLine[mt.line] = append(byLine[mt.line], i)
	}
	for li, idx := range byLine {
		row := rows[li]
		_, starts, ends := visibleRunes(row)
		var b strings.Builder
		prev := 0
		for _, i := range idx {
			mt := matches[i]
			on, off := findMarkOn, findMarkOff
			if i == current {
				on, off = findCurrentOn, findCurrentOff
			}
			b.WriteString(row[prev:starts[mt.start]])
			b.WriteString(on)
			for k := mt.start; k < mt.end; k++ {
				if k > mt.start && starts[k] > ends[k-1] {
					b.WriteString(row[ends[k-1]:starts[k]])
					b.WriteString(on)
				}
				b.WriteString(row[starts[k]:ends[k]])
			}
			b.WriteString(off)
			prev = ends[mt.end-1]
		}
		b.WriteString(row[prev:])
		rows[li] = b.String()
	}
	return strings.Join(rows, "\n")
}

// showFindMatch scrolls the transcript to the current match when it is
// off screen, a third of the way down, so the lines before it show too.
func (m *Model) showFindMatch() {
	f := m.find
	if f == nil || len(f.matches) == 0 {
		return
	}
	line := f.matches[f.index()].line
	top := m.viewport.YOffset()
	h := m.viewport.Height()
	if line >= top && line < top+h {
		return
	}
	m.viewport.SetYOffset(max(0, line-h/3))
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
