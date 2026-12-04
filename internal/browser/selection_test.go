package browser

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The selection the panel copies to the person's clipboard: the page's
// own selection, the selected part of a text box, never a password field.
// The browser runs headless and keeps a clipboard of its own, so this is
// how a Ctrl+C in the panel reaches the person's other programs.
func TestTheSelectionIsWhatACopyTakes(t *testing.T) {
	m := testManager(t)
	ctx := ctxFor(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><title>Sel</title>
<p id="p">first words and 안녕하세요 here</p>
<textarea id="t">alpha beta gamma</textarea>
<input id="pw" type="password" value="hunter22">`))
	}))
	t.Cleanup(srv.Close)
	tab, err := m.Tab(ctx, "conv-sel")
	if err != nil {
		t.Fatal(err)
	}
	if err := tab.Navigate(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	selectWith := func(script string) string {
		t.Helper()
		if err := tab.eval(ctx, script, nil); err != nil {
			t.Fatalf("select: %v", err)
		}
		got, err := tab.Selection(ctx)
		if err != nil {
			t.Fatalf("Selection: %v", err)
		}
		return got
	}

	if got := selectWith(`document.activeElement.blur(); getSelection().removeAllRanges()`); got != "" {
		t.Errorf("nothing selected gave %q", got)
	}
	// Part of a paragraph, Korean included.
	got := selectWith(`(() => { const t = document.getElementById('p').firstChild; const r = document.createRange();
	  r.setStart(t, 16); r.setEnd(t, 21); getSelection().removeAllRanges(); getSelection().addRange(r); })()`)
	if got != "안녕하세요" {
		t.Errorf("a paragraph's selection gave %q", got)
	}
	// The selected part of a focused text box, which the page's selection
	// does not hold.
	got = selectWith(`(() => { const a = document.getElementById('t'); a.focus(); a.setSelectionRange(6, 10); })()`)
	if got != "beta" {
		t.Errorf("a text box's selection gave %q", got)
	}
	// A password field gives nothing, as a browser's own copy does.
	got = selectWith(`(() => { const a = document.getElementById('pw'); a.focus(); a.select(); })()`)
	if strings.Contains(got, "hunter") {
		t.Errorf("a password field's value was copied: %q", got)
	}
}
