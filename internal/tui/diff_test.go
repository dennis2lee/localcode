package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"localcode/internal/events"
)

// Driving one tool call through the event handlers below is the
// requirement, not the implementation: a reader of the transcript
// learns what an edit changed from the "- "/"+" rows, whatever
// function computes them.
func applyToolCall(m *Model, id, name, input, content string, isError bool) {
	m.applyEvent(events.Event{Type: events.TypeToolStart, Data: map[string]any{
		"tool_use_id": id, "name": name, "input": input,
	}})
	m.applyEvent(events.Event{Type: events.TypeToolEnd, Data: map[string]any{
		"tool_use_id": id, "content": content, "is_error": isError,
	}})
}

func TestAnEditLeavesAMinusPlusDiffInTheTranscript(t *testing.T) {
	m := newTestModel()
	applyToolCall(&m, "e1", "edit",
		`{"path":"main.go","old_string":"x := 1\n","new_string":"x := 2\n"}`,
		"replaced 1 occurrence(s) in main.go", false)
	got := m.transcriptText()
	if !strings.Contains(got, "- x := 1") {
		t.Errorf("transcript has no removed line:\n%s", got)
	}
	if !strings.Contains(got, "+ x := 2") {
		t.Errorf("transcript has no added line:\n%s", got)
	}
}

func TestAToolDiffCoversBeforeAndAfterAroundTheChange(t *testing.T) {
	for _, tc := range []struct {
		name     string
		old, new string
		want     []string
	}{
		{"a one-line swap", "a\nOLD\nb", "a\nNEW\nb",
			[]string{"  a", "- OLD", "+ NEW", "  b"}},
		{"a pure addition", "a\nb", "a\nNEW\nb",
			[]string{"  a", "+ NEW", "  b"}},
		{"a pure removal", "a\nOLD\nb", "a\nb",
			[]string{"  a", "- OLD", "  b"}},
		{"new content at the end", "a", "a\nb",
			[]string{"  a", "+ b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := diffToolLines(tc.old, tc.new)
			var got []string
			for _, r := range rows {
				mark := "  "
				if r.kind == "del" {
					mark = "- "
				} else if r.kind == "add" {
					mark = "+ "
				}
				got = append(got, mark+r.text)
			}
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("diff = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNoDiffWhenThereIsNothingToShow(t *testing.T) {
	for _, tc := range []struct {
		name             string
		tool             string
		input            string
		content          string
		isError          bool
		wantTranscript   string
		wantNoTranscript string
	}{
		{
			"a failed edit changed nothing",
			"edit", `{"path":"m.go","old_string":"a","new_string":"b"}`,
			"old_string not found in m.go", true,
			"▸ edit", "- a",
		},
		{
			"a replaced file whose old text was not carried",
			"write_file", `{"path":"o.go","content":"package main\n"}`,
			"replaced o.go entirely: it had 340 line(s), it now has 1 (13 bytes). Everything the file previously held is gone.", false,
			"▸ write_file", "+ package main",
		},
		{
			"other tools never diff",
			"bash", `{"command":"go test ./..."}`,
			"ok", false,
			"▸ bash", "- ",
		},
		{
			"an edit that changed nothing",
			"edit", `{"path":"s.go","old_string":"x","new_string":"x"}`,
			"replaced 1 occurrence(s) in s.go", false,
			"▸ edit", "- x",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestModel()
			applyToolCall(&m, "c1", tc.tool, tc.input, tc.content, tc.isError)
			got := m.transcriptText()
			if !strings.Contains(got, tc.wantTranscript) {
				t.Errorf("transcript = %q, want it to hold %q", got, tc.wantTranscript)
			}
			if strings.Contains(got, tc.wantNoTranscript) {
				t.Errorf("transcript = %q, want no %q in it", got, tc.wantNoTranscript)
			}
		})
	}
}

func TestACreatedFileShowsItsLinesAsAdded(t *testing.T) {
	m := newTestModel()
	applyToolCall(&m, "w1", "write_file",
		`{"path":"new.go","content":"package main\n\nfunc main() {}\n"}`,
		"created new.go: 3 line(s), 29 bytes", false)
	got := m.transcriptText()
	for _, want := range []string{"+ package main", "+ func main() {}"} {
		if !strings.Contains(got, want) {
			t.Errorf("transcript = %q, want it to hold %q", got, want)
		}
	}
	if strings.Contains(got, "- ") {
		t.Errorf("transcript = %q, want no removed lines for a new file", got)
	}
}

func TestAFiftyLineDiffDoesNotPushTheConversationOffTheScreen(t *testing.T) {
	var oldL, newL []string
	for i := 0; i < 50; i++ {
		oldL = append(oldL, fmt.Sprintf("old %d", i))
		newL = append(newL, fmt.Sprintf("new %d", i))
	}
	m := newTestModel()
	applyToolCall(&m, "e1", "edit",
		fmt.Sprintf(`{"path":"big.go","old_string":%q,"new_string":%q}`,
			strings.Join(oldL, "\n"), strings.Join(newL, "\n")),
		"replaced 1 occurrence(s) in big.go", false)
	got := m.transcriptText()
	lines := strings.Count(got, "\n")
	if lines > toolDiffMaxLines+4 {
		t.Errorf("transcript grew by %d lines for one edit, want at most %d plus the count line", lines, toolDiffMaxLines)
	}
	if !strings.Contains(got, "more diff lines, not shown") {
		t.Errorf("transcript = %q, want the count of what did not fit", got)
	}
	// The cap cuts rows, not honesty: the head of the change is shown —
	// here the removed block, with the added block behind the cut.
	if !strings.Contains(got, "- old 0") {
		t.Errorf("transcript = %q, want the head of the diff before the cut", got)
	}
}

func TestADiffAddsNoStylingToTheStoredTranscript(t *testing.T) {
	m := newTestModel()
	applyToolCall(&m, "e1", "edit",
		`{"path":"m.go","old_string":"x := 1","new_string":"x := 2"}`,
		"replaced 1 occurrence(s) in m.go", false)
	_ = renderTranscript(m.transcript, 80)
	for _, e := range m.transcript {
		if strings.Contains(e.text, "\x1b") {
			t.Errorf("escape sequence stored in the transcript entry: %q", e.text)
		}
	}
}

func TestACancelledEditLeavesNothingBehindForTheNextCall(t *testing.T) {
	m := newTestModel()
	m.applyEvent(events.Event{Type: events.TypeToolStart, Data: map[string]any{
		"tool_use_id": "e1", "name": "edit",
		"input": `{"path":"m.go","old_string":"a","new_string":"b"}`,
	}})
	m.applyEvent(events.Event{Type: events.TypeTurnCancelled})
	if len(m.pendingTools) != 0 {
		t.Errorf("pendingTools = %v, want the cancelled call dropped with the turn", m.pendingTools)
	}
	// An end arriving late for a dropped call must not draw a diff for
	// whatever happens to reuse the conversation afterwards.
	m.applyEvent(events.Event{Type: events.TypeToolEnd, Data: map[string]any{
		"tool_use_id": "e1", "content": "replaced 1 occurrence(s) in m.go", "is_error": false,
	}})
	if strings.Contains(m.transcriptText(), "- a") {
		t.Errorf("transcript = %q, want no diff from a call the turn already dropped", m.transcriptText())
	}
}

func TestTwoEditsInFlightKeepTheirOwnInputs(t *testing.T) {
	m := newTestModel()
	m.applyEvent(events.Event{Type: events.TypeToolStart, Data: map[string]any{
		"tool_use_id": "e1", "name": "edit",
		"input": `{"path":"a.go","old_string":"aaa","new_string":"AAA"}`,
	}})
	m.applyEvent(events.Event{Type: events.TypeToolStart, Data: map[string]any{
		"tool_use_id": "e2", "name": "edit",
		"input": `{"path":"b.go","old_string":"bbb","new_string":"BBB"}`,
	}})
	// The second finishes first; each end must still diff its own call.
	m.applyEvent(events.Event{Type: events.TypeToolEnd, Data: map[string]any{
		"tool_use_id": "e2", "content": "replaced 1 occurrence(s) in b.go", "is_error": false,
	}})
	m.applyEvent(events.Event{Type: events.TypeToolEnd, Data: map[string]any{
		"tool_use_id": "e1", "content": "replaced 1 occurrence(s) in a.go", "is_error": false,
	}})
	got := m.transcriptText()
	for _, want := range []string{"- aaa", "+ AAA", "- bbb", "+ BBB"} {
		if !strings.Contains(got, want) {
			t.Errorf("transcript = %q, want it to hold %q", got, want)
		}
	}
}

// Since v0.184.0 a replaced file's old text rides on the tool.end event
// as "before", and the transcript diffs the two files line by line: the
// lines that changed, one shared line around each, and the shared lines
// between two changes as a count.
func TestAReplacedFileShowsTheLinesThatChanged(t *testing.T) {
	m := newTestModel()
	old := "package main\n\nfunc a() {}\nline 4\nline 5\nline 6\nline 7\nfunc b() {}\n"
	now := "package main\n\nfunc a() int { return 1 }\nline 4\nline 5\nline 6\nline 7\nfunc b() int { return 2 }\n"
	input, _ := json.Marshal(map[string]string{"path": "m.go", "content": now})
	m.applyEvent(events.Event{Type: events.TypeToolStart, Data: map[string]any{
		"tool_use_id": "w1", "name": "write_file", "input": string(input),
	}})
	m.applyEvent(events.Event{Type: events.TypeToolEnd, Data: map[string]any{
		"tool_use_id": "w1", "content": "wrote 70 bytes to m.go", "is_error": false, "before": old,
	}})
	want := strings.Join([]string{
		"  ",
		"- func a() {}",
		"+ func a() int { return 1 }",
		"  line 4",
		"⋯ 2 unchanged lines",
		"  line 7",
		"- func b() {}",
		"+ func b() int { return 2 }",
	}, "\n")
	if got := m.transcriptText(); !strings.Contains(got, want) {
		t.Errorf("transcript = %q, want the file diff:\n%s", got, want)
	}
}

// The terminal's file diff is the Web UI's: the same rows for the same
// two texts, the same bound, and nothing for no change.
func TestDiffFileLinesMatchesLinesAcrossARewrite(t *testing.T) {
	kinds := func(rows []toolDiffLine) string {
		var k []string
		for _, r := range rows {
			k = append(k, r.kind)
		}
		return strings.Join(k, ",")
	}
	if got := kinds(diffFileLines("a\nb\nc\nd", "a\nc\nd\nb")); got != "ctx,del,ctx,ctx,add" {
		t.Errorf("a moved line diffs as %s", got)
	}
	var many, changed []string
	for i := range 30 {
		many = append(many, fmt.Sprintf("l%d", i))
		switch i {
		case 10:
			changed = append(changed, "X")
		case 11:
			changed = append(changed, "Y")
		default:
			changed = append(changed, fmt.Sprintf("l%d", i))
		}
	}
	var texts []string
	for _, r := range diffFileLines(strings.Join(many, "\n"), strings.Join(changed, "\n")) {
		texts = append(texts, r.text)
	}
	if got := strings.Join(texts, ","); got != "l9,l10,l11,X,Y,l12" {
		t.Errorf("the shared lines outside the change were kept: %s", got)
	}
	if rows := diffFileLines("same\n", "same\n"); rows != nil {
		t.Errorf("no change gave rows %v", rows)
	}
	long := strings.Repeat("x\n", fileDiffMaxLines+1)
	if rows := diffFileLines(long, "x"); rows != nil {
		t.Errorf("a file past %d lines was diffed", fileDiffMaxLines)
	}
	if rows := diffFileLines(strings.Repeat("x\n", fileDiffMaxLines), "y"); rows == nil {
		t.Errorf("a file of %d lines was not diffed", fileDiffMaxLines)
	}
	// No line nobody wrote: an empty file has none, and the line end after
	// the last line is not one. Found in the v0.184.0 review.
	for _, tc := range []struct{ old, now, want string }{
		{"", "hello", "add"},
		{"", "hello\n", "add"},
		{"a", "", "del"},
		{"a\n", "", "del"},
		{"a\nb\n", "a\nc\n", "ctx,del,add"},
	} {
		if got := kinds(diffFileLines(tc.old, tc.now)); got != tc.want {
			t.Errorf("diffFileLines(%q, %q) = %s, want %s", tc.old, tc.now, got, tc.want)
		}
	}
	if rows := diffFileLines("a\n", "a"); rows != nil {
		t.Errorf("a file that lost only its last line end diffed as %v", rows)
	}
	// One shared line between two kept ones is shown rather than
	// counted, and two are counted.
	one := diffFileLines("a\nb\nc\nd\ne", "A\nb\nc\nd\nE")
	if got := kinds(one); got != "del,add,ctx,ctx,ctx,del,add" {
		t.Errorf("one shared line between two changes: %+v", one)
	}
	two := diffFileLines("a\nb\nc\nd\ne\nf", "A\nb\nc\nd\ne\nF")
	if got := kinds(two); got != "del,add,ctx,gap,ctx,del,add" || two[3].text != "⋯ 2 unchanged lines" {
		t.Errorf("two shared lines between two changes: %+v", two)
	}
}

// A created file's lines are counted as a replaced file's are: the line
// end after the last line is no line, a blank line inside the file is
// one, and past the bound there is no diff, as in the Web UI. Found in
// the second v0.184.0 review.
func TestACreatedFileIsCountedAsAReplacedOneIs(t *testing.T) {
	for _, tc := range []struct{ content, want string }{
		{"hello\n", "+ hello"},
		{"hello", "+ hello"},
		{"package main\n\nfunc main() {}\n", "+ package main\n+ \n+ func main() {}"},
	} {
		input, _ := json.Marshal(map[string]string{"path": "n.go", "content": tc.content})
		rows := editToolDiff("write_file", string(input), "created n.go", nil)
		if got := renderToolDiff(rows); got != tc.want {
			t.Errorf("created %q: %q, want %q", tc.content, got, tc.want)
		}
	}
	input, _ := json.Marshal(map[string]string{"path": "n.go", "content": strings.Repeat("x\n", fileDiffMaxLines+1)})
	if rows := editToolDiff("write_file", string(input), "created n.go", nil); rows != nil {
		t.Errorf("a created file past %d lines got %d rows", fileDiffMaxLines, len(rows))
	}
}

// A diff row is file text on the terminal: an escape sequence in the file
// is drawn as its escape, never sent to act, and a CRLF line end is not
// drawn at all. Found in the second v0.184.0 review, which also showed
// the find's marks breaking inside such a sequence.
func TestADiffRowNeverActsOnTheTerminal(t *testing.T) {
	rows := diffFileLines("keep\nold \x1b[2J line\r\n", "keep\nnew line\r\n")
	got := renderToolDiff(rows)
	if strings.ContainsAny(got, "\x1b\r") {
		t.Fatalf("a raw control reached the drawn diff: %q", got)
	}
	if !strings.Contains(got, `- old \x1b[2J line`) || !strings.Contains(got, "+ new line") {
		t.Errorf("the rows do not show the text: %q", got)
	}
}
