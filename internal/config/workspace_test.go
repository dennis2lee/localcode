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
	t.Setenv("LC_TEST_WORKSPACE", "/srv/w")
	if v, err := DefaultWorkspaceIn(write(`{"default_workspace": "{env:LC_TEST_WORKSPACE}"}`)); v != "/srv/w" || err != nil {
		t.Errorf("{env:}: %q, %v", v, err)
	}
	unset := write("{\n  \"default_workspace\": \"{env:LC_TEST_UNSET_WS}\"\n}")
	if _, err := DefaultWorkspaceIn(unset); err == nil || !strings.HasPrefix(err.Error(), "config "+unset+":2:24: LC_TEST_UNSET_WS is not set") {
		t.Errorf("an unset variable: %v", err)
	}
}

func TestWindowListenIn(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) string {
		p := filepath.Join(dir, "config.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if v, err := WindowListenIn(filepath.Join(dir, "none.json")); v != "" || err != nil {
		t.Errorf("a missing file: %q, %v", v, err)
	}
	for body, want := range map[string]string{
		`{}`:                                "",
		`{"window_listen": ""}`:             "",
		`{"window_listen": "0.0.0.0:4096"}`: "0.0.0.0:4096",
		`{"window_listen": ":4096"}`:        ":4096",
		`{"window_listen": "[::]:65535"}`:   "[::]:65535",
		"{ // here\n \"window_listen\": \"192.168.1.20:1\" }": "192.168.1.20:1",
		// Only the key is read.
		`{"window_listen": "127.0.0.1:4096", "providers": {"x": {"type": "nope"}}}`: "127.0.0.1:4096",
	} {
		if v, err := WindowListenIn(write(body)); v != want || err != nil {
			t.Errorf("%s: %q, %v; want %q", body, v, err, want)
		}
	}
	for _, value := range []string{`"4096"`, `"0.0.0.0"`, `"0.0.0.0:0"`, `"0.0.0.0:65536"`, `"0.0.0.0:http"`, `"0.0.0.0:-1"`,
		`"127.0.0.1:+4096"`, `"127.0.0.1:04096"`, `" 127.0.0.1:4096"`, `"127.0.0.1\t:4096"`, `"127.0.0.1\u0000:4096"`, `4096`, `true`} {
		p := write("{\n  \"window_listen\": " + value + "\n}")
		_, err := WindowListenIn(p)
		if err == nil || !strings.HasPrefix(err.Error(), "config "+p+":2:20: window_listen is an address and port in a string") {
			t.Errorf("%s: %v", value, err)
		}
	}
	if _, err := WindowListenIn(write(`{`)); err == nil {
		t.Error("a broken file read as no setting")
	}

	// {env:NAME}, as in every other string value of the file.
	t.Setenv("LC_TEST_WINDOW_LISTEN", "0.0.0.0:4096")
	for body, want := range map[string]string{
		`{"window_listen": "{env:LC_TEST_WINDOW_LISTEN}"}`:            "0.0.0.0:4096",
		`{"window_listen": "0.0.0.0:{env:LC_TEST_UNSET_PORT:-5000}"}`: "0.0.0.0:5000",
	} {
		if v, err := WindowListenIn(write(body)); v != want || err != nil {
			t.Errorf("%s: %q, %v; want %q", body, v, err, want)
		}
	}
	zoned := write("{\n  \"window_listen\": \"[fe80::1%en0]:4096\"\n}")
	if _, err := WindowListenIn(zoned); err == nil || !strings.HasPrefix(err.Error(), "config "+zoned+":2:20: window_listen cannot be an IPv6 address with a zone") {
		t.Errorf("a zoned address: %v", err)
	}
	p := write("{\n  \"window_listen\": \"{env:LC_TEST_UNSET_ADDR}\"\n}")
	if _, err := WindowListenIn(p); err == nil || !strings.HasPrefix(err.Error(), "config "+p+":2:20: LC_TEST_UNSET_ADDR is not set") {
		t.Errorf("an unset variable: %v", err)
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
