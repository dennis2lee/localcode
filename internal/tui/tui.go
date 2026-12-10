// Package tui implements a Bubble Tea front-end that talks to the core
// daemon over HTTP + SSE via internal/client — it is a client like any
// other (a Web UI is the other one), holding no conversation state beyond
// what's needed to render the current screen.
package tui

import (
	"context"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"localcode/internal/client"
	"localcode/internal/events"
	"localcode/internal/session"
)

var (
	// The user's own turn, marked at its left edge rather than in the
	// colour of the text.
	//
	// It used to be a bold cyan "You: " in front of the first line and
	// nothing else, which said who was speaking and did not say how far
	// the prompt went: a ten-line paste had one marked line and nine
	// unmarked ones that looked exactly like a model reply. The gutter
	// runs the height of the block instead, which is the same thing the
	// window does with a border down the left of .msg-user.
	//
	// The text itself is left unstyled, also matching the window. A
	// prompt is the longest thing on screen after the reply, and tinting
	// a paragraph of prose reads worse than leaving it alone.
	userStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.Border{Left: "▌"}).
			BorderLeft(true).
			BorderLeftForeground(lipgloss.Color("6")).
			PaddingLeft(1)
	toolStyle = lipgloss.NewStyle().Faint(true)
	// A prompt already on screen but not yet confirmed by the daemon: the
	// same shape in a quieter voice, so it does not move or change shape
	// when the real one replaces it.
	pendingStyle = lipgloss.NewStyle().
			Faint(true).
			BorderStyle(lipgloss.Border{Left: "▌"}).
			BorderLeft(true).
			BorderLeftForeground(lipgloss.Color("8")).
			PaddingLeft(1)
	errorStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("1"))
	modalStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("3"))
	statusStyle = lipgloss.NewStyle().Faint(true)
	// The context readout at its two thresholds, matching the Web UI's
	// ctx-warn and ctx-crit rather than the 70/85 an older note proposed:
	// the same number should not turn a different colour depending on
	// which client is looking at it.
	ctxWarnStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	ctxCritStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("1"))
)

// inputMaxHeight caps how tall the prompt box can grow (in rows) before it
// starts scrolling internally, so a very long paste can't push the
// transcript viewport down to nothing.
const inputMaxHeight = 10

// footerLines is how many rows View() reserves below the prompt input box
// for the current-agent status line, so resizeLayout can size the viewport
// to fit.
const footerLines = 1

// borderLines is how many rows View() reserves for the top/bottom border
// drawn around the prompt input box.
const borderLines = 2

type Model struct {
	client    *client.Client
	sessionID string

	viewport   viewport.Model
	input      textarea.Model
	termHeight int
	// termWidth is the full terminal width from the last resize. The
	// viewport runs one narrower while the scrollbar is drawn, so the
	// frame reads this rather than the viewport for its own width.
	termWidth int
	events    <-chan events.Event
	// streamCancel stops the event stream this model is currently
	// reading, and streamGen identifies it.
	//
	// Both exist because a session can now be changed from inside the
	// program. The old stream has to end or its goroutine reads a
	// conversation nobody is looking at forever; and an event already in
	// flight when the switch happens has to be dropped, or the first
	// thing a newly opened session shows is the tail of the one before
	// it. The generation is what makes that decidable: a message
	// carries the generation of the stream it came from, and anything
	// that does not match the current one is from a session this client
	// has left.
	streamCancel context.CancelFunc
	streamGen    uint64

	// lastSeq is the highest event sequence this client has received for
	// the session it is attached to. It is the resume point a re-attach
	// asks from, and it is reset when the session changes, because a
	// sequence means nothing outside the log it came from.
	lastSeq uint64

	// transcript holds every line ever shown, as structured entries rather
	// than one flat pre-rendered string — styling lives in view.go's
	// renderTranscript, not baked in at append time, and refreshViewport can
	// tell whether the viewport was scrolled before re-rendering. A plain
	// slice, deliberately not built on strings.Builder: Model.Update has a
	// value receiver (bubbletea's Program stores/passes the model by value
	// between calls), and strings.Builder embeds a self-referential pointer
	// it uses to detect copies — once non-empty, copying the containing
	// struct and then writing to the copy panics with "illegal use of
	// non-zero Builder copied by value". That's exactly what repeatedly
	// pressing Tab (or any rapid sequence of events) used to trigger before
	// this field existed. A slice's backing array has no such restriction.
	transcript []transcriptEntry
	// sends numbers the echoes of sent lines; see transcriptEntry.send.
	sends int
	// streamOpen is true between the first message.part.delta of a model
	// message and its message.part.end — while true, the next delta
	// extends the entry at streamAt instead of starting a new one, so a
	// reply that streams in dozens of small chunks becomes one entry, not
	// dozens.
	//
	// streamAt rather than the last entry, because lines are written
	// below a reply while it is still open: the daemon logs a message's
	// tool.start before its message.part.end, and a message sent into the
	// running turn is drawn the moment it is sent. Each of those used to
	// close the reply, and the end that followed drew the whole reply a
	// second time below them. See openReply.
	streamOpen bool
	streamAt   int
	// transcriptRev counts writes to transcript. applyEvent compares it
	// across an event to decide whether to re-render: most events
	// (tool.start, task.status, agent.switched, usage) only move the status
	// line, and re-wrapping the whole transcript for each of those is both
	// wasted work on a long session and a needless chance to disturb the
	// scroll position.
	transcriptRev uint64
	// renderCache holds what each transcript entry last rendered to, so
	// an event re-renders the entry it changed instead of the whole
	// conversation. A pointer, because bubbletea passes a Model by
	// value: every copy shares the one cache, and since a hit needs the
	// entry to be equal byte for byte, sharing it cannot make a copy
	// show another's text. See rendercache.go.
	renderCache *transcriptRenderCache
	pending     *pendingPermission
	// pendingQueue holds the requests behind the one on screen. An
	// Orchestrate fanout raises up to four at once, and the broker keeps
	// a question per waiter rather than one flag for the session — a
	// client with a single slot would show the newest arrival over the
	// oldest unanswered one and strand the turn behind it. FIFO: the
	// oldest unresolved request is what is shown, and answering nothing
	// never promotes.
	pendingQueue []*pendingPermission
	// longShown is the text of each permission request already put whole
	// into the transcript, by id, so the same request delivered twice is
	// written once. A different text under the same id is written again,
	// and an id is forgotten when its request is resolved. Cleared with the
	// transcript on a session switch. See longPermission.
	longShown map[string]string
	// bandRows is the height of the band below the prompt box the layout
	// was last computed for. See statusBand and Update.
	bandRows int
	// answering holds each request settled locally while its resolve POST
	// is in flight, keyed by id, so a failed POST can put its own request
	// back even when several questions were answered in a row.
	answering map[string]*pendingPermission
	// resolvedAsks is the model's questions this client has seen
	// resolved, so an answer whose request reports a failure after the
	// daemon took it does not put the question back.
	resolvedAsks map[string]bool
	// asking is the model's own question, waiting on an answer. Its own
	// field rather than a mode on pending: the two can be on screen for
	// different reasons and take different keys.
	asking *pendingAsk
	// rewindAsked is whether the last line this client sent was a
	// /rewind. Only the rewind it asked for gives its prompt back to the
	// box: the log keeps every rewound event, and the replay that opens a
	// conversation put an old one's prompt in the box, for the next Enter
	// to send. Found by review.
	rewindAsked bool
	// find is the open Ctrl+F find over the transcript, or nil. See find.go.
	find             *findState
	pendingHintShown bool      // has the "resolve the permission above" hint already fired for this pending request
	pendingSince     time.Time // when the current request appeared; see canAnswerPermission
	waiting          bool
	queue            []string
	errMsg           string
	currentAgent     string
	// effort is how hard the model is asked to think in this
	// conversation, as the daemon last reported it, and the levels the
	// model it is on tells apart. Fetched on a switch and after a change,
	// because both the answer and the list of choices belong to the
	// conversation and to its model.
	effort client.EffortView
	// model is which model this conversation answers on when it has
	// chosen one apart from the agent's. Zero until a model.changed
	// event or a /model lands, which is exactly when the footer should
	// stop naming the agent's own.
	model        client.ModelView
	agents       []client.AgentInfo
	commandsList []client.CommandInfo
	skillsList   []client.SkillInfo
	// refNames is the conversations "#" can complete to: the visible ones
	// and the archived ones together, since referring to a conversation is
	// reading and archiving only ever refuses starting work.
	//
	// Cached rather than fetched on the keystroke, because the key has to
	// answer instantly and this client cannot block in a key handler. A
	// stale cache costs a completion that is not offered; it cannot cost a
	// wrong reference, because the name is resolved by the daemon against
	// the real list when the message is sent.
	refNames  []session.Session
	slashList []client.SlashCommandInfo

	// What the last request cost, for the readout under the prompt box.
	// The terminal ignored usage events entirely, so it had no context
	// indicator at all while the Web UI has had one for releases — the
	// numbers were arriving the whole time and nothing read them.
	usagePercent float64
	tps          float64
	showTPS      bool

	// picker is the open selection list, or nil. See picker.go.
	picker *picker
	// completion carries the state of a "/"-prefix completion walk, so
	// pressing the same key again offers the next candidate rather than
	// the same one. See complete.go.
	completion completionState

	// history is every prompt submitted from this client, oldest first,
	// for Up/Down recall. It's deliberately client-side and in-memory:
	// it's a typing convenience, not session state, so it neither belongs
	// in the event log nor should follow a session to another client.
	history []string
	// historyIdx is the position Up/Down navigation is currently at.
	// len(history) means "not navigating" — sitting on the entry being
	// composed rather than on a recalled one.
	historyIdx int
	// draft parks whatever was typed but not sent when history navigation
	// started, so walking back down past the newest entry returns it
	// instead of losing it.
	draft string
	// drafts parks the same thing per conversation, for the other way of
	// leaving a half-typed prompt behind: opening a different session.
	//
	// One box serves every session and a switch rebuilds everything around
	// it, which left the text in it as the one thing that followed you
	// out — a sentence composed in one project arriving in another, where
	// the next Enter would send it to a different model in a different
	// directory. Stashed rather than dropped for the same reason the
	// recall draft above is: the detour is exactly when a half-written
	// prompt is worth still having on the way back.
	drafts map[string]string

	// runningTool is the tool currently executing, shown in the busy
	// indicator below the prompt box. Tool activity is deliberately NOT
	// written into the transcript anymore — the indicator is its home.
	runningTool string
	// toolStartedAt is when the running tool started, for the elapsed
	// time beside its name in the busy indicator. How long the current
	// tool has been running is the part of that line people actually
	// wait on; the name alone says what, never how much longer. Zero
	// when no tool is running, set on tool.start next to runningTool.
	toolStartedAt time.Time
	// pendingTools remembers what each running call is, by tool_use_id,
	// so its tool.end can say what changed: the end event carries no
	// name, only the id, the content and the input. See diff.go. An
	// entry is consumed by its end; whatever is left when the turn
	// ends (a cancelled call has no end) is dropped with it.
	pendingTools map[string]pendingToolCall
	// thinking is true while the model is reasoning rather than
	// answering. The busy indicator's word, not a transcript entry: it is
	// worth knowing about live and not worth scrolling past afterwards,
	// and nothing replays it.
	thinking bool
	// thinkingSince is when the reasoning block streaming now began, for
	// its running time; thinkingExpanded is Ctrl+O's choice, whether a
	// folded block shows its body. See thinking.go.
	thinkingSince    time.Time
	thinkingExpanded bool
	// thinkingLive says a reasoning block may be streaming; see
	// liveThinking, which it only lets skip a search.
	thinkingLive bool
	// hideThinking is this client's copy of the daemon's show_thinking,
	// inverted so the zero value is the daemon's default: shown. Read at
	// start and on every switch, and kept current by settings.changed and
	// by each reasoning delta, which carries it. A block replayed from
	// the log is drawn only while it is false.
	hideThinking bool
	// appsSetting and appsAvailable are the daemon's apps setting and
	// whether it can reach its computer's windows, read at start and on
	// every switch and kept current by settings.changed. While both are
	// true this client polls the conversation's apps (see apps.go), and
	// appsPolling says that loop is running. apps is its last answer.
	appsSetting   bool
	appsAvailable bool
	appsPolling   bool
	apps          client.AppsState
	// turnEpoch moves every time this client sends a prompt, and
	// turnMarks at every turn boundary the stream shows: a prompt
	// arriving from anywhere, and a turn ending. A lost-turn check stands
	// down on a send made at any point after it began, and on a boundary
	// seen after it asked the daemon: before that, the stream is still
	// replaying what it missed, which can hold the lost turn's own
	// prompt. See lostTurnDueMsg.
	turnEpoch uint64
	turnMarks uint64
	// skipFoldDeltas drops reasoning deltas after a block was drawn from
	// the log with none streaming. A client that connects just as a
	// block ends gets the logged block from the backlog and then that
	// same block's last deltas from the live queue, which would otherwise
	// open it a second time. Cleared by the block's own end, or by
	// anything that begins the next message.
	skipFoldDeltas bool
	// spin/spinning drive the indicator's animation. spinning guards
	// against starting a second tick loop: one loop keeps rescheduling
	// itself while the client is busy and dies on its first tick after
	// that clears, so only an idle->busy transition may start one.
	spin     int
	spinning bool

	// tasks tracks background tasks by ID, built from task.spawned and
	// task.status events (replayed from the start of the session on
	// connect, so the map is correct after a reattach too). It feeds the
	// busy indicator's task count and the /tasks command.
	tasks map[string]taskState

	// mouseEnabled is the local "mouse" switch, read from the config on
	// the machine running this TUI rather than from the daemon it is
	// attached to. While it is on and the transcript overflows, the
	// frame takes the mouse for the scrollbar beside the transcript.
	mouseEnabled bool
	// scrollbarDragging is true between a press on the thumb and its
	// release: motion events in between move the transcript instead of
	// being ignored. Cleared by a resize, which moves what every row
	// means mid-drag.
	scrollbarDragging bool
	// scrollbarDragGrab is the press point measured down from the
	// thumb's top row in track rows. The motion handler holds it while
	// the drag runs, so the thumb stays under the pointer instead of
	// jumping its top to the pointer. Valid only while dragging.
	scrollbarDragGrab int
}

func New(c *client.Client, sessionID, agentName string, eventCh <-chan events.Event, mouseEnabled bool) Model {
	ta := textarea.New()
	ta.Placeholder = "Type a message (Enter to send, /help for help, exit to quit)"
	ta.ShowLineNumbers = false
	// No limit here: resizeLayout keeps the box at inputMaxHeight rows,
	// and the textarea also reads MaxHeight as the most lines Ctrl+J may
	// make. The tenth Ctrl+J did nothing, and said nothing. Found by
	// review.
	ta.MaxHeight = 0
	ta.SetHeight(1)
	// Enter sends the message (handled explicitly below); only ctrl+j
	// inserts a literal newline. Most terminals don't reliably deliver a
	// distinct shift+enter sequence, so we bind to something that works
	// everywhere instead.
	ta.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("ctrl+j"))
	// Drive the *real* terminal cursor rather than the textarea's own
	// drawn-in-reverse-video one. This is what makes IME composition (a
	// half-typed Hangul syllable, kana, pinyin) appear inside the prompt
	// box: the terminal paints in-progress "marked text" wherever the
	// physical cursor sits, and with a virtual cursor the physical one is
	// left parked wherever the frame happened to end. See View().
	ta.SetVirtualCursor(false)
	ta.Focus()

	vp := viewport.New(viewport.WithWidth(80), viewport.WithHeight(20))

	return Model{
		client:       c,
		sessionID:    sessionID,
		viewport:     vp,
		input:        ta,
		events:       eventCh,
		currentAgent: agentName,
		answering:    map[string]*pendingPermission{},
		tasks:        map[string]taskState{},
		drafts:       map[string]string{},
		mouseEnabled: mouseEnabled,
	}
}

func (m Model) Init() tea.Cmd {
	// fetchEffort among them: a level that comes from the profile has no
	// event to replay, so without asking once at the start the footer
	// named no level until the first switch — on a conversation where one
	// was in force the whole time.
	//
	// The settings before the first event, in sequence rather than beside
	// it: the replay can hold reasoning blocks, and whether to draw them
	// is the daemon's show_thinking, which has to be known first.
	return tea.Batch(tea.Sequence(m.fetchSettings(), listenForEvent(m.events, m.streamGen)), m.fetchAgents(),
		m.fetchCommands(), m.fetchSkills(), m.fetchSlashCommands(), m.fetchReferenceNames(), m.fetchEffort(false))
}

// WithStreamCancel hands the model the cancel for the stream it was
// built with, so the first switch to another conversation closes it the
// way every later switch closes its own. Without it the first stream
// outlived the switch, a connection and a goroutine that went on
// receiving another conversation's events until its buffer filled.
func (m Model) WithStreamCancel(cancel context.CancelFunc) Model {
	m.streamCancel = cancel
	return m
}
