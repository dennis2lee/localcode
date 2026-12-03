package config

import (
	"encoding/json"
	"testing"
)

// A permission key "mcp__<server>__*" or "mcp__*" covers the MCP tools it
// matches. ValidPermissionKey has always accepted such keys and its error
// text names "mcp__*", while the lookup took exact tool names only, so a
// rule written that way was accepted at load and did nothing at all: an
// "mcp__*": "deny" left every MCP tool asking.
func TestAnMCPGlobKeyDecidesTheToolsItMatches(t *testing.T) {
	cases := []struct {
		name  string
		perms string
		tool  string
		want  Decision
	}{
		{"one server allowed", `{"mcp__github__*": "allow"}`, "mcp__github__create_issue", DecisionAllow},
		{"another server untouched", `{"mcp__github__*": "allow"}`, "mcp__jira__create_issue", DecisionAsk},
		{"every MCP tool denied", `{"mcp__*": "deny"}`, "mcp__github__create_issue", DecisionDeny},
		{"a built-in tool untouched", `{"mcp__*": "deny"}`, "glob", DecisionAllow},
		{"the exact name wins", `{"mcp__*": "deny", "mcp__github__get_issue": "allow"}`, "mcp__github__get_issue", DecisionAllow},
		{"the strictest of several globs", `{"mcp__*": "ask", "mcp__github__*": "deny"}`, "mcp__github__get_issue", DecisionDeny},
		{"the strictest whatever the order", `{"mcp__github__*": "allow", "mcp__*": "deny"}`, "mcp__github__get_issue", DecisionDeny},
		{"a glob beats the fallback", `{"*": "deny", "mcp__github__*": "allow"}`, "mcp__github__get_issue", DecisionAllow},
		{"a ? matches one character", `{"mcp__gi?hub__*": "deny"}`, "mcp__github__get_issue", DecisionDeny},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var perms Permissions
			if err := json.Unmarshal([]byte(tc.perms), &perms); err != nil {
				t.Fatalf("unmarshal %s: %v", tc.perms, err)
			}
			c := &Config{Permissions: perms}
			// An MCP tool asks unless a rule says otherwise; glob does not.
			static := tc.tool != "glob"
			if got := c.ResolvePermission(tc.tool, "", static); got != tc.want {
				t.Errorf("%s on %s = %q, want %q", tc.perms, tc.tool, got, tc.want)
			}
		})
	}
}
