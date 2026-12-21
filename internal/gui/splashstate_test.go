//go:build gui

package gui

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"localcode/internal/starthelp"
)

// fakeWindow stands in for the webview: post queues a function the way
// Dispatch does, and run plays the window's thread, running what is queued
// in order.
type fakeWindow struct {
	mu    sync.Mutex
	queue []func()
	evals []string
	pages []string
}

func (f *fakeWindow) post(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue = append(f.queue, fn)
}

func (f *fakeWindow) run() {
	for {
		f.mu.Lock()
		if len(f.queue) == 0 {
			f.mu.Unlock()
			return
		}
		fn := f.queue[0]
		f.queue = f.queue[1:]
		f.mu.Unlock()
		fn()
	}
}

func (f *fakeWindow) queued() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.queue)
}

func (f *fakeWindow) eval(js string)    { f.evals = append(f.evals, js) }
func (f *fakeWindow) navigate(u string) { f.pages = append(f.pages, u) }

func newFakeSplash() (*fakeWindow, *windowCalls, *splashState) {
	f := &fakeWindow{}
	calls := &windowCalls{post: f.post}
	return f, calls, &splashState{dispatch: calls.dispatch, eval: f.eval, navigate: f.navigate}
}

func count(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

// A step reaches the splash, and reaches it again on every resend: the
// copy the page missed while it was loading is made good by the next one.
func TestASplashStepIsSentAndSentAgain(t *testing.T) {
	f, _, s := newFakeSplash()
	s.step("reading configuration")
	f.run()
	want := jsCall("lcStatus", "reading configuration")
	if got := count(f.evals, want); got != 1 {
		t.Fatalf("after the step, %d calls of %s in %q", got, want, f.evals)
	}
	s.resend()
	s.resend()
	f.run()
	if got := count(f.evals, want); got != 3 {
		t.Errorf("after two resends, %d calls of the step, want 3: %q", got, f.evals)
	}
	s.step("connecting to MCP server outlook")
	s.resend()
	f.run()
	if got := count(f.evals, jsCall("lcStatus", "connecting to MCP server outlook")); got != 2 {
		t.Errorf("the newer step was sent %d times, want 2: %q", got, f.evals)
	}
}

// The version a handoff announces is sent with every step, and an empty
// one is not a version.
func TestAVersionIsSentWithEveryStep(t *testing.T) {
	f, _, s := newFakeSplash()
	s.setVersion("")
	s.step("starting localcode 1.2.3")
	f.run()
	if got := count(f.evals, jsCall("lcVersion", "v")); got != 0 {
		t.Errorf("an empty version was sent: %q", f.evals)
	}
	s.setVersion("1.2.3")
	s.resend()
	f.run()
	if got := count(f.evals, jsCall("lcVersion", "v1.2.3")); got != 2 {
		t.Errorf("the version was sent %d times, want 2 (its own call and the resend): %q", got, f.evals)
	}
}

// A failure is a page of its own, carrying the reason and the version a
// handoff had shown, and nothing is sent into the window after it: not a
// resend posted before the failure and run after it, and not one after.
func TestAFailureIsAPageAndEndsTheResending(t *testing.T) {
	f, _, s := newFakeSplash()
	s.setVersion("1.2.3")
	s.step("reading configuration")
	f.run()
	f.evals = nil

	s.resend() // queued, not yet run
	reason := "no config found at any of: C:\\Users\\jim\\.localcode\\config.json"
	s.fail(reason, nil)
	s.resend()
	f.run()
	if len(f.evals) != 0 {
		t.Errorf("calls reached the window after the failure: %q", f.evals)
	}
	if len(f.pages) != 1 {
		t.Fatalf("navigations after the failure: %d, want 1", len(f.pages))
	}
	const prefix = "data:text/html;charset=utf-8,"
	page, err := url.PathUnescape(strings.TrimPrefix(f.pages[0], prefix))
	if err != nil || !strings.HasPrefix(f.pages[0], prefix) {
		t.Fatalf("the failure is not a data: page: %.60s (%v)", f.pages[0], err)
	}
	if page != failedHTML(reason, "v1.2.3", nil) {
		t.Error("the page is not the failure page for this reason and version")
	}
	if strings.Contains(page, "<body>") || !strings.Contains(page, `<body class="failed">`) {
		t.Error("the page navigated to is not drawn as a failure")
	}
}

// A start that succeeded leaves the splash for the Web UI, and nothing is
// sent to that page.
func TestASuccessEndsTheResending(t *testing.T) {
	f, _, s := newFakeSplash()
	s.step("loading skills and commands")
	f.run()
	f.evals = nil
	s.resend()
	s.over()
	s.resend()
	f.run()
	if len(f.evals) != 0 {
		t.Errorf("calls reached the window after the start ended: %q", f.evals)
	}
}

// Once the window's loop has ended, nothing is posted, and what was posted
// before and runs after does nothing.
func TestNothingReachesAWindowThatHasEnded(t *testing.T) {
	f, calls, _ := newFakeSplash()
	ran := 0
	calls.dispatch(func() { ran++ })
	calls.end()
	calls.dispatch(func() { ran++ })
	if got := f.queued(); got != 1 {
		t.Errorf("posts after the end: %d queued in all, want only the one from before", got)
	}
	f.run()
	if ran != 0 {
		t.Errorf("%d functions ran after the window's loop ended", ran)
	}
}

// end does not return while a post is still inside webview_go's Dispatch:
// the window is destroyed right after it, and the post would reach a
// webview that is gone.
func TestEndWaitsForAPostInFlight(t *testing.T) {
	inside := make(chan struct{})
	release := make(chan struct{})
	calls := &windowCalls{post: func(func()) {
		close(inside)
		<-release
	}}
	go calls.dispatch(func() {})
	<-inside
	ended := make(chan struct{})
	go func() {
		calls.end()
		close(ended)
	}()
	select {
	case <-ended:
		t.Fatal("end returned while a post was still inside Dispatch")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("end did not return once the post was done")
	}
}

// Posts are one at a time: webview_go's Dispatch loses a function when
// two calls overlap. The fake post fails the test if it is entered while
// another call is still in it.
func TestWindowCallsPostOneAtATime(t *testing.T) {
	var inside, overlaps, posted atomic.Int32
	calls := &windowCalls{post: func(func()) {
		if inside.Add(1) > 1 {
			overlaps.Add(1)
		}
		time.Sleep(50 * time.Microsecond)
		posted.Add(1)
		inside.Add(-1)
	}}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				calls.dispatch(func() {})
			}
		}()
	}
	wg.Wait()
	if overlaps.Load() != 0 {
		t.Errorf("%d posts overlapped another", overlaps.Load())
	}
	if posted.Load() != 400 {
		t.Errorf("%d posts, want 400", posted.Load())
	}
}

// The resending goes on until the start is over, and stops then.
func TestKeepTellingResendsUntilStopped(t *testing.T) {
	var posts atomic.Int32
	calls := &windowCalls{post: func(func()) { posts.Add(1) }}
	s := &splashState{dispatch: calls.dispatch, eval: func(string) {}, navigate: func(string) {}}
	stop := make(chan struct{})
	ended := make(chan struct{})
	go func() {
		s.keepTelling(time.Millisecond, stop)
		close(ended)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for posts.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("%d resends in 10 s, want 3", posts.Load())
		}
		time.Sleep(time.Millisecond)
	}
	close(stop)
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the resending did not stop when the start was over")
	}
}

// A reason too long for a data: URL is cut on a whole character, says how
// much is not shown, and its page stays far under Chromium's 2 MiB.
func TestALongReasonIsCut(t *testing.T) {
	if got := cutReason("short"); got != "short" {
		t.Errorf("a short reason changed: %q", got)
	}
	long := strings.Repeat("설정", 100_000) // 3 bytes a character
	got := cutReason(long)
	if !strings.HasSuffix(got, " more characters not shown)") {
		t.Errorf("the cut reason does not say so: ...%q", got[len(got)-60:])
	}
	shown := got[:strings.LastIndex(got, "\n(")]
	if len(shown) > maxShownReason || !strings.HasPrefix(long, shown) || !strings.HasPrefix(long[len(shown):], "설") && !strings.HasPrefix(long[len(shown):], "정") {
		t.Errorf("cut at %d bytes, not on a whole character within %d", len(shown), maxShownReason)
	}
	if n := len(dataURL(failedHTML(long, "v1.2.3", nil))); n > 1<<20 {
		t.Errorf("the failure page for a 600 KB reason is a %d byte URL", n)
	}
	// A cut that would fall inside an address leaves the address out, so
	// the page does not link its first half: after a space, after a
	// carriage return, and after a kilobyte with no space at all, as in a
	// compact JSON body. An address that ends at the cut is kept whole.
	addr := "https://github.com/dennis2lee/localcode#first-run"
	for name, r := range map[string]string{
		"space": strings.Repeat("a", maxShownReason-11) + " " + addr + " more",
		"cr":    strings.Repeat("a ", 600) + strings.Repeat("b", maxShownReason-1211) + "\r" + addr + " more",
		"json":  strings.Repeat("{", maxShownReason-18) + `"url":"` + addr + `"}`,
		"dot":   strings.Repeat("a", maxShownReason-len(addr)-1) + " " + addr + ".x more",
		"dots":  strings.Repeat("a", maxShownReason-len(addr)-1) + " " + addr + strings.Repeat(".", 1100) + "x more",
	} {
		if cut := cutReason(r); !strings.HasPrefix(cut, r[:maxShownReason-maxCutAddress]) {
			t.Errorf("%s: more than the address was left out: %d bytes shown", name, strings.LastIndex(cut, "\n("))
		}
		got := failureMarkup(cutReason(r))
		if strings.Contains(got, "<a ") {
			t.Errorf("%s: an address cut in two became a link: ...%q", name, got[len(got)-120:])
		}
		if !strings.HasSuffix(got, ` more characters not shown)`) {
			t.Errorf("%s: the reason was not cut", name)
		}
	}
	// An address that starts further back than maxCutAddress is cut where
	// it is: leaving it out would leave out that much more of the reason.
	farAddr := "https://x.test/" + strings.Repeat("p", 2000)
	far := strings.Repeat("a", maxShownReason-1500) + " " + farAddr + " more"
	if got := cutReason(far); !strings.HasPrefix(got, far[:maxShownReason]) {
		t.Errorf("an address starting %d bytes before the cut was left out", 1500)
	}
	// An address after the cut does not move it.
	after := strings.Repeat("a", maxShownReason+2) + " " + addr
	if got := cutReason(after); strings.LastIndex(got, "\n(") != maxShownReason {
		t.Errorf("an address after the cut moved it: %d bytes shown", strings.LastIndex(got, "\n("))
	}
	// Nor at a second scheme inside it, such as a redirect address.
	nested := strings.Repeat("a", maxShownReason-1300) + " https://x.test/" + strings.Repeat("p", 1200) + "?r=https://y.test/" + strings.Repeat("q", 200) + " more"
	if got := cutReason(nested); !strings.HasPrefix(got, nested[:maxShownReason]) {
		t.Errorf("the cut went back to an address inside an address: %d bytes shown", strings.LastIndex(got, "\n("))
	}
	for name, whole := range map[string]string{
		"at the cut":           strings.Repeat("a", maxShownReason-len(addr)-1) + " " + addr + " and more after it",
		"before newline":       strings.Repeat("a", maxShownReason-len(addr)-11) + " " + addr + "\n" + strings.Repeat("b", 40),
		"before a full stop":   strings.Repeat("a", maxShownReason-len(addr)-1) + " " + addr + ". more",
		"before a parenthesis": strings.Repeat("a", maxShownReason-len(addr)-2) + " (" + addr + ") more",
		"at the reason's end":  strings.Repeat("a", maxShownReason-len(addr)-1) + " " + addr + ".",
	} {
		if got := failureMarkup(cutReason(whole)); !strings.Contains(got, `<a href="`+addr+`"`) {
			t.Errorf("%s: a whole address before the cut was not linked: ...%q", name, got[len(got)-160:])
		}
	}
	exact := strings.Repeat("a", maxShownReason)
	if got := cutReason(exact); got != exact {
		t.Errorf("a reason of exactly %d bytes was cut", maxShownReason)
	}
	// Bytes that never start a character: the cut steps back at most the
	// length of one character, not through the whole reason.
	bad := "ok " + strings.Repeat("\x80", maxShownReason)
	if got := cutReason(bad); strings.Index(got, "\n(") < maxShownReason-(utf8.UTFMax-1) {
		t.Errorf("an invalid reason was cut back to %d bytes", strings.Index(got, "\n("))
	}
}

// Addresses in a reason: an ampersand of the address's own is part of it,
// the scheme in capitals is still a scheme, a parenthesis the address
// opened is kept, and a scheme with nothing after it is not a link.
func TestAddressesInAReason(t *testing.T) {
	for _, c := range []struct{ in, link string }{
		{"see https://x.test/?a=1&b=2 now", "https://x.test/?a=1&amp;b=2"},
		{"see https://x.test/?a=1& now", "https://x.test/?a=1&amp;"},
		{"at https://x.test/a, https://x.test/b; https://x.test/c: done", "https://x.test/a"},
		{"at https://x.test/a, https://x.test/b; https://x.test/c: done", "https://x.test/b"},
		{"at https://x.test/a, https://x.test/b; https://x.test/c: done", "https://x.test/c"},
		{"see HTTPS://X.test/path.", "HTTPS://X.test/path"},
		{"(https://en.wikipedia.org/wiki/Foo_(bar))", "https://en.wikipedia.org/wiki/Foo_(bar)"},
		{"the README (https://github.com/dennis2lee/localcode#first-run).", "https://github.com/dennis2lee/localcode#first-run"},
	} {
		got := failureMarkup(c.in)
		want := `<a href="` + c.link + `" target="_blank" rel="noopener">` + c.link + `</a>`
		if !strings.Contains(got, want) {
			t.Errorf("failureMarkup(%q) = %q, want a link %s", c.in, got, c.link)
		}
	}
	if got := failureMarkup("look at https://) and https://"); strings.Contains(got, "<a ") {
		t.Errorf("a bare scheme became a link: %q", got)
	}
	// What the page shows is the reason, and nothing added to it.
	if got := failureMarkup("see https://x.test/?a=1& now"); !strings.HasSuffix(got, "</a> now") {
		t.Errorf("text was added after an address ending in an ampersand: %q", got)
	}
}

// A failure with help draws it, and keeps the folder it offers to open for
// the window's binding to read; one without help offers none.
func TestAFailureWithHelpOffersItsFolder(t *testing.T) {
	f, _, s := newFakeSplash()
	s.setVersion("1.2.3")
	help := &starthelp.Help{Title: "config.json has a mistake", Steps: []string{"Line 2"}, Folder: "/home/jim/.localcode", Retry: true}
	s.fail("invalid config", help)
	f.run()
	if len(f.pages) != 1 || f.pages[0] != dataURL(failedHTML("invalid config", "v1.2.3", help)) {
		t.Fatalf("pages %d: not the failure page with its help", len(f.pages))
	}
	if got := s.folderToOpen(); got != help.Folder {
		t.Errorf("folder %q, want %q", got, help.Folder)
	}
	s.fail("listen tcp: address already in use", nil)
	if got := s.folderToOpen(); got != "" {
		t.Errorf("a failure without help still offers %q", got)
	}
}

// Try again puts the splash back, with the version a handoff had shown,
// and the start's steps reach it again; the failure's folder is gone.
func TestAgainIsTheSplashAgain(t *testing.T) {
	f, _, s := newFakeSplash()
	s.setVersion("1.2.3")
	s.step("reading configuration")
	s.fail("invalid config", &starthelp.Help{Title: "t", Folder: "/x", Retry: true})
	f.run()
	f.evals, f.pages = nil, nil

	s.again()
	f.run()
	if len(f.pages) != 1 || f.pages[0] != dataURL(splashDoc("starting", "v1.2.3", false, nil)) {
		t.Fatalf("again navigated to %d pages, not the splash", len(f.pages))
	}
	if s.folderToOpen() != "" {
		t.Error("the splash still offers the failure's folder")
	}
	// The step from before the failure is not said again.
	s.resend()
	f.run()
	if count(f.evals, jsCall("lcStatus", "reading configuration")) != 0 {
		t.Errorf("the last attempt's step reached the new one: %q", f.evals)
	}
	s.step("opening model providers")
	f.run()
	if count(f.evals, jsCall("lcStatus", "opening model providers")) != 1 || count(f.evals, jsCall("lcVersion", "v1.2.3")) == 0 {
		t.Errorf("the start's steps do not reach the splash again: %q", f.evals)
	}
}

// startLoop: an attempt that succeeds ends it; a failure ends it unless it
// is one to wait on, and then Try again starts another attempt, or the
// window's end stops the wait. A press left over from before a failure
// does not start an attempt nobody asked for.
func TestStartLoopWaitsForTryAgain(t *testing.T) {
	errBad := errors.New("bad config")
	run := func(results []error, wait bool, press func(retry chan struct{}, ended chan struct{}, failures *atomic.Int32)) (attempts, failures, agains int32) {
		var n, nf, na atomic.Int32
		retry, ended := make(chan struct{}, 1), make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			startLoop(func() error {
				i := n.Add(1) - 1
				if int(i) < len(results) {
					return results[i]
				}
				return nil
			}, func(error) bool { nf.Add(1); return wait }, func() { na.Add(1) }, retry, ended)
		}()
		press(retry, ended, &nf)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("startLoop did not return")
		}
		return n.Load(), nf.Load(), na.Load()
	}
	waitFor := func(cond func() bool) {
		deadline := time.Now().Add(10 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatal("condition not reached")
			}
			time.Sleep(time.Millisecond)
		}
	}
	nothing := func(chan struct{}, chan struct{}, *atomic.Int32) {}

	if a, f, g := run(nil, true, nothing); a != 1 || f != 0 || g != 0 {
		t.Errorf("success: %d attempts, %d failures, %d agains", a, f, g)
	}
	if a, f, g := run([]error{errBad}, false, nothing); a != 1 || f != 1 || g != 0 {
		t.Errorf("a failure not to wait on: %d attempts, %d failures, %d agains", a, f, g)
	}
	// Two failures, a press on each failure's page, then a success.
	a, f, g := run([]error{errBad, errBad}, true, func(retry, _ chan struct{}, failures *atomic.Int32) {
		for shown := int32(1); shown <= 2; shown++ {
			waitFor(func() bool { return failures.Load() == shown })
			retry <- struct{}{}
		}
	})
	if a != 3 || f != 2 || g != 2 {
		t.Errorf("Try again twice: %d attempts, %d failures, %d agains", a, f, g)
	}
	// The window closes while the failure waits.
	if a, f, g := run([]error{errBad}, true, func(_, ended chan struct{}, _ *atomic.Int32) { close(ended) }); a != 1 || f != 1 || g != 0 {
		t.Errorf("closed while waiting: %d attempts, %d failures, %d agains", a, f, g)
	}
	// A press made while the attempt ran is dropped before the failure is
	// shown: the window then waits for one made on the failure's page.
	retry, ended := make(chan struct{}, 1), make(chan struct{})
	var attempts atomic.Int32
	var leftOver []int
	startLoop(func() error {
		attempts.Add(1)
		retry <- struct{}{}
		return errBad
	}, func(error) bool {
		leftOver = append(leftOver, len(retry))
		close(ended)
		return true
	}, func() { t.Error("a press from before the failure started another attempt") }, retry, ended)
	if attempts.Load() != 1 || len(leftOver) != 1 || leftOver[0] != 0 {
		t.Errorf("stale press: %d attempts, presses left when the failure was shown %v", attempts.Load(), leftOver)
	}
	// A press and the window's end ready at once: no attempt after the
	// end, whichever the select takes. Repeated, since it picks at random.
	for range 200 {
		retry, ended := make(chan struct{}, 1), make(chan struct{})
		n := 0
		startLoop(func() error { n++; return errBad }, func(error) bool {
			if n == 1 {
				retry <- struct{}{}
				close(ended)
			}
			return true
		}, func() {}, retry, ended)
		if n != 1 {
			t.Fatalf("an attempt ran after the window ended: %d attempts", n)
		}
	}
}

// Open the folder makes the folder a config file is to be written in, and
// opens it; one that cannot be made is not opened.
func TestOpenFolderMakesTheFolderFirst(t *testing.T) {
	var opened []string
	old := revealFolder
	revealFolder = func(_ context.Context, dir string) error { opened = append(opened, dir); return nil }
	t.Cleanup(func() { revealFolder = old })

	dir := filepath.Join(t.TempDir(), "home", ".localcode")
	openFolder(dir)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Errorf("the folder was not made: %v", err)
	}
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	openFolder(filepath.Join(file, "below"))
	if len(opened) != 1 || opened[0] != dir {
		t.Errorf("opened %q, want only %q", opened, dir)
	}
}
