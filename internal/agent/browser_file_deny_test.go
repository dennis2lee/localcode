package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"localcode/internal/browser"
	"localcode/internal/browser/browsertest"
	"localcode/internal/config"
	"localcode/internal/tools"
	"os"
	"path/filepath"
)

// A read_file deny rule added after the model was let open a file refuses
// its further actions on that page, as a browser deny rule added after a
// page loaded refuses them (see TestTheBrowserToolWorksAPageAndHonoursADeny,
// "A page loaded before a rule denied it is refused from then on"). The
// earlier yes for that file does not stand in for the rule.
func TestADenyRuleAddedAfterAFileOpenedRefusesItsPage(t *testing.T) {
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
	if err := os.WriteFile(far, []byte("<!doctype html><title>Far</title><p>Far text</p>"), 0o644); err != nil {
		t.Fatal(err)
	}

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
		t.Fatalf("navigate to the allowed file: %+v", res)
	}
	if res := call(map[string]any{"action": "read"}); res.IsError || !strings.Contains(res.Content, "Far text") {
		t.Fatalf("read the allowed file: %+v", res)
	}

	// The rule goes in after the page loaded, through the runtime setter
	// as the daemon changes it. The guard honours it from here on.
	loop.Config.AddPermissionRuleRuntime("read_file", config.PermissionRule{Match: "*far*", Decision: config.DecisionDeny})
	farURL, _ := browser.NormalizeURL(far)
	if !BrowserBlock(loop)(farURL) {
		t.Fatal("the rule does not reach the guard; the test is not testing anything")
	}

	if res := call(map[string]any{"action": "read"}); !res.Refused || strings.Contains(res.Content, "Far text") {
		t.Errorf("read on a file page a rule denied after it loaded: %+v", res)
	}
	if res := call(map[string]any{"action": "screenshot"}); !res.Refused {
		t.Errorf("screenshot on a file page a rule denied after it loaded: %+v", res)
	}
}
