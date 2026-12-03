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
	appPID   uint32
	created  uint64
	class    string
	exe      string
	path     string
	browser  bool
	chromium bool

	// mu serializes calls on the connection; w is the worker they run
	// on, replaced when the watchdog abandons one.
	mu     sync.Mutex
	w      *worker
	closed atomic.Bool

	// pic is the frame of the last picture, whose factor read
	// rectangles and clicks use while the window keeps its size.
	picMu sync.Mutex
	pic   Frame

	dnsMu sync.Mutex
	dns   map[string]dnsAnswer
}

type dnsAnswer struct {
	local bool
	at    time.Time
}

// do runs fn on the connection's worker after the checks every call
// makes. The worker's UI Automation client is fn's to use.
func (t *target) do(ctx context.Context, fn func(s *uiaState, w *worker) error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed.Load() {
		return fmt.Errorf("%w: %v", ErrGone, errNotConnected)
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
		err = fn(s, w)
		if err == nil && s.timeouts > 0 {
			// The walk stopped short because the app stopped
			// answering; what it read is not the window.
			err = fmt.Errorf("%w: %s stopped answering during the call", ErrNotResponding, t.exe)
		}
		return err
	})
	if errors.Is(err, errStuck) {
		t.w = nil
		return fmt.Errorf("%w: %s did not answer; its element ids are gone, read again", ErrNotResponding, t.exe)
	}
	return err
}

// check is what every call makes first: the backend can work now, the
// window is still the one connected (handle, process, process start),
// still shown, and still allowed.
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
	// The image is the one named at connect: a Store app's frame loses
	// its app while minimized, and is still that app.
	f.exe, f.path = t.exe, t.path
	f.flags &^= FlagUnresolvedApp
	if why := f.refused(); why != "" {
		return fmt.Errorf("%w: %s", ErrRefused, why)
	}
	return nil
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

func (t *target) Info(ctx context.Context) (Window, error) {
	if t.closed.Load() {
		return Window{}, fmt.Errorf("%w: %v", ErrGone, errNotConnected)
	}
	f, ok := t.b.measure(t.hwnd)
	if !ok || f.pid != t.pid || f.created != t.created {
		return Window{}, fmt.Errorf("%w: the window closed", ErrGone)
	}
	if f.flags&FlagInvisible != 0 {
		return Window{}, fmt.Errorf("%w: the window is hidden", ErrGone)
	}
	f.exe, f.path = t.exe, t.path
	f.flags &^= FlagUnresolvedApp
	return t.b.window(f), nil
}

func (t *target) URL(ctx context.Context) (string, error) {
	if !t.browser {
		return "", nil
	}
	var u string
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		var err error
		u, err = t.readURL(s, w)
		return err
	})
	return u, err
}

// readRoot is where a read starts: the window, or in a Chromium window
// the page's document, below the browser's own tabs and toolbars.
func (t *target) readRoot(s *uiaState, w *worker, cache uintptr) (uintptr, error) {
	if t.chromium {
		doc, omnibox, err := t.findDocument(s, w, cache)
		release(omnibox)
		if err != nil {
			return 0, err
		}
		if doc != 0 {
			return doc, nil
		}
	}
	return s.fromHandle(t.hwnd, cache)
}

// findDocument is the window's main document (the largest on screen,
// not one inside another) with cache's properties, and the address bar
// when it passes one on the way. The first search on a connection waits
// up to documentWait for a document with content to appear.
func (t *target) findDocument(s *uiaState, w *worker, cache uintptr) (doc, omnibox uintptr, err error) {
	wait := time.Duration(0)
	if !s.docWaited {
		wait = documentWait
		s.docWaited = true
	}
	deadline := time.Now().Add(wait)
	for {
		doc, omnibox, err = t.searchDocument(s, w, cache)
		if err != nil || (doc != 0 && s.firstChildExists(doc)) || time.Now().After(deadline) {
			return doc, omnibox, err
		}
		release(doc)
		release(omnibox)
		doc, omnibox = 0, 0
		w.alive()
		time.Sleep(250 * time.Millisecond)
	}
}

func (s *uiaState) firstChildExists(el uintptr) bool {
	c := s.firstChild(el, s.small)
	release(c)
	return c != 0
}

// searchDocument walks the control view breadth first, not into
// documents, for the documents and the address bar.
func (t *target) searchDocument(s *uiaState, w *worker, cache uintptr) (doc, omnibox uintptr, err error) {
	root, err := s.fromHandle(t.hwnd, s.small)
	if err != nil {
		return 0, 0, err
	}
	type item struct {
		el    uintptr
		depth int
	}
	queue := []item{{root, 0}}
	bestArea := -1
	visits := 0
	defer func() {
		for _, it := range queue {
			release(it.el)
		}
	}()
	for len(queue) > 0 && visits < 1500 {
		it := queue[0]
		queue = queue[1:]
		visits++
		w.alive()
		p := readCached(it.el, false)
		switch {
		case p.ct == ctDocument:
			area := p.r.w() * p.r.h()
			if !p.offscreen && area > bestArea {
				release(doc)
				doc, bestArea = it.el, area
			} else {
				release(it.el)
			}
			continue
		case p.ct == ctEdit && p.class == "OmniboxViewViews" && omnibox == 0:
			omnibox = it.el
			continue
		}
		if it.depth < 16 {
			for c := s.firstChild(it.el, s.small); c != 0; {
				queue = append(queue, item{c, it.depth + 1})
				c = s.nextSibling(c, s.small)
			}
		}
		release(it.el)
	}
	if doc != 0 && cache != s.small {
		u, err := s.updated(doc, cache)
		release(doc)
		if err != nil {
			release(omnibox)
			return 0, 0, err
		}
		doc = u
	}
	return doc, omnibox, nil
}

// readURL is the active tab's address: the document's value, which is
// its URL in Chromium and Firefox; else what the address bar shows.
func (t *target) readURL(s *uiaState, w *worker) (string, error) {
	doc, omnibox, err := t.findDocument(s, w, s.small)
	if err != nil {
		return "", err
	}
	defer release(doc)
	defer release(omnibox)
	if doc != 0 {
		if v, err := currentString(doc, propValueValue); err == nil && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), nil
		}
	}
	if omnibox != 0 {
		if v, err := currentString(omnibox, propValueValue); err == nil && strings.TrimSpace(v) != "" {
			v = strings.TrimSpace(v)
			// The address bar leaves out "https://"; what it shows
			// without a scheme is a web address.
			if !strings.Contains(v, "://") && !strings.HasPrefix(strings.ToLower(v), "about:") {
				v = "https://" + v
			}
			return v, nil
		}
	}
	return "", fmt.Errorf("%w: the address of the active tab could not be read", ErrRefused)
}

// checkURL refuses a browser whose active tab is not an address the model
// may see or act on.
func (t *target) checkURL(s *uiaState, w *worker) error {
	if !t.browser {
		return nil
	}
	raw, err := t.readURL(s, w)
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
	if why := URLRefusal(raw, local); why != "" {
		return fmt.Errorf("%w: %s", ErrRefused, why)
	}
	u, _ := url.Parse(raw)
	if u != nil {
		if host := HostOfURL(u); host != "" && t.resolvesHere(host) {
			return fmt.Errorf("%w: the active tab's host %s is this computer, where localcode itself is served", ErrRefused, host)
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
	if k.stopped || k.visits > k.budget || depth > maxDepth || len(k.nodes) >= k.max || k.text > readTextBudget {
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

func (t *target) Read(ctx context.Context, opts ReadOptions) ([]Node, error) {
	max := opts.MaxNodes
	if max <= 0 {
		max = defaultReadNodes
	}
	if max > maxReadNodes {
		max = maxReadNodes
	}
	var nodes []Node
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		if err := t.checkURL(s, w); err != nil {
			return err
		}
		root, err := t.startAt(s, w, opts.Root)
		if err != nil {
			return err
		}
		k := &walk{t: t, s: s, w: w, f: t.frame(), max: max, budget: readVisitBudget, values: true}
		k.visit(root, 0, "")
		nodes = k.nodes
		return nil
	})
	return nodes, err
}

// startAt is the element a read or find starts at: a named element, or
// the window (the page's document in a Chromium window).
func (t *target) startAt(s *uiaState, w *worker, id string) (uintptr, error) {
	if strings.TrimSpace(id) == "" {
		return t.readRoot(s, w, s.full)
	}
	el, _, err := t.resolve(s, id, s.full)
	return el, err
}

// resolve is the element an id names, as a new reference with cache's
// properties fetched now, after checking it is still there and still
// what it was (its name and control type).
func (t *target) resolve(s *uiaState, id string, cache uintptr) (uintptr, props, error) {
	e := s.ids.get(id)
	if e == nil {
		return 0, props{}, fmt.Errorf("%w (%s)", ErrStale, id)
	}
	u, err := s.updated(e.el, cache)
	if err != nil {
		s.ids.forget(strings.TrimSpace(id))
		return 0, props{}, fmt.Errorf("%w (%s)", ErrStale, id)
	}
	p := readCached(u, cache == s.full)
	if !e.still(p.name, p.ct) {
		release(u)
		return 0, props{}, fmt.Errorf("%w (%s is now %s %q, was %s %q)", ErrStale, id, RoleName(p.ct), p.name, RoleName(e.ct), e.name)
	}
	return u, p, nil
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
	var nodes []Node
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		if err := t.checkURL(s, w); err != nil {
			return err
		}
		root, err := t.readRoot(s, w, s.full)
		if err != nil {
			return err
		}
		k := &walk{t: t, s: s, w: w, f: t.frame(), max: maxFindResults, budget: findVisitBudget, values: true,
			match: func(ct int32, n string) bool {
				return RoleMatches(ct, role) && (want == "" || strings.Contains(strings.ToLower(n), want))
			}}
		k.visit(root, 0, "")
		nodes = k.nodes
		return nil
	})
	return nodes, err
}

func (t *target) Text(ctx context.Context, element string) (string, error) {
	var out string
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		if err := t.checkURL(s, w); err != nil {
			return err
		}
		el, p, err := t.resolve(s, element, s.full)
		if err != nil {
			return err
		}
		defer release(el)
		if p.password {
			return fmt.Errorf("%w: a password field's text is never read", ErrRefused)
		}
		text, ok, err := s.textOf(el, maxTextRunes)
		if err != nil {
			return err
		}
		if !ok {
			// No text pattern anywhere above: the names and values
			// below, one per line.
			k := &walk{t: t, s: s, w: w, f: t.frame(), max: maxReadNodes, budget: readVisitBudget, values: true}
			addRef(el)
			k.visit(el, 0, "")
			var b strings.Builder
			for _, n := range k.nodes {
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
		out = cut(text, maxTextRunes)
		return nil
	})
	return out, err
}

func (t *target) Screenshot(ctx context.Context) (Picture, error) {
	var pic Picture
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		if err := t.checkURL(s, w); err != nil {
			return err
		}
		if isIconic(t.hwnd) {
			return fmt.Errorf("%w: the window is minimized, and is never restored for a picture; read it instead, or restore it yourself", ErrRefused)
		}
		img, f, err := capture(t.hwnd)
		if err != nil {
			return err
		}
		w.alive()
		if IsBlank(img) {
			return fmt.Errorf("%w: this app blocks pictures of its window", ErrRefused)
		}
		p, f, err := EncodePicture(img, f)
		if err != nil {
			return err
		}
		t.picMu.Lock()
		t.pic = f
		t.picMu.Unlock()
		pic = p
		return nil
	})
	return pic, err
}

func (t *target) Act(ctx context.Context, action, element, value string) (Change, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "invoke", "toggle", "expand", "collapse", "select", "focus", "set_value":
	default:
		return Change{}, fmt.Errorf("unknown action %q: invoke, toggle, expand, collapse, select, focus or set_value", action)
	}
	var ch Change
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		if err := t.personWorking(); err != nil {
			return err
		}
		if err := t.checkURL(s, w); err != nil {
			return err
		}
		el, p, err := t.resolve(s, element, s.full)
		if err != nil {
			return err
		}
		defer release(el)
		before := t.fingerprint(s, w)
		if err := t.apply(s, el, p, action, value); err != nil {
			return err
		}
		ch = t.changeSince(s, w, before)
		return t.checkURLAfter(s, w)
	})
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

func (t *target) fingerprint(s *uiaState, w *worker) fingerprint {
	// Best effort: a walk that times out here makes the report less
	// precise and does not turn the call it reports on into a failure.
	saved := s.timeouts
	s.timeouts = 0
	defer func() { s.timeouts = saved }()
	fp := fingerprint{title: CleanTitle(windowText(t.hwnd))}
	h := fnv.New64a()
	if el := s.focused(); el != 0 {
		var pid int32
		comCall(el, slotElemCurrentProcessID, uintptr(unsafe.Pointer(&pid)))
		if uint32(pid) == t.pid || uint32(pid) == t.appPID || t.chromium {
			p := readCached(el, false)
			if p.name != "" || p.ct != 0 {
				fp.focus = fmt.Sprintf("%s %q", RoleName(p.ct), cut(p.name, 80))
			}
			if !p.password {
				if v, err := currentString(el, propValueValue); err == nil {
					h.Write([]byte(v))
				}
			}
		}
		release(el)
	}
	root, err := t.readRoot(s, w, s.small)
	if err == nil {
		n := 0
		var visit func(el uintptr, depth int)
		visit = func(el uintptr, depth int) {
			defer release(el)
			if n >= 150 || depth > 24 {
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
func (t *target) changeSince(s *uiaState, w *worker, before fingerprint) Change {
	deadline := time.Now().Add(1200 * time.Millisecond)
	time.Sleep(150 * time.Millisecond)
	for {
		now := t.fingerprint(s, w)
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
	var ch Change
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		if err := t.checkURL(s, w); err != nil {
			return err
		}
		before := t.fingerprint(s, w)
		deadline := time.Now().Add(d)
		for time.Now().Before(deadline) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			w.alive()
			time.Sleep(300 * time.Millisecond)
			now := t.fingerprint(s, w)
			if now != before {
				ch = diff(before, now)
				return nil
			}
		}
		return nil
	})
	return ch, err
}

func (t *target) Close() {
	if t.closed.Swap(true) {
		return
	}
	t.mu.Lock()
	if t.w != nil {
		t.w.stop()
		t.w = nil
	}
	t.mu.Unlock()
	t.b.forget(t)
}
