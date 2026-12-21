package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// {env:NAME} in config.json, substituted from the environment as the file
// is read.
//
// The point is a config file that can be committed, copied between
// machines, or pasted into an issue without carrying an API key in it —
// and, past keys, any value that differs per machine: a base_url, a model
// id, the address of a speech server. It is the same spelling opencode
// uses, so a config written for that works here.
//
// Substitution happens on the way in and nowhere else. Every writer in
// this package goes through updateRawConfig, which re-reads the file from
// disk and rewrites one key at a time, so "always allow" or `localcode
// mcp add` cannot turn a placeholder into the secret it stands for. That
// is the property that makes this safe to use for keys at all, and
// TestWritingBackKeepsThePlaceholder is there to keep it true.
//
// Two forms:
//
//	{env:NAME}            required: the variable must be set and non-empty
//	{env:NAME:-fallback}  optional: the fallback is used when it is not
//
// A missing required variable is an error naming the variable and the
// field it was written in, rather than an empty string. An empty api_key
// fails later, somewhere else, as a 401 that says nothing about the
// config file — which is the failure this whole feature exists to avoid.
var envRef = regexp.MustCompile(`\{env:([A-Za-z_][A-Za-z0-9_]*)(:-[^}]*)?\}`)

// fileRef is opencode's other placeholder, which localcode does not
// expand — and which has to be refused rather than left alone.
//
// Left alone it becomes the value. "{file:~/.keys/anthropic}" is a
// perfectly good 24-character string, so a provider is built with that as
// its api_key and the request comes back 401, or the token goes to an MCP
// server in a header exactly as written. That is the failure {env:} was
// added to prevent, arriving through the placeholder next to it.
//
// Refused rather than implemented because implementing it faithfully
// means splicing a file's contents into the document before it is parsed,
// which is the opposite order from the one this file works in and chose
// on purpose (see expandEnv). Worth doing later; not worth doing halfway.
var fileRef = regexp.MustCompile(`\{file:[^}]*\}`)

// expandEnv substitutes every {env:NAME} in the string values of a JSON
// document, leaving keys, numbers, and structure alone.
//
// It works on the decoded document rather than on the file's bytes: an
// API key containing a quote or a backslash would otherwise be spliced
// into the text and produce a config file that no longer parses, or worse
// one that parses differently.
//
// Objects are written back with their keys sorted, as they were when this
// decoded into maps, except a permission object of patterns, which keeps
// the file's order. Sorted is what settles two spellings of one key that
// differ in case: the decoder keeps the last, and sorted, that is the one
// in the field's own case. A pattern object is read in file order with the
// last match winning, and sorted, {"docs/*": "allow", "*.env": "deny"}
// came back with the deny first, so docs/.env was allowed. (Found by
// review.)
//
// Numbers are written back as they were written. Through float64 an
// integer past 2^53 comes back as a different number, silently — no field
// here holds one today, and the guarantee worth having is that this
// rewrites whatever it was given rather than the fields this version
// happens to know about.
func expandEnv(data []byte, lookup func(string) (string, bool)) ([]byte, error) {
	var doc json.RawMessage
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		// Not this function's error to report: the caller parses the same
		// bytes into a Config and says what is wrong with them there.
		return data, nil
	}
	return expandRaw(doc, "", orderSorted, lookup)
}

// keyOrder is how expandRaw writes an object's keys.
type keyOrder int

const (
	orderSorted keyOrder = iota
	// orderPermission is the permission block: its tools' objects keep
	// their order.
	orderPermission
	orderFile
)

// expandRaw is one JSON value with its strings expanded. Members are
// expanded in the order they are written back, so a file with two bad
// placeholders reports the same one every time. An error that moves
// around between runs is one people learn to distrust.
func expandRaw(raw json.RawMessage, path string, order keyOrder, lookup func(string) (string, bool)) ([]byte, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return raw, nil
	}
	switch raw[0] {
	case '{':
		type member struct {
			key   string
			value json.RawMessage
		}
		var members []member
		dec := json.NewDecoder(bytes.NewReader(raw))
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, _ := kt.(string)
			var v json.RawMessage
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			members = append(members, member{key, v})
		}
		if order != orderFile {
			// Stable, so a key written twice keeps its last value last.
			sort.SliceStable(members, func(a, b int) bool { return members[a].key < members[b].key })
		}
		var out bytes.Buffer
		out.WriteByte('{')
		for i, m := range members {
			if i > 0 {
				out.WriteByte(',')
			}
			inner := orderSorted
			switch {
			case order == orderPermission:
				inner = orderFile
			case strings.EqualFold(m.key, "permission"):
				// The top level's, and an agent's own (agents.<name>,
				// opencode's agent.<name>), which is read the same way.
				// (Found by review.)
				inner = orderPermission
			}
			v, err := expandRaw(m.value, joinPath(path, m.key), inner, lookup)
			if err != nil {
				return nil, err
			}
			k, _ := json.Marshal(m.key)
			out.Write(k)
			out.WriteByte(':')
			out.Write(v)
		}
		out.WriteByte('}')
		return out.Bytes(), nil
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, err
		}
		var out bytes.Buffer
		out.WriteByte('[')
		for i, item := range items {
			if i > 0 {
				out.WriteByte(',')
			}
			v, err := expandRaw(item, indexPath(path, i), orderSorted, lookup)
			if err != nil {
				return nil, err
			}
			out.Write(v)
		}
		out.WriteByte(']')
		return out.Bytes(), nil
	case '"':
		var str string
		if err := json.Unmarshal(raw, &str); err != nil {
			return nil, err
		}
		expanded, err := expandString(str, path, lookup)
		if err != nil {
			return nil, err
		}
		return json.Marshal(expanded)
	default:
		return raw, nil
	}
}

func expandString(s, path string, lookup func(string) (string, bool)) (string, error) {
	if ref := fileRef.FindString(s); ref != "" {
		return "", &pathIssue{path: path, msg: fmt.Sprintf("%s uses %s, which localcode does not expand — it would be sent as that literal text. "+
			"Read the file into an environment variable and use {env:NAME}, or write the value in", fieldName(path), ref)}
	}
	var bad error
	out := envRef.ReplaceAllStringFunc(s, func(ref string) string {
		m := envRef.FindStringSubmatch(ref)
		name, fallback := m[1], m[2]
		value, ok := lookup(name)
		if ok && value != "" {
			return value
		}
		if fallback != "" {
			return strings.TrimPrefix(fallback, ":-")
		}
		if bad == nil {
			// The variable's name, never its value: this error goes to a
			// terminal, into a log, and into an issue report.
			bad = &pathIssue{path: path, envVar: name, msg: fmt.Sprintf("%s is not set in the environment, and %s asks for it as {env:%s} "+
				"(use {env:%s:-fallback} if it is meant to be optional)", name, fieldName(path), name, name)}
		}
		return ref
	})
	if bad != nil {
		return "", bad
	}
	return out, nil
}

// fieldName describes where in the file a placeholder was, since "NAME is
// not set" on its own leaves someone grepping a config they may not have
// written.
func fieldName(path string) string {
	if path == "" {
		return "the config file"
	}
	return path
}

// osLookup is expandEnv's lookup in a real run. A test passes its own
// rather than setting variables on the process, which no parallel test
// can do safely.
func osLookup(name string) (string, bool) { return os.LookupEnv(name) }
