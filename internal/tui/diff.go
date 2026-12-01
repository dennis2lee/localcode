package tui

import (
	"encoding/json"
	"fmt"
	"strings"

	"localcode/internal/events"
)

// A diff for edit and write_file tool results, for the terminal.
//
// The Web UI draws the same change as a collapsible card (see
// internal/daemon/static/js/diff.js); the terminal has no collapsible
// anything, so "collapsed" here means capped: the first toolDiffMaxLines
// rows and a count of what did not fit, so a fifty-line change does not
// push the conversation off the screen.
//
// The rows are plain text with "- "/"+" markers, stored exactly so in
// the transcript entry. No escape sequences reach the stored text —
// renderTranscript styles the entry at display time, and
// TestStylingNeverReachesTheStoredTranscript pins that rule for model
// output; the diff rows below obey it the same way.

// toolDiffMaxLines is how many diff rows one tool call may add to the
// transcript. Twenty is enough to read a real edit at a glance; past it
// the count line says how much is behind the cut.
const toolDiffMaxLines = 20

// pendingToolCall is what a tool.start leaves behind so its tool.end
// can say what changed. The end event carries no name — only the id,
// the content and the input — so without this the end handler could not
// tell an edit from a bash call.
type pendingToolCall struct {
	name  string
	input string
}

// toolDiffLine is one rendered row: removed, added, or shared context,
// or a gap: the count of shared lines between two changes of a file
// diff, which is not a line of the file.
type toolDiffLine struct {
	kind string // "del" | "add" | "ctx" | "gap"
	text string
}

// fileDiffMaxLines bounds each side of a whole-file diff, as
// diffMaxInputLines does in static/js/diff.js: the diff is quadratic, and
// 400 by 400 is 160,000 cells.
const fileDiffMaxLines = 400

// diffFileLines is a line diff of two whole files, for a write_file that
// replaced one. diffToolLines' one block is right for an edit, whose texts
// are the changed region; for a file rewritten with two lines changed a
// hundred lines apart it would mark all hundred removed and added. This
// matches lines by their longest common subsequence instead. Each change
// keeps one shared line of context on each side, and a run of shared
// lines between two changes is one gap row with its count. Mirrors
// diffFileLines in static/js/diff.js. Nil past the bound, or with no
// change.
func diffFileLines(oldText, newText string) []toolDiffLine {
	a := fileLines(oldText)
	b := fileLines(newText)
	if len(a) > fileDiffMaxLines || len(b) > fileDiffMaxLines {
		return nil
	}
	w := len(b) + 1
	// lcs[i*w+j] is the length of the longest common subsequence of
	// a[i:] and b[j:].
	lcs := make([]uint16, (len(a)+1)*w)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			} else {
				lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
			}
		}
	}
	var ops []toolDiffLine
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			ops = append(ops, toolDiffLine{kind: "ctx", text: a[i]})
			i++
			j++
		case j >= len(b) || (i < len(a) && lcs[(i+1)*w+j] >= lcs[i*w+j+1]):
			ops = append(ops, toolDiffLine{kind: "del", text: a[i]})
			i++
		default:
			ops = append(ops, toolDiffLine{kind: "add", text: b[j]})
			j++
		}
	}
	return diffHunks(ops)
}

// fileLines is a file's lines. An empty file has none, and the line end
// after the last line ends that line rather than starting another, so
// neither is drawn as a line nobody wrote. Two files that differ only in
// that last line end have the same lines, and show no diff.
func fileLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// diffHunks keeps each change with one shared line on either side, drops
// the shared lines before the first change and after the last, and counts
// the rest in a gap row, unless the rest is one line, which is shown. No
// change at all is no rows.
func diffHunks(ops []toolDiffLine) []toolDiffLine {
	changed := func(k int) bool { return k >= 0 && k < len(ops) && ops[k].kind != "ctx" }
	first, last := -1, -1
	keep := make([]bool, len(ops))
	for k := range ops {
		keep[k] = changed(k) || changed(k-1) || changed(k+1)
		if keep[k] {
			if first < 0 {
				first = k
			}
			last = k
		}
	}
	// Nothing kept is nothing changed: a shared line is kept only beside
	// a change.
	if first < 0 {
		return nil
	}
	// One shared line between two kept ones is shown, not counted: the
	// count would take its row.
	for k := first + 1; k < last; k++ {
		if !keep[k] && keep[k-1] && keep[k+1] {
			keep[k] = true
		}
	}
	var out []toolDiffLine
	skipped := 0
	for k := first; k <= last; k++ {
		if !keep[k] {
			skipped++
			continue
		}
		if skipped > 0 {
			noun := "lines"
			if skipped == 1 {
				noun = "line"
			}
			out = append(out, toolDiffLine{kind: "gap", text: fmt.Sprintf("⋯ %d unchanged %s", skipped, noun)})
			skipped = 0
		}
		out = append(out, ops[k])
	}
	return out
}

// diffToolLines reduces two texts to removed/added rows with their
// shared head and tail kept as one line of context each. Only the
// common prefix and suffix are trimmed and the middle is one removed
// block followed by one added block, rather than a full LCS: an edit's
// old_string/new_string are the changed region itself, so the middle IS
// the change, and the linear scan stays honest on inputs where a
// quadratic diff would not. Mirrors diffLines in static/js/diff.js.
func diffToolLines(oldText, newText string) []toolDiffLine {
	oldL := strings.Split(oldText, "\n")
	newL := strings.Split(newText, "\n")
	head := 0
	for head < len(oldL) && head < len(newL) && oldL[head] == newL[head] {
		head++
	}
	tail := 0
	for tail < len(oldL)-head && tail < len(newL)-head &&
		oldL[len(oldL)-1-tail] == newL[len(newL)-1-tail] {
		tail++
	}
	var out []toolDiffLine
	if head > 0 {
		out = append(out, toolDiffLine{kind: "ctx", text: oldL[head-1]})
	}
	for _, t := range oldL[head : len(oldL)-tail] {
		out = append(out, toolDiffLine{kind: "del", text: t})
	}
	for _, t := range newL[head : len(newL)-tail] {
		out = append(out, toolDiffLine{kind: "add", text: t})
	}
	if tail > 0 {
		out = append(out, toolDiffLine{kind: "ctx", text: oldL[len(oldL)-tail]})
	}
	// All shared: the tool reported an edit that changed nothing.
	// No rows, so the caller adds no entry.
	changed := false
	for _, r := range out {
		if r.kind != "ctx" {
			changed = true
			break
		}
	}
	if !changed {
		return nil
	}
	return out
}

// editToolDiff decides whether a finished tool call gets a diff, and
// what it shows. name and inputJSON identify the call, result is the
// result text, read only for the created/replaced distinction write.go
// draws. A replaced file cannot be shown: the result carries counts
// ("it had 340 line(s), it now has 12") and the input carries only the
// new text, so the before half is nowhere the client can reach without
// a wire change — and that wire change belongs in its own task, not
// here. Mirrors editDiffForTool in static/js/diff.js.
//
// before is a replaced file's old text, when the tool.end event carried
// it (since v0.184.0): with it, a replaced file is diffed line by line.
func editToolDiff(name, inputJSON, result string, before *string) []toolDiffLine {
	// Pointers rather than strings: presence matters apart from value.
	// An edit of "" to "" is a no-change the trim above already
	// answers, but a missing key means this was not an edit-shaped
	// call at all, and a plain string decode mistakes one for the
	// other.
	var input struct {
		OldString *string `json:"old_string"`
		NewString *string `json:"new_string"`
		Content   *string `json:"content"`
	}
	if err := json.Unmarshal([]byte(inputJSON), &input); err != nil {
		return nil
	}
	switch name {
	case "edit":
		if input.OldString == nil || input.NewString == nil {
			return nil
		}
		return diffToolLines(*input.OldString, *input.NewString)
	case "write_file":
		if input.Content == nil {
			return nil
		}
		if before != nil {
			return diffFileLines(*before, *input.Content)
		}
		if !strings.HasPrefix(result, "created ") {
			return nil
		}
		// The file's lines, as a replaced file's are counted, and the same
		// bound as the Web UI's.
		lines := fileLines(*input.Content)
		if len(lines) > fileDiffMaxLines {
			return nil
		}
		out := make([]toolDiffLine, 0, len(lines))
		for _, t := range lines {
			out = append(out, toolDiffLine{kind: "add", text: t})
		}
		return out
	default:
		return nil
	}
}

// renderToolDiff lays rows out as stored transcript text: "- " before a
// removed line, "+ " before an added one, two spaces before context.
// Capped at toolDiffMaxLines rows with a count of what did not fit, the
// terminal's version of the Web UI card starting collapsed.
func renderToolDiff(rows []toolDiffLine) string {
	shown := rows
	more := 0
	if len(rows) > toolDiffMaxLines {
		shown = rows[:toolDiffMaxLines]
		more = len(rows) - toolDiffMaxLines
	}
	out := make([]string, 0, len(shown)+1)
	for _, r := range shown {
		// A row is a file's text, and goes to the terminal as it is drawn:
		// an escape sequence in the file would act there, clearing the
		// screen or moving the cursor. So every character a screen acts
		// on is drawn as its escape, as a permission prompt draws one
		// (events.VisibleText). A carriage return ending a line is the
		// file's CRLF line end, and is dropped.
		text := events.VisibleText(strings.TrimSuffix(r.text, "\r"))
		switch r.kind {
		case "del":
			out = append(out, "- "+text)
		case "add":
			out = append(out, "+ "+text)
		case "gap":
			out = append(out, r.text)
		default:
			out = append(out, "  "+text)
		}
	}
	if more > 0 {
		out = append(out, fmt.Sprintf("… (%d more diff lines, not shown)", more))
	}
	return strings.Join(out, "\n")
}
