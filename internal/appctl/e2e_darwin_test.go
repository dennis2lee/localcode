//go:build darwin

package appctl

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"localcode/internal/browser/browsertest"
)

// The macOS backend end to end, against real apps on a CI runner's
// screen (.github/workflows/apps-macos-e2e.yml): TextEdit (typed into,
// read back, set, saved, clicked, pictured, hidden and minimized), the
// same typing under the Korean input source, Terminal (refused), Finder
// (asks each time, read), and Chrome and Safari on a page of the run's
// own (read, typed into, refused once the page is on 127.0.0.1). A failed
// step saves a picture of the screen, the window list and the window's
// tree to LOCALCODE_APPS_E2E_OUT.
//
// Skipped unless LOCALCODE_APPS_E2E=1 on a CI runner (RUNNER_TEMP set):
// they post keys and clicks to the screen.

const macE2ESecret = "apps macOS e2e: a secret only this test knows"

func macE2EGate(t *testing.T) {
	t.Helper()
	if os.Getenv("LOCALCODE_APPS_E2E") != "1" || os.Getenv("RUNNER_TEMP") == "" {
		t.Skip("set LOCALCODE_APPS_E2E=1 on a CI runner to drive real apps on its screen (apps-macos-e2e.yml does, on a macOS runner)")
	}
}

type macE2E struct {
	t   *testing.T
	b   *backend
	out string
	ctx context.Context
}

func newMacE2E(t *testing.T) *macE2E {
	macE2EGate(t)
	out := os.Getenv("LOCALCODE_APPS_E2E_OUT")
	if out == "" {
		out = t.TempDir()
	}
	_ = os.MkdirAll(out, 0o755)
	logf := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "    backend: "+format+"\n", args...)
	}
	b := New(Options{Secret: []byte(macE2ESecret), Logf: logf}).(*backend)
	if ok, why := b.Available(); !ok {
		t.Fatalf("step available: %s (host %+v)", why, b.host())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	return &macE2E{t: t, b: b, out: out, ctx: ctx}
}

func (e *macE2E) name(step string) string {
	re := regexp.MustCompile(`[^A-Za-z0-9_-]+`)
	return re.ReplaceAllString(e.t.Name()+"-"+step, "_")
}

// fail saves the screen, the window list and the window's tree, then
// fails the test naming the step.
func (e *macE2E) fail(tg *target, step, format string, args ...any) {
	e.t.Helper()
	base := filepath.Join(e.out, e.name(step))
	if err := exec.Command("screencapture", "-x", base+"-screen.png").Run(); err != nil {
		e.t.Logf("no picture of the screen: %v", err)
	}
	var b strings.Builder
	if ws, err := e.b.Windows(context.Background()); err == nil {
		for _, w := range ws {
			fmt.Fprintf(&b, "%d pid %d %s [%s] %q refused=%q path=%q\n", w.Handle, w.PID, w.Exe, w.Class, w.Title, w.Refused, w.Path)
		}
	} else {
		fmt.Fprintf(&b, "windows: %v\n", err)
	}
	if tg != nil {
		nodes, err := tg.Read(context.Background(), ReadOptions{MaxNodes: maxReadNodes})
		fmt.Fprintf(&b, "\nread: %v\n", err)
		for _, n := range nodes {
			fmt.Fprintf(&b, "%s%s %s %q value=%q %+v can=%v\n", strings.Repeat("  ", n.Depth), n.ID, n.Role, n.Name, cut(n.Value, 120), n.Rect, n.Can)
		}
	}
	_ = os.WriteFile(base+"-windows.txt", []byte(b.String()), 0o644)
	if tg != nil && tg.browser {
		// The window's Accessibility tree as macOS gives it, past every
		// check, to see where the pages are. Then once more after asking
		// the app for its full tree the way VoiceOver does.
		_ = os.WriteFile(base+"-ax.txt", []byte(rawTree(tg.win)), 0o644)
		enhanced := newConst("AXEnhancedUserInterface")
		code := axSetAttributeValue(tg.app, enhanced.get(), cfBooleanTrue)
		time.Sleep(3 * time.Second)
		_ = os.WriteFile(base+"-ax-enhanced.txt", []byte(fmt.Sprintf("set: %d\n", code)+rawTree(tg.win)), 0o644)
		axSetAttributeValue(tg.app, enhanced.get(), cfBooleanFalse)
	}
	e.t.Fatalf("step %s: %s", step, fmt.Sprintf(format, args...))
}

// rawTree is el's Accessibility tree: each element's role, subrole, place,
// size, child count and address, at most 800 lines and 40 deep.
func rawTree(el uintptr) string {
	var b strings.Builder
	lines := 0
	var walk func(el uintptr, depth int)
	walk = func(el uintptr, depth int) {
		if lines >= 800 || depth > 40 {
			return
		}
		lines++
		kids, _ := attrElements(el, attrChildren)
		defer releaseAll(kids)
		r, _ := axFrame(el)
		url := ""
		if v, code := copyAttr(el, attrURL); code == axSuccess {
			url = urlString(v)
			if url == "" {
				url = "(not a URL) " + goStr(v)
			}
			release(v)
		}
		fmt.Fprintf(&b, "%s%s/%s %q %.0fx%.0f@%.0f,%.0f kids=%d url=%q\n", strings.Repeat(" ", depth),
			attrString(el, attrRole), attrString(el, attrSubrole), cut(attrString(el, attrTitle), 40),
			r.Size.W, r.Size.H, r.Origin.X, r.Origin.Y, len(kids), url)
		for _, k := range kids {
			walk(k, depth+1)
		}
	}
	walk(el, 0)
	return b.String()
}

func eventually(d time.Duration, f func() error) error {
	deadline := time.Now().Add(d)
	for {
		err := f()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// window waits for a listed window of the app with bundle id whose title
// contains title.
func (e *macE2E) window(step, bundle, title string) Window {
	e.t.Helper()
	var found Window
	err := eventually(45*time.Second, func() error {
		ws, err := e.b.Windows(e.ctx)
		if err != nil {
			return err
		}
		for _, w := range ws {
			if strings.EqualFold(w.Class, bundle) && strings.Contains(w.Title, title) {
				found = w
				return nil
			}
		}
		return fmt.Errorf("no %s window titled %q", bundle, title)
	})
	if err != nil {
		e.fail(nil, step, "%v", err)
	}
	return found
}

func (e *macE2E) attach(step string, w Window) *target {
	e.t.Helper()
	tg, err := e.b.Attach(e.ctx, w.Token)
	if err != nil {
		e.fail(nil, step, "Attach: %v", err)
	}
	e.t.Cleanup(tg.Close)
	return tg.(*target)
}

// run runs a command the test needs, failing the step when it fails.
func (e *macE2E) run(step string, name string, args ...string) {
	e.t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		e.fail(nil, step, "%s %v: %v: %s", name, args, err, out)
	}
}

func quit(app string) { _ = exec.Command("pkill", "-x", app).Run() }

// closeWindow presses a connected window's close button.
func closeWindow(tg *target) {
	btn, code := attrElement(tg.win, newConst("AXCloseButton"))
	if code == axSuccess {
		axPerformAction(btn, actionPress.get())
		release(btn)
	}
}

// findOne is the first element of role whose name contains name.
func (e *macE2E) findOne(tg *target, step, role, name string) Node {
	e.t.Helper()
	var n Node
	err := eventually(20*time.Second, func() error {
		ns, err := tg.Find(e.ctx, role, name)
		if err != nil {
			return err
		}
		if len(ns) == 0 {
			return fmt.Errorf("no %s named %q", role, name)
		}
		n = ns[0]
		return nil
	})
	if err != nil {
		e.fail(tg, step, "%v", err)
	}
	return n
}

// textIs waits for an element's text to be want.
func (e *macE2E) textIs(tg *target, step, id, want string) {
	e.t.Helper()
	var got string
	err := eventually(10*time.Second, func() error {
		var err error
		got, err = tg.Text(e.ctx, id)
		if err != nil {
			return err
		}
		if strings.TrimRight(got, "\n") != want {
			return fmt.Errorf("text %q", got)
		}
		return nil
	})
	if err != nil {
		e.fail(tg, step, "%v; want %q", err, want)
	}
}

// textEdit opens a plain text file in TextEdit and connects its window.
func (e *macE2E) textEdit(name string) (*target, Node, string) {
	e.t.Helper()
	dir := e.t.TempDir()
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte("start\n"), 0o644); err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { quit("TextEdit") })
	e.run("open TextEdit", "open", "-a", "TextEdit", file)
	w := e.window("TextEdit's window", "com.apple.TextEdit", name)
	if w.Refused != "" || w.Browser || w.AskEach {
		e.fail(nil, "TextEdit listed", "%+v", w)
	}
	tg := e.attach("connect TextEdit", w)
	area := e.findOne(tg, "the text area", "Edit", "")
	return tg, area, file
}

func TestAppsMacTextEdit(t *testing.T) {
	e := newMacE2E(t)
	tg, area, file := e.textEdit("apps-e2e-notes.txt")
	ctx := e.ctx

	// Somebody else's app in front: typing brings TextEdit forward.
	// Finder opens its window late on a fresh runner, and takes the front
	// when it does: wait for the window, so it is not over TextEdit later.
	e.run("Finder to the front", "open", "-a", "Finder")
	e.window("Finder's window", "com.apple.finder", "")
	time.Sleep(time.Second)
	if _, err := tg.Act(ctx, "focus", area.ID, ""); err != nil {
		e.fail(tg, "focus the text area", "%v", err)
	}
	if _, err := tg.Type(ctx, Keys{Combo: "cmd+a"}, true); err != nil {
		e.fail(tg, "select all", "%v", err)
	}
	typed := "hello 한글 입력 😀\nLine two\ttabbed"
	if _, err := tg.Type(ctx, Keys{Text: typed}, true); err != nil {
		e.fail(tg, "type", "%v", err)
	}
	e.textIs(tg, "read what was typed", area.ID, typed)

	// Saved with the app's own shortcut, and on disk.
	if _, err := tg.Type(ctx, Keys{Combo: "cmd+s"}, true); err != nil {
		e.fail(tg, "save", "%v", err)
	}
	if err := eventually(10*time.Second, func() error {
		b, err := os.ReadFile(file)
		if err != nil || strings.TrimRight(string(b), "\n") != typed {
			return fmt.Errorf("the file holds %q (%v)", b, err)
		}
		return nil
	}); err != nil {
		e.fail(tg, "the saved file", "%v", err)
	}

	// The area's own value, without input.
	if _, err := tg.Act(ctx, "set_value", area.ID, "set without keys"); err != nil {
		e.fail(tg, "set_value", "%v", err)
	}
	e.textIs(tg, "read what was set", area.ID, "set without keys")

	// A click on the element, and the keys refused on macOS.
	if _, err := tg.Pointer(ctx, Pointer{Kind: "click", Element: area.ID}, true); err != nil {
		e.fail(tg, "click the text area", "%v", err)
	}
	for _, combo := range []string{"cmd+tab", "cmd+space", "cmd+v", "cmd+shift+3"} {
		if _, err := tg.Type(ctx, Keys{Combo: combo}, true); !errors.Is(err, ErrRefused) {
			e.fail(tg, "a refused key", "%s: %v, want refused", combo, err)
		}
	}

	// A picture, where the runner lets the test record the screen, and a
	// click placed from it.
	if !cgPreflightScreenCapture() {
		t.Log("the runner does not let this process record the screen: no picture")
		if _, err := tg.Screenshot(ctx); !errors.Is(err, errNoRecording) {
			e.fail(tg, "a picture without the permission", "%v, want the permission named", err)
		}
	} else {
		p, err := tg.Screenshot(ctx)
		if err != nil || p.W == 0 || p.H == 0 || len(p.PNG) == 0 {
			e.fail(tg, "a picture", "%dx%d, %d bytes, %v", p.W, p.H, len(p.PNG), err)
		}
		_ = os.WriteFile(filepath.Join(e.out, e.name("picture")+".png"), p.PNG, 0o644)
		r := area
		if _, err := tg.Pointer(ctx, Pointer{Kind: "click", X: r.Rect.X + r.Rect.W/2, Y: r.Rect.Y + r.Rect.H/2}, true); err != nil {
			e.fail(tg, "click from the picture", "%v", err)
		}
	}

	// Minimized: read, never typed into. Restored, typed into again.
	if code := axSetAttributeValue(tg.win, attrMinimized.get(), cfBooleanTrue); code != axSuccess {
		e.fail(tg, "minimize", "AX error %d", code)
	}
	time.Sleep(time.Second)
	if _, err := tg.Read(ctx, ReadOptions{MaxNodes: 20}); err != nil {
		e.fail(tg, "read while minimized", "%v", err)
	}
	if _, err := tg.Type(ctx, Keys{Text: "x"}, true); !errors.Is(err, ErrRefused) {
		e.fail(tg, "type while minimized", "%v, want refused", err)
	}
	axSetAttributeValue(tg.win, attrMinimized.get(), cfBooleanFalse)
	time.Sleep(time.Second)

	// Hidden: every call waits for the person to show it, and the
	// connection is not ended.
	axSetAttributeValue(tg.app, attrHidden.get(), cfBooleanTrue)
	time.Sleep(time.Second)
	if _, err := tg.Read(ctx, ReadOptions{MaxNodes: 20}); !errors.Is(err, ErrBusy) {
		e.fail(tg, "read while hidden", "%v, want busy", err)
	}
	if _, err := tg.Info(ctx); err != nil {
		e.fail(tg, "the window while hidden", "%v", err)
	}
	axSetAttributeValue(tg.app, attrHidden.get(), cfBooleanFalse)
	time.Sleep(time.Second)
	if _, err := tg.Read(ctx, ReadOptions{MaxNodes: 20}); err != nil {
		e.fail(tg, "read after showing it again", "%v", err)
	}
}

// The Korean input source: text typed while it is selected still goes in
// as the characters given, not as what the keys would compose.
func TestAppsMacTypesUnderTheKoreanInputSource(t *testing.T) {
	e := newMacE2E(t)
	restore, err := selectInputSource("com.apple.inputmethod.Korean", "com.apple.inputmethod.Korean.2SetKorean")
	if err != nil {
		t.Skipf("the Korean input source could not be selected here: %v", err)
	}
	t.Cleanup(restore)
	tg, area, _ := e.textEdit("apps-e2e-korean.txt")
	if _, err := tg.Act(e.ctx, "set_value", area.ID, ""); err != nil {
		e.fail(tg, "clear", "%v", err)
	}
	if _, err := tg.Pointer(e.ctx, Pointer{Kind: "click", Element: area.ID}, true); err != nil {
		e.fail(tg, "click the text area", "%v", err)
	}
	typed := "abc 한글 xyz\n둘째 줄"
	if _, err := tg.Type(e.ctx, Keys{Text: typed}, true); err != nil {
		e.fail(tg, "type", "%v", err)
	}
	e.textIs(tg, "read what was typed", area.ID, typed)
	if _, err := tg.Type(e.ctx, Keys{Combo: "cmd+a"}, true); err != nil {
		e.fail(tg, "cmd+a under the Korean source", "%v", err)
	}
}

// selectInputSource enables an input method and selects one of its
// modes, and answers how to put the source before back. A mode can be
// selected only once its method is enabled.
func selectInputSource(method, mode string) (func(), error) {
	hi, err := purego.Dlopen(libHIToolbox, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	var createList func(props uintptr, all bool) uintptr
	var enable, sel func(src uintptr) int32
	var current func() uintptr
	purego.RegisterLibFunc(&createList, hi, "TISCreateInputSourceList")
	purego.RegisterLibFunc(&enable, hi, "TISEnableInputSource")
	purego.RegisterLibFunc(&sel, hi, "TISSelectInputSource")
	purego.RegisterLibFunc(&current, hi, "TISCopyCurrentKeyboardInputSource")
	p, err := purego.Dlsym(hi, "kTISPropertyInputSourceID")
	if err != nil {
		return nil, err
	}
	key := **(**uintptr)(unsafe.Pointer(&p))
	// source is the input source with id, held by the list the caller
	// releases.
	source := func(id string) (src, list uintptr, err error) {
		value := cfStr(id)
		defer release(value)
		props := cfDict(key, value)
		defer release(props)
		list = createList(props, true)
		if list == 0 || len(cfArray(list)) == 0 {
			release(list)
			return 0, 0, fmt.Errorf("no input source %s", id)
		}
		return cfArray(list)[0], list, nil
	}
	m, mlist, err := source(method)
	if err != nil {
		return nil, err
	}
	defer release(mlist)
	if code := enable(m); code != 0 {
		return nil, fmt.Errorf("TISEnableInputSource(%s): %d", method, code)
	}
	src, list, err := source(mode)
	if err != nil {
		return nil, err
	}
	defer release(list)
	before := current()
	if code := enable(src); code != 0 {
		release(before)
		return nil, fmt.Errorf("TISEnableInputSource(%s): %d", mode, code)
	}
	if code := sel(src); code != 0 {
		release(before)
		return nil, fmt.Errorf("TISSelectInputSource(%s): %d", mode, code)
	}
	time.Sleep(500 * time.Millisecond)
	now := current()
	got := goStr(tisGetInputSourceProperty(now, key))
	release(now)
	if got != mode {
		release(before)
		return nil, fmt.Errorf("selected %s, and %s is current", mode, got)
	}
	return func() {
		if before != 0 {
			sel(before)
			release(before)
		}
	}, nil
}

func TestAppsMacRefusesTerminal(t *testing.T) {
	e := newMacE2E(t)
	t.Cleanup(func() { quit("Terminal") })
	e.run("open Terminal", "open", "-a", "Terminal")
	var w Window
	err := eventually(45*time.Second, func() error {
		ws, err := e.b.Windows(e.ctx)
		if err != nil {
			return err
		}
		for _, x := range ws {
			if strings.EqualFold(x.Class, "com.apple.Terminal") {
				w = x
				return nil
			}
		}
		return errors.New("no Terminal window")
	})
	if err != nil {
		e.fail(nil, "Terminal's window", "%v", err)
	}
	if !strings.Contains(w.Refused, "terminal") {
		e.fail(nil, "Terminal listed", "refused %q", w.Refused)
	}
	if _, err := e.b.Attach(e.ctx, w.Token); !errors.Is(err, ErrRefused) {
		e.fail(nil, "connect Terminal", "%v, want refused", err)
	}
}

func TestAppsMacFinder(t *testing.T) {
	e := newMacE2E(t)
	dir := filepath.Join(t.TempDir(), "apps-e2e-folder")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"first-file.txt", "second-file.txt"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e.run("open the folder", "open", dir)
	w := e.window("Finder's window", "com.apple.finder", "apps-e2e-folder")
	if !w.AskEach || w.Refused != "" || w.Warn == "" {
		e.fail(nil, "Finder listed", "%+v", w)
	}
	tg := e.attach("connect Finder", w)
	t.Cleanup(func() { closeWindow(tg) })
	e.findOne(tg, "the folder's files", "", "second-file.txt")
}

// macPage serves a page with a text area and a link to a page on
// 127.0.0.1, on this computer's own address, which the test's page alone
// may be on.
func macPage(t *testing.T) (pageURL, homeURL string) {
	t.Helper()
	var ip string
	for _, a := range LocalAddresses() {
		if a.Is4() && !a.IsLoopback() && !a.IsLinkLocalUnicast() {
			ip = a.String()
			break
		}
	}
	if ip == "" {
		t.Skip("no address of this computer's own to serve the page on")
	}
	home, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	homeURL = "http://" + home.Addr().String() + "/"
	page, err := net.Listen("tcp", ip+":0")
	if err != nil {
		t.Fatal(err)
	}
	pageURL = "http://" + page.Addr().String() + "/"
	html := `<!doctype html><html><head><title>apps e2e page</title></head><body>
<h1>apps e2e page</h1>
<textarea id="m" aria-label="Message" rows="4" cols="40"></textarea>
<p><a href="` + homeURL + `">home on this computer</a></p></body></html>`
	serve := func(l net.Listener, body string) {
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, body)
		})}
		go srv.Serve(l)
		t.Cleanup(func() { srv.Close() })
	}
	serve(page, html)
	serve(home, `<!doctype html><title>home</title><p>localcode would be here</p>`)
	allowAddressForTest.Store(&ip)
	t.Cleanup(func() { allowAddressForTest.Store(nil) })
	return pageURL, homeURL
}

func TestAppsMacChrome(t *testing.T) {
	e := newMacE2E(t)
	const chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	if _, err := os.Stat(chrome); err != nil {
		t.Skip("no Chrome on this runner")
	}
	pageURL, _ := macPage(t)
	profile := browsertest.ProfileDir(t)
	cmd := exec.Command(chrome, "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check",
		"--disable-sync", "--new-window", pageURL)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	w := e.window("Chrome's window", "com.google.Chrome", "apps e2e page")
	if !w.Browser || w.Warn == "" {
		e.fail(nil, "Chrome listed", "%+v", w)
	}
	tg := e.attach("connect Chrome", w)
	e.browserPage(tg, pageURL, true)
}

func TestAppsMacSafari(t *testing.T) {
	e := newMacE2E(t)
	pageURL, _ := macPage(t)
	t.Cleanup(func() { quit("Safari") })
	e.run("open Safari", "open", "-a", "Safari", pageURL)
	w := e.window("Safari's window", "com.apple.Safari", "apps e2e page")
	if !w.Browser {
		e.fail(nil, "Safari listed", "%+v", w)
	}
	tg := e.attach("connect Safari", w)
	e.browserPage(tg, pageURL, false)
}

// browserPage reads the page, types into it (a line break as
// Shift+Return), and follows its link to 127.0.0.1, where everything is
// refused.
func (e *macE2E) browserPage(tg *target, pageURL string, typeIn bool) {
	e.t.Helper()
	ctx := e.ctx
	var urls []string
	if err := eventually(30*time.Second, func() error {
		var err error
		urls, err = tg.Addresses(ctx)
		if err != nil {
			return err
		}
		if len(urls) == 0 || !strings.HasPrefix(urls[0], pageURL) {
			return fmt.Errorf("addresses %q", urls)
		}
		return nil
	}); err != nil {
		e.fail(tg, "the page's address", "%v; want %s first", err, pageURL)
	}
	box := e.findOne(tg, "the text area", "Edit", "Message")
	if typeIn {
		if _, err := tg.Pointer(ctx, Pointer{Kind: "click", Element: box.ID}, true); err != nil {
			e.fail(tg, "click the text area", "%v", err)
		}
		typed := "hi 한글\nsecond line"
		if _, err := tg.Type(ctx, Keys{Text: typed}, true); err != nil {
			e.fail(tg, "type into the page", "%v", err)
		}
		e.textIs(tg, "read what was typed", box.ID, typed)
		if _, err := tg.Type(ctx, Keys{Combo: "cmd+option+i"}, true); !errors.Is(err, ErrRefused) {
			e.fail(tg, "the developer tools", "%v, want refused", err)
		}
	}
	link := e.findOne(tg, "the link", "Hyperlink", "home on this computer")
	_, err := tg.Act(ctx, "invoke", link.ID, "")
	onThisComputer := func(err error) bool {
		return errors.Is(err, ErrRefused) && strings.Contains(err.Error(), "this computer")
	}
	if !onThisComputer(err) {
		// The page may still be loading when the action's check runs, or
		// be between the two pages, which is refused as no page: a later
		// call sees the new one.
		_ = eventually(15*time.Second, func() error {
			_, err = tg.Read(ctx, ReadOptions{MaxNodes: 10})
			if onThisComputer(err) {
				return nil
			}
			return fmt.Errorf("read: %v", err)
		})
	}
	if !onThisComputer(err) {
		e.fail(tg, "a page on 127.0.0.1", "%v, want refused", err)
	}
}
