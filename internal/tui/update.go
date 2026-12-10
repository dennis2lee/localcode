package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"localcode/internal/client"
	"localcode/internal/events"
)

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinTickMsg:
		return m.handleSpinTick()

	case tea.WindowSizeMsg:
		return m.handleWindowSize(msg)

	case tea.PasteMsg:
		// A paste is keys too: with a find open it is the word to find,
		// its first line, and not text for the prompt box behind it.
		if m.find != nil {
			line, _, _ := strings.Cut(msg.Content, "\n")
			m.setFindQuery(m.find.query + strings.TrimRight(line, "\r"))
			return m, nil
		}
		// So it is with a picker open: its first line narrows the list.
		// It went into the prompt box behind the list. Found by review.
		if m.picker != nil {
			line, _, _ := strings.Cut(msg.Content, "\n")
			m.picker.confirmID = ""
			m.picker.filter += strings.TrimRight(line, "\r")
			m.picker.applyFilter()
			return m, nil
		}
		// A CRLF line end is one line end. The box took the CR and the LF
		// as one each, and a paste from a Windows file had a blank line
		// after every line. Found by review.
		msg.Content = strings.ReplaceAll(msg.Content, "\r\n", "\n")
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.resizeLayout()
		return m, cmd

	case tea.KeyMsg:
		// A picker owns the keyboard while it is open, so nothing lands
		// in the prompt box behind a list somebody is reading.
		if m.picker != nil {
			model, cmd, _ := m.handlePickerKey(msg)
			return model, cmd
		}
		// So does an open find, for the same reason.
		if m.find != nil {
			return m.handleFindKey(msg)
		}
		if model, cmd, handled := m.handleKey(msg); handled {
			return model, cmd
		}
		// Not handled above — fall through to the textarea below, same as
		// every other message type.

	// The scrollbar's gestures, behind the "mouse" switch. Consumed
	// here either way, so a stray mouse event can never land in the
	// prompt box as typed input.
	case tea.MouseClickMsg:
		return m.handleScrollbarClick(msg.X, msg.Y, msg.Button == tea.MouseLeft), nil

	case tea.MouseMotionMsg:
		return m.handleScrollbarMotion(msg.Y), nil

	case tea.MouseReleaseMsg:
		m.scrollbarDragging = false
		m.scrollbarDragGrab = 0
		return m, nil

	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			return m.handleScrollbarWheel(true), nil
		case tea.MouseWheelDown:
			return m.handleScrollbarWheel(false), nil
		}
		return m, nil

	case eventMsg:
		if msg.gen != m.streamGen {
			// From a session this client has left. Dropping it is the
			// point of the generation; re-arming the read is not, since
			// that stream is over.
			return m, nil
		}
		return m.handleServerEvent(msg)

	case streamEndedMsg:
		if msg.gen != m.streamGen {
			return m, nil
		}
		// The current stream closed. Nothing to re-arm and nothing to
		// say: the daemon going away shows up as the next call failing,
		// which reports itself.
		return m, nil

	case sessionsMsg:
		return m.handleSessionsMsg(msg)

	case referenceNamesMsg:
		// A failure is left silent. Nothing on screen depends on this, and
		// an error line about a list nobody asked for is noise about a
		// feature that has not been used yet.
		if msg.err == nil {
			m.refNames = msg.sessions
		}
		return m, nil

	case archivedSessionsMsg:
		return m.handleArchivedSessionsMsg(msg)

	case effortMsg:
		return m.handleEffortMsg(msg)

	// Archiving and retrieving both change what "#" completes to — an
	// archived conversation is still referable, a retrieved one is
	// referable under a rank it did not have — so the cached names are
	// refreshed alongside whatever the handler does with the screen.
	case sessionArchivedMsg:
		model, cmd := m.handleSessionArchived(msg)
		return model, tea.Batch(cmd, m.fetchReferenceNames())

	case sessionRetrievedMsg:
		model, cmd := m.handleSessionRetrieved(msg)
		return model, tea.Batch(cmd, m.fetchReferenceNames())

	case sessionRenamedMsg:
		if msg.err != nil {
			m.errMsg = fmt.Sprintf("failed to rename: %v", msg.err)
			return m, nil
		}
		m.appendLocal("Renamed this conversation to " + msg.title + ".")
		return m, m.fetchReferenceNames()

	case sessionDeletedMsg:
		if msg.err != nil {
			// The daemon names what is still running; passed through
			// rather than summarised, the way archive's refusal is.
			m.errMsg = fmt.Sprintf("failed to delete: %v", msg.err)
			return m, nil
		}
		m.appendLocal("Deleted this conversation. It does not come back.")
		return m, m.fetchLanding()

	case detachedMsg:
		switch {
		case msg.err != nil:
			m.errMsg = fmt.Sprintf("could not let go of the sub-agent: %v", msg.err)
		case msg.detached:
			var reads []string
			for _, id := range msg.taskIDs {
				reads = append(reads, "/tasks "+id)
			}
			works, says := "It keeps working", "it says"
			if len(msg.taskIDs) > 1 {
				works, says = "They keep working", "they say"
			}
			m.appendLocal(fmt.Sprintf("Let go of %s. %s; read what %s with %s.",
				strings.Join(msg.taskIDs, " and "), works, says, strings.Join(reads, " and ")))
		default:
			m.appendLocal("Nothing to let go of: this turn is not waiting on a sub-agent.")
		}
		return m, nil

	case modelViewMsg:
		return m.handleModelView(msg)

	case landingSessionsMsg:
		return m.handleLandingSessions(msg)

	case sessionCreatedMsg:
		return m.handleSessionCreated(msg)

	case sessionSwitchedMsg:
		return m.handleSessionSwitched(msg)

	case turnDoneMsg:
		return m.handleTurnDone(msg)

	case questionAnsweredMsg:
		return m.handleQuestionAnswered(msg)

	case opErrMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		}
		// On success the actual state change comes from the event the call
		// caused the daemon to broadcast (agent.switched, permission
		// resolution, turn.cancelled) — not here, so every subscribed
		// client (including this one) reacts to it the same way.
		return m, nil

	case permissionResolvedMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			// Back only while the daemon may still be waiting on it. A
			// question it says is not pending, put back, would hold the
			// session on a question nobody is asking: a replayed log can
			// show one a turn left behind when its daemon stopped.
			if client.IsNotPending(msg.err) {
				delete(m.answering, msg.id)
				// Gone from the daemon, so a later request under its id
				// is a new question. See longPermission.
				delete(m.longShown, msg.id)
			} else {
				m.restorePermission(msg.id)
			}
		} else {
			delete(m.answering, msg.id)
		}
		return m, nil

	case taskOutputMsg:
		return m.handleTaskOutputMsg(msg)

	case taskCancelledMsg:
		if msg.err != nil {
			m.appendLocal(fmt.Sprintf("could not cancel %s: %v", msg.taskID, msg.err))
		} else {
			// The task.status event that follows says "cancelled"; this
			// only confirms the request was accepted, since the stop can
			// take a moment to reach a tool call.
			m.appendLocal(fmt.Sprintf("cancelling %s", msg.taskID))
		}
		return m, nil

	case versionMsg:
		if msg.err != nil {
			m.appendLocal("failed to fetch version: " + msg.err.Error())
		} else {
			m.appendLocal("localcode " + msg.version)
		}
		return m, nil

	case agentsMsg:
		if msg.err != nil {
			// Previously swallowed silently — a failed GET /api/agents left
			// Tab dead with no explanation at all.
			m.errMsg = fmt.Sprintf("failed to load agents: %v", msg.err)
		} else {
			m.agents = msg.agents
		}
		return m, nil

	case commandsMsg:
		if msg.err != nil {
			m.errMsg = fmt.Sprintf("failed to load custom commands: %v", msg.err)
		} else {
			m.commandsList = msg.commands
		}
		return m, nil

	case slashCommandsMsg:
		if msg.err == nil {
			m.slashList = msg.commands
		}
		// No error line: an older daemon has no such endpoint, and
		// completion simply offers fewer names.
		return m, nil

	case skillsMsg:
		if msg.err != nil {
			// Not an error line: skills are optional, and a daemon
			// without them is not a fault. Completion simply has fewer
			// candidates.
			return m, nil
		}
		m.skillsList = msg.skills
		return m, nil

	case settingsMsg:
		// Silent on failure, as the other startup reads are: shown is
		// the default, and the next reasoning delta carries the switch.
		if msg.err == nil && msg.settings.ShowThinking != nil {
			m.hideThinking = !*msg.settings.ShowThinking
		}
		if msg.err == nil {
			m.noteAppsSettings(&msg.settings.Apps, &msg.settings.AppsAvailable)
			return m, m.startAppsPoll()
		}
		return m, nil

	case appWindowsMsg:
		return m.handleAppWindows(msg)

	case appConnectedMsg:
		return m.handleAppConnected(msg)

	case appsStateMsg:
		return m.handleAppsState(msg)

	case appsPollDueMsg:
		return m.handleAppsPollDue()

	case lostTurnDueMsg:
		return m.handleLostTurnDue(msg)

	case turnCheckMsg:
		return m.handleTurnCheck(msg)
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.resizeLayout()
	return m, cmd
}

func (m Model) handleSpinTick() (tea.Model, tea.Cmd) {
	if !m.busy() {
		// Nothing running anymore — let this loop die. The next
		// idle->busy transition starts a fresh one.
		m.spinning = false
		return m, nil
	}
	m.spin++
	// The live reasoning block's clock, which moves on its own between
	// deltas: a model can pause mid-thought for longer than a second.
	if m.tickThinking() {
		m.refreshViewport()
	}
	return m, spinTick()
}

func (m Model) handleServerEvent(msg eventMsg) (tea.Model, tea.Cmd) {
	// Where this client has got to in the log, so a re-attach can ask for
	// what it missed instead of naming a position it has to invent. Only
	// persisted events carry a sequence; a Store.Broadcast has none and
	// must not move it. See reopenCurrent.
	if msg.ev.Seq > m.lastSeq {
		m.lastSeq = msg.ev.Seq
	}
	m.applyEvent(msg.ev)
	cmds := []tea.Cmd{listenForEvent(m.events, m.streamGen)}
	// The stream came back after it had ended or failed to open. The
	// daemon behind it may be a new process: its agents may not be the
	// ones cached, and a turn this client was waiting on may be one it
	// never ran. The roster is asked for again, and a turn still in
	// progress here is checked. See handleLostTurnDue.
	if msg.ev.Type == client.TypeReconnected {
		cmds = append(cmds, m.fetchAgents())
		if m.turnInProgress() {
			cmds = append(cmds, m.scheduleLostTurnCheck())
		}
	}
	// The roster moves when Smart Agent flips, from any client, and the
	// daemon announces the flip on this broadcast. Re-request it here
	// rather than trusting the startup fetch: offering an agent the daemon
	// now refuses, or omitting one it would accept, is a roster the page
	// no longer has. Broadcasts are human-frequency, so this is one small
	// request per change, not a poll.
	if msg.ev.Type == events.TypeSettingsChanged {
		cmds = append(cmds, m.fetchAgents())
		// Apps turned on elsewhere: the poll that tells the daemon this
		// client shows the conversation starts. Turned off, the loop
		// ends on its own next tick.
		if cmd := m.startAppsPoll(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if cmd := m.dequeue(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	// An event can make us busy without a keypress (a background task
	// spawned, a queued prompt just went out) — make sure the indicator
	// animates then too. startSpin is a no-op when a loop is already
	// running.
	if m.busy() {
		if cmd := m.startSpin(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return m, tea.Batch(cmds...)
}

func (m Model) handleTurnDone(msg turnDoneMsg) (tea.Model, tea.Cmd) {
	// A send to the conversation this client has since left changes
	// nothing here: a refused one goes back into that conversation's box.
	// Only the busy refusal checked this, and a failure stopped the
	// waiting of the turn running in the conversation now open, and drew
	// its error there. Found by review.
	if msg.session != "" && msg.session != m.sessionID {
		if msg.err != nil {
			m.returnToDraft(msg.session, msg.text)
		}
		return m, nil
	}
	// Ahead of IsBusy, and said rather than left to the fact that IsBusy
	// happens to exclude it. Both are 409 and they mean opposite things:
	// an ordinary one is "a turn is running, send this again when it
	// ends", which is what the queue below is for, and this one is a
	// command the daemon will not hand to a running turn at all. Queueing
	// it is how "/clear" typed during a long turn vanished and then
	// arrived minutes later, against a conversation somebody had stopped
	// thinking about.
	//
	// waiting goes back only if this send set it. One sent into a turn
	// already running leaves it, or the spinner of that turn stops and
	// the next prompt is sent at once, to bounce. The status line shows
	// that turn until it ends, not errMsg, so the reason goes in the
	// transcript instead.
	if client.IsHeld(msg.err) {
		m.resolveOwnEcho(msg.echo)
		if msg.startsTurn {
			m.waiting = false
			m.errMsg = msg.err.Error()
			m.refreshViewport()
		} else {
			m.appendLocal(msg.err.Error())
		}
		return m, nil
	}
	if client.IsBusy(msg.err) {
		// Refused after a switch to another conversation: back in its own
		// box, not in the queue of the one shown, which would send it
		// there.
		if msg.session != "" && msg.session != m.sessionID {
			m.returnToDraft(msg.session, msg.text)
			return m, nil
		}
		// The daemon already has a turn running (typed during a race
		// window, or another client's turn). That is queue material, not
		// an error: put it back at the front and wait for the running
		// turn's turn.done to drain it.
		//
		// The "[queued]" line stands for it from here, so its echo goes.
		// The queue sends it again with no echo of its own, and if that
		// send failed, nothing was left to take this one away.
		m.queue = append([]string{msg.text}, m.queue...)
		m.waiting = true
		m.turnEpoch++
		m.resolveOwnEcho(msg.echo)
		m.appendLocal(fmt.Sprintf("[queued] %s", msg.text))
		return m, m.startSpin()
	}
	if msg.err != nil {
		// Nothing took the prompt, so its echo is a lie: remove it rather
		// than leaving a line that says it was sent above the reason it
		// was not.
		m.resolveOwnEcho(msg.echo)
		if !msg.startsTurn {
			// Sent into a turn that is still running, which goes on
			// waiting; the reason goes in the transcript, as a held
			// refusal's does.
			m.appendLocal(msg.err.Error())
			return m, nil
		}
		m.waiting = false
		m.errMsg = msg.err.Error()
		m.refreshViewport()
		if cmd := m.dequeue(); cmd != nil {
			return m, cmd
		}
	}
	// On success we leave m.waiting as-is: the daemon accepted the message
	// and is streaming the actual turn via events; waiting clears when a
	// turn.done/turn.cancelled/error event arrives.
	if msg.err == nil {
		m.noteReceipt(msg.echo, msg.receipt)
	}
	return m, nil
}

// returnToDraft puts a prompt nobody took back in the box of the
// conversation it was typed into, ahead of what that box holds: it was
// typed first. For a prompt still queued at a switch, and a send refused
// after one. Into the map New made, as openSession writes it.
func (m *Model) returnToDraft(session, text string) {
	if m.drafts == nil || session == "" || text == "" {
		return
	}
	if held := m.drafts[session]; held != "" {
		text += "\n" + held
	}
	m.drafts[session] = text
}

func (m Model) handleTaskOutputMsg(msg taskOutputMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.appendLocal(fmt.Sprintf("failed to fetch %s: %v", msg.taskID, msg.err))
		return m, nil
	}
	t := m.tasks[msg.taskID]
	header := fmt.Sprintf("--- %s [%s] %s ---", msg.taskID, t.status, t.prompt)
	out := msg.output
	if strings.TrimSpace(out) == "" {
		out = "(no output yet)"
	}
	m.appendLocal(header + "\n" + out)
	return m, nil
}

// handleSessionsMsg turns a session listing into the picker, or says why
// there is nothing to show.
func (m Model) handleSessionsMsg(msg sessionsMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.errMsg = fmt.Sprintf("failed to list sessions: %v", msg.err)
		return m, nil
	}
	items := make([]pickerItem, 0, len(msg.sessions))
	for _, s := range msg.sessions {
		label := s.Title
		if label == "" {
			label = s.ID
		}
		if s.ID == m.sessionID {
			label += "  (current)"
		}
		detail := s.Agent + ", " + s.LastActive().Local().Format("2006-01-02 15:04")
		items = append(items, pickerItem{id: s.ID, label: label, detail: detail})
	}
	cmd := m.openPicker(&picker{
		title:  "Sessions",
		items:  items,
		onPick: func(m *Model, it pickerItem) tea.Cmd { return m.openSession(it.id) },
		// Deleting is the startup picker and /delete's job as well;
		// this is the third way, for the conversation you found by
		// arrowing rather than by id. The picker confirms first (see
		// ctrl+d), where /delete deliberately does not: a typed id
		// says which conversation goes, a highlight may be one row
		// off. The daemon's reply lands in sessionDeletedMsg, the
		// same message /delete's answer arrives as.
		onDelete: func(m *Model, it pickerItem) tea.Cmd { return m.deleteSession(it.id) },
	}, "No sessions to switch to.")
	return m, cmd
}

// openSession leaves this conversation for another one.
//
// The switch is done here rather than in a tea.Cmd because half of it is
// local: ending the old stream and clearing what belonged to the old
// session have to happen before anything from the new one can arrive.
// Only the part that talks to the daemon is deferred.
func (m *Model) openSession(id string) tea.Cmd {
	if id == m.sessionID {
		m.appendLocal("Already in this session.")
		return nil
	}
	// What is in the box was typed into this conversation, so it stays
	// with it. Stashed and not cleared: the switch can still fail, and a
	// client that is going nowhere must not have emptied the prompt box on
	// the way. handleSessionSwitched is where the box actually changes
	// hands, on the one path that got somewhere.
	//
	// Written into the map New made, and never allocated here. Two of this
	// method's callers are value-receiver handlers that do
	// "return m, m.openSession(...)", where a write to a *field* of m can
	// land on a copy the return statement has already read: the order of a
	// plain operand against a call in the same return is not specified. A
	// map write is not a field write and lands either way; assigning a new
	// map would be the one line in here that could quietly go missing.
	if m.drafts != nil {
		if v := m.input.Value(); v != "" {
			m.drafts[m.sessionID] = v
		} else {
			delete(m.drafts, m.sessionID)
		}
	}
	if m.streamCancel != nil {
		m.streamCancel()
		m.streamCancel = nil
	}
	m.streamGen++
	gen := m.streamGen
	c := m.client
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		callCtx, callCancel := context.WithTimeout(ctx, apiCallTimeout)
		defer callCancel()
		sessions, err := c.ListSessions(callCtx)
		if err != nil {
			cancel()
			return sessionSwitchedMsg{gen: gen, err: err}
		}
		// The display switch, read before the stream opens so it is in
		// force for the replay. A failure is not a failed switch.
		var showThinking *bool
		var settings *client.Settings
		if s, serr := c.GetSettings(callCtx); serr == nil {
			showThinking = s.ShowThinking
			settings = &s
		}
		agent := ""
		found := false
		for _, s := range sessions {
			if s.ID == id {
				agent, found = s.Agent, true
				break
			}
		}
		if !found {
			cancel()
			return sessionSwitchedMsg{gen: gen, err: fmt.Errorf("session %s is gone", id)}
		}
		// From sequence zero: the transcript is being rebuilt from
		// nothing, so the whole conversation is what it needs.
		ch := c.StreamEventsMarkingReconnects(ctx, id, 0)
		return sessionSwitchedMsg{sessionID: id, agent: agent, events: ch, cancel: cancel, gen: gen, showThinking: showThinking, settings: settings}
	}
}

// handleSessionSwitched adopts the new stream, or puts the old session
// back on screen if opening the new one failed.
func (m Model) handleSessionSwitched(msg sessionSwitchedMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.streamGen {
		// A third switch overtook this one. Its stream is nobody's, so
		// it has to be closed rather than left running.
		if msg.cancel != nil {
			msg.cancel()
		}
		return m, nil
	}
	if msg.err != nil {
		m.errMsg = fmt.Sprintf("failed to open session: %v", msg.err)
		// The old stream is already cancelled, so this client is now
		// attached to nothing. Re-open what it had rather than leaving a
		// window that has stopped receiving.
		return m, m.reopenCurrent()
	}

	if msg.showThinking != nil {
		m.hideThinking = !*msg.showThinking
	}
	if msg.settings != nil {
		m.noteAppsSettings(&msg.settings.Apps, &msg.settings.AppsAvailable)
	}

	if msg.reattach {
		// The same session, a fresh stream. Only the plumbing changes —
		// plus the roster: a re-attach means the daemon may be a new
		// process since, and its agents may not be the ones cached at
		// startup. The transcript is still this session's and is left
		// alone. For the same reason a turn still in progress here is
		// checked: the daemon that was running it may be gone.
		m.events = msg.events
		m.streamCancel = msg.cancel
		cmds := []tea.Cmd{listenForEvent(m.events, m.streamGen), m.fetchAgents()}
		if m.turnInProgress() {
			cmds = append(cmds, m.scheduleLostTurnCheck())
		}
		if cmd := m.startAppsPoll(); cmd != nil {
			cmds = append(cmds, cmd)
		}
		return m, tea.Batch(cmds...)
	}

	// Prompts still queued were typed into the conversation being left
	// and nothing sent them: back into its box, ahead of what openSession
	// parked there and in their order, since they were typed first.
	for i := len(m.queue) - 1; i >= 0; i-- {
		m.returnToDraft(m.sessionID, m.queue[i])
	}

	// Everything below belonged to the conversation being left.
	m.sessionID = msg.sessionID
	m.currentAgent = msg.agent
	m.events = msg.events
	m.streamCancel = msg.cancel
	m.transcript = nil
	m.transcriptRev++
	m.streamOpen = false
	// The matches were in the conversation being left.
	m.find = nil
	// A sequence numbers one session's log and means nothing in another,
	// so the resume point starts over with the conversation. The stream
	// opened above already asked from zero.
	m.lastSeq = 0
	m.history = nil
	m.historyIdx = 0
	m.draft = ""
	// The conversation being opened gets its own half-typed prompt back,
	// which is usually nothing. Taken rather than read, so a draft cannot
	// come back a second time after being sent.
	m.setInputTo(m.drafts[msg.sessionID])
	delete(m.drafts, msg.sessionID)
	m.queue = nil
	m.pending = nil
	m.pendingQueue = nil
	m.answering = nil
	// The model's question too: kept, it sat under the box in the
	// conversation opened, and the next Enter answered it there, which
	// the daemon refused because it was not asked in that session.
	m.asking = nil
	// A rewind asked for in the conversation being left gives nothing back
	// in the one opened. See rewindAsked.
	m.rewindAsked = false
	// The context fill and the speed were the conversation's being left,
	// and the one opened may have no usage yet to replace them: its footer
	// read the last one's fill until its first request. Found by review.
	m.forgetContextFill()
	m.tps = 0
	// With the transcript it describes: the conversation opened next is
	// replayed from its start, and a long question in it has to be written
	// into its transcript again.
	m.longShown = nil
	m.pendingHintShown = false
	m.scrollbarDragging = false
	m.scrollbarDragGrab = 0
	m.waiting = false
	m.runningTool = ""
	m.toolStartedAt = time.Time{}
	m.thinking = false
	// Ctrl+O's choice belongs to the transcript it was made over, and a
	// conversation opened here starts folded, as the Web UI's does.
	m.thinkingExpanded = false
	m.thinkingLive = false
	m.errMsg = ""
	m.tasks = map[string]taskState{}
	m.completion = completionState{}
	m.appendLocal("Switched to session " + msg.sessionID + ".")
	m.refreshViewport()
	// The level belongs to the conversation and to the model it is on,
	// so it is read for the one being opened rather than carried over
	// from the one being left.
	//
	// The model view likewise: which model answers is a choice this
	// conversation made per agent, so the conversation being opened gets
	// a blank one and a fetch of its own rather than inheriting the one
	// being left. Without the reset a conversation that never chose
	// went on naming the previous conversation's model in its footer.
	m.model = client.ModelView{}
	// The apps the poll had were the conversation's being left; the loop
	// asks for the one opened from its next tick, and starts if it was
	// not running.
	m.apps = client.AppsState{}
	// The roster with them: opening a conversation (re)attaches to a
	// daemon that may have restarted since startup, under this window.
	return m, tea.Batch(listenForEvent(m.events, m.streamGen), m.fetchEffort(false), m.fetchModel(false), m.fetchAgents(), m.startAppsPoll())
}

// reopenCurrent re-attaches to the session this client is already in,
// after a failed switch cancelled its stream.
//
// It reports itself as a switch to the session already open, which is
// what it is. The transcript is left alone: it is still this session's,
// and rebuilding it would show every line a second time.
func (m *Model) reopenCurrent() tea.Cmd {
	m.streamGen++
	gen := m.streamGen
	c, id, agent := m.client, m.sessionID, m.currentAgent
	since := m.lastSeq
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		// Resume from where this client actually got to, so the backlog
		// holds what it missed while the stream was down and nothing it
		// has already drawn.
		//
		// This used to ask for ^uint64(0) to mean "replay nothing", and
		// that number does not survive the trip. The daemon seeds its
		// live filter with it — `lastSeq := since`, then every event is
		// dropped unless `ev.Seq > lastSeq` — and no sequence can ever
		// exceed the maximum, so the connection came up healthy and then
		// delivered nothing, for as long as the client stayed on this
		// session. A resume point has to be a position in the log rather
		// than a word meaning "none".
		var showThinking *bool
		var settings *client.Settings
		callCtx, callCancel := context.WithTimeout(ctx, apiCallTimeout)
		if s, err := c.GetSettings(callCtx); err == nil {
			showThinking = s.ShowThinking
			settings = &s
		}
		callCancel()
		ch := c.StreamEventsMarkingReconnects(ctx, id, since)
		return sessionSwitchedMsg{sessionID: id, agent: agent, events: ch, cancel: cancel, gen: gen, reattach: true, showThinking: showThinking, settings: settings}
	}
}

// The archive.
//
// "/archive" puts this conversation away and moves off it; "/retrieve"
// offers the ones that have been put away. The picker is the same one
// "/session" uses, because they are the same gesture aimed at two lists.

// handleEffortMsg takes the answer, and opens the picker when the
// command asked for one.
//
// The levels come from the daemon rather than from a list in this
// client, because which ones exist is a property of the model the
// conversation is on: Anthropic's newest families have one switch where
// muse has four steps, and a picker with its own list offers steps that
// do nothing.
// handleModelView takes the daemon's answer about which model answers
// here, and opens the picker on it when that is what was asked.
//
// One list with both kinds in it, agents first. They are two different
// operations — an agent brings a prompt and a tool allowlist with it, a
// profile changes only the model — and the reason to show them together
// is that "which model answers" is one question a person has, and making
// them know which of the two words they want before they can look is the
// thing that sent them to config.json.
func (m Model) handleModelView(msg modelViewMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.errMsg = fmt.Sprintf("model: %v", msg.err)
		return m, nil
	}
	m.model = msg.view
	if !msg.pick {
		return m, nil
	}

	items := make([]pickerItem, 0, len(m.agents)+len(msg.view.Choices)+1)
	for _, a := range m.agents {
		label := "agent " + a.Name
		if a.Name == m.currentAgent {
			label += "  (current)"
		}
		detail := a.Model
		if detail == "" {
			detail = a.Description
		}
		items = append(items, pickerItem{id: "agent:" + a.Name, label: label, detail: detail})
	}
	for _, c := range msg.view.Choices {
		label := "model " + c.Profile
		if c.Current && msg.view.Source == "conversation" {
			label += "  (in force)"
		}
		detail := c.Model
		if c.Provider != "" {
			detail += "  on " + c.Provider
		}
		items = append(items, pickerItem{id: "profile:" + c.Profile, label: label, detail: detail})
	}
	// Last, and always, for the reason the effort picker's is: handing
	// the answer back to the agent is a choice rather than a tidy-up, and
	// a conversation that never chose and one that chose the agent's own
	// profile only look alike until the agent is switched.
	back := "use the agent's model"
	if msg.view.Source == "agent" {
		back += "  (in force)"
	}
	items = append(items, pickerItem{id: "profile:", label: back})

	cmd := m.openPicker(&picker{
		title: "Who answers, and on what",
		items: items,
		onPick: func(m *Model, it pickerItem) tea.Cmd {
			if name, ok := strings.CutPrefix(it.id, "agent:"); ok {
				return m.switchAgent(name)
			}
			return m.setModel(strings.TrimPrefix(it.id, "profile:"))
		},
	}, "No agents or profiles configured.")
	return m, cmd
}

func (m Model) handleEffortMsg(msg effortMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.errMsg = fmt.Sprintf("effort: %v", msg.err)
		return m, nil
	}
	m.effort = msg.view
	if !msg.pick {
		return m, nil
	}
	items := make([]pickerItem, 0, len(msg.view.Levels)+1)
	for _, level := range msg.view.Levels {
		detail := ""
		if level == msg.view.Level {
			detail = "in force"
		}
		items = append(items, pickerItem{id: level, label: level, detail: detail})
	}
	// Last, and always: handing the answer back to the profile is a real
	// choice and not a tidy-up. A conversation that has never been asked
	// and one that was asked and said off look the same from outside, and
	// only one of them follows the profile when it changes. It clears the
	// answer given before this was per model too, since that is the one
	// still in force for a model with no entry of its own.
	back := "use the profile's"
	if msg.view.Source == "profile" || msg.view.Source == "unset" {
		back += "  (in force)"
	}
	items = append(items, pickerItem{id: "", label: back})

	title := "Reasoning effort"
	if msg.view.Model != "" {
		title += " — " + msg.view.Model
	}
	cmd := m.openPicker(&picker{
		title:  title,
		items:  items,
		onPick: func(m *Model, it pickerItem) tea.Cmd { return m.setEffort(it.id) },
	}, "This model has no reasoning level to set.")
	return m, cmd
}

func (m Model) handleArchivedSessionsMsg(msg archivedSessionsMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.errMsg = fmt.Sprintf("failed to list the archive: %v", msg.err)
		return m, nil
	}
	items := make([]pickerItem, 0, len(msg.sessions))
	for _, s := range msg.sessions {
		label := s.Title
		if label == "" {
			label = s.ID
		}
		// No "(current)" marker: the conversation you are in is never in
		// this list, which is the whole point of it.
		//
		// The workspace is here and not in the live picker above, and the
		// asymmetry is the point: a shelf is where conversations stop
		// being distinguishable. Twenty rows named after what they were
		// about, with nothing saying which of four projects that was, is
		// a list you retrieve from at random.
		detail := s.Agent
		if s.ArchivedAt != nil {
			detail += ", archived " + s.ArchivedAt.Local().Format("2006-01-02 15:04")
		}
		// Last, and shortened from the front. A picker row is truncated
		// from the right at the terminal's width, so a raw absolute path
		// in the middle of the line pushes the date off it and then loses
		// its own tail — which is the half that says which project this
		// was. See shortenPath.
		if s.Workspace != "" {
			detail += ", " + shortenPath(s.Workspace, 28)
		}
		items = append(items, pickerItem{id: s.ID, label: label, detail: detail})
	}
	cmd := m.openPicker(&picker{
		title:  "Archived",
		items:  items,
		onPick: func(m *Model, it pickerItem) tea.Cmd { return m.retrieveSession(it.id) },
	}, "No archived conversations.")
	return m, cmd
}

func (m Model) handleSessionArchived(msg sessionArchivedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		// The daemon's refusal names what is still running and says to
		// wait for it or cancel it, which is the useful part; passed
		// through rather than summarised.
		m.errMsg = fmt.Sprintf("failed to archive: %v", msg.err)
		return m, nil
	}
	m.appendLocal("Archived this conversation. It keeps everything: use /retrieve to bring it back.")
	// Where to go is decided from a list fetched now, after the archive
	// succeeded. Counting first and archiving second is an interval
	// another client can delete the fallback inside.
	return m, m.fetchLanding()
}

func (m Model) handleSessionRetrieved(msg sessionRetrievedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.errMsg = fmt.Sprintf("failed to retrieve: %v", msg.err)
		return m, nil
	}
	m.appendLocal(fmt.Sprintf("Retrieved %s. It is back in the session list; /session switches to it.", msg.id))
	return m, nil
}

func (m Model) handleLandingSessions(msg landingSessionsMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.errMsg = fmt.Sprintf("archived, but could not find another conversation to open: %v", msg.err)
		return m, nil
	}
	for _, s := range msg.sessions {
		if s.ID != m.sessionID {
			return m, m.openSession(s.ID)
		}
	}
	// Nothing left. Refusing would strand the reader with no conversation
	// open. "/new" starts one from here, and the pre-TUI picker is
	// behind a restart.
	m.appendLocal("That was the only conversation, so a new one is starting.")
	return m, m.createAndOpenSession()
}

// createAndOpenSession starts a conversation and opens it. Two callers:
// "/new", and the fallback above that opens a fresh conversation when
// the last one is archived. Before "/new" the TUI only ever opened one
// the picker in cmd/localcode had already made.
//
// Two steps rather than one, because opening is what attaches the event
// stream and that is openSession's job. The created id comes back as its
// own message, which the handler turns into an open.
func (m Model) createAndOpenSession() tea.Cmd {
	return call(m.client.NewSessionFn(), func(id string, err error) tea.Msg {
		return sessionCreatedMsg{id: id, err: err}
	})
}

func (m Model) handleSessionCreated(msg sessionCreatedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.errMsg = fmt.Sprintf("failed to start a new conversation: %v", msg.err)
		return m, nil
	}
	return m, m.openSession(msg.id)
}
