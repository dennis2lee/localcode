package tui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"localcode/internal/client"
	"localcode/internal/events"
)

// alikeAnswer is one POST the daemon was sent: the request id and the
// answer given to it.
type alikeAnswer struct {
	id    string
	allow bool
	scope string
}

// alikeDaemon answers every permission POST with failID's refused and
// the rest accepted, and records each.
func alikeDaemon(t *testing.T, failID string) (*httptest.Server, func() []alikeAnswer) {
	t.Helper()
	var mu sync.Mutex
	var got []alikeAnswer
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, id, ok := strings.Cut(r.URL.Path, "/permissions/")
		if !ok {
			fmt.Fprint(w, `{}`)
			return
		}
		var body struct {
			Allow bool   `json:"allow"`
			Scope string `json:"scope"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		got = append(got, alikeAnswer{id, body.Allow, body.Scope})
		mu.Unlock()
		if id == failID {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":"daemon unreachable"}`)
			return
		}
		fmt.Fprint(w, `{"status":"resolved"}`)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []alikeAnswer {
		mu.Lock()
		defer mu.Unlock()
		return append([]alikeAnswer(nil), got...)
	}
}

func alikeRequest(id, alike, line string) events.Event {
	return events.Event{Type: events.TypePermissionRequest, Data: map[string]any{
		"id": id, "tool": "bash", "description": "[background task " + id + "] run: " + line,
		"rule": line, "can_always": true, "alike": alike,
	}}
}

// run executes a command and every command a batch holds, feeding each
// result back into the model, as the program would.
func run(m Model, cmd tea.Cmd) Model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = run(m, c)
		}
		return m
	}
	updated, next := m.Update(msg)
	return run(updated.(Model), next)
}

// Three fanout units ask to run the same line and a fourth asks something
// else. The question on screen offers the upper-case keys for the two
// identical ones behind it, S answers all three for their sessions, each
// by its own id, and the different question comes up next with no such
// offer.
func TestAnUpperCaseKeyAnswersTheIdenticalRequestsWaiting(t *testing.T) {
	srv, answers := alikeDaemon(t, "")
	m := New(client.New(srv.URL), "s1", "general-purpose", make(chan events.Event), false)
	for _, ev := range []events.Event{
		alikeRequest("p1", "k-test", "npm test"),
		alikeRequest("p2", "k-test", "npm test"),
		alikeRequest("p3", "k-lint", "npm run lint"),
		alikeRequest("p4", "k-test", "npm test"),
	} {
		m.applyEvent(ev)
	}
	m.pendingSince = time.Now().Add(-time.Hour)

	block := m.questionBlock(*m.pending)
	if !strings.Contains(block, "Y N S A: the same answer for this and the 2 identical requests waiting") {
		t.Fatalf("the question does not offer one answer for the identical requests:\n%s", block)
	}
	if !strings.Contains(block, "(3 more permission requests waiting)") {
		t.Errorf("the count of everything waiting is gone:\n%s", block)
	}

	m, cmd, handled := press(m, "S")
	if !handled || cmd == nil {
		t.Fatal("S did not answer")
	}
	if m.pending == nil || m.pending.id != "p3" {
		t.Fatalf("on screen is %+v, want the different request p3", m.pending)
	}
	if len(m.pendingQueue) != 0 {
		t.Fatalf("queued %+v, want nothing: the identical requests were answered", m.pendingQueue)
	}
	if block := m.questionBlock(*m.pending); strings.Contains(block, "identical") {
		t.Errorf("a request with nothing identical behind it offers the upper-case keys:\n%s", block)
	}

	m = run(m, cmd)
	got := map[string]alikeAnswer{}
	for _, a := range answers() {
		got[a.id] = a
	}
	for _, id := range []string{"p1", "p2", "p4"} {
		if a, ok := got[id]; !ok || !a.allow || a.scope != "session" {
			t.Errorf("%s was answered %+v (sent: %v), want allow for the session", id, a, ok)
		}
	}
	if _, ok := got["p3"]; ok {
		t.Error("the different request was answered too")
	}
	if len(got) != 3 {
		t.Errorf("sent %d answers, want 3: %v", len(got), answers())
	}
	if m.errMsg != "" {
		t.Errorf("an error is shown after every answer was accepted: %s", m.errMsg)
	}
}

// Each upper-case answer is the lower-case one, sent to every identical
// request: deny included, and "always" only where it is offered.
func TestEachUpperCaseKeyIsItsLowerCaseAnswerForEveryIdenticalRequest(t *testing.T) {
	cases := []struct {
		key        string
		outside    bool
		once       bool
		wantAllow  bool
		wantScope  string
		wantNoSend bool
	}{
		{key: "Y", wantAllow: true, wantScope: ""},
		{key: "N", wantAllow: false, wantScope: ""},
		{key: "S", wantAllow: true, wantScope: "session"},
		{key: "A", wantAllow: true, wantScope: "always"},
		{key: "D", outside: true, wantAllow: true, wantScope: "outside-dir"},
		{key: "S", outside: true, wantAllow: true, wantScope: "outside-all"},
		{key: "A", outside: true, wantNoSend: true},
		{key: "S", once: true, wantNoSend: true},
		{key: "Y", once: true, wantAllow: true, wantScope: ""},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s outside=%v once=%v", tc.key, tc.outside, tc.once), func(t *testing.T) {
			srv, answers := alikeDaemon(t, "")
			m := New(client.New(srv.URL), "s1", "general-purpose", make(chan events.Event), false)
			for _, id := range []string{"p1", "p2"} {
				ev := alikeRequest(id, "k", "npm test")
				if tc.outside {
					ev.Data["outside"] = "write"
					ev.Data["outside_dir"] = "/other"
					ev.Data["workspace"] = "/proj"
				}
				if tc.once {
					ev.Data["once"] = true
				}
				m.applyEvent(ev)
			}
			m.pendingSince = time.Now().Add(-time.Hour)
			next, cmd, handled := press(m, tc.key)
			if !handled {
				t.Fatal("the key was taken as a letter")
			}
			if tc.wantNoSend {
				if cmd != nil || next.pending == nil || next.pending.id != "p1" || len(next.pendingQueue) != 1 {
					t.Fatalf("an answer not offered was taken: pending=%+v queue=%+v", next.pending, next.pendingQueue)
				}
				return
			}
			run(next, cmd)
			got := answers()
			if len(got) != 2 {
				t.Fatalf("sent %v, want an answer to p1 and to p2", got)
			}
			for _, a := range got {
				if a.allow != tc.wantAllow || a.scope != tc.wantScope {
					t.Errorf("%s answered allow=%v scope=%q, want allow=%v scope=%q", a.id, a.allow, a.scope, tc.wantAllow, tc.wantScope)
				}
			}
		})
	}
}

// With nothing identical waiting, an upper-case letter is the letter it
// always was, and so is one typed into a message.
func TestAnUpperCaseLetterIsALetterWithNothingIdenticalWaiting(t *testing.T) {
	t.Run("nothing identical", func(t *testing.T) {
		m := newTestModel()
		m.applyEvent(alikeRequest("p1", "k-test", "npm test"))
		m.applyEvent(alikeRequest("p2", "k-lint", "npm run lint"))
		m.pendingSince = time.Now().Add(-time.Hour)
		next, cmd, handled := press(m, "Y")
		if handled || cmd != nil {
			t.Fatal("Y answered with no identical request waiting")
		}
		if next.pending == nil || next.pending.id != "p1" || len(next.pendingQueue) != 1 {
			t.Fatalf("the queue moved: pending=%+v queue=%+v", next.pending, next.pendingQueue)
		}
	})
	t.Run("a log from before the key", func(t *testing.T) {
		m := newTestModel()
		m.applyEvent(alikeRequest("p1", "", "npm test"))
		m.applyEvent(alikeRequest("p2", "", "npm test"))
		m.pendingSince = time.Now().Add(-time.Hour)
		if _, _, handled := press(m, "Y"); handled {
			t.Fatal("requests with no key were taken as identical")
		}
		if block := m.questionBlock(*m.pending); strings.Contains(block, "identical") {
			t.Errorf("requests with no key are offered one answer:\n%s", block)
		}
	})
	t.Run("typing a message", func(t *testing.T) {
		m := newTestModel()
		m.applyEvent(alikeRequest("p1", "k", "npm test"))
		m.applyEvent(alikeRequest("p2", "k", "npm test"))
		m.pendingSince = time.Now().Add(-time.Hour)
		m.input.SetValue("Hello")
		if _, _, handled := press(m, "Y"); handled {
			t.Fatal("Y in a message being typed answered the requests")
		}
	})
}

// An identical request whose answer fails is put back, as one answered on
// its own would be, and the ones accepted stay answered.
func TestAFailedAnswerToAnIdenticalRequestPutsItBack(t *testing.T) {
	srv, _ := alikeDaemon(t, "p2")
	m := New(client.New(srv.URL), "s1", "general-purpose", make(chan events.Event), false)
	for _, id := range []string{"p1", "p2", "p3"} {
		m.applyEvent(alikeRequest(id, "k", "npm test"))
	}
	m.pendingSince = time.Now().Add(-time.Hour)
	m, cmd, handled := press(m, "Y")
	if !handled || cmd == nil {
		t.Fatal("Y did not answer")
	}
	if m.pending != nil {
		t.Fatalf("on screen is %+v, want nothing until an answer fails", m.pending)
	}
	m = run(m, cmd)
	if m.pending == nil || m.pending.id != "p2" {
		t.Fatalf("on screen is %+v, want p2 back after its answer failed", m.pending)
	}
	if len(m.pendingQueue) != 0 {
		t.Errorf("queued %+v, want nothing: p1 and p3 were accepted", m.pendingQueue)
	}
	if m.errMsg == "" {
		t.Error("the failure was not shown")
	}
}
