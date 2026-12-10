package daemon

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// A page shows its panel and hides it at once: the release and the stream
// it ends travel on separate connections, and the release came first. It
// was forgotten, and the late stream stayed open, offering the model the
// browser for a panel nobody showed.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12AReleaseThatArrivesBeforeItsStreamStillEndsIt(t *testing.T) {
	d, srv, id := browserDaemon(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rel := postBrowserJSON(t, srv.URL+"/api/browser/release", map[string]any{"viewer": "vpage", "n": 1})
	rel.Body.Close()
	if rel.StatusCode != http.StatusNoContent {
		t.Fatalf("release = %d, want 204", rel.StatusCode)
	}
	late := openFrameStream(t, ctx, http.DefaultClient, srv.URL, id, "vpage", 1)
	late.Body.Close()
	if late.StatusCode != http.StatusConflict || d.BrowserViewing(id) {
		t.Errorf("stream 1 after release 1 = %d, viewing %v; want 409 and not viewing", late.StatusCode, d.BrowserViewing(id))
	}
	// The page shows its panel again: a later stream is taken.
	next := openFrameStream(t, ctx, http.DefaultClient, srv.URL, id, "vpage", 2)
	defer next.Body.Close()
	if next.StatusCode != http.StatusOK {
		t.Errorf("stream 2 after release 1 = %d, want 200", next.StatusCode)
	}
}

// The releases kept for streams that never came are bounded.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12ReleasesKeptForStreamsThatNeverCameAreBounded(t *testing.T) {
	var s browserStreams
	for i := range 3 * maxReleases {
		s.release(fmt.Sprintf("v%d", i), 1)
	}
	if len(s.open) != maxReleases || s.released != maxReleases {
		t.Errorf("kept %d entries, counted %d; want %d", len(s.open), s.released, maxReleases)
	}
	// A release of a stream that is open ends it, and counts once.
	ended := false
	if _, ok := s.take("live", 4, func() { ended = true }); !ok {
		t.Fatal("take refused a new viewer")
	}
	s.release("live", 4)
	s.release("live", 4)
	if !ended || s.released != maxReleases {
		t.Errorf("ended %v, counted %d; want the stream ended and the count at the bound", ended, s.released)
	}
	if _, ok := s.take("live", 5, func() {}); !ok || s.released != maxReleases-1 {
		t.Errorf("a later stream after a release: taken %v, counted %d", ok, s.released)
	}
}
