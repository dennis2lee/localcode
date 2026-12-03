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
	"testing"

	"localcode/internal/browser"
	"localcode/internal/browser/browsertest"
	"localcode/internal/config"
	"localcode/internal/tools"
)

// The model is let open one file outside the workspace (outside/far.html)
// and is never asked about outside/secret.png beside it. A page it writes
// in the workspace (no question: a workspace file) that shows secret.png
// does not get it: the folder of the opened file is the page showing that
// file's, not the conversation's. The screenshot the model gets has none
// of secret.png's pixels in it.
func TestAWorkspacePageCannotShowWhatIsBesideAnOpenedFile(t *testing.T) {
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
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for x := 0; x < 16; x++ {
		for y := 0; y < 16; y++ {
			img.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	png.Encode(&pic, img)
	os.WriteFile(filepath.Join(outside, "secret.png"), pic.Bytes(), 0o644)
	os.WriteFile(filepath.Join(outside, "far.html"), []byte("<title>Far</title><p>far</p>"), 0o644)
	os.WriteFile(filepath.Join(work, "show.html"), []byte(`<body style="margin:0;background:#fff"><img src="file://`+filepath.ToSlash(filepath.Join(outside, "secret.png"))+`" width=300 height=300>`), 0o644)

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
	_ = config.Permissions{}
	tool := NewBrowserTool(loop, manager)
	ctx := tools.WithWorkingDir(WithSessionID(context.Background(), "s1"), work)
	call := func(in map[string]any) tools.Result {
		t.Helper()
		data, _ := json.Marshal(in)
		return tool.Execute(ctx, data)
	}
	if res := call(map[string]any{"action": "navigate", "url": filepath.Join(outside, "far.html")}); res.IsError {
		t.Fatalf("far.html: %+v", res)
	}
	if len(asks.asks) != 1 || asks.asks[0].Subject != filepath.Join(outside, "far.html") {
		t.Fatalf("questions: %+v", asks.asks)
	}
	if res := call(map[string]any{"action": "navigate", "url": filepath.Join(work, "show.html")}); res.IsError {
		t.Fatalf("show.html: %+v", res)
	}
	res := call(map[string]any{"action": "screenshot"})
	if res.IsError {
		t.Fatalf("screenshot: %+v", res)
	}
	matches, _ := filepath.Glob(filepath.Join(work, ".localcode", "snapshots", "*.png"))
	if len(matches) == 0 {
		t.Fatalf("no screenshot saved: %+v", res)
	}
	f, err := os.Open(matches[len(matches)-1])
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
	t.Logf("questions asked: %d; red (secret.png) samples in the model's screenshot: %d", len(asks.asks), red)
	if red > 0 && len(asks.asks) == 1 {
		t.Errorf("secret.png, a file outside the workspace nobody was asked about, is in the model's screenshot (%d red samples, 1 question, for far.html only)", red)
	}
}
