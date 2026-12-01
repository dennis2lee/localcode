//go:build !windows

package mcp

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"localcode/internal/config"
)

// A retry's dial puts the session and its listing into the entry together:
// at no moment does the entry hold a session with no listing on record.
// The dial is held inside the pin check, which reads a FIFO nobody has
// opened for writing, and the entry is watched while it waits. Found in
// the third v0.184.0 review (agy): the session went in before the pin
// check and the listing after it. Not on Windows, which has no FIFO.
func TestADialRecordsTheSessionAndItsListingTogether(t *testing.T) {
	srv, _ := newHeldServer(t, nil, nil)
	fifo := filepath.Join(t.TempDir(), "pins.fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	ctx := context.Background()
	m, _, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 {
		t.Fatalf("connect warnings: %v", warnings)
	}
	m.pinFile = fifo
	done := make(chan RetryResult, 1)
	go func() {
		res, _ := m.Retry(ctx, "s")
		done <- res
	}()

	// The retry's session start, then a while held in the pin check.
	deadline := time.Now().Add(10 * time.Second)
	for srv.attempts.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if srv.attempts.Load() < 2 {
		t.Fatal("the retry never started a session")
	}
	watch := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(watch) {
		m.mu.Lock()
		e := m.servers["s"]
		torn := e.session != nil && e.tools == nil
		m.mu.Unlock()
		if torn {
			t.Fatal("the entry held a session with no listing on record during the dial")
		}
		time.Sleep(2 * time.Millisecond)
	}

	// Let the pin check read EOF, and write a plain file after it.
	if w, err := os.OpenFile(fifo, os.O_WRONLY, 0); err == nil {
		_ = os.Remove(fifo)
		_ = w.Close()
	}
	res := <-done
	m.mu.Lock()
	e := m.servers["s"]
	ok := e.session != nil && e.tools != nil
	m.mu.Unlock()
	if res.State.Status != StatusConnected || !ok {
		t.Errorf("after the dial: %+v, session and listing both in: %v", res.State, ok)
	}
}
