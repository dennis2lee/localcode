package browser

import (
	"os"
	"path/filepath"
	"testing"
)

// The model asks to open /work/link.html, a link to /outside/real.html. The
// question read_file would ask is about where the link leads (outside), the
// person says yes, and the browser tool opens it (AllowFile). The page the
// browser then loads is the link's target, /outside/real.html, and the
// guard lets it.
func TestAnOpenedLinkToAFileOutsideOpens(t *testing.T) {
	base := t.TempDir()
	work, outside := filepath.Join(base, "work"), filepath.Join(base, "outside")
	for _, d := range []string{work, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	real, link := filepath.Join(outside, "real.html"), filepath.Join(work, "link.html")
	if err := os.WriteFile(real, []byte("<title>x</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks here")
	}
	m := NewManager(Options{FileRoot: func(string) string { return work }})
	m.adopting["page"] = "c"
	// What BrowserTool.Execute does after permitFile says yes.
	m.AllowFile("c", link)
	// What the guard asks when Chrome requests file:///work/link.html.
	if !m.fileAllowed("page", link, true) {
		t.Errorf("the file the person said yes to (%s, which leads to %s) is failed by the guard", link, real)
	}
}
