package rdp

import (
	"errors"
	"reflect"
	"testing"
)

func point(lp uintptr) (int, int) { return int(int16(lp & 0xFFFF)), int(int16(lp >> 16)) }

func TestAClickIsAMoveAPressAndARelease(t *testing.T) {
	msgs, err := Messages(Event{Kind: "click", X: 200, Y: 300}, 960, 600)
	if err != nil {
		t.Fatal(err)
	}
	want := []uint32{wmMouseMove, wmLButtonDown, wmLButtonUp}
	if got := msgIDs(msgs); !reflect.DeepEqual(got, want) {
		t.Fatalf("messages %#v, want %#v", got, want)
	}
	for _, m := range msgs {
		if x, y := point(m.LParam); x != 200 || y != 300 {
			t.Errorf("message %#x at (%d, %d)", m.Msg, x, y)
		}
	}
	if msgs[1].WParam != mkLButton {
		t.Errorf("the press says buttons %#x, want MK_LBUTTON", msgs[1].WParam)
	}
}

func msgIDs(msgs []Message) []uint32 {
	var out []uint32
	for _, m := range msgs {
		out = append(out, m.Msg)
	}
	return out
}

// The control drops WM_LBUTTONDBLCLK (measured on Windows Server 2025),
// so a double click is two presses.
func TestADoubleClickIsTwoPressesNotTheDoubleClickMessage(t *testing.T) {
	msgs, err := Messages(Event{Kind: "click", X: 5, Y: 6, Count: 2}, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	want := []uint32{wmMouseMove, wmLButtonDown, wmLButtonUp, wmLButtonDown, wmLButtonUp}
	if got := msgIDs(msgs); !reflect.DeepEqual(got, want) {
		t.Fatalf("messages %#v, want %#v", got, want)
	}
}

func TestTheRightAndMiddleButtons(t *testing.T) {
	for button, want := range map[string][2]uint32{"right": {wmRButtonDown, wmRButtonUp}, "middle": {wmMButtonDown, wmMButtonUp}} {
		msgs, err := Messages(Event{Kind: "click", X: 1, Y: 1, Button: button}, 10, 10)
		if err != nil {
			t.Fatal(err)
		}
		if msgs[1].Msg != want[0] || msgs[2].Msg != want[1] {
			t.Errorf("%s: %#v", button, msgIDs(msgs))
		}
	}
	if _, err := Messages(Event{Kind: "click", X: 1, Y: 1, Button: "fourth"}, 10, 10); !errors.Is(err, ErrBadInput) {
		t.Errorf("an unknown button: %v", err)
	}
}

func TestAPointOutsideTheViewIsRefused(t *testing.T) {
	for _, e := range []Event{
		{Kind: "click", X: 960, Y: 10},
		{Kind: "click", X: 10, Y: 600},
		{Kind: "move", X: -1, Y: 0},
		{Kind: "wheel", X: 0, Y: -1, Delta: 1},
		{Kind: "drag", X: 1, Y: 1, ToX: 2000, ToY: 1},
	} {
		if _, err := Messages(e, 960, 600); !errors.Is(err, ErrBadInput) {
			t.Errorf("%+v: %v, want a refusal", e, err)
		}
	}
	if _, err := Messages(Event{Kind: "click", X: 959, Y: 599}, 960, 600); err != nil {
		t.Errorf("the last pixel: %v", err)
	}
}

func TestADragHoldsTheButtonWhileItMoves(t *testing.T) {
	msgs, err := Messages(Event{Kind: "drag", X: 100, Y: 100, ToX: 300, ToY: 200}, 960, 600)
	if err != nil {
		t.Fatal(err)
	}
	if msgs[1].Msg != wmLButtonDown || msgs[len(msgs)-1].Msg != wmLButtonUp {
		t.Fatalf("%#v", msgIDs(msgs))
	}
	moves := msgs[2 : len(msgs)-1]
	if len(moves) != 10 {
		t.Fatalf("%d moves, want 10", len(moves))
	}
	for _, m := range moves {
		if m.Msg != wmMouseMove || m.WParam != mkLButton {
			t.Errorf("a move without the button held: %#v", m)
		}
	}
	if x, y := point(moves[9].LParam); x != 300 || y != 200 {
		t.Errorf("the last move at (%d, %d)", x, y)
	}
	if x, y := point(msgs[len(msgs)-1].LParam); x != 300 || y != 200 {
		t.Errorf("released at (%d, %d)", x, y)
	}
}

func TestTheWheelSendsOneNotchAMessageAtTheScreenPoint(t *testing.T) {
	msgs, err := Messages(Event{Kind: "wheel", X: 50, Y: 60, Delta: -3}, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 4 || msgs[0].Msg != wmMouseMove {
		t.Fatalf("%#v", msgIDs(msgs))
	}
	for _, m := range msgs[1:] {
		if m.Msg != wmMouseWheel || !m.Screen {
			t.Errorf("%#v", m)
		}
		if d := int16(m.WParam >> 16); d != -120 {
			t.Errorf("delta %d, want -120", d)
		}
	}
	h, err := Messages(Event{Kind: "wheel", X: 1, Y: 1, Delta: 2, Horizontal: true}, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if h[1].Msg != wmMouseHWheel || int16(h[1].WParam>>16) != 120 {
		t.Errorf("sideways: %#v", h[1])
	}
	for _, d := range []int{0, 21, -21} {
		if _, err := Messages(Event{Kind: "wheel", X: 1, Y: 1, Delta: d}, 10, 10); !errors.Is(err, ErrBadInput) {
			t.Errorf("delta %d: %v", d, err)
		}
	}
}

func TestKeysAreSentByScanCodeWithTheModifiersAround(t *testing.T) {
	strokes, err := KeyStrokes("ctrl+a")
	if err != nil {
		t.Fatal(err)
	}
	want := []Stroke{
		{VK: 0x11, Scan: 0x1D},
		{VK: 0x41, Scan: 0x1E},
		{VK: 0x41, Scan: 0x1E, Up: true},
		{VK: 0x11, Scan: 0x1D, Up: true},
	}
	if !reflect.DeepEqual(strokes, want) {
		t.Fatalf("%+v", strokes)
	}
	msgs := strokeMessages(strokes)
	if msgs[0].Msg != wmKeyDown || msgs[3].Msg != wmKeyUp {
		t.Fatalf("%#v", msgIDs(msgs))
	}
	if scan := (msgs[1].LParam >> 16) & 0xFF; scan != 0x1E {
		t.Errorf("scan code %#x in lParam", scan)
	}
	if msgs[3].LParam&(1<<31) == 0 || msgs[3].LParam&(1<<30) == 0 {
		t.Errorf("a release without its transition bits: %#x", msgs[3].LParam)
	}
}

func TestExtendedKeysCarryTheExtendedBit(t *testing.T) {
	for _, name := range []string{"Left", "Delete", "Home", "PageDown", "win+r"} {
		strokes, err := KeyStrokes(name)
		if err != nil {
			t.Fatal(name, err)
		}
		msgs := strokeMessages(strokes)
		if msgs[0].LParam&(1<<24) == 0 {
			t.Errorf("%s: the first key has no extended bit: %#x", name, msgs[0].LParam)
		}
	}
	if msgs := strokeMessages(mustKeys(t, "Enter")); msgs[0].LParam&(1<<24) != 0 {
		t.Errorf("Enter is not an extended key")
	}
}

func mustKeys(t *testing.T, combo string) []Stroke {
	t.Helper()
	s, err := KeyStrokes(combo)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestKeyNames(t *testing.T) {
	cases := map[string][]uint16{
		"Enter":             {0x1C},
		"shift+Tab":         {0x2A, 0x0F},
		"alt+F4":            {0x38, 0x3E},
		"F12":               {0x58},
		"F11":               {0x57},
		"ctrl+shift+Escape": {0x1D, 0x2A, 0x01},
		"ctrl++":            {0x1D, 0x0D},
		"ctrl+plus":         {0x1D, 0x0D},
		"+":                 {0x2A, 0x0D},
		"ctrl+!":            {0x1D, 0x2A, 0x02},
		"cmd+l":             {0x5B, 0x26},
		"space":             {0x39},
		"5":                 {0x06},
		"/":                 {0x35},
	}
	for combo, downs := range cases {
		strokes, err := KeyStrokes(combo)
		if err != nil {
			t.Errorf("%q: %v", combo, err)
			continue
		}
		var got []uint16
		for _, s := range strokes {
			if !s.Up {
				got = append(got, s.Scan)
			}
		}
		if !reflect.DeepEqual(got, downs) {
			t.Errorf("%q pressed %#v, want %#v", combo, got, downs)
		}
		if len(strokes) != 2*len(downs) {
			t.Errorf("%q: every key pressed is released: %+v", combo, strokes)
		}
	}
	for _, bad := range []string{"", "hyper+a", "F13", "ctrl+", "한"} {
		if _, err := KeyStrokes(bad); !errors.Is(err, ErrBadInput) {
			t.Errorf("%q: %v, want a refusal", bad, err)
		}
	}
}

// Text other than a line break or a tab goes as Unicode, through
// VK_PACKET with the UTF-16 unit in lParam's high word: the one way a
// character reached the remote session (measured).
func TestTextGoesAsUnicodeUnits(t *testing.T) {
	strokes := TextStrokes("a한\r\nb\t😀\x00")
	var downs []Stroke
	for _, s := range strokes {
		if !s.Up {
			downs = append(downs, s)
		}
	}
	want := []Stroke{{Unit: 'a'}, {Unit: 0xD55C}, keyEnter.strokes(false), {Unit: 'b'}, keyTab.strokes(false), {Unit: 0xD83D}, {Unit: 0xDE00}}
	if !reflect.DeepEqual(downs, want) {
		t.Fatalf("%+v", downs)
	}
	msgs := strokeMessages(strokes)
	if msgs[0].WParam != vkPacket || msgs[0].LParam != 1|uintptr('a')<<16 {
		t.Errorf("%#v", msgs[0])
	}
	if msgs[1].Msg != wmKeyUp || msgs[1].LParam != 1|uintptr('a')<<16 {
		t.Errorf("the release of a unit carries the same unit: %#v", msgs[1])
	}
	if _, err := Messages(Event{Kind: "text"}, 10, 10); !errors.Is(err, ErrBadInput) {
		t.Errorf("no text: %v", err)
	}
}

func TestMakePointKeepsNegativeCoordinates(t *testing.T) {
	if x, y := point(MakePoint(-5, 7000)); x != -5 || y != 7000 {
		t.Errorf("(%d, %d)", x, y)
	}
}

func TestAddress(t *testing.T) {
	for _, c := range []struct {
		host string
		port int
		want string
	}{
		{"pc", 0, "pc:3389"},
		{"pc", 4000, "pc:4000"},
		{"fe80::1", 0, "[fe80::1]:3389"},
	} {
		if got := Address(c.host, c.port); got != c.want {
			t.Errorf("Address(%q, %d) = %q, want %q", c.host, c.port, got, c.want)
		}
	}
}
