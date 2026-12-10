package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/commands"
	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/session"
	"localcode/internal/skills"
	"localcode/internal/tools"
)

// boundaryRig is a broker in front of read_file and write_file, with the
// workspace boundary on, as the daemon wires it.
func boundaryRig(t *testing.T) (store *session.Store, broker *PermissionBroker, reg *tools.Registry, sid, ws string) {
	t.Helper()
	ws = t.TempDir()
	store, err := session.NewStore("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	sid = "s-boundary"
	if _, err := store.CreateSessionIn(sid, "", "general-purpose", ws, true); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	broker = NewPermissionBroker(store)
	policy := NewPermissionPolicy(store, cfg)
	broker.SetPolicy(policy, nil)
	reg = tools.NewRegistry(broker.Func())
	tp := policy.ToolsPolicy()
	reg.Resolver = tools.ComposeResolver(
		func(ctx context.Context, toolName, subject string, static bool) tools.Decision {
			ctx = config.WithSkipAll(ctx, tp.SkipAll(ctx))
			return tools.Decision(cfg.ResolvePermissionFor(ctx, toolName, subject, static))
		},
		tp,
	)
	reg.Register(tools.ReadFile{})
	reg.Register(tools.WriteFile{})
	return store, broker, reg, sid, ws
}

// answering runs call, answers the first question it raises with allow
// and scope, and reports the question (nil when none was asked).
func answering(t *testing.T, store *session.Store, broker *PermissionBroker, sid string, allow bool, scope string, call func() tools.Result) (map[string]any, tools.Result) {
	t.Helper()
	before := len(mustEvents(t, store, sid))
	done := make(chan tools.Result, 1)
	go func() { done <- call() }()
	var asked map[string]any
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case res := <-done:
			return asked, res
		default:
		}
		if asked == nil {
			for _, ev := range mustEvents(t, store, sid)[before:] {
				if ev.Type == events.TypePermissionRequest {
					asked = ev.Data
					id, _ := ev.Data["id"].(string)
					broker.Resolve(id, allow, scope)
					break
				}
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the call did not return")
	return nil, tools.Result{}
}

func writeCall(reg *tools.Registry, ctx context.Context, path, content string) func() tools.Result {
	in, _ := json.Marshal(map[string]string{"path": path, "content": content})
	return func() tools.Result { return reg.Call(ctx, "write_file", in, "") }
}

// A boundary question is asked whatever the tool's rules allow, and an
// "allow for this session" is one of those rules. A grant for notes.txt
// covered notes.txt once it was a link out of the workspace, and a path
// in a workspace the conversation had moved away from.
func TestASessionGrantDoesNotAnswerABoundaryQuestion(t *testing.T) {
	t.Run("a file replaced by a link out", func(t *testing.T) {
		store, broker, reg, sid, ws := boundaryRig(t)
		target := filepath.Join(t.TempDir(), "target.txt")
		if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx := tools.WithWorkingDir(WithSessionID(context.Background(), sid), ws)
		if asked, res := answering(t, store, broker, sid, true, ScopeSession, writeCall(reg, ctx, "notes.txt", "v1")); asked == nil || res.IsError {
			t.Fatalf("the first write: asked=%v %+v", asked, res)
		}
		notes := filepath.Join(ws, "notes.txt")
		if err := os.Remove(notes); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, notes); err != nil {
			t.Skipf("symlink: %v", err)
		}
		asked, _ := answering(t, store, broker, sid, false, ScopeOnce, writeCall(reg, ctx, "notes.txt", "OVERWRITTEN"))
		if asked == nil || asked["outside"] != "write" {
			t.Errorf("no boundary question for a write through a link out of the workspace: %v", asked)
		}
		if got, _ := os.ReadFile(target); string(got) != "original" {
			t.Errorf("the file outside became %q", got)
		}
	})

	t.Run("the workspace the conversation left", func(t *testing.T) {
		store, broker, reg, sid, ws1 := boundaryRig(t)
		old := filepath.Join(ws1, "old.txt")
		ctx1 := tools.WithWorkingDir(WithSessionID(context.Background(), sid), ws1)
		if asked, res := answering(t, store, broker, sid, true, ScopeSession, writeCall(reg, ctx1, old, "v1")); asked == nil || res.IsError {
			t.Fatalf("the first write: asked=%v %+v", asked, res)
		}
		ctx2 := tools.WithWorkingDir(WithSessionID(context.Background(), sid), t.TempDir())
		asked, _ := answering(t, store, broker, sid, false, ScopeOnce, writeCall(reg, ctx2, old, "v2"))
		if asked == nil || asked["outside"] != "write" {
			t.Errorf("no boundary question for a write to the old workspace: %v", asked)
		}
		if got, _ := os.ReadFile(old); string(got) != "v1" {
			t.Errorf("the old workspace's file became %q", got)
		}
		// The control: inside the workspace the grant still answers.
		if asked, res := answering(t, store, broker, sid, false, ScopeOnce, writeCall(reg, ctx1, old, "v3")); asked != nil || res.IsError {
			t.Errorf("the session grant no longer covers its own workspace: asked=%v %+v", asked, res)
		}
	})
}

// A directory approved for reading covers what is in it, not a link in
// it that leads somewhere else.
func TestAnApprovedDirectoryDoesNotCoverALinkOutOfIt(t *testing.T) {
	store, broker, reg, sid, ws := boundaryRig(t)
	approved, secret := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(approved, "ok.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	creds := filepath.Join(secret, "creds.txt")
	if err := os.WriteFile(creds, []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(creds, filepath.Join(approved, "escape.txt")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	ctx := tools.WithWorkingDir(WithSessionID(context.Background(), sid), ws)
	read := func(path string) func() tools.Result {
		in, _ := json.Marshal(map[string]string{"path": path})
		return func() tools.Result { return reg.Call(ctx, "read_file", in, "") }
	}
	if asked, res := answering(t, store, broker, sid, true, ScopeOutsideDir, read(filepath.Join(approved, "ok.txt"))); asked == nil || res.IsError {
		t.Fatalf("approving the directory: asked=%v %+v", asked, res)
	}
	asked, res := answering(t, store, broker, sid, false, ScopeOnce, read(filepath.Join(approved, "escape.txt")))
	if asked == nil || strings.Contains(res.Content, "SECRET") {
		t.Errorf("a link in the approved directory was read without a question: %q", res.Content)
	}
	if asked != nil {
		if dir, _ := asked["outside_dir"].(string); dir != physicalPath(t, secret) {
			t.Errorf("the question names %q, want where the link leads, %q", dir, physicalPath(t, secret))
		}
	}
	// The control: the approved directory's own files still do not ask.
	if asked, res := answering(t, store, broker, sid, false, ScopeOnce, read(filepath.Join(approved, "ok.txt"))); asked != nil || res.IsError {
		t.Errorf("the approved directory asks again: asked=%v %+v", asked, res)
	}
}

func physicalPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A boundary question offers neither "allow for this session" nor
// "always", and a client that sends one anyway grants this use only:
// nothing in config.json, and the next call asks again.
func TestABoundaryQuestionGrantsOnlyThisUseWhateverTheScope(t *testing.T) {
	for _, scope := range []string{ScopeSession, ScopeAlways} {
		t.Run(scope, func(t *testing.T) {
			store, broker, reg, sid, ws := boundaryRig(t)
			cfgPath := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(cfgPath, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			broker.ConfigPath = cfgPath
			file := filepath.Join(t.TempDir(), "f.txt")
			if err := os.WriteFile(file, []byte("hi"), 0o600); err != nil {
				t.Fatal(err)
			}
			ctx := tools.WithWorkingDir(WithSessionID(context.Background(), sid), ws)
			in, _ := json.Marshal(map[string]string{"path": file})
			call := func() tools.Result { return reg.Call(ctx, "read_file", in, "") }
			asked, res := answering(t, store, broker, sid, true, scope, call)
			if asked == nil || res.IsError {
				t.Fatalf("asked=%v %+v", asked, res)
			}
			if always, _ := asked["can_always"].(bool); always {
				t.Error("the boundary question offered always")
			}
			if raw, _ := os.ReadFile(cfgPath); strings.Contains(string(raw), "read_file") {
				t.Errorf("config.json gained a rule: %s", raw)
			}
			if asked, _ := answering(t, store, broker, sid, false, ScopeOnce, call); asked == nil {
				t.Error("the next read outside was not asked")
			}
		})
	}
	// The control: an ordinary question still offers always.
	store, broker, reg, sid, ws := boundaryRig(t)
	broker.ConfigPath = filepath.Join(t.TempDir(), "config.json")
	ctx := tools.WithWorkingDir(WithSessionID(context.Background(), sid), ws)
	if asked, _ := answering(t, store, broker, sid, false, ScopeOnce, writeCall(reg, ctx, "a.txt", "x")); asked == nil || asked["can_always"] != true {
		t.Errorf("an ordinary question: %v", asked)
	}
}

// A lookup that arrives while the log is being read waits for the read,
// rather than finding the session marked read with nothing installed.
func TestALookupDuringTheFirstReadOfALogWaitsForIt(t *testing.T) {
	store, err := session.NewStore("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	const sid = "s-hydrate"
	if _, err := store.CreateSessionIn(sid, "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	store.Append(sid, events.TypePermissionRequest, map[string]any{"id": "old-1", "tool": "write_file", "rule": "foo.txt"})
	store.Append(sid, events.TypePermissionResolved, map[string]any{"id": "old-1", "allow": true, "scope": ScopeSession})

	broker := NewPermissionBroker(store)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	hydrateBarrier = func() {
		once.Do(func() { close(entered) })
		<-release
	}
	t.Cleanup(func() { hydrateBarrier = nil })

	first := make(chan bool, 1)
	go func() { first <- broker.isGranted(sid, "write_file", "foo.txt") }()
	<-entered
	second := make(chan bool, 1)
	go func() { second <- broker.isGranted(sid, "write_file", "foo.txt") }()
	// Long enough for the second lookup to reach the session while the
	// first read is held. Short of that, the test passes without having
	// tested anything, never the other way.
	time.Sleep(100 * time.Millisecond)
	close(release)
	if !<-first || !<-second {
		t.Error("a lookup made during the first read did not see the grant it was reading")
	}
}

// A read of a session's log under way when the session is forgotten
// installs nothing after it, and the log is not read again: a deleted
// session's grants stay gone, for an id used again.
func TestAReadUnderWayWhenASessionIsForgottenInstallsNothing(t *testing.T) {
	store, err := session.NewStore("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	const sid = "s-forget"
	if _, err := store.CreateSessionIn(sid, "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	store.Append(sid, events.TypePermissionRequest, map[string]any{"id": "old-1", "tool": "write_file", "rule": "foo.txt"})
	store.Append(sid, events.TypePermissionResolved, map[string]any{"id": "old-1", "allow": true, "scope": ScopeSession})

	broker := NewPermissionBroker(store)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	hydrateBarrier = func() {
		once.Do(func() { close(entered) })
		<-release
	}
	t.Cleanup(func() { hydrateBarrier = nil })
	first := make(chan struct{})
	go func() {
		broker.isGranted(sid, "write_file", "foo.txt")
		close(first)
	}()
	<-entered
	broker.ForgetSession(sid)
	close(release)
	<-first
	if broker.isGranted(sid, "write_file", "foo.txt") {
		t.Error("a forgotten session's grant came back")
	}
	// The control: a session not forgotten reads the same log.
	if !NewPermissionBroker(store).isGranted(sid, "write_file", "foo.txt") {
		t.Error("the grant is not in the log")
	}
}

// "/reset-skills" swaps the lists while another conversation's turn reads
// them. Meaningful under -race.
func TestTheCommandListsAreReadUnderTheirLock(t *testing.T) {
	loop := invocableLoop(t, true)
	loop.Config.ModelCommands = []string{"/compact"}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 200 {
			loop.SetCommands([]commands.Command{{Name: "a", ModelInvocable: true}})
			loop.SetSkills([]skills.Skill{{Name: "b", ModelInvocable: true}}, "")
		}
	}()
	go func() {
		defer wg.Done()
		for range 200 {
			loop.modelCommands()
			loop.commandDescription("/a")
			loop.matchCustomCommand("/a")
			loop.refusedInvocable()
		}
	}()
	wg.Wait()
}

// The switch is live: turned off after the tool list was built, the call
// is refused; turned off after the booking, the booking does not run.
func TestTheModelInvocableSwitchStopsACallAlreadyMade(t *testing.T) {
	loop := invocableLoop(t, false)
	loop.Config.ModelCommands = []string{"/compact"}
	res := NewCommandTool(loop).Execute(WithSessionID(context.Background(), "s1"), json.RawMessage(`{"name":"/compact"}`))
	if !res.IsError || !res.Refused {
		t.Errorf("with the switch off: %+v", res)
	}
	if line, booked := loop.takePendingCommand("s1"); booked {
		t.Errorf("booked %q with the switch off", line)
	}
}

func TestASwitchTurnedOffAfterTheBookingStopsIt(t *testing.T) {
	model := &booksThenAnswers{name: "/tidy-context"}
	loop := newSmartLoop(t, model.server(t).URL)
	loop.Config.SetModelInvocableRuntime(true)
	model.beforeAnswer = func() { loop.Config.SetModelInvocableRuntime(false) }
	loop.Commands = []commands.Command{{
		Name: "tidy-context", Description: "tidy", ModelInvocable: true,
		Body: "SUMMARISE WHAT IS OPEN",
	}}
	loop.Tools.Register(NewCommandTool(loop))
	if _, err := loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if err := loop.SendMessage(context.Background(), "s1", "general-purpose", "tidy up"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	for _, u := range model.seen {
		if strings.Contains(u, "SUMMARISE WHAT IS OPEN") {
			t.Errorf("the booked command ran after the switch was turned off; turns %q", model.seen)
		}
	}
	if model.turns != 2 {
		t.Errorf("the model was asked %d times, want 2 (the call, then the answer)", model.turns)
	}
}
