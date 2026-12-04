//go:build windows

package appctl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"localcode/internal/browser/browsertest"
	"localcode/internal/rdp"
)

// The Windows backend end to end, against real apps on the runner's
// desktop (.github/workflows/apps-e2e.yml): classic Notepad, File
// Explorer, Edge on a local chat page, a console, a window that stops
// answering, and a window that covers another. Each test names its steps
// in its failures; a failed step saves a picture of the screen and of the
// window, and the window's UI Automation tree, to LOCALCODE_APPS_E2E_OUT.
//
// Skipped unless LOCALCODE_APPS_E2E=1: they take the desktop's keyboard
// and mouse.

const e2eSecret = "apps e2e: a secret only this test knows"

var (
	procBitBlt          = gdi32.NewProc("BitBlt")
	procPostMessageW    = user32.NewProc("PostMessageW")
	procSetWindowPos    = user32.NewProc("SetWindowPos")
	procShowWindow      = user32.NewProc("ShowWindow")
	procGetDpiForWindow = user32.NewProc("GetDpiForWindow")
)

const (
	wmClose = 0x0010

	swpNoMove     = 0x0002
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	swMinimize = 6
	swRestore  = 9
)

func e2eGate(t *testing.T) {
	t.Helper()
	if os.Getenv("LOCALCODE_APPS_E2E") != "1" {
		t.Skip("set LOCALCODE_APPS_E2E=1 to drive real apps on this desktop (apps-e2e.yml does, on a Windows runner)")
	}
}

type e2e struct {
	t   *testing.T
	b   *backend
	out string
}

var (
	outOnce sync.Once
	outPath string
)

func newE2E(t *testing.T) *e2e {
	e2eGate(t)
	if il, ok := ownIntegrity(); ok && il > integrityMedium {
		allowElevatedForTest.Store(true)
		t.Logf("this test runs at integrity %#x, above medium (the runner runs jobs as administrator); the elevation refusal is lifted for it", il)
	}
	outOnce.Do(func() {
		outPath = os.Getenv("LOCALCODE_APPS_E2E_OUT")
		if outPath == "" {
			outPath, _ = os.MkdirTemp("", "apps-e2e-out-")
		}
		_ = os.MkdirAll(outPath, 0o755)
	})
	// The backend's own log goes to stderr, not t.Logf: its threads can
	// outlive the test that made them.
	logf := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "    backend: "+format+"\n", args...)
	}
	b := New(Options{Secret: []byte(e2eSecret), Logf: logf}).(*backend)
	if ok, why := b.Available(); !ok {
		t.Fatalf("step available: %s (host %+v, input watcher %v)", why, hostState(allowElevatedForTest.Load()), b.sink.err)
	}
	resetSink()
	return &e2e{t: t, b: b, out: outPath}
}

// resetSink forgets the person's input, real or noted by a test.
func resetSink() {
	s := theSink
	s.mu.Lock()
	s.last = time.Time{}
	s.byRoot = map[uintptr]time.Time{}
	s.mu.Unlock()
}

// fail saves what is on the screen, the window's picture and its tree,
// then fails the test naming the step.
func (e *e2e) fail(tg *target, step string, format string, args ...any) {
	e.t.Helper()
	msg := fmt.Sprintf(format, args...)
	e.diagnose(tg, step)
	e.t.Fatalf("step %s: %s", step, msg)
}

func (e *e2e) name(step string) string {
	re := regexp.MustCompile(`[^A-Za-z0-9_-]+`)
	return re.ReplaceAllString(e.t.Name()+"-"+step, "_")
}

func (e *e2e) diagnose(tg *target, step string) {
	base := filepath.Join(e.out, e.name(step))
	if png, err := screenPNG(); err == nil {
		_ = os.WriteFile(base+"-screen.png", png, 0o644)
		e.t.Logf("saved the screen to %s-screen.png", base)
	} else {
		e.t.Logf("no picture of the screen: %v", err)
	}
	if ws, err := e.b.Windows(context.Background()); err == nil {
		var b strings.Builder
		for _, w := range ws {
			fmt.Fprintf(&b, "%#x pid=%d %s class=%s title=%q refused=%q\n", w.Handle, w.PID, w.Exe, w.Class, w.Title, w.Refused)
		}
		e.t.Logf("windows:\n%s", b.String())
	}
	e.t.Logf("foreground: %s", describeWindow(foreground()))
	if tg == nil {
		return
	}
	if p, err := tg.Screenshot(context.Background()); err == nil {
		_ = os.WriteFile(base+"-window.png", p.PNG, 0o644)
		e.t.Logf("saved the window to %s-window.png (%dx%d, scale %.3f)", base, p.W, p.H, p.Scale)
	} else {
		e.t.Logf("no picture of the window: %v", err)
	}
	nodes, err := tg.Read(context.Background(), ReadOptions{MaxNodes: maxReadNodes})
	if err != nil {
		e.t.Logf("no tree: %v", err)
		return
	}
	tree := dumpNodes(nodes)
	_ = os.WriteFile(base+"-tree.txt", []byte(tree), 0o644)
	e.t.Logf("UI Automation tree (%d nodes):\n%s", len(nodes), tree)
}

func dumpNodes(nodes []Node) string {
	var b strings.Builder
	for _, n := range nodes {
		fmt.Fprintf(&b, "%s%s [%s] %q", strings.Repeat("  ", n.Depth), n.ID, n.Role, n.Name)
		if n.Value != "" {
			fmt.Fprintf(&b, " value=%q", cut(n.Value, 120))
		}
		fmt.Fprintf(&b, " rect=%d,%d %dx%d", n.Rect.X, n.Rect.Y, n.Rect.W, n.Rect.H)
		if n.Framework != "" {
			fmt.Fprintf(&b, " fw=%s", n.Framework)
		}
		if n.Focused {
			b.WriteString(" focused")
		}
		if !n.Enabled {
			b.WriteString(" disabled")
		}
		if n.Offscreen {
			b.WriteString(" offscreen")
		}
		if len(n.Can) > 0 {
			fmt.Fprintf(&b, " can=%s", strings.Join(n.Can, ","))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (e *e2e) savePicture(step string, p Picture) {
	path := filepath.Join(e.out, e.name(step)+".png")
	if err := os.WriteFile(path, p.PNG, 0o644); err == nil {
		e.t.Logf("saved %s (%dx%d, scale %.3f)", path, p.W, p.H, p.Scale)
	}
}

// screenPNG is the whole virtual screen, for a failure's record.
func screenPNG() ([]byte, error) {
	x, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	y, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	w, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	h, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	width, height := int(int32(w)), int(int32(h))
	if width <= 0 || height <= 0 {
		return nil, errors.New("no screen")
	}
	screen, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	defer procDeleteDC.Call(mem)
	bmp, _, _ := procCreateCompatibleBitmap.Call(screen, uintptr(width), uintptr(height))
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	procBitBlt.Call(mem, 0, 0, uintptr(width), uintptr(height), screen, x, y, 0x00CC0020|0x40000000)
	procSelectObject.Call(mem, old)
	var bi struct {
		h bitmapInfoHeader
		c [4]uint32
	}
	bi.h = bitmapInfoHeader{width: int32(width), height: -int32(height), planes: 1, bitCount: 32}
	bi.h.size = uint32(unsafe.Sizeof(bi.h))
	buf := make([]byte, width*height*4)
	if lines, _, _ := procGetDIBits.Call(mem, bmp, 0, uintptr(height), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0); lines == 0 {
		return nil, errors.New("GetDIBits")
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < width*height; i++ {
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = buf[i*4+2], buf[i*4+1], buf[i*4], 255
	}
	var out bytes.Buffer
	err := png.Encode(&out, img)
	return out.Bytes(), err
}

// start runs a program for the test and ends it when the test ends.
func (e *e2e) start(flags uint32, name string, args ...string) *exec.Cmd {
	e.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
	if err := cmd.Start(); err != nil {
		e.t.Fatalf("step start %s: %v", name, err)
	}
	e.t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	return cmd
}

const (
	createNewConsole = 0x00000010
	createNoWindow   = 0x08000000
)

// waitWindow is the first top-level window match accepts, within d.
func waitWindow(d time.Duration, match func(h uintptr) bool) uintptr {
	deadline := time.Now().Add(d)
	for {
		for _, h := range topWindows() {
			if isVisible(h) && match(h) {
				return h
			}
		}
		if time.Now().After(deadline) {
			return 0
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// attach connects a window the way the picker does: from its token in
// the list.
func (e *e2e) attach(hwnd uintptr) *target {
	e.t.Helper()
	ws, err := e.b.Windows(context.Background())
	if err != nil {
		e.fail(nil, "list windows", "%v", err)
	}
	for _, w := range ws {
		if w.Handle == uint64(hwnd) {
			if w.Refused != "" {
				e.fail(nil, "attach", "%s %q is refused: %s", w.Exe, w.Title, w.Refused)
			}
			tg, err := e.b.Attach(context.Background(), w.Token)
			if err != nil {
				e.fail(nil, "attach", "%s %q: %v", w.Exe, w.Title, err)
			}
			e.t.Cleanup(tg.Close)
			return tg.(*target)
		}
	}
	e.fail(nil, "attach", "window %#x (%s %q) is not in the list", hwnd, className(hwnd), windowText(hwnd))
	return nil
}

// find is the nodes of a role whose name holds name, failing the step
// when there are none.
func (e *e2e) find(tg *target, step, role, name string) []Node {
	e.t.Helper()
	nodes, err := tg.Find(context.Background(), role, name)
	if err != nil {
		e.fail(tg, step, "find %s %q: %v", role, name, err)
	}
	if len(nodes) == 0 {
		e.fail(tg, step, "no %s named %q", role, name)
	}
	return nodes
}

// eventually retries f until it answers nil or d passes, and returns its
// last answer.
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

// notepad starts classic Notepad and waits for its window.
func (e *e2e) notepad() (uintptr, *exec.Cmd) {
	e.t.Helper()
	cmd := e.start(0, "notepad.exe")
	pid := uint32(cmd.Process.Pid)
	h := waitWindow(20*time.Second, func(h uintptr) bool {
		p, _ := windowPID(h)
		return p == pid && className(h) == "Notepad"
	})
	if h == 0 {
		e.fail(nil, "start notepad", "no Notepad window for pid %d in 20s (Server 2025 has classic Notepad; a Store Notepad would run in another process)", pid)
	}
	procSetForegroundWindow.Call(h)
	return h, cmd
}

// editorValue is Notepad's text as a read shows it.
func (e *e2e) editorValue(tg *target, step string) (Node, string) {
	e.t.Helper()
	// Notepad's editor is an Edit in older builds and a Document named
	// "Text Editor" in the one on Windows Server 2025 (a RichEdit).
	nodes, err := tg.Read(context.Background(), ReadOptions{})
	if err != nil {
		e.fail(tg, step, "read: %v", err)
	}
	var first *Node
	for i, n := range nodes {
		if n.Role != "Edit" && n.Role != "Document" {
			continue
		}
		if n.Name == "Text Editor" {
			return n, n.Value
		}
		if first == nil {
			first = &nodes[i]
		}
	}
	if first == nil {
		e.fail(tg, step, "no Edit or Document in Notepad")
	}
	return *first, first.Value
}

func crlf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// TestAppsUIASlots calls every UI Automation slot uia_windows.go uses, on
// classic Notepad, and checks each answer against another way of reading
// the same thing: a cached getter against its current twin, a BuildCache
// walker step against the plain one, a put against its get. A slot that
// is off by one calls another method, which answers wrongly here or
// crashes the test binary; either way loudly.
func TestAppsUIASlots(t *testing.T) {
	e := newE2E(t)
	hwnd, cmd := e.notepad()
	pid := uint32(cmd.Process.Pid)
	before := patternQIFailures.Load()
	w := startWorker("slots", t.Logf)
	defer w.stop()
	err := w.do(func(w *worker) error {
		s, err := w.automation()
		if err != nil {
			return fmt.Errorf("newUIA: %w", err)
		}
		check := func(slot string, ok bool, format string, args ...any) {
			if !ok {
				t.Errorf("slot %s: "+format, append([]any{slot}, args...)...)
			} else {
				t.Logf("slot %s: ok", slot)
			}
		}
		var asf, ct, tt int32
		comCall(s.auto, slotGetAutoSetFocus, uintptr(unsafe.Pointer(&asf)))
		check("IUIAutomation2 58/59 AutoSetFocus", asf == 0, "get after put(FALSE) = %d", asf)
		comCall(s.auto, slotGetConnectionTimeout, uintptr(unsafe.Pointer(&ct)))
		check("IUIAutomation2 60/61 ConnectionTimeout", ct == 2000, "get after put(2000) = %d", ct)
		comCall(s.auto, slotGetTransactionTimeout, uintptr(unsafe.Pointer(&tt)))
		check("IUIAutomation2 62/63 TransactionTimeout", tt == 5000, "get after put(5000) = %d", tt)

		var scope int32
		comCall(s.full, slotCacheGetTreeScope, uintptr(unsafe.Pointer(&scope)))
		check("CacheRequest 6/7 TreeScope", scope == treeScopeElement, "get after put(1) = %d", scope)

		var plain uintptr
		if hr := comCall(s.auto, slotElementFromHandle, hwnd, uintptr(unsafe.Pointer(&plain))); failed(hr) || plain == 0 {
			return fmt.Errorf("slot IUIAutomation 6 ElementFromHandle: hr=%#x", uint32(hr))
		}
		defer release(plain)
		root, err := s.fromHandle(hwnd, s.full)
		if err != nil {
			return fmt.Errorf("slot IUIAutomation 10 ElementFromHandleBuildCache: %w", err)
		}
		defer release(root)
		same := func(a, b uintptr) bool {
			var eq int32
			if hr := comCall(s.auto, slotCompareElements, a, b, uintptr(unsafe.Pointer(&eq))); failed(hr) {
				return false
			}
			return eq != 0
		}
		check("IUIAutomation 3 CompareElements, 6 and 10", same(plain, root), "ElementFromHandle and its BuildCache twin differ")

		var cpid int32
		comCall(root, slotElemCurrentProcessID, uintptr(unsafe.Pointer(&cpid)))
		check("Element 20 CurrentProcessId", uint32(cpid) == pid, "= %d, want %d", cpid, pid)
		cachedCT := cachedInt(root, slotElemCachedControlType)
		currentCT := cachedInt(root, slotElemCurrentControlType)
		check("Element 53/21 ControlType", cachedCT == ctWindow && currentCT == ctWindow, "cached %d current %d, want %d", cachedCT, currentCT, ctWindow)
		cname := cachedString(root, slotElemCachedName)
		nname := cachedString(root, slotElemCurrentName)
		check("Element 55/23 Name", cname == nname && strings.Contains(cname, "Notepad"), "cached %q current %q", cname, nname)
		check("Element 62 CachedClassName", cachedString(root, slotElemCachedClassName) == "Notepad", "= %q", cachedString(root, slotElemCachedClassName))
		var curHandle uintptr
		comCall(root, slotElemCurrentNativeWindow, uintptr(unsafe.Pointer(&curHandle)))
		check("Element 68/36 NativeWindowHandle", cachedHandle(root) == hwnd && curHandle == hwnd, "cached %#x current %#x, want %#x", cachedHandle(root), curHandle, hwnd)
		cfw, nfw := cachedString(root, slotElemCachedFrameworkID), cachedString(root, slotElemCurrentFrameworkID)
		check("Element 72/40 FrameworkId", cfw == "Win32" && nfw == "Win32", "cached %q current %q", cfw, nfw)
		check("Element 60/28 IsEnabled", cachedBool(root, slotElemCachedIsEnabled) && cachedBool(root, slotElemCurrentIsEnabled), "not enabled")
		check("Element 67/35 IsPassword", !cachedBool(root, slotElemCachedIsPassword) && !cachedBool(root, slotElemCurrentIsPassword), "a window is a password")
		check("Element 70/38 IsOffscreen", !cachedBool(root, slotElemCachedIsOffscreen) && !cachedBool(root, slotElemCurrentIsOffscreen), "on screen reads as offscreen")
		cr, _ := currentRect(root)
		wr, _ := windowRect(hwnd)
		fb, _ := frameBounds(hwnd)
		near := func(a, b rect) bool {
			d := func(x, y int32) bool { return x-y <= 16 && y-x <= 16 }
			return d(a.Left, b.Left) && d(a.Top, b.Top) && d(a.Right, b.Right) && d(a.Bottom, b.Bottom)
		}
		check("Element 75/43 BoundingRectangle", cachedRect(root) == cr && near(cr, wr), "cached %+v current %+v; window %+v frame %+v", cachedRect(root), cr, wr, fb)
		t.Logf("the window's element is at %+v; its window rectangle %+v, its frame %+v", cr, wr, fb)
		var v variant
		comCall(root, slotElemGetCachedPropertyValue, propName, uintptr(unsafe.Pointer(&v)))
		vname := ""
		if v.vt == vtBSTR {
			vname = bstrString(uintptr(v.val))
		}
		variantClear(&v)
		check("Element 12 GetCachedPropertyValue", vname == cname, "= %q, want %q", vname, cname)
		cur, _ := currentString(root, propName)
		check("Element 10 GetCurrentPropertyValue", cur == cname, "= %q, want %q", cur, cname)
		check("Element 12 RuntimeId (30000)", len(runtimeID(root)) > 0, "no runtime id")

		// The walker, both ways.
		var c1, c2 uintptr
		comCall(s.walker, slotWalkerGetFirstChild, root, uintptr(unsafe.Pointer(&c1)))
		c2 = s.firstChild(root, s.full)
		check("TreeWalker 4/10 FirstChild", c1 != 0 && same(c1, c2), "plain %#x cached %#x differ", c1, c2)
		var n1 uintptr
		comCall(s.walker, slotWalkerGetNextSibling, c1, uintptr(unsafe.Pointer(&n1)))
		n2 := s.nextSibling(c2, s.full)
		check("TreeWalker 6/12 NextSibling", (n1 == 0) == (n2 == 0) && (n1 == 0 || same(n1, n2)), "plain %#x cached %#x differ", n1, n2)
		var p1 uintptr
		comCall(s.walker, slotWalkerGetParent, c1, uintptr(unsafe.Pointer(&p1)))
		p2 := s.parent(c2, s.full)
		check("TreeWalker 3/9 Parent", same(p1, root) && same(p2, root), "a child's parent is not the window")
		for _, x := range []uintptr{c1, c2, n1, n2, p1, p2} {
			release(x)
		}

		// The editor: found by walking, then focus, value and text.
		var edit uintptr
		var walk func(el uintptr, depth int)
		walk = func(el uintptr, depth int) {
			if edit != 0 || depth > 8 {
				release(el)
				return
			}
			// An Edit, or the Document a RichEdit Notepad exposes.
			if ct := cachedInt(el, slotElemCachedControlType); ct == ctEdit || ct == ctDocument {
				edit = el
				return
			}
			for c := s.firstChild(el, s.full); c != 0; {
				next := s.nextSibling(c, s.full)
				walk(c, depth+1)
				c = next
				if edit != 0 {
					release(c)
					break
				}
			}
			release(el)
		}
		addRef(root)
		walk(root, 0)
		if edit == 0 {
			return errors.New("no Edit or Document in Notepad")
		}
		defer release(edit)
		if hr := comCall(edit, slotElemSetFocus); failed(hr) {
			t.Errorf("slot Element 3 SetFocus: hr=%#x", uint32(hr))
		}
		time.Sleep(300 * time.Millisecond)
		var f1 uintptr
		comCall(s.auto, slotGetFocusedElement, uintptr(unsafe.Pointer(&f1)))
		f2 := s.focused()
		check("IUIAutomation 8/12 GetFocusedElement", f1 != 0 && same(f1, edit) && same(f2, edit), "the focus is not the editor")
		release(f1)
		release(f2)
		u, err := s.updated(edit, s.full)
		check("Element 9 BuildUpdatedCache", err == nil && cachedInt(u, slotElemCachedControlType) == cachedInt(edit, slotElemCachedControlType), "err %v, control type %d against %d", err, cachedInt(u, slotElemCachedControlType), cachedInt(edit, slotElemCachedControlType))
		if u != 0 {
			check("Element 58/26 HasKeyboardFocus", cachedBool(u, slotElemCachedHasKeyboardFocus) && cachedBool(edit, slotElemCurrentHasKeyboardFocus), "the focused editor says it has no focus (cached %v, current %v)", cachedBool(u, slotElemCachedHasKeyboardFocus), cachedBool(edit, slotElemCurrentHasKeyboardFocus))
		}
		release(u)

		vp, err := pattern(edit, patValue, &iidValuePattern)
		if err != nil || vp == 0 {
			return fmt.Errorf("slot Element 16 GetCurrentPattern(Value): %v", err)
		}
		defer release(vp)
		want := "slot check 한글 😀"
		b := sysAllocString(want)
		hr := comCall(vp, slotValueSetValue, b)
		freeBSTR(b)
		check("ValuePattern 3 SetValue", !failed(hr), "hr=%#x", uint32(hr))
		var got uintptr
		comCall(vp, slotValueCurrentValue, uintptr(unsafe.Pointer(&got)))
		gv := bstrString(got)
		freeBSTR(got)
		check("ValuePattern 4 CurrentValue", gv == want, "= %q, want %q", gv, want)
		var ro int32 = -1
		comCall(vp, slotValueIsReadOnly, uintptr(unsafe.Pointer(&ro)))
		check("ValuePattern 5 CurrentIsReadOnly", ro == 0, "= %d", ro)
		text, ok, err := s.textOf(edit, 1000)
		check("TextPattern 7 DocumentRange, TextRange 12 GetText", err == nil && ok && crlf(text) == want, "= %q %v %v", text, ok, err)

		// Interfaces of the patterns the other tests act through, asked
		// for by IID where Notepad has them.
		ip, err := firstWithPattern(s, root, patInvoke, &iidInvokePattern)
		check("IID InvokePattern", err == nil && ip, "%v", err)
		ep, err := firstWithPattern(s, root, patExpandCollapse, &iidExpandCollapsePattern)
		check("IID ExpandCollapsePattern", err == nil && ep, "%v", err)
		return nil
	})
	if err != nil {
		e.fail(nil, "slots", "%v", err)
	}
	if n := patternQIFailures.Load() - before; n != 0 {
		t.Errorf("%d pattern interfaces could not be asked for by IID: an IID in uia_windows.go is wrong", n)
	}
}

// firstWithPattern reports whether some element under root has the
// pattern, asking the first that has it for the pattern's interface by
// IID (a wrong IID counts in patternQIFailures).
func firstWithPattern(s *uiaState, root uintptr, id int32, iid *windows.GUID) (bool, error) {
	addRef(root)
	queue := []uintptr{root}
	defer func() {
		for _, el := range queue {
			release(el)
		}
	}()
	for visits := 0; len(queue) > 0 && visits < 400; visits++ {
		el := queue[0]
		queue = queue[1:]
		before := patternQIFailures.Load()
		p, err := pattern(el, id, iid)
		if err == nil && p != 0 {
			release(p)
			release(el)
			if patternQIFailures.Load() != before {
				return true, fmt.Errorf("pattern %d: QueryInterface for its IID failed", id)
			}
			return true, nil
		}
		for c := s.firstChild(el, s.small); c != 0; c = s.nextSibling(c, s.small) {
			queue = append(queue, c)
		}
		release(el)
	}
	return false, fmt.Errorf("no element with pattern %d", id)
}

func rdpStroke(vk, scan uint16, up bool) rdp.Stroke { return rdp.Stroke{VK: vk, Scan: scan, Up: up} }

// TestAppsNotepad: typing Hangul and an emoji, setting a value, a click
// placed from a picture, and Save As, an owned dialog that input may
// reach, with the file read back.
func TestAppsNotepad(t *testing.T) {
	e := newE2E(t)
	hwnd, _ := e.notepad()
	tg := e.attach(hwnd)
	ctx := context.Background()
	before := patternQIFailures.Load()

	if _, v := e.editorValue(tg, "read the empty editor"); v != "" {
		e.fail(tg, "read the empty editor", "value %q", v)
	}

	text := "안녕하세요 apps e2e 😀"
	if _, err := tg.Type(ctx, Keys{Text: text}, true); err != nil {
		e.fail(tg, "type Hangul and an emoji", "%v", err)
	}
	if err := eventually(3*time.Second, func() error {
		if _, v := e.editorValue(tg, "read back the typed text"); v != text {
			return fmt.Errorf("value %q, want %q", v, text)
		}
		return nil
	}); err != nil {
		e.fail(tg, "read back the typed text", "%v", err)
	}

	edit, _ := e.editorValue(tg, "find the editor")
	set := "값 set by value ✓"
	if _, err := tg.Act(ctx, "set_value", edit.ID, set); err != nil {
		e.fail(tg, "set_value", "%v", err)
	}
	if _, v := e.editorValue(tg, "read back set_value"); v != set {
		e.fail(tg, "read back set_value", "value %q, want %q", v, set)
	}

	if _, err := tg.Type(ctx, Keys{Combo: "ctrl+end"}, true); err != nil {
		e.fail(tg, "ctrl+end", "%v", err)
	}
	if _, err := tg.Type(ctx, Keys{Text: "\nline two"}, true); err != nil {
		e.fail(tg, "type a line break", "%v", err)
	}
	want := set + "\nline two"
	if _, v := e.editorValue(tg, "read back the line break"); crlf(v) != want {
		e.fail(tg, "read back the line break", "value %q, want %q (Enter, not Shift+Enter, outside Chromium)", v, want)
	}

	pic, err := tg.Screenshot(ctx)
	if err != nil {
		e.fail(tg, "screenshot", "%v", err)
	}
	e.savePicture("notepad", pic)
	if cfg, err := png.DecodeConfig(bytes.NewReader(pic.PNG)); err != nil || cfg.Width != pic.W || cfg.Height != pic.H || pic.Scale < 1 {
		e.fail(tg, "screenshot", "PNG %+v %v, picture %dx%d scale %v", cfg, err, pic.W, pic.H, pic.Scale)
	}
	// For a run on a scaled display, where a picture of an app that is
	// not DPI aware may be drawn smaller than its window (unverified on
	// the runner, which is at 96).
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	fb, _ := frameBounds(hwnd)
	t.Logf("Notepad's window is at %d DPI; its frame is %dx%d, its picture %dx%d at scale %.3f", dpi, fb.w(), fb.h(), pic.W, pic.H, pic.Scale)

	// A click placed from the picture: after ctrl+a, a click inside the
	// editor clears the selection, so the "Z" typed next is added. A
	// click that missed would leave everything selected, and "Z" would
	// replace it.
	edit, _ = e.editorValue(tg, "find the editor for a click")
	if _, err := tg.Type(ctx, Keys{Combo: "ctrl+a"}, true); err != nil {
		e.fail(tg, "ctrl+a", "%v", err)
	}
	cx, cy := edit.Rect.X+edit.Rect.W/2, edit.Rect.Y+edit.Rect.H/2
	if _, err := tg.Pointer(ctx, Pointer{Kind: "click", X: cx, Y: cy}, true); err != nil {
		e.fail(tg, "click by picture", "at (%d, %d) in a %dx%d picture: %v", cx, cy, pic.W, pic.H, err)
	}
	if _, err := tg.Type(ctx, Keys{Text: "Z"}, true); err != nil {
		e.fail(tg, "type after the click", "%v", err)
	}
	_, v := e.editorValue(tg, "read after the click")
	if v == "Z" || !strings.Contains(v, "Z") || len([]rune(crlf(v))) != len([]rune(want))+1 {
		e.fail(tg, "read after the click", "value %q: the click at (%d, %d) did not land in the editor", v, cx, cy)
	}
	final := v

	// The window changes size: the picture's coordinates no longer mean
	// the place the model saw, and a click by them is refused.
	if wr, ok := windowRect(hwnd); ok {
		procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(wr.w()+120), uintptr(wr.h()+40), swpNoMove|swpNoZOrder|swpNoActivate)
		time.Sleep(300 * time.Millisecond)
		_, err := tg.Pointer(ctx, Pointer{Kind: "click", X: cx, Y: cy}, true)
		if !errors.Is(err, ErrStale) || !strings.Contains(err.Error(), "changed size") {
			e.fail(tg, "a click by an old picture's coordinates", "got %v, want stale: the window changed size", err)
		}
		if _, v := e.editorValue(tg, "read after the refused click"); v != final {
			e.fail(tg, "a click by an old picture's coordinates", "the editor changed: %q, was %q", v, final)
		}
	}

	// Save As: Notepad's own dialog, owned by it, so input reaches it.
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if _, err := tg.Type(ctx, Keys{Combo: "ctrl+s"}, true); err != nil {
		e.fail(tg, "ctrl+s", "%v", err)
	}
	dlg := waitWindow(15*time.Second, func(h uintptr) bool {
		return className(h) == "#32770" && ancestor(h, gaRootOwner) == hwnd
	})
	if dlg == 0 {
		e.fail(tg, "the Save As dialog", "no dialog owned by Notepad in 15s")
	}
	time.Sleep(500 * time.Millisecond)
	if _, err := tg.Type(ctx, Keys{Text: path}, true); err != nil {
		e.fail(tg, "type the file name into Save As", "%v", err)
	}
	if _, err := tg.Type(ctx, Keys{Combo: "enter"}, true); err != nil {
		e.fail(tg, "enter in Save As", "%v", err)
	}
	var saved []byte
	if err := eventually(15*time.Second, func() error {
		b, err := os.ReadFile(path)
		if err != nil || len(b) == 0 {
			return fmt.Errorf("not saved: %v", err)
		}
		saved = b
		return nil
	}); err != nil {
		e.fail(tg, "the saved file", "%s: %v", path, err)
	}
	got := strings.TrimPrefix(string(saved), "\ufeff")
	if crlf(got) != crlf(final) {
		e.fail(tg, "the saved file", "%s holds %q, the editor %q", path, got, final)
	}
	if err := eventually(5*time.Second, func() error {
		w, err := tg.Info(ctx)
		if err != nil {
			return err
		}
		if !strings.Contains(w.Title, "note") {
			return fmt.Errorf("title %q", w.Title)
		}
		return nil
	}); err != nil {
		e.fail(tg, "the title after saving", "%v", err)
	}

	// A minimized window is not focused: focusing would restore it.
	edit, _ = e.editorValue(tg, "find the editor to focus")
	procShowWindow.Call(hwnd, swMinimize)
	time.Sleep(500 * time.Millisecond)
	_, err = tg.Act(ctx, "focus", edit.ID, "")
	stillMinimized := isIconic(hwnd)
	procShowWindow.Call(hwnd, swRestore)
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "minimized") || !stillMinimized {
		e.fail(tg, "focus a minimized window", "got %v (minimized after: %v), want refused as minimized", err, stillMinimized)
	}
	if n := patternQIFailures.Load() - before; n != 0 {
		t.Errorf("%d pattern interfaces could not be asked for by IID", n)
	}
}

// TestAppsInputRules: the rules that keep the model's input out of the
// person's way, each tried: the raw input sink sees injected input as
// not the person's; a window over the app takes no click; the app not in
// front refuses input unless the front may be taken; the person's input
// in the app, or anywhere a moment ago, refuses; the person's input
// during an action stops it; a held modifier refuses.
func TestAppsInputRules(t *testing.T) {
	e := newE2E(t)
	hwnd, _ := e.notepad()
	tg := e.attach(hwnd)
	ctx := context.Background()

	injected, physical := theSink.injected.Load(), theSink.physical.Load()
	if _, err := tg.Type(ctx, Keys{Text: "a"}, true); err != nil {
		e.fail(tg, "type a", "%v", err)
	}
	unicode := theSink.injected.Load() - injected
	// A key by its virtual key code as well as one by its character
	// (VK_PACKET), in case raw input reports only the first.
	if _, err := tg.Type(ctx, Keys{Combo: "end"}, true); err != nil {
		e.fail(tg, "press End", "%v", err)
	}
	time.Sleep(300 * time.Millisecond)
	t.Logf("the input sink saw %d injected events for a typed character, %d in all", unicode, theSink.injected.Load()-injected)
	if theSink.injected.Load() <= injected {
		e.fail(tg, "the input sink", "it saw none of the injected keys (injected %d before, %d after): raw input does not reach its message-only window", injected, theSink.injected.Load())
	}
	if p := theSink.physical.Load(); p != physical {
		t.Logf("the sink counted %d events with a device on an unattended runner", p-physical)
	}
	if !theSink.lastPhysical().IsZero() {
		t.Logf("the sink saw input with a device at %v", theSink.lastPhysical())
		resetSink()
	}

	// A window over the app, not taking the front.
	fb, _ := frameBounds(hwnd)
	log := filepath.Join(t.TempDir(), "cover.log")
	cx, cy := int(fb.Left)+fb.w()/2, int(fb.Top)+fb.h()/2
	e.start(createNoWindow, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", scriptPath("cover.ps1"),
		"-Log", log, "-X", fmt.Sprint(cx-150), "-Y", fmt.Sprint(cy-75), "-W", "300", "-H", "150")
	if err := eventually(30*time.Second, func() error {
		b, _ := os.ReadFile(log)
		if !strings.Contains(string(b), "READY") {
			return errors.New("not ready")
		}
		return nil
	}); err != nil {
		e.fail(tg, "the covering window", "it did not start in 30s")
	}
	cover := waitWindow(5*time.Second, func(h uintptr) bool { return windowText(h) == "apps-e2e-cover" })
	procSetForegroundWindow.Call(hwnd)
	time.Sleep(300 * time.Millisecond)
	// A read first: coordinates are a picture's or a read's, and mean
	// nothing before one.
	if _, err := tg.Read(ctx, ReadOptions{}); err != nil {
		e.fail(tg, "read before a click", "%v", err)
	}
	f := tg.frame()
	px, py := f.ToPicture(cx, cy)
	_, err := tg.Pointer(ctx, Pointer{Kind: "click", X: px, Y: py}, false)
	if !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "is over") {
		e.fail(tg, "a click on a covered point", "got %v, want a refusal saying another window is over it", err)
	}
	// The covering window is another program's: the model is not told
	// which.
	if strings.Contains(strings.ToLower(err.Error()), "powershell") || strings.Contains(err.Error(), "WindowsForms") {
		e.fail(tg, "a click on a covered point", "the refusal names the other program: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if b, _ := os.ReadFile(log); strings.Contains(string(b), "MOUSE") {
		e.fail(tg, "a click on a covered point", "the covering window got a click:\n%s", b)
	}

	// Something else in front: refused unless the front may be taken.
	if cover != 0 {
		procSetForegroundWindow.Call(cover)
		time.Sleep(300 * time.Millisecond)
		if _, err := tg.Type(ctx, Keys{Text: "b"}, false); !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "front") {
			e.fail(tg, "type with another window in front", "got %v, want 'bring it to the front'", err)
		}
		theSink.note(time.Now(), cover)
		if _, err := tg.Type(ctx, Keys{Text: "b"}, true); !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "wait") {
			e.fail(tg, "take the front while the person is busy", "got %v, want 'or wait'", err)
		}
		resetSink()
		if _, err := tg.Type(ctx, Keys{Text: "b"}, true); err != nil {
			e.fail(tg, "take the front", "%v", err)
		}
		t.Logf("after the action the front is %s (the cover was in front before)", describeWindow(foreground()))
		if b, _ := os.ReadFile(log); strings.Contains(string(b), "CHAR") || strings.Contains(string(b), "KEYDOWN") {
			e.fail(tg, "take the front", "the covering window got keys:\n%s", b)
		}
		procPostMessageW.Call(cover, wmClose, 0, 0)
	} else {
		t.Log("the covering window was not found by title; its front cases are skipped")
	}
	procSetForegroundWindow.Call(hwnd)
	time.Sleep(300 * time.Millisecond)

	// The person working in the app.
	theSink.note(time.Now(), hwnd)
	if _, err := tg.Type(ctx, Keys{Text: "c"}, true); !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "working in") {
		e.fail(tg, "type while the person works in the app", "got %v", err)
	}
	if _, err := tg.Act(ctx, "focus", "e1", ""); !errors.Is(err, ErrBusy) {
		e.fail(tg, "act while the person works in the app", "got %v", err)
	}
	if at, ok := e.b.Presence().LastInputIn[uint64(hwnd)]; !ok || time.Since(at) > 5*time.Second {
		e.fail(tg, "presence", "no recent input in the app: %+v", e.b.Presence())
	}
	resetSink()

	// The person's input during a long action stops it.
	long := strings.Repeat("long text ", 150)
	done := make(chan error, 1)
	go func() {
		_, err := tg.Type(ctx, Keys{Text: long}, true)
		done <- err
	}()
	// The person types on and on, from a moment after the action began.
	time.Sleep(300 * time.Millisecond)
	var typedErr error
	for waiting := true; waiting; {
		select {
		case typedErr = <-done:
			waiting = false
		case <-time.After(50 * time.Millisecond):
			theSink.note(time.Now(), hwnd)
		}
	}
	if err := typedErr; !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "stopped") {
		e.fail(tg, "the person's input during typing", "got %v, want 'stopped: you used the keyboard or mouse'", err)
	} else {
		t.Logf("stopped as wanted: %v", err)
	}
	resetSink()

	// A held modifier.
	shift := []inputRec{keyRec(rdpStroke(0x10, 0x2A, false))}
	if err := sendInputs(shift); err != nil {
		t.Fatal(err)
	}
	_, err = tg.Type(ctx, Keys{Text: "d"}, true)
	_ = sendInputs([]inputRec{keyRec(rdpStroke(0x10, 0x2A, true))})
	if !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "held down") {
		e.fail(tg, "type with Shift held", "got %v", err)
	}
	resetSink()

	// A held mouse button: the person mid-drag. Pressed over Notepad's
	// own editor, so the press itself only places the caret.
	fb, _ = frameBounds(hwnd)
	setCursorPos(int(fb.Left)+fb.w()/2, int(fb.Top)+fb.h()/2)
	if err := sendInputs([]inputRec{mouseRec(mouseeventfLeftDown, 0)}); err != nil {
		t.Fatal(err)
	}
	_, err = tg.Type(ctx, Keys{Text: "d"}, true)
	_ = sendInputs([]inputRec{mouseRec(mouseeventfLeftUp, 0)})
	if !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "mouse button") {
		e.fail(tg, "type with the left button held", "got %v", err)
	}
	resetSink()

	// The watchdog gives up on a worker while it types: the job sends
	// nothing more, and the model is told the input already went in.
	// (Review round 1: an abandoned job typed on, outside the lock.)
	w, err := callTarget(tg, ctx, func(_ *uiaState, w *worker) (*worker, error) { return w, nil })
	if err != nil {
		e.fail(tg, "the connection's worker", "%v", err)
	}
	_, before := e.editorValue(tg, "read before the abandoned typing")
	// A second connection to the window reads it while the first types.
	watch := e.attach(hwnd)
	abandoned := make(chan error, 1)
	const words = 500
	go func() {
		_, err := tg.Type(ctx, Keys{Text: strings.Repeat("abandoned ", words)}, true)
		abandoned <- err
	}()
	// Given up on while the text is still going in: once the first of it
	// is in Notepad, read through the second connection. Not timed (250
	// ms once passed with no chunk sent yet), and not counted: the raw
	// input sink sees no event for a character typed as Unicode
	// (VK_PACKET), so its count does not move while text is typed.
	if err := eventually(10*time.Second, func() error {
		if _, v := e.editorValue(watch, "read while the text goes in"); strings.Count(v, "abandoned") <= strings.Count(before, "abandoned") {
			return errors.New("none of the text is in Notepad yet")
		}
		return nil
	}); err != nil {
		e.fail(tg, "typing on an abandoned worker", "%v", err)
	}
	w.dead.Store(true)
	watch.Close()
	err = <-abandoned
	if !errors.Is(err, ErrNotResponding) || !strings.Contains(err.Error(), "already sent") {
		e.fail(tg, "typing on an abandoned worker", "got %v, want not responding with the input already sent", err)
	}
	t.Logf("abandoned as wanted: %v", err)
	// What was sent before the worker was given up on is still in
	// Notepad's input queue for a moment: wait for the text to settle,
	// then check it holds no more than the chunks the error says went in,
	// and that nothing more comes.
	var sent, steps int
	if _, scanErr := fmt.Sscanf(err.Error()[strings.Index(err.Error(), "already sent (")+len("already sent ("):], "%d of %d steps", &sent, &steps); scanErr != nil {
		e.fail(tg, "typing on an abandoned worker", "no step count in %q: %v", err, scanErr)
	}
	var after string
	for deadline, last := time.Now().Add(5*time.Second), "\x00"; time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		_, after = e.editorValue(tg, "read after the abandoned typing")
		if after == last {
			break
		}
		last = after
	}
	time.Sleep(time.Second)
	_, later := e.editorValue(tg, "read a second after the abandoned typing")
	typed := strings.Count(after, "abandoned") - strings.Count(before, "abandoned")
	// A chunk is at most 32 UTF-16 units, and a word is ten of them.
	most := (sent*32)/len("abandoned ") + 1
	if typed == 0 || typed > most || sent >= steps || later != after {
		e.fail(tg, "typing on an abandoned worker", "%d words typed for %d of %d chunks sent (at most %d), and %d more a second later: the job went on", typed, sent, steps, most, strings.Count(later, "abandoned")-strings.Count(after, "abandoned"))
	}

	// A UI Automation call that hangs past the watchdog, here the plan:
	// the job holds no input lock meanwhile, so input to other apps goes
	// on, and when it wakes it neither takes the front nor types.
	// (Review round 2: the lock was taken before the plan, so a job given
	// up on there held it, and once awake it brought its window forward.)
	other, _ := e.notepad()
	if err := eventually(5*time.Second, func() error {
		if ancestor(foreground(), gaRootOwner) != other {
			return errors.New("the second Notepad is not in front")
		}
		return nil
	}); err != nil {
		e.fail(nil, "the second Notepad", "%v", err)
	}
	_, before = e.editorValue(tg, "read before the hung plan")
	woke := make(chan struct{})
	_, err = tg.inject(ctx, true, func(*uiaState, *worker, Frame) ([]chunk, error) {
		defer close(woke)
		time.Sleep(watchdogAfter + 2*time.Second)
		strokes, err := textChunks("hungplan", false)
		if err != nil {
			return nil, err
		}
		return []chunk{{recs: keyRecs(strokes[0]), keys: true}}, nil
	})
	if !errors.Is(err, ErrNotResponding) {
		e.fail(tg, "the hung plan", "got %v, want not responding", err)
	}
	select {
	case tg.b.inputLock <- struct{}{}:
		<-tg.b.inputLock
	default:
		e.fail(tg, "the hung plan", "the input lock is held by the job the watchdog gave up on")
	}
	second := e.attach(other)
	if _, err := second.Type(ctx, Keys{Text: "meanwhile"}, true); err != nil {
		e.fail(second, "type into another app while the plan hangs", "%v", err)
	}
	<-woke
	time.Sleep(2 * time.Second)
	if fg := foreground(); ancestor(fg, gaRootOwner) == hwnd {
		e.fail(tg, "the hung plan", "the job given up on brought its window to the front")
	}
	if _, after := e.editorValue(tg, "read after the hung plan"); strings.Count(after, "hungplan") != strings.Count(before, "hungplan") {
		e.fail(tg, "the hung plan", "the job given up on typed: %q", after)
	}
	second.Close()

	// The person works in the window while the plan is made: the action
	// is refused before it sends. Stood in for by the sink's own record
	// of input in the window. (Review round 3: the checks before each
	// chunk see only input after the lock is taken, which is after the
	// plan.)
	procSetForegroundWindow.Call(hwnd)
	if err := eventually(5*time.Second, func() error {
		if ancestor(foreground(), gaRootOwner) != hwnd {
			return errors.New("Notepad is not in front")
		}
		return nil
	}); err != nil {
		e.fail(tg, "Notepad in front again", "%v", err)
	}
	_, before = e.editorValue(tg, "read before the person works in the window")
	_, err = tg.inject(ctx, true, func(*uiaState, *worker, Frame) ([]chunk, error) {
		theSink.note(time.Now(), hwnd)
		strokes, err := textChunks("workedin", false)
		if err != nil {
			return nil, err
		}
		return []chunk{{recs: keyRecs(strokes[0]), keys: true}}, nil
	})
	resetSink()
	if !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "working in") {
		e.fail(tg, "the person works in the window during the plan", "got %v, want busy: you are working in it", err)
	}
	if _, after := e.editorValue(tg, "read after the person worked in the window"); strings.Count(after, "workedin") != strings.Count(before, "workedin") {
		e.fail(tg, "the person works in the window during the plan", "the input went in: %q", after)
	}

	// Closing does not wait for a call in flight, and the call ends soon
	// after. (Review round 1: Close blocked behind a ten-second wait.)
	waited := make(chan error, 1)
	go func() {
		_, err := tg.Wait(ctx, 10*time.Second)
		waited <- err
	}()
	time.Sleep(500 * time.Millisecond)
	start := time.Now()
	tg.Close()
	if took := time.Since(start); took > 200*time.Millisecond {
		e.fail(nil, "close during a wait", "Close took %v", took)
	}
	select {
	case err := <-waited:
		if !errors.Is(err, ErrGone) {
			e.fail(nil, "close during a wait", "the wait ended with %v, want the app gone", err)
		}
		t.Logf("the wait ended %v after the close: %v", time.Since(start).Round(time.Millisecond), err)
	case <-time.After(3 * time.Second):
		e.fail(nil, "close during a wait", "the wait did not end within 3s of the close")
	}
}

// TestAppsExplorer: File Explorer on a folder the test made: items read,
// one selected and opened, the window's location checked through the
// shell, and an id from before the move read as gone.
func TestAppsExplorer(t *testing.T) {
	e := newE2E(t)
	ctx := context.Background()
	base := fmt.Sprintf("apps-e2e-%d", time.Now().UnixNano()%1e9)
	dir := filepath.Join(os.TempDir(), base)
	inner := filepath.Join(dir, "inner-folder")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for _, f := range []string{filepath.Join(dir, "alpha-note"), filepath.Join(inner, "beta-note")} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := exec.Command("explorer.exe", dir).Start(); err != nil {
		t.Fatal(err)
	}
	var hwnd uintptr
	if err := eventually(30*time.Second, func() error {
		ws, err := e.b.Windows(ctx)
		if err != nil {
			return err
		}
		for _, w := range ws {
			if strings.EqualFold(w.Exe, "explorer.exe") && strings.Contains(w.Title, base) {
				if w.Warn == "" || w.Refused != "" {
					return fmt.Errorf("explorer.exe: warn %q refused %q", w.Warn, w.Refused)
				}
				hwnd = uintptr(w.Handle)
				return nil
			}
		}
		return errors.New("no File Explorer window titled " + base)
	}); err != nil {
		e.fail(nil, "open File Explorer", "%v", err)
	}
	t.Cleanup(func() { procPostMessageW.Call(hwnd, wmClose, 0, 0) })
	tg := e.attach(hwnd)
	before := patternQIFailures.Load()

	var folder Node
	if err := eventually(10*time.Second, func() error {
		nodes, err := tg.Find(ctx, "ListItem", "inner-folder")
		if err != nil || len(nodes) == 0 {
			return fmt.Errorf("no item inner-folder: %v", err)
		}
		folder = nodes[0]
		return nil
	}); err != nil {
		e.fail(tg, "read the items", "%v", err)
	}
	e.find(tg, "read the items", "ListItem", "alpha-note")

	if _, err := tg.Act(ctx, "select", folder.ID, ""); err != nil {
		e.fail(tg, "select the folder", "%v", err)
	}
	// Selecting through UI Automation leaves the keyboard where it was;
	// the item takes it, so Enter opens it.
	if _, err := tg.Act(ctx, "focus", folder.ID, ""); err != nil {
		e.fail(tg, "focus the folder", "%v", err)
	}
	if _, err := tg.Type(ctx, Keys{Combo: "enter"}, true); err != nil {
		e.fail(tg, "open the folder", "%v", err)
	}
	// Where the window is, as the shell says. An elevated process sees
	// no shell windows through Shell.Application when UAC separates it
	// from the shell; then the window's title says it.
	if err := eventually(10*time.Second, func() error {
		out, err := exec.Command("powershell.exe", "-NoProfile", "-Command",
			"(New-Object -ComObject Shell.Application).Windows() | ForEach-Object { $_.LocationURL }").Output()
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(out)) == "" {
			w, err := tg.Info(ctx)
			if err != nil {
				return err
			}
			if !strings.Contains(w.Title, "inner-folder") {
				return fmt.Errorf("Shell.Application lists no windows, and the title is %q", w.Title)
			}
			t.Logf("Shell.Application lists no windows to this process; the title says %q", w.Title)
			return nil
		}
		if !strings.Contains(string(out), base+"/inner-folder") {
			return fmt.Errorf("the shell's windows are at:\n%s", out)
		}
		t.Logf("the shell's windows are at:\n%s", out)
		return nil
	}); err != nil {
		e.fail(tg, "the shell's location", "%v", err)
	}
	if err := eventually(10*time.Second, func() error {
		nodes, err := tg.Find(ctx, "ListItem", "beta-note")
		if err != nil || len(nodes) == 0 {
			return fmt.Errorf("no item beta-note: %v", err)
		}
		return nil
	}); err != nil {
		e.fail(tg, "read the folder opened", "%v", err)
	}
	if _, err := tg.Act(ctx, "select", folder.ID, ""); !errors.Is(err, ErrStale) {
		e.fail(tg, "an id from the folder before", "got %v, want %v", err, ErrStale)
	}
	if n := patternQIFailures.Load() - before; n != 0 {
		t.Errorf("%d pattern interfaces could not be asked for by IID", n)
	}
}

// chatServer is the page Edge is driven on, recording what it posts.
type chatServer struct {
	mu      sync.Mutex
	posts   []string
	toggles []string
	gets    map[string]int
}

func (c *chatServer) handler(listener string) http.Handler {
	page, err := os.ReadFile(scriptPath("chat.html"))
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /chat", func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.gets[listener]++
		c.mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	record := func(to *[]string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			c.mu.Lock()
			*to = append(*to, string(b))
			c.mu.Unlock()
		}
	}
	mux.HandleFunc("POST /post", record(&c.posts))
	mux.HandleFunc("POST /toggle", record(&c.toggles))
	return mux
}

func (c *chatServer) snapshot() (posts, toggles []string, gets map[string]int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	g := map[string]int{}
	for k, v := range c.gets {
		g[k] = v
	}
	return append([]string(nil), c.posts...), append([]string(nil), c.toggles...), g
}

// lanAddress is an address of this machine that is not loopback: a page
// there is allowed, where 127.0.0.1 is localcode's own.
func lanAddress() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip := n.IP.To4(); ip != nil && !ip.IsLinkLocalUnicast() && !ip.IsLoopback() {
					return ip.String(), nil
				}
			}
		}
	}
	return "", errors.New("no non-loopback IPv4 address")
}

func edgePath() string {
	for _, p := range []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	p, _ := exec.LookPath("msedge.exe")
	return p
}

// TestAppsEdge: a web page in Edge, focused, typed into (a line break as
// Shift+Enter, so nothing sends early), sent with invoke, its list read
// and its text read through the document's Text pattern, a checkbox
// toggled, a click placed from a picture, and the address check: once
// the tab moves to 127.0.0.1, where localcode's own page would be, every
// call refuses.
func TestAppsEdge(t *testing.T) {
	e := newE2E(t)
	ctx := context.Background()
	edge := edgePath()
	if edge == "" {
		t.Fatal("step find Edge: msedge.exe is not installed")
	}
	ip, err := lanAddress()
	if err != nil {
		t.Fatalf("step the page's address: %v", err)
	}
	port := os.Getenv("LOCALCODE_APPS_E2E_PORT")
	if port == "" {
		port = "0"
	}
	chat := &chatServer{gets: map[string]int{}}
	lan, err := net.Listen("tcp", net.JoinHostPort(ip, port))
	if err != nil {
		t.Fatalf("step listen on %s: %v", ip, err)
	}
	loop, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(lan, chat.handler("lan"))
	go http.Serve(loop, chat.handler("loopback"))
	t.Cleanup(func() { lan.Close(); loop.Close() })
	pageURL := "http://" + lan.Addr().String() + "/chat"
	loopURL := loop.Addr().String() + "/chat"

	profile := browsertest.ProfileDir(t)
	cmd := exec.Command(edge, "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check",
		"--disable-sync", "--new-window", "--window-position=40,40", "--window-size=1100,860", pageURL)
	if err := cmd.Start(); err != nil {
		t.Fatalf("step start Edge: %v", err)
	}
	t.Cleanup(func() { closeEdge(t, profile, cmd) })

	var hwnd uintptr
	start := time.Now()
	if err := eventually(90*time.Second, func() error {
		ws, err := e.b.Windows(ctx)
		if err != nil {
			return err
		}
		for _, w := range ws {
			if strings.EqualFold(w.Exe, "msedge.exe") && strings.Contains(w.Title, "Apps E2E Chat") {
				if !w.Browser || w.Warn == "" {
					return fmt.Errorf("Edge is listed without its browser warning: %+v", w)
				}
				hwnd = uintptr(w.Handle)
				return nil
			}
		}
		return errors.New("no Edge window on the chat page")
	}); err != nil {
		e.fail(nil, "Edge's window", "%v (after %v)", err, time.Since(start).Round(time.Second))
	}
	t.Logf("Edge's window came after %v", time.Since(start).Round(time.Second))
	tg := e.attach(hwnd)
	before := patternQIFailures.Load()

	if u, err := tg.Addresses(ctx); err != nil || len(u) == 0 || !strings.HasPrefix(u[0], pageURL) {
		e.fail(tg, "the page's address", "Addresses() = %q, %v; want %s first", u, err, pageURL)
	}
	// A page this computer serves is refused on any of its addresses,
	// not only on loopback.
	if _, err := tg.Read(ctx, ReadOptions{}); !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "this computer") {
		e.fail(nil, "a page on this computer's own address", "Read() = %v, want refused", err)
	}
	// The one address the test's page may be on, from here on.
	allowAddressForTest.Store(&ip)
	t.Cleanup(func() { allowAddressForTest.Store(nil) })

	var composer, send Node
	if err := eventually(30*time.Second, func() error {
		c, err := tg.Find(ctx, "Edit", "Message")
		if err != nil || len(c) == 0 {
			return fmt.Errorf("no composer: %v", err)
		}
		s, err := tg.Find(ctx, "Button", "Send")
		if err != nil || len(s) == 0 {
			return fmt.Errorf("no Send button: %v", err)
		}
		composer, send = c[0], s[0]
		return nil
	}); err != nil {
		e.fail(tg, "read the page", "%v", err)
	}

	if _, err := tg.Act(ctx, "focus", composer.ID, ""); err != nil {
		e.fail(tg, "focus the composer", "%v", err)
	}
	msg := "hello from apps e2e\nsecond line"
	if _, err := tg.Type(ctx, Keys{Text: msg}, true); err != nil {
		e.fail(tg, "type into the composer", "%v", err)
	}
	time.Sleep(500 * time.Millisecond)
	if posts, _, _ := chat.snapshot(); len(posts) != 0 {
		e.fail(tg, "type a line break in Chromium", "the page sent %q: the line break went as Enter", posts)
	}
	if _, err := tg.Act(ctx, "invoke", send.ID, ""); err != nil {
		e.fail(tg, "invoke Send", "%v", err)
	}
	if err := eventually(10*time.Second, func() error {
		posts, _, _ := chat.snapshot()
		if len(posts) != 1 || posts[0] != msg {
			return fmt.Errorf("the server has %q, want [%q]", posts, msg)
		}
		return nil
	}); err != nil {
		e.fail(tg, "the post reached the server", "%v", err)
	}

	e.find(tg, "read the list", "ListItem", "hello from apps e2e")
	list := e.find(tg, "read the list", "List", "Messages")[0]
	text, err := tg.Text(ctx, list.ID)
	if err != nil || !strings.Contains(text, "hello from apps e2e") {
		e.fail(tg, "the list's text", "Text() = %q, %v", text, err)
	}

	box := e.find(tg, "find the checkbox", "CheckBox", "Urgent")[0]
	if _, err := tg.Act(ctx, "toggle", box.ID, ""); err != nil {
		e.fail(tg, "toggle the checkbox", "%v", err)
	}
	if err := eventually(10*time.Second, func() error {
		if _, toggles, _ := chat.snapshot(); len(toggles) != 1 || toggles[0] != "on" {
			return fmt.Errorf("toggles %q", toggles)
		}
		return nil
	}); err != nil {
		e.fail(tg, "the toggle reached the server", "%v", err)
	}
	if sel, err := tg.Find(ctx, "ComboBox", "Priority"); err == nil && len(sel) > 0 {
		if _, err := tg.Act(ctx, "expand", sel[0].ID, ""); err != nil {
			t.Logf("expand the select: %v", err)
		}
		time.Sleep(300 * time.Millisecond)
		if _, err := tg.Act(ctx, "collapse", sel[0].ID, ""); err != nil {
			t.Logf("collapse the select: %v", err)
		}
	} else {
		t.Logf("no select found: %v", err)
	}

	// A click placed from a picture: the Send button's rectangle, read
	// in the picture's space, clicked at its centre.
	if _, err := tg.Act(ctx, "focus", composer.ID, ""); err != nil {
		e.fail(tg, "focus the composer again", "%v", err)
	}
	if _, err := tg.Type(ctx, Keys{Text: "clicked"}, true); err != nil {
		e.fail(tg, "type before the click", "%v", err)
	}
	pic, err := tg.Screenshot(ctx)
	if err != nil {
		e.fail(tg, "screenshot of the page", "%v", err)
	}
	e.savePicture("edge", pic)
	send = e.find(tg, "find Send for a click", "Button", "Send")[0]
	cx, cy := send.Rect.X+send.Rect.W/2, send.Rect.Y+send.Rect.H/2
	if _, err := tg.Pointer(ctx, Pointer{Kind: "click", X: cx, Y: cy}, true); err != nil {
		e.fail(tg, "click Send by picture", "at (%d, %d): %v", cx, cy, err)
	}
	if err := eventually(10*time.Second, func() error {
		if posts, _, _ := chat.snapshot(); len(posts) != 2 || posts[1] != "clicked" {
			return fmt.Errorf("posts %q", posts)
		}
		return nil
	}); err != nil {
		e.fail(tg, "the click reached the page", "the click at (%d, %d) in a %dx%d picture: %v", cx, cy, pic.W, pic.H, err)
	}

	// A button 100 unnamed groups down: a read collapses the groups, so
	// it gives the button an id at a small depth, and that id acts,
	// though the walk up from it to a window handle is longer than a
	// read's depth. (Review round 2: the walk up stopped at 64 steps and
	// called the button no longer in this window.)
	nodes, err := tg.Read(ctx, ReadOptions{MaxNodes: maxReadNodes})
	if err != nil {
		e.fail(tg, "read the deep button", "%v", err)
	}
	var deep Node
	for _, n := range nodes {
		if n.Role == "Button" && n.Name == "Deep" {
			deep = n
		}
	}
	if deep.ID == "" {
		e.fail(tg, "read the deep button", "no Button \"Deep\" in:\n%s", dumpNodes(nodes))
	}
	if _, err := tg.Act(ctx, "invoke", deep.ID, ""); err != nil {
		e.fail(tg, "invoke the deep button", "%s at depth %d: %v", deep.ID, deep.Depth, err)
	}
	if err := eventually(10*time.Second, func() error {
		if _, toggles, _ := chat.snapshot(); len(toggles) == 0 || toggles[len(toggles)-1] != "deep" {
			return fmt.Errorf("toggles %q", toggles)
		}
		return nil
	}); err != nil {
		e.fail(tg, "the deep button reached the page", "%v", err)
	}

	// A call stopped while it walks the window (a hold, a disconnect, a
	// turn cancelled) stops at the walk's next step, not when the walk
	// is done: the search for documents, the walk up from an element,
	// and a read's walk down. (Review round 2: only a closed connection
	// stopped them.)
	cctx, cancel := context.WithCancel(ctx)
	visits, err := callTarget(tg, cctx, func(s *uiaState, w *worker) (int, error) {
		root, err := tg.readRoot(s, w, s.full)
		if err != nil {
			return 0, err
		}
		cancel()
		if _, err := tg.searchDocuments(s, w); !errors.Is(err, context.Canceled) {
			release(root)
			return 0, fmt.Errorf("the document search: %v, want cancelled", err)
		}
		el, _, err := tg.resolve(s, w, deep.ID, s.small)
		if err == nil {
			release(el)
		}
		if !errors.Is(err, context.Canceled) {
			release(root)
			return 0, fmt.Errorf("the walk up from %s: %v, want cancelled", deep.ID, err)
		}
		k := &walk{t: tg, s: s, w: w, f: tg.frame(), max: maxReadNodes, budget: readVisitBudget, values: true}
		k.visit(root, 0, "")
		return k.visits, nil
	})
	cancel()
	if err != nil || visits != 1 {
		e.fail(tg, "a call stopped while it walks", "%v; the read's walk visited %d elements after the stop, want 1", err, visits)
	}

	// A step the app does not answer ends every step after it: the
	// documents found before it are not taken for the window's. Stood in
	// for by the count of timed-out steps, which is what a timeout sets.
	// (Review round 3: a timed-out search gave the pages found so far,
	// and an address check over them passed.)
	_, err = callTarget(tg, ctx, func(s *uiaState, w *worker) (struct{}, error) {
		s.timeouts = 1
		_, err := tg.searchDocuments(s, w)
		s.timeouts = 0
		return struct{}{}, err
	})
	if !errors.Is(err, ErrNotResponding) {
		e.fail(tg, "a document search that timed out", "got %v, want not responding", err)
	}

	// Every page the window shows, as the address check sees them: a
	// split view, a side panel or docked developer tools would each be
	// one more.
	urls, err := callTarget(tg, ctx, func(s *uiaState, w *worker) ([]string, error) { return tg.pageURLs(s, w) })
	if err != nil {
		e.fail(tg, "the window's pages", "%v", err)
	}
	t.Logf("the window shows %d page(s): %q", len(urls), urls)

	// Another app has the focus and is typed into: what Edge's actions
	// report never includes it. (Review round 1: a Chromium target's
	// report read the focused element, and its text, of any app.)
	np, _ := e.notepad()
	note := e.attach(np)
	if _, err := note.Type(ctx, Keys{Text: "private words"}, true); err != nil {
		e.fail(note, "type into the other app", "%v", err)
	}
	fp, err := callTarget(tg, ctx, func(s *uiaState, w *worker) (fingerprint, error) { return tg.fingerprint(ctx, s, w), nil })
	if err != nil || fp.focus != "" {
		e.fail(tg, "the focus in another app", "Edge's report sees the focus %q (%v)", fp.focus, err)
	}
	waitedCh := make(chan Change, 1)
	go func() {
		ch, err := tg.Wait(ctx, 3*time.Second)
		if err != nil {
			t.Logf("Edge's wait: %v", err)
		}
		waitedCh <- ch
	}()
	time.Sleep(500 * time.Millisecond)
	if _, err := note.Type(ctx, Keys{Text: " and more"}, true); err != nil {
		e.fail(note, "type into the other app during Edge's wait", "%v", err)
	}
	if ch := <-waitedCh; ch.Changed || ch.Focus != "" {
		e.fail(tg, "a wait while another app is typed into", "Edge's wait reports %+v", ch)
	}

	// A line break typed into Notepad while Edge, a Chromium app, has
	// the focus: it goes as Notepad's Enter, decided from Notepad's own
	// windows and not from where the focus was. (Review round 1: the
	// person's focus decided it.)
	procSetForegroundWindow.Call(hwnd)
	if _, err := tg.Act(ctx, "focus", composer.ID, ""); err != nil {
		e.fail(tg, "focus Edge's composer", "%v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := note.Type(ctx, Keys{Text: "\nline after"}, true); err != nil {
		e.fail(note, "type a line break into Notepad from Edge's focus", "%v", err)
	}
	if _, v := e.editorValue(note, "read Notepad's line break"); !strings.HasSuffix(crlf(v), "and more\nline after") || strings.Contains(v, "\v") {
		e.fail(note, "read Notepad's line break", "value %q, want a plain line break before \"line after\"", v)
	}

	// An id that names an element of another window is refused, and
	// forgotten. Edge's own ids never come to name Notepad's elements
	// by themselves; a tab dragged out into a window of its own is how
	// one would, and this stands in for it. (Review round 1: an id
	// followed its element into an unconnected window.)
	foreign, err := callTarget(tg, ctx, func(s *uiaState, w *worker) (string, error) {
		el, err := s.fromHandle(np, s.full)
		if err != nil {
			return "", err
		}
		p := readCached(el, true)
		return s.ids.name(runtimeKey(p.rid), p.name, p.ct, el), nil
	})
	if err != nil || foreign == "" {
		e.fail(tg, "name an element of another window", "%q %v", foreign, err)
	}
	if _, err := tg.Act(ctx, "focus", foreign, ""); !errors.Is(err, ErrStale) || !strings.Contains(err.Error(), "no longer in this window") {
		e.fail(tg, "act on another window's element", "got %v, want stale: no longer in this window", err)
	}
	if _, err := tg.Read(ctx, ReadOptions{Root: foreign}); !errors.Is(err, ErrStale) {
		e.fail(tg, "read below another window's element", "got %v, want stale", err)
	}

	// Developer tools docked beside the page are a second document of
	// the window, on the screen and under a click: every call refuses
	// while they are open. The test opens them itself (their keys are
	// refused to the model in a browser), with Ctrl+Shift+I: Edge asks
	// first on a profile's first F12. (Review round 1: only the largest
	// document was checked.)
	f12, _ := rdp.KeyStrokes("ctrl+shift+i")
	procSetForegroundWindow.Call(hwnd)
	time.Sleep(300 * time.Millisecond)
	if err := sendInputs(keyRecs(f12)); err != nil {
		t.Fatal(err)
	}
	var second error
	_ = eventually(15*time.Second, func() error {
		urls, err := callTarget(tg, ctx, func(s *uiaState, w *worker) ([]string, error) { return tg.pageURLs(s, w) })
		switch {
		case err != nil:
			second = err
			return nil
		case len(urls) > 1:
			second = fmt.Errorf("pages %q", urls)
			return nil
		}
		return errors.New("one page")
	})
	if second == nil {
		t.Logf("developer tools did not dock in the window within 15s (a window of their own?); the two-document case is not tried")
	} else {
		t.Logf("with developer tools open: %v", second)
		// The tools can be larger than the page: the page is still the
		// active tab, found by the address bar. (Review round 2's fix ran
		// here with the tools first, read from and named as the tab.)
		if u, err := tg.Addresses(ctx); err != nil || len(u) < 2 || !strings.HasPrefix(u[0], pageURL) {
			e.fail(tg, "the active tab with developer tools docked", "Addresses() = %q, %v; want the page first", u, err)
		}
		_, err := tg.Read(ctx, ReadOptions{})
		if !errors.Is(err, ErrRefused) {
			e.fail(tg, "read with developer tools docked", "got %v, want refused", err)
		}
		// Refused for the tools, not for the page. (Review round 2: the
		// refusal said the active tab was not a web page.)
		t.Logf("the read with developer tools docked: %v", err)
		if strings.Contains(err.Error(), "the active tab is") {
			e.fail(tg, "read with developer tools docked", "the refusal blames the tab: %v", err)
		}
		if _, err := tg.Screenshot(ctx); !errors.Is(err, ErrRefused) {
			e.fail(nil, "a picture with developer tools docked", "got %v, want refused", err)
		}
		procSetForegroundWindow.Call(hwnd)
		time.Sleep(300 * time.Millisecond)
		if err := sendInputs(keyRecs(f12)); err != nil {
			t.Fatal(err)
		}
		if err := eventually(15*time.Second, func() error {
			_, err := tg.Read(ctx, ReadOptions{})
			return err
		}); err != nil {
			e.fail(nil, "close the developer tools", "a read still refuses: %v", err)
		}
	}

	// The tab moves to 127.0.0.1: from then on every call refuses.
	if why := URLRefusal("http://"+loopURL, nil); why == "" {
		t.Fatalf("step the address check: http://%s is allowed", loopURL)
	}
	if _, err := tg.Type(ctx, Keys{Combo: "ctrl+l"}, true); err != nil {
		e.fail(tg, "ctrl+l", "%v", err)
	}
	if _, err := tg.Type(ctx, Keys{Text: loopURL}, true); err != nil {
		e.fail(tg, "type the loopback address", "%v", err)
	}
	if _, err := tg.Type(ctx, Keys{Combo: "enter"}, true); err != nil && !errors.Is(err, ErrRefused) {
		e.fail(tg, "go to the loopback address", "%v", err)
	}
	if err := eventually(20*time.Second, func() error {
		_, err := tg.Read(ctx, ReadOptions{})
		if errors.Is(err, ErrRefused) && strings.Contains(err.Error(), "this computer") {
			return nil
		}
		return fmt.Errorf("Read() = %v", err)
	}); err != nil {
		e.fail(nil, "refused on 127.0.0.1", "%v", err)
	}
	if _, _, gets := chat.snapshot(); gets["loopback"] == 0 {
		t.Errorf("step refused on 127.0.0.1: the loopback page was never loaded, so the refusal is not the address check's")
	}
	if _, err := tg.Screenshot(ctx); !errors.Is(err, ErrRefused) {
		t.Errorf("step refused on 127.0.0.1: Screenshot() = %v", err)
	}
	if _, err := tg.Type(ctx, Keys{Text: "x"}, true); !errors.Is(err, ErrRefused) {
		t.Errorf("step refused on 127.0.0.1: Type() = %v", err)
	}
	if u, err := tg.Addresses(ctx); err != nil || len(u) == 0 || !strings.Contains(u[0], "127.0.0.1") {
		t.Errorf("step refused on 127.0.0.1: Addresses() = %q, %v", u, err)
	}
	if n := patternQIFailures.Load() - before; n != 0 {
		t.Errorf("%d pattern interfaces could not be asked for by IID", n)
	}
}

// closeEdge closes the test's Edge: its windows first, then any process
// still running on the test's profile (Edge may have restarted itself
// unelevated, so the one started is not the only one).
func closeEdge(t *testing.T, profile string, cmd *exec.Cmd) {
	for _, h := range topWindows() {
		if pid, _ := windowPID(h); pid != 0 {
			if info, ok := processInfo(pid); ok && strings.EqualFold(info.exe, "msedge.exe") && strings.Contains(windowText(h), "Apps E2E Chat") {
				procPostMessageW.Call(h, wmClose, 0, 0)
			}
		}
	}
	time.Sleep(3 * time.Second)
	script := fmt.Sprintf(`Get-CimInstance Win32_Process -Filter "Name='msedge.exe'" | Where-Object { $_.CommandLine -like '*%s*' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`, strings.ReplaceAll(profile, "'", "''"))
	if out, err := exec.Command("powershell.exe", "-NoProfile", "-Command", script).CombinedOutput(); err != nil {
		t.Logf("closing Edge: %v %s", err, out)
	}
	_ = cmd.Process.Kill()
	_, _ = cmd.Process.Wait()
}

// TestAppsRefusedConsole: a console window is listed as refused and
// cannot be connected.
func TestAppsRefusedConsole(t *testing.T) {
	e := newE2E(t)
	ctx := context.Background()
	// Through conhost.exe, so the console has a window of its own
	// (ConsoleWindowClass) whatever the default terminal is: on the
	// runner a plain cmd.exe opens inside Windows Terminal.
	e.start(createNewConsole, "conhost.exe", "cmd.exe", "/k", "title apps-e2e-console")
	var w Window
	if err := eventually(20*time.Second, func() error {
		ws, err := e.b.Windows(ctx)
		if err != nil {
			return err
		}
		for _, x := range ws {
			if strings.Contains(x.Title, "apps-e2e-console") {
				w = x
				return nil
			}
		}
		// The runner may give the console no window of its own (its
		// default terminal is Windows Terminal, which hosts it). Its
		// Windows Terminal window is a terminal all the same, and is what
		// a person would see listed.
		for _, x := range ws {
			if x.Class == "CASCADIA_HOSTING_WINDOW_CLASS" || x.Class == "ConsoleWindowClass" {
				w = x
				return nil
			}
		}
		return errors.New("no console or terminal window")
	}); err != nil {
		e.fail(nil, "the console window", "%v", err)
	}
	t.Logf("console: %s class %s refused %q", w.Exe, w.Class, w.Refused)
	if w.Refused == "" {
		e.fail(nil, "the console is refused", "%s (%s) is not refused", w.Exe, w.Class)
	}
	if _, err := e.b.Attach(ctx, w.Token); !errors.Is(err, ErrRefused) {
		e.fail(nil, "the console cannot be connected", "Attach() = %v", err)
	}
	if _, err := e.b.Attach(ctx, "w1.not-a-token"); !errors.Is(err, ErrBadToken) {
		t.Errorf("step a made-up token: Attach() = %v", err)
	}
}

// TestAppsHung: a window that stops answering is reported as not
// responding at once, a UI Automation call sent into it anyway ends
// within the timeouts or the watchdog, and other apps go on working.
func TestAppsHung(t *testing.T) {
	e := newE2E(t)
	ctx := context.Background()
	log := filepath.Join(t.TempDir(), "hung.log")
	// A program of its own: a window hosted in powershell.exe is refused
	// as a shell, which is right, and would never be connected.
	exe := filepath.Join(t.TempDir(), "hungapp.exe")
	if out, err := exec.Command("go", "build", "-o", exe, "../../test/apps-e2e/hungapp").CombinedOutput(); err != nil {
		e.fail(nil, "build the hung app", "%v\n%s", err, out)
	}
	e.start(0, exe, "-log", log, "-hang-after", "4s")
	hwnd := waitWindow(30*time.Second, func(h uintptr) bool { return windowText(h) == "apps-e2e-hung" })
	if hwnd == 0 {
		e.fail(nil, "the hung window", "it did not open in 30s")
	}
	tg := e.attach(hwnd)
	if _, err := tg.Read(ctx, ReadOptions{}); err != nil {
		e.fail(tg, "read before the hang", "%v", err)
	}
	if err := eventually(20*time.Second, func() error {
		b, _ := os.ReadFile(log)
		if !strings.Contains(string(b), "HANGING") {
			return errors.New("not hanging yet")
		}
		return nil
	}); err != nil {
		e.fail(nil, "the window hangs", "%v", err)
	}
	// Windows calls a window hung after five seconds without reading a
	// message.
	time.Sleep(6 * time.Second)
	start := time.Now()
	_, err := tg.Read(ctx, ReadOptions{})
	if !errors.Is(err, ErrNotResponding) || time.Since(start) > 3*time.Second {
		e.fail(nil, "read a hung window", "got %v after %v, want not responding within 3s", err, time.Since(start))
	}

	// The same, past the check: UI Automation's timeouts or the
	// watchdog end it. What it answers depends on how UI Automation
	// falls back for a window that does not answer (it may read what
	// Windows itself knows of the window), so only the bound is held;
	// the answer is logged.
	skipHungCheckForTest.Store(true)
	start = time.Now()
	nodes, err := tg.Read(ctx, ReadOptions{})
	took := time.Since(start)
	skipHungCheckForTest.Store(false)
	t.Logf("a read sent into the hung window answered after %v: %d nodes, %v", took.Round(time.Millisecond), len(nodes), err)
	if took > watchdogAfter+3*time.Second {
		e.fail(nil, "a call into a hung window", "it took %v, past the watchdog's %v", took, watchdogAfter)
	}

	// Another app is not held up.
	np, _ := e.notepad()
	other := e.attach(np)
	if _, err := other.Read(ctx, ReadOptions{}); err != nil {
		e.fail(other, "read Notepad beside the hung window", "%v", err)
	}
	if _, err := e.b.Windows(ctx); err != nil {
		e.fail(nil, "list windows beside the hung window", "%v", err)
	}
}

// scriptPath is a file of test/apps-e2e, from this package's directory.
func scriptPath(name string) string {
	p, _ := filepath.Abs(filepath.Join("..", "..", "test", "apps-e2e", name))
	return p
}
