package browser

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Pages on this computer: file:// addresses.
//
// A file page is a read of a file, and of whatever else it loads: its
// images and scripts, a frame showing another file. The browser loads
// those itself, and what it shows the model sees. So the guard fails
// every file request but these (fileAllowed):
//
//   - a file in the conversation's workspace (Options.FileRoot), from any
//     of its pages;
//   - a page's own document, when it is a file opened for the
//     conversation (AllowFile): one the person opened in the address bar,
//     or one the model was allowed to read;
//   - from a page whose document is such a file, a file in that file's
//     folder or below: its images, styles, scripts and frames, and a link
//     it follows.
//
// The folder belongs to the page that shows the opened file, not to the
// conversation: another page of the conversation, such as one the model
// wrote in the workspace, cannot load from it.

// IsFileURL reports whether u is a file:// address.
func IsFileURL(u string) bool {
	return len(u) >= 7 && strings.EqualFold(u[:7], "file://")
}

// FilePath is the path on this computer a file:// address names. A file
// on another computer (a host other than localhost) is refused: the
// browser would reach it over the network, as a share.
func FilePath(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("not a URL: %v", err)
	}
	if !strings.EqualFold(u.Scheme, "file") {
		return "", fmt.Errorf("%q is not a file:// address", raw)
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", fmt.Errorf("%q names a file on another computer (%s); only files on this one can be opened", raw, u.Host)
	}
	p := u.Path
	if runtime.GOOS == "windows" {
		// file:///C:/dir/page.html: the path is /C:/dir/page.html.
		if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		p = filepath.FromSlash(p)
	}
	if !localAbs(p) {
		return "", fmt.Errorf("%q does not name a file by its full path", raw)
	}
	return filepath.Clean(p), nil
}

// localAbs is an absolute path on this computer: not relative, and on
// Windows not a share (\\server\share).
func localAbs(p string) bool {
	if !filepath.IsAbs(p) {
		return false
	}
	return !strings.HasPrefix(filepath.VolumeName(p), `\\`)
}

// fileURL is the file:// address of an absolute path.
func fileURL(p, query, fragment string) string {
	s := filepath.ToSlash(p)
	if !strings.HasPrefix(s, "/") {
		s = "/" + s // C:/dir becomes /C:/dir
	}
	return (&url.URL{Scheme: "file", Path: s, RawQuery: query, Fragment: fragment}).String()
}

// FileDir is the folder opening path lets its page load files from: path
// itself when it is a folder (the browser lists it), the folder it is in
// otherwise. A page's images, styles and scripts are beside it or below.
func FileDir(path string) string {
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return physical(path)
	}
	return physical(filepath.Dir(path))
}

// physical is where path leads, links followed. A path that does not
// exist is its parent's physical path and its own name: the browser
// will find nothing there, and the folder it would have looked in is
// what decides.
func physical(path string) string {
	path = filepath.Clean(path)
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(physical(parent), filepath.Base(path))
}

// within reports whether path is dir or inside it. Both are physical
// paths. Case is ignored on Windows, whose file system does.
func within(dir, path string) bool {
	if dir == "" || path == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		dir, path = strings.ToLower(dir), strings.ToLower(path)
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// AllowFile opens the file at path for conv's pages: a page may show it,
// and load what is in its folder (see the top of this file). Kept until
// the conversation's browser is closed, or the browser goes away.
func (m *Manager) AllowFile(conv, path string) {
	if conv == "" || path == "" {
		return
	}
	path = physical(path)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fileOK == nil {
		m.fileOK = map[string]map[string]bool{}
	}
	if m.fileOK[conv] == nil {
		m.fileOK[conv] = map[string]bool{}
	}
	m.fileOK[conv][path] = true
}

// fileAllowed reports whether page may load the file at path. main is
// the page's own document: a navigation of its main frame. A page that
// belongs to no conversation may load no file.
//
// The folder a page may load from is given only when the page has shown
// the opened file (committed, see committed), never when it asks for it:
// a navigation can be asked for and called off, and the page asking
// would keep a folder for a document it never left. It is taken away as
// soon as the page asks for a file outside it, the workspace's included,
// so the new document never has it.
func (m *Manager) fileAllowed(page, path string, main bool) bool {
	if page == "" {
		return false
	}
	target := physical(path)
	conv, root := m.pageConv(page)
	if conv == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	folder := m.pageDirs[page]
	if within(folder, target) {
		// What is beside the opened file, from its page: a link it
		// follows included.
		return true
	}
	if main {
		// A document outside the folder: the page will not show the
		// opened file any more.
		delete(m.pageDirs, page)
	}
	return within(root, target) || (main && m.fileOK[conv][target])
}

// pageConv is page's conversation and that conversation's workspace, as a
// physical path ("" for none).
func (m *Manager) pageConv(page string) (conv, root string) {
	m.mu.Lock()
	conv = m.owner(page)
	m.mu.Unlock()
	if conv != "" && m.opts.FileRoot != nil {
		if r := m.opts.FileRoot(conv); r != "" {
			root = physical(r)
		}
	}
	return conv, root
}

// committed is page's main frame showing url: the document it now holds.
// An opened file gives the page that file's folder; a file beside the
// opened one keeps it; any other file, the workspace's included, takes
// it away. A document that is not a file (a web page, about:blank, an
// error page) leaves it as it is: such a document cannot load a file,
// and the page going back to the file beside the opened one is still
// that page.
func (m *Manager) committed(page, url string) {
	if page == "" || !IsFileURL(url) {
		return
	}
	path, err := FilePath(url)
	conv, root := m.pageConv(page)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil || conv == "" {
		delete(m.pageDirs, page)
		return
	}
	target := physical(path)
	switch {
	case within(root, target):
		delete(m.pageDirs, page)
	case m.fileOK[conv][target]:
		if m.pageDirs == nil {
			m.pageDirs = map[string]string{}
		}
		m.pageDirs[page] = FileDir(target)
	case within(m.pageDirs[page], target):
	default:
		delete(m.pageDirs, page)
	}
}

// Physical is where path leads, links followed: the file a page at path
// shows. A rule written for the file a link leads to is asked of it.
func Physical(path string) string { return physical(path) }
