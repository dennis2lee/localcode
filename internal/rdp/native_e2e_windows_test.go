//go:build windows

package rdp

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The native host end to end, against a real Remote Desktop server: the
// runner's own, reached at 127.0.0.2 (.github/workflows/rdp-e2e.yml sets
// it up, with a user and a password, and puts logger.ps1 where the remote
// session can run it). The password is typed into Windows' own prompt,
// as a person would, and the server's certificate warning is answered
// Yes. What reaches the remote session is read back from the file the
// logger writes: a window in one colour that records every key and click.
//
// Skipped unless LOCALCODE_RDP_E2E is set: it needs that server.

// e2eLog is where the logger writes. The workflow starts the logger at
// the session's sign-in, from the Run key.
const e2eLog = `C:\rdpe2e\input.log`

var (
	procGetMessage       = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessage  = user32.NewProc("DispatchMessageW")
	procSendInput        = user32.NewProc("SendInput")
	procSetForegroundWnd = user32.NewProc("SetForegroundWindow")
	procGetWindowText    = user32.NewProc("GetWindowTextW")
	procSetTimer         = user32.NewProc("SetTimer")
	procInvalidateRect   = user32.NewProc("InvalidateRect")
	procGetWindowRect    = user32.NewProc("GetWindowRect")
	procBitBlt           = gdi32.NewProc("BitBlt")
	procGetAncestorE2E   = user32.NewProc("GetAncestor")
	procIsWindowE2E      = user32.NewProc("IsWindow")

	procWTSDisconnectSession = windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSDisconnectSession")
	procCreateSolidBrush     = gdi32.NewProc("CreateSolidBrush")
)

type e2eWindow struct {
	hwnd uintptr
	work chan func()
}

// pageProc is the page's window in the test window: it fills itself with
// its brush on every tick, as WebView2 draws the page over and over.
func pageProc(hwnd, m, wp, lp uintptr) uintptr {
	const wmTimer = 0x0113
	if m == wmTimer {
		procInvalidateRect.Call(hwnd, 0, 1)
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, m, wp, lp)
	return r
}

var pageProcCallback = syscall.NewCallback(pageProc)

const wmRun = 0x8001

func (w *e2eWindow) proc(hwnd, m, wp, lp uintptr) uintptr {
	if m == wmRun {
		for {
			select {
			case f := <-w.work:
				f()
			default:
				return 0
			}
		}
	}
	r, _, _ := procDefWindowProc.Call(hwnd, m, wp, lp)
	return r
}

// dispatch runs f on the window's thread later, as webview's Dispatch does.
func (w *e2eWindow) dispatch(f func()) {
	w.work <- f
	procPostMessage.Call(w.hwnd, wmRun, 0, 0)
}

// on runs f on the window's thread and waits for it.
func (w *e2eWindow) on(f func()) {
	done := make(chan struct{})
	w.dispatch(func() { defer close(done); f() })
	<-done
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
	private uint32
}

// newE2EWindow opens a window with a message loop on a thread of its own,
// and the host on that thread, as the desktop window has them.
func newE2EWindow(t *testing.T) (*e2eWindow, *Native) {
	w := &e2eWindow{work: make(chan func(), 64)}
	ready := make(chan error)
	var host *Native
	go func() {
		runtime.LockOSThread()
		procOleInitialize.Call(0)
		inst, _, _ := procGetModuleHandle.Call(0)
		cls := windows.StringToUTF16Ptr("LocalcodeRDPE2E")
		wc := wndClassEx{proc: syscall.NewCallback(w.proc), instance: inst, className: cls, background: 6}
		wc.size = uint32(unsafe.Sizeof(wc))
		procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
		const wsOverlappedWindow, wsVisible, wsClipChildren = 0x00CF0000, 0x10000000, 0x02000000
		hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("localcode rdp e2e"))), wsOverlappedWindow|wsVisible|wsClipChildren, 0, 0, 1000, 720, 0, 0, inst, 0)
		if hwnd == 0 {
			ready <- fmt.Errorf("CreateWindowEx: %v", err)
			return
		}
		w.hwnd = hwnd
		// The page's window, made before the host as the desktop window
		// makes it, over the whole client area and below the controls,
		// without WS_CLIPSIBLINGS as webview makes it, and drawing all the
		// time in a colour the remote desktop does not have.
		pageCls := windows.StringToUTF16Ptr("LocalcodeRDPE2EPage")
		brush, _, _ := procCreateSolidBrush.Call(0x002828C8)
		pc := wndClassEx{proc: pageProcCallback, instance: inst, className: pageCls, background: brush}
		pc.size = uint32(unsafe.Sizeof(pc))
		procRegisterClassEx.Call(uintptr(unsafe.Pointer(&pc)))
		const wsChild = 0x40000000
		page, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(pageCls)), 0, wsChild|wsVisible, 0, 0, 1000, 720, hwnd, 0, inst, 0)
		if page == 0 {
			ready <- fmt.Errorf("the page's window: %v", err)
			return
		}
		procSetTimer.Call(page, 1, 100, 0)
		host, err = NewNative(hwnd, w.dispatch, t.Logf)
		if err != nil {
			ready <- err
			return
		}
		ready <- nil
		var m winMsg
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
	return w, host
}

type keyInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
	_     [8]byte
}

func sendKeys(in ...keyInput) {
	procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}

// typeAsPerson types into whatever window has the foreground, as a
// person's keyboard does.
func typeAsPerson(s string) {
	for _, r := range s {
		sendKeys(keyInput{typ: 1, scan: uint16(r), flags: 4}, keyInput{typ: 1, scan: uint16(r), flags: 4 | 2})
		time.Sleep(30 * time.Millisecond)
	}
}

func pressAsPerson(vk ...uint16) {
	var in []keyInput
	for _, v := range vk {
		in = append(in, keyInput{typ: 1, vk: v})
	}
	for i := len(vk) - 1; i >= 0; i-- {
		in = append(in, keyInput{typ: 1, vk: vk[i], flags: 2})
	}
	sendKeys(in...)
}

func foreground() string {
	fg, _, _ := procGetForegroundWindow.Call()
	var cls, title [256]uint16
	procGetClassName.Call(fg, uintptr(unsafe.Pointer(&cls[0])), 256)
	procGetWindowText.Call(fg, uintptr(unsafe.Pointer(&title[0])), 256)
	return windows.UTF16ToString(cls[:]) + " " + windows.UTF16ToString(title[:])
}

type logReader struct{ off int64 }

func (l *logReader) next() []string {
	f, err := os.Open(e2eLog)
	if err != nil {
		return nil
	}
	defer f.Close()
	if _, err := f.Seek(l.off, 0); err != nil {
		return nil
	}
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		out = append(out, sc.Text())
		l.off += int64(len(sc.Bytes())) + 2
	}
	return out
}

// expect waits for the logger to write each of want, in order.
func (l *logReader) expect(t *testing.T, label string, timeout time.Duration, want ...string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var seen []string
	i := 0
	for time.Now().Before(deadline) && i < len(want) {
		for _, line := range l.next() {
			seen = append(seen, line)
			if i < len(want) && strings.Contains(line, want[i]) {
				i++
			}
		}
		if i < len(want) {
			time.Sleep(150 * time.Millisecond)
		}
	}
	if i < len(want) {
		t.Errorf("%s: the remote session did not get %q; it got %q", label, want[i], seen)
		return
	}
	t.Logf("%s: %q", label, seen)
}

// signIn answers what Windows asks while a connection signs in, as a
// person answers it: the password, then the warning about the runner's
// certificate. It answers how many it answered.
func signIn(t *testing.T, h *Native, id, password string) int {
	t.Helper()
	answered := 0
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		cur := connState(t, h, id)
		if cur.State == StateConnected {
			break
		}
		if cur.State == StateEnded {
			t.Fatalf("ended while signing in: %s", cur.Ended)
		}
		if cur.Prompt {
			time.Sleep(2 * time.Second)
			t.Logf("Windows asks (%d): the foreground is %s", answered+1, foreground())
			if answered == 0 {
				typeAsPerson(password)
				pressAsPerson(0x0D)
			} else {
				// "Yes" on the certificate warning.
				pressAsPerson(0x12, 'Y')
			}
			answered++
			if answered > 4 {
				t.Fatalf("Windows kept asking: the foreground is %s", foreground())
			}
			// The next dialog can follow at once, so the flag need not
			// drop between them: give this one time to go, then look.
			time.Sleep(3 * time.Second)
			continue
		}
		time.Sleep(300 * time.Millisecond)
	}
	if cur := connState(t, h, id); cur.State != StateConnected {
		t.Fatalf("not signed in: %+v", cur)
	}
	return answered
}

// remoteSession is the id of the remote session the logger runs in, as
// it wrote it at its start.
func remoteSession(t *testing.T) uint32 {
	t.Helper()
	b, err := os.ReadFile(e2eLog)
	if err != nil {
		t.Fatal(err)
	}
	id := -1
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "START session="); ok {
			if n, err := strconv.Atoi(strings.Fields(rest)[0]); err == nil {
				id = n
			}
		}
	}
	if id < 0 {
		t.Fatal("the logger wrote no session id")
	}
	return uint32(id)
}

func connState(t *testing.T, h *Native, id string) Conn {
	t.Helper()
	st, err := h.State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range st.Conns {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no connection %s", id)
	return Conn{}
}

func mostlyLoggerBlue(img image.Image) bool { return mostly(img, 51, 102, 204) }

// mostlyLoggerGreen is the logger after F9.
func mostlyLoggerGreen(img image.Image) bool { return mostly(img, 51, 204, 102) }

func mostly(img image.Image, wr, wg, wb int) bool {
	b := img.Bounds()
	hit, total := 0, 0
	for y := b.Min.Y; y < b.Max.Y; y += 8 {
		for x := b.Min.X; x < b.Max.X; x += 8 {
			r, g, bl, _ := img.At(x, y).RGBA()
			c := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), 255}
			total++
			if near(c.R, wr) && near(c.G, wg) && near(c.B, wb) {
				hit++
			}
		}
	}
	return total > 0 && hit*10 > total*8
}

func near(a uint8, v int) bool {
	d := int(a) - v
	return d > -14 && d < 14
}

func TestNativeHostEndToEnd(t *testing.T) {
	if os.Getenv("LOCALCODE_RDP_E2E") == "" {
		t.Skip("needs the Remote Desktop server rdp-e2e.yml sets up; set LOCALCODE_RDP_E2E")
	}
	password := os.Getenv("LOCALCODE_RDP_E2E_PASSWORD")
	out := os.Getenv("LOCALCODE_RDP_E2E_OUT")
	w, h := newE2EWindow(t)
	logs := &logReader{}
	logs.next()
	ctx := context.Background()

	// The panel's view, as the page would place it.
	view := ViewSpec{X: 10, Y: 60, W: 900, H: 560}
	c, err := h.Connect(ctx, ConnectRequest{Session: "s1", Host: "127.0.0.2", User: "rdpe2e", By: ByModel})
	if err != nil {
		t.Fatal(err)
	}
	if c.State != StateConnecting || c.By != ByModel {
		t.Fatalf("%+v", c)
	}
	view.ID = c.ID
	var shown string
	w.on(func() { shown = h.View(view) })
	if shown != c.ID {
		t.Fatalf("View answered %q", shown)
	}

	if signIn(t, h, c.ID, password) == 0 {
		t.Error("Windows never asked: a password was given some other way")
	}
	logs.expect(t, "the logger started", 3*time.Minute, "READY")
	time.Sleep(2 * time.Second)

	cur := connState(t, h, c.ID)
	if !cur.Shown || cur.Width != view.W || cur.Height != view.H || cur.User == "" {
		t.Errorf("state %+v", cur)
	}

	shot, err := h.Screenshot(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(shot.PNG))
	if err != nil {
		t.Fatal(err)
	}
	if out != "" {
		_ = os.WriteFile(filepath.Join(out, "shown.png"), shot.PNG, 0o644)
	}
	if shot.Width != view.W || shot.Height != view.H || !mostlyLoggerBlue(img) {
		t.Fatalf("the screenshot is %dx%d and not the logger's window (out/shown.png)", shot.Width, shot.Height)
	}
	// What the person sees: the screen over the view, with the page's
	// window drawing below all the while.
	w.on(func() { procSetForegroundWnd.Call(w.hwnd) })
	time.Sleep(time.Second)
	var seen *image.RGBA
	w.on(func() { seen = screenOver(connNative(h, c.ID).host) })
	if seen == nil {
		t.Fatal("the screen could not be read")
	}
	if out != "" {
		var buf bytes.Buffer
		if png.Encode(&buf, seen) == nil {
			_ = os.WriteFile(filepath.Join(out, "screen.png"), buf.Bytes(), 0o644)
		}
	}
	if !mostlyLoggerBlue(seen) {
		t.Fatal("the screen over the view is not the remote desktop: the page's window draws over it (out/screen.png)")
	}

	send := func(label string, e Event, want ...string) {
		t.Helper()
		if err := h.Input(ctx, c.ID, []Event{e}); err != nil {
			t.Errorf("%s: %v", label, err)
			return
		}
		logs.expect(t, label, 8*time.Second, want...)
	}
	send("click", Event{Kind: "click", X: 200, Y: 300}, "MOUSEDOWN Left 200,300", "MOUSEUP Left 200,300")
	send("right click", Event{Kind: "click", X: 210, Y: 310, Button: "right"}, "MOUSEDOWN Right 210,310")
	send("double click", Event{Kind: "click", X: 220, Y: 320, Count: 2}, "DBLCLICK Left 220,320")
	send("drag", Event{Kind: "drag", X: 100, Y: 100, ToX: 300, ToY: 200}, "MOUSEDOWN Left 100,100", "MOUSEUP Left 300,200")
	send("wheel", Event{Kind: "wheel", X: 400, Y: 300, Delta: -1}, "WHEEL -120")
	send("text", Event{Kind: "text", Text: "Az!~한글"}, "CHAR 65", "CHAR 122", "CHAR 33", "CHAR 126", "CHAR 54620", "CHAR 44544")
	send("enter in text", Event{Kind: "text", Text: "\n"}, "KEYDOWN Return 13")
	send("ctrl+a", Event{Kind: "keys", Keys: "ctrl+a"}, "KEYDOWN A 65 Control")
	send("shift+Tab", Event{Kind: "keys", Keys: "shift+Tab"}, "KEYDOWN Tab 9 Shift")
	send("Left", Event{Kind: "keys", Keys: "Left"}, "KEYDOWN Left 37")
	send("F5", Event{Kind: "keys", Keys: "F5"}, "KEYDOWN F5 116")

	// The panel resized: the remote desktop follows.
	view.W, view.H = 800, 500
	w.on(func() { h.View(view) })
	logs.expect(t, "resize", 20*time.Second, "RESIZE 800x500")
	time.Sleep(time.Second)
	if shot, err := h.Screenshot(ctx, c.ID); err != nil || shot.Width != 800 || shot.Height != 500 {
		t.Errorf("after the resize: %dx%d %v", shot.Width, shot.Height, err)
	}
	send("click after the resize", Event{Kind: "click", X: 700, Y: 400}, "MOUSEDOWN Left 700,400")
	if err := h.Input(ctx, c.ID, []Event{{Kind: "click", X: 850, Y: 10}}); !errors.Is(err, ErrBadInput) {
		t.Errorf("a point outside the resized view: %v", err)
	}

	// The person working in it: a click of their own with the focus in it.
	w.on(func() {
		procSetForegroundWnd.Call(w.hwnd)
		if ih := findInputWindow(connNative(h, c.ID).host); ih != 0 {
			procSetFocus.Call(ih)
		}
	})
	time.Sleep(500 * time.Millisecond)
	before := time.Now().UnixMilli()
	type mouseInput struct {
		typ   uint32
		_     uint32
		dx    int32
		dy    int32
		data  uint32
		flags uint32
		time  uint32
		_     uint32
		extra uintptr
	}
	m := []mouseInput{{typ: 0, dx: 1, flags: 1}, {typ: 0, dx: -1, flags: 1}}
	procSendInput.Call(2, uintptr(unsafe.Pointer(&m[0])), unsafe.Sizeof(m[0]))
	time.Sleep(300 * time.Millisecond)
	if p := connState(t, h, c.ID).PersonAt; p < before-1000 {
		t.Errorf("the person's input in it was not seen: person_at %d, input at %d (foreground %s)", p, before, foreground())
	}

	// Hidden: no picture, and no input.
	w.on(func() { h.View(ViewSpec{}) })
	if cur := connState(t, h, c.ID); cur.Shown {
		t.Error("still shown")
	}
	if _, err := h.Screenshot(ctx, c.ID); !errors.Is(err, ErrHidden) {
		t.Errorf("a screenshot while hidden: %v", err)
	}
	if err := h.Input(ctx, c.ID, []Event{{Kind: "click", X: 1, Y: 1}}); !errors.Is(err, ErrHidden) {
		t.Errorf("input while hidden: %v", err)
	}

	// Parked: drawn out of sight in a window of its own, so the picture
	// stays current and input reaches the session, while the page's
	// window keeps the keyboard.
	var focusBefore uintptr
	w.on(func() { focusBefore, _, _ = procGetFocus.Call() })
	fgBefore := foreground()
	parked, err := h.Park(ctx, c.ID)
	if err != nil || !parked.Parked || parked.Shown || parked.Width != view.W || parked.Height != view.H {
		t.Fatalf("park: %+v %v", parked, err)
	}
	n := connNative(h, c.ID)
	park := n.park
	var root, focusAfter uintptr
	w.on(func() {
		root, _, _ = procGetAncestorE2E.Call(n.host, 2)
		focusAfter, _, _ = procGetFocus.Call()
	})
	if root != park || park == 0 || root == w.hwnd {
		t.Errorf("parked in %#x, the parking window %#x, the page's window %#x", root, park, w.hwnd)
	}
	if fg := foreground(); fg != fgBefore || focusAfter != focusBefore {
		t.Errorf("parking moved the keyboard: foreground %q -> %q, focus %#x -> %#x", fgBefore, fg, focusBefore, focusAfter)
	}
	if again, err := h.Park(ctx, c.ID); err != nil || !again.Parked || connNative(h, c.ID).park != park {
		t.Errorf("parking it again: %+v %v", again, err)
	}
	time.Sleep(time.Second)
	if shot, err := h.Screenshot(ctx, c.ID); err != nil || shot.Width != view.W {
		t.Errorf("a screenshot while parked: %v", err)
	} else if img, _ := png.Decode(bytes.NewReader(shot.PNG)); img == nil || !mostlyLoggerBlue(img) {
		t.Error("the parked picture is not the logger's window")
	}
	send("F9 while parked", Event{Kind: "keys", Keys: "F9"}, "COLOR green")
	time.Sleep(time.Second)
	if shot, err := h.Screenshot(ctx, c.ID); err != nil {
		t.Errorf("a screenshot after F9 while parked: %v", err)
	} else {
		if out != "" {
			_ = os.WriteFile(filepath.Join(out, "parked.png"), shot.PNG, 0o644)
		}
		if img, _ := png.Decode(bytes.NewReader(shot.PNG)); img == nil || !mostlyLoggerGreen(img) {
			t.Error("the parked picture did not follow the session (out/parked.png)")
		}
	}
	send("click while parked", Event{Kind: "click", X: 200, Y: 300}, "MOUSEDOWN Left 200,300")
	// Minimized, Windows keeps an old picture of a parked connection.
	const swMinimize, swRestore = 6, 9
	w.on(func() { procShowWindow.Call(w.hwnd, swMinimize) })
	time.Sleep(time.Second)
	if _, err := h.Screenshot(ctx, c.ID); !errors.Is(err, ErrHidden) {
		t.Errorf("a screenshot while parked and minimized: %v", err)
	}
	w.on(func() { procShowWindow.Call(w.hwnd, swRestore) })
	time.Sleep(time.Second)
	// Shown again: back in the panel, the parking window gone.
	w.on(func() { h.View(view) })
	if cur := connState(t, h, c.ID); !cur.Shown || cur.Parked {
		t.Errorf("shown again: %+v", cur)
	}
	var parent, alive uintptr
	w.on(func() {
		parent, _, _ = procGetAncestorE2E.Call(n.host, 1)
		alive, _, _ = procIsWindowE2E.Call(park)
	})
	if parent != w.hwnd || alive != 0 || connNative(h, c.ID).park != 0 {
		t.Errorf("shown again: parent %#x (the page's window %#x), the parking window alive %v", parent, w.hwnd, alive != 0)
	}
	send("F9 shown again", Event{Kind: "keys", Keys: "F9"}, "COLOR blue")
	time.Sleep(time.Second)
	if shot, err := h.Screenshot(ctx, c.ID); err != nil {
		t.Errorf("a screenshot shown again: %v", err)
	} else if img, _ := png.Decode(bytes.NewReader(shot.PNG)); img == nil || !mostlyLoggerBlue(img) {
		t.Error("the picture shown again did not follow the session")
	}
	// Parked once more, then closed: the parking window goes with it.
	w.on(func() { h.View(ViewSpec{}) })
	if _, err := h.Park(ctx, c.ID); err != nil {
		t.Errorf("parking before the close: %v", err)
	}
	park = connNative(h, c.ID).park
	defer func() {
		var alive uintptr
		w.on(func() { alive, _, _ = procIsWindowE2E.Call(park) })
		if alive != 0 {
			t.Error("the parking window outlived the control")
		}
	}()

	if err := h.Close(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if st, _ := h.State(ctx); len(st.Conns) != 0 {
		t.Errorf("still listed after close: %+v", st.Conns)
	}
	if _, err := h.Screenshot(ctx, c.ID); !errors.Is(err, ErrNoConn) {
		t.Errorf("a screenshot of a closed connection: %v", err)
	}
	// The control goes when Windows reports the end.
	destroyed := func(label string) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			h.mu.Lock()
			dying := len(h.dying)
			h.mu.Unlock()
			if dying == 0 {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Errorf("the control was not destroyed %s", label)
	}
	destroyed("after the close")

	// Parked, and ended from the server's side: the connection comes back
	// into the window, hidden, and the parking window goes. The same
	// remote session, disconnected at the close above. The page's window
	// in front, as it was for the first: Windows' warning about the
	// certificate does not take the foreground from another program
	// (measured: the runner's console kept it, and got the answer).
	w.on(func() { procSetForegroundWnd.Call(w.hwnd) })
	time.Sleep(500 * time.Millisecond)
	c2, err := h.Connect(ctx, ConnectRequest{Session: "s1", Host: "127.0.0.2", User: "rdpe2e", By: ByModel})
	if err != nil {
		t.Fatal(err)
	}
	view.ID = c2.ID
	w.on(func() { h.View(view) })
	signIn(t, h, c2.ID, password)
	time.Sleep(2 * time.Second)
	w.on(func() { h.View(ViewSpec{}) })
	if _, err := h.Park(ctx, c2.ID); err != nil {
		t.Fatalf("parking: %v", err)
	}
	n2 := connNative(h, c2.ID)
	park2 := n2.park
	if r, _, err := procWTSDisconnectSession.Call(0, uintptr(remoteSession(t)), 0); r == 0 {
		t.Fatalf("the server could not end the session: %v", err)
	}
	ended := time.Now().Add(20 * time.Second)
	for connState(t, h, c2.ID).State != StateEnded && time.Now().Before(ended) {
		time.Sleep(200 * time.Millisecond)
	}
	if cur := connState(t, h, c2.ID); cur.State != StateEnded || cur.Parked {
		t.Fatalf("after the server ended it: %+v", cur)
	}
	var alive2, parent2 uintptr
	gone := time.Now().Add(5 * time.Second)
	for {
		w.on(func() {
			alive2, _, _ = procIsWindowE2E.Call(park2)
			parent2, _, _ = procGetAncestorE2E.Call(n2.host, 1)
		})
		if alive2 == 0 || time.Now().After(gone) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if alive2 != 0 || parent2 != w.hwnd {
		t.Errorf("ended while parked: the parking window alive %v, parent %#x (the page's window %#x)", alive2 != 0, parent2, w.hwnd)
	}
	if err := h.Close(ctx, c2.ID); err != nil {
		t.Fatal(err)
	}
	destroyed("after closing the ended connection")

	// On screen, and ended from the server's side: the control goes out of
	// sight. It was left drawn over the panel, above the page, until the
	// person closed it, since the page shows nothing of an ended one and
	// hides only what is shown.
	w.on(func() { procSetForegroundWnd.Call(w.hwnd) })
	time.Sleep(500 * time.Millisecond)
	c3, err := h.Connect(ctx, ConnectRequest{Session: "s1", Host: "127.0.0.2", User: "rdpe2e", By: ByModel})
	if err != nil {
		t.Fatal(err)
	}
	view.ID = c3.ID
	w.on(func() { h.View(view) })
	signIn(t, h, c3.ID, password)
	time.Sleep(2 * time.Second)
	n3 := connNative(h, c3.ID)
	var drawn uintptr
	w.on(func() { drawn, _, _ = procIsWindowVisible.Call(n3.host) })
	if drawn == 0 {
		t.Fatal("the connection on screen is not visible")
	}
	if r, _, err := procWTSDisconnectSession.Call(0, uintptr(remoteSession(t)), 0); r == 0 {
		t.Fatalf("the server could not end the session: %v", err)
	}
	ended = time.Now().Add(20 * time.Second)
	for connState(t, h, c3.ID).State != StateEnded && time.Now().Before(ended) {
		time.Sleep(200 * time.Millisecond)
	}
	if cur := connState(t, h, c3.ID); cur.State != StateEnded || cur.Shown {
		t.Fatalf("after the server ended it: %+v", cur)
	}
	hidden := time.Now().Add(5 * time.Second)
	for {
		w.on(func() { drawn, _, _ = procIsWindowVisible.Call(n3.host) })
		if drawn == 0 || time.Now().After(hidden) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if drawn != 0 {
		t.Error("ended on screen: the control is still drawn over the panel")
	}
	// And a view of the panel shows nothing of it.
	w.on(func() { h.View(view) })
	w.on(func() { drawn, _, _ = procIsWindowVisible.Call(n3.host) })
	if drawn != 0 {
		t.Error("ended on screen: drawn after a view of the panel")
	}
	if err := h.Close(ctx, c3.ID); err != nil {
		t.Fatal(err)
	}
	destroyed("after closing the connection ended on screen")
}

// screenOver reads what is on the screen where w is: what the person
// sees there, whatever window drew it.
func screenOver(w uintptr) *image.RGBA {
	var r rect
	procGetWindowRect.Call(w, uintptr(unsafe.Pointer(&r)))
	width, height := int(r.right-r.left), int(r.bottom-r.top)
	if width <= 0 || height <= 0 {
		return nil
	}
	screen, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	defer procDeleteDC.Call(mem)
	bmp, _, _ := procCreateCompatibleBitmap.Call(screen, uintptr(width), uintptr(height))
	if bmp == 0 {
		return nil
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	const srcCopyCaptureBlt = 0x40CC0020
	procBitBlt.Call(mem, 0, 0, uintptr(width), uintptr(height), screen, uintptr(r.left), uintptr(r.top), srcCopyCaptureBlt)
	procSelectObject.Call(mem, old)
	var bi struct {
		h bitmapInfoHeader
		c [4]uint32
	}
	bi.h = bitmapInfoHeader{width: int32(width), height: -int32(height), planes: 1, bitCount: 32}
	bi.h.size = uint32(unsafe.Sizeof(bi.h))
	buf := make([]byte, width*height*4)
	if lines, _, _ := procGetDIBits.Call(mem, bmp, 0, uintptr(height), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0); lines == 0 {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < width*height; i++ {
		img.Pix[i*4+0] = buf[i*4+2]
		img.Pix[i*4+1] = buf[i*4+1]
		img.Pix[i*4+2] = buf[i*4+0]
		img.Pix[i*4+3] = 255
	}
	return img
}

func connNative(h *Native, id string) *native {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[id]
}
