//go:build !windows

package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"localcode/internal/config"
)

// A retry already dialling when Close runs is refused as stopped, not
// answered with success and a stale connected state. The dial is held
// inside the pin check on a FIFO, as in
// TestADialRecordsTheSessionAndItsListingTogether. Found in the fourth
// v0.184.0 review (muse). Not reachable through RetryMCP, which holds the
// lock "/reset-mcp" and the shutdown take.
func TestARetryDiallingAcrossCloseIsRefusedAsStopped(t *testing.T) {
	bin := buildEchoServer(t)
	fifo := filepath.Join(t.TempDir(), "pins.fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	ctx := context.Background()
	m, _, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Command: bin},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 {
		t.Fatalf("connect warnings: %v", warnings)
	}
	m.pinFile = fifo
	type result struct {
		res RetryResult
		err error
	}
	done := make(chan result, 1)
	go func() {
		res, err := m.Retry(ctx, "s")
		done <- result{res, err}
	}()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		e := m.servers["s"]
		cleared := e.session == nil && e.tools == nil
		m.mu.Unlock()
		if cleared {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	m.mu.Lock()
	e := m.servers["s"]
	cleared := e.session == nil && e.tools == nil
	m.mu.Unlock()
	if !cleared {
		t.Fatal("the retry never cleared the entry")
	}
	w, err := os.OpenFile(fifo, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open fifo reader/writer: %v", err)
	}
	time.Sleep(2 * time.Second)
	m.Close()
	if _, err := w.Write([]byte("{}")); err != nil {
		t.Fatalf("write fifo: %v", err)
	}
	_ = os.Remove(fifo)
	_ = w.Close()
	var got result
	select {
	case got = <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("the retry did not return after the pin check was released")
	}
	if got.err == nil || !strings.Contains(got.err.Error(), "was stopped") {
		t.Errorf("Retry that finished after Close() returned err=%v state=%+v tools=%d warnings=%v; want errClosed",
			got.err, got.res.State, len(got.res.Tools), got.res.Warnings)
	}
	m.mu.Lock()
	sess := m.servers["s"].session
	m.mu.Unlock()
	if sess != nil {
		t.Errorf("closed manager holds session %p after mid-dial Close", sess)
	}
}
