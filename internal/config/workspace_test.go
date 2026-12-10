package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultWorkspaceIn(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) string {
		p := filepath.Join(dir, "config.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if v, err := DefaultWorkspaceIn(filepath.Join(dir, "none.json")); v != "" || err != nil {
		t.Errorf("a missing file: %q, %v", v, err)
	}
	// Only the key is read: a file the loader would refuse for another
	// reason still says where to start.
	if v, err := DefaultWorkspaceIn(write(`{"default_workspace": "~/w", "providers": {"x": {"type": "nope"}}}`)); v != "~/w" || err != nil {
		t.Errorf("got %q, %v", v, err)
	}
	if v, err := DefaultWorkspaceIn(write("{ /* here */ \"default_workspace\": \"/srv\" // there\n}")); v != "/srv" || err != nil {
		t.Errorf("with comments: %q, %v", v, err)
	}
	if _, err := DefaultWorkspaceIn(write(`{"default_workspace": 5}`)); err == nil || !strings.Contains(err.Error(), "default_workspace") {
		t.Errorf("a number: %v", err)
	}
	// Of two spellings, encoding/json keeps the later, and that is the one
	// said.
	twice := write("{\n  \"default_workspace\": \"/tmp\",\n  \"Default_Workspace\": 5\n}")
	if _, err := DefaultWorkspaceIn(twice); err == nil || err.Error() != "config "+twice+":3:24: default_workspace is a path in a string" {
		t.Errorf("two spellings: %v", err)
	}
	if _, err := DefaultWorkspaceIn(write(`{`)); err == nil {
		t.Error("a broken file read as no setting")
	}
}

func TestResolveWorkspace(t *testing.T) {
	home := filepath.Join(string(filepath.Separator)+"h", "me")
	abs := filepath.Join(string(filepath.Separator)+"srv", "work")
	if filepath.VolumeName(os.TempDir()) != "" {
		abs = filepath.Join(filepath.VolumeName(os.TempDir())+`\`, "srv", "work")
	}
	for _, c := range []struct{ in, want string }{
		{"~", home},
		{"~/proj", filepath.Join(home, "proj")},
		{"~/proj/../x", filepath.Join(home, "x")},
		{abs, abs},
		{abs + string(filepath.Separator), abs},
	} {
		if got, err := ResolveWorkspace(c.in, home); got != c.want || err != nil {
			t.Errorf("%q: %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"proj", "./proj", "~user/proj"} {
		if got, err := ResolveWorkspace(in, home); err == nil {
			t.Errorf("%q resolved to %q; want refused", in, got)
		}
	}
	if _, err := ResolveWorkspace("~/proj", ""); err == nil {
		t.Error("~ with no home resolved")
	}
}
