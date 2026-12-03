package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A snapshot past its age is removed, by the time in its name; a newer
// one, the .gitignore beside them and any other file stay.
func TestOldSnapshotsAreRemovedAndNothingElse(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.Local)
	old := snapshotName(now.AddDate(0, 0, -31), 1)
	recent := snapshotName(now.AddDate(0, 0, -29), 1)
	for _, name := range []string{old, recent, ".gitignore", "notes.png", "20200101-000000.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A folder named like a snapshot is not one.
	if err := os.Mkdir(filepath.Join(dir, snapshotName(now.AddDate(-1, 0, 0), 2)), 0o755); err != nil {
		t.Fatal(err)
	}
	if n := PruneSnapshots(dir, now.AddDate(0, 0, -30)); n != 1 {
		t.Errorf("removed %d, want 1", n)
	}
	entries, _ := os.ReadDir(dir)
	left := map[string]bool{}
	for _, e := range entries {
		left[e.Name()] = true
	}
	if left[old] || !left[recent] || !left[".gitignore"] || !left["notes.png"] || !left["20200101-000000.png"] || len(left) != 5 {
		t.Errorf("left %v", left)
	}
	if n := PruneSnapshots(filepath.Join(dir, "missing"), now); n != 0 {
		t.Errorf("a folder that is not there: %d", n)
	}
}

// The sweep covers the working directory of every conversation, an
// archived one's included, the project's and the home one, at the age
// the config names (30 days unless set; zero or below is that default).
func TestTheSweepCoversEveryConversationsSnapshots(t *testing.T) {
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	base := t.TempDir()
	project, home, a, b := filepath.Join(base, "project"), filepath.Join(base, "home"), filepath.Join(base, "a"), filepath.Join(base, "b")
	loop.SetProjectDir(project)
	if _, err := loop.Store.CreateSessionIn("sa", "", "general-purpose", a, true); err != nil {
		t.Fatal(err)
	}
	if _, err := loop.Store.CreateSessionIn("sb", "", "general-purpose", b, true); err != nil {
		t.Fatal(err)
	}
	if _, err := loop.Store.Archive("sb"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	put := func(workdir string, age time.Duration) string {
		t.Helper()
		dir, _ := SnapshotDir(workdir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, snapshotName(now.Add(-age), 1))
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	day := 24 * time.Hour
	var old, kept []string
	for _, w := range []string{project, home, a, b} {
		old = append(old, put(w, 31*day))
		kept = append(kept, put(w, 20*day))
	}
	loop.Config.SnapshotMaxAgeDays = -1
	if loop.SnapshotMaxAgeDays() != 30 {
		t.Fatalf("an age below one is %d days, want the 30-day default", loop.SnapshotMaxAgeDays())
	}
	if n := loop.PruneAllSnapshots(now, home); n != 4 {
		t.Errorf("removed %d, want 4", n)
	}
	for _, p := range old {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s is past its age and still there", p)
		}
	}
	for _, p := range kept {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s is within its age and was removed", p)
		}
	}
	loop.Config.SnapshotMaxAgeDays = 10
	if n := loop.PruneAllSnapshots(now, home); n != 4 {
		t.Errorf("at 10 days removed %d, want the 4 at 20 days", n)
	}
}
