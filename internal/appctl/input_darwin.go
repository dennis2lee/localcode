//go:build darwin

package appctl

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

// Pointer and keyboard input on macOS, posted at the session level from a
// private event source, so every chunk of it is checked first: the
// session is the person's and unlocked, no secure keyboard input is on,
// the app is still the one connected and still answering, it has the
// keyboard and its focused window is the connected one, nothing is over
// it at the point a click lands, and the person has not touched the
// keyboard or mouse since the action began. The person's input is
// counted in the hardware state, which posted events do not reach, so
// any of it stops the action. A click is one chunk; text goes in chunks
// of at most 32 characters.

// CGEventTapLocation where every event is posted.
const cgSessionEventTap uint32 = 1

// CGEventType values posted.
const (
	evLeftDown     uint32 = 1
	evLeftUp       uint32 = 2
	evRightDown    uint32 = 3
	evRightUp      uint32 = 4
	evMoved        uint32 = 5
	evLeftDragged  uint32 = 6
	evRightDragged uint32 = 7
	evOtherDown    uint32 = 25
	evOtherUp      uint32 = 26
	evOtherDragged uint32 = 27
)

// kCGMouseEventClickState, the field that makes a second click a double.
const cgMouseEventClickState uint32 = 1

// kCGScrollEventUnitLine.
const cgScrollUnitLine uint32 = 1

// macEvent is one event to post.
type macEvent struct {
	mouse  bool
	scroll bool
	// Mouse: the type, the button and the place; clicks is the click
	// count (2 on a double click's second press).
	typ    uint32
	button uint32
	at     cgPoint
	clicks int64
	// Scroll: lines down (negative) or up, right or left.
	dy, dx int32
	// Key: a stroke.
	stroke MacStroke
}

// macButtons are each button's down, up and dragged types and its number.
var macButtons = map[string]struct {
	down, up, dragged, num uint32
}{
	"":       {evLeftDown, evLeftUp, evLeftDragged, 0},
	"left":   {evLeftDown, evLeftUp, evLeftDragged, 0},
	"right":  {evRightDown, evRightUp, evRightDragged, 1},
	"middle": {evOtherDown, evOtherUp, evOtherDragged, 2},
}

// post posts events in order, as one chunk. Every event is made before
// any is posted: an event macOS cannot make posts none of the chunk, so a
// press is never posted without the release made with it. The release of
// every key and button the chunk presses is made first too, and a panic
// partway posts them all: what is already up, a release leaves up.
func (b *backend) post(evs []macEvent) error {
	ups, err := b.make(releases(evs))
	defer releaseAll(ups)
	if err != nil {
		return err
	}
	made, err := b.make(evs)
	defer releaseAll(made)
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			b.postMade(ups)
		}
	}()
	b.postMade(made)
	done = true
	return nil
}

// releases is the release of every button and key evs press: buttons
// where they are pressed, then keys in reverse order, with no modifier
// flags.
func releases(evs []macEvent) []macEvent {
	var ups []macEvent
	var keys []uint16
	for _, e := range evs {
		switch {
		case e.scroll:
		case e.mouse:
			for _, name := range []string{"left", "right", "middle"} {
				if btn := macButtons[name]; e.typ == btn.down {
					ups = append(ups, macEvent{mouse: true, typ: btn.up, button: btn.num, at: e.at})
				}
			}
		case e.stroke.Down && !slices.Contains(keys, e.stroke.Code):
			keys = append(keys, e.stroke.Code)
		}
	}
	for i := len(keys) - 1; i >= 0; i-- {
		ups = append(ups, macEvent{stroke: MacStroke{Code: keys[i]}})
	}
	return ups
}

// postMade posts events make made, in order.
func (b *backend) postMade(made []uintptr) {
	for _, ev := range made {
		cgEventPost(cgSessionEventTap, ev)
	}
}

// make creates the events for evs, for postMade; the caller releases
// them. When one cannot be made, none is kept.
func (b *backend) make(evs []macEvent) ([]uintptr, error) {
	made := make([]uintptr, 0, len(evs))
	for _, e := range evs {
		var ev uintptr
		switch {
		case e.scroll:
			ev = cgEventCreateScrollWheel2(b.src, cgScrollUnitLine, 2, e.dy, e.dx, 0)
			if ev != 0 {
				cgEventSetLocation(ev, e.at)
			}
		case e.mouse:
			ev = cgEventCreateMouseEvent(b.src, e.typ, e.at, e.button)
			if ev != 0 && e.clicks > 0 {
				cgEventSetIntegerField(ev, cgMouseEventClickState, e.clicks)
			}
		default:
			s := e.stroke
			ev = cgEventCreateKeyboardEvent(b.src, s.Code, s.Down)
			if ev != 0 {
				if len(s.Text) > 0 {
					cgEventKeyboardSetUnicode(ev, uint64(len(s.Text)), &s.Text[0])
				}
			}
		}
		if ev == 0 {
			releaseAll(made)
			return nil, fmt.Errorf("macOS could not make an input event")
		}
		made = append(made, ev)
		if !e.mouse && !e.scroll {
			// Set last: the flags say exactly which modifiers are held,
			// whatever the person holds.
			cgEventSetFlags(ev, uint64(e.stroke.Flags))
		} else {
			cgEventSetFlags(ev, 0)
		}
	}
	return made, nil
}

// pointerAt waits for a posted move to reach the pointer, which the
// window server applies a moment after the post returns, for at most
// pointerWait.
func pointerAt(want cgPoint) error {
	deadline := time.Now().Add(pointerWait)
	for {
		p, ok := cursor()
		if ok && math.Abs(p.X-want.X) <= 1 && math.Abs(p.Y-want.Y) <= 1 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the pointer stopped at (%.0f, %.0f), not (%.0f, %.0f)", p.X, p.Y, want.X, want.Y)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// pointerWait bounds pointerAt.
const pointerWait = 300 * time.Millisecond

// cursor is where the pointer is now.
func cursor() (cgPoint, bool) {
	ev := cgEventCreate(0)
	if ev == 0 {
		return cgPoint{}, false
	}
	defer release(ev)
	return cgEventGetLocation(ev), true
}

// chunk is one group of events and what is checked before it.
type chunk struct {
	evs []macEvent
	// at is where the pointer is moved first, and where the window under
	// it is checked.
	at *cgPoint
	// path is a point a drag's step moves the pointer to, checked the
	// same way.
	path *cgPoint
	// keys: keyboard input, which goes where the keyboard focus is.
	keys bool
	// letGo is posted when the action stops after this chunk: a button a
	// drag holds down.
	letGo []macEvent
	// stay leaves the pointer where the chunk put it, for a move whose
	// point is to hover there.
	stay bool
}

func (t *target) Type(ctx context.Context, k Keys, front bool) (Change, error) {
	combo := strings.TrimSpace(k.Combo)
	if (k.Text == "") == (combo == "") {
		return Change{}, fmt.Errorf("give either text or keys, not both and not neither")
	}
	if combo != "" {
		kc, err := ParseKeys(combo)
		if err != nil {
			return Change{}, err
		}
		if why := KeyRefusalMac(kc, t.browser); why != "" {
			return Change{}, fmt.Errorf("%w: %s: %s", ErrRefused, combo, why)
		}
		var code uint16
		if MacKeyIsChar(kc) {
			k, err := keyCodeFor(kc.Key)
			if err != nil {
				return Change{}, err
			}
			code = k.code
			// What is pressed is judged by every name it goes by, with
			// Shift when the character needs it: the character asked for,
			// the key's own characters without and with Shift, and its
			// place on a US keyboard, which system shortcuts are bound to.
			// On a US layout "#" is Shift+3; on a French one "3" is
			// Shift and the key of the US 3.
			kc.Shift = kc.Shift || k.shift
			for _, name := range []string{kc.Key, k.plain, k.shifted, macANSINames[k.code]} {
				if name == "" {
					continue
				}
				pressed := kc
				pressed.Key = name
				if why := KeyRefusalMac(pressed, t.browser); why != "" {
					return Change{}, fmt.Errorf("%w: %s: %s", ErrRefused, combo, why)
				}
			}
		}
		strokes, err := MacComboStrokes(kc, code)
		if err != nil {
			return Change{}, err
		}
		return t.inject(ctx, front, func(Frame) ([]chunk, error) {
			return []chunk{{evs: keyEvents(strokes), keys: true}}, nil
		})
	}
	return t.inject(ctx, front, func(Frame) ([]chunk, error) {
		chunks, err := MacTextChunks(k.Text, t.shiftEnter)
		if err != nil {
			return nil, err
		}
		if len(chunks) == 0 {
			return nil, fmt.Errorf("no text")
		}
		out := make([]chunk, len(chunks))
		for i, c := range chunks {
			out[i] = chunk{evs: keyEvents(c), keys: true}
		}
		return out, nil
	})
}

func keyEvents(strokes []MacStroke) []macEvent {
	out := make([]macEvent, len(strokes))
	for i, s := range strokes {
		out[i] = macEvent{stroke: s}
	}
	return out
}

// UCKeyTranslate's arguments.
const (
	ucKeyActionDown      uint16 = 0
	ucShiftState         uint32 = 0x02 // (shiftKey >> 8) & 0xFF
	ucNoDeadKeys         uint32 = 1
	maxCharacterKeyCodes        = 128
)

// keyFound is the key that types a character.
type keyFound struct {
	code uint16
	// shift: the character needs Shift.
	shift bool
	// plain and shifted are what the key types without and with Shift,
	// lower case; "" for none.
	plain, shifted string
}

// keyCodeFor is the key that types key's character in the person's
// keyboard layout (its ASCII-capable one, the layout macOS reads
// shortcuts in).
func keyCodeFor(key string) (keyFound, error) {
	if key == "plus" {
		key = "+"
	}
	want := utf16.Encode([]rune(key))
	if len(want) != 1 {
		return keyFound{}, fmt.Errorf("no key types %q", key)
	}
	src := tisCopyASCIICapableLayout()
	if src == 0 {
		return keyFound{}, fmt.Errorf("the keyboard layout could not be read")
	}
	defer release(src)
	data := tisGetInputSourceProperty(src, tisPropertyUnicodeKeyLayoutData)
	if data == 0 {
		return keyFound{}, fmt.Errorf("the keyboard layout could not be read")
	}
	layout := cfDataGetBytePtr(data)
	kbd := uint32(lmGetKbdType())
	char := func(c uint16, mods uint32) (uint16, bool) {
		var dead uint32
		var n uint64
		var out [4]uint16
		if ucKeyTranslate(layout, c, ucKeyActionDown, mods, kbd, ucNoDeadKeys, &dead, 4, &n, &out[0]) != 0 || n != 1 {
			return 0, false
		}
		return out[0], true
	}
	name := func(c uint16, mods uint32) string {
		if u, ok := char(c, mods); ok {
			return strings.ToLower(string(utf16.Decode([]uint16{u})))
		}
		return ""
	}
	for _, mods := range []uint32{0, ucShiftState} {
		for c := uint16(0); c < maxCharacterKeyCodes; c++ {
			if _, named := macCodeNames[c]; named {
				continue
			}
			got, ok := char(c, mods)
			if !ok || (got != want[0] && !(mods == 0 && 'A' <= got && got <= 'Z' && got+32 == want[0])) {
				continue
			}
			return keyFound{code: c, shift: mods != 0, plain: name(c, 0), shifted: name(c, ucShiftState)}, nil
		}
	}
	return keyFound{}, fmt.Errorf("no key types %q in the keyboard layout", key)
}

// macANSINames are the character keys by their place on a US (ANSI)
// keyboard (HIToolbox Events.h, kVK_ANSI_*).
var macANSINames = map[uint16]string{
	0x00: "a", 0x01: "s", 0x02: "d", 0x03: "f", 0x04: "h", 0x05: "g", 0x06: "z", 0x07: "x",
	0x08: "c", 0x09: "v", 0x0B: "b", 0x0C: "q", 0x0D: "w", 0x0E: "e", 0x0F: "r", 0x10: "y",
	0x11: "t", 0x12: "1", 0x13: "2", 0x14: "3", 0x15: "4", 0x16: "6", 0x17: "5", 0x18: "=",
	0x19: "9", 0x1A: "7", 0x1B: "-", 0x1C: "8", 0x1D: "0", 0x1E: "]", 0x1F: "o", 0x20: "u",
	0x21: "[", 0x22: "i", 0x23: "p", 0x25: "l", 0x26: "j", 0x27: "'", 0x28: "k", 0x29: ";",
	0x2A: "\\", 0x2B: ",", 0x2C: "/", 0x2D: "n", 0x2E: "m", 0x2F: ".", 0x32: "`",
}

// macCodeNames are the key codes of named keys, which a character is
// never looked up on.
var macCodeNames = func() map[uint16]string {
	m := map[uint16]string{}
	for n, c := range macNamedKeys {
		m[c] = n
	}
	for _, c := range []uint16{macKeyCommand, macKeyShift, macKeyOption, macKeyControl, 0x3C, 0x3D, 0x3E, 0x36, 0x3F} {
		m[c] = "modifier"
	}
	return m
}()

func (t *target) Pointer(ctx context.Context, p Pointer, front bool) (Change, error) {
	kind := strings.ToLower(strings.TrimSpace(p.Kind))
	btn, ok := macButtons[strings.ToLower(strings.TrimSpace(p.Button))]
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
			dx = 1
		case "right":
			dx = -1
		default:
			return Change{}, fmt.Errorf("scroll up, down, left or right, not %q", p.Direction)
		}
	}
	return t.inject(ctx, front, func(f Frame) ([]chunk, error) {
		at, err := t.pointAt(f, p.Element, p.X, p.Y)
		if err != nil {
			return nil, err
		}
		move := macEvent{mouse: true, typ: evMoved, at: at}
		switch kind {
		case "click", "double":
			evs := []macEvent{move,
				{mouse: true, typ: btn.down, button: btn.num, at: at, clicks: 1},
				{mouse: true, typ: btn.up, button: btn.num, at: at, clicks: 1}}
			if kind == "double" {
				evs = append(evs,
					macEvent{mouse: true, typ: btn.down, button: btn.num, at: at, clicks: 2},
					macEvent{mouse: true, typ: btn.up, button: btn.num, at: at, clicks: 2})
			}
			return []chunk{{at: &at, evs: evs}}, nil
		case "move":
			return []chunk{{at: &at, evs: []macEvent{move}, stay: true}}, nil
		case "scroll":
			evs := []macEvent{move}
			for range amount {
				// Three lines a notch, as a wheel notch scrolls on
				// Windows.
				evs = append(evs, macEvent{scroll: true, at: at, dy: dy * 3, dx: dx * 3})
			}
			return []chunk{{at: &at, evs: evs}}, nil
		case "drag":
			if err := t.coordsCurrent(f); err != nil {
				return nil, err
			}
			tx, ty, err := f.ToScreen(p.ToX, p.ToY)
			if err != nil {
				return nil, fmt.Errorf("the drag's end (%d, %d): %w", p.ToX, p.ToY, err)
			}
			to := cgPoint{X: float64(tx), Y: float64(ty)}
			up := []macEvent{{mouse: true, typ: btn.up, button: btn.num, at: to, clicks: 1}}
			// A held button is released where the pointer is: at the
			// start until the first step moved it.
			startUp := []macEvent{{mouse: true, typ: btn.up, button: btn.num, at: at, clicks: 1}}
			chunks := []chunk{{at: &at, evs: []macEvent{move, {mouse: true, typ: btn.down, button: btn.num, at: at, clicks: 1}}, letGo: startUp}}
			const steps = 10
			for i := 1; i <= steps; i++ {
				step := cgPoint{X: at.X + (to.X-at.X)*float64(i)/steps, Y: at.Y + (to.Y-at.Y)*float64(i)/steps}
				stepUp := []macEvent{{mouse: true, typ: btn.up, button: btn.num, at: step, clicks: 1}}
				chunks = append(chunks, chunk{path: &step, evs: []macEvent{{mouse: true, typ: btn.dragged, button: btn.num, at: step}}, letGo: stepUp})
			}
			chunks = append(chunks, chunk{path: &to, evs: up})
			return chunks, nil
		}
		return nil, fmt.Errorf("unknown pointer action %q", kind)
	})
}

// coordsCurrent refuses picture coordinates that no longer mean the
// place the model saw: none were given yet, or the window's size (or the
// picture's factor) changed since.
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
func (t *target) pointAt(f Frame, element string, x, y int) (cgPoint, error) {
	if strings.TrimSpace(element) == "" {
		if err := t.coordsCurrent(f); err != nil {
			return cgPoint{}, err
		}
		sx, sy, err := f.ToScreen(x, y)
		if err != nil {
			pw, ph := f.PictureSize()
			return cgPoint{}, fmt.Errorf("(%d, %d): %w, which is %dx%d", x, y, err, pw, ph)
		}
		return cgPoint{X: float64(sx), Y: float64(sy)}, nil
	}
	el, _, err := t.resolve(element)
	if err != nil {
		return cgPoint{}, err
	}
	defer release(el)
	r, code := axFrame(el)
	if code != axSuccess {
		t.ok(code)
		return cgPoint{}, axErr(t.exe, element, code)
	}
	if r.Size.W <= 0 || r.Size.H <= 0 {
		return cgPoint{}, fmt.Errorf("%s has no place on the screen; scroll it into view and read again", element)
	}
	cx, cy := math.Floor(r.Origin.X+r.Size.W/2), math.Floor(r.Origin.Y+r.Size.H/2)
	if !f.Contains(int(cx), int(cy)) {
		return cgPoint{}, fmt.Errorf("%s is outside the window's visible part; scroll it into view and read again", element)
	}
	return cgPoint{X: cx, Y: cy}, nil
}

// lockInput takes the daemon-wide input lock, waiting for another app's
// action to end.
func (t *target) lockInput() (func(), error) {
	deadline := time.Now().Add(inputLockWait)
	for {
		select {
		case t.b.inputLock <- struct{}{}:
			return func() { <-t.b.inputLock }, nil
		case <-time.After(200 * time.Millisecond):
		}
		if err := t.stopped(); err != nil {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("%w: another app's action is still running", ErrBusy)
		}
	}
}

// inject runs an input action: the plan, the front taken if allowed and
// needed, each chunk checked and posted, and the change reported.
func (t *target) inject(ctx context.Context, front bool, plan func(f Frame) ([]chunk, error)) (Change, error) {
	return callTarget(t, ctx, func() (Change, error) {
		if t.b.src == 0 {
			return Change{}, fmt.Errorf("%w: macOS gave localcode no event source", ErrUnavailable)
		}
		if err := t.personWorking(); err != nil {
			return Change{}, err
		}
		if f, err := t.measure(); err != nil {
			return Change{}, err
		} else if f.minimized {
			return Change{}, fmt.Errorf("%w: %s is minimized; input needs it on the screen, and it is never restored for the model", ErrRefused, t.exe)
		}
		if err := t.checkURL(); err != nil {
			return Change{}, err
		}
		chunks, err := plan(t.frame())
		if err != nil {
			return Change{}, err
		}
		before := t.fingerprint()
		unlock, err := t.lockInput()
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
		if err := t.stopped(); err != nil {
			return Change{}, err
		}
		if err := t.personWorking(); err != nil {
			return Change{}, err
		}
		// The person's input is counted from here: any of it stops the
		// action.
		base := inputCount()
		prev, took, err := t.ensureFront(front, base, FrontQuietOf(ctx))
		if err != nil {
			return Change{}, err
		}
		defer prev.close()
		home, haveHome := cursor()
		pointer := false
		sent := 0
		// began is when the last chunk that went out began.
		var began time.Time
		// held is a drag's button release, made before the press is
		// posted so a stop can always let go; heldAt is where the pointer
		// holds the button now.
		var held uintptr
		var heldAt cgPoint
		holding := false
		defer func() { release(held) }()
		runErr := func() (err error) {
			defer func() {
				// A panic between a drag's press and its release must
				// not leave the button down either.
				if r := recover(); r != nil {
					err = fmt.Errorf("apps: input stopped: %v", r)
				}
			}()
			for i, c := range chunks {
				if err := t.beforeChunk(c, base, i == 0); err != nil {
					return err
				}
				evs := c.evs
				if c.at != nil {
					pointer = pointer || !c.stay
					// The move goes first, alone, and the pointer is
					// checked to be there before anything is pressed.
					if err := t.b.post(evs[:1]); err != nil {
						return err
					}
					if err := pointerAt(*c.at); err != nil {
						return err
					}
					evs = evs[1:]
					if err := t.beforeChunk(c, base, false); err != nil {
						return err
					}
				}
				if c.path != nil {
					pointer = true
				}
				if err := t.stopped(); err != nil {
					return err
				}
				if len(c.letGo) > 0 && held == 0 {
					made, err := t.b.make(c.letGo[:1])
					if err != nil {
						return err
					}
					held = made[0]
				}
				postAt := time.Now()
				if err := t.b.post(evs); err != nil {
					return err
				}
				sent++
				began = postAt
				holding = len(c.letGo) > 0
				if holding {
					heldAt = c.letGo[0].at
				}
				time.Sleep(chunkPause)
				// A page that moved mid-typing stops the rest of the text.
				// The check reads the window, so it runs without the lock.
				if t.browser && c.keys && i < len(chunks)-1 {
					unlockOnce()
					if err := t.checkURL(); err != nil {
						return err
					}
					if unlock, err = t.lockInput(); err != nil {
						return err
					}
					locked = true
				}
			}
			return nil
		}()
		if holding {
			// Never leave a button held down. It is let go where the
			// drag is, or back at its start, whichever is still the
			// window's: letting go is a drop, and a drop over another
			// window lands there. Where neither is, still where it is.
			// The checks run to their end though the action was stopped.
			at := func() cgPoint {
				t.letting = true
				defer func() { t.letting = false }()
				if why, err := t.over(heldAt); (err != nil || why != "") && chunks[0].at != nil {
					if why, err := t.over(*chunks[0].at); err == nil && why == "" {
						return *chunks[0].at
					}
				}
				return heldAt
			}()
			cgEventSetLocation(held, at)
			t.b.postMade([]uintptr{held})
		}
		if sent > 0 {
			t.b.noteActed(t, began)
		}
		quiet := inputCount() == base
		if pointer && haveHome && quiet {
			// Put the pointer back where the person left it, without
			// moving over anything on the way.
			cgWarpMouseCursorPosition(home)
		}
		if took && quiet {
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
			if sent > 0 {
				return Change{}, fmt.Errorf("after %d of %d steps: %w", sent, len(chunks), runErr)
			}
			return Change{}, runErr
		}
		ch := t.changeSince(before)
		return ch, t.checkURLAfter()
	})
}

// beforeChunk is everything checked before one chunk is posted.
func (t *target) beforeChunk(c chunk, base uint64, first bool) error {
	if err := t.stopped(); err != nil {
		return fmt.Errorf("stopped: %w", err)
	}
	if inputCount() != base {
		return fmt.Errorf("%w: stopped: you used the keyboard or mouse", ErrBusy)
	}
	if h := t.b.host(); h.Locked || h.NoConsole {
		return fmt.Errorf("%w: the screen is locked, or this session is not the one on the screen", ErrUnavailable)
	}
	if isSecureEventInputEnabled() != 0 {
		return fmt.Errorf("%w: secure keyboard entry is on (a password field has the keyboard, or an app turned it on); the model's input waits until it is off", ErrBusy)
	}
	w, ok := cgWindowByID(t.wid)
	if !ok || w.pid != t.pid {
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	if p, ok := procInfo(t.pid); !ok || p.created != t.created {
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	if !w.onscreen {
		return fmt.Errorf("%w: %s is no longer on the screen (minimized, hidden, or on another Space)", ErrBusy, t.exe)
	}
	v, code := copyAttr(t.win, attrRole)
	release(v)
	switch code {
	case axErrCannotComplete:
		return fmt.Errorf("%w: %s is not responding", ErrNotResponding, t.exe)
	case axErrInvalidUIElement:
		return fmt.Errorf("%w: the window closed", ErrGone)
	}
	if !t.keyWindow() {
		t.b.logf("apps: %s: input stopped: it is not in front", t.exe)
		return fmt.Errorf("%w: %s", ErrBusy, notInFrontReason(t.exe))
	}
	if c.keys {
		// Keys go to the focused element, which can be outside the
		// window while the window is the app's focused one: the menu bar
		// with the keyboard, another window's field.
		el, code := attrElement(t.app, attrFocusedElement)
		switch code {
		case axSuccess:
			in, err := t.inWindow(el)
			release(el)
			if err != nil {
				return err
			}
			if !in {
				t.b.logf("apps: %s: input stopped: the keyboard focus is outside the window", t.exe)
				return fmt.Errorf("%w: %s", ErrBusy, focusElsewhereReason())
			}
		case axErrNoValue, axErrAttributeUnsupported, axErrNotImplemented:
			// Nothing has the focus but the window.
		case axErrCannotComplete:
			t.ok(code)
			return fmt.Errorf("%w: %s is not responding", ErrNotResponding, t.exe)
		default:
			return axErr(t.exe, "the keyboard focus", code)
		}
	}
	for _, p := range []*cgPoint{c.at, c.path} {
		if p == nil {
			continue
		}
		over, err := t.over(*p)
		if err != nil {
			return err
		}
		if over != "" {
			t.b.logf("apps: %s: input stopped: %s is over it at (%.0f, %.0f)", t.exe, over, p.X, p.Y)
			return fmt.Errorf("%w: %s", ErrBusy, coveredReason(t.exe, int32(p.X), int32(p.Y)))
		}
	}
	if first && heldDown() {
		// Checked before the first chunk only: after it, the person
		// pressing anything is input, which stops the action above.
		return fmt.Errorf("%w: a mouse button or a key is held down", ErrBusy)
	}
	return t.stopped()
}

// over is what a click at p reaches instead of the connected window,
// described for the log, or "" when it reaches the window: an element of
// it, of a sheet or popover on it, or of a menu it opened. macOS answers
// which element is at p from the window server's hit test, which passes
// through the transparent parts of a window (the Dock's spans the whole
// screen) as a click does. A point macOS cannot answer for is refused.
func (t *target) over(p cgPoint) (string, error) {
	sys := axCreateSystemWide()
	defer release(sys)
	var el uintptr
	code := axCopyElementAtPosition(sys, float32(p.X), float32(p.Y), &el)
	if code == axErrCannotComplete {
		t.ok(code)
		return "", fmt.Errorf("%w: the app at (%.0f, %.0f) is not responding", ErrNotResponding, p.X, p.Y)
	}
	if code != axSuccess || el == 0 {
		return fmt.Sprintf("an element macOS could not name (Accessibility error %d)", code), nil
	}
	defer release(el)
	in, err := t.inWindow(el)
	switch {
	case err != nil:
		return "", err
	case in:
		return "", nil
	}
	pid, _ := elementPID(el)
	role := attrString(el, attrRole)
	if pr, ok := procInfo(pid); ok && pr.path != "" {
		return fmt.Sprintf("%s (process %d, %s)", pr.path[strings.LastIndex(pr.path, "/")+1:], pid, role), nil
	}
	return fmt.Sprintf("process %d (%s)", pid, role), nil
}

// frontBefore is what had the keyboard before the model took it: the
// app, and the window of the connected app when that app was in front
// with another of its windows (held until close).
type frontBefore struct {
	pid int32
	win uintptr
}

func (p *frontBefore) close() {
	release(p.win)
	p.win = 0
}

// ensureFront has the app's window in front with the keyboard for input.
// When it is not, it brings it forward, only when the caller allowed it,
// nothing is held down, and the person has left the keyboard and mouse
// alone for quiet (frontQuiet, or longer: WithFrontQuiet), and checks it
// came; when it did not come, what
// had the keyboard gets it back. prev is what had the keyboard; the
// caller closes it.
func (t *target) ensureFront(front bool, base uint64, quiet time.Duration) (prev frontBefore, took bool, err error) {
	if t.keyWindow() {
		return prev, false, nil
	}
	if !front {
		return prev, false, fmt.Errorf("%w: bring %s to the front", ErrBusy, t.exe)
	}
	if heldDown() {
		return prev, false, fmt.Errorf("%w: a mouse button or a key is held down", ErrBusy)
	}
	if since := time.Since(t.b.watch.lastAny()); since < quiet {
		return prev, false, fmt.Errorf("%w: bring %s to the front, or wait: you used the keyboard or mouse a moment ago", ErrBusy, t.exe)
	}
	app, pid := focusedApp()
	release(app)
	prev.pid = pid
	if pid == t.pid {
		if w, code := attrElement(t.app, attrFocusedWindow); code == axSuccess {
			if cfEqual(w, t.win) == 0 {
				prev.win = w
			} else {
				release(w)
			}
		}
	}
	axSetAttributeValue(t.app, attrFrontmost.get(), cfBooleanTrue)
	axPerformAction(t.win, actionRaise.get())
	axSetAttributeValue(t.win, attrMain.get(), cfBooleanTrue)
	deadline := time.Now().Add(time.Second)
	for !t.keyWindow() {
		if inputCount() != base {
			// Where the person's input put the keyboard, it stays.
			prev.close()
			return prev, false, fmt.Errorf("%w: stopped: you used the keyboard or mouse", ErrBusy)
		}
		if time.Now().After(deadline) {
			// The front is given back only while it is still this app's:
			// an app or prompt macOS put in front since stays there.
			app, pid := focusedApp()
			release(app)
			if pid == t.pid {
				t.giveBack(prev)
			}
			prev.close()
			return prev, false, fmt.Errorf("%w: macOS did not bring %s to the front; bring it to the front", ErrBusy, t.exe)
		}
		time.Sleep(50 * time.Millisecond)
	}
	// macOS answers the app as frontmost before the window server has
	// stacked its window over the one that was in front: a click's cover
	// check in between meets that window. Wait for the stacking; past the
	// wait the cover check decides, as it does for any window over this.
	for deadline = time.Now().Add(time.Second); !t.onTop() && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	return prev, true, nil
}

// restoreFront gives the keyboard back to what had it before the model
// took it, when the connected window still has it.
func (t *target) restoreFront(prev frontBefore) {
	if t.keyWindow() {
		t.giveBack(prev)
	}
}

// giveBack hands the keyboard to prev: another app, or another window of
// the connected app.
func (t *target) giveBack(prev frontBefore) {
	switch {
	case prev.pid == t.pid && prev.win != 0:
		axPerformAction(prev.win, actionRaise.get())
		axSetAttributeValue(prev.win, attrMain.get(), cfBooleanTrue)
	case prev.pid > 0 && prev.pid != t.pid:
		app := axCreateApplication(prev.pid)
		defer release(app)
		axSetAttributeValue(app, attrFrontmost.get(), cfBooleanTrue)
	}
}

// onTop reports whether the window server has no other app's window in
// front of the window and overlapping it.
func (t *target) onTop() bool {
	ws := cgWindows(cgListOnScreenOnly|cgListExcludeDesktopElements, 0)
	var mine cgRect
	found := false
	for _, w := range ws {
		if w.wid == t.wid {
			mine, found = w.bounds, true
			break
		}
	}
	if !found {
		return false
	}
	for _, w := range ws {
		switch {
		case w.wid == t.wid:
			return true
		case w.layer == 0 && w.pid != t.pid && w.alpha > 0 && overlaps(w.bounds, mine):
			return false
		}
	}
	return false
}

func overlaps(a, b cgRect) bool {
	return a.Origin.X < b.Origin.X+b.Size.W && b.Origin.X < a.Origin.X+a.Size.W &&
		a.Origin.Y < b.Origin.Y+b.Size.H && b.Origin.Y < a.Origin.Y+a.Size.H
}
