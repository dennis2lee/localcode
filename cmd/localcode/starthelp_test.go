package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localcode/internal/starthelp"
)

// A start whose config did not load says, below the error, what to do
// about it, numbered; any other error is printed alone, as before.
func TestATerminalStartSaysWhatToFix(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	writeConfig(t, p, "{\"providers\": {\"a\": {\"type\": \"openai-compat\", \"base_url\": \"http://x\"}},\n \"profiles\": {\"m\": {\"provider\": \"nope\", \"model\": \"x\"}}}\n")
	_, _, err := buildDaemon(context.Background(), p, nil)
	if err == nil {
		t.Fatal("a profile with an unknown provider started")
	}
	var b bytes.Buffer
	printStartHelp(&b, err, "linux")
	got := b.String()
	h, _ := starthelp.For(err, starthelp.Surface{GOOS: "linux"})
	want := "\nconfig.json has a mistake. To fix it:\n" +
		"  1. " + h.Steps[0] + "\n" +
		"  2. Every key, with a note on each, is in config.example.json: " + starthelp.ExampleURL + "\n" +
		"  3. Save the file and run the command again.\n"
	if got != want {
		t.Errorf("printed:\n%s\nwant:\n%s", got, want)
	}
	if !strings.HasPrefix(h.Steps[0], "Line 2 of "+p+": ") {
		t.Errorf("the first step does not place the mistake: %q", h.Steps[0])
	}

	b.Reset()
	printStartHelp(&b, errors.New("listen tcp 127.0.0.1:1: bind: address already in use"), "linux")
	if b.Len() != 0 {
		t.Errorf("help for an error starthelp knows nothing of: %q", b.String())
	}

	// What main prints: the error, then the steps; the error alone for any
	// other. A subcommand (`localcode run`) reads the config too, so both
	// of main's ways out go through it.
	b.Reset()
	reportFailure(&b, err, "linux")
	if b.String() != "error: "+err.Error()+"\n"+want {
		t.Errorf("reportFailure printed:\n%s", b.String())
	}
	// A successor's output is quoted from its end by the process that
	// started it: the error, and no steps after it.
	servingAsSuccessor = true
	t.Cleanup(func() { servingAsSuccessor = false })
	b.Reset()
	reportFailure(&b, err, "linux")
	if b.String() != "error: "+err.Error()+"\n" {
		t.Errorf("a handoff successor printed:\n%s", b.String())
	}
	servingAsSuccessor = false
	// What a successor starts inherits LOCALCODE_TAKEOVER, and is not one.
	t.Setenv(envTakeover, "1")
	b.Reset()
	reportFailure(&b, err, "linux")
	if b.String() != "error: "+err.Error()+"\n"+want {
		t.Errorf("with %s set, not a successor, printed:\n%s", envTakeover, b.String())
	}
	b.Reset()
	reportFailure(&b, errors.New("bind: address already in use"), "linux")
	if b.String() != "error: bind: address already in use\n" {
		t.Errorf("reportFailure printed %q", b.String())
	}
	src, rerr := os.ReadFile("main.go")
	if rerr != nil {
		t.Fatal(rerr)
	}
	// A Windows checkout ends its lines with CRLF.
	main := strings.ReplaceAll(string(src), "\r\n", "\n")
	main = main[strings.Index(main, "\nfunc main() {"):]
	main = main[:strings.Index(main, "\n}\n")]
	if n := strings.Count(main, "reportFailure(os.Stderr, err, runtime.GOOS)"); n != 2 {
		t.Errorf("main reports %d of its two failures through reportFailure", n)
	}
	// Both ways into a successor (run and runEmbedded) go through
	// runSuccessor, which says so before anything can fail.
	modes, rerr := os.ReadFile("modes.go")
	if rerr != nil {
		t.Fatal(rerr)
	}
	code := strings.ReplaceAll(string(modes), "\r\n", "\n")
	if !strings.Contains(code, "func runSuccessor(configPath string, in inherited) error {\n\tservingAsSuccessor = true\n") {
		t.Error("runSuccessor does not mark the process a successor first")
	}
}

// The window offers Try again only for a config that did not load. Nothing
// has started then, so a start in the same process is a new start; after
// anything has, it is not.
func TestTheWindowOffersTryAgainOnlyForAConfigThatDidNotLoad(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	writeConfig(t, p, `{"providers": {"a": {"type": "nope"}}}`)
	_, _, err := buildDaemon(context.Background(), p, nil)
	var unread configLoadError
	if !errors.As(err, &unread) {
		t.Fatalf("buildDaemon's load error is not marked as one: %v", err)
	}
	shown := windowStartError(err)
	if shown.Error() != err.Error() {
		t.Errorf("the window shows %q, the error is %q", shown, err)
	}
	h, ok := starthelp.Of(shown)
	if !ok || !h.Retry || h.Folder != dir {
		t.Errorf("load error: help %+v %v", h, ok)
	}

	// The same mistake, from anywhere else: help, and no Try again.
	h, ok = starthelp.Of(windowStartError(unread.error))
	if !ok || h.Retry {
		t.Errorf("unmarked error: help %+v %v", h, ok)
	}
	// And an error with nothing to say about it is left as it was.
	other := errors.New("mcp: server x did not answer")
	if windowStartError(other) != other {
		t.Error("an error starthelp knows nothing of was wrapped")
	}
}
