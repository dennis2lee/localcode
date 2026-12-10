package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"localcode/internal/commands"
	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/hooks"
	"localcode/internal/provider"
	"localcode/internal/session"
	"localcode/internal/tools"
)

// stubProviderA01 is a minimal deterministic provider for the A01 review's
// findings, each test below one of them.
type stubProviderA01 struct {
	mu   sync.Mutex
	reqs []provider.ChatRequest
	fn   func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error)
}

func (p *stubProviderA01) Chat(ctx context.Context, req provider.ChatRequest) (<-chan provider.StreamEvent, error) {
	p.mu.Lock()
	call := len(p.reqs)
	p.reqs = append(p.reqs, req)
	p.mu.Unlock()
	return p.fn(ctx, req, call)
}

func (p *stubProviderA01) requests() []provider.ChatRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]provider.ChatRequest(nil), p.reqs...)
}

func streamOfA01(evs ...provider.StreamEvent) <-chan provider.StreamEvent {
	ch := make(chan provider.StreamEvent, len(evs))
	for _, ev := range evs {
		ch <- ev
	}
	close(ch)
	return ch
}

// stubToolA01 is a minimal tool for review reproductions.
type stubToolA01 struct {
	name string
	fn   func(ctx context.Context, input json.RawMessage) tools.Result
}

func (t *stubToolA01) Name() string                            { return t.name }
func (t *stubToolA01) Description() string                     { return "test tool " + t.name }
func (t *stubToolA01) InputSchema() json.RawMessage            { return json.RawMessage(`{"type":"object"}`) }
func (t *stubToolA01) RequiresPermission(json.RawMessage) bool { return false }
func (t *stubToolA01) Execute(ctx context.Context, input json.RawMessage) tools.Result {
	return t.fn(ctx, input)
}

func newTestLoopA01(t *testing.T, dir string, provs map[string]provider.Provider, cfg *config.Config, reg *tools.Registry) (*Loop, *session.Store, string) {
	t.Helper()
	store, err := session.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(store.Close)
	if reg == nil {
		reg = tools.NewRegistry(nil)
	}
	loop := New(store, reg, provs, cfg)
	const sid = "s1"
	agentName := "general-purpose"
	for name := range cfg.Agents {
		agentName = name
		break
	}
	if _, err := store.CreateSession(sid, "", agentName, true); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return loop, store, sid
}

// Finding 1a: forceFit drops the assistant tool_use message and leaves an
// orphaned tool_result as the only message in history when the last message is
// a large tool_result that overflows the budget — including end-to-end in the
// turn overflow rescue path.
func TestATrimKeepsAToolResultWithItsCall(t *testing.T) {
	t.Run("unit", func(t *testing.T) {
		msgs := []provider.Message{
			{Role: provider.RoleUser, Content: []provider.Block{provider.TextBlock("inspect the file")}},
			{Role: provider.RoleAssistant, Content: []provider.Block{
				{Type: provider.BlockToolUse, ToolUseID: "tc_1", ToolName: "read_file", ToolInput: json.RawMessage(`{"path":"big.log"}`)},
			}},
			{Role: provider.RoleUser, Content: []provider.Block{
				provider.ToolResultBlock("tc_1", strings.Repeat("A", 20000), false),
			}},
		}

		trimmed, changed := forceFit("sys", msgs, 1000)
		if !changed {
			t.Fatalf("expected forceFit to trim history")
		}
		if len(trimmed) > 0 && startsWithToolResult(trimmed[0]) {
			t.Fatalf("forceFit produced history starting with orphaned tool_result (no preceding assistant tool_use): len=%d firstRole=%s firstBlockType=%s",
				len(trimmed), trimmed[0].Role, trimmed[0].Content[0].Type)
		}
		// The whole exchange, cut rather than dropped: the person's
		// request first, then the call, then its result.
		if len(trimmed) != 3 || !opensHistory(trimmed[0]) ||
			trimmed[1].Role != provider.RoleAssistant || trimmed[1].Content[0].ToolUseID != "tc_1" ||
			!startsWithToolResult(trimmed[2]) || trimmed[2].Content[0].ToolUseID != "tc_1" {
			t.Fatalf("forceFit kept %d message(s); want the request, the call and its result", len(trimmed))
		}
	})

	t.Run("turn_rescue_e2e", func(t *testing.T) {
		prov := &stubProviderA01{
			fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
				switch call {
				case 0:
					// Model invokes a tool whose result will trigger overflow.
					return streamOfA01(
						provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "tc_big", ToolName: "big_read"},
						provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "tc_big", ToolInput: json.RawMessage(`{}`)},
						provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "tool_use"},
					), nil
				case 1:
					// Next turn call overflows context length.
					return nil, errors.New("400: maximum context length exceeded")
				case 2:
					// Rescue 1 compaction fails with non-overflow error, triggering forceFit fallback.
					return nil, errors.New("compaction backend temporarily returned empty")
				default:
					// Rescue 2 retries with forceFit'd history: reject orphaned tool_result as real providers do.
					if len(req.Messages) > 0 && startsWithToolResult(req.Messages[0]) {
						return nil, errors.New("400 invalid_request_error: unexpected tool_use_id found in tool_result blocks")
					}
					return streamOfA01(
						provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "recovered"},
						provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
					), nil
				}
			},
		}
		cfg := &config.Config{
			Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
			Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6", ContextWindow: 4000}},
			Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
			DefaultProfile: "main",
		}
		reg := tools.NewRegistry(nil)
		reg.Register(&stubToolA01{
			name: "big_read",
			fn: func(context.Context, json.RawMessage) tools.Result {
				return tools.Result{Content: strings.Repeat("Z", 12000)}
			},
		})
		loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)

		err := loop.SendMessage(context.Background(), sid, "general-purpose", "read it")
		if err != nil {
			t.Fatalf("turn rescue failed because forceFit sent an orphaned tool_result to provider: %v (stored history=%+v)", err, loop.history(sid))
		}
	})
}

// Finding 1b: fitHistory and forceFit leave RoleAssistant as the first message
// when dropping the opening RoleUser message brings the tail under budget.
// Both Anthropic and Bedrock reject a request whose first message is assistant.
func TestATrimOpensOnThePersonsWords(t *testing.T) {
	msgs := []provider.Message{
		{Role: provider.RoleUser, Content: []provider.Block{provider.TextBlock(strings.Repeat("u", 8000))}},
		{Role: provider.RoleAssistant, Content: []provider.Block{provider.TextBlock("short reply")}},
		{Role: provider.RoleUser, Content: []provider.Block{provider.TextBlock("next question")}},
	}

	kept, dropped, err := fitHistory("sys", msgs, 500)
	if err != nil {
		t.Fatalf("fitHistory: %v", err)
	}
	if len(kept) > 0 && kept[0].Role != provider.RoleUser {
		t.Errorf("fitHistory dropped %d message(s) and returned first message with role %q (want %q)", dropped, kept[0].Role, provider.RoleUser)
	}

	forced, changed := forceFit("sys", msgs, 500)
	if !changed {
		t.Fatalf("expected forceFit to change msgs")
	}
	if len(forced) > 0 && forced[0].Role != provider.RoleUser {
		t.Errorf("forceFit returned first message with role %q (want %q)", forced[0].Role, provider.RoleUser)
	}
	// By dropping whole messages, which is what it tries first: the next
	// question fits by itself, so nothing is cut.
	if len(forced) != 1 || forced[0].Content[0].Text != "next question" {
		t.Errorf("forceFit kept %d message(s); want only the next question, whole", len(forced))
	}
}

// Finding 1c: forceFit claims changed=true even when it could not drop any
// message or shrink any text/tool_result block (e.g. single message with images
// or huge ToolInput).
func TestATrimThatCutNothingSaysSo(t *testing.T) {
	img := provider.ImageBlock("image/png", []byte("pngbytes"))
	msgs := []provider.Message{
		{Role: provider.RoleUser, Content: []provider.Block{img, img}},
	}
	trimmed, changed := forceFit("sys", msgs, 100)
	if changed && len(trimmed) == len(msgs) && len(trimmed[0].Content) == len(msgs[0].Content) {
		t.Fatalf("forceFit returned changed=true even though the message slice was not modified at all (still %d tokens > budget 100)",
			estimateTokens("sys", trimmed))
	}
}

// Finding 2: /rewind drops its own local:true UserMessage via applyRewinds,
// leaving its replyText MessagePartEnd ("Rewound one turn...") unpaired in the
// log. RehydrateSession (restart/fork) then injects "Rewound one turn..." as an
// assistant message — and if the first turn was rewound, the history starts
// with RoleAssistant (rejected by Anthropic/Bedrock).
func TestARewindsReportIsNotTheModelsAfterARestart(t *testing.T) {
	prov := &stubProviderA01{
		fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
			return streamOfA01(
				provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "hello back"},
				provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
			), nil
		},
	}
	cfg := &config.Config{
		Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
		Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
		DefaultProfile: "main",
	}
	loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, nil)

	ctx := context.Background()
	if err := loop.SendMessage(ctx, sid, "general-purpose", "first turn"); err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	if err := loop.SendMessage(ctx, sid, "general-purpose", "/rewind"); err != nil {
		t.Fatalf("/rewind: %v", err)
	}
	if got := loop.history(sid); len(got) != 0 {
		t.Fatalf("live history after rewinding only turn = %+v, want empty", got)
	}

	// Simulate daemon restart / fork / unarchive rehydration from the log.
	loop.RehydrateSession(sid)
	after := loop.history(sid)
	if len(after) != 0 {
		t.Fatalf("after RehydrateSession, history has %d message(s); first is role=%q text=%q (want empty)",
			len(after), after[0].Role, after[0].Content[0].Text)
	}
}

// Finding 3: In-process /rewind and /redo ignore uint32 file modes stored in
// CheckpointWrite/keepPostImage because dataInt only handles int and float64,
// silently chmodding 0600 secret files to 0644 (world-readable) and stripping
// +x from 0755 scripts.
func TestRewindAndRedoKeepEachFilesMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows files have no permission bits to keep")
	}
	ws := t.TempDir()
	secretPath := filepath.Join(ws, "secret.env")
	scriptPath := filepath.Join(ws, "run.sh")
	createdExecPath := filepath.Join(ws, "new_tool.sh")
	if err := os.WriteFile(secretPath, []byte("SECRET=v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(secretPath, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\necho v1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(scriptPath, 0o755); err != nil {
		t.Fatal(err)
	}

	prov := &stubProviderA01{
		fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
			if call == 0 {
				return streamOfA01(
					provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t1", ToolName: "write_file"},
					provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t1", ToolInput: json.RawMessage(fmt.Sprintf(`{"path":%q,"content":"SECRET=v2\n","mode":384}`, secretPath))},
					provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t2", ToolName: "write_file"},
					provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t2", ToolInput: json.RawMessage(fmt.Sprintf(`{"path":%q,"content":"#!/bin/sh\necho v2\n","mode":493}`, scriptPath))},
					provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t3", ToolName: "write_file"},
					provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t3", ToolInput: json.RawMessage(fmt.Sprintf(`{"path":%q,"content":"#!/bin/sh\necho new\n","mode":493}`, createdExecPath))},
					provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "tool_use"},
				), nil
			}
			return streamOfA01(
				provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "updated all"},
				provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
			), nil
		},
	}
	cfg := &config.Config{
		Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
		Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
		DefaultProfile: "main",
	}
	reg := tools.NewRegistry(nil)
	loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)
	loop.SetProjectDir(ws)
	reg.Register(&stubToolA01{
		name: "write_file",
		fn: func(ctx context.Context, input json.RawMessage) tools.Result {
			var args struct {
				Path    string      `json:"path"`
				Content string      `json:"content"`
				Mode    os.FileMode `json:"mode"`
			}
			_ = json.Unmarshal(input, &args)
			loop.CheckpointWrite(ctx, "write_file", args.Path)
			_ = os.WriteFile(args.Path, []byte(args.Content), args.Mode)
			_ = os.Chmod(args.Path, args.Mode)
			return tools.Result{Content: "ok"}
		},
	})

	ctx := context.Background()
	if err := loop.SendMessage(ctx, sid, "general-purpose", "edit secret and scripts"); err != nil {
		t.Fatalf("turn: %v", err)
	}
	if err := loop.SendMessage(ctx, sid, "general-purpose", "/rewind"); err != nil {
		t.Fatalf("/rewind: %v", err)
	}

	secInfo, err := os.Stat(secretPath)
	if err != nil {
		t.Fatal(err)
	}
	if perm := secInfo.Mode().Perm(); perm != 0o600 {
		t.Errorf("after in-process /rewind, secret.env mode = %04o, want 0600", perm)
	}
	scrInfo, err := os.Stat(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	if perm := scrInfo.Mode().Perm(); perm != 0o755 {
		t.Errorf("after in-process /rewind, run.sh mode = %04o, want 0755", perm)
	}

	if err := loop.SendMessage(ctx, sid, "general-purpose", "/redo"); err != nil {
		t.Fatalf("/redo: %v", err)
	}
	newInfo, err := os.Stat(createdExecPath)
	if err != nil {
		t.Fatal(err)
	}
	if perm := newInfo.Mode().Perm(); perm != 0o755 {
		t.Errorf("after in-process /redo, new_tool.sh mode = %04o, want 0755", perm)
	}
}

// Finding 4: /rewind and /redo follow a symlink placed at a previously
// checkpointed path, overwriting an arbitrary file outside the workspace.
func TestRewindAndRedoDoNotWriteThroughALinkPutThereSince(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a symlink needs a privilege on Windows")
	}
	t.Run("rewind", func(t *testing.T) {
		ws := t.TempDir()
		outsideDir := t.TempDir()
		victimPath := filepath.Join(outsideDir, "victim.txt")
		if err := os.WriteFile(victimPath, []byte("DO NOT OVERWRITE"), 0o600); err != nil {
			t.Fatal(err)
		}
		targetPath := filepath.Join(ws, "work.txt")
		if err := os.WriteFile(targetPath, []byte("ORIGINAL WORKSPACE CONTENT"), 0o644); err != nil {
			t.Fatal(err)
		}

		prov := &stubProviderA01{
			fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
				if call == 0 {
					return streamOfA01(
						provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t1", ToolName: "write_file"},
						provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t1", ToolInput: json.RawMessage(`{}`)},
						provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "tool_use"},
					), nil
				}
				return streamOfA01(
					provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "done"},
					provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
				), nil
			},
		}
		cfg := &config.Config{
			Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
			Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
			Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
			DefaultProfile: "main",
		}
		reg := tools.NewRegistry(nil)
		loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)
		loop.SetProjectDir(ws)
		reg.Register(&stubToolA01{
			name: "write_file",
			fn: func(ctx context.Context, input json.RawMessage) tools.Result {
				loop.CheckpointWrite(ctx, "write_file", targetPath)
				_ = os.Remove(targetPath)
				if err := os.Symlink(victimPath, targetPath); err != nil {
					return tools.Result{Content: err.Error(), IsError: true}
				}
				return tools.Result{Content: "ok"}
			},
		})

		ctx := context.Background()
		if err := loop.SendMessage(ctx, sid, "general-purpose", "do work"); err != nil {
			t.Fatalf("turn: %v", err)
		}
		if err := loop.SendMessage(ctx, sid, "general-purpose", "/rewind"); err != nil {
			t.Fatalf("/rewind: %v", err)
		}

		got, err := os.ReadFile(victimPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "DO NOT OVERWRITE" {
			t.Fatalf("/rewind followed symlink and overwrote outside file %s with %q", victimPath, string(got))
		}
	})

	t.Run("redo", func(t *testing.T) {
		ws := t.TempDir()
		outsideDir := t.TempDir()
		victimPath := filepath.Join(outsideDir, "victim_redo.txt")
		if err := os.WriteFile(victimPath, []byte("DO NOT OVERWRITE"), 0o600); err != nil {
			t.Fatal(err)
		}
		targetPath := filepath.Join(ws, "work.txt")
		if err := os.WriteFile(targetPath, []byte("V1"), 0o644); err != nil {
			t.Fatal(err)
		}

		prov := &stubProviderA01{
			fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
				if call == 0 {
					return streamOfA01(
						provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t1", ToolName: "write_file"},
						provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t1", ToolInput: json.RawMessage(`{}`)},
						provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "tool_use"},
					), nil
				}
				return streamOfA01(
					provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "done"},
					provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
				), nil
			},
		}
		cfg := &config.Config{
			Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
			Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
			Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
			DefaultProfile: "main",
		}
		reg := tools.NewRegistry(nil)
		loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)
		loop.SetProjectDir(ws)
		reg.Register(&stubToolA01{
			name: "write_file",
			fn: func(ctx context.Context, input json.RawMessage) tools.Result {
				loop.CheckpointWrite(ctx, "write_file", targetPath)
				_ = os.WriteFile(targetPath, []byte("V2 POST IMAGE"), 0o644)
				return tools.Result{Content: "ok"}
			},
		})

		ctx := context.Background()
		if err := loop.SendMessage(ctx, sid, "general-purpose", "edit"); err != nil {
			t.Fatalf("turn: %v", err)
		}
		if err := loop.SendMessage(ctx, sid, "general-purpose", "/rewind"); err != nil {
			t.Fatalf("/rewind: %v", err)
		}
		// Replace targetPath with symlink before /redo.
		_ = os.Remove(targetPath)
		if err := os.Symlink(victimPath, targetPath); err != nil {
			t.Fatal(err)
		}
		if err := loop.SendMessage(ctx, sid, "general-purpose", "/redo"); err != nil {
			t.Fatalf("/redo: %v", err)
		}

		got, err := os.ReadFile(victimPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "DO NOT OVERWRITE" {
			t.Fatalf("/redo followed symlink and overwrote outside file %s with %q", victimPath, string(got))
		}
	})
}

// Finding 5: /effort, EffortView, and SetSessionEffort ignore /model <profile>
// overrides, refusing valid effort levels for the active model and storing
// accepted levels under the agent's default model so they never reach the wire.
func TestEffortFollowsTheModelTheConversationChose(t *testing.T) {
	var mu sync.Mutex
	var gotRequests []provider.ChatRequest
	prov := &stubProviderA01{
		fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
			mu.Lock()
			gotRequests = append(gotRequests, req)
			mu.Unlock()
			return streamOfA01(
				provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "ok"},
				provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
			), nil
		},
	}
	cfg := &config.Config{
		Providers: map[string]config.ProviderConfig{
			"anth":  {Type: config.ProviderAnthropic},
			"local": {Type: config.ProviderOpenAICompat},
		},
		Profiles: map[string]config.Profile{
			"claude": {Provider: "anth", Model: "claude-sonnet-4-6"},
			"muse":   {Provider: "local", Model: "muse-glimmer-30b"},
		},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "claude"}},
		DefaultProfile: "claude",
	}
	loop, store, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"anth": prov, "local": prov}, cfg, nil)

	ctx := context.Background()
	if _, err := loop.SetSessionModel(sid, "muse"); err != nil {
		t.Fatalf("SetSessionModel: %v", err)
	}
	// And the effort control is told, since its model and its levels
	// changed with it.
	announced := ""
	if evs, err := store.Events(sid, 0); err == nil {
		for _, ev := range evs {
			if ev.Type == events.TypeEffortChanged {
				announced, _ = ev.Data["model"].(string)
			}
		}
	}
	if announced != "muse-glimmer-30b" {
		t.Errorf("after /model muse the effort control was last told about %q, want %q", announced, "muse-glimmer-30b")
	}

	view := loop.EffortView(sid)
	if view.Model != "muse-glimmer-30b" {
		t.Errorf("EffortView.Model = %q after /model muse, want %q", view.Model, "muse-glimmer-30b")
	}
	// The command's own reply names that model too.
	if err := loop.SendMessage(ctx, sid, "general-purpose", "/effort"); err != nil {
		t.Fatalf("/effort: %v", err)
	}
	reply := ""
	if evs, err := store.Events(sid, 0); err == nil {
		for _, ev := range evs {
			if ev.Type == events.TypeMessagePartEnd {
				reply, _ = ev.Data["text"].(string)
			}
		}
	}
	if !strings.Contains(reply, "muse-glimmer-30b") || strings.Contains(reply, "claude-sonnet-4-6") {
		t.Errorf("/effort after /model muse answered about another model:\n%s", reply)
	}

	if _, err := loop.SetSessionEffort(sid, "xhigh"); err != nil {
		t.Errorf("SetSessionEffort(xhigh) on muse conversation failed: %v", err)
	}

	if _, err := loop.SetSessionEffort(sid, "high"); err != nil {
		t.Fatalf("SetSessionEffort(high): %v", err)
	}
	if err := loop.SendMessage(ctx, sid, "general-purpose", "hello muse"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if len(gotRequests) != 1 {
		t.Fatalf("got %d requests, want 1", len(gotRequests))
	}
	if gotRequests[0].Model != "muse-glimmer-30b" {
		t.Fatalf("request went to %q, want muse-glimmer-30b", gotRequests[0].Model)
	}
	if gotRequests[0].Effort != provider.EffortHigh {
		t.Errorf("request Effort = %q, want %q (SetSessionEffort saved under wrong model)", gotRequests[0].Effort, provider.EffortHigh)
	}
}

// Finding 6: a message typed while the turn's last step ran was taken
// from the queue and recorded as delivered, though the turn ended without
// asking the model again: at a tool that ends the turn, and at the repeat
// guard. Left queued, the daemon answers it as the next message.
func TestAMessageTypedAsATurnEndsStaysQueued(t *testing.T) {
	t.Run("terminal_tool_EndsTurn", func(t *testing.T) {
		prov := &stubProviderA01{
			fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
				return streamOfA01(
					provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t1", ToolName: "finish"},
					provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t1", ToolInput: json.RawMessage(`{}`)},
					provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "tool_use"},
				), nil
			},
		}
		cfg := &config.Config{
			Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
			Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
			Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
			DefaultProfile: "main",
		}
		reg := tools.NewRegistry(nil)
		reg.Register(&stubToolA01{
			name: "finish",
			fn: func(ctx context.Context, input json.RawMessage) tools.Result {
				return tools.Result{Content: "done", EndsTurn: true}
			},
		})
		loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)
		// A turn a tool ended is a turn that finished: the Stop hook runs.
		marker := filepath.Join(t.TempDir(), "stopped")
		loop.Config.Hooks = hooks.Config{hooks.EventStop: {{Command: hookWriteCommand(marker, "done")}}}

		queue := []string{"wait, also check X"}
		loop.PendingInput = func(id string) (string, bool) {
			if len(queue) == 0 {
				return "", false
			}
			msg := queue[0]
			queue = queue[1:]
			return msg, true
		}

		if err := loop.SendMessage(context.Background(), sid, "general-purpose", "start"); err != nil {
			t.Fatalf("SendMessage: %v", err)
		}
		if len(prov.requests()) == 1 && len(queue) == 0 {
			t.Fatalf("PendingInput was drained (%d remaining) even though EndsTurn returned without another model call; injected message was permanently lost", len(queue))
		}
		if _, err := os.Stat(marker); err != nil {
			t.Error("the Stop hook did not run for a turn a tool ended")
		}
	})

	t.Run("repeat_limit", func(t *testing.T) {
		prov := &stubProviderA01{
			fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
				return streamOfA01(
					provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: fmt.Sprintf("t%d", call), ToolName: "noop"},
					provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: fmt.Sprintf("t%d", call), ToolInput: json.RawMessage(`{"x":1}`)},
					provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "tool_use"},
				), nil
			},
		}
		cfg := &config.Config{
			Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
			Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
			Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
			DefaultProfile: "main",
		}
		// The message is typed while the step that hits the limit runs.
		var queue []string
		runs := 0
		reg := tools.NewRegistry(nil)
		reg.Register(&stubToolA01{
			name: "noop",
			fn: func(ctx context.Context, input json.RawMessage) tools.Result {
				runs++
				if runs == 2 {
					queue = append(queue, "stop repeating and edit bar.go")
				}
				return tools.Result{Content: "same"}
			},
		})
		loop, store, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)
		loop.SetRepeatLimit(1)
		marker := filepath.Join(t.TempDir(), "stopped")
		loop.Config.Hooks = hooks.Config{hooks.EventStop: {{Command: hookWriteCommand(marker, "done")}}}
		loop.PendingInput = func(id string) (string, bool) {
			if len(queue) == 0 {
				return "", false
			}
			msg := queue[0]
			queue = queue[1:]
			return msg, true
		}

		if err := loop.SendMessage(context.Background(), sid, "general-purpose", "start"); err != nil {
			t.Fatalf("SendMessage: %v", err)
		}
		if runs != 2 || len(prov.requests()) != 2 {
			t.Fatalf("tool ran %d times over %d requests; want the guard to stop the turn at the second", runs, len(prov.requests()))
		}
		if len(queue) != 1 {
			t.Fatalf("the message typed during the last step was taken (%d left queued); the turn ended without asking the model again, so it is never answered", len(queue))
		}
		evs, _ := store.Events(sid, 0)
		for _, ev := range evs {
			if ev.Type == events.TypeUserMessage && ev.Data["injected"] == true {
				t.Fatalf("recorded as delivered to the model: %v", ev.Data)
			}
		}
		if _, err := os.Stat(marker); err != nil {
			t.Error("the Stop hook did not run for a turn the repeat guard ended")
		}
	})

	// Stopped while the tool ran: the model is not asked again, so the
	// message is not taken; the stop discards it with the rest of the
	// queue. (Found by review.)
	t.Run("stopped_during_the_step", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		prov := &stubProviderA01{
			fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				return streamOfA01(
					provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t1", ToolName: "work"},
					provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t1", ToolInput: json.RawMessage(`{}`)},
					provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "tool_use"},
				), nil
			},
		}
		cfg := &config.Config{
			Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
			Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
			Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
			DefaultProfile: "main",
		}
		reg := tools.NewRegistry(nil)
		reg.Register(&stubToolA01{
			name: "work",
			fn: func(ctx context.Context, input json.RawMessage) tools.Result {
				cancel()
				return tools.Result{Content: "(no exit status: cancelled)", IsError: true}
			},
		})
		loop, store, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)
		queue := []string{"typed while the tool ran"}
		loop.PendingInput = func(id string) (string, bool) {
			if len(queue) == 0 {
				return "", false
			}
			msg := queue[0]
			queue = queue[1:]
			return msg, true
		}
		if err := loop.SendMessage(ctx, sid, "general-purpose", "run work"); err == nil {
			t.Fatal("a stopped turn reported no error")
		}
		if len(queue) != 1 {
			t.Error("the message typed during the step was taken by a stopped turn")
		}
		evs, _ := store.Events(sid, 0)
		for _, ev := range evs {
			if ev.Type == events.TypeUserMessage && ev.Data["injected"] == true {
				t.Fatalf("recorded as delivered to the model: %v", ev.Data)
			}
		}
	})
}

// Finding 7: Stream dying with EventError after emitting a tool_use (with no
// text) returns empty blocks, so firstOutput(assistantBlocks) is false and
// turn.go falls back / retries AFTER already writing tool.start and a failed
// message.part.end to the transcript.
func TestAStreamThatDiedAfterAToolCallIsNotAskedElsewhere(t *testing.T) {
	primary := &stubProviderA01{
		fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
			return streamOfA01(
				provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "tc_partial", ToolName: "noop"},
				provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "tc_partial", ToolInput: json.RawMessage(`{}`)},
				provider.StreamEvent{Type: provider.EventError, Err: errors.New("401 unauthorized")},
			), nil
		},
	}
	backup := &stubProviderA01{
		fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
			return streamOfA01(
				provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "fallback answered"},
				provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
			), nil
		},
	}
	smart := true
	cfg := &config.Config{
		SmartAgent: &smart,
		Providers: map[string]config.ProviderConfig{
			"p1": {Type: config.ProviderAnthropic},
			"p2": {Type: config.ProviderAnthropic},
		},
		Profiles: map[string]config.Profile{
			"first":  {Provider: "p1", Model: "claude-sonnet-4-6", Fallback: []string{"second"}},
			"second": {Provider: "p2", Model: "claude-haiku-4-5"},
		},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "first"}},
		DefaultProfile: "first",
	}
	loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p1": primary, "p2": backup}, cfg, nil)

	err := loop.SendMessage(context.Background(), sid, "general-purpose", "go")
	if err == nil && len(backup.requests()) > 0 {
		t.Fatalf("fallback provider was called (%d time(s)) even though primary stream already emitted tool.start and message.part.end(failed:true)", len(backup.requests()))
	}
}

// Finding 8: Fallback chain stops instead of advancing to the next profile when
// an intermediate fallback fails buildRun (e.g. its provider client is absent).
func TestAFallbackThatCannotBeBuiltIsPassedOver(t *testing.T) {
	for _, c := range []struct {
		name string
		fail func() (<-chan provider.StreamEvent, error)
	}{
		{"request refused", func() (<-chan provider.StreamEvent, error) {
			return nil, errors.New("401 unauthorized")
		}},
		{"stream died before saying anything", func() (<-chan provider.StreamEvent, error) {
			return streamOfA01(provider.StreamEvent{Type: provider.EventError, Err: errors.New("401 unauthorized")}), nil
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			primary := &stubProviderA01{
				fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
					return c.fail()
				},
			}
			third := &stubProviderA01{
				fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
					return streamOfA01(
						provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "third answered"},
						provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
					), nil
				},
			}
			smart := true
			cfg := &config.Config{
				SmartAgent: &smart,
				Providers: map[string]config.ProviderConfig{
					"p1": {Type: config.ProviderAnthropic},
					"p2": {Type: config.ProviderAnthropic},
					"p3": {Type: config.ProviderAnthropic},
				},
				Profiles: map[string]config.Profile{
					"first":  {Provider: "p1", Model: "m1", Fallback: []string{"second", "third"}},
					"second": {Provider: "p2", Model: "m2"},
					"third":  {Provider: "p3", Model: "m3"},
				},
				Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "first"}},
				DefaultProfile: "first",
			}
			loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p1": primary, "p3": third}, cfg, nil)

			if err := loop.SendMessage(context.Background(), sid, "general-purpose", "hello"); err != nil {
				t.Fatalf("SendMessage failed (%v) instead of skipping broken fallback 'second' and reaching 'third' (third calls=%d)", err, len(third.requests()))
			}
		})
	}
}

// Finding 9: droppedCarriedAssets only checks b.Sources and never b.Source, so
// custom commands (which put "command.<name>" in b.Source) are never named in
// replaced_assets or the compaction summary's carried-asset note.
func TestCompactionNamesACommandItReplaced(t *testing.T) {
	prov := &stubProviderA01{
		fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
			if call == 0 {
				return streamOfA01(
					provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "ran deploy steps"},
					provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
				), nil
			}
			return streamOfA01(
				provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "summary text"},
				provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
			), nil
		},
	}
	smart := true
	cfg := &config.Config{
		SmartAgent:     &smart,
		Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
		Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
		DefaultProfile: "main",
	}
	loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, nil)
	loop.SetCommands([]commands.Command{{Name: "deploy", Body: "Deploy the service carefully."}})

	ctx := context.Background()
	if err := loop.SendMessage(ctx, sid, "general-purpose", "/deploy"); err != nil {
		t.Fatalf("/deploy: %v", err)
	}
	if err := loop.SendMessage(ctx, sid, "general-purpose", "/compact"); err != nil {
		t.Fatalf("/compact: %v", err)
	}

	hist := loop.history(sid)
	if len(hist) != 1 || len(hist[0].Content) == 0 {
		t.Fatalf("unexpected history after /compact: %+v", hist)
	}
	if !strings.Contains(hist[0].Content[0].Text, "command deploy") {
		t.Fatalf("compaction summary missing carried asset note for custom command 'command deploy'; got:\n%s", hist[0].Content[0].Text)
	}
}

// Finding 10: /context omits WithSessionID before calling toolsForTurn, so it
// reports MCP tools disabled via /mcps off and computes a manifest ID that
// differs from the actual next turn's manifest ID.
func TestContextReportsTheToolsThisSessionOffers(t *testing.T) {
	cfg := &config.Config{
		Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
		Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
		DefaultProfile: "main",
	}
	reg := tools.NewRegistry(nil)
	reg.Register(&stubToolA01{name: "mcp__github__list_issues", fn: func(context.Context, json.RawMessage) tools.Result { return tools.Result{} }})
	reg.Register(&stubToolA01{name: "read_file", fn: func(context.Context, json.RawMessage) tools.Result { return tools.Result{} }})

	prov := &stubProviderA01{
		fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
			return streamOfA01(
				provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "ok"},
				provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
			), nil
		},
	}
	loop, store, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)

	if _, err := store.SetMCPEnabled(sid, "github", false); err != nil {
		t.Fatalf("SetMCPEnabled: %v", err)
	}

	if err := loop.SendMessage(context.Background(), sid, "general-purpose", "/context"); err != nil {
		t.Fatalf("/context: %v", err)
	}
	evs, err := store.Events(sid, 0)
	if err != nil {
		t.Fatal(err)
	}
	var report string
	for _, ev := range evs {
		if ev.Type == events.TypeMessagePartEnd {
			report = dataString(ev.Data, "text")
		}
	}
	if strings.Contains(report, "from MCP servers") || strings.Contains(report, "mcp__github__list_issues") {
		t.Fatalf("/context reported disabled MCP server 'github' as included in the next request:\n%s", report)
	}
}

// Finding 12: truncateMiddle slices by raw byte offsets without respecting
// UTF-8 rune boundaries, corrupting Korean/Japanese/emoji text in capToolResult
// and forceFit.
func TestTruncationCutsOnCharacters(t *testing.T) {
	korean := strings.Repeat("한글테스트", 200)
	got := truncateMiddle(korean, 200, "too large")
	if !utf8.ValidString(got) {
		t.Fatalf("truncateMiddle produced invalid UTF-8 on Korean input: %q", got)
	}

	// Never longer than asked, and the count is what was left out. A
	// count with one digit more than the first guess made the result a
	// byte too long, and forceFit "cut" a message without shrinking it.
	// (Found by review.)
	for _, text := range []string{strings.Repeat("x", 513), strings.Repeat("x", 600), strings.Repeat("가", 200), strings.Repeat("x", 100000)} {
		for _, max := range []int{512, 100, 1000, 4096} {
			got := truncateMiddle(text, max, "cut")
			if len(text) > max && len(got) > max {
				t.Errorf("%d bytes cut to %d came out %d bytes", len(text), max, len(got))
			}
			if before, after, ok := strings.Cut(got, "... ["); ok {
				var n int
				fmt.Sscanf(after, "%d", &n)
				rest := after[strings.Index(after, "] ...\n\n")+len("] ...\n\n"):]
				if kept := len(before) - 2 + len(rest); len(rest) > 0 && kept+n != len(text) {
					t.Errorf("%d bytes cut to %d: says %d omitted, kept %d", len(text), max, n, kept)
				}
			}
		}
	}
}

// Finding 13: resolveContextWindow caches 0 permanently when the caller's ctx
// is cancelled during ProbeContextWindow, poisoning the window lookup for the
// rest of the daemon's lifetime.
func TestACancelledWindowProbeIsNotKept(t *testing.T) {
	cfg := &config.Config{
		Providers:      map[string]config.ProviderConfig{"local": {Type: config.ProviderOpenAICompat}},
		Profiles:       map[string]config.Profile{"main": {Provider: "local", Model: "custom-local-32k"}},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
		DefaultProfile: "main",
	}
	loop, _, _ := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{}, cfg, nil)
	probes := 0
	loop.ProbeContextWindow = func(ctx context.Context, providerKey, model string) (int, bool) {
		probes++
		if ctx.Err() != nil {
			return 0, false
		}
		return 32768, true
	}

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = loop.resolveContextWindow(cancelledCtx, cfg.Profiles["main"])

	// Subsequent uncancelled turn should probe the server and learn 32768.
	win, src := loop.resolveContextWindow(context.Background(), cfg.Profiles["main"])
	if win != 32768 || src != windowFromServer {
		t.Fatalf("after cancelled first probe, resolveContextWindow = (%d, %q) with probes=%d; want (32768, %q)",
			win, src, probes, windowFromServer)
	}
}

// Finding 14: dataSources in rehydrate.go only handles JSON-decoded []any, not
// in-memory []tools.ResultSource written by turn.go:1175, so in-process
// rehydration (/rewind, /redo, fork) loses child.result.* provenance spans.
func TestARehydrateInProcessKeepsResultSources(t *testing.T) {
	prov := &stubProviderA01{
		fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
			if call == 0 {
				return streamOfA01(
					provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t1", ToolName: "delegate"},
					provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t1", ToolInput: json.RawMessage(`{}`)},
					provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "tool_use"},
				), nil
			}
			return streamOfA01(
				provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "done"},
				provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
			), nil
		},
	}
	cfg := &config.Config{
		Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
		Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
		DefaultProfile: "main",
	}
	reg := tools.NewRegistry(nil)
	reg.Register(&stubToolA01{
		name: "delegate",
		fn: func(ctx context.Context, input json.RawMessage) tools.Result {
			return tools.Result{
				Content: "child output here",
				Sources: []tools.ResultSource{{ID: "researcher", From: 0, To: 17}},
			}
		},
	})
	loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)

	if err := loop.SendMessage(context.Background(), sid, "general-purpose", "run delegate"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	live := loop.history(sid)
	var liveSources []provider.BlockSource
	for _, m := range live {
		for _, b := range m.Content {
			if b.Type == provider.BlockToolResult {
				liveSources = b.Sources
			}
		}
	}
	if len(liveSources) != 1 {
		t.Fatalf("live tool_result Sources = %+v, want 1 source", liveSources)
	}

	loop.RehydrateSession(sid)
	rebuilt := loop.history(sid)
	var rebuiltSources []provider.BlockSource
	for _, m := range rebuilt {
		for _, b := range m.Content {
			if b.Type == provider.BlockToolResult {
				rebuiltSources = b.Sources
			}
		}
	}
	if len(rebuiltSources) != 1 {
		t.Fatalf("after in-process RehydrateSession, tool_result Sources = %+v, want 1 source (lost []tools.ResultSource)", rebuiltSources)
	}
}

// Finding 15: ClearSessionState leaves turnCheckpoints and compactFailed entries
// behind for deleted sessions, leaking memory across session lifetimes.
func TestADeletedSessionLeavesNoCheckpointsOrCompactionNote(t *testing.T) {
	cfg := &config.Config{
		Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
		Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
		DefaultProfile: "main",
	}
	loop, _, sid := newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{}, cfg, nil)
	loop.beginTurn(sid)
	loop.noteCompactFailure(sid, compactFailure{size: 100, key: "k"})

	loop.ClearSessionState(sid)

	loop.mu.Lock()
	_, hasCP := loop.turnCheckpoints[sid]
	_, hasCF := loop.compactFailed[sid]
	loop.mu.Unlock()
	if hasCP || hasCF {
		t.Fatalf("ClearSessionState leaked per-session map entries: turnCheckpoints=%v compactFailed=%v", hasCP, hasCF)
	}
}

// A folder on a changed file's path replaced by a link after the turn:
// /rewind neither writes nor removes through it, and /redo does not write
// through one linked after the rewind. The check above sees only the
// file's own name. (Found by review.)
func TestRewindAndRedoDoNotWriteThroughAFolderLinkedSince(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a symlink needs a privilege on Windows")
	}
	setup := func(t *testing.T) (loop *Loop, sid, sub, outside string) {
		ws := t.TempDir()
		outside = t.TempDir()
		sub = filepath.Join(ws, "sub")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		edited, created := filepath.Join(sub, "config.txt"), filepath.Join(sub, "created.txt")
		if err := os.WriteFile(edited, []byte("before the turn\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{"config.txt": "OUTSIDE\n", "created.txt": "OUTSIDE\n"} {
			if err := os.WriteFile(filepath.Join(outside, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		prov := &stubProviderA01{
			fn: func(ctx context.Context, req provider.ChatRequest, call int) (<-chan provider.StreamEvent, error) {
				if call == 0 {
					return streamOfA01(
						provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t1", ToolName: "write_file"},
						provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t1", ToolInput: json.RawMessage(fmt.Sprintf(`{"path":%q,"content":"by the turn\n"}`, edited))},
						provider.StreamEvent{Type: provider.EventToolUseStart, ToolUseID: "t2", ToolName: "write_file"},
						provider.StreamEvent{Type: provider.EventToolUseEnd, ToolUseID: "t2", ToolInput: json.RawMessage(fmt.Sprintf(`{"path":%q,"content":"by the turn\n"}`, created))},
						provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "tool_use"},
					), nil
				}
				return streamOfA01(
					provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "done"},
					provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"},
				), nil
			},
		}
		cfg := &config.Config{
			Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderAnthropic}},
			Profiles:       map[string]config.Profile{"main": {Provider: "p", Model: "claude-sonnet-4-6"}},
			Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "main"}},
			DefaultProfile: "main",
		}
		reg := tools.NewRegistry(nil)
		loop, _, sid = newTestLoopA01(t, t.TempDir(), map[string]provider.Provider{"p": prov}, cfg, reg)
		loop.SetProjectDir(ws)
		reg.Register(&stubToolA01{
			name: "write_file",
			fn: func(ctx context.Context, input json.RawMessage) tools.Result {
				var args struct{ Path, Content string }
				_ = json.Unmarshal(input, &args)
				loop.CheckpointWrite(ctx, "write_file", args.Path)
				_ = os.WriteFile(args.Path, []byte(args.Content), 0o644)
				return tools.Result{Content: "ok"}
			},
		})
		if err := loop.SendMessage(context.Background(), sid, "general-purpose", "edit files"); err != nil {
			t.Fatalf("turn: %v", err)
		}
		return loop, sid, sub, outside
	}
	linkOut := func(t *testing.T, sub, outside string) {
		if err := os.RemoveAll(sub); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, sub); err != nil {
			t.Fatal(err)
		}
	}
	untouched := func(t *testing.T, outside, after string) {
		for _, name := range []string{"config.txt", "created.txt"} {
			got, err := os.ReadFile(filepath.Join(outside, name))
			if err != nil {
				t.Errorf("%s %s outside the workspace: %v", after, name, err)
			} else if string(got) != "OUTSIDE\n" {
				t.Errorf("%s wrote %s outside the workspace: %q", after, name, got)
			}
		}
	}

	t.Run("rewind", func(t *testing.T) {
		loop, sid, sub, outside := setup(t)
		linkOut(t, sub, outside)
		if err := loop.SendMessage(context.Background(), sid, "general-purpose", "/rewind"); err != nil {
			t.Fatalf("/rewind: %v", err)
		}
		untouched(t, outside, "/rewind")
	})

	t.Run("redo", func(t *testing.T) {
		loop, sid, sub, outside := setup(t)
		if err := loop.SendMessage(context.Background(), sid, "general-purpose", "/rewind"); err != nil {
			t.Fatalf("/rewind: %v", err)
		}
		if got, _ := os.ReadFile(filepath.Join(sub, "config.txt")); string(got) != "before the turn\n" {
			t.Fatalf("the control: /rewind left %q", got)
		}
		linkOut(t, sub, outside)
		if err := loop.SendMessage(context.Background(), sid, "general-purpose", "/redo"); err != nil {
			t.Fatalf("/redo: %v", err)
		}
		untouched(t, outside, "/redo")
	})
}
