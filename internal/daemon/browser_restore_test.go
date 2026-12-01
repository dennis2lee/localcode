package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"localcode/internal/browser"
)

// Browser tabs a restart took wait for a window to show the panel, are
// kept on disk as this daemon's meanwhile, and then open in their order
// with the one that was in front in front again.

type tabsRec = restoreRecord[browser.SavedTabs]

func pageSite(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, "<!doctype html><title>page %s</title><p>%s</p>", r.URL.Path, r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func readTabs(t *testing.T, dir, conv string) (tabsRec, bool) {
	t.Helper()
	var rec tabsRec
	data, err := os.ReadFile(filepath.Join(dir, conv+".json"))
	if os.IsNotExist(err) {
		return rec, false
	}
	if err == nil {
		err = json.Unmarshal(data, &rec)
	}
	if err != nil {
		t.Fatal(err)
	}
	return rec, true
}

func TestRestoredBrowserTabsWaitForAWindowAndThenOpen(t *testing.T) {
	fastRestoreKeeping(t)
	d, _, id := browserDaemon(t)
	dir := filepath.Join(t.TempDir(), "browser")
	d.BrowserRestoreDir = dir
	t.Cleanup(d.ReleaseRestore)
	site := pageSite(t)
	writeRecord(t, dir, id, tabsRec{Owner: restoreOwner{Released: true}, State: browser.SavedTabs{Active: 1, Tabs: []browser.SavedTab{
		{URL: site + "/one"}, {URL: site + "/two"}, {URL: site + "/three"},
	}}})
	d.StartRestore(0)
	// Nothing started: no window shows the panel.
	if d.Browser.Existing(id) != nil {
		t.Fatal("a tab opened with no window")
	}
	// Kept as this daemon's meanwhile, so a stop now does not lose them.
	waitUntil(t, "kept as this daemon's", func() bool {
		rec, ok := readTabs(t, dir, id)
		return ok && rec.Owner.Token == d.browserKeeper.token && len(rec.State.Tabs) == 3
	})

	// A window shows it.
	d.browserViewers.add(id, 1)
	defer d.browserViewers.add(id, -1)
	d.openBrowserPending(id)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tabs := d.Browser.Tabs(ctx, id)
	if len(tabs) != 3 || tabs[0].URL != site+"/one" || tabs[2].URL != site+"/three" || !tabs[1].Active {
		t.Fatalf("tabs %+v", tabs)
	}
	d.browserPendingMu.Lock()
	left := len(d.browserPending)
	d.browserPendingMu.Unlock()
	if left != 0 {
		t.Fatalf("%d still waiting", left)
	}
	// Now kept from the browser itself, once each, in front as it is.
	waitUntil(t, "kept from the browser", func() bool {
		rec, ok := readTabs(t, dir, id)
		return ok && len(rec.State.Tabs) == 3 && rec.State.Active == 1
	})
	// A stop releases them for the next start.
	d.ReleaseRestore()
	if rec, ok := readTabs(t, dir, id); !ok || !rec.Owner.Released || len(rec.State.Tabs) != 3 {
		t.Fatalf("after the stop %+v %v", rec, ok)
	}
}

// With its restore turned off, or the conversation archived, what waits
// is dropped and its file removed.
func TestRestoredBrowserTabsAreDroppedWhenTheyShouldNotOpen(t *testing.T) {
	fastRestoreKeeping(t)
	for name, turn := range map[string]func(d *Daemon){
		"restore off": func(d *Daemon) {
			d.Loop.Config.SetBrowserRestoreRuntime(false)
			d.SetBrowserRestore(false)
		},
		"browser off": func(d *Daemon) { d.Loop.Config.SetBrowserRuntime(false) },
		"archived": func(d *Daemon) {
			if _, err := d.Loop.Store.Archive("b1"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := newTestDaemon(t, "http://127.0.0.1:1")
			d.Browser = browser.NewManager(browser.Options{ChromePath: "/no/such/chrome", DataDir: t.TempDir()})
			t.Cleanup(d.Browser.Close)
			d.Loop.Config.SetBrowserRuntime(true)
			if _, err := d.Loop.Store.CreateSessionIn("b1", "", "general-purpose", t.TempDir(), true); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "browser")
			d.BrowserRestoreDir = dir
			t.Cleanup(d.ReleaseRestore)
			writeRecord(t, dir, "b1", tabsRec{Owner: restoreOwner{Released: true}, State: browser.SavedTabs{Tabs: []browser.SavedTab{{URL: "https://example.com/"}}}})
			d.StartRestore(0)
			waitUntil(t, "kept", func() bool { _, ok := readTabs(t, dir, "b1"); return ok })
			turn(d)
			waitUntil(t, "removed", func() bool { _, ok := readTabs(t, dir, "b1"); return !ok })
			d.browserPendingMu.Lock()
			left := len(d.browserPending)
			d.browserPendingMu.Unlock()
			if left != 0 {
				t.Fatalf("%d still waiting", left)
			}
		})
	}
}

// A browser that will not start leaves them waiting for the next window.
func TestRestoredBrowserTabsWaitAgainWhenTheBrowserWillNotStart(t *testing.T) {
	fastRestoreKeeping(t)
	d := newTestDaemon(t, "http://127.0.0.1:1")
	d.Browser = browser.NewManager(browser.Options{ChromePath: "/no/such/chrome", DataDir: t.TempDir()})
	t.Cleanup(d.Browser.Close)
	d.Loop.Config.SetBrowserRuntime(true)
	if _, err := d.Loop.Store.CreateSessionIn("b1", "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "browser")
	d.BrowserRestoreDir = dir
	t.Cleanup(d.ReleaseRestore)
	writeRecord(t, dir, "b1", tabsRec{Owner: restoreOwner{Released: true}, State: browser.SavedTabs{Tabs: []browser.SavedTab{{URL: "https://example.com/"}}}})
	d.StartRestore(0)
	d.openBrowserPending("b1")
	d.browserPendingMu.Lock()
	left := len(d.browserPending["b1"].Tabs)
	d.browserPendingMu.Unlock()
	if left != 1 {
		t.Fatalf("%d waiting, want 1", left)
	}
}
