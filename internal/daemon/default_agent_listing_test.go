package daemon

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The default agent with other agents declared and no entry of its own.
//
// general-purpose needs no entry under agents, and a new conversation
// starts on it. The listing held only the declared agents and the
// specialists, and the switch is checked against the same set, so with a
// config that declared any other agent the dropdown showed nothing for the
// agent a new conversation was on, and a conversation switched away from
// general-purpose could not be switched back: the daemon answered
// "unknown agent".

func TestTheUndeclaredDefaultAgentIsListed(t *testing.T) {
	d := newTwoAgentDaemon(t, "http://127.0.0.1:1")

	var found *AgentInfo
	for _, a := range agentNames(t, d) {
		if a.Name == "general-purpose" {
			a := a
			found = &a
		}
	}
	if found == nil {
		t.Fatal("general-purpose is not listed while config.json declares other agents and not it")
	}
	// Undeclared, it runs on default_profile, which is p-restricted here.
	if found.Model != "model-restricted" {
		t.Errorf("general-purpose is listed with model %q, want the default profile's model-restricted", found.Model)
	}
	// Not declared, so not a choice for the auto-delegation target, which
	// must be a declared agent.
	if !found.Builtin {
		t.Error("general-purpose is not marked as undeclared, so the auto-delegation list would offer it and the daemon refuse it")
	}
}

func TestAConversationCanBeSwitchedBackToTheUndeclaredDefaultAgent(t *testing.T) {
	d := newTwoAgentDaemon(t, "http://127.0.0.1:1")
	if _, err := d.Loop.Store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	switchTo := func(name string) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/sessions/s1/agent", strings.NewReader(`{"agent":"`+name+`"}`))
		d.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("switching to %q answered %d: %s", name, rec.Code, rec.Body)
		}
		if sess, err := d.Loop.Store.Get("s1"); err != nil {
			t.Fatal(err)
		} else if sess.Agent != name {
			t.Fatalf("the session is on %q, want %q", sess.Agent, name)
		}
	}
	switchTo("full")
	switchTo("general-purpose")
}
