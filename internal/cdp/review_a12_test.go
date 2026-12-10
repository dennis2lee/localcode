package cdp

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// A browser that stops reading its DevTools socket. A call's write waited
// for good, past its context and holding the connection's lock, and Close
// waited behind it.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12ACallAndACloseDoNotWaitOnABrowserThatStoppedReading(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	wsURL := newWSServer(t, func(s *serverConn) { <-release }) // reads nothing
	c, err := Dial(wsURL)
	if err != nil {
		t.Fatal(err)
	}
	// 16 MiB of commands: more than the socket holds, on every system
	// this was measured on. Each call fails, as nothing answers; what is
	// checked is that it fails by its context.
	payload := map[string]string{"text": strings.Repeat("a", 256<<10)}
	for i := 0; i < 64; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		done := make(chan error, 1)
		go func() { done <- c.Call(ctx, "", "Input.insertText", payload, nil) }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatalf("call %d waited past its 200ms context", i)
		}
		cancel()
	}
	closed := make(chan error, 1)
	go func() { closed <- c.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Errorf("Close: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close waited on a browser that stopped reading")
	}
}

// fill sends commands of 256 KiB to a browser that reads nothing, with
// Go, which returns once each is written, until 64 are sent or one write
// fails. Each send must return within bound.
func fill(t *testing.T, c *Conn, bound time.Duration) error {
	t.Helper()
	payload := map[string]string{"text": strings.Repeat("a", 256<<10)}
	for i := 0; i < 64; i++ {
		sent := make(chan (<-chan error), 1)
		go func() { sent <- c.Go(context.Background(), "", "Input.insertText", payload) }()
		select {
		case ch := <-sent:
			select {
			case err := <-ch:
				if err != nil {
					return fmt.Errorf("send %d: %w", i, err)
				}
			default:
			}
		case <-time.After(bound):
			t.Errorf("send %d with no deadline of its own waited past %s", i, bound)
			return nil
		}
	}
	return nil
}

// A command with no deadline of its own, to a browser that stopped
// reading, held the write and the connection's lock for good. Part of a
// frame written leaves a stream that carries nothing more, so the
// connection ends.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12AWriteWithNoDeadlineOfItsOwnIsBounded(t *testing.T) {
	was := writeTimeout
	writeTimeout = 300 * time.Millisecond
	defer func() { writeTimeout = was }()
	release := make(chan struct{})
	defer close(release)
	c, err := Dial(newWSServer(t, func(s *serverConn) { <-release }))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sendErr := fill(t, c, 3*time.Second)
	select {
	case <-c.done:
	case <-time.After(3 * time.Second):
		t.Errorf("the connection went on after a frame was cut short (the sends ended with %v)", sendErr)
	}
}

// Close, while a write with the full bound is stuck: it is cut short.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12CloseCutsAStuckWriteShort(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	c, err := Dial(newWSServer(t, func(s *serverConn) { <-release }))
	if err != nil {
		t.Fatal(err)
	}
	go fill(t, c, time.Minute)
	time.Sleep(time.Second) // the buffer fills in milliseconds
	closed := make(chan error, 1)
	start := time.Now()
	go func() { closed <- c.Close() }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waited on a stuck write")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("Close took %s behind a stuck write", d)
	}
}
