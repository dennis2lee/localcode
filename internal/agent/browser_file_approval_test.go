package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"localcode/internal/browser"
	"localcode/internal/browser/browsertest"
	"localcode/internal/tools"
)

// The model is asked about outside/far.html and says yes (question 1). The
// conversation's browser is then closed (what deleting or archiving the
// conversation, or closing its browser, does), and later the person opens the
// same file in the panel. The model's read of that page is not of the tab it
// was let open the file in, so it is asked again, and the answer now holds.
func TestAnApprovalIsForTheTabItWasGivenIn(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	if _, err := browser.Find(""); err != nil {
		t.Skip("no Chrome or Edge here")
	}
	base := t.TempDir()
	work, outside := filepath.Join(base, "work"), filepath.Join(base, "outside")
	for _, d := range []string{work, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	far := filepath.Join(outside, "far.html")
	os.WriteFile(far, []byte("<title>Far</title><p>far text</p>"), 0o644)

	dir := browsertest.ProfileDir(t)
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	asks := &askLog{allow: true}
	reg := tools.NewRegistry(asks.handle)
	reg.Register(tools.ReadFile{})
	reg.Resolver = tools.ComposeResolver(func(ctx context.Context, tool, subject string, static bool) tools.Decision {
		return tools.Decision(loop.Config.ResolvePermissionFor(ctx, tool, subject, static))
	}, tools.Policy{
		SkipAll:        func(context.Context) bool { return false },
		SkipTools:      func(context.Context) bool { return false },
		OutsideAllowed: func(context.Context, tools.OutsideClass) bool { return false },
	})
	loop.Tools = reg
	manager := browser.NewManager(browser.Options{DataDir: dir, Block: BrowserBlock(loop), FileRoot: func(string) string { return work }})
	defer manager.Close()
	startBrowser(t, manager)
	loop.BrowserViewing = func(string) bool { return true }
	loop.Config.SetBrowserRuntime(true)
	tool := NewBrowserTool(loop, manager)
	ctx := tools.WithWorkingDir(WithSessionID(context.Background(), "s1"), work)
	call := func(in map[string]any) tools.Result {
		t.Helper()
		data, _ := json.Marshal(in)
		return tool.Execute(ctx, data)
	}
	if res := call(map[string]any{"action": "navigate", "url": far}); res.IsError {
		t.Fatalf("far.html: %+v", res)
	}
	if len(asks.asks) != 1 {
		t.Fatalf("questions: %+v", asks.asks)
	}
	// The conversation's browser is closed.
	select {
	case <-manager.CloseTab("s1"):
	case <-time.After(20 * time.Second):
		t.Fatal("the tab did not close")
	}
	// The person opens the same file in the panel (daemon/browser.go).
	tab, err := manager.Tab(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	manager.AllowFile("s1", far)
	if err := tab.Navigate(ctx, far); err != nil {
		t.Fatal(err)
	}
	asks.mu.Lock()
	asks.allow = false // this time the answer would be no
	asks.mu.Unlock()
	res := call(map[string]any{"action": "read"})
	t.Logf("questions asked: %d; read refused: %v", len(asks.asks), res.Refused)
	if !res.Refused {
		t.Errorf("the model read a file the person opened, in a browser opened after the one its yes was for, and was not asked (%d question): %.80q", len(asks.asks), res.Content)
	}
}
