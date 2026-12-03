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
// tools, which run script in the signed-in page: F12, and ctrl+shift+i,
// j, c and k (Firefox's console).
//
// Refused everywhere: the Windows key in any combination (it reaches the
// whole desktop: Run, the clipboard history, the lock screen), the window
// switchers alt+tab, alt+shift+tab and alt+esc, the Start menu ctrl+esc,
// Task Manager ctrl+shift+esc, every ctrl+alt combination (AltGr on some
// layouts, and system shortcuts on others), and the pastes ctrl+v,
// ctrl+shift+v and shift+insert, which would hand the app the person's
// clipboard.
func ComboRefusal(combo string, browser bool) string {
	mods, key, err := parseCombo(combo)
	if err != nil {
		return err.Error()
	}
	has := func(m string) bool { return mods[m] }
	switch {
	case has("win") || key == "win":
		return "the Windows key reaches the whole desktop"
	case has("ctrl") && has("alt"):
		return "ctrl+alt combinations are system keys"
	case has("alt") && (key == "tab" || key == "escape"):
		return "the window switcher reaches other apps"
	case has("ctrl") && key == "escape":
		return "ctrl+esc opens the Start menu, ctrl+shift+esc Task Manager"
	case has("ctrl") && key == "v" && !has("alt"):
		return "pasting would hand the app your clipboard"
	case has("shift") && key == "insert" && !has("ctrl") && !has("alt"):
		return "pasting would hand the app your clipboard"
	}
	if browser {
		switch {
		case key == "f12" && len(mods) == 0:
			return "developer tools run script in the page"
		case has("ctrl") && has("shift") && len(mods) == 2 && (key == "i" || key == "j" || key == "c" || key == "k"):
			return "developer tools run script in the page"
		}
	}
	return ""
}

// parseCombo reads a combination the way rdp.KeyStrokes does, into its
// modifiers and its key, both in canonical lower case. It also checks
// that rdp.KeyStrokes reads it, so a refusal is never decided on a
// combination that would then be sent differently.
func parseCombo(combo string) (map[string]bool, string, error) {
	combo = strings.TrimSpace(combo)
	if _, err := rdp.KeyStrokes(combo); err != nil {
		return nil, "", fmt.Errorf("not a key combination: %v", strings.TrimPrefix(err.Error(), rdp.ErrBadInput.Error()+": "))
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
	mods := map[string]bool{}
	for _, m := range held {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "ctrl", "control":
			mods["ctrl"] = true
		case "alt", "option":
			mods["alt"] = true
		case "shift":
			mods["shift"] = true
		case "win", "windows", "cmd", "meta", "command", "super":
			mods["win"] = true
		}
	}
	key := strings.ToLower(strings.TrimSpace(last))
	switch key {
	case "return":
		key = "enter"
	case "esc":
		key = "escape"
	case "ins":
		key = "insert"
	case "del":
		key = "delete"
	case "windows":
		key = "win"
	case "control":
		key = "ctrl"
	}
	return mods, key, nil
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
