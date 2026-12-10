package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/browser"
	"localcode/internal/provider"
	"localcode/internal/tools"
)

// A turn that started with the browser keeps it when the person switches
// the window to another conversation, while a GUI window still shows a
// browser panel. Nothing else changes: off, unattended, another
// conversation's turn, or a turn that started without it, is refused.
func TestATurnThatStartedWithTheBrowserKeepsItAcrossASwitch(t *testing.T) {
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	watching := map[string]bool{"s1": true}
	window := true
	loop.BrowserViewing = func(id string) bool { return watching[id] }
	loop.BrowserWindowOpen = func() bool { return window }
	loop.Config.SetBrowserRuntime(true)

	turn := loop.pinBrowser(WithSessionID(context.Background(), "s1"), "s1")
	watching["s1"] = false // the window now shows another conversation
	if !loop.browserUsable(turn) {
		t.Fatal("a turn that started with the browser lost it when the window switched to another conversation")
	}
	window = false
	if loop.browserUsable(turn) {
		t.Error("kept with no GUI window showing a browser panel")
	}
	window = true
	loop.Config.SetBrowserRuntime(false)
	if loop.browserUsable(turn) {
		t.Error("kept with the setting off")
	}
	loop.Config.SetBrowserRuntime(true)
	if loop.browserUsable(WithUnattended(turn)) {
		t.Error("kept in an unattended turn")
	}
	if loop.browserUsable(WithSessionID(turn, "child")) {
		t.Error("a sub-agent running under the turn's context was given the conversation's browser")
	}
	if loop.browserUsable(loop.pinBrowser(turn, "s1")) {
		t.Error("a turn that started without the browser was given it by an earlier turn's start")
	}
	if loop.browserUsable(WithSessionID(context.Background(), "s1")) {
		t.Error("a call outside any turn was given the browser")
	}
	loop.BrowserWindowOpen = nil
	if loop.browserUsable(turn) {
		t.Error("kept with no daemon to say a window is open")
	}
}

// browserProbe stands in for a tool call later in the turn: the window
// has switched away by the time it runs.
type browserProbe struct {
	loop *Loop
	away func()
	got  *bool
}

func (browserProbe) Name() string                            { return "probe" }
func (browserProbe) Description() string                     { return "probe" }
func (browserProbe) InputSchema() json.RawMessage            { return json.RawMessage(`{"type":"object"}`) }
func (browserProbe) RequiresPermission(json.RawMessage) bool { return false }
func (p browserProbe) Execute(ctx context.Context, _ json.RawMessage) tools.Result {
	p.away()
	*p.got = p.loop.browserUsable(ctx)
	return tools.Result{Content: "ok"}
}

// The turn's start records it, for the calls the model makes in it.
func TestATurnRecordsAtItsStartThatItHasTheBrowser(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	prov := a03Provider(func(context.Context, provider.ChatRequest) ([]provider.StreamEvent, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			return a03Call("c1", "probe", `{}`, "tool_use"), nil
		}
		return a03Text("done"), nil
	})
	loop, _ := a03Loop(t, context.Background(), a03Config(nil, nil), prov)
	watching := map[string]bool{"s1": true}
	var wmu sync.Mutex
	loop.BrowserViewing = func(id string) bool { wmu.Lock(); defer wmu.Unlock(); return watching[id] }
	loop.BrowserWindowOpen = func() bool { return true }
	loop.Config.SetBrowserRuntime(true)
	got := false
	loop.Tools.Register(browserProbe{loop: loop, got: &got, away: func() {
		wmu.Lock()
		defer wmu.Unlock()
		watching["s1"] = false
	}})
	if _, err := loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := loop.SendMessage(ctx, "s1", "general-purpose", "save the pages"); err != nil {
		t.Fatal(err)
	}
	if calls < 2 {
		t.Fatalf("the probe was not called: %d model calls", calls)
	}
	if !got {
		t.Error("a call later in a turn that started with the browser was refused after the window switched away")
	}
}

// The browser tool itself asks the same: after the switch it goes on to
// open the tab rather than refusing.
func TestTheBrowserToolRunsAfterTheWindowSwitchesAway(t *testing.T) {
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	watching := map[string]bool{"s1": true}
	loop.BrowserViewing = func(id string) bool { return watching[id] }
	loop.BrowserWindowOpen = func() bool { return true }
	loop.Config.SetBrowserRuntime(true)
	// No browser is started: the cancelled context ends the tab's opening
	// before anything is run.
	m := browser.NewManager(browser.Options{ChromePath: filepath.Join(t.TempDir(), "no-browser"), DataDir: t.TempDir()})
	tool := NewBrowserTool(loop, m)

	turn := loop.pinBrowser(WithSessionID(context.Background(), "s1"), "s1")
	watching["s1"] = false
	ended, cancel := context.WithCancel(turn)
	cancel()
	res := tool.Execute(ended, json.RawMessage(`{"action":"read"}`))
	if res.Refused || strings.Contains(res.Content, "not available") {
		t.Fatalf("refused after the switch: %q", res.Content)
	}
	if !strings.Contains(res.Content, "could not open the browser") {
		t.Errorf("got %q, want the tab's opening to have been tried", res.Content)
	}

	res = tool.Execute(loop.pinBrowser(turn, "s1"), json.RawMessage(`{"action":"read"}`))
	if !res.Refused || !strings.Contains(res.Content, "not available") {
		t.Errorf("a turn that started without the browser: %q, want the refusal", res.Content)
	}
}
