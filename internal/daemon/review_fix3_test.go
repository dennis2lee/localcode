package daemon

import (
	"slices"
	"testing"

	"localcode/internal/mcp"
)

// Final review of the fixes (FIX3). The loop gets each server's registered
// tool names, which is what lets "/mcps off a" tell server a's
// mcp__a__b__z from server a__b's.
func TestTheLoopGetsEachServersRegisteredTools(t *testing.T) {
	got := integrationStates([]mcp.ServerState{
		{Name: "a", Status: mcp.StatusConnected, Tools: []string{"mcp__a__x", "mcp__a__b__z"}},
		{Name: "a__b", Status: mcp.StatusDisconnected, Detail: "gone"},
	})
	if len(got) != 2 || got[0].Name != "a" || got[0].Status != string(mcp.StatusConnected) ||
		!slices.Equal(got[0].Tools, []string{"mcp__a__x", "mcp__a__b__z"}) ||
		got[1].Name != "a__b" || got[1].Detail != "gone" || got[1].Tools != nil {
		t.Errorf("states %+v", got)
	}
}
