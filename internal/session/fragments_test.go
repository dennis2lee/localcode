package session

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"localcode/internal/events"
)

// logShape is a log as one line an event: its number, its type and its
// text.
func logShape(evs []events.Event) []string {
	out := make([]string, 0, len(evs))
	for _, ev := range evs {
		text, _ := ev.Data["text"].(string)
		out = append(out, strings.TrimSpace(fmt.Sprintf("%d %s %s", ev.Seq, ev.Type, text)))
	}
	return out
}

func appendAll(t *testing.T, s *Store, id string, script ...[2]string) {
	t.Helper()
	for _, step := range script {
		data := map[string]any{}
		if step[1] != "" {
			data["text"] = step[1]
		}
		if _, err := s.Append(id, events.Type(step[0]), data); err != nil {
			t.Fatal(err)
		}
	}
}

const (
	user  = string(events.TypeUserMessage)
	delta = string(events.TypeMessagePartDelta)
	end   = string(events.TypeMessagePartEnd)
	tool  = string(events.TypeToolStart)
	tooln = string(events.TypeToolEnd)
	done  = string(events.TypeTurnDone)
)

// The log in memory holds a finished reply's fragments as a replay sends
// them: none, or one in the place of the first when the reply asked for
// a tool. Each fragment was an event of its own there, 450 bytes for a
// few characters, for as long as the conversation was open: 30,000 of
// them, 14 MB, on eleven conversations. The file keeps every one, a
// reader following the conversation is sent every one, and a reply still
// arriving keeps its own.
func TestAFinishedReplysFragmentsAreNotHeld(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.CreateSession("a", "", "x", true); err != nil {
		t.Fatal(err)
	}
	live, _, unsubscribe, err := s.Subscribe("a")
	if err != nil {
		t.Fatal(err)
	}
	defer unsubscribe()
	appendAll(t, s, "a",
		[2]string{user, "hi"}, [2]string{delta, "He"}, [2]string{delta, "llo"}, [2]string{end, "Hello"},
		[2]string{user, "go"}, [2]string{delta, "I "}, [2]string{delta, "will"}, [2]string{tool}, [2]string{end, "I will"},
		[2]string{tooln}, [2]string{delta, "Do"}, [2]string{delta, "ne"}, [2]string{end, "Done"}, [2]string{done},
		[2]string{user, "more"}, [2]string{delta, "str"}, [2]string{delta, "eam"},
	)
	evs, err := s.Events("a", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"1 message.user hi", "4 message.part.end Hello",
		"5 message.user go", "6 message.part.delta I will", "8 tool.start", "9 message.part.end I will",
		"10 tool.end", "13 message.part.end Done", "14 turn.done",
		"15 message.user more", "16 message.part.delta str", "17 message.part.delta eam",
	}
	if got := logShape(evs); !slices.Equal(got, want) {
		t.Errorf("held in memory:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	// Every fragment went to the reader that was following.
	for seq := uint64(1); seq <= 17; seq++ {
		select {
		case ev := <-live:
			if ev.Seq != seq {
				t.Fatalf("the reader got %d, want %d", ev.Seq, seq)
			}
		default:
			t.Fatalf("the reader was not sent %d", seq)
		}
	}
	// And to the file.
	raw, _, err := readLog(filepath.Join(dir, "a.jsonl"))
	if err != nil || len(raw) != 17 {
		t.Fatalf("the file holds %d events (%v), want 17", len(raw), err)
	}
	// The reply that was arriving ends, and its fragments go.
	appendAll(t, s, "a", [2]string{end, "stream"})
	evs, _ = s.Events("a", 0)
	if got := logShape(evs[len(evs)-2:]); !slices.Equal(got, []string{"15 message.user more", "18 message.part.end stream"}) {
		t.Errorf("after the reply ended: %q", got)
	}
	// A new number follows the file's last, not the count held.
	if ev, err := s.Append("a", events.TypeTurnDone, nil); err != nil || ev.Seq != 19 {
		t.Errorf("the next event is %d (%v), want 19", ev.Seq, err)
	}
}

// randomLog is a conversation's events in an order a daemon would not
// always write: replies with and without tools, ones that never ended,
// prompts typed into a turn, turns ended in the middle, and events of
// other kinds landing inside a reply (a background task reporting, the
// usage of a call).
func randomLog(r *rand.Rand, n int) [][2]string {
	kinds := []string{user, delta, delta, delta, delta, delta, end, tool, tooln, done,
		string(events.TypeTurnCancelled), string(events.TypeUsage), string(events.TypeTaskStatus)}
	script := [][2]string{{user, "first"}}
	for i := 1; i < n; i++ {
		kind := kinds[r.Intn(len(kinds))]
		text := ""
		if kind == delta || kind == end || kind == user {
			text = fmt.Sprintf("t%d ", i)
		}
		script = append(script, [2]string{kind, text})
	}
	return script
}

// rawStore is a store holding evs as they are in the file, every
// fragment an event: what the log in memory was before.
func rawStore(evs []events.Event) *Store {
	next := uint64(0)
	if len(evs) > 0 {
		next = evs[len(evs)-1].Seq
	}
	return &Store{sessions: map[string]*sessionState{"a": {log: evs, loaded: true, nextSeq: next, subs: map[int]*subscriber{}}}}
}

// sent is what a stream is sent of the events after since: collapsed as
// the daemon collapses a backlog, each event as it goes on the wire.
func sent(t *testing.T, s *Store, since uint64) []string {
	t.Helper()
	evs, err := s.Events("a", since)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range events.CollapseFinishedDeltas(evs) {
		b, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(b))
	}
	return out
}

// The log held is the same whichever way it got there: appended event by
// event, read when somebody first wanted it, read again at a takeover,
// read at the start. And a stream is sent, from any event on and for any
// tail, exactly what it was sent when the log held every fragment: a
// reader that resumes inside a finished reply that asked for a tool gets
// the fragments it has not had, joined, where the first of them was.
func TestALogIsHeldTheSameHoweverItGotThere(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for round := 0; round < 150; round++ {
		dir := t.TempDir()
		s, err := NewStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateSession("a", "", "x", true); err != nil {
			t.Fatal(err)
		}
		script := randomLog(r, 20+r.Intn(60))
		appendAll(t, s, "a", script...)
		raw, _, err := readLog(filepath.Join(dir, "a.jsonl"))
		if err != nil || len(raw) != len(script) {
			t.Fatalf("round %d: the file holds %d of %d events (%v)", round, len(raw), len(script), err)
		}
		before := rawStore(slices.Clone(raw))
		appended, _ := s.Events("a", 0)
		want := logShape(appended)
		if got := logShape(events.CollapseFinishedDeltas(slices.Clone(raw))); !slices.Equal(got, want) {
			t.Fatalf("round %d: appended:\n  %s\nthe file collapsed whole:\n  %s", round, strings.Join(want, "\n  "), strings.Join(got, "\n  "))
		}
		check := func(how string, now *Store) {
			t.Helper()
			held, err := now.Events("a", 0)
			if err != nil {
				t.Fatalf("round %d, %s: %v", round, how, err)
			}
			if got := logShape(held); !slices.Equal(got, want) {
				t.Fatalf("round %d, %s holds:\n  %s\nappended:\n  %s\nscript: %q", round, how,
					strings.Join(got, "\n  "), strings.Join(want, "\n  "), script)
			}
			for since := uint64(0); since <= uint64(len(raw)); since++ {
				if was, is := sent(t, before, since), sent(t, now, since); !slices.Equal(was, is) {
					t.Fatalf("round %d, %s: a stream from %d is sent:\n  %s\nand was sent:\n  %s\nscript: %q", round, how, since,
						strings.Join(is, "\n  "), strings.Join(was, "\n  "), script)
				}
			}
			for n := 1; n <= len(raw)+1; n++ {
				was, err1 := before.TailSince("a", n)
				is, err2 := now.TailSince("a", n)
				if err1 != nil || err2 != nil || was != is {
					t.Fatalf("round %d, %s: a tail of %d starts after %d (%v), and started after %d (%v)\nscript: %q", round, how, n, is, err2, was, err1, script)
				}
			}
		}
		check("appended", s)

		// Put away and wanted again.
		if _, err := s.Archive("a"); err != nil {
			t.Fatal(err)
		}
		check("read when first wanted", s)
		// Read again at a takeover.
		if err := s.Reload("a"); err != nil {
			t.Fatal(err)
		}
		check("read again", s)
		// Read at the start: a conversation on the shelf is not.
		if _, err := s.Retrieve("a"); err != nil {
			t.Fatal(err)
		}
		s.Close()
		restarted, _, err := LoadAllFromDisk(dir)
		if err != nil {
			t.Fatal(err)
		}
		restarted.mu.Lock()
		loaded := restarted.sessions["a"].loaded
		restarted.mu.Unlock()
		if !loaded {
			t.Fatalf("round %d: the start did not read the log", round)
		}
		check("read at the start", restarted)
		restarted.Close()
	}
}

// A reader that had some of a finished reply's fragments is sent the
// rest, and a conversation put away holds none of this: not the log, and
// not what its fragments were.
func TestAReplyResumedInsideIsSentTheRestOfItsFragments(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.CreateSession("a", "", "x", true); err != nil {
		t.Fatal(err)
	}
	appendAll(t, s, "a",
		[2]string{user, "go"}, [2]string{delta, "I "}, [2]string{delta, "will "}, [2]string{string(events.TypeTaskStatus)},
		[2]string{delta, "look"}, [2]string{tool}, [2]string{end, "I will look"}, [2]string{tooln}, [2]string{done},
	)
	for since, want := range map[uint64][]string{
		1: {"2 message.part.delta I will look", "4 task.status", "6 tool.start", "7 message.part.end I will look", "8 tool.end", "9 turn.done"},
		2: {"3 message.part.delta will look", "4 task.status", "6 tool.start", "7 message.part.end I will look", "8 tool.end", "9 turn.done"},
		3: {"4 task.status", "5 message.part.delta look", "6 tool.start", "7 message.part.end I will look", "8 tool.end", "9 turn.done"},
		4: {"5 message.part.delta look", "6 tool.start", "7 message.part.end I will look", "8 tool.end", "9 turn.done"},
		5: {"6 tool.start", "7 message.part.end I will look", "8 tool.end", "9 turn.done"},
	} {
		evs, err := s.Events("a", since)
		if err != nil {
			t.Fatal(err)
		}
		if got := logShape(evs); !slices.Equal(got, want) {
			t.Errorf("after %d:\n  %s\nwant:\n  %s", since, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
		}
	}
	held := func() (int, int) {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.sessions["a"].log), len(s.sessions["a"].joined)
	}
	if n, joined := held(); n != 7 || joined != 1 {
		t.Fatalf("holds %d events and the fragments of %d replies, want 7 and 1", n, joined)
	}
	if _, err := s.Archive("a"); err != nil {
		t.Fatal(err)
	}
	if n, joined := held(); n != 0 || joined != 0 {
		t.Errorf("put away, holds %d events and the fragments of %d replies", n, joined)
	}
	if _, err := s.Events("a", 0); err != nil {
		t.Fatal(err)
	}
	s.PutAway()
	if n, joined := held(); n != 0 || joined != 0 {
		t.Errorf("after PutAway, holds %d events and the fragments of %d replies", n, joined)
	}
}

// A log two localcodes wrote to has numbers that do not go up, and a
// reader can then be owed the rest of two replies at once. It is sent
// both.
func TestALogWhoseNumbersDoNotGoUpLosesNoFragment(t *testing.T) {
	ev := func(seq uint64, kind, text string) events.Event {
		e := events.Event{Seq: seq, Session: "a", Type: events.Type(kind)}
		if text != "" {
			e.Data = map[string]any{"text": text}
		}
		return e
	}
	log, joined := collapseLog([]events.Event{
		ev(5, delta, "a1 "), ev(20, delta, "a2"), ev(6, tool, ""), ev(7, end, "a1 a2"),
		ev(8, delta, "b1 "), ev(21, delta, "b2"), ev(9, tool, ""), ev(10, end, "b1 b2"),
	})
	s := &Store{sessions: map[string]*sessionState{"a": {log: log, joined: joined, loaded: true, nextSeq: 21, subs: map[int]*subscriber{}}}}
	evs, err := s.Events("a", 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"20 message.part.delta a2", "21 message.part.delta b2"}
	if got := logShape(evs); !slices.Equal(got, want) {
		t.Errorf("after 10: %q, want %q", got, want)
	}
}

// The start holds a log with images whole until the histories are
// rebuilt, and that copy keeps its fragments: it is the file as read.
func TestTheLogTheStartReadKeepsWhatTheFileHas(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStore(dir)
	s.CreateSession("a", "", "x", true)
	appendAll(t, s, "a", [2]string{user, "hi"}, [2]string{delta, "He"}, [2]string{delta, "llo"}, [2]string{end, "Hello"})
	toolEnd(t, s, "c1", "one")
	s.Close()
	s, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	whole, err := s.EventsWhole("a")
	if err != nil || len(whole) != 5 {
		t.Fatalf("the start's copy has %d events (%v), want the file's 5", len(whole), err)
	}
	if evs, _ := s.Events("a", 0); len(evs) != 3 {
		t.Errorf("the log held has %d events, want 3", len(evs))
	}
	if _, err := os.Stat(filepath.Join(dir, "a.jsonl")); err != nil {
		t.Fatal(err)
	}
}
