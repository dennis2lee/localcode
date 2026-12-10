package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/filelock"
)

// Two settings changed at once both reach the file. Each read the file
// before either wrote it, and the second write dropped the first change
// while both answered "saved".
func TestTwoSettingsSavedAtOnceAreBothKept(t *testing.T) {
	saveTwoAtOnce(t, filepath.Join(t.TempDir(), "config.json"))
}

// The same with a lock file this process cannot open, which the write
// goes on without: within one daemon the writes still take turns.
func TestTwoSettingsSavedAtOnceAreBothKeptWithoutTheLockFile(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, ".config.json.lock")
	if err := os.WriteFile(lock, nil, 0o400); err != nil {
		t.Fatal(err)
	}
	if f, err := os.OpenFile(lock, os.O_RDWR, 0); err == nil {
		f.Close()
		t.Skip("this user can open a read-only file for writing")
	}
	saveTwoAtOnce(t, filepath.Join(dir, "config.json"))
}

func saveTwoAtOnce(t *testing.T, path string) {
	t.Helper()
	for round := range 200 {
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, set := range []func() error{
			func() error { return setBoolInFile(path, "show_thinking", true) },
			func() error { return setBoolInFile(path, "fold_thinking", true) },
		} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = set()
			}()
		}
		close(start)
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("round %d: %v %v", round, errs[0], errs[1])
		}
		raw, _ := os.ReadFile(path)
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if got["show_thinking"] != true || got["fold_thinking"] != true {
			t.Fatalf("round %d: one change was lost: %s", round, raw)
		}
	}
}

// Another process writing the config holds its lock file, and a write
// that cannot get it in time is refused, not made over the other's.
func TestAWriteWaitsForAnotherProcesssLockAndThenRefuses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	release, err := filelock.Hold(filepath.Join(dir, ".config.json.lock"), 0o600, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func(w time.Duration) { configLockWait = w }(configLockWait)
	configLockWait = 100 * time.Millisecond

	err = setBoolInFile(path, "show_thinking", true)
	if err == nil || !strings.Contains(err.Error(), "another localcode") {
		t.Errorf("a write while another process holds the lock: %v", err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "{}\n" {
		t.Errorf("the refused write changed the file: %s", raw)
	}

	release()
	if err := setBoolInFile(path, "show_thinking", true); err != nil {
		t.Fatalf("after the lock was let go: %v", err)
	}
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), `"show_thinking": true`) {
		t.Errorf("after the lock was let go: %s", raw)
	}
	// The lock file stays: the write renames a new file over config.json,
	// so a lock on config.json itself would be a lock on the old file.
	if _, err := os.Stat(filepath.Join(dir, ".config.json.lock")); err != nil {
		t.Errorf("the lock file: %v", err)
	}
}
