package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/provider"
	"localcode/internal/session"
	"localcode/internal/tools"
)

// Adding up every conversation's usage, and reading an archived one with
// session_read, leaves an archived log on disk. Both kept what they read:
// one look at the usage window held the whole shelf in memory until the
// daemon stopped.
//
// Seen from outside the store by writing a line to the file after the
// read: a log that is in memory does not show it.
func TestReadingAnArchivedConversationOnceDoesNotKeepIt(t *testing.T) {
	dir := t.TempDir()
	store, err := session.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	l := New(store, tools.NewRegistry(nil), map[string]provider.Provider{}, &config.Config{})

	line := func(seq string) []byte {
		return []byte(`{"seq":` + seq + `,"session":"old","type":"turn.done","timestamp":"2026-01-01T00:00:00Z"}` + "\n")
	}
	for _, c := range []struct {
		name string
		read func()
	}{
		{"usage", func() {
			w, _ := parseUsageWindow("all", time.Now())
			if totals, _, unread := l.usageAcross(w); totals["m"].InputTokens != 10 || unread != 0 {
				t.Errorf("usage: %+v, %d unread: the archived conversation was not counted", totals, unread)
			}
		}},
		{"session_read", func() {
			res := NewSessionReadTool(l).Execute(t.Context(), []byte(`{"session":"old"}`))
			if res.IsError {
				t.Errorf("session_read: %s", res.Content)
			}
		}},
	} {
		if _, err := store.CreateSession("old", "", "general-purpose", true); err != nil {
			t.Fatal(err)
		}
		store.Append("old", events.TypeUserMessage, map[string]any{"text": "hello"})
		store.Append("old", events.TypeUsage, map[string]any{"model": "m", "input_tokens": 10, "output_tokens": 1})
		if _, err := store.Archive("old"); err != nil {
			t.Fatal(err)
		}
		c.read()
		f, err := os.OpenFile(filepath.Join(dir, "old.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(line("3"))
		f.Close()
		if evs, err := store.Events("old", 0); err != nil || len(evs) != 3 {
			t.Errorf("%s: %d events after the file grew (%v): the log was kept in memory", c.name, len(evs), err)
		}
		if err := store.Delete("old"); err != nil {
			t.Fatal(err)
		}
	}
}
