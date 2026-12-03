package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localcode/internal/browser"
	"localcode/internal/browser/browsertest"
	"localcode/internal/config"
	"localcode/internal/tools"
)

func reviewRedPNG() []byte {
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for x := 0; x < 16; x++ {
		for y := 0; y < 16; y++ {
			img.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	_ = png.Encode(&pic, img)
	return pic.Bytes()
}

func countRedSamples(t *testing.T, path string) int {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	shot, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	red := 0
	b := shot.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 4 {
		for x := b.Min.X; x < b.Max.X; x += 4 {
			r, g, bl, _ := shot.At(x, y).RGBA()
			if r>>8 > 200 && g>>8 < 60 && bl>>8 < 60 {
				red++
			}
		}
	}
	return red
}

func newReviewBrowserHarness(t *testing.T, work string, allowAsk bool) (*Loop, *browser.Manager, BrowserTool, *askLog, context.Context, func(map[string]any) tools.Result) {
	t.Helper()
	if _, err := browser.Find(""); err != nil {
		t.Skip("no Chrome or Edge here")
	}
	dir := browsertest.ProfileDir(t)
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	asks := &askLog{allow: allowAsk}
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
	t.Cleanup(manager.Close)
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
	return loop, manager, tool, asks, ctx, call
}

// A link in the workspace to a file a read_file deny rule covers is
// refused, by the rule for the file it leads to: the browser shows that
// file, as read_file would read it.
func TestALinkToAFileReadFileMayNotReadIsRefused(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(work, "secret.env")
	os.WriteFile(secret, []byte("API_KEY=super-secret-token-999"), 0o644)
	link := filepath.Join(work, "innocent.txt")
	if err := os.Symlink(secret, link); err != nil {
		t.Skip("symlinks unsupported")
	}

	loop, _, _, _, _, call := newReviewBrowserHarness(t, work, false)
	loop.Config.AddPermissionRuleRuntime("read_file", config.PermissionRule{Match: "*.env", Decision: config.DecisionDeny})

	direct := call(map[string]any{"action": "navigate", "url": secret})
	if !direct.Refused {
		t.Fatalf("expected direct access to secret.env to be refused, got: %+v", direct)
	}

	viaLink := call(map[string]any{"action": "navigate", "url": link})
	readLink := call(map[string]any{"action": "read"})
	t.Logf("navigate via symlink: refused=%v content=%q", viaLink.Refused, viaLink.Content)
	t.Logf("read via symlink: refused=%v content=%q", readLink.Refused, readLink.Content)
	if !readLink.Refused && strings.Contains(readLink.Content, "super-secret-token-999") {
		t.Errorf("model read read_file-denied %s via symlink %s: %q", secret, link, readLink.Content)
	}
}
