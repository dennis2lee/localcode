package daemon

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"localcode/internal/events"
	"localcode/internal/session"
)

// Work in a session writes nothing of its record: the time the list
// shows is read from the log. During an update the daemon finishing a
// turn and the one taking over both write records, and a whole record
// written when a turn ended put back what the other had changed since
// (here the session list's order).
func TestWorkInASessionDoesNotRewriteItsRecord(t *testing.T) {
	// Retiring daemon and successor daemon share one session directory.
	dNew, _, dir := handoffDaemon(t)
	dOldStore := dNew.Loop.Store // create sessions before handover
	if _, err := dOldStore.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if _, err := dOldStore.CreateSession("s2", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}

	// Simulate two separate daemon stores sharing dir:
	// retiring holds the pre-handover state; successor loads from dir with s1 owned by retiring.
	retiringStore, _, err := session.LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(retiringStore.Close)

	// Mark s1 as owned by another live process (handoff manifest).
	writeManifest(t, dir, "s1")
	dNew.NoteTakeover()

	// While retiring is draining s1, a client reorders [s2, s1] on the live successor.
	srv := httptest.NewServer(dNew.Handler())
	defer srv.Close()
	body, _ := json.Marshal(map[string]any{"ids": []string{"s2", "s1"}})
	resp, err := http.Post(srv.URL+"/api/sessions/order", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /api/sessions/order: status %d", resp.StatusCode)
	}
	before, _ := dNew.Loop.Store.Get("s1")
	if before.Order != 2 {
		t.Fatalf("expected successor s1.Order = 2 after reorder, got %d", before.Order)
	}

	// Retiring daemon finishes s1's draining turn and appends turn.done.
	if _, err := retiringStore.Append("s1", events.TypeTurnDone, map[string]any{}); err != nil {
		t.Fatal(err)
	}

	// Retiring daemon releases s1 (removes .handoff.json).
	_ = os.Remove(filepath.Join(dir, ".handoff.json"))

	// Successor takes ownership of s1 (what watchTakeover or the next write does).
	if err := dNew.claimSession("s1"); err != nil {
		t.Fatalf("claimSession(s1): %v", err)
	}

	after, _ := dNew.Loop.Store.Get("s1")
	if after.Order != 2 {
		t.Errorf("retiring daemon's Append(turn.done) clobbered s1's Order written by successor during handover: got Order=%d, want 2", after.Order)
	}
}

// A message sent moves the session's time while its turn is still
// running: the activity announced after the message is in the log
// carries the new time.
func TestAMessageSentAnnouncesTheNewTime(t *testing.T) {
	model, reached, release := heldModelServer(t)
	defer model.Close()
	d := newTestDaemon(t, model.URL)
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()

	if _, err := d.Loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	announced, unsub := d.daemonEvents.subscribe()
	defer unsub()

	body, _ := json.Marshal(map[string]any{"text": "hello"})
	resp, err := http.Post(srv.URL+"/api/sessions/s1/messages", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST messages status = %d", resp.StatusCode)
	}

	// Wait until the model request has been reached (so TypeUserMessage is definitely appended).
	deadline := time.Now().Add(5 * time.Second)
	for reached.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if reached.Load() == 0 {
		release()
		t.Fatal("model server was not reached")
	}
	defer release()

	// The activity that carries the message's time: announced once the
	// message is in the log, within workAnnounceAfter. Waited for on the
	// condition, with room for a loaded machine.
	var sawLastActive bool
	var eventsSeen []map[string]any
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for !sawLastActive {
		select {
		case ev := <-announced:
			if ev.Type == events.TypeSessionActivity && ev.Data["session"] == "s1" {
				eventsSeen = append(eventsSeen, ev.Data)
				if s, _ := ev.Data["last_active_at"].(string); s != "" {
					sawLastActive = true
				}
			}
		case <-timer.C:
			goto done
		}
	}
done:
	sess, _ := d.Loop.Store.Get("s1")
	if sess.LastActiveAt == nil {
		t.Fatalf("expected store LastActiveAt to be set once message was sent")
	}
	if !sawLastActive {
		t.Errorf("no session.activity carried last_active_at after user message was sent while turn is running (store has %v; events seen: %+v)", sess.LastActiveAt, eventsSeen)
	}
}
