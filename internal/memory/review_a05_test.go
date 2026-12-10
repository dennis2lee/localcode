package memory

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Two archive operations for the same note at the same timestamp overwrite the first archived copy.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestTwoCopiesArchivedAtOneInstantAreBothKept(t *testing.T) {
	dir := t.TempDir()
	st := Store{Dir: dir, Scope: ScopeProject, Limits: ProjectLimits}
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

	if _, err := st.Save(Entry{Name: "build", Type: TypeProject, Body: "version 1"}, nil, now); err != nil {
		t.Fatal(err)
	}
	// Replace with version 2 at the same timestamp (e.g., coarse Windows clock tick).
	if _, err := st.Save(Entry{Name: "build", Type: TypeProject, Body: "version 2"}, nil, now); err != nil {
		t.Fatal(err)
	}
	// Replace with version 3 at the same timestamp: should keep BOTH version 1 and version 2 in archive.
	if _, err := st.Save(Entry{Name: "build", Type: TypeProject, Body: "version 3"}, nil, now); err != nil {
		t.Fatal(err)
	}

	archived, err := st.ArchivedNotes()
	if err != nil {
		t.Fatal(err)
	}
	if len(archived) != 2 {
		t.Fatalf("archive holds %d copy(ies), want 2 (version 1 was overwritten by version 2 at same timestamp); got: %+v", len(archived), archived)
	}
}

// Restoring an adopted legacy file (Build_Notes) succeeds even when its normalized note (build-notes)
// already exists live in the directory, creating duplicate live notes for the same normalized name.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestAnAdoptedLegacyCopyIsNotRestoredBesideItsNote(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Build_Notes.md"), []byte("legacy build notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := Store{Dir: dir, Scope: ScopeProject, Limits: ProjectLimits}
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

	// Saving build-notes adopts Build_Notes.md into archive/Build_Notes~<stamp>.md.
	if _, err := st.Save(Entry{Name: "build-notes", Type: TypeProject, Body: "new build notes"}, nil, now); err != nil {
		t.Fatal(err)
	}

	// Restoring while build-notes.md is live must be refused rather than creating a duplicate live note.
	if restored, err := st.Restore("build-notes", "", now.Add(time.Second)); err == nil {
		entries, _ := st.Entries()
		t.Fatalf("Restore succeeded (restored %q) while build-notes.md already exists; live entries=%d (%+v)", restored, len(entries), entries)
	}
}

// On case-insensitive filesystems (macOS/Windows), find() returns the lowercased normalized name
// instead of the actual on-disk filename (e.g. Build.md), causing NoteUse to write under the wrong
// key and Forget to leave the hand-written MEMORY.md link behind.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestANoteIsFoundUnderItsNameOnDisk(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Build.md"), []byte("---\nname: Build\ndescription: build steps\nmetadata:\n  type: project\n---\n\nrun make\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "build.md")); err != nil {
		t.Skipf("filesystem is case-sensitive (%s); bug manifests on case-insensitive macOS/Windows", runtime.GOOS)
	}
	if err := os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte("- [Build](Build.md): how to build\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	st := Store{Dir: dir, Scope: ScopeProject, Limits: ProjectLimits}
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

	// Start a session so usage records "Build.md".
	if _, err := st.BeginSession("s0", now, 90); err != nil {
		t.Fatal(err)
	}
	// Read via normalized name "build".
	if _, _, err := st.Read("build", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	u := readUsage(dir)
	if u.Entries["Build.md"] == nil || u.Entries["Build.md"].Uses != 1 {
		t.Errorf("Read(\"build\") did not credit Build.md: usage entries = %+v", u.Entries)
	}

	// Forget via normalized name "build" should also drop "- [Build](Build.md): how to build" from MEMORY.md.
	if _, err := st.Forget("build", now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	idx, _ := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
	if strings.Contains(string(idx), "(Build.md)") {
		t.Errorf("Forget(\"build\") left dangling legacy link to Build.md in MEMORY.md:\n%s", idx)
	}
}

// Cited lowercases text but not note names, so a legacy note name with uppercase letters never matches.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestALegacyNameWithCapitalsIsCited(t *testing.T) {
	got := Cited("I followed Build_Notes when compiling.", []string{"Build_Notes"})
	if len(got) != 1 || got[0] != "Build_Notes" {
		t.Fatalf("Cited returned %v, want [Build_Notes]", got)
	}
}
