//go:build windows

package appctl

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// One connected window.

// Budgets for a read, as the design sets them.
const (
	defaultReadNodes = 300
	maxReadNodes     = 800
	readTextBudget   = 24 * 1024
	maxNameRunes     = 400
	maxValueRunes    = 4000
	maxTextRunes     = 16 * 1024
	maxFindResults   = 50
	findVisitBudget  = 4000
	readVisitBudget  = 6000
	maxDepth         = 64

	// documentWait is how long the first read of a Chromium window waits
	// for its document: Chromium turns accessibility on when a client
	// first asks, and the page's tree arrives a moment later.
	documentWait = 5 * time.Second
	// maxSiblings bounds the children of one element a document search
	// looks at: a list of tens of thousands is not where a page is.
	maxSiblings = 500
	// minDocumentSide is the smallest a document is to count as a page
	// the window shows: a page a person can see, read or click.
	minDocumentSide = 16

	// fingerprintBudget bounds one look at what an action changed, so
	// the report of an action cannot outlast the action.
	fingerprintBudget = 1500 * time.Millisecond

	// workingQuiet is how long after the person's own input in the app
	// the model's input and actions are refused: they are working in it.
	workingQuiet = 10 * time.Second
	// frontQuiet is how long the person must have left the computer
	// alone before the model may bring a window to the front.
	frontQuiet = 3 * time.Second
)

// skipHungCheckForTest lets the end-to-end test send a UI Automation call
// into a stuck app, to see the timeouts and the watchdog end it.
var skipHungCheckForTest atomic.Bool

// allowAddressForTest is one of this computer's own network addresses
// the end-to-end test serves its chat page on, taken off the addresses
// a browser's tab is refused on. Every page this computer serves is
// refused otherwise, and the test needs one it may act in; loopback
// stays refused whatever this holds.
var allowAddressForTest atomic.Pointer[string]

type target struct {
	b        *backend
	hwnd     uintptr
	pid      uint32
	created  uint64
	class    string
	exe      string
	path     string
	browser  bool
	chromium bool
	// appPID and appCreated are a Store app's own process inside its
	// frame (the frame's process otherwise), as named at connect.
	appPID     uint32
	appCreated uint64

	// mu serializes calls on the connection; w is the worker they run
	// on, replaced when the watchdog abandons one.
	mu     sync.Mutex
	w      *worker
	closed atomic.Bool

	picMu sync.Mutex
	// pic is the frame of the last picture, whose factor read
	// rectangles and clicks use while the window keeps its size.
	pic Frame
	// shown is the frame of the last coordinates the model was given (a
	// picture, or a read's rectangles): a click in picture pixels means
	// a place in that frame, and only there.
	shown Frame

	dnsMu sync.Mutex
	dns   map[string]dnsAnswer
}

type dnsAnswer struct {
	local bool
	at    time.Time
}

// errClosed is a call on, or still running when, the connection closed.
var errClosed = fmt.Errorf("%w: %v", ErrGone, errNotConnected)

// do runs fn on the connection's worker after the checks every call
// makes. The worker's UI Automation client is fn's to use. Results come
// back through callTarget, never through variables fn writes: a job the
// watchdog gave up on runs on, on its own thread.
func (t *target) do(ctx context.Context, fn func(s *uiaState, w *worker) error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed.Load() {
		return errClosed
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := t.check(); err != nil {
		return err
	}
	if !skipHungCheckForTest.Load() && !responding(t.hwnd, 1000) {
		return fmt.Errorf("%w: %s is not responding", ErrNotResponding, t.exe)
	}
	if t.w == nil || t.w.dead.Load() {
		t.w = startWorker("app "+t.exe, t.b.logf)
	}
	w := t.w
	err := w.do(func(w *worker) error {
		s, err := w.automation()
		if err != nil {
			return err
		}
		s.timeouts = 0
		s.ctx = ctx
		err = fn(s, w)
		s.ctx = nil
		if err == nil && s.timeouts > 0 {
			// The walk stopped short because the app stopped
			// answering; what it read is not the window.
			err = fmt.Errorf("%w: %s stopped answering during the call", ErrNotResponding, t.exe)
		}
		return err
	})
	if errors.Is(err, errStuck) {
		t.w = nil
		return fmt.Errorf("%w (%s); its element ids are gone, read again", err, t.exe)
	}
	return err
}

// callTarget runs fn as do does and hands back what it made, only when
// it finished: from a job the watchdog gave up on nothing comes back,
// and that job's late result goes into a channel nobody reads rather
// than into the caller's variables.
func callTarget[T any](t *target, ctx context.Context, fn func(s *uiaState, w *worker) (T, error)) (T, error) {
	res := make(chan T, 1)
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		v, err := fn(s, w)
		res <- v
		return err
	})
	var v T
	select {
	case v = <-res:
	default:
	}
	return v, err
}

// halted is stopped for the call s is running.
func (t *target) halted(s *uiaState, w *worker) error {
	return t.stopped(s.callCtx(), w)
}

// stopped reports whether a call in flight should end now: the
// connection closed, its context ended, or its worker was given up on.
func (t *target) stopped(ctx context.Context, w *worker) error {
	switch {
	case t.closed.Load():
		return errClosed
	case w != nil && w.dead.Load():
		return errStuck
	case ctx.Err() != nil:
		return ctx.Err()
	}
	return nil
}

// check is what every call makes first: the backend can work now, the
// window is still the one connected (handle, process, process start; a
// Store app's own process too), still shown, and still allowed.
func (t *target) check() error {
	if err := t.b.available(); err != nil {
		return err
	}
	if !isWindow(t.hwnd) {
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	if pid, _ := windowPID(t.hwnd); pid != t.pid {
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	f, ok := t.b.measure(t.hwnd)
	if !ok || f.pid != t.pid || f.created != t.created {
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	if f.flags&FlagInvisible != 0 {
		return fmt.Errorf("%w: the window is hidden", ErrGone)
	}
	f, err := t.asConnected(f)
	if err != nil {
		return err
	}
	if why := f.refused(); why != "" {
		return fmt.Errorf("%w: %s", ErrRefused, why)
	}
	return nil
}

// asConnected is f as the connection judges it. A Store app's frame
// that hosts another app than the one connected has ended; one whose
// app process cannot be found now (a minimized or suspended app leaves
// its frame) is still the app named at connect.
func (t *target) asConnected(f facts) (facts, error) {
	resolved := f.flags&FlagUnresolvedApp == 0
	if !sameApp(t.appPID, t.appCreated, f.appPID, f.appCreated, resolved) {
		return f, fmt.Errorf("%w: the window now shows another app", ErrGone)
	}
	if !resolved {
		f.exe, f.path = t.exe, t.path
		f.flags &^= FlagUnresolvedApp
	}
	return f, nil
}

// frame is where the window is now, with the factor its pictures get.
func (t *target) frame() Frame {
	r, _ := frameBounds(t.hwnd)
	f := FrameFor(int(r.Left), int(r.Top), r.w(), r.h())
	t.picMu.Lock()
	if t.pic.W == f.W && t.pic.H == f.H && t.pic.Scale > f.Scale {
		f.Scale = t.pic.Scale
	}
	t.picMu.Unlock()
	return f
}

// showed records the frame of coordinates just given to the model.
func (t *target) showed(f Frame) {
	t.picMu.Lock()
	t.shown = f
	t.picMu.Unlock()
}

func (t *target) Info(ctx context.Context) (Window, error) {
	if t.closed.Load() {
		return Window{}, errClosed
	}
	f, ok := t.b.measure(t.hwnd)
	if !ok || f.pid != t.pid || f.created != t.created {
		return Window{}, fmt.Errorf("%w: the window closed", ErrGone)
	}
	if f.flags&FlagInvisible != 0 {
		return Window{}, fmt.Errorf("%w: the window is hidden", ErrGone)
	}
	f, err := t.asConnected(f)
	if err != nil {
		return Window{}, err
	}
	return t.b.window(f), nil
}

func (t *target) Addresses(ctx context.Context) ([]string, error) {
	if !t.browser {
		return nil, nil
	}
	return callTarget(t, ctx, func(s *uiaState, w *worker) ([]string, error) {
		return t.pageURLs(s, w)
	})
}

// docSet is what a search of a browser window found: every document on
// screen that is not inside another, the active tab's first (the page a
// read starts at), and the address bar when the search passed one.
type docSet struct {
	docs    []uintptr
	omnibox uintptr
}

// activeFirst puts the active tab's document first: the one whose address
// is the address bar's. Documents come largest first, and the largest is
// not always the tab: developer tools docked beside a page can be larger
// than it. With no address bar to read, or none alike, the largest stays
// first.
func (d *docSet) activeFirst() {
	if len(d.docs) < 2 {
		return
	}
	bar := omniboxURL(d.omnibox)
	if bar == "" {
		return
	}
	for i, doc := range d.docs {
		if v, err := currentString(doc, propValueValue); err == nil && sameAddress(v, bar) {
			copy(d.docs[1:i+1], d.docs[:i])
			d.docs[0] = doc
			return
		}
	}
}

func (d *docSet) main() uintptr {
	if len(d.docs) == 0 {
		return 0
	}
	return d.docs[0]
}

func (d *docSet) release() {
	for _, x := range d.docs {
		release(x)
	}
	release(d.omnibox)
	*d = docSet{}
}

// readRoot is where a read starts: the window, or in a Chromium window
// the page's document, below the browser's own tabs and toolbars.
func (t *target) readRoot(s *uiaState, w *worker, cache uintptr) (uintptr, error) {
	if t.chromium {
		ds, err := t.findDocuments(s, w)
		if err != nil {
			return 0, err
		}
		main := ds.main()
		addRef(main)
		ds.release()
		if main != 0 {
			if cache == s.small {
				return main, nil
			}
			u, err := s.updated(main, cache)
			release(main)
			return u, err
		}
	}
	return s.fromHandle(t.hwnd, cache)
}

// findDocuments searches the window for its documents. The first search
// on a connection waits up to documentWait for a document with content to
// appear.
func (t *target) findDocuments(s *uiaState, w *worker) (docSet, error) {
	wait := time.Duration(0)
	if !s.docWaited {
		wait = documentWait
		s.docWaited = true
	}
	deadline := time.Now().Add(wait)
	for {
		ds, err := t.searchDocuments(s, w)
		if err != nil || (ds.main() != 0 && s.firstChildExists(ds.main())) || time.Now().After(deadline) {
			if err == nil {
				ds.activeFirst()
			}
			return ds, err
		}
		ds.release()
		if err := t.halted(s, w); err != nil {
			return docSet{}, err
		}
		w.alive()
		time.Sleep(250 * time.Millisecond)
	}
}

func (s *uiaState) firstChildExists(el uintptr) bool {
	c := s.firstChild(el, s.small)
	release(c)
	return c != 0
}

// searchDocuments walks the control view breadth first, not into
// documents, for the documents on screen and the address bar. Each
// element's children are looked at up to maxSiblings.
func (t *target) searchDocuments(s *uiaState, w *worker) (docSet, error) {
	root, err := s.fromHandle(t.hwnd, s.small)
	if err != nil {
		return docSet{}, err
	}
	type item struct {
		el    uintptr
		depth int
	}
	type found struct {
		el   uintptr
		area int
	}
	queue := []item{{root, 0}}
	var docs []found
	var ds docSet
	defer func() {
		for _, it := range queue {
			release(it.el)
		}
	}()
	for visits := 0; len(queue) > 0 && visits < 1500 && t.halted(s, w) == nil; visits++ {
		it := queue[0]
		queue = queue[1:]
		w.alive()
		p := readCached(it.el, false)
		switch {
		case p.ct == ctDocument:
			if !p.offscreen && p.r.w() >= minDocumentSide && p.r.h() >= minDocumentSide {
				docs = append(docs, found{it.el, p.r.w() * p.r.h()})
			} else {
				release(it.el)
			}
			continue
		case p.ct == ctEdit && p.class == "OmniboxViewViews" && ds.omnibox == 0:
			ds.omnibox = it.el
			continue
		}
		if it.depth < 16 {
			n := 0
			for c := s.firstChild(it.el, s.small); c != 0; n++ {
				if n >= maxSiblings {
					release(c)
					break
				}
				queue = append(queue, item{c, it.depth + 1})
				w.alive()
				c = s.nextSibling(c, s.small)
			}
		}
		release(it.el)
	}
	sort.SliceStable(docs, func(i, j int) bool { return docs[i].area > docs[j].area })
	for _, d := range docs {
		ds.docs = append(ds.docs, d.el)
	}
	// A search cut short found only some of the documents: none is
	// given, since a check over some of them is no check. It is cut
	// short by the call being stopped, or by a step the app did not
	// answer, which ends every step after it.
	if err := t.halted(s, w); err != nil {
		ds.release()
		return docSet{}, err
	}
	if s.timeouts > 0 {
		ds.release()
		return docSet{}, fmt.Errorf("%w: %s stopped answering", ErrNotResponding, t.exe)
	}
	return ds, nil
}

// omniboxURL is the address bar's address, as an address to check.
func omniboxURL(omnibox uintptr) string {
	if omnibox == 0 {
		return ""
	}
	v, err := currentString(omnibox, propValueValue)
	if err != nil {
		return ""
	}
	return AddressBarURL(v)
}

// pageURLs are the addresses of every page the window shows: a split
// view, a side panel and docked developer tools are each a document of
// their own beside the tab's, and each is on the screen, in a picture,
// and under a click. A document whose address cannot be read is an
// error: what cannot be checked is not shown or acted on.
func (t *target) pageURLs(s *uiaState, w *worker) ([]string, error) {
	ds, err := t.findDocuments(s, w)
	if err != nil {
		return nil, err
	}
	defer ds.release()
	var out []string
	for i, d := range ds.docs {
		v, err := currentString(d, propValueValue)
		if v = strings.TrimSpace(v); err != nil || v == "" {
			// The address bar speaks for the one page of a window
			// that shows one.
			b := omniboxURL(ds.omnibox)
			switch {
			case len(ds.docs) == 1 && b != "":
				v = b
			case i > 0:
				return nil, fmt.Errorf("%w: the address of %s could not be read", ErrRefused, paneSubject)
			default:
				return nil, fmt.Errorf("%w: the address of the active tab could not be read", ErrRefused)
			}
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		if b := omniboxURL(ds.omnibox); b != "" {
			return []string{b}, nil
		}
		return nil, fmt.Errorf("%w: the address of the active tab could not be read", ErrRefused)
	}
	return out, nil
}

// checkURL refuses a browser any of whose shown pages is not an address
// the model may see or act on.
func (t *target) checkURL(s *uiaState, w *worker) error {
	if !t.browser {
		return nil
	}
	urls, err := t.pageURLs(s, w)
	if err != nil {
		return err
	}
	local := t.b.localNames()
	if allowed := allowAddressForTest.Load(); allowed != nil {
		kept := make([]string, 0, len(local))
		for _, l := range local {
			if l != *allowed {
				kept = append(kept, l)
			}
		}
		local = kept
	}
	for i, raw := range urls {
		subject := "the active tab"
		if i > 0 {
			subject = paneSubject
		}
		if why := urlRefusal(raw, local, subject); why != "" {
			return fmt.Errorf("%w: %s", ErrRefused, why)
		}
		if u, _ := url.Parse(raw); u != nil {
			if host := HostOfURL(u); host != "" && t.resolvesHere(host) {
				return fmt.Errorf("%w: the host %s of a page this window shows is this computer, where localcode itself is served", ErrRefused, host)
			}
		}
	}
	return nil
}

// resolvesHere reports whether a host name resolves to this machine: a
// name that points at 127.0.0.1 reaches the daemon as surely as
// "localhost" does. Answers are kept for 30 seconds; a name that does
// not resolve within the bound is taken as not this machine, since the
// browser could not reach it either.
func (t *target) resolvesHere(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	if _, ok := browserIP(host); ok {
		return false
	}
	t.dnsMu.Lock()
	if a, ok := t.dns[host]; ok && time.Since(a.at) < 30*time.Second {
		t.dnsMu.Unlock()
		return a.local
	}
	t.dnsMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	local := false
	if err == nil {
		mine := LocalAddresses()
		for _, a := range addrs {
			a = a.Unmap()
			if localIP(a) {
				local = true
			}
			for _, m := range mine {
				if a == m {
					local = true
				}
			}
		}
	}
	t.dnsMu.Lock()
	if t.dns == nil {
		t.dns = map[string]dnsAnswer{}
	}
	t.dns[host] = dnsAnswer{local: local, at: time.Now()}
	t.dnsMu.Unlock()
	return local
}

// walk reads the tree under root.
type walk struct {
	t       *target
	s       *uiaState
	w       *worker
	f       Frame
	nodes   []Node
	max     int
	visits  int
	budget  int
	text    int
	values  bool
	match   func(ct int32, name string) bool
	stopped bool
}

// visit reads el (which it owns) and what is below it. el is named (the
// id table then holds it) or released.
func (k *walk) visit(el uintptr, depth int, parentName string) {
	k.w.alive()
	k.visits++
	if k.stopped || k.visits > k.budget || depth > maxDepth || len(k.nodes) >= k.max || k.text > readTextBudget ||
		k.t.halted(k.s, k.w) != nil {
		k.stopped = true
		release(el)
		return
	}
	p := readCached(el, true)
	if k.match == nil && repeatsParent(p.ct, p.name, parentName) {
		release(el)
		return
	}
	first := k.s.firstChild(el, k.s.full)
	var second uintptr
	if first != 0 {
		second = k.s.nextSibling(first, k.s.full)
	}
	if k.match == nil && first != 0 && second == 0 && collapses(p.ct, p.name, 1) {
		release(el)
		k.visit(first, depth, parentName)
		return
	}
	emit := k.match == nil || k.match(p.ct, p.name)
	if emit {
		n := Node{
			Depth:     depth,
			Role:      RoleName(p.ct),
			Name:      cut(p.name, maxNameRunes),
			Rect:      k.f.RectToPicture(int(p.r.Left), int(p.r.Top), int(p.r.Right), int(p.r.Bottom)),
			Framework: p.framework,
			Enabled:   p.enabled,
			Focused:   p.focused,
			Offscreen: p.offscreen,
			Password:  p.password,
			Can:       p.can,
		}
		// A password field's value is never read.
		if k.values && p.canValue && !p.password {
			if v, err := currentString(el, propValueValue); err == nil {
				n.Value = cut(v, maxValueRunes)
			}
		}
		k.text += len(n.Name) + len(n.Value)
		n.ID = k.s.ids.name(runtimeKey(p.rid), p.name, p.ct, el)
		k.nodes = append(k.nodes, n)
	} else {
		release(el)
	}
	// Each child's next sibling is fetched before the child is visited,
	// since the visit may release the child. The first child's was
	// fetched above.
	c, next, known := first, second, true
	for c != 0 {
		if !known {
			next = k.s.nextSibling(c, k.s.full)
		}
		k.visit(c, depth+1, p.name)
		if k.stopped {
			release(next)
			return
		}
		c, known = next, false
	}
}

// finish is a walk's nodes, or why it ended early without them.
func (k *walk) finish(ctx context.Context) ([]Node, error) {
	if err := k.t.stopped(ctx, k.w); err != nil {
		return nil, err
	}
	return k.nodes, nil
}

func (t *target) Read(ctx context.Context, opts ReadOptions) ([]Node, error) {
	max := opts.MaxNodes
	if max <= 0 {
		max = defaultReadNodes
	}
	if max > maxReadNodes {
		max = maxReadNodes
	}
	return callTarget(t, ctx, func(s *uiaState, w *worker) ([]Node, error) {
		if err := t.checkURL(s, w); err != nil {
			return nil, err
		}
		root, err := t.startAt(s, w, opts.Root)
		if err != nil {
			return nil, err
		}
		f := t.frame()
		k := &walk{t: t, s: s, w: w, f: f, max: max, budget: readVisitBudget, values: true}
		k.visit(root, 0, "")
		nodes, err := k.finish(ctx)
		if err == nil {
			t.showed(f)
		}
		return nodes, err
	})
}

// startAt is the element a read or find starts at: a named element, or
// the window (the page's document in a Chromium window).
func (t *target) startAt(s *uiaState, w *worker, id string) (uintptr, error) {
	if strings.TrimSpace(id) == "" {
		return t.readRoot(s, w, s.full)
	}
	el, _, err := t.resolve(s, w, id, s.full)
	return el, err
}

// resolve is the element an id names, as a new reference with cache's
// properties fetched now, after checking it is still there, still what
// it was (its name and control type), and still in the connected window:
// an element can leave the window it was read in (a browser tab dragged
// out into a window of its own keeps its elements), and an id must never
// reach a window that was not connected.
func (t *target) resolve(s *uiaState, w *worker, id string, cache uintptr) (uintptr, props, error) {
	id = strings.TrimSpace(id)
	e := s.ids.get(id)
	if e == nil {
		return 0, props{}, fmt.Errorf("%w (%s)", ErrStale, id)
	}
	u, err := s.updated(e.el, cache)
	if err != nil {
		s.ids.forget(id)
		return 0, props{}, fmt.Errorf("%w (%s)", ErrStale, id)
	}
	p := readCached(u, cache == s.full)
	if !e.still(p.name, p.ct) {
		release(u)
		return 0, props{}, fmt.Errorf("%w (%s is now %s %q, was %s %q)", ErrStale, id, RoleName(p.ct), p.name, RoleName(e.ct), e.name)
	}
	in, err := t.inWindow(s, w, u)
	if err != nil {
		// The walk up did not finish: the app stopped answering, or the
		// call was stopped. The element may well be in the window.
		release(u)
		return 0, props{}, err
	}
	if !in {
		release(u)
		s.ids.forget(id)
		return 0, props{}, fmt.Errorf("%w (%s is no longer in this window)", ErrStale, id)
	}
	return u, p, nil
}

// maxParentHops bounds inWindow's walk up. A read collapses chains of
// unnamed single-child wrappers without counting them as depth, and a
// read under an element starts its depth again, so an element a read
// gave can be far more than maxDepth steps below a window handle.
const maxParentHops = 512

// inWindow reports whether el is part of the connected window: the
// nearest window handle at or above it is the window's, one of its own
// windows (a dialog, a popup), or a menu its process opened. An error is
// a walk that did not finish.
func (t *target) inWindow(s *uiaState, w *worker, el uintptr) (bool, error) {
	cur := el
	addRef(cur)
	defer func() { release(cur) }()
	for i := 0; i < maxParentHops; i++ {
		if h := cachedHandle(cur); h != 0 {
			return t.owns(h), nil
		}
		w.alive()
		if err := t.halted(s, w); err != nil {
			return false, err
		}
		p := s.parent(cur, s.small)
		if p == 0 {
			if s.timeouts > 0 {
				return false, fmt.Errorf("%w: %s stopped answering", ErrNotResponding, t.exe)
			}
			return false, nil
		}
		release(cur)
		cur = p
	}
	return false, nil
}

func (t *target) Find(ctx context.Context, role, name string) ([]Node, error) {
	want := strings.ToLower(strings.TrimSpace(name))
	if strings.TrimSpace(role) != "" {
		known := false
		for _, n := range controlTypes {
			if strings.EqualFold(n, strings.TrimSpace(role)) {
				known = true
			}
		}
		if !known {
			return nil, fmt.Errorf("unknown role %q; roles are the control types a read shows (Button, Edit, ListItem, ...)", role)
		}
	}
	return callTarget(t, ctx, func(s *uiaState, w *worker) ([]Node, error) {
		if err := t.checkURL(s, w); err != nil {
			return nil, err
		}
		root, err := t.readRoot(s, w, s.full)
		if err != nil {
			return nil, err
		}
		f := t.frame()
		k := &walk{t: t, s: s, w: w, f: f, max: maxFindResults, budget: findVisitBudget, values: true,
			match: func(ct int32, n string) bool {
				return RoleMatches(ct, role) && (want == "" || strings.Contains(strings.ToLower(n), want))
			}}
		k.visit(root, 0, "")
		nodes, err := k.finish(ctx)
		if err == nil {
			t.showed(f)
		}
		return nodes, err
	})
}

func (t *target) Text(ctx context.Context, element string) (string, error) {
	return callTarget(t, ctx, func(s *uiaState, w *worker) (string, error) {
		if err := t.checkURL(s, w); err != nil {
			return "", err
		}
		el, p, err := t.resolve(s, w, element, s.full)
		if err != nil {
			return "", err
		}
		defer release(el)
		if p.password {
			return "", fmt.Errorf("%w: a password field's text is never read", ErrRefused)
		}
		text, ok, err := s.textOf(el, maxTextRunes)
		if err != nil {
			return "", err
		}
		if !ok {
			// No text pattern anywhere above: the names and values
			// below, one per line.
			k := &walk{t: t, s: s, w: w, f: t.frame(), max: maxReadNodes, budget: readVisitBudget, values: true}
			addRef(el)
			k.visit(el, 0, "")
			nodes, err := k.finish(ctx)
			if err != nil {
				return "", err
			}
			var b strings.Builder
			for _, n := range nodes {
				line := strings.TrimSpace(n.Name)
				if n.Value != "" && n.Value != n.Name {
					line = strings.TrimSpace(line + " " + n.Value)
				}
				if line != "" {
					b.WriteString(line)
					b.WriteByte('\n')
				}
			}
			text = b.String()
		}
		return cut(text, maxTextRunes), nil
	})
}

// errNotDPIAware refuses what needs screen pixels on a thread Windows
// would not make per-monitor DPI aware: on a scaled display every
// rectangle, picture and click would be in another space.
var errNotDPIAware = fmt.Errorf("%w: this Windows could not give localcode's worker per-monitor DPI awareness, so pictures and clicks would land in the wrong place", ErrUnavailable)

func (t *target) Screenshot(ctx context.Context) (Picture, error) {
	return callTarget(t, ctx, func(s *uiaState, w *worker) (Picture, error) {
		if !w.dpiAware {
			return Picture{}, errNotDPIAware
		}
		if err := t.checkURL(s, w); err != nil {
			return Picture{}, err
		}
		if isIconic(t.hwnd) {
			return Picture{}, fmt.Errorf("%w: the window is minimized, and is never restored for a picture; read it instead, or restore it yourself", ErrRefused)
		}
		img, f, err := capture(t.hwnd)
		if err != nil {
			return Picture{}, err
		}
		w.alive()
		if IsBlank(img) {
			return Picture{}, fmt.Errorf("%w: %s", ErrRefused, blankPictureReason)
		}
		p, f, err := EncodePicture(img, f)
		if err != nil {
			return Picture{}, err
		}
		if err := t.stopped(ctx, w); err != nil {
			return Picture{}, err
		}
		t.picMu.Lock()
		t.pic, t.shown = f, f
		t.picMu.Unlock()
		return p, nil
	})
}

func (t *target) Act(ctx context.Context, action, element, value string) (Change, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "invoke", "toggle", "expand", "collapse", "select", "focus", "set_value":
	default:
		return Change{}, fmt.Errorf("unknown action %q: invoke, toggle, expand, collapse, select, focus or set_value", action)
	}
	var applied atomic.Bool
	ch, err := callTarget(t, ctx, func(s *uiaState, w *worker) (Change, error) {
		if err := t.personWorking(); err != nil {
			return Change{}, err
		}
		if err := t.checkURL(s, w); err != nil {
			return Change{}, err
		}
		el, p, err := t.resolve(s, w, element, s.full)
		if err != nil {
			return Change{}, err
		}
		defer release(el)
		before := t.fingerprint(ctx, s, w)
		if err := t.stopped(ctx, w); err != nil {
			return Change{}, err
		}
		if err := t.apply(s, el, p, action, value); err != nil {
			if errors.Is(err, ErrNotResponding) {
				return Change{}, fmt.Errorf("%w; it may have been carried out all the same: read before trying again", err)
			}
			return Change{}, err
		}
		applied.Store(true)
		ch := t.changeSince(ctx, s, w, before)
		return ch, t.checkURLAfter(s, w)
	})
	if errors.Is(err, errStuck) && applied.Load() {
		err = fmt.Errorf("%w: the %s was carried out, then %s stopped answering; read it before acting again", ErrNotResponding, action, t.exe)
	}
	return ch, err
}

// apply carries out one pattern action on el.
func (t *target) apply(s *uiaState, el uintptr, p props, action, value string) error {
	desc := fmt.Sprintf("%s %q", RoleName(p.ct), cut(p.name, 60))
	call := func(id int32, iid *windows.GUID, slot int) error {
		pat, err := pattern(el, id, iid)
		if err != nil {
			return err
		}
		if pat == 0 {
			return fmt.Errorf("%s cannot %s (read it to see what it can do)", desc, action)
		}
		defer release(pat)
		if hr := comCall(pat, slot); failed(hr) {
			return uiaErr(action+" on "+desc, hr)
		}
		return nil
	}
	switch action {
	case "invoke":
		return call(patInvoke, &iidInvokePattern, slotInvoke)
	case "toggle":
		return call(patToggle, &iidTogglePattern, slotToggle)
	case "expand":
		return call(patExpandCollapse, &iidExpandCollapsePattern, slotExpand)
	case "collapse":
		return call(patExpandCollapse, &iidExpandCollapsePattern, slotCollapse)
	case "select":
		return call(patSelectionItem, &iidSelectionItemPattern, slotSelect)
	case "focus":
		// Focus restores and fronts a window; a minimized one stays as
		// the person left it, as it does for pictures and input.
		if isIconic(t.hwnd) {
			return fmt.Errorf("%w: %s is minimized; focusing would restore it, which is left to you", ErrRefused, t.exe)
		}
		if ancestor(foreground(), gaRootOwner) != t.hwnd {
			if since := time.Since(t.b.sink.lastPhysical()); since < frontQuiet {
				return fmt.Errorf("%w: focusing %s would bring it to the front while you are using the computer; bring %s to the front, or wait", ErrBusy, desc, t.exe)
			}
		}
		if hr := comCall(el, slotElemSetFocus); failed(hr) {
			return uiaErr("focus on "+desc, hr)
		}
		return nil
	case "set_value":
		pat, err := pattern(el, patValue, &iidValuePattern)
		if err != nil {
			return err
		}
		if pat == 0 {
			return fmt.Errorf("%s has no value to set; focus it and type instead", desc)
		}
		defer release(pat)
		var ro int32
		if hr := comCall(pat, slotValueIsReadOnly, uintptr(unsafe.Pointer(&ro))); !failed(hr) && ro != 0 {
			return fmt.Errorf("%s is read-only", desc)
		}
		b := sysAllocString(value)
		if b == 0 && value != "" {
			return fmt.Errorf("the value could not be passed (it holds a NUL)")
		}
		defer freeBSTR(b)
		if hr := comCall(pat, slotValueSetValue, b); failed(hr) {
			return uiaErr("set_value on "+desc, hr)
		}
		return nil
	}
	return fmt.Errorf("unknown action %q", action)
}

// personWorking refuses while the person has used the app in the last
// workingQuiet: the model does not act in an app under the person's
// hands.
func (t *target) personWorking() error {
	if at := t.b.sink.lastIn(t.hwnd); !at.IsZero() && time.Since(at) < workingQuiet {
		left := workingQuiet - time.Since(at)
		return fmt.Errorf("%w: you are working in %s; the model waits until you have left it alone for %d seconds (%s more)", ErrBusy, t.exe, int(workingQuiet/time.Second), left.Round(time.Second))
	}
	return nil
}

// checkURLAfter checks a browser's address again after an action: a page
// that moved to a refused address ends the action with that reason.
func (t *target) checkURLAfter(s *uiaState, w *worker) error {
	if !t.browser {
		return nil
	}
	if err := t.checkURL(s, w); err != nil {
		if stop := t.halted(s, w); stop != nil {
			// The call was stopped (a hold, a disconnect) once the action
			// was done: nothing after it is read, and the model is told it
			// was done, so it is not done again.
			return fmt.Errorf("%w: the action was done, and then stopped (%v)", ErrRefused, stop)
		}
		return fmt.Errorf("after the action: %w", err)
	}
	return nil
}

// fingerprint is what an action may change that the model would want to
// know: the title, the focused element, and the shape of the tree.
type fingerprint struct {
	title string
	focus string
	hash  uint64
}

// focusInWindow reports whether the keyboard focus is in the connected
// window: its window (or one of its own) is in front, and the focused
// window of the thread in front is one of its own.
func (t *target) focusInWindow() bool {
	fg := foreground()
	if fg == 0 || ancestor(fg, gaRootOwner) != t.hwnd {
		return false
	}
	_, tid := windowPID(fg)
	var gti guiThreadInfo
	gti.size = uint32(unsafe.Sizeof(gti))
	if r, _, _ := procGetGUIThreadInfo.Call(uintptr(tid), uintptr(unsafe.Pointer(&gti))); r == 0 {
		return false
	}
	return gti.focus == 0 || t.owns(gti.focus)
}

// fingerprint looks at the window, within fingerprintBudget. The focused
// element counts only when the focus is in the connected window: the
// focus anywhere else is the person's, in another program, and neither
// its name nor its text is any of the model's business.
func (t *target) fingerprint(ctx context.Context, s *uiaState, w *worker) fingerprint {
	// Best effort: a walk that times out here makes the report less
	// precise and does not turn the call it reports on into a failure.
	saved := s.timeouts
	s.timeouts = 0
	defer func() { s.timeouts = saved }()
	deadline := time.Now().Add(fingerprintBudget)
	over := func() bool { return time.Now().After(deadline) || t.stopped(ctx, w) != nil }
	fp := fingerprint{title: CleanTitle(windowText(t.hwnd))}
	h := fnv.New64a()
	if t.focusInWindow() {
		if el := s.focused(); el != 0 {
			hw := cachedHandle(el)
			// Asked again after the element is in hand: the focus can
			// move between the two.
			if t.focusInWindow() && (hw == 0 || t.owns(hw)) {
				p := readCached(el, false)
				if p.name != "" || p.ct != 0 {
					fp.focus = fmt.Sprintf("%s %q", RoleName(p.ct), cut(p.name, 80))
				}
				if !p.password && !over() {
					if v, err := currentString(el, propValueValue); err == nil {
						h.Write([]byte(v))
					}
				}
			}
			release(el)
		}
	}
	if over() {
		fp.hash = h.Sum64()
		return fp
	}
	root, err := t.readRoot(s, w, s.small)
	if err == nil {
		n := 0
		var visit func(el uintptr, depth int)
		visit = func(el uintptr, depth int) {
			defer release(el)
			if n >= 150 || depth > 24 || over() {
				n = 150
				return
			}
			n++
			w.alive()
			p := readCached(el, false)
			h.Write([]byte(strconv.Itoa(int(p.ct)) + "\x00" + p.name + "\x00"))
			for c := s.firstChild(el, s.small); c != 0; {
				next := s.nextSibling(c, s.small)
				visit(c, depth+1)
				if n >= 150 {
					release(next)
					return
				}
				c = next
			}
		}
		visit(root, 0)
	}
	fp.hash = h.Sum64()
	return fp
}

// changeSince compares the window now with before, giving the app a
// moment to answer the action first.
func (t *target) changeSince(ctx context.Context, s *uiaState, w *worker, before fingerprint) Change {
	deadline := time.Now().Add(1200 * time.Millisecond)
	time.Sleep(150 * time.Millisecond)
	for {
		now := t.fingerprint(ctx, s, w)
		// Stopped while looking: what was read is not the window, so
		// there is no change to report.
		if t.stopped(ctx, w) != nil {
			return Change{}
		}
		if now != before || time.Now().After(deadline) {
			return diff(before, now)
		}
		w.alive()
		time.Sleep(250 * time.Millisecond)
	}
}

func diff(before, now fingerprint) Change {
	c := Change{Changed: before != now}
	if now.title != before.title {
		c.Title = now.title
	}
	if now.focus != before.focus {
		c.Focus = now.focus
	}
	return c
}

func (t *target) Wait(ctx context.Context, d time.Duration) (Change, error) {
	if d <= 0 {
		d = time.Second
	}
	if d > 10*time.Second {
		d = 10 * time.Second
	}
	return callTarget(t, ctx, func(s *uiaState, w *worker) (Change, error) {
		if err := t.checkURL(s, w); err != nil {
			return Change{}, err
		}
		before := t.fingerprint(ctx, s, w)
		deadline := time.Now().Add(d)
		for time.Now().Before(deadline) {
			if err := t.stopped(ctx, w); err != nil {
				return Change{}, err
			}
			w.alive()
			time.Sleep(300 * time.Millisecond)
			now := t.fingerprint(ctx, s, w)
			// A fingerprint taken as the connection closes is empty, not
			// a change: the close is the answer.
			if err := t.stopped(ctx, w); err != nil {
				return Change{}, err
			}
			if now != before {
				return diff(before, now), nil
			}
		}
		return Change{}, t.stopped(ctx, w)
	})
}

// Close ends the connection without waiting on a call in flight: the
// call sees the connection closed at its next step (a walk at each
// element, input before each chunk, a wait at each look) and ends; the
// worker is stopped once it has, its COM objects released on its own
// thread.
func (t *target) Close() {
	if t.closed.Swap(true) {
		return
	}
	t.b.forget(t)
	go func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.w != nil {
			t.w.stop()
			t.w = nil
		}
	}()
}
