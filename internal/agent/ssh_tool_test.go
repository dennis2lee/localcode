package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"localcode/internal/config"
	"localcode/internal/sshterm"
	"localcode/internal/tools"
)

// The ssh tool's offer and its refusals. A live connection is sshterm's
// to test; here the question is what the tool lets through, and under
// which rule.

func sshLoop(t *testing.T) *Loop {
	t.Helper()
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	home := t.TempDir()
	m := sshterm.NewManager(sshterm.Options{Home: home, DataDir: filepath.Join(home, "data"), LocalUser: "me"})
	loop.SSH = m
	t.Cleanup(func() { m.CloseAll("test over", true) })
	loop.Tools.Register(NewSSHTool(loop))
	return loop
}

func TestSSHIsOfferedWhileOnToATurnSomebodyCanAnswer(t *testing.T) {
	loop := sshLoop(t)
	ctx := WithSessionID(context.Background(), "s1")
	offered := func(ctx context.Context) bool { return !loop.hiddenTools(ctx)[SSHToolName] }
	loop.Config.SetSSHRuntime(false)
	if offered(ctx) {
		t.Error("offered with the setting off")
	}
	loop.Config.SetSSHRuntime(true)
	if !offered(ctx) {
		t.Error("not offered with the setting on")
	}
	// Unlike the browser, no window has to be showing the conversation:
	// a terminal the model works in does not vanish because the person
	// looked elsewhere.
	if !offered(WithSessionID(context.Background(), "s2")) {
		t.Error("not offered to another conversation")
	}
	if offered(WithUnattended(ctx)) {
		t.Error("offered to an unattended turn, where nobody answers a password")
	}
	loop.SSH = nil
	if offered(ctx) {
		t.Error("offered with no SSH manager")
	}
}

func execSSH(t *testing.T, loop *Loop, ctx context.Context, in map[string]any) tools.Result {
	t.Helper()
	b, _ := json.Marshal(in)
	return loop.Tools.Call(ctx, SSHToolName, b, "")
}

// allowAll answers every permission question yes, so a refusal in a
// test is a rule's.
func allowAll(loop *Loop) {
	reg := tools.NewRegistry(func(context.Context, tools.Ask) (bool, error) { return true, nil })
	// The rules in config decide, as cmd/localcode wires them.
	reg.Resolver = tools.ComposeResolver(
		func(ctx context.Context, toolName, subject string, static bool) tools.Decision {
			return tools.Decision(loop.Config.ResolvePermissionFor(ctx, toolName, subject, static))
		},
		NewPermissionPolicy(loop.Store, loop.Config).ToolsPolicy(),
	)
	reg.Register(NewSSHTool(loop))
	loop.Tools = reg
}

func TestADenyRuleKeepsTheModelOffAHostByEitherName(t *testing.T) {
	loop := sshLoop(t)
	allowAll(loop)
	loop.Config.SetSSHRuntime(true)
	ctx := WithSessionID(context.Background(), "s1")
	// Without the rule, the same connect goes ahead (to nowhere).
	if res := execSSH(t, loop, ctx, map[string]any{"action": "connect", "host": "127.0.0.1:1"}); res.Refused {
		t.Fatalf("refused with no rule: %+v", res)
	}
	loop.Config.Permissions = map[string]config.ToolPermission{
		config.SSHConnectToolName: {Rules: []config.PermissionRule{{Match: "*prod*", Decision: config.DecisionDeny}}},
	}
	before := len(loop.SSH.List("s1"))
	// The host as an alias, as a name, and in capitals: host names are not
	// case sensitive, and a rule written in lower case covers them.
	for _, host := range []string{"prod-db", "deploy@prod.example.com:2222", "PROD.example.com", "Prod-db"} {
		res := execSSH(t, loop, ctx, map[string]any{"action": "connect", "host": host})
		if !res.Refused || len(loop.SSH.List("s1")) != before {
			t.Fatalf("%s: %+v", host, res)
		}
	}
}

// A sub-agent is offered ssh: its terminals open in the conversation's
// panel (ssh_task_test.go).
func TestADelegatedSubAgentIsOfferedSSH(t *testing.T) {
	loop := sshLoop(t)
	loop.Config.SetSSHRuntime(true)
	if _, err := loop.Store.CreateSession("parent", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if _, err := loop.Store.CreateSession("child", "parent", "general-purpose", false); err != nil {
		t.Fatal(err)
	}
	if loop.hiddenTools(WithSessionID(context.Background(), "parent"))[SSHToolName] {
		t.Fatal("hidden from the conversation")
	}
	if loop.hiddenTools(withTaskTurn(WithSessionID(context.Background(), "child"), "child"))[SSHToolName] {
		t.Fatal("hidden from a sub-agent")
	}
}

// A line the rules deny is not sent with type either.
func TestADeniedCommandCannotBeTyped(t *testing.T) {
	loop := sshLoop(t)
	loop.Config.Permissions = map[string]config.ToolPermission{
		config.SSHToolName: {Rules: []config.PermissionRule{{Match: "rm *", Decision: config.DecisionDeny}}},
	}
	loop.Config.SetSkipPermissionsRuntime(true)
	tool := NewSSHTool(loop)
	info := sshterm.Info{Integrated: true, Shell: "bash"}
	for _, c := range []struct {
		text  string
		enter bool
		want  bool
	}{
		{"rm -rf x", true, true},
		{"ls\nrm -rf x\n", false, true},
		{"rm -rf x", false, false},
		{"ls -la", true, false},
	} {
		if got := tool.deniedLines(context.Background(), info, c.text, c.enter) != ""; got != c.want {
			t.Errorf("%q (enter %v): denied %v", c.text, c.enter, got)
		}
	}
}

func TestTheSSHToolRefusesWhatItCannotDoAsAsked(t *testing.T) {
	loop := sshLoop(t)
	loop.Config.SetSSHRuntime(true)
	ctx := WithSessionID(context.Background(), "s1")
	for _, c := range []struct {
		in   map[string]any
		want string
	}{
		{map[string]any{"action": "run", "command": "ls"}, "no SSH terminal"},
		{map[string]any{"action": "connect"}, "needs a host"},
		{map[string]any{"action": "connect", "host": "bad host"}, "printable ASCII"},
		{map[string]any{"action": "connect", "host": "호스트"}, "printable ASCII"},
		{map[string]any{"action": "connect", "host": "h:22", "port": 23}, "port once"},
		{map[string]any{"action": "read", "terminal": "t9"}, "no terminal"},
	} {
		res := execSSH(t, loop, ctx, c.in)
		if !res.IsError || !strings.Contains(res.Content, c.want) {
			t.Errorf("%v: %q", c.in, res.Content)
		}
	}
	loop.Config.SetSSHRuntime(false)
	if res := execSSH(t, loop, ctx, map[string]any{"action": "list"}); !res.Refused {
		t.Fatalf("with SSH off: %+v", res)
	}
}

func TestTheModelCannotCloseATerminalThePersonOpenedOrHolds(t *testing.T) {
	loop := sshLoop(t)
	loop.Config.SetSSHRuntime(true)
	ctx := WithSessionID(context.Background(), "s1")
	person, err := loop.SSH.Open("s1", "127.0.0.1:1", sshterm.ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	res := execSSH(t, loop, ctx, map[string]any{"action": "close", "terminal": person.ID})
	if !res.Refused || !strings.Contains(res.Content, "opened by the user") {
		t.Fatalf("closing the person's terminal: %+v", res)
	}
	mine, _ := loop.SSH.Open("s1", "127.0.0.1:1", sshterm.ByModel)
	mine.SetHold(true)
	res = execSSH(t, loop, ctx, map[string]any{"action": "close", "terminal": mine.ID})
	if !res.Refused {
		t.Fatalf("closing a held terminal: %+v", res)
	}
	mine.SetHold(false)
	if res := execSSH(t, loop, ctx, map[string]any{"action": "close", "terminal": mine.ID}); res.IsError {
		t.Fatalf("closing its own: %+v", res)
	}
}

func TestConnectSubjectNamesTheAliasTheTargetAndTheHops(t *testing.T) {
	r := sshterm.Route{
		Asked:  sshterm.Spec{Host: "prod-db"},
		Target: sshterm.Target{Host: "10.0.0.5", User: "deploy", Port: 22},
		Hops:   []sshterm.Target{{Host: "bastion", User: "me", Port: 22}},
	}
	if got := connectSubject(r); got != "prod-db deploy@10.0.0.5:22 via me@bastion:22" {
		t.Fatalf("%q", got)
	}
	r.Asked.Host = "10.0.0.5"
	r.Hops = nil
	if got := connectSubject(r); got != "deploy@10.0.0.5:22" {
		t.Fatalf("%q", got)
	}
}

// A remote command is decided as a bash line is: each segment on its
// own, so an allow for "ls *" does not run what is chained after it. And
// a line split for a shell that is not known to split it that way is not
// allowed by the split.
func TestRemoteCommandsAreDecidedSegmentBySegment(t *testing.T) {
	cfg := &config.Config{Permissions: map[string]config.ToolPermission{
		config.SSHToolName: {Rules: []config.PermissionRule{
			{Match: "ls *", Decision: config.DecisionAllow},
			{Match: "rm *", Decision: config.DecisionDeny},
		}},
	}}
	posix := config.WithRemoteShell(context.Background(), true)
	cases := []struct {
		ctx  context.Context
		cmd  string
		want config.Decision
	}{
		{posix, "ls -la", config.DecisionAllow},
		{posix, "ls -la && rm -rf ~", config.DecisionDeny},
		{posix, "ls -la; whoami", config.DecisionAsk},
		{posix, "ls $(rm x)", config.DecisionDeny},
		{context.Background(), "ls -la", config.DecisionAsk},
		{posix, "", config.DecisionAllow},
	}
	for _, c := range cases {
		if got := cfg.ResolvePermissionFor(c.ctx, config.SSHToolName, c.cmd, true); got != c.want {
			t.Errorf("%q: %s, want %s", c.cmd, got, c.want)
		}
	}
	// The grant "allow for this session" writes is the program's.
	if r := config.PermissionRuleFor(config.SSHToolName, "systemctl status nginx"); r.Match != "systemctl *" {
		t.Errorf("grant %q", r.Match)
	}
	// A deny for everything over ssh refuses the call itself.
	cfg.Permissions[config.SSHToolName] = config.ToolPermission{Rules: []config.PermissionRule{{Match: "*", Decision: config.DecisionDeny}}}
	if got := cfg.ResolvePermissionFor(context.Background(), config.SSHToolName, "", false); got != config.DecisionDeny {
		t.Errorf("ssh denied outright: %s", got)
	}
}

func TestTheSSHCommandTurnsItOnAndOff(t *testing.T) {
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	closed := 0
	loop.CloseSSH = func() { closed++ }
	const sid = "s1"
	if _, err := loop.Store.CreateSession(sid, "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	loop.Config.SetSSHRuntime(false)
	if out := replyTo(t, loop, sid, "/ssh on"); !strings.Contains(out, "ssh: on") || !strings.Contains(out, "SSH panel") {
		t.Errorf("/ssh on said %q", out)
	}
	if !loop.Config.SSHLive() {
		t.Error("the setting did not turn on")
	}
	if out := replyTo(t, loop, sid, "/ssh"); !strings.Contains(out, "ssh: off") || !strings.Contains(out, "closed") {
		t.Errorf("/ssh said %q", out)
	}
	if loop.Config.SSHLive() || closed != 1 {
		t.Errorf("off left the setting %v and closed connections %d time(s); want off, once", loop.Config.SSHLive(), closed)
	}
	if out := replyTo(t, loop, sid, "/ssh maybe"); !strings.Contains(out, "usage") {
		t.Errorf("a bad argument said %q", out)
	}
}

func TestTheSSHRestoreCommandTurnsItOnAndOff(t *testing.T) {
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	var told []bool
	loop.SetSSHRestore = func(on bool) { told = append(told, on) }
	closed := 0
	loop.CloseSSH = func() { closed++ }
	const sid = "s1"
	if _, err := loop.Store.CreateSession(sid, "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	loop.Config.SetSSHRuntime(true)
	if !loop.Config.SSHRestoreLive() {
		t.Fatal("restore is off before anything set it")
	}
	if out := replyTo(t, loop, sid, "/ssh restore off"); !strings.Contains(out, "ssh restore: off") {
		t.Errorf("/ssh restore off said %q", out)
	}
	if out := replyTo(t, loop, sid, "/ssh Restore"); !strings.Contains(out, "ssh restore: on") || !strings.Contains(out, "directory") {
		t.Errorf("/ssh Restore said %q", out)
	}
	if !loop.Config.SSHRestoreLive() || len(told) != 2 || told[0] || !told[1] {
		t.Errorf("setting %v, daemon told %v", loop.Config.SSHRestoreLive(), told)
	}
	// SSH itself is not touched.
	if !loop.Config.SSHLive() || closed != 0 {
		t.Errorf("ssh %v, closed %d", loop.Config.SSHLive(), closed)
	}
	if out := replyTo(t, loop, sid, "/ssh restore maybe"); !strings.Contains(out, "usage: /ssh [on|off], or /ssh restore [on|off]") {
		t.Errorf("a bad argument said %q", out)
	}
}

func TestARestoredTerminalTellsTheModelWhatCameBack(t *testing.T) {
	base := sshterm.Info{ID: "t1", Target: "me@host:22", State: sshterm.StateConnected, Restored: true, RestoreDir: "/srv/app"}
	for result, want := range map[string]string{
		sshterm.RestoreReturned:    "back in /srv/app",
		sshterm.RestoreFailed:      "could not go back to /srv/app",
		sshterm.RestoreNotTried:    "did not go back to /srv/app",
		sshterm.RestoreUnconfirmed: "has not said where it is",
		"":                         "going back to /srv/app",
	} {
		i := base
		i.RestoreResult = result
		got := describeTerminal(i, "SSH panel")
		if !strings.Contains(got, "reconnected when localcode restarted") || !strings.Contains(got, "a new shell") || !strings.Contains(got, want) {
			t.Errorf("%q: %s", result, got)
		}
	}
	none := base
	none.RestoreDir = ""
	if got := describeTerminal(none, "SSH panel"); !strings.Contains(got, "a new shell") || strings.Contains(got, "back") {
		t.Errorf("no directory: %s", got)
	}
	ended := base
	ended.State = sshterm.StateEnded
	if got := describeTerminal(ended, "SSH panel"); strings.Contains(got, "restarted") {
		t.Errorf("ended: %s", got)
	}
	plain := sshterm.Info{ID: "t2", Target: "me@host:22", State: sshterm.StateConnected}
	if got := describeTerminal(plain, "SSH panel"); strings.Contains(got, "restarted") {
		t.Errorf("not restored: %s", got)
	}
}

func TestTheBrowserRestoreCommandTurnsItOnAndOff(t *testing.T) {
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	var told []bool
	loop.SetBrowserRestore = func(on bool) { told = append(told, on) }
	closed := 0
	loop.CloseBrowser = func() { closed++ }
	const sid = "s1"
	if _, err := loop.Store.CreateSession(sid, "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	loop.Config.SetBrowserRuntime(true)
	if !loop.Config.BrowserRestoreLive() {
		t.Fatal("restore is off before anything set it")
	}
	if out := replyTo(t, loop, sid, "/browser restore off"); !strings.Contains(out, "browser restore: off") {
		t.Errorf("/browser restore off said %q", out)
	}
	if out := replyTo(t, loop, sid, "/browser restore"); !strings.Contains(out, "browser restore: on") || !strings.Contains(out, "browser panel") {
		t.Errorf("/browser restore said %q", out)
	}
	if !loop.Config.BrowserRestoreLive() || len(told) != 2 || told[0] || !told[1] {
		t.Errorf("setting %v, daemon told %v", loop.Config.BrowserRestoreLive(), told)
	}
	if !loop.Config.BrowserLive() || closed != 0 {
		t.Errorf("browser %v, closed %d", loop.Config.BrowserLive(), closed)
	}
	if out := replyTo(t, loop, sid, "/browser restore maybe"); !strings.Contains(out, "usage: /browser [on|off], or /browser restore [on|off]") {
		t.Errorf("a bad argument said %q", out)
	}
}
