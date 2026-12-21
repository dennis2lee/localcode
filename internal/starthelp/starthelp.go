// Package starthelp says what to do about a start that failed, in words a
// person who did not write the config can act on: what is wrong in one
// line, then the steps to fix it, for the system they are on and for where
// they started localcode (the desktop window or a terminal).
//
// The error itself is kept as it is and shown below the steps. It names
// the file, the line and the setting; this adds what to do next.
package starthelp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"localcode/internal/config"
)

// ExampleURL is the full key reference: every key, with a note on each.
const ExampleURL = "https://github.com/dennis2lee/localcode/blob/main/config.example.json"

// maxSteps is how many of a config's problems become steps. The error
// below the steps lists the rest.
const maxSteps = 5

// Help is what to do about one failed start.
type Help struct {
	// Title is what is wrong, in one line.
	Title string
	// Steps is what to do, in order. An address in a step is a link in
	// the window.
	Steps []string
	// Folder is the folder the window offers to open: the one the config
	// file to write or fix is in. Empty for none.
	Folder string
	// Retry is whether the window offers to start again in the same
	// process. Set by the caller, which alone knows whether that is the
	// same as a new start (see Surface).
	Retry bool
}

// Surface is where a start failed: the system, whether in the desktop
// window or a terminal, and, in the window, whether it can start again
// without being closed.
type Surface struct {
	GOOS   string
	Window bool
	Retry  bool
}

// Error is a failed start with what to do about it. It reads as the error
// it carries, so a log or a terminal shows what it always showed.
type Error struct {
	Err  error
	Help Help
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// Explain is err with its Help for s, or err as it is when there is
// nothing to say beyond it.
func Explain(err error, s Surface) error {
	if err == nil {
		return nil
	}
	if h, ok := For(err, s); ok {
		return &Error{Err: err, Help: h}
	}
	return err
}

// Of is the Help err carries, if any.
func Of(err error) (Help, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e.Help, true
	}
	return Help{}, false
}

// For is what to do about err for s. ok is false when err is not one this
// knows how to help with: the error alone is shown then, as before.
func For(err error, s Surface) (Help, bool) {
	t, ok := config.Explain(err)
	if !ok {
		return Help{}, false
	}
	var h Help
	switch {
	case len(t.Looked) > 0:
		h = noConfig(t.Looked, s)
	case t.Variable != "":
		h = unsetVariable(t, s)
	case len(t.Places) > 0:
		h = mistakes(t, s)
	default:
		return Help{}, false
	}
	h.Retry = s.Window && s.Retry
	return h, true
}

// again is the last step after a file is saved.
func again(s Surface) string {
	switch {
	case s.Window && s.Retry:
		return "Save the file and press Try again."
	case s.Window:
		return "Save the file, then close LocalCode and open it again."
	}
	return "Save the file and run the command again."
}

// thenAgain is the last step after a change that is not a save.
func thenAgain(s Surface) string {
	switch {
	case s.Window && s.Retry:
		return "Then press Try again."
	case s.Window:
		return "Then close LocalCode and open it again."
	}
	return "Then run the command again."
}

func noConfig(looked []string, s Surface) Help {
	file := looked[0]
	h := Help{Folder: filepath.Dir(file)}
	// Windows hides known extensions, and Notepad adds .txt: the file is
	// there, under a name nothing reads.
	for _, p := range looked {
		if fi, err := os.Stat(p + ".txt"); err == nil && fi.Mode().IsRegular() {
			h.Title = "The config file is named " + filepath.Base(p) + ".txt"
			h.Folder = filepath.Dir(p)
			h.Steps = []string{
				fmt.Sprintf("Rename %s.txt to %s.", p, filepath.Base(p)),
				thenAgain(s),
			}
			if s.GOOS == "windows" {
				h.Steps[0] += ` In Explorer, turn on View > Show > File name extensions to see the ".txt".`
			}
			return h
		}
	}
	h.Title = "LocalCode has no config file yet"
	create := fmt.Sprintf("Create the file %s.", file)
	if s.Window {
		create += " Open the folder opens " + h.Folder + ", and makes it if it is not there yet."
	}
	h.Steps = []string{
		create,
		"Copy into it the block for the model you use, from the First run section: " + config.FirstRunURL,
	}
	if s.GOOS == "windows" {
		h.Steps = append(h.Steps, `In Notepad, set "Save as type" to "All files", or it saves the file as config.json.txt.`)
	}
	h.Steps = append(h.Steps, again(s))
	return h
}

func unsetVariable(t config.Trouble, s Surface) Help {
	name, p := t.Variable, t.Places[0]
	h := Help{Title: "The environment variable " + name + " is not set", Folder: filepath.Dir(p.File)}
	where := fmt.Sprintf("%s asks for it as {env:%s}, at line %d of %s.", t.Key, name, p.Line, p.File)
	if p.Line == 0 {
		where = fmt.Sprintf("%s asks for it as {env:%s}, in %s.", t.Key, name, p.File)
	}
	h.Steps = []string{where}
	switch {
	case s.Window && s.GOOS == "windows":
		h.Steps = append(h.Steps,
			fmt.Sprintf(`To set it for your account, run setx %s "value" in a Command Prompt, or search the Start menu for "Edit environment variables for your account". A "set" in a Command Prompt reaches only the programs started from that window.`, name),
			"Then close LocalCode and open it again: it reads the environment only when it starts.")
	case s.Window && s.GOOS == "darwin":
		h.Steps = append(h.Steps,
			fmt.Sprintf(`To set it for apps opened from the Dock or Finder, run launchctl setenv %s "value" in Terminal. It lasts until you log out. An export in ~/.zshrc reaches only programs started from a terminal, such as "open -a LocalCode".`, name),
			"Then close LocalCode and open it again: it reads the environment only when it starts.")
	case s.Window:
		h.Steps = append(h.Steps,
			"Set it in the environment LocalCode is started from, then close LocalCode and open it again: it reads the environment only when it starts.")
	case s.GOOS == "windows":
		h.Steps = append(h.Steps,
			fmt.Sprintf(`To set it in this window, run set %s=value in a Command Prompt, or $env:%s = "value" in PowerShell. setx %s "value" keeps it for windows opened later.`, name, name, name),
			"Then run the command again.")
	default:
		h.Steps = append(h.Steps,
			fmt.Sprintf(`To set it, run export %s="value" in your shell. The same line in your shell's profile (~/.zshrc or ~/.bashrc) keeps it.`, name),
			"Then run the command again.")
	}
	h.Steps = append(h.Steps, fmt.Sprintf("If nothing needs it, write {env:%s:-} in place of {env:%s}: an unset variable is then empty. %s", name, name, again(s)))
	return h
}

func mistakes(t config.Trouble, s Surface) Help {
	n := len(t.Places) + t.More
	first := t.Places[0].File
	h := Help{Folder: filepath.Dir(first)}
	oneFile := true
	for _, p := range t.Places {
		if p.File != first {
			oneFile = false
		}
	}
	name := filepath.Base(first)
	if first == "" {
		name = "The config"
	}
	switch {
	case !oneFile:
		h.Title = fmt.Sprintf("The config files have %d mistakes", n)
	case n == 1:
		h.Title = name + " has a mistake"
	default:
		h.Title = fmt.Sprintf("%s has %d mistakes", name, n)
	}
	for i, p := range t.Places {
		if i == maxSteps {
			// The error lists so many and counts the rest: say how many
			// of these it lists when that is not all of them.
			rest, listed := n-maxSteps, t.Listed-maxSteps
			where, lists := "in the error above", "the error above lists"
			if s.Window {
				where, lists = "in the details below", "the details below list"
			}
			if listed >= rest {
				h.Steps = append(h.Steps, fmt.Sprintf("And %d more, %s.", rest, where))
			} else {
				h.Steps = append(h.Steps, fmt.Sprintf("And %d more: %s %d of them.", rest, lists, listed))
			}
			break
		}
		switch {
		case p.File == "":
			h.Steps = append(h.Steps, p.Msg)
		case p.Line == 0:
			h.Steps = append(h.Steps, fmt.Sprintf("In %s: %s", p.File, p.Msg))
		default:
			h.Steps = append(h.Steps, fmt.Sprintf("Line %d of %s: %s", p.Line, p.File, p.Msg))
		}
	}
	h.Steps = append(h.Steps, "Every key, with a note on each, is in config.example.json: "+ExampleURL, again(s))
	if first == "" {
		h.Folder = ""
	}
	return h
}
