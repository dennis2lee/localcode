//go:build windows

package rdp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Native is the window's connections: one Remote Desktop control per
// connection, each a child window of the desktop window, hidden until the
// page shows it over the panel's view.
//
// Every COM call and window call is made on the window's own thread, the
// one that pumps its messages: the control is an apartment-threaded
// ActiveX control and its windows belong to that thread. do runs a
// function there; the page's binding (View) and the control's events
// already run there. The connections' state is kept in Go as well, under
// mu, so reading it never waits on the window.
type Native struct {
	parent   uintptr
	dispatch func(func())
	uiThread uint32
	logf     func(format string, args ...any)

	mu     sync.Mutex
	conns  map[string]*native
	order  []string
	next   int
	shown  string
	view   viewRect
	dying  map[*native]bool
	closed bool
	// lastInput is GetLastInputInfo's tick when activity was last read,
	// so an old input is not counted again.
	lastInput uint32
	// opening is the connections being opened and not yet listed, by
	// conversation: they count against the limits, so two opened at
	// once cannot both take the last place.
	opening map[string]int
}

type viewRect struct{ x, y, w, h int }

type native struct {
	c      Conn
	host   uintptr // the ATL container window
	unk    uintptr // the control, as created
	disp   uintptr // its IDispatch
	ih     uintptr // its input window
	sink   *sinkObject
	cp     uintptr
	cookie uint32
	// desk is the remote desktop's size, as last asked for.
	deskW, deskH int
	smart        bool
	closing      bool
	resize       *time.Timer
	// refused counts the session refusing a new size in a row.
	refused int
	// park is the window the control is drawn in while parked (Park).
	park uintptr
}

// NewNative is the host for the window parent. It must be called on the
// window's thread, before the window's message loop runs or from inside
// it; dispatch runs a function on that thread later.
func NewNative(parent uintptr, dispatch func(func()), logf func(string, ...any)) (*Native, error) {
	if parent == 0 || dispatch == nil {
		return nil, errors.New("rdp: no window")
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if err := procAtlAxWinInit.Find(); err != nil {
		return nil, fmt.Errorf("rdp: atl.dll: %w", err)
	}
	// COM is initialized on this thread by the webview already; OLE adds
	// what an ActiveX control in place needs (focus, the clipboard).
	procOleInitialize.Call(0)
	if r, _, _ := procAtlAxWinInit.Call(); r == 0 {
		return nil, errors.New("rdp: AtlAxWinInit failed")
	}
	clipSiblings(parent, logf)
	tid, _, _ := procGetCurrentThreadID.Call()
	return &Native{
		parent:   parent,
		dispatch: dispatch,
		uiThread: uint32(tid),
		logf:     logf,
		conns:    map[string]*native{},
		dying:    map[*native]bool{},
		opening:  map[string]int{},
		view:     viewRect{w: 1280, h: 800},
	}, nil
}

// clipSiblings gives every child window parent already has, the page's
// among them, WS_CLIPSIBLINGS. A control is laid over the page's window
// as a sibling above it, and a sibling without the style draws over the
// ones above it: the webview's window has none, and WebView2 drew the
// page's empty panel over the whole remote desktop, on the screen and in
// a screenshot alike (measured in the real window on a Windows runner).
// The controls themselves are made with the style.
func clipSiblings(parent uintptr, logf func(string, ...any)) {
	const gwChild, gwHwndNext, wsClipSiblings = 5, 2, 0x04000000
	const swpNoSize, swpNoMove, swpNoZOrder, swpNoActivate, swpFrameChanged = 0x1, 0x2, 0x4, 0x10, 0x20
	gwlStyle := -16
	for w, _, _ := procGetWindow.Call(parent, gwChild); w != 0; w, _, _ = procGetWindow.Call(w, gwHwndNext) {
		style, _, _ := procGetWindowLongPtr.Call(w, uintptr(gwlStyle))
		if style&wsClipSiblings != 0 {
			continue
		}
		procSetWindowLongPtr.Call(w, uintptr(gwlStyle), style|wsClipSiblings)
		procSetWindowPos.Call(w, 0, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoZOrder|swpNoActivate|swpFrameChanged)
		var cls [64]uint16
		procGetClassName.Call(w, uintptr(unsafe.Pointer(&cls[0])), 64)
		logf("rdp: %s clips its siblings now", windows.UTF16ToString(cls[:]))
	}
}

func (h *Native) onUI() bool {
	tid, _, _ := procGetCurrentThreadID.Call()
	return uint32(tid) == h.uiThread
}

// errWindowGone is the window closing while a call waits for it.
var errWindowGone = errors.New("the desktop window is closing")

// do runs f on the window's thread and waits for it.
func (h *Native) do(ctx context.Context, f func()) error {
	if h.onUI() {
		f()
		return nil
	}
	done := make(chan struct{})
	h.dispatch(func() {
		defer close(done)
		f()
	})
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errWindowGone
	}
}

// State is the window's connections. It reads, on the window's thread,
// whether the person is working in one: see noteActivity.
func (h *Native) State(ctx context.Context) (State, error) {
	if err := h.do(ctx, h.noteActivity); err != nil {
		return State{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	st := State{Version: ProtocolVersion, Parks: true, Conns: []Conn{}}
	for _, id := range h.order {
		st.Conns = append(st.Conns, h.conns[id].c)
	}
	return st, nil
}

type lastInputInfo struct {
	size uint32
	time uint32
}

// noteActivity records the person working in a connection: an input
// event (a key, a click, the mouse moving) while the desktop window is in
// front and the keyboard focus is in that connection's control. Input the
// model sends is posted to the control and is not an input event, so it
// never counts.
func (h *Native) noteActivity() {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg != h.parent {
		return
	}
	focus, _, _ := procGetFocus.Call()
	if focus == 0 {
		return
	}
	lii := lastInputInfo{size: uint32(unsafe.Sizeof(lastInputInfo{}))}
	if r, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii))); r == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if lii.time == h.lastInput {
		return
	}
	h.lastInput = lii.time
	now, _, _ := procGetTickCount.Call()
	at := time.Now().Add(-time.Duration(uint32(now)-lii.time) * time.Millisecond).UnixMilli()
	for _, n := range h.conns {
		if n.host == focus || isChild(n.host, focus) {
			n.c.PersonAt = at
		}
	}
}

func isChild(parent, w uintptr) bool {
	r, _, _ := procIsChild.Call(parent, w)
	return r != 0
}

// Connect opens a connection, hidden until the page shows it.
func (h *Native) Connect(ctx context.Context, req ConnectRequest) (Conn, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return Conn{}, fmt.Errorf("%w: no host", ErrBadInput)
	}
	if req.Port < 0 || req.Port > 65535 {
		return Conn{}, fmt.Errorf("%w: port %d", ErrBadInput, req.Port)
	}
	port := req.Port
	if port == 0 {
		port = DefaultPort
	}
	by := req.By
	if by != ByModel {
		by = ByPerson
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return Conn{}, errWindowGone
	}
	open, mine := 0, h.opening[req.Session]
	for _, k := range h.opening {
		open += k
	}
	for _, n := range h.conns {
		if n.c.State != StateEnded {
			open++
			if n.c.Session == req.Session {
				mine++
			}
		}
	}
	if mine >= MaxPerSession || open >= MaxTotal {
		h.mu.Unlock()
		return Conn{}, fmt.Errorf("%w: %d open in this conversation and %d in all; at most %d and %d", ErrLimit, mine, open, MaxPerSession, MaxTotal)
	}
	h.next++
	id := "r" + strconv.Itoa(h.next)
	view := h.view
	h.opening[req.Session]++
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		if h.opening[req.Session]--; h.opening[req.Session] <= 0 {
			delete(h.opening, req.Session)
		}
		h.mu.Unlock()
	}()

	n := &native{c: Conn{ID: id, Session: req.Session, Host: host, Port: port, User: strings.TrimSpace(req.User), By: by, State: StateConnecting, Width: view.w, Height: view.h}}
	// The control is listed on the window's thread, under the lock, as
	// soon as it is connecting, unless the caller has stopped waiting by
	// then: one side or the other always owns it. A control nobody
	// listed would sign in, and ask for a password, with no panel to
	// show it and no way to close it.
	var err error
	var dropped []*native
	listed, abandoned := false, false
	derr := h.do(ctx, func() {
		err = h.open(n, view)
		if err != nil {
			return
		}
		h.mu.Lock()
		if abandoned {
			h.mu.Unlock()
			h.closeOne(n)
			return
		}
		h.conns[id] = n
		h.order = append(h.order, id)
		dropped = h.trimEnded(req.Session)
		listed = true
		h.mu.Unlock()
	})
	if derr != nil {
		h.mu.Lock()
		abandoned = true
		wasListed, gone := listed, dropped
		h.mu.Unlock()
		if wasListed {
			_ = h.Close(context.Background(), id)
			for _, d := range gone {
				h.dispatch(func() { h.destroy(d) })
			}
		}
		return Conn{}, derr
	}
	if err != nil {
		return Conn{}, err
	}
	h.mu.Lock()
	c := n.c
	h.mu.Unlock()
	for _, d := range dropped {
		h.dispatch(func() { h.destroy(d) })
	}
	h.logf("rdp: %s connecting to %s as %q (by %s)", id, c.Address(), c.User, by)
	return c, nil
}

// trimEnded keeps at most MaxPerSession connections of a conversation
// listed, dropping its oldest ended ones, and answers those dropped for
// their controls to be destroyed. Called with mu held.
func (h *Native) trimEnded(session string) []*native {
	count := 0
	for _, id := range h.order {
		if h.conns[id].c.Session == session {
			count++
		}
	}
	var dropped []*native
	for i := 0; count > MaxPerSession && i < len(h.order); {
		n := h.conns[h.order[i]]
		if n.c.Session == session && n.c.State == StateEnded {
			h.forget(n)
			h.dying[n] = true
			dropped = append(dropped, n)
			count--
			continue
		}
		i++
	}
	return dropped
}

// open makes the control and starts it connecting. On the window's
// thread.
func (h *Native) open(n *native, view viewRect) error {
	var unk uintptr
	var hr uintptr
	for _, cls := range controlClasses {
		clsid := mustGUID(cls)
		hr, _, _ = procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1 /* CLSCTX_INPROC_SERVER */, uintptr(unsafe.Pointer(&iidIUnknown)), uintptr(unsafe.Pointer(&unk)))
		if !failed(hr) && unk != 0 {
			break
		}
		unk = 0
	}
	if unk == 0 {
		return fmt.Errorf("Windows' Remote Desktop control could not be created (hr=%#x)", uint32(hr))
	}
	hinst, _, _ := procGetModuleHandle.Call(0)
	cls, _ := windows.UTF16PtrFromString("AtlAxWin")
	const wsChild, wsClipChildren, wsClipSiblings = 0x40000000, 0x02000000, 0x04000000
	host, _, werr := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), 0, wsChild|wsClipChildren|wsClipSiblings, uintptr(view.x), uintptr(view.y), uintptr(view.w), uintptr(view.h), h.parent, 0, hinst, 0)
	if host == 0 {
		release(unk)
		return fmt.Errorf("the Remote Desktop control's window could not be made: %v", werr)
	}
	if hr, _, _ := procAtlAxAttachControl.Call(unk, host, 0); failed(hr) {
		procDestroyWindow.Call(host)
		release(unk)
		return fmt.Errorf("the Remote Desktop control could not be placed in the window (hr=%#x)", uint32(hr))
	}
	disp, err := qi(unk, &iidIDispatch)
	if err != nil {
		procDestroyWindow.Call(host)
		release(unk)
		return err
	}
	n.host, n.unk, n.disp = host, unk, disp
	h.advise(n)
	if err := h.configure(n, view); err != nil {
		h.destroy(n)
		return err
	}
	if _, err := invoke(disp, "Connect", dispatchMethod); err != nil {
		h.destroy(n)
		return fmt.Errorf("connect: %v", err)
	}
	return nil
}

// configure sets a control up as mstsc.exe would be for a window: Windows
// asks for the password and may save it, checks the server's certificate
// and warns about one it cannot verify, and shares the clipboard.
func (h *Native) configure(n *native, view viewRect) error {
	d := n.disp
	w, ht := clampDesk(view.w, view.h)
	n.deskW, n.deskH = w, ht
	must := []struct {
		name string
		v    variant
	}{
		{"Server", vStr(n.c.Host)},
		{"DesktopWidth", vI4(int32(w))},
		{"DesktopHeight", vI4(int32(ht))},
		{"ColorDepth", vI4(32)},
	}
	if n.c.User != "" {
		must = append(must, struct {
			name string
			v    variant
		}{"UserName", vStr(n.c.User)})
	}
	for _, s := range must {
		if err := put(d, s.name, s.v); err != nil {
			return fmt.Errorf("Remote Desktop setting %s: %v", s.name, err)
		}
	}
	adv, err := getDispatch(d, "AdvancedSettings9")
	if err != nil {
		return fmt.Errorf("Remote Desktop settings: %v", err)
	}
	defer release(adv)
	// Where the connection goes, the certificate check and what of this
	// computer the remote one reaches: a connection made without any of
	// them is not made.
	for _, s := range []struct {
		name string
		v    variant
	}{
		{"RDPPort", vI4(int32(n.c.Port))},
		// Warn: Windows' own dialog asks the person whether to go on to
		// a server whose certificate it cannot verify.
		{"AuthenticationLevel", vUINT(2)},
		// Nothing else of this computer is handed to the remote one.
		{"RedirectDrives", vBool(false)},
		{"RedirectPrinters", vBool(false)},
		{"RedirectPorts", vBool(false)},
		{"RedirectSmartCards", vBool(false)},
	} {
		if err := put(adv, s.name, s.v); err != nil {
			return fmt.Errorf("Remote Desktop setting %s: %v", s.name, err)
		}
	}
	for _, s := range []struct {
		name string
		v    variant
	}{
		{"SmartSizing", vBool(false)},
		// Input arrives while the control does not have the focus: the
		// model's, posted while the person types elsewhere.
		{"allowBackgroundInput", vI4(1)},
		{"GrabFocusOnConnect", vBool(false)},
		{"RedirectClipboard", vBool(true)},
		{"EnableAutoReconnect", vBool(true)},
		// The control never takes the screen for itself.
		{"ContainerHandledFullScreen", vI4(1)},
	} {
		if err := put(adv, s.name, s.v); err != nil {
			h.logf("rdp: %s: setting %s: %v", n.c.ID, s.name, err)
		}
	}
	ns, err := qi(n.unk, &iidNonScriptable5)
	if err != nil {
		return fmt.Errorf("Remote Desktop settings: %v", err)
	}
	defer release(ns)
	for _, slot := range []int{slotEnableCredSspSupport, slotPromptForCredentials, slotPromptForCredsOnClient, slotAllowPromptingForCredentials, slotAllowCredentialSaving} {
		if hr := comCall(ns, slot, variantTrue); failed(hr) {
			h.logf("rdp: %s: setting slot %d: hr=%#x", n.c.ID, slot, uint32(hr))
		}
	}
	if ext, err := qi(n.unk, &iidExtendedSet); err == nil {
		scale := h.scale()
		for _, kv := range []struct {
			k string
			v uint32
		}{{"DesktopScaleFactor", scale}, {"DeviceScaleFactor", 100}} {
			name := bstr(kv.k)
			val := vUI4(kv.v)
			if hr := comCall(ext, slotExtendedSettingsPut, name, uintptr(unsafe.Pointer(&val))); failed(hr) {
				h.logf("rdp: %s: %s: hr=%#x", n.c.ID, kv.k, uint32(hr))
			}
			freeBSTR(name)
		}
		release(ext)
	}
	return nil
}

// scale is the window's display scale in percent, as the remote desktop
// is told to draw at: a panel 1350 pixels wide at 150% shows a desktop
// laid out as 900 pixels are.
func (h *Native) scale() uint32 {
	dpi, _, _ := procGetDpiForWindow.Call(h.parent)
	if dpi == 0 {
		return 100
	}
	s := uint32(dpi) * 100 / 96
	return min(max(s, 100), 500)
}

// clampDesk is the remote desktop size for a view: Windows takes 200 to
// 8192 pixels a side.
func clampDesk(w, h int) (int, int) {
	return min(max(w, 200), 8192), min(max(h, 200), 8192)
}

// The control's events, by DISPID (IMsTscAxEvents, from the type library).
const (
	evConnecting       = 0x1
	evConnected        = 0x2
	evLoginComplete    = 0x3
	evDisconnected     = 0x4
	evFatalError       = 0xa
	evDesktopSize      = 0xc
	evAuthWarningShown = 0x12
	evAuthWarningGone  = 0x13
	evLogonError       = 0x16
	evUserName         = 0x18
)

// sinkObject is an IDispatch of our own the control calls its events on.
// One per connection; kept in sinks, which is also how an event finds its
// connection, so the object is reachable for as long as the control may
// call it.
type sinkObject struct{ table *[7]uintptr }

var (
	sinkTable [7]uintptr
	sinksMu   sync.Mutex
	sinks     = map[uintptr]sinkTarget{}
)

type sinkTarget struct {
	host *Native
	n    *native
	obj  *sinkObject
}

func init() {
	sinkTable[0] = syscall.NewCallback(func(this, riid, out uintptr) uintptr {
		id := (*windows.GUID)(at(riid))
		if *id == iidIUnknown || *id == iidIDispatch || *id == diidTscAxEvents {
			*(*uintptr)(at(out)) = this
			return 0
		}
		*(*uintptr)(at(out)) = 0
		return 0x80004002 // E_NOINTERFACE
	})
	sinkTable[1] = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
	sinkTable[2] = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
	sinkTable[3] = syscall.NewCallback(func(this, n uintptr) uintptr {
		*(*uint32)(at(n)) = 0
		return 0
	})
	sinkTable[4] = syscall.NewCallback(func(this, a, b, c uintptr) uintptr { return 0x80004001 })
	sinkTable[5] = syscall.NewCallback(func(this, a, b, c, d, e uintptr) uintptr { return 0x80004001 })
	sinkTable[6] = syscall.NewCallback(func(this, dispid, riid, lcid, flags, params, result, excep, argErr uintptr) uintptr {
		sinksMu.Lock()
		t, ok := sinks[this]
		sinksMu.Unlock()
		if !ok {
			return 0
		}
		dp := (*dispParams)(at(params))
		var args []variant
		if dp != nil && dp.cArgs > 0 {
			all := unsafe.Slice((*variant)(at(dp.args)), dp.cArgs)
			for i := len(all) - 1; i >= 0; i-- {
				args = append(args, all[i])
			}
		}
		t.host.event(t.n, int32(dispid), args)
		return 0
	})
}

func (h *Native) advise(n *native) {
	obj := &sinkObject{table: &sinkTable}
	n.sink = obj
	sinksMu.Lock()
	sinks[uintptr(unsafe.Pointer(obj))] = sinkTarget{host: h, n: n, obj: obj}
	sinksMu.Unlock()
	cpc, err := qi(n.unk, &iidCPContainer)
	if err != nil {
		h.logf("rdp: %s: events: %v", n.c.ID, err)
		return
	}
	defer release(cpc)
	var cp uintptr
	if hr := comCall(cpc, 4, uintptr(unsafe.Pointer(&diidTscAxEvents)), uintptr(unsafe.Pointer(&cp))); failed(hr) {
		h.logf("rdp: %s: events: FindConnectionPoint hr=%#x", n.c.ID, uint32(hr))
		return
	}
	var cookie uint32
	if hr := comCall(cp, 5, uintptr(unsafe.Pointer(obj)), uintptr(unsafe.Pointer(&cookie))); failed(hr) {
		release(cp)
		h.logf("rdp: %s: events: Advise hr=%#x", n.c.ID, uint32(hr))
		return
	}
	n.cp, n.cookie = cp, cookie
}

func argInt(args []variant, i int) int32 {
	if i < len(args) {
		return int32(uint32(args[i].val))
	}
	return 0
}

// event is one of the control's events, on the window's thread.
func (h *Native) event(n *native, dispid int32, args []variant) {
	switch dispid {
	case evLoginComplete:
		h.mu.Lock()
		if n.c.State == StateConnecting {
			n.c.State = StateConnected
		}
		h.mu.Unlock()
		n.ih = findInputWindow(n.host)
		h.logf("rdp: %s signed in", n.c.ID)
		// The panel may have changed size while signing in. Not at once:
		// a session refuses a new size for a moment after the sign-in
		// (DISP_E_EXCEPTION, measured on Windows Server 2025).
		h.scheduleResize(n, time.Second)
	case evDisconnected:
		reason := argInt(args, 0)
		h.mu.Lock()
		closing := n.closing
		h.mu.Unlock()
		why := "closed"
		if !closing {
			ext := getInt(n.disp, "ExtendedDisconnectReason")
			why = getString(n.disp, "GetErrorDescription", vUINT(uint32(reason)), vUINT(uint32(ext)))
			if why == "" {
				why = fmt.Sprintf("disconnected (reason %d)", reason)
			}
		}
		h.mu.Lock()
		n.c.State = StateEnded
		n.c.Ended = strings.TrimSpace(why)
		n.c.Prompt = false
		shown := n.c.Shown
		n.c.Shown = false
		n.c.Parked = false
		parked := n.park != 0
		h.mu.Unlock()
		h.logf("rdp: %s ended: %s (reason %d)", n.c.ID, why, reason)
		// Not from inside the control's own call: it is still on the
		// stack below this event. Dispatch posts; it runs later.
		switch {
		case closing:
			h.dispatch(func() { h.destroy(n) })
		case parked:
			h.dispatch(func() { h.unpark(n) })
		case shown:
			h.dispatch(func() { h.hideEnded(n) })
		}
	case evFatalError:
		h.mu.Lock()
		n.c.State = StateEnded
		n.c.Ended = fmt.Sprintf("Windows' Remote Desktop client failed (error %d)", argInt(args, 0))
		shown := n.c.Shown
		n.c.Shown = false
		n.c.Parked = false
		parked := n.park != 0
		h.mu.Unlock()
		if parked {
			h.dispatch(func() { h.unpark(n) })
		} else if shown {
			h.dispatch(func() { h.hideEnded(n) })
		}
	case evAuthWarningShown:
		h.mu.Lock()
		n.c.Prompt = true
		h.mu.Unlock()
	case evAuthWarningGone:
		h.mu.Lock()
		n.c.Prompt = false
		h.mu.Unlock()
	case evUserName:
		if len(args) > 0 && args[0].vt == vtBSTR {
			name := bstrString(uintptr(args[0].val))
			h.mu.Lock()
			n.c.User = name
			h.mu.Unlock()
		}
	case evLogonError:
		h.logf("rdp: %s: logon error %d", n.c.ID, argInt(args, 0))
	}
}

// findInputWindow is the control's input window: the one Windows' client
// reads the person's keyboard and mouse from, and the model's input is
// posted to. On the window's thread, which is why one callback and one
// result serve every call: Go keeps a fixed number of callbacks for a
// process, and a new one per call would run out in a window left open.
func findInputWindow(host uintptr) uintptr {
	inputWindowFound = 0
	procEnumChildWindows.Call(host, inputWindowEnum, 0)
	return inputWindowFound
}

var (
	inputWindowFound uintptr
	inputWindowEnum  = syscall.NewCallback(func(w, lp uintptr) uintptr {
		var buf [64]uint16
		procGetClassName.Call(w, uintptr(unsafe.Pointer(&buf[0])), 64)
		if windows.UTF16ToString(buf[:]) == "IHWindowClass" {
			inputWindowFound = w
			return 0
		}
		return 1
	})
)

// Close ends a connection and forgets it.
func (h *Native) Close(ctx context.Context, id string) error {
	h.mu.Lock()
	n, ok := h.conns[id]
	h.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w %q", ErrNoConn, id)
	}
	return h.do(ctx, func() { h.closeOne(n) })
}

// closeOne hides a connection, takes it off the list, and ends it. The
// control is destroyed when it reports the end, or at once when it has
// none to report; never while one of Windows' dialogs for it is open,
// since that dialog's loop is running inside the control.
func (h *Native) closeOne(n *native) {
	h.blurIfIn(n.host)
	procShowWindow.Call(n.host, 0)
	h.mu.Lock()
	h.forget(n)
	h.dying[n] = true
	ended := n.c.State == StateEnded
	n.closing = true
	h.mu.Unlock()
	if ended {
		h.dispatch(func() { h.destroy(n) })
		return
	}
	if _, err := invoke(n.disp, "Disconnect", dispatchMethod); err != nil {
		h.logf("rdp: %s: disconnect: %v", n.c.ID, err)
	}
	// A control that never reports the end is destroyed anyway, once no
	// prompt of its is open.
	var later func()
	later = func() {
		h.mu.Lock()
		gone := !h.dying[n]
		prompt := n.c.Prompt
		h.mu.Unlock()
		if gone {
			return
		}
		if prompt {
			time.AfterFunc(5*time.Second, func() { h.dispatch(later) })
			return
		}
		h.destroy(n)
	}
	time.AfterFunc(15*time.Second, func() { h.dispatch(later) })
}

// forget takes a connection off the list. Called with mu held.
func (h *Native) forget(n *native) {
	delete(h.conns, n.c.ID)
	for i, id := range h.order {
		if id == n.c.ID {
			h.order = append(h.order[:i], h.order[i+1:]...)
			break
		}
	}
	if h.shown == n.c.ID {
		h.shown = ""
	}
}

// destroy releases a control and its window. On the window's thread.
func (h *Native) destroy(n *native) {
	h.mu.Lock()
	if n.host == 0 {
		h.mu.Unlock()
		return
	}
	delete(h.dying, n)
	if n.resize != nil {
		n.resize.Stop()
	}
	host, unk, disp, cp, cookie, park := n.host, n.unk, n.disp, n.cp, n.cookie, n.park
	n.host, n.unk, n.disp, n.cp, n.ih, n.park = 0, 0, 0, 0, 0, 0
	h.mu.Unlock()
	if cp != 0 {
		comCall(cp, 6, uintptr(cookie))
		release(cp)
	}
	release(disp)
	procDestroyWindow.Call(host)
	if park != 0 {
		procDestroyWindow.Call(park)
	}
	release(unk)
	if n.sink != nil {
		sinksMu.Lock()
		delete(sinks, uintptr(unsafe.Pointer(n.sink)))
		sinksMu.Unlock()
	}
}

func (h *Native) CloseSession(ctx context.Context, session string) error {
	return h.closeWhere(ctx, func(c Conn) bool { return c.Session == session })
}

func (h *Native) CloseAll(ctx context.Context) error {
	return h.closeWhere(ctx, func(Conn) bool { return true })
}

func (h *Native) closeWhere(ctx context.Context, match func(Conn) bool) error {
	h.mu.Lock()
	var list []*native
	for _, id := range h.order {
		if n := h.conns[id]; match(n.c) {
			list = append(list, n)
		}
	}
	h.mu.Unlock()
	if len(list) == 0 {
		return nil
	}
	return h.do(ctx, func() {
		for _, n := range list {
			h.closeOne(n)
		}
	})
}

// ready is the refusal for acting on a connection now, or nil. Called
// with mu held.
func (h *Native) ready(n *native) error {
	switch {
	case n.c.State == StateEnded:
		return fmt.Errorf("%w: it ended: %s", ErrNotReady, n.c.Ended)
	case n.c.State != StateConnected:
		return fmt.Errorf("%w: it is still signing in", ErrNotReady)
	case n.c.Prompt:
		return ErrPrompt
	case !n.c.Shown && !n.c.Parked:
		return ErrHidden
	}
	return nil
}

func (h *Native) lookup(id string) (*native, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	n, ok := h.conns[id]
	if !ok {
		return nil, fmt.Errorf("%w %q", ErrNoConn, id)
	}
	return n, nil
}

// Screenshot captures what the panel shows of a connection: PrintWindow
// with PW_RENDERFULLCONTENT, which reads the control's picture even while
// another program's window is over it. It reads nothing for a control
// that is hidden or in a minimized window, and an old picture for one
// parked while the window is minimized (measured), so those refuse.
func (h *Native) Screenshot(ctx context.Context, id string) (Shot, error) {
	n, err := h.lookup(id)
	if err != nil {
		return Shot{}, err
	}
	var img *image.RGBA
	var ferr error
	if err := h.do(ctx, func() {
		h.mu.Lock()
		ferr = h.ready(n)
		host := n.host
		h.mu.Unlock()
		if ferr != nil {
			return
		}
		if iconic, _, _ := procIsIconic.Call(h.parent); iconic != 0 {
			ferr = ErrHidden
			return
		}
		img, ferr = capture(host)
	}); err != nil {
		return Shot{}, err
	}
	if ferr != nil {
		return Shot{}, ferr
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return Shot{}, err
	}
	b := img.Bounds()
	return Shot{PNG: buf.Bytes(), Width: b.Dx(), Height: b.Dy()}, nil
}

type rect struct{ left, top, right, bottom int32 }

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

const pwRenderFullContent = 2

func capture(w uintptr) (*image.RGBA, error) {
	var r rect
	procGetClientRect.Call(w, uintptr(unsafe.Pointer(&r)))
	width, height := int(r.right-r.left), int(r.bottom-r.top)
	if width <= 0 || height <= 0 {
		return nil, ErrHidden
	}
	screen, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	defer procDeleteDC.Call(mem)
	bmp, _, _ := procCreateCompatibleBitmap.Call(screen, uintptr(width), uintptr(height))
	if bmp == 0 {
		return nil, errors.New("no memory for the screenshot")
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	ok, _, _ := procPrintWindow.Call(w, mem, pwRenderFullContent)
	procSelectObject.Call(mem, old)
	if ok == 0 {
		return nil, ErrHidden
	}
	var bi struct {
		h bitmapInfoHeader
		c [4]uint32
	}
	bi.h = bitmapInfoHeader{width: int32(width), height: -int32(height), planes: 1, bitCount: 32}
	bi.h.size = uint32(unsafe.Sizeof(bi.h))
	buf := make([]byte, width*height*4)
	if lines, _, _ := procGetDIBits.Call(mem, bmp, 0, uintptr(height), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0); lines == 0 {
		return nil, errors.New("the screenshot could not be read")
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < width*height; i++ {
		img.Pix[i*4+0] = buf[i*4+2]
		img.Pix[i*4+1] = buf[i*4+1]
		img.Pix[i*4+2] = buf[i*4+0]
		img.Pix[i*4+3] = 255
	}
	return img, nil
}

// Input posts events to a connection's input window, in order. Each is
// turned into messages first, against the view's size, so an event that
// is not valid sends nothing. The messages go in batches with a moment
// between, so a long text does not fill the window's message queue.
func (h *Native) Input(ctx context.Context, id string, events []Event) error {
	n, err := h.lookup(id)
	if err != nil {
		return err
	}
	h.mu.Lock()
	w, ht := n.c.Width, n.c.Height
	h.mu.Unlock()
	var msgs []Message
	for _, e := range events {
		m, err := Messages(e, w, ht)
		if err != nil {
			return err
		}
		msgs = append(msgs, m...)
	}
	const batch = 64
	for i := 0; i < len(msgs); i += batch {
		part := msgs[i:min(i+batch, len(msgs))]
		var ferr error
		if err := h.do(ctx, func() {
			h.mu.Lock()
			ferr = h.ready(n)
			if h.conns[n.c.ID] != n {
				ferr = fmt.Errorf("%w %q: it was closed", ErrNoConn, n.c.ID)
			}
			if ferr == nil && (n.c.Width != w || n.c.Height != ht) {
				ferr = fmt.Errorf("%w: the view changed size to %dx%d", ErrBadInput, n.c.Width, n.c.Height)
			}
			ih := n.ih
			h.mu.Unlock()
			if ferr != nil {
				return
			}
			if ih == 0 {
				ih = findInputWindow(n.host)
				n.ih = ih
			}
			if ih == 0 {
				ferr = errors.New("the Remote Desktop control has no input window")
				return
			}
			for _, m := range part {
				lp := m.LParam
				if m.Screen {
					pt := struct{ x, y int32 }{int32(int16(lp & 0xFFFF)), int32(int16(lp >> 16))}
					procClientToScreen.Call(ih, uintptr(unsafe.Pointer(&pt)))
					lp = MakePoint(int(pt.x), int(pt.y))
				}
				procPostMessage.Call(ih, uintptr(m.Msg), m.WParam, lp)
			}
		}); err != nil {
			return err
		}
		if ferr != nil {
			return ferr
		}
		if i+batch < len(msgs) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(15 * time.Millisecond):
			}
		}
	}
	return nil
}

// Park draws a connection the panel does not show in a window of its
// own, off every screen, at the size the panel last showed it, so the
// model can go on in it while the panel shows another conversation.
// Windows draws nothing for a hidden control, and goes on drawing one
// moved into an unowned window: a screenshot reads the current picture
// and posted input reaches the session (measured with Windows' own
// client against Windows Server 2025, on a CI runner). The window is
// unowned because Windows hides an owned window with its minimized
// owner, which leaves a black picture; it is a tool window that takes
// no focus, so it has no taskbar button and is never activated. The
// panel showing the connection again takes it back (View).
func (h *Native) Park(ctx context.Context, id string) (Conn, error) {
	n, err := h.lookup(id)
	if err != nil {
		return Conn{}, err
	}
	var out Conn
	var ferr error
	if err := h.do(ctx, func() {
		h.mu.Lock()
		if h.conns[id] != n {
			h.mu.Unlock()
			ferr = fmt.Errorf("%w %q: it was closed", ErrNoConn, id)
			return
		}
		if err := h.ready(n); err != nil && !errors.Is(err, ErrHidden) {
			h.mu.Unlock()
			ferr = err
			return
		}
		if n.c.Shown || n.c.Parked {
			out = n.c
			h.mu.Unlock()
			return
		}
		w, ht := n.c.Width, n.c.Height
		if w < 50 || ht < 50 {
			w, ht = h.view.w, h.view.h
		}
		host := n.host
		h.mu.Unlock()
		park, err := makePark(w, ht)
		if err != nil {
			ferr = err
			return
		}
		procSetParent.Call(host, park)
		const swpNoZOrder, swpNoActivate, swpShowWindow = 0x0004, 0x0010, 0x0040
		procSetWindowPos.Call(host, 0, 0, 0, uintptr(w), uintptr(ht), swpNoZOrder|swpNoActivate|swpShowWindow)
		h.mu.Lock()
		n.park = park
		n.c.Parked = true
		n.c.Width, n.c.Height = w, ht
		out = n.c
		h.mu.Unlock()
	}); err != nil {
		return Conn{}, err
	}
	return out, ferr
}

// hideEnded takes a connection that ended while it was on screen out of
// sight. It stayed drawn over the panel, above the page, until the person
// closed it: the page shows nothing of an ended connection, and a view
// hides only the ones shown. On the window's thread.
func (h *Native) hideEnded(n *native) {
	h.mu.Lock()
	host := n.host
	if h.shown == n.c.ID {
		h.shown = ""
	}
	h.mu.Unlock()
	if host == 0 {
		return
	}
	h.blurIfIn(host)
	procShowWindow.Call(host, 0)
}

// unpark takes a parked connection that ended back into the window,
// hidden, and destroys the window it was parked in. On the window's
// thread.
func (h *Native) unpark(n *native) {
	h.mu.Lock()
	host, park := n.host, n.park
	n.park = 0
	h.mu.Unlock()
	if host == 0 || park == 0 {
		return
	}
	procShowWindow.Call(host, 0)
	procSetParent.Call(host, h.parent)
	procDestroyWindow.Call(park)
}

var (
	parkClassOnce sync.Once
	parkClass     = windows.StringToUTF16Ptr("LocalcodeRDPPark")
)

// makePark is a window to park a connection in: unowned, a tool window
// that is never activated, shown far off every screen.
func makePark(w, h int) (uintptr, error) {
	inst, _, _ := procGetModuleHandle.Call(0)
	parkClassOnce.Do(func() {
		wc := wndClassEx{proc: procDefWindowProc.Addr(), instance: inst, className: parkClass}
		wc.size = uint32(unsafe.Sizeof(wc))
		procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	})
	const wsPopup, wsClipChildren = 0x80000000, 0x02000000
	const wsExToolWindow, wsExNoActivate = 0x00000080, 0x08000000
	off := int32(-20000)
	park, _, werr := procCreateWindowEx.Call(wsExToolWindow|wsExNoActivate, uintptr(unsafe.Pointer(parkClass)), 0, wsPopup|wsClipChildren, uintptr(off), uintptr(off), uintptr(w), uintptr(h), 0, 0, inst, 0)
	if park == 0 {
		return 0, fmt.Errorf("the window to draw the connection in out of sight could not be made: %v", werr)
	}
	const swShowNoActivate = 4
	procShowWindow.Call(park, swShowNoActivate)
	return park, nil
}

// ViewSpec is where the page wants a connection drawn: a rectangle in the
// window's client area, in pixels. An empty ID hides every connection.
type ViewSpec struct {
	ID string `json:"id"`
	X  int    `json:"x"`
	Y  int    `json:"y"`
	W  int    `json:"w"`
	H  int    `json:"h"`
}

// View places one connection over the panel and hides the others. Called
// by the page's binding, on the window's thread. It answers the
// connection it shows, which is none for an ID it does not hold or a
// rectangle too small to draw in.
func (h *Native) View(spec ViewSpec) string {
	if !h.onUI() {
		return ""
	}
	h.mu.Lock()
	target := h.conns[spec.ID]
	if spec.W < 50 || spec.H < 50 || target != nil && target.c.State == StateEnded {
		target = nil
	}
	if spec.W >= 50 && spec.H >= 50 {
		h.view = viewRect{spec.X, spec.Y, spec.W, spec.H}
	}
	var hide []uintptr
	for _, n := range h.conns {
		if n != target && n.c.Shown {
			n.c.Shown = false
			hide = append(hide, n.host)
		}
	}
	h.mu.Unlock()
	for _, w := range hide {
		h.blurIfIn(w)
		procShowWindow.Call(w, 0)
	}
	if target == nil {
		h.mu.Lock()
		h.shown = ""
		h.mu.Unlock()
		return ""
	}
	const swpNoActivate, swpShowWindow = 0x0010, 0x0040
	h.mu.Lock()
	park := target.park
	target.park = 0
	target.c.Parked = false
	h.mu.Unlock()
	// A parked connection comes back into the window first.
	if park != 0 {
		procSetParent.Call(target.host, h.parent)
	}
	// HWND_TOP among the window's children: above the webview's.
	procSetWindowPos.Call(target.host, 0, uintptr(spec.X), uintptr(spec.Y), uintptr(spec.W), uintptr(spec.H), swpNoActivate|swpShowWindow)
	if park != 0 {
		procDestroyWindow.Call(park)
	}
	h.mu.Lock()
	h.shown = target.c.ID
	changed := target.c.Width != spec.W || target.c.Height != spec.H
	target.c.Width, target.c.Height = spec.W, spec.H
	target.c.Shown = true
	h.mu.Unlock()
	if changed {
		h.scheduleResize(target, 400*time.Millisecond)
	}
	return target.c.ID
}

// blurIfIn gives the focus back to the desktop window when it is in a
// connection about to be hidden, so the next key is not typed into a
// window nobody sees.
func (h *Native) blurIfIn(w uintptr) {
	focus, _, _ := procGetFocus.Call()
	if focus != 0 && (focus == w || isChild(w, focus)) {
		procSetFocus.Call(h.parent)
	}
}

// scheduleResize asks the remote desktop to match the view, once the view
// has kept its size for a moment: the page sends every step of a resize.
func (h *Native) scheduleResize(n *native, after time.Duration) {
	h.mu.Lock()
	if n.resize != nil {
		n.resize.Stop()
	}
	n.resize = time.AfterFunc(after, func() { h.dispatch(func() { h.resize(n) }) })
	h.mu.Unlock()
}

// resizeTries is how often a refused new size is asked for again, a
// little longer apart each time, before the desktop is scaled to the view
// instead.
const resizeTries = 6

// resize makes the remote desktop the view's size, at the window's
// display scale. A session can refuse for a while after its sign-in, so a
// refusal is asked again; one that keeps refusing (a server before
// Windows Server 2012 R2 cannot change a session's size at all) gets its
// desktop scaled to the view instead.
func (h *Native) resize(n *native) {
	h.mu.Lock()
	w, ht := clampDesk(n.c.Width, n.c.Height)
	ready := n.c.State == StateConnected && n.disp != 0
	same := w == n.deskW && ht == n.deskH
	h.mu.Unlock()
	if !ready || same || n.smart {
		return
	}
	scale := h.scale()
	dpi := float64(scale) * 96 / 100
	mm := func(px int) uint32 { return uint32(float64(px) / dpi * 25.4) }
	if _, err := invoke(n.disp, "UpdateSessionDisplaySettings", dispatchMethod, vUI4(uint32(w)), vUI4(uint32(ht)), vUI4(mm(w)), vUI4(mm(ht)), vUI4(0), vUI4(scale), vUI4(100)); err != nil {
		n.refused++
		if n.refused < resizeTries {
			h.logf("rdp: %s: the session refused %dx%d (%v); asking again", n.c.ID, w, ht, err)
			h.scheduleResize(n, time.Duration(n.refused)*time.Second)
			return
		}
		h.logf("rdp: %s: the session cannot change size (%v); scaling it to the view", n.c.ID, err)
		if adv, aerr := getDispatch(n.disp, "AdvancedSettings9"); aerr == nil {
			_ = put(adv, "SmartSizing", vBool(true))
			release(adv)
		}
		n.smart = true
		return
	}
	n.refused = 0
	h.mu.Lock()
	n.deskW, n.deskH = w, ht
	h.mu.Unlock()
	h.logf("rdp: %s: the remote desktop is now %dx%d", n.c.ID, w, ht)
}

// Shutdown ends every connection as the window closes.
func (h *Native) Shutdown() {
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
}

var _ Host = (*Native)(nil)
