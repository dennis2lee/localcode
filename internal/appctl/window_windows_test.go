//go:build windows

package appctl

import "testing"

// The window list marks what the backend's rules say of each window:
// File Explorer asks for every action and a browser is a browser. The
// every-action question rests on this mark alone, since the permit check
// reads it from the window.
func TestWindowsWindowMarks(t *testing.T) {
	b := &backend{secret: []byte("k")}
	if w := b.window(facts{exe: "explorer.exe"}); !w.AskEach || w.Browser {
		t.Errorf("File Explorer: ask each %v, browser %v", w.AskEach, w.Browser)
	}
	if w := b.window(facts{exe: "Explorer.EXE"}); !w.AskEach {
		t.Error("File Explorer, named in other case: does not ask each time")
	}
	if w := b.window(facts{exe: "msedge.exe"}); w.AskEach || !w.Browser {
		t.Errorf("Edge: ask each %v, browser %v", w.AskEach, w.Browser)
	}
	if w := b.window(facts{exe: "notepad.exe"}); w.AskEach || w.Browser {
		t.Errorf("Notepad: ask each %v, browser %v", w.AskEach, w.Browser)
	}
}
