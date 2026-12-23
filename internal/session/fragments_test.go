package session

import (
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
// prompts typed into a turn, turns ended in the middle.
func randomLog(r *rand.Rand, n int) [][2]string {
	kinds := []string{user, delta, delta, delta, delta, end, tool, tooln, done,
		string(events.TypeTurnCancelled), string(events.TypeUsage)}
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

// The log held is the same whichever way it got there: appended event by
// event, read at the start, read when somebody first wanted it, read again
// at a takeover. And what is answered from it is what was answered from
// the log with every fragment in it: where a tail starts, and a replay
// from the start.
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
		appended, _ := s.Events("a", 0)
		want := logShape(appended)
		check := func(how string, evs []events.Event, err error) {
			t.Helper()
			if err != nil {
				t.Fatalf("round %d, %s: %v", round, how, err)
			}
			if got := logShape(evs); !slices.Equal(got, want) {
				t.Fatalf("round %d, %s:\n  %s\nappended:\n  %s\nscript: %q", round, how,
					strings.Join(got, "\n  "), strings.Join(want, "\n  "), script)
			}
		}

		raw, _, err := readLog(filepath.Join(dir, "a.jsonl"))
		if err != nil || len(raw) != len(script) {
			t.Fatalf("round %d: the file holds %d of %d events (%v)", round, len(raw), len(script), err)
		}
		check("the file collapsed whole", events.CollapseFinishedDeltas(slices.Clone(raw)), nil)

		// Put away and wanted again.
		if _, err := s.Archive("a"); err != nil {
			t.Fatal(err)
		}
		evs, err := s.Events("a", 0)
		check("read when first wanted", evs, err)
		// Read again at a takeover.
		if err := s.Reload("a"); err != nil {
			t.Fatal(err)
		}
		evs, err = s.Events("a", 0)
		check("read again", evs, err)
		s.Close()
		// Read at the start.
		restarted, _, err := LoadAllFromDisk(dir)
		if err != nil {
			t.Fatal(err)
		}
		evs, err = restarted.Events("a", 0)
		check("read at the start", evs, err)

		// A tail starts where it did.
		before := rawStore(slices.Clone(raw))
		for n := 1; n <= len(raw)+1; n++ {
			was, err1 := before.TailSince("a", n)
			is, err2 := restarted.TailSince("a", n)
			if err1 != nil || err2 != nil || was != is {
				t.Fatalf("round %d: a tail of %d starts after %d (%v), and started after %d (%v)\nscript: %q", round, n, is, err2, was, err1, script)
			}
		}
		// A replay is the same from the start, and from anywhere else it
		// has the same events but for the fragments of replies that are
		// over, whose text their end carries.
		for since := uint64(0); since <= uint64(len(raw)); since++ {
			was, _ := before.Events("a", since)
			is, _ := restarted.Events("a", since)
			wasSent, isSent := events.CollapseFinishedDeltas(was), events.CollapseFinishedDeltas(is)
			if since == 0 {
				if a, b := logShape(wasSent), logShape(isSent); !slices.Equal(a, b) {
					t.Fatalf("round %d: a replay from the start:\n  %s\nwas:\n  %s", round, strings.Join(b, "\n  "), strings.Join(a, "\n  "))
				}
			}
			lastEnd := func(evs []events.Event) int {
				for i := len(evs) - 1; i >= 0; i-- {
					if evs[i].Type == events.TypeMessagePartEnd {
						return i
					}
				}
				return -1
			}
			rest := func(evs []events.Event) []string {
				var out []events.Event
				over := lastEnd(evs)
				for i, ev := range evs {
					if ev.Type != events.TypeMessagePartDelta || i > over {
						out = append(out, ev)
					}
				}
				return logShape(out)
			}
			if a, b := rest(wasSent), rest(isSent); !slices.Equal(a, b) {
				t.Fatalf("round %d: a replay since %d:\n  %s\nwas:\n  %s\nscript: %q", round, since, strings.Join(b, "\n  "), strings.Join(a, "\n  "), script)
			}
		}
		restarted.Close()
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
