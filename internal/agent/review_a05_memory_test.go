package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localcode/internal/config"
	"localcode/internal/memory"
	"localcode/internal/tools"
)

// MemorySaveTool.Execute runs LooksSecret BEFORE Sanitize strips invisible format/control
// characters, so inserting a zero-width space (\u200b) or NUL (\x00) inside a secret bypasses
// both pattern detection and KnownSecrets and writes the exact plaintext secret to disk.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestASecretWithAnInvisibleCharacterIsNotSaved(t *testing.T) {
	loop, sid := testLoop(t, "")
	cfg := withMemory(t, loop)
	const realKey = "super-configured-secret-key-987654"
	cfg.KnownSecrets = func() []string { return []string{realKey} }

	// 1. Pattern-matched API key with a single zero-width space inserted.
	in1 := `{"scope":"project","name":"api-note","content":"key is sk-\u200bant-api03-12345678901234567890123456"}`
	out1, isErr1 := memCall(t, loop, sid, MemorySaveTool{loop}, in1)
	if !isErr1 {
		raw, _ := os.ReadFile(filepath.Join(cfg.ProjectDir, "api-note.md"))
		t.Errorf("secret pattern bypassed with ZWSP! tool output=%q\nfile written on disk:\n%s", out1, raw)
	}

	// 2. Configured KnownSecret with a single zero-width space inserted.
	in2 := `{"scope":"project","name":"cfg-note","content":"header value: super-configured-\u200bsecret-key-987654"}`
	out2, isErr2 := memCall(t, loop, sid, MemorySaveTool{loop}, in2)
	if !isErr2 {
		raw, _ := os.ReadFile(filepath.Join(cfg.ProjectDir, "cfg-note.md"))
		t.Errorf("KnownSecrets bypassed with ZWSP! tool output=%q\nfile written on disk:\n%s", out2, raw)
	}

	// 3. Session scope secret bypassed with ZWSP.
	in3 := `{"scope":"session","name":"sess-secret","content":"sk-\u200bant-api03-12345678901234567890123456"}`
	out3, isErr3 := memCall(t, loop, sid, MemorySaveTool{loop}, in3)
	if !isErr3 {
		notes := loop.sessionNotesOf(sid)
		t.Errorf("session secret guard bypassed with ZWSP! tool output=%q, stored session notes=%+v", out3, notes)
	}
}

// Permission deny rules for memory_save and memory_forget are bypassed by:
// 1. Unnormalized note names (e.g. "Prefers_Tabs" or "prefers-tabs.md" vs deny rule "user:prefers-tabs")
// 2. Omitting "scope" on memory_forget (subject ":important-note" bypasses deny rule "project:*").
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestAMemoryRuleHoldsForEverySpellingOfTheName(t *testing.T) {
	loop, sid := testLoop(t, "")
	cfg := withMemory(t, loop)

	// Seed existing user and project notes.
	if _, err := loop.userStore().Save(memory.Entry{Name: "prefers-tabs", Type: memory.TypeUser, Body: "tabs"}, nil, cfg.now()); err != nil {
		t.Fatal(err)
	}
	if _, err := loop.projectStore(sid).Save(memory.Entry{Name: "important-note", Type: memory.TypeProject, Body: "keep this"}, nil, cfg.now()); err != nil {
		t.Fatal(err)
	}

	// Configure explicit deny rules for user:prefers-tabs (save & forget) and project:* (forget).
	loop.Config = &config.Config{
		Permissions: map[string]config.ToolPermission{
			"memory_save": {
				Rules: []config.PermissionRule{
					{Match: "*", Decision: config.DecisionAllow},
					{Match: "user:prefers-tabs", Decision: config.DecisionDeny},
				},
			},
			"memory_forget": {
				Rules: []config.PermissionRule{
					{Match: "*", Decision: config.DecisionAllow},
					{Match: "user:prefers-tabs", Decision: config.DecisionDeny},
					{Match: "project:*", Decision: config.DecisionDeny},
				},
			},
		},
	}

	reg := tools.NewRegistry(func(context.Context, tools.Ask) (bool, error) { return true, nil })
	for _, tl := range NewMemoryTools(loop) {
		reg.Register(tl)
	}
	reg.Resolver = tools.ComposeResolver(func(ctx context.Context, tool, subject string, static bool) tools.Decision {
		return tools.Decision(loop.Config.ResolvePermissionFor(ctx, tool, subject, static))
	}, tools.Policy{
		SkipAll:        func(context.Context) bool { return false },
		SkipTools:      func(context.Context) bool { return false },
		OutsideAllowed: func(context.Context, tools.OutsideClass) bool { return false },
	})

	ctx := WithSessionID(context.Background(), sid)

	// Bypass 1: memory_save with unnormalized name "Prefers_Tabs" overwrites denied "user:prefers-tabs".
	res1 := reg.Call(ctx, "memory_save", json.RawMessage(`{"scope":"user","name":"Prefers_Tabs","content":"spaces"}`), "")
	if !res1.IsError || !strings.Contains(strings.ToLower(res1.Content), "denied") {
		raw, _ := os.ReadFile(filepath.Join(memory.UserDir(cfg.Home), "prefers-tabs.md"))
		t.Errorf("deny rule user:prefers-tabs on memory_save bypassed via Prefers_Tabs! res=%+v\nfile:\n%s", res1, raw)
	}

	// Bypass 2: memory_forget with unnormalized name "prefers-tabs.md" forgets denied "user:prefers-tabs".
	res2 := reg.Call(ctx, "memory_forget", json.RawMessage(`{"scope":"user","name":"prefers-tabs.md"}`), "")
	if !res2.IsError || !strings.Contains(strings.ToLower(res2.Content), "denied") {
		t.Errorf("deny rule user:prefers-tabs on memory_forget bypassed via prefers-tabs.md! res=%+v", res2)
	}

	// Bypass 3: memory_forget with omitted scope forgets denied "project:important-note" (subject is ":important-note").
	res3 := reg.Call(ctx, "memory_forget", json.RawMessage(`{"name":"important-note"}`), "")
	if !res3.IsError || !strings.Contains(strings.ToLower(res3.Content), "denied") {
		t.Errorf("deny rule project:* on memory_forget bypassed by omitting scope! res=%+v", res3)
	}
}
