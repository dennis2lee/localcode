package agent

import (
	"context"
	"strings"
	"testing"

	"localcode/internal/tools"
)

// A server turned off in a conversation is still offered to the
// sessions that conversation starts. A sub-agent (taskmanager.go:195) and a
// scheduled run (schedule.go:572) each get a child session, created with
// CreateSessionIn(id, parent, ...), and hiddenMCPTools reads the off list of
// the session in the context only.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA14AServerTurnedOffIsOffForSubAgentsAndScheduledRuns(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	loop, sid := mcpLoop(t)
	if err := loop.SendMessage(context.Background(), sid, "boy", "/mcps off noisy"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if !loop.hiddenTools(WithSessionID(context.Background(), sid))["mcp__noisy__ping"] {
		t.Fatal("not hidden in the conversation itself")
	}
	// The same call the task manager and the scheduler make.
	for _, child := range []string{"task-1", sid + "-s1-run1"} {
		if _, err := loop.Store.CreateSessionIn(child, sid, "boy", loop.SessionDir(sid), false); err != nil {
			t.Fatal(err)
		}
		ctx := WithSessionID(context.Background(), child)
		offered := loop.Tools.NamesFor(ctx, loop.toolsForTurn(ctx, loop.agentConfig(ctx, "boy")))
		for _, name := range offered {
			if name == "mcp__noisy__ping" {
				t.Errorf("child session %q is offered mcp__noisy__ping, which its conversation turned off", child)
			}
		}
	}
}

// "/mcps off GITHUB" is accepted (knowsMCPServer folds case), stored
// as typed, and hides nothing (mcpToolsOf matches the typed spelling). The
// reply says "GITHUB: off in this conversation." and the summary under it
// lists github as on.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA14OffInAnotherCaseTurnsTheServerOff(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	loop, sid := mcpLoop(t)
	if err := loop.SendMessage(context.Background(), sid, "boy", "/mcps off GITHUB"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	reply := lastReply(t, loop, sid)
	t.Logf("reply:\n%s", reply)
	if !strings.Contains(reply, "github: off in this conversation") || !strings.Contains(reply, "Its 2 tool(s)") {
		t.Errorf("the reply does not name the server as configured: %s", reply)
	}
	if !loop.hiddenTools(WithSessionID(context.Background(), sid))["mcp__github__issues"] {
		t.Error("the reply says the server is off in this conversation and its tools are still offered")
	}
	if err := loop.SendMessage(context.Background(), sid, "boy", "/mcps on GitHub"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if off := loop.Store.MCPOffIn(sid); len(off) != 0 {
		t.Errorf("after /mcps on GitHub the off list is %v", off)
	}
}

// mcpToolsOf selects by the prefix mcp__<server>__, so turning off
// a server named "a" also hides the tools of a server named "a__b", which
// "/mcps" goes on listing as on. mcp.go keeps a per-server list for this
// reason (serverEntry.tools: "a server named a would take a__b's tools").
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA14TurningOneServerOffLeavesAnotherServersTools(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	loop, sid, _ := effortLoop(t, "")
	loop.MCPStates = func() []IntegrationState {
		return []IntegrationState{{Name: "a", Status: "connected"}, {Name: "a__b", Status: "connected"}}
	}
	reg := tools.NewRegistry(func(context.Context, tools.Ask) (bool, error) { return true, nil })
	for _, name := range []string{"mcp__a__x", "mcp__a__b__y"} {
		reg.Register(namedTool(name))
	}
	loop.Tools = reg
	if err := loop.SendMessage(context.Background(), sid, "boy", "/mcps off a"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	reply := lastReply(t, loop, sid)
	t.Logf("reply:\n%s", reply)
	hidden := loop.hiddenTools(WithSessionID(context.Background(), sid))
	if hidden["mcp__a__b__y"] || !hidden["mcp__a__x"] {
		t.Errorf(`"/mcps off a" hid %v; want mcp__a__x and not mcp__a__b__y, a tool of the server "a__b"`, hidden)
	}
	if !strings.Contains(reply, "a (1 tools)") || !strings.Contains(reply, "a__b (1 tools)") {
		t.Errorf("the counts are wrong: %s", reply)
	}
}

// Two servers whose names differ only by case: the one spelled as typed
// is the one turned off.
func TestA14AnExactSpellingWinsOverAnotherCase(t *testing.T) {
	loop, _ := mcpLoop(t)
	loop.MCPStates = func() []IntegrationState {
		return []IntegrationState{{Name: "GitHub"}, {Name: "github"}}
	}
	for typed, want := range map[string]string{"github": "github", "GitHub": "GitHub", "GITHUB": "GitHub"} {
		if got, ok := loop.knowsMCPServer(typed); !ok || got != want {
			t.Errorf("knowsMCPServer(%q) = %q, %v; want %q", typed, got, ok, want)
		}
	}
}
