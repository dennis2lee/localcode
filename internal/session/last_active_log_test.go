package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"localcode/internal/events"
)

// A store that has been closed writes no session record when work is
// appended to it: a daemon that handed its sessions to another must not
// put back a record the other changed, or one it deleted.
func TestAppendAfterCloseWritesNoRecord(t *testing.T) {
	dir := t.TempDir()
	retiring, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := retiring.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if _, err := retiring.CreateSession("s2", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}

	// Successor daemon loads the same directory.
	successor, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(successor.Close)

	// Retiring daemon closes its store (st.file becomes nil for every session).
	retiring.Close()

	// Successor renames s1 and deletes s2.
	if _, err := successor.SetTitle("s1", "Renamed by successor"); err != nil {
		t.Fatal(err)
	}
	if err := successor.Delete("s2"); err != nil {
		t.Fatal(err)
	}

	// Late work events finish on the retiring daemon after Store.Close().
	if _, err := retiring.Append("s1", events.TypeTurnDone, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := retiring.Append("s2", events.TypeTurnCancelled, nil); err != nil {
		t.Fatal(err)
	}

	// Reload from disk (what the next daemon restart sees).
	restarted, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restarted.Close)

	got1, err := restarted.Get("s1")
	if err != nil {
		t.Fatal(err)
	}
	if got1.Title != "Renamed by successor" {
		t.Errorf("retiring Append after Store.Close() clobbered s1.meta.json on disk: Title = %q, want %q", got1.Title, "Renamed by successor")
	}
	if _, err := os.Stat(filepath.Join(dir, "s2.meta.json")); err == nil {
		t.Errorf("retiring Append after Store.Close() resurrected deleted session s2.meta.json on disk")
	}
}

// The log decides the last activity: a record that says an older time
// (a write of it that failed, one that another daemon made) is corrected
// from the log when the log is read.
func TestTheLogDecidesTheLastActivity(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	turn1, err := s.Append("s1", events.TypeTurnDone, nil)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(5 * time.Millisecond)

	// Simulate a transient write failure on the second turn's meta.json write
	// (the jsonl append itself still succeeds).
	s.writeMeta = func(string, Session) error { return errors.New("disk temporarily full") }
	turn2, err := s.Append("s1", events.TypeTurnDone, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	restored, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restored.Close)

	got, err := restored.Get("s1")
	if err != nil {
		t.Fatal(err)
	}
	if got.LastActiveAt == nil || !got.LastActiveAt.Equal(turn2.Timestamp) {
		t.Errorf("after restart following failed meta write on turn 2: LastActiveAt = %v (turn1=%v), want turn2=%v", got.LastActiveAt, turn1.Timestamp, turn2.Timestamp)
	}
}
