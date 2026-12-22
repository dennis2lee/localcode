package sshterm

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/x/vt"
)

// A terminal holds what it shows and its own scrollback. The emulator
// behind it also kept 10,000 lines that scrolled off the alternate screen,
// which nothing reads (90 MB at 120 columns, after less, vim or tmux), a
// 4 MB parser buffer, and the last lines drained from the main screen.
// Here, because the gate does not run third_party/vt's own tests.
func TestATerminalHoldsOnlyWhatItShows(t *testing.T) {
	heap := func() float64 {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return float64(m.HeapAlloc) / (1 << 20)
	}
	const lines = 4000 // over 30 MB of cells
	scroll := func(e *vt.Emulator) {
		text := strings.Repeat("x", 100)
		for i := range lines {
			fmt.Fprintf(e, "\r\n%d %s", i, text)
		}
	}

	before := heap()
	e := vt.NewEmulator(120, 40)
	if got := heap() - before; got > 3 {
		t.Errorf("a new terminal holds %.1f MB", got)
	}
	e.Write([]byte("\x1b[?1049h"))
	scroll(e)
	for range 100 { // a full-screen redraw
		e.Write([]byte("\x1b[2J\x1b[H" + strings.Repeat("y", 100)))
	}
	if got := heap() - before; got > 10 {
		t.Errorf("%d lines on the alternate screen hold %.1f MB", lines, got)
	}
	e.Write([]byte("\x1b[?1049l"))

	// The main screen keeps its scrollback until it is drained, and then
	// holds none of it.
	scroll(e)
	if n := e.ScrollbackLen(); n < 3000 {
		t.Fatalf("the main screen's scrollback has %d lines", n)
	}
	e.ClearScrollback()
	if got := heap() - before; got > 10 {
		t.Errorf("a drained scrollback holds %.1f MB", got)
	}
	runtime.KeepAlive(e)
}
