//go:build gui && darwin

package gui

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	webview "github.com/webview/webview_go"
)

// The Translate item end to end, in a real WKWebView window: text
// selected in the page and in a text box, a right click on it, and the
// item WebKit's menu was given chosen. Then a right click on a word with
// nothing selected, which WebKit selects first, and one on nothing. This is what shows that WebKit
// calls the hook the item is added in, and that its Copy is named and
// enabled as translatemenu_darwin.go reads it: neither is in a header.
//
// The click is an event made in the process and handed to the window,
// which needs no Accessibility trust. The item is chosen by the hook
// itself (translateMenuAutoChoose), half a second after the menu opens.
// test/gui-macos-e2e/ci.sh does the same in the real program with a real
// mouse.
//
// Skipped unless LOCALCODE_MENU_E2E is set: it opens a window and a
// menu on the screen.

// AppKit runs on the main thread only. With LOCALCODE_MENU_E2E set, the
// tests run beside it, and what must run there is handed to it.
func init() { runtime.LockOSThread() }

var onMainThread = make(chan func())

func TestMain(m *testing.M) {
	if os.Getenv("LOCALCODE_MENU_E2E") == "" {
		os.Exit(m.Run())
	}
	done := make(chan int, 1)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-onMainThread:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

const macMenuE2EPage = `<!doctype html><meta charset="utf-8">
<body style="margin:0;font:28px Menlo, monospace">
<p id="p" style="margin:60px 80px">Hello translation</p>
<textarea id="ta" style="margin:20px 80px;width:600px;height:60px;font:28px Menlo, monospace;padding:4px;border:1px solid #888">Hello prompt box</textarea>
<script>
let opened = null;
document.addEventListener('contextmenu', (e) => {
  const t = e.target;
  opened = t.tagName === 'TEXTAREA' ? t.value.slice(t.selectionStart, t.selectionEnd) : String(getSelection());
}, true);
window.lcTranslateMenuChosen = () => e2eChosen(String(opened));
window.e2eSelect = (which) => {
  getSelection().removeAllRanges();
  if (which === 'p') {
    const p = document.getElementById('p');
    const r = document.createRange();
    r.selectNodeContents(p);
    getSelection().addRange(r);
    const b = r.getBoundingClientRect();
    e2ePoint(b.left + b.width / 2, b.top + b.height / 2);
    return;
  }
  if (which === 'ta') {
    const ta = document.getElementById('ta');
    ta.focus();
    ta.setSelectionRange(6, 12);
    const cs = getComputedStyle(ta);
    const c = document.createElement('canvas').getContext('2d');
    c.font = cs.font;
    const b = ta.getBoundingClientRect();
    const x = b.left + parseFloat(cs.borderLeftWidth) + parseFloat(cs.paddingLeft) + c.measureText('Hello ').width + c.measureText('prompt').width / 2;
    const y = b.top + parseFloat(cs.borderTopWidth) + parseFloat(cs.paddingTop) + 17;
    e2ePoint(x, y);
    return;
  }
  document.activeElement && document.activeElement.blur && document.activeElement.blur();
  if (which === 'word') {
    // Nothing selected, and the click on a word: WebKit selects the word
    // before the menu opens, as it does for Look Up.
    const r = document.createRange();
    const text = document.getElementById('p').firstChild;
    r.setStart(text, 0);
    r.setEnd(text, 5);
    const b = r.getBoundingClientRect();
    e2ePoint(b.left + b.width / 2, b.top + b.height / 2);
    return;
  }
  e2ePoint(30, 560);
};
window.addEventListener('load', () => e2eLoaded());
</script>`

func TestTranslateMenuEndToEndOnMacOS(t *testing.T) {
	if os.Getenv("LOCALCODE_MENU_E2E") == "" {
		t.Skip("LOCALCODE_MENU_E2E is not set: this opens a window and a menu on the screen")
	}
	type seen struct {
		chosen string
		ids    []string
		at     int
	}
	cases := []struct {
		which, want string
	}{
		{"p", "Hello translation"},
		{"ta", "prompt"},
		{"word", "Hello"},
		{"none", ""},
	}
	results := make([]seen, len(cases))
	failure := ""
	finished := make(chan struct{})
	onMainThread <- func() {
		defer close(finished)
		w := webview.New(false)
		defer w.Destroy()
		w.SetTitle("localcode translate menu e2e")
		w.SetSize(900, 600, webview.HintNone)
		loaded := make(chan struct{}, 1)
		point := make(chan [2]float64, 1)
		chosen := make(chan string, 1)
		// On the main thread, not the test's goroutine: a failure here is
		// recorded, not t.Fatal'd.
		for name, fn := range map[string]any{
			"e2eLoaded": func() { loaded <- struct{}{} },
			"e2ePoint":  func(x, y float64) { point <- [2]float64{x, y} },
			"e2eChosen": func(text string) { chosen <- text },
		} {
			if err := w.Bind(name, fn); err != nil {
				failure = fmt.Sprintf("binding %s: %v", name, err)
				return
			}
		}
		installTranslateMenu(w)
		translateMenuAutoChoose(true)
		defer translateMenuAutoChoose(false)
		win := w.Window()

		go func() {
			defer w.Dispatch(w.Terminate)
			fail := func(f string, a ...any) { failure = fmt.Sprintf(f, a...) }
			select {
			case <-loaded:
			case <-time.After(60 * time.Second):
				fail("the page did not load in 60s")
				return
			}
			for i, c := range cases {
				w.Dispatch(func() { w.Eval(fmt.Sprintf("e2eSelect(%q)", c.which)) })
				var at [2]float64
				select {
				case at = <-point:
				case <-time.After(10 * time.Second):
					fail("%s: the page did not select its text", c.which)
					return
				}
				time.Sleep(300 * time.Millisecond)
				w.Dispatch(func() { translateMenuRightClick(win, at[0], at[1]) })
				if c.want != "" {
					select {
					case results[i].chosen = <-chosen:
					case <-time.After(15 * time.Second):
						fail("%s: the item was not chosen in 15s", c.which)
						return
					}
				} else {
					// Nothing to choose: the menu opens without the item and
					// closes itself.
					time.Sleep(2 * time.Second)
				}
				results[i].ids, results[i].at = translateMenuSeen()
				time.Sleep(500 * time.Millisecond)
			}
		}()
		w.SetHtml(macMenuE2EPage)
		w.Run()
	}
	<-finished

	for i, c := range cases {
		r := results[i]
		t.Logf("%s: menu %q, item at %d, chosen %q", c.which, r.ids, r.at, r.chosen)
	}
	if failure != "" {
		t.Fatal(failure)
	}
	for i, c := range cases {
		r := results[i]
		if r.chosen != c.want {
			t.Errorf("%s: the page was handed %q, want %q", c.which, r.chosen, c.want)
		}
		copyAt := -1
		for j, id := range r.ids {
			if id == "WKMenuItemIdentifierCopy" {
				copyAt = j
			}
		}
		if c.want != "" && (copyAt < 0 || r.at != copyAt+1) {
			t.Errorf("%s: the item went in at %d of %q, want right after Copy", c.which, r.at, r.ids)
		}
		if c.want == "" && r.at != -1 {
			t.Errorf("%s: a menu with nothing selected got the item, at %d of %q", c.which, r.at, r.ids)
		}
	}
}
