package agent

import (
	"context"
	"testing"
	"time"

	"localcode/internal/events"
	"localcode/internal/session"
	"localcode/internal/tools"
)

// Four fanout units asking to run the same line are four questions with
// one answer. Each copy shown in the conversation carries the same key,
// the asking session's own copy carries it too, and a unit asking
// something else does not share it. The clients group by this key and
// nothing else (IMPROVEMENTS item 36).
func TestIdenticalRequestsFromSiblingTasksShareAKey(t *testing.T) {
	broker, store, _ := newPermissionTestBroker(t)
	same := tools.Ask{Tool: "bash", Subject: "npm test", Description: "run: npm test"}
	other := tools.Ask{Tool: "bash", Subject: "npm run lint", Description: "run: npm run lint"}
	asks := map[string]tools.Ask{"t1": same, "t2": same, "t3": same, "t4": other}
	for id := range asks {
		if _, err := store.CreateSession(id, "s1", "general-purpose", false); err != nil {
			t.Fatalf("create task session %s: %v", id, err)
		}
	}
	done := make(chan struct{}, len(asks))
	for id, ask := range asks {
		go func() {
			broker.Func()(WithSessionID(context.Background(), id), ask)
			done <- struct{}{}
		}()
	}

	shown := waitForRequests(t, store, "s1", len(asks))
	keys := map[string]string{}
	for _, ev := range shown {
		task, _ := ev.Data["task_session"].(string)
		key, _ := ev.Data["alike"].(string)
		if key == "" {
			t.Fatalf("request from %s carries no alike key: %v", task, ev.Data)
		}
		keys[task] = key
		own := waitForRequests(t, store, task, 1)[0]
		if k, _ := own.Data["alike"].(string); k != key {
			t.Errorf("%s: its own copy has key %q, the conversation's copy %q", task, k, key)
		}
	}
	if keys["t1"] != keys["t2"] || keys["t2"] != keys["t3"] {
		t.Errorf("identical requests got different keys: %v", keys)
	}
	if keys["t4"] == keys["t1"] {
		t.Errorf("a different line shares the key of the identical ones: %v", keys)
	}

	for _, ev := range shown {
		id, _ := ev.Data["id"].(string)
		broker.Resolve(id, false, ScopeOnce)
	}
	for range asks {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("a task call never returned after its request was resolved")
		}
	}
}

// Every field a person reads or a grant covers is in the key, so two
// requests that differ in any one of them are never offered one answer.
func TestEveryFieldThatIsShownOrGrantedSeparatesTheKey(t *testing.T) {
	base := tools.Ask{Tool: "write_file", Subject: "/w/a.go", Description: "write /w/a.go", Outside: tools.OutsideWrite, Dir: "/w", Workspace: "/p"}
	key := func(a tools.Ask, rule string) string { return alikeKey(a.Tool, a.Subject, a.Description, rule, a) }
	want := key(base, "/w/a.go")
	if again := key(base, "/w/a.go"); again != want {
		t.Fatalf("the same request gave two keys: %q and %q", want, again)
	}
	variants := map[string]func(a *tools.Ask) string{
		"tool":        func(a *tools.Ask) string { a.Tool = "edit"; return "/w/a.go" },
		"subject":     func(a *tools.Ask) string { a.Subject = "/w/b.go"; return "/w/a.go" },
		"description": func(a *tools.Ask) string { a.Description = "write /w/a.go\nreason"; return "/w/a.go" },
		"rule":        func(a *tools.Ask) string { return "/w/*" },
		"outside":     func(a *tools.Ask) string { a.Outside = tools.OutsideRead; return "/w/a.go" },
		"dir":         func(a *tools.Ask) string { a.Dir = "/x"; return "/w/a.go" },
		"workspace":   func(a *tools.Ask) string { a.Workspace = "/q"; return "/w/a.go" },
		"once":        func(a *tools.Ask) string { a.Once = true; return "/w/a.go" },
		"ephemeral":   func(a *tools.Ask) string { a.Ephemeral = true; return "/w/a.go" },
	}
	for name, change := range variants {
		a := base
		rule := change(&a)
		if key(a, rule) == want {
			t.Errorf("changing the %s left the key unchanged", name)
		}
	}
	// Fields are length-prefixed, so a boundary moved between two of them
	// is a different request.
	if alikeKey("ab", "c", "", "", tools.Ask{}) == alikeKey("a", "bc", "", "", tools.Ask{}) {
		t.Error("moving a character from the tool to the subject kept the key")
	}
}

// waitForRequests returns the first n permission.request events in a
// session's log, waiting up to five seconds for them to be written.
func waitForRequests(t *testing.T, store *session.Store, sessionID string, n int) []events.Event {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		evs, _ := store.Events(sessionID, 0)
		var got []events.Event
		for _, ev := range evs {
			if ev.Type == events.TypePermissionRequest {
				got = append(got, ev)
			}
		}
		if len(got) >= n {
			return got[:n]
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s has %d permission requests after 5s, want %d", sessionID, len(got), n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
