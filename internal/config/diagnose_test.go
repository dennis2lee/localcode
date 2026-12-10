package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeConfig writes body to a config.json of its own and returns the path.
func writeDiagConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// loadErr is the error Load gives for body, with the file's path cut down
// to its name so a want can be written without it.
func loadErr(t *testing.T, body string) string {
	t.Helper()
	p := writeDiagConfig(t, body)
	_, _, err := Load(p)
	if err == nil {
		t.Fatalf("Load accepted:\n%s", body)
	}
	return strings.ReplaceAll(err.Error(), p, "config.json")
}

const okProvider = `"providers": {"a": {"type": "openai-compat", "base_url": "http://x"}}`

// Every syntax mistake a hand-written config is likely to have, each said
// at the line and column it is on and in words about the mistake rather
// than about the parser's state.
func TestSyntaxErrorsSayWhereAndWhy(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"missing comma between members", "{\n  \"shell\": \"bash\"\n  \"mouse\": true\n}\n",
			`config.json:2:18: a ',' is missing after this value; the next one starts on line 3`},
		{"missing comma after an object", "{\n  \"providers\": {\n  }\n  \"shell\": \"bash\"\n}\n",
			`config.json:3:4: a ',' is missing after this value; the next one starts on line 4`},
		{"missing comma on one line", `{"shell": "bash" "mouse": true}`,
			`config.json:1:17: a ',' is missing after this value` + "\x00"},
		{"missing comma in a list", "{\"instructions\": [\"a\" \"b\"]}",
			`config.json:1:22: a ',' is missing after this value`},
		{"missing colon", `{"shell" "bash"}`,
			`config.json:1:10: expected ':' after the key "shell", found '"'`},
		{"unquoted key", "{\n  shell: \"bash\"\n}",
			`config.json:2:3: the key shell needs double quotes around it: "shell"`},
		{"single-quoted key", "{\n  'shell': 'bash'\n}",
			`config.json:2:3: a key takes double quotes ("), not single ones (')`},
		{"single-quoted value", `{"shell": 'bash'}`,
			`config.json:1:11: text takes double quotes ("), not single ones (')`},
		{"bare word", `{"shell": bash}`,
			`config.json:1:11: a word with no quotes around it is not a JSON value`},
		{"capital True", `{"mouse": True}`,
			`config.json:1:11: JSON writes True in lower case: true`},
		{"typographic quote", "{\"shell\": \u201cbash\u201d}",
			`config.json:1:11: expected a value, found the typographic quote ` + "\u201c"},
		{"string runs off its line", "{\n  \"shell\": \"bash\n}",
			`config.json:2:12: this text is not closed on its line`},
		{"string never closed", "{\"shell\": \"bash",
			`config.json:1:11: this text is never closed`},
		{"tab in a string", "{\"shell\": \"a\tb\"}",
			`config.json:1:13: a string cannot hold a tab as typed; write \t`},
		{"windows path", `{"shell": "C:\Windows\cmd.exe"}`,
			`config.json:1:14: \W is not an escape JSON knows. A backslash is written \\`},
		{"short unicode escape", `{"shell": "\u12"}`,
			`config.json:1:12: \u takes four hex digits`},
		{"leading zero", `{"max_concurrent_tasks": 04}`,
			`config.json:1:26: a number cannot start with 0 followed by more digits`},
		{"plus sign", `{"max_concurrent_tasks": +4}`,
			`config.json:1:26: a number cannot start with '+'`},
		{"bare decimal point", `{"max_concurrent_tasks": .5}`,
			`config.json:1:26: a number needs a digit before its decimal point`},
		{"decimal point with nothing after", `{"max_concurrent_tasks": 1.}`,
			`config.json:1:26: a decimal point must be followed by a digit`},
		{"exponent with no digits", `{"max_concurrent_tasks": 1e}`,
			`config.json:1:26: an exponent must have digits`},
		{"number run into letters", `{"max_concurrent_tasks": 10s}`,
			`config.json:1:26: this is not a JSON number`},
		{"value missing", `{"shell": }`,
			`config.json:1:11: a value is missing before this '}'`},
		{"two commas", `{"shell": "a",, "mouse": true}`,
			`config.json:1:15: expected a key in double quotes, found ','`},
		{"two commas at the end", `{"shell": "a",,}`,
			`config.json:1:16: expected a key before this '}'; a ',' is written twice before it`},
		{"wrong closer", "{\n  \"shell\": \"a\"\n]",
			`config.json:3:1: this ']' closes the '{' on line 1, which takes '}'`},
		{"brace never closed", "{\n  \"providers\": {\n    \"a\": {}\n",
			`config.json:2:16: the file ends before the '{' here is closed; a '}' is missing`},
		{"stray closing brace", "{\n  \"shell\": \"a\"\n}\n}\n",
			`config.json:4:1: '}' after the end of the configuration, which closes on line 3; delete it, or move it inside`},
		{"second object", "{}\n{\"shell\": \"a\"}\n",
			`config.json:2:1: '{' after the end of the configuration, which closes on line 1`},
		{"empty", "",
			`config.json:1:1: the file is empty; a config file holds one JSON object, as in {}`},
		{"comments only", "// nothing yet\n",
			`config.json:1:1: the file is empty`},
		{"comment never closed", "{\n  \"shell\": \"a\" /* about the shell\n}\n",
			`config.json:2:16: this comment is never closed: a /* needs a */ after it`},
		{"byte order mark", "\xef\xbb\xbf{}",
			`config.json:1:1: the file starts with a byte order mark`},
		{"column counts characters", "{\"shell\": \"\ud55c\uae00\" \"mouse\": true}",
			`config.json:1:15: a ',' is missing after this value`},
		{"windows line ends", "{\r\n  \"shell\": \"a\"\r\n  \"mouse\": true\r\n}\r\n",
			`config.json:2:15: a ',' is missing after this value; the next one starts on line 3`},
		{"key twice before a syntax mistake", `{"shell": "a", "shell": "b" "mouse": true}`,
			`config.json:1:28: a ',' is missing after this value`},
		{"after a comment", "{\n  // a note\n  /* two\n     lines */ \"shell\": bash\n}",
			`config.json:4:24: a word with no quotes around it`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := loadErr(t, c.body)
			want, exact := strings.CutSuffix(c.want, "\x00")
			want = "parse config " + want
			if exact && got != want || !strings.HasPrefix(got, want) {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}

// The scanner only describes a refusal; encoding/json makes it. On random
// documents it must accept every one encoding/json accepts, and find a
// place for every one it refuses.
func TestScannerAgreesWithEncodingJSON(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	atoms := []string{"{", "}", "[", "]", ",", ":", `"k"`, `"v"`, "1", "-0.5e3", "true", "null", " ", "\n", `"a\"b"`, `"\u00e9"`, "x", "'", "01", `"\q"`}
	for n := 0; n < 200000; n++ {
		var b strings.Builder
		for k := r.Intn(12); k >= 0; k-- {
			b.WriteString(atoms[r.Intn(len(atoms))])
		}
		agree(t, []byte(b.String()))
	}
	for n := 0; n < 20000; n++ {
		doc, _ := json.MarshalIndent(randomValue(r, 4), "", strings.Repeat(" ", r.Intn(3)))
		agree(t, doc)
	}
}

func FuzzScannerAgreesWithEncodingJSON(f *testing.F) {
	f.Add([]byte(`{"a": [1, {"b": "c"}], "d": null}`))
	f.Add([]byte(`{"a": 1 "b": 2}`))
	f.Add([]byte(`{"a": 1, "a": 2}`))
	f.Fuzz(func(t *testing.T, data []byte) { agree(t, data) })
}

// agree checks checkJSON on data against encoding/json and an independent
// account of duplicate keys.
func agree(t *testing.T, data []byte) {
	t.Helper()
	_, err := checkJSON("f", data, data)
	valid := json.Valid(data)
	dup := valid && hasDuplicateKey(data)
	switch {
	case valid && !dup && err != nil:
		t.Fatalf("refused a document encoding/json reads: %q: %v", data, err)
	case (!valid || dup) && err == nil:
		t.Fatalf("accepted %q (valid %v, duplicate key %v)", data, valid, dup)
	case err != nil && len(err.problems) == 1 && err.problems[0].line == 0 && err.problems[0].msg != "the file is not JSON":
		t.Fatalf("no place for %q: %v", data, err)
	}
}

// hasDuplicateKey is a second account of duplicate keys, through
// encoding/json's own tokenizer: a key written twice in one object, other
// than a "//" pseudo-comment.
func hasDuplicateKey(data []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	type frame struct {
		obj     bool
		keyNext bool
		keys    map[string]bool
	}
	var stack []*frame
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return false
		}
		if err != nil {
			return false
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if d, ok := tok.(json.Delim); ok && (d == '}' || d == ']') {
			stack = stack[:len(stack)-1]
			if len(stack) > 0 && stack[len(stack)-1].obj {
				stack[len(stack)-1].keyNext = true
			}
			continue
		}
		if top != nil && top.obj && top.keyNext {
			k := tok.(string)
			if top.keys[k] && !strings.HasPrefix(k, "//") {
				return true
			}
			top.keys[k] = true
			top.keyNext = false
			continue
		}
		if d, ok := tok.(json.Delim); ok {
			stack = append(stack, &frame{obj: d == '{', keyNext: d == '{', keys: map[string]bool{}})
			continue
		}
		if top != nil && top.obj {
			top.keyNext = true
		}
	}
}

func randomValue(r *rand.Rand, depth int) any {
	switch k := r.Intn(7); {
	case depth == 0 || k == 0:
		return []any{"text", 1.5, true, nil, "é\n\"", -3}[r.Intn(6)]
	case k < 4:
		m := map[string]any{}
		for i := r.Intn(4); i > 0; i-- {
			m[[]string{"a", "b", "//", "é", "k\"q"}[r.Intn(5)]] = randomValue(r, depth-1)
		}
		return m
	default:
		var a []any
		for i := r.Intn(4); i > 0; i-- {
			a = append(a, randomValue(r, depth-1))
		}
		return a
	}
}

// A key written twice keeps the last and drops the first without a word
// in encoding/json, and under "permission" the one dropped can be a deny.
func TestDuplicateKeysAreRefused(t *testing.T) {
	got := loadErr(t, "{\n  \"permission\": {\n    \"bash\": \"deny\",\n    \"bash\": \"allow\"\n  }\n}\n")
	want := `parse config config.json:4:5: "bash" is written twice in this object, here and on line 3; only the last would be read, so keep one`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// Spelled differently, read the same.
	got = loadErr(t, "{\"shell\": \"a\", \"sh\\u0065ll\": \"b\"}")
	if !strings.Contains(got, `"shell" is written twice`) {
		t.Errorf("an escaped spelling of the same key: %s", got)
	}
	// The pseudo-comments a plain JSON config carries are written once per
	// key they are about, so "//" twice in one object is ordinary.
	p := writeDiagConfig(t, "{\n  \"//\": \"one\",\n  \"//\": \"two\",\n  "+okProvider+"\n}\n")
	if _, _, err := Load(p); err != nil {
		t.Errorf("repeated pseudo-comments: %v", err)
	}
	// The same key in two objects is two keys.
	p = writeDiagConfig(t, `{"providers": {"a": {"type": "openai-compat", "base_url": "x"}, "b": {"type": "openai-compat", "base_url": "x"}}}`)
	if _, _, err := Load(p); err != nil {
		t.Errorf("one key in two objects: %v", err)
	}
}

// A value of the wrong kind is said at its own line, with the path to it
// and what it takes, and every one of them at once.
func TestTypeErrorsSayWhichKeyAndLine(t *testing.T) {
	got := loadErr(t, "{\n  \"providers\": {\n    \"a\": {\"type\": \"openai-compat\", \"base_url\": \"x\",\n      \"max_concurrent_tasks\": \"4\"}\n  }\n}\n")
	want := `invalid config config.json:4:31: providers.a.max_concurrent_tasks is a string; it takes a whole number`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	got = loadErr(t, "{\n  \"shell\": 5,\n  \"mouse\": \"on\",\n  \"profiles\": {\"p\": {\"top_k\": 1.5}},\n  \"instructions\": [\"a\", 7]\n}\n")
	for _, w := range []string{
		"invalid config: 4 problems",
		"\n  config.json:2:12: shell is a number; it takes a string, in double quotes",
		"\n  config.json:3:12: mouse is a string; it takes true or false",
		"\n  config.json:4:31: profiles.p.top_k is 1.5; it takes a whole number",
		"\n  config.json:5:25: instructions[1] is a number; it takes a string, in double quotes",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in:\n%s", w, got)
		}
	}
	// In the order of the file, not of the keys.
	if strings.Index(got, ":2:12:") > strings.Index(got, ":3:12:") {
		t.Errorf("out of file order:\n%s", got)
	}

	got = loadErr(t, "[1, 2]\n")
	if want := `invalid config config.json:1:1: the file is a list; a config file holds one JSON object, { }`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// A sentence a type writes about one of its keys is at that key.
	got = loadErr(t, "{\n  \"shell\": \"a\",\n  \"autoupdate\": 5\n}\n")
	if want := `invalid config config.json:3:17: autoupdate is 5 (want true, false, or "notify")`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// And one about two keys, at the one it names first.
	got = loadErr(t, "{\n  \"shell\": \"bash\",\n  \"auto_update\": false,\n  \"autoupdate\": true\n}")
	if want := `invalid config config.json:3:18: auto_update is false and autoupdate is true, which disagree; keep one of them`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// And one it writes about a key that is not its first word.
	got = loadErr(t, "{\n  \"agents\": {\n    \"a\": {\n      \"tools\": 42\n    }\n  }\n}")
	if want := `invalid config config.json:4:16: agents.a: agent tools must be an array of tool names or an object of booleans`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// A type that reads itself says what it wants, at its own key.
	got = loadErr(t, "{\n  \"permission\": 5\n}\n")
	if want := "invalid config config.json:2:17: permission must be a decision string or an object of tool rules"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// What Validate finds is reported all at once, each at the line of the
// value it is about.
func TestValidationReportsEveryProblemAtItsLine(t *testing.T) {
	got := loadErr(t, `{
  "providers": {"a": {"type": "openai-compat", "base_url": "x"}},
  "profiles": {
    "q": {"provider": "a", "model": "m", "effort": "huge"},
    "p": {"provider": "b", "model": "m"}
  },
  "default_profile": "missing"
}
`)
	want := "invalid config: 3 problems" +
		"\n  config.json:4:42: profile \"q\": effort is \"huge\", which is not one of off, low, medium, high, xhigh" +
		"\n  config.json:5:11: profile \"p\" references unknown provider \"b\"" +
		"\n  config.json:7:3: default_profile \"missing\" not found in profiles"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}

	got = loadErr(t, `{"providers": {"a": {"type": "nope", "base_url": "x"}}}`)
	if want := `invalid config config.json:1:22: provider "a" has unknown type "nope" (want one of anthropic, bedrock, openai-compat)`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// A problem in a merged configuration is reported in the file that wrote
// the value, which is the last one to write the unit a later file replaces.
func TestValidationNamesTheFileThatSuppliedTheValue(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "global.json")
	project := filepath.Join(dir, "project.json")
	write := func(p, body string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	load := func() string {
		t.Helper()
		_, _, err := loadMergedFrom([]source{{path: global}, {path: project}}, dir)
		if err == nil {
			t.Fatal("loaded")
		}
		return err.Error()
	}

	write(global, "{\n  "+okProvider+",\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\"}}\n}\n")
	write(project, "{\n  \"profiles\": {\n    \"q\": {\"provider\": \"b\", \"model\": \"m\"}\n  }\n}\n")
	if got, want := load(), "invalid config "+project+":3:11: profile \"q\" references unknown provider \"b\""; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	write(global, "{\n  "+okProvider+",\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\", \"top_k\": -1}}\n}\n")
	// The project writes profiles too, and not this one.
	write(project, "{\"profiles\": {\"q\": {\"provider\": \"a\", \"model\": \"m\"}}, \"default_profile\": \"p\"}\n")
	if got, want := load(), "invalid config "+global+":3:53: profile \"p\": top_k is -1"; !strings.HasPrefix(got, want) {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// The project's profile replaces the global one whole, so a provider
	// it leaves out is its own omission, not the global file's line.
	write(global, "{\n  "+okProvider+",\n  \"profiles\": {\"p\": {\"provider\": \"zz\", \"model\": \"m\"}}\n}\n")
	write(project, "{\n  \"profiles\": {\n    \"p\": {\"model\": \"m\"}\n  }\n}\n")
	if got, want := load(), "invalid config "+project+":3:5: profile \"p\" references unknown provider \"\""; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// A value Config.merge does not take from the later file leaves the
	// problem in the earlier one: null, and "" or 0 where the field is not
	// a pointer.
	for _, c := range []struct{ global, project, want string }{
		{`"default_profile": "nope"`, `"default_profile": ""`, global + `:2:3: default_profile "nope" not found in profiles`},
		// An entry of a map is replaced by null too.
		{okProvider + `, "profiles": {"p": {"provider": "a", "model": "m"}}`, `"profiles": {"p": null}`,
			project + `:2:16: profile "p" references unknown provider ""`},
		{`"memory_retire_days": -1`, `"memory_retire_days": null`, global + `:2:3: memory_retire_days is -1, which is negative (0 turns retirement off)`},
		{`"shell": " "`, `"Shell": ""`, global + ":2:3: shell is blank; leave it out to use the default"},
		{`"shell": "bash"`, `"Shell": " "`, project + ":2:3: shell is blank; leave it out to use the default"},
		// What merge sees is the value after {env:} is expanded.
		{`"shell": " "`, `"Shell": "{env:LOCALCODE_DIAG_TEST_UNSET:-}"`, global + ":2:3: shell is blank; leave it out to use the default"},
		// A provider "my" in one file is not the provider "my.p" of another.
		{`"providers": {"my": {"type": "openai-compat", "base_url": "http://x"}}`,
			`"providers": {"my.p": {"type": "openai-compat", "base_url": "http://x", "max_concurrent_tasks": -1}}`,
			project + `:2:75: provider "my.p": max_concurrent_tasks is -1, outside 0..64 (0 means no per-provider limit)`},
		{`"permission": {"bash": "allow"}`, `"Permission": {"bash": "nope"}`,
			project + `:2:18: permission "bash": unknown decision "nope" (want one of allow, ask, deny)`},
		{okProvider + `, "profiles": {"p": {"provider": "a", "model": "m"}}, "default_profile": "p", "agents": {"a": {"steps": 2}}`,
			`"mode": {"a": {"steps": -1}}`, project + `:2:18: agent "a": steps is -1, which is negative`},
		{`"providers": {"a": {"type": "anthropic", "max_concurrent_tasks": 1}}`,
			`"provider": {"a": {"type": "anthropic", "max_concurrent_tasks": -1}}`,
			project + `:2:43: provider "a": max_concurrent_tasks is -1, outside 0..64 (0 means no per-provider limit)`},
	} {
		write(global, "{\n  "+c.global+"\n}\n")
		write(project, "{\n  "+c.project+"\n}\n")
		if got := load(); got != "invalid config "+c.want {
			t.Errorf("%s then %s:\ngot  %s\nwant invalid config %s", c.global, c.project, got, c.want)
		}
	}
}

// A placeholder that cannot be filled is said at the value that holds it.
func TestEnvPlaceholderErrorHasALine(t *testing.T) {
	got := loadErr(t, "{\n  \"providers\": {\n    \"a\": {\"type\": \"openai-compat\",\n      \"api_key\": \"{env:LOCALCODE_TEST_UNSET_FOR_LINE}\"}\n  }\n}\n")
	if !strings.HasPrefix(got, "config config.json:4:18: LOCALCODE_TEST_UNSET_FOR_LINE is not set in the environment, and providers.a.api_key asks for it") {
		t.Errorf("got %s", got)
	}
}

// What the opencode reader refuses is said at the block it is about, also
// when the file spells the block localcode's way.
func TestOpencodeRefusalHasALine(t *testing.T) {
	got := loadErr(t, "{\n  \"providers\": {\n    \"a\": {\"type\": \"openai-compat\"}\n  }\n}\n")
	if !strings.HasPrefix(got, "config config.json:3:5: provider \"a\":") {
		t.Errorf("got %s", got)
	}
}

// A file listed under "include" that cannot be read is set aside with a
// sentence that says where in it the problem is.
func TestSetAsideIncludeSaysWhere(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "other.json")
	if err := os.WriteFile(other, []byte("{\n  \"shell\": \"a\"\n  \"mouse\": true\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "config.json")
	if err := os.WriteFile(p, []byte("{"+okProvider+", \"include\": [\"other.json\"]}"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, notes, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	want := "set aside and not read: parse config " + other + ":2:15: a ',' is missing after this value"
	if len(notes) != 1 || !strings.HasPrefix(notes[0], want) {
		t.Errorf("notes %q, want one starting %q", notes, want)
	}
}

// A key nothing reads is a note at its line, with the key it most likely
// meant, and the keys that are not mistakes stay silent.
func TestUnknownKeysAreNoted(t *testing.T) {
	p := writeDiagConfig(t, `{
  "$schema": "https://example.com/schema.json",
  "//": "a note",
  "//shell": "about the shell",
  "providers": {
    "my provider": {"type": "openai-compat", "base_url": "x", "base_ur": "y"}
  },
  "profiles": {"p": {"provider": "my provider", "model": "m"}},
  "defualt_profile": "p",
  "Shell": "bash",
  "permission": "ask",
  "autoupdate": false,
  "agents": {"x": {"profile": "p", "maxSteps": 3, "tools": {"bash": false}}},
  "mcp_servers": {"s": {"command": ["a", "b"], "environment": {"K": "v"}, "type": "local", "comand": "x"}},
  "zzz": 1
}
`)
	_, notes, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		p + `:6:63: "base_ur" is not a key localcode reads in providers.my provider, so it is ignored; did you mean "base_url"?`,
		p + `:9:3: "defualt_profile" is not a key localcode reads, so it is ignored; did you mean "default_profile"?`,
		p + `:14:92: "comand" is not a key localcode reads in mcp_servers.s, so it is ignored; did you mean "command"?`,
		p + `:15:3: "zzz" is not a key localcode reads, so it is ignored`,
	}
	if strings.Join(notes, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(notes, "\n"), strings.Join(want, "\n"))
	}
}

// A file listed under "include" was written for another program, so a key
// localcode does not read in it is that program's business.
func TestUnknownKeysInAnIncludedFileAreNotNoted(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "other.json"), []byte(`{"someone_elses_key": 1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "config.json")
	if err := os.WriteFile(p, []byte("{"+okProvider+", \"include\": [\"other.json\"]}"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, notes, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 0 {
		t.Errorf("notes %q", notes)
	}
}

// The shipped example is every key localcode reads, so it has none that
// nothing reads.
func TestExampleConfigHasNoUnknownKeys(t *testing.T) {
	_, notes, err := Load(filepath.Join("..", "..", "config.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if strings.Contains(n, "is not a key localcode reads") {
			t.Error(n)
		}
	}
}

// An error is printed, shown in the window and pasted into issues, so it
// never carries what a value says: a config line can hold a key.
func TestErrorsDoNotQuoteValues(t *testing.T) {
	const secret = "sk-SECRETVALUE123"
	for _, body := range []string{
		`{"providers": {"a": {"api_key": ` + secret + `}}}`,
		`{"providers": {"a": {"api_key": "` + secret + `" "type": "x"}}}`,
		`{"providers": {"a": {"api_key": "` + secret + "\n" + `"}}}`,
		`{"providers": {"a": {"api_key": "` + secret,
		`{"providers": {"a": {"api_key": ["` + secret + `"]}}}`,
		`{"providers": {"a": {"api_key": {"` + secret + `": 1}}}}`,
		`{"providers": {"a": {"max_concurrent_tasks": "` + secret + `"}}}`,
	} {
		got := loadErr(t, body)
		if strings.Contains(got, "SECRETVALUE") {
			t.Errorf("the value is in the error: %s", got)
		}
	}
}

// The writer behind every settings toggle reads the file too, and says
// where it cannot.
func TestWriterSaysWhereItCannotRead(t *testing.T) {
	p := writeDiagConfig(t, "{\n  \"shell\": \"a\"\n  \"mouse\": true\n}\n")
	err := updateRawConfig(p, func(map[string]json.RawMessage) error { return nil })
	if err == nil || !strings.HasPrefix(err.Error(), "parse config "+p+":2:15: a ',' is missing") {
		t.Errorf("got %v", err)
	}
	_, err = DefaultWorkspaceIn(p)
	if err == nil || !strings.HasPrefix(err.Error(), "parse config "+p+":2:15:") {
		t.Errorf("DefaultWorkspaceIn: %v", err)
	}
	p = writeDiagConfig(t, "{\n  \"default_workspace\": 5\n}\n")
	_, err = DefaultWorkspaceIn(p)
	if err == nil || err.Error() != "config "+p+":2:24: default_workspace is a path in a string" {
		t.Errorf("DefaultWorkspaceIn: %v", err)
	}
}

// A problem is said where the file writes the value, in whatever
// spelling encoding/json and the opencode reader take for localcode's own:
// a key in another case, a top-level block named the opencode way, and a
// name with a dot or a bracket in it, which a path joined with dots read
// as two names.
func TestPlacesFollowTheFilesSpelling(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"key in another case", "{\n  // 한글\r\n  \"Sh\\u0065ll\": \" \"\r\n}",
			"invalid config config.json:3:3: shell is blank; leave it out to use the default"},
		// Of two spellings, the one read is the one that sorts last, which
		// is the one written in the field's own case.
		{"two spellings, the field's own first", "{\n  \"shell\": \" \",\n  \"Shell\": \"bash\"\n}",
			"invalid config config.json:2:3: shell is blank; leave it out to use the default"},
		{"two spellings, neither the field's own", "{\n  \"Shell\": \" \",\n  \"SHELL\": \"bash\"\n}",
			"invalid config config.json:2:3: shell is blank; leave it out to use the default"},
		{"name with a dot", "{\n  \"profiles\": {\n    \"fast.v2\": {\"provider\": \"a\", \"model\": \"m\", \"top_p\": 5}\n  },\n  " + okProvider + "\n}",
			`invalid config config.json:3:48: profile "fast.v2": top_p is 5, which is outside 0..1 (leave it out to say nothing)`},
		{"name with a bracket", "{\n  \"profiles\": {\n    \"v[1].2\": {\"provider\": \"a\", \"model\": \"m\", \"top_p\": 5}\n  },\n  " + okProvider + "\n}",
			`invalid config config.json:3:47: profile "v[1].2": top_p is 5, which is outside 0..1 (leave it out to say nothing)`},
		{"wrong kind under a name with a dot", "{\n  \"providers\": {\"my.p\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\", \"max_concurrent_tasks\": \"3\"}}\n}",
			`invalid config config.json:2:99: providers["my.p"].max_concurrent_tasks is a string; it takes a whole number`},
		{"opencode's provider", "{\n  \"provider\": {\n    \"a\": {\"type\": \"anthropic\", \"max_concurrent_tasks\": -1}\n  }\n}",
			`invalid config config.json:3:32: provider "a": max_concurrent_tasks is -1, outside 0..64 (0 means no per-provider limit)`},
		{"a null spelling leaves the other's value", "{\n  \"Shell\": \" \",\n  \"shell\": null\n}",
			"invalid config config.json:2:3: shell is blank; leave it out to use the default"},
		// The profile opencode's reader makes out of a top-level model.
		{"opencode's model", "{\n  \"model\": \"missing/model\"\n}",
			`invalid config config.json:2:3: model "missing/model" names provider "missing", which no configuration file defines. ` +
				`opencode resolves that name against its own catalogue; localcode never reaches one, so it has no endpoint, no credential and no limits for it — write a providers."missing" block giving its type, base_url and key`},
		// ſ folds to s, so "ſhell" is read as shell, and sorts after it.
		{"the spelling that is read", "{\n  \"shell\": \"bash\",\n  \"ſhell\": \" \"\n}",
			"invalid config config.json:3:3: shell is blank; leave it out to use the default"},
		// A problem the {env:} pass finds is at the key it read.
		{"the spelling written", "{\n  \"shell\": \"{env:LOCALCODE_DIAG_TEST_UNSET}\",\n  \"ſhell\": \"bash\"\n}",
			"config config.json:2:12: LOCALCODE_DIAG_TEST_UNSET is not set in the environment, and shell asks for it as {env:LOCALCODE_DIAG_TEST_UNSET} (use {env:LOCALCODE_DIAG_TEST_UNSET:-fallback} if it is meant to be optional)"},
		{"opencode's agent model", "{\n  \"agent\": {\"w\": {\"model\": \"missing/m\"}},\n  " + okProvider + ",\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\"}},\n  \"default_profile\": \"p\"\n}",
			`invalid config config.json:2:19: model "missing/m" names provider "missing", which no configuration file defines. ` +
				`opencode resolves that name against its own catalogue; localcode never reaches one, so it has no endpoint, no credential and no limits for it — write a providers."missing" block giving its type, base_url and key`},
		{"opencode's agent", "{\n  \"agent\": {\"a\": {\"steps\": -1}},\n  " + okProvider + ",\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\"}},\n  \"default_profile\": \"p\"\n}",
			`invalid config config.json:2:19: agent "a": steps is -1, which is negative`},
	} {
		if got := loadErr(t, c.body); got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}

	p := writeDiagConfig(t, "{\n  "+okProvider+",\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\"}},\n  \"default_profile\": \"p\",\n  \"agent\": {\"build\": {\"foo\": 1}}\n}\n")
	_, notes, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := p + `:5:23: "foo" is not a key localcode reads in agents.build, so it is ignored`; len(notes) != 1 || notes[0] != want {
		t.Errorf("got  %q\nwant %q", notes, want)
	}
}

// A later file supplies a top-level value exactly when Config.merge takes
// it, so a problem with the value is said in the file it came from.
func TestSuppliesIsMergesRule(t *testing.T) {
	for _, c := range []struct{ key, value string }{
		{"shell", `""`}, {"shell", `" "`}, {"shell", "null"},
		{"max_concurrent_tasks", "0"}, {"max_concurrent_tasks", "-0"}, {"max_concurrent_tasks", "2"},
		{"subagent_depth", "0"}, {"subagent_depth", "null"},
		{"instructions", "[]"}, {"instructions", "null"},
		{"mouse", "false"}, {"network", "{}"},
	} {
		body := "{\"" + c.key + "\": " + c.value + "}"
		var one Config
		if err := json.Unmarshal([]byte(body), &one); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		var merged Config
		merged.merge(&one)
		took := false
		rv := reflect.ValueOf(&merged).Elem()
		for i := 0; i < rv.NumField(); i++ {
			if name, _, _ := strings.Cut(rv.Type().Field(i).Tag.Get("json"), ","); name == c.key {
				took = !rv.Field(i).IsZero()
			}
		}
		idx, perr := checkJSON("f", []byte(body), []byte(body))
		if perr != nil {
			t.Fatal(perr)
		}
		idx.cfg = &one
		if got := idx.supplies(c.key, false); got != took {
			t.Errorf("%s: supplies says %v, merge took it: %v", body, got, took)
		}
	}
}

// A value read under another key than the one written, or below a key
// written in another case, is said where the file writes it.
func TestPlacesFollowWhereTheValueIsWritten(t *testing.T) {
	const rest = ",\n  " + okProvider + ",\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\"}},\n  \"default_profile\": \"p\"\n}"
	for _, c := range []struct{ name, body, want string }{
		{"an entry below a key in another case", "{\n  \"Permission\": {\n    \"bash\": \"nope\"\n  }\n}",
			`invalid config config.json:3:5: permission "bash": unknown decision "nope"`},
		{"an item below a key in another case", "{\n  \"Instructions\": [\n    \"ok.md\",\n    \"/abs/path.md\"\n  ]\n}",
			`invalid config config.json:4:5: instructions entry "/abs/path.md" is an absolute path`},
		{"an item below an entry", "{\n  " + okProvider + ",\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\",\n    \"Fallback\": [\n      \"p\"\n    ]}}\n}",
			`invalid config config.json:5:7: profile "p" lists itself in fallback`},
		{"a key in another case in opencode's block", "{\n  \"provider\": {\n    \"a\": {\n      \"type\": \"anthropic\",\n      \"Max_Concurrent_Tasks\": \"4\"\n    }\n  }\n}",
			`invalid config config.json:5:31: providers.a.Max_Concurrent_Tasks is a string`},
		{"opencode's older spelling of agent", "{\n  \"mode\": {\n    \"a\": {\"steps\": -1}\n  }" + rest,
			`invalid config config.json:3:11: agent "a": steps is -1, which is negative`},
		{"a refusal in it", "{\n  \"mode\": {\n    \"a\": {\"disable\": true}\n  }\n}",
			`config config.json:3:11: agent "a": disable is true`},
		// With both, the reader reads "agent".
		{"agent beside mode", "{\n  \"agent\": {\"a\": {\"steps\": -1}},\n  \"mode\": {\"a\": {\"steps\": -1}}" + rest,
			`invalid config config.json:2:19: agent "a": steps is -1, which is negative`},
		{"a tools entry", "{\n  \"tools\": {\n    \"unknown_tool\": false\n  }\n}",
			`invalid config config.json:3:5: permission "unknown_tool": unknown tool`},
		{"maxSteps", "{\n  \"agents\": {\n    \"a\": {\n      \"maxSteps\": -1\n    }\n  }" + rest,
			`invalid config config.json:4:7: agent "a": steps is -1, which is negative`},
		// Both, with one value: the decoder reads either, and steps is the
		// one named.
		{"Steps beside maxSteps", "{\n  \"agents\": {\n    \"a\": {\n      \"Steps\": -1,\n      \"maxSteps\": -1\n    }\n  }" + rest,
			`invalid config config.json:4:7: agent "a": steps is -1, which is negative`},
		{"options.headers", "{\n  \"provider\": {\n    \"a\": {\n      \"type\": \"anthropic\",\n      \"options\": {\n        \"headers\": {\n          \"Host\": \"x\"\n        }\n      }\n    }\n  }\n}",
			`invalid config config.json:7:11: provider "a": header "Host" is written by the HTTP client`},
		{"options.apiKey", "{\n  \"provider\": {\n    \"a\": {\n      \"type\": \"anthropic\",\n      \"options\": {\n        \"apiKey\": []\n      }\n    }\n  }\n}",
			`invalid config config.json:6:19: providers.a.api_key is a list`},
		{"a permission in opencode's agent", "{\n  " + okProvider + ",\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\"}},\n  \"default_profile\": \"p\",\n  \"agent\": {\n    \"a\": {\n      \"permission\": {\n        \"bash\": \"nope\"\n      }\n    }\n  }\n}",
			`invalid config config.json:8:9: agent "a" permission "bash": unknown decision "nope"`},
	} {
		if got := loadErr(t, c.body); !strings.HasPrefix(got, c.want) {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}
}

// Where a file writes a setting in more than one place, the problem is
// said where the value the reader used is written.
func TestPlacesFollowTheReader(t *testing.T) {
	const rest = ",\n  " + okProvider + ",\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\"}},\n  \"default_profile\": \"p\"\n}"
	const missing = `model "missing/m" names provider "missing"`
	for _, c := range []struct{ name, body, want string }{
		// opencode's options are read in localcode's spelling of the block
		// too, and over the key written beside them.
		{"options.headers in providers", "{\n  \"providers\": {\n    \"a\": {\n      \"type\": \"anthropic\",\n      \"options\": {\n        \"headers\": {\n          \"Host\": \"x\"\n        }\n      }\n    }\n  }\n}",
			`config.json:7:11: provider "a": header "Host"`},
		{"options.apiKey over api_key", "{\n  \"providers\": {\n    \"a\": {\n      \"type\": \"anthropic\",\n      \"api_key\": \"ok\",\n      \"options\": {\n        \"apiKey\": []\n      }\n    }\n  }\n}",
			`config.json:7:19: providers.a.api_key is a list`},
		{"options.region over region on bedrock", "{\n  \"provider\": {\n    \"a\": {\n      \"type\": \"bedrock\",\n      \"region\": \"us-east-1\",\n      \"options\": {\n        \"region\": 123\n      }\n    }\n  }\n}",
			`config.json:7:19: providers.a.region is a number`},
		// Elsewhere options.region is dropped, and the region is the one
		// written.
		{"options.region elsewhere", "{\n  \"provider\": {\n    \"a\": {\n      \"type\": \"anthropic\",\n      \"region\": 123,\n      \"options\": {\n        \"region\": \"us-east-1\"\n      }\n    }\n  }\n}",
			`config.json:5:17: providers.a.region is a number`},
		// Which is bedrock is the reader's: npm, else id, else type.
		{"options.region on bedrock by npm", "{\n  \"provider\": {\n    \"a\": {\n      \"npm\": \"@ai-sdk/amazon-bedrock\",\n      \"region\": \"us-east-1\",\n      \"options\": {\n        \"region\": 123\n      }\n    }\n  }\n}",
			`config.json:7:19: providers.a.region is a number`},
		{"options.region on bedrock by id", "{\n  \"provider\": {\n    \"a\": {\n      \"id\": \"amazon-bedrock\",\n      \"region\": \"us-east-1\",\n      \"options\": {\n        \"region\": 123\n      }\n    }\n  }\n}",
			`config.json:7:19: providers.a.region is a number`},
		// A header's problem is at the header, in whichever block of the
		// two it is written.
		{"Headers beside options.headers", "{\n  \"providers\": {\n    \"a\": {\n      \"type\": \"anthropic\",\n      \"Headers\": {\n        \"Host\": \"bad\"\n      },\n      \"options\": {\n        \"headers\": {\n          \"X-Ok\": \"good\"\n        }\n      }\n    }\n  }\n}",
			`config.json:6:9: provider "a": header "Host"`},
		{"the header in options.headers beside Headers", "{\n  \"providers\": {\n    \"a\": {\n      \"type\": \"anthropic\",\n      \"Headers\": {\n        \"X-Ok\": \"good\"\n      },\n      \"options\": {\n        \"headers\": {\n          \"Host\": \"bad\"\n        }\n      }\n    }\n  }\n}",
			`config.json:10:11: provider "a": header "Host"`},
		// A placeholder in type, npm or id is read for what it holds.
		{"options.region on bedrock by a placeholder", "{\n  \"provider\": {\n    \"a\": {\n      \"type\": \"{env:LOCALCODE_TEST_UNSET_TYPE:-bedrock}\",\n      \"region\": \"us-east-1\",\n      \"options\": {\n        \"region\": 123\n      }\n    }\n  }\n}",
			`config.json:7:19: providers.a.region is a number`},
		{"options.headers on bedrock by a placeholder", "{\n  \"provider\": {\n    \"a\": {\n      \"npm\": \"{env:LOCALCODE_TEST_UNSET_NPM:-@ai-sdk/amazon-bedrock}\",\n      \"headers\": {\"X-Foo\": \"bar\"},\n      \"options\": {\n        \"headers\": {}\n      }\n    }\n  }\n}",
			`config.json:5:7: provider "a": headers is not supported on a bedrock provider`},
		// A decoder's sentence about a key written in two cases is at the
		// later, which is the one read.
		{"Auto_Update beside auto_update", "{\n  \"Auto_Update\": true,\n  \"auto_update\": false,\n  \"autoupdate\": true\n}",
			"config.json:3:18: auto_update is false and autoupdate is true"},
		{"Steps beside steps and maxSteps", "{\n  \"agents\": {\n    \"a\": {\n      \"Steps\": 2,\n      \"steps\": 1,\n      \"maxSteps\": 2\n    }\n  }\n}",
			"config.json:5:16: agents.a: steps is 1 and maxSteps is 2"},
		{"MAXSTEPS beside maxSteps, both wrong", "{\n  \"agents\": {\n    \"a\": {\n      \"MAXSTEPS\": \"a\",\n      \"maxSteps\": \"b\"\n    }\n  }\n}",
			"config.json:5:19: agents.a: maxSteps must be an integer"},
		// "Agents" is not "agents" to the reader, and stays beside it.
		{"Agents beside mode", "{\n  \"Agents\": {\n    \"b\": {\"steps\": -1}\n  },\n  \"mode\": {\n    \"a\": {\"steps\": 1}\n  }" + rest,
			`config.json:3:11: agent "b": steps is -1, which is negative`},
		// A wrong kind in the block the reader reads, beside the same
		// block as "agents".
		{"a wrong kind in mode beside agents", "{\n  \"agents\": {\n    \"w\": {\"description\": 123}\n  },\n  \"mode\": {\n    \"w\": {\"description\": 123}\n  }\n}",
			"config.json:6:26: agents.w.description is a number"},
		{"a wrong kind in agent beside agents", "{\n  \"agent\": {\n    \"w\": {\"description\": 123}\n  },\n  \"agents\": {\n    \"w\": {\"description\": 123}\n  }\n}",
			"config.json:3:26: agents.w.description is a number"},
		// The profile made from an agent takes its top_p from where it is
		// written, and is made only from its model, temperature and top_p.
		{"top_p beside an agent's model", "{\n  \"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n  \"agent\": {\n    \"w\": {\n      \"model\": \"a/m\",\n      \"top_p\": 5\n    }\n  }\n}",
			`config.json:6:7: profile "opencode:agent:w": top_p is 5`},
		{"top_p alone makes a profile", "{\n  \"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"m\"}},\n  \"default_profile\": \"p\",\n  \"agent\": {\n    \"w\": {\"top_p\": 5}\n  }\n}",
			`config.json:6:11: profile "opencode:agent:w": top_p is 5`},
		// From the default profile, which carries its own mistake along.
		{"temperature alone makes a profile", "{\n  \"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n  \"profiles\": {\"p\": {\"provider\": \"a\", \"model\": \"a/m\"}},\n  \"default_profile\": \"p\",\n  \"agent\": {\n    \"w\": {\"temperature\": 0.5}\n  }\n}",
			`config.json:6:5: profile "opencode:agent:w": model is "a/m"`},
		{"an agent that names a profile and makes none", "{\n  \"Profiles\": {\n    \"opencode:agent:w\": {\"provider\": \"missing\", \"model\": \"m\"}\n  },\n  \"agent\": {\n    \"w\": {\"profile\": \"opencode:agent:w\"}\n  }\n}",
			"config.json:3:5: " + missing},
		// Of a map written in two spellings, an entry both have is the
		// later one's, whole.
		{"an entry in both spellings, a field left out of the later", "{\n  \"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n  \"Profiles\": {\n    \"p\": {\n      \"provider\": \"a\",\n      \"model\": \"m\"\n    }\n  },\n  \"profiles\": {\n    \"p\": {\n      \"model\": \"m\"\n    }\n  }\n}",
			`config.json:10:5: profile "p" references unknown provider ""`},
		{"an entry in both spellings, a field null in the later", "{\n  \"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n  \"Profiles\": {\n    \"p\": {\n      \"provider\": \"a\",\n      \"model\": \"m\"\n    }\n  },\n  \"profiles\": {\n    \"p\": {\n      \"provider\": null,\n      \"model\": \"m\"\n    }\n  }\n}",
			`config.json:11:7: profile "p" references unknown provider ""`},
		// A struct written in two spellings is merged key by key, and a
		// null in the later leaves the earlier's value.
		{"a struct in two spellings, null in the later", "{\n  \"Auto_Delegate\": {\n    \"agent\": \"nope\"\n  },\n  \"auto_delegate\": {\n    \"agent\": null\n  }\n}",
			`config.json:3:5: auto_delegate references unknown agent "nope"`},
		{"an entry in one spelling only", "{\n  \"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n  \"Profiles\": {\n    \"p\": {\n      \"model\": \"m\"\n    }\n  },\n  \"profiles\": {\n    \"q\": {\n      \"provider\": \"a\",\n      \"model\": \"m\"\n    }\n  }\n}",
			`config.json:4:5: profile "p" references unknown provider ""`},
		// And on bedrock options.headers is not read.
		{"options.headers on bedrock", "{\n  \"provider\": {\n    \"a\": {\n      \"type\": \"bedrock\",\n      \"headers\": {\"X-Foo\": \"bar\"},\n      \"options\": {\n        \"headers\": {}\n      }\n    }\n  }\n}",
			`config.json:5:7: provider "a": headers is not supported on a bedrock provider`},
		// A profile made from an agent's model comes from the block the
		// reader reads, and only from opencode's.
		{"a hand-written opencode:agent profile", "{\n  \"Profiles\": {\n    \"opencode:agent:w\": {\"provider\": \"missing\", \"model\": \"m\"}\n  },\n  \"agents\": {\n    \"w\": {\"profile\": \"opencode:agent:w\"}\n  }\n}",
			"config.json:3:5: " + missing},
		{"agent beside mode", "{\n  \"agent\": {\"w\": {\"model\": \"missing/m\"}},\n  \"mode\": {\"w\": {\"model\": \"missing/m\"}}" + rest,
			"config.json:2:19: " + missing},
		{"mode beside agents", "{\n  \"mode\": {\"w\": {\"model\": \"missing/m\"}},\n  \"agents\": {\"w\": {\"model\": \"missing/m\"}}" + rest,
			"config.json:2:18: " + missing},
		{"agent beside agents, a key in them", "{\n  \"agent\": {\"w\": {\"steps\": -1}},\n  \"agents\": {\"w\": {\"steps\": -1}}" + rest,
			`config.json:2:19: agent "w": steps is -1, which is negative`},
		{"agent beside agents", "{\n  \"agent\": {\"w\": {\"model\": \"missing/m\"}},\n  \"agents\": {\"w\": {\"model\": \"missing/m\"}}" + rest,
			"config.json:2:19: " + missing},
		// What the reader refuses is said in the block it read.
		{"a refusal in mode beside agents", "{\n  \"mode\": {\n    \"a\": {\"disable\": true}\n  },\n  \"agents\": {\n    \"a\": {\"disable\": true}\n  }\n}",
			`config.json:3:11: agent "a": disable is true`},
		{"a refusal in providers beside provider", "{\n  \"provider\": {\n    \"good\": {\"type\": \"anthropic\"}\n  },\n  \"providers\": {\n    \"bad\": {\"npm\": \"unknown-pkg\"}\n  }\n}",
			`config.json:6:13: provider "bad": npm is "unknown-pkg"`},
		{"the same name in both", "{\n  \"provider\": {\n    \"a\": {\"npm\": \"@ai-sdk/anthropic\"}\n  },\n  \"providers\": {\n    \"a\": {\"npm\": \"unknown-pkg\"}\n  }\n}",
			`config.json:6:11: provider "a": npm is "unknown-pkg"`},
		// A decoder's sentence about two keys is at the first it names,
		// in whatever case the file writes it.
		{"two keys, one in another case", "{\n  \"shell\": \"bash\",\n  \"Auto_Update\": false,\n  \"autoupdate\": true\n}",
			"config.json:3:18: auto_update is false and autoupdate is true"},
		{"Steps beside maxSteps, disagreeing", "{\n  \"agents\": {\n    \"a\": {\n      \"Steps\": 1,\n      \"maxSteps\": 2\n    }\n  }\n}",
			"config.json:4:16: agents.a: steps is 1 and maxSteps is 2"},
		// Of two spellings of the alias, the decoder reads the later.
		{"MAXSTEPS beside maxSteps", "{\n  \"agents\": {\n    \"a\": {\n      \"MAXSTEPS\": 5,\n      \"maxSteps\": -1\n    }\n  }" + rest,
			`config.json:5:7: agent "a": steps is -1, which is negative`},
		{"a null alias beside maxSteps", "{\n  \"agents\": {\n    \"a\": {\n      \"MAXSTEPS\": null,\n      \"maxSteps\": -1\n    }\n  }" + rest,
			`config.json:5:7: agent "a": steps is -1, which is negative`},
	} {
		if got := loadErr(t, c.body); !strings.Contains(got, c.want) {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}
}

// Past 20, the 20 listed are the first the checks find, which walk keys
// in order: here the last lines of the file.
func TestListedAreTheFirstFound(t *testing.T) {
	var b strings.Builder
	b.WriteString("{\n  \"providers\": {\n")
	for i := 24; i >= 0; i-- {
		fmt.Fprintf(&b, "    \"p%02d\": {\"type\": \"anthropic\", \"max_concurrent_tasks\": \"x\"},\n", i)
	}
	b.WriteString("    \"q\": {\"type\": \"anthropic\"}\n  }\n}")
	got := loadErr(t, b.String())
	if !strings.Contains(got, "config.json:27:") || strings.Contains(got, "config.json:3:") || !strings.HasSuffix(got, "and 5 more") {
		t.Errorf("wrong kinds: got\n%s", got)
	}

	b.Reset()
	b.WriteString("{\n")
	for i := 24; i >= 0; i-- {
		fmt.Fprintf(&b, "  \"zz%02d\": 1,\n", i)
	}
	b.WriteString("  \"shell\": \"bash\"\n}")
	p := writeDiagConfig(t, b.String())
	_, notes, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 21 || !strings.HasPrefix(notes[19], p+":26:3: ") || strings.HasPrefix(notes[0], p+":2:3: ") {
		t.Errorf("notes: got %q", notes)
	}
}

// A message about an MCP server's url does not quote it: its query is
// where a token from {env:NAME} goes.
func TestMCPURLMessagesDoNotQuoteTheURL(t *testing.T) {
	for _, c := range []struct{ url, want string }{
		{"ftp://example.com/?token=SECRET", `url must be http or https (it is "ftp")`},
		{"http://exa mple.com/?token=SECRET", "url is not a URL"},
		// net/url quotes the port it cannot read.
		{"http://user:SECRET/mcp", "url is not a URL"},
	} {
		err := MCPServerConfig{Type: MCPTransportHTTP, URL: c.url}.Validate()
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: got %v, want %s", c.url, err, c.want)
		}
	}
}

// Of two entries of a list that match one model, the message names the
// first, as the person reads the list.
func TestListedModelsNamesTheFirstEntry(t *testing.T) {
	facts := map[string]opencodeModelFacts{"fast": {wireID: "w"}, "quick": {wireID: "w"}}
	got := listedModels([]string{"fast", "w", "quick"}, facts)
	want := map[string]string{"fast": `"fast"`, "w": `"fast" (served as "w")`, "quick": `"quick"`}
	if !maps.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A path with nothing of it in the file is said at the file alone, not at
// line 1, which would point at the opening brace.
func TestAPathNotInTheFileIsAtTheFile(t *testing.T) {
	body := "{\n  \"shell\": \"bash\"\n}"
	idx, err := checkJSON("f", []byte(body), []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if got := idx.place("network.egress", "m").String(); got != "f: m" {
		t.Errorf("got %s", got)
	}
	if got := idx.place("shell.x", "m").String(); got != "f:2:3: m" {
		t.Errorf("got %s", got)
	}
}

// Past maxListed, a problem is counted and its sentence is not written.
func TestValidationCountsPastTheList(t *testing.T) {
	var v validation
	written := 0
	for range maxListed + 5 {
		v.add("shell", "%v", countedString{&written})
	}
	if written != maxListed {
		t.Errorf("%d sentences written, want %d", written, maxListed)
	}
	if got, want := v.err().Error(), strings.Repeat("x\n", maxListed)+"and 5 more"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	err := locateIssues(v.err(), []*docIndex{{file: "f", keys: map[string]int{}, values: map[string]int{"shell": 0}, data: []byte("{}"), clean: []byte("{}"), cfg: &Config{Shell: " "}}}, "f")
	if got := err.Error(); !strings.HasPrefix(got, "invalid config: 25 problems\n") || !strings.HasSuffix(got, "\n  and 5 more") {
		t.Errorf("got %s", got)
	}
}

type countedString struct{ n *int }

func (c countedString) String() string {
	*c.n++
	return "x"
}

// A note is at the key the file writes, also when another spelling of its
// block ("networK", with a Kelvin sign) is the one the configuration reads.
func TestNotesStayAtTheirOwnSpelling(t *testing.T) {
	p := writeDiagConfig(t, "{\n  \"network\": {\"zz\": 1},\n  \"networ\u212a\": {\"zz\": 1}\n}")
	_, notes, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		p + `:2:15: "zz" is not a key localcode reads in network, so it is ignored`,
		p + ":3:15: \"zz\" is not a key localcode reads in networ\u212a, so it is ignored",
	}
	if !reflect.DeepEqual(notes, want) {
		t.Errorf("got  %q\nwant %q", notes, want)
	}
}

// A file with more problems than anybody reads lists the first of them
// and says how many more there are.
func TestLongListsAreCut(t *testing.T) {
	items := strings.Repeat("1, ", 24) + "1"
	got := loadErr(t, "{\n  \"instructions\": ["+items+"]\n}")
	lines := strings.Split(got, "\n")
	if len(lines) != 22 || lines[0] != "invalid config: 25 problems" || lines[21] != "  and 5 more" ||
		lines[20] != "  config.json:2:77: instructions[19] is a number; it takes a string, in double quotes" {
		t.Errorf("got\n%s", got)
	}

	// What the opencode reader refuses is listed the same way.
	var tools []string
	for i := range 25 {
		tools = append(tools, fmt.Sprintf(`"t%02d": 1`, i))
	}
	got = loadErr(t, "{\n  \"tools\": {"+strings.Join(tools, ", ")+"}\n}")
	if lines := strings.Split(got, "\n"); len(lines) != 22 || lines[0] != "config: 25 problems" || lines[21] != "  and 5 more" {
		t.Errorf("got\n%s", got)
	}

	var b strings.Builder
	b.WriteString("{\n")
	for i := 0; i < 25; i++ {
		fmt.Fprintf(&b, "  \"zz%c\": 1,\n", 'a'+i)
	}
	b.WriteString("  \"shell\": \"bash\"\n}")
	p := writeDiagConfig(t, b.String())
	_, notes, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 21 || notes[20] != p+": and 5 more keys localcode does not read" ||
		notes[19] != p+`:21:3: "zzt" is not a key localcode reads, so it is ignored` {
		t.Errorf("got %q", notes)
	}
}

// The index's line and column are lineCol's, on any text.
func TestIndexedPlacesAreLineCol(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	parts := []string{"a", "\n", "한", "\r\n", " ", "é", "😀", "\t"}
	for n := 0; n < 200; n++ {
		if n == 100 {
			// Long lines, across the index's marks.
			parts = []string{"a", "한", " ", "é", "😀"}
		}
		var b strings.Builder
		for size := rng.Intn(3 * markEvery); b.Len() < size; {
			b.WriteString(parts[rng.Intn(len(parts))])
		}
		data := []byte(b.String())
		d := &docIndex{data: data}
		for off := 0; off <= len(data); off++ {
			if l, c := lineCol(data, off); true {
				if dl, dc := d.lineCol(off); dl != l || dc != c {
					t.Fatalf("offset %d of %q: index %d:%d, lineCol %d:%d", off, data, dl, dc, l, c)
				}
			}
		}
	}
}

func TestEditDistanceCountsASwapAsOne(t *testing.T) {
	for _, c := range []struct {
		a, b string
		d    int
	}{{"defualt", "default", 1}, {"", "abc", 3}, {"shel", "shell", 1}, {"kitten", "sitting", 3}, {"ab", "ba", 1}} {
		if got := editDistance(c.a, c.b); got != c.d {
			t.Errorf("editDistance(%q, %q) = %d, want %d", c.a, c.b, got, c.d)
		}
	}
	fs := fieldsOf(reflect.TypeFor[Config]())
	for key, want := range map[string]string{"defualt_profile": "default_profile", "shel": "shell", "zz": "", "rd": "", "aut_update": "", "mous": "mouse", "defaultprofil": "default_profile"} {
		if got := fs.closest(key); got != want {
			t.Errorf("closest(%q) = %q, want %q", key, got, want)
		}
	}
}
