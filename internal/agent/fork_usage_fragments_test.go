package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/session"
	"localcode/internal/tools"
)

// A fork's log opens with a copy, and its opening says how many events the
// copy is. A fork made before a finished reply's fragments were collapsed
// in memory has every fragment in its file and in that count, and its log
// in memory has fewer events than the count: skipped by counting, the copy
// ran on into the fork's own calls, and the usage window left them out.
func TestAForksOwnCallsAreCountedWhenItsCopyHasFragments(t *testing.T) {
	dir := t.TempDir()
	store, _, err := session.LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateSession("fork", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	store.Close()

	// The file as a fork before this wrote it.
	type line struct {
		typ  events.Type
		data map[string]any
	}
	lines := []line{
		{events.TypeSessionForked, map[string]any{"from": "src", "copied": 8}},
		// The copy: two calls the source made.
		{events.TypeUserMessage, map[string]any{"text": "hi"}},
		{events.TypeMessagePartDelta, map[string]any{"text": "He"}},
		{events.TypeMessagePartDelta, map[string]any{"text": "l"}},
		{events.TypeMessagePartDelta, map[string]any{"text": "lo"}},
		{events.TypeMessagePartEnd, map[string]any{"text": "Hello"}},
		{events.TypeUsage, map[string]any{"model": "m", "input_tokens": 100, "output_tokens": 10}},
		{events.TypeUsage, map[string]any{"model": "m", "input_tokens": 200, "output_tokens": 20}},
		{events.TypeTurnDone, nil},
		// The fork's own.
		{events.TypeUserMessage, map[string]any{"text": "and?"}},
		{events.TypeMessagePartDelta, map[string]any{"text": "Mo"}},
		{events.TypeMessagePartDelta, map[string]any{"text": "re"}},
		{events.TypeMessagePartEnd, map[string]any{"text": "More"}},
		{events.TypeUsage, map[string]any{"model": "m", "input_tokens": 7, "output_tokens": 3}},
	}
	f, err := os.OpenFile(filepath.Join(dir, "fork.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range lines {
		b, _ := json.Marshal(events.Event{Seq: uint64(i + 1), Session: "fork", Type: l.typ, Timestamp: time.Now().UTC(), Data: l.data})
		f.Write(append(b, '\n'))
	}
	// And a call after the copy under a number the copy had: a log two
	// localcodes wrote to repeats numbers, and the copy is over by then.
	b, _ := json.Marshal(events.Event{Seq: 4, Session: "fork", Type: events.TypeUsage, Timestamp: time.Now().UTC(),
		Data: map[string]any{"model": "late", "input_tokens": 5, "output_tokens": 2}})
	f.Write(append(b, '\n'))
	f.Close()

	store, warnings, err := session.LoadAllFromDisk(dir)
	if err != nil || len(warnings) != 0 {
		t.Fatal(err, warnings)
	}
	defer store.Close()
	loop := New(store, tools.NewRegistry(nil), nil, &config.Config{})
	totals, sessions, unread := loop.usageOfSessions([]string{"fork"}, time.Time{})
	if got := totals["m"]; got.InputTokens != 7 || got.OutputTokens != 3 || sessions != 1 || unread != 0 {
		t.Errorf("the fork's own calls: %+v in %d sessions (%d unread), want 7 in and 3 out in 1", got, sessions, unread)
	}
	if got := totals["late"]; got.InputTokens != 5 || got.OutputTokens != 2 {
		t.Errorf("a call after the copy under one of its numbers: %+v, want 5 in and 2 out", got)
	}
}

// A fork's own call right after the copy, under a number the copy used: a
// log two localcodes wrote to repeats numbers. The copy's numbers go up
// one after another, so the first that does not is past the copy, and it
// is counted with every call after it. Skipped by number alone, it went
// with the copy.
func TestAForksOwnCallUnderOneOfTheCopysNumbersIsCounted(t *testing.T) {
	type line struct {
		seq  uint64
		typ  events.Type
		data map[string]any
	}
	own := func(seq uint64) line {
		return line{seq, events.TypeUsage, map[string]any{"model": "own", "input_tokens": 4, "output_tokens": 2}}
	}
	copied := line{3, events.TypeUsage, map[string]any{"model": "m", "input_tokens": 100, "output_tokens": 10}}
	for name, c := range map[string]struct {
		log   []line
		calls int
	}{
		"right after the whole copy": {[]line{
			{1, events.TypeSessionForked, map[string]any{"from": "src", "copied": 3}},
			{2, events.TypeUserMessage, map[string]any{"text": "hi"}}, copied, {4, events.TypeTurnDone, nil},
			own(3), own(4),
		}, 2},
		// The copy stopped short of its count, and the numbers after the
		// repeated one are still under it.
		"after a copy that stopped short": {[]line{
			{1, events.TypeSessionForked, map[string]any{"from": "src", "copied": 5}},
			{2, events.TypeUserMessage, map[string]any{"text": "hi"}}, copied,
			own(3), own(4), own(5),
		}, 3},
	} {
		dir := t.TempDir()
		store, _, err := session.LoadAllFromDisk(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.CreateSession("fork", "", "general-purpose", true); err != nil {
			t.Fatal(err)
		}
		store.Close()
		f, err := os.OpenFile(filepath.Join(dir, "fork.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range c.log {
			b, _ := json.Marshal(events.Event{Seq: l.seq, Session: "fork", Type: l.typ, Timestamp: time.Now().UTC(), Data: l.data})
			f.Write(append(b, '\n'))
		}
		f.Close()

		store, warnings, err := session.LoadAllFromDisk(dir)
		if err != nil || len(warnings) != 0 {
			t.Fatal(err, warnings)
		}
		loop := New(store, tools.NewRegistry(nil), nil, &config.Config{})
		totals, _, _ := loop.usageOfSessions([]string{"fork"}, time.Time{})
		if got := totals["own"]; got.Calls != c.calls || got.InputTokens != 4*c.calls || got.OutputTokens != 2*c.calls {
			t.Errorf("%s, the fork's own calls: %+v, want %d calls of 4 in and 2 out", name, got, c.calls)
		}
		if got := totals["m"]; got.Calls != 0 {
			t.Errorf("%s: the copy's call was counted: %+v", name, got)
		}
		store.Close()
	}
}
