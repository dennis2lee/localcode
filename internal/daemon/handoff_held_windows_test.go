package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The manifest is removed, and replaced, while the successor has it open
// for a moment: on Windows a file another handle has open cannot be
// removed or replaced until it is closed. A retiring daemon whose last
// publish failed so left its sessions listed, and the successor refused
// to write them while the old process lived. Seen as a sharing violation
// on the Windows runner, in a test that removed the manifest while the
// daemon under test read it.
func TestTheManifestIsPublishedWhileTheSuccessorReadsIt(t *testing.T) {
	d, store, dir := handoffDaemon(t)
	path := filepath.Join(dir, handoffFile)
	hold := func() {
		t.Helper()
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			time.Sleep(200 * time.Millisecond)
			f.Close()
		}()
	}

	// Replaced: a session is owned, and the manifest names it.
	if err := os.WriteFile(path, []byte(`{"pid":1,"sessions":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateSession("S1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if !d.turns.begin("S1", func() {}) {
		t.Fatal("begin")
	}
	hold()
	if err := d.publishOwned(); err != nil {
		t.Fatalf("publish while the manifest was open: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m handoffManifest
	if err := json.Unmarshal(data, &m); err != nil || len(m.Sessions) != 1 {
		t.Fatalf("the manifest is %s (%v), want S1 in it", data, err)
	}

	// Removed: nothing is owned any more.
	d.turns.end("S1")
	hold()
	if err := d.publishOwned(); err != nil {
		t.Fatalf("clear while the manifest was open: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the manifest is still there: %v", err)
	}
}
