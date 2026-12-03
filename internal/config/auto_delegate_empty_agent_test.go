package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The settings panel's "(no agent chosen)" writes "agent": "", and
// "/auto-delegate on" in a file with no auto_delegate block writes
// {"enabled": true}. Both mean "delegate nothing", which is how the
// daemon reads them while it runs, and both used to stop the next start
// with "auto_delegate: agent is required".
func TestAnAutoDelegateBlockWithNoAgentStillStarts(t *testing.T) {
	const base = `{
	  "providers": {"local": {"type": "openai-compat", "base_url": "http://127.0.0.1:1/v1"}},
	  "profiles": {"p": {"provider": "local", "model": "m"}},
	  "agents": {"explore": {"profile": "p"}, "build": {"profile": "p"}},
	  "default_profile": "p",
	  "auto_delegate": {"enabled": true, "agent": "explore", "match": ["where is *"]}
	}`
	for _, tc := range []struct {
		name  string
		write func(path string) error
	}{
		{"no agent chosen in the panel", func(path string) error { return SetAutoDelegateTargetInFile(path, "", nil) }},
		{"switched on with no block", func(path string) error {
			if err := os.WriteFile(path, []byte(strings.Replace(base, `,
	  "auto_delegate": {"enabled": true, "agent": "explore", "match": ["where is *"]}`, "", 1)), 0o644); err != nil {
				return err
			}
			return SetAutoDelegateEnabledInFile(path, true)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(base), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := tc.write(path); err != nil {
				t.Fatalf("write: %v", err)
			}
			cfg, err := LoadFile(path)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			if cfg.AutoDelegate == nil || cfg.AutoDelegate.Agent != "" {
				t.Fatalf("precondition: want a block with no agent, got %+v", cfg.AutoDelegate)
			}
			if err := cfg.Validate(); err != nil {
				t.Errorf("a block with no agent stops the start: %v", err)
			}
		})
	}
}

// A name that is no agent is still refused: the relaxation is for the
// empty name only.
func TestAnAutoDelegateAgentThatDoesNotExistIsStillRefused(t *testing.T) {
	cfg := &Config{
		Providers:      map[string]ProviderConfig{"local": {Type: ProviderOpenAICompat, BaseURL: "http://127.0.0.1:1/v1"}},
		Profiles:       map[string]Profile{"p": {Provider: "local", Model: "m"}},
		Agents:         map[string]AgentConfig{"explore": {Profile: "p"}},
		DefaultProfile: "p",
		AutoDelegate:   &AutoDelegateConfig{Enabled: true, Agent: "nobody"},
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "nobody") {
		t.Errorf("an unknown auto_delegate agent: err = %v, want a refusal naming it", err)
	}
}
