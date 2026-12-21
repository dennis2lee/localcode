//go:build gui

package gui

import (
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"localcode/internal/starthelp"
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
	var called []byte
	for _, f := range []string{"gui.go", "splashstate.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		called = append(called, b...)
	}
	found := regexp.MustCompile(`jsCall\("(\w+)"`).FindAllStringSubmatch(string(called), -1)
	if len(found) == 0 {
		t.Fatal("no jsCall in gui.go or splashstate.go; this test no longer reads what it thinks it reads")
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
// the splash: a call does nothing when it runs before the splash's own
// script has. splashstate_test.go checks what fail does; this checks that
// both ways a start can fail in Launch go through it.
func TestAFailureIsAPageNotACall(t *testing.T) {
	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatalf("read gui.go: %v", err)
	}
	code := live(string(src))
	if strings.Contains(code, "lcFailed") {
		t.Error("gui.go still shows a failure by a call into the splash")
	}
	// Every failed attempt returns its error to startLoop, which hands it
	// to failed, which shows the page, with help or without.
	if !strings.Contains(code, "startLoop(attempt, failed, again, retry, ended)") {
		t.Error("Launch's start does not go through startLoop")
	}
	for _, call := range []string{"splash.fail(err.Error(), nil)", "splash.fail(err.Error(), &help)"} {
		if !strings.Contains(code, call) {
			t.Errorf("failed does not show the failure page: no %s", call)
		}
	}
	if strings.Contains(code, "splash.fail(") && strings.Count(code, "splash.fail(") != 2 {
		t.Errorf("splash.fail is called %d times; only failed shows a failure", strings.Count(code, "splash.fail("))
	}
}

// The failure page says why, as text that cannot run, with the address in
// it a link to the browser, and a Close button for a window that has no
// frame to close it by. What the page's script does with the buttons and
// links is test/webui/splash.test.js; this is the markup and the style it
// works on.
func TestTheFailurePageSaysWhyAndCanBeClosed(t *testing.T) {
	reason := `no config found at any of: C:\Users\jim\.localcode\config.json. Write it with one provider (https://github.com/dennis2lee/localcode#first-run). <script>x</script> & "q"`
	page := failedHTML(reason, "v1.2.3", nil)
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
	if !strings.Contains(page, `<button id="close" title="close LocalCode" hidden>Close</button>`) {
		t.Error("the failure page has no Close button, hidden until the script shows it")
	}
	// The style the script's hidden flags rely on: hidden means not drawn
	// (the macOS window, which binds no lcWindowCommand, would otherwise
	// show buttons that do nothing), and the Close button is drawn only on
	// a failure.
	css := live(page)
	for _, rule := range []string{
		"#bar[hidden], #close[hidden] { display: none; }",
		".actions button { display: none;",
		"body.failed .actions button:not([hidden]) { display: block; }",
		"body.failed #status { color: #e0796a; white-space: pre-wrap; height: auto; text-align: left; user-select: text; cursor: text;",
		"overflow-wrap: anywhere; text-overflow: clip; overflow-y: auto; max-height: 50vh; }",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("the page's style has no %q", rule)
		}
	}
	if strings.Contains(splashHTML(), `<body class="failed">`) {
		t.Error("the first splash is drawn as a failure")
	}
	if !strings.Contains(page, "<script>\n"+splashJS+"</script>") {
		t.Error("the page does not carry splash.js whole")
	}
}

// With help, the failure page says what is wrong first, then the steps,
// then the reason as details, as text that cannot run, with the addresses
// in it links; and it draws the two buttons only where the help offers
// them. Without help it is the page it was.
func TestTheFailurePageSaysWhatToDo(t *testing.T) {
	help := &starthelp.Help{
		Title:  `config.json has <b>2</b> mistakes`,
		Steps:  []string{`Line 2 of C:\Users\jim\.localcode\config.json: profile "m" <script>x</script>`, "See " + starthelp.ExampleURL + ".", "Save the file and press Try again."},
		Folder: `C:\Users\jim\.localcode`,
		Retry:  true,
	}
	page := failedHTML("invalid config: 2 problems", "v1.2.3", help)
	for _, want := range []string{
		`<body class="failed helped">`,
		`<h2 id="title">config.json has &lt;b&gt;2&lt;/b&gt; mistakes</h2>`,
		`<li>Line 2 of C:\Users\jim\.localcode\config.json: profile &#34;m&#34; &lt;script&gt;x&lt;/script&gt;</li>`,
		`<li>See <a href="` + starthelp.ExampleURL + `" target="_blank" rel="noopener">` + starthelp.ExampleURL + `</a>.</li>`,
		`<div id="details">Details</div></div><div id="status">invalid config: 2 problems</div>`,
		`<button id="open" title="open the folder the config file is in" hidden>Open the folder</button>`,
		`<button id="again" title="read the config again and start" hidden>Try again</button>`,
		`<button id="close" title="close LocalCode" hidden>Close</button>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s", want)
		}
	}
	if strings.Contains(page, "<script>x</script>") || strings.Contains(page, "<b>2</b>") {
		t.Error("help reached the page as markup")
	}
	// Open the folder, Try again, Close: in that order.
	if o, a, c := strings.Index(page, `id="open"`), strings.Index(page, `id="again"`), strings.Index(page, `id="close"`); !(o < a && a < c) {
		t.Errorf("buttons out of order: open %d, again %d, close %d", o, a, c)
	}

	noFolder := *help
	noFolder.Folder, noFolder.Retry = "", false
	page = failedHTML("x", "", &noFolder)
	if strings.Contains(page, `id="open"`) || strings.Contains(page, `id="again"`) || !strings.Contains(page, `id="close"`) {
		t.Error("buttons drawn that the help does not offer")
	}
	page = failedHTML("x", "", nil)
	for _, unwanted := range []string{`class="failed helped"`, `id="help"`, `id="open"`, `id="again"`} {
		if strings.Contains(page, unwanted) {
			t.Errorf("a failure without help has %s", unwanted)
		}
	}
	// The page's style: the two buttons are drawn as Close is, shown by
	// the script only where the window bound what they call.
	css := live(failedHTML("x", "", help))
	for _, rule := range []string{
		".actions button { display: none;",
		"body.failed .actions button:not([hidden]) { display: block; }",
		"body.helped { justify-content: flex-start; overflow-y: auto;",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("the page's style has no %q", rule)
		}
	}
}

// The splash has the window's buttons to draw where the window has none,
// and it is loaded after the binding that says so, since a page sees only
// bindings made before it loads.
func TestTheSplashDrawsTheWindowButtonsWhereThereIsNoFrame(t *testing.T) {
	page := splashHTML()
	for _, el := range []string{
		`<div id="bar" hidden>`,
		`<div class="drag"></div>`,
		`<button id="splash-minimize" title="minimise" data-cmd="minimize">`,
		`<button id="splash-maximize" title="maximise / restore" data-cmd="maximize">`,
		`<button id="splash-close" class="close" title="close" data-cmd="close">`,
	} {
		if !strings.Contains(page, el) {
			t.Errorf("the splash has no %s", el)
		}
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

// Launch's side of the resending and of the window's end, which
// splashstate_test.go cannot see: the resending runs for as long as the
// start, the start's success ends it before the Web UI is loaded, every
// call into the window goes through windowCalls, and the calls end when
// the window's loop does.
func TestLaunchWiresTheSplashAndTheWindowCalls(t *testing.T) {
	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatalf("read gui.go: %v", err)
	}
	code := live(string(src))
	for _, want := range []string{
		"calls := &windowCalls{post: w.Dispatch}",
		"splash := &splashState{dispatch: calls.dispatch, eval: w.Eval, navigate: w.Navigate}",
		"splash.step(msg)",
		"setVersion := splash.setVersion",
		"handler, err := start(progress, setVersion, reload)",
		"go splash.keepTelling(splashResend, startDone)",
		"defer close(startDone)",
		"startRDP(w, calls.dispatch)",
		"nudgeScale(w, calls.dispatch)",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("gui.go has no %q", want)
		}
	}
	if n := strings.Count(code, "w.Dispatch"); n != 1 {
		t.Errorf("gui.go names w.Dispatch %d times; once, as windowCalls' post, is the only safe use", n)
	}
	over := strings.Index(code, "splash.over()")
	app := strings.Index(code, "w.Navigate(origin)")
	if over < 0 || app < 0 || over > app {
		t.Error("the resending is not ended before the window leaves the splash for the Web UI")
	}
	run := strings.Index(code, "w.Run()")
	end := strings.Index(code, "calls.end()")
	if run < 0 || end < run {
		t.Error("nothing ends the window calls once the window's loop has ended")
	}
	if splashResend <= 0 || splashResend > time.Second {
		t.Errorf("splashResend is %s", splashResend)
	}
	// webview_go's Bind reads its slot index after unlocking, as Dispatch
	// does, and takes no lock of windowCalls': every Bind has to have run
	// before Launch starts a goroutine.
	launch := code[strings.Index(code, "func Launch("):]
	firstGo := strings.Index(launch, "\n\tgo ")
	if firstGo < 0 || !strings.HasPrefix(launch[firstGo:], "\n\tgo splash.keepTelling(") {
		t.Error("the first goroutine Launch starts is no longer the splash's resending; check that every Bind still runs before it")
	}
	for _, binder := range []string{`w.Bind("lcWindowCommand"`, `w.Bind("lcClipboardWrite"`, `w.Bind("lcStartAgain"`, `w.Bind("lcOpenFolder"`, "routeNewWindows(w)", "installTranslateMenu(w)", "startRDP(w, calls.dispatch)"} {
		if at := strings.Index(launch, binder); at < 0 || at > firstGo {
			t.Errorf("%s does not run before Launch's first goroutine", binder)
		}
	}
	if body := launch[:strings.Index(launch, "\n}\n")]; strings.LastIndex(body, "w.Bind(") > firstGo {
		t.Error("a Bind in Launch runs after its first goroutine")
	}
	// Each attempt reads what the config says about where to start before
	// it binds the address, and binds it before the daemon is built.
	attempt := launch[strings.Index(launch, "attempt := func() error {"):]
	if p, b, s := strings.Index(attempt, "listen, err := prepare()"), strings.Index(attempt, "bindWindow(listen)"), strings.Index(attempt, "start(progress, setVersion, reload)"); p < 0 || !(p < b && b < s) {
		t.Errorf("an attempt does not prepare, bind and start in that order: %d %d %d", p, b, s)
	}
	// Try again clears the failure it answers: a window closed during the
	// next attempt returns what a close during the first start returned.
	if body := launch[strings.Index(launch, "again := func() {"):]; !strings.Contains(body[:strings.Index(body, "\n\t}\n")], "setStartErr(nil)") {
		t.Error("Try again leaves the failure it answers as the start's error")
	}
	// A start that succeeds after Try again leaves no error from the
	// attempt before it for Launch to return when the window closes.
	if ok, served := strings.Index(attempt, "setStartErr(nil)"), strings.Index(attempt, "remember()"); ok < 0 || served < ok {
		t.Error("a successful attempt does not clear the error of the one before it")
	}
	// The start's milliseconds count from before WebView2 is made.
	if at, made := strings.Index(code, "launched := time.Now()"), strings.Index(code, "w := webview.New(false)"); at < 0 || made < at {
		t.Error("launched is not taken before the webview is made")
	}
	// The remote desktop host posts through the same calls.
	rdpSrc, err := os.ReadFile("rdp_windows.go")
	if err != nil {
		t.Fatalf("read rdp_windows.go: %v", err)
	}
	rdpCode := live(string(rdpSrc))
	if !strings.Contains(rdpCode, "rdp.NewNative(uintptr(w.Window()), dispatch, frameLog)") || strings.Contains(rdpCode, "w.Dispatch") {
		t.Error("the remote desktop host does not post through windowCalls")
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
