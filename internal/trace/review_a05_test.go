package trace

import (
	"testing"
)

// Write called after Close silently re-opens w.file and leaks the open file handle.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestARecordAfterCloseOpensNoFile(t *testing.T) {
	dir := t.TempDir()
	w, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(Record{TraceID: "t1", Span: SpanTurnStart, SessionID: "s1"})
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	// Simulate an in-flight goroutine writing after Close().
	w.Write(Record{TraceID: "t1", Span: SpanTurnEnd, SessionID: "s1"})

	w.mu.Lock()
	reopened := w.file != nil
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	w.mu.Unlock()

	if reopened {
		t.Fatalf("Write after Close re-opened w.file and leaked an open file handle")
	}
}
