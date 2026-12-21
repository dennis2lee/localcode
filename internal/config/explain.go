package config

import (
	"errors"
	"fmt"
	"strings"
)

// noConfigError is Load finding no config file at all: the first thing a
// new install says.
type noConfigError struct {
	// looked is every file looked for, the first the one to write.
	looked []string
}

func (e *noConfigError) Error() string {
	return fmt.Sprintf("no config found at any of: %s. "+
		"Write %s with one provider, one profile and \"default_profile\": "+
		"the README's First run section has one for each kind of model (%s). "+
		"A file written for opencode or Claude Code is read only when a config.json lists it under \"include\"",
		strings.Join(e.looked, ", "), e.looked[0], FirstRunURL)
}

// Trouble is a config that did not load, in the parts a person fixing it
// acts on. One of Looked, Variable or Places says what it is.
type Trouble struct {
	// Looked is, when there was no config file, every file looked for.
	// The first is the one to write.
	Looked []string
	// Variable is, when an {env:NAME} had nothing to read, NAME, and Key
	// the setting that asks for it. Places[0] is where.
	Variable, Key string
	// Places is every problem that has a place, in file order, and More
	// how many past those were counted and not kept.
	Places []Place
	More   int
	// Listed is how many of Places the error's own text lists.
	Listed int
}

// Place is one problem and where it is. Line and Col are 0 when the place
// is a file and not a line in it. Msg names no value: see diagnose.go.
type Place struct {
	File      string
	Line, Col int
	Msg       string
}

// Explain is err, from Load or WindowListenIn, as a Trouble. ok is false
// for an error that is not about the config's contents, such as a file
// that cannot be read.
func Explain(err error) (t Trouble, ok bool) {
	var nc *noConfigError
	if errors.As(err, &nc) {
		return Trouble{Looked: nc.looked}, true
	}
	var ce *configError
	if !errors.As(err, &ce) || len(ce.problems) == 0 {
		return Trouble{}, false
	}
	t.More = ce.more
	t.Listed = ce.listed()
	for _, p := range ce.problems {
		t.Places = append(t.Places, Place{File: p.file, Line: p.line, Col: p.col, Msg: p.msg})
	}
	if p := ce.problems[0]; len(ce.problems) == 1 && p.envVar != "" {
		t.Variable, t.Key = p.envVar, p.key
	}
	return t, true
}
