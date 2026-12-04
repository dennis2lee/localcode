package config

import (
	"context"
	"testing"
)

// A decision takes the skip_all answer it is given (WithSkipAll), false
// as much as true, and follows skip_permissions only when it is given
// none. A deny is never downgraded.
func TestADecisionTakesTheSkipAllItIsGiven(t *testing.T) {
	bg := context.Background()
	off, on := WithSkipAll(bg, false), WithSkipAll(bg, true)
	yes, no := true, false

	c := &Config{SkipPermissions: &yes}
	c.AddPermissionRuleRuntime(BashToolName, PermissionRule{Match: "rm *", Decision: DecisionDeny})
	for _, tc := range []struct {
		name    string
		ctx     context.Context
		def     *bool
		tool    string
		subject string
		want    Decision
	}{
		{"default on, none given", bg, &yes, "write_file", "a.txt", DecisionAllow},
		{"default on, off given", off, &yes, "write_file", "a.txt", DecisionAsk},
		{"default off, on given", on, &no, "write_file", "a.txt", DecisionAllow},
		{"default off, none given", bg, &no, "write_file", "a.txt", DecisionAsk},
		{"a redirect, off given", off, &yes, BashToolName, "ls > out.txt", DecisionAsk},
		{"a redirect, on given", on, &no, BashToolName, "ls > out.txt", DecisionAllow},
		{"a deny, on given", on, &yes, BashToolName, "rm a.txt", DecisionDeny},
	} {
		c.SetSkipPermissionsRuntime(*tc.def)
		if got := c.ResolvePermissionFor(tc.ctx, tc.tool, tc.subject, true); got != tc.want {
			t.Errorf("%s: %s %q is %v, want %v", tc.name, tc.tool, tc.subject, got, tc.want)
		}
	}
}
