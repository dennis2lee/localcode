package daemon

import (
	"path/filepath"
	"testing"
	"time"

	"localcode/internal/browser"
)

// A window switching to another conversation is a window still showing a
// browser panel at every moment of the switch: the page's stream is
// swapped for its next one under one lock. The count of viewers is not
// enough there, since the old stream's handler can end before the new
// one's counts itself.
func TestAWindowSwitchingConversationsStillShowsAPanel(t *testing.T) {
	d := &Daemon{Browser: browser.NewManager(browser.Options{ChromePath: filepath.Join(t.TempDir(), "no-browser"), DataDir: t.TempDir()})}
	if d.BrowserWindowOpen() {
		t.Fatal("open with no stream")
	}
	ended := false
	forgetOld, ok := d.browserStreams.take("v1", 1, func() { ended = true })
	if !ok {
		t.Fatal("the first stream was refused")
	}
	d.browserViewers.add("s1", 1)
	if !d.BrowserWindowOpen() {
		t.Fatal("not open with a stream")
	}

	// The switch: the page asks for s2's stream, which ends s1's. s1's
	// handler counts itself out before s2's counts itself in.
	forgetNew, ok := d.browserStreams.take("v1", 2, func() {})
	if !ok || !ended {
		t.Fatalf("the switch: taken %v, the old stream ended %v", ok, ended)
	}
	d.browserViewers.add("s1", -1)
	forgetOld()
	if !d.BrowserWindowOpen() {
		t.Fatal("a window in the middle of a switch was taken for no window")
	}
	d.browserViewers.add("s2", 1)

	// The window closes: counted for the grace, and not after it.
	d.browserViewers.add("s2", -1)
	forgetNew()
	if !d.BrowserWindowOpen() {
		t.Error("not open just after the stream ended, as a switch that ended its stream first would be")
	}
	age(d)
	if d.BrowserWindowOpen() {
		t.Error("open after the window's stream ended")
	}
	// A release kept for a stream that never came is not a window.
	d.browserStreams.release("v2", 1)
	if d.BrowserWindowOpen() {
		t.Error("a release was taken for a window")
	}
	// A stream opened without a viewer ID is.
	d.browserViewers.add("s3", 1)
	if !d.BrowserWindowOpen() {
		t.Error("a stream without a viewer ID was not taken for a window")
	}
	d.browserViewers.add("s3", -1)
	d.Browser = nil
	d.browserViewers.add("s3", 1)
	if d.BrowserWindowOpen() {
		t.Error("open in a daemon with no browser")
	}
}

// age puts the last stream's end beyond the grace.
func age(d *Daemon) {
	d.browserStreams.mu.Lock()
	defer d.browserStreams.mu.Unlock()
	if !d.browserStreams.gone.IsZero() {
		d.browserStreams.gone = time.Now().Add(-streamSwitchGrace)
	}
}

// The window on Windows ends the old stream itself when it switches, and
// that end can reach localcode before the next stream does (found by
// review). For that moment the window still shows a panel.
func TestAWindowThatEndsItsStreamBeforeTheNextStillShowsAPanel(t *testing.T) {
	d := &Daemon{Browser: browser.NewManager(browser.Options{ChromePath: filepath.Join(t.TempDir(), "no-browser"), DataDir: t.TempDir()})}
	forgetOld, ok := d.browserStreams.take("v1", 1, func() {})
	if !ok {
		t.Fatal("the first stream was refused")
	}
	d.browserViewers.add("s1", 1)
	d.browserViewers.add("s1", -1)
	forgetOld()
	if !d.BrowserWindowOpen() {
		t.Fatal("a window between its old stream's end and its next stream was taken for no window")
	}
	forgetNew, ok := d.browserStreams.take("v1", 2, func() {})
	if !ok {
		t.Fatal("the next stream was refused")
	}
	age(d)
	if !d.BrowserWindowOpen() {
		t.Error("not open with the next stream held")
	}
	forgetNew()
	age(d)
	if d.BrowserWindowOpen() {
		t.Error("open after the grace with no stream")
	}
	// A release ends a stream without starting the grace: the page has
	// hidden its panel.
	_, _ = d.browserStreams.take("v3", 1, func() {})
	d.browserStreams.release("v3", 1)
	if d.BrowserWindowOpen() {
		t.Error("a page that hid its panel was taken for a window")
	}
}
