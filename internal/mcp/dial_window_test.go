package mcp

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"localcode/internal/config"
)

// A retry's dial puts the session and its listing into the entry together:
// at no moment does the entry hold a session with no listing on record.
// The dial is held where it compares the tools with the pin file, and the
// entry is watched while it waits. Found in the third v0.184.0 review
// (agy): the session went in before the pin check and the listing after it.
//
// The dial is held by pinCheckProbe. It was held by a FIFO as the pin
// file, which hung the gate's plain lane for ten minutes once: the dial
// stayed in its read of the FIFO after the test had opened, removed and
// closed the writing end.
func TestADialRecordsTheSessionAndItsListingTogether(t *testing.T) {
	srv, _ := newHeldServer(t, nil, nil)
	ctx := context.Background()
	m, _, warnings := Connect(ctx, map[string]config.MCPServerConfig{
		"s": {Type: config.MCPTransportHTTP, URL: srv.URL},
	}, "", nil)
	defer m.Close()
	if len(warnings) != 0 {
		t.Fatalf("connect warnings: %v", warnings)
	}
	m.pinFile = filepath.Join(t.TempDir(), "pins.json")

	held, release := make(chan struct{}), make(chan struct{})
	heldOnce := sync.OnceFunc(func() { close(held) })
	letGo := sync.OnceFunc(func() { close(release) })
	pinCheckProbe = func() { heldOnce(); <-release }
	t.Cleanup(func() { letGo(); pinCheckProbe = nil })

	done := make(chan RetryResult, 1)
	go func() {
		res, _ := m.Retry(ctx, "s")
		done <- res
	}()
	select {
	case <-held:
	case res := <-done:
		t.Fatalf("the retry ended before the pin check: %+v", res.State)
	case <-time.After(30 * time.Second):
		t.Fatal("the retry did not reach the pin check within 30s")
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

	letGo()
	var res RetryResult
	select {
	case res = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the retry did not finish within 30s of the pin check being let go")
	}
	m.mu.Lock()
	e := m.servers["s"]
	ok := e.session != nil && e.tools != nil
	m.mu.Unlock()
	if res.State.Status != StatusConnected || !ok {
		t.Errorf("after the dial: %+v, session and listing both in: %v", res.State, ok)
	}
}
