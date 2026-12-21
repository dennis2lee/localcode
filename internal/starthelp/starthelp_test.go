package starthelp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localcode/internal/config"
)

var (
	winWindow   = Surface{GOOS: "windows", Window: true, Retry: true}
	winNoRetry  = Surface{GOOS: "windows", Window: true}
	macWindow   = Surface{GOOS: "darwin", Window: true, Retry: true}
	linuxWindow = Surface{GOOS: "linux", Window: true, Retry: true}
	winTerminal = Surface{GOOS: "windows"}
	macTerminal = Surface{GOOS: "darwin"}
)

// noConfigErr is the error a start with no config file at all gets, from a
// home of its own.
func noConfigErr(t *testing.T) (error, string) {
	t.Helper()
	dir := t.TempDir()
	home, repo := filepath.Join(dir, "home"), filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	_, _, err := config.LoadMerged(repo)
	if err == nil {
		t.Fatal("a config loaded from an empty home")
	}
	return err, filepath.Join(home, ".localcode", "config.json")
}

// loadErr is Load's error for body, and the file it read.
func loadErr(t *testing.T, body string) (error, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := config.Load(p)
	if err == nil {
		t.Fatalf("Load accepted %s", body)
	}
	return err, p
}

func mustHelp(t *testing.T, err error, s Surface) Help {
	t.Helper()
	h, ok := For(err, s)
	if !ok {
		t.Fatalf("no help for %v", err)
	}
	return h
}

func last(h Help) string { return h.Steps[len(h.Steps)-1] }

func contains(t *testing.T, h Help, want ...string) {
	t.Helper()
	all := strings.Join(h.Steps, "\n")
	for _, w := range want {
		if !strings.Contains(all, w) {
			t.Errorf("the steps do not say %q:\n%s", w, all)
		}
	}
}

func lacks(t *testing.T, h Help, unwanted ...string) {
	t.Helper()
	all := strings.Join(h.Steps, "\n")
	for _, w := range unwanted {
		if strings.Contains(all, w) {
			t.Errorf("the steps say %q:\n%s", w, all)
		}
	}
}

// The last step says how to start again, as the place it is shown can:
// Try again in a window that offers it, closing and opening one that does
// not, and running the command again in a terminal.
func TestTheLastStepIsHowToStartAgain(t *testing.T) {
	err, _ := loadErr(t, `{"providers": {"a": {"type": "nope"}}}`)
	for _, c := range []struct {
		s     Surface
		last  string
		retry bool
	}{
		{winWindow, "Save the file and press Try again.", true},
		{macWindow, "Save the file and press Try again.", true},
		{winNoRetry, "Save the file, then close LocalCode and open it again.", false},
		{winTerminal, "Save the file and run the command again.", false},
		// Retry is the window's to offer: a terminal never has the button.
		{Surface{GOOS: "linux", Retry: true}, "Save the file and run the command again.", false},
	} {
		h := mustHelp(t, err, c.s)
		if last(h) != c.last || h.Retry != c.retry {
			t.Errorf("%+v: last step %q retry %v, want %q %v", c.s, last(h), h.Retry, c.last, c.retry)
		}
	}
}

// No config: the file to write, the folder it goes in, where to copy a
// block from, and on Windows the Notepad trap.
func TestNoConfigSaysWhatToWrite(t *testing.T) {
	err, file := noConfigErr(t)
	h := mustHelp(t, err, winWindow)
	if h.Title != "LocalCode has no config file yet" || h.Folder != filepath.Dir(file) {
		t.Errorf("title %q folder %q", h.Title, h.Folder)
	}
	contains(t, h, "Create the file "+file+".", "Open the folder opens "+filepath.Dir(file), config.FirstRunURL, `"All files"`, "config.json.txt")
	for _, s := range []Surface{macWindow, linuxWindow, {GOOS: "linux"}} {
		lacks(t, mustHelp(t, err, s), "Notepad")
	}
	h = mustHelp(t, err, macTerminal)
	lacks(t, h, "Open the folder", "Notepad")
	contains(t, h, "Create the file "+file+".")
	if last(h) != "Save the file and run the command again." {
		t.Errorf("last step %q", last(h))
	}
}

// A config.json.txt beside where config.json was looked for is the file,
// under a name nothing reads: rename it, there is nothing to write.
func TestAConfigSavedAsTxtIsToBeRenamed(t *testing.T) {
	err, file := noConfigErr(t)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file+".txt", []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := mustHelp(t, err, winWindow)
	if h.Title != "The config file is named config.json.txt" || h.Folder != filepath.Dir(file) {
		t.Errorf("title %q folder %q", h.Title, h.Folder)
	}
	if len(h.Steps) != 2 || !strings.HasPrefix(h.Steps[0], "Rename "+file+".txt to config.json.") || h.Steps[1] != "Then press Try again." {
		t.Errorf("steps %q", h.Steps)
	}
	contains(t, h, "File name extensions")
	h = mustHelp(t, err, macTerminal)
	lacks(t, h, "File name extensions", "Save the file")
	if last(h) != "Then run the command again." {
		t.Errorf("last step %q", last(h))
	}
	// A folder named config.json.txt is not the file.
	if err := os.Remove(file + ".txt"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file+".txt", 0o755); err != nil {
		t.Fatal(err)
	}
	if h := mustHelp(t, err, winWindow); h.Title != "LocalCode has no config file yet" {
		t.Errorf("a folder read as the file: %q", h.Title)
	}
}

// An unset variable: its name, where it is asked for, and how to set it
// so that the program reading it sees it, which on a desktop is not where
// a shell's export goes.
func TestAnUnsetVariableSaysHowToSetIt(t *testing.T) {
	const name = "LOCALCODE_TEST_STARTHELP_UNSET"
	t.Setenv(name, "")
	os.Unsetenv(name)
	err, file := loadErr(t, "{\n  \"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\",\n    \"api_key\": \"{env:"+name+"}\"}}\n}\n")
	for _, c := range []struct {
		s           Surface
		want, lacks []string
	}{
		{winWindow, []string{`setx ` + name + ` "value"`, "Edit environment variables for your account", "close LocalCode and open it again"}, []string{"launchctl", "export", "$env:"}},
		{winNoRetry, []string{`setx ` + name + ` "value"`}, []string{"Try again"}},
		{macWindow, []string{`launchctl setenv ` + name + ` "value"`, "~/.zshrc", "open -a LocalCode", "close LocalCode and open it again"}, []string{"setx", "$env:"}},
		{linuxWindow, []string{"close LocalCode and open it again"}, []string{"setx", "launchctl"}},
		{winTerminal, []string{"set " + name + "=value", `$env:` + name + ` = "value"`, `setx ` + name + ` "value"`, "Then run the command again."}, []string{"launchctl", "Try again", "LocalCode and open"}},
		{macTerminal, []string{`export ` + name + `="value"`, "~/.zshrc", "Then run the command again."}, []string{"setx", "launchctl", "Try again"}},
	} {
		h := mustHelp(t, err, c.s)
		if h.Title != "The environment variable "+name+" is not set" || h.Folder != filepath.Dir(file) {
			t.Errorf("%+v: title %q folder %q", c.s, h.Title, h.Folder)
		}
		if want := "providers.a.api_key asks for it as {env:" + name + "}, at line 3 of " + file + "."; h.Steps[0] != want {
			t.Errorf("%+v: first step %q, want %q", c.s, h.Steps[0], want)
		}
		contains(t, h, c.want...)
		lacks(t, h, c.lacks...)
		// The way out that needs no variable, closed as a file fix is.
		if want := "If nothing needs it, write {env:" + name + ":-} in place of {env:" + name + "}: an unset variable is then empty. " + again(c.s); last(h) != want {
			t.Errorf("%+v: last step %q, want %q", c.s, last(h), want)
		}
	}
}

// Mistakes: each with its line and file, at most maxSteps of them, the
// key reference, and the title counts them all.
func TestMistakesAreListedWithTheirLines(t *testing.T) {
	err, file := loadErr(t, "{\"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n \"profiles\": {\"m\": {\"provider\": \"nope\", \"model\": \"x\"}}}\n")
	h := mustHelp(t, err, winWindow)
	if h.Title != "config.json has a mistake" || h.Folder != filepath.Dir(file) {
		t.Errorf("title %q folder %q", h.Title, h.Folder)
	}
	if !strings.HasPrefix(h.Steps[0], "Line 2 of "+file+": ") || len(h.Steps) != 3 {
		t.Errorf("steps %q", h.Steps)
	}
	contains(t, h, ExampleURL)

	var b strings.Builder
	b.WriteString("{\"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n \"profiles\": {")
	for i := range 8 {
		if i > 0 {
			b.WriteString(",\n")
		}
		fmt.Fprintf(&b, "\"p%d\": {\"provider\": \"nope\", \"model\": \"x\"}", i)
	}
	b.WriteString("}}\n")
	err, _ = loadErr(t, b.String())
	h = mustHelp(t, err, macTerminal)
	if h.Title != "config.json has 8 mistakes" {
		t.Errorf("title %q", h.Title)
	}
	// The terminal prints the error above the steps; the window shows it
	// below them, under Details.
	if len(h.Steps) != maxSteps+3 || h.Steps[maxSteps] != "And 3 more, in the error above." {
		t.Errorf("steps %q", h.Steps)
	}
	if h = mustHelp(t, err, winWindow); h.Steps[maxSteps] != "And 3 more, in the details below." {
		t.Errorf("window: step %q", h.Steps[maxSteps])
	}

	// Past 20 the error lists 20 and counts the rest: the step says how
	// many of its own it lists.
	b.Reset()
	b.WriteString("{\"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n \"profiles\": {")
	for i := range 25 {
		if i > 0 {
			b.WriteString(",\n")
		}
		fmt.Fprintf(&b, "\"p%02d\": {\"provider\": \"nope\", \"model\": \"x\"}", i)
	}
	b.WriteString("}}\n")
	err, _ = loadErr(t, b.String())
	if !strings.Contains(err.Error(), "and 5 more") {
		t.Fatalf("the error no longer counts past 20: %v", err)
	}
	h = mustHelp(t, err, macTerminal)
	if h.Title != "config.json has 25 mistakes" || h.Steps[maxSteps] != "And 20 more: the error above lists 15 of them." {
		t.Errorf("title %q, step %q", h.Title, h.Steps[maxSteps])
	}
	if h = mustHelp(t, err, winWindow); h.Steps[maxSteps] != "And 20 more: the details below list 15 of them." {
		t.Errorf("window: step %q", h.Steps[maxSteps])
	}
	// An opencode key refused is kept every one, past 20 (compat.go), and
	// the error still lists 20 of them: the places outnumber the listed.
	b.Reset()
	b.WriteString("{\"tools\": {")
	for i := range 25 {
		if i > 0 {
			b.WriteString(",\n")
		}
		fmt.Fprintf(&b, "\"t%02d\": 1", i)
	}
	b.WriteString("}}\n")
	err, _ = loadErr(t, b.String())
	if !strings.Contains(err.Error(), "and 5 more") {
		t.Fatalf("the error does not list 20 of 25: %v", err)
	}
	if h = mustHelp(t, err, macTerminal); h.Title != "config.json has 25 mistakes" || h.Steps[maxSteps] != "And 20 more: the error above lists 15 of them." {
		t.Errorf("title %q, step %q", h.Title, h.Steps[maxSteps])
	}
}

// What starthelp cannot help with is left to the error alone.
func TestOtherErrorsHaveNoHelp(t *testing.T) {
	dir := t.TempDir()
	_, _, readErr := config.Load(dir)
	for _, err := range []error{nil, errors.New("listen tcp 127.0.0.1:1: bind: address already in use"), readErr} {
		if h, ok := For(err, winWindow); ok {
			t.Errorf("help for %v: %+v", err, h)
		}
		if got := Explain(err, winWindow); got != err {
			t.Errorf("Explain(%v) = %v, want it as it was", err, got)
		}
	}
}

// Error reads as the error it carries, so a log or a terminal says what it
// always said, and the help is found through any wrapping.
func TestErrorCarriesItsHelp(t *testing.T) {
	inner, _ := loadErr(t, `{"providers": {"a": {"type": "nope"}}}`)
	err := Explain(inner, winWindow)
	if err.Error() != inner.Error() || !errors.Is(err, inner) {
		t.Errorf("%v does not read as %v", err, inner)
	}
	h, ok := Of(fmt.Errorf("start: %w", err))
	if !ok || h.Title != "config.json has a mistake" || !h.Retry {
		t.Errorf("Of: %+v %v", h, ok)
	}
	if _, ok := Of(inner); ok {
		t.Error("help found on an error that carries none")
	}
	// Help is for what the error says, not for what wraps it: a terminal's
	// For reads through the window's wrapper.
	if h := mustHelp(t, err, macTerminal); h.Retry || last(h) != "Save the file and run the command again." {
		t.Errorf("for the terminal: %+v", h)
	}
}
