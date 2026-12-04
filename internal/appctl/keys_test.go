package appctl

import (
	"strings"
	"testing"
	"unicode/utf16"

	"localcode/internal/rdp"
)

func TestTheDesignsRefusedKeysAreRefused(t *testing.T) {
	everywhere := []string{
		"win", "win+r", "Win+L", "win+d", "windows+v", "cmd+tab", "meta+x", "super+e",
		"ctrl+win+d", "shift+win+s",
		"alt+tab", "alt+shift+tab", "Alt+Tab", "alt+esc", "alt+escape",
		"ctrl+esc", "ctrl+escape", "ctrl+shift+esc",
		"ctrl+alt+delete", "ctrl+alt+del", "ctrl+alt+t", "alt+ctrl+a",
		"ctrl+v", "Ctrl+V", "control+v", "ctrl+shift+v", "shift+insert", "shift+ins",
		// A modifier as the last key is held all the same, and a
		// paste or a ctrl+alt with more modifiers is still one
		// (review round 1: these passed).
		"ctrl+alt", "alt+ctrl", "ctrl+shift+alt", "control+option+t", "win+ctrl", "ctrl+win",
		"ctrl+shift+insert", "alt+shift+insert", "ctrl+shift+alt+v",
	}
	for _, c := range everywhere {
		if ComboRefusal(c, false) == "" {
			t.Errorf("%q is allowed in an app", c)
		}
		if ComboRefusal(c, true) == "" {
			t.Errorf("%q is allowed in a browser", c)
		}
	}
	browserOnly := []string{"f12", "F12", "ctrl+shift+i", "ctrl+shift+j", "ctrl+shift+c", "ctrl+shift+k", "Ctrl+Shift+I",
		"shift+f12", "ctrl+f12", "ctrl+shift+f12", "alt+f12"}
	for _, c := range browserOnly {
		if ComboRefusal(c, true) == "" {
			t.Errorf("%q is allowed in a browser", c)
		}
		if why := ComboRefusal(c, false); why != "" {
			t.Errorf("%q is refused outside a browser: %s", c, why)
		}
	}
	allowed := []string{
		"enter", "Enter", "ctrl+s", "ctrl+a", "ctrl+c", "ctrl+z", "alt+f4", "shift+tab",
		"tab", "escape", "f5", "ctrl+l", "ctrl+enter", "shift+enter", "ctrl+shift+t",
		"ctrl++", "ctrl+plus", "alt", "insert", "ctrl+insert", "f11", "ctrl+i", "alt+v",
	}
	for _, c := range allowed {
		if why := ComboRefusal(c, true); why != "" {
			t.Errorf("%q is refused: %s", c, why)
		}
	}
}

func TestAComboThatIsNotOneIsRefusedWithTheReason(t *testing.T) {
	for _, c := range []string{"", "  ", "hyper+x", "ctrl+nosuchkey", "ctrl+"} {
		if why := ComboRefusal(c, false); why == "" || !strings.HasPrefix(why, "not a key combination") {
			t.Errorf("%q: %q", c, why)
		}
	}
}

// joined is the text a list of chunks types, with Enter and Tab spelled.
func joined(chunks [][]rdp.Stroke) string {
	var b strings.Builder
	for _, c := range chunks {
		var units []uint16
		flush := func() {
			b.WriteString(string(utf16.Decode(units)))
			units = nil
		}
		shift := false
		for _, s := range c {
			switch {
			case s.Unit != 0 && !s.Up:
				units = append(units, s.Unit)
			case s.VK == 0x10:
				shift = !s.Up
			case s.VK == 0x0D && !s.Up:
				flush()
				if shift {
					b.WriteString("<S-Enter>")
				} else {
					b.WriteString("<Enter>")
				}
			case s.VK == 0x09 && !s.Up:
				flush()
				b.WriteString("<Tab>")
			}
		}
		flush()
	}
	return b.String()
}

func TestTextGoesInChunksAndKeepsEveryCharacter(t *testing.T) {
	text := "안녕하세요 world 😀👍🏽\tnext\r\nline\nend" + strings.Repeat("x", 100)
	chunks, err := textChunks(text, false)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("\t", "<Tab>", "\r\n", "<Enter>", "\n", "<Enter>").Replace(text)
	if got := joined(chunks); got != want {
		t.Errorf("typed %q\nwant  %q", got, want)
	}
	for i, c := range chunks {
		units := 0
		for _, s := range c {
			if !s.Up && (s.Unit != 0 || s.VK == 0x0D || s.VK == 0x09) {
				units++
			}
		}
		if units > chunkUnits {
			t.Errorf("chunk %d has %d characters, more than %d", i, units, chunkUnits)
		}
		// A chunk never ends between the halves of a pair.
		if last := c[len(c)-1]; last.Unit >= 0xD800 && last.Unit < 0xDC00 {
			t.Errorf("chunk %d ends on a high surrogate", i)
		}
		if first := c[0]; first.Unit >= 0xDC00 && first.Unit < 0xE000 {
			t.Errorf("chunk %d starts on a low surrogate", i)
		}
		// Every key that goes down comes up in the same chunk.
		down := map[uint32]int{}
		for _, s := range c {
			k := uint32(s.VK)<<16 | uint32(s.Unit)
			if s.Up {
				down[k]--
			} else {
				down[k]++
			}
		}
		for k, n := range down {
			if n != 0 {
				t.Errorf("chunk %d leaves key %#x pressed %d times", i, k, n)
			}
		}
	}
}

// In a Chromium app a line break is Shift+Enter, so it never sends.
func TestALineBreakInChromiumIsShiftEnter(t *testing.T) {
	chunks, err := textChunks("one\ntwo", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(chunks); got != "one<S-Enter>two" {
		t.Errorf("typed %q", got)
	}
	plain, _ := textChunks("one\ntwo", false)
	if got := joined(plain); got != "one<Enter>two" {
		t.Errorf("typed %q", got)
	}
}

func TestTextChunksRefusesNothingAndTooMuch(t *testing.T) {
	if _, err := textChunks("", false); err == nil {
		t.Error("empty text was accepted")
	}
	if _, err := textChunks("\x00\x00", false); err == nil {
		t.Error("text of NULs was accepted")
	}
	if _, err := textChunks(strings.Repeat("a", maxTextUnits+1), false); err == nil {
		t.Error("over-long text was accepted")
	}
	if _, err := textChunks(strings.Repeat("a", maxTextUnits), false); err != nil {
		t.Errorf("text at the limit: %v", err)
	}
}
