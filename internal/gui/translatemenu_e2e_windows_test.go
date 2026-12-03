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
// in the page and in a text box (the prompt box's case), a real right
// click on it, and the item chosen from the menu WebView2 draws with its
// access key, as a person's keyboard would.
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
<p id="p" style="margin:120px 80px 40px">Hello translation</p>
<textarea id="ta" style="margin:0 80px;width:600px;height:60px;font:28px Consolas, monospace;padding:4px;border:1px solid #888">Hello prompt box</textarea>
<script>
window.lcTranslateSelection = (s, x, y, native) => e2eChosen(String(s), x, y, !!native);
window.e2eSelect = (which) => {
  const sel = getSelection();
  sel.removeAllRanges();
  if (which === 'ta') {
    // Part of a text box's text: the page's own selection reads empty
    // there, and only the menu's target knows what is selected.
    const ta = document.getElementById('ta');
    ta.focus();
    ta.setSelectionRange(6, 12);
    const cs = getComputedStyle(ta);
    const c = document.createElement('canvas').getContext('2d');
    c.font = cs.font;
    const b = ta.getBoundingClientRect();
    const x = b.left + parseFloat(cs.borderLeftWidth) + parseFloat(cs.paddingLeft) + c.measureText('Hello ').width + c.measureText('prompt').width / 2;
    const y = b.top + parseFloat(cs.borderTopWidth) + parseFloat(cs.paddingTop) + 17;
    e2eSelected(ta.value.slice(ta.selectionStart, ta.selectionEnd), x, y, devicePixelRatio);
    return;
  }
  const p = document.getElementById('p');
  const r = document.createRange();
  r.selectNodeContents(p);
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

	type point struct {
		text        string
		x, y, scale float64
	}
	cases := []struct{ which, want string }{
		{"p", "Hello translation"},
		{"ta", "prompt"},
	}
	loaded := make(chan struct{}, 1)
	selected := make(chan point, 1)
	chosen := make(chan menuE2EResult, 1)
	if err := w.Bind("e2eLoaded", func() { loaded <- struct{}{} }); err != nil {
		t.Fatal(err)
	}
	if err := w.Bind("e2eSelected", func(text string, x, y, scale float64) {
		selected <- point{text, x, y, scale}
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

	res := make([]menuE2EResult, len(cases))
	at := make([]point, len(cases))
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
		for i, c := range cases {
			w.Dispatch(func() { w.Eval(fmt.Sprintf("e2eSelect(%q)", c.which)) })
			select {
			case at[i] = <-selected:
			case <-time.After(10 * time.Second):
				fail("%s: the page did not select its text", c.which)
				return
			}
			if at[i].text != c.want {
				fail("%s: the page selected %q, want %q", c.which, at[i].text, c.want)
				return
			}
			time.Sleep(300 * time.Millisecond)
			cx, cy := int32(math.Round(at[i].x*at[i].scale)), int32(math.Round(at[i].y*at[i].scale))
			clickAt(t, hwnd, cx, cy, 0x0008, 0x0010) // right down, up
			time.Sleep(1500 * time.Millisecond)
			sendInputs(t, keyInput('Z', false), keyInput('Z', true))
			select {
			case res[i] = <-chosen:
			case <-time.After(15 * time.Second):
				fail("%s: the item was not chosen in 15s: the menu did not have it, or Z did not choose it", c.which)
				// Whatever is open, closed.
				sendInputs(t, keyInput(0x1B, false), keyInput(0x1B, true))
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
	}()
	w.SetHtml(menuE2EPage)
	w.Run()

	for i, c := range cases {
		t.Logf("%s: menu %q, item at %d; chosen %q at (%.0f, %.0f), scale %.2f", c.which, res[i].names, res[i].inserted, res[i].text, res[i].x, res[i].y, at[i].scale)
	}
	if failure != "" {
		t.Fatal(failure)
	}
	for i, c := range cases {
		r := res[i]
		if r.text != c.want || !r.native {
			t.Errorf("%s: the page was handed %q (native %v), want %q", c.which, r.text, r.native, c.want)
		}
		copyAt := -1
		for j, n := range r.names {
			if strings.EqualFold(n, "copy") {
				copyAt = j
			}
		}
		if copyAt < 0 || r.inserted != copyAt+1 {
			t.Errorf("%s: the item went in at %d of %q, want right after copy", c.which, r.inserted, r.names)
		}
		// The point WebView2 gives is where the menu was opened, in the
		// window's pixels: where the click was, to within a few.
		p := at[i]
		if wantX, wantY := p.x*p.scale, p.y*p.scale; math.Abs(r.x-wantX) > 4*p.scale || math.Abs(r.y-wantY) > 4*p.scale {
			t.Errorf("%s: the menu point is (%.0f, %.0f), the click was at (%.0f, %.0f)", c.which, r.x, r.y, wantX, wantY)
		}
	}
}
