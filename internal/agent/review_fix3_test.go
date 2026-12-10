package agent

// Final review of the fixes (FIX3), part 1.

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/provider"
	"localcode/internal/session"
	"localcode/internal/tools"
	"localcode/internal/when"
)

// The OpenAI-compatible provider names a call "call_<index>" for a server
// that sends no id (internal/provider/openai.go, callID), so the first call
// of every reply of such a server has the id "call_0". readVerdict keys
// "this call ran" by id alone.
//
// A reviewer on such a server reads a file (call_0, ran), then calls Verdict
// (call_0 again) and is cut off by the output limit, so the Verdict never
// ran. The earlier read_file marks call_0 as ran, and the debate ends
// approved.
func TestAVerdictThatDidNotRunApprovesNothingWhenIdsRepeat(t *testing.T) {
	var mu sync.Mutex
	n := 0
	prov := a03Provider(func(_ context.Context, req provider.ChatRequest) ([]provider.StreamEvent, error) {
		if req.Model != "review-model" {
			return a03Text("done"), nil
		}
		mu.Lock()
		defer mu.Unlock()
		n++
		switch n {
		case 1:
			return a03Call("call_0", "read_file", `{"path":"a.go"}`, "tool_use"), nil
		case 2:
			return a03Call("call_0", verdictToolName, `{"approved":true,"findings":"ok"}`, "max_tokens"), nil
		}
		return a03Text("I could not finish the review."), nil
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
	ended := false
	for _, ev := range evs {
		if ev.Type == events.TypeDebateEnded {
			ended = true
			if approved, _ := ev.Data["approved"].(bool); approved {
				t.Errorf("a Verdict cut off by the output limit approved the work, because an earlier read_file had the same id: %v", ev.Data)
			}
		}
	}
	if !ended {
		t.Fatal("no debate.ended event")
	}
	// Show the review's own log: the Verdict's tool.end is an error.
	for _, s := range loop.Store.AllSessions() {
		if s.ID == "s1" {
			continue
		}
		cevs, _ := loop.Store.Events(s.ID, 0)
		for _, ev := range cevs {
			if ev.Type == events.TypeToolStart || ev.Type == events.TypeToolEnd {
				t.Logf("%s %s id=%v name=%v is_error=%v", s.ID, ev.Type, ev.Data["tool_use_id"], ev.Data["name"], ev.Data["is_error"])
			}
		}
	}
}

// The same ids in a stage. Answer is refused for a wrong type (call_0),
// then read_file {"path": ...} runs under call_0 too, and the stage never
// answers. readAnswer remembers call_0 as an Answer call and never forgets
// it, so the read_file input is the stage's answer.
func TestAReadFileIsNotAnAnswerWhenIdsRepeat(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	prov := a03Provider(func(context.Context, provider.ChatRequest) ([]provider.StreamEvent, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		switch calls {
		case 1:
			return a03Call("call_0", answerToolName, `{"path":5}`, "tool_use"), nil
		case 2:
			return a03Call("call_0", "read_file", `{"path":"unrelated.go"}`, "tool_use"), nil
		}
		return a03Text("done"), nil
	})
	cfg := a03Config(map[string]config.AgentConfig{"a": {Profile: "p1"}, "b": {Profile: "p1"}}, nil)
	cfg.Orchestrate = a03Bool(true)
	loop, _ := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("s1", "", "a", true); err != nil {
		t.Fatal(err)
	}
	ctx := config.WithOrchestrate(WithSessionID(context.Background(), "s1"), true)
	r := loop.runPlan(ctx, "s1", "s1", Plan{Goal: "g", Stages: []Stage{{Name: "locate", Kind: "step", Agent: "a", Role: "readonly", Prompt: "locate",
		Returns: map[string]string{"path": "string"}, Unanswered: "fail"}}})
	if r.stopped == "" {
		t.Errorf("a stage whose only Answer was refused was answered by a read_file call with the same id:\n%s", r.String())
	}
}

// blockingUntilReleased answers a turn only once release is closed.
type blockingUntilReleased struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *blockingUntilReleased) Chat(ctx context.Context, _ provider.ChatRequest) (<-chan provider.StreamEvent, error) {
	p.once.Do(func() { close(p.started) })
	select {
	case <-p.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ch := make(chan provider.StreamEvent, 2)
	ch <- provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "did the thing"}
	ch <- provider.StreamEvent{Type: provider.EventMessageStop, StopReason: "end_turn"}
	close(ch)
	return ch, nil
}

// A live update whose successor does not start re-arms the bookings
// (handoffTo and windowHandoff call Rearm). A run that is going in this
// daemon at that moment is still going: Disarm stops timers, not runs.
// Rearm reads the log, finds "running", and finishes the run as failed
// with "localcode stopped while this was running", counts it, and arms the
// next occurrence. When the run really ends it is counted again, so a
// repeat that stops after 2 runs ends after 1.
func TestRearmLeavesARunThatIsStillGoingAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	store, err := session.NewStore("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	cfg := &config.Config{
		Providers:      map[string]config.ProviderConfig{"local": {Type: config.ProviderOpenAICompat, BaseURL: "http://127.0.0.1:1"}},
		Profiles:       map[string]config.Profile{"balanced": {Provider: "local", Model: "m"}},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "balanced"}},
		DefaultProfile: "balanced",
	}
	p := &blockingUntilReleased{started: make(chan struct{}), release: make(chan struct{})}
	loop := New(store, tools.NewRegistry(nil), map[string]provider.Provider{"local": p}, cfg)
	const sid = "c1"
	if _, err := loop.Store.CreateSession(sid, "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	sched := NewScheduler(context.Background(), loop)
	t.Cleanup(func() { sched.Disarm() })
	entry, err := sched.Add(sid, "general-purpose", "run the tests", time.Now().Add(time.Hour),
		RepeatOptions{Rule: when.Repeat{Every: 1, Unit: when.UnitHour}, StopAfter: 2})
	if err != nil {
		t.Fatal(err)
	}
	// The booking's moment comes: the timer's own call.
	sched.mu.Lock()
	sched.entries[key(sid, entry.ID)].At = time.Now()
	sched.mu.Unlock()
	fired := make(chan struct{})
	go func() { defer close(fired); sched.fire(sid, entry.ID) }()
	select {
	case <-p.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the run never started")
	}

	// The update: stand down, the successor does not start, re-arm.
	sched.Disarm()
	sched.Rearm(time.Now())

	e, _ := sched.Get(sid, entry.ID)
	t.Logf("after Rearm, with the run still going: status=%q runs=%d fails=%d error=%q", e.Status, e.Runs, e.Fails, e.Error)
	if e.Runs != 0 {
		t.Errorf("Rearm counted %d run(s) for a run that is still going", e.Runs)
	}
	var said []string
	evs, _ := loop.Store.Events(sid, 0)
	for _, ev := range evs {
		if ev.Type == events.TypeScheduleStatus {
			if msg, _ := ev.Data["error"].(string); strings.Contains(msg, "localcode stopped while this was running") {
				said = append(said, msg)
			}
		}
	}
	if len(said) > 0 {
		t.Errorf("the conversation's log says %q of a run that is still going in this daemon", said[0])
	}

	// The run ends as it would have.
	close(p.release)
	select {
	case <-fired:
	case <-time.After(10 * time.Second):
		t.Fatal("the run never ended")
	}
	e, _ = sched.Get(sid, entry.ID)
	t.Logf("after the run ended: status=%q runs=%d fails=%d error=%q", e.Status, e.Runs, e.Fails, e.Error)
	if e.Runs != 1 || e.Status != SchedulePending {
		t.Errorf("one run of a repeat that stops after 2 left it %q with %d runs counted, want %q with 1", e.Status, e.Runs, SchedulePending)
	}
}

// A stage's unit runs under a deadline (stageTimeout, 10 minutes). When it
// passes, the unit's status in the run's log is now "cancelled", the word
// for a stop somebody asked for, with no error. docs/USAGE.md says "That
// agent's unit fails". Before 5057920b it was "failed".
func TestAUnitThatTimedOutIsRecordedFailed(t *testing.T) {
	prov := a03Provider(func(ctx context.Context, _ provider.ChatRequest) ([]provider.StreamEvent, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	cfg := a03Config(map[string]config.AgentConfig{"a": {Profile: "p1"}, "b": {Profile: "p1"}}, nil)
	loop, tm := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("s1", "", "a", true); err != nil {
		t.Fatal(err)
	}
	// What runUnit does, with a short deadline in place of stageTimeout.
	ctx, cancel := context.WithTimeout(WithSessionID(context.Background(), "s1"), 200*time.Millisecond)
	defer cancel()
	_, _, err := tm.SpawnUnit(ctx, "s1", "a", "work", nil, nil)
	if err == nil {
		t.Fatal("the unit did not time out")
	}
	evs, _ := loop.Store.Events("s1", 0)
	last := ""
	var data map[string]any
	for _, ev := range evs {
		if ev.Type == events.TypeTaskStatus {
			last, _ = ev.Data["status"].(string)
			data = ev.Data
		}
	}
	if last != "failed" {
		t.Errorf("a unit that ran out of time is recorded %q (%v), want \"failed\": nobody stopped it", last, data)
	}
	if e, _ := data["error"].(string); e != context.DeadlineExceeded.Error() {
		t.Errorf("its error is %q, want %q", e, context.DeadlineExceeded.Error())
	}
}

// mcpToolsOf now gives a name to the longest server name whose prefix it
// has. Server "a" with a tool "b__z" registers mcp__a__b__z, and nothing
// else has that name (no collision, so mcp.go skips nothing). With a
// server "a__b" configured too, "/mcps off a" leaves a's own tool on, and
// "/mcps off a__b" turns it off.
func TestTurningAServerOffHidesItsOwnTools(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	loop, sid, _ := effortLoop(t, "")
	loop.MCPStates = func() []IntegrationState {
		return []IntegrationState{
			{Name: "a", Status: "connected", Tools: []string{"mcp__a__x", "mcp__a__b__z"}},
			{Name: "a__b", Status: "connected", Tools: []string{"mcp__a__b__y"}},
		}
	}
	reg := tools.NewRegistry(func(context.Context, tools.Ask) (bool, error) { return true, nil })
	// a: x and b__z. a__b: y.
	for _, name := range []string{"mcp__a__x", "mcp__a__b__z", "mcp__a__b__y"} {
		reg.Register(namedTool(name))
	}
	loop.Tools = reg
	if err := loop.SendMessage(context.Background(), sid, "boy", "/mcps off a"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	t.Logf("reply:\n%s", lastReply(t, loop, sid))
	hidden := loop.hiddenTools(WithSessionID(context.Background(), sid))
	if !hidden["mcp__a__b__z"] || !hidden["mcp__a__x"] || hidden["mcp__a__b__y"] {
		t.Errorf(`"/mcps off a" hid %v, want server a's mcp__a__x and mcp__a__b__z and not a__b's mcp__a__b__y`, hidden)
	}
}

// Two Verdicts under one id: the first refused for its input, the second
// run. The second's verdict is the review's: an end pairs with the latest
// start with its id, not the first.
func TestTheVerdictThatRanIsTheOneReadWhenIdsRepeat(t *testing.T) {
	var mu sync.Mutex
	n := 0
	prov := a03Provider(func(_ context.Context, req provider.ChatRequest) ([]provider.StreamEvent, error) {
		if req.Model != "review-model" {
			return a03Text("done"), nil
		}
		mu.Lock()
		defer mu.Unlock()
		n++
		switch n {
		case 1:
			return a03Call("call_0", verdictToolName, `{"approved":"yes"}`, "tool_use"), nil
		case 2:
			return a03Call("call_0", verdictToolName, `{"approved":true,"findings":"checked the tests"}`, "tool_use"), nil
		}
		return a03Text("I could not finish the review."), nil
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
	ended := false
	for _, ev := range evs {
		if ev.Type == events.TypeDebateEnded {
			ended = true
			if approved, _ := ev.Data["approved"].(bool); !approved {
				t.Errorf("the Verdict that ran approved the work and the review reads not approved: %v", ev.Data)
			}
		}
	}
	if !ended {
		t.Fatal("no debate.ended event")
	}
}

// A unit stopped by its caller, not by its time, is recorded cancelled.
func TestAUnitStoppedByItsCallerIsRecordedCancelled(t *testing.T) {
	prov := a03Provider(func(ctx context.Context, _ provider.ChatRequest) ([]provider.StreamEvent, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	cfg := a03Config(map[string]config.AgentConfig{"a": {Profile: "p1"}, "b": {Profile: "p1"}}, nil)
	loop, tm := a03Loop(t, context.Background(), cfg, prov)
	if _, err := loop.Store.CreateSession("s1", "", "a", true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(WithSessionID(context.Background(), "s1"))
	time.AfterFunc(200*time.Millisecond, cancel)
	if _, _, err := tm.SpawnUnit(ctx, "s1", "a", "work", nil, nil); err == nil {
		t.Fatal("the unit was not stopped")
	}
	evs, _ := loop.Store.Events("s1", 0)
	last := ""
	for _, ev := range evs {
		if ev.Type == events.TypeTaskStatus {
			last, _ = ev.Data["status"].(string)
		}
	}
	if last != "cancelled" {
		t.Errorf("a unit its caller stopped is recorded %q, want \"cancelled\"", last)
	}
}
