package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/browser"
	"localcode/internal/browser/browsertest"
)

// The Web UI in a real browser.
//
// Every other test of the page runs it in node against a hand-written DOM
// (test/webui/dom.js) with fetch and the event stream faked. That cannot
// see three kinds of failure, and each has shipped or nearly shipped:
// the page not starting in a real engine (v0.72.0: all 272 tests passed
// while the page failed to start, because the double returned an Array
// where a browser returns a NodeList), the daemon refusing its own page's
// requests (the v0.181.0 refusal of requests a web page could make is
// keyed to headers only a real browser sends), and what the markdown
// renderer writes not becoming the elements it means to.
//
// So this loads the page the daemon serves into a real Chrome or Edge,
// sends a prompt the way a person does, and reads back the reply as the
// browser drew it. Anything the page throws, every rejection nobody
// caught, every console.error, every script that failed to load, and every
// request the daemon answered with an error is collected and fails the
// test.

// pageErrorsScript is put first in the page's head, before every other
// script, so it sees the page's own failures from the start. It reports
// each one to the test's server.
const pageErrorsScript = `(() => {
  const send = (kind, msg) => {
    try { fetch('/__lc_test/error', { method: 'POST', body: kind + ': ' + msg, keepalive: true }); } catch (e) {}
  };
  window.addEventListener('error', (e) => {
    const t = e.target;
    if (t && t !== window && (t.src || t.href)) { send('load', (t.tagName || '') + ' ' + (t.src || t.href)); return; }
    send('error', (e.error && e.error.stack) || e.message || String(e));
  }, true);
  window.addEventListener('unhandledrejection', (e) => send('rejection', (e.reason && e.reason.stack) || String(e.reason)));
  const original = console.error;
  console.error = function (...args) { send('console.error', args.map(String).join(' ')); return original.apply(this, args); };
})();`

// markdownModel answers every request with one reply that uses each kind
// of block the renderer draws.
func markdownModel(t *testing.T) *httptest.Server {
	t.Helper()
	const reply = "## Release notes\n\n" +
		"A paragraph with `inline code` and **bold**.\n\n" +
		"* first item\n* second item\n\n" +
		"| Column | Value |\n|---|---|\n| alpha | 1 |\n\n" +
		"```go\nfmt.Println(\"in a code block\")\n```\n\n" +
		"See [the project page](https://example.com/project)."
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		chunk := fmt.Sprintf(`{"choices":[{"delta":{"content":%q}}]}`, reply)
		fmt.Fprintf(w, "data: %s\n\n", chunk)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(model.Close)
	return model
}

// statusRecorder keeps the status a handler wrote.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func TestTheWebUIRunsInARealBrowser(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	d := newTestDaemon(t, markdownModel(t).URL)
	// The page, as production serves it (see webDaemon).
	d.mux.Handle("/", http.FileServerFS(WebFS()))
	if _, err := d.Loop.Store.CreateSessionIn("w1", "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}

	// A profile of the test's own, made before the browser's close is
	// registered, so it is removed after the browser has closed.
	dir := browsertest.ProfileDir(t)

	var mu sync.Mutex
	var problems []string
	note := func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	inner := d.Handler()
	// The first list of conversations is held back, so the prompt below
	// is typed and sent before the page has opened one, every run. Under
	// the gate's load that happened by itself, and the send went to
	// /api/sessions/null/messages.
	var listed sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/sessions" {
			listed.Do(func() { time.Sleep(2 * time.Second) })
		}
		switch r.URL.Path {
		case "/__lc_test/errors.js":
			w.Header().Set("Content-Type", "text/javascript")
			fmt.Fprint(w, pageErrorsScript)
			return
		case "/__lc_test/error":
			body, _ := io.ReadAll(r.Body)
			note("the page reported %s", body)
			return
		}
		// The browser this test drives marks every request as the
		// model's browser, which the daemon refuses on every route. A
		// person's browser does not, so the mark is taken off here and
		// nothing else is changed: the refusal of requests another web
		// page could make still sees the headers the browser sent.
		r.Header.Set("User-Agent", strings.TrimSpace(strings.ReplaceAll(r.Header.Get("User-Agent"), browser.UserAgentMark, "")))
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			rec := httptest.NewRecorder()
			inner.ServeHTTP(rec, r)
			page := rec.Body.Bytes()
			if rec.Code != http.StatusOK || !bytes.Contains(page, []byte("<head>")) {
				note("GET %s answered %d with no <head>", r.URL.Path, rec.Code)
			}
			page = bytes.Replace(page, []byte("<head>"), []byte(`<head><script src="/__lc_test/errors.js"></script>`), 1)
			for k, v := range rec.Header() {
				if k != "Content-Length" {
					w.Header()[k] = v
				}
			}
			w.WriteHeader(rec.Code)
			_, _ = w.Write(page)
			return
		}
		rw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		inner.ServeHTTP(rw, r)
		if rw.status >= 400 {
			note("%s %s answered %d", r.Method, r.URL.Path, rw.status)
		}
	}))
	// Closed after the browser, which holds the page's event stream open:
	// a server closed first waits for that request to end, and it does
	// not end while the browser is there.
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	m := browser.NewManager(browser.Options{DataDir: dir})
	t.Cleanup(m.Close)
	if !m.Available() {
		t.Skip("no Chrome or Edge here")
	}

	// The first start of a browser on a CI runner took up to 73 seconds.
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	tab, err := m.Tab(ctx, "webui")
	if err != nil {
		t.Fatalf("open a tab: %v", err)
	}
	if err := tab.Navigate(ctx, srv.URL+"/"); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	// read waits for the page to show what want looks for, and fails the
	// test with what the page did show when it does not.
	read := func(what string, want func(browser.Snapshot) bool) browser.Snapshot {
		t.Helper()
		// Generous, for a page loading beside the whole gate: the
		// wait ends as soon as the page shows it.
		deadline := time.Now().Add(90 * time.Second)
		var last browser.Snapshot
		var lastErr error
		for time.Now().Before(deadline) {
			snap, err := tab.Read(ctx)
			if err == nil && want(snap) {
				return snap
			}
			last, lastErr = snap, err
			time.Sleep(200 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		t.Fatalf("the page never showed %s (read error %v); problems: %q\npage text:\n%s", what, lastErr, problems, last.Text)
		return last
	}
	promptBox := func(s browser.Snapshot) (browser.Element, bool) {
		for _, e := range s.Elements {
			if strings.Contains(e.Name, "Type a message") {
				return e, true
			}
		}
		return browser.Element{}, false
	}

	snap := read("the prompt box", func(s browser.Snapshot) bool {
		_, ok := promptBox(s)
		return ok
	})
	box, _ := promptBox(snap)
	if box.Offscreen {
		t.Errorf("the prompt box is off the screen: %+v", box)
	}
	if err := tab.ClickRef(ctx, box.Ref); err != nil {
		t.Fatalf("click the prompt box: %v", err)
	}
	if err := tab.Type(ctx, "show me the notes"); err != nil {
		t.Fatalf("type: %v", err)
	}
	if err := tab.Press(ctx, "Enter"); err != nil {
		t.Fatalf("press Enter: %v", err)
	}

	// The reply, as the browser drew it: the text of every block, and the
	// link as a link.
	snap = read("the reply", func(s browser.Snapshot) bool {
		return strings.Contains(s.Text, "in a code block") && strings.Contains(s.Text, "second item")
	})
	for _, want := range []string{"show me the notes", "Release notes", "inline code", "first item", "alpha", "fmt.Println", "the project page"} {
		if !strings.Contains(snap.Text, want) {
			t.Errorf("the page does not show %q:\n%s", want, snap.Text)
		}
	}
	if strings.Contains(snap.Text, "## Release") || strings.Contains(snap.Text, "](https://") || strings.Contains(snap.Text, "|---|") {
		t.Errorf("the reply is shown as markdown source, not drawn:\n%s", snap.Text)
	}
	link := false
	for _, e := range snap.Elements {
		if strings.Contains(e.Name, "the project page") {
			link = true
		}
	}
	if !link {
		t.Errorf("the reply's link is not an element anyone could click: %+v", snap.Elements)
	}

	// Reports arrive by fetch, after the failure they report. A moment
	// for any still on the way: one that arrived later would be missed,
	// and no report is ever made up by waiting.
	time.Sleep(500 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	for _, p := range problems {
		t.Errorf("%s", p)
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Error("the test ran out of time")
	}
}
