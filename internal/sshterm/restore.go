package sshterm

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// What a restart needs to bring a conversation's terminals back: where
// each one connects, who opened it, what a permission question approved
// for it, and the directory its shell last reported. The daemon keeps it
// on disk (internal/daemon's sshrestore.go); this file reads it off the
// terminals and opens them again from it.
//
// A restored terminal is a new connection and a new shell. Nothing that
// ran in the old one comes back: not its processes, its environment, or a
// shell nested in it (sudo -i, ssh). Only the directory does, typed as a
// cd at the end of the integration line, so only where that line is typed
// (bash or zsh, at a quiet prompt, with nobody typing first).

// Saved is one terminal as a restart restores it.
type Saved struct {
	ID     string `json:"id"`
	Spec   string `json:"spec"`
	Opener Opener `json:"opener"`
	// Approved is the subject a permission question approved, for a
	// terminal the model opened. The reconnect is checked against it as
	// the first connection was (Options.CheckTarget): a deny rule, or a
	// ~/.ssh/config that now resolves elsewhere, refuses it.
	Approved string `json:"approved,omitempty"`
	// Dir is the directory to go back to, "" for none.
	Dir string `json:"dir,omitempty"`
}

// SavedConv is one conversation's terminals, in the order they were
// opened, and the one the model used last.
type SavedConv struct {
	Last      string  `json:"last,omitempty"`
	Terminals []Saved `json:"terminals"`
}

// Restorable is every conversation's live terminals (connecting or
// connected) as a restart would restore them. A conversation with none is
// left out. It takes no terminal's lock.
func (m *Manager) Restorable() map[string]SavedConv {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]SavedConv{}
	if m.opts.Local != nil {
		return out
	}
	for id, c := range m.convs {
		var sc SavedConv
		for _, t := range c.terms {
			// A task's terminal is not restored: no task outlives a
			// restart to work in it.
			if t.ended() || t.Owner != "" {
				continue
			}
			sc.Terminals = append(sc.Terminals, t.saved())
			if t == c.lastUsed[""] {
				sc.Last = t.ID
			}
		}
		if len(sc.Terminals) > 0 {
			out[id] = sc
		}
	}
	return out
}

// saved is the terminal as Restorable records it. A restored terminal
// whose shell has reported no directory yet keeps the one it is going
// back to, so a second restart before then does not lose it.
func (t *Terminal) saved() Saved {
	s := Saved{ID: t.ID, Spec: t.Spec, Opener: t.Opener, Approved: t.approved}
	if d := t.dir.Load(); d != nil {
		s.Dir = *d
	} else {
		s.Dir = t.restoreDir
	}
	return s
}

// Restore opens sc's terminals again in conversation conv, each under its
// old id where that is free, and returns them. A terminal that cannot be
// restored is left out and named in the error: an unreadable record, a
// model's terminal with no approval on record, or one over the limits.
func (m *Manager) Restore(conv string, sc SavedConv) ([]*Terminal, error) {
	if m.opts.Local != nil {
		return nil, errors.New("only SSH terminals are restored")
	}
	_, many := m.what()
	var refused []string
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, errors.New("SSH is off")
	}
	c := m.conv(conv)
	taken := map[string]bool{}
	for _, t := range c.terms {
		taken[t.ID] = true
		if n, ok := termNumber(t.ID); ok && n > c.next {
			c.next = n
		}
	}
	for _, s := range sc.Terminals {
		if n, ok := termNumber(s.ID); ok && !taken[s.ID] && n > c.next {
			c.next = n
		}
	}
	var started []*Terminal
	for _, s := range sc.Terminals {
		if why := restorable(s); why != "" {
			refused = append(refused, fmt.Sprintf("%s (%s): %s", s.ID, s.Spec, why))
			continue
		}
		live, _ := m.countLocked(c)
		if live >= m.opts.MaxPerConversation || m.liveLocked() >= m.opts.MaxTotal {
			refused = append(refused, fmt.Sprintf("%s (%s): too many %s open", s.ID, s.Spec, many))
			continue
		}
		id := s.ID
		if _, ok := termNumber(id); !ok || taken[id] {
			c.next++
			id = fmt.Sprintf("t%d", c.next)
		}
		taken[id] = true
		t := newTerminal(m, conv, id, s.Spec, s.Opener)
		t.approved = s.Approved
		t.restored = true
		t.restoreDir = s.Dir
		c.terms = append(c.terms, t)
		if s.ID == sc.Last {
			c.lastUsed[""] = t
		}
		started = append(started, t)
	}
	if len(started) > 0 {
		m.touchLocked(conv)
	}
	m.mu.Unlock()
	for _, t := range started {
		go t.connect(t.ctx)
	}
	if len(refused) > 0 {
		return started, errors.New("not restored: " + strings.Join(refused, "; "))
	}
	return started, nil
}

// restorable says why a saved terminal cannot be opened again, "" when it
// can.
func restorable(s Saved) string {
	if _, err := ParseSpec(s.Spec); err != nil {
		return err.Error()
	}
	switch s.Opener {
	case ByPerson:
	case ByModel:
		// The reconnect is held to what was approved; with nothing on
		// record, CheckTarget would compare against nothing.
		if s.Approved == "" {
			return "the model opened it and no approval is on record"
		}
	default:
		return fmt.Sprintf("opened by %q", s.Opener)
	}
	if s.Dir != "" && reportedDir(fmt.Sprintf("%x", s.Dir)) != s.Dir {
		return "the directory is not one a cd can be typed for"
	}
	return ""
}

// termNumber is n for a terminal id "tn".
func termNumber(id string) (int, bool) {
	rest, ok := strings.CutPrefix(id, "t")
	if !ok || rest == "" || rest[0] == '0' {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
