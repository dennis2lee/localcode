package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// stripTestANSI removes the escape sequences the renderer adds, so these
// tests assert on what the reader was told rather than on the styling.
func stripTestANSI(s string) string {
	return mdANSIRe.ReplaceAllString(s, "")
}

// A document exercising every construct has to come out with each one
// visibly rendered and none of the source markers left over.
func TestModelMarkdownRendersADocumentExercisingEveryConstruct(t *testing.T) {
	doc := "# Heading\n\n" +
		"Some **bold** and *italic* with `inline` code.\n\n" +
		"- one\n" +
		"  - nested\n" +
		"1. first\n" +
		"2. second\n\n" +
		"```go\nfunc main() {}\n```\n\n" +
		"```\nplain block\n```\n\n" +
		"Use ``code with `backticks` inside`` here.\n\n" +
		"See [the docs](https://example.com/a) for more.\n\n" +
		"> quoted\n\n" +
		"---\n"
	got := renderModelMarkdown(doc, 80)
	plain := stripTestANSI(got)

	for _, want := range []string{
		"Heading",
		"• one",
		"nested",
		"1. first",
		"func main() {}",
		"plain block",
		"code with `backticks` inside",
		"quoted",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("rendered document has no %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "# Heading") {
		t.Errorf("heading marker leaked into the output:\n%s", plain)
	}
	if strings.Contains(plain, "```") {
		t.Errorf("fence markers leaked into the output:\n%s", plain)
	}
	if strings.Contains(plain, "[the docs](https://example.com/a)") {
		t.Errorf("link stayed literal instead of rendering:\n%s", plain)
	}
	if !strings.Contains(plain, strings.Repeat("─", 10)) {
		t.Errorf("rule did not render as a line:\n%s", plain)
	}
	if !strings.Contains(plain, "the docs (https://example.com/a)") {
		t.Errorf("link did not render as text plus destination:\n%s", plain)
	}
	// Nested means indented further than its parent.
	oneAt := strings.Index(plain, "• one")
	nestedAt := strings.Index(plain, "nested")
	if oneAt < 0 || nestedAt < 0 || nestedAt < oneAt {
		t.Fatalf("list order wrong:\n%s", plain)
	}
	indentOf := func(idx int) int {
		start := strings.LastIndex(plain[:idx], "\n") + 1
		line := plain[start:]
		if end := strings.Index(line, "\n"); end >= 0 {
			line = line[:end]
		}
		return len(line) - len(strings.TrimLeft(line, " "))
	}
	if indentOf(nestedAt) <= indentOf(oneAt) {
		t.Errorf("nested item is not indented past its parent:\n%s", plain)
	}
	// The render is styled, not plain text.
	if !strings.Contains(got, "\x1b[") {
		t.Errorf("no styling reached the terminal render:\n%q", got)
	}
}

// Text that is not markdown must come through word for word: identifiers
// with underscores, shell variables, prices, and pipes are prose, and a
// renderer that decorates them is corrupting the reply.
func TestTextThatIsNotMarkdownComesThroughUnharmed(t *testing.T) {
	doc := "call read_file then write_file now\n" +
		"the cost is $5 and $PATH is set\n" +
		"a|b is alternation, not a table\n" +
		"just a plain sentence here"
	got := stripTestANSI(renderModelMarkdown(doc, 80))
	// Every word survives in order, with nothing added and nothing
	// decorated: identifiers keep their underscores, dollars stay
	// dollars, and no markdown marker appears from nowhere.
	if strings.Join(strings.Fields(stripTestANSI(got)), " ") != strings.Join(strings.Fields(doc), " ") {
		t.Errorf("plain text was changed:\n got: %q\nwant words: %q", got, doc)
	}
	for _, probe := range []string{"read_file", "write_file", "$5", "$PATH", "a|b"} {
		if !strings.Contains(got, probe) {
			t.Errorf("plain text lost %q:\n%s", probe, got)
		}
	}
	if strings.Contains(renderModelMarkdown(doc, 80), "**") {
		t.Errorf("styling markers leaked into plain text")
	}
}

// Styling is paint on the screen, not content: the entry the transcript
// keeps — the same bytes a log file receives — must carry no escape
// sequences after a render.
func TestStylingNeverReachesTheStoredTranscript(t *testing.T) {
	m := newTestModel()
	m.appendModelDelta("# Title\n\nSome **bold** text with `code`.\n")
	m.endModelStream("# Title\n\nSome **bold** text with `code`.\n")
	_ = renderTranscript(m.transcript, 80)
	for _, e := range m.transcript {
		if strings.Contains(e.text, "\x1b") {
			t.Errorf("escape sequence stored in the transcript entry: %q", e.text)
		}
	}
	if len(m.transcript) != 1 || m.transcript[0].text != "# Title\n\nSome **bold** text with `code`.\n" {
		t.Errorf("the stored entry is not the raw reply: %q", m.transcript[0].text)
	}
	if out := stripTestANSI(renderTranscript(m.transcript, 80)); !strings.Contains(out, "Title") {
		t.Errorf("the styled render lost the content: %q", out)
	}
}

// A narrow window degrades the layout, never the content and never with
// a panic: prose wraps to the width while every word survives.
func TestAModelReplyDegradesOnANarrowWindow(t *testing.T) {
	doc := "a long paragraph of prose that must wrap somewhere honest\n\n- a list item with plenty of words in it\n"
	for _, width := range []int{1, 0, -5, 20, 30} {
		got := stripTestANSI(renderModelMarkdown(doc, width))
		for _, word := range []string{"paragraph", "prose", "list", "plenty"} {
			if !strings.Contains(got, word) {
				t.Errorf("width %d lost %q:\n%s", width, word, got)
			}
		}
		for _, ln := range strings.Split(got, "\n") {
			if len(ln) > 30 {
				t.Errorf("width %d left a %d-column prose line: %q", width, len(ln), ln)
			}
		}
	}
}

// Highlighting tints the control flow, strings, comments and numbers,
// and whatever it does not know passes through untouched.
func TestHighlightedCodeTintsKeywordsStringsCommentsAndNumbers(t *testing.T) {
	code := "func main() { // greet\n\ts := \"hi\"\n\tn := 42\n}"
	got := highlightCode(code, "go")
	if stripTestANSI(got) != code {
		t.Errorf("highlighting changed the code bytes:\n got: %q\nwant: %q", stripTestANSI(got), code)
	}
	if !strings.Contains(got, "\x1b[") {
		t.Errorf("no tinting was applied:\n%q", got)
	}
	// An unknown language still colours strings and comments, and a
	// non-keyword is never tinted as one.
	plain := highlightCode("x := 1 // uno", "klingon")
	if stripTestANSI(plain) != "x := 1 // uno" {
		t.Errorf("unknown language changed the code: %q", stripTestANSI(plain))
	}
	if strings.Contains(highlightCode("format := 1", "go"), mdKeywordStyle.Render("format")) {
		t.Error("a word merely containing a keyword was tinted as one")
	}
}

// A reply still streaming has no closing fence; it renders as code
// anyway rather than leaving literal backticks on screen.
func TestAnUnterminatedFenceStillRendersAsCode(t *testing.T) {
	got := stripTestANSI(renderModelMarkdown("```go\nfunc main() {", 80))
	if strings.Contains(got, "```") {
		t.Errorf("fence marker leaked into the output: %q", got)
	}
	if !strings.Contains(got, "func main() {") {
		t.Errorf("the block content is missing: %q", got)
	}
}

// LaTeX meant as a symbol unwraps; dollars that are dollars and real
// formulae stay exactly as written.
func TestMathUnwrapsSymbolsAndLeavesTheRestAlone(t *testing.T) {
	if got := stripTestANSI(renderModelMarkdown(`a $\rightarrow$ b`, 80)); got != "a → b" {
		t.Errorf("symbol not unwrapped: %q", got)
	}
	for _, s := range []string{"it costs $5", "echo $PATH"} {
		if got := stripTestANSI(renderModelMarkdown(s, 80)); got != s {
			t.Errorf("ordinary dollars touched: %q", got)
		}
	}
}

// A line with bold, italic, inline code and then a link renders each one,
// and nothing else. The link used to be matched from the "[" of the bold's
// escape sequence, so the whole line came out as escape codes and letters,
// with the inline-code placeholder showing.
func TestALineMixingSpansAndALinkRendersCleanly(t *testing.T) {
	got := renderModelMarkdown("A **bold**, *italic*, `code` and [link](https://example.com).", 80)
	if plain := stripTestANSI(got); plain != "A bold, italic, code and link (https://example.com)." {
		t.Errorf("rendered as %q", plain)
	}
	if strings.ContainsRune(got, 0) || strings.Contains(got, "\x1b\x1b") {
		t.Errorf("a placeholder or a broken sequence reached the screen: %q", got)
	}
}

// Blocks are separated by a blank line, as the reply wrote them.
func TestBlocksKeepTheBlankLinesBetweenThem(t *testing.T) {
	got := stripTestANSI(renderModelMarkdown("# Title\n\nA paragraph.\n\n- one\n- two\n\nAfter the list.", 80))
	want := "Title\n\nA paragraph.\n\n• one\n• two\n\nAfter the list."
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A style inside another is drawn with both, and the outer one is still
// in force after the inner one ends.
func TestAStyleInsideAnotherDoesNotCancelIt(t *testing.T) {
	got := renderModelMarkdown("**bold *both* still**", 80)
	if stripTestANSI(got) != "bold both still" {
		t.Fatalf("rendered as %q", stripTestANSI(got))
	}
	both := lipgloss.NewStyle().Bold(true).Italic(true).Render("both")
	still := lipgloss.NewStyle().Bold(true).Render(" still")
	if !strings.Contains(got, both) || !strings.Contains(got, still) {
		t.Errorf("the styles were not composed per run: %q", got)
	}
}

// A GFM table is drawn as a box with its columns aligned, inside the width.
func TestATableIsDrawnAsABox(t *testing.T) {
	doc := "| Name | Count |\n|:--|--:|\n| alpha | 1 |\n| beta, longer | 22 |\n| 이름 | 333 |"
	got := stripTestANSI(renderModelMarkdown(doc, 60))
	for _, want := range []string{
		"┌──────────────┬───────┐",
		"│ Name         │ Count │",
		"├──────────────┼───────┤",
		"│ alpha        │     1 │",
		"│ beta, longer │    22 │",
		"│ 이름         │   333 │",
		"└──────────────┴───────┘",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the table has no line %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "|---") || strings.Contains(got, "| alpha") {
		t.Errorf("the source table came through:\n%s", got)
	}
}

// A table wider than the window wraps its cells, and every line keeps
// inside the width, a long address included.
func TestAWideTableWrapsItsCellsInsideTheWidth(t *testing.T) {
	doc := "| a | b |\n|---|---|\n| short | a cell with many words that cannot fit on one line here |\n| x | https://example.com/a/very/long/path/that/keeps/going/on |"
	got := stripTestANSI(renderModelMarkdown(doc, 40))
	for _, ln := range strings.Split(got, "\n") {
		if w := ansi.StringWidth(ln); w > 40 {
			t.Errorf("a %d-cell line in a 40-cell window: %q", w, ln)
		}
	}
	joined := strings.Join(strings.Fields(strings.NewReplacer("│", " ", "┌", " ", "┐", " ", "└", " ", "┘", " ", "├", " ", "┤", " ", "┬", " ", "┴", " ", "┼", " ", "─", "").Replace(got)), "")
	if !strings.Contains(joined, "https://example.com/a/very/long/path/that/keeps/going/on") {
		t.Errorf("the address lost characters:\n%s", got)
	}
}

// A table whose columns cannot share the width is drawn one block per row,
// a header and its value on each line.
func TestATableTooWideForItsColumnsIsDrawnRowByRow(t *testing.T) {
	doc := "| first column | second column | third column | fourth column |\n|---|---|---|---|\n| alpha | beta | gamma | delta |"
	got := stripTestANSI(renderModelMarkdown(doc, 24))
	for _, want := range []string{"first column: alpha", "second column: beta", "fourth column: delta"} {
		if !strings.Contains(got, want) {
			t.Errorf("no line %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "┌") {
		t.Errorf("a box was drawn that cannot fit:\n%s", got)
	}
}

// Escapes, hard line breaks, strikethrough and task items, which the
// renderer used to leave as typed.
func TestEscapesBreaksStrikethroughAndTasks(t *testing.T) {
	cases := map[string]string{
		"a \\*literal\\* star":           "a *literal* star",
		"2 * 3 * 4":                      "2 * 3 * 4",
		"line one  \nline two":           "line one\nline two",
		"~~gone~~ kept":                  "gone kept",
		"- [ ] todo\n- [x] done":         "• ☐ todo\n• ☑ done",
		"see https://example.com/x now":  "see https://example.com/x now",
		"a path C:\\Users\\x stays":      "a path C:\\Users\\x stays",
		"code `a\\*b` keeps the slash":   "code a\\*b keeps the slash",
		"![chart](https://x.y/c.png)":    "[chart] (https://x.y/c.png)",
		"<b>tags</b> are shown as typed": "<b>tags</b> are shown as typed",
	}
	for src, want := range cases {
		if got := stripTestANSI(renderModelMarkdown(src, 80)); got != want {
			t.Errorf("%q rendered as %q, want %q", src, got, want)
		}
	}
	if got := renderModelMarkdown("~~gone~~", 80); !strings.Contains(got, lipgloss.NewStyle().Strikethrough(true).Render("gone")) {
		t.Errorf("strikethrough was not drawn: %q", got)
	}
}

// A control character in the reply never reaches the terminal, which would
// obey an escape sequence rather than show it.
func TestControlCharactersNeverReachTheTerminal(t *testing.T) {
	got := renderModelMarkdown("plain \x1b[31mred\x1b[0m and a bell\a here", 80)
	if strings.Contains(got, "\x1b[31m") || strings.ContainsRune(got, '\a') {
		t.Errorf("a control sequence from the reply is in the render: %q", got)
	}
	if stripTestANSI(got) != "plain [31mred[0m and a bell here" {
		t.Errorf("rendered as %q", stripTestANSI(got))
	}
}

// Math is unwrapped in prose and left alone in code, where the dollars
// and backslashes are the code.
func TestMathIsLeftAloneInsideCode(t *testing.T) {
	if got := stripTestANSI(renderModelMarkdown("use `$\\alpha$` for a", 80)); got != "use $\\alpha$ for a" {
		t.Errorf("math in inline code was rewritten: %q", got)
	}
	if got := stripTestANSI(renderModelMarkdown("```\necho $\\rightarrow$\n```", 80)); !strings.Contains(got, "echo $\\rightarrow$") {
		t.Errorf("math in a code block was rewritten: %q", got)
	}
}

// A string still streaming that ends in a backslash does not take the
// highlighter past the end of the code.
func TestAStringEndingInABackslashDoesNotPanic(t *testing.T) {
	for _, code := range []string{"x := \"abc\\", "s = '\\", "`\\"} {
		if got := stripTestANSI(highlightCode(code, "go")); got != code {
			t.Errorf("highlighting changed %q to %q", code, got)
		}
	}
}
