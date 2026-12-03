//go:build windows

package appctl

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unsafe"

	"localcode/internal/rdp"
)

// Pointer and keyboard input, injected with SendInput into whatever has
// the front, so every chunk of it is checked first: the desktop is the
// person's, the app is still the one connected and still answering, it
// (or one of its own dialogs, menus or popups) has the front and the
// keyboard focus, nothing is over it at the point a click lands, nothing
// in front runs above the daemon's integrity, and the person has not
// touched the keyboard or mouse since the action began. A click is one
// chunk; text goes in chunks of at most 32 characters, each one
// SendInput array, so nothing of the person's can land between the keys
// of one chunk, and the person's input stops the rest.

const (
	inputMouse    = 0
	inputKeyboard = 1

	keyeventfExtendedKey = 0x0001
	keyeventfKeyUp       = 0x0002
	keyeventfUnicode     = 0x0004

	mouseeventfMove        = 0x0001
	mouseeventfLeftDown    = 0x0002
	mouseeventfLeftUp      = 0x0004
	mouseeventfRightDown   = 0x0008
	mouseeventfRightUp     = 0x0010
	mouseeventfMiddleDown  = 0x0020
	mouseeventfMiddleUp    = 0x0040
	mouseeventfWheel       = 0x0800
	mouseeventfHWheel      = 0x1000
	mouseeventfVirtualDesk = 0x4000
	mouseeventfAbsolute    = 0x8000

	wheelDelta = 120

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	// injectedMark is in every event's extra information, so a hook or a
	// log can tell localcode's input from anyone's.
	injectedMark = 0x4C434150 // "LCAP"

	// chunkPause lets the app take one chunk before the next is checked
	// and sent.
	chunkPause = 15 * time.Millisecond
)

var procGetSystemMetrics = user32.NewProc("GetSystemMetrics")

// mouseInput and keybdInput are MOUSEINPUT and KEYBDINPUT on amd64 and
// arm64; inputRec is INPUT, 40 bytes, the union as large as MOUSEINPUT.
type mouseInput struct {
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	extra     uintptr
}

type keybdInput struct {
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

type inputRec struct {
	typ uint32
	_   uint32
	u   mouseInput
}

func keyRec(s rdp.Stroke) inputRec {
	in := inputRec{typ: inputKeyboard}
	k := (*keybdInput)(unsafe.Pointer(&in.u))
	if s.Unit != 0 {
		k.scan, k.flags = s.Unit, keyeventfUnicode
	} else {
		k.vk, k.scan = s.VK, s.Scan
		if s.Extended {
			k.flags |= keyeventfExtendedKey
		}
	}
	if s.Up {
		k.flags |= keyeventfKeyUp
	}
	k.extra = injectedMark
	return in
}

func keyRecs(strokes []rdp.Stroke) []inputRec {
	out := make([]inputRec, len(strokes))
	for i, s := range strokes {
		out[i] = keyRec(s)
	}
	return out
}

func mouseRec(flags uint32, data int32) inputRec {
	return inputRec{typ: inputMouse, u: mouseInput{mouseData: uint32(data), flags: flags, extra: injectedMark}}
}

// moveRec moves the pointer to screen pixel x, y. Absolute coordinates go
// as 0 to 65535 over the virtual screen; rounding up is what lands each
// on the pixel meant, since Windows rounds the way back down.
func moveRec(x, y int) inputRec {
	vx, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	vy, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	vw, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	vh, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	w, h := int64(int32(vw)), int64(int32(vh))
	if w <= 0 || h <= 0 {
		w, h = 1, 1
	}
	nx := ((int64(x)-int64(int32(vx)))*65536 + w - 1) / w
	ny := ((int64(y)-int64(int32(vy)))*65536 + h - 1) / h
	in := mouseRec(mouseeventfMove|mouseeventfAbsolute|mouseeventfVirtualDesk, 0)
	in.u.dx, in.u.dy = int32(nx), int32(ny)
	return in
}

// sendInputs sends one chunk as one SendInput array. Windows takes all of
// it or reports how much; less than all is input blocked, as input to an
// administrator's window is.
func sendInputs(recs []inputRec) error {
	if len(recs) == 0 {
		return nil
	}
	n, _, err := procSendInput.Call(uintptr(len(recs)), uintptr(unsafe.Pointer(&recs[0])), unsafe.Sizeof(recs[0]))
	if int(n) != len(recs) {
		return fmt.Errorf("%w: Windows took %d of %d input events (%v)", ErrRefused, n, len(recs), err)
	}
	return nil
}

// chunk is one SendInput array and what is checked before it.
type chunk struct {
	recs []inputRec
	// at is where the pointer is put (exactly, with SetCursorPos) before
	// the chunk, and where the window under it is checked.
	at *point
	// path is a point the chunk moves the pointer to, checked the same
	// way, for the steps of a drag.
	path *point
	// keys: keyboard input, which goes where the focus is.
	keys bool
	// letGo is sent when the action stops after this chunk: a button a
	// drag holds down.
	letGo []inputRec
	// stay leaves the pointer where the chunk put it, for a move whose
	// point is to hover there; after anything else it goes back to
	// where the person left it.
	stay bool
}

var buttonFlags = map[string][2]uint32{
	"":       {mouseeventfLeftDown, mouseeventfLeftUp},
	"left":   {mouseeventfLeftDown, mouseeventfLeftUp},
	"right":  {mouseeventfRightDown, mouseeventfRightUp},
	"middle": {mouseeventfMiddleDown, mouseeventfMiddleUp},
}

func (t *target) Type(ctx context.Context, k Keys, front bool) (Change, error) {
	combo := strings.TrimSpace(k.Combo)
	if (k.Text == "") == (combo == "") {
		return Change{}, fmt.Errorf("give either text or keys, not both and not neither")
	}
	if combo != "" {
		if why := ComboRefusal(combo, t.browser); why != "" {
			return Change{}, fmt.Errorf("%w: %s: %s", ErrRefused, combo, why)
		}
		strokes, err := rdp.KeyStrokes(combo)
		if err != nil {
			return Change{}, err
		}
		return t.inject(ctx, front, func(*uiaState, *worker, Frame) ([]chunk, error) {
			return []chunk{{recs: keyRecs(strokes), keys: true}}, nil
		})
	}
	return t.inject(ctx, front, func(s *uiaState, w *worker, f Frame) ([]chunk, error) {
		chunks, err := textChunks(k.Text, t.shiftEnter(s))
		if err != nil {
			return nil, err
		}
		out := make([]chunk, len(chunks))
		for i, c := range chunks {
			out[i] = chunk{recs: keyRecs(c), keys: true}
		}
		return out, nil
	})
}

// shiftEnter reports whether a line break goes as Shift+Enter: in a
// Chromium window, or where the focused element is Chromium's (a WebView2
// inside a native app).
func (t *target) shiftEnter(s *uiaState) bool {
	if t.chromium {
		return true
	}
	el := s.focused()
	if el == 0 {
		return false
	}
	defer release(el)
	return cachedString(el, slotElemCurrentFrameworkID) == "Chrome"
}

func (t *target) Pointer(ctx context.Context, p Pointer, front bool) (Change, error) {
	kind := strings.ToLower(strings.TrimSpace(p.Kind))
	btn, ok := buttonFlags[strings.ToLower(strings.TrimSpace(p.Button))]
	if !ok {
		return Change{}, fmt.Errorf("button is left, right or middle, not %q", p.Button)
	}
	switch kind {
	case "click", "double", "move", "drag", "scroll":
	default:
		return Change{}, fmt.Errorf("unknown pointer action %q: click, double, move, drag or scroll", p.Kind)
	}
	var dx, dy int32
	amount := p.Amount
	if kind == "scroll" {
		if amount == 0 {
			amount = 3
		}
		if amount < 1 || amount > 20 {
			return Change{}, fmt.Errorf("scroll 1 to 20 notches, not %d", p.Amount)
		}
		switch strings.ToLower(strings.TrimSpace(p.Direction)) {
		case "up":
			dy = 1
		case "down", "":
			dy = -1
		case "left":
			dx = -1
		case "right":
			dx = 1
		default:
			return Change{}, fmt.Errorf("scroll up, down, left or right, not %q", p.Direction)
		}
		// An element that scrolls itself is scrolled through UI
		// Automation, with no input at all.
		if p.Element != "" {
			ch, done, err := t.scrollPattern(ctx, p.Element, dx, dy, amount)
			if done || err != nil {
				return ch, err
			}
		}
	}
	return t.inject(ctx, front, func(s *uiaState, w *worker, f Frame) ([]chunk, error) {
		at, err := t.pointAt(s, f, p.Element, p.X, p.Y)
		if err != nil {
			return nil, err
		}
		switch kind {
		case "click", "double":
			recs := []inputRec{mouseRec(btn[0], 0), mouseRec(btn[1], 0)}
			if kind == "double" {
				recs = append(recs, mouseRec(btn[0], 0), mouseRec(btn[1], 0))
			}
			return []chunk{{at: &at, recs: recs}}, nil
		case "move":
			return []chunk{{at: &at, recs: []inputRec{moveRec(int(at.X), int(at.Y))}, stay: true}}, nil
		case "scroll":
			var recs []inputRec
			for range amount {
				if dy != 0 {
					recs = append(recs, mouseRec(mouseeventfWheel, dy*wheelDelta))
				} else {
					recs = append(recs, mouseRec(mouseeventfHWheel, dx*wheelDelta))
				}
			}
			return []chunk{{at: &at, recs: recs}}, nil
		case "drag":
			tx, ty, err := f.ToScreen(p.ToX, p.ToY)
			if err != nil {
				return nil, fmt.Errorf("the drag's end (%d, %d): %w", p.ToX, p.ToY, err)
			}
			to := point{int32(tx), int32(ty)}
			up := []inputRec{mouseRec(btn[1], 0)}
			chunks := []chunk{{at: &at, recs: []inputRec{mouseRec(btn[0], 0)}, letGo: up}}
			const steps = 10
			for i := 1; i <= steps; i++ {
				px := int(at.X) + (int(to.X)-int(at.X))*i/steps
				py := int(at.Y) + (int(to.Y)-int(at.Y))*i/steps
				step := point{int32(px), int32(py)}
				chunks = append(chunks, chunk{path: &step, recs: []inputRec{moveRec(px, py)}, letGo: up})
			}
			chunks = append(chunks, chunk{at: &to, recs: up})
			return chunks, nil
		}
		return nil, fmt.Errorf("unknown pointer action %q", kind)
	})
}

// pointAt is the screen point an action lands on: an element's centre as
// it is now, or a point of the picture.
func (t *target) pointAt(s *uiaState, f Frame, element string, x, y int) (point, error) {
	if strings.TrimSpace(element) == "" {
		sx, sy, err := f.ToScreen(x, y)
		if err != nil {
			pw, ph := f.PictureSize()
			return point{}, fmt.Errorf("(%d, %d): %w, which is %dx%d", x, y, err, pw, ph)
		}
		return point{int32(sx), int32(sy)}, nil
	}
	el, _, err := t.resolve(s, element, s.small)
	if err != nil {
		return point{}, err
	}
	defer release(el)
	r, err := currentRect(el)
	if err != nil {
		return point{}, err
	}
	if r.w() <= 0 || r.h() <= 0 {
		return point{}, fmt.Errorf("%s has no place on the screen; scroll it into view and read again", element)
	}
	cx, cy := int(r.Left)+r.w()/2, int(r.Top)+r.h()/2
	if !f.Contains(cx, cy) {
		return point{}, fmt.Errorf("%s is outside the window's visible part; scroll it into view and read again", element)
	}
	return point{int32(cx), int32(cy)}, nil
}

// scrollPattern scrolls an element with its Scroll pattern. done is false
// when the element has none, and the caller scrolls with the wheel.
func (t *target) scrollPattern(ctx context.Context, element string, dx, dy int32, amount int) (Change, bool, error) {
	var ch Change
	done := false
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		if err := t.personWorking(); err != nil {
			return err
		}
		if err := t.checkURL(s, w); err != nil {
			return err
		}
		el, _, err := t.resolve(s, element, s.small)
		if err != nil {
			return err
		}
		defer release(el)
		pat, err := pattern(el, patScroll, &iidScrollPattern)
		if err != nil || pat == 0 {
			return err
		}
		defer release(pat)
		done = true
		h, v := uintptr(scrollNoAmount), uintptr(scrollNoAmount)
		switch {
		case dy > 0:
			v = scrollSmallDecrement
		case dy < 0:
			v = scrollSmallIncrement
		case dx > 0:
			h = scrollSmallIncrement
		case dx < 0:
			h = scrollSmallDecrement
		}
		before := t.fingerprint(s, w)
		for range amount {
			if hr := comCall(pat, slotScroll, h, v); failed(hr) {
				return uiaErr("scroll", hr)
			}
		}
		ch = t.changeSince(s, w, before)
		return t.checkURLAfter(s, w)
	})
	return ch, done, err
}

// inject runs an input action: the plan made on the worker, the front
// taken if allowed and needed, each chunk checked and sent, and the
// change reported.
func (t *target) inject(ctx context.Context, front bool, plan func(s *uiaState, w *worker, f Frame) ([]chunk, error)) (Change, error) {
	t.b.inputMu.Lock()
	defer t.b.inputMu.Unlock()
	var ch Change
	err := t.do(ctx, func(s *uiaState, w *worker) error {
		if err := t.personWorking(); err != nil {
			return err
		}
		if isIconic(t.hwnd) {
			return fmt.Errorf("%w: %s is minimized; input needs it on the screen, and it is never restored for the model", ErrRefused, t.exe)
		}
		if err := t.checkURL(s, w); err != nil {
			return err
		}
		chunks, err := plan(s, w, t.frame())
		if err != nil {
			return err
		}
		before := t.fingerprint(s, w)
		start := time.Now()
		prev, took, err := t.ensureFront(front)
		if err != nil {
			return err
		}
		cursor, haveCursor := cursorPos()
		// pointer: the action moved the pointer, and it goes back after.
		pointer := false
		sent := 0
		var letGo []inputRec
		runErr := func() error {
			for i, c := range chunks {
				w.alive()
				if err := t.beforeChunk(ctx, c, start, i == 0); err != nil {
					return err
				}
				if c.at != nil {
					pointer = pointer || !c.stay
					if !setCursorPos(int(c.at.X), int(c.at.Y)) {
						return fmt.Errorf("the pointer could not be moved to (%d, %d)", c.at.X, c.at.Y)
					}
					if p, ok := cursorPos(); !ok || p != *c.at {
						return fmt.Errorf("the pointer stopped at (%d, %d), not (%d, %d) (clipped by another app?)", p.X, p.Y, c.at.X, c.at.Y)
					}
				}
				if err := sendInputs(c.recs); err != nil {
					return err
				}
				sent++
				letGo = c.letGo
				time.Sleep(chunkPause)
				// A page that moved mid-typing stops the rest of the text.
				if t.browser && c.keys && i < len(chunks)-1 {
					if err := t.checkURL(s, w); err != nil {
						return err
					}
				}
			}
			letGo = nil
			return nil
		}()
		if len(letGo) > 0 {
			// Never leave a button held down.
			_ = sendInputs(letGo)
		}
		quiet := !t.b.sink.lastPhysical().After(start)
		if pointer && haveCursor && quiet {
			// Put the pointer back where the person left it.
			setCursorPos(int(cursor.X), int(cursor.Y))
		}
		if took && quiet {
			t.restoreFront(prev)
		}
		if runErr != nil {
			if sent > 0 {
				return fmt.Errorf("after %d of %d steps: %w", sent, len(chunks), runErr)
			}
			return runErr
		}
		ch = t.changeSince(s, w, before)
		return t.checkURLAfter(s, w)
	})
	return ch, err
}

// beforeChunk is everything checked before one chunk is sent.
func (t *target) beforeChunk(ctx context.Context, c chunk, start time.Time, first bool) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("stopped: %w", err)
	}
	if t.b.sink.lastPhysical().After(start) {
		return fmt.Errorf("%w: stopped: you used the keyboard or mouse", ErrBusy)
	}
	if !strings.EqualFold(inputDesktopName(), "Default") {
		return fmt.Errorf("%w: the screen is locked, or Windows is showing a secure prompt", ErrUnavailable)
	}
	if !isWindow(t.hwnd) {
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	if pid, _ := windowPID(t.hwnd); pid != t.pid {
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	if info, ok := processInfo(t.pid); !ok || info.created != t.created {
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	if !isVisible(t.hwnd) {
		return fmt.Errorf("%w: the window is hidden", ErrGone)
	}
	if isIconic(t.hwnd) {
		return fmt.Errorf("%w: %s was minimized", ErrBusy, t.exe)
	}
	if isCloaked(t.hwnd) {
		return fmt.Errorf("%w: the window is not on this desktop (cloaked)", ErrRefused)
	}
	if !responding(t.hwnd, 1000) {
		return fmt.Errorf("%w: %s is not responding", ErrNotResponding, t.exe)
	}
	fg := foreground()
	if fg == 0 || ancestor(fg, gaRootOwner) != t.hwnd {
		return fmt.Errorf("%w: %s is no longer in front (%s came forward)", ErrBusy, t.exe, describeWindow(fg))
	}
	fpid, ftid := windowPID(fg)
	if info, ok := processInfo(fpid); !ok || !info.tokenOK || !t.b.ownILOK || info.integrity > t.b.ownIL {
		return fmt.Errorf("%w: the window in front runs above localcode", ErrRefused)
	}
	if c.keys {
		var gti guiThreadInfo
		gti.size = uint32(unsafe.Sizeof(gti))
		if r, _, _ := procGetGUIThreadInfo.Call(uintptr(ftid), uintptr(unsafe.Pointer(&gti))); r != 0 {
			if gti.focus != 0 && ancestor(gti.focus, gaRootOwner) != t.hwnd {
				return fmt.Errorf("%w: the keyboard focus is in %s", ErrBusy, describeWindow(gti.focus))
			}
		}
	}
	for _, p := range []*point{c.at, c.path} {
		if p == nil {
			continue
		}
		under := windowFromPoint(int(p.X), int(p.Y))
		if !t.owns(under) {
			return fmt.Errorf("%w: %s is over %s at (%d, %d)", ErrBusy, describeWindow(under), t.exe, p.X, p.Y)
		}
	}
	if first {
		// A key the person holds would join the model's: Ctrl held
		// turns typed text into shortcuts. Checked before the first
		// chunk only: after it, the person pressing anything is
		// physical input, which stops the action above, while the
		// model's own Shift may not have been taken off the key state
		// yet.
		for _, vk := range []uintptr{0x10, 0x11, 0x12, 0x5B, 0x5C} {
			if r, _, _ := procGetAsyncKeyState.Call(vk); r&0x8000 != 0 {
				return fmt.Errorf("%w: a Shift, Ctrl, Alt or Windows key is held down", ErrBusy)
			}
		}
	}
	return nil
}

// owns reports whether the window at a point is the app's: the window,
// one of its own (dialogs, popups), or a menu its process opened, which
// Windows does not give an owner.
func (t *target) owns(h uintptr) bool {
	if h == 0 {
		return false
	}
	if ancestor(h, gaRootOwner) == t.hwnd || ancestor(ancestor(h, gaRoot), gaRootOwner) == t.hwnd {
		return true
	}
	if className(h) == "#32768" {
		pid, _ := windowPID(h)
		return pid == t.pid || pid == t.appPID
	}
	return false
}

type guiThreadInfo struct {
	size      uint32
	flags     uint32
	active    uintptr
	focus     uintptr
	capture   uintptr
	menuOwner uintptr
	moveSize  uintptr
	caret     uintptr
	caretRect rect
}

// describeWindow names a window for a message: its image and class.
func describeWindow(h uintptr) string {
	if h == 0 {
		return "nothing"
	}
	pid, _ := windowPID(h)
	name := className(ancestor(h, gaRoot))
	if info, ok := processInfo(pid); ok && info.exe != "" {
		return fmt.Sprintf("%s (%s)", info.exe, name)
	}
	return fmt.Sprintf("another window (%s)", name)
}

// ensureFront has the app in front for input. When something else is in
// front it brings the app forward, only when the caller allowed it and
// the person has left the keyboard and mouse alone for frontQuiet: once,
// with a plain SetForegroundWindow (no Alt tap, which would reach the
// person's app, and no AttachThreadInput, which can hang on a stuck
// thread), and checked.
func (t *target) ensureFront(front bool) (prev uintptr, took bool, err error) {
	fg := foreground()
	if fg != 0 && ancestor(fg, gaRootOwner) == t.hwnd {
		return 0, false, nil
	}
	if !front {
		return 0, false, fmt.Errorf("%w: bring %s to the front", ErrBusy, t.exe)
	}
	if since := time.Since(t.b.sink.lastPhysical()); since < frontQuiet {
		return 0, false, fmt.Errorf("%w: bring %s to the front, or wait: you used the keyboard or mouse a moment ago", ErrBusy, t.exe)
	}
	procSetForegroundWindow.Call(t.hwnd)
	responding(t.hwnd, 1000)
	deadline := time.Now().Add(time.Second)
	for {
		if f := foreground(); f != 0 && ancestor(f, gaRootOwner) == t.hwnd {
			return fg, true, nil
		}
		if time.Now().After(deadline) {
			return 0, false, fmt.Errorf("%w: Windows did not bring %s to the front; bring it to the front", ErrBusy, t.exe)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// restoreFront puts back the window that was in front before the model
// took it, as far as Windows allows.
func (t *target) restoreFront(prev uintptr) {
	if prev == 0 || !isWindow(prev) || ancestor(prev, gaRootOwner) == t.hwnd {
		return
	}
	if f := foreground(); f != 0 && ancestor(f, gaRootOwner) != t.hwnd {
		// Something else came forward meanwhile; leave it.
		return
	}
	procSetForegroundWindow.Call(prev)
}
