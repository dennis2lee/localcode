package main

import (
	"bytes"
	"context"
	"errors"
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
		"  3. Save the file and run localcode again.\n"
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
