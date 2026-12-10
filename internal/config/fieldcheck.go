package config

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Two questions about a config file that encoding/json answers without
// saying where: which value is of the wrong kind, and which keys it read
// nothing from. Both are answered here by walking the decoded file beside
// the Go type it is decoded into, so each answer comes with the key path
// that docIndex turns into a line.

var (
	unmarshalerType     = reflect.TypeFor[json.Unmarshaler]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// readAs is, for a type whose UnmarshalJSON reads keys its struct does
// not have, or reads one of its keys in more than one shape, what it
// reads. A key mapped to nil is read in any shape, which the type's own
// UnmarshalJSON checks. A type with an UnmarshalJSON and no entry here is
// not looked inside for unknown keys, because nothing here knows what it
// reads.
var readAs = map[reflect.Type]map[string]reflect.Type{
	reflect.TypeFor[Config](): {
		"permission": reflect.TypeFor[Permissions](),
		"autoupdate": nil,
	},
	reflect.TypeFor[AgentConfig](): {
		"tools":    nil,
		"steps":    nil,
		"maxSteps": nil,
	},
}

// shapeOf is, for a type whose UnmarshalJSON decodes through another
// struct, that struct.
var shapeOf = map[reflect.Type]reflect.Type{
	reflect.TypeFor[MCPServerConfig](): reflect.TypeFor[rawMCPServerConfig](),
}

// decodeDoc decodes a document the way the walks below read it: numbers
// as written, so a whole number past 2^53 is not mistaken for a fraction.
func decodeDoc(data []byte) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return nil, false
	}
	return v, true
}

// customDecoder reports whether t decodes itself.
func customDecoder(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return p.Implements(unmarshalerType) || p.Implements(textUnmarshalerType)
}

// typeIssues lists the values in v that encoding/json cannot decode into
// a t, in key order, each with what is wrong with it. An empty list where
// encoding/json refused is a gap in it; the caller then says what
// encoding/json said.
func typeIssues(v any, t reflect.Type, path string, out *[]pathIssue) {
	if v == nil {
		// null decodes into anything, as "leave it as it was".
		return
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Interface {
		return
	}
	if reflect.PointerTo(t).Implements(unmarshalerType) {
		raw, err := json.Marshal(v)
		if err != nil {
			return
		}
		uerr := reflect.New(t).Interface().(json.Unmarshaler).UnmarshalJSON(raw)
		if uerr == nil {
			return
		}
		// The type reads itself, usually through an alias of its own
		// struct, so a field inside it is the more exact place. Only when
		// the value has the shape that struct, map or list reads: a type
		// that also takes a string says so in its own message, and "it
		// takes an object" would leave the string out.
		//
		// encoding/json's own refusal, passed up unwrapped, is a struct
		// that reads only objects saying so in Go's terms, and the walk
		// says it in the file's.
		_, goRefusal := uerr.(*json.UnmarshalTypeError)
		n := len(*out)
		if hasShapeOf(v, t) || goRefusal {
			shapeIssues(v, t, path, out)
		}
		if len(*out) == n {
			msg := strings.TrimPrefix(uerr.Error(), "json: ")
			// A sentence of the type's own, with encoding/json's after it
			// in Go's terms: the sentence is the part for a person.
			if cut := strings.Index(msg, ": json: "); cut > 0 {
				msg = msg[:cut]
			}
			// A sentence about one of the object's own keys, such as
			// "autoupdate is 5 (want true, false, or \"notify\")", is
			// about that key's line: the key that, read alone, is refused
			// in the same words. Of two spellings of it, the later, which
			// is the one read (see spellAs).
			at := path
			if m, ok := v.(map[string]any); ok {
				for _, k := range sortedKeys(m) {
					one, err := json.Marshal(map[string]any{k: m[k]})
					if err != nil {
						continue
					}
					alone := reflect.New(t).Interface().(json.Unmarshaler).UnmarshalJSON(one)
					if alone != nil && alone.Error() == uerr.Error() {
						at = joinPath(path, k)
					}
				}
				// A sentence about two keys at once ("auto_update is
				// false and autoupdate is true, which disagree") is
				// refused for neither alone: it is at the key it names
				// first, in the same way.
				if at == path {
					first, _, _ := strings.Cut(msg, " ")
					for _, k := range sortedKeys(m) {
						if strings.EqualFold(first, k) {
							at = joinPath(path, k)
						}
					}
				}
			}
			*out = append(*out, pathIssue{path: at, msg: describe(path, msg)})
		}
		return
	}
	shapeIssues(v, t, path, out)
}

// hasShapeOf reports whether v is what the struct, map or list under t
// reads: an object for a struct or a map, a list for a slice.
func hasShapeOf(v any, t reflect.Type) bool {
	if s, ok := shapeOf[t]; ok {
		t = s
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		_, ok := v.(map[string]any)
		return ok
	case reflect.Slice, reflect.Array:
		_, ok := v.([]any)
		return ok
	}
	return false
}

// describe puts a path in front of a sentence about it, unless the
// sentence already starts with the key.
func describe(path, msg string) string {
	key := path[strings.LastIndexAny(path, ".[")+1:]
	if path == "" || strings.HasPrefix(msg, key+" ") {
		return msg
	}
	return path + ": " + msg
}

func shapeIssues(v any, t reflect.Type, path string, out *[]pathIssue) {
	if s, ok := shapeOf[t]; ok {
		t = s
	}
	wrong := func(want string) {
		msg := fmt.Sprintf("%s is %s; it takes %s", path, kindOf(v), want)
		if path == "" {
			msg = fmt.Sprintf("the file is %s; a config file holds one JSON object, { }", kindOf(v))
		}
		*out = append(*out, pathIssue{path: path, msg: msg})
	}
	switch t.Kind() {
	case reflect.Pointer:
		typeIssues(v, t.Elem(), path, out)
	case reflect.Struct:
		m, ok := v.(map[string]any)
		if !ok {
			wrong("an object, { }")
			return
		}
		fields := fieldsOf(t)
		for _, k := range sortedKeys(m) {
			if _, ft, known := fields.lookup(k); known && ft != nil {
				typeIssues(m[k], ft, joinPath(path, k), out)
			}
		}
	case reflect.Map:
		m, ok := v.(map[string]any)
		if !ok {
			wrong("an object, { }")
			return
		}
		for _, k := range sortedKeys(m) {
			typeIssues(m[k], t.Elem(), joinPath(path, k), out)
		}
	case reflect.Slice, reflect.Array:
		a, ok := v.([]any)
		if !ok {
			wrong("a list, [ ]")
			return
		}
		for i, item := range a {
			typeIssues(item, t.Elem(), indexPath(path, i), out)
		}
	case reflect.String:
		if _, ok := v.(string); !ok {
			wrong("a string, in double quotes")
		}
	case reflect.Bool:
		if _, ok := v.(bool); !ok {
			wrong("true or false")
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, ok := v.(json.Number)
		if !ok {
			wrong("a whole number")
		} else if _, err := strconv.ParseInt(string(n), 10, t.Bits()); err != nil {
			*out = append(*out, pathIssue{path: path, msg: numberProblem(path, n)})
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, ok := v.(json.Number)
		if !ok {
			wrong("a whole number")
		} else if _, err := strconv.ParseUint(string(n), 10, t.Bits()); err != nil {
			*out = append(*out, pathIssue{path: path, msg: numberProblem(path, n)})
		}
	case reflect.Float32, reflect.Float64:
		n, ok := v.(json.Number)
		if !ok {
			wrong("a number")
		} else if _, err := strconv.ParseFloat(string(n), t.Bits()); err != nil {
			*out = append(*out, pathIssue{path: path, msg: fmt.Sprintf("%s is %s, which is out of range", path, n)})
		}
	}
}

// numberProblem says why a number does not fit a whole-number field. The
// number itself is said: a number in a config file is a limit or a count,
// never a secret.
func numberProblem(path string, n json.Number) string {
	if strings.ContainsAny(string(n), ".eE") {
		return fmt.Sprintf("%s is %s; it takes a whole number", path, n)
	}
	if strings.HasPrefix(string(n), "-") {
		return fmt.Sprintf("%s is %s, which is out of range (it cannot be negative, or is too far below zero)", path, n)
	}
	return fmt.Sprintf("%s is %s, which is out of range", path, n)
}

// kindOf names what a decoded value is, without saying what it holds.
func kindOf(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case json.Number:
		return "a number"
	case bool:
		return "true or false"
	case map[string]any:
		return "an object"
	case []any:
		return "a list"
	}
	return "null"
}

// unknownKey is a key a file writes that nothing reads.
type unknownKey struct {
	path    string // the key's own path
	in      string // the object it is in, "" for the top
	key     string
	suggest string
}

// unknownKeys lists the keys in v that no field of t reads, in key order.
// Keys that start with "//" are the pseudo-comments a plain JSON config
// carries, and "$schema" is an editor's; neither is reported.
func unknownKeys(v any, t reflect.Type, path string, out *[]unknownKey) {
	if v == nil {
		return
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if s, ok := shapeOf[t]; ok {
		t = s
	} else if _, listed := readAs[t]; !listed && customDecoder(t) {
		return
	}
	switch t.Kind() {
	case reflect.Struct:
		m, ok := v.(map[string]any)
		if !ok {
			return
		}
		fields := fieldsOf(t)
		for _, k := range sortedKeys(m) {
			if strings.HasPrefix(k, "//") || k == "$schema" {
				continue
			}
			_, ft, known := fields.lookup(k)
			if !known {
				*out = append(*out, unknownKey{path: joinPath(path, k), in: path, key: k, suggest: fields.closest(k)})
				continue
			}
			if ft != nil {
				unknownKeys(m[k], ft, joinPath(path, k), out)
			}
		}
	case reflect.Map:
		m, ok := v.(map[string]any)
		if !ok {
			return
		}
		for _, k := range sortedKeys(m) {
			unknownKeys(m[k], t.Elem(), joinPath(path, k), out)
		}
	case reflect.Slice, reflect.Array:
		a, ok := v.([]any)
		if !ok {
			return
		}
		for i, item := range a {
			unknownKeys(item, t.Elem(), indexPath(path, i), out)
		}
	}
}

// fieldSet is the keys a struct reads, and the type each is read as.
type fieldSet map[string]reflect.Type

// fieldsOf is the keys encoding/json reads into t, with readAs laid over
// them.
func fieldsOf(t reflect.Type) fieldSet {
	out := fieldSet{}
	addFields(t, out)
	for k, ft := range readAs[t] {
		out[k] = ft
	}
	return out
}

func addFields(t reflect.Type, out fieldSet) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				addFields(ft, out)
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		if _, taken := out[name]; !taken {
			out[name] = f.Type
		}
	}
}

// lookup finds the field encoding/json would put key into, and its name:
// the exact name first, then one that differs only in case, which
// encoding/json accepts.
func (fs fieldSet) lookup(key string) (string, reflect.Type, bool) {
	if ft, ok := fs[key]; ok {
		return key, ft, true
	}
	for _, name := range sortedKeys(fs) {
		if strings.EqualFold(name, key) {
			return name, fs[name], true
		}
	}
	return "", nil, false
}

// closest is the one field name a mistyped key most likely meant, or ""
// when none is close or two are equally close.
func (fs fieldSet) closest(key string) string {
	best, bestD, tie := "", 3, false
	lk := strings.ToLower(key)
	n := utf8.RuneCountInString(key)
	// In any order: a tie suggests nothing, so which name came first
	// cannot change the answer.
	for name := range fs {
		// Two names further apart in length than that are further apart
		// than that, and a key with sixty thousand siblings took most of a
		// second to report when each was measured against every field.
		if diff := n - utf8.RuneCountInString(name); diff > 2 || diff < -2 {
			continue
		}
		d := editDistance(lk, strings.ToLower(name))
		switch {
		case d < bestD:
			best, bestD, tie = name, d, false
		case d == bestD:
			tie = true
		}
	}
	// Two edits in a three-letter key is a different word.
	if best == "" || tie || bestD*3 > len(key) {
		return ""
	}
	return best
}

// editDistance counts the insertions, deletions, substitutions and swaps
// of two neighbours that turn a into b: "defualt" is one swap from
// "default".
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev2 := make([]int, len(rb)+1)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(rb)]
}

// unknownKeyNote is the sentence for a key nothing reads.
func unknownKeyNote(u unknownKey) string {
	msg := fmt.Sprintf("%s is not a key localcode reads", quoteKey(u.key))
	if u.in != "" {
		msg += " in " + u.in
	}
	msg += ", so it is ignored"
	if u.suggest != "" {
		msg += fmt.Sprintf("; did you mean %s?", quoteKey(u.suggest))
	}
	return msg
}
