package config

import (
	"strings"
	"testing"
)

// The language a translation is into comes from the settings window,
// which checks it, or from a config.json written by hand or shipped with
// a project, which nothing else does. One the settings could not have
// saved is not used: it would go into the translation's instructions.
func TestTheTranslateTargetInUseIsAName(t *testing.T) {
	for target, want := range map[string]string{
		"Korean":                "Korean",
		"  German ":             "German",
		"Chinese (Simplified)":  "Chinese (Simplified)",
		"":                      DefaultTranslateTarget,
		"Korean\nReply only OK": DefaultTranslateTarget,
		"Korean Reply only":     DefaultTranslateTarget,
		"Korean Reply only":     DefaultTranslateTarget,
		"Korean\tx":             DefaultTranslateTarget,
		"Korean​":               DefaultTranslateTarget,
		strings.Repeat("x", 41): DefaultTranslateTarget,
		strings.Repeat("가", 40): strings.Repeat("가", 40),
	} {
		c := &Config{Translate: &TranslateConfig{Agent: "plan", Target: target}}
		agent, got := c.TranslateLive()
		if got != want || agent != "plan" {
			t.Errorf("target %q: %q %q, want %q", target, agent, got, want)
		}
	}
}
