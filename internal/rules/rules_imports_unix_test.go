//go:build !windows

package rules

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A device or a pipe is not read at all. A pipe with no writer would hold
// the open, and a device such as /dev/zero never ends.
func TestImportsReadOnlyRegularFiles(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan string, 1)
	go func() { done <- expandImports("@pipe and @/dev/zero", dir, dir, 1) }()
	select {
	case got := <-done:
		if got != "@pipe and @/dev/zero" {
			t.Errorf("%q", got[:min(len(got), 80)])
		}
	case <-time.After(10 * time.Second):
		t.Fatal("an import of a pipe waited for a writer")
	}
}
