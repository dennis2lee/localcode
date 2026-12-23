package session

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"localcode/internal/events"
)

// A log put away while it is being read and written hands out no sequence
// number twice. A read that began before an append could be installed
// after the log had been put away again, and the session went back to the
// number the read had seen: two events with one number, which breaks a
// resume of that session for good.
func TestUnloadingALogBesideItsWritersKeepsTheNumbers(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSession("a", "", "x", true); err != nil {
		t.Fatal(err)
	}
	stop := time.Now().Add(400 * time.Millisecond)
	var wg sync.WaitGroup
	run := func(f func()) {
		wg.Go(func() {
			for time.Now().Before(stop) {
				f()
			}
		})
	}
	for range 3 {
		run(func() {
			if _, err := s.Append("a", events.TypeMessagePartDelta, map[string]any{"text": "x"}); err != nil {
				t.Error(err)
			}
		})
	}
	run(func() {
		if _, err := s.Events("a", 0); err != nil {
			t.Error(err)
		}
	})
	run(func() {
		if _, err := s.LastSeq("a"); err != nil {
			t.Error(err)
		}
	})
	// What Archive does to a log.
	run(func() {
		s.mu.Lock()
		s.sessions["a"].log, s.sessions["a"].loaded = nil, false
		s.mu.Unlock()
		time.Sleep(50 * time.Microsecond)
	})
	wg.Wait()
	s.Close()

	data, err := os.ReadFile(dir + "/a.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	log, last := parseLog(data)
	if lines := bytes.Count(data, []byte("\n")); len(log) != lines || len(log) < 10 {
		t.Fatalf("%d events of %d lines", len(log), lines)
	}
	for i, ev := range log {
		if ev.Seq != uint64(i+1) {
			t.Fatalf("event %d has seq %d; %d events, last seq %d", i+1, ev.Seq, len(log), last)
		}
	}
}

// EventsOnce answers as Events does, and leaves a log that was not in
// memory where it was.
func TestEventsOnceLeavesALogOnDisk(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.CreateSession("a", "", "x", true); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := s.Append("a", events.TypeMessagePartDelta, map[string]any{"text": "x"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, loaded := range []bool{true, false} {
		if !loaded {
			if _, err := s.Archive("a"); err != nil {
				t.Fatal(err)
			}
		}
		evs, err := s.EventsOnce("a")
		if err != nil || len(evs) != 3 || evs[2].Seq != 3 {
			t.Errorf("loaded=%v: %d events, %v", loaded, len(evs), err)
		}
		if got := s.sessions["a"].loaded; got != loaded {
			t.Errorf("loaded=%v became %v", loaded, got)
		}
	}
	if _, err := s.EventsOnce("nobody"); err == nil {
		t.Error("a session that is not there was read")
	}
	// The next append still goes on from the number on disk.
	if ev, err := s.Append("a", events.TypeMessagePartDelta, nil); err != nil || ev.Seq != 4 {
		t.Errorf("append after it: seq %d, %v", ev.Seq, err)
	}
	// And from the number given out, when the file is behind it: a write
	// that failed (a full disk) left the event in memory alone, and the
	// log was then put away.
	if err := os.Truncate(s.sessions["a"].logPath, 0); err != nil {
		t.Fatal(err)
	}
	s.sessions["a"].log, s.sessions["a"].loaded = nil, false
	if ev, err := s.Append("a", events.TypeMessagePartDelta, nil); err != nil || ev.Seq != 5 {
		t.Errorf("append to a file that is behind: seq %d, %v", ev.Seq, err)
	}
}

// DeleteAll beside deletes of single sessions deletes everything.
func TestDeleteAllBesideOtherDeletes(t *testing.T) {
	for range 4 {
		s, err := NewStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for i := range 40 {
			id := "s" + strconv.Itoa(i)
			if _, err := s.CreateSession(id, "", "x", true); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		var wg sync.WaitGroup
		wg.Go(func() {
			for _, id := range ids {
				_ = s.Delete(id)
			}
		})
		if err := s.DeleteAll(); err != nil {
			t.Error(err)
		}
		wg.Wait()
		if n := len(s.AllSessions()); n != 0 {
			t.Fatalf("%d sessions left", n)
		}
	}
}

// A tool's images go to the file, and the log in memory, its readers and
// its subscribers get their kind alone. A store with no file keeps them, as
// does one whose write failed: there is nowhere else to read them from.
func TestAToolsImagesAreLeftOnTheFile(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nthe picture")
	end := func(s *Store) events.Event {
		ev, err := s.Append("a", events.TypeToolEnd, map[string]any{
			"tool_use_id": "c1", "content": "shot",
			"images": []events.Image{{MediaType: "image/png", Data: png}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	kind := func(when string, ev events.Event, whole bool) {
		t.Helper()
		b, _ := json.Marshal(ev.Data["images"])
		if has := bytes.Contains(b, []byte(base64.StdEncoding.EncodeToString(png))); has != whole || !bytes.Contains(b, []byte("image/png")) {
			t.Errorf("%s: images %s", when, b)
		}
	}

	dir := t.TempDir()
	s, _ := NewStore(dir)
	s.CreateSession("a", "", "x", true)
	live, _, unsub, _ := s.Subscribe("a")
	ev := end(s)
	kind("returned", ev, false)
	kind("to a subscriber", <-live, false)
	unsub()
	evs, _ := s.Events("a", 0)
	kind("in memory", evs[0], false)
	whole, err := s.EventsWhole("a")
	if err != nil || len(whole) != 1 {
		t.Fatal(err, len(whole))
	}
	kind("whole", whole[0], true)
	// Every event comes from memory, whatever the file has: one not on it
	// yet included. The file gives only the images.
	s.mu.Lock()
	s.sessions["a"].log = append(s.sessions["a"].log, events.Event{Seq: 2, Type: events.TypeTurnDone})
	s.mu.Unlock()
	if whole, _ := s.EventsWhole("a"); len(whole) != 2 || whole[1].Seq != 2 {
		t.Errorf("whole: %d events", len(whole))
	}
	evs, _ = s.Events("a", 0)
	kind("in memory, after the whole was read", evs[0], false)
	s.Close()

	again, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	evs, _ = again.Events("a", 0)
	kind("read back", evs[0], false)
	whole, _ = again.EventsWhole("a")
	kind("read back whole", whole[0], true)
	if again.sessions["a"].whole == nil {
		t.Error("the start did not keep what it read for the rebuild")
	}
	// What is appended after the start is in it too.
	if _, err := again.Append("a", events.TypeTurnDone, nil); err != nil {
		t.Fatal(err)
	}
	if whole, _ := again.EventsWhole("a"); len(whole) != 2 || whole[1].Type != events.TypeTurnDone {
		t.Errorf("whole after an append: %d events", len(whole))
	}
	if _, err := again.Archive("a"); err != nil {
		t.Fatal(err)
	}
	if again.sessions["a"].whole != nil {
		t.Error("an archive kept what the start read")
	}
	if _, err := again.Retrieve("a"); err != nil {
		t.Fatal(err)
	}
	again.sessions["a"].whole = whole // as the start left it
	again.ForgetWhole()
	if again.sessions["a"].whole != nil {
		t.Error("what the start read is kept after the rebuild")
	}
	whole, _ = again.EventsWhole("a")
	kind("read back whole, from the file", whole[0], true)
	// What a person attaches to a message stays: the transcript draws it.
	if ev, err := again.Append("a", events.TypeUserMessage, map[string]any{
		"text": "look", "images": []events.Image{{MediaType: "image/png", Data: png}},
	}); err != nil {
		t.Fatal(err)
	} else {
		kind("a person's", ev, true)
	}

	if _, err := again.Archive("a"); err != nil {
		t.Fatal(err)
	}
	whole, _ = again.EventsWhole("a")
	kind("archived whole", whole[0], true)
	again.Close()

	none, _ := NewStore("")
	none.CreateSession("a", "", "x", true)
	kind("with no file", end(none), true)

	failing, _ := NewStore(t.TempDir())
	failing.CreateSession("a", "", "x", true)
	failing.sessions["a"].file.Close() // writes fail from here
	kind("when the write failed", end(failing), true)
	if whole, _ := failing.EventsWhole("a"); len(whole) != 1 {
		t.Errorf("whole after a failed write: %d events", len(whole))
	}
}
