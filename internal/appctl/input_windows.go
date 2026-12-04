//go:build windows

package appctl

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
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
// of one chunk, and the person's input stops the rest. The records are
// built in inputrec.go.

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	// chunkPause lets the app take one chunk before the next is checked
	// and sent.
	chunkPause = 15 * time.Millisecond

	// inputLockWait is how long an action waits for another app's action
	// to end before it gives up.
	inputLockWait = 15 * time.Second
)

var procGetSystemMetrics = user32.NewProc("GetSystemMetrics")

// moveRec moves the pointer to screen pixel x, y of this desktop.
func moveRec(x, y int) inputRec {
	vx, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	vy, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	vw, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	vh, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	return absMoveRec(x, y, int(int32(vx)), int(int32(vy)), int(int32(vw)), int(int32(vh)))
}

// sendInputs sends one chunk as one SendInput array. Windows takes all of
// it or a prefix and says how much; less than all is input blocked (a
// secure desktop coming up, an administrator's window in front). What
// the prefix pressed and did not release is released at once, so no key
// or button stays down in the person's session.
func sendInputs(recs []inputRec) error {
	if len(recs) == 0 {
		return nil
	}
	n, _, err := procSendInput.Call(uintptr(len(recs)), uintptr(unsafe.Pointer(&recs[0])), unsafe.Sizeof(recs[0]))
	if int(n) == len(recs) {
		return nil
	}
	if letGo := releaseFor(recs, int(n)); len(letGo) > 0 {
		for range 2 {
			m, _, _ := procSendInput.Call(uintptr(len(letGo)), uintptr(unsafe.Pointer(&letGo[0])), unsafe.Sizeof(letGo[0]))
			if int(m) == len(letGo) {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	return fmt.Errorf("%w: Windows took %d of %d input events (%v)", ErrRefused, n, len(recs), err)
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
		chunks, err := textChunks(k.Text, t.shiftEnter())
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
// Chromium window, or a native window with Chromium inside (a WebView2,
// as in a chat app's compose box), where a plain Enter sends. Decided
// from the app's own windows, never from where the keyboard focus is
// now: before the app is brought to the front, that is the person's
// focus, in another program.
func (t *target) shiftEnter() bool {
	return t.chromium || hasChromiumChild(t.hwnd)
}

// hasChromiumChild reports whether a window has a Chromium window among
// its child windows.
func hasChromiumChild(hwnd uintptr) bool {
	for _, c := range childWindows(hwnd) {
		if cls := className(c); isChromiumClass(cls) || cls == "Chrome_RenderWidgetHostHWND" {
			return true
		}
	}
	return false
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
		at, err := t.pointAt(s, w, f, p.Element, p.X, p.Y)
		if err != nil {
			return nil, err
		}
		// Each chunk that acts at a point moves the pointer there in
		// the same array, so a nudge of the person's mouse between the
		// placing and the press cannot move where the press lands.
		move := moveRec(int(at.X), int(at.Y))
		switch kind {
		case "click", "double":
			recs := []inputRec{move, mouseRec(btn[0], 0), mouseRec(btn[1], 0)}
			if kind == "double" {
				recs = append(recs, mouseRec(btn[0], 0), mouseRec(btn[1], 0))
			}
			return []chunk{{at: &at, recs: recs}}, nil
		case "move":
			return []chunk{{at: &at, recs: []inputRec{move}, stay: true}}, nil
		case "scroll":
			recs := []inputRec{move}
			for range amount {
				if dy != 0 {
					recs = append(recs, mouseRec(mouseeventfWheel, dy*wheelDelta))
				} else {
					recs = append(recs, mouseRec(mouseeventfHWheel, dx*wheelDelta))
				}
			}
			return []chunk{{at: &at, recs: recs}}, nil
		case "drag":
			if err := t.coordsCurrent(f); err != nil {
				return nil, err
			}
			tx, ty, err := f.ToScreen(p.ToX, p.ToY)
			if err != nil {
				return nil, fmt.Errorf("the drag's end (%d, %d): %w", p.ToX, p.ToY, err)
			}
			to := point{int32(tx), int32(ty)}
			up := []inputRec{mouseRec(btn[1], 0)}
			chunks := []chunk{{at: &at, recs: []inputRec{move, mouseRec(btn[0], 0)}, letGo: up}}
			const steps = 10
			for i := 1; i <= steps; i++ {
				px := int(at.X) + (int(to.X)-int(at.X))*i/steps
				py := int(at.Y) + (int(to.Y)-int(at.Y))*i/steps
				step := point{int32(px), int32(py)}
				chunks = append(chunks, chunk{path: &step, recs: []inputRec{moveRec(px, py)}, letGo: up})
			}
			chunks = append(chunks, chunk{at: &to, recs: []inputRec{moveRec(tx, ty), mouseRec(btn[1], 0)}})
			return chunks, nil
		}
		return nil, fmt.Errorf("unknown pointer action %q", kind)
	})
}

// coordsCurrent refuses picture coordinates that no longer mean the
// place the model saw: none were given yet, or the window's size (or
// the picture's factor) changed since, so the same pixel is another part
// of the layout.
func (t *target) coordsCurrent(now Frame) error {
	t.picMu.Lock()
	shown := t.shown
	t.picMu.Unlock()
	if shown.W == 0 || shown.H == 0 {
		return fmt.Errorf("%w: coordinates are a picture's pixels, and there is no picture or read of the window yet; take a screenshot first", ErrStale)
	}
	if coordsMoved(shown, now) {
		return fmt.Errorf("%w: the window changed size since the last picture or read (%dx%d, now %dx%d); take a new screenshot", ErrStale, shown.W, shown.H, now.W, now.H)
	}
	return nil
}

// pointAt is the screen point an action lands on: an element's centre as
// it is now, or a point of the last picture.
func (t *target) pointAt(s *uiaState, w *worker, f Frame, element string, x, y int) (point, error) {
	if strings.TrimSpace(element) == "" {
		if err := t.coordsCurrent(f); err != nil {
			return point{}, err
		}
		sx, sy, err := f.ToScreen(x, y)
		if err != nil {
			pw, ph := f.PictureSize()
			return point{}, fmt.Errorf("(%d, %d): %w, which is %dx%d", x, y, err, pw, ph)
		}
		return point{int32(sx), int32(sy)}, nil
	}
	el, _, err := t.resolve(s, w, element, s.small)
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
	type result struct {
		ch   Change
		done bool
	}
	r, err := callTarget(t, ctx, func(s *uiaState, w *worker) (result, error) {
		if err := t.personWorking(); err != nil {
			return result{}, err
		}
		if err := t.checkURL(s, w); err != nil {
			return result{}, err
		}
		el, _, err := t.resolve(s, w, element, s.small)
		if err != nil {
			return result{}, err
		}
		defer release(el)
		pat, err := pattern(el, patScroll, &iidScrollPattern)
		if err != nil || pat == 0 {
			return result{}, err
		}
		defer release(pat)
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
		before := t.fingerprint(ctx, s, w)
		for range amount {
			if err := t.stopped(ctx, w); err != nil {
				return result{done: true}, err
			}
			if hr := comCall(pat, slotScroll, h, v); failed(hr) {
				return result{done: true}, uiaErr("scroll", hr)
			}
		}
		ch := t.changeSince(ctx, s, w, before)
		return result{ch: ch, done: true}, t.checkURLAfter(s, w)
	})
	return r.ch, r.done, err
}

// lockInput takes the daemon-wide input lock on the worker that sends,
// waiting for another app's action to end and telling the watchdog the
// wait is not a hang.
func (t *target) lockInput(ctx context.Context, w *worker) (func(), error) {
	deadline := time.Now().Add(inputLockWait)
	for {
		select {
		case t.b.inputLock <- struct{}{}:
			return func() { <-t.b.inputLock }, nil
		case <-time.After(200 * time.Millisecond):
		}
		w.alive()
		if err := t.stopped(ctx, w); err != nil {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("%w: another app's action is still running", ErrBusy)
		}
	}
}

// inject runs an input action: the plan made on the worker, the front
// taken if allowed and needed, each chunk checked and sent, and the
// change reported. A job the watchdog gives up on sends nothing more:
// every chunk checks first that its worker is still the connection's.
//
// The daemon-wide input lock is held only over Win32 calls that cannot
// hang on the app's UI Automation provider (taking the front, the
// checks before each chunk, SendInput, putting the pointer and the front
// back). Every UI Automation call (the address check, the plan, the
// fingerprints) runs outside it: a worker the watchdog gives up on in
// one of those holds nothing, and input to every other app goes on.
func (t *target) inject(ctx context.Context, front bool, plan func(s *uiaState, w *worker, f Frame) ([]chunk, error)) (Change, error) {
	var sent, total atomic.Int32
	ch, err := callTarget(t, ctx, func(s *uiaState, w *worker) (Change, error) {
		if !w.dpiAware {
			return Change{}, errNotDPIAware
		}
		if err := t.personWorking(); err != nil {
			return Change{}, err
		}
		if isIconic(t.hwnd) {
			return Change{}, fmt.Errorf("%w: %s is minimized; input needs it on the screen, and it is never restored for the model", ErrRefused, t.exe)
		}
		if err := t.checkURL(s, w); err != nil {
			return Change{}, err
		}
		chunks, err := plan(s, w, t.frame())
		if err != nil {
			return Change{}, err
		}
		total.Store(int32(len(chunks)))
		before := t.fingerprint(ctx, s, w)
		unlock, err := t.lockInput(ctx, w)
		if err != nil {
			return Change{}, err
		}
		locked := true
		unlockOnce := func() {
			if locked {
				locked = false
				unlock()
			}
		}
		defer unlockOnce()
		w.alive()
		// The plan and the fingerprint can outlast the watchdog: a job
		// given up on meanwhile does not take the front.
		if err := t.stopped(ctx, w); err != nil {
			return Change{}, err
		}
		// Nor does the person's own work in the window while they ran:
		// the checks before each chunk see only input after start.
		if err := t.personWorking(); err != nil {
			return Change{}, err
		}
		start := time.Now()
		prev, took, err := t.ensureFront(front)
		if err != nil {
			return Change{}, err
		}
		cursor, haveCursor := cursorPos()
		// pointer: the action moved the pointer, and it goes back after.
		pointer := false
		var letGo []inputRec
		runErr := func() (err error) {
			defer func() {
				// A panic between a drag's press and its release must
				// not leave the button down either.
				if r := recover(); r != nil {
					err = fmt.Errorf("apps: input stopped: %v", r)
				}
			}()
			for i, c := range chunks {
				w.alive()
				if err := t.beforeChunk(ctx, w, c, start, i == 0); err != nil {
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
				// Last look before Windows takes the chunk: a job given
				// up on, or a connection closed, sends nothing.
				if err := t.stopped(ctx, w); err != nil {
					return err
				}
				if err := sendInputs(c.recs); err != nil {
					return err
				}
				sent.Add(1)
				letGo = c.letGo
				time.Sleep(chunkPause)
				// A page that moved mid-typing stops the rest of the text.
				// The check reads the window, so it runs without the lock,
				// which is taken again before the next chunk.
				if t.browser && c.keys && i < len(chunks)-1 {
					unlockOnce()
					if err := t.checkURL(s, w); err != nil {
						return err
					}
					if unlock, err = t.lockInput(ctx, w); err != nil {
						return err
					}
					locked = true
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
		if pointer && haveCursor && quiet && !w.dead.Load() {
			// Put the pointer back where the person left it.
			setCursorPos(int(cursor.X), int(cursor.Y))
		}
		if took && quiet && !w.dead.Load() {
			// Under the lock, which a check between typed chunks may
			// have let go: taken again when it is free now, without
			// waiting, or the front is left as it is.
			if !locked {
				select {
				case t.b.inputLock <- struct{}{}:
					unlock, locked = func() { <-t.b.inputLock }, true
				default:
				}
			}
			if locked {
				t.restoreFront(prev)
			}
		}
		unlockOnce()
		if runErr != nil {
			if n := sent.Load(); n > 0 {
				return Change{}, fmt.Errorf("after %d of %d steps: %w", n, len(chunks), runErr)
			}
			return Change{}, runErr
		}
		ch := t.changeSince(ctx, s, w, before)
		return ch, t.checkURLAfter(s, w)
	})
	if errors.Is(err, errStuck) && sent.Load() > 0 {
		// The input went in; a model told only that the app did not
		// answer would send it again.
		err = fmt.Errorf("%w: the input was already sent (%d of %d steps), then %s stopped answering; read it before acting again", ErrNotResponding, sent.Load(), total.Load(), t.exe)
	}
	return ch, err
}

// heldVKs are the keys and buttons whose being held refuses input: a
// modifier the person holds would join the model's keys (Ctrl held turns
// typed text into shortcuts), and a button held mid-drag would make the
// model's click part of the person's drag. VK_LBUTTON, VK_RBUTTON,
// VK_MBUTTON, Shift, Ctrl, Alt, and both Windows keys.
var heldVKs = []uintptr{0x01, 0x02, 0x04, 0x10, 0x11, 0x12, 0x5B, 0x5C}

// beforeChunk is everything checked before one chunk is sent.
func (t *target) beforeChunk(ctx context.Context, w *worker, c chunk, start time.Time, first bool) error {
	if err := t.stopped(ctx, w); err != nil {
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
		t.b.logf("apps: %s: input stopped: %s came forward", t.exe, describeWindow(fg))
		return fmt.Errorf("%w: %s", ErrBusy, notInFrontReason(t.exe))
	}
	fpid, ftid := windowPID(fg)
	if info, ok := processInfo(fpid); !ok || !info.tokenOK || !t.b.ownILOK || info.integrity > t.b.ownIL {
		return fmt.Errorf("%w: the window in front runs above localcode", ErrRefused)
	}
	if c.keys {
		var gti guiThreadInfo
		gti.size = uint32(unsafe.Sizeof(gti))
		if r, _, _ := procGetGUIThreadInfo.Call(uintptr(ftid), uintptr(unsafe.Pointer(&gti))); r != 0 {
			if gti.focus != 0 && !t.owns(gti.focus) {
				t.b.logf("apps: %s: input stopped: the focus is in %s", t.exe, describeWindow(gti.focus))
				return fmt.Errorf("%w: %s", ErrBusy, focusElsewhereReason())
			}
		}
	}
	for _, p := range []*point{c.at, c.path} {
		if p == nil {
			continue
		}
		under := windowFromPoint(int(p.X), int(p.Y))
		if !t.owns(under) {
			t.b.logf("apps: %s: input stopped: %s is over it at (%d, %d)", t.exe, describeWindow(under), p.X, p.Y)
			return fmt.Errorf("%w: %s", ErrBusy, coveredReason(t.exe, p.X, p.Y))
		}
	}
	if first {
		// Checked before the first chunk only: after it, the person
		// pressing anything is physical input, which stops the action
		// above, while the model's own Shift may not have been taken off
		// the key state yet.
		for _, vk := range heldVKs {
			if r, _, _ := procGetAsyncKeyState.Call(vk); r&0x8000 != 0 {
				return fmt.Errorf("%w: a mouse button, or a Shift, Ctrl, Alt or Windows key, is held down", ErrBusy)
			}
		}
	}
	// The responding check above waits up to a second: a job given up
	// on meanwhile does not move the pointer either.
	if err := t.stopped(ctx, w); err != nil {
		return fmt.Errorf("stopped: %w", err)
	}
	return nil
}

// owns reports whether a window is the app's: the window, one of its own
// (dialogs, popups), or a menu its process opened, which Windows does not
// give an owner.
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

// describeWindow names a window for the daemon's log: its image and
// class. Never for the model (see otherProgram).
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
