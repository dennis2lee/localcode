package daemon

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A message sent while a conversation is being deleted is refused, as it
// is during an archive. The delete claimed the session the way a turn
// does, so the message was queued for a turn that would never run and
// answered 202.
func TestAMessageDuringADeleteIsRefusedNotQueued(t *testing.T) {
	d := newTestDaemon(t, "http://127.0.0.1:1")
	if _, err := d.Loop.Store.CreateSession("s-del", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	announce := d.turns.onChange
	tried, accepted := false, false
	d.turns.onChange = func(id string, busy bool) {
		// Runs as the delete takes the session, before it removes anything.
		if id == "s-del" && busy && !tried {
			tried = true
			accepted = d.turns.inject(id, "do not lose this", nil)
		}
		if announce != nil {
			announce(id, busy)
		}
	}
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()
	deleteSession(t, srv.URL, "s-del")
	if !tried {
		t.Fatal("the delete never took the session")
	}
	if accepted {
		t.Error("a message sent during the delete was accepted for a turn that never runs")
	}
}

// An upload refused after the parse leaves nothing in the temp directory.
// Go removes the parse's files itself only when the parse fails.
func TestARefusedUploadLeavesNoTempFiles(t *testing.T) {
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	d := newTestDaemon(t, "http://127.0.0.1:1")
	d.UploadsDir = t.TempDir()
	if _, err := d.Loop.Store.CreateSession("s-up", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	// Over the file limit and under the body's, so the parse succeeds,
	// keeps the file on disk, and the size check after it refuses.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "big.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte("x"), maxUploadBytes+100)); err != nil {
		t.Fatal(err)
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/sessions/s-up/uploads", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	d.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d, want 413", w.Code)
	}
	left, _ := filepath.Glob(filepath.Join(tmp, "multipart-*"))
	if len(left) != 0 {
		t.Errorf("the refused upload left %v", left)
	}
	if kept, _ := filepath.Glob(filepath.Join(d.UploadsDir, "*", "big.bin")); len(kept) != 0 {
		t.Errorf("the refused upload was kept: %v", kept)
	}
}

// Apps are turned on only from this computer, and only on a daemon that
// serves this computer alone. The switch is saved, so turned on from a
// phone, or on a daemon that serves other devices, it was on at the next
// start that serves this computer alone. Off is open from anywhere.
func TestAppsAreTurnedOnOnlyHereAndOnlyWhereTheyWork(t *testing.T) {
	h := appsDaemon(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfgPath, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.d.Broker.ConfigPath = cfgPath
	set := func(remote bool, on bool) *httptest.ResponseRecorder {
		body := `{"enabled":false}`
		if on {
			body = `{"enabled":true}`
		}
		r := httptest.NewRequest(http.MethodPost, "/api/settings/apps", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Host = "127.0.0.1"
		r.RemoteAddr = "127.0.0.1:51000"
		if remote {
			r.RemoteAddr = "192.0.2.7:51000"
		}
		w := httptest.NewRecorder()
		h.d.Handler().ServeHTTP(w, r)
		return w
	}
	saved := func() string { raw, _ := os.ReadFile(cfgPath); return string(raw) }

	h.d.Loop.Config.SetAppsRuntime(false)
	if w := set(true, true); w.Code != http.StatusForbidden {
		t.Errorf("on from another computer: %d %s", w.Code, w.Body)
	}
	if h.d.Loop.Config.AppsLive() || strings.Contains(saved(), "apps") {
		t.Errorf("on from another computer took: live=%v saved %s", h.d.Loop.Config.AppsLive(), saved())
	}

	h.d.SetAppsListen("0.0.0.0", false)
	if w := set(false, true); w.Code != http.StatusConflict {
		t.Errorf("on where other devices can reach the daemon: %d %s", w.Code, w.Body)
	}
	if h.d.Loop.Config.AppsLive() || strings.Contains(saved(), "apps") {
		t.Errorf("on where apps cannot work took: live=%v saved %s", h.d.Loop.Config.AppsLive(), saved())
	}
	if w := set(true, false); w.Code != http.StatusOK {
		t.Errorf("off from another computer: %d %s", w.Code, w.Body)
	}

	// The control: here, on a daemon that serves this computer alone.
	h.d.SetAppsListen("127.0.0.1", true)
	if w := set(false, true); w.Code != http.StatusOK || !h.d.Loop.Config.AppsLive() {
		t.Errorf("on from here: %d %s live=%v", w.Code, w.Body, h.d.Loop.Config.AppsLive())
	}
}

// The same two refusals for "/apps on" typed as a message: from another
// device, and on a daemon that serves other devices. The command went
// around the settings route's checks. (Found by review.)
func TestAppsAreTurnedOnByCommandOnlyHereAndOnlyWhereTheyWork(t *testing.T) {
	h := appsDaemon(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfgPath, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.d.Broker.ConfigPath = cfgPath
	h.d.Loop.ConfigPath = cfgPath
	if _, err := h.d.Loop.Store.Get("s1"); err != nil {
		if _, err := h.d.Loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
			t.Fatal(err)
		}
	}
	send := func(remote bool, text string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/api/sessions/s1/messages", strings.NewReader(`{"text":"`+text+`"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Host = "127.0.0.1"
		r.RemoteAddr = "127.0.0.1:51000"
		if remote {
			r.RemoteAddr = "192.0.2.7:51000"
		}
		w := httptest.NewRecorder()
		h.d.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusAccepted {
			t.Fatalf("%s: %d %s", text, w.Code, w.Body)
		}
		deadline := time.Now().Add(5 * time.Second)
		for len(h.d.turns.anyBusy([]string{"s1"})) != 0 {
			if time.Now().After(deadline) {
				t.Fatalf("%s: the turn did not end", text)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	saved := func() string { raw, _ := os.ReadFile(cfgPath); return string(raw) }

	h.d.SetAppsListen("127.0.0.1", true)
	h.d.Loop.Config.SetAppsRuntime(false)
	send(true, "/apps on")
	if h.d.Loop.Config.AppsLive() || strings.Contains(saved(), "apps") {
		t.Errorf("/apps on from another computer took: live=%v saved %s", h.d.Loop.Config.AppsLive(), saved())
	}

	h.d.SetAppsListen("0.0.0.0", false)
	send(false, "/apps on")
	if h.d.Loop.Config.AppsLive() || strings.Contains(saved(), "apps") {
		t.Errorf("/apps on where other devices can reach the daemon took: live=%v saved %s", h.d.Loop.Config.AppsLive(), saved())
	}

	// The control: here, on a daemon that serves this computer alone.
	h.d.SetAppsListen("127.0.0.1", true)
	send(false, "/apps on")
	if !h.d.Loop.Config.AppsLive() {
		t.Error("/apps on from here, on a daemon that serves this computer alone, did not take")
	}
	// Off is open from anywhere.
	send(true, "/apps off")
	if h.d.Loop.Config.AppsLive() {
		t.Error("/apps off from another computer did not take")
	}
}
