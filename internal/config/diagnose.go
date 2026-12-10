package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A problem in a config file is reported at the line and column it is
// on, as path:line:col, so the person can open the file at that place.
//
// The column counts characters, not bytes: a line with Korean in a string
// before the mistake still points at the mistake.
//
// No line of the file is ever quoted back. A config line can hold an API
// key, and these errors are printed to a terminal, shown in the desktop
// window and pasted into issues. The same goes for a value: a message says
// what kind of value was found, never the value itself.

// A problem is one thing wrong at one place.
type problem struct {
	file      string
	line, col int // 1-based; 0 when the place is not known
	msg       string
}

func (p problem) String() string {
	switch {
	case p.file == "":
		return p.msg
	case p.line == 0:
		return p.file + ": " + p.msg
	}
	return fmt.Sprintf("%s:%d:%d: %s", p.file, p.line, p.col, p.msg)
}

// A configError is every problem one step of reading found. kind is what
// the step was, as the error has always begun: "parse config", "invalid
// config".
type configError struct {
	kind     string
	problems []problem
}

func (e *configError) Error() string {
	if len(e.problems) == 1 {
		return e.kind + " " + e.problems[0].String()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d problems", e.kind, len(e.problems))
	for _, p := range e.problems {
		b.WriteString("\n  ")
		b.WriteString(p.String())
	}
	return b.String()
}

// pathIssue is a problem with the value at one key path, before anything
// knows which file or line that is.
type pathIssue struct {
	path, msg string
}

func (p *pathIssue) Error() string { return p.msg }

// validationError is every problem one check found, in the order found.
// Its text is the problems one to a line, which for one problem is the
// sentence alone, as every caller has always read it.
type validationError struct {
	issues []pathIssue
}

func (e *validationError) Error() string {
	msgs := make([]string, len(e.issues))
	for i, is := range e.issues {
		msgs[i] = is.msg
	}
	return strings.Join(msgs, "\n")
}

// validation collects problems for a validationError.
type validation struct {
	issues []pathIssue
}

func (v *validation) add(path, format string, args ...any) {
	v.issues = append(v.issues, pathIssue{path: path, msg: fmt.Sprintf(format, args...)})
}

func (v *validation) addErr(path string, err error) {
	v.issues = append(v.issues, pathIssue{path: path, msg: err.Error()})
}

func (v *validation) err() error {
	if len(v.issues) == 0 {
		return nil
	}
	return &validationError{issues: v.issues}
}

// lineCol is the 1-based line and column of byte offset off in data.
func lineCol(data []byte, off int) (int, int) {
	off = max(0, min(off, len(data)))
	before := data[:off]
	start := bytes.LastIndexByte(before, '\n') + 1
	return 1 + bytes.Count(before, []byte{'\n'}), 1 + utf8.RuneCount(before[start:])
}

// at is a problem at byte offset off of a file.
func at(file string, data []byte, off int, msg string) problem {
	line, col := lineCol(data, off)
	return problem{file: file, line: line, col: col, msg: msg}
}

// A docIndex is where each value of a file is, by its key path.
//
// Paths are written the way every message in this package writes them:
// keys joined with dots, a list item as [i]. "providers.a.base_url",
// "instructions[2]". A key with a dot in it makes two paths read alike;
// the cost of that is a line number from the wrong one of two.
type docIndex struct {
	file string
	data []byte
	// keys and values hold the byte offset of each path's key and value.
	// A list item has a value and no key.
	keys, values map[string]int
}

// place is the problem msg at path, at its key when there is one (the
// thing to look for in an editor) and otherwise at its value. A path the
// file does not have is reported at the nearest one it does, and a path
// with nothing of it in the file at the file alone: line 1 would say the
// problem is in the opening brace.
//
// The opencode reader names a problem by opencode's own path
// ("provider.a.npm"), which in a file that spells the block localcode's
// way is "providers.a", so that spelling is tried too.
func (d *docIndex) place(path, msg string) problem {
	for _, cand := range []string{path, localSpelling(path)} {
		for p := cand; p != ""; p = parentPath(p) {
			if off, ok := d.keys[p]; ok {
				return at(d.file, d.data, off, msg)
			}
			if off, ok := d.values[p]; ok {
				return at(d.file, d.data, off, msg)
			}
		}
	}
	return problem{file: d.file, msg: msg}
}

// localSpelling is an opencode path with its top-level key spelled the
// way localcode spells it.
func localSpelling(path string) string {
	for oc, lc := range map[string]string{"provider": "providers", "agent": "agents", "mcp": "mcp_servers"} {
		if path == oc || strings.HasPrefix(path, oc+".") {
			return lc + path[len(oc):]
		}
	}
	return path
}

// placeValue is place at the value rather than the key: for a value of
// the wrong kind, the place to look is the value.
func (d *docIndex) placeValue(path, msg string) problem {
	// The root is a value too: "the file is a list" is about the first
	// thing in it.
	if off, ok := d.values[path]; ok {
		return at(d.file, d.data, off, msg)
	}
	return d.place(path, msg)
}

// has reports whether the file writes path.
func (d *docIndex) has(path string) bool {
	_, ok := d.values[path]
	return ok
}

// parentPath drops the last key or index of a path.
func parentPath(p string) string {
	i := strings.LastIndexAny(p, ".[")
	if i < 0 {
		return ""
	}
	return p[:i]
}

// joinPath adds a key to a path.
func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// indexPath adds a list index to a path.
func indexPath(path string, i int) string {
	return path + "[" + strconv.Itoa(i) + "]"
}

// checkJSON reads a comment-blanked config file and returns where each of
// its values is, or the problem that stops it being read.
//
// encoding/json decides whether the file is JSON; this only says where
// and why it is not, so a mistake in this scanner can make a message
// worse and can never refuse a file encoding/json would read. The one
// refusal of its own is a key written twice in one object: encoding/json
// keeps the last silently, and under "permission" the one dropped can be
// a deny.
func checkJSON(file string, raw, clean []byte) (*docIndex, *configError) {
	valid := json.Valid(clean)
	// In a file that is not JSON the mistake that stops it is the one to
	// report, so a key written twice before it is let pass.
	s := &jsonScan{data: clean, keys: map[string]int{}, values: map[string]int{}, allowDup: !valid}
	err := s.run()
	if !valid {
		if err == nil {
			// The scanner found nothing, which is a gap in it: say what
			// encoding/json said, at the place it said it.
			err = goSyntaxError(clean)
		}
		// Everything after an unclosed /* is blanked, so the scanner
		// meets the end of the file early and blames a brace.
		if off := unclosedComment(raw); off >= 0 && (err == nil || err.eof || err.off >= off) {
			err = &scanError{off: off, msg: "this comment is never closed: a /* needs a */ after it"}
		}
		if err == nil {
			err = &scanError{off: -1, msg: "the file is not JSON"}
		}
	} else if err != nil && !err.dup {
		// A file encoding/json reads, which this scanner does not: the
		// scanner is wrong, and the file loads. The index stops where the
		// scanner did, which costs line numbers and nothing else.
		err = nil
	}
	if err != nil {
		p := problem{file: file, msg: err.msg}
		if err.off >= 0 {
			p = at(file, raw, err.off, err.msg)
		}
		return nil, &configError{kind: "parse config", problems: []problem{p}}
	}
	return &docIndex{file: file, data: raw, keys: s.keys, values: s.values}, nil
}

// goSyntaxError is encoding/json's own account of a file it refused.
func goSyntaxError(clean []byte) *scanError {
	var v any
	err := json.Unmarshal(clean, &v)
	if se, ok := err.(*json.SyntaxError); ok {
		// Offset is the count of bytes read when it stopped, so the byte
		// it stopped at is the one before.
		return &scanError{off: int(max(0, se.Offset-1)), msg: strings.TrimPrefix(se.Error(), "json: ")}
	}
	if err != nil {
		return &scanError{off: -1, msg: strings.TrimPrefix(err.Error(), "json: ")}
	}
	return nil
}

// unclosedComment is the offset of a /* with no */ after it, or -1. The
// comment blanker runs to the end of the file in that case, and the
// scanner would then say a brace is missing, which is not the mistake.
func unclosedComment(raw []byte) int {
	inString := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if inString {
			switch c {
			case '\\':
				i++
			case '"':
				inString = false
			}
			continue
		}
		switch {
		case c == '"':
			inString = true
		case c == '/' && i+1 < len(raw) && raw[i+1] == '/':
			for i < len(raw) && raw[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(raw) && raw[i+1] == '*':
			end := bytes.Index(raw[i+2:], []byte("*/"))
			if end < 0 {
				return i
			}
			i += 2 + end + 1
		}
	}
	return -1
}

// scanError is where the scanner stopped and why. dup marks a key written
// twice, the one thing it refuses in a file encoding/json reads, and eof a
// file that ended early.
type scanError struct {
	off      int
	msg      string
	dup, eof bool
}

// maxNesting is encoding/json's own limit, so the scanner never recurses
// deeper than a file it could be asked about.
const maxNesting = 10000

type jsonScan struct {
	data         []byte
	i            int
	depth        int
	keys, values map[string]int
	allowDup     bool
}

func (s *jsonScan) run() (err *scanError) {
	defer func() {
		if r := recover(); r != nil {
			se, ok := r.(scanError)
			if !ok {
				panic(r)
			}
			err = &se
		}
	}()
	s.document()
	return nil
}

func (s *jsonScan) fail(off int, format string, args ...any) {
	panic(scanError{off: off, msg: fmt.Sprintf(format, args...)})
}

// failEOF is fail for a file that ends before it should.
func (s *jsonScan) failEOF(off int, format string, args ...any) {
	panic(scanError{off: off, msg: fmt.Sprintf(format, args...), eof: true})
}

func (s *jsonScan) line(off int) int {
	l, _ := lineCol(s.data, off)
	return l
}

func (s *jsonScan) space() {
	for s.i < len(s.data) {
		switch s.data[s.i] {
		case ' ', '\t', '\r', '\n':
			s.i++
		default:
			return
		}
	}
}

func (s *jsonScan) document() {
	if bytes.HasPrefix(s.data, []byte("\xef\xbb\xbf")) {
		s.fail(0, "the file starts with a byte order mark, an invisible character some Windows editors write; save it as UTF-8 without one")
	}
	s.space()
	if s.i == len(s.data) {
		s.fail(0, "the file is empty; a config file holds one JSON object, as in {}")
	}
	s.value("")
	end := s.i
	s.space()
	if s.i < len(s.data) {
		s.fail(s.i, "%s after the end of the configuration, which closes on line %d; delete it, or move it inside",
			s.found(s.i), s.line(end-1))
	}
}

func (s *jsonScan) value(path string) {
	if s.i >= len(s.data) {
		s.failEOF(len(s.data), "the file ends where a value should be")
	}
	s.values[path] = s.i
	c := s.data[s.i]
	switch {
	case c == '{':
		s.object(path)
	case c == '[':
		s.array(path)
	case c == '"':
		s.str()
	case c == '-' || isDigit(c):
		s.number()
	case isWordStart(c):
		start := s.i
		w := s.word()
		switch w {
		case "true", "false", "null":
			return
		}
		switch strings.ToLower(w) {
		case "true", "false", "null":
			s.fail(start, "JSON writes %s in lower case: %s", w, strings.ToLower(w))
		}
		s.fail(start, "a word with no quotes around it is not a JSON value; text goes in double quotes, as in \"text\"")
	default:
		s.notAValue(s.i)
	}
}

// notAValue is the message for a value that cannot start with what is at
// off.
func (s *jsonScan) notAValue(off int) {
	switch c := s.data[off]; c {
	case '\'':
		s.fail(off, "text takes double quotes (\"), not single ones (')")
	case '+':
		s.fail(off, "a number cannot start with '+'; write it without one")
	case '.':
		s.fail(off, "a number needs a digit before its decimal point, as in 0.5")
	case '}', ']', ',', ':':
		s.fail(off, "a value is missing before this '%c'", c)
	}
	s.fail(off, "expected a value, found %s", s.found(off))
}

func (s *jsonScan) enter(off int) {
	s.depth++
	if s.depth > maxNesting {
		s.fail(off, "nested more than %d deep", maxNesting)
	}
}

func (s *jsonScan) object(path string) {
	open := s.i
	s.enter(open)
	s.i++
	seen := map[string]int{}
	s.space()
	if s.i < len(s.data) && s.data[s.i] == '}' {
		s.i++
		s.depth--
		return
	}
	for {
		s.space()
		if s.i >= len(s.data) {
			s.unclosed(open)
		}
		keyOff := s.i
		if c := s.data[s.i]; c != '"' {
			s.badKey(keyOff)
		}
		key := s.str()
		s.space()
		if s.i >= len(s.data) {
			s.unclosed(open)
		}
		if s.data[s.i] != ':' {
			s.fail(s.i, "expected ':' after the key %s, found %s", quoteKey(key), s.found(s.i))
		}
		s.i++
		s.space()
		// The pseudo-comments a JSON config carries, "//" beside the key
		// it is about, are written once per key and often more than once
		// per object. They mean nothing, so twice means nothing either.
		if first, twice := seen[key]; twice && !s.allowDup && !strings.HasPrefix(key, "//") {
			panic(scanError{off: keyOff, dup: true, msg: fmt.Sprintf(
				"%s is written twice in this object, here and on line %d; only the last would be read, so keep one",
				quoteKey(key), s.line(first))})
		}
		seen[key] = keyOff
		child := joinPath(path, key)
		s.keys[child] = keyOff
		s.value(child)
		end := s.i
		s.space()
		if s.i >= len(s.data) {
			s.unclosed(open)
		}
		switch c := s.data[s.i]; c {
		case ',':
			s.i++
		case '}':
			s.i++
			s.depth--
			return
		case ']':
			s.fail(s.i, "this ']' closes the '{' on line %d, which takes '}'", s.line(open))
		default:
			s.missingComma(end, c)
			s.fail(s.i, "expected ',' or '}' after this value, found %s", s.found(s.i))
		}
	}
}

func (s *jsonScan) array(path string) {
	open := s.i
	s.enter(open)
	s.i++
	s.space()
	if s.i < len(s.data) && s.data[s.i] == ']' {
		s.i++
		s.depth--
		return
	}
	for n := 0; ; n++ {
		s.space()
		if s.i >= len(s.data) {
			s.unclosed(open)
		}
		s.value(indexPath(path, n))
		end := s.i
		s.space()
		if s.i >= len(s.data) {
			s.unclosed(open)
		}
		switch c := s.data[s.i]; c {
		case ',':
			s.i++
		case ']':
			s.i++
			s.depth--
			return
		case '}':
			s.fail(s.i, "this '}' closes the '[' on line %d, which takes ']'", s.line(open))
		default:
			s.missingComma(end, c)
			s.fail(s.i, "expected ',' or ']' after this item, found %s", s.found(s.i))
		}
	}
}

// missingComma fails at the end of a value when what follows it starts
// another one: the comma between them is what is missing, and the end of
// the value is where it goes, which is usually the end of the line before.
func (s *jsonScan) missingComma(end int, next byte) {
	if next != '"' && next != '{' && next != '[' && next != '-' && !isDigit(next) && !isWordStart(next) {
		return
	}
	if l := s.line(s.i); l != s.line(end) {
		s.fail(end, "a ',' is missing after this value; the next one starts on line %d", l)
	}
	s.fail(end, "a ',' is missing after this value")
}

// unclosed fails for a file that ends inside the object or list opened
// at open. The innermost one still open is the only one the file can be
// sure of; the brace that is missing may belong further in.
func (s *jsonScan) unclosed(open int) {
	closer := '}'
	if s.data[open] == '[' {
		closer = ']'
	}
	s.failEOF(open, "the file ends before the '%c' here is closed; a '%c' is missing", s.data[open], closer)
}

func (s *jsonScan) badKey(off int) {
	c := s.data[off]
	switch {
	case c == '\'':
		s.fail(off, "a key takes double quotes (\"), not single ones (')")
	case isWordStart(c):
		start := s.i
		w := s.word()
		s.fail(start, "the key %s needs double quotes around it: %s", w, strconv.Quote(w))
	case c == '}':
		// After a comma that is not the last one: the last is blanked as
		// a trailing comma before the scanner sees it, so this is the
		// {"a": 1,,} shape.
		s.fail(off, "expected a key before this '}'; a ',' is written twice before it")
	}
	s.fail(off, "expected a key in double quotes, found %s", s.found(off))
}

// str reads a string at s.i and returns what it says.
func (s *jsonScan) str() string {
	open := s.i
	s.i++
	for s.i < len(s.data) {
		c := s.data[s.i]
		switch {
		case c == '"':
			s.i++
			var out string
			if json.Unmarshal(s.data[open:s.i], &out) != nil {
				// Escapes were checked on the way here, so this is a
				// gap in the scanner; the raw text is near enough for
				// telling two keys apart.
				return string(s.data[open+1 : s.i-1])
			}
			return out
		case c == '\\':
			s.escape()
		case c == '\n' || c == '\r':
			s.fail(open, "this text is not closed on its line: a string cannot run onto the next line (write \\n for a line break)")
		case c == '\t':
			s.fail(s.i, "a string cannot hold a tab as typed; write \\t")
		case c < 0x20:
			s.fail(s.i, "a string cannot hold control character U+%04X; write it as \\u%04X", c, c)
		default:
			s.i++
		}
	}
	s.failEOF(open, "this text is never closed: the file ends before its closing \"")
	return ""
}

func (s *jsonScan) escape() {
	at := s.i
	if s.i+1 >= len(s.data) {
		s.failEOF(at, "the file ends inside an escape")
	}
	switch e := s.data[s.i+1]; e {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		s.i += 2
	case 'u':
		for k := 2; k < 6; k++ {
			if s.i+k >= len(s.data) || !isHex(s.data[s.i+k]) {
				s.fail(at, "\\u takes four hex digits, as in \\u00e9")
			}
		}
		s.i += 6
	default:
		r, _ := utf8.DecodeRune(s.data[s.i+1:])
		s.fail(at, "\\%c is not an escape JSON knows. A backslash is written \\\\, so a Windows path is C:\\\\Users\\\\me, or C:/Users/me", r)
	}
}

func (s *jsonScan) number() {
	start := s.i
	if s.data[s.i] == '-' {
		s.i++
	}
	switch {
	case s.i < len(s.data) && s.data[s.i] == '0':
		s.i++
		if s.i < len(s.data) && isDigit(s.data[s.i]) {
			s.fail(start, "a number cannot start with 0 followed by more digits")
		}
	case s.i < len(s.data) && isDigit(s.data[s.i]):
		for s.i < len(s.data) && isDigit(s.data[s.i]) {
			s.i++
		}
	default:
		s.fail(start, "a '-' must be followed by a digit")
	}
	if s.i < len(s.data) && s.data[s.i] == '.' {
		s.i++
		if s.i >= len(s.data) || !isDigit(s.data[s.i]) {
			s.fail(start, "a decimal point must be followed by a digit, as in 1.0")
		}
		for s.i < len(s.data) && isDigit(s.data[s.i]) {
			s.i++
		}
	}
	if s.i < len(s.data) && (s.data[s.i] == 'e' || s.data[s.i] == 'E') {
		s.i++
		if s.i < len(s.data) && (s.data[s.i] == '+' || s.data[s.i] == '-') {
			s.i++
		}
		if s.i >= len(s.data) || !isDigit(s.data[s.i]) {
			s.fail(start, "an exponent must have digits, as in 1e3")
		}
		for s.i < len(s.data) && isDigit(s.data[s.i]) {
			s.i++
		}
	}
	if s.i < len(s.data) && (isWordStart(s.data[s.i]) || s.data[s.i] == '_') {
		// 10s, 1_000, 0x1F: a number run into letters, which JSON has
		// no spelling for.
		s.fail(start, "this is not a JSON number; a number is digits alone, and text goes in double quotes")
	}
}

func (s *jsonScan) word() string {
	start := s.i
	for s.i < len(s.data) {
		c := s.data[s.i]
		if !isWordStart(c) && !isDigit(c) && c != '-' && c != '.' {
			break
		}
		s.i++
	}
	return string(s.data[start:s.i])
}

// found names the character at off for a message: itself when it is
// printable ASCII, and its code point beside it otherwise, since an
// editor shows a non-breaking space as a space.
func (s *jsonScan) found(off int) string {
	r, _ := utf8.DecodeRune(s.data[off:])
	switch r {
	case '\u201c', '\u201d', '\u2018', '\u2019':
		return fmt.Sprintf("the typographic quote %c (JSON takes the plain \" and nothing else)", r)
	}
	if r < 0x80 && strconv.IsPrint(r) {
		return fmt.Sprintf("'%c'", r)
	}
	return fmt.Sprintf("%q (U+%04X)", string(r), r)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHex(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func isWordStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '$'
}

// quoteKey writes a key for a message, cut short when it is long.
func quoteKey(k string) string {
	if utf8.RuneCountInString(k) > 60 {
		r := []rune(k)
		return strconv.Quote(string(r[:57])) + "..."
	}
	return strconv.Quote(k)
}

// sortedProblems orders problems by file, then line, then column, which is
// the order the person will fix them in.
func sortedProblems(ps []problem) []problem {
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.file != b.file {
			return a.file < b.file
		}
		if a.line != b.line {
			return a.line < b.line
		}
		return a.col < b.col
	})
	return ps
}

// locate is err, a problem found while reading this file, at the place in
// the file it is about. kind begins the message, as it always has.
func (d *docIndex) locate(kind string, err error) error {
	var ve *validationError
	var pi *pathIssue
	switch {
	case errors.As(err, &ve):
		ps := make([]problem, len(ve.issues))
		for i, is := range ve.issues {
			ps[i] = d.place(is.path, is.msg)
		}
		return &configError{kind: kind, problems: sortedProblems(ps)}
	case errors.As(err, &pi):
		// A placeholder is in the value, so the value is the place.
		return &configError{kind: kind, problems: []problem{d.placeValue(pi.path, pi.msg)}}
	}
	return fmt.Errorf("%s %s: %w", kind, d.file, err)
}

// typeError is a refusal by encoding/json to decode doc, this file as the
// loader decodes it, said as every value of the wrong kind at its line.
func (d *docIndex) typeError(doc []byte, err error) error {
	var issues []pathIssue
	if v, ok := decodeDoc(doc); ok {
		typeIssues(v, reflect.TypeFor[Config](), "", &issues)
	}
	if len(issues) == 0 {
		return fmt.Errorf("parse config %s: %w", d.file, err)
	}
	ps := make([]problem, len(issues))
	for i, is := range issues {
		ps[i] = d.placeValue(is.path, is.msg)
		if is.path == "" && !strings.HasPrefix(is.msg, "the file is") {
			// About the whole object but no key in it: line 1 would point
			// at its opening brace.
			ps[i] = problem{file: d.file, msg: is.msg}
		}
	}
	return &configError{kind: "invalid config", problems: sortedProblems(ps)}
}

// unknownKeyNotes is a note for every key in doc, this file as the loader
// decodes it, that nothing reads, in the order they are in the file.
func (d *docIndex) unknownKeyNotes(doc []byte) []string {
	v, ok := decodeDoc(doc)
	if !ok {
		return nil
	}
	var keys []unknownKey
	unknownKeys(v, reflect.TypeFor[Config](), "", &keys)
	ps := make([]problem, len(keys))
	for i, u := range keys {
		ps[i] = d.place(u.path, unknownKeyNote(u))
	}
	notes := make([]string, len(ps))
	for i, p := range sortedProblems(ps) {
		notes[i] = p.String()
	}
	return notes
}

// entryMaps are the top-level keys whose entries a later file replaces one
// by one (see Config.merge). Every other top-level key a later file
// replaces whole.
var entryMaps = map[string]bool{
	"providers": true, "profiles": true, "agents": true,
	"mcp_servers": true, "permission": true, "hooks": true,
}

// locateIssues is err, a Validate error about the configuration the files
// in docs make together, with each problem at the place in the file that
// supplied the value it is about. docs are in the order they were laid,
// lowest first. nil when none of its problems is in any file, and the
// caller says it as it always has.
//
// The file is the last one that writes the unit a later file replaces:
// the entry under a key in entryMaps ("profiles.p"), or the top-level key.
// A later file's profile replaces an earlier one whole, so a field the
// later one leaves out is not the earlier one's either.
func locateIssues(err error, docs []*docIndex, file string) error {
	var ve *validationError
	if !errors.As(err, &ve) {
		return nil
	}
	ps := make([]problem, 0, len(ve.issues))
	found := false
	for _, is := range ve.issues {
		p, ok := placeInDocs(docs, is.path, is.msg)
		if ok {
			found = true
		} else {
			p = problem{file: file, msg: is.msg}
		}
		ps = append(ps, p)
	}
	if !found {
		return nil
	}
	return &configError{kind: "invalid config", problems: sortedProblems(ps)}
}

func placeInDocs(docs []*docIndex, path, msg string) (problem, bool) {
	var prefixes []string
	for p := path; p != ""; p = parentPath(p) {
		prefixes = append(prefixes, p)
	}
	if len(prefixes) == 0 {
		return problem{}, false
	}
	unit := prefixes[len(prefixes)-1]
	if entryMaps[unit] && len(prefixes) > 1 {
		unit = prefixes[len(prefixes)-2]
	}
	for i := len(docs) - 1; i >= 0; i-- {
		if docs[i] != nil && docs[i].has(unit) {
			return docs[i].place(path, msg), true
		}
	}
	return problem{}, false
}
