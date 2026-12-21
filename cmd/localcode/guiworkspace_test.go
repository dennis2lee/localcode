package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localcode/internal/memory"
)

func writeConfig(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Where the desktop window starts. The Dock, Finder and a login item start
// an app in "/", and the window took that as its workspace: the whole
// disk, and a directory nobody chose.
func TestWhereTheWindowStarts(t *testing.T) {
	home := t.TempDir()
	proj := filepath.Join(home, "proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	aFile := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(aFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	userConfig := filepath.Join(home, ".localcode", "config.json")

	for _, c := range []struct {
		name       string
		config     string // the person's own config.json; "" for none
		goos       string
		start      string
		want       string
		wantNoteIn string
	}{
		{name: "macOS, started in /, nothing set", goos: "darwin", start: "/", want: home},
		{name: "macOS, started in a directory", goos: "darwin", start: elsewhere, want: ""},
		{name: "Windows, nothing set", goos: "windows", start: "/", want: ""},
		{name: "Linux, nothing set", goos: "linux", start: "/", want: ""},
		{name: "a config without the key", config: `{"default_profile": "x"}`, goos: "darwin", start: "/", want: home},
		{name: "set under ~", config: `{"default_workspace": "~/proj"}`, goos: "darwin", start: "/", want: proj},
		{name: "set, started elsewhere", config: `{"default_workspace": "~/proj"}`, goos: "darwin", start: elsewhere, want: proj},
		{name: "set on Windows", config: `{"default_workspace": "~/proj"}`, goos: "windows", start: elsewhere, want: proj},
		{name: "set absolute, with comments", config: "{\n  // where I work\n  \"default_workspace\": " + quote(proj) + "\n}", goos: "linux", start: "/", want: proj},
		{name: "set to ~", config: `{"default_workspace": "~"}`, goos: "linux", start: elsewhere, want: home},
		// A value that names no directory is not replaced by home: the
		// window starts where it was started, and the log says why.
		{name: "relative", config: `{"default_workspace": "proj"}`, goos: "darwin", start: "/", want: "", wantNoteIn: "not an absolute path"},
		{name: "missing", config: `{"default_workspace": "~/gone"}`, goos: "darwin", start: "/", want: "", wantNoteIn: "is not a directory"},
		{name: "a file", config: `{"default_workspace": ` + quote(aFile) + `}`, goos: "darwin", start: "/", want: "", wantNoteIn: "is not a directory"},
		// A file that does not parse is the loader's to report.
		{name: "unparseable", config: `{"default_workspace": `, goos: "darwin", start: "/", want: ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			os.Remove(userConfig)
			if c.config != "" {
				writeConfig(t, userConfig, c.config)
			}
			got, note := guiWorkspace("", c.start, home, c.goos)
			if got != c.want {
				t.Errorf("starts in %q, want %q (note %q)", got, c.want, note)
			}
			if c.wantNoteIn == "" && note != "" {
				t.Errorf("note %q, want none", note)
			}
			if c.wantNoteIn != "" && (!strings.Contains(note, c.wantNoteIn) || !strings.Contains(note, "starting in "+c.start)) {
				t.Errorf("note %q, want one saying %q and where the window starts", note, c.wantNoteIn)
			}
		})
	}

	// The file --config names is the one read, not the person's own.
	writeConfig(t, userConfig, `{"default_workspace": "~/proj"}`)
	named := filepath.Join(elsewhere, "other.json")
	writeConfig(t, named, `{"default_workspace": `+quote(elsewhere)+`}`)
	if got, _ := guiWorkspace(named, "/", home, "darwin"); got != elsewhere {
		t.Errorf("with --config: starts in %q, want %q", got, elsewhere)
	}
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}

// The move itself: the process is in the workspace before anything reads
// the working directory, a relative --config still names the file it
// named, and the directory the window was started in is kept for the
// memory notes an earlier version left there.
func TestTheWindowMovesBeforeAnythingReadsTheDirectory(t *testing.T) {
	// Read before the test moves: it is in this package's directory now.
	src, err := os.ReadFile("modes.go")
	if err != nil {
		t.Fatal(err)
	}
	home, start := t.TempDir(), t.TempDir()
	proj := filepath.Join(home, "proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, filepath.Join(start, "my.json"), `{"default_workspace": "~/proj"}`)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(start)
	t.Cleanup(func() { guiStartedIn = "" })

	configPath := enterGUIWorkspace("my.json", start)
	if want := filepath.Join(start, "my.json"); configPath != want {
		t.Errorf("config path %q, want %q", configPath, want)
	}
	cwd, _ := os.Getwd()
	if resolved, _ := filepath.EvalSymlinks(cwd); resolved != mustEval(t, proj) {
		t.Errorf("working directory %q, want %q", cwd, proj)
	}
	if guiStartedIn != start {
		t.Errorf("started in %q, want %q", guiStartedIn, start)
	}

	// Again, as Try again does once the file is fixed: from the workspace
	// the first start moved to, the relative --config is still the file
	// it named, and the window goes where the config says now.
	other := filepath.Join(home, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ config, dir, startedIn string }{
		{`{"default_workspace": "~/other"}`, other, start},
		{`{}`, start, ""},
		{`{"default_workspace": "~/missing"}`, start, ""},
		{`{"default_workspace": "~/proj"}`, proj, start},
	} {
		writeConfig(t, filepath.Join(start, "my.json"), c.config)
		if got := enterGUIWorkspace("my.json", start); got != filepath.Join(start, "my.json") {
			t.Errorf("%s: config path %q", c.config, got)
		}
		cwd, _ := os.Getwd()
		if resolved, _ := filepath.EvalSymlinks(cwd); resolved != mustEval(t, c.dir) {
			t.Errorf("%s: working directory %q, want %q", c.config, cwd, c.dir)
		}
		if guiStartedIn != c.startedIn {
			t.Errorf("%s: started in %q, want %q", c.config, guiStartedIn, c.startedIn)
		}
	}

	body := string(src)
	fn := strings.Index(body, "func runGUI(")
	if fn < 0 {
		t.Fatal("runGUI is gone")
	}
	body = body[fn:]
	move, build := strings.Index(body, "enterGUIWorkspace("), strings.Index(body, "buildDaemon(")
	if move < 0 || build < 0 || move > build {
		t.Error("runGUI builds its daemon before it moves to its workspace, so the daemon reads the directory the window was started in")
	}
}

func mustEval(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Notes an earlier version kept for "/" were every project's notes, and
// became user memory when a window started there. A window that now moves
// to home first still carries them over.
func TestTheStartDirectorysNotesStillBecomeUserMemory(t *testing.T) {
	f := &fakeModel{}
	home := smartHome(t, f.server(t).URL, "")
	start := t.TempDir() // "/" in the window; not a repository
	old := memory.Dir(start, home)
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(memory.IndexPath(old), []byte("- prefers pnpm\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	guiStartedIn = start
	t.Cleanup(func() { guiStartedIn = "" })

	_, stop, err := buildDaemon(context.Background(), "", nil)
	if err != nil {
		t.Fatalf("build the daemon: %v", err)
	}
	defer stop()
	data, err := os.ReadFile(memory.IndexPath(memory.UserDir(home)))
	if err != nil || !strings.Contains(string(data), "prefers pnpm") {
		t.Errorf("user memory after a start moved from %s: %q, %v", start, data, err)
	}
}
