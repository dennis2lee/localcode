package session

import (
	"bytes"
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
