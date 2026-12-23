package sshterm

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// The integration line against the real shells, through a real sshd.
//
// The test server's shell only pretends to be bash. This starts the
// system's sshd as the current user, on a loopback port, with a
// configuration, host key and authorized key of the test's own, and logs
// in to it as that user. The person's ~/.ssh is not read or written: the
// client side has a home of its own, and the server reads only the files
// this test names. Skipped where there is no sshd (it is not installed on
// every machine) and on Windows.

func startRealSSHD(t *testing.T, shell string, zshrc ...string) (addr string, home string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("no sshd to start as a user here")
	}
	sshd := "/usr/sbin/sshd"
	if _, err := os.Stat(sshd); err != nil {
		t.Skip("no sshd")
	}
	if _, err := os.Stat(shell); err != nil {
		t.Skipf("no %s", shell)
	}
	me, err := user.Current()
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	// The remote shell's own files (history, zsh's session files) go in a
	// directory the test does not hold to a clean removal: a shell writes
	// them as it exits, which can be after the test's own cleanup began.
	// Registered before sshd's kill, so removed after it.
	shellDir, err := os.MkdirTemp("", "lc-sshd-shell-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for i := 0; i < 20; i++ {
			if os.RemoveAll(shellDir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	hostKey := newSigner(t)
	clientKey := newSigner(t)
	writeKey(t, filepath.Join(dir, "host_key"), hostKey, nil)
	os.WriteFile(filepath.Join(dir, "authorized_keys"), ssh.MarshalAuthorizedKey(clientKey.PublicKey()), 0o600)
	// The shell for a session, and $SHELL for an exec, are the test's,
	// whatever the user's login shell is.
	wrapper := filepath.Join(dir, "shell.sh")
	os.WriteFile(wrapper, []byte(`#!/bin/sh
export SHELL=`+shell+`
export HISTFILE=`+filepath.Join(shellDir, "history")+`
export ZDOTDIR=`+shellDir+`
if [ -n "$SSH_ORIGINAL_COMMAND" ]; then exec /bin/sh -c "$SSH_ORIGINAL_COMMAND"; fi
exec `+shell+` -i
`), 0o700)
	// A prompt like a person's: PS1 set by the startup file.
	// And any lines the test adds.
	os.WriteFile(filepath.Join(shellDir, ".zshrc"), []byte("PS1='%n@test %~ %# '\n"+strings.Join(append(zshrc, ""), "\n")), 0o600)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr = ln.Addr().String()
	ln.Close()
	_, port, _ := net.SplitHostPort(addr)
	cfg := filepath.Join(dir, "sshd_config")
	os.WriteFile(cfg, []byte(strings.Join([]string{
		"Port " + port,
		"ListenAddress 127.0.0.1",
		"HostKey " + filepath.Join(dir, "host_key"),
		"AuthorizedKeysFile " + filepath.Join(dir, "authorized_keys"),
		"PasswordAuthentication no",
		"KbdInteractiveAuthentication no",
		"UsePAM no",
		"StrictModes no",
		"PidFile " + filepath.Join(dir, "sshd.pid"),
		"ForceCommand " + wrapper,
		"AcceptEnv LANG LC_*",
		"",
	}, "\n")), 0o600)
	cmd := exec.Command(sshd, "-D", "-e", "-f", cfg)
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			c.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Skip("sshd did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	home = t.TempDir()
	os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	writeKey(t, filepath.Join(home, ".ssh", "id_ed25519"), clientKey, nil)
	os.WriteFile(filepath.Join(home, ".ssh", "known_hosts"), []byte(knownName("127.0.0.1", mustPort(port))+" "+string(ssh.MarshalAuthorizedKey(hostKey.PublicKey()))), 0o600)
	_ = me
	return addr, home
}

func mustPort(s string) int {
	p, _ := parsePort(s)
	return p
}

// bashSetpgid is a line the system's bash on macOS (3.2) prints now and
// then when the machine is busy: a child it forked for a command could
// not put itself in its own process group, as job control asks. The
// command runs all the same. Seen once in three runs of the full gate, on
// "(exit 7); echo $?", whose output was this line and then 7. It is the
// shell's own line, not the terminal's, so it is left out of what these
// tests compare.
var bashSetpgid = regexp.MustCompile(`^bash: child setpgid \(\d+ to \d+\): Operation not permitted\r?$`)

// shellRun is run for a real shell: what it answers, without bashSetpgid.
func shellRun(t *testing.T, term *Terminal, cmd string) RunResult {
	t.Helper()
	res := run(t, term, cmd)
	lines := strings.Split(res.Output, "\n")
	kept := make([]string, 0, len(lines))
	for _, l := range lines {
		if !bashSetpgid.MatchString(l) {
			kept = append(kept, l)
		}
	}
	if len(kept) != len(lines) {
		t.Logf("%q: left out bash's process group line from %q", cmd, res.Output)
		res.Output = strings.Join(kept, "\n")
	}
	return res
}

func TestRealShells(t *testing.T) {
	// The system's bash (3.2 on macOS, with no PS0), zsh, and a newer bash
	// where there is one (PS0, and PROMPT_COMMAND that can be an array).
	shells := []string{"/bin/bash", "/bin/zsh"}
	for _, extra := range []string{"/opt/homebrew/bin/bash", "/usr/local/bin/bash"} {
		if _, err := os.Stat(extra); err == nil {
			shells = append(shells, extra)
		}
	}
	for _, shell := range shells {
		t.Run(strings.ReplaceAll(strings.TrimPrefix(shell, "/"), "/", "_"), func(t *testing.T) {
			addr, home := startRealSSHD(t, shell)
			me, _ := user.Current()
			m := testManager(t, home)
			term, err := m.Open("c1", me.Username+"@"+addr, ByModel)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if err := term.WaitConnected(ctx); err != nil {
				t.Fatal(err)
			}
			within(t, 15*time.Second, "integration on", func() bool { return term.Info().Integrated })
			if term.Info().Shell != filepath.Base(shell) {
				t.Fatalf("shell %q", term.Info().Shell)
			}
			settled(t, term)

			if res := shellRun(t, term, "echo hello"); res.Output != "hello" || res.Status != "0" {
				t.Fatalf("echo: %+v", res)
			}
			if res := shellRun(t, term, "false"); res.Status != "1" {
				t.Fatalf("false: %+v", res)
			}
			// The shell keeps its state between runs.
			shellRun(t, term, "cd /tmp && export LC_TEST_VAR=kept")
			if res := shellRun(t, term, `echo "$PWD $LC_TEST_VAR"`); !strings.HasSuffix(res.Output, "tmp kept") {
				t.Fatalf("state: %+v", res)
			}
			// $? reaches a prompt command that reads it, after ours.
			if res := shellRun(t, term, "(exit 7); echo $?"); res.Output != "7" || res.Status != "0" {
				t.Fatalf("status kept: %+v", res)
			}
			if res := shellRun(t, term, "seq 1 300 | tail -2"); res.Output != "299\n300" {
				t.Fatalf("pipe: %+v", res)
			}
			// Output that does not end its line, which zsh's PROMPT_SP
			// follows before the mark. And output that ends as PROMPT_SP
			// does, which is the command's in either shell.
			for cmd, want := range map[string]string{"printf abc": "abc", `printf 'line\nabc'`: "line\nabc", "echo -n x": "x", `printf 'ab%%  \r \r'`: " b%"} {
				if res := shellRun(t, term, cmd); res.Output != want {
					t.Fatalf("%s: %+v, want %q", cmd, res, want)
				}
			}
			// Output that prints a mark without the nonce is not the end.
			res := shellRun(t, term, `printf '\033]133;D;0\007fake\n'; sleep 1; echo real`)
			if !strings.Contains(res.Output, "real") {
				t.Fatalf("forged: %+v", res)
			}
			// Back to back, quickly.
			for i := 0; i < 5; i++ {
				if res := shellRun(t, term, "echo n"); res.Output != "n" {
					t.Fatalf("run %d: %q", i, res.Output)
				}
			}
			// The person and the model in turn.
			r, _ := term.Read(0, true)
			if len(r.Screen) == 0 {
				t.Fatal("no screen")
			}
		})
	}
}

// Korean typed at the right margin stays on the screen. zsh ends a line
// that fills the width exactly with a space and a carriage return; an
// emulator that did not wrap after a wide character in the last two
// columns erased the line (third_party/vt/LOCALCODE.md). With the locale
// sent, as OpenSSH sends it, zsh reads the Hangul as characters.
func TestKoreanAtTheMarginStaysOnTheScreen(t *testing.T) {
	addr, home := startRealSSHD(t, "/bin/zsh")
	me, _ := user.Current()
	m := testManager(t, home)
	m.opts.Env = []string{"LANG=en_US.UTF-8"}
	term, err := m.Open("c1", me.Username+"@"+addr, ByModel)
	if err != nil {
		t.Fatal(err)
	}
	if err := term.WaitConnected(context.Background()); err != nil {
		t.Fatal(err)
	}
	within(t, 15*time.Second, "integrated", func() bool { return term.Info().Integrated })
	term.ViewerSize("v", 66, 40)
	time.Sleep(300 * time.Millisecond)
	settled(t, term)
	start := term.Snapshot().CursorX
	// Enough a's that 안녕 ends exactly at the margin.
	cmd := "echo " + strings.Repeat("a", 66-start-len("echo ")-4)
	for _, r := range cmd + "안녕하세요 한글" {
		term.PersonInput(nil, string(r), "")
	}
	time.Sleep(300 * time.Millisecond)
	term.PersonInput(&PersonKey{Key: "Enter"}, "", "")
	within(t, 5*time.Second, "the command done", func() bool { return !term.Info().Running })
	screen := readAll(term)
	if !strings.Contains(screen, cmd+"안녕\n하세요 한글") {
		t.Fatalf("the command line was not kept:\n%s", screen)
	}
	if !strings.Contains(screen, strings.TrimPrefix(cmd, "echo ")+"안녕하세요 한글") {
		t.Fatalf("no output:\n%s", screen)
	}
}

// zsh prints PROMPT_SP before the mark that ends a command, and a run's
// output is read without it, from the E mark the integration puts at the
// front of PROMPT_EOL_MARK (renderText), whatever the mark is: set in the
// startup file before the integration, set by a command after it, wide,
// counted by zsh in bytes (no locale here) or in columns, or none.
func TestARealZshRunGetsWhatTheCommandPrinted(t *testing.T) {
	open := func(t *testing.T, shell string, zshrc ...string) *Terminal {
		addr, home := startRealSSHD(t, shell, zshrc...)
		me, _ := user.Current()
		m := testManager(t, home)
		term, err := m.Open("c1", me.Username+"@"+addr, ByModel)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := term.WaitConnected(ctx); err != nil {
			t.Fatal(err)
		}
		within(t, 15*time.Second, "integration on", func() bool { return term.Info().Integrated })
		settled(t, term)
		return term
	}
	run := func(t *testing.T, term *Terminal, cmd, want string) {
		t.Helper()
		if res := shellRun(t, term, cmd); res.Output != want {
			t.Errorf("%s: %q, want %q", cmd, res.Output, want)
		}
	}
	t.Run("marks", func(t *testing.T) {
		term := open(t, "/bin/zsh", "export PROMPT_EOL_MARK='%# '")
		run(t, term, "printf abc", "abc")
		// The screen shows what zsh drew, its own mark after the output,
		// and nothing of the E mark.
		screen := readAll(term)
		after := screen[strings.LastIndex(screen, "printf abc\n")+len("printf abc\n"):]
		if !strings.HasPrefix(after, "abc%") || strings.Contains(after, "133") {
			t.Errorf("the screen:\n%s", screen)
		}
		// The variable printed, also from the environment, whole and cut
		// at every length: nothing of the command's output is left out.
		for cmd, lines := range map[string]int{
			"echo mark $PROMPT_EOL_MARK; echo next":                                       2,
			"printenv PROMPT_EOL_MARK; echo next":                                         2,
			"for n in {1..36}; do printenv PROMPT_EOL_MARK | cut -c1-$n; done; echo next": 37,
		} {
			if res := shellRun(t, term, cmd); strings.Count(res.Output, "\n") != lines-1 || !strings.HasSuffix(res.Output, "\nnext") {
				t.Errorf("%s: %q", cmd, res.Output)
			}
		}
		for _, mark := range []string{
			`'%K{red} '`, `'%S%#%s   '`, `''`, `'한'`, `'%F{8}⏎%f'`,
			`$'\u26a0\ufe0f'`, `$'e\u0301'`, `'%{XY%}%#'`,
		} {
			shellRun(t, term, "PROMPT_EOL_MARK="+mark)
			run(t, term, "printf abcdef", "abcdef")
		}
		shellRun(t, term, "LANG=en_US.UTF-8; PROMPT_EOL_MARK='한'")
		run(t, term, "printf abc", "abc")
		shellRun(t, term, "unset LANG PROMPT_EOL_MARK")
		run(t, term, "printf abc", "abc")
		run(t, term, "echo -n x", "x")
		run(t, term, `printf 'line\nabc'`, "line\nabc")
		// The mark is put back before each prompt, not added again: 32
		// characters (the nonce is 12) and zsh's default, 10.
		run(t, term, `print -r -- ${#PROMPT_EOL_MARK}`, "42")
		run(t, term, `print -r -- ${#PROMPT_EOL_MARK}`, "42")
		// The line typed again in the same shell adds nothing twice.
		shellRun(t, term, integrationLine(term.marks.nonce))
		run(t, term, `print -r -- ${#PROMPT_EOL_MARK} ${#${(M)preexec_functions:#__lc_[ce]}}`, "42 2")
		// A theme's precmd hook that sets PROMPT_EOL_MARK runs after the
		// integration's hooks: the mark is put back as the next command
		// starts.
		shellRun(t, term, `__theme(){ PROMPT_EOL_MARK='%#'; }; autoload -Uz add-zsh-hook; add-zsh-hook precmd __theme`)
		run(t, term, "printf abc", "abc")
		run(t, term, "printf abc", "abc")
		shellRun(t, term, "add-zsh-hook -d precmd __theme")
		// A precmd function's line, printed after PROMPT_SP, is on a line
		// of its own, after a last line that ends in a return too.
		shellRun(t, term, "precmd(){ print -r -- notice; }")
		run(t, term, `printf 'abcdefgh\r'`, "abcdefgh\nnotice")
		shellRun(t, term, "unfunction precmd")
		// Under XTRACE, the function's trace is not in the output.
		shellRun(t, term, "setopt xtrace")
		if res := shellRun(t, term, "printf abc"); strings.Contains(res.Output, "__lc_e") || !strings.Contains(res.Output, "abc") {
			t.Errorf("xtrace: %q", res.Output)
		}
		shellRun(t, term, "unsetopt xtrace")
		// The person's options are not the function's: with
		// WARN_CREATE_GLOBAL, setting PROMPT_EOL_MARK when it is unset
		// would print a warning before the prompt.
		shellRun(t, term, "setopt warncreateglobal; unset PROMPT_EOL_MARK")
		run(t, term, "printf abc", "abc")
		if screen := readAll(term); strings.Contains(screen, "globally") {
			t.Errorf("the screen:\n%s", screen)
		}
		shellRun(t, term, "setopt nowarncreateglobal")
		// A prompt command after ours sees the command's status.
		shellRun(t, term, `__t(){ __ts=$?; }; precmd_functions+=(__t)`)
		shellRun(t, term, "(exit 7)")
		run(t, term, `print -r -- $__ts`, "7")
		// With PROMPT_SP off, output that ends as PROMPT_SP does is the
		// command's.
		shellRun(t, term, "setopt nopromptsp")
		run(t, term, `printf 'ab%%  \r \r'`, " b%")
		run(t, term, `printf 'working on it  \r    \r'`, "    ing on it")
		run(t, term, "echo done", "done")
		// A read-only PROMPT_EOL_MARK is left alone, with no error at
		// each prompt.
		shellRun(t, term, "setopt promptsp; readonly PROMPT_EOL_MARK")
		run(t, term, "echo hi", "hi")
		if screen := readAll(term); strings.Contains(screen, "read-only") {
			t.Errorf("the screen:\n%s", screen)
		}
	})
	// A login shell named bash that starts zsh: the line is in zsh.
	t.Run("a bash login that starts zsh", func(t *testing.T) {
		// startRealSSHD skips for a missing shell, and the shell here is
		// the script: the zsh it starts is checked here.
		if _, err := os.Stat("/bin/zsh"); err != nil {
			t.Skip("no /bin/zsh")
		}
		sh := filepath.Join(t.TempDir(), "bash")
		os.WriteFile(sh, []byte("#!/bin/sh\nexec /bin/zsh \"$@\"\n"), 0o700)
		term := open(t, sh)
		if term.Info().Shell != "bash" {
			t.Fatalf("shell %q", term.Info().Shell)
		}
		run(t, term, "printf abc", "abc")
	})
}

// What the person types while a command runs, against the real shells:
// what the command does not read, the shell draws after its next prompt,
// and a run is not typed onto it. Measured before the terminal looked: the
// run after "echo typed" ran "echo typedecho hi".
func TestRealShellsKeepWhatWasTypedWhileACommandRan(t *testing.T) {
	setWait(t, &personYield, 300*time.Millisecond)
	for _, shell := range []string{"/bin/bash", "/bin/zsh"} {
		for _, c := range []struct {
			name, cmd, ready, typed string
			left                    bool // something of it is left for the shell
		}{
			{"a command that reads nothing", "sleep 2", "", "echo typed", true},
			{"q to a pager", "seq 1 200 | LESS=FRX less", ":", "q", false},
			{"q to a pager, and more", "seq 1 200 | LESS=FRX less", ":", "qecho typed", true},
		} {
			t.Run(filepath.Base(shell)+"/"+c.name, func(t *testing.T) {
				addr, home := startRealSSHD(t, shell)
				me, _ := user.Current()
				m := testManager(t, home)
				term, err := m.Open("c1", me.Username+"@"+addr, ByModel)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				if err := term.WaitConnected(ctx); err != nil {
					t.Fatal(err)
				}
				within(t, 15*time.Second, "integration on", func() bool { return term.Info().Integrated })
				settled(t, term)
				prompt := strings.TrimRight(lastRows(readScreen(term), 1)[0], " ")
				res, err := term.Run(ctx, c.cmd, 300*time.Millisecond, term.PersonGen())
				if err != nil || !res.TimedOut {
					t.Fatalf("%s: %+v %v", c.cmd, res, err)
				}
				if c.ready != "" {
					typedLine(t, term, c.ready)
				}
				term.PersonInput(nil, c.typed, "")
				if !term.WaitPrompt(ctx, 15*time.Second) {
					t.Fatalf("no prompt after %s; screen:\n%s", c.cmd, strings.Join(readScreen(term), "\n"))
				}
				if !c.left {
					if res := runWhenFree(t, term, "echo hi"); res.Output != "hi" {
						t.Fatalf("run after keys the command read: %+v", res)
					}
					return
				}
				shown := strings.TrimPrefix(c.typed, "q")
				typedLine(t, term, shown)
				time.Sleep(2 * personYield)
				if _, err := term.Run(ctx, "echo hi", 5*time.Second, term.PersonGen()); !errors.Is(err, ErrLineNotEmpty) {
					t.Fatalf("run onto %q typed while the command ran: %v; screen:\n%s", shown, err, strings.Join(readScreen(term), "\n"))
				}
				for range shown {
					term.PersonInput(&PersonKey{Key: "Backspace"}, "", "")
				}
				typedLine(t, term, prompt)
				if res := runWhenFree(t, term, "echo hi"); res.Output != "hi" {
					t.Fatalf("run once the person erased it: %+v", res)
				}
			})
		}
	}
}

// zsh's Ctrl+O runs the line and brings the next line of its history
// back at the prompt after it, past a Ctrl+C to the command too. Nobody
// typed that line, and a run is not typed onto it, whoever pressed the
// Ctrl+C. Measured before the terminal kept it: a signal to the command
// dropped the hold Ctrl+O left.
func TestRealZshKeepsTheLineCtrlOBringsBackPastACtrlC(t *testing.T) {
	setWait(t, &personYield, 300*time.Millisecond)
	for _, who := range []string{"person", "model"} {
		t.Run(who, func(t *testing.T) {
			addr, home := startRealSSHD(t, "/bin/zsh")
			me, _ := user.Current()
			m := testManager(t, home)
			term, err := m.Open("c1", me.Username+"@"+addr, ByModel)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			if err := term.WaitConnected(ctx); err != nil {
				t.Fatal(err)
			}
			within(t, 15*time.Second, "integration on", func() bool { return term.Info().Integrated })
			settled(t, term)
			prompt := strings.TrimRight(lastRows(readScreen(term), 1)[0], " ")
			// History: a long command, and the line after it.
			for _, line := range []string{"sleep 30", "echo next"} {
				term.PersonInput(nil, line, "")
				typedLine(t, term, line)
				term.PersonInput(&PersonKey{Key: "Enter"}, "", "")
				prompted := false
				if line == "sleep 30" {
					// Interrupted once it has run a moment, and again while
					// no prompt comes. A Ctrl+C 300 ms after the Enter once
					// left sleep running its 30 seconds (macOS CI, under
					// the gate's load), and one sent as the shell reports
					// the command started can take the line out of zsh's
					// history (measured here).
					within(t, 15*time.Second, "sleep running", func() bool { return term.Info().Running })
					time.Sleep(2 * personYield)
					for try := 0; try < 5 && !prompted; try++ {
						term.PersonInput(&PersonKey{Key: "c", Ctrl: true}, "", "")
						prompted = term.WaitPrompt(ctx, 3*time.Second)
					}
				} else {
					prompted = term.WaitPrompt(ctx, 15*time.Second)
				}
				if !prompted {
					t.Fatalf("no prompt after %s; screen:\n%s", line, strings.Join(readScreen(term), "\n"))
				}
			}
			term.PersonInput(&PersonKey{Key: "ArrowUp"}, "", "")
			term.PersonInput(&PersonKey{Key: "ArrowUp"}, "", "")
			typedLine(t, term, "sleep 30")
			term.PersonInput(&PersonKey{Key: "o", Ctrl: true}, "", "")
			within(t, 5*time.Second, "sleep running", func() bool { return term.Info().Running })
			time.Sleep(2 * personYield)
			if who == "person" {
				term.PersonInput(&PersonKey{Key: "c", Ctrl: true}, "", "")
			} else if err := term.Keys("ctrl+c", term.PersonGen()); err != nil {
				t.Fatal(err)
			}
			// The line is theirs, so no prompt is recorded to wait for.
			within(t, 15*time.Second, "sleep ended", func() bool { return !term.Info().Running })
			typedLine(t, term, "echo next")
			time.Sleep(2 * personYield)
			if _, err := term.Run(ctx, "echo hi", 5*time.Second, term.PersonGen()); !errors.Is(err, ErrLineNotEmpty) {
				t.Fatalf("run onto the line Ctrl+O brought back: %v; screen:\n%s", err, strings.Join(readScreen(term), "\n"))
			}
			// Theirs until their Enter or Ctrl+C, as after Ctrl+O at any
			// prompt.
			term.PersonInput(&PersonKey{Key: "c", Ctrl: true}, "", "")
			typedLine(t, term, prompt)
			if res := runWhenFree(t, term, "echo hi"); res.Output != "hi" {
				t.Fatalf("run once the person dropped it: %+v", res)
			}
		})
	}
}

// readScreen is the terminal's screen, without the empty rows at its end.
func readScreen(term *Terminal) []string {
	r, _ := term.Read(0, true)
	return lastRows(r.Screen, len(r.Screen))
}

// lastRows is the last n rows that are not empty at the end of rows.
func lastRows(rows []string, n int) []string {
	for len(rows) > 0 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	if len(rows) > n {
		rows = rows[len(rows)-n:]
	}
	return rows
}

// The directory, through real shells: reported as the shell moves, and
// gone back to by a restored terminal, for a name with Hangul (whose
// UTF-8 holds the byte 0x9C), a space and a quote.
func TestRealShellsReportAndRestoreTheDirectory(t *testing.T) {
	shells := []string{"/bin/bash", "/bin/zsh"}
	for _, extra := range []string{"/opt/homebrew/bin/bash", "/usr/local/bin/bash"} {
		if _, err := os.Stat(extra); err == nil {
			shells = append(shells, extra)
		}
	}
	for _, shell := range shells {
		t.Run(strings.ReplaceAll(strings.TrimPrefix(shell, "/"), "/", "_"), func(t *testing.T) {
			addr, home := startRealSSHD(t, shell)
			me, _ := user.Current()
			// Resolved, so the shell's $PWD and the name compared are the
			// same string where the temporary directory is under a link
			// (/var and /private/var on macOS).
			base, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(base, "개발 it's")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			m := testManager(t, home)
			term, err := m.Open("c1", me.Username+"@"+addr, ByModel)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if err := term.WaitConnected(ctx); err != nil {
				t.Fatal(err)
			}
			within(t, 15*time.Second, "integration on", func() bool { return term.Info().Integrated })
			settled(t, term)
			// Typed as the restore types it, ASCII only: the server does
			// not take the locale this test was started in, and readline
			// in the C locale reads Hangul as meta keys.
			shellRun(t, term, "cd -- "+shellQuote(dir))
			if term.Dir() != dir {
				t.Fatalf("reported %q, want %q", term.Dir(), dir)
			}

			restored, err := m.Restore("c2", SavedConv{Terminals: []Saved{{ID: "t1", Spec: me.Username + "@" + addr, Opener: ByPerson, Dir: dir}}})
			if err != nil {
				t.Fatal(err)
			}
			if err := restored[0].WaitConnected(ctx); err != nil {
				t.Fatal(err)
			}
			within(t, 15*time.Second, "the restore decided", func() bool {
				r := restored[0].Info().RestoreResult
				return r != "" && r != RestoreUnconfirmed
			})
			if info := restored[0].Info(); info.RestoreResult != RestoreReturned {
				t.Fatalf("restore %+v", info)
			}
			settled(t, restored[0])
			if res := shellRun(t, restored[0], "pwd"); res.Output != dir {
				t.Fatalf("pwd %q, want %q", res.Output, dir)
			}
		})
	}
}
