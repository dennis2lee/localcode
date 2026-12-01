package browser

import (
	"errors"
	"testing"
	"time"
)

// What a restart keeps of a conversation's tabs, and opening one again.

func TestRestorableIsEachConversationsPagesInOrder(t *testing.T) {
	m := testManager(t)
	ctx := ctxFor(t)
	site := testSite(t)
	first, err := m.Tab(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Navigate(ctx, site); err != nil {
		t.Fatal(err)
	}
	// A blank tab is not kept.
	if _, err := m.NewTab(ctx, "c"); err != nil {
		t.Fatal(err)
	}
	second, err := m.NewTab(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Navigate(ctx, site+"/second"); err != nil {
		t.Fatal(err)
	}
	if err := m.ActivateTab("c", first.TargetID()); err != nil {
		t.Fatal(err)
	}
	var got SavedTabs
	waitUntil(t, "the addresses known", func() bool {
		got = m.Restorable()["c"]
		return len(got.Tabs) == 2 && got.Tabs[1].URL == site+"/second"
	})
	if got.Tabs[0].URL != site+"/" || got.Active != 0 {
		t.Fatalf("restorable %+v", got)
	}
	// The blank tab in front: the nearest page before it is.
	if err := m.ActivateTab("c", m.Tabs(ctx, "c")[1].ID); err != nil {
		t.Fatal(err)
	}
	if got := m.Restorable()["c"]; got.Active != 0 {
		t.Fatalf("with the blank tab in front: %+v", got)
	}
	if _, ok := m.Restorable()["d"]; ok {
		t.Fatal("a conversation with no tab is listed")
	}
	m.Close()
	if got := m.Restorable(); len(got) != 0 {
		t.Fatalf("a closed browser lists %+v", got)
	}
}

func TestOpenURLOpensATabAndKeepsTheRulesBlock(t *testing.T) {
	site := testSite(t)
	m := testManager(t)
	m.opts.Block = func(u string) bool { return u == site+"/second" }
	ctx := ctxFor(t)
	id, err := m.OpenURL(ctx, "c", site)
	if err != nil || id == "" {
		t.Fatalf("open: %q %v", id, err)
	}
	if tabs := m.Tabs(ctx, "c"); len(tabs) != 1 || tabs[0].ID != id || tabs[0].Title != "Form" {
		t.Fatalf("tabs %+v", tabs)
	}
	if _, err := m.OpenURL(ctx, "c", site+"/second"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("a blocked page: %v", err)
	}
	waitUntil(t, "the blocked page's tab closed", func() bool { return len(m.Tabs(ctx, "c")) == 1 })
	if _, err := m.OpenURL(ctx, "c", "file:///etc/passwd"); err == nil {
		t.Fatal("a file address was opened")
	}
}

func TestReopenable(t *testing.T) {
	for u, want := range map[string]bool{
		"https://example.com/": true, "HTTP://example.com": true, "about:blank": false,
		"chrome://settings": false, "file:///etc/passwd": false, "": false, "javascript:alert(1)": false,
	} {
		if reopenable(u) != want {
			t.Errorf("reopenable(%q) = %v", u, !want)
		}
	}
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	end := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(end) {
			t.Fatalf("not within 10s: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
