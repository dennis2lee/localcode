package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"localcode/internal/agent"
	"localcode/internal/browser"
	"localcode/internal/config"
	"localcode/internal/events"
)

// The browser panel's side of the daemon.
//
// The panel exists only in a GUI window, and the frame stream it opens is
// also how the daemon knows a GUI window is showing the conversation: the
// browser tool is offered to a conversation only while that stream is
// open (Loop.BrowserViewing). One connection says both things, so the
// two cannot disagree.

// refuseTheModelsBrowser turns away every request the model's browser
// makes (browser.UserAgentMark is in its User-Agent), on every route.
//
// The browser asks nothing before it acts, and it runs on the machine the
// daemon listens on. Without this, a page the model opened, or the model
// told by one, could open this API at whatever port it is on and turn
// every permission prompt off, add allow rules, or drive another
// conversation's tab; and could read every conversation through the Web
// UI the daemon serves.
func refuseTheModelsBrowser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.UserAgent(), browser.UserAgentMark) {
			http.Error(w, "localcode does not answer its own browser", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// browserViewers counts the open frame streams per conversation.
type browserViewers struct {
	mu sync.Mutex
	n  map[string]int
}

func (v *browserViewers) add(id string, delta int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.n == nil {
		v.n = map[string]int{}
	}
	v.n[id] += delta
	if v.n[id] <= 0 {
		delete(v.n, id)
	}
}

func (v *browserViewers) watching(id string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.n[id] > 0
}

// anyone reports whether any conversation has a stream open.
func (v *browserViewers) anyone() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.n) > 0
}

// browserStreams holds the frame stream each page has open, by the viewer
// ID the page sends with it, so a page has one stream at a time.
//
// A page cannot be trusted to end a stream it no longer shows. WebKit (the
// macOS window) does not cancel a multipart <img> load when the src
// changes or is removed. Each conversation opened in the window left its
// stream open, the page ran out of connections to the daemon after six,
// and every request after that waited with no answer: a new conversation
// or a new group did nothing. A leaked stream also went on offering the
// model the browser tool for a conversation no window showed.
//
// Each stream carries the page's count of streams it has asked for. The
// highest count is the stream the page shows. Two requests from one page
// travel on separate connections and can arrive in either order, so an
// older stream arriving late is refused, not taken.
//
// A release travels on a connection of its own too, and can arrive before
// the stream it ends. It is kept, as a stream with no end, so the stream
// it named is refused when it comes.
type browserStreams struct {
	mu   sync.Mutex
	open map[string]*browserStream
	// released counts the entries in open that are releases.
	released int
	// gone is when a page's stream last ended with no later one of the
	// page's in its place. A release does not set it.
	gone time.Time
}

// streamSwitchGrace is how long a page whose stream ended is still taken
// for a window showing a browser panel. A switch to another conversation
// ends the old stream and opens the next: WebKit keeps the old one until
// the next replaces it (take), and Chromium (the window on Windows)
// cancels it itself, so its end can reach localcode before the next one
// does (found by review). A window that closed is still counted for this
// long.
const streamSwitchGrace = 3 * time.Second

type browserStream struct {
	n   int64
	end context.CancelFunc // nil for a release
}

// maxReleases bounds the releases kept for streams that never came. A
// page makes one viewer ID per load.
const maxReleases = 256

// maxViewerLen bounds a viewer ID. The page's are nine characters.
const maxViewerLen = 64

// take makes the stream numbered n the viewer's, ending the one it had,
// and reports false (taking nothing) when the viewer already has a later
// one. The function returned forgets the stream when it ends, unless a
// later one has taken its place.
func (s *browserStreams) take(viewer string, n int64, end context.CancelFunc) (func(), bool) {
	mine := &browserStream{n: n, end: end}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open == nil {
		s.open = map[string]*browserStream{}
	}
	if prev := s.open[viewer]; prev != nil {
		if prev.n > n || (prev.end == nil && prev.n == n) {
			return nil, false
		}
		if prev.end == nil {
			s.released--
		} else {
			prev.end()
		}
	}
	s.open[viewer] = mine
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.open[viewer] == mine {
			delete(s.open, viewer)
			s.gone = time.Now()
		}
	}, true
}

// release ends the viewer's stream if it is numbered n or lower: a page
// hiding its panel. A stream the page asked for after the release was
// sent is left open.
func (s *browserStreams) release(viewer string, n int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.open[viewer]
	if cur != nil && cur.n > n {
		return
	}
	if cur != nil && cur.end != nil {
		cur.end()
	}
	if cur == nil || cur.end != nil {
		if s.released >= maxReleases {
			for v, st := range s.open {
				if st.end == nil {
					delete(s.open, v)
					s.released--
					break
				}
			}
		}
		s.released++
	}
	if s.open == nil {
		s.open = map[string]*browserStream{}
	}
	s.open[viewer] = &browserStream{n: n}
}

// holding reports whether any page holds a stream, or held one less than
// streamSwitchGrace ago. take swaps a page's stream for its next under one
// lock, and the grace covers a page that ended its stream first, so a
// switch to another conversation is not seen as no stream at all. The
// count of viewers can be, between the old stream's end and the new
// one's start.
func (s *browserStreams) holding() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.open) > s.released || (!s.gone.IsZero() && time.Since(s.gone) < streamSwitchGrace)
}

// BrowserViewing reports whether a GUI window is showing sessionID's
// browser panel. Loop.BrowserViewing is set to this.
func (d *Daemon) BrowserViewing(sessionID string) bool {
	return d.Browser != nil && d.browserViewers.watching(sessionID)
}

// BrowserWindowOpen reports whether a GUI window is showing any
// conversation's browser panel. Loop.BrowserWindowOpen is set to this.
// The page's streams are asked first, for the switch; a stream opened
// without a viewer ID is not among them.
func (d *Daemon) BrowserWindowOpen() bool {
	return d.Browser != nil && (d.browserStreams.holding() || d.browserViewers.anyone())
}

// browserFor answers the requests below with the conversation's browser,
// or writes why there is none.
func (d *Daemon) browserFor(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if d.Browser == nil {
		writeError(w, http.StatusNotFound, errors.New("this daemon has no browser"))
		return "", false
	}
	if _, err := d.Loop.Store.Get(id); err != nil {
		writeError(w, http.StatusNotFound, err)
		return "", false
	}
	return id, true
}

// browserOn is browserFor for a route that starts or drives the browser:
// with the setting off it does neither, as the model's tool does not.
func (d *Daemon) browserOn(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := d.browserFor(w, r)
	if !ok {
		return "", false
	}
	if !d.Loop.Config.BrowserLive() {
		writeError(w, http.StatusConflict, errors.New("the browser is off; turn it on in the settings window or with /browser on"))
		return "", false
	}
	// Archiving closed the conversation's tabs, and none opens for it on
	// the shelf.
	if sess, err := d.Loop.Store.Get(id); err == nil && refuseArchived(w, sess) {
		return "", false
	}
	return id, true
}

const frameBoundary = "lcframe"

// frameHead opens one part of the frame stream. No Content-Length: the
// head is written before the frame it is for is known, and the boundary
// ends a part.
const frameHead = "--" + frameBoundary + "\r\nContent-Type: image/jpeg\r\n\r\n"

// frameStream writes JPEG frames as a multipart/x-mixed-replace body.
//
// Each frame is followed at once by the head of the part after it. A
// browser shows a part of such a stream only once it has the next part's
// head: Chromium hands an <img> a part's data when the next part's headers
// are parsed, and neither its Content-Length nor the boundary alone is
// enough. A stream that wrote each head together with its own frame was
// one frame behind, and the last frame of a page that stopped changing,
// or the only one a tab had sent, was never shown.
//
// So a stream with frames always has one part open, with no data yet. The
// first part is opened with the first frame, not before: a stream that
// ends before any frame (a conversation with no tab) has no part at all.
// One that ends after frames leaves its last, empty part unfinished; the
// stream ends only when the client has gone, so nobody reads it.
type frameStream struct {
	w      io.Writer
	flush  func()
	opened bool
}

// open sends the response headers, before any frame.
func (s *frameStream) open() {
	s.flush()
}

// frame writes a frame and the head of the part after it. An empty frame
// is not one: it would be an empty part, an image with no data.
func (s *frameStream) frame(jpeg []byte) {
	if len(jpeg) == 0 {
		return
	}
	if !s.opened {
		_, _ = io.WriteString(s.w, frameHead)
		s.opened = true
	}
	_, _ = s.w.Write(jpeg)
	_, _ = io.WriteString(s.w, "\r\n"+frameHead)
	s.flush()
}

// handleBrowserStream serves the conversation's tab as a stream of JPEG
// frames (multipart/x-mixed-replace, which an <img> shows as it arrives).
// It waits while there is no tab yet, so the panel can open it first and
// see the page the moment the model or the person opens one.
func (d *Daemon) handleBrowserStream(w http.ResponseWriter, r *http.Request) {
	id, ok := d.browserOn(w, r)
	if !ok {
		return
	}
	// The stream is the panel's <img>, and an <img> on another site's page
	// can open it as well. Open, it says a window is watching, and that is
	// what offers the model the browser tool (BrowserViewing).
	if !fromThisPage(r) {
		writeError(w, http.StatusForbidden, errors.New("refused: the frame stream is the browser panel's, and this request does not say it came from the panel's page"))
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, errors.New("streaming unsupported"))
		return
	}
	// The page's viewer ID and its count of streams: a page that sends them
	// has one stream open at a time (browserStreams). A stream without them
	// lasts as long as its client holds it.
	ctx, end := context.WithCancel(r.Context())
	defer end()
	q := r.URL.Query()
	if viewer := q.Get("viewer"); viewer != "" {
		n, err := strconv.ParseInt(q.Get("n"), 10, 64)
		if err != nil || len(viewer) > maxViewerLen {
			writeError(w, http.StatusBadRequest, errors.New("a stream's viewer is at most 64 characters, and its n a whole number"))
			return
		}
		forget, ok := d.browserStreams.take(viewer, n, end)
		if !ok {
			writeError(w, http.StatusConflict, errors.New("this page has asked for a later stream"))
			return
		}
		defer forget()
	}
	d.browserViewers.add(id, 1)
	defer d.browserViewers.add(id, -1)
	// A window shows the panel: the tabs a restart took for this
	// conversation open now (restore.go).
	go d.openBrowserPending(id)

	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary="+frameBoundary)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	stream := &frameStream{w: w, flush: flusher.Flush}
	stream.open()

	write := stream.frame
	for ctx.Err() == nil {
		if d.Browser.Existing(id) == nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(300 * time.Millisecond):
			}
			continue
		}
		// Returns when the tab closes or the browser goes away; the loop
		// then waits for the next. Never straight back: a tab on a browser
		// that just died answers at once with an error, and a loop with no
		// pause spun on it.
		_ = d.Browser.Watch(ctx, id, write)
		select {
		case <-ctx.Done():
			return
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// handleBrowserRelease ends the frame stream a page has open: the page
// hid its panel. The page cannot end it by dropping the <img> source in
// WebKit (browserStreams). Answers whether or not a stream was open, and
// with the browser setting off, which is one reason a panel hides.
func (d *Daemon) handleBrowserRelease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Viewer string `json:"viewer"`
		N      int64  `json:"n"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Viewer == "" || len(req.Viewer) > maxViewerLen {
		writeError(w, http.StatusBadRequest, errors.New("viewer is 1 to 64 characters"))
		return
	}
	d.browserStreams.release(req.Viewer, req.N)
	w.WriteHeader(http.StatusNoContent)
}

// handleBrowserState reports where the conversation's tab is.
func (d *Daemon) handleBrowserState(w http.ResponseWriter, r *http.Request) {
	id, ok := d.browserFor(w, r)
	if !ok {
		return
	}
	out := map[string]any{"has_tab": false, "width": browser.ViewportWidth, "height": d.Browser.Height(id)}
	if tab := d.Browser.Existing(id); tab != nil {
		out["height"] = tab.Height()
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		out["has_tab"] = true
		if loc, err := tab.Location(ctx); err == nil {
			out["url"], out["title"] = loc.URL, loc.Title
		}
		// Every tab, for the panel's tab strip: the active one is the tab
		// above.
		out["tabs"] = d.Browser.Tabs(ctx, id)
	}
	writeJSON(w, http.StatusOK, out)
}

// tabList is the tabs as a list a client can draw: empty, not null, when
// the last one has closed.
func tabList(tabs []browser.TabInfo) []browser.TabInfo {
	if tabs == nil {
		return []browser.TabInfo{}
	}
	return tabs
}

// handleBrowserNewTab opens an empty tab for the conversation and makes it
// the one it works in: the panel's "+". A page opens in it from the
// address bar, through the same navigate as any other, so the deny rules
// hold for it as they do everywhere.
func (d *Daemon) handleBrowserNewTab(w http.ResponseWriter, r *http.Request) {
	id, ok := d.browserOn(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if _, err := d.Browser.NewTab(ctx, id); err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	if d.openedTooLate(w, id) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tabs": tabList(d.Browser.Tabs(ctx, id))})
}

// openedTooLate is browserOn's check once more, after a tab was opened:
// a conversation archived or deleted while the tab opened had its tabs
// closed before this one was there. This one is closed too (the close
// takes its turn after the open), and the request is refused as browserOn
// would have refused it.
func (d *Daemon) openedTooLate(w http.ResponseWriter, id string) bool {
	sess, err := d.Loop.Store.Get(id)
	if err == nil && sess.ArchivedAt == nil {
		return false
	}
	d.Browser.CloseTab(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
	} else {
		refuseArchived(w, sess)
	}
	return true
}

// handleBrowserActivateTab makes one of the conversation's tabs the one it
// works in: a click on its tab in the panel. The model's browser tool acts
// on it from then on, and the panel's stream shows it.
func (d *Daemon) handleBrowserActivateTab(w http.ResponseWriter, r *http.Request) {
	id, ok := d.browserOn(w, r)
	if !ok {
		return
	}
	if err := d.Browser.ActivateTab(id, r.PathValue("tab")); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, map[string]any{"tabs": tabList(d.Browser.Tabs(ctx, id))})
}

// handleBrowserCloseTab closes one of the conversation's tabs: its "x" in
// the panel. Closing the active tab makes the one before it active.
func (d *Daemon) handleBrowserCloseTab(w http.ResponseWriter, r *http.Request) {
	id, ok := d.browserOn(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := d.Browser.CloseTabID(ctx, id, r.PathValue("tab")); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	// A limit of its own: the close can use most of the one above,
	// waiting for the next tab to paint.
	listCtx, cancelList := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancelList()
	writeJSON(w, http.StatusOK, map[string]any{"tabs": tabList(d.Browser.Tabs(listCtx, id))})
}

// handleBrowserSize makes the conversation's page as tall as fills the
// panel's frame at the page's width: the panel sends the frame's size
// when it starts showing the conversation and when the frame is resized
// (the window, the panel, or the panels around it). Answers the page's
// size. Starts no browser: a conversation with no tab yet opens its first
// one at this height.
func (d *Daemon) handleBrowserSize(w http.ResponseWriter, r *http.Request) {
	id, ok := d.browserFor(w, r)
	if !ok {
		return
	}
	var req struct {
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !(req.Width > 0) || !(req.Height > 0) || math.IsInf(req.Width, 0) || math.IsInf(req.Height, 0) {
		writeError(w, http.StatusBadRequest, errors.New("width and height are the frame's size, both above 0"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	h, err := d.Browser.SetHeight(ctx, id, browser.HeightFor(req.Width, req.Height))
	if err != nil {
		// A tab not told: the panel sends the size again at its next
		// poll, rather than taking it as done.
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"width": browser.ViewportWidth, "height": h})
}

// handleBrowserNavigate is the panel's address bar and its back, forward
// and reload buttons. It opens the tab if the conversation has none, so
// the person can start the browser themselves.
func (d *Daemon) handleBrowserNavigate(w http.ResponseWriter, r *http.Request) {
	id, ok := d.browserOn(w, r)
	if !ok {
		return
	}
	var req struct {
		URL    string `json:"url"`
		Action string `json:"action"` // back, forward, reload; empty with url
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	tab, err := d.Browser.Tab(ctx, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	if d.openedTooLate(w, id) {
		return
	}
	switch req.Action {
	case "":
		if req.URL == "" {
			// Opening the browser with nothing in it: the tab is enough.
			break
		}
		// A file the person opens may load what is beside it: its
		// images, styles and scripts. The model reading it is asked
		// for on its own (the browser tool's permitFile).
		if u, nerr := browser.NormalizeURL(req.URL); nerr == nil && browser.IsFileURL(u) {
			path, perr := browser.FilePath(u)
			if perr != nil {
				writeError(w, http.StatusBadRequest, perr)
				return
			}
			d.Browser.AllowFile(id, path)
		}
		err = tab.Navigate(ctx, req.URL)
	case "back":
		err = tab.History(ctx, -1)
	case "forward":
		err = tab.History(ctx, 1)
	case "reload":
		err = tab.Reload(ctx)
	default:
		err = fmt.Errorf("unknown action %q", req.Action)
	}
	if errors.Is(err, browser.ErrBlocked) {
		writeError(w, http.StatusForbidden, errors.New(`a permission rule for "browser" denies that page, and it was not loaded`))
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	loc, _ := tab.Location(ctx)
	writeJSON(w, http.StatusOK, map[string]any{"url": loc.URL, "title": loc.Title})
}

// handleBrowserInput is the person clicking, scrolling and typing in the
// panel: one event per request, in the page's own pixels.
func (d *Daemon) handleBrowserInput(w http.ResponseWriter, r *http.Request) {
	id, ok := d.browserOn(w, r)
	if !ok {
		return
	}
	var req struct {
		Mouse *browser.MouseEvent `json:"mouse"`
		Key   *browser.KeyEvent   `json:"key"`
		Text  string              `json:"text"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tab := d.Browser.Existing(id)
	if tab == nil {
		writeError(w, http.StatusConflict, errors.New("this conversation has no browser tab"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var err error
	switch {
	case req.Mouse != nil:
		err = tab.Mouse(ctx, *req.Mouse)
	case req.Key != nil:
		err = tab.KeyEvent(ctx, *req.Key)
	case req.Text != "":
		err = tab.Type(ctx, req.Text)
	default:
		err = errors.New("nothing to send: give mouse, key or text")
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleBrowserSelection is the text selected in the conversation's page,
// for the panel's copy: the browser is headless and keeps a clipboard of
// its own, so the panel writes what this returns to the person's.
func (d *Daemon) handleBrowserSelection(w http.ResponseWriter, r *http.Request) {
	id, ok := d.browserOn(w, r)
	if !ok {
		return
	}
	tab := d.Browser.Existing(id)
	if tab == nil {
		writeError(w, http.StatusConflict, errors.New("this conversation has no browser tab"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	text, err := tab.Selection(ctx)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": text})
}

// handleBrowserImport copies the person's everyday browser profile in
// again, for logins made there since the last time. Every conversation's
// tab closes, since the browser is restarted on the new copy.
func (d *Daemon) handleBrowserImport(w http.ResponseWriter, r *http.Request) {
	if d.Browser == nil {
		writeError(w, http.StatusNotFound, errors.New("this daemon has no browser"))
		return
	}
	// Only with the browser on, which is when the settings window offers
	// the button: copying somebody's whole profile is not something a
	// stray request should do while the feature is off.
	if !d.Loop.Config.BrowserLive() {
		writeError(w, http.StatusConflict, errors.New("the browser is off; turn it on first"))
		return
	}
	rep, err := d.Browser.Import()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": rep.From, "profile": rep.Profile, "skipped": rep.Skipped})
}

// browserImport is what the last copy of the person's profile did, for
// the settings window to say, nil before the first.
func (d *Daemon) browserImport() map[string]any {
	if d.Browser == nil {
		return nil
	}
	rep := d.Browser.LastImport()
	if rep == nil {
		return nil
	}
	skipped := rep.Skipped
	if skipped == nil {
		skipped = []string{}
	}
	return map[string]any{"from": rep.From, "profile": rep.Profile, "skipped": skipped}
}

// handleSetBrowser turns the browser on or off live and persists it, with
// the same two-part answer as the Smart Agent switch.
func (d *Daemon) handleSetBrowser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	d.Loop.Config.SetBrowserRuntime(req.Enabled)
	if !req.Enabled && d.Browser != nil {
		// Off means off: the browser and every tab in it close now, not
		// when the daemon next restarts.
		d.Browser.Close()
	}
	seq, held := d.settingsChanged()
	resp := map[string]any{"browser": held["browser"], "seq": seq, "epoch": d.settingsEpoch, "applied": true, "persisted": true}
	if d.Broker.ConfigPath != "" {
		if err := config.SetBrowserInFile(d.Broker.ConfigPath, req.Enabled); err != nil {
			resp["persisted"] = false
			resp["error"] = notPersisted(err)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// snapshotFile is the name a browser capture is saved under (see the
// browser tool's snapshotName), and nothing else: the route below serves
// files from a directory by name, and a name is all it may be given.
var snapshotFile = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9]{3,}\.png$`)

// handleSnapshot serves a capture the browser tool saved, for the
// transcript to show under the call that took it.
// handleSetBrowserRestore turns opening the browser's tabs again after a
// restart on or off live, and persists it. Off removes what this daemon
// kept for it, and the tabs still waiting to be opened.
func (d *Daemon) handleSetBrowserRestore(w http.ResponseWriter, r *http.Request) {
	if !d.sameSiteGuard(w, r, "the browser setting") {
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	d.Loop.Config.SetBrowserRestoreRuntime(req.Enabled)
	d.SetBrowserRestore(req.Enabled)
	seq, held := d.settingsChanged()
	resp := map[string]any{"browser_restore": held["browser_restore"], "seq": seq, "epoch": d.settingsEpoch, "applied": true, "persisted": true}
	if d.Broker.ConfigPath != "" {
		if err := config.SetBrowserRestoreInFile(d.Broker.ConfigPath, req.Enabled); err != nil {
			resp["persisted"] = false
			resp["error"] = notPersisted(err)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// recordedSnapshot is the path a tool.end in the conversation's log gives
// for the snapshot called name, or "". Only a path in a .localcode
// snapshots directory, which is the only place the tool saves.
func (d *Daemon) recordedSnapshot(id, name string) string {
	evs, err := d.Loop.Store.Events(id, 0)
	if err != nil {
		return ""
	}
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Type != events.TypeToolEnd {
			continue
		}
		path, _ := evs[i].Data["snapshot"].(string)
		if path == "" || !filepath.IsAbs(path) || filepath.Base(path) != name {
			continue
		}
		dir := filepath.Dir(path)
		if filepath.Base(dir) == "snapshots" && filepath.Base(filepath.Dir(dir)) == ".localcode" {
			return path
		}
	}
	return ""
}

func (d *Daemon) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !snapshotFile.MatchString(name) {
		writeError(w, http.StatusNotFound, errors.New("no such snapshot"))
		return
	}
	id := r.PathValue("id")
	if _, err := d.Loop.Store.Get(id); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	serve := func(path string) bool {
		fi, err := os.Lstat(path)
		if err != nil || !fi.Mode().IsRegular() {
			return false
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, path)
		return true
	}
	// The same directory the tool saved into: under the conversation's
	// working directory (its workspace, or else the project), or under
	// the home directory with neither.
	if dir, err := agent.SnapshotDir(d.Loop.SessionDir(id)); err == nil && serve(filepath.Join(dir, name)) {
		return
	}
	// The apps tool keeps its pictures apart from every workspace, one
	// directory per conversation (agent.AppsSnapshotDir).
	if dir := agent.AppsSnapshotDir(d.Loop.AppsSnapshots, id); dir != "" && serve(filepath.Join(dir, name)) {
		return
	}
	// Taken before the conversation moved to another working directory:
	// the call's tool.end names where it was saved.
	if path := d.recordedSnapshot(id, name); path != "" && serve(path) {
		return
	}
	writeError(w, http.StatusNotFound, errors.New("no such snapshot"))
}
