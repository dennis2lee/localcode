//go:build gui

package gui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
)

// logoSVG is the application icon, the same artwork the installer puts on
// the desktop, shown on the splash screen so the window that opens is
// recognisably the thing that was clicked. logo_test.go fails the build
// if this copy drifts from build/icon/icon.svg.
//
//go:embed logo.svg
var logoSVG string

// splashHTML is the first thing the window shows, before there is a
// daemon to point it at.
//
// It exists because the window used to take several seconds to appear.
// Starting a daemon means reading config, opening providers, loading
// every session from disk and — the slow part — spawning and handshaking
// with each configured MCP server. All of that happened before the
// window was created, so from outside the app there was nothing at all:
// no window, no icon bouncing, no error. The rational response to that
// is to click the icon again, and now two of them are starting.
//
// So the window comes up immediately with this, and the work reports
// into it. The status line matters more than the logo: "starting" that
// sits unchanged for five seconds is only marginally better than
// nothing, whereas naming the MCP server currently being connected
// makes a slow start legible rather than suspect.
//
// It is a self-contained document with no external references. There is
// no server yet — that is the whole point — so there is nothing to fetch
// a stylesheet or an image from.
// splashHTML is the first screen, and it carries no version.
//
// It used to carry this shell's own, which is the wrong one to show
// whenever it is not the one that will run: where this process cannot
// replace itself it hands over to a newer copy, and until that happened
// the window named the version it was about to stop being. The label is
// still here and still has its id — a handoff fills it in through
// lcVersion the moment it knows what is coming up, which is the only
// moment the number on this screen is worth anything.
func splashHTML() string { return splashDoc("starting", "", false) }

// failedHTML is the splash with the reason a start failed on it, shown by
// navigating to it rather than by a call into the page that is there.
//
// A call into the page is lost when it lands before the page has loaded,
// and a start that fails at once fails before the first splash has
// loaded on a slow first run: the window then said "starting" for good,
// over a start that had already ended. A navigation is not lost.
//
// The page says what to do next, with its address one click away, and
// offers a Close button where the window has no frame of its own. Without
// one, the window on Windows had no way to be closed but Alt+F4 or the
// Task Manager.
func failedHTML(reason, version string) string { return splashDoc(reason, version, true) }

// urlInText finds an address in a failure's text, to make it a link. It
// stops at an entity, which is where a quote or an ampersand was.
var urlInText = regexp.MustCompile(`https?://[^\s<>"'&]+`)

// failureMarkup is a failure's text as HTML: escaped, with each address in
// it a link that opens in the system's browser (see newwindow.go, and the
// click handler in the page). Punctuation after an address ends a
// sentence and is not part of it.
func failureMarkup(reason string) string {
	return urlInText.ReplaceAllStringFunc(html.EscapeString(reason), func(u string) string {
		trail := ""
		for u != "" && strings.ContainsRune(".,;:)", rune(u[len(u)-1])) {
			trail = u[len(u)-1:] + trail
			u = u[:len(u)-1]
		}
		return `<a href="` + u + `" target="_blank" rel="noopener">` + u + `</a>` + trail
	})
}

// splashDoc is the splash: status is its status line (a failure's reason
// when failed), version the label beside the name, empty until a handoff
// knows what is coming up.
func splashDoc(status, version string, failed bool) string {
	statusHTML := html.EscapeString(status)
	bodyClass := ""
	if failed {
		statusHTML = failureMarkup(status)
		bodyClass = ` class="failed"`
	}
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>LocalCode</title>
<style>
  :root { color-scheme: dark; }
  html, body { height: 100%; margin: 0; }
  body {
    background: #16181b;
    color: #f2ede6;
    font: 14px/1.5 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 18px;
    /* The splash is replaced by a navigation, not dismissed by the
       user, so nothing here is interactive and nothing should look
       like it is. */
    user-select: none;
    cursor: default;
  }
  .logo { width: 112px; height: 112px; flex: none; }
  /* The icon is authored at 256px for the installer, and carries width
     and height attributes to say so. Inlined here those attributes win
     over the box it is sitting in, so it drew at full size and overlapped
     the name and status line underneath. Sizing the element itself is
     what overrides them. */
  .logo svg { display: block; width: 100%; height: 100%; }
  h1 { font-size: 22px; font-weight: 600; margin: 0; letter-spacing: 0.01em; }
  .version { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 12px; color: #a09992; }
  .row { display: flex; align-items: baseline; gap: 9px; }
  /* Fixed height and a fixed width so a longer message does not shift
     the logo above it; a splash that jitters while it loads looks less
     finished than one that does not. */
  #status {
    color: #a09992;
    font-size: 12px;
    height: 16px;
    max-width: 420px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-align: center;
  }
  /* An indeterminate bar, not a percentage: the steps take wildly
     different amounts of time (one unreachable MCP server outlasts
     everything else put together), so any number would be a lie. This
     only claims that something is still happening. */
  .track { width: 220px; height: 3px; background: #332c25; border-radius: 2px; overflow: hidden; }
  .track i { display: block; width: 40%; height: 100%; background: #7f97dc; border-radius: 2px; animation: slide 1.3s ease-in-out infinite; }
  @keyframes slide { 0% { transform: translateX(-100%); } 100% { transform: translateX(250%); } }
  @media (prefers-reduced-motion: reduce) {
    .track i { animation: none; width: 100%; opacity: 0.5; }
  }
  /* Failure is shown here rather than thrown away. This binary is
     linked -H windowsgui and has no console, so a startup error printed
     to stderr goes nowhere at all — the window would simply never
     appear, which is exactly the symptom the splash exists to remove. */
  body.failed .track { display: none; }
  /* Selectable, so the reason can be copied into a message to somebody. */
  body.failed #status { color: #e0796a; white-space: pre-wrap; height: auto; text-align: left; user-select: text; cursor: text; }
  body.failed #status a { color: #9fb3ea; cursor: pointer; }
  /* The window's own buttons, for a window whose system frame was taken
     away (Windows): the Web UI draws them once it loads, and until then
     this is the only page there is. Without them a window that could not
     start could not be closed but with Alt+F4 or the Task Manager. */
  #bar { position: fixed; top: 0; left: 0; right: 0; height: 32px; display: flex; }
  #bar[hidden], #close[hidden] { display: none; }
  #bar .drag { flex: 1; }
  #bar button { width: 46px; height: 32px; border: 0; padding: 0; background: transparent; color: #a09992; display: flex; align-items: center; justify-content: center; }
  #bar button:hover { background: #2a2d31; color: #f2ede6; }
  #bar button.close:hover { background: #c42b1c; color: #fff; }
  #bar svg { width: 10px; height: 10px; stroke: currentColor; stroke-width: 1.2; fill: none; }
  #close { display: none; font: inherit; font-size: 13px; color: #f2ede6; background: #2a2d31; border: 1px solid #3a3d42; border-radius: 6px; padding: 6px 18px; }
  #close:hover { background: #34373c; }
  body.failed #close:not([hidden]) { display: block; }
</style>
</head>
<body` + bodyClass + `>
  <div id="bar" hidden>
    <div class="drag"></div>
    <button id="splash-minimize" title="minimise" data-cmd="minimize"><svg viewBox="0 0 10 10"><path d="M0 5.5h10"/></svg></button>
    <button id="splash-maximize" title="maximise / restore" data-cmd="maximize"><svg viewBox="0 0 10 10"><path d="M.5.5h9v9h-9z"/></svg></button>
    <button id="splash-close" class="close" title="close" data-cmd="close"><svg viewBox="0 0 10 10"><path d="M0 0l10 10M10 0L0 10"/></svg></button>
  </div>
  <div class="logo">` + logoSVG + `</div>
  <div class="row"><h1>LocalCode</h1><span class="version" id="version">` + html.EscapeString(version) + `</span></div>
  <div id="status">` + statusHTML + `</div>
  <div class="track"><i></i></div>
  <button id="close" title="close LocalCode" hidden>Close</button>
<script>
  // Called from Go, over the webview's Eval channel, as each step
  // begins. Guarded because the first message can race the document:
  // Eval on a page that has not finished parsing would otherwise throw
  // into a console nobody is reading.
  window.lcStatus = (text) => {
    const el = document.getElementById('status');
    if (el) el.textContent = text;
  };
  // The version label starts empty and is filled only here. It used to
  // start as this shell's own, which after an update is the copy the
  // shortcut points at rather than the one about to run: the window said
  // v0.108.1 while its status line said "starting localcode 0.109.0".
  // Written as soon as the binary that is starting has been read, and
  // not before, because until then nothing here knows what will serve.
  window.lcVersion = (text) => {
    const el = document.getElementById('version');
    if (el) el.textContent = text;
  };
  // Where the window has no frame of its own, it bound lcWindowCommand
  // before this page loaded, and this page draws the frame's buttons:
  // the same test, and the same commands, as the Web UI's own title bar.
  if (typeof window.lcWindowCommand === 'function') {
    const bar = document.getElementById('bar');
    const drag = bar.querySelector('.drag');
    bar.hidden = false;
    drag.addEventListener('pointerdown', (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      window.lcWindowCommand('drag');
    });
    drag.addEventListener('dblclick', () => window.lcWindowCommand('maximize'));
    for (const b of bar.querySelectorAll('button')) {
      b.addEventListener('click', () => window.lcWindowCommand(b.dataset.cmd));
    }
    const close = document.getElementById('close');
    close.hidden = false;
    close.addEventListener('click', () => window.lcWindowCommand('close'));
  }
  // A link on a failure opens in the system's browser. WebView2 hands a
  // target="_blank" request to the window, which passes it on; WKWebView
  // asks nobody and the click does nothing, so where the window binds
  // lcOpenExternal the click goes there, as js/links.js does in the Web UI.
  const openLink = (e) => {
    const a = e.target.closest && e.target.closest('a[href]');
    if (!a || typeof window.lcOpenExternal !== 'function') return;
    if (e.button !== 0 && e.button !== 1) return;
    e.preventDefault();
    window.lcOpenExternal(a.href);
  };
  document.addEventListener('click', openLink);
  document.addEventListener('auxclick', openLink);
</script>
</body>
</html>`
}

// dataURL wraps a document so Navigate can show it without a server.
// SetHtml would be the obvious call, but on WebView2 it lands before the
// controller is ready often enough to matter, and a navigation is the
// path every other page here takes.
func dataURL(html string) string {
	// Percent-encoding rather than base64: it survives being read in a
	// log or a debugger, and the document is small enough that the size
	// difference is irrelevant.
	var b strings.Builder
	b.WriteString("data:text/html;charset=utf-8,")
	for i := 0; i < len(html); i++ {
		c := html[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// jsCall builds a JavaScript call with a properly quoted argument. The
// strings reaching it include file paths and error text from arbitrary
// tools, and a raw quote or newline in one of those would otherwise turn
// a status update into a syntax error — losing every later update too,
// because the failure is silent.
func jsCall(fn, arg string) string {
	q, err := json.Marshal(arg)
	if err != nil {
		return ""
	}
	return "window." + fn + " && " + fn + "(" + string(q) + ")"
}
