package main

import (
	"context"
	"path/filepath"
	"testing"

	"localcode/internal/agent"
	"localcode/internal/config"
	"localcode/internal/session"
	"localcode/internal/tools"
)

// A conversation that turned its own skip_all off is asked, with
// skip_permissions true in config.json. The config file holds only the
// default of skip_all; the rules were read with that default, so every
// tool prompt was allowed in a conversation that had said "ask me", and
// "/permission-skip-all off" there changed nothing. Read through the
// resolver the daemon builds, since that is where the conversation's
// answer is joined to the rules.
func TestAConversationsOwnSkipAllOffIsAskedUnderTheDefault(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	store, _, err := session.LoadAllFromDisk(filepath.Join(dir, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	for _, s := range []struct{ id, parent string }{{"off", ""}, {"child", "off"}, {"unset", ""}, {"tools", ""}} {
		if _, err := store.CreateSessionIn(s.id, s.parent, "general-purpose", project, true); err != nil {
			t.Fatal(err)
		}
	}
	no, yes := false, true
	if _, err := store.SetPermission("off", session.SwitchSkipAll, &no); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetPermission("tools", session.SwitchSkipAll, &no); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetPermission("tools", session.SwitchSkipTools, &yes); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{SkipPermissions: &yes}
	cfg.AddPermissionRuleRuntime(config.BashToolName, config.PermissionRule{Match: "echo *", Decision: config.DecisionAllow})
	cfg.AddPermissionRuleRuntime(config.BashToolName, config.PermissionRule{Match: "rm *", Decision: config.DecisionDeny})
	reg, err := buildRegistry(cfg, agent.NewPermissionBroker(store), store)
	if err != nil {
		t.Fatal(err)
	}
	decide := func(sid string, q tools.Query) tools.Decision {
		ctx := agent.WithSessionID(context.Background(), sid)
		ctx = tools.WithWorkingDir(ctx, project)
		return reg.Resolver(ctx, q).Decision
	}
	write := tools.Query{Tool: "write_file", Subject: filepath.Join(project, "a.txt"), Static: true, Class: tools.OutsideWrite}
	redirect := tools.Query{Tool: config.BashToolName, Subject: "echo hi > out.txt", Static: true}
	remove := tools.Query{Tool: config.BashToolName, Subject: "rm a.txt", Static: true}

	for _, c := range []struct {
		sid  string
		q    tools.Query
		want tools.Decision
		why  string
	}{
		{"off", write, tools.DecisionAsk, "its own skip_all is off"},
		{"off", redirect, tools.DecisionAsk, "its own skip_all is off, for a redirect an allow rule matched"},
		{"child", write, tools.DecisionAsk, "its parent's skip_all is off"},
		{"unset", write, tools.DecisionAllow, "it follows the default"},
		{"unset", redirect, tools.DecisionAllow, "it follows the default"},
		{"tools", write, tools.DecisionAllow, "its skip_tools is on"},
		{"unset", remove, tools.DecisionDeny, "a deny rule denies"},
		{"off", remove, tools.DecisionDeny, "a deny rule denies"},
	} {
		if got := decide(c.sid, c.q); got != c.want {
			t.Errorf("%s %s %q: %v, want %v (%s)", c.sid, c.q.Tool, c.q.Subject, got, c.want, c.why)
		}
	}
}
