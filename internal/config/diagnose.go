package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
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
	// envVar is, for an {env:NAME} with nothing to read, NAME, and key the
	// setting that asked for it. See Explain.
	envVar, key string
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
	// more is how many problems past these were counted and not kept.
	more int
}

// maxListed is how many problems one error, or one file's notes, lists
// before it says how many more there are. A file of a hundred thousand
// refused entries made an error of 22 MB.
const maxListed = 20

func (e *configError) Error() string {
	n := len(e.problems) + e.more
	if n == 1 {
		return e.kind + " " + e.problems[0].String()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d problems", e.kind, n)
	listed := e.listed()
	for _, p := range e.problems[:listed] {
		b.WriteString("\n  ")
		b.WriteString(p.String())
	}
	if n > listed {
		fmt.Fprintf(&b, "\n  and %d more", n-listed)
	}
	return b.String()
}

// listed is how many of its problems Error lists.
func (e *configError) listed() int { return min(len(e.problems), maxListed) }

// pathIssue is a problem with the value at one key path, before anything
// knows which file or line that is.
type pathIssue struct {
	path, msg string
	// envVar is the variable an unset {env:NAME} named.
	envVar string
}

func (p *pathIssue) Error() string { return p.msg }

// validationError is every problem one check found, in the order found.
// Its text is the problems one to a line, which for one problem is the
// sentence alone, as every caller has always read it.
type validationError struct {
	issues []pathIssue
	more   int
}

func (e *validationError) Error() string {
	msgs := make([]string, len(e.issues))
	for i, is := range e.issues {
		msgs[i] = is.msg
	}
	if e.more > 0 {
		msgs = append(msgs, fmt.Sprintf("and %d more", e.more))
	}
	return strings.Join(msgs, "\n")
}

// validation collects problems for a validationError. Past maxListed it
// counts them and keeps nothing: no error lists more, and a file of fifty
// thousand refused entries spent seconds writing sentences nobody saw.
type validation struct {
	issues []pathIssue
	more   int
}

func (v *validation) add(path, format string, args ...any) {
	if len(v.issues) == maxListed {
		v.more++
		return
	}
	v.issues = append(v.issues, pathIssue{path: path, msg: fmt.Sprintf(format, args...)})
}

func (v *validation) addErr(path string, err error) {
	if len(v.issues) == maxListed {
		v.more++
		return
	}
	v.issues = append(v.issues, pathIssue{path: path, msg: err.Error()})
}

func (v *validation) err() error {
	if len(v.issues) == 0 {
		return nil
	}
	return &validationError{issues: v.issues, more: v.more}
}

// lineCol is the 1-based line and column of byte offset off in data. The
// column counts characters, as an editor does: every byte but a UTF-8
// continuation byte.
func lineCol(data []byte, off int) (int, int) {
	off = max(0, min(off, len(data)))
	before := data[:off]
	start := bytes.LastIndexByte(before, '\n') + 1
	return 1 + bytes.Count(before, []byte{'\n'}), 1 + charStarts(before[start:])
}

// charStarts is how many characters begin in b.
func charStarts(b []byte) int {
	n := 0
	for _, c := range b {
		if c&0xC0 != 0x80 {
			n++
		}
	}
	return n
}

// markEvery is how many bytes apart docIndex.marks are.
const markEvery = 512

// lineCol is lineCol for an offset into d's file, without reading the
// file up to it: a file with thousands of problems, all on one long line,
// took eight seconds to report when each read from the start.
func (d *docIndex) lineCol(off int) (int, int) {
	off = max(0, min(off, len(d.data)))
	if d.lines == nil {
		d.lines = []int{0}
		d.marks = []int{0}
		n := 0
		for i, c := range d.data {
			if i%markEvery == 0 && i > 0 {
				d.marks = append(d.marks, n)
			}
			if c&0xC0 != 0x80 {
				n++
			}
			if c == '\n' {
				d.lines = append(d.lines, i+1)
			}
		}
	}
	line := sort.Search(len(d.lines), func(i int) bool { return d.lines[i] > off })
	return line, 1 + d.charsBefore(off) - d.charsBefore(d.lines[line-1])
}

// charsBefore is how many characters begin in d's file before off.
func (d *docIndex) charsBefore(off int) int {
	// The end of a file whose length is a multiple of markEvery has no
	// mark of its own.
	k := min(off/markEvery, len(d.marks)-1)
	return d.marks[k] + charStarts(d.data[k*markEvery:off])
}

// at is a problem at byte offset off of d's file.
func (d *docIndex) at(off int, msg string) problem {
	line, col := d.lineCol(off)
	return problem{file: d.file, line: line, col: col, msg: msg}
}

// at is a problem at byte offset off of a file.
func at(file string, data []byte, off int, msg string) problem {
	line, col := lineCol(data, off)
	return problem{file: file, line: line, col: col, msg: msg}
}

// A docIndex is where each value of a file is, by its key path.
//
// Paths are written the way every message in this package writes them:
// keys joined with dots, a list item as [i], and a key that would read as
// more than one quoted in brackets. "providers.a.base_url",
// "instructions[2]", `providers["my.p"].model`. See joinPath.
type docIndex struct {
	file string
	// data is the file, and clean the file with its comments blanked.
	data, clean []byte
	// keys and values hold the byte offset of each path's key and value.
	// A list item has a value and no key.
	keys, values map[string]int
	// lines is the offset each line starts at, and marks how many
	// characters begin before every markEvery bytes; both are made the
	// first time lineCol is asked.
	lines, marks []int
	// spelled is, for each path of the configuration this file writes,
	// the path it writes it at. See raw.
	spelled map[string]string
	// moved is, for each value the opencode reader moved to another key,
	// where the file writes it. See spellMade.
	moved map[string]string
	// expanded is clean with {env:NAME} expanded, which is what the
	// opencode reader reads, once there is one.
	expanded []byte
	// cfg is what the file decoded to, before it was merged with others.
	cfg *Config
}

// raw is the path in d's file that encoding/json reads into path p of the
// configuration, which is how Validate names a problem: p, unless the file
// spells a key of it in another case ("Shell"), which encoding/json reads
// as the same field, or names a top-level block the way opencode or
// Claude Code does ("provider").
func (d *docIndex) raw(p string) string {
	d.spellings()
	return below(d.spelled, p)
}

// movedFrom is where the file writes the value at p of the document the
// opencode reader wrote, which is p unless the reader moved it there.
func (d *docIndex) movedFrom(p string) string {
	d.spellings()
	return below(d.moved, p)
}

func (d *docIndex) spellings() {
	if d.spelled == nil {
		d.spelled, d.moved = map[string]string{}, map[string]string{}
		if v, ok := decodeDoc(d.clean); ok {
			d.spell(v, reflect.TypeFor[Config](), "", "")
			// The reader decides by what a placeholder holds.
			if e, ok := decodeDoc(d.expanded); ok && d.expanded != nil {
				v = e
			}
			d.spellMade(v)
		}
	}
}

// below is p as m writes it: m's own entry for p, or for the nearest
// ancestor of p, which a path below it follows ("Permission.bash",
// "Instructions[1]"), or else p.
func below(m map[string]string, p string) string {
	if r, ok := m[p]; ok {
		return r
	}
	for q := parentPath(p); q != ""; q = parentPath(q) {
		if r, ok := m[q]; ok {
			return r + p[len(q):]
		}
	}
	return p
}

// otherSpellings are the top-level keys the opencode reader takes for
// localcode's own.
var otherSpellings = map[string]string{
	"provider": "providers", "agent": "agents", "mode": "agents", "mcp": "mcp_servers", "mcpServers": "mcp_servers",
}

// aliases are keys a decoder reads into another key's field, when the
// other is not written: what a message says about the value names the
// other.
var aliases = map[reflect.Type]map[string]string{
	reflect.TypeFor[AgentConfig](): {"maxSteps": "steps"},
}

// spell records where d's file writes (raw) each path of the
// configuration (canon) that v, read as a t, holds.
func (d *docIndex) spell(v any, t reflect.Type, raw, canon string) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if s, ok := shapeOf[t]; ok {
		t = s
	} else if _, listed := readAs[t]; !listed && customDecoder(t) {
		return
	}
	m, isObject := v.(map[string]any)
	switch {
	case t.Kind() == reflect.Struct && isObject:
		fields := fieldsOf(t)
		// The fields this object writes under their own key, which an
		// alias does not take the place of.
		own := map[string]bool{}
		for _, k := range sortedKeys(m) {
			if name, _, known := fields.lookup(k); known && m[k] != nil {
				own[name] = true
			}
		}
		type use struct {
			k, name string
			ft      reflect.Type
		}
		var uses []use
		for _, k := range sortedKeys(m) {
			name, ft, known := fields.lookup(k)
			if lc, ok := otherSpellings[k]; !known && ok && canon == "" {
				if k == "mode" && m["agent"] != nil {
					// The opencode reader reads "agent" when both are there.
					continue
				}
				name, ft, known = lc, fields[lc], true
			}
			if k == "agents" && canon == "" && (m["agent"] != nil || m["mode"] != nil) {
				// And it reads "agent" or "mode" over "agents", in that
				// case only: the two hold the same, or the file is refused.
				continue
			}
			if known {
				uses = append(uses, use{k, name, ft})
			}
		}
		for i, u := range uses {
			if _, read := d.spelled[joinPath(canon, u.name)]; read && m[u.k] == nil {
				// null leaves a field as it was, so another spelling's
				// value is the one read.
				continue
			}
			d.spellAs(joinPath(canon, u.name), joinPath(raw, u.k))
			if to, ok := aliases[t][u.name]; ok && !own[to] {
				d.spellAs(joinPath(canon, to), joinPath(raw, u.k))
			}
			if u.ft == nil {
				continue
			}
			// Of a map written in two spellings, encoding/json merges the
			// entries and replaces an entry the later one also has whole:
			// that entry is the later one's.
			v := m[u.k]
			if entries, ok := v.(map[string]any); ok {
				var later []map[string]any
				for _, w := range uses[i+1:] {
					if o, ok := m[w.k].(map[string]any); ok && w.name == u.name {
						later = append(later, o)
					}
				}
				ft := u.ft
				for ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}
				if len(later) > 0 && ft.Kind() == reflect.Map {
					kept := map[string]any{}
					for e, ev := range entries {
						if !slices.ContainsFunc(later, func(o map[string]any) bool { _, ok := o[e]; return ok }) {
							kept[e] = ev
						}
					}
					v = kept
				}
			}
			d.spell(v, u.ft, joinPath(raw, u.k), joinPath(canon, u.name))
		}
	case t.Kind() == reflect.Map && isObject:
		for _, k := range sortedKeys(m) {
			d.spellAs(joinPath(canon, k), joinPath(raw, k))
			d.spell(m[k], t.Elem(), joinPath(raw, k), joinPath(canon, k))
		}
	case t.Kind() == reflect.Slice:
		a, _ := v.([]any)
		for i, item := range a {
			d.spell(item, t.Elem(), indexPath(raw, i), indexPath(canon, i))
		}
	}
}

// spellMade records where the values come from that the opencode reader
// writes under keys a message can name:
//
//   - a provider's api_key and profile from its options, its region from
//     options.region on bedrock, and its headers from options.headers
//     elsewhere, each over the key written in the provider's block, as
//     the reader does (it tells bedrock by npm, else id, else type);
//   - a permission entry from the "tools" entry that switches it, which
//     the reader also writes over the permission block's;
//   - the profile "opencode:default" from a top-level "model", and
//     "opencode:agent:<name>" from that agent's "model", or the agent, in
//     the block the reader reads: "agent", or else "mode"; its top_p from
//     the agent's;
//   - that block as "agents", over an "agents" the file also writes.
//
// What else it moves (a type from npm, base_url from baseURL, compaction's
// auto) it takes only when the value is good, and nothing names it.
func (d *docIndex) spellMade(v any) {
	root, _ := v.(map[string]any)
	for _, block := range []string{"provider", "providers"} {
		providers, _ := root[block].(map[string]any)
		for _, name := range sortedKeys(providers) {
			p, _ := providers[name].(map[string]any)
			opts, _ := p["options"].(map[string]any)
			bedrock := p["type"] == "bedrock"
			if npm, ok := p["npm"]; ok {
				bedrock = npm == "@ai-sdk/amazon-bedrock"
			} else if id, ok := p["id"]; ok {
				bedrock = id == "amazon-bedrock"
			}
			for from, key := range map[string]string{"apiKey": "api_key", "headers": "headers", "region": "region", "profile": "profile"} {
				if opts[from] == nil || from == "headers" && bedrock || from == "region" && !bedrock {
					continue
				}
				at := joinPath(joinPath(joinPath(block, name), "options"), from)
				d.spellAs(joinPath(joinPath("providers", name), key), at)
				d.moved[joinPath(joinPath("providers", name), key)] = at
			}
		}
	}
	tools, _ := root["tools"].(map[string]any)
	for _, k := range sortedKeys(tools) {
		for _, name := range ToolsSwitchedBy(k) {
			d.spellAs(joinPath("permission", name), joinPath("tools", k))
		}
	}
	if _, ok := root["model"].(string); ok {
		d.spellAs(joinPath("profiles", "opencode:default"), "model")
	}
	block := "agent"
	if root[block] == nil {
		block = "mode"
	}
	if root[block] != nil {
		d.moved["agents"] = block
	}
	agents, _ := root[block].(map[string]any)
	for _, name := range sortedKeys(agents) {
		a, _ := agents[name].(map[string]any)
		if a["model"] == nil && a["temperature"] == nil && a["top_p"] == nil {
			// The reader makes a profile of those three and nothing else.
			continue
		}
		prof, at := joinPath("profiles", "opencode:agent:"+name), joinPath(block, name)
		if a["model"] != nil {
			d.spellAs(prof, joinPath(at, "model"))
		} else {
			d.spellAs(prof, at)
		}
		if a["top_p"] != nil {
			d.spellAs(joinPath(prof, "top_p"), joinPath(at, "top_p"))
		}
	}
}

// spellAs records that canon is written at raw. Of two spellings of one
// field in one object ("Shell" and "shell"), the one read is the one whose
// key sorts last: expandEnv decodes the file into maps and encodes it
// again, which sorts the keys, and encoding/json keeps the last value it
// meets. spell visits keys in that order, so the last call is that one.
func (d *docIndex) spellAs(canon, raw string) {
	d.spelled[canon] = raw
}

// place is the problem msg at path, at its key when there is one (the
// thing to look for in an editor) and otherwise at its value. A path the
// file does not have is reported at the nearest one it does, and a path
// with nothing of it in the file at the file alone: line 1 would say the
// problem is in the opening brace.
//
// path is the file's own path to a value, as the {env:} pass, the opencode
// reader and the walks over the decoded file name it: it is looked for as
// written, and then as a path of the configuration (see raw), which is
// how a key opencode's reader renamed is found. A value the reader moved
// to another key (options.apiKey to api_key) is reported at the nearest
// key the file writes, its provider's block.
func (d *docIndex) place(path, msg string) problem {
	return d.placeAs(path, msg, false)
}

// placeRead is place for a path of the configuration as Validate names
// it, which is looked for where the file writes the value that was read.
func (d *docIndex) placeRead(path, msg string) problem {
	return d.placeAs(path, msg, true)
}

func (d *docIndex) placeAs(path, msg string, read bool) problem {
	for p := path; p != ""; p = parentPath(p) {
		if off, ok := d.find(p, read); ok {
			return d.at(off, msg)
		}
	}
	return problem{file: d.file, msg: msg}
}

// find is the offset of p's key, or else of its value.
func (d *docIndex) find(p string, read bool) (int, bool) {
	cands := []string{d.raw(p)}
	if !read {
		cands = []string{p, d.raw(p)}
	}
	for _, c := range cands {
		if off, ok := d.keys[c]; ok {
			return off, true
		}
		if off, ok := d.values[c]; ok {
			return off, true
		}
	}
	return 0, false
}

// placeValue is place at the value rather than the key: for a value of
// the wrong kind, the place to look is the value.
func (d *docIndex) placeValue(path, msg string) problem {
	// The root is a value too: "the file is a list" is about the first
	// thing in it.
	for _, c := range []string{path, d.raw(path)} {
		if off, ok := d.values[c]; ok {
			return d.at(off, msg)
		}
	}
	return d.place(path, msg)
}

// supplies reports whether d's file supplies unit, a part of the
// configuration Config.merge takes from the last file that writes it: an
// entry of a map (entry), which any value replaces, or a top-level key,
// which merge takes when the file's value is not the zero one. It asks the
// Config the file decoded to, so the answer is merge's own, after
// {env:NAME} is expanded and opencode's spellings are read.
func (d *docIndex) supplies(unit string, entry bool) bool {
	if d.cfg == nil {
		return false
	}
	top := unit
	if entry {
		top = parentPath(unit)
	}
	f, ok := topFields()[top]
	if !ok {
		return false
	}
	v := reflect.ValueOf(d.cfg).Elem().FieldByIndex(f)

	if !entry {
		return !v.IsZero()
	}
	if v.Kind() != reflect.Map {
		return false
	}
	return v.MapIndex(reflect.ValueOf(lastKey(unit)).Convert(v.Type().Key())).IsValid()
}

// topFields is the index of each top-level key's field in Config.
var topFields = sync.OnceValue(func() map[string][]int {
	m := map[string][]int{}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[Config]()) {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); f.IsExported() && name != "" && name != "-" {
			m[name] = f.Index
		}
	}
	return m
})

// lastKey is the last key of a path, as the file writes it.
func lastKey(p string) string {
	k := strings.TrimPrefix(p[len(parentPath(p)):], ".")
	if strings.HasPrefix(k, `["`) {
		if u, err := strconv.Unquote(k[1 : len(k)-1]); err == nil {
			return u
		}
	}
	return k
}

// parentPath drops the last key or index of a path.
func parentPath(p string) string {
	last := 0
	for i := 0; i < len(p); {
		switch p[i] {
		case '.':
			last = i
			i++
		case '[':
			last = i
			end := strings.IndexByte(p[i:], ']')
			if i+1 < len(p) && p[i+1] == '"' {
				if q, err := strconv.QuotedPrefix(p[i+1:]); err == nil {
					end = 1 + len(q)
				}
			}
			if end < 0 {
				return p[:last]
			}
			i += end + 1
		default:
			i++
		}
	}
	return p[:last]
}

// joinPath adds a key to a path. A key that would read as more than one,
// or as none (one with '.', '[', ']' or '"' in it, or the empty key), is
// written quoted in brackets: providers["my.p"]. Joined with a dot, a
// provider named "my.p" read as a provider "my" with a key "p", and its
// problem was said at another file's provider "my".
func joinPath(path, key string) string {
	if key == "" || strings.ContainsAny(key, `.[]"`) {
		return path + "[" + strconv.Quote(key) + "]"
	}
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
	return &docIndex{file: file, data: raw, clean: clean, keys: s.keys, values: s.values}, nil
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
		p := d.placeValue(pi.path, pi.msg)
		p.envVar, p.key = pi.envVar, fieldName(pi.path)
		return &configError{kind: kind, problems: []problem{p}}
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
	// The first maxListed are placed and the rest counted, as Validate's.
	more := max(0, len(issues)-maxListed)
	issues = issues[:len(issues)-more]
	ps := make([]problem, len(issues))
	for i, is := range issues {
		ps[i] = d.placeValue(d.movedFrom(is.path), is.msg)
		if is.path == "" && !strings.HasPrefix(is.msg, "the file is") {
			// About the whole object but no key in it: line 1 would point
			// at its opening brace.
			ps[i] = problem{file: d.file, msg: is.msg}
		}
	}
	return &configError{kind: "invalid config", problems: sortedProblems(ps), more: more}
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
	more := max(0, len(keys)-maxListed)
	keys = keys[:len(keys)-more]
	ps := make([]problem, len(keys))
	for i, u := range keys {
		ps[i] = d.place(u.path, unknownKeyNote(u))
	}
	var notes []string
	for _, p := range sortedProblems(ps) {
		notes = append(notes, p.String())
	}
	if more > 0 {
		notes = append(notes, fmt.Sprintf("%s: and %d more keys localcode does not read", d.file, more))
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
	return &configError{kind: "invalid config", problems: sortedProblems(ps), more: ve.more}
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
	entry := entryMaps[unit] && len(prefixes) > 1
	if entry {
		unit = prefixes[len(prefixes)-2]
	}
	for i := len(docs) - 1; i >= 0; i-- {
		if docs[i] != nil && docs[i].supplies(unit, entry) {
			return docs[i].placeRead(path, msg), true
		}
	}
	return problem{}, false
}
