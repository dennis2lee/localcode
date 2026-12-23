package session

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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

// pngOf is an image whose bytes say which it is.
func pngOf(s string) []byte { return []byte("\x89PNG\r\n\x1a\n" + s) }

// imagesOf is the bytes of the images on each tool result of evs, in order:
// nil for one whose images are not there.
func imagesOf(evs []events.Event) []string {
	var out []string
	for _, ev := range evs {
		if ev.Type != events.TypeToolEnd {
			continue
		}
		got := ""
		switch imgs := ev.Data["images"].(type) {
		case []events.Image:
			for _, img := range imgs {
				if len(img.Data) < 8 {
					got += "?"
					continue
				}
				got += string(img.Data[8:])
			}
		case []any:
			for _, it := range imgs {
				m, _ := it.(map[string]any)
				if d, _ := m["data"].(string); d != "" {
					b, _ := base64.StdEncoding.DecodeString(d)
					got += string(b[8:])
				} else {
					got += "-"
				}
			}
		}
		out = append(out, got)
	}
	return out
}

func toolEnd(t *testing.T, s *Store, id string, img string) {
	t.Helper()
	data := map[string]any{"tool_use_id": id, "content": "shot"}
	if img != "" {
		data["images"] = []events.Image{{MediaType: "image/png", Data: pngOf(img)}}
	}
	if _, err := s.Append("a", events.TypeToolEnd, data); err != nil {
		t.Fatal(err)
	}
}

// Every way a log comes into memory leaves a tool's images on the file,
// and every way of reading it whole puts them back: a retrieve after a
// restart, a takeover's re-read, a result glued onto a torn line, a damaged
// log that repeats a seq and an id, and what is appended while the start
// still holds what it read.
func TestEveryWayInLeavesTheImagesOnTheFile(t *testing.T) {
	check := func(when string, s *Store, want ...string) {
		t.Helper()
		evs, _ := s.Events("a", 0)
		for _, got := range imagesOf(evs) {
			if got != "" && strings.Trim(got, "-") != "" {
				t.Errorf("%s: held in memory: %q", when, got)
			}
		}
		whole, err := s.EventsWhole("a")
		if err != nil {
			t.Fatal(err)
		}
		if got := imagesOf(whole); !slices.Equal(got, want) {
			t.Errorf("%s: whole %q, want %q", when, got, want)
		}
	}

	// A retrieve after a restart: the log is first read then.
	dir := t.TempDir()
	s, _ := NewStore(dir)
	s.CreateSession("a", "", "x", true)
	toolEnd(t, s, "c1", "one")
	s.Archive("a")
	s.Close()
	s, _, _ = LoadAllFromDisk(dir)
	s.ForgetWhole()
	if _, err := s.Retrieve("a"); err != nil {
		t.Fatal(err)
	}
	check("retrieved after a restart", s, "one")

	// A takeover's re-read: another store wrote to the file.
	other, _, _ := LoadAllFromDisk(dir)
	other.ForgetWhole()
	toolEnd(t, other, "c2", "two")
	if err := s.Reload("a"); err != nil {
		t.Fatal(err)
	}
	check("re-read", s, "one", "two")
	other.Close()

	// What is appended while the start holds what it read.
	s.Close()
	s, _, _ = LoadAllFromDisk(dir)
	toolEnd(t, s, "c3", "three")
	check("appended before the rebuild", s, "one", "two", "three")
	s.ForgetWhole()
	check("after the rebuild", s, "one", "two", "three")

	// A result glued onto a torn line, in this process and after a restart.
	f, _ := os.OpenFile(filepath.Join(dir, "a.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"seq":9,"session":"a","type":"tool.start","da`)
	f.Close()
	toolEnd(t, s, "c4", "four")
	check("glued", s, "one", "two", "three", "four")
	s.Close()
	s, _, _ = LoadAllFromDisk(dir)
	s.ForgetWhole()
	check("glued, after a restart", s, "one", "two", "three", "four")
	s.Close()

	// A damaged log that repeats a seq and a call's id: each result keeps
	// its own, in the file's order, and one with none gets none.
	dir = t.TempDir()
	line := func(img string) string {
		data := map[string]any{"tool_use_id": "call_0", "content": "x"}
		if img != "" {
			data["images"] = []events.Image{{MediaType: "image/png", Data: pngOf(img)}}
		}
		b, _ := json.Marshal(events.Event{Seq: 1, Session: "a", Type: events.TypeToolEnd, Data: data})
		return string(b) + "\n"
	}
	kindOnly, _ := json.Marshal(events.Event{Seq: 2, Session: "a", Type: events.TypeToolEnd,
		Data: map[string]any{"tool_use_id": "call_1", "images": []any{map[string]any{"media_type": "image/png"}}}})
	kindFirst, _ := json.Marshal(events.Event{Seq: 3, Session: "a", Type: events.TypeToolEnd,
		Data: map[string]any{"tool_use_id": "call_2", "images": []any{map[string]any{"media_type": "image/png"}}}})
	os.WriteFile(filepath.Join(dir, "a.jsonl"), []byte(line("")+line("p1")+line("p2")+string(kindOnly)+"\n"+
		string(kindFirst)+"\n"+strings.Replace(line("p3"), `"seq":1,`, `"seq":3,`, 1)+
		strings.Replace(strings.Replace(line("p3"), `"seq":1,`, `"seq":3,`, 1), "call_0", "call_2", 1)), 0o600)
	meta, _ := json.Marshal(Session{ID: "a", Agent: "x", Visible: true})
	os.WriteFile(filepath.Join(dir, "a.meta.json"), meta, 0o600)
	s, _, _ = LoadAllFromDisk(dir)
	s.ForgetWhole()
	// And one whose kind alone was copied, as a fork of a log whose images
	// could not be put back copies it, gets no image of no bytes.
	check("a repeated seq and id", s, "", "p1", "p2", "-", "-", "p3", "p3")

	// A file that is not there: the images were in it, and nowhere else.
	// Closed first: Windows removes no file a process holds open.
	s.sessions["a"].file.Close()
	if err := os.Remove(filepath.Join(dir, "a.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EventsWhole("a"); err == nil {
		t.Error("the images of a log that is gone were read as none")
	}
	s.Close()
}
