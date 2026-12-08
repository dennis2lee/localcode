package daemon

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// openFrameStream opens a conversation's frame stream as the panel's <img>
// does, with the page's viewer ID and its count, and returns the response
// with its body unread.
func openFrameStream(t *testing.T, ctx context.Context, client *http.Client, base, id, viewer string, n int) *http.Response {
	t.Helper()
	url := fmt.Sprintf("%s/api/sessions/%s/browser/stream?viewer=%s&n=%d", base, id, viewer, n)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin") // as the panel's <img> sends it
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("stream %d of %s: %v", n, id, err)
	}
	return resp
}

// watchStream reads a stream's body to its end, as a page reading on
// would, and closes the channel returned when it ends.
func watchStream(resp *http.Response) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		close(done)
	}()
	return done
}

// ended reports whether the stream watched ended within the wait.
func ended(done <-chan struct{}, wait time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(wait):
		return false
	}
}

func waitUnwatched(d *Daemon, id string) bool {
	deadline := time.Now().Add(5 * time.Second)
	for d.BrowserViewing(id) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	return !d.BrowserViewing(id)
}

// The symptom in the macOS window: a page that opens conversation after
// conversation never ends the streams it no longer shows (WebKit does not
// cancel a multipart <img> load), and with six connections to the daemon
// held, the next request waited with no answer. Here the client is held
// to six connections as the page is, and keeps every stream it opened. A
// new conversation is still made after twelve switches, and only the last
// conversation is watched.
func TestAPageThatNeverClosesItsStreamsStillGetsAnswers(t *testing.T) {
	d, srv, first := browserDaemon(t)
	ids := []string{first}
	for i := 2; i <= 12; i++ {
		id := fmt.Sprintf("b%d", i)
		if _, err := d.Loop.Store.CreateSessionIn(id, "", "general-purpose", t.TempDir(), true); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	client := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 6}}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var streams []<-chan struct{}
	for i, id := range ids {
		resp := openFrameStream(t, ctx, client, srv.URL, id, "vpage", i+1)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("stream of %s: %d", id, resp.StatusCode)
		}
		defer resp.Body.Close()
		// The page goes on reading what it no longer shows, as WebKit does.
		streams = append(streams, watchStream(resp))
		if i > 0 && !ended(streams[i-1], 5*time.Second) {
			t.Fatalf("the stream of %s is still open after the page opened %s", ids[i-1], id)
		}
	}

	for _, id := range ids[:len(ids)-1] {
		if !waitUnwatched(d, id) {
			t.Errorf("%s is still watched after the page opened another conversation", id)
		}
	}
	if !d.BrowserViewing(ids[len(ids)-1]) {
		t.Errorf("the conversation the page shows is not watched")
	}

	// The request that did nothing in the window: a new conversation.
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/api/sessions", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("a new conversation after twelve switches: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("a new conversation after twelve switches: %d", resp.StatusCode)
	}
}

// Two of a page's requests can arrive in either order. A stream it asked
// for before the one it has open is refused and ends nothing; a page with
// another viewer ID is another page, and its stream is its own.
func TestAnOlderStreamArrivingLateIsRefused(t *testing.T) {
	d, srv, id := browserDaemon(t)
	if _, err := d.Loop.Store.CreateSessionIn("b2", "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	currentResp := openFrameStream(t, ctx, http.DefaultClient, srv.URL, "b2", "vpage", 5)
	defer currentResp.Body.Close()
	if currentResp.StatusCode != http.StatusOK {
		t.Fatalf("stream 5: %d", currentResp.StatusCode)
	}
	current := watchStream(currentResp)
	late := openFrameStream(t, ctx, http.DefaultClient, srv.URL, id, "vpage", 4)
	late.Body.Close()
	if late.StatusCode != http.StatusConflict {
		t.Errorf("stream 4 after stream 5 = %d, want 409", late.StatusCode)
	}
	if d.BrowserViewing(id) {
		t.Errorf("the refused stream's conversation is watched")
	}

	otherResp := openFrameStream(t, ctx, http.DefaultClient, srv.URL, id, "vother", 1)
	defer otherResp.Body.Close()
	if otherResp.StatusCode != http.StatusOK {
		t.Fatalf("another page's stream: %d", otherResp.StatusCode)
	}
	other := watchStream(otherResp)
	if ended(current, 500*time.Millisecond) {
		t.Errorf("another page's stream ended this page's")
	}
	if !d.BrowserViewing("b2") || !d.BrowserViewing(id) {
		t.Errorf("watched: b2 %v, %s %v; want both", d.BrowserViewing("b2"), id, d.BrowserViewing(id))
	}

	for _, bad := range []string{"&n=x", "&n="} {
		url := srv.URL + "/api/sessions/" + id + "/browser/stream?viewer=vpage" + bad
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("viewer with %q = %d, want 400", bad, resp.StatusCode)
		}
	}
	long := openFrameStream(t, ctx, http.DefaultClient, srv.URL, id, strings.Repeat("v", maxViewerLen+1), 9)
	long.Body.Close()
	if long.StatusCode != http.StatusBadRequest {
		t.Errorf("a viewer of %d characters = %d, want 400", maxViewerLen+1, long.StatusCode)
	}
	if ended(current, 200*time.Millisecond) || ended(other, 200*time.Millisecond) {
		t.Errorf("a refused request ended a stream")
	}
}

// Hiding the panel releases the page's stream. A release sent before the
// page asked for its next stream, and arriving after it, ends nothing.
func TestReleaseEndsThePagesStream(t *testing.T) {
	d, srv, id := browserDaemon(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	release := func(viewer string, n int) int {
		resp := postBrowserJSON(t, srv.URL+"/api/browser/release", map[string]any{"viewer": viewer, "n": n})
		resp.Body.Close()
		return resp.StatusCode
	}

	s1Resp := openFrameStream(t, ctx, http.DefaultClient, srv.URL, id, "vpage", 1)
	defer s1Resp.Body.Close()
	s1 := watchStream(s1Resp)
	if code := release("vpage", 1); code != http.StatusNoContent {
		t.Fatalf("release = %d, want 204", code)
	}
	if !ended(s1, 5*time.Second) {
		t.Fatal("the stream is still open after its release")
	}
	if !waitUnwatched(d, id) {
		t.Error("watched after the release")
	}

	s2Resp := openFrameStream(t, ctx, http.DefaultClient, srv.URL, id, "vpage", 2)
	defer s2Resp.Body.Close()
	s2 := watchStream(s2Resp)
	if code := release("vpage", 1); code != http.StatusNoContent {
		t.Fatalf("a late release = %d, want 204", code)
	}
	if ended(s2, 500*time.Millisecond) {
		t.Error("a release sent before the stream was asked for ended it")
	}
	if !d.BrowserViewing(id) {
		t.Error("not watched after a late release")
	}

	if code := release("nobody", 7); code != http.StatusNoContent {
		t.Errorf("a release with no stream = %d, want 204", code)
	}
	for _, body := range []map[string]any{{"n": 1}, {"viewer": strings.Repeat("v", maxViewerLen+1), "n": 1}} {
		resp := postBrowserJSON(t, srv.URL+"/api/browser/release", body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("release %v = %d, want 400", body, resp.StatusCode)
		}
	}
	if ended(s2, 200*time.Millisecond) {
		t.Error("a refused release ended the stream")
	}

	// The setting off is one reason the panel hides: the release is still
	// answered.
	d.Loop.Config.SetBrowserRuntime(false)
	if code := release("vpage", 2); code != http.StatusNoContent {
		t.Errorf("release with the browser off = %d, want 204", code)
	}
	if !ended(s2, 5*time.Second) {
		t.Error("the stream is still open after its release with the browser off")
	}
}
