package agent

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A very large snapshot_max_age_days keeps every snapshot newer than it,
// fresh ones included. The age as a time.Duration of days overflowed
// past 106,751 days into a negative age, a cutoff in the future, and a
// sweep that removed everything.
func TestAHugeSnapshotAgeKeepsFreshSnapshots(t *testing.T) {
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	base := t.TempDir()
	home := filepath.Join(base, "home")
	loop.SetProjectDir(filepath.Join(base, "project"))
	if _, err := loop.Store.CreateSessionIn("sa", "", "general-purpose", filepath.Join(base, "a"), true); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	put := func(workdir string, at time.Time) string {
		t.Helper()
		dir, err := SnapshotDir(workdir)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, snapshotName(at, 1))
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// Control: a large age that does not overflow keeps a fresh snapshot.
	loop.Config.SnapshotMaxAgeDays = 100000
	fresh := put(filepath.Join(base, "a"), now)
	if n := loop.PruneAllSnapshots(now, home); n != 0 {
		t.Fatalf("at 100000 days removed %d, want 0", n)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("control fresh snapshot was removed: %v", err)
	}
	// Past where a Duration of days overflows, and the largest value.
	for _, days := range []int{200000, math.MaxInt} {
		loop.Config.SnapshotMaxAgeDays = days
		if got := loop.SnapshotMaxAgeDays(); got <= 0 || got > maxSnapshotAgeDays {
			t.Errorf("%d days is kept as %d", days, got)
		}
		fresh2 := put(filepath.Join(base, "a"), now)
		if n := loop.PruneAllSnapshots(now, home); n != 0 {
			t.Errorf("at %d days removed %d, want 0", days, n)
		}
		if _, err := os.Stat(fresh2); err != nil {
			t.Errorf("a snapshot taken now was removed under a %d-day age: %v", days, err)
		}
	}
}
