package session

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"localcode/internal/events"
)

// Torn last line followed by Append + restart loses the newly appended event.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestAnEventAppendedToATornLineSurvivesTheRestart(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "s1.meta.json"), []byte(`{"id":"s1","visible":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Simulate crash mid-write on event 2 (no trailing newline).
	torn := `{"seq":1,"session":"s1","type":"message.user","data":{"text":"before crash"}}` + "\n" + `{"seq":2,"session":"s1","typ`
	if err := os.WriteFile(filepath.Join(dir, "s1.jsonl"), []byte(torn), 0o600); err != nil {
		t.Fatal(err)
	}

	s1, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	ev2, err := s1.Append("s1", events.TypeUserMessage, map[string]any{"text": "first message after recovery"})
	if err != nil {
		s1.Close()
		t.Fatalf("Append: %v", err)
	}
	if ev2.Seq != 2 {
		s1.Close()
		t.Fatalf("ev2.Seq = %d, want 2", ev2.Seq)
	}
	ev3, err := s1.Append("s1", events.TypeTurnDone, nil)
	if err != nil {
		s1.Close()
		t.Fatalf("Append ev3: %v", err)
	}
	s1.Close()

	// Next restart must still see ev2 and ev3, not lose ev2 to concatenation onto the torn line.
	s2, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	evs, err := s2.Events("s1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 3 {
		raw, _ := os.ReadFile(filepath.Join(dir, "s1.jsonl"))
		t.Fatalf("after second restart restored %d events (want 3, including seq=%d and seq=%d); raw log:\n%s",
			len(evs), ev2.Seq, ev3.Seq, raw)
	}
}

// Retrieve returns a Session whose maps share backing storage with live store state,
// causing a data race under -race when read concurrently with SetEffort/SetSessionProfile/SetMCPEnabled.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestRetrieveReturnsADetachedCopy(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if _, err := s.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetEffort("s1", "model-a", "high"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSessionProfile("s1", "general-purpose", "prof-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMCPEnabled("s1", "github", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Archive("s1"); err != nil {
		t.Fatal(err)
	}

	got, err := s.Retrieve("s1")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_, _ = s.SetEffort("s1", "model-b", "low")
			_, _ = s.SetEffort("s1", "model-b", "")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			for k, v := range got.Efforts {
				_ = k + v
			}
		}
	}()
	wg.Wait()

	// Also verify directly that mutating the store does not mutate the returned copy.
	if _, err := s.SetEffort("s1", "model-c", "xhigh"); err != nil {
		t.Fatal(err)
	}
	if got.Efforts["model-c"] != "" {
		t.Fatalf("Retrieve returned a Session sharing live Efforts map: got.Efforts[\"model-c\"] = %q, want empty", got.Efforts["model-c"])
	}
}

// Retrieve fails partway through renumberLocked after writing the retrieved session's
// unarchived metadata to disk, leaving disk saying active while memory says archived.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestAFailedRetrieveLeavesTheFilesArchived(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if _, err := s.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSession("s2", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Archive("s1"); err != nil {
		t.Fatal(err)
	}

	// Allow the first write (s1, unarchived) to hit disk, then fail on the second write (s2).
	injected := errors.New("disk full on second meta write")
	writes := 0
	s.writeMeta = func(d string, meta Session) error {
		writes++
		if writes == 2 {
			return injected
		}
		return writeSessionMeta(d, meta)
	}

	if _, err := s.Retrieve("s1"); !errors.Is(err, injected) {
		t.Fatalf("Retrieve err = %v, want %v", err, injected)
	}

	// Memory says s1 is still archived.
	inMem, err := s.Get("s1")
	if err != nil {
		t.Fatal(err)
	}
	if inMem.ArchivedAt == nil {
		t.Fatalf("in-memory s1 was not rolled back to archived")
	}

	// Disk must agree with memory after restart.
	s.Close()
	reloaded, _, err := LoadAllFromDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()

	onDisk, err := reloaded.Get("s1")
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.ArchivedAt == nil {
		t.Fatalf("after failed Retrieve, s1 on disk has ArchivedAt=nil (resurrected as active, Order=%d) while memory rolled back to archived", onDisk.Order)
	}
}

// Events/EventsBack/TailSince call loadDeferred outside s.mu and do not re-check st.loaded
// after acquiring s.mu, so a concurrent Archive causes Events to return 0 events.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestEventsDuringAnArchiveReadTheWholeLog(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if _, err := s.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err := s.Append("s1", events.TypeUserMessage, map[string]any{"text": "hi"}); err != nil {
			t.Fatal(err)
		}
	}

	// Repeatedly archive and retrieve in one goroutine while reading Events in another.
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			_, _ = s.Archive("s1")
			_, _ = s.Retrieve("s1")
		}
	}()

	emptyCount := 0
	for i := 0; i < 2000; i++ {
		evs, err := s.Events("s1", 0)
		if err != nil {
			close(stop)
			wg.Wait()
			t.Fatalf("Events: %v", err)
		}
		if len(evs) != 5 {
			emptyCount++
			break
		}
	}
	close(stop)
	wg.Wait()

	if emptyCount > 0 {
		t.Fatalf("Events returned wrong event count (%d failure(s)) during concurrent Archive/Retrieve; expected always 5 events", emptyCount)
	}
}

// Append swallows json.Marshal and file.Write errors and returns nil while leaving nothing on disk.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestAnEventTheLogCannotHoldIsRefused(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if _, err := s.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	// An event that cannot be encoded is refused, and nothing is taken:
	// no seq, no line in memory.
	before, _ := s.LastSeq("s1")
	if _, err := s.Append("s1", events.TypeUserMessage, map[string]any{"bad": math.NaN()}); err == nil {
		t.Errorf("Append with data the log cannot hold returned no error")
	}
	if after, _ := s.LastSeq("s1"); after != before {
		t.Errorf("a refused event took seq %d", after)
	}
	if evs, _ := s.Events("s1", 0); len(evs) != 0 {
		t.Errorf("a refused event is in memory: %v", evs)
	}

	// A write that fails keeps the event in memory, as a closed log does,
	// and says so once.
	s.mu.Lock()
	_ = s.sessions["s1"].file.Close()
	s.mu.Unlock()
	if _, err := s.Append("s1", events.TypeUserMessage, map[string]any{"text": "kept"}); err != nil {
		t.Fatalf("Append after a failed write: %v", err)
	}
	s.mu.Lock()
	warned := s.warnedWrite
	s.mu.Unlock()
	if !warned {
		t.Errorf("a failed log write was not reported")
	}
}

// LoadAllFromDisk uses filepath.Glob(filepath.Join(dir, "*.meta.json")), which breaks when
// dir contains glob metacharacters like '[' or ']'.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestADirectoryWithBracketsLoadsItsSessions(t *testing.T) {
	base := t.TempDir()
	// Brackets [1] in path: filepath.Glob interprets [1] as a character class matching '1', not '[1]'.
	dirBrackets := filepath.Join(base, "proj[1]", "sessions")
	s, err := NewStore(dirBrackets)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSession("s1", "", "general-purpose", true); err != nil {
		s.Close()
		t.Fatal(err)
	}
	s.Close()

	loaded, _, err := LoadAllFromDisk(dirBrackets)
	if err != nil {
		t.Fatalf("LoadAllFromDisk(%q) error: %v", dirBrackets, err)
	}
	defer loaded.Close()
	if len(loaded.AllSessions()) != 1 {
		t.Errorf("LoadAllFromDisk(%q) loaded %d sessions, want 1", dirBrackets, len(loaded.AllSessions()))
	}

	// Unclosed bracket '[' causes filepath.ErrBadPattern.
	dirBad := filepath.Join(base, "proj[unclosed", "sessions")
	s2, err := NewStore(dirBad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s2.CreateSession("s2", "", "general-purpose", true); err != nil {
		s2.Close()
		t.Fatal(err)
	}
	s2.Close()

	if loaded2, _, err := LoadAllFromDisk(dirBad); err != nil {
		t.Errorf("LoadAllFromDisk(%q) failed with glob error: %v", dirBad, err)
	} else {
		loaded2.Close()
	}
}

// Delete removes the session from memory before disk cleanup and aborts before removing .meta.json
// when .jsonl removal fails, leaving the session un-deletable in memory yet resurrecting on restart.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestADeleteWhoseLogIsHeldDoesNotComeBack(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if _, err := s.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	// Replace s1.jsonl with a non-empty directory so os.Remove(s1.jsonl) fails (simulating a locked file on Windows).
	s.mu.Lock()
	_ = s.sessions["s1"].file.Close()
	s.sessions["s1"].file = nil
	s.mu.Unlock()
	jsonlPath := filepath.Join(dir, "s1.jsonl")
	if err := os.Remove(jsonlPath); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(jsonlPath, "blocker"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := s.Delete("s1"); err == nil {
		t.Fatalf("expected Delete to fail removing non-empty s1.jsonl")
	}

	// After Delete failed, either s1 is still in memory so Delete can be retried, OR s1.meta.json was removed.
	_, getErr := s.Get("s1")
	_, metaStatErr := os.Stat(filepath.Join(dir, "s1.meta.json"))
	if getErr != nil && metaStatErr == nil {
		t.Fatalf("after failed Delete: s1 is gone from memory (Get err=%v, cannot retry Delete) yet s1.meta.json remains on disk and resurrects on restart", getErr)
	}
}
