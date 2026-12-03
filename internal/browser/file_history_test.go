package browser

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Going back from an opened file's page to a workspace page leaves the
// workspace page without the opened file's folder. The guard learns what
// a page shows from its main frame's requests, and going back is one:
// Chrome keeps no file page in its back-forward cache (it caches http and
// https pages only). A Chrome that restored the workspace page from the
// cache, without a request, would let it load from the folder its tab
// last had, and this test says so.
func TestGoingBackToAWorkspacePageIsARequestTheGuardSees(t *testing.T) {
	m := testManager(t)
	base := t.TempDir()
	work, other := filepath.Join(base, "work"), filepath.Join(base, "other")
	os.MkdirAll(work, 0o755)
	os.MkdirAll(other, 0o755)
	m.opts.FileRoot = func(string) string { return work }
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	png.Encode(&pic, img)
	os.WriteFile(filepath.Join(other, "secret.png"), pic.Bytes(), 0o644)
	secret := fileURL(filepath.Join(other, "secret.png"), "", "")
	show := `<!doctype html><title>show</title><script>
addEventListener('pageshow', (e) => {
  if (!e.persisted) { document.title = 'first'; return; }
  const i = new Image();
  i.onload = () => { document.title = 'restored secret=true'; };
  i.onerror = () => { document.title = 'restored secret=false'; };
  i.src = '` + secret + `?' + Date.now();
});
</script>`
	os.WriteFile(filepath.Join(work, "show.html"), []byte(show), 0o644)
	os.WriteFile(filepath.Join(other, "far.html"), []byte("<title>far</title>"), 0o644)
	ctx := ctxFor(t)
	tab, err := m.Tab(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	if err := tab.Navigate(ctx, filepath.Join(work, "show.html")); err != nil {
		t.Fatal(err)
	}
	m.AllowFile("c", filepath.Join(other, "far.html"))
	if err := tab.Navigate(ctx, filepath.Join(other, "far.html")); err != nil {
		t.Fatal(err)
	}
	if err := tab.History(ctx, -1); err != nil {
		t.Fatal(err)
	}
	// "first" is the page loaded again; "restored ..." is the page from
	// the cache, after its image has loaded or failed.
	deadline := time.Now().Add(10 * time.Second)
	var title string
	for time.Now().Before(deadline) {
		loc, _ := tab.Location(ctx)
		title = loc.Title
		if title == "first" || strings.HasPrefix(title, "restored ") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if title == "restored secret=true" {
		t.Error("the workspace page restored from the cache loaded a file from the opened file's folder")
	}
}
