package sshterm

import (
	"context"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// What a restart needs to bring a terminal back, and bringing it back:
// the shell's directory reported in a W mark, the snapshot a restart
// keeps, and a restored terminal going back to that directory.

func TestReportedDirTakesWhatACdCanBeTypedFor(t *testing.T) {
	for _, c := range []struct {
		dir  string
		want bool
	}{
		{"/home/me", true},
		{"/srv/a b;c'd%", true},
		// U+AC1C is EA B0 9C: a continuation byte the emulator would end
		// an OSC at, and no control character.
		{"/home/me/개발", true},
		{"relative", false},
		{"/tmp/a\nb", false},
		{"/tmp/a\x1bb", false},
		{"/tmp/a\x7fb", false},
		{"/tmp/\u0085", false}, // a C1 code point
		{"/tmp/\xff", false},   // not UTF-8
	} {
		got := reportedDir(hex.EncodeToString([]byte(c.dir)))
		if (got == c.dir) != c.want || !c.want && got != "" {
			t.Errorf("reportedDir(%q) = %q", c.dir, got)
		}
	}
	for _, h := range []string{"", "zz", "2f6"} {
		if got := reportedDir(h); got != "" {
			t.Errorf("reportedDir(%q) = %q, want none", h, got)
		}
	}
}

func TestTheWMarkIsReadOnlyWithTheNonce(t *testing.T) {
	s := markScanner{nonce: "n1"}
	dir := hex.EncodeToString([]byte("/home/me/개발"))
	evs := s.feed([]byte("a\x1b]133;W;" + dir + ";lc=n1\x07b\x1b]133;W;" + dir + ";lc=other\x07c"))
	if len(evs) != 1 || evs[0].kind != 'W' || evs[0].dir != "/home/me/개발" {
		t.Fatalf("events %+v", evs)
	}
}

// A W mark inside a command's output does not cut the output: what came
// before it is still the command's, and only the D mark ends it.
func TestAWMarkKeepsTheOutputAroundIt(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	term.mu.Lock()
	nonce := term.marks.nonce
	w := &runWait{out: capture{max: captureLimit}, done: make(chan struct{})}
	term.run = w
	term.mu.Unlock()
	wmark := "\x1b]133;W;" + hex.EncodeToString([]byte("/srv")) + ";lc=" + nonce + "\x07"
	term.track([]byte("first\r\n" + wmark + "second\r\n\x1b]133;D;0;lc=" + nonce + "\x07"))
	if got := w.out.text(false, ""); !strings.Contains(got, "first") || !strings.Contains(got, "second") {
		t.Fatalf("output %q", got)
	}
	if term.Dir() != "/srv" {
		t.Fatalf("dir %q", term.Dir())
	}
}

func TestTheShellReportsItsDirectoryAsItChanges(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	if term.Dir() != "/home/me" {
		t.Fatalf("first dir %q", term.Dir())
	}
	run(t, term, "cd /srv/개발")
	if term.Dir() != "/srv/개발" || term.Info().Dir != "/srv/개발" {
		t.Fatalf("dir %q, info %q", term.Dir(), term.Info().Dir)
	}
}

func TestRestorableIsTheLiveTerminals(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	a := connected(t, m, s)
	run(t, a, "cd /srv/a")
	b, err := m.OpenApproved("c1", spec(s), ByModel, "me@"+s.addr)
	if err != nil {
		t.Fatal(err)
	}
	within(t, 10*time.Second, "b integrated", func() bool { return b.Info().Integrated })
	ended, err := m.Open("c1", spec(s), ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	ended.Close("test")
	m.used(a)

	got := m.Restorable()["c1"]
	if got.Last != a.ID || len(got.Terminals) != 2 {
		t.Fatalf("restorable %+v", got)
	}
	if s0 := got.Terminals[0]; s0.ID != a.ID || s0.Dir != "/srv/a" || s0.Opener != ByModel {
		t.Fatalf("first %+v", s0)
	}
	if s1 := got.Terminals[1]; s1.ID != b.ID || s1.Approved != "me@"+s.addr || s1.Dir != "/home/me" {
		t.Fatalf("second %+v", s1)
	}
	if _, ok := m.Restorable()["c2"]; ok {
		t.Fatal("a conversation with no terminals is listed")
	}
}

// waitRestored waits for a restored terminal to know how going back went.
func waitRestored(t *testing.T, term *Terminal) Info {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := term.WaitConnected(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	within(t, 10*time.Second, "the restore decided", func() bool {
		r := term.Info().RestoreResult
		return r != "" && r != RestoreUnconfirmed
	})
	return term.Info()
}

func TestARestoredTerminalGoesBackToItsDirectory(t *testing.T) {
	for _, dir := range []string{"/srv/a b'c", "/home/me/개발 디렉토리"} {
		t.Run(dir, func(t *testing.T) {
			s := startServer(t)
			m := testManager(t, testHome(t, s, true))
			terms, err := m.Restore("c1", SavedConv{Last: "t4", Terminals: []Saved{
				{ID: "t2", Spec: spec(s), Opener: ByPerson, Dir: dir},
				{ID: "t4", Spec: spec(s), Opener: ByModel, Approved: "me@" + s.addr},
			}})
			if err != nil || len(terms) != 2 {
				t.Fatalf("restore: %v, %d", err, len(terms))
			}
			info := waitRestored(t, terms[0])
			if info.ID != "t2" || !info.Restored || info.RestoreDir != dir || info.RestoreResult != RestoreReturned || terms[0].Dir() != dir {
				t.Fatalf("info %+v, dir %q", info, terms[0].Dir())
			}
			// Typed as ASCII only.
			for _, b := range []byte(s.got()) {
				if b >= 0x80 {
					t.Fatalf("typed a byte over ASCII: %q", s.got())
				}
			}
			// The model's terminal with no directory: no cd, nothing to
			// report on going back.
			within(t, 10*time.Second, "t4 integrated", func() bool { return terms[1].Info().Integrated })
			if i := terms[1].Info(); i.ID != "t4" || i.RestoreResult != "" || i.Opener != ByModel {
				t.Fatalf("t4 %+v", i)
			}
			if m.Default("c1") != terms[1] {
				t.Fatal("the last used is not the default")
			}
			// New terminals are numbered after the restored ones.
			next, err := m.Open("c1", spec(s), ByPerson)
			if err != nil || next.ID != "t5" {
				t.Fatalf("next %v %v", next, err)
			}
		})
	}
}

func TestARestoreWhoseDirectoryIsGoneSaysSo(t *testing.T) {
	s := startServer(t, func(s *testServer) { s.gone = map[string]bool{"/srv/gone": true} })
	m := testManager(t, testHome(t, s, true))
	terms, err := m.Restore("c1", SavedConv{Terminals: []Saved{{ID: "t1", Spec: spec(s), Opener: ByPerson, Dir: "/srv/gone"}}})
	if err != nil {
		t.Fatal(err)
	}
	if info := waitRestored(t, terms[0]); info.RestoreResult != RestoreFailed || info.Dir != "/home/me" {
		t.Fatalf("info %+v", info)
	}
	// Kept as where the shell is, not where it was to go.
	if got := m.Restorable()["c1"].Terminals[0].Dir; got != "/home/me" {
		t.Fatalf("saved dir %q", got)
	}
}

// Until the shell has said where it is, a restored terminal is saved with
// the directory it is going back to: a second restart before then does
// not lose it.
func TestARestoredTerminalKeepsItsDirectoryUntilTheShellReports(t *testing.T) {
	m := testManager(t, t.TempDir())
	terms, _ := m.Restore("c1", SavedConv{Terminals: []Saved{{ID: "t1", Spec: "me@127.0.0.1:1", Opener: ByPerson, Dir: "/srv/a"}}})
	if len(terms) != 1 {
		t.Fatal("not restored")
	}
	if got := terms[0].saved(); got.Dir != "/srv/a" {
		t.Fatalf("saved %+v", got)
	}
}

func TestARestoreRefusesWhatItCannotOpen(t *testing.T) {
	m := testManager(t, t.TempDir())
	terms, err := m.Restore("c1", SavedConv{Terminals: []Saved{
		{ID: "t1", Spec: "me@127.0.0.1:1", Opener: ByModel},
		{ID: "t2", Spec: "me@127.0.0.1:1", Opener: "somebody"},
		{ID: "t3", Spec: "", Opener: ByPerson},
		{ID: "t4", Spec: "me@127.0.0.1:1", Opener: ByPerson, Dir: "/tmp/a\nrm -rf ~"},
	}})
	if len(terms) != 0 || err == nil {
		t.Fatalf("restored %d, err %v", len(terms), err)
	}
	for _, want := range []string{"t1", "no approval", "t2", "t3", "t4", "directory"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

func TestARestoreKeepsTheLimits(t *testing.T) {
	m := NewManager(Options{Home: t.TempDir(), LocalUser: "me", MaxPerConversation: 2})
	t.Cleanup(func() { m.CloseAll("test over", true) })
	var saved []Saved
	for _, id := range []string{"t1", "t2", "t3"} {
		saved = append(saved, Saved{ID: id, Spec: "me@127.0.0.1:1", Opener: ByPerson})
	}
	terms, err := m.Restore("c1", SavedConv{Terminals: saved})
	if len(terms) != 2 || err == nil || !strings.Contains(err.Error(), "t3") {
		t.Fatalf("restored %d, err %v", len(terms), err)
	}
}

// An id the conversation already has (the person opened one while the
// old daemon drained) goes to a new one.
func TestARestoreMovesAnIdThatIsTaken(t *testing.T) {
	m := testManager(t, t.TempDir())
	first, err := m.Open("c1", "me@127.0.0.1:1", ByPerson)
	if err != nil || first.ID != "t1" {
		t.Fatal(first, err)
	}
	terms, err := m.Restore("c1", SavedConv{Terminals: []Saved{
		{ID: "t1", Spec: "me@127.0.0.1:1", Opener: ByPerson},
		{ID: "t3", Spec: "me@127.0.0.1:1", Opener: ByPerson},
		{ID: "x", Spec: "me@127.0.0.1:1", Opener: ByPerson},
	}})
	if err != nil || len(terms) != 3 {
		t.Fatal(len(terms), err)
	}
	if terms[0].ID != "t4" || terms[1].ID != "t3" || terms[2].ID != "t5" {
		t.Fatalf("ids %s %s %s", terms[0].ID, terms[1].ID, terms[2].ID)
	}
}

// A model's terminal is reconnected under the check its first connection
// had: what was approved, against where it resolves now.
func TestARestoredModelTerminalIsCheckedAgainstItsApproval(t *testing.T) {
	s := startServer(t)
	home := testHome(t, s, true)
	// Asked from each terminal's own goroutine.
	var mu sync.Mutex
	var checked []string
	m := NewManager(Options{
		Home: home, DataDir: filepath.Join(home, "data"), LocalUser: "me",
		CheckTarget: func(conv string, by Opener, r Route, approved string) error {
			mu.Lock()
			checked = append(checked, string(by)+" "+approved)
			mu.Unlock()
			if by == ByModel && approved != "me@"+s.addr {
				return errors.New("approved for another host")
			}
			return nil
		},
	})
	t.Cleanup(func() { m.CloseAll("test over", true) })
	terms, err := m.Restore("c1", SavedConv{Terminals: []Saved{
		{ID: "t1", Spec: spec(s), Opener: ByModel, Approved: "me@elsewhere"},
		{ID: "t2", Spec: spec(s), Opener: ByModel, Approved: "me@" + s.addr},
	}})
	if err != nil || len(terms) != 2 {
		t.Fatal(len(terms), err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := terms[0].WaitConnected(ctx); err == nil || !strings.Contains(err.Error(), "another host") {
		t.Fatalf("t1: %v", err)
	}
	if err := terms[1].WaitConnected(ctx); err != nil {
		t.Fatalf("t2: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(checked) != 2 {
		t.Fatalf("checked %v, want both", checked)
	}
}

func TestTheCdLineIsASCII(t *testing.T) {
	for dir, want := range map[string]string{
		"/srv/a b":    `; builtin cd -- '/srv/a b'`,
		"/srv/it's":   `; builtin cd -- '/srv/it'\''s'`,
		"/srv/개":      `; builtin cd -- $'\x2f\x73\x72\x76\x2f\xea\xb0\x9c'`,
		"/srv/$(x)`y": "; builtin cd -- '/srv/$(x)`y'",
	} {
		if got := cdLine(dir); got != want {
			t.Errorf("cdLine(%q) = %s, want %s", dir, got, want)
		}
		if got := unquote(strings.TrimPrefix(cdLine(dir), "; builtin cd -- ")); got != dir {
			t.Errorf("round trip %q = %q", dir, got)
		}
	}
}

// A restored terminal that never reached a shell (the network was not up
// at the start) goes back to its directory when the person reconnects it.
func TestReconnectingARestoreThatNeverConnectedGoesBack(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	terms, err := m.Restore("c1", SavedConv{Terminals: []Saved{{ID: "t1", Spec: "me@127.0.0.1:1", Opener: ByPerson, Dir: "/srv/a"}}})
	if err != nil {
		t.Fatal(err)
	}
	within(t, 10*time.Second, "the first try ended", func() bool { return terms[0].Info().State == StateEnded })
	// The same terminal, now pointed at a server that answers.
	terms[0].Spec = spec(s)
	again, err := m.Reconnect("c1", "t1", ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	if info := waitRestored(t, again); info.RestoreResult != RestoreReturned || again.Dir() != "/srv/a" {
		t.Fatalf("info %+v", info)
	}
	// One that did reach its shell reconnects as any ended terminal does.
	again.Close("test")
	within(t, 10*time.Second, "ended", func() bool { return again.Info().State == StateEnded })
	plain, err := m.Reconnect("c1", "t1", ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	if i := plain.Info(); i.Restored || i.RestoreDir != "" {
		t.Fatalf("info %+v", i)
	}
}

// A W mark and the D mark after it, split across two reads anywhere: both
// are read whole, the directory as it was. From the v0.185.0 review.
func TestAWMarkSplitAcrossReadsIsReadWhole(t *testing.T) {
	const nonce = "n9"
	dir := "/home/me/개발"
	full := "first\r\n\x1b]133;W;" + hex.EncodeToString([]byte(dir)) + ";lc=" + nonce + "\x07second\r\n" +
		"\x1b]133;D;0;lc=" + nonce + "\x07"
	for at := 1; at < len(full); at++ {
		s := markScanner{nonce: nonce}
		evs := append(s.feed([]byte(full[:at])), s.feed([]byte(full[at:]))...)
		if len(evs) != 2 || evs[0].kind != 'W' || evs[0].dir != dir || evs[1].kind != 'D' {
			t.Fatalf("split at %d: %+v", at, evs)
		}
	}
}
