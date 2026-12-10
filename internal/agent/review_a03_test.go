package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/provider"
	"localcode/internal/session"
	"localcode/internal/tools"
)

// Tests for what the review of delegation and orchestration found.

func a03Bool(b bool) *bool { return &b }

// a03Provider answers every request with the events f returns.
type a03Provider func(ctx context.Context, req provider.ChatRequest) ([]provider.StreamEvent, error)

func (f a03Provider) Chat(ctx context.Context, req provider.ChatRequest) (<-chan provider.StreamEvent, error) {
	evs, err := f(ctx, req)
	if err != nil {
		return nil, err
	}
	ch := make(chan provider.StreamEvent, len(evs))
	for _, ev := range evs {
		ch <- ev
	}
	close(ch)
	return ch, nil
}

func a03Text(text string) []provider.StreamEvent {
	return []provider.StreamEvent{
		{Type: provider.EventTextDelta, TextDelta: text},
		{Type: provider.EventMessageStop, StopReason: "end_turn"},
	}
}

func a03Call(id, name, input, stop string) []provider.StreamEvent {
	return []provider.StreamEvent{
		{Type: provider.EventToolUseStart, ToolUseID: id, ToolName: name},
		{Type: provider.EventToolUseEnd, ToolUseID: id, ToolInput: json.RawMessage(input)},
		{Type: provider.EventMessageStop, StopReason: stop},
	}
}

type a03Tool struct{ name string }

func (s a03Tool) Name() string                            { return s.name }
func (s a03Tool) Description() string                     { return s.name }
func (s a03Tool) InputSchema() json.RawMessage            { return json.RawMessage(`{"type":"object"}`) }
func (s a03Tool) RequiresPermission(json.RawMessage) bool { return false }
func (s a03Tool) Execute(context.Context, json.RawMessage) tools.Result {
	return tools.Result{Content: "ok"}
}

// a03Loop is a loop whose every provider is prov, with stand-ins for the
// file tools and the real delegation tools.
func a03Loop(t *testing.T, rootCtx context.Context, cfg *config.Config, prov provider.Provider) (*Loop, *TaskManager) {
	t.Helper()
	store, err := session.NewStore("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	reg := tools.NewRegistry(nil)
	for _, name := range []string{"read_file", "write_file", "edit", "bash", "glob", "grep", "check", tools.ViewImageName} {
		reg.Register(a03Tool{name: name})
	}
	if prov == nil {
		prov = a03Provider(func(context.Context, provider.ChatRequest) ([]provider.StreamEvent, error) {
			return a03Text("ok"), nil
		})
	}
	providers := map[string]provider.Provider{}
	for name := range cfg.Providers {
		providers[name] = prov
	}
	loop := New(store, reg, providers, cfg)
	tm := NewTaskManager(rootCtx, loop, 4)
	reg.Register(NewTaskTool(tm, loop.DelegatableAgents))
	reg.Register(NewTaskBackgroundTool(tm, loop.DelegatableAgents))
	reg.Register(NewTaskCollectTool(tm))
	reg.Register(NewOrchestrateTool(loop))
	reg.Register(NewAnswerTool())
	reg.Register(VerdictTool{})
	reg.Register(NewSessionReadTool(loop))
	reg.Register(NewUpdatePlanTool(loop))
	reg.Register(NewAskUserTool(loop))
	return loop, tm
}

func a03Config(agents map[string]config.AgentConfig, profiles map[string]config.Profile) *config.Config {
	if profiles == nil {
		profiles = map[string]config.Profile{"p1": {Provider: "p", Model: "test-model"}}
	}
	return &config.Config{
		DefaultProfile: "p1",
		Providers:      map[string]config.ProviderConfig{"p": {Type: config.ProviderOpenAICompat}},
		Profiles:       profiles,
		Agents:         agents,
	}
}

// A stage's role does not give back a tool the agent switched off.
func TestAStageRoleKeepsTheToolsAnAgentSwitchedOff(t *testing.T) {
	cfg := a03Config(map[string]config.AgentConfig{
		"restricted": {Profile: "p1", ToolSwitches: map[string]bool{"bash": false, "write_file": false, "edit": false}},
		"other":      {Profile: "p1"},
	}, nil)
	loop, _ := a03Loop(t, context.Background(), cfg, nil)
	ctx := config.WithOrchestrate(context.Background(), true)
	got := loop.toolsForRole(ctx, "restricted", "builder")
	for _, off := range []string{"bash", "write_file", "edit"} {
		if tools.IsAllowed(got, off) {
			t.Errorf("a builder stage gave back %q, which the agent switched off: %v", off, got)
		}
	}
	if !tools.IsAllowed(got, "read_file") || !tools.IsAllowed(got, answerToolName) {
		t.Errorf("a builder stage lost what the agent kept: %v", got)
	}
}

// An agent that switches every tool off is offered none, not all.
func TestEveryToolSwitchedOffOffersNone(t *testing.T) {
	off := map[string]bool{}
	for _, name := range []string{"read_file", "write_file", "edit", "bash", "glob", "grep", "check", "view_image", "session_read"} {
		off[name] = false
	}
	cfg := a03Config(map[string]config.AgentConfig{"notools": {Profile: "p1", ToolSwitches: off}}, nil)
	loop, _ := a03Loop(t, context.Background(), cfg, nil)
	ctx := context.Background()
	allowed := loop.toolsForTurn(ctx, cfg.Agents["notools"])
	if offered := loop.Tools.NamesFor(ctx, allowed); len(offered) > 0 {
		t.Errorf("an agent with every tool switched off was offered %v (allowlist %v)", offered, allowed)
	}
}

// An agent's own list is still filtered by what the turn hides from
// everyone: session_read in a sub-agent, delegation with orchestration
// off, a question in a sub-agent. view_image stays, and refuses for a
// model that cannot see (TestAModelThatCannotSeeIsNotSentAnImage).
func TestAnAgentsOwnToolListLosesWhatTheTurnHides(t *testing.T) {
	cfg := a03Config(map[string]config.AgentConfig{
		"custom": {Profile: "p1", Tools: []string{"read_file", "session_read", "Task", "ask_user", "update_plan", tools.ViewImageName}},
		"helper": {Profile: "p1"},
	}, nil)
	cfg.Orchestrate = a03Bool(false)
	cfg.SmartAgent = a03Bool(false)
	loop, _ := a03Loop(t, context.Background(), cfg, nil)
	loop.Input = NewInputBroker(loop.Store)
	if _, err := loop.Store.CreateSession("parent", "", "custom", true); err != nil {
		t.Fatal(err)
	}
	if _, err := loop.Store.CreateSessionIn("child", "parent", "custom", t.TempDir(), false); err != nil {
		t.Fatal(err)
	}
	ctx := WithSessionID(context.Background(), "child")
	ctx = config.WithOrchestrate(ctx, false)
	ctx = config.WithSmartAgent(ctx, false)
	ctx = withViewsImages(ctx, false)

	allowed := loop.toolsForTurn(ctx, cfg.Agents["custom"])
	for _, hidden := range []string{"session_read", "Task", "ask_user", "update_plan"} {
		if tools.IsAllowed(allowed, hidden) {
			t.Errorf("a sub-agent naming %q in its own list was given it: %v", hidden, allowed)
		}
	}
	if !tools.IsAllowed(allowed, "read_file") || !tools.IsAllowed(allowed, tools.ViewImageName) {
		t.Errorf("a tool the list keeps was lost: %v", allowed)
	}

	// Everything it named hidden is no tool, not every tool.
	cfg.Agents["custom"] = config.AgentConfig{Profile: "p1", Tools: []string{"session_read"}}
	allowed = loop.toolsForTurn(ctx, cfg.Agents["custom"])
	if offered := loop.Tools.NamesFor(ctx, allowed); len(offered) > 0 {
		t.Errorf("an agent whose only tool is hidden was offered %v", offered)
	}
}

// Orchestrate is delegation: subagent_depth bounds it as it bounds Task,
// and a sub-agent cannot hand a stage up its own chain.
func TestOrchestrateIsBoundByDepthAndTheChain(t *testing.T) {
	cfg := a03Config(map[string]config.AgentConfig{"alpha": {Profile: "p1"}, "beta": {Profile: "p1"}}, nil)
	cfg.Orchestrate = a03Bool(true)
	loop, _ := a03Loop(t, context.Background(), cfg, nil)
	if _, err := loop.Store.CreateSession("s1", "", "alpha", true); err != nil {
		t.Fatal(err)
	}
	top := withAgentInChain(config.WithOrchestrate(WithSessionID(context.Background(), "s1"), true), "alpha")
	plan := func(agent string) json.RawMessage {
		return json.RawMessage(`{"goal":"g","stages":[{"name":"s","kind":"step","agent":"` + agent + `","prompt":"hi"}]}`)
	}

	for _, c := range []struct {
		name  string
		limit int
		ctx   context.Context
		agent string
	}{
		{"depth 0 at the top", 0, top, "beta"},
		{"depth 1 in a sub-agent", 1, withTaskDepth(withAgentInChain(top, "beta"), 1), "alpha"},
		{"up the chain within the depth", 3, withTaskDepth(withAgentInChain(top, "beta"), 1), "alpha"},
	} {
		limit := c.limit
		cfg.SubagentDepth = &limit
		if res := NewOrchestrateTool(loop).Execute(c.ctx, plan(c.agent)); !res.IsError {
			t.Errorf("%s: a plan ran:\n%s", c.name, res.Content)
		}
	}

	// Within the depth and off the chain it runs.
	three := 3
	cfg.SubagentDepth = &three
	if res := NewOrchestrateTool(loop).Execute(top, plan("beta")); res.IsError {
		t.Errorf("a plan within the depth was refused: %s", res.Content)
	}
}

// A stage's answer is an Answer call, in the types the stage declared.
func TestOnlyAnAnswerOfTheDeclaredTypesAnswersAStage(t *testing.T) {
	run := func(t *testing.T, prov a03Provider, stage Stage) runReport {
		t.Helper()
		cfg := a03Config(map[string]config.AgentConfig{"a": {Profile: "p1"}, "b": {Profile: "p1"}}, nil)
		cfg.Orchestrate = a03Bool(true)
		loop, _ := a03Loop(t, context.Background(), cfg, prov)
		if _, err := loop.Store.CreateSession("s1", "", "a", true); err != nil {
			t.Fatal(err)
		}
		ctx := config.WithOrchestrate(WithSessionID(context.Background(), "s1"), true)
		return loop.runPlan(ctx, "s1", "s1", Plan{Goal: "g", Stages: []Stage{stage}})
	}

	t.Run("another tool's input of the same shape", func(t *testing.T) {
		var mu sync.Mutex
		calls := 0
		prov := a03Provider(func(context.Context, provider.ChatRequest) ([]provider.StreamEvent, error) {
			mu.Lock()
			defer mu.Unlock()
			calls++
			if calls == 1 {
				return a03Call("t1", "read_file", `{"path":"unrelated.go"}`, "tool_use"), nil
			}
			return a03Text("done"), nil
		})
		r := run(t, prov, Stage{Name: "locate", Kind: "step", Agent: "a", Role: "readonly", Prompt: "locate",
			Returns: map[string]string{"path": "string"}, Unanswered: "fail"})
		if r.stopped == "" {
			t.Errorf("a stage that never called Answer was answered by a read_file call:\n%s", r.String())
		}
	})

	t.Run("a bool given as a string", func(t *testing.T) {
		var mu sync.Mutex
		calls := 0
		prov := a03Provider(func(context.Context, provider.ChatRequest) ([]provider.StreamEvent, error) {
			mu.Lock()
			defer mu.Unlock()
			calls++
			if calls == 1 {
				return a03Call("a1", answerToolName, `{"survives":"false"}`, "tool_use"), nil
			}
			return a03Text("done"), nil
		})
		r := run(t, prov, Stage{Name: "kill", Kind: "step", Agent: "a", Role: "readonly", Prompt: "refute",
			Returns: map[string]string{"survives": "bool"}, Keep: "survives"})
		if len(r.stages) != 1 || r.stages[0].kept != 0 {
			t.Errorf("Answer {\"survives\":\"false\"} for a bool kept the finding:\n%s", r.String())
		}
	})

	for _, c := range []struct {
		typ  string
		good string
		bad  string
	}{
		{"string", `"x"`, `1`},
		{"bool", `true`, `"true"`},
		{"number", `2`, `"2"`},
		{"strings", `["a"]`, `["a",1]`},
	} {
		if !answerHasType(decodeA03(t, c.good), c.typ) {
			t.Errorf("%s: %s refused", c.typ, c.good)
		}
		if answerHasType(decodeA03(t, c.bad), c.typ) {
			t.Errorf("%s: %s accepted", c.typ, c.bad)
		}
	}
}

func decodeA03(t *testing.T, raw string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// A Verdict call that did not run, here one cut off by the output limit,
// approves nothing.
func TestAVerdictThatDidNotRunApprovesNothing(t *testing.T) {
	prov := a03Provider(func(_ context.Context, req provider.ChatRequest) ([]provider.StreamEvent, error) {
		if req.Model == "review-model" {
			return a03Call("v1", verdictToolName, `{"approved":true,"findings":"ok"}`, "max_tokens"), nil
		}
		return a03Text("done"), nil
	})
	cfg := a03Config(map[string]config.AgentConfig{"author": {Profile: "author"}, "review": {Profile: "review"}},
		map[string]config.Profile{"author": {Provider: "p", Model: "author-model"}, "review": {Provider: "p", Model: "review-model"}})
	cfg.DefaultProfile = "author"
	loop, _ := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("s1", "", "author", true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := loop.runDebate(ctx, debateRun{sessionID: "s1", author: "author", reviewers: []string{"review"},
		rounds: 1, command: "/debate review 1 fix", task: "fix"}); err != nil {
		t.Fatal(err)
	}
	evs, _ := loop.Store.Events("s1", 0)
	for _, ev := range evs {
		if ev.Type == events.TypeDebateEnded {
			if approved, _ := ev.Data["approved"].(bool); approved {
				t.Errorf("a Verdict cut off by the output limit approved the work: %v", ev.Data)
			}
		}
	}
}

// A task a client started is listed with its parent for the handover,
// since its status lands in that parent.
func TestAClientStartedTaskKeepsItsParentForTheHandover(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	prov := a03Provider(func(ctx context.Context, _ provider.ChatRequest) ([]provider.StreamEvent, error) {
		once.Do(func() { close(started) })
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return a03Text("finished"), nil
	})
	cfg := a03Config(map[string]config.AgentConfig{"worker": {Profile: "p1"}}, nil)
	loop, tm := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("parent-1", "", "worker", true); err != nil {
		t.Fatal(err)
	}
	id, err := tm.Spawn("parent-1", "worker", "do work")
	if err != nil {
		t.Fatal(err)
	}
	<-started
	defer func() {
		close(release)
		tm.Drain(context.Background())
	}()
	if !slices.Contains(tm.Running(), id) {
		t.Fatalf("the task is not running: %v", tm.Running())
	}
	if parents := tm.RunningParents(); !slices.Contains(parents, "parent-1") {
		t.Errorf("RunningParents = %v, without the parent of a running client-started task", parents)
	}
}

// A synchronous child that was let go still ends with the manager's own
// context, as a background task does.
func TestALetGoChildEndsWithTheManager(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	prov := a03Provider(func(ctx context.Context, _ provider.ChatRequest) ([]provider.StreamEvent, error) {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return nil, ctx.Err()
	})
	cfg := a03Config(map[string]config.AgentConfig{"worker": {Profile: "p1"}}, nil)
	rootCtx, rootCancel := context.WithCancel(context.Background())
	defer rootCancel()
	loop, tm := a03Loop(t, rootCtx, cfg, prov)
	if _, err := loop.Store.CreateSession("parent-1", "", "worker", true); err != nil {
		t.Fatal(err)
	}
	returned := make(chan string, 1)
	go func() {
		id, _, _ := tm.spawnSync(context.Background(), "parent-1", "worker", "long job")
		returned <- id
	}()
	<-started
	if ids, ok := tm.DetachChildOf("parent-1"); !ok || len(ids) != 1 {
		t.Fatalf("let go: %v %v", ids, ok)
	}
	id := <-returned
	defer func() {
		tm.Cancel(id)
		tm.Drain(context.Background())
	}()

	rootCancel()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tm.Drain(ctx)
	if n := tm.Outstanding(); n > 0 {
		t.Errorf("a let-go child went on after the manager's context ended: %d outstanding", n)
	}
}

// Background tasks deleted from the task panel give back their places
// under the eight-task cap.
func TestDeletedBackgroundTasksFreeTheirPlaces(t *testing.T) {
	cfg := a03Config(map[string]config.AgentConfig{"worker": {Profile: "p1"}, "other": {Profile: "p1"}}, nil)
	cfg.Orchestrate = a03Bool(true)
	loop, tm := a03Loop(t, context.Background(), cfg, nil)
	if _, err := loop.Store.CreateSession("parent-1", "", "worker", true); err != nil {
		t.Fatal(err)
	}
	ctx := config.WithOrchestrate(WithSessionID(context.Background(), "parent-1"), true)
	var ids []string
	for range maxBackgroundTasks {
		id, err := tm.SpawnBackground(ctx, "parent-1", "worker", "job", "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	tm.Drain(context.Background())
	tm.StopSession(ids)
	for _, id := range ids {
		_ = loop.Store.DeleteTree(id)
	}
	if _, err := tm.SpawnBackground(ctx, "parent-1", "worker", "after the delete", ""); err != nil {
		t.Errorf("a task after deleting all %d: %v", maxBackgroundTasks, err)
	}
	tm.Drain(context.Background())
}

// A let-go child that is cancelled is recorded as cancelled, not failed.
func TestACancelledLetGoChildIsRecordedCancelled(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	prov := a03Provider(func(ctx context.Context, _ provider.ChatRequest) ([]provider.StreamEvent, error) {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return nil, ctx.Err()
	})
	cfg := a03Config(map[string]config.AgentConfig{"worker": {Profile: "p1"}}, nil)
	loop, tm := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("parent-1", "", "worker", true); err != nil {
		t.Fatal(err)
	}
	returned := make(chan struct{})
	go func() {
		tm.spawnSync(context.Background(), "parent-1", "worker", "work")
		close(returned)
	}()
	<-started
	ids, ok := tm.DetachChildOf("parent-1")
	if !ok || len(ids) != 1 {
		t.Fatalf("let go: %v %v", ids, ok)
	}
	<-returned
	if !tm.Cancel(ids[0]) {
		t.Fatalf("Cancel(%s) = false", ids[0])
	}
	tm.Drain(context.Background())
	evs, _ := loop.Store.Events("parent-1", 0)
	var status, errText string
	for _, ev := range evs {
		if ev.Type == events.TypeTaskStatus && ev.Data["task_id"] == ids[0] {
			status, _ = ev.Data["status"].(string)
			errText, _ = ev.Data["error"].(string)
		}
	}
	if status != "cancelled" || errText != "" {
		t.Errorf("a cancelled let-go child ended %q (error %q), want cancelled", status, errText)
	}
}

// A debate names the model a reviewer runs on, not the one this
// conversation chose for that agent, which its child session does not
// inherit.
func TestADebateNamesTheModelTheReviewerRunsOn(t *testing.T) {
	var mu sync.Mutex
	var ran string
	prov := a03Provider(func(_ context.Context, req provider.ChatRequest) ([]provider.StreamEvent, error) {
		if req.Model != "author-model" {
			mu.Lock()
			ran = req.Model
			mu.Unlock()
			return a03Call("v1", verdictToolName, `{"approved":true,"findings":"fine"}`, "tool_use"), nil
		}
		return a03Text("implemented"), nil
	})
	cfg := a03Config(map[string]config.AgentConfig{"author": {Profile: "author"}, "review": {Profile: "review"}},
		map[string]config.Profile{
			"author":   {Provider: "p", Model: "author-model"},
			"review":   {Provider: "p", Model: "review-model"},
			"override": {Provider: "p", Model: "override-model"},
		})
	cfg.DefaultProfile = "author"
	loop, _ := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("s1", "", "author", true); err != nil {
		t.Fatal(err)
	}
	if _, err := loop.Store.SetSessionProfile("s1", "review", "override"); err != nil {
		t.Fatal(err)
	}
	if err := loop.runDebate(context.Background(), debateRun{sessionID: "s1", author: "author", reviewers: []string{"review"},
		rounds: 1, command: "/debate review 1 test", task: "test"}); err != nil {
		t.Fatal(err)
	}
	evs, _ := loop.Store.Events("s1", 0)
	var named string
	for _, ev := range evs {
		if ev.Type == events.TypeDebateReview {
			named, _ = ev.Data["model"].(string)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if named != ran || ran != "review-model" {
		t.Errorf("the review names %q and ran on %q", named, ran)
	}
}

// An auto-delegated prompt's agent cannot hand it back to the
// conversation's own agent.
func TestAnAutoDelegatedAgentCannotHandThePromptBack(t *testing.T) {
	var mu sync.Mutex
	var offered []string
	reached := false
	prov := a03Provider(func(_ context.Context, req provider.ChatRequest) ([]provider.StreamEvent, error) {
		mu.Lock()
		defer mu.Unlock()
		switch req.Model {
		case "explore-model":
			for _, tl := range req.Tools {
				if tl.Name == "Task" {
					var schema struct {
						Properties struct {
							Agent struct {
								Enum []string `json:"enum"`
							} `json:"agent"`
						} `json:"properties"`
					}
					_ = json.Unmarshal(tl.InputSchema, &schema)
					offered = schema.Properties.Agent.Enum
				}
			}
			for _, m := range req.Messages {
				for _, b := range m.Content {
					if b.Type == provider.BlockToolResult {
						return a03Text("explored"), nil
					}
				}
			}
			return a03Call("t1", "Task", `{"agent":"build","prompt":"back to you"}`, "tool_use"), nil
		case "build-model":
			reached = true
		}
		return a03Text("ok"), nil
	})
	two := 2
	cfg := a03Config(map[string]config.AgentConfig{"build": {Profile: "build"}, "explore": {Profile: "explore"}},
		map[string]config.Profile{"build": {Provider: "p", Model: "build-model"}, "explore": {Provider: "p", Model: "explore-model"}})
	cfg.DefaultProfile = "build"
	cfg.Orchestrate = a03Bool(true)
	cfg.SubagentDepth = &two
	cfg.AutoDelegate = &config.AutoDelegateConfig{Enabled: true, Agent: "explore", Match: []string{"find *"}}
	loop, _ := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("s1", "", "build", true); err != nil {
		t.Fatal(err)
	}
	if err := loop.SendMessage(context.Background(), "s1", "build", "find main.go"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(offered, "build") || reached {
		t.Errorf("the auto-delegated agent was offered %v and reached the conversation's own agent: %v", offered, reached)
	}
}

// Drain waits for a task started while it waited, not only for those
// there when it began.
func TestDrainWaitsForATaskStartedWhileItWaited(t *testing.T) {
	grandStarted := make(chan struct{})
	grandRelease := make(chan struct{})
	var tm *TaskManager
	var once sync.Once
	prov := a03Provider(func(ctx context.Context, req provider.ChatRequest) ([]provider.StreamEvent, error) {
		if req.Model == "child-model" {
			if _, err := tm.Spawn("parent-1", "grandchild", "slow"); err != nil {
				return nil, err
			}
			<-grandStarted
			return a03Text("child done"), nil
		}
		once.Do(func() { close(grandStarted) })
		select {
		case <-grandRelease:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return a03Text("grandchild done"), nil
	})
	cfg := a03Config(map[string]config.AgentConfig{"child": {Profile: "child"}, "grandchild": {Profile: "grandchild"}},
		map[string]config.Profile{"child": {Provider: "p", Model: "child-model"}, "grandchild": {Provider: "p", Model: "grandchild-model"}})
	cfg.DefaultProfile = "child"
	var loop *Loop
	loop, tm = a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("parent-1", "", "child", true); err != nil {
		t.Fatal(err)
	}
	childID, err := tm.Spawn("parent-1", "child", "start a grandchild")
	if err != nil {
		t.Fatal(err)
	}
	drained := make(chan struct{})
	go func() {
		tm.Drain(context.Background())
		close(drained)
	}()
	<-grandStarted
	// The child ends once its grandchild is running. Drain then has the
	// grandchild left, which waits for grandRelease.
	deadline := time.Now().Add(30 * time.Second)
	for slices.Contains(tm.Running(), childID) {
		if time.Now().After(deadline) {
			t.Fatal("the child did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-drained:
		t.Error("Drain returned while the grandchild was still running")
	case <-time.After(300 * time.Millisecond):
	}
	close(grandRelease)
	select {
	case <-drained:
	case <-time.After(30 * time.Second):
		t.Fatal("Drain did not return after the grandchild ended")
	}
}

// A run stopped during its last stage says it did not finish.
func TestARunStoppedInItsLastStageSaysSo(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prov := a03Provider(func(pctx context.Context, _ provider.ChatRequest) ([]provider.StreamEvent, error) {
		cancel()
		<-pctx.Done()
		return nil, pctx.Err()
	})
	cfg := a03Config(map[string]config.AgentConfig{"a": {Profile: "p1"}, "b": {Profile: "p1"}}, nil)
	cfg.Orchestrate = a03Bool(true)
	loop, _ := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("s1", "", "a", true); err != nil {
		t.Fatal(err)
	}
	r := loop.runPlan(config.WithOrchestrate(WithSessionID(ctx, "s1"), true), "s1", "s1",
		Plan{Goal: "g", Stages: []Stage{{Name: "only", Kind: "step", Agent: "a", Role: "readonly", Prompt: "work"}}})
	if r.stopped == "" || !strings.Contains(r.String(), "did not finish") {
		t.Errorf("a run stopped in its last stage reported:\n%s", r.String())
	}
}

// The author is told which review failed, rather than handed the other
// reviewer's approval as the panel's.
func TestTheAuthorIsToldWhichReviewFailed(t *testing.T) {
	var mu sync.Mutex
	var second string
	turns := 0
	prov := a03Provider(func(_ context.Context, req provider.ChatRequest) ([]provider.StreamEvent, error) {
		switch req.Model {
		case "author-model":
			mu.Lock()
			turns++
			if turns == 2 && len(req.Messages) > 0 {
				second = messageText(req.Messages[len(req.Messages)-1])
			}
			mu.Unlock()
			return a03Text("implemented"), nil
		case "r1-model":
			return nil, errors.New("provider 503 unavailable")
		}
		return a03Call("v1", verdictToolName, `{"approved":true,"findings":"LGTM"}`, "tool_use"), nil
	})
	cfg := a03Config(map[string]config.AgentConfig{"author": {Profile: "author"}, "r1": {Profile: "r1"}, "r2": {Profile: "r2"}},
		map[string]config.Profile{
			"author": {Provider: "p", Model: "author-model"},
			"r1":     {Provider: "p", Model: "r1-model"},
			"r2":     {Provider: "p", Model: "r2-model"},
		})
	cfg.DefaultProfile = "author"
	loop, _ := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("s1", "", "author", true); err != nil {
		t.Fatal(err)
	}
	if err := loop.runDebate(context.Background(), debateRun{sessionID: "s1", author: "author", reviewers: []string{"r1", "r2"},
		rounds: 2, command: "/debate r1,r2 2 build", task: "build"}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(second, "r1 (r1-model) — no review this round") {
		t.Errorf("the author's brief does not say r1 failed:\n%s", second)
	}
}

// A repository with no commit yet reports what is staged, rather than
// nothing changed.
func TestTheDiffOfARepositoryWithNoCommitShowsWhatIsStaged(t *testing.T) {
	dir := gitRepo(t)
	write(t, dir, "main.go", "package main\n")
	cmd := exec.Command("git", "add", "main.go")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	diff, ok := workspaceDiff(dir)
	if !ok || !strings.Contains(diff, "+package main") || !strings.Contains(diff, "+func main() {}") {
		t.Errorf("ok=%v, diff:\n%s", ok, diff)
	}
}
