package tools

import (
	"context"
	"testing"
)

// A forgotten conversation is behind on no file, and no other one is
// touched.
func TestForgetDropsOneConversationsFiles(t *testing.T) {
	type sid struct{}
	g := NewFileGuard(func(ctx context.Context) (string, bool) {
		id, ok := ctx.Value(sid{}).(string)
		return id, ok
	})
	path := t.TempDir() + "/a.txt"
	refused := func(id string) bool {
		release, refusal := g.Hold(context.WithValue(t.Context(), sid{}, id), path)
		release(false)
		return refusal != ""
	}
	for _, id := range []string{"a", "b"} {
		g.Saw(context.WithValue(t.Context(), sid{}, id), path, []byte("what it was"))
	}
	if !refused("a") || !refused("b") {
		t.Fatal("a file that is not as it was read is written over")
	}
	for _, id := range []string{"a", "b"} {
		g.Saw(context.WithValue(t.Context(), sid{}, id), path, []byte("what it was"))
	}
	g.(interface{ Forget(string) }).Forget("a")
	if refused("a") || !refused("b") {
		t.Error("forgetting a is not what it did")
	}
}
