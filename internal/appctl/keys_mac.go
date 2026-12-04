package appctl

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

// Keys as the macOS backend sends them, decided here so every platform
// tests it: which combinations are refused, which key codes a combination
// presses, and how text is cut into the events it is posted as
// (input_darwin.go).
//
// ParseKeys reads "cmd", "command" and "meta" as KeyCombo.Win, which on
// macOS is the Command key, and "option" as Alt.

// macTextUnits is the most UTF-16 units one posted key event carries:
// CGEventKeyboardSetUnicodeString takes at most 20.
const macTextUnits = 20

// KeyRefusalMac says why the model may never press k on macOS, or "" when
// it may. Command is the app's own modifier there, so most Command
// combinations are the app's shortcuts and go through. Refused:
//
//   - switching apps and windows: cmd+tab, cmd+` (with or without shift);
//   - Spotlight and the input sources: cmd or ctrl with space;
//   - Force Quit (cmd+option+esc), locking (ctrl+cmd+q), logging out
//     (cmd+shift+q), hiding every other app (cmd+option+h), the Dock
//     (cmd+option+d), VoiceOver (cmd+f5);
//   - Mission Control and the Spaces: ctrl with an arrow key;
//   - the keyboard focus keys ctrl+f1 to ctrl+f8 but f5 (the menu bar,
//     the Dock, other windows, the status menus, full keyboard access);
//   - screenshots of the whole screen: cmd+shift+3, 4, 5 and 6;
//   - pasting the person's clipboard: cmd+v with any other modifier;
//   - in a browser, the developer tools, where script runs in the page:
//     f12, cmd+option+i, j, c, k and e, and cmd+shift+c, i and j.
func KeyRefusalMac(k KeyCombo, browser bool) string {
	cmd, opt, ctrl, shift := k.Win, k.Alt, k.Ctrl, k.Shift
	switch {
	case cmd && k.Key == "tab":
		return "cmd+tab switches to another app"
	case cmd && k.Key == "`":
		return "cmd+` switches to another window"
	case (cmd || ctrl) && k.Key == "space":
		return "cmd+space and ctrl+space open Spotlight or switch the input source"
	case cmd && opt && k.Key == "esc":
		return "cmd+option+esc opens Force Quit, which reaches every app"
	case cmd && ctrl && k.Key == "q":
		return "ctrl+cmd+q locks the screen"
	case cmd && shift && k.Key == "q":
		return "cmd+shift+q logs out"
	case cmd && opt && k.Key == "h":
		return "cmd+option+h hides every other app"
	case cmd && opt && k.Key == "d":
		return "cmd+option+d changes the Dock"
	case cmd && k.Key == "f5":
		return "cmd+f5 turns VoiceOver on or off"
	case ctrl && (k.Key == "up" || k.Key == "down" || k.Key == "left" || k.Key == "right"):
		return "ctrl with an arrow key opens Mission Control or moves to another Space"
	case ctrl && (k.Key == "f1" || k.Key == "f2" || k.Key == "f3" || k.Key == "f4" || k.Key == "f6" || k.Key == "f7" || k.Key == "f8"):
		return "ctrl+f1 to ctrl+f8 (but f5) move the keyboard to the menu bar, the Dock, other windows or the status menus, or change how the keyboard moves"
	case cmd && shift && (k.Key == "3" || k.Key == "4" || k.Key == "5" || k.Key == "6"):
		return "cmd+shift+3, 4, 5 and 6 take a picture of the whole screen"
	case cmd && k.Key == "v":
		return "pasting would type the user's own clipboard; type the text instead"
	}
	if browser {
		switch {
		case k.Key == "f12",
			cmd && opt && strings.Contains("ijcke", k.Key) && len(k.Key) == 1,
			cmd && shift && (k.Key == "c" || k.Key == "i" || k.Key == "j"):
			return "the browser's developer tools run script in the page"
		}
	}
	return ""
}

// Virtual key codes (HIToolbox Events.h, kVK_*). The letter, digit and
// symbol keys are named by their place on the ANSI keyboard; the backend
// looks a character up in the person's own layout first, and uses these
// only for keys that are the same in every layout.
var macNamedKeys = map[string]uint16{
	"enter": 0x24, "tab": 0x30, "space": 0x31, "backspace": 0x33, "esc": 0x35,
	"delete": 0x75, "home": 0x73, "end": 0x77, "pageup": 0x74, "pagedown": 0x79,
	"left": 0x7B, "right": 0x7C, "down": 0x7D, "up": 0x7E,
	"insert":   0x72, // Help, where a PC keyboard has Insert
	"capslock": 0x39,
	"f1":       0x7A, "f2": 0x78, "f3": 0x63, "f4": 0x76, "f5": 0x60, "f6": 0x61,
	"f7": 0x62, "f8": 0x64, "f9": 0x65, "f10": 0x6D, "f11": 0x67, "f12": 0x6F,
	"f13": 0x69, "f14": 0x6B, "f15": 0x71, "f16": 0x6A, "f17": 0x40, "f18": 0x4F,
	"f19": 0x50, "f20": 0x5A,
}

// Modifier key codes, pressed around the key in this order.
const (
	macKeyCommand uint16 = 0x37
	macKeyShift   uint16 = 0x38
	macKeyOption  uint16 = 0x3A
	macKeyControl uint16 = 0x3B
)

// macNoKey are names ParseKeys accepts that a Mac keyboard has no key for.
var macNoKey = map[string]bool{
	"apps": true, "printscreen": true, "pause": true, "numlock": true, "scrolllock": true,
	"f21": true, "f22": true, "f23": true, "f24": true,
}

// MacStroke is one posted key event: a key code down or up, with the
// modifier flags held, and for typed text the characters it carries.
type MacStroke struct {
	Code  uint16
	Down  bool
	Flags MacFlags
	// Text is set for typed text: the characters the event types, as
	// UTF-16, whatever the key code.
	Text []uint16
}

// MacFlags are the modifier flags of a posted event (CGEventFlags).
type MacFlags uint64

const (
	MacFlagShift   MacFlags = 0x00020000
	MacFlagControl MacFlags = 0x00040000
	MacFlagOption  MacFlags = 0x00080000
	MacFlagCommand MacFlags = 0x00100000
)

// MacComboStrokes is what pressing k posts: each modifier down, the key
// down and up, the modifiers up in reverse. code is the key's code in the
// person's layout, which the backend looked up for a character key; it is
// ignored for named keys. A key with no Mac counterpart is an error.
func MacComboStrokes(k KeyCombo, code uint16) ([]MacStroke, error) {
	if macNoKey[k.Key] {
		return nil, fmt.Errorf("a Mac keyboard has no %s key", k.Key)
	}
	if named, ok := macNamedKeys[k.Key]; ok {
		code = named
	}
	type mod struct {
		on   bool
		code uint16
		flag MacFlags
	}
	mods := []mod{
		{k.Ctrl, macKeyControl, MacFlagControl},
		{k.Alt, macKeyOption, MacFlagOption},
		{k.Shift, macKeyShift, MacFlagShift},
		{k.Win, macKeyCommand, MacFlagCommand},
	}
	var out []MacStroke
	var flags MacFlags
	for _, m := range mods {
		if m.on {
			flags |= m.flag
			out = append(out, MacStroke{Code: m.code, Down: true, Flags: flags})
		}
	}
	if k.Key != "" {
		out = append(out, MacStroke{Code: code, Down: true, Flags: flags}, MacStroke{Code: code, Flags: flags})
	}
	for i := len(mods) - 1; i >= 0; i-- {
		if m := mods[i]; m.on {
			flags &^= m.flag
			out = append(out, MacStroke{Code: m.code, Flags: flags})
		}
	}
	return out, nil
}

// MacKeyIsChar reports whether k's key is a character the backend looks
// up in the person's layout ("a", "1", "/"), not a named key.
func MacKeyIsChar(k KeyCombo) bool {
	_, named := macNamedKeys[k.Key]
	return k.Key != "" && !named && !macNoKey[k.Key]
}

// MacTextChunks is text as the events it is typed in, at most chunkUnits
// UTF-16 units' worth per chunk and macTextUnits per event. Characters go
// as themselves (the event's text, whatever key code it has), so the
// person's layout and input method do not change them. A line break is
// Return, or Shift+Return where shiftEnter is set (a line break in typed
// text never means "send"). A tab is the Tab key. The halves of a
// surrogate pair are never split. "\r\n" is one line break; NUL is
// dropped.
func MacTextChunks(text string, shiftEnter bool) ([][]MacStroke, error) {
	if n := len(utf16.Encode([]rune(text))); n > maxTextUnits {
		return nil, fmt.Errorf("the text is too long to type at once (%d characters' worth, at most %d); type it in parts", n, maxTextUnits)
	}
	var chunks [][]MacStroke
	var cur []MacStroke
	units := 0
	var run []uint16
	flushRun := func() {
		for len(run) > 0 {
			n := min(len(run), macTextUnits)
			// Never end an event between a surrogate pair's halves.
			if n < len(run) && utf16.IsSurrogate(rune(run[n-1])) && run[n-1] < 0xDC00 {
				n--
			}
			part := append([]uint16(nil), run[:n]...)
			cur = append(cur, MacStroke{Down: true, Text: part}, MacStroke{Text: part})
			run = run[n:]
		}
	}
	endChunk := func() {
		flushRun()
		if len(cur) > 0 {
			chunks = append(chunks, cur)
			cur, units = nil, 0
		}
	}
	key := func(code uint16, flags MacFlags) {
		flushRun()
		cur = append(cur, MacStroke{Code: code, Down: true, Flags: flags}, MacStroke{Code: code, Flags: flags})
	}
	rs := []rune(strings.ReplaceAll(text, "\r\n", "\n"))
	for _, r := range rs {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if units+w > chunkUnits {
			endChunk()
		}
		units += w
		switch r {
		case 0:
			units -= w
		case '\n', '\r':
			if shiftEnter {
				flushRun()
				cur = append(cur,
					MacStroke{Code: macKeyShift, Down: true, Flags: MacFlagShift},
					MacStroke{Code: macNamedKeys["enter"], Down: true, Flags: MacFlagShift},
					MacStroke{Code: macNamedKeys["enter"], Flags: MacFlagShift},
					MacStroke{Code: macKeyShift})
			} else {
				key(macNamedKeys["enter"], 0)
			}
		case '\t':
			key(macNamedKeys["tab"], 0)
		default:
			run = append(run, utf16.Encode([]rune{r})...)
		}
	}
	endChunk()
	return chunks, nil
}
