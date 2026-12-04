package appctl

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"localcode/internal/rdp"
)

// Keys as the Windows backend sends them, decided here so every platform
// tests it: which combinations are refused, and how text is cut into the
// chunks that each go to SendInput as one array, with the checks between
// them (input_windows.go).

// chunkUnits is the most UTF-16 units of text in one chunk. Small enough
// that the person's input stops the rest within a few milliseconds of
// typing, large enough that a sentence is a handful of chunks.
const chunkUnits = 32

// maxTextUnits bounds one Type call's text.
const maxTextUnits = 8000

// ComboRefusal says why a key combination may not be sent to an app, or
// "" when it may. browser adds the keys that open a browser's developer
// tools, which run script in the signed-in page: F12 with or without
// modifiers, and ctrl+shift+i, j, c and k (Firefox's console).
//
// Refused everywhere: the Windows key in any combination (it reaches the
// whole desktop: Run, the clipboard history, the lock screen), the window
// switchers alt+tab, alt+shift+tab and alt+esc, the Start menu ctrl+esc,
// Task Manager ctrl+shift+esc, every combination holding Ctrl and Alt
// together, "ctrl+alt" itself included (AltGr on some layouts, and
// system shortcuts on others), and the pastes: ctrl+v with any other
// modifier and shift+insert with any other modifier, which would hand the
// app the person's clipboard.
func ComboRefusal(combo string, browser bool) string {
	held, key, err := comboHeld(combo)
	if err != nil {
		return err.Error()
	}
	ctrl, alt, shift := held[vkControl], held[vkMenu], held[vkShift]
	switch {
	case held[vkLWin] || held[vkRWin]:
		return "the Windows key reaches the whole desktop"
	case ctrl && alt:
		return "ctrl+alt combinations are system keys"
	case alt && (key == vkTab || key == vkEscape):
		return "the window switcher reaches other apps"
	case ctrl && key == vkEscape:
		return "ctrl+esc opens the Start menu, ctrl+shift+esc Task Manager"
	case ctrl && key == 'V':
		return "pasting would hand the app your clipboard"
	case shift && key == vkInsert:
		return "pasting would hand the app your clipboard"
	}
	if browser {
		switch {
		case key == vkF12:
			return "developer tools run script in the page"
		case ctrl && shift && (key == 'I' || key == 'J' || key == 'C' || key == 'K'):
			return "developer tools run script in the page"
		}
	}
	return ""
}

// Virtual-key codes the refusals name.
const (
	vkTab     = 0x09
	vkShift   = 0x10
	vkControl = 0x11
	vkMenu    = 0x12
	vkEscape  = 0x1B
	vkInsert  = 0x2D
	vkLWin    = 0x5B
	vkRWin    = 0x5C
	vkF12     = 0x7B
)

// comboHeld is what a combination presses, read from the strokes
// rdp.KeyStrokes makes of it, which are what is sent: every key that is
// down at once (modifiers, including a modifier given as the last key,
// as in "ctrl+alt", and the Shift a shifted character adds), and the
// last key to go down. Deciding on the strokes rather than on the text
// means no spelling of a combination is judged as one thing and sent as
// another.
func comboHeld(combo string) (held map[uint16]bool, key uint16, err error) {
	strokes, err := rdp.KeyStrokes(strings.TrimSpace(combo))
	if err != nil {
		return nil, 0, fmt.Errorf("not a key combination: %v", strings.TrimPrefix(err.Error(), rdp.ErrBadInput.Error()+": "))
	}
	held = map[uint16]bool{}
	for _, s := range strokes {
		if s.Up || s.Unit != 0 {
			continue
		}
		held[s.VK] = true
		key = s.VK
	}
	return held, key, nil
}

// textChunks is text as the strokes of the chunks it is sent in, at most
// chunkUnits characters' worth each. Every character goes as itself (a
// UTF-16 unit, KEYEVENTF_UNICODE), whatever keyboard layout or input
// method the person has. A line break is Enter, or Shift+Enter where
// shiftEnter is set: in a Chromium app a plain Enter sends a chat
// message, and a line break in typed text never means "send". A tab is
// the Tab key. The two halves of a surrogate pair are never split
// between chunks. "\r\n" is one line break; NUL is dropped.
func textChunks(text string, shiftEnter bool) ([][]rdp.Stroke, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if text == "" {
		return nil, fmt.Errorf("no text")
	}
	if n := len(utf16.Encode([]rune(text))); n > maxTextUnits {
		return nil, fmt.Errorf("the text is %d characters; type at most %d at a time", n, maxTextUnits)
	}
	newline := "enter"
	if shiftEnter {
		newline = "shift+enter"
	}
	enter, err := rdp.KeyStrokes(newline)
	if err != nil {
		return nil, err
	}
	tab, err := rdp.KeyStrokes("tab")
	if err != nil {
		return nil, err
	}
	var chunks [][]rdp.Stroke
	var cur []rdp.Stroke
	units := 0
	add := func(strokes []rdp.Stroke, n int) {
		if units+n > chunkUnits && len(cur) > 0 {
			chunks = append(chunks, cur)
			cur, units = nil, 0
		}
		cur = append(cur, strokes...)
		units += n
	}
	for _, r := range text {
		switch r {
		case 0:
			continue
		case '\n', '\r':
			add(enter, 1)
			continue
		case '\t':
			add(tab, 1)
			continue
		}
		// Each unit down and up, in order, as rdp.TextStrokes sends
		// them: each down becomes one WM_CHAR, so a pair arrives as its
		// two halves one after the other.
		us := utf16.Encode([]rune{r})
		strokes := make([]rdp.Stroke, 0, 2*len(us))
		for _, u := range us {
			strokes = append(strokes, rdp.Stroke{Unit: u}, rdp.Stroke{Unit: u, Up: true})
		}
		add(strokes, len(us))
	}
	if len(cur) > 0 {
		chunks = append(chunks, cur)
	}
	if len(chunks) == 0 {
		return nil, fmt.Errorf("no text")
	}
	return chunks, nil
}
