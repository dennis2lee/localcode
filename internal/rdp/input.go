package rdp

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Input reaches the remote session as window messages posted to the
// control's input window, the one Windows' client reads the person's
// keyboard and mouse from. Measured on Windows Server 2025 against the
// runner's own RDP server (diag/rdp-probe): a posted click lands at its
// point whether or not the control has the focus, a key arrives by its
// scan code, and text that is on no key arrives as a VK_PACKET key whose
// lParam carries the UTF-16 unit in its high word. WM_CHAR, WM_IME_CHAR
// and WM_UNICHAR reach nothing.
//
// This file turns Events into those messages, so all of it can be tested
// off Windows; native_windows.go only posts them.

// Message is one window message for the input window.
type Message struct {
	Msg    uint32
	WParam uintptr
	LParam uintptr
	// Screen says the point in LParam is in the view's pixels and must be
	// moved to screen coordinates before it is posted, as the wheel's is.
	Screen bool
}

// Window messages.
const (
	wmKeyDown     = 0x0100
	wmKeyUp       = 0x0101
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmMButtonDown = 0x0207
	wmMButtonUp   = 0x0208
	wmMouseWheel  = 0x020A
	wmMouseHWheel = 0x020E

	mkLButton = 0x0001
	mkRButton = 0x0002
	mkMButton = 0x0010

	wheelDelta = 120
	vkPacket   = 0xE7
)

// MakePoint is a point as a mouse message's lParam.
func MakePoint(x, y int) uintptr {
	return uintptr(uint32(uint16(int16(y)))<<16 | uint32(uint16(int16(x))))
}

type button struct {
	down, up uint32
	mk       uintptr
}

var buttons = map[string]button{
	"":       {wmLButtonDown, wmLButtonUp, mkLButton},
	"left":   {wmLButtonDown, wmLButtonUp, mkLButton},
	"right":  {wmRButtonDown, wmRButtonUp, mkRButton},
	"middle": {wmMButtonDown, wmMButtonUp, mkMButton},
}

// Messages is the messages one event becomes, checked against a view of
// width by height pixels.
func Messages(e Event, width, height int) ([]Message, error) {
	point := func(x, y int) error {
		if x < 0 || y < 0 || x >= width || y >= height {
			return fmt.Errorf("%w: the point (%d, %d) is outside the view, which is %dx%d", ErrBadInput, x, y, width, height)
		}
		return nil
	}
	switch e.Kind {
	case "move":
		if err := point(e.X, e.Y); err != nil {
			return nil, err
		}
		return []Message{{Msg: wmMouseMove, LParam: MakePoint(e.X, e.Y)}}, nil
	case "drag":
		return Drag(e.X, e.Y, e.ToX, e.ToY, e.Button, width, height)
	case "click":
		b, ok := buttons[e.Button]
		if !ok {
			return nil, fmt.Errorf("%w: button is left, right or middle, not %q", ErrBadInput, e.Button)
		}
		if err := point(e.X, e.Y); err != nil {
			return nil, err
		}
		at := MakePoint(e.X, e.Y)
		move := Message{Msg: wmMouseMove, LParam: at}
		down := Message{Msg: b.down, WParam: b.mk, LParam: at}
		up := Message{Msg: b.up, LParam: at}
		out := []Message{move, down, up}
		if e.Count == 2 {
			// Two presses, not the double-click message: the control's
			// input window drops WM_LBUTTONDBLCLK (measured), and the
			// remote session makes a double click of two presses close
			// together, as it would of a person's.
			out = append(out, down, up)
		} else if e.Count > 2 || e.Count < 0 {
			return nil, fmt.Errorf("%w: count is 1 or 2", ErrBadInput)
		}
		return out, nil
	case "wheel":
		if err := point(e.X, e.Y); err != nil {
			return nil, err
		}
		if e.Delta == 0 || e.Delta > 20 || e.Delta < -20 {
			return nil, fmt.Errorf("%w: the wheel turns 1 to 20 notches either way", ErrBadInput)
		}
		msg := uint32(wmMouseWheel)
		delta := e.Delta
		if e.Horizontal {
			msg = wmMouseHWheel
		}
		var out []Message
		out = append(out, Message{Msg: wmMouseMove, LParam: MakePoint(e.X, e.Y)})
		// One message per notch, as a wheel sends them.
		step := wheelDelta
		if delta < 0 {
			step, delta = -wheelDelta, -delta
		}
		for i := 0; i < delta; i++ {
			out = append(out, Message{Msg: msg, WParam: uintptr(uint32(uint16(int16(step))) << 16), LParam: MakePoint(e.X, e.Y), Screen: true})
		}
		return out, nil
	case "keys":
		strokes, err := KeyStrokes(e.Keys)
		if err != nil {
			return nil, err
		}
		return strokeMessages(strokes), nil
	case "text":
		if e.Text == "" {
			return nil, fmt.Errorf("%w: no text", ErrBadInput)
		}
		return strokeMessages(TextStrokes(e.Text)), nil
	}
	return nil, fmt.Errorf("%w: unknown input %q", ErrBadInput, e.Kind)
}

// Drag is a press at one point, the mouse moved in steps to another, and
// the release there.
func Drag(x, y, toX, toY int, buttonName string, width, height int) ([]Message, error) {
	b, ok := buttons[buttonName]
	if !ok {
		return nil, fmt.Errorf("%w: button is left, right or middle, not %q", ErrBadInput, buttonName)
	}
	for _, p := range [][2]int{{x, y}, {toX, toY}} {
		if p[0] < 0 || p[1] < 0 || p[0] >= width || p[1] >= height {
			return nil, fmt.Errorf("%w: the point (%d, %d) is outside the view, which is %dx%d", ErrBadInput, p[0], p[1], width, height)
		}
	}
	out := []Message{
		{Msg: wmMouseMove, LParam: MakePoint(x, y)},
		{Msg: b.down, WParam: b.mk, LParam: MakePoint(x, y)},
	}
	const steps = 10
	for i := 1; i <= steps; i++ {
		px := x + (toX-x)*i/steps
		py := y + (toY-y)*i/steps
		out = append(out, Message{Msg: wmMouseMove, WParam: b.mk, LParam: MakePoint(px, py)})
	}
	return append(out, Message{Msg: b.up, LParam: MakePoint(toX, toY)}), nil
}

// Stroke is one key going down or up.
type Stroke struct {
	VK       uint16
	Scan     uint16
	Extended bool
	Up       bool
	// Unit is a UTF-16 unit of text, sent as VK_PACKET; VK and Scan are
	// then unused.
	Unit uint16
}

func strokeMessages(strokes []Stroke) []Message {
	out := make([]Message, 0, len(strokes))
	for _, s := range strokes {
		msg := uint32(wmKeyDown)
		if s.Up {
			msg = wmKeyUp
		}
		if s.Unit != 0 {
			// The unit fills the high word, so the bits that name a
			// key's previous state and transition are the character's
			// own; the message says which way the key went.
			out = append(out, Message{Msg: msg, WParam: vkPacket, LParam: 1 | uintptr(s.Unit)<<16})
			continue
		}
		lp := uintptr(1) | uintptr(s.Scan)<<16
		if s.Extended {
			lp |= 1 << 24
		}
		if s.Up {
			lp |= 1<<30 | 1<<31
		}
		out = append(out, Message{Msg: msg, WParam: uintptr(s.VK), LParam: lp})
	}
	return out
}

type key struct {
	vk, scan uint16
	ext      bool
}

func (k key) strokes(up bool) Stroke { return Stroke{VK: k.vk, Scan: k.scan, Extended: k.ext, Up: up} }

var (
	keyCtrl  = key{0x11, 0x1D, false}
	keyShift = key{0x10, 0x2A, false}
	keyAlt   = key{0x12, 0x38, false}
	keyWin   = key{0x5B, 0x5B, true}
	keyEnter = key{0x0D, 0x1C, false}
	keyTab   = key{0x09, 0x0F, false}
)

var namedKeys = map[string]key{
	"enter": keyEnter, "return": keyEnter,
	"tab": keyTab, "escape": {0x1B, 0x01, false}, "esc": {0x1B, 0x01, false},
	"backspace": {0x08, 0x0E, false}, "delete": {0x2E, 0x53, true}, "del": {0x2E, 0x53, true},
	"insert": {0x2D, 0x52, true}, "ins": {0x2D, 0x52, true},
	"space": {0x20, 0x39, false},
	"up":    {0x26, 0x48, true}, "arrowup": {0x26, 0x48, true},
	"down": {0x28, 0x50, true}, "arrowdown": {0x28, 0x50, true},
	"left": {0x25, 0x4B, true}, "arrowleft": {0x25, 0x4B, true},
	"right": {0x27, 0x4D, true}, "arrowright": {0x27, 0x4D, true},
	"home": {0x24, 0x47, true}, "end": {0x23, 0x4F, true},
	"pageup": {0x21, 0x49, true}, "pgup": {0x21, 0x49, true},
	"pagedown": {0x22, 0x51, true}, "pgdn": {0x22, 0x51, true},
	"capslock": {0x14, 0x3A, false},
	"menu":     {0x5D, 0x5D, true}, "apps": {0x5D, 0x5D, true},
	"win": keyWin, "windows": keyWin,
	"plus": {0xBB, 0x0D, false}, "minus": {0xBD, 0x0C, false},
	"ctrl": keyCtrl, "control": keyCtrl, "shift": keyShift, "alt": keyAlt,
}

var letterScan = [26]uint16{0x1E, 0x30, 0x2E, 0x20, 0x12, 0x21, 0x22, 0x23, 0x17, 0x24, 0x25, 0x26, 0x32, 0x31, 0x18, 0x19, 0x10, 0x13, 0x1F, 0x14, 0x16, 0x2F, 0x11, 0x2D, 0x15, 0x2C}

var digitScan = [10]uint16{0x0B, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0A}

// punctuationKeys is where the keys that are neither letters nor digits
// are on a US keyboard, and whether the character needs Shift there.
var punctuationKeys = map[rune]struct {
	k     key
	shift bool
}{
	'-': {key{0xBD, 0x0C, false}, false}, '_': {key{0xBD, 0x0C, false}, true},
	'=': {key{0xBB, 0x0D, false}, false}, '+': {key{0xBB, 0x0D, false}, true},
	'[': {key{0xDB, 0x1A, false}, false}, '{': {key{0xDB, 0x1A, false}, true},
	']': {key{0xDD, 0x1B, false}, false}, '}': {key{0xDD, 0x1B, false}, true},
	'\\': {key{0xDC, 0x2B, false}, false}, '|': {key{0xDC, 0x2B, false}, true},
	';': {key{0xBA, 0x27, false}, false}, ':': {key{0xBA, 0x27, false}, true},
	'\'': {key{0xDE, 0x28, false}, false}, '"': {key{0xDE, 0x28, false}, true},
	'`': {key{0xC0, 0x29, false}, false}, '~': {key{0xC0, 0x29, false}, true},
	',': {key{0xBC, 0x33, false}, false}, '<': {key{0xBC, 0x33, false}, true},
	'.': {key{0xBE, 0x34, false}, false}, '>': {key{0xBE, 0x34, false}, true},
	'/': {key{0xBF, 0x35, false}, false}, '?': {key{0xBF, 0x35, false}, true},
	'!': {key{0x31, 0x02, false}, true}, '@': {key{0x32, 0x03, false}, true},
	'#': {key{0x33, 0x04, false}, true}, '$': {key{0x34, 0x05, false}, true},
	'%': {key{0x35, 0x06, false}, true}, '^': {key{0x36, 0x07, false}, true},
	'&': {key{0x37, 0x08, false}, true}, '*': {key{0x38, 0x09, false}, true},
	'(': {key{0x39, 0x0A, false}, true}, ')': {key{0x30, 0x0B, false}, true},
}

// KeyStrokes reads a key combination such as "Enter", "ctrl+a",
// "shift+Tab", "alt+F4" or "win+r" into its strokes: the modifiers down
// in order, the key down and up, the modifiers up in reverse. The key is
// what follows the last "+", and the plus key itself when the
// combination ends in one: "ctrl++", which is also "ctrl+plus". Keys are
// sent by where they are on a US keyboard; the remote session reads them
// in its own keyboard layout.
func KeyStrokes(combo string) ([]Stroke, error) {
	combo = strings.TrimSpace(combo)
	if combo == "" {
		return nil, fmt.Errorf("%w: no keys", ErrBadInput)
	}
	last := combo
	var held []string
	switch i := strings.LastIndex(combo, "+"); {
	case combo == "+":
	case len(combo) > 2 && strings.HasSuffix(combo, "++"):
		last, held = "+", strings.Split(combo[:len(combo)-2], "+")
	case i >= 0:
		last, held = combo[i+1:], strings.Split(combo[:i], "+")
	}
	var mods []key
	addMod := func(k key) {
		for _, m := range mods {
			if m == k {
				return
			}
		}
		mods = append(mods, k)
	}
	for _, m := range held {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "ctrl", "control":
			addMod(keyCtrl)
		case "alt", "option":
			addMod(keyAlt)
		case "shift":
			addMod(keyShift)
		case "win", "windows", "cmd", "meta", "command", "super":
			addMod(keyWin)
		default:
			return nil, fmt.Errorf("%w: unknown modifier %q in %q", ErrBadInput, m, combo)
		}
	}
	k, shift, err := keyFor(strings.TrimSpace(last))
	if err != nil {
		return nil, fmt.Errorf("%w in %q", err, combo)
	}
	// With a modifier, "+" is the plus key as it is pressed: ctrl++ is
	// Ctrl and the =/+ key, as ctrl+plus is, not Ctrl+Shift. Alone it is
	// the character, which takes Shift.
	if last == "+" && len(held) > 0 {
		k, shift = namedKeys["plus"], false
	}
	if shift {
		addMod(keyShift)
	}
	var out []Stroke
	for _, m := range mods {
		out = append(out, m.strokes(false))
	}
	out = append(out, k.strokes(false), k.strokes(true))
	for i := len(mods) - 1; i >= 0; i-- {
		out = append(out, mods[i].strokes(true))
	}
	return out, nil
}

// keyFor is the key a name or a character is on, and whether it needs
// Shift.
func keyFor(name string) (key, bool, error) {
	if k, ok := namedKeys[strings.ToLower(name)]; ok {
		return k, false, nil
	}
	if len(name) >= 2 && (name[0] == 'f' || name[0] == 'F') {
		if n, err := strconv.Atoi(name[1:]); err == nil && n >= 1 && n <= 12 {
			scan := uint16(0x3B + n - 1)
			if n == 11 {
				scan = 0x57
			} else if n == 12 {
				scan = 0x58
			}
			return key{uint16(0x70 + n - 1), scan, false}, false, nil
		}
	}
	r := []rune(name)
	if len(r) == 1 {
		c := r[0]
		switch {
		case c >= 'a' && c <= 'z':
			return key{uint16('A' + c - 'a'), letterScan[c-'a'], false}, false, nil
		case c >= 'A' && c <= 'Z':
			return key{uint16(c), letterScan[c-'A'], false}, false, nil
		case c >= '0' && c <= '9':
			return key{uint16(c), digitScan[c-'0'], false}, false, nil
		case c == ' ':
			return namedKeys["space"], false, nil
		}
		if p, ok := punctuationKeys[c]; ok {
			return p.k, p.shift, nil
		}
	}
	return key{}, false, fmt.Errorf("%w: unknown key %q", ErrBadInput, name)
}

// TextStrokes is text as strokes. A line break is Enter and a tab is Tab,
// so a form field gets the key a person would press; every other
// character is sent as itself, whatever keyboard layout either side has.
// "\r\n" is one line break.
func TextStrokes(text string) []Stroke {
	var out []Stroke
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, r := range text {
		switch r {
		case 0:
			continue
		case '\n', '\r':
			out = append(out, keyEnter.strokes(false), keyEnter.strokes(true))
			continue
		case '\t':
			out = append(out, keyTab.strokes(false), keyTab.strokes(true))
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			out = append(out, Stroke{Unit: u}, Stroke{Unit: u, Up: true})
		}
	}
	return out
}
