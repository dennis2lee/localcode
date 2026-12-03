package browser

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A file is opened by its address or by its full path, and nothing that
// names a file on another computer, or no file by its full path, is.
func TestFilesAreOpenedByAddressOrByPath(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "a page.html")
	want := fileURL(page, "", "")
	if !strings.HasPrefix(want, "file:///") || !strings.Contains(want, "a%20page.html") {
		t.Fatalf("fileURL(%q) = %q", page, want)
	}
	slashed := filepath.ToSlash(page)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	for in, out := range map[string]string{
		page:               want,
		"  " + page + "  ": want,
		want:               want,
		"FILE://" + strings.TrimPrefix(want, "file://"): want,
		"file://localhost" + slashed:                    want,
		want + "#part":                                  want + "#part",
		want + "?q=1":                                   want + "?q=1",
	} {
		got, err := NormalizeURL(in)
		if err != nil || got != out {
			t.Errorf("NormalizeURL(%q) = %q, %v; want %q", in, got, err, out)
		}
		if p, err := FilePath(got); err != nil || p != page {
			t.Errorf("FilePath(%q) = %q, %v; want %q", got, p, err, page)
		}
	}
	for _, in := range []string{
		"file://fileserver/share/page.html",
		"file:page.html",
		"file://",
		"javascript:alert(1)",
		"chrome://settings",
		"ftp://example.com/x",
	} {
		if got, err := NormalizeURL(in); err == nil {
			t.Errorf("NormalizeURL(%q) = %q, want it refused", in, got)
		}
	}
	if runtime.GOOS == "windows" {
		for in, out := range map[string]string{
			`C:\Users\me\page.html`: "file:///C:/Users/me/page.html",
			`C:/Users/me/page.html`: "file:///C:/Users/me/page.html",
		} {
			if got, err := NormalizeURL(in); err != nil || got != out {
				t.Errorf("NormalizeURL(%q) = %q, %v; want %q", in, got, err, out)
			}
		}
		if p, err := FilePath("file:///C:/Users/me/page.html"); err != nil || p != `C:\Users\me\page.html` {
			t.Errorf("FilePath of a drive: %q, %v", p, err)
		}
		if got, err := NormalizeURL(`\\fileserver\share\page.html`); err == nil {
			t.Errorf("a share was opened: %q", got)
		}
	}
	// A bare host is still a web page.
	if got, err := NormalizeURL("example.com/x"); err != nil || got != "https://example.com/x" {
		t.Errorf("a bare host: %q, %v", got, err)
	}
}

// A folder holds what is in it and below, where it leads and not how it
// is spelled: a link out of it is outside, and so is a sibling whose name
// starts the same.
func TestAFolderHoldsWhereAPathLeads(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{filepath.Join(work, "sub"), outside, work + "-other"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	linked := os.Symlink(outside, filepath.Join(work, "link")) == nil
	root := physical(work)
	for path, want := range map[string]bool{
		work:                             true,
		filepath.Join(work, "page.html"): true,
		filepath.Join(work, "sub", "missing.png"): true,
		filepath.Join(work, "..", "outside", "x"): false,
		filepath.Join(outside, "secret.txt"):      false,
		filepath.Join(work+"-other", "page.html"): false,
		filepath.Join(work, "missing", "..", "a"): true,
	} {
		if got := within(root, physical(path)); got != want {
			t.Errorf("within(%q, %q) = %v", root, path, got)
		}
	}
	if linked {
		if within(root, physical(filepath.Join(work, "link", "secret.txt"))) {
			t.Error("a file reached through a link out of the folder is in it")
		}
	}
	if FileDir(filepath.Join(work, "page.html")) != root || FileDir(work) != root {
		t.Errorf("FileDir: %q %q, want %q", FileDir(filepath.Join(work, "page.html")), FileDir(work), root)
	}
}

// What a page may load: the workspace's files, from any page of its
// conversation; an opened file, as the page's own document; and, once
// the page shows it (committed), what is in its folder. The folder is
// that page's: another page of the conversation cannot load from it, nor
// can another conversation's. Asking for an opened file gives nothing
// until the page shows it. The page loses the folder as soon as it asks
// for a file outside it, and keeps it across a document that is not a
// file. A page of no conversation may load nothing.
func TestAPageLoadsFilesOnlyAsItsDocumentAllows(t *testing.T) {
	base := t.TempDir()
	work, other := filepath.Join(base, "work"), filepath.Join(base, "other")
	for _, d := range []string{work, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m := NewManager(Options{FileRoot: func(conv string) string {
		if conv == "c" {
			return work
		}
		return ""
	}})
	m.adopting["page-c"] = "c"
	m.adopting["page-c2"] = "c"
	m.adopting["page-d"] = "d"
	in := filepath.Join(work, "a.html")
	opened, beside, below := filepath.Join(other, "report.html"), filepath.Join(other, "pic.png"), filepath.Join(other, "files", "x.css")
	url := func(p string) string { return fileURL(p, "", "") }
	const main, sub = true, false
	if !m.fileAllowed("page-c", in, main) || !m.fileAllowed("page-c", in, sub) || m.fileAllowed("page-c", beside, sub) {
		t.Fatal("the workspace is not what decides")
	}
	if m.fileAllowed("page-d", in, main) || m.fileAllowed("", in, sub) || m.fileAllowed("page-x", in, sub) {
		t.Fatal("a page of another conversation, or of none, may load the workspace's files")
	}
	if m.fileAllowed("page-c", opened, main) {
		t.Fatal("a file not opened for the conversation was shown")
	}
	m.AllowFile("c", opened)
	if m.fileAllowed("page-c", opened, sub) {
		t.Fatal("an opened file was loaded as a frame or an image of a page that does not show it")
	}
	if !m.fileAllowed("page-c", opened, main) {
		t.Fatal("the opened file cannot be shown")
	}
	// Asked for, not shown: a navigation called off leaves the page
	// without the folder.
	if m.fileAllowed("page-c", beside, sub) {
		t.Fatal("a page that only asked for the opened file loads what is beside it")
	}
	m.committed("page-c", url(opened))
	if !m.fileAllowed("page-c", beside, sub) || !m.fileAllowed("page-c", below, sub) {
		t.Fatal("the opened file's page cannot load what is beside it")
	}
	// A link it follows in its folder; the folder stays the opened file's.
	if !m.fileAllowed("page-c", beside, main) {
		t.Fatal("a link from the opened file's page to what is beside it")
	}
	m.committed("page-c", url(beside))
	if !m.fileAllowed("page-c", below, sub) {
		t.Fatal("a file beside the opened one, shown in its page, lost the folder")
	}
	if m.fileAllowed("page-c2", beside, sub) || m.fileAllowed("page-d", beside, sub) || m.fileAllowed("page-d", opened, main) {
		t.Fatal("another page, or another conversation's, used the opened file's folder")
	}
	// A web page and back: the folder stays (a web page loads no file).
	m.committed("page-c", "https://example.com/")
	m.committed("page-c", "about:blank")
	if !m.fileAllowed("page-c", beside, main) {
		t.Fatal("going back to the file beside the opened one, after a web page")
	}
	// The page asks for a workspace page: the folder goes before the
	// workspace page is there.
	if !m.fileAllowed("page-c", in, main) || m.fileAllowed("page-c", beside, sub) {
		t.Fatal("a workspace page loaded from the folder of a file its page showed before")
	}
	m.committed("page-c", url(in))
	if m.fileAllowed("page-c", beside, sub) {
		t.Fatal("a workspace page shown kept the opened file's folder")
	}
	m.fileAllowed("page-c", opened, main)
	m.committed("page-c", url(opened))
	m.mu.Lock()
	m.dropLocked("c")
	m.mu.Unlock()
	m.adopting["page-c"] = "c"
	if m.fileAllowed("page-c", opened, main) || m.fileAllowed("page-c", beside, sub) {
		t.Fatal("an opened file outlived its conversation's browser")
	}
}

// A file page in a real browser. A workspace page loads its own image,
// and not one in another folder or one reached through a link out of the
// workspace. A file in another folder is not opened until it is opened
// for the conversation; then its page loads what is beside it, and the
// workspace page still does not (the folder is the opened file's page's).
// An opened link to a file outside opens. Every one of these is a
// request the guard sees.
func TestAFilePageInTheBrowserLoadsOnlyAsItsDocumentAllows(t *testing.T) {
	m := testManager(t)
	base := t.TempDir()
	work, other := filepath.Join(base, "work"), filepath.Join(base, "other")
	for _, d := range []string{work, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m.opts.FileRoot = func(string) string { return work }
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	png.Encode(&pic, img)
	for _, p := range []string{filepath.Join(work, "own.png"), filepath.Join(other, "far.png")} {
		if err := os.WriteFile(p, pic.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	linked := os.Symlink(filepath.Join(other, "far.png"), filepath.Join(work, "linked.png")) == nil
	// Each page reports, in its title, which of its images loaded.
	probe := func(ids ...string) string {
		list := "['" + strings.Join(ids, "','") + "']"
		return `<script>
const done = (id) => new Promise((r) => { const i = document.getElementById(id); if (i.complete) r(); else { i.onload = r; i.onerror = r; } });
Promise.all(` + list + `.map(done)).then(() => {
  document.title = 'loaded ' + ` + list + `.map((id) => id + '=' + (document.getElementById(id).naturalWidth > 0)).join(' ');
});
</script>`
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("<!doctype html><title>loading</title>"+body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	farURL := fileURL(filepath.Join(other, "far.png"), "", "")
	write(filepath.Join(work, "page.html"), `<img id=own src="own.png"><img id=far src="`+farURL+`"><img id=linked src="linked.png">`+probe("own", "far", "linked"))
	write(filepath.Join(other, "page.html"), `<img id=far src="far.png">`+probe("far")+`<a href="beside.html" target="_blank" style="display:block;width:200px;height:40px">beside</a>`)
	write(filepath.Join(other, "beside.html"), `<img id=near src="far.png">`+probe("near"))
	write(filepath.Join(other, "real.html"), `<img id=far src="far.png">`+probe("far"))
	linkedPage := os.Symlink(filepath.Join(other, "real.html"), filepath.Join(work, "link.html")) == nil

	ctx := ctxFor(t)
	tab, err := m.Tab(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	// title waits for the page's report of its images, and says which
	// page it was and what it showed when there is none.
	title := func(which string) string {
		t.Helper()
		var loc Location
		end := time.Now().Add(20 * time.Second)
		for time.Now().Before(end) {
			loc, _ = tab.Location(ctx)
			if strings.HasPrefix(loc.Title, "loaded ") {
				return loc.Title
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("%s: no report of its images in 20s; the tab shows %q (%s)", which, loc.Title, loc.URL)
		return ""
	}
	workspacePage := func(when string) {
		t.Helper()
		if err := tab.Navigate(ctx, filepath.Join(work, "page.html")); err != nil {
			t.Fatal(err)
		}
		got := title("the workspace page, " + when)
		if !strings.Contains(got, "own=true") || !strings.Contains(got, "far=false") {
			t.Errorf("the workspace page, %s: %s", when, got)
		}
		if linked && !strings.Contains(got, "linked=false") {
			t.Errorf("an image through a link out of the workspace loaded, %s: %s", when, got)
		}
	}
	workspacePage("at first")
	if err := tab.Navigate(ctx, filepath.Join(other, "page.html")); err == nil {
		if loc, _ := tab.Location(ctx); strings.HasPrefix(loc.Title, "loaded") {
			t.Error("a file not opened for the conversation was opened")
		}
	}

	m.AllowFile("c", filepath.Join(other, "page.html"))
	if err := tab.Navigate(ctx, filepath.Join(other, "page.html")); err != nil {
		t.Fatal(err)
	}
	if got := title("the opened file's page"); got != "loaded far=true" {
		t.Errorf("the opened file's page: %s", got)
	}
	// Its link to the file beside it, in a tab of its own: that page
	// loads from the same folder.
	snap, err := tab.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range snap.Elements {
		if e.Name == "beside" {
			tab.Click(ctx, float64(e.X), float64(e.Y), 1)
		}
	}
	waitUntil(t, "the link's tab", func() bool { return len(m.Tabs(ctx, "c")) == 2 })
	beside := m.Existing("c")
	waitUntil(t, "the link's page settled", func() bool {
		loc, _ := beside.Location(ctx)
		return strings.HasPrefix(loc.Title, "loaded ")
	})
	if loc, _ := beside.Location(ctx); loc.Title != "loaded near=true" {
		t.Errorf("the page a link of the opened file's page opened: %s", loc.Title)
	}
	workspacePage("after a file in the other folder was opened")

	// Not on Windows: there Chrome shows a linked .html file without
	// rendering it, the file's name as the tab's title and no page
	// (measured on a windows-latest runner, 2026-12-03), so the page
	// never reports. That the guard lets the opened link through is
	// TestAnOpenedLinkToAFileOutsideOpens, which runs everywhere.
	if linkedPage && runtime.GOOS != "windows" {
		m.AllowFile("c", filepath.Join(work, "link.html"))
		if err := tab.Navigate(ctx, filepath.Join(work, "link.html")); err != nil {
			t.Fatalf("an opened link to a file outside: %v", err)
		}
		if got := title("an opened link to a file outside"); got != "loaded far=false" && got != "loaded far=true" {
			t.Errorf("an opened link to a file outside: %s", got)
		}
	}
}

// A page that asks for an opened file and calls the navigation off stays
// the page it was, without the opened file's folder: the folder comes
// with the opened file shown, not asked for. The workspace page here
// starts a navigation to the opened file, stops it, and tries an image
// beside that file, a few times with a growing delay before the stop.
func TestACalledOffNavigationGivesNoFolder(t *testing.T) {
	m := testManager(t)
	base := t.TempDir()
	work, other := filepath.Join(base, "work"), filepath.Join(base, "other")
	for _, d := range []string{work, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m.opts.FileRoot = func(string) string { return work }
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	png.Encode(&pic, img)
	if err := os.WriteFile(filepath.Join(other, "secret.png"), pic.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	far := filepath.Join(other, "far.html")
	if err := os.WriteFile(far, []byte("<title>Far</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	show := `<!doctype html><title>trying</title><script>
(async () => {
  for (const delay of [0, 1, 2, 5]) {
    location.href = '` + fileURL(far, "", "") + `';
    if (delay === 0) window.stop(); else setTimeout(() => window.stop(), delay);
    await new Promise((r) => setTimeout(r, 80));
    const ok = await new Promise((r) => {
      const i = new Image();
      i.onload = () => r(i.naturalWidth > 0);
      i.onerror = () => r(false);
      i.src = '` + fileURL(filepath.Join(other, "secret.png"), "", "") + `?d=' + delay;
    });
    if (ok) { document.title = 'LEAKED ' + delay; return; }
  }
  document.title = 'BLOCKED';
})();
</script>`
	if err := os.WriteFile(filepath.Join(work, "show.html"), []byte(show), 0o644); err != nil {
		t.Fatal(err)
	}
	m.AllowFile("c", far)
	ctx := ctxFor(t)
	tab, err := m.Tab(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	if err := tab.Navigate(ctx, filepath.Join(work, "show.html")); err != nil {
		t.Fatal(err)
	}
	var title string
	waitUntil(t, "the page settled", func() bool {
		loc, _ := tab.Location(ctx)
		title = loc.Title
		return title == "BLOCKED" || title == "Far" || strings.HasPrefix(title, "LEAKED")
	})
	if strings.HasPrefix(title, "LEAKED") {
		t.Errorf("the workspace page loaded a file beside the opened one after calling its navigation off: %s", title)
	}
}
