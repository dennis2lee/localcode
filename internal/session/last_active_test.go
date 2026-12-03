package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"localcode/internal/events"
)

// The time a session list shows is when work last happened: a message
// sent, a turn ended or stopped. Other events (a tool call, a rename,
// a reply streaming) do not move it. After a restart it is read from the
// log.
func TestLastActiveIsTheLastWork(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	created, err := s.CreateSession("s1", "", "general-purpose", true)
	if err != nil {
		t.Fatal(err)
	}
	if created.LastActiveAt != nil || !created.LastActive().Equal(created.CreatedAt) {
		t.Fatalf("a new session: %v, %v", created.LastActiveAt, created.LastActive())
	}
	at := func() time.Time {
		t.Helper()
		got, err := s.Get("s1")
		if err != nil || got.LastActiveAt == nil {
			t.Fatalf("no last activity: %+v %v", got, err)
		}
		return *got.LastActiveAt
	}

	msg, _ := s.Append("s1", events.TypeUserMessage, map[string]any{"text": "hello"})
	if !at().Equal(msg.Timestamp) {
		t.Errorf("after a message: %v, want %v", at(), msg.Timestamp)
	}
	time.Sleep(2 * time.Millisecond)
	s.Append("s1", events.TypeToolStart, map[string]any{"tool": "read_file"})
	s.Append("s1", events.TypeMessagePartDelta, map[string]any{"text": "hi"})
	if !at().Equal(msg.Timestamp) {
		t.Errorf("a tool call or a reply streaming moved it: %v", at())
	}
	done, _ := s.Append("s1", events.TypeTurnDone, nil)
	if !at().Equal(done.Timestamp) {
		t.Errorf("after the turn: %v, want %v", at(), done.Timestamp)
	}
	time.Sleep(2 * time.Millisecond)
	if _, err := s.SetTitle("s1", "a title"); err != nil {
		t.Fatal(err)
	}
	if !at().Equal(done.Timestamp) {
		t.Errorf("a rename moved it: %v", at())
	}

	// After a restart, from the log.
	restored, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restored.Close)
	got, _ := restored.Get("s1")
	if got.LastActiveAt == nil || !got.LastActiveAt.Equal(done.Timestamp) {
		t.Errorf("after a restart: %v", got.LastActiveAt)
	}
}

// A session saved before the field existed gets its time from its log,
// whether the log is read at start or only when the session is opened
// (an archived one).
func TestLastActiveOfAnOlderSessionComesFromItsLog(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	var last time.Time
	for _, id := range []string{"live", "shelved"} {
		if _, err := s.CreateSession(id, "", "general-purpose", true); err != nil {
			t.Fatal(err)
		}
		s.Append(id, events.TypeUserMessage, map[string]any{"text": "hello"})
		ev, _ := s.Append(id, events.TypeTurnDone, nil)
		last = ev.Timestamp
		s.Append(id, events.TypeSessionRenamed, map[string]any{"title": "later"})
	}
	if _, err := s.Archive("shelved"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	// The records as an older localcode wrote them: no last_active_at.
	for _, id := range []string{"live", "shelved"} {
		path := filepath.Join(dir, id+".meta.json")
		raw, _ := os.ReadFile(path)
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		delete(m, "last_active_at")
		raw, _ = json.Marshal(m)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	restored, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restored.Close)
	if got, _ := restored.Get("live"); got.LastActiveAt == nil || got.LastActiveAt.Sub(last).Abs() > time.Second {
		t.Errorf("an older live session: %v, want about %v", got.LastActiveAt, last)
	}
	// Read when opened.
	if _, err := restored.Events("shelved", 0); err != nil {
		t.Fatal(err)
	}
	got, _ := restored.Get("shelved")
	if got.LastActiveAt == nil || got.LastActiveAt.Sub(last).Abs() > time.Second {
		t.Errorf("an older archived session, once opened: %v", got.LastActiveAt)
	}
}
