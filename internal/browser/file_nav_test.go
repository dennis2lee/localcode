package browser

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reviewPNG() []byte {
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	_ = png.Encode(&pic, img)
	return pic.Bytes()
}

// A link on the opened file's page to a web address that loads no page
// (204 No Content, a download) leaves the page as it was, and its folder
// with it: what is beside the opened file still loads.
func TestALinkThatLoadsNoPageKeepsTheFolder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	m := testManager(t)
	base := t.TempDir()
	work, other := filepath.Join(base, "work"), filepath.Join(base, "other")
	for _, d := range []string{work, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m.opts.FileRoot = func(string) string { return work }
	pic := filepath.Join(other, "pic.png")
	far := filepath.Join(other, "far.html")
	os.WriteFile(pic, reviewPNG(), 0o644)
	html := `<!doctype html><title>Far</title><body>
<a id="go" href="` + srv.URL + `/204">download</a>
<script>
document.getElementById('go').click();
setTimeout(() => {
  const img = new Image();
  img.onload = () => { document.title = 'IMG-OK-' + img.naturalWidth; };
  img.onerror = () => { document.title = 'IMG-FAILED'; };
  img.src = 'pic.png';
}, 400);
</script></body>`
	os.WriteFile(far, []byte(html), 0o644)

	ctx := ctxFor(t)
	tab, err := m.Tab(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	m.AllowFile("c", far)
	if err := tab.Navigate(ctx, far); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1 * time.Second)
	loc, _ := tab.Location(ctx)
	m.mu.Lock()
	dir := m.pageDirs[tab.TargetID()]
	m.mu.Unlock()
	t.Logf("after 204 nav: url=%q title=%q pageDirs=%q", loc.URL, loc.Title, dir)
	if !strings.HasPrefix(loc.Title, "IMG-OK") {
		t.Errorf("opened file page stayed on %s after HTTP 204, but lost pageDirs (%q) and sibling pic.png failed (%q)", loc.URL, dir, loc.Title)
	}
}

// Following a link to the file beside the opened one, then a web page,
// then going back: the file beside the opened one opens again. A web
// page in between does not take the folder away; it cannot load a file.
func TestGoingBackToAFileBesideTheOpenedOneAfterAWebPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><title>Web</title><p>web</p>"))
	}))
	defer srv.Close()

	m := testManager(t)
	base := t.TempDir()
	work, other := filepath.Join(base, "work"), filepath.Join(base, "other")
	for _, d := range []string{work, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m.opts.FileRoot = func(string) string { return work }
	index := filepath.Join(other, "index.html")
	page2 := filepath.Join(other, "page2.html")
	os.WriteFile(index, []byte(`<!doctype html><title>Index</title><a href="page2.html">p2</a>`), 0o644)
	os.WriteFile(page2, []byte(`<!doctype html><title>Page2</title><p>hello</p>`), 0o644)

	ctx := ctxFor(t)
	tab, err := m.Tab(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	m.AllowFile("c", index)
	if err := tab.Navigate(ctx, index); err != nil {
		t.Fatal(err)
	}
	if err := tab.Navigate(ctx, page2); err != nil {
		t.Fatalf("nav to sibling page2: %v", err)
	}
	if err := tab.Navigate(ctx, srv.URL); err != nil {
		t.Fatalf("nav to web: %v", err)
	}
	if err := tab.History(ctx, -1); err != nil {
		t.Fatalf("back: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	loc, _ := tab.Location(ctx)
	if loc.Title != "Page2" {
		t.Errorf("Back to sibling page2.html after visiting a web page failed: url=%q title=%q", loc.URL, loc.Title)
	}
}
