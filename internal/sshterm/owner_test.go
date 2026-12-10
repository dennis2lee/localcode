package sshterm

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// A task's terminals (Terminal.Owner) are in the panel of the
// conversation that started the task: the task's default is its own, the
// conversation's default is never one of them, the task's end ends them
// and leaves them listed, and a restart does not bring them back.

func openOwned(t *testing.T, m *Manager, s *testServer, owner string) *Terminal {
	t.Helper()
	term, err := m.OpenOwned("c1", owner, spec(s), ByModel, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := term.WaitConnected(ctx); err != nil {
		t.Fatal(err)
	}
	return term
}

func TestATasksTerminalIsItsDefaultAndNeverTheConversations(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	mine := connected(t, m, s)
	task := openOwned(t, m, s, "task-1")

	if got := task.Info().Owner; got != "task-1" {
		t.Fatalf("owner %q", got)
	}
	if got := m.Default("c1"); got != mine {
		t.Fatalf("the conversation's default is %v, want its own %s", got, mine.ID)
	}
	if got := m.DefaultFor("c1", "task-1"); got != task {
		t.Fatalf("the task's default is %v, want %s", got, task.ID)
	}
	if got := m.DefaultFor("c1", "task-2"); got != nil {
		t.Fatalf("another task's default is %s", got.ID)
	}
	// Used last, the task's terminal is still not the conversation's.
	m.used(task)
	if got := m.Default("c1"); got != mine {
		t.Fatalf("after the task's use the conversation's default is %v", got)
	}
	// With nothing used last, the newest of its own: not the task's,
	// although that is newer.
	m.mu.Lock()
	delete(m.convs["c1"].lastUsed, "")
	m.mu.Unlock()
	if got := m.Default("c1"); got != mine {
		t.Fatalf("with no last use the conversation's default is %v", got)
	}
	m.Remove("c1", mine.ID, "test")
	if got := m.Default("c1"); got != nil {
		t.Fatalf("with its own gone the conversation's default is the task's %s", got.ID)
	}
	// Removing the task's terminal forgets it as the task's last use.
	m.Remove("c1", task.ID, "test")
	if got := m.DefaultFor("c1", "task-1"); got != nil {
		t.Fatalf("a removed terminal is still the task's default")
	}
}

func TestEndOwnerEndsATasksConnectionsAndKeepsTheirTabs(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	mine := connected(t, m, s)
	task := openOwned(t, m, s, "task-1")
	other := openOwned(t, m, s, "task-2")

	m.EndOwner("task-1", "task task-1 ended")
	within(t, 5*time.Second, "the task's terminal ended", func() bool { return task.Info().State == StateEnded })
	if got := task.Info().Reason; got != "task task-1 ended" {
		t.Fatalf("reason %q", got)
	}
	if got := len(m.List("c1")); got != 3 {
		t.Fatalf("%d terminals listed, want 3: an ended task's tab stays", got)
	}
	if mine.Info().State != StateConnected || other.Info().State != StateConnected {
		t.Fatal("EndOwner ended a terminal another owner opened")
	}
	m.EndOwner("", "nobody")
	if mine.Info().State != StateConnected {
		t.Fatal(`EndOwner("") ended the conversation's own terminal`)
	}

	// The person's reconnect of a finished task's terminal makes it the
	// conversation's.
	again, err := m.Reconnect("c1", task.ID, ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	if again.Owner != "" {
		t.Fatalf("a finished task's terminal reconnected is still owned by %q", again.Owner)
	}
	// It does not become the model's default: that stays the one the
	// model used.
	if got := m.Default("c1"); got != mine {
		t.Fatalf("the person's reconnect moved the conversation's default to %v", got)
	}
}

func TestAReconnectWhileTheTaskWorksKeepsItsOwner(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	mine := connected(t, m, s)
	task := openOwned(t, m, s, "task-1")
	task.Close("dropped")

	again, err := m.Reconnect("c1", task.ID, ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	if again.Owner != "task-1" {
		t.Fatalf("owner after a reconnect %q, want task-1", again.Owner)
	}
	if got := m.DefaultFor("c1", "task-1"); got != again {
		t.Fatal("the reconnected terminal is not the task's default")
	}
	if got := m.Default("c1"); got != mine {
		t.Fatalf("a task's reconnect moved the conversation's default to %v", got)
	}
}

func TestATasksTerminalIsNotRestored(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	mine := connected(t, m, s)
	task := openOwned(t, m, s, "task-1")
	m.used(task)

	got := m.Restorable()["c1"]
	if len(got.Terminals) != 1 || got.Terminals[0].ID != mine.ID {
		t.Fatalf("restorable %+v, want only %s", got, mine.ID)
	}
	if got.Last != mine.ID {
		t.Fatalf("last %q, want %s", got.Last, mine.ID)
	}
}

// One task after another, each with a terminal the panel later drops:
// the panel's list bounds what is kept, and no task's last use keeps a
// dropped terminal, and its scrollback, alive.
func TestNoTaskKeepsADroppedTerminalAlive(t *testing.T) {
	m := testManager(t, t.TempDir())
	for i := range 10 {
		term, err := m.OpenOwned("c1", fmt.Sprintf("task-%d", i), "me@127.0.0.1:1", ByModel, "")
		if err != nil {
			t.Fatal(err)
		}
		within(t, 10*time.Second, "the connection failed", term.ended)
	}
	m.EndOwner("task-9", "task task-9 ended")
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.convs["c1"]
	listed := map[*Terminal]bool{}
	for _, term := range c.terms {
		listed[term] = true
	}
	if len(c.terms) != 8 {
		t.Fatalf("%d terminals listed, want 8", len(c.terms))
	}
	for owner, term := range c.lastUsed {
		if !listed[term] {
			t.Errorf("%s's last use keeps dropped terminal %s", owner, term.ID)
		}
	}
	if _, ok := c.lastUsed["task-9"]; ok {
		t.Error("an ended task's last use is still kept")
	}
}
