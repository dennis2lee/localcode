package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"localcode/internal/client"
	"localcode/internal/events"
	"localcode/internal/session"
)

// apiCallTimeout bounds every daemon call issued from here. Without it, a
// hung daemon (dropped connection, deadlocked handler) would wedge the
// tea.Cmd goroutine forever — Esc cancels a running *turn*, but nothing
// previously bounded the HTTP round trip these calls make.
const apiCallTimeout = 30 * time.Second

// call runs one client call off the Update goroutine with a timeout, and
// wraps the result in the message wrap builds. Sharing this (and callErr,
// below) is what replaced eight near-identical tea.Cmd closures that each
// hardcoded context.Background() with no timeout at all.
func call[T any](fn func(context.Context) (T, error), wrap func(T, error) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		v, err := fn(ctx)
		return wrap(v, err)
	}
}

// callErr is call's variant for a client method that returns only an
// error (no value to carry back) — CancelTurn, ResolvePermission, and
// SendMessage's fire-and-forget shape.
func callErr(fn func(context.Context) error, wrap func(error) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		return wrap(fn(ctx))
	}
}

// listenForEvent waits for one event and tags it with the generation of
// the stream it came from.
//
// The tag is what lets a session switch be clean. Switching cancels the
// old stream, but a read already parked on its channel is not cancelled
// by that: it either returns the event that was in flight or returns
// nothing when the channel closes. Both arrive after the switch, and
// without the generation the first would be shown in the new session and
// the second would look like the new stream ending.
func listenForEvent(ch <-chan events.Event, gen uint64) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return streamEndedMsg{gen: gen}
		}
		return eventMsg{ev: ev, gen: gen}
	}
}

func (m Model) sendMessage(text string, startsTurn bool, echo int) tea.Cmd {
	var receipt client.Receipt
	session := m.sessionID
	return callErr(func(ctx context.Context) error {
		var err error
		receipt, err = m.client.SendMessage(ctx, session, text)
		return err
	}, func(err error) tea.Msg {
		return turnDoneMsg{text: text, err: err, startsTurn: startsTurn, echo: echo, receipt: receipt, session: session}
	})
}

// cancelTurn asks the daemon to stop the running turn. The transcript
// line and the cleared spinner come from the turn.cancelled event the
// daemon broadcasts, not from here, so every attached client reacts to a
// cancel the same way regardless of which one pressed Esc.
func (m Model) cancelTurn() tea.Cmd {
	return callErr(func(ctx context.Context) error {
		return m.client.CancelTurn(ctx, m.sessionID)
	}, func(err error) tea.Msg { return opErrMsg{op: "cancel turn", err: err} })
}

// resolvePermission answers a pending permission request. scope is
// "once" (or ""), "session", or "always" — see agent.PermissionBroker.
// The actual policy change (remembering the grant, writing it to
// config.json) happens server-side; this only reports what the user
// chose.
func (m Model) resolvePermission(id string, allow bool, scope string) tea.Cmd {
	return callErr(func(ctx context.Context) error {
		return m.client.ResolvePermission(ctx, m.sessionID, id, allow, scope)
	}, func(err error) tea.Msg { return permissionResolvedMsg{id: id, err: err} })
}

// answerQuestion sends answer to the question ask. typed says the answer
// was typed in the box rather than picked by number, so a failure can put
// it back there.
func (m Model) answerQuestion(ask pendingAsk, answer string, typed bool) tea.Cmd {
	session := m.sessionID
	return callErr(func(ctx context.Context) error {
		return m.client.AnswerQuestion(ctx, session, ask.id, answer)
	}, func(err error) tea.Msg {
		return questionAnsweredMsg{session: session, ask: ask, answer: answer, typed: typed, err: err}
	})
}

func (m Model) fetchVersion() tea.Cmd {
	return call(m.client.Version, func(v string, err error) tea.Msg { return versionMsg{version: v, err: err} })
}

func (m Model) fetchAgents() tea.Cmd {
	return call(m.client.ListAgents, func(a []client.AgentInfo, err error) tea.Msg { return agentsMsg{agents: a, err: err} })
}

// fetchTaskOutput pulls everything a background task has produced so far
// (works mid-run — a task is a session, so its stream is readable while
// it is still going).
func (m Model) fetchTaskOutput(taskID string) tea.Cmd {
	return call(func(ctx context.Context) (string, error) {
		return m.client.TaskOutput(ctx, taskID)
	}, func(out string, err error) tea.Msg { return taskOutputMsg{taskID: taskID, output: out, err: err} })
}

// cancelTask stops a background task. The endpoint and the client method
// both already existed; nothing in either client called them, so a task
// that would not finish had no exit short of restarting the daemon.
func (m Model) cancelTask(taskID string) tea.Cmd {
	return callErr(func(ctx context.Context) error {
		return m.client.CancelTask(ctx, taskID)
	}, func(err error) tea.Msg { return taskCancelledMsg{taskID: taskID, err: err} })
}

func (m Model) fetchSlashCommands() tea.Cmd {
	return call(m.client.ListSlashCommands, func(c []client.SlashCommandInfo, err error) tea.Msg {
		return slashCommandsMsg{commands: c, err: err}
	})
}

func (m Model) fetchSkills() tea.Cmd {
	return call(m.client.ListSkills, func(s []client.SkillInfo, err error) tea.Msg { return skillsMsg{skills: s, err: err} })
}

// fetchSessions lists the conversations this daemon holds, for the
// "/session" picker.
func (m Model) fetchSessions() tea.Cmd {
	return call(m.client.ListSessions, func(s []session.Session, err error) tea.Msg { return sessionsMsg{sessions: s, err: err} })
}

// fetchReferenceNames refreshes what "#" can complete to.
//
// Two calls, merged, because the archive is where the conversation whose
// name you cannot remember actually is — which is most of the reason to
// complete a name at all. Either half failing leaves the other half's
// names available rather than the list empty: a partial roster completes
// fewer things, an absent one completes nothing.
func (m Model) fetchReferenceNames() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		live, err := m.client.ListSessions(ctx)
		archived, aerr := m.client.ListArchivedSessions(ctx)
		if err != nil && aerr != nil {
			return referenceNamesMsg{err: err}
		}
		return referenceNamesMsg{sessions: append(live, archived...)}
	}
}

// fetchSettings reads the daemon's settings. Only show_thinking is used,
// and a failure is silent: the default, shown, stands, and the next
// reasoning delta carries the switch anyway.
func (m Model) fetchSettings() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		s, err := m.client.GetSettings(ctx)
		return settingsMsg{settings: s, err: err}
	}
}

// lostTurnGrace is how long a lost-turn check waits at each of its two
// steps. The first wait lets the backlog the reconnect brought be read:
// a turn that ended while the stream was down has its turn.done in it.
// The second is the daemon's own ordering: it clears a session's busy
// flag just before it writes turn.done, so a check can answer idle for a
// turn whose end is already on its way. A variable so tests need not
// wait.
var lostTurnGrace = time.Second

// scheduleLostTurnCheck brings the first step of a lost-turn check due
// after the grace.
func (m Model) scheduleLostTurnCheck() tea.Cmd {
	msg := lostTurnDueMsg{sessionID: m.sessionID, gen: m.streamGen, epoch: m.turnEpoch}
	return tea.Tick(lostTurnGrace, func(time.Time) tea.Msg { return msg })
}

// scheduleLostTurnConfirm brings the confirm step due after the grace,
// for the check an idle answer came back to.
func scheduleLostTurnConfirm(answer turnCheckMsg) tea.Cmd {
	msg := lostTurnDueMsg{sessionID: answer.sessionID, gen: answer.gen, epoch: answer.epoch, marks: answer.marks, confirm: true}
	return tea.Tick(lostTurnGrace, func(time.Time) tea.Msg { return msg })
}

// checkTurn asks the daemon whether this session is running a turn, and
// notes the turn boundaries seen so far: one seen after this moment is
// a turn beginning or ending that the answer may not describe.
func (m Model) checkTurn(due lostTurnDueMsg) tea.Cmd {
	c := m.client
	marks := m.turnMarks
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		busy, found, err := c.SessionBusy(ctx, due.sessionID)
		return turnCheckMsg{sessionID: due.sessionID, gen: due.gen, epoch: due.epoch, marks: marks, busy: busy, found: found, err: err}
	}
}

// fetchEffort reads the level for the open conversation. pick opens the
// picker on the answer, so "/effort-set" is one round trip rather than a
// list written from a cache that may be a model out of date.
func (m Model) fetchEffort(pick bool) tea.Cmd {
	sessionID := m.sessionID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		view, err := m.client.GetEffort(ctx, sessionID)
		return effortMsg{view: view, pick: pick, err: err}
	}
}

// setEffort records a level, or clears it with "".
func (m Model) setEffort(level string) tea.Cmd {
	sessionID := m.sessionID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		view, err := m.client.SetEffort(ctx, sessionID, level)
		return effortMsg{view: view, err: err}
	}
}

// fetchModel reads which model this conversation answers on. pick opens
// the picker on the answer, so "/model" is one round trip rather than a
// list written from a cache that may be a config edit out of date.
func (m Model) fetchModel(pick bool) tea.Cmd {
	sessionID := m.sessionID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		view, err := m.client.GetModel(ctx, sessionID)
		return modelViewMsg{view: view, pick: pick, err: err}
	}
}

// setModel points this conversation at a profile, or clears it with "".
func (m Model) setModel(profile string) tea.Cmd {
	sessionID := m.sessionID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		view, err := m.client.SetModel(ctx, sessionID, profile)
		return modelViewMsg{view: view, err: err}
	}
}

// detachChild lets go of the sub-agent this turn is waiting on.
func (m Model) detachChild() tea.Cmd {
	sessionID := m.sessionID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		taskIDs, ok, err := m.client.DetachChild(ctx, sessionID)
		return detachedMsg{taskIDs: taskIDs, detached: ok, err: err}
	}
}

// nextEffort is the level after the one in force, wrapping at the end.
//
// Read off the view the footer already shows rather than fetched, so the
// key is instant; the effort.changed event keeps that view current, which
// is what makes reading it safe.
//
// Wrapping, unlike the picker's arrow keys: cycling is the whole point,
// and stopping at "high" would leave the only way back through a list.
func (m Model) nextEffort() (string, bool) {
	levels := m.effort.Levels
	if len(levels) == 0 {
		return "", false
	}
	for i, level := range levels {
		if level == m.effort.Level {
			return levels[(i+1)%len(levels)], true
		}
	}
	return levels[0], true
}

func (m Model) fetchCommands() tea.Cmd {
	return call(m.client.ListCommands, func(c []client.CommandInfo, err error) tea.Msg { return commandsMsg{commands: c, err: err} })
}

// switchAgent asks the daemon to change this session's active agent. It
// reports only errors back to Update — the actual state change (and the
// transcript line announcing it) comes from the agent.switched event this
// same call causes the daemon to broadcast, which every subscribed client
// (including this one) receives the same way.
func (m Model) switchAgent(name string) tea.Cmd {
	return callErr(func(ctx context.Context) error {
		_, err := m.client.SwitchAgent(ctx, m.sessionID, name)
		return err
	}, func(err error) tea.Msg { return opErrMsg{op: "switch agent", err: err} })
}

// The archive, from the TUI's side.
//
// Three commands' worth of plumbing and one decision worth stating: the
// landing list is fetched after the archive succeeds, never before it.
// Counting the sessions and then archiving is the check-then-act interval
// another client can archive or delete the fallback inside.
func (m Model) fetchArchivedSessions() tea.Cmd {
	return call(m.client.ListArchivedSessions, func(s []session.Session, err error) tea.Msg {
		return archivedSessionsMsg{sessions: s, err: err}
	})
}

func (m Model) archiveSession(id string) tea.Cmd {
	return callErr(func(ctx context.Context) error {
		_, err := m.client.ArchiveSession(ctx, id)
		return err
	}, func(err error) tea.Msg { return sessionArchivedMsg{id: id, err: err} })
}

func (m Model) retrieveSession(id string) tea.Cmd {
	return callErr(func(ctx context.Context) error {
		_, err := m.client.RetrieveSession(ctx, id)
		return err
	}, func(err error) tea.Msg { return sessionRetrievedMsg{id: id, err: err} })
}

// forkSession copies this conversation and opens the copy. The created
// id comes back as sessionCreatedMsg, the same message a new conversation
// arrives as, so opening it is one path rather than two.
func (m Model) forkSession(id string) tea.Cmd {
	return call(func(ctx context.Context) (string, error) {
		sess, err := m.client.ForkSession(ctx, id)
		return sess.ID, err
	}, func(id string, err error) tea.Msg {
		return sessionCreatedMsg{id: id, err: err}
	})
}

func (m Model) renameSession(id, title string) tea.Cmd {
	return call(func(ctx context.Context) (string, error) {
		sess, err := m.client.RenameSession(ctx, id, title)
		return sess.Title, err
	}, func(title string, err error) tea.Msg {
		return sessionRenamedMsg{title: title, err: err}
	})
}

func (m Model) deleteSession(id string) tea.Cmd {
	return callErr(func(ctx context.Context) error {
		return m.client.DeleteSession(ctx, id)
	}, func(err error) tea.Msg { return sessionDeletedMsg{id: id, err: err} })
}

// fetchLanding asks where to go after the conversation on screen has left
// the list. A separate message from sessionsMsg, which means "open the
// switch-to picker".
func (m Model) fetchLanding() tea.Cmd {
	return call(m.client.ListSessions, func(s []session.Session, err error) tea.Msg {
		return landingSessionsMsg{sessions: s, err: err}
	})
}
