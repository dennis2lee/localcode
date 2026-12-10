package main

import (
	"context"
	"testing"
)

// The loop asks the daemon whether a window shows a browser panel, for a
// turn that started with the browser and goes on after a switch to
// another conversation. Left unwired, the turn loses the browser at the
// switch, as before, and nothing else says so.
func TestTheLoopAsksTheDaemonWhetherAWindowShowsTheBrowser(t *testing.T) {
	f := &fakeModel{}
	smartHome(t, f.server(t).URL, smartOn)
	d, stop, err := buildDaemon(context.Background(), "", nil)
	if err != nil {
		t.Fatalf("build the daemon: %v", err)
	}
	defer stop()
	if d.Loop.BrowserViewing == nil || d.Loop.BrowserWindowOpen == nil {
		t.Fatalf("the loop is not told about the window: BrowserViewing set %v, BrowserWindowOpen set %v",
			d.Loop.BrowserViewing != nil, d.Loop.BrowserWindowOpen != nil)
	}
	if d.Loop.BrowserWindowOpen() {
		t.Error("a window was said to show a browser panel with none open")
	}
}
