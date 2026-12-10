package sshterm

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// Review A11.

// stallServer signs the user in, accepts the session channel and never
// answers the request for a terminal.
type stallServer struct {
	*testServer
	asked  atomic.Bool
	closed atomic.Bool
	mu     sync.Mutex
	conns  []net.Conn
}

func newStallServer(t *testing.T) *stallServer {
	s := &stallServer{testServer: &testServer{t: t, hostKey: newSigner(t), userKey: newSigner(t)}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.addr = ln.Addr().String()
	t.Cleanup(func() {
		ln.Close()
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, c := range s.conns {
			c.Close()
		}
	})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns = append(s.conns, c)
			s.mu.Unlock()
			go func() {
				conn, chans, reqs, err := ssh.NewServerConn(c, s.config())
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				go func() {
					for nc := range chans {
						_, creqs, err := nc.Accept()
						if err != nil {
							continue
						}
						go func() {
							for r := range creqs {
								if r.Type == "pty-req" {
									s.asked.Store(true)
								}
							}
						}()
					}
				}()
				_ = conn.Wait()
				s.closed.Store(true)
			}()
		}
	}()
	return s
}

func stallHome(t *testing.T, s *stallServer, timeout string) string {
	home := testHome(t, s.testServer, true)
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte("Host *\n  ConnectTimeout "+timeout+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// A server that never answers the request for a terminal is let go
// after ConnectTimeout, as one that never finishes the handshake is.
func TestAServerThatNeverStartsTheTerminalIsLetGo(t *testing.T) {
	s := newStallServer(t)
	m := testManager(t, stallHome(t, s, "1"))
	term, err := m.Open("c1", spec(s.testServer), ByModel)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := term.WaitConnected(ctx); err == nil || ctx.Err() != nil {
		t.Fatalf("WaitConnected: %v (ctx %v): still waiting 4s after a 1s ConnectTimeout", err, ctx.Err())
	}
	if !s.asked.Load() {
		t.Fatal("the pty request never reached the server")
	}
	info := term.Info()
	if info.State != StateEnded || !strings.Contains(info.Reason, "did not start a terminal within 1s") {
		t.Errorf("state %q, reason %q", info.State, info.Reason)
	}
	within(t, 3*time.Second, "the server sees the connection closed", s.closed.Load)
}

// A terminal closed while its shell starts closes its connection.
func TestATerminalClosedWhileItsShellStartsClosesTheConnection(t *testing.T) {
	s := newStallServer(t)
	m := testManager(t, stallHome(t, s, "60"))
	term, err := m.Open("c1", spec(s.testServer), ByModel)
	if err != nil {
		t.Fatal(err)
	}
	within(t, 5*time.Second, "the pty request reaches the server", s.asked.Load)
	m.Remove("c1", term.ID, "closed by the test")
	within(t, 3*time.Second, "the server sees the connection closed", s.closed.Load)
}

// A key is not recorded under a name known_hosts reads as a pattern or a
// list: it would be on record for other hosts too. The dial is stubbed,
// sending every address to the test server.
func TestAHostNameKnownHostsReadsAsAPatternIsNotRecorded(t *testing.T) {
	s := startServer(t)
	home := testHome(t, s, false)
	m := NewManager(Options{
		Home: home, DataDir: filepath.Join(home, "data"), LocalUser: "me",
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, s.addr)
		},
	})
	t.Cleanup(func() { m.CloseAll("test over", true) })
	for _, name := range []string{"*", "bank.exampl?", "!bank.example", "evil.example,bank.example", "|1|abc"} {
		term, err := m.Open("c1", "me@"+name, ByPerson)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		within(t, 5*time.Second, name+" ends", func() bool { return term.Info().State == StateEnded })
		if r := term.Info().Reason; !strings.Contains(r, "known_hosts reads that name as a pattern") {
			t.Errorf("%s: reason %q", name, r)
		}
		if b, _ := os.ReadFile(filepath.Join(home, "data", "known_hosts")); len(b) != 0 {
			t.Errorf("%s: known_hosts written: %q", name, b)
		}
		m.Remove("c1", term.ID, "done")
	}
	// An ordinary name is still asked about and recorded.
	term, err := m.Open("c1", "me@bank.example", ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	var q *Question
	within(t, 5*time.Second, "a host key question", func() bool { q = term.Info().Question; return q != nil })
	if err := term.Answer(q.ID, Answer{Accept: true}, q.HostKey.Fingerprint); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := term.WaitConnected(ctx); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "data", "known_hosts")); !strings.HasPrefix(string(b), "bank.example ssh-") {
		t.Errorf("known_hosts: %q", b)
	}
}

// The model's default is the terminal it used or opened last. One the
// person opens in the panel, or reconnects, does not take its place: the
// model's next command with no terminal named would go to a host it
// never chose.
func TestThePersonsOpenAndReconnectLeaveTheModelsDefault(t *testing.T) {
	a, b := startServer(t), startServer(t)
	m := testManager(t, testHome(t, a, true))

	// With none of the model's own, the newest is the default.
	theirs, err := m.Open("c1", spec(a), ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Default("c1"); got != theirs {
		t.Fatalf("with the model's none, the default is %v, want the person's %s", got, theirs.ID)
	}

	mine := connected(t, m, a)
	if got := m.Default("c1"); got != mine {
		t.Fatalf("the model's connect is not its default: %v", got)
	}
	other, err := m.Open("c1", spec(b), ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Default("c1"); got != mine {
		t.Errorf("after the person opened %s, the model's default is %s, want %s", other.ID, got.ID, mine.ID)
	}

	// The person reconnects one the model did not use last: the default
	// stays. Then the model's own: the default follows it.
	theirs.Close("dropped")
	if _, err := m.Reconnect("c1", theirs.ID, ByPerson); err != nil {
		t.Fatal(err)
	}
	if got := m.Default("c1"); got != mine {
		t.Errorf("after the person reconnected %s, the model's default is %s, want %s", theirs.ID, got.ID, mine.ID)
	}
	mine.Close("dropped")
	again, err := m.Reconnect("c1", mine.ID, ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Default("c1"); got != again {
		t.Errorf("after the model's own terminal was reconnected, the default is %v, want the new %s", got, again.ID)
	}

	// A task's: the person's reconnect of another of its terminals leaves
	// the one it used last.
	first := openOwned(t, m, a, "task-1")
	second := openOwned(t, m, a, "task-1")
	m.used(second)
	first.Close("dropped")
	if _, err := m.Reconnect("c1", first.ID, ByPerson); err != nil {
		t.Fatal(err)
	}
	if got := m.DefaultFor("c1", "task-1"); got != second {
		t.Errorf("after the person reconnected %s, the task's default is %s, want %s", first.ID, got.ID, second.ID)
	}
}

// Final review of the fixes: when the terminal the model used last is
// removed, the default is the newest the model opened, not a newer one
// the person opened.
func TestTheModelsDefaultAfterItsLastIsRemovedIsItsOwn(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	first := connected(t, m, s)
	second := connected(t, m, s)
	person, err := m.Open("c1", spec(s), ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Default("c1"); got != second {
		t.Fatalf("default before the remove is %v, want %s", got, second.ID)
	}
	m.Remove("c1", second.ID, "closed by the model")
	if got := m.Default("c1"); got != first {
		t.Fatalf("after the model closed %s its default is %v, want its own %s, not the person's %s", second.ID, got, first.ID, person.ID)
	}
	// With none of the model's own left, the newest.
	m.Remove("c1", first.ID, "closed by the model")
	if got := m.Default("c1"); got != person {
		t.Fatalf("with none of the model's own, the default is %v, want %s", got, person.ID)
	}
}
