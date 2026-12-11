//go:build darwin

package appctl

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// One connected window on macOS. A call takes the connection's lock,
// checks the window is still the one connected, and makes its
// Accessibility calls on the calling goroutine: every call into the app
// is bounded by the messaging timeout (axMessagingTimeout), and the first
// one the app does not answer ends the call as not responding.

type target struct {
	b       *backend
	wid     uint32
	pid     int32
	created uint64
	exe     string
	path    string
	bundle  string
	browser bool
	// shiftEnter: a line break goes as Shift+Return (a browser, an
	// Electron app), where a plain Return sends.
	shiftEnter bool
	// enhanced: this connection counts on the app's full Accessibility
	// tree (backend.enhance), and Close lets it go.
	enhanced bool
	// app and win are the app's and the window's Accessibility elements,
	// held until Close.
	app, win uintptr

	// mu serializes calls on the connection, and guards everything below
	// it to picMu.
	mu     sync.Mutex
	closed atomic.Bool
	ids    *elementIDs[uintptr]
	// ctx and timeouts are the call in flight's: its context, and how
	// many Accessibility calls in it the app did not answer.
	ctx       context.Context
	timeouts  int
	docWaited bool
	// letting: a held button is being let go, and the walk that picks
	// where runs to its end though the action was stopped.
	letting bool

	// infoMu guards info, the window as last measured, which Info answers
	// while a call holds mu.
	infoMu sync.Mutex
	info   Window

	picMu sync.Mutex
	// pic is the frame of the last picture; shown is the frame of the last
	// coordinates the model was given (a picture, or a read's
	// rectangles): a click in picture pixels means a place in that frame,
	// and only there.
	pic, shown Frame

	hosts hostCache
}

// winAttrs are what every call reads of the window first, in one call.
var winAttrs = newAttrSet(attrTitle, attrMinimized)

// do runs fn after the checks every call makes.
func (t *target) do(ctx context.Context, fn func() error) error {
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
	t.ctx, t.timeouts = ctx, 0
	defer func() { t.ctx = nil }()
	err := fn()
	if err == nil && t.timeouts > 0 {
		// The walk stopped short because the app stopped answering;
		// what it read is not the window.
		err = fmt.Errorf("%w: %s stopped answering during the call", ErrNotResponding, t.exe)
	}
	return err
}

// callTarget runs fn as do does and hands back what it made.
func callTarget[T any](t *target, ctx context.Context, fn func() (T, error)) (T, error) {
	var v T
	err := t.do(ctx, func() error {
		var err error
		v, err = fn()
		return err
	})
	return v, err
}

// ok counts a call the app did not answer, and reports a call that
// succeeded.
func (t *target) ok(code int32) bool {
	if code == axErrCannotComplete {
		t.timeouts++
	}
	return code == axSuccess
}

// stopped reports whether the call in flight should end now: the
// connection closed, or its context ended.
func (t *target) stopped() error {
	switch {
	case t.closed.Load():
		return errClosed
	case t.ctx != nil && t.ctx.Err() != nil:
		return t.ctx.Err()
	}
	return nil
}

// measure is the window now, from the window server and the app, after
// checking it is the one connected: the same number, process and
// process start.
func (t *target) measure() (facts, error) {
	gone := func(why string, args ...any) error {
		t.b.logf("apps: %s: window %d: "+why, append([]any{t.exe, t.wid}, args...)...)
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	w, ok := cgWindowByID(t.wid)
	if !ok {
		return facts{}, gone("not in the window server's list")
	}
	if w.pid != t.pid {
		return facts{}, gone("now of process %d", w.pid)
	}
	m, code := readMulti(t.win, winAttrs)
	if code == axSuccess && m.failed != 0 {
		code = m.failed
		m.close()
	}
	switch code {
	case axSuccess:
	case axErrCannotComplete:
		return facts{}, fmt.Errorf("%w: %s is not responding", ErrNotResponding, t.exe)
	case axErrInvalidUIElement:
		return facts{}, gone("its Accessibility element is gone")
	default:
		return facts{}, axErr(t.exe, "the window", code)
	}
	title := m.str(0)
	minimized := m.boolean(1)
	m.close()
	switch wid, code := windowNumber(t.win); code {
	case axSuccess:
		if wid != t.wid {
			return facts{}, gone("its Accessibility element names window %d", wid)
		}
	case axErrCannotComplete:
		return facts{}, fmt.Errorf("%w: %s is not responding", ErrNotResponding, t.exe)
	case axErrNoValue, axErrInvalidUIElement:
		return facts{}, gone("its Accessibility element names no window (error %d)", code)
	default:
		return facts{}, axErr(t.exe, "the window's number", code)
	}
	hidden, _ := attrBool(t.app, attrHidden)
	f := t.b.measure(w, axWindow{el: t.win, wid: t.wid, title: title, minimized: minimized}, hidden)
	if f.created != t.created {
		return facts{}, gone("its process started again")
	}
	t.infoMu.Lock()
	t.info = t.b.window(f)
	t.infoMu.Unlock()
	return f, nil
}

// check is what every call makes first: the backend can work now, and
// the window is still the one connected, on the screen or minimized on
// this Space, and still allowed. A hidden app or a window on another
// Space is not gone: the call waits for the person to bring it back.
func (t *target) check() error {
	if err := t.b.available(); err != nil {
		return err
	}
	f, err := t.measure()
	if err != nil {
		return err
	}
	switch {
	case f.flags&FlagInvisible != 0:
		return fmt.Errorf("%w: %s is hidden; show it first (click it in the Dock)", ErrBusy, t.exe)
	case f.flags&FlagCloaked != 0:
		return fmt.Errorf("%w: the window is on another Space or behind a full-screen app; bring it to this Space first", ErrBusy)
	}
	if why := f.refused(); why != "" {
		return fmt.Errorf("%w: %s", ErrRefused, why)
	}
	return nil
}

// frame is where the window is now, in screen points, with the factor
// its pictures get.
func (t *target) frame() Frame {
	w, _ := cgWindowByID(t.wid)
	r := w.bounds
	f := FrameFor(int(math.Round(r.Origin.X)), int(math.Round(r.Origin.Y)), int(math.Round(r.Size.W)), int(math.Round(r.Size.H)))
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

// Info is the window as it is now; while a call is in flight, as the
// call last measured it.
func (t *target) Info(ctx context.Context) (Window, error) {
	if t.closed.Load() {
		return Window{}, errClosed
	}
	if !t.mu.TryLock() {
		t.infoMu.Lock()
		defer t.infoMu.Unlock()
		return t.info, nil
	}
	defer t.mu.Unlock()
	if t.closed.Load() {
		// Closed after the check above: Close may have released the
		// window already.
		return Window{}, errClosed
	}
	f, err := t.measure()
	if err != nil {
		return Window{}, err
	}
	return t.b.window(f), nil
}

func (t *target) Addresses(ctx context.Context) ([]string, error) {
	if !t.browser {
		return nil, nil
	}
	return callTarget(t, ctx, func() ([]string, error) {
		return t.pageURLs()
	})
}

// ---- pages ---------------------------------------------------------

// findDocuments are the pages the window shows (its AXWebArea elements
// on the screen, none inside another), largest first, each held for the
// caller. The first search on a connection waits up to documentWait for a
// page with content: Chromium builds its tree for a client that asks.
func (t *target) findDocuments() ([]uintptr, error) {
	wait := time.Duration(0)
	if !t.docWaited {
		wait = documentWait
		t.docWaited = true
	}
	deadline := time.Now().Add(wait)
	for {
		docs, err := t.searchDocuments()
		if err != nil {
			return nil, err
		}
		if (len(docs) > 0 && t.hasChild(docs[0])) || time.Now().After(deadline) {
			return docs, nil
		}
		releaseAll(docs)
		if err := t.stopped(); err != nil {
			return nil, err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (t *target) hasChild(el uintptr) bool {
	kids, code := attrElements(el, attrChildren)
	t.ok(code)
	releaseAll(kids)
	return len(kids) > 0
}

// docAttrs are what a page search reads of each element.
var docAttrs = newAttrSet(attrRole, attrPosition, attrSize, attrChildren)

// searchDocuments walks the window breadth first, not into pages, for the
// pages on the screen. A search cut short gives none, and refuses: a check
// over some of the pages is no check. It is cut short by an element with
// more than maxSiblings children, by children below depth 16, by more than
// 1500 elements, by an element that could not be read, by the call being
// stopped, or by a step the app did not answer.
func (t *target) searchDocuments() ([]uintptr, error) {
	type item struct {
		el    uintptr
		depth int
	}
	type found struct {
		el   uintptr
		area float64
	}
	win := t.frame()
	queue := []item{{cfRetain(t.win), 0}}
	var docs []found
	cut := false
	defer func() {
		for _, it := range queue {
			release(it.el)
		}
	}()
	for visits := 0; len(queue) > 0 && t.stopped() == nil; visits++ {
		if visits == maxDocumentVisits {
			cut = true
			break
		}
		it := queue[0]
		queue = queue[1:]
		m, code := readMulti(it.el, docAttrs)
		if code == axSuccess && m.failed != 0 {
			code = m.failed
			m.close()
		}
		if !t.ok(code) {
			// An element that could not be read could hold a page.
			release(it.el)
			cut = true
			if code == axErrCannotComplete {
				break
			}
			continue
		}
		if m.str(0) == "AXWebArea" {
			p, ok1 := axPoint(m.vals[1])
			s, ok2 := axSize(m.vals[2])
			r := cgRect{Origin: p, Size: s}
			if !ok1 || !ok2 {
				// A page whose place cannot be read could be anywhere in
				// the window: unchecked, it is not shown or acted on.
				m.close()
				release(it.el)
				cut = true
				continue
			}
			if s.W >= minDocumentSide && s.H >= minDocumentSide && intersects(r, win) {
				docs = append(docs, found{it.el, s.W * s.H})
			} else {
				release(it.el)
			}
			m.close()
			continue
		}
		for i, c := range retainedElements(m.vals[3]) {
			if it.depth >= maxDocumentDepth || i >= maxSiblings {
				cut = true
				release(c)
				continue
			}
			queue = append(queue, item{c, it.depth + 1})
		}
		m.close()
		release(it.el)
	}
	sort.SliceStable(docs, func(i, j int) bool { return docs[i].area > docs[j].area })
	out := make([]uintptr, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.el)
	}
	if err := t.stopped(); err != nil {
		releaseAll(out)
		return nil, err
	}
	if t.timeouts > 0 {
		releaseAll(out)
		return nil, fmt.Errorf("%w: %s stopped answering", ErrNotResponding, t.exe)
	}
	if cut {
		releaseAll(out)
		return nil, errDocumentsCut
	}
	return out, nil
}

// intersects reports whether r overlaps the frame f.
func intersects(r cgRect, f Frame) bool {
	return r.Origin.X < float64(f.Left+f.W) && r.Origin.X+r.Size.W > float64(f.Left) &&
		r.Origin.Y < float64(f.Top+f.H) && r.Origin.Y+r.Size.H > float64(f.Top)
}

// pageURL is a page's address, "" when it has none to read.
func (t *target) pageURL(doc uintptr) string {
	v, code := copyAttr(doc, attrURL)
	if !t.ok(code) {
		return ""
	}
	defer release(v)
	if s := urlString(v); s != "" {
		return s
	}
	return goStr(v)
}

// pageURLs are the addresses of every page the window shows, the largest
// first: a page beside the tab (docked developer tools, a side panel) is
// on the screen, in a picture and under a click as much as the tab is. A
// page whose address cannot be read, or a browser window that shows no
// page that can be read, is refused: what cannot be checked is not shown
// or acted on.
func (t *target) pageURLs() ([]string, error) {
	docs, err := t.findDocuments()
	if err != nil {
		return nil, err
	}
	defer releaseAll(docs)
	if len(docs) == 0 {
		return nil, fmt.Errorf("%w: the address of the active tab could not be read (the window shows no web page localcode can read)", ErrRefused)
	}
	var out []string
	for i, d := range docs {
		v := strings.TrimSpace(t.pageURL(d))
		if v == "" {
			if i > 0 {
				return nil, fmt.Errorf("%w: the address of %s could not be read", ErrRefused, paneSubject)
			}
			return nil, fmt.Errorf("%w: the address of the active tab could not be read", ErrRefused)
		}
		out = append(out, v)
	}
	return out, nil
}

// checkURL refuses a browser any of whose shown pages is not an address
// the model may see or act on.
func (t *target) checkURL() error {
	if !t.browser {
		return nil
	}
	urls, err := t.pageURLs()
	if err != nil {
		return err
	}
	return t.hosts.pagesRefusal(urls, t.b.localNames())
}

// checkURLAfter checks a browser's address again after an action: a page
// that moved to a refused address ends the action with that reason.
func (t *target) checkURLAfter() error {
	if !t.browser {
		return nil
	}
	if err := t.checkURL(); err != nil {
		if stop := t.stopped(); stop != nil {
			return fmt.Errorf("%w: the action was done, and then stopped (%v)", ErrRefused, stop)
		}
		return fmt.Errorf("after the action: %w", err)
	}
	return nil
}

// readRoot is where a read starts, held for the caller: the window, or in
// a browser the largest page, below the browser's own tabs and toolbars.
func (t *target) readRoot() (uintptr, error) {
	if t.browser {
		docs, err := t.findDocuments()
		if err != nil {
			return 0, err
		}
		if len(docs) > 0 {
			main := docs[0]
			releaseAll(docs[1:])
			return main, nil
		}
	}
	return cfRetain(t.win), nil
}

// ---- elements ------------------------------------------------------

// props is what a read learned of one element.
type props struct {
	role, subrole string
	ct            int32
	name          string
	value         string
	frame         cgRect
	hasFrame      bool
	enabled       bool
	focused       bool
	password      bool
}

// nodeProps reads an element's props from its attributes.
func nodeProps(m multi) props {
	p := props{role: m.str(naRole), subrole: m.str(naSubrole)}
	p.ct = MacControlType(p.role, p.subrole)
	// A secure field is a text field whose subrole says so. A text field
	// whose subrole did not read is taken for one: its value is neither
	// read nor set.
	p.password = p.subrole == "AXSecureTextField" ||
		m.isUnread(naSubrole) && (p.role == "AXTextField" || m.isUnread(naRole))
	p.frame, p.hasFrame = m.frame()
	p.enabled = !m.has(naEnabled) || m.boolean(naEnabled)
	p.focused = m.boolean(naFocused)
	value := ""
	if !p.password {
		value = m.valueText()
	}
	p.name = m.str(naTitle)
	if p.name == "" {
		p.name = m.str(naDescription)
	}
	switch {
	case p.name == "" && p.role == "AXStaticText":
		// A text's words are its value; they are its name, as a Text
		// element's are in UI Automation.
		p.name, value = value, ""
	case p.name == "" && p.ct == ctEdit:
		p.name = m.str(naPlaceholder)
	}
	switch p.ct {
	case 50002, 50013: // CheckBox, RadioButton: 0, 1 or 2
		switch value {
		case "0":
			value = "off"
		case "1":
			value = "on"
		case "2":
			value = "mixed"
		}
	}
	if value != p.name {
		p.value = value
	}
	return p
}

// valueRoles are the roles whose AXValue a read asks can be set.
var valueRoles = map[string]bool{
	"AXTextField": true, "AXTextArea": true, "AXComboBox": true, "AXSlider": true,
	"AXIncrementor": true, "AXDateField": true, "AXTimeField": true,
}

// can is what an element can do, asked of the app.
func (t *target) can(el uintptr, p props) []string {
	e := MacElement{Role: p.role, Subrole: p.subrole, Actions: actionNames(el), HasText: MacHasText(p.role)}
	if valueRoles[p.role] {
		e.ValueSettable = settable(el, attrValue)
	}
	switch {
	case p.role == "AXRow" || p.role == "AXCell" || p.role == "AXRadioButton" || p.subrole == "AXTabButton":
		e.SelectedSettable = settable(el, attrSelected)
	}
	if p.subrole == "AXOutlineRow" {
		e.ExpandSettable = settable(el, attrDisclosing)
	} else if p.role == "AXComboBox" || p.role == "AXDisclosureTriangle" {
		e.ExpandSettable = settable(el, attrExpanded)
	}
	return MacCan(e)
}

// keyOf is the key an element is named by in the id table: its hash, and
// a number telling apart different elements with one hash. "" when it
// cannot be named.
func (t *target) keyOf(el uintptr) string {
	h := cfHash(el)
	for n := 0; n < 8; n++ {
		key := strconv.FormatUint(h, 16) + "." + strconv.Itoa(n)
		id, ok := t.ids.byKey[key]
		if !ok {
			return key
		}
		if e := t.ids.byID[id]; e != nil && cfEqual(e.el, el) != 0 {
			return key
		}
	}
	return ""
}

// rectOf is an element's frame in the pictures' pixels.
func rectOf(f Frame, r cgRect) Rect {
	return f.RectToPicture(int(math.Floor(r.Origin.X)), int(math.Floor(r.Origin.Y)),
		int(math.Ceil(r.Origin.X+r.Size.W)), int(math.Ceil(r.Origin.Y+r.Size.H)))
}

// walk reads the tree under root.
type walk struct {
	t       *target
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
	k.visits++
	if k.stopped || k.visits > k.budget || depth > maxDepth || len(k.nodes) >= k.max || k.text > readTextBudget ||
		k.t.stopped() != nil {
		k.stopped = true
		release(el)
		return
	}
	m, code := readMulti(el, nodeAttrs)
	if !k.t.ok(code) {
		release(el)
		if code == axErrCannotComplete {
			k.stopped = true
		}
		return
	}
	if m.failed != 0 {
		k.t.b.logOnce(fmt.Sprintf("apps: %s: an element answered %s with Accessibility error %d; read without it", k.t.exe, m.unreadNames(nodeAttrs), m.failed))
	}
	p := nodeProps(m)
	kids := m.children()
	m.close()
	if k.match == nil && repeatsParent(p.ct, p.name, parentName) {
		release(el)
		releaseAll(kids)
		return
	}
	if k.match == nil && len(kids) == 1 && collapses(p.ct, p.name, 1) {
		release(el)
		k.visit(kids[0], depth, parentName)
		return
	}
	if k.match == nil || k.match(p.ct, p.name) {
		n := Node{
			Depth:     depth,
			Role:      RoleName(p.ct),
			Name:      cut(p.name, maxNameRunes),
			Enabled:   p.enabled,
			Focused:   p.focused,
			Password:  p.password,
			Offscreen: !p.hasFrame || p.frame.Size.W <= 0 || p.frame.Size.H <= 0 || !intersects(p.frame, k.f),
			Can:       k.t.can(el, p),
		}
		if p.hasFrame {
			n.Rect = rectOf(k.f, p.frame)
		}
		// A password field's value is never read.
		if k.values && !p.password && p.value != "" {
			n.Value = cut(p.value, maxValueRunes)
		}
		k.text += len(n.Name) + len(n.Value)
		n.ID = k.t.ids.name(k.t.keyOf(el), p.name, p.ct, el)
		k.nodes = append(k.nodes, n)
	} else {
		release(el)
	}
	for i, c := range kids {
		k.visit(c, depth+1, p.name)
		if k.stopped {
			releaseAll(kids[i+1:])
			return
		}
	}
}

// finish is a walk's nodes, or why it ended early without them.
func (k *walk) finish() ([]Node, error) {
	if err := k.t.stopped(); err != nil {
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
	return callTarget(t, ctx, func() ([]Node, error) {
		if err := t.checkURL(); err != nil {
			return nil, err
		}
		root, err := t.startAt(opts.Root)
		if err != nil {
			return nil, err
		}
		f := t.frame()
		k := &walk{t: t, f: f, max: max, budget: readVisitBudget, values: true}
		k.visit(root, 0, "")
		nodes, err := k.finish()
		if err == nil {
			t.showed(f)
		}
		return nodes, err
	})
}

// startAt is the element a read starts at, held for the caller: a named
// element, or the window (the page in a browser).
func (t *target) startAt(id string) (uintptr, error) {
	if strings.TrimSpace(id) == "" {
		return t.readRoot()
	}
	el, _, err := t.resolve(id)
	return el, err
}

// resolve is the element an id names, held for the caller, with its
// props read now, after checking it is still there, still what it was
// (its name and role), and still in the connected window.
func (t *target) resolve(id string) (uintptr, props, error) {
	id = strings.TrimSpace(id)
	e := t.ids.get(id)
	if e == nil {
		return 0, props{}, fmt.Errorf("%w (%s)", ErrStale, id)
	}
	m, code := readMulti(e.el, nodeAttrs)
	switch {
	case code == axErrCannotComplete:
		t.ok(code)
		return 0, props{}, fmt.Errorf("%w: %s did not answer", ErrNotResponding, t.exe)
	case code != axSuccess:
		t.ids.forget(id)
		return 0, props{}, fmt.Errorf("%w (%s)", ErrStale, id)
	}
	p := nodeProps(m)
	m.close()
	if !e.still(p.name, p.ct) {
		return 0, props{}, fmt.Errorf("%w (%s is now %s %q, was %s %q)", ErrStale, id, RoleName(p.ct), p.name, RoleName(e.ct), e.name)
	}
	el := cfRetain(e.el)
	in, err := t.inWindow(el)
	if err != nil {
		release(el)
		return 0, props{}, err
	}
	if !in {
		release(el)
		t.ids.forget(id)
		return 0, props{}, fmt.Errorf("%w (%s is no longer in this window)", ErrStale, id)
	}
	return el, p, nil
}

// maxParentHops bounds inWindow's walk up: a read collapses wrappers
// without counting them as depth, and a read under an element starts its
// depth again.
const maxParentHops = 512

// inWindow reports whether el is part of the connected window: the
// window, or a sheet or popover on it, is at or above it, or it is in a
// context menu of the app. A menu is walked past, not stopped at: a menu
// of the menu bar (the Apple menu among them) or of another window is not
// the window's. An element that names its window answers by that window:
// the connected one, or another whose own parents reach the connected one.
// An error is a walk that did not finish.
// ownMenus reports whether a menu of the app's own, outside any window,
// can be one the model opened on the connected window: the model's last
// input or action in the app went to this window, and began after the
// person last used the keyboard or mouse, so the person opened no menu
// since.
func (t *target) ownMenus() bool {
	at := t.b.actedAt(t)
	return !at.IsZero() && at.After(t.b.watch.lastAny())
}

func (t *target) inWindow(el uintptr) (bool, error) {
	if pid, ok := elementPID(el); !ok || pid != t.pid {
		return false, nil
	}
	cur := cfRetain(el)
	menus := true
	if w, code := attrElement(el, attrWindow); code == axSuccess {
		if cfEqual(w, t.win) != 0 {
			release(w)
			release(cur)
			return true, nil
		}
		release(cur)
		cur, menus = w, false
	}
	defer func() { release(cur) }()
	inMenu := false
	for i := 0; i < maxParentHops; i++ {
		if cfEqual(cur, t.win) != 0 {
			return true, nil
		}
		if err := t.stopped(); err != nil && !t.letting {
			return false, err
		}
		role, code := attrStringCode(cur, attrRole)
		switch code {
		case axSuccess, axErrNoValue, axErrAttributeUnsupported, axErrNotImplemented:
		case axErrCannotComplete:
			t.ok(code)
			return false, fmt.Errorf("%w: %s stopped answering", ErrNotResponding, t.exe)
		default:
			// What a part of the walk is cannot be told: it could be
			// another window.
			return false, nil
		}
		switch role {
		case "AXMenu":
			inMenu = menus
		case "AXMenuBar", "AXMenuBarItem":
			return false, nil
		case "AXWindow":
			// Another window: an element of it is not the connected one's.
			return false, nil
		case "AXApplication":
			// A menu that hangs off the app itself is a context menu,
			// and nothing in it says over which window it opened: one the
			// person opened on another window of the app looks the same.
			// It is the connected window's only when the model opened it.
			return inMenu && t.ownMenus(), nil
		}
		p, code := attrElement(cur, attrParent)
		if code == axErrCannotComplete {
			t.ok(code)
			return false, fmt.Errorf("%w: %s stopped answering", ErrNotResponding, t.exe)
		}
		if p == 0 {
			return inMenu && t.ownMenus(), nil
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
	return callTarget(t, ctx, func() ([]Node, error) {
		if err := t.checkURL(); err != nil {
			return nil, err
		}
		root, err := t.readRoot()
		if err != nil {
			return nil, err
		}
		f := t.frame()
		k := &walk{t: t, f: f, max: maxFindResults, budget: findVisitBudget, values: true,
			match: func(ct int32, n string) bool {
				return RoleMatches(ct, role) && (want == "" || strings.Contains(strings.ToLower(n), want))
			}}
		k.visit(root, 0, "")
		nodes, err := k.finish()
		if err == nil {
			t.showed(f)
		}
		return nodes, err
	})
}

// fullText is the whole AXValue of a field or a text, unlike a read's
// value, which is cut.
func fullText(el uintptr) (string, bool) {
	v, code := copyAttr(el, attrValue)
	if code != axSuccess {
		return "", false
	}
	defer release(v)
	if cfGetTypeID(v) != cfStringGetTypeID() {
		return "", false
	}
	return goStr(v), true
}

func (t *target) Text(ctx context.Context, element string) (string, error) {
	return callTarget(t, ctx, func() (string, error) {
		if err := t.checkURL(); err != nil {
			return "", err
		}
		el, p, err := t.resolve(element)
		if err != nil {
			return "", err
		}
		defer release(el)
		if p.password {
			return "", fmt.Errorf("%w: a password field's text is never read", ErrRefused)
		}
		switch p.role {
		case "AXTextField", "AXTextArea", "AXComboBox", "AXStaticText":
			if text, ok := fullText(el); ok {
				return cut(text, maxTextRunes), nil
			}
		}
		// The names and values below, one per line.
		k := &walk{t: t, f: t.frame(), max: maxReadNodes, budget: readVisitBudget, values: true}
		k.visit(cfRetain(el), 0, "")
		nodes, err := k.finish()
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
		return cut(b.String(), maxTextRunes), nil
	})
}

// ---- pictures ------------------------------------------------------

// CGWindowImageOption values.
const (
	cgImageBoundsIgnoreFraming uint32 = 1 << 0
	cgImageNominalResolution   uint32 = 1 << 4
)

// errNoRecording refuses a picture while macOS does not let localcode
// record the screen. Reading and acting still work.
var errNoRecording = fmt.Errorf("%w: macOS does not let localcode take pictures of windows; allow it in System Settings, Privacy & Security, Screen & System Audio Recording, then try again (reading and acting work without it)", ErrRefused)

func (t *target) Screenshot(ctx context.Context) (Picture, error) {
	return callTarget(t, ctx, func() (Picture, error) {
		if cgWindowListCreateImage == nil {
			return Picture{}, fmt.Errorf("%w: this macOS no longer lets localcode take pictures of windows; read the window instead", ErrUnavailable)
		}
		if !cgPreflightScreenCapture() {
			t.b.recordOnce.Do(func() { cgRequestScreenCapture() })
			return Picture{}, errNoRecording
		}
		if err := t.checkURL(); err != nil {
			return Picture{}, err
		}
		f, err := t.measure()
		if err != nil {
			return Picture{}, err
		}
		if f.minimized {
			return Picture{}, fmt.Errorf("%w: the window is minimized, and is never restored for a picture; read it instead, or restore it yourself", ErrRefused)
		}
		img, fr, err := capture(t.wid)
		if err != nil {
			return Picture{}, err
		}
		if IsBlank(img) {
			return Picture{}, fmt.Errorf("%w: %s", ErrRefused, blankPictureReason)
		}
		p, fr, err := EncodePicture(img, fr)
		if err != nil {
			return Picture{}, err
		}
		if err := t.stopped(); err != nil {
			return Picture{}, err
		}
		t.picMu.Lock()
		t.pic, t.shown = fr, fr
		t.picMu.Unlock()
		return p, nil
	})
}

// capture is a picture of one window, in its points, and its frame.
func capture(wid uint32) (*image.RGBA, Frame, error) {
	w, ok := cgWindowByID(wid)
	if !ok {
		return nil, Frame{}, fmt.Errorf("%w: the window closed", ErrGone)
	}
	bw, bh := int(math.Round(w.bounds.Size.W)), int(math.Round(w.bounds.Size.H))
	if bw <= 0 || bh <= 0 {
		return nil, Frame{}, fmt.Errorf("%w: the window has no size", ErrRefused)
	}
	if captureTooLarge(bw, bh) {
		return nil, Frame{}, fmt.Errorf("%w: the window is too large to picture (%dx%d)", ErrRefused, bw, bh)
	}
	null := cgRect{Origin: cgPoint{X: math.Inf(1), Y: math.Inf(1)}}
	img := cgWindowListCreateImage(null, cgListIncludingWindow, wid, cgImageBoundsIgnoreFraming|cgImageNominalResolution)
	if img == 0 {
		return nil, Frame{}, fmt.Errorf("%w: macOS gave no picture of the window", ErrRefused)
	}
	defer release(img)
	iw, ih := int(cgImageGetWidth(img)), int(cgImageGetHeight(img))
	// The picture is in points, as the frame is: one pixel of it is one
	// point of the screen, which is what makes a click land where the
	// model saw.
	if iw < bw-1 || iw > bw+1 || ih < bh-1 || ih > bh+1 {
		return nil, Frame{}, fmt.Errorf("%w: the window's picture is %dx%d, its frame %dx%d points; try again", ErrRefused, iw, ih, bw, bh)
	}
	cs := cgColorSpaceCreateDeviceRGB()
	defer release(cs)
	const premultipliedLast, byteOrder32Big = 1, 4 << 12
	ctx := cgBitmapContextCreate(nil, uint64(iw), uint64(ih), 8, uint64(iw*4), cs, premultipliedLast|byteOrder32Big)
	if ctx == 0 {
		return nil, Frame{}, errors.New("the picture could not be drawn")
	}
	defer release(ctx)
	cgContextDrawImage(ctx, cgRect{Size: cgSize{W: float64(iw), H: float64(ih)}}, img)
	data := cgBitmapContextGetData(ctx)
	if data == nil {
		return nil, Frame{}, errors.New("the picture could not be drawn")
	}
	out := image.NewRGBA(image.Rect(0, 0, iw, ih))
	copy(out.Pix, unsafe.Slice(data, iw*ih*4))
	fr := FrameFor(int(math.Round(w.bounds.Origin.X)), int(math.Round(w.bounds.Origin.Y)), iw, ih)
	return out, fr, nil
}

// ---- actions -------------------------------------------------------

func (t *target) Act(ctx context.Context, action, element, value string) (Change, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "invoke", "toggle", "expand", "collapse", "select", "focus", "set_value":
	default:
		return Change{}, fmt.Errorf("unknown action %q: invoke, toggle, expand, collapse, select, focus or set_value", action)
	}
	return callTarget(t, ctx, func() (Change, error) {
		if err := t.personWorking(); err != nil {
			return Change{}, err
		}
		if err := t.checkURL(); err != nil {
			return Change{}, err
		}
		el, p, err := t.resolve(element)
		if err != nil {
			return Change{}, err
		}
		defer release(el)
		before := t.fingerprint()
		if err := t.stopped(); err != nil {
			return Change{}, err
		}
		began := time.Now()
		if err := t.apply(el, p, action, value, FrontQuietOf(ctx)); err != nil {
			if errors.Is(err, ErrNotResponding) {
				return Change{}, fmt.Errorf("%w; it may have been carried out all the same: read before trying again", err)
			}
			return Change{}, err
		}
		t.b.noteActed(t, began)
		ch := t.changeSince(before)
		return ch, t.checkURLAfter()
	})
}

// apply carries out one action on el through its own Accessibility
// actions and attributes, without input.
func (t *target) apply(el uintptr, p props, action, value string, quiet time.Duration) error {
	desc := fmt.Sprintf("%s %q", RoleName(p.ct), cut(p.name, 60))
	actions := actionNames(el)
	has := func(a string) bool {
		for _, x := range actions {
			if x == a {
				return true
			}
		}
		return false
	}
	cannot := fmt.Errorf("%s cannot %s (read it to see what it can do)", desc, action)
	perform := func(a *cfConst) error {
		if code := axPerformAction(el, a.get()); code != axSuccess {
			return axErr(t.exe, action+" on "+desc, code)
		}
		return nil
	}
	set := func(attr *cfConst, v uintptr) error {
		if code := axSetAttributeValue(el, attr.get(), v); code != axSuccess {
			return axErr(t.exe, action+" on "+desc, code)
		}
		return nil
	}
	boolean := func(b bool) uintptr {
		if b {
			return cfBooleanTrue
		}
		return cfBooleanFalse
	}
	switch action {
	case "invoke", "toggle":
		switch {
		case has("AXPress"):
			return perform(actionPress)
		case has("AXConfirm"):
			return perform(actionConfirm)
		case action == "invoke" && has("AXPick"):
			return perform(actionPick)
		}
		return cannot
	case "expand", "collapse":
		open := action == "expand"
		for _, attr := range []*cfConst{attrExpanded, attrDisclosing} {
			if settable(el, attr) {
				return set(attr, boolean(open))
			}
		}
		switch {
		case open && has("AXShowMenu"):
			return perform(actionShowMenu)
		case !open && has("AXCancel"):
			return perform(actionCancel)
		case p.role == "AXDisclosureTriangle" && has("AXPress"):
			return perform(actionPress)
		}
		return cannot
	case "select":
		switch {
		case has("AXPick"):
			return perform(actionPick)
		case settable(el, attrSelected):
			return set(attrSelected, cfBooleanTrue)
		case (p.ct == 50013 || p.ct == 50019) && has("AXPress"): // RadioButton, TabItem
			return perform(actionPress)
		}
		return cannot
	case "focus":
		// Focus restores and fronts a window; a minimized one stays as
		// the person left it, as it does for pictures and input.
		f, err := t.measure()
		if err != nil {
			return err
		}
		if f.minimized {
			return fmt.Errorf("%w: %s is minimized; focusing would restore it, which is left to you", ErrRefused, t.exe)
		}
		if !t.keyWindow() {
			if since := time.Since(t.b.watch.lastAny()); since < quiet || heldDown() {
				return fmt.Errorf("%w: focusing would bring %s to the front while you are using the computer; bring it to the front, or wait", ErrBusy, t.exe)
			}
		}
		if !settable(el, attrFocused) {
			return cannot
		}
		return set(attrFocused, cfBooleanTrue)
	case "set_value":
		if p.password {
			return fmt.Errorf("%w: a password field is never set; focus it and type instead", ErrRefused)
		}
		if !settable(el, attrValue) {
			return fmt.Errorf("%s has no value to set; focus it and type instead", desc)
		}
		v, err := valueFor(el, value)
		if err != nil {
			return err
		}
		defer release(v)
		return set(attrValue, v)
	}
	return fmt.Errorf("unknown action %q", action)
}

// valueFor is value as what el's AXValue holds now: a number for a
// slider or a stepper, text otherwise. The caller releases it.
func valueFor(el uintptr, value string) (uintptr, error) {
	cur, code := copyAttr(el, attrValue)
	isNumber := code == axSuccess && cfGetTypeID(cur) == cfNumberGetTypeID()
	release(cur)
	if isNumber {
		f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, fmt.Errorf("this element holds a number; give one, not %q", value)
		}
		return cfNumberCreate(0, cfNumberFloat64Type, unsafe.Pointer(&f)), nil
	}
	return cfStr(value), nil
}

// personWorking refuses while the person has used the app in the last
// workingQuiet: the model does not act in an app under the person's
// hands.
func (t *target) personWorking() error {
	if at := t.b.watch.lastIn(t.wid); !at.IsZero() && time.Since(at) < workingQuiet {
		left := workingQuiet - time.Since(at)
		return fmt.Errorf("%w: you are working in %s; the model waits until you have left it alone for %d seconds (%s more)", ErrBusy, t.exe, int(workingQuiet/time.Second), left.Round(time.Second))
	}
	return nil
}

// ---- changes -------------------------------------------------------

// fingerprint is what an action may change that the model would want to
// know: the title, the focused element, and the shape of the tree.
type fingerprint struct {
	title string
	focus string
	hash  uint64
}

// focusedApp is the app that has the keyboard now, and its process id.
// The caller releases the element.
func focusedApp() (uintptr, int32) {
	sys := axCreateSystemWide()
	defer release(sys)
	app, code := attrElement(sys, attrFocusedApp)
	if code != axSuccess {
		return 0, 0
	}
	pid, ok := elementPID(app)
	if !ok {
		release(app)
		return 0, 0
	}
	return app, pid
}

// keyWindow reports whether the app has the keyboard and its focused
// window is the connected one, or a sheet on it.
func (t *target) keyWindow() bool {
	app, pid := focusedApp()
	release(app)
	if pid != t.pid {
		return false
	}
	w, code := attrElement(t.app, attrFocusedWindow)
	if code != axSuccess {
		return false
	}
	defer release(w)
	if cfEqual(w, t.win) != 0 {
		return true
	}
	if attrString(w, attrRole) == "AXSheet" {
		p, code := attrElement(w, attrParent)
		if code == axSuccess {
			defer release(p)
			return cfEqual(p, t.win) != 0
		}
	}
	return false
}

// fingerprint looks at the window, within fingerprintBudget. The focused
// element counts only when the keyboard is in the connected window: the
// focus anywhere else is the person's, in another program, and neither
// its name nor its text is any of the model's business. Best effort: an
// app that does not answer makes the report less precise and does not
// turn the call it reports on into a failure.
func (t *target) fingerprint() fingerprint {
	saved := t.timeouts
	defer func() { t.timeouts = saved }()
	deadline := time.Now().Add(fingerprintBudget)
	over := func() bool { return time.Now().After(deadline) || t.stopped() != nil }
	fp := fingerprint{title: CleanTitle(attrString(t.win, attrTitle))}
	h := fnv.New64a()
	if t.keyWindow() {
		if el, code := attrElement(t.app, attrFocusedElement); code == axSuccess {
			if in, err := t.inWindow(el); err == nil && in && t.keyWindow() {
				if m, code := readMulti(el, nodeAttrs); code == axSuccess {
					p := nodeProps(m)
					m.close()
					if p.name != "" || p.role != "" {
						fp.focus = fmt.Sprintf("%s %q", RoleName(p.ct), cut(p.name, 80))
					}
					if !p.password && !over() {
						if v, ok := fullText(el); ok {
							h.Write([]byte(v))
						}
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
	root, err := t.readRoot()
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
			m, code := readMulti(el, nodeAttrs)
			if code != axSuccess {
				if code == axErrCannotComplete {
					n = 150
				}
				return
			}
			p := nodeProps(m)
			kids := m.children()
			m.close()
			h.Write([]byte(strconv.Itoa(int(p.ct)) + "\x00" + p.name + "\x00"))
			for i, c := range kids {
				visit(c, depth+1)
				if n >= 150 {
					releaseAll(kids[i+1:])
					return
				}
			}
		}
		visit(root, 0)
	}
	fp.hash = h.Sum64()
	return fp
}

// changeSince compares the window now with before, giving the app a
// moment to answer the action first.
func (t *target) changeSince(before fingerprint) Change {
	deadline := time.Now().Add(1200 * time.Millisecond)
	time.Sleep(150 * time.Millisecond)
	for {
		now := t.fingerprint()
		if t.stopped() != nil {
			return Change{}
		}
		if now != before || time.Now().After(deadline) {
			return diff(before, now)
		}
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
	return callTarget(t, ctx, func() (Change, error) {
		if err := t.checkURL(); err != nil {
			return Change{}, err
		}
		before := t.fingerprint()
		deadline := time.Now().Add(d)
		for time.Now().Before(deadline) {
			if err := t.stopped(); err != nil {
				return Change{}, err
			}
			time.Sleep(300 * time.Millisecond)
			now := t.fingerprint()
			if err := t.stopped(); err != nil {
				return Change{}, err
			}
			if now != before {
				return diff(before, now), nil
			}
		}
		return Change{}, t.stopped()
	})
}

// Close ends the connection without waiting on a call in flight: the
// call sees the connection closed at its next step and ends; what the
// connection holds is released once it has.
func (t *target) Close() {
	if t.closed.Swap(true) {
		return
	}
	t.b.forget(t)
	// Released now when no call is in flight (localcode stopping closes
	// every connection, and exits right after), else when the call ends.
	if t.mu.TryLock() {
		defer t.mu.Unlock()
		t.releaseLocked()
		return
	}
	t.b.closing.Add(1)
	go func() {
		defer t.b.closing.Done()
		t.mu.Lock()
		defer t.mu.Unlock()
		t.releaseLocked()
	}()
}

func (t *target) releaseLocked() {
	t.ids.clear()
	t.b.forgetActed(t)
	if t.enhanced {
		t.b.unenhance(t.app, procKey{t.pid, t.created})
	}
	release(t.win)
	release(t.app)
	t.win, t.app = 0, 0
}
