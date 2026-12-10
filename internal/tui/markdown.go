package tui

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Terminal rendering of model output.
//
// The source is parsed with goldmark (CommonMark, plus GitHub's tables,
// strikethrough, task lists and bare links) and drawn here from the
// syntax tree with lipgloss. It used to be a set of regular expressions
// run one after another over the text, each over what the one before had
// already styled. A link after bold text was matched from the "[" of the
// bold's escape sequence, the whole line came out as escape codes and
// letters, and the inline-code placeholder leaked onto the screen. Blank
// lines between blocks were dropped, tables came through as raw pipes,
// and escapes and emphasis rules were guesses. A parser settles the
// syntax before anything is styled. goldmark is one module with no
// dependencies of its own. glamour, which would bring chroma and its own
// look, is still not used: the look stays this file's.
//
// Two rules hold whatever changes here:
//   - This runs at display time inside renderTranscript, never at append
//     time. transcriptEntry.text stays raw markdown, the same bytes a log
//     file receives, and the escape sequences below exist only in the
//     viewport's content.
//   - Every style is applied to one run of text at a time, built from all
//     the styles in force there. Nesting one rendered style inside another
//     lets the inner reset cancel the outer style halfway along.
var (
	mdCodeStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	mdQuoteStyle   = lipgloss.NewStyle().Faint(true)
	mdRuleStyle    = lipgloss.NewStyle().Faint(true)
	mdBorderStyle  = lipgloss.NewStyle().Faint(true)
	mdKeywordStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("5"))
	mdStringStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	mdNumberStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	mdCommentStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	mdANSIRe = regexp.MustCompile("\x1b\\[[0-9;]*m")
)

// minModelWidth is the narrowest renderModelMarkdown lays out at. Below
// it nothing wraps honestly anyway, and a hostile width must degrade to
// a cramped render, never to a panic.
const minModelWidth = 20

// mdParser is shared: a goldmark parser holds no per-document state.
var mdParser = goldmark.New(goldmark.WithExtensions(
	extension.Table,
	extension.Strikethrough,
	extension.TaskList,
	extension.Linkify,
)).Parser()

// renderModelMarkdown renders markdown source for the terminal at width
// columns. Prose is word-wrapped to width, and a word longer than the
// width goes on its own line rather than being cut: the viewport clips
// what the terminal cannot show, and bytes cut here could not be
// recovered. Code is never reflowed. Text with no markdown in it comes
// back with its words unchanged.
func renderModelMarkdown(src string, width int) string {
	if width < minModelWidth {
		width = minModelWidth
	}
	source := []byte(unwrapMathOutsideCode(stripControls(src)))
	doc := mdParser.Parse(text.NewReader(source))
	r := &mdRenderer{source: source}
	return strings.Join(r.blocks(doc, width, true), "\n")
}

// stripControls drops control characters other than tab and line ends.
// A model's reply reaches a terminal here, and an escape sequence in it
// would be obeyed by the terminal rather than shown. The browser renderer
// drops the same set for its own reasons.
//
// A carriage return goes too, after a CRLF line end becomes a line end:
// the terminal takes a lone one as "back to the start of the row", and
// the text after it was drawn over the text before it. Found by review.
func stripControls(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' {
			return r
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
}

type mdRenderer struct {
	source []byte
}

// blocks renders the block children of n, each as lines no wider than
// width where they can be, with a blank line between blocks unless tight
// (a tight list's items).
func (r *mdRenderer) blocks(n gast.Node, width int, spaced bool) []string {
	var out []string
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		lines := r.block(c, width)
		if len(lines) == 0 {
			continue
		}
		if spaced && len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, lines...)
	}
	return out
}

func (r *mdRenderer) block(n gast.Node, width int) []string {
	switch n := n.(type) {
	case *gast.Heading:
		return r.wrap(r.inline(n, mdFlags{bold: true}), width, "", "", false)
	case *gast.Paragraph, *gast.TextBlock:
		return r.wrap(r.inline(n, mdFlags{}), width, "", "", false)
	case *gast.ThematicBreak:
		return []string{mdRuleStyle.Render(strings.Repeat("─", width))}
	case *gast.FencedCodeBlock:
		return r.code(n, string(n.Language(r.source)))
	case *gast.CodeBlock:
		return r.code(n, "")
	case *gast.Blockquote:
		inner := r.blocks(n, width-2, true)
		bar := mdQuoteStyle.Render("│ ")
		for i, ln := range inner {
			inner[i] = bar + ln
		}
		return inner
	case *gast.List:
		return r.list(n, width)
	case *gast.HTMLBlock:
		// Shown as written: a model's HTML is text to the reader of a
		// terminal, and nothing here is a browser.
		var lines []string
		for i := 0; i < n.Lines().Len(); i++ {
			seg := n.Lines().At(i)
			lines = append(lines, strings.TrimRight(string(seg.Value(r.source)), "\n"))
		}
		if n.HasClosure() {
			lines = append(lines, strings.TrimRight(string(n.ClosureLine.Value(r.source)), "\n"))
		}
		return lines
	case *east.Table:
		return r.table(n, width)
	default:
		if n.HasChildren() {
			return r.blocks(n, width, true)
		}
		return nil
	}
}

// code draws a code block: its lines highlighted for lang and indented
// two spaces so it reads as set apart from prose. Trailing blank lines
// are dropped; inner ones are kept. A fence with no closer (a reply still
// streaming) is a block to the end of the reply, which is how goldmark
// reads one.
func (r *mdRenderer) code(n gast.Node, lang string) []string {
	var b strings.Builder
	for i := 0; i < n.Lines().Len(); i++ {
		seg := n.Lines().At(i)
		b.Write(seg.Value(r.source))
	}
	src := strings.TrimRight(b.String(), "\n")
	if strings.TrimSpace(src) == "" {
		return nil
	}
	out := strings.Split(highlightCode(src, lang), "\n")
	for i, ln := range out {
		if strings.TrimSpace(stripANSI(ln)) != "" {
			out[i] = "  " + ln
		}
	}
	return out
}

// list draws each item with its marker on the first line and the rest of
// the item hanging under its text. A tight list has no blank lines between
// items; a loose one does.
func (r *mdRenderer) list(n *gast.List, width int) []string {
	var out []string
	num := n.Start
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		marker := "• "
		if n.IsOrdered() {
			marker = strconv.Itoa(num) + ". "
			num++
		}
		mw := lipgloss.Width(marker)
		inner := r.blocks(item, width-mw, !n.IsTight)
		if len(inner) == 0 {
			inner = []string{""}
		}
		if !n.IsTight && len(out) > 0 {
			out = append(out, "")
		}
		pad := strings.Repeat(" ", mw)
		for i, ln := range inner {
			switch {
			case i == 0:
				out = append(out, marker+ln)
			case ln == "":
				out = append(out, "")
			default:
				out = append(out, pad+ln)
			}
		}
	}
	return out
}

// mdFlags are the styles in force on a run of text.
type mdFlags struct {
	bold, italic, strike, code, link bool
}

func (f mdFlags) style() lipgloss.Style {
	s := lipgloss.NewStyle()
	if f.bold {
		s = s.Bold(true)
	}
	if f.italic {
		s = s.Italic(true)
	}
	if f.strike {
		s = s.Strikethrough(true)
	}
	switch {
	case f.link:
		s = s.Underline(true).Foreground(lipgloss.Color("4"))
	case f.code:
		s = s.Foreground(lipgloss.Color("2"))
	}
	return s
}

// mdRun is a stretch of inline text in one set of styles. A hard line
// break is a run of its own.
type mdRun struct {
	text  string
	flags mdFlags
	br    bool
}

// inline collects the inline content under n as runs.
func (r *mdRenderer) inline(n gast.Node, f mdFlags) []mdRun {
	var runs []mdRun
	add := func(s string, f mdFlags) {
		if s == "" {
			return
		}
		if k := len(runs); k > 0 && !runs[k-1].br && runs[k-1].flags == f {
			runs[k-1].text += s
			return
		}
		runs = append(runs, mdRun{text: s, flags: f})
	}
	var walk func(n gast.Node, f mdFlags)
	walk = func(n gast.Node, f mdFlags) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch c := c.(type) {
			case *gast.Text:
				// A backslash escape is kept in the text's bytes and
				// taken out here, the way goldmark's own HTML writer does:
				// "\*" is an asterisk the reader sees.
				add(string(util.UnescapePunctuations(c.Segment.Value(r.source))), f)
				switch {
				case c.HardLineBreak():
					runs = append(runs, mdRun{br: true})
				case c.SoftLineBreak():
					add(" ", f)
				}
			case *gast.String:
				add(string(c.Value), f)
			case *gast.CodeSpan:
				g := f
				g.code = true
				add(r.codeText(c), g)
			case *gast.Emphasis:
				g := f
				if c.Level >= 2 {
					g.bold = true
				} else {
					g.italic = true
				}
				walk(c, g)
			case *east.Strikethrough:
				g := f
				g.strike = true
				walk(c, g)
			case *gast.Link:
				g := f
				g.link = true
				label := r.plain(c)
				walk(c, g)
				if dest := string(c.Destination); dest != "" && dest != label {
					add(" ("+dest+")", f)
				}
			case *gast.AutoLink:
				g := f
				g.link = true
				add(string(c.Label(r.source)), g)
			case *gast.Image:
				g := f
				g.italic = true
				alt := r.plain(c)
				if alt == "" {
					alt = "image"
				}
				add("["+alt+"]", g)
				if dest := string(c.Destination); dest != "" {
					add(" ("+dest+")", f)
				}
			case *east.TaskCheckBox:
				if c.IsChecked {
					add("☑ ", f)
				} else {
					add("☐ ", f)
				}
			case *gast.RawHTML:
				for i := 0; i < c.Segments.Len(); i++ {
					seg := c.Segments.At(i)
					add(string(seg.Value(r.source)), f)
				}
			default:
				walk(c, f)
			}
		}
	}
	walk(n, f)
	return runs
}

// plain is the text under n with no styles: a link's label, an image's
// alternative text, a code span.
func (r *mdRenderer) plain(n gast.Node) string {
	var b strings.Builder
	for _, run := range r.inline(n, mdFlags{}) {
		if run.br {
			b.WriteString(" ")
			continue
		}
		b.WriteString(run.text)
	}
	return b.String()
}

// codeText is a code span's text as written: a backslash in code is a
// backslash. A line break inside the span is a space, as CommonMark has it.
func (r *mdRenderer) codeText(n gast.Node) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *gast.Text:
			b.Write(c.Segment.Value(r.source))
			if c.SoftLineBreak() || c.HardLineBreak() {
				b.WriteString(" ")
			}
		case *gast.String:
			b.Write(c.Value)
		}
	}
	return b.String()
}

// mdWord is one word of a run, or the space between words.
type mdWord struct {
	text  string
	flags mdFlags
	space bool
	br    bool
}

// words splits runs at spaces, keeping each piece's styles. Inside a code
// span a space still breaks the line: a long span must wrap like prose,
// and its characters are kept.
func words(runs []mdRun) []mdWord {
	var out []mdWord
	for _, run := range runs {
		if run.br {
			out = append(out, mdWord{br: true})
			continue
		}
		start := 0
		for i, ch := range run.text {
			if ch == ' ' || ch == '\t' {
				if i > start {
					out = append(out, mdWord{text: run.text[start:i], flags: run.flags})
				}
				out = append(out, mdWord{space: true, flags: run.flags})
				start = i + len(string(ch))
			}
		}
		if start < len(run.text) {
			out = append(out, mdWord{text: run.text[start:], flags: run.flags})
		}
	}
	return out
}

// wrap lays runs out in lines of at most width cells: first prefixes the
// first line and hang the rest. A word wider than the width goes on its
// own line and overflows, unless cut is set (a table cell, which has a
// border to keep), when it is broken across lines.
func (r *mdRenderer) wrap(runs []mdRun, width int, first, hang string, cut bool) []string {
	if width < 1 {
		width = 1
	}
	var lines []string
	var cur []mdWord
	curW := 0
	prefix := first
	flush := func() {
		for len(cur) > 0 && cur[len(cur)-1].space {
			cur = cur[:len(cur)-1]
		}
		lines = append(lines, prefix+renderWords(cur))
		cur, curW = nil, 0
		prefix = hang
	}
	avail := func() int { return width - lipgloss.Width(prefix) }
	for _, w := range words(runs) {
		switch {
		case w.br:
			flush()
		case w.space:
			if len(cur) > 0 && !cur[len(cur)-1].space {
				cur = append(cur, mdWord{space: true, flags: w.flags})
				curW++
			}
		default:
			ww := ansi.StringWidth(w.text)
			if len(cur) > 0 && curW+ww > avail() {
				flush()
			}
			if cut && ww > avail() {
				pieces := strings.Split(ansi.Hardwrap(w.text, max(avail(), 1), true), "\n")
				for i, p := range pieces {
					if i > 0 {
						flush()
					}
					cur = append(cur, mdWord{text: p, flags: w.flags})
					curW += ansi.StringWidth(p)
				}
				continue
			}
			cur = append(cur, mdWord{text: w.text, flags: w.flags})
			curW += ww
		}
	}
	if len(cur) > 0 || len(lines) == 0 {
		flush()
	}
	return lines
}

// renderWords styles a line's words, one style per stretch of words that
// share their styles, so no style is ever nested inside another.
func renderWords(ws []mdWord) string {
	var b strings.Builder
	for i := 0; i < len(ws); {
		j := i
		var s strings.Builder
		for j < len(ws) && ws[j].flags == ws[i].flags {
			if ws[j].space {
				s.WriteString(" ")
			} else {
				s.WriteString(ws[j].text)
			}
			j++
		}
		if ws[i].flags == (mdFlags{}) {
			b.WriteString(s.String())
		} else {
			b.WriteString(ws[i].flags.style().Render(s.String()))
		}
		i = j
	}
	return b.String()
}

// table draws a GFM table in a box, its cells wrapped to columns that fit
// the width. A table whose columns cannot fit at a readable width is drawn
// as one block per row instead, a "header: value" line per cell, so no
// cell is cut short or pushed off the screen.
func (r *mdRenderer) table(t *east.Table, width int) []string {
	var header []([]mdRun)
	var rows [][]([]mdRun)
	for row := t.FirstChild(); row != nil; row = row.NextSibling() {
		var cells [][]mdRun
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, r.inline(cell, mdFlags{}))
		}
		if _, ok := row.(*east.TableHeader); ok {
			header = cells
		} else {
			rows = append(rows, cells)
		}
	}
	cols := len(header)
	for _, row := range rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return nil
	}
	cell := func(row [][]mdRun, i int) []mdRun {
		if i < len(row) {
			return row[i]
		}
		return nil
	}

	// What each column wants: its widest cell on one line, and the widest
	// single word, below which a column is not readable.
	natural := make([]int, cols)
	least := make([]int, cols)
	measure := func(row [][]mdRun) {
		for i := 0; i < cols; i++ {
			for _, ln := range r.wrap(cell(row, i), 1<<30, "", "", false) {
				natural[i] = max(natural[i], ansi.StringWidth(ln))
			}
			for _, w := range words(cell(row, i)) {
				if !w.space && !w.br {
					least[i] = max(least[i], min(ansi.StringWidth(w.text), 12))
				}
			}
		}
	}
	measure(header)
	for _, row := range rows {
		measure(row)
	}
	// Borders: "│ " before each column, " │" after the last, " │ "
	// between: 3 cells a column and 1 more.
	room := width - (3*cols + 1)
	widths := fitColumns(natural, least, room)
	if widths == nil {
		return r.tableAsRows(header, rows, cols, width)
	}

	aligns := t.Alignments
	align := func(i int) east.Alignment {
		if i < len(aligns) {
			return aligns[i]
		}
		return east.AlignNone
	}
	line := func(left, mid, right string) string {
		var b strings.Builder
		b.WriteString(left)
		for i, w := range widths {
			if i > 0 {
				b.WriteString(mid)
			}
			b.WriteString(strings.Repeat("─", w+2))
		}
		b.WriteString(right)
		return mdBorderStyle.Render(b.String())
	}
	bar := mdBorderStyle.Render("│")
	drawRow := func(row [][]mdRun, head bool) []string {
		cellLines := make([][]string, cols)
		height := 1
		for i := 0; i < cols; i++ {
			runs := cell(row, i)
			if head {
				runs = bolden(runs)
			}
			cellLines[i] = r.wrap(runs, widths[i], "", "", true)
			height = max(height, len(cellLines[i]))
		}
		out := make([]string, height)
		for h := 0; h < height; h++ {
			var b strings.Builder
			b.WriteString(bar)
			for i := 0; i < cols; i++ {
				text := ""
				if h < len(cellLines[i]) {
					text = cellLines[i][h]
				}
				b.WriteString(" ")
				b.WriteString(pad(text, widths[i], align(i)))
				b.WriteString(" ")
				b.WriteString(bar)
			}
			out[h] = b.String()
		}
		return out
	}
	out := []string{line("┌", "┬", "┐")}
	out = append(out, drawRow(header, true)...)
	out = append(out, line("├", "┼", "┤"))
	for _, row := range rows {
		out = append(out, drawRow(row, false)...)
	}
	return append(out, line("└", "┴", "┘"))
}

// fitColumns shares room between columns: each its natural width when
// all fit, and otherwise the widest columns narrowed first, none below
// its least. Nil when even the least widths do not fit.
func fitColumns(natural, least []int, room int) []int {
	widths := make([]int, len(natural))
	total := 0
	for i, n := range natural {
		widths[i] = max(n, 1)
		total += widths[i]
	}
	for total > room {
		widest := -1
		for i := range widths {
			if widths[i] > max(least[i], 1) && (widest < 0 || widths[i] > widths[widest]) {
				widest = i
			}
		}
		if widest < 0 {
			return nil
		}
		widths[widest]--
		total--
	}
	return widths
}

// tableAsRows is the table drawn as one block per row, for a width its
// columns cannot share: each cell on a line of its own after its header.
func (r *mdRenderer) tableAsRows(header [][]mdRun, rows [][][]mdRun, cols, width int) []string {
	name := func(i int) []mdRun {
		if i < len(header) && len(header[i]) > 0 {
			return bolden(header[i])
		}
		return []mdRun{{text: "Column " + strconv.Itoa(i+1), flags: mdFlags{bold: true}}}
	}
	var out []string
	for k, row := range rows {
		if k > 0 {
			out = append(out, mdRuleStyle.Render(strings.Repeat("─", min(width, 20))))
		}
		for i := 0; i < cols; i++ {
			runs := append(append([]mdRun{}, name(i)...), mdRun{text: ": "})
			if i < len(row) {
				runs = append(runs, row[i]...)
			}
			out = append(out, r.wrap(runs, width, "", "  ", true)...)
		}
	}
	return out
}

// bolden is runs with bold added, for a header cell.
func bolden(runs []mdRun) []mdRun {
	out := make([]mdRun, len(runs))
	for i, run := range runs {
		run.flags.bold = true
		out[i] = run
	}
	return out
}

// pad fills s to width cells, placed as align says.
func pad(s string, width int, align east.Alignment) string {
	gap := width - ansi.StringWidth(s)
	if gap <= 0 {
		return s
	}
	switch align {
	case east.AlignRight:
		return strings.Repeat(" ", gap) + s
	case east.AlignCenter:
		left := gap / 2
		return strings.Repeat(" ", left) + s + strings.Repeat(" ", gap-left)
	default:
		return s + strings.Repeat(" ", gap)
	}
}

// stripANSI removes escape sequences, for measuring.
func stripANSI(s string) string {
	return mdANSIRe.ReplaceAllString(s, "")
}

// isWord reports whether r continues an identifier for keyword lookup.
func isWord(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// mdKeywords holds the small per-language keyword sets the highlighter
// knows. Deliberately a word list rather than a grammar: the job is to
// pick the control flow out of a block at a glance, not to parse, and a
// wrong guess here only tints a word. Languages without a set still get
// strings, comments and numbers.
var mdKeywords = map[string]map[string]bool{
	"go":         mdWordSet("func package import var const type struct interface map chan if else for range return switch case default break continue go defer select fallthrough goto nil true false new make len cap append panic"),
	"javascript": mdWordSet("const let var function return if else for while class extends new import export from default async await try catch throw switch case break continue typeof instanceof this null undefined true false"),
	"python":     mdWordSet("def class return if elif else for while in not and or is None True False import from as with try except raise lambda pass yield async await"),
	"shell":      mdWordSet("if then else elif fi for while do done case esac function return exit export local echo in"),
	"json":       mdWordSet("true false null"),
}

func mdWordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// mdLangGroup normalises a fence info string to a highlighter language:
// aliases collapse, unknown languages report "" and get the generic
// string/comment/number pass with no keywords.
func mdLangGroup(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "go", "golang":
		return "go"
	case "js", "jsx", "ts", "tsx", "typescript", "javascript":
		return "javascript"
	case "py", "python":
		return "python"
	case "sh", "bash", "zsh", "shell":
		return "shell"
	case "json":
		return "json"
	default:
		return ""
	}
}

// highlightCode tints code for the terminal without a dependency: one
// linear scan colouring strings, comments, numbers, and the keywords of
// the languages above. Anything it does not recognise passes through
// untouched, so an unknown language degrades to plain indented code
// rather than to nothing.
func highlightCode(code, lang string) string {
	group := mdLangGroup(lang)
	kw := mdKeywords[group]
	lineComment := ""
	blockComment := false
	quotes := "\"'"
	switch group {
	case "go", "javascript":
		lineComment, blockComment, quotes = "//", true, "\"'`"
	case "python", "shell":
		lineComment, quotes = "#", "\"'"
	case "json":
		quotes = "\""
	}

	var b strings.Builder
	runes := []rune(code)
	i := 0
	flush := func(s string) { b.WriteString(s) }
	for i < len(runes) {
		c := runes[i]
		// Line comments run to the newline.
		if lineComment != "" && c == rune(lineComment[0]) {
			if lineComment == "#" || (i+1 < len(runes) && runes[i+1] == '/') {
				j := i
				for j < len(runes) && runes[j] != '\n' {
					j++
				}
				flush(mdCommentStyle.Render(string(runes[i:j])))
				i = j
				continue
			}
		}
		// Block comments run to the closer, unterminated to the end.
		if blockComment && c == '/' && i+1 < len(runes) && runes[i+1] == '*' {
			j := i + 2
			for j+1 < len(runes) && !(runes[j] == '*' && runes[j+1] == '/') {
				j++
			}
			if j+1 < len(runes) {
				j += 2
			} else {
				j = len(runes)
			}
			flush(mdCommentStyle.Render(string(runes[i:j])))
			i = j
			continue
		}
		// Strings run to the matching quote, honouring backslash
		// escapes everywhere except shell single quotes, where a
		// backslash is a backslash. A backslash last in the block (a
		// string still streaming) ends it: stepping past it went past
		// the end of the code.
		if strings.ContainsRune(quotes, c) {
			raw := c == '\'' && group == "shell"
			j := i + 1
			for j < len(runes) {
				if !raw && runes[j] == '\\' {
					j = min(j+2, len(runes))
					continue
				}
				if runes[j] == c {
					j++
					break
				}
				if runes[j] == '\n' && c != '`' {
					break
				}
				j++
			}
			flush(mdStringStyle.Render(string(runes[i:j])))
			i = j
			continue
		}
		// Numbers start at a digit that does not continue a word.
		if c >= '0' && c <= '9' && (i == 0 || !isWord(runes[i-1])) {
			j := i
			for j < len(runes) && (isWord(runes[j]) || runes[j] == '.') {
				j++
			}
			flush(mdNumberStyle.Render(string(runes[i:j])))
			i = j
			continue
		}
		// Words are keywords only on a full match.
		if isWord(c) && (i == 0 || !isWord(runes[i-1])) {
			j := i
			for j < len(runes) && isWord(runes[j]) {
				j++
			}
			w := string(runes[i:j])
			if kw[w] {
				flush(mdKeywordStyle.Render(w))
			} else {
				flush(w)
			}
			i = j
			continue
		}
		flush(string(c))
		i++
	}
	return b.String()
}

// unwrapMathOutsideCode unwraps the math in src everywhere but code:
// fenced blocks and backtick spans keep their dollars and backslashes,
// since there they are the code. It runs before the parse, so a markdown
// escape inside a formula ("\_", "\%") is read as the formula's.
func unwrapMathOutsideCode(src string) string {
	lines := strings.Split(src, "\n")
	fence := ""
	for i, ln := range lines {
		trimmed := strings.TrimLeft(ln, " ")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		if !strings.Contains(ln, "$") {
			continue
		}
		lines[i] = unwrapMathOutsideSpans(ln)
	}
	return strings.Join(lines, "\n")
}

// unwrapMathOutsideSpans unwraps math in one line outside its backtick
// spans: a run of backticks opens a span that the next run of the same
// length closes.
func unwrapMathOutsideSpans(ln string) string {
	var b strings.Builder
	rest := ln
	for {
		open := strings.Index(rest, "`")
		if open < 0 {
			b.WriteString(unwrapMath(rest))
			return b.String()
		}
		b.WriteString(unwrapMath(rest[:open]))
		n := len(rest[open:]) - len(strings.TrimLeft(rest[open:], "`"))
		ticks := rest[open : open+n]
		after := rest[open+n:]
		closeAt := -1
		for k := 0; k < len(after); {
			j := strings.Index(after[k:], ticks)
			if j < 0 {
				break
			}
			j += k
			m := len(after[j:]) - len(strings.TrimLeft(after[j:], "`"))
			if m == n {
				closeAt = j
				break
			}
			k = j + m
		}
		if closeAt < 0 {
			b.WriteString(rest[open:])
			return b.String()
		}
		b.WriteString(rest[open : open+n+closeAt+n])
		rest = after[closeAt+n:]
	}
}

// The LaTeX a model writes for a client that renders it, unwrapped for
// one that does not. Ported from the browser's unwrapSymbols (the Web UI
// keeps it for symbol-only spans and draws every other formula), with
// the same deliberate narrowness: a $ span is touched only when it holds
// a backslash command (a price and $PATH are left alone), and only
// commands with an obvious plain-text equivalent translate, so nothing
// is invented for real formulae — those keep their delimiters.
var mdMathSymbols = map[string]string{
	"rightarrow": "→", "to": "→", "longrightarrow": "→", "Rightarrow": "⇒", "implies": "⇒",
	"leftarrow": "←", "gets": "←", "Leftarrow": "⇐", "leftrightarrow": "↔", "Leftrightarrow": "⇔",
	"uparrow": "↑", "downarrow": "↓", "mapsto": "↦",
	"sim": "∼", "simeq": "≃", "propto": "∝", "cong": "≅",
	"times": "×", "cdot": "·", "div": "÷", "pm": "±", "mp": "∓", "ast": "∗", "star": "⋆",
	"le": "≤", "leq": "≤", "ge": "≥", "geq": "≥", "ne": "≠", "neq": "≠",
	"ll": "≪", "gg": "≫", "approx": "≈", "equiv": "≡",
	"in": "∈", "notin": "∉", "subset": "⊂", "subseteq": "⊆", "supset": "⊃", "supseteq": "⊇",
	"cup": "∪", "cap": "∩", "setminus": "∖", "emptyset": "∅", "varnothing": "∅",
	"forall": "∀", "exists": "∃", "neg": "¬", "land": "∧", "lor": "∨", "therefore": "∴", "because": "∵",
	"infty": "∞", "partial": "∂", "nabla": "∇", "deg": "°", "prime": "′",
	"ldots": "…", "dots": "…", "cdots": "⋯", "bullet": "•", "circ": "∘",
	"perp": "⊥", "parallel": "∥", "angle": "∠", "triangle": "△", "square": "□",
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ε", "varepsilon": "ε",
	"zeta": "ζ", "eta": "η", "theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ",
	"lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ", "pi": "π", "rho": "ρ", "sigma": "σ",
	"tau": "τ", "upsilon": "υ", "phi": "φ", "varphi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω",
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ", "Pi": "Π",
	"Sigma": "Σ", "Upsilon": "Υ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
	"quad": " ", "qquad": " ", "thinspace": " ", "space": " ",
}

var (
	mdMathSpanRe  = regexp.MustCompile(`\$\$?([^$\n]+?)\$?\$`)
	mdMathCmdRe   = regexp.MustCompile(`\\([a-zA-Z]+)`)
	mdMathFontRe  = regexp.MustCompile(`\\(?:text|textbf|textit|textrm|textsf|texttt|mathrm|mathbf|mathit|mathsf|mathtt|mathcal|boldsymbol|operatorname)\{([^{}]*)\}`)
	mdMathEscRe   = regexp.MustCompile(`\\([%_])`)
	mdMathSpaceRe = regexp.MustCompile(`\\[,;!:> ]`)
	mdMathMultiRe = regexp.MustCompile(` +`)
)

func unwrapMath(s string) string {
	return mdMathSpanRe.ReplaceAllStringFunc(s, func(m string) string {
		body := mdMathSpanRe.FindStringSubmatch(m)[1]
		if !strings.Contains(body, "\\") {
			return m
		}
		out := body
		for i := 0; i < 8; i++ {
			next := mdMathFontRe.ReplaceAllString(out, "$1")
			if next == out {
				break
			}
			out = next
		}
		out = mdMathCmdRe.ReplaceAllStringFunc(out, func(cmd string) string {
			if sym, ok := mdMathSymbols[cmd[1:]]; ok {
				return sym
			}
			return cmd
		})
		out = mdMathEscRe.ReplaceAllString(out, "$1")
		out = mdMathSpaceRe.ReplaceAllString(out, " ")
		out = mdMathMultiRe.ReplaceAllString(out, " ")
		out = strings.TrimSpace(out)
		if strings.Contains(out, "\\") {
			return m
		}
		return out
	})
}
