//go:build gui && windows

package gui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	webview "github.com/webview/webview_go"
)

// The Translate item end to end, in a real WebView2 window: text selected
// in the page, a real right click on it, and the item chosen from the
// menu WebView2 draws with its access key, as a person's keyboard would.
// This is what reads the menu through the slots translatemenu.go cannot
// check against the shipped header: a wrong one is a crash or a menu
// without the item, and either fails here.
//
// Skipped unless LOCALCODE_MENU_E2E is set: it needs a desktop it can
// click on (.github/workflows/gui-menu-e2e.yml).

var (
	procSetCursorPos    = user32.NewProc("SetCursorPos")
	procClientToScreen  = user32.NewProc("ClientToScreen")
	procSendInputE2E    = user32.NewProc("SendInput")
	procSetForegroundE2 = user32.NewProc("SetForegroundWindow")
)

// e2eInput is INPUT on amd64: a type, then the larger of the mouse and
// keyboard unions (MOUSEINPUT, 32 bytes).
type e2eInput struct {
	kind uint32
	_    uint32
	u    [32]byte
}

func mouseInput(flags uint32) e2eInput {
	in := e2eInput{kind: 0}
	*(*uint32)(unsafe.Pointer(&in.u[12])) = flags // MOUSEINPUT.dwFlags
	return in
}

func keyInput(vk uint16, up bool) e2eInput {
	in := e2eInput{kind: 1}
	*(*uint16)(unsafe.Pointer(&in.u[0])) = vk // KEYBDINPUT.wVk
	if up {
		*(*uint32)(unsafe.Pointer(&in.u[4])) = 0x0002 // KEYEVENTF_KEYUP
	}
	return in
}

func sendInputs(t *testing.T, ins ...e2eInput) {
	n, _, err := procSendInputE2E.Call(uintptr(len(ins)), uintptr(unsafe.Pointer(&ins[0])), unsafe.Sizeof(ins[0]))
	if int(n) != len(ins) {
		t.Errorf("SendInput sent %d of %d: %v", n, len(ins), err)
	}
}

// clickAt presses a button at a point of the window's client area, in
// its pixels.
func clickAt(t *testing.T, hwnd uintptr, x, y int32, down, up uint32) {
	pt := struct{ x, y int32 }{x, y}
	procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	procSetCursorPos.Call(uintptr(pt.x), uintptr(pt.y))
	time.Sleep(100 * time.Millisecond)
	sendInputs(t, mouseInput(down), mouseInput(up))
}

const menuE2EPage = `<!doctype html><meta charset="utf-8">
<body style="margin:0;font:28px sans-serif">
<p id="p" style="margin:120px 80px">Hello translation</p>
<script>
window.lcTranslateSelection = (s, x, y, native) => e2eChosen(String(s), x, y, !!native);
window.e2eSelect = () => {
  const p = document.getElementById('p');
  const r = document.createRange();
  r.selectNodeContents(p);
  const sel = getSelection();
  sel.removeAllRanges();
  sel.addRange(r);
  const b = p.getBoundingClientRect();
  e2eSelected(sel.toString(), b.left + b.width / 2, b.top + b.height / 2, devicePixelRatio);
};
window.addEventListener('load', () => e2eLoaded());
</script>`

type menuE2EResult struct {
	text     string
	x, y     float64
	native   bool
	names    []string
	inserted int
}

func TestTranslateMenuEndToEnd(t *testing.T) {
	if os.Getenv("LOCALCODE_MENU_E2E") == "" {
		t.Skip("LOCALCODE_MENU_E2E is not set: this clicks on the desktop (gui-menu-e2e.yml)")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	w := webview.New(false)
	defer w.Destroy()
	w.SetTitle("localcode translate menu e2e")
	w.SetSize(900, 600, webview.HintNone)
	hwnd := uintptr(w.Window())

	loaded := make(chan struct{}, 1)
	type point struct{ x, y, scale float64 }
	selected := make(chan point, 1)
	chosen := make(chan menuE2EResult, 1)
	if err := w.Bind("e2eLoaded", func() { loaded <- struct{}{} }); err != nil {
		t.Fatal(err)
	}
	if err := w.Bind("e2eSelected", func(text string, x, y, scale float64) {
		if text != "Hello translation" {
			t.Errorf("the page selected %q", text)
		}
		selected <- point{x, y, scale}
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Bind("e2eChosen", func(text string, x, y float64, native bool) {
		// On the window's thread, as menuRequested was: menuSeen is read
		// where it was written.
		chosen <- menuE2EResult{text, x, y, native, append([]string(nil), menuSeen.names...), menuSeen.inserted}
	}); err != nil {
		t.Fatal(err)
	}
	installTranslateMenu(w)
	if menuEnv == 0 || menuEval == nil {
		t.Fatalf("the menu was not installed; see %s", filepath.Join(os.Getenv("LOCALAPPDATA"), "localcode", "gui-frame.log"))
	}
	// An access key no item of WebView2's own has, so one key press
	// chooses this item and nothing else.
	menuLabel = "&Zq translate"

	var res menuE2EResult
	var at point
	failure := ""
	go func() {
		defer w.Dispatch(w.Terminate)
		fail := func(f string, a ...any) { failure = fmt.Sprintf(f, a...) }
		select {
		case <-loaded:
		case <-time.After(60 * time.Second):
			fail("the page did not load in 60s")
			return
		}
		// A click on an empty part of the page first, so the window is the
		// one the keyboard goes to. Then the selection, which that click
		// would have cleared.
		procSetForegroundE2.Call(hwnd)
		clickAt(t, hwnd, 20, 20, 0x0002, 0x0004) // left down, up
		time.Sleep(300 * time.Millisecond)
		w.Dispatch(func() { w.Eval("e2eSelect()") })
		select {
		case at = <-selected:
		case <-time.After(10 * time.Second):
			fail("the page did not select its text")
			return
		}
		time.Sleep(300 * time.Millisecond)
		cx, cy := int32(math.Round(at.x*at.scale)), int32(math.Round(at.y*at.scale))
		clickAt(t, hwnd, cx, cy, 0x0008, 0x0010) // right down, up
		time.Sleep(1500 * time.Millisecond)
		sendInputs(t, keyInput('Z', false), keyInput('Z', true))
		select {
		case res = <-chosen:
		case <-time.After(15 * time.Second):
			fail("the item was not chosen in 15s: the menu did not have it, or Z did not choose it")
			// Whatever is open, closed.
			sendInputs(t, keyInput(0x1B, false), keyInput(0x1B, true))
		}
	}()
	w.SetHtml(menuE2EPage)
	w.Run()

	t.Logf("menu: %q, item at %d; chosen: %q at (%.0f, %.0f), scale %.2f", res.names, res.inserted, res.text, res.x, res.y, at.scale)
	if failure != "" {
		t.Fatal(failure)
	}
	if res.text != "Hello translation" || !res.native {
		t.Errorf("the page was handed %q (native %v)", res.text, res.native)
	}
	copyAt := -1
	for i, n := range res.names {
		if strings.EqualFold(n, "copy") {
			copyAt = i
		}
	}
	if copyAt < 0 || res.inserted != copyAt+1 {
		t.Errorf("the item went in at %d of %q, want right after copy", res.inserted, res.names)
	}
	// The point WebView2 gives is where the menu was opened, in the
	// window's pixels: where the click was, to within a few.
	if wantX, wantY := at.x*at.scale, at.y*at.scale; math.Abs(res.x-wantX) > 4*at.scale || math.Abs(res.y-wantY) > 4*at.scale {
		t.Errorf("the menu point is (%.0f, %.0f), the click was at (%.0f, %.0f)", res.x, res.y, wantX, wantY)
	}
}
