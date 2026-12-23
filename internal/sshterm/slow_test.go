package sshterm

import (
	"context"
	"errors"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A remote that is slow.
//
// What the terminal believes about the command line (a prompt has been
// drawn, a Ctrl+C was answered) it works out from what has come back, and
// from a slow remote less has come back than has happened. Each belief
// below was first held too early: a run refused for text that was not on
// the line, or a command typed before the prompt it was meant for. A
// loaded machine did it to the tests now and then, and a slow remote does
// it to a person.

// slowPrompt is how long the test server's shell takes over a prompt: a
// few times the quiet that used to pass for one.
const slowPrompt = 4 * promptSettle

// noEmptyPrompt keeps the wait for a prompt that draws nothing out of a
// test that has a slow one: the two are told apart by the clock, and a
// test that can stall is not the place for a short one.
func noEmptyPrompt(t *testing.T) {
	t.Helper()
	setWait(t, &promptWait, time.Minute)
	// And a run waits for the prompt as long as it takes. With only
	// promptWait raised, a run still typed after its own three seconds:
	// under the gate's load a real shell's half-second prompt took longer
	// than that, and bash 3.2 gave the command back with the prompt and
	// its own echo as output (TestRealShellsWithASlowPrompt, 2026-11-28).
	setWait(t, &runPromptWait, time.Minute)
}

// The mark for the end of a command comes before the prompt, and a shell
// can take a while between the two: a prompt command of the person's, a
// status line from git on a big tree. Quiet after the mark was taken for
// the prompt, so the next run typed its command while the shell was still
// working the prompt out.
func TestNoRunIsTypedBeforeThePromptIsDrawn(t *testing.T) {
	noEmptyPrompt(t)
	s := startServer(t, func(s *testServer) { s.promptDelay = slowPrompt })
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	for i := 0; i < 3; i++ {
		if res := run(t, term, "echo again"); res.Output != "again" || res.Status != "0" {
			t.Fatalf("run %d: %+v", i, res)
		}
	}
	if early := s.gotEarly(); early != "" {
		t.Fatalf("typed while the shell was working out its prompt: %q", early)
	}
	// What is recorded as the prompt is the prompt.
	settled(t, term)
	term.mu.Lock()
	left, x := term.promptLeft, term.promptX
	term.mu.Unlock()
	if want := "me@test:~$ "; left != want || x != len(want) {
		t.Fatalf("the prompt was recorded as %q, the cursor at %d", left, x)
	}
}

// With the place before the prompt recorded as the prompt, a line the
// person typed on and erased never read as empty again, and every run was
// refused as theirs until they pressed Enter or Ctrl+C.
func TestAnErasedLineIsEmptyAfterASlowPrompt(t *testing.T) {
	noEmptyPrompt(t)
	old := personYield
	personYield = 50 * time.Millisecond
	defer func() { personYield = old }()
	s := startServer(t, func(s *testServer) { s.promptDelay = slowPrompt })
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	run(t, term, "echo one")
	settled(t, term)
	term.PersonInput(nil, "x", "")
	term.PersonInput(&PersonKey{Key: "Backspace"}, "", "")
	// With the prompt on the screen: a run that got in before it was drawn
	// found the line as the wrong record had it, and was let through.
	typedLine(t, term, "$")
	if res := runWhenFree(t, term, "echo after"); res.Output != "after" {
		t.Fatalf("after typing and erasing: %+v", res)
	}
}

// A prompt that draws nothing (PS1="") leaves the cursor where the mark
// did. It is taken as drawn once promptWait has passed with nothing drawn,
// and not before.
func TestAnEmptyPromptIsTakenAfterAWait(t *testing.T) {
	setWait(t, &promptWait, 4*promptSettle)
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	run(t, term, "noprompt")
	// How long after the mark the prompt was first seen as known. Looking
	// late only makes this longer.
	var after time.Duration
	within(t, 10*time.Second, "the empty prompt taken", func() bool {
		term.mu.Lock()
		defer term.mu.Unlock()
		after = time.Since(term.markAt)
		return term.promptKnown
	})
	if after < promptWait {
		t.Fatalf("a prompt that drew nothing was taken %s after the mark, before %s", after, promptWait)
	}
	if res := run(t, term, "echo still"); res.Output != "still" {
		t.Fatalf("at an empty prompt: %+v", res)
	}
}

// A shell can print a line of its own between the mark and the prompt: a
// warning (bash, forking a prompt command's child on a busy machine), a
// notice from a prompt command. The line moved the cursor, and quiet
// after it was taken for the prompt: the next run typed its command while
// the shell was still working its prompt out, and bash without PS0 gave
// that command back with the prompt and its own echo as output.
func TestALinePrintedBeforeThePromptIsNotThePrompt(t *testing.T) {
	noEmptyPrompt(t)
	s := startServer(t, func(s *testServer) {
		s.promptDelay = slowPrompt
		s.promptNotice = "bash: child setpgid (55919 to 55919): Operation not permitted\r\n"
	})
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	for i := 0; i < 3; i++ {
		if res := run(t, term, "echo again"); res.Output != "again" || res.Status != "0" {
			t.Fatalf("run %d: %+v", i, res)
		}
	}
	if early := s.gotEarly(); early != "" {
		t.Fatalf("typed while the shell was working out its prompt: %q", early)
	}
	settled(t, term)
	term.mu.Lock()
	left, x := term.promptLeft, term.promptX
	term.mu.Unlock()
	if want := "me@test:~$ "; left != want || x != len(want) {
		t.Fatalf("the prompt was recorded as %q, the cursor at %d", left, x)
	}
}

// A prompt that ends in a line break leaves the cursor where such a line
// does, at the start of an empty row. It is taken as drawn once
// promptWait has passed with nothing more drawn, as a prompt that draws
// nothing is, and not before.
func TestAPromptThatEndsItsLineIsTakenAfterAWait(t *testing.T) {
	setWait(t, &promptWait, 4*promptSettle)
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	run(t, term, "lineprompt")
	var after time.Duration
	within(t, 10*time.Second, "the prompt taken", func() bool {
		term.mu.Lock()
		defer term.mu.Unlock()
		after = time.Since(term.lastOutput)
		return term.promptKnown
	})
	if after < promptWait {
		t.Fatalf("a prompt that left an empty row was taken %s after it was drawn, before %s", after, promptWait)
	}
	if res := run(t, term, "echo still"); res.Output != "still" {
		t.Fatalf("at a prompt that ends its line: %+v", res)
	}
}

// A prompt as wide as the screen leaves the cursor at the start of an
// empty row too, the next one, and with no line break: bash sends the
// prompt, a space and a return. Nothing was printed on the way to it, so
// it is taken as any other prompt is, and was taken after promptWait.
func TestAPromptAsWideAsTheScreenIsTakenAsAnyOther(t *testing.T) {
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	run(t, term, "wideprompt")
	var after time.Duration
	var x int
	var row string
	within(t, 10*time.Second, "the prompt taken", func() bool {
		term.mu.Lock()
		defer term.mu.Unlock()
		after = time.Since(term.lastOutput)
		x, row = term.emu.CursorPosition().X, strings.TrimRight(term.cursorLine(), " ")
		return term.promptKnown
	})
	if x != 0 || row != "" {
		t.Fatalf("the cursor is at column %d of a row with %q, want the start of an empty row", x, row)
	}
	if after >= promptWait/2 {
		t.Fatalf("a prompt as wide as the screen was taken %s after it was drawn, want about %s", after, promptSettle)
	}
	if res := run(t, term, "echo still"); res.Output != "still" {
		t.Fatalf("at a prompt as wide as the screen: %+v", res)
	}
}

// The line break that tells a printed line from a prompt is one after the
// mark. One read can hold the command's last line, the mark and the
// prompt, and a break before the mark says nothing about the prompt.
func TestOnlyALineBreakAfterTheMarkIsOne(t *testing.T) {
	s := playedFor(t, true)
	mark := "\x1b]133;D;0;lc=" + s.term.marks.nonce + "\x07"
	broke := func() bool {
		s.term.mu.Lock()
		defer s.term.mu.Unlock()
		return s.term.markBroke
	}
	for _, c := range []struct {
		name, read string
		want       bool
	}{
		{"a line, the mark, the prompt", "out\r\n" + mark + "$ ", false},
		{"a line, the mark, a line", "out\r\n" + mark + "notice\r\n", true},
		{"the mark, a line, the mark, the prompt", mark + "notice\r\n" + mark + "$ ", false},
		{"the mark, the prompt, the mark, a line", mark + "$ " + mark + "notice\r\n", true},
	} {
		s.term.output([]byte(c.read))
		if got := broke(); got != c.want {
			t.Errorf("%s in one read: a line break since the mark is %v, want %v", c.name, got, c.want)
		}
	}
	// And read by read.
	for _, c := range []struct {
		read string
		want bool
	}{
		{"out\r\n", true}, {mark, false}, {"$ ", false}, {"notice\r\n", true}, {"$ ", true}, {mark, false},
	} {
		s.term.output([]byte(c.read))
		if got := broke(); got != c.want {
			t.Errorf("after %q: a line break since the mark is %v, want %v", c.read, got, c.want)
		}
	}
}

// What the person types before a prompt is drawn cannot be told from the
// prompt when it comes, and is not taken as gone because nothing shows
// yet: the line is theirs, and no run is typed into the shell's work on
// its prompt.
func TestALineTypedOnBeforeASlowPromptIsTheirs(t *testing.T) {
	// A prompt that draws nothing is taken as drawn after this long. The
	// line has to be theirs past that too.
	setWait(t, &promptWait, 2*promptSettle)
	setWait(t, &personYield, 50*time.Millisecond)
	s := startServer(t)
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	// From here every prompt takes a minute: this test is over long before
	// one is drawn, however slow the machine.
	run(t, term, "slowprompt 1m")
	term.PersonInput(nil, "x", "")
	term.PersonInput(&PersonKey{Key: "Backspace"}, "", "")
	time.Sleep(2 * personYield)
	if _, err := term.Run(context.Background(), "echo early", time.Second, term.PersonGen()); !errors.Is(err, ErrLineNotEmpty) {
		t.Fatalf("run before the prompt, after the person typed: %v", err)
	}
	// And still theirs once a prompt that draws nothing would have been
	// taken as drawn.
	time.Sleep(promptWait + 2*personYield)
	if _, err := term.Run(context.Background(), "echo early", time.Second, term.PersonGen()); !errors.Is(err, ErrLineNotEmpty) {
		t.Fatalf("run after the wait for an empty prompt, after the person typed: %v", err)
	}
	if early := s.gotEarly(); strings.Contains(early, "echo") {
		t.Fatalf("typed while the shell was working out its prompt: %q", early)
	}
}

// The same against the real shells, with a prompt command that takes a
// while. bash without PS0 (3.2, the one macOS ships) has no mark for where
// a command's output starts: a command typed before its prompt came back
// with the prompt and its own echo as output.
func TestRealShellsWithASlowPrompt(t *testing.T) {
	noEmptyPrompt(t)
	old := personYield
	personYield = 50 * time.Millisecond
	defer func() { personYield = old }()
	for _, shell := range []string{"/bin/bash", "/bin/zsh"} {
		t.Run(filepath.Base(shell), func(t *testing.T) {
			addr, home := startRealSSHD(t, shell)
			me, _ := user.Current()
			m := testManager(t, home)
			term, _ := m.Open("c1", me.Username+"@"+addr, ByModel)
			term.WaitConnected(context.Background())
			within(t, 15*time.Second, "integrated", func() bool { return term.Info().Integrated })
			settled(t, term)
			if filepath.Base(shell) == "zsh" {
				run(t, term, `__slow() { sleep 0.5 }; precmd_functions+=(__slow)`)
			} else {
				run(t, term, `PROMPT_COMMAND="$PROMPT_COMMAND; sleep 0.5"`)
			}
			for i := 0; i < 2; i++ {
				if res := run(t, term, "echo again"); res.Output != "again" || res.Status != "0" {
					t.Fatalf("run %d: %+v", i, res)
				}
			}
			settled(t, term)
			term.PersonInput(nil, "x", "")
			term.PersonInput(&PersonKey{Key: "Backspace"}, "", "")
			typedLine(t, term, map[string]string{"bash": "$", "zsh": "%"}[filepath.Base(shell)])
			if res := runWhenFree(t, term, "echo after"); res.Output != "after" {
				t.Fatalf("after typing and erasing: %+v", res)
			}
		})
	}
}

// And with a prompt command that prints a line before it takes its while:
// a notice of the person's own, or what bash itself says when it forks a
// prompt command's child on a busy machine ("child setpgid ...: Operation
// not permitted", which is how this was found). The line was taken for
// the prompt.
func TestRealShellsWithAPromptCommandThatPrints(t *testing.T) {
	noEmptyPrompt(t)
	for _, shell := range []string{"/bin/bash", "/bin/zsh"} {
		t.Run(filepath.Base(shell), func(t *testing.T) {
			addr, home := startRealSSHD(t, shell)
			me, _ := user.Current()
			m := testManager(t, home)
			term, _ := m.Open("c1", me.Username+"@"+addr, ByModel)
			term.WaitConnected(context.Background())
			within(t, 15*time.Second, "integrated", func() bool { return term.Info().Integrated })
			settled(t, term)
			if filepath.Base(shell) == "zsh" {
				run(t, term, `__slow() { echo notice; sleep 0.5 }; precmd_functions+=(__slow)`)
			} else {
				run(t, term, `PROMPT_COMMAND="$PROMPT_COMMAND; echo notice; sleep 0.5"`)
			}
			for i := 0; i < 2; i++ {
				if res := run(t, term, "echo again"); res.Output != "again" || res.Status != "0" {
					t.Fatalf("run %d: %+v", i, res)
				}
			}
		})
	}
}

// The prompt that answers the model's Ctrl+C says the shell took the key
// and dropped the line. run waited two seconds for it, counted from the
// key: from a remote that took longer the run was refused for text that
// was no longer there, and told to press the key it had just pressed. The
// prompt after it is waited for as any other is: the three seconds a run
// gives a prompt to be drawn start when the answer comes, not before it.
func TestRunWaitsForASlowAnswerToCtrlC(t *testing.T) {
	noEmptyPrompt(t)
	s := startServer(t, func(s *testServer) {
		s.interruptDelay = 3200 * time.Millisecond
		s.promptDelay = slowPrompt
	})
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	if err := term.Type("junk", false, term.PersonGen()); err != nil {
		t.Fatal(err)
	}
	if err := term.Keys("ctrl+c", term.PersonGen()); err != nil {
		t.Fatal(err)
	}
	if res := run(t, term, "echo afterc"); res.Output != "afterc" || res.Status != "0" {
		t.Fatalf("run after a ctrl+c answered late: %+v", res)
	}
	if early := s.gotEarly(); early != "" {
		t.Fatalf("typed while the shell was working out its prompt: %q", early)
	}
}

// Where no prompt follows the key, the refusal says that: pressing it
// again is what the model is told for text it never tried to clear, and
// it has just done that.
func TestACtrlCThatBringsNoPromptIsSaidSo(t *testing.T) {
	setWait(t, &interruptWait, 2*promptSettle)
	s := startServer(t, func(s *testServer) { s.noInterrupt = true })
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	if err := term.Type("junk", false, term.PersonGen()); err != nil {
		t.Fatal(err)
	}
	_, err := term.Run(context.Background(), "echo x", time.Second, term.PersonGen())
	if !errors.Is(err, ErrModelLine) || strings.Contains(err.Error(), "No prompt has followed") {
		t.Fatalf("run onto text the model did not clear: %v", err)
	}
	if err := term.Keys("ctrl+c", term.PersonGen()); err != nil {
		t.Fatal(err)
	}
	_, err = term.Run(context.Background(), "echo x", time.Second, term.PersonGen())
	if !errors.Is(err, ErrModelLine) || !strings.Contains(err.Error(), "No prompt has followed the ctrl+c") {
		t.Fatalf("run after a ctrl+c the shell did not take: %v", err)
	}
	if strings.Contains(s.got(), "echo x") {
		t.Fatal("the command was typed onto the line")
	}
}

// The wait for that prompt ends when the terminal does.
func TestTheWaitForCtrlCEndsWithTheTerminal(t *testing.T) {
	s := startServer(t, func(s *testServer) { s.noInterrupt = true })
	m := testManager(t, testHome(t, s, true))
	term := connected(t, m, s)
	if err := term.Type("junk", false, term.PersonGen()); err != nil {
		t.Fatal(err)
	}
	if err := term.Keys("ctrl+c", term.PersonGen()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := term.Run(context.Background(), "echo x", time.Second, term.PersonGen())
		done <- err
	}()
	term.Close("closed")
	select {
	case err := <-done:
		if !errors.Is(err, ErrNotConnected) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(interruptWait / 2):
		t.Fatal("the run waited on a terminal that had ended")
	}
}
