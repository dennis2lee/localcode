package main

import (
	"errors"
	"fmt"
	"io"
	"runtime"

	"localcode/internal/starthelp"
)

// guiSurface is the desktop window on this system, offering Try again
// when retry is true.
func guiSurface(retry bool) starthelp.Surface {
	return starthelp.Surface{GOOS: runtime.GOOS, Window: true, Retry: retry}
}

// configLoadError is buildDaemon's error when the config did not load. It
// reads as the error it carries. Nothing has been started at that point,
// which is what lets the window start again in the same process.
type configLoadError struct{ error }

func (e configLoadError) Unwrap() error { return e.error }

// windowStartError is the error a window start failed with, with what to
// do about it. Try again only for a config that did not load: nothing has
// been started then, so another start in this process is a new start.
func windowStartError(err error) error {
	var unread configLoadError
	return starthelp.Explain(err, guiSurface(errors.As(err, &unread)))
}

// reportFailure is how a command that failed says so: the error, then
// what to do about it when starthelp knows. `localcode run` and the other
// subcommands read the config too.
//
// Not the steps in a successor a handoff started: the process that started
// it quotes the end of its output (successorOutput.note), and steps after
// the error would push the error out of what it quotes.
func reportFailure(w io.Writer, err error, goos string) {
	fmt.Fprintln(w, "error:", err)
	if !servingAsSuccessor {
		printStartHelp(w, err, goos)
	}
}

// servingAsSuccessor is set once this process has taken over a handoff's
// listener (runSuccessor). LOCALCODE_TAKEOVER does not say so: everything
// a successor starts inherits it, a `localcode run` in its bash tool
// among them.
var servingAsSuccessor bool

// printStartHelp writes, after a failed start's "error:" line, what to do
// about it, when starthelp knows: the title, then the steps, numbered.
// Nothing for any other error.
func printStartHelp(w io.Writer, err error, goos string) {
	h, ok := starthelp.For(err, starthelp.Surface{GOOS: goos})
	if !ok {
		return
	}
	fmt.Fprintf(w, "\n%s. To fix it:\n", h.Title)
	for i, s := range h.Steps {
		fmt.Fprintf(w, "  %d. %s\n", i+1, s)
	}
}
