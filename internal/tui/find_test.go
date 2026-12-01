package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"localcode/internal/events"
)

// findModel is a sized model whose transcript holds lines, one entry each.
func findModel(t *testing.T, lines ...string) Model {
	t.Helper()
	m := newTestModel()
	upd, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m = upd.(Model)
	for _, l := range lines {
		m.appendLocal(l)
	}
	m.refreshViewport()
	return m
}

// key sends one key press through Update, as the program would.
func findKey(t *testing.T, m Model, k tea.KeyPressMsg) Model {
	t.Helper()
	upd, _ := m.Update(k)
	return upd.(Model)
}

func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m = findKey(t, m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

var (
	ctrlF     = tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl}
	enterKey  = tea.KeyPressMsg{Code: tea.KeyEnter}
	escKey    = tea.KeyPressMsg{Code: tea.KeyEscape}
	downKey   = tea.KeyPressMsg{Code: tea.KeyDown}
	backspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
)

// currentRow is the viewport row holding the reversed mark, unstyled.
func currentRow(m Model) string {
	for _, row := range strings.Split(m.viewport.GetContent(), "\n") {
		if strings.Contains(row, "\x1b[7m") {
			return ansi.Strip(row)
		}
	}
	return ""
}

// Ctrl+F opens a find under the prompt box. What is typed goes to the find,
// not the prompt box, the newest match is the current one, and Enter goes
// to older ones and Down to newer, round at either end.
func TestCtrlFFindsAWordFromTheNewestEnd(t *testing.T) {
	m := findModel(t, "first needle here", "nothing", "second Needle there", "third NEEDLE last")
	m = findKey(t, m, ctrlF)
	if m.find == nil {
		t.Fatal("Ctrl+F did not open the find")
	}
	m = typeText(t, m, "needle")
	if m.input.Value() != "" {
		t.Errorf("the find's text reached the prompt box: %q", m.input.Value())
	}
	if got := len(m.find.matches); got != 3 {
		t.Fatalf("found %d matches, want 3 (case ignored)", got)
	}
	if line := ansi.Strip(m.findLine()); !strings.Contains(line, "find: needle") || !strings.Contains(line, "3 of 3") {
		t.Errorf("the find line reads %q", line)
	}
	if row := currentRow(m); !strings.Contains(row, "third NEEDLE last") {
		t.Errorf("the current match is on %q, want the newest", row)
	}

	m = findKey(t, m, enterKey)
	if row := currentRow(m); !strings.Contains(row, "second Needle there") {
		t.Errorf("Enter moved to %q, want the next older", row)
	}
	m = findKey(t, m, enterKey)
	m = findKey(t, m, enterKey)
	if row := currentRow(m); !strings.Contains(row, "third NEEDLE last") {
		t.Errorf("Enter past the oldest moved to %q, want round to the newest", row)
	}
	m = findKey(t, m, downKey)
	if row := currentRow(m); !strings.Contains(row, "first needle here") {
		t.Errorf("Down past the newest moved to %q, want round to the oldest", row)
	}

	// Every match is marked, and the stored transcript holds no styling.
	if n := strings.Count(m.viewport.GetContent(), findMarkOn); n != 2 {
		t.Errorf("%d other matches underlined, want 2", n)
	}
	if strings.Contains(m.transcriptText(), "\x1b[") {
		t.Error("the find's marks reached the stored transcript")
	}
}

// Esc puts the find away with its marks, and typing goes to the prompt
// box again. Ctrl+C closes the find rather than the program.
func TestEscAndCtrlCCloseTheFind(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{escKey, {Code: 'c', Mod: tea.ModCtrl}} {
		m := findModel(t, "a needle")
		m = findKey(t, m, ctrlF)
		m = typeText(t, m, "needle")
		upd, cmd := m.Update(k)
		m = upd.(Model)
		if m.find != nil {
			t.Fatalf("%s left the find open", k)
		}
		if cmd != nil {
			if msg := cmd(); msg != nil {
				if _, quit := msg.(tea.QuitMsg); quit {
					t.Fatalf("%s with a find open quit the program", k)
				}
			}
		}
		if strings.Contains(m.viewport.GetContent(), "\x1b[7m") {
			t.Errorf("%s left the marks behind", k)
		}
		m = typeText(t, m, "hi")
		if m.input.Value() != "hi" {
			t.Errorf("after %s typing went to %q, want the prompt box", k, m.input.Value())
		}
	}
}

// Backspace edits the word, and a word with no match says so.
func TestTheFindSaysWhenNothingMatches(t *testing.T) {
	m := findModel(t, "alpha")
	m = findKey(t, m, ctrlF)
	m = typeText(t, m, "alpz")
	if line := ansi.Strip(m.findLine()); !strings.Contains(line, "no match") {
		t.Errorf("the find line reads %q", line)
	}
	m = findKey(t, m, backspace)
	m = findKey(t, m, backspace)
	if m.find.query != "al" || len(m.find.matches) != 1 {
		t.Errorf("after two Backspaces the query is %q with %d matches", m.find.query, len(m.find.matches))
	}
}

// A match off screen is scrolled to, with lines before it showing.
func TestTheFindScrollsToAMatchOffScreen(t *testing.T) {
	lines := []string{"the needle is up here"}
	for i := range 60 {
		lines = append(lines, fmt.Sprintf("filler %d", i))
	}
	m := findModel(t, lines...)
	if !m.viewport.AtBottom() {
		t.Fatal("the transcript did not start at the bottom")
	}
	m = findKey(t, m, ctrlF)
	m = typeText(t, m, "needle")
	top := m.viewport.YOffset()
	at := m.find.at.line
	if at < top || at >= top+m.viewport.Height() {
		t.Errorf("the match on row %d is not on screen (rows %d to %d)", at, top, top+m.viewport.Height()-1)
	}
}

// A wide character before a match moves its mark by its width in cells,
// not by its count of runes or bytes.
func TestAMatchAfterWideCharactersIsMarkedWhereItIsDrawn(t *testing.T) {
	got := findMatches("한글 Needle", "needle")
	if len(got) != 1 || got[0].col != 5 || got[0].width != 6 {
		t.Fatalf("matches %+v, want one at cell 5, 6 wide", got)
	}
	row := highlightMatches("한글 Needle", got, got[0])
	if ansi.Strip(row) != "한글 Needle" {
		t.Errorf("marking changed the text: %q", ansi.Strip(row))
	}
	if !strings.Contains(row, "Needle") || strings.Index(row, "\x1b[7m") != len("한글 ") {
		t.Errorf("the mark is not on the word: %q", row)
	}
}

// What follows a mark on its row keeps the style it had.
func TestTextAfterAMarkKeepsItsStyle(t *testing.T) {
	row := "\x1b[1mbold needle tail\x1b[m"
	ms := findMatches(row, "needle")
	out := highlightMatches(row, ms, ms[0])
	after := out[strings.Index(out, "needle")+len("needle"):]
	if !strings.Contains(after, "\x1b[1m") || !strings.Contains(after, " tail") {
		t.Errorf("the text after the mark lost its bold: %q", out)
	}
}

// The find never sits over a question: Ctrl+F does not open while one is
// on screen, and one arriving closes it, so the answer's letters are not
// taken for a word to find.
func TestTheFindGivesWayToAQuestion(t *testing.T) {
	m := findModel(t, "a needle")
	m = findKey(t, m, ctrlF)
	m = typeText(t, m, "nee")
	m.applyEvent(events.Event{Type: events.TypePermissionRequest, Data: map[string]any{
		"id": "p1", "tool": "bash", "description": "run: ls", "rule": "ls",
	}})
	if m.find != nil {
		t.Fatal("a permission request left the find open")
	}
	m = findKey(t, m, ctrlF)
	if m.find != nil {
		t.Error("Ctrl+F opened a find over a permission request")
	}
}

// Switching conversation closes the find: its matches were in the one
// being left.
func TestSwitchingConversationClosesTheFind(t *testing.T) {
	m := findModel(t, "a needle")
	m = findKey(t, m, ctrlF)
	upd, _ := m.Update(sessionSwitchedMsg{sessionID: "s2", agent: "general-purpose", events: make(chan events.Event)})
	m = upd.(Model)
	if m.find != nil {
		t.Error("the find stayed open in another conversation")
	}
}

// A paste with the find open is the word to find, its first line, and
// does not reach the prompt box.
func TestAPasteWithTheFindOpenIsTheWord(t *testing.T) {
	m := findModel(t, "a needle here")
	m = findKey(t, m, ctrlF)
	upd, _ := m.Update(tea.PasteMsg{Content: "need\r\nsecond line"})
	m = upd.(Model)
	if m.find.query != "need" || len(m.find.matches) != 1 {
		t.Errorf("the paste made the query %q with %d matches", m.find.query, len(m.find.matches))
	}
	if m.input.Value() != "" {
		t.Errorf("the paste reached the prompt box: %q", m.input.Value())
	}
}
