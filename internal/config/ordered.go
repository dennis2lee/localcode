package config

import (
	"bytes"
	"encoding/json"
	"sort"
)

// Objects written back in the order the file had them.
//
// A Go map has no order, and encoding/json writes one sorted. Every
// writer here reads an object into a map, changes a key and writes it
// back, so a person's config came back alphabetised the first time this
// program touched it: a diff of one toggle showed every key moving. The
// order is read off the file instead and kept, and a key the change adds
// goes after the ones that were there.

// objectKeys lists the keys of the JSON object in data in the order they
// are written. It reports false for anything that is not an object, and
// the caller then has no order to keep. A key written twice is listed
// where it first appears, which is where a reader of the file looks for
// it.
func objectKeys(data []byte) ([]string, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, false
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, false
	}
	var keys []string
	seen := map[string]bool{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, false
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, false
		}
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	return keys, true
}

// marshalOrdered encodes m as a compact JSON object. The keys in order
// that m still has come first, in that order. The rest follow sorted, so
// the same change always writes the same bytes.
func marshalOrdered(order []string, m map[string]json.RawMessage) ([]byte, error) {
	keys := make([]string, 0, len(m))
	placed := map[string]bool{}
	for _, key := range order {
		if _, ok := m[key]; ok && !placed[key] {
			placed[key] = true
			keys = append(keys, key)
		}
	}
	var rest []string
	for key := range m {
		if !placed[key] {
			rest = append(rest, key)
		}
	}
	sort.Strings(rest)
	keys = append(keys, rest...)

	var b bytes.Buffer
	b.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		name, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		b.Write(name)
		b.WriteByte(':')
		value, err := json.Marshal(m[key])
		if err != nil {
			return nil, err
		}
		b.Write(value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}
