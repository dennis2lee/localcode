package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"localcode/internal/events"
)

// screenText is s with what a terminal acts on written as an escape, as
// events.VisibleText writes it: the C0 and C1 controls and DEL, a
// carriage return, a byte that is not UTF-8, the bidirectional controls,
// and the line and paragraph separators. Line breaks and tabs stay.
//
// What VisibleText also escapes for a permission prompt, the joiners,
// variation selectors and other characters drawn as nothing, stays: an
// emoji with U+FE0F or a ZWJ sequence is drawn as one, and Persian keeps its
// non-joiner. (Found by review.)
func screenText(s string) string {
	var b strings.Builder
	for i, w := 0, 0; i < len(s); i += w {
		r, size := utf8.DecodeRuneInString(s[i:])
		w = size
		if (r == utf8.RuneError && size == 1) || (r != '\n' && r != '\t' &&
			(unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029')) {
			b.WriteString(events.VisibleText(s[i : i+size]))
			continue
		}
		b.WriteString(s[i : i+size])
	}
	return b.String()
}
