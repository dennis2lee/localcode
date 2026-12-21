//go:build gui

package gui

import (
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The status messages carry file paths and error text from arbitrary
// tools and config files. A raw quote, backslash or newline in one of
// those would end the JavaScript string early and turn the update into a
// syntax error — and because Eval reports nothing back, the result is a
// splash screen frozen on whatever it last said, with no clue why.
func TestJSCallQuotesItsArgument(t *testing.T) {
	for _, arg := range []string{
		`connecting to MCP server "weird"`,
		`C:\Users\you\.localcode\config.json`,
		"line one\nline two",
		`</script><script>alert(1)</script>`,
	} {
		got := jsCall("lcStatus", arg)
		if strings.Contains(got, "\n") {
			t.Errorf("a newline survived into the call for %q: %s", arg, got)
		}
		// The argument has to appear exactly once, as a quoted literal:
		// a bare copy of it would mean the quoting did not happen.
		if strings.Contains(got, arg) && strings.ContainsAny(arg, "\"\\\n") {
			t.Errorf("argument %q reached the call unescaped: %s", arg, got)
		}
	}
}

// The splash is shown by navigating to a data: URL, so every byte of it
// has to survive being a URL. An unencoded '#' would truncate the
// document at that point, and the icon's own markup is full of them.
func TestSplashDataURLRoundTrips(t *testing.T) {
	html := splashHTML()
	// A '#', not a particular one. This asked for #58a6ff, a colour the
	// icon was redrawn out of, so the test failed on its own premise and
	// the package it lives in reported FAIL whatever else was true —
	// which is how a new test in it can pass and be invisible. What the
	// round trip needs is that there is a '#' to survive at all, and
	// logo_test.go is where the artwork itself is pinned.
	if !strings.Contains(html, "#") {
		t.Fatal("test premise broken: the document should contain a '#' to encode")
	}

	raw := dataURL(html)
	const prefix = "data:text/html;charset=utf-8,"
	if !strings.HasPrefix(raw, prefix) {
		t.Fatalf("missing data URL prefix: %.40s", raw)
	}
	decoded, err := url.PathUnescape(strings.TrimPrefix(raw, prefix))
	if err != nil {
		t.Fatalf("the encoded document is not valid percent-encoding: %v", err)
	}
	if decoded != html {
		t.Error("the document did not survive the round trip through a data URL")
	}
}

// Two things have to be in the page for it to do its job: the artwork,
// so the window is recognisably what was clicked, and the hooks Go calls
// to report progress into it.
func TestSplashCarriesTheLogoAndTheProgressHooks(t *testing.T) {
	html := splashHTML()
	if !strings.Contains(html, "<svg") {
		t.Error("splash is missing the logo")
	}
	// The hooks are named with their definition, not by name alone.
	// "lcStatus" also appears inside "lcStatusX", so a renamed hook kept
	// this green while the Eval that reaches for it found nothing — and
	// a webview Eval that finds nothing says nothing.
	for _, hook := range []string{"lcStatus", "lcVersion"} {
		if !strings.Contains(live(html), "window."+hook+" = ") {
			t.Errorf("splash defines no %s, so the Go side's jsCall(%q, ...) reaches nothing", hook, hook)
		}
	}
}

// And what Go calls is what the page defines.
//
// Two lists that have to agree and had nothing making them: the names
// are string literals in gui.go and text in the page, and the only thing
// that would notice them drifting apart is a person watching a splash
// that has quietly stopped updating.
func TestEveryHookGoCallsIsDefinedOnTheSplash(t *testing.T) {
	called, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatalf("read gui.go: %v", err)
	}
	found := regexp.MustCompile(`jsCall\("(\w+)"`).FindAllStringSubmatch(string(called), -1)
	if len(found) == 0 {
		t.Fatal("no jsCall in gui.go; this test no longer reads what it thinks it reads")
	}
	html := splashHTML()
	seen := map[string]bool{}
	for _, m := range found {
		hook := m[1]
		if seen[hook] {
			continue
		}
		seen[hook] = true
		if !strings.Contains(live(html), "window."+hook+" = ") {
			t.Errorf("gui.go calls %s and the splash does not define it", hook)
		}
	}
}

// The first screen names no version.
//
// It used to name this shell's own, which is the wrong one whenever this
// shell is not what will run: where it cannot replace itself it hands
// over to a newer copy, and until that happened the window named the
// version it was about to stop being. The label stays, empty, for the
// handoff to fill in — see the test below, which is the only moment a
// number here is worth anything.
func TestTheFirstScreenNamesNoVersion(t *testing.T) {
	html := splashHTML()
	if strings.Contains(html, `id="version">v`) {
		t.Error("the splash renders a version before anything has said which one will run")
	}
	if !strings.Contains(html, `id="version"></span>`) {
		t.Error("the version label is not empty, or is no longer an element a handoff can write into")
	}
}

// The version on the splash is the shell's own, and after a startup
// handoff the shell is the copy being replaced. The window said
// v0.108.1 above a status line that said "starting localcode 0.109.0",
// and the version is what anybody looks at to see whether the update
// took. So the label has an id and a function that writes to it.
func TestTheSplashVersionCanBeCorrected(t *testing.T) {
	html := splashHTML()
	if !strings.Contains(html, `id="version"`) {
		t.Error("the version label has no id, so nothing can correct it")
	}
	// With the assignment, so that a hook renamed to lcVersionX fails
	// here rather than passing on the shared prefix.
	if !strings.Contains(live(html), "window.lcVersion = ") {
		t.Error("the splash defines no lcVersion, so a handoff cannot say which version is coming up")
	}
	// And the call Go makes has to name that function.
	if got := jsCall("lcVersion", "v0.109.0"); !strings.Contains(got, "lcVersion") || !strings.Contains(got, "v0.109.0") {
		t.Errorf("jsCall built %q", got)
	}
}

// A start that fails is shown on a page of its own, not by a call into
// the splash. The call was lost whenever it landed before the splash had
// loaded, which a start failing at once on a new install does: the
// window said "starting" for good over a start that had ended.
func TestAFailureIsAPageNotACall(t *testing.T) {
	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatalf("read gui.go: %v", err)
	}
	code := live(string(src))
	if strings.Contains(code, `jsCall("lcFailed"`) {
		t.Error("gui.go still shows a failure by a call into the splash, which is lost before the splash loads")
	}
	if !strings.Contains(code, "w.Navigate(page)") || !strings.Contains(code, "dataURL(failedHTML(") {
		t.Error("gui.go does not navigate to the failure page")
	}
}

// The failure page says why, as text that cannot run, with the address in
// it a link to the browser, and a Close button for a window that has no
// frame to close it by.
func TestTheFailurePageSaysWhyAndCanBeClosed(t *testing.T) {
	reason := `no config found at any of: C:\Users\jim\.localcode\config.json. Write it with one provider (https://github.com/dennis2lee/localcode#first-run). <script>x</script> & "q"`
	page := failedHTML(reason, "v1.2.3")
	if !strings.Contains(page, `<body class="failed">`) {
		t.Error("the failure page is not drawn as a failure")
	}
	if strings.Contains(page, "<script>x</script>") {
		t.Error("the reason reached the page as markup")
	}
	if !strings.Contains(page, `C:\Users\jim\.localcode\config.json`) || !strings.Contains(page, "&amp; &#34;q&#34;") {
		t.Error("the reason is not on the page as text")
	}
	link := `<a href="https://github.com/dennis2lee/localcode#first-run" target="_blank" rel="noopener">https://github.com/dennis2lee/localcode#first-run</a>).`
	if !strings.Contains(page, link) {
		t.Errorf("the address is not a link that leaves the sentence's punctuation outside it")
	}
	if !strings.Contains(page, `id="version">v1.2.3</span>`) {
		t.Error("the failure page lost the version a handoff had shown")
	}
	if !strings.Contains(page, `<button id="close"`) || !strings.Contains(live(page), "close.addEventListener('click', () => window.lcWindowCommand('close'))") {
		t.Error("the failure page has no Close button working the window's close")
	}
	// It starts hidden, for the windows that have their own close, and is
	// shown where lcWindowCommand is bound.
	if !strings.Contains(live(page), "close.hidden = false;") {
		t.Error("the Close button is never shown")
	}
	if !strings.Contains(live(page), "window.lcOpenExternal(a.href)") {
		t.Error("a link on the failure page does nothing in the macOS window, which opens links only through lcOpenExternal")
	}
	if strings.Contains(splashHTML(), `<body class="failed">`) {
		t.Error("the first splash is drawn as a failure")
	}
}

// The splash draws the window's buttons where the window has none, by the
// same test as the Web UI: whether lcWindowCommand is bound. And it is
// loaded after the binding, since a page sees only bindings made before
// it loads.
func TestTheSplashDrawsTheWindowButtonsWhereThereIsNoFrame(t *testing.T) {
	page := live(splashHTML())
	if !strings.Contains(page, "if (typeof window.lcWindowCommand === 'function') {") {
		t.Error("the splash does not test for lcWindowCommand")
	}
	for _, id := range []string{"splash-minimize", "splash-maximize", "splash-close"} {
		if !strings.Contains(page, `id="`+id+`"`) {
			t.Errorf("the splash has no %s button", id)
		}
	}
	if !strings.Contains(page, "window.lcWindowCommand('drag')") {
		t.Error("the splash cannot be dragged")
	}
	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatalf("read gui.go: %v", err)
	}
	code := live(string(src))
	bind := strings.Index(code, `w.Bind("lcWindowCommand"`)
	nav := strings.Index(code, "w.Navigate(dataURL(splashHTML()))")
	if bind < 0 || nav < 0 || nav < bind {
		t.Errorf("the splash is loaded before lcWindowCommand is bound (bind at %d, navigate at %d)", bind, nav)
	}
}

// What the splash says is sent again until the start is over, so a step
// sent before the splash loaded is shown once it has.
func TestTheSplashIsToldAgainUntilTheStartIsOver(t *testing.T) {
	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatalf("read gui.go: %v", err)
	}
	code := live(string(src))
	for _, want := range []string{
		"time.NewTicker(splashResend)",
		"defer close(startDone)",
		"splashFinal = true",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("gui.go has no %q", want)
		}
	}
	// What the ticker does on each tick, not only that a ticker exists:
	// progress sends the same call, so the call alone proves nothing.
	if !regexp.MustCompile(`case <-t\.C:\s*toWindow\(sendSplash\)`).MatchString(code) {
		t.Error("the ticker does not send the splash its step again")
	}
	// The resending outlives a window closed during the start, so what it
	// sends stops at the end of the window's loop, before the window is
	// destroyed.
	run := strings.Index(code, "w.Run()")
	gone := strings.Index(code, "windowGone = true")
	if run < 0 || gone < run {
		t.Error("nothing stops the window calls once the window's loop has ended")
	}
	if splashResend <= 0 || splashResend > time.Second {
		t.Errorf("splashResend is %s", splashResend)
	}
}

// Each step of the start, and how it ended, goes to the Windows window's
// log as well as to the splash: a start that stalled on somebody's machine
// can otherwise be told about only by what they remember the splash said.
func TestTheStartIsLogged(t *testing.T) {
	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatalf("read gui.go: %v", err)
	}
	code := live(string(src))
	for _, want := range []string{
		`startLog("start: %s (%d ms)", msg,`,
		`startLog("start: failed after %d ms: %v",`,
		`startLog("start: serving after %d ms",`,
	} {
		if !strings.Contains(code, want) {
			t.Errorf("gui.go does not log %q", want)
		}
	}
	win, err := os.ReadFile("chrome_windows.go")
	if err != nil {
		t.Fatalf("read chrome_windows.go: %v", err)
	}
	if !strings.Contains(live(string(win)), "func startLog(format string, args ...any) { frameLog(format, args...) }") {
		t.Error("the Windows startLog does not write to gui-frame.log")
	}
}
