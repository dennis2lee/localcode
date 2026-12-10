package config

import "testing"

// Final review of the fixes (FIX3). A rule under "*" matches a tool's
// subject as that tool's own key does: in any case for apps_input,
// rdp_connect, rdp_input and powershell, as written for the rest.
func TestAnyToolRuleMatchesAFoldedToolInAnyCase(t *testing.T) {
	deny := func(match string) ToolPermission {
		return ToolPermission{Rules: []PermissionRule{{Match: match, Decision: DecisionDeny}}}
	}
	c := &Config{Permissions: map[string]ToolPermission{"*": deny("TextEdit *")}}
	if got := c.ResolvePermission(AppsInputToolName, "textedit read", false); got != DecisionDeny {
		t.Errorf(`"*": "TextEdit *" on apps_input "textedit read": %q, want deny`, got)
	}
	if got := c.ResolvePermission(BashToolName, "textedit read", false); got == DecisionDeny {
		t.Errorf(`"*": "TextEdit *" on bash "textedit read" denied: a bash rule is matched as written`)
	}
}
