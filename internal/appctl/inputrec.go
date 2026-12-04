package appctl

import (
	"unsafe"

	"localcode/internal/rdp"
)

// The records SendInput takes, built here so every platform tests what
// the Windows backend sends: the INPUT structure as 64-bit Windows lays
// it out, the keys and buttons in it, absolute pointer coordinates, and
// what lets go of whatever a chunk Windows took only part of left held
// down. input_windows.go sends them.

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

	// injectedMark is in every event's extra information, so a hook or a
	// log can tell localcode's input from anyone's.
	injectedMark = 0x4C434150 // "LCAP"
)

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

// key is the record's keyboard half of the union.
func (r *inputRec) key() *keybdInput { return (*keybdInput)(unsafe.Pointer(&r.u)) }

func keyRec(s rdp.Stroke) inputRec {
	in := inputRec{typ: inputKeyboard}
	k := in.key()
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

// absMoveRec moves the pointer to screen pixel x, y of a virtual screen
// at vx, vy of vw by vh pixels. Absolute coordinates go as 0 to 65535
// over the virtual screen, and Windows maps one back by multiplying and
// rounding down; rounding up here is what lands each on the pixel meant.
func absMoveRec(x, y, vx, vy, vw, vh int) inputRec {
	w, h := int64(vw), int64(vh)
	if w <= 0 || h <= 0 {
		w, h = 1, 1
	}
	nx := ((int64(x)-int64(vx))*65536 + w - 1) / w
	ny := ((int64(y)-int64(vy))*65536 + h - 1) / h
	in := mouseRec(mouseeventfMove|mouseeventfAbsolute|mouseeventfVirtualDesk, 0)
	in.u.dx, in.u.dy = int32(nx), int32(ny)
	return in
}

// buttonPairs are each mouse button's down and up flags.
var buttonPairs = [][2]uint32{
	{mouseeventfLeftDown, mouseeventfLeftUp},
	{mouseeventfRightDown, mouseeventfRightUp},
	{mouseeventfMiddleDown, mouseeventfMiddleUp},
}

// releaseFor is what lets go of every key and button the first n records
// of recs pressed and did not release: the ups of those, last pressed
// first. SendInput takes a chunk whole or only a prefix of it (a secure
// desktop coming up, input blocked midway), and a prefix can end between
// a key's down and its up; left like that, Ctrl or a button would stay
// down in the person's session.
func releaseFor(recs []inputRec, n int) []inputRec {
	if n > len(recs) {
		n = len(recs)
	}
	type held struct {
		key   bool
		vk    uint16
		scan  uint16
		flags uint32 // the down's flags, without KEYEVENTF_KEYUP
		up    uint32 // a button's up flag
	}
	var pressed []held
	lift := func(match func(held) bool) {
		for i := len(pressed) - 1; i >= 0; i-- {
			if match(pressed[i]) {
				pressed = append(pressed[:i], pressed[i+1:]...)
				return
			}
		}
	}
	for i := 0; i < n; i++ {
		r := recs[i]
		switch r.typ {
		case inputKeyboard:
			k := r.key()
			id := held{key: true, vk: k.vk, scan: k.scan, flags: k.flags &^ keyeventfKeyUp}
			if k.flags&keyeventfKeyUp != 0 {
				lift(func(h held) bool { return h.key && h.vk == id.vk && h.scan == id.scan && h.flags == id.flags })
			} else {
				pressed = append(pressed, id)
			}
		case inputMouse:
			for _, b := range buttonPairs {
				if r.u.flags&b[0] != 0 {
					pressed = append(pressed, held{up: b[1]})
				}
				if r.u.flags&b[1] != 0 {
					up := b[1]
					lift(func(h held) bool { return !h.key && h.up == up })
				}
			}
		}
	}
	out := make([]inputRec, 0, len(pressed))
	for i := len(pressed) - 1; i >= 0; i-- {
		h := pressed[i]
		if h.key {
			in := inputRec{typ: inputKeyboard}
			k := in.key()
			k.vk, k.scan, k.flags, k.extra = h.vk, h.scan, h.flags|keyeventfKeyUp, injectedMark
			out = append(out, in)
		} else {
			out = append(out, mouseRec(h.up, 0))
		}
	}
	return out
}
