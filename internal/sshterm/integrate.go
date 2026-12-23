package sshterm

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
)

// Shell integration: knowing when a command ends.
//
// localcode types one line into the shell, once, after the first prompt.
// It has bash and zsh print an invisible mark (OSC 133;D;status, the
// FinalTerm "command finished" mark) before every prompt. The line is
// shown on the screen as anything typed is. It starts with a space, which
// keeps it out of the history where HISTCONTROL or HIST_IGNORE_SPACE ask
// for that.
//
// One line for both shells, deciding by itself which it is in: a login
// shell of bash whose startup file starts zsh is zsh by the time the line
// arrives. It is typed only after a quiet first prompt that looks like a
// shell prompt, and only when the login shell (read on a separate
// channel) is bash or zsh, or, when the server will not say, only after
// a "$" or "#" prompt. Any other shell (fish, csh, a Windows shell) would
// print an error for it, and gets no integration.
//
// What it does, in the shell:
//   - __lc_p, first in PROMPT_COMMAND (bash) or precmd_functions (zsh),
//     prints the D mark with the last command's status, and returns that
//     status, so a prompt command after it still sees it.
//   - __lc_c prints the C mark as a command starts: from PS0 in bash 4.4
//     and later, from preexec_functions in zsh. Without it (bash 3.2), the
//     output of a command is what follows the first line break.
//   - Every mark carries the terminal's nonce, so output that merely
//     contains a mark is not taken for one.
//   - It adds itself once, survives set -u and zsh's NO_UNSET.
//   - It turns history expansion off ("set +H", zsh's "nobanghist"), so
//     "!" and "^" cannot turn the line run approved into another one.
//   - __lc_w reports the working directory, from __lc_p before the D
//     mark, whenever $PWD differs from the last one reported: a W mark,
//     "OSC 133;W;hex;lc=N", with $PWD's bytes in hex. Hex because the
//     emulator ends an OSC at byte 0x9C, which is in the UTF-8 of many
//     Hangul syllables, so a name sent as it is would spill onto the
//     screen. Pure shell, byte by byte (bash under LC_ALL=C, zsh with
//     multibyte off, both only inside the function), so no process
//     starts at a prompt. Over 1024 bytes is reported empty: not known.
//     A restart's reconnect goes back to the last one (restore.go).
//   - In zsh, __lc_e puts an E mark, "OSC 133;E;lc=N" inside %{ %} so it
//     has no width, at the front of PROMPT_EOL_MARK (zsh's default when it
//     is unset): PROMPT_SP starts there, and a run's output is read
//     without it (renderText). It runs from preexec_functions, before
//     __lc_c (so under XTRACE its trace comes before the C mark, not in
//     the output), as each command starts: after every precmd function
//     has run (a theme's hook that sets PROMPT_EOL_MARK included), before
//     the PROMPT_SP that follows the command. A command that sets
//     PROMPT_EOL_MARK itself, and every command when a function of the
//     person's in preexec_functions sets it (it runs after __lc_e; a
//     function named preexec runs before), are followed by a PROMPT_SP
//     without it. An E
//     mark already at the front, of this line or an earlier one, is
//     replaced, not added to. The variable holds the mark cut in two by
//     "%}%{" between its ESC and its "]", which zsh's prompt expansion
//     takes out, so a command prints the mark only by expanding the
//     variable as a prompt or by taking that "%}%{" out: one that prints
//     the variable, whole or cut short (echo, or env when it is exported),
//     prints ESC % }, which is no mark and opens no OSC.
//     emulate -L keeps the person's options that change what it does
//     (WARN_CREATE_GLOBAL, KSH_ARRAYS) out of it. A read-only
//     PROMPT_EOL_MARK is left as it is, without the mark.

// promptSPMark is the E mark's payload, less the nonce.
const promptSPMark = "133;E;lc="

// integrationLine is the line for nonce.
func integrationLine(nonce string) string {
	return ` __lc_n=` + nonce + `; __lc_p(){ local s=$?; [ "$PWD" = "${__lc_d-}" ] || { __lc_d=$PWD; __lc_w; }; printf '\033]133;D;%s;lc=%s\007' "$s" "$__lc_n"; return $s; }; __lc_c(){ printf '\033]133;C;lc=%s\007' "$__lc_n"; }; if [ -n "${ZSH_VERSION-}" ]; then __lc_w(){ emulate -L zsh; setopt nomultibyte; local d=$PWD h= c x=0123456789abcdef; local -i i n; (( ${#d} <= 1024 )) || d=; for (( i=1; i<=${#d}; i++ )); do c=${d[i]}; (( n = #c )); h+=${x[n/16+1]}${x[n%16+1]}; done; printf '\033]133;W;%s;lc=%s\007' "$h" "$__lc_n"; }; __lc_e(){ emulate -L zsh; [[ ${(t)PROMPT_EOL_MARK} != *readonly* ]] || return 0; local m=${PROMPT_EOL_MARK-%B%S%#%s%b}; PROMPT_EOL_MARK=$'%{\e%}%{]133;E;lc='$__lc_n$'\a%}'${m#$'%{\e%}%{]133;E;'*$'\a%}'}; }; setopt nobanghist; typeset -ga precmd_functions preexec_functions; precmd_functions=(__lc_p ${precmd_functions:#__lc_p}); preexec_functions=(__lc_e __lc_c ${preexec_functions:#__lc_[ce]}); else __lc_w(){ local LC_ALL=C d=$PWD h= c i; [ ${#d} -le 1024 ] || d=; for ((i=0;i<${#d};i++)); do printf -v c %d "'${d:i:1}"; printf -v c %02x $(( c & 255 )); h+=$c; done; printf '\033]133;W;%s;lc=%s\007' "$h" "$__lc_n"; }; set +H; case ";${PROMPT_COMMAND-};" in *";__lc_p;"*) ;; *) PROMPT_COMMAND="__lc_p${PROMPT_COMMAND:+;$PROMPT_COMMAND}";; esac; PS0="$(__lc_c)${PS0-}"; fi`
}

// cdLine is what the integration line ends with in a terminal a restart
// reconnected: back to the directory the shell was in. builtin, so a cd
// of the person's (a function, an alias) is not what runs; the path is
// absolute, so CDPATH is not consulted. Typed as ASCII only: a name that
// is not printable ASCII goes as $'\xHH' for every byte, which bash and
// zsh both read, so neither the locale nor readline's meta handling can
// change what arrives.
func cdLine(dir string) string {
	return "; builtin cd -- " + shellQuote(dir)
}

func shellQuote(s string) string {
	plain := true
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			plain = false
			break
		}
	}
	if plain {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	var b strings.Builder
	b.WriteString("$'")
	for i := 0; i < len(s); i++ {
		fmt.Fprintf(&b, `\x%02x`, s[i])
	}
	b.WriteString("'")
	return b.String()
}

var shellPath = regexp.MustCompile(`^/[^\s]*$`)

// integrate waits for the first prompt, then types the integration line
// when the login shell is one it works in.
func (t *Terminal) integrate() {
	// The first prompt: output, then quiet for a moment.
	start := time.Now()
	for time.Since(start) < 5*time.Second {
		t.mu.Lock()
		state, seen, quiet, already := t.state, !t.lastOutput.IsZero(), time.Since(t.lastOutput), t.integrated
		t.mu.Unlock()
		if state != StateConnected || already {
			return
		}
		if seen && quiet > 300*time.Millisecond {
			break
		}
		select {
		case <-t.ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	name := t.loginShell()
	t.mu.Lock()
	t.shell = name
	line := strings.TrimRight(t.cursorLine(), " ")
	typeIt := false
	switch {
	case name == "bash" || name == "zsh":
		typeIt = looksLikePrompt(line)
	case name == "":
		typeIt = strings.HasSuffix(line, "$") || strings.HasSuffix(line, "#")
	}
	if askingSecret.MatchString(line+" ") || strings.HasSuffix(line, "?") || strings.HasSuffix(line, ":") {
		// A question on the first screen (an expired password, a menu):
		// the line would be its answer.
		typeIt = false
	}
	if !typeIt || t.state != StateConnected || t.integrated || t.personTyped || !t.lastPerson.IsZero() {
		// Not a shell this line is for, or the person got there first:
		// their line is not ours to type into, and neither is a cd.
		if t.restoreDir != "" {
			t.restoreResult = RestoreNotTried
		}
		t.notify()
		t.mu.Unlock()
		return
	}
	t.running = true
	t.runStarted = time.Now()
	t.integrating = true
	typed := integrationLine(t.marks.nonce)
	if t.restoreDir != "" {
		typed += cdLine(t.restoreDir)
		t.restoreTyped = true
	}
	t.emu.SendText(typed + "\r")
	t.notify()
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		t.integrating = false
		t.notify()
		t.mu.Unlock()
	}()
	// The first mark turns integration on (see output). Without one the
	// state goes back to "not known".
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		t.mu.Lock()
		on := t.integrated
		t.mu.Unlock()
		if on {
			return
		}
		select {
		case <-t.ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.mu.Lock()
	if !t.integrated {
		t.running = false
		if t.restoreTyped && t.restoreResult == "" {
			t.restoreResult = RestoreUnconfirmed
		}
		t.notify()
	}
	t.mu.Unlock()
}

// loginShell asks the server for the login shell's name, on a channel of
// its own, and returns "" when it cannot tell.
func (t *Terminal) loginShell() string {
	t.mu.Lock()
	client := t.client
	t.mu.Unlock()
	if client == nil {
		return ""
	}
	sess, err := client.NewSession()
	if err != nil {
		return ""
	}
	defer sess.Close()
	type result struct {
		out []byte
		err error
	}
	ch := make(chan result, 1)
	go func() {
		out, err := sess.Output(`printf '%s' "$SHELL"`)
		ch <- result{out, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return ""
		}
		s := strings.TrimSpace(string(r.out))
		if !shellPath.MatchString(s) {
			return ""
		}
		return path.Base(s)
	case <-time.After(5 * time.Second):
		return ""
	case <-t.ctx.Done():
		return ""
	}
}
