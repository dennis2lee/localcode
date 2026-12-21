//go:build gui

package gui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode/utf8"

	"localcode/internal/starthelp"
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
func splashHTML() string { return splashDoc("starting", "", false, nil) }

// splashJS is the splash's script. In a file of its own so that
// test/webui/splash.test.js can run it; inlined into the page.
//
//go:embed splash.js
var splashJS string

// failedHTML is the splash with the reason a start failed on it, shown by
// navigating to it rather than by a call into the page that is there.
//
// A call into the page does nothing when it runs before the page's own
// script has, and nothing on the Go side can tell that it did. A
// navigation is not lost that way.
//
// The page offers a Close button where the window has no frame of its
// own. Without one, the window on Windows had no button to close it: only
// Alt+F4, the taskbar's Close or the Task Manager, none of them on the
// screen.
//
// With help (starthelp), what is wrong comes first in a line of its own,
// then the steps to fix it, then the reason as details, and the page
// offers to open the folder the config is in and to start again, where
// help says so.
func failedHTML(reason, version string, help *starthelp.Help) string {
	return splashDoc(cutReason(reason), version, true, help)
}

// maxShownReason is the most of a reason the failure page shows, in bytes.
// The page is a data: URL, and Chromium refuses one over 2 MiB: a reason
// big enough to pass that would leave the window on the step before the
// failure, which is what showing it on a page of its own is for. The
// whole reason is in gui-frame.log on Windows.
const maxShownReason = 16 << 10

// maxCutAddress is how far before the cut an address the cut falls in may
// start and still be left out whole.
const maxCutAddress = 1 << 10

// addressInRaw is urlInText for the reason before it is escaped: what
// urlInText stops at, an entity other than &amp;, is a quote or an angle
// bracket here. \s is tab, newline, form feed, carriage return and space,
// the characters cutReason scans back over.
var addressInRaw = regexp.MustCompile(`(?i)https?://[^\s<>"']+`)

// cutReason is reason, or its first maxShownReason bytes, ended on a whole
// character, with a line that says how much is not shown. An address the
// cut falls in is left out whole when it starts within maxCutAddress of
// the cut: cut short, it would be a link to some other address.
func cutReason(reason string) string {
	if len(reason) <= maxShownReason {
		return reason
	}
	cut := maxShownReason
	for back := 0; back < utf8.UTFMax-1 && !utf8.RuneStart(reason[cut]); back++ {
		cut--
	}
	// The search starts where the run of characters an address can hold
	// starts, so it finds the addresses the whole reason has, and not a
	// second scheme inside one that began further back. The address is
	// taken as the page would link it: without the punctuation after it
	// (linkAndTrail), which is the same in the raw text. One that runs to
	// the end of what is searched, short of the reason's end, is taken to
	// cross the cut.
	lo, hi := max(cut-maxCutAddress, 0), min(cut+maxCutAddress, len(reason))
	from := lo
	for from > 0 && !strings.ContainsRune("\t\n\f\r <>\"'", rune(reason[from-1])) {
		from--
	}
	for _, m := range addressInRaw.FindAllStringIndex(reason[from:hi], -1) {
		start, end := from+m[0], from+m[1]
		if end < hi || hi == len(reason) {
			_, trail := linkAndTrail(html.EscapeString(reason[start:end]))
			end -= len(trail)
		}
		if start < cut && end > cut {
			if start >= lo {
				cut = start
			}
			break
		}
	}
	rest := utf8.RuneCountInString(reason[cut:])
	return reason[:cut] + fmt.Sprintf("\n(%d more characters not shown)", rest)
}

// urlInText finds an address in a failure's text, already escaped, to make
// it a link: http or https in any case, up to a space, a quote or an
// entity other than &amp;, which is an ampersand of the address's own.
var urlInText = regexp.MustCompile(`(?i)https?://(?:[^\s<>"'&]|&amp;)+`)

// failureMarkup is a failure's text as HTML: escaped, with each address in
// it a link that opens in the system's browser (see newwindow.go, and the
// click handler in the page). Punctuation after an address ends a
// sentence and is not part of it, and so does a closing parenthesis that
// the address did not open; the semicolon of an ampersand the address ends
// with is part of that ampersand. An address with nothing after the scheme
// stays text.
func failureMarkup(reason string) string {
	return urlInText.ReplaceAllStringFunc(html.EscapeString(reason), func(u string) string {
		u, trail := linkAndTrail(u)
		if i := strings.Index(u, "://"); i < 0 || i+3 == len(u) {
			return u + trail
		}
		return `<a href="` + u + `" target="_blank" rel="noopener">` + u + `</a>` + trail
	})
}

// linkAndTrail splits an escaped address into what failureMarkup links and
// the punctuation after it. The punctuation is ASCII that escaping leaves
// as it is.
func linkAndTrail(u string) (string, string) {
	trail := ""
	for u != "" {
		last := u[len(u)-1]
		if !strings.ContainsRune(".,;:)", rune(last)) {
			break
		}
		if last == ')' && strings.Count(u, "(") >= strings.Count(u, ")") {
			break
		}
		if last == ';' && strings.HasSuffix(u, "&amp;") {
			break
		}
		trail = u[len(u)-1:] + trail
		u = u[:len(u)-1]
	}
	return u, trail
}

// splashDoc is the splash: status is its status line (a failure's reason
// when failed), version the label beside the name, empty until a handoff
// knows what is coming up, and help what to do about a failure, if known.
func splashDoc(status, version string, failed bool, help *starthelp.Help) string {
	statusHTML := html.EscapeString(status)
	bodyClass := ""
	helpHTML, actions := "", ""
	if failed {
		statusHTML = failureMarkup(status)
		bodyClass = ` class="failed"`
		if help != nil {
			bodyClass = ` class="failed helped"`
			var b strings.Builder
			b.WriteString(`<div id="help"><h2 id="title">` + html.EscapeString(help.Title) + `</h2><ol id="steps">`)
			for _, s := range help.Steps {
				b.WriteString("<li>" + failureMarkup(s) + "</li>")
			}
			b.WriteString(`</ol><div id="details">Details</div></div>`)
			helpHTML = b.String()
			// Drawn only where help offers them; shown by the page's
			// script only where the window bound what they call.
			if help.Folder != "" {
				actions += `<button id="open" title="open the folder the config file is in" hidden>Open the folder</button>`
			}
			if help.Retry {
				actions += `<button id="again" title="read the config again and start" hidden>Try again</button>`
			}
		}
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
       like it is, except a failure's reason and the window's own
       buttons below. */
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
  /* Selectable, so the reason can be copied into a message to somebody.
     Wrapped anywhere and scrolled rather than cut: the part of a reason
     that says what to do is at its end, after a path that may be longer
     than the line, and the Close button below it has to stay on screen. */
  body.failed #status { color: #e0796a; white-space: pre-wrap; height: auto; text-align: left; user-select: text; cursor: text; overflow-wrap: anywhere; text-overflow: clip; overflow-y: auto; max-height: 50vh; }
  body.failed #status a { color: #9fb3ea; cursor: pointer; }
  /* The window's own buttons, for a window whose system frame was taken
     away (Windows): the Web UI draws them once it loads, and until then
     this is the only page there is. Without them a window that could not
     start had no button to close it: only Alt+F4, the taskbar's Close or
     the Task Manager. */
  #bar { position: fixed; top: 0; left: 0; right: 0; height: 32px; display: flex; }
  #bar[hidden], #close[hidden] { display: none; }
  #bar .drag { flex: 1; }
  #bar button { width: 46px; height: 32px; border: 0; padding: 0; background: transparent; color: #a09992; display: flex; align-items: center; justify-content: center; }
  #bar button:hover { background: #2a2d31; color: #f2ede6; }
  #bar button.close:hover { background: #c42b1c; color: #fff; }
  #bar svg { width: 10px; height: 10px; stroke: currentColor; stroke-width: 1.2; fill: none; }
  .actions { display: flex; gap: 10px; }
  .actions button { display: none; font: inherit; font-size: 13px; color: #f2ede6; background: #2a2d31; border: 1px solid #3a3d42; border-radius: 6px; padding: 6px 18px; }
  .actions button:hover { background: #34373c; }
  body.failed .actions button:not([hidden]) { display: block; }
  .actions #again { background: #3b4f8c; border-color: #4a60a3; }
  .actions #again:hover { background: #4a60a3; }
  /* What to do, before the reason: a title, the steps, and the reason
     below them as details. Top-aligned and scrolled as a whole, since
     the steps and the details together can be taller than the window. */
  body.helped { justify-content: flex-start; overflow-y: auto; padding: 48px 24px 24px; box-sizing: border-box; gap: 14px; }
  body.helped .logo { width: 56px; height: 56px; }
  #help { max-width: 640px; width: 100%; user-select: text; cursor: text; }
  #help h2 { font-size: 17px; font-weight: 600; margin: 0 0 10px; color: #e0796a; }
  #help ol { margin: 0; padding-left: 22px; display: flex; flex-direction: column; gap: 8px; overflow-wrap: anywhere; }
  #help a { color: #9fb3ea; cursor: pointer; }
  #details { margin-top: 16px; font-size: 12px; color: #a09992; }
  body.helped #status { color: #a09992; max-width: 640px; width: 100%; max-height: 30vh; }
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
  ` + helpHTML + `<div id="status">` + statusHTML + `</div>
  <div class="track"><i></i></div>
  <div class="actions">` + actions + `<button id="close" title="close LocalCode" hidden>Close</button></div>
<script>
` + splashJS + `</script>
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
