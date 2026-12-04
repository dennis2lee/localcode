package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A browser that does not open its debugging port by the deadline is
// sampled before it is killed, and the error names the file: a start ran
// out its three minutes once in the gate here, with nothing to say why.
// The browser is a script that only sleeps.
func TestABrowserThatNeverListensIsSampledFirst(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "browser")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexec sleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	p, err := start(ctx, fake, filepath.Join(dir, "profile"), "Default", false)
	if err == nil {
		p.kill()
		t.Fatal("a browser that never listened started")
	}
	if !errors.Is(err, errNoPort) {
		t.Fatalf("the error is %v, want the debugging port's", err)
	}
	_, report, ok := strings.Cut(err.Error(), "what it was doing: ")
	if !ok {
		t.Fatalf("the error names no sample: %v", err)
	}
	t.Cleanup(func() { os.Remove(report) })
	data, rerr := os.ReadFile(report)
	if rerr != nil || !strings.Contains(string(data), "sleep") {
		t.Errorf("the sample %s is %d bytes (%v), want the sleeping process's stacks", report, len(data), rerr)
	}
}
