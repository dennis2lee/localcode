package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadConfigText(t *testing.T, text string) (*Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	return cfg, err
}

const minimalModel = `"providers": { "p": { "type": "openai-compat", "base_url": "http://127.0.0.1:1234/v1" } },
  "profiles":  { "m": { "provider": "p", "model": "test" } },
  "default_profile": "m",`

// An object of patterns is read in the file's order, last match winning,
// with or without an {env:} in the file. The {env:} pass wrote every
// object back sorted by key, so a deny written after an allow came first.
func TestPatternsKeepTheFilesOrderThroughTheEnvPass(t *testing.T) {
	t.Setenv("LOCALCODE_TEST_BASE", "http://127.0.0.1:1234/v1")
	cfg, err := loadConfigText(t, `{
  "providers": { "p": { "type": "openai-compat", "base_url": "{env:LOCALCODE_TEST_BASE}" } },
  "profiles":  { "m": { "provider": "p", "model": "test" } },
  "default_profile": "m",
  "permission": {
    "read_file": { "docs/*": "allow", "*.env": "deny" },
    "bash":      { "npm *": "allow", "*--unsafe*": "deny" }
  }
}`)
	if err != nil {
		t.Fatal(err)
	}
	if d := cfg.ResolvePermission("read_file", "docs/.env", false); d != DecisionDeny {
		t.Errorf("read_file docs/.env = %q, want deny: %+v", d, cfg.Permissions["read_file"].Rules)
	}
	if d := cfg.ResolvePermission("bash", "npm install --unsafe-perm", true); d != DecisionDeny {
		t.Errorf("bash npm install --unsafe-perm = %q, want deny: %+v", d, cfg.Permissions["bash"].Rules)
	}
	if d := cfg.ResolvePermission("read_file", "docs/a.md", false); d != DecisionAllow {
		t.Errorf("the control, read_file docs/a.md = %q, want allow", d)
	}
	if cfg.Providers["p"].BaseURL != "http://127.0.0.1:1234/v1" {
		t.Errorf("the placeholder: %q", cfg.Providers["p"].BaseURL)
	}

	// An agent's own block is read the same way, under every spelling of
	// the agents key.
	for _, key := range []string{"agents", "agent", "mode"} {
		cfg, err := loadConfigText(t, `{
  "providers": { "p": { "type": "openai-compat", "base_url": "{env:LOCALCODE_TEST_BASE}" } },
  "profiles":  { "m": { "provider": "p", "model": "test" } },
  "default_profile": "m",
  "`+key+`": { "rev": { "permission": {
    "read_file": { "docs/*": "allow", "*.env": "deny" }
  } } }
}`)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		a := cfg.Agents["rev"]
		if d, _ := resolveRules(a.Permission, "read_file", "docs/.env", "docs/.env"); d != DecisionDeny {
			t.Errorf("%s: the agent's read_file docs/.env = %q, want deny: %+v", key, d, a.Permission["read_file"].Rules)
		}
	}
}

// "always" on a command run with a variable set is the command, not every
// command run with that variable set.
func TestAlwaysOnACommandWithAVariableSetIsThatCommand(t *testing.T) {
	rule := PermissionRuleFor("bash", "CGO_ENABLED=0 go test ./...")
	cfg := &Config{Permissions: map[string]ToolPermission{"bash": {Rules: []PermissionRule{rule}}}}
	if d := cfg.ResolvePermission("bash", "CGO_ENABLED=0 rm -rf ~", true); d == DecisionAllow {
		t.Errorf("the rule %+v allows CGO_ENABLED=0 rm -rf ~", rule)
	}
	if d := cfg.ResolvePermission("bash", "CGO_ENABLED=0 go test ./...", true); d != DecisionAllow {
		t.Errorf("the rule %+v does not allow the command it was made from: %q", rule, d)
	}
	// The control: a command with no assignment still generalizes.
	if got := PermissionRuleFor("bash", "go test ./..."); got.Match != "go *" {
		t.Errorf("go test ./... gave %+v", got)
	}
	for word, want := range map[string]bool{"A=1": true, "_x9=": true, "9A=1": false, "=x": false, "a-b=1": false, "go": false} {
		if isAssignment(word) != want {
			t.Errorf("isAssignment(%q) = %v", word, !want)
		}
	}
}

// A section written as null, and permission written as one decision, take
// a setting or an "always" rule like any other file.
func TestASettingIsSavedOverANullSectionAndAOneWordPermission(t *testing.T) {
	write := func(text string) string {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	path := write("{\n  \"auto_delegate\": null\n}\n")
	if err := SetAutoDelegateEnabledInFile(path, true); err != nil {
		t.Errorf("auto_delegate null: %v", err)
	}
	path = write("{\n  \"permission\": null\n}\n")
	if err := AddPermissionRuleToFile(path, "bash", PermissionRule{Match: "echo *", Decision: DecisionAllow}); err != nil {
		t.Errorf("permission null: %v", err)
	}

	path = write("{\n  " + minimalModel + "\n  \"permission\": \"ask\"\n}\n")
	if err := AddPermissionRuleToFile(path, "bash", PermissionRule{Match: "echo *", Decision: DecisionAllow}); err != nil {
		t.Fatalf("permission \"ask\": %v", err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if d := cfg.ResolvePermission("bash", "echo hi", true); d != DecisionAllow {
		t.Errorf("the rule added: %q", d)
	}
	if d := cfg.ResolvePermission("write_file", "a.txt", false); d != DecisionAsk {
		t.Errorf("the one word the file said, for every other tool: %q", d)
	}

	// A file that is only null, which loads as an empty config. (Found
	// by review.)
	path = write("null\n")
	if err := SetShowThinkingInFile(path, true); err != nil {
		t.Fatalf("a setting saved over a null file: %v", err)
	}
	if cfg, _, err := Load(path); err != nil || cfg.ShowThinking == nil || !*cfg.ShowThinking {
		raw, _ := os.ReadFile(path)
		t.Errorf("after saving over a null file: %v\n%s", err, raw)
	}
}

// A tools entry that switches several tools is checked against the
// permission block for each of them, not the first.
func TestAToolsEntryCollidesOnEveryToolItSwitches(t *testing.T) {
	for _, c := range []struct{ tools, perm string }{
		{`"read": true`, `"view_image": "deny"`},
		{`"task": true`, `"TaskBackground": "deny"`},
	} {
		_, err := loadConfigText(t, "{\n  "+minimalModel+"\n  \"tools\": {"+c.tools+"},\n  \"permission\": {"+c.perm+"}\n}")
		if err == nil || !strings.Contains(err.Error(), "are the same tools") {
			t.Errorf("tools {%s} beside permission {%s}: %v", c.tools, c.perm, err)
		}
	}
}

// An egress wildcard is a leading "*." before a host name, or refused:
// anything else matches nothing.
func TestAnEgressWildcardThatMatchesNothingIsRefused(t *testing.T) {
	for _, bad := range []string{"*.*.example.com", "*.api*host.com", "*.", "*..example.com"} {
		cfg := &Config{Network: &NetworkConfig{Egress: &EgressConfig{Allow: []string{bad}}}}
		if err := cfg.Validate(); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	cfg := &Config{Network: &NetworkConfig{Egress: &EgressConfig{Allow: []string{"*.example.com", "api.example.com"}}}}
	if err := cfg.Validate(); err != nil {
		t.Errorf("the control: %v", err)
	}
}

// "C:sub" is relative to drive C's current directory, not absolute.
func TestADriveRelativeMCPCwdIsRefused(t *testing.T) {
	for cwd, ok := range map[string]bool{"C:relative_dir": false, "C:": false, `C:\work`: true, "C:/work": true, "/work": true} {
		err := MCPServerConfig{Type: MCPTransportStdio, Command: "npx", Cwd: cwd}.Validate()
		if (err == nil) != ok {
			t.Errorf("cwd %q: %v", cwd, err)
		}
	}
}

// null leaves a key unset, as it does for every other key.
func TestNullLeavesTheseKeysUnset(t *testing.T) {
	cfg, err := loadConfigText(t, `{"autoupdate": null}`)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AutoUpdateEnabled() {
		t.Error("autoupdate: null turned updates off")
	}
	if _, err := loadConfigText(t, "{\n  "+minimalModel+"\n  \"agents\": { \"a\": { \"tools\": null } }\n}"); err != nil {
		t.Errorf("tools: null: %v", err)
	}
	cfg, err = loadConfigText(t, "{\n  "+minimalModel+"\n  \"agents\": { \"a\": { \"steps\": null, \"maxSteps\": 5 } }\n}")
	if err != nil {
		t.Fatalf("steps: null beside maxSteps: %v", err)
	}
	if cfg.Agents["a"].Steps != 5 {
		t.Errorf("steps = %d, want maxSteps' 5", cfg.Agents["a"].Steps)
	}
	// And the other way round: a null maxSteps is no 0 to disagree with.
	cfg, err = loadConfigText(t, "{\n  "+minimalModel+"\n  \"agents\": { \"a\": { \"steps\": 5, \"maxSteps\": null } }\n}")
	if err != nil {
		t.Fatalf("maxSteps: null beside steps: %v", err)
	}
	if cfg.Agents["a"].Steps != 5 {
		t.Errorf("steps = %d, want 5", cfg.Agents["a"].Steps)
	}
}
