package config

import "testing"

// Review A13. An apps_input rule names a program as the system shows it
// ("TextEdit *" on macOS, "WINWORD.EXE *" on Windows), while the subject
// carries the name in lower case: such a rule matches in any case, as a
// powershell rule does, in the top-level rules and in an agent's.

func TestAnAppsRuleNamesAProgramInAnyCase(t *testing.T) {
	deny := func(match string) ToolPermission {
		return ToolPermission{Rules: []PermissionRule{{Match: match, Decision: DecisionDeny}}}
	}
	top := &Config{Permissions: map[string]ToolPermission{AppsInputToolName: deny("TextEdit *")}}
	if got := top.ResolvePermission(AppsInputToolName, "textedit read", false); got != DecisionDeny {
		t.Errorf(`"TextEdit *" on "textedit read": %q`, got)
	}
	if !top.DeniedAnywhere(AppsInputToolName, "textedit connect") {
		t.Error(`"TextEdit *" does not refuse connecting textedit`)
	}

	agents := &Config{Agents: map[string]AgentConfig{
		"helper": {Permission: Permissions{
			AppsInputToolName:  deny("WINWORD.EXE *"),
			PowerShellToolName: deny("New-Item *"),
			BashToolName:       deny("RM *"),
		}},
	}}
	if !agents.DeniedAnywhere(AppsInputToolName, "winword.exe connect") {
		t.Error(`an agent's "WINWORD.EXE *" does not refuse connecting winword.exe`)
	}
	if !agents.DeniedAnywhere(PowerShellToolName, "new-item marker") {
		t.Error(`an agent's "New-Item *" does not refuse new-item`)
	}
	// Only those two: a bash rule is matched as written.
	if agents.DeniedAnywhere(BashToolName, "rm x") {
		t.Error(`an agent's bash "RM *" matched "rm x"`)
	}
	bash := &Config{Permissions: map[string]ToolPermission{BashToolName: deny("RM *")}}
	if got := bash.ResolvePermission(BashToolName, "rm x", false); got == DecisionDeny {
		t.Error(`bash "RM *" matched "rm x"`)
	}
}
