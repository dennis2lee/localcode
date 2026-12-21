package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// No config at all: every file looked for, the one to write first, and
// the same sentence the error always said.
func TestExplainNoConfig(t *testing.T) {
	home, repo := homeAndRepo(t)
	_, _, err := loadAt(home, repo)
	if err == nil {
		t.Fatal("no config loaded")
	}
	tr, ok := Explain(fmt.Errorf("wrapped: %w", err))
	if !ok {
		t.Fatalf("not explained: %v", err)
	}
	if len(tr.Looked) == 0 || tr.Looked[0] != filepath.Join(home, ".localcode", "config.json") {
		t.Errorf("looked %q, want the home config first", tr.Looked)
	}
	if tr.Variable != "" || len(tr.Places) != 0 {
		t.Errorf("a missing config read as more than that: %+v", tr)
	}
	want := fmt.Sprintf("no config found at any of: %s. Write %s with one provider, one profile and \"default_profile\": "+
		"the README's First run section has one for each kind of model (%s). "+
		"A file written for opencode or Claude Code is read only when a config.json lists it under \"include\"",
		strings.Join(tr.Looked, ", "), tr.Looked[0], FirstRunURL)
	if err.Error() != want {
		t.Errorf("the error changed:\n got %s\nwant %s", err, want)
	}
}

// An {env:NAME} with nothing to read: the name, the setting that asks for
// it, and where, for the file Load read and for the window's own read.
func TestExplainAnUnsetVariable(t *testing.T) {
	const name = "LOCALCODE_TEST_EXPLAIN_UNSET"
	t.Setenv(name, "")
	os.Unsetenv(name)
	p := writeDiagConfig(t, "{\n  \"providers\": {\n    \"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\",\n      \"api_key\": \"{env:"+name+"}\"}\n  }\n}\n")
	_, _, err := Load(p)
	tr, ok := Explain(err)
	if !ok {
		t.Fatalf("not explained: %v", err)
	}
	if tr.Variable != name || tr.Key != "providers.a.api_key" {
		t.Errorf("variable %q key %q", tr.Variable, tr.Key)
	}
	if len(tr.Places) != 1 || tr.Places[0].File != p || tr.Places[0].Line != 4 {
		t.Errorf("places %+v, want line 4 of %s", tr.Places, p)
	}

	w := writeDiagConfig(t, "{\n  \"window_listen\": \"{env:"+name+"}\"\n}\n")
	_, err = WindowListenIn(w)
	tr, ok = Explain(err)
	if !ok || tr.Variable != name || tr.Key != "window_listen" || len(tr.Places) != 1 || tr.Places[0].Line != 2 {
		t.Errorf("window_listen: %+v %v, from %v", tr, ok, err)
	}
}

// Mistakes the file can be fixed for: each with its place, and no
// variable even when one of them is about one.
func TestExplainMistakes(t *testing.T) {
	p := writeDiagConfig(t, "{"+okProvider+",\n \"profiles\": {\"m\": {\"provider\": \"nope\", \"model\": \"x\"},\n  \"n\": {\"provider\": \"gone\", \"model\": \"x\"}}}\n")
	_, _, err := Load(p)
	tr, ok := Explain(err)
	if !ok {
		t.Fatalf("not explained: %v", err)
	}
	if len(tr.Places) != 2 || tr.Listed != 2 || tr.Variable != "" || tr.Looked != nil {
		t.Fatalf("got %+v", tr)
	}
	for i, line := range []int{2, 3} {
		if tr.Places[i].File != p || tr.Places[i].Line != line || tr.Places[i].Msg == "" {
			t.Errorf("place %d: %+v, want line %d of %s", i, tr.Places[i], line, p)
		}
	}
}

// What is not about the file's contents is not explained: the error alone
// says it, as before.
func TestExplainLeavesOtherErrors(t *testing.T) {
	dir := t.TempDir()
	_, _, err := Load(dir) // a directory, not a file
	for _, e := range []error{nil, errors.New("listen tcp: address already in use"), err} {
		if tr, ok := Explain(e); ok {
			t.Errorf("explained %v as %+v", e, tr)
		}
	}
	if tr, ok := Explain(&configError{kind: "config"}); ok || !reflect.DeepEqual(tr, Trouble{}) {
		t.Errorf("an error with no problems was explained: %+v", tr)
	}
}
