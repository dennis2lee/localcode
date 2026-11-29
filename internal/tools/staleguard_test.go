package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"localcode/internal/hooks"
)

// The guard on writes to a file that changed since the conversation last
// saw it (staleguard.go, IMPROVEMENTS item 35).

type guardSessionKey struct{}

func inConversation(id string) context.Context {
	return context.WithValue(context.Background(), guardSessionKey{}, id)
}

func guardSessionOf(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(guardSessionKey{}).(string)
	return id, ok && id != ""
}

func guardedRegistry() *Registry {
	r := NewRegistry(func(context.Context, Ask) (bool, error) { return true, nil })
	r.Register(ReadFile{})
	r.Register(WriteFile{})
	r.Register(Edit{})
	r.Files = NewFileGuard(guardSessionOf)
	return r
}

func callTool(t *testing.T, r *Registry, ctx context.Context, name string, args map[string]any) Result {
	t.Helper()
	input, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return r.Call(ctx, name, input, "")
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFixture(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func refusedAsStale(res Result) bool {
	return res.IsError && strings.Contains(res.Content, "changed since this conversation last read it")
}

func TestAWriteToAFileChangedSinceItWasReadIsRefused(t *testing.T) {
	r := guardedRegistry()
	ctx := inConversation("c1")
	path := filepath.Join(t.TempDir(), "notes.txt")
	writeFixture(t, path, "first\n")

	if res := callTool(t, r, ctx, "read_file", map[string]any{"path": path}); res.IsError {
		t.Fatalf("read: %s", res.Content)
	}
	// The person changes it in their editor.
	writeFixture(t, path, "first\nthe person's line\n")

	if res := callTool(t, r, ctx, "write_file", map[string]any{"path": path, "content": "model's version\n"}); !refusedAsStale(res) {
		t.Fatalf("write_file over a changed file was not refused: %+v", res)
	}
	if res := callTool(t, r, ctx, "edit", map[string]any{"path": path, "old_string": "first", "new_string": "1st"}); !refusedAsStale(res) {
		t.Fatalf("edit of a changed file was not refused: %+v", res)
	}
	if got := readFixture(t, path); got != "first\nthe person's line\n" {
		t.Fatalf("a refused write changed the file: %q", got)
	}

	// Read again, and the write goes ahead.
	if res := callTool(t, r, ctx, "read_file", map[string]any{"path": path}); res.IsError {
		t.Fatalf("read again: %s", res.Content)
	}
	if res := callTool(t, r, ctx, "edit", map[string]any{"path": path, "old_string": "first", "new_string": "1st"}); res.IsError {
		t.Fatalf("edit after a read was refused: %s", res.Content)
	}
	if got := readFixture(t, path); got != "1st\nthe person's line\n" {
		t.Fatalf("edit after a read: %q", got)
	}
}

// A file the conversation never read or wrote has no version to be behind.
func TestAFileNeverSeenIsNotRefused(t *testing.T) {
	r := guardedRegistry()
	ctx := inConversation("c1")
	path := filepath.Join(t.TempDir(), "existing.txt")
	writeFixture(t, path, "already here\n")
	if res := callTool(t, r, ctx, "write_file", map[string]any{"path": path, "content": "replaced\n"}); res.IsError {
		t.Fatalf("a write to a file never seen was refused: %s", res.Content)
	}
}

// What the conversation wrote itself is what it has seen: a second write
// is not refused.
func TestItsOwnWritesAreSeen(t *testing.T) {
	r := guardedRegistry()
	ctx := inConversation("c1")
	path := filepath.Join(t.TempDir(), "a.txt")
	for i, content := range []string{"one\n", "two\n"} {
		if res := callTool(t, r, ctx, "write_file", map[string]any{"path": path, "content": content}); res.IsError {
			t.Fatalf("write %d: %s", i, res.Content)
		}
	}
	if res := callTool(t, r, ctx, "edit", map[string]any{"path": path, "old_string": "two", "new_string": "three"}); res.IsError {
		t.Fatalf("an edit after its own write was refused: %s", res.Content)
	}
}

// A formatter run by post_tool_use changes the file after the write. That
// change is this program's own and counts as seen.
func TestAFormattersChangeAfterTheWriteCountsAsSeen(t *testing.T) {
	r := guardedRegistry()
	ctx := inConversation("c1")
	path := filepath.Join(t.TempDir(), "fmt.txt")
	r.Hooks = hooks.Config{hooks.EventPostToolUse: {{Matcher: "write_file", Command: hookWriteCommand(path, "formatted")}}}

	if res := callTool(t, r, ctx, "write_file", map[string]any{"path": path, "content": "raw\n"}); res.IsError {
		t.Fatalf("write: %s", res.Content)
	}
	if got := readFixture(t, path); !strings.Contains(got, "formatted") {
		t.Fatalf("the hook did not run: %q", got)
	}
	r.Hooks = nil
	if res := callTool(t, r, ctx, "write_file", map[string]any{"path": path, "content": "next\n"}); res.IsError {
		t.Fatalf("the write after a formatter's change was refused: %s", res.Content)
	}
}

func TestAFileRemovedSinceItWasReadIsRefused(t *testing.T) {
	r := guardedRegistry()
	ctx := inConversation("c1")
	path := filepath.Join(t.TempDir(), "gone.txt")
	writeFixture(t, path, "x\n")
	callTool(t, r, ctx, "read_file", map[string]any{"path": path})
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	res := callTool(t, r, ctx, "write_file", map[string]any{"path": path, "content": "back\n"})
	if !res.IsError || !strings.Contains(res.Content, "was removed after this conversation last read it") {
		t.Fatalf("a write that would bring back a removed file was not refused: %+v", res)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the refused write made the file: %v", err)
	}
}

// Each conversation has its own version: another's write is a change to
// this one.
func TestAnotherConversationsWriteIsAChange(t *testing.T) {
	r := guardedRegistry()
	a, b := inConversation("a"), inConversation("b")
	path := filepath.Join(t.TempDir(), "shared.txt")
	writeFixture(t, path, "start\n")
	callTool(t, r, a, "read_file", map[string]any{"path": path})
	callTool(t, r, b, "read_file", map[string]any{"path": path})
	if res := callTool(t, r, b, "write_file", map[string]any{"path": path, "content": "b's\n"}); res.IsError {
		t.Fatalf("b's write: %s", res.Content)
	}
	if res := callTool(t, r, a, "write_file", map[string]any{"path": path, "content": "a's\n"}); !refusedAsStale(res) {
		t.Fatalf("a's write over b's was not refused: %+v", res)
	}
	if res := callTool(t, r, b, "write_file", map[string]any{"path": path, "content": "b's again\n"}); res.IsError {
		t.Fatalf("b's second write was refused: %s", res.Content)
	}
}

// One file reached by two names keeps one record.
func TestASymlinkIsTheFileItPointsTo(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.txt")
	link := filepath.Join(dir, "link.txt")
	writeFixture(t, real, "v1\n")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	r := guardedRegistry()
	ctx := inConversation("c1")
	callTool(t, r, ctx, "read_file", map[string]any{"path": link})
	writeFixture(t, real, "v2\n")
	if res := callTool(t, r, ctx, "write_file", map[string]any{"path": real, "content": "v3\n"}); !refusedAsStale(res) {
		t.Fatalf("a change seen through another name was not refused: %+v", res)
	}
}

func TestAnotherCaseIsTheSameFileWhereCaseIsIgnored(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("case is significant on this system's file systems")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "Notes.txt")
	writeFixture(t, path, "v1\n")
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Skipf("this volume is case-sensitive: %v", err)
	}
	r := guardedRegistry()
	ctx := inConversation("c1")
	callTool(t, r, ctx, "read_file", map[string]any{"path": path})
	writeFixture(t, path, "v2\n")
	if res := callTool(t, r, ctx, "write_file", map[string]any{"path": filepath.Join(dir, "notes.txt"), "content": "v3\n"}); !refusedAsStale(res) {
		t.Fatalf("a change seen through another case was not refused: %+v", res)
	}
}

// A call that belongs to no conversation is neither recorded nor refused.
func TestNoConversationNoGuard(t *testing.T) {
	r := guardedRegistry()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "x.txt")
	writeFixture(t, path, "v1\n")
	callTool(t, r, ctx, "read_file", map[string]any{"path": path})
	writeFixture(t, path, "v2\n")
	if res := callTool(t, r, ctx, "write_file", map[string]any{"path": path, "content": "v3\n"}); res.IsError {
		t.Fatalf("refused with no conversation: %s", res.Content)
	}
}

// A write that failed records nothing: the version seen is still the read.
func TestAFailedEditChangesNothingRecorded(t *testing.T) {
	r := guardedRegistry()
	ctx := inConversation("c1")
	path := filepath.Join(t.TempDir(), "e.txt")
	writeFixture(t, path, "alpha\n")
	callTool(t, r, ctx, "read_file", map[string]any{"path": path})
	if res := callTool(t, r, ctx, "edit", map[string]any{"path": path, "old_string": "nowhere", "new_string": "x"}); !res.IsError {
		t.Fatalf("an edit of text that is not there succeeded: %s", res.Content)
	}
	if res := callTool(t, r, ctx, "edit", map[string]any{"path": path, "old_string": "alpha", "new_string": "beta"}); res.IsError {
		t.Fatalf("an edit after a failed one was refused: %s", res.Content)
	}
}

// Two writes to one file go one at a time, from the check to the record.
func TestWritesToOneFileGoOneAtATime(t *testing.T) {
	g := NewFileGuard(guardSessionOf)
	path := filepath.Join(t.TempDir(), "held.txt")
	writeFixture(t, path, "v\n")
	ctx := inConversation("c1")
	release, refusal := g.Hold(ctx, path)
	if refusal != "" {
		t.Fatal(refusal)
	}
	second := make(chan string, 1)
	go func() {
		rel, why := g.Hold(inConversation("c2"), path)
		rel(false)
		second <- why
	}()
	select {
	case why := <-second:
		t.Fatalf("a second write went ahead while the first held the file (%q)", why)
	case <-time.After(100 * time.Millisecond):
	}
	release(false)
	select {
	case <-second:
	case <-time.After(10 * time.Second):
		t.Fatal("the second write never went ahead after the first let go")
	}
}
