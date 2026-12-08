package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// The changes a page makes to a value that holds several items: the panel
// widths, the panels each conversation shows, the folded groups.
//
// Each desktop window has its own daemon and its own copy of the values,
// read from the file when its page started. A page that wrote a whole
// value after changing one item in its copy put every other item back to
// what it had read then, and so undid what another window had changed
// since. Reading the file again before each change, with a request the
// page waited on, closed most of that and held the page still for as long
// as the daemon took to answer.
//
// So the page sends the change and not the value, and the daemon makes it
// to the value as the file has it at that moment, under a lock every
// daemon on the file takes. An item the change does not name is left as
// the file has it. The page draws its own copy at once and takes the
// file's value from the answer.
//
// The same operations are made in the page (js/itemops.js) to its own
// copy. testdata/window_state_ops.json is the one list of cases both are
// held to.

// windowStateOp is one change. Which fields it carries depends on op.
type windowStateOp struct {
	Op     string          `json:"op"`
	Value  json.RawMessage `json:"value,omitempty"`  // set, init
	Fields json.RawMessage `json:"fields,omitempty"` // merge
	Items  nameList        `json:"items,omitempty"`  // add, remove
	From   *string         `json:"from,omitempty"`   // rename
	To     *string         `json:"to,omitempty"`     // rename
	ID     *string         `json:"id,omitempty"`     // entry, drop
	Change json.RawMessage `json:"change,omitempty"` // entry
	Else   nameList        `json:"else,omitempty"`   // entry
	Keep   int             `json:"keep,omitempty"`   // entry
}

// nameList is the names a change carries. Go reads null into a string as
// "" without an error, and null is not a name: a list with one is
// refused.
type nameList []string

func (l *nameList) UnmarshalJSON(data []byte) error {
	var raw []*string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw == nil {
		*l = nil
		return nil
	}
	out := make(nameList, len(raw))
	for i, s := range raw {
		if s == nil {
			return errors.New("a name is a string, not null")
		}
		out[i] = *s
	}
	*l = out
	return nil
}

// maxWindowStateKeep bounds an entry list. The page keeps two hundred.
const maxWindowStateKeep = 10000

// stateField is one name of a JSON object and its value, in the order the
// object has them.
type stateField struct {
	name  string
	value json.RawMessage
}

// parseObject reads a JSON object with its names in order. A name that
// comes twice keeps its first place and its last value, as JSON.parse
// does. ok is false for anything that is not an object.
func parseObject(data []byte) (fields []stateField, ok bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, false
	}
	at := map[string]int{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		name, isName := tok.(string)
		if !isName {
			return nil, false
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, false
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, v); err != nil {
			return nil, false
		}
		if i, seen := at[name]; seen {
			fields[i].value = compact.Bytes()
			continue
		}
		at[name] = len(fields)
		fields = append(fields, stateField{name, compact.Bytes()})
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	return fields, true
}

// quote writes s as JSON.stringify does, so the daemon and the page
// write the same text for the same value. Go's encoder does not: it
// escapes <, > and & unless told not to, and U+2028 and U+2029 whatever
// it is told, all of which a group's name can hold. It also writes
// backspace and form feed as \u0008 and \u000c, where JSON.stringify
// writes \b and \f.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// quoteList writes a list of names as JSON.stringify does.
func quoteList(list []string) string {
	parts := make([]string, len(list))
	for i, s := range list {
		parts[i] = quote(s)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func writeObject(fields []stateField) string {
	var b strings.Builder
	b.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(quote(f.name))
		b.WriteByte(':')
		b.Write(f.value)
	}
	b.WriteByte('}')
	return b.String()
}

// stringList reads a value as a list of names: the strings of a JSON
// array, each once, in the order they first come. Anything else is an
// empty list, as the page reads it.
func stringList(v *string) []string {
	out := []string{}
	if v == nil {
		return out
	}
	var raw []json.RawMessage
	if json.Unmarshal([]byte(*v), &raw) != nil {
		return out
	}
	seen := map[string]bool{}
	for _, r := range raw {
		s, ok := jsonString(r)
		if !ok || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// jsonString reads raw as a JSON string. Go reads null into a string as
// "" without an error, and null is not a name.
func jsonString(raw json.RawMessage) (string, bool) {
	var s *string
	if json.Unmarshal(raw, &s) != nil || s == nil {
		return "", false
	}
	return *s, true
}

func listHas(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func listWithout(list []string, drop func(string) bool) []string {
	out := []string{}
	for _, x := range list {
		if !drop(x) {
			out = append(out, x)
		}
	}
	return out
}

// stateEntry is one item of an entry list: an id and the names it holds.
type stateEntry struct {
	id    string
	names []string
}

// entryList reads a value as entries, the one changed longest ago first:
// a JSON array of [id, [names]]. An element of another shape is dropped,
// and so is a name that is not a string, as the page reads it.
func entryList(v *string) []stateEntry {
	out := []stateEntry{}
	if v == nil {
		return out
	}
	var raw []json.RawMessage
	if json.Unmarshal([]byte(*v), &raw) != nil {
		return out
	}
	for _, r := range raw {
		var pair []json.RawMessage
		if json.Unmarshal(r, &pair) != nil || len(pair) < 2 {
			continue
		}
		id, ok := jsonString(pair[0])
		var names []json.RawMessage
		if !ok || json.Unmarshal(pair[1], &names) != nil || names == nil {
			continue
		}
		e := stateEntry{id: id, names: []string{}}
		for _, n := range names {
			if s, ok := jsonString(n); ok {
				e.names = append(e.names, s)
			}
		}
		out = append(out, e)
	}
	return out
}

func writeEntries(list []stateEntry) string {
	parts := make([]string, len(list))
	for i, e := range list {
		parts[i] = "[" + quote(e.id) + "," + quoteList(e.names) + "]"
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// nullableString reads a JSON string or null.
func nullableString(raw json.RawMessage) (*string, error) {
	var s *string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, errors.New("a value is a string or null")
	}
	return s, nil
}

// check refuses an operation the page would not send, before anything is
// read or written.
func (op windowStateOp) check() error {
	switch op.Op {
	case "set", "init":
		if op.Value == nil {
			return fmt.Errorf("%s needs a value", op.Op)
		}
		v, err := nullableString(op.Value)
		if err != nil {
			return err
		}
		if op.Op == "init" && v == nil {
			return errors.New("init needs a string")
		}
	case "merge":
		if _, ok := parseObject(op.Fields); !ok {
			return errors.New("merge needs fields, an object")
		}
	case "add", "remove":
		if op.Items == nil {
			return fmt.Errorf("%s needs items", op.Op)
		}
	case "rename":
		if op.From == nil || op.To == nil {
			return errors.New("rename needs from and to")
		}
	case "entry":
		if op.ID == nil {
			return errors.New("entry needs an id")
		}
		if op.Change != nil {
			fields, ok := parseObject(op.Change)
			if !ok {
				return errors.New("an entry's change is an object of names to true or false")
			}
			for _, f := range fields {
				var b bool
				if json.Unmarshal(f.value, &b) != nil {
					return errors.New("an entry's change is an object of names to true or false")
				}
			}
		}
		if op.Keep < 1 || op.Keep > maxWindowStateKeep {
			return fmt.Errorf("an entry list keeps between 1 and %d", maxWindowStateKeep)
		}
	case "drop":
		if op.ID == nil {
			return errors.New("drop needs an id")
		}
	default:
		return fmt.Errorf("%q is not a change the window makes", op.Op)
	}
	return nil
}

// apply makes the change to v, the value as the file has it (nil when it
// has none). Each operation names the items it changes and leaves every
// other one as it is.
func (op windowStateOp) apply(v *string) *string {
	str := func(s string) *string { return &s }
	switch op.Op {
	case "set":
		s, _ := nullableString(op.Value)
		return s
	case "init":
		// What a page held before the file existed, handed over: it does
		// not replace what another window has written since.
		if v != nil {
			return v
		}
		s, _ := nullableString(op.Value)
		return s
	case "merge":
		var fields []stateField
		if v != nil {
			fields, _ = parseObject([]byte(*v))
		}
		patch, _ := parseObject(op.Fields)
		for _, p := range patch {
			replaced := false
			for i := range fields {
				if fields[i].name == p.name {
					fields[i].value = p.value
					replaced = true
				}
			}
			if !replaced {
				fields = append(fields, p)
			}
		}
		return str(writeObject(fields))
	case "add":
		list := stringList(v)
		for _, s := range op.Items {
			if !listHas(list, s) {
				list = append(list, s)
			}
		}
		return str(quoteList(list))
	case "remove":
		list := listWithout(stringList(v), func(s string) bool { return listHas(op.Items, s) })
		return str(quoteList(list))
	case "rename":
		list := stringList(v)
		if *op.From != *op.To && listHas(list, *op.From) {
			list = listWithout(list, func(s string) bool { return s == *op.From })
			if !listHas(list, *op.To) {
				list = append(list, *op.To)
			}
		}
		return str(quoteList(list))
	case "entry":
		list := entryList(v)
		var names []string
		found := false
		for _, e := range list {
			if e.id == *op.ID {
				names, found = append([]string{}, e.names...), true
				break
			}
		}
		if !found {
			names = append([]string{}, op.Else...)
		} else {
			change, _ := parseObject(op.Change)
			for _, c := range change {
				var on bool
				_ = json.Unmarshal(c.value, &on)
				switch {
				case on && !listHas(names, c.name):
					names = append(names, c.name)
				case !on:
					names = listWithout(names, func(s string) bool { return s == c.name })
				}
			}
		}
		list = append(entriesWithout(list, *op.ID), stateEntry{id: *op.ID, names: names})
		if len(list) > op.Keep {
			list = list[len(list)-op.Keep:]
		}
		return str(writeEntries(list))
	case "drop":
		return str(writeEntries(entriesWithout(entryList(v), *op.ID)))
	}
	return v
}

// entriesWithout is the entries other than id's.
func entriesWithout(list []stateEntry, id string) []stateEntry {
	out := []stateEntry{}
	for _, e := range list {
		if e.id != id {
			out = append(out, e)
		}
	}
	return out
}

// windowStateWrite is what a request asks for one name: a value, or
// changes to the value the file has.
type windowStateWrite struct {
	value *string
	ops   []windowStateOp
}

// parseWindowStateWrite reads one name's part of a request: a string, null,
// or {"ops": [...]}.
func parseWindowStateWrite(raw json.RawMessage) (windowStateWrite, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var body struct {
			Ops []windowStateOp `json:"ops"`
		}
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil || body.Ops == nil {
			return windowStateWrite{}, errors.New(`changes are sent as {"ops": [...]}`)
		}
		for _, op := range body.Ops {
			if err := op.check(); err != nil {
				return windowStateWrite{}, err
			}
		}
		return windowStateWrite{ops: body.Ops}, nil
	}
	v, err := nullableString(raw)
	if err != nil {
		return windowStateWrite{}, err
	}
	return windowStateWrite{value: v}, nil
}

// to is the value after the write, from cur, the value the file has.
func (w windowStateWrite) to(cur *string) *string {
	if w.ops == nil {
		return w.value
	}
	v := cur
	for _, op := range w.ops {
		v = op.apply(v)
	}
	return v
}
