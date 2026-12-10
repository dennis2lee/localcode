package hooks

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"
)

// A04 review. fail_closed is documented to block "a hook that times out or
// cannot be started". Every hook is started through the shell, so a hook
// whose program is not there is the shell exiting 127, which is never
// exec.ErrNotFound, and a hook whose directory is gone is a chdir error,
// which is not either. Both let the action through.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA04AFailClosedHookThatCannotStartBlocks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()

	t.Run("the hook's program does not exist", func(t *testing.T) {
		cfg := Config{EventPreToolUse: {{
			Matcher: "bash", Command: filepath.Join(dir, "scan-for-secrets.sh"), FailClosed: true,
		}}}
		out := RunOutcome(context.Background(), cfg, EventPreToolUse, dir, map[string]any{"tool_name": "bash"})
		t.Logf("blocked=%v reason=%q warnings=%v", out.Blocked, out.Reason, out.Warnings)
		if !out.Blocked {
			t.Errorf("a fail_closed hook whose program does not exist let the action through")
		}
	})

	t.Run("the hook is not executable", func(t *testing.T) {
		cfg := Config{EventPreToolUse: {{
			Matcher: "bash", Command: "./", FailClosed: true,
		}}}
		out := RunOutcome(context.Background(), cfg, EventPreToolUse, dir, map[string]any{"tool_name": "bash"})
		t.Logf("blocked=%v reason=%q warnings=%v", out.Blocked, out.Reason, out.Warnings)
		if !out.Blocked {
			t.Errorf("a fail_closed hook the shell could not execute let the action through")
		}
	})

	t.Run("the workspace the hook runs in is gone", func(t *testing.T) {
		cfg := Config{EventPreToolUse: {{
			Matcher: "bash", Command: "exit 2", FailClosed: true,
		}}}
		gone := filepath.Join(dir, "deleted-workspace")
		out := RunOutcome(context.Background(), cfg, EventPreToolUse, gone, map[string]any{"tool_name": "bash"})
		t.Logf("blocked=%v reason=%q warnings=%v", out.Blocked, out.Reason, out.Warnings)
		if !out.Blocked {
			t.Errorf("a fail_closed hook that could not be started (its directory does not exist) let the action through")
		}
	})
}
