package appctl

import (
	"fmt"
	"strings"
	"testing"

	"localcode/internal/rdp"
)

// describeRecs spells records for a failure message: "Ctrl↓ A↓ A↑".
func describeRecs(recs []inputRec) string {
	var parts []string
	for _, r := range recs {
		switch r.typ {
		case inputKeyboard:
			k := r.key()
			dir := "↓"
			if k.flags&keyeventfKeyUp != 0 {
				dir = "↑"
			}
			if k.flags&keyeventfUnicode != 0 {
				parts = append(parts, fmt.Sprintf("U+%04X%s", k.scan, dir))
			} else {
				parts = append(parts, fmt.Sprintf("vk%#x%s", k.vk, dir))
			}
		case inputMouse:
			parts = append(parts, fmt.Sprintf("mouse%#x", r.u.flags))
		}
	}
	return strings.Join(parts, " ")
}

func combo(t *testing.T, c string) []inputRec {
	t.Helper()
	strokes, err := rdp.KeyStrokes(c)
	if err != nil {
		t.Fatal(err)
	}
	return keyRecs(strokes)
}

// When Windows takes only part of a chunk, whatever that part pressed
// and did not release is released, last pressed first, and nothing else.
// A chunk taken whole, or not at all, needs nothing. (Review round 1: a
// partial SendInput left Ctrl down in the person's session.)
func TestAPartlyTakenChunkIsReleased(t *testing.T) {
	ctrlA := combo(t, "ctrl+a") // Ctrl↓ A↓ A↑ Ctrl↑
	cases := []struct {
		name string
		recs []inputRec
		n    int
		want string
	}{
		{"nothing taken", ctrlA, 0, ""},
		{"Ctrl down only", ctrlA, 1, "vk0x11↑"},
		{"Ctrl and A down", ctrlA, 2, "vk0x41↑ vk0x11↑"},
		{"A already up", ctrlA, 3, "vk0x11↑"},
		{"all taken", ctrlA, 4, ""},
		{"more than all", ctrlA, 9, ""},
		{"ctrl+shift+t, three down", combo(t, "ctrl+shift+t"), 3, "vk0x54↑ vk0x10↑ vk0x11↑"},
		{"a character down", keyRecs([]rdp.Stroke{{Unit: 'é'}, {Unit: 'é', Up: true}}), 1, "U+00E9↑"},
		{"a click, pressed only", []inputRec{mouseRec(mouseeventfMove|mouseeventfAbsolute, 0), mouseRec(mouseeventfLeftDown, 0), mouseRec(mouseeventfLeftUp, 0)}, 2, fmt.Sprintf("mouse%#x", mouseeventfLeftUp)},
		{"a double click, second press only", []inputRec{mouseRec(mouseeventfRightDown, 0), mouseRec(mouseeventfRightUp, 0), mouseRec(mouseeventfRightDown, 0), mouseRec(mouseeventfRightUp, 0)}, 3, fmt.Sprintf("mouse%#x", mouseeventfRightUp)},
		{"a wheel", []inputRec{mouseRec(mouseeventfWheel, 120), mouseRec(mouseeventfWheel, 120)}, 1, ""},
	}
	for _, c := range cases {
		got := describeRecs(releaseFor(c.recs, c.n))
		if got != c.want {
			t.Errorf("%s: released %q, want %q (sent %s)", c.name, got, c.want, describeRecs(c.recs[:min(c.n, len(c.recs))]))
		}
	}
	// An extended key is released as the extended key it was.
	right := keyRecs([]rdp.Stroke{{VK: 0x27, Scan: 0x4D, Extended: true}, {VK: 0x27, Scan: 0x4D, Extended: true, Up: true}})
	rel := releaseFor(right, 1)
	if len(rel) != 1 || rel[0].key().flags != keyeventfExtendedKey|keyeventfKeyUp || rel[0].key().extra != injectedMark {
		t.Errorf("release of an extended key: %+v", rel)
	}
}

// Absolute coordinates land on the pixel meant, on every pixel of virtual
// screens of the sizes displays have, including ones that start left of
// or above the primary screen. Windows maps a coordinate back as
// floor(n * size / 65536).
func TestAbsoluteMovesLandOnThePixelMeant(t *testing.T) {
	screens := [][4]int{
		{0, 0, 1024, 768}, {0, 0, 1920, 1080}, {-1920, 0, 3840, 1080},
		{0, -1440, 2560, 2520}, {-2560, -400, 7680, 2160}, {0, 0, 1366, 768},
	}
	for _, s := range screens {
		vx, vy, vw, vh := s[0], s[1], s[2], s[3]
		for x := vx; x < vx+vw; x++ {
			r := absMoveRec(x, vy, vx, vy, vw, vh)
			if back := vx + int(int64(r.u.dx)*int64(vw)/65536); back != x {
				t.Fatalf("screen %v: x %d went as %d and lands on %d", s, x, r.u.dx, back)
			}
			if r.u.dx < 0 || r.u.dx > 65535 {
				t.Fatalf("screen %v: x %d went as %d, outside 0..65535", s, x, r.u.dx)
			}
		}
		for y := vy; y < vy+vh; y++ {
			r := absMoveRec(vx, y, vx, vy, vw, vh)
			if back := vy + int(int64(r.u.dy)*int64(vh)/65536); back != y {
				t.Fatalf("screen %v: y %d went as %d and lands on %d", s, y, r.u.dy, back)
			}
		}
	}
	r := absMoveRec(10, 10, 0, 0, 100, 100)
	if r.u.flags != mouseeventfMove|mouseeventfAbsolute|mouseeventfVirtualDesk || r.typ != inputMouse || r.u.extra != injectedMark {
		t.Errorf("absolute move record %+v", r)
	}
}
