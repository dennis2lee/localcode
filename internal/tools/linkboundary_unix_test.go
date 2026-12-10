//go:build !windows

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A FIFO in the searched tree is skipped and named. Opening one with no
// writer blocks in the kernel, where Stop does not reach.
func TestGrepSkipsAFIFO(t *testing.T) {
	ws := t.TempDir()
	fifo := filepath.Join(ws, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("needle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A blocked open is released at the end, so a failure does not leave
	// the goroutine behind.
	t.Cleanup(func() {
		if f, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			f.Close()
		}
	})

	done := make(chan Result, 1)
	go func() {
		ctx := WithWorkingDir(context.Background(), ws)
		done <- Grep{}.Execute(ctx, json.RawMessage(`{"pattern":"needle"}`))
	}()
	select {
	case res := <-done:
		if !strings.Contains(res.Content, "a.txt:1:needle") || !strings.Contains(res.Content, "skipped pipe") {
			t.Errorf("got:\n%s", res.Content)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("grep blocked opening a FIFO")
	}
}

// A check that was stopped or ran out of time did not fail: it has no
// status of its own. Reported as a failed check, the model read a stop
// as broken code.
func TestAStoppedCheckIsNotAFailedCheck(t *testing.T) {
	ws := t.TempDir()
	ctx, cancel := context.WithCancel(WithWorkingDir(context.Background(), ws))
	time.AfterFunc(200*time.Millisecond, cancel)
	res := Check{Command: func() string { return "sleep 30" }}.Execute(ctx, nil)
	if !res.IsError || !strings.Contains(res.Content, "(no exit status: cancelled)") || strings.Contains(res.Content, "failed") {
		t.Errorf("stopped: IsError=%v %q", res.IsError, res.Content)
	}

	res = Check{Command: func() string { return "sleep 30" }, Timeout: 200 * time.Millisecond}.Execute(WithWorkingDir(context.Background(), ws), nil)
	if !res.IsError || !strings.Contains(res.Content, "timeout") || strings.Contains(res.Content, "failed") {
		t.Errorf("timed out: IsError=%v %q", res.IsError, res.Content)
	}

	// The control: a status the command chose is still the answer.
	res = Check{Command: func() string { return "exit 3" }}.Execute(WithWorkingDir(context.Background(), ws), nil)
	if res.IsError || !strings.Contains(res.Content, "failed") {
		t.Errorf("exit 3: IsError=%v %q", res.IsError, res.Content)
	}
}

// A check's output is bounded in memory as bash's is.
func TestACheckKeepsABoundedShareOfItsOutput(t *testing.T) {
	ws := t.TempDir()
	cmd := "head -c 9000000 /dev/zero | tr '\\0' a"
	res := Check{Command: func() string { return cmd }}.Execute(WithWorkingDir(context.Background(), ws), nil)
	if res.IsError {
		t.Fatalf("%.200q", res.Content)
	}
	if len(res.Content) > bashOutputCap+4096 {
		t.Errorf("kept %d bytes of output, cap %d", len(res.Content), bashOutputCap)
	}
}

// A command that exits while something it started still holds the
// output is answered with the shell's own status, not as a failure with
// none.
func TestACommandThatLeavesSomethingRunningKeepsItsStatus(t *testing.T) {
	ws := t.TempDir()
	t.Cleanup(func() {
		for _, name := range []string{"pid1", "pid2"} {
			if b, err := os.ReadFile(filepath.Join(ws, name)); err == nil {
				var pid int
				if _, err := fmt.Sscan(string(b), &pid); err == nil && pid > 0 {
					syscall.Kill(pid, syscall.SIGKILL)
				}
			}
		}
	})
	ctx := WithWorkingDir(context.Background(), ws)
	in, _ := json.Marshal(map[string]string{"command": `sleep 30 & echo $! > pid1; echo started`})
	res := Bash{Timeout: 20 * time.Second}.Execute(ctx, in)
	if res.IsError || !strings.Contains(res.Content, "started") || !strings.Contains(res.Content, "held its output open") {
		t.Errorf("exit 0: IsError=%v %q", res.IsError, res.Content)
	}

	in, _ = json.Marshal(map[string]string{"command": `sleep 30 & echo $! > pid2; exit 4`})
	res = Bash{Timeout: 20 * time.Second}.Execute(ctx, in)
	// A failing status comes back as itself, which it always did.
	if !strings.Contains(res.Content, "(exited with status 4)") {
		t.Errorf("exit 4: IsError=%v %q", res.IsError, res.Content)
	}
}
