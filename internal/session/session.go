// Package session implements the session store: session metadata plus each
// session's append-only event log, with pub/sub for live consumers (TUI,
// web) and parent/child links for background tasks.
package session

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"localcode/internal/events"
)

type Session struct {
	ID       string `json:"id"`
	ParentID string `json:"parent_id,omitempty"`
	Visible  bool   `json:"visible"`
	Agent    string `json:"agent,omitempty"`
	Title    string `json:"title,omitempty"`
	// Workspace is the directory this session works in, and it is the
	// session's own: two conversations on one daemon can be in two
	// projects at once. Every relative path and every shell command in a
	// turn resolves against the directory of the session it belongs to
	// (see agent.SessionDir and tools.WithWorkingDir), and it is what the
	// model is told in its prompt.
	//
	// This description used to say the opposite, that the daemon has one
	// live workspace at a time and this is only a record of where the
	// session currently is. That was true until v0.39.0, when the
	// workspace stopped being one os.Chdir for the process and became a
	// property of the session; handleSetWorkspace has taken a session_id
	// ever since. Left as it was, the comment described the mechanism a
	// reader would then go and look for.
	//
	// It is set at creation and moved by SetWorkspace.
	// Empty for sessions created before this field existed.
	Workspace string `json:"workspace,omitempty"`
	// Order is where this session sits in the session panel, when someone
	// has dragged the list into an order of their own. 1-based; zero means
	// "never placed by hand", which sorts above the placed ones so a new
	// session still appears at the top rather than at the bottom of a list
	// that was arranged before it existed.
	Order int `json:"order,omitempty"`
	// Group is which named group this session belongs to, or empty for an
	// ungrouped session. The store's ordered group list is authoritative:
	// a session naming a group that no longer exists reads as ungrouped.
	// An archived session is never in a group; archiving clears this field.
	Group     string    `json:"group,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	// LastActiveAt is when work last happened here: a message sent, or a
	// turn that finished or was stopped. It is the time the session
	// list shows. The log is what says it: it is read from the log when
	// the log is (fillLastActive) and moved by Append in memory. Append
	// does not write the record for it: during an update two daemons
	// write the same records, and a whole record written by the one
	// finishing a turn put back what the other had changed since. Here
	// on disk only as the other writes of the record leave it, which is
	// what an archived session, whose log is read when it is opened,
	// shows until then. Nil for a session with no work yet, which shows
	// its CreatedAt.
	LastActiveAt *time.Time `json:"last_active_at,omitempty"`
	// ArchivedAt is when this conversation was put away, or nil while it
	// is active. Archiving is not deleting: everything here is kept, the
	// event log included, and Retrieve puts it back.
	//
	// A pointer rather than a bool, for two reasons. Nil is the zero
	// value, so every meta file written before this field existed loads
	// as an active session and there is no migration; a bare time.Time
	// would defeat omitempty and stamp 0001-01-01 into every one of them.
	// And the archive wants an order of its own, which is when things
	// were put away rather than when they were created.
	//
	// Not Visible, which already means something else: false marks a
	// background task's session. Three places read it that way, including
	// the permission broker looking for a visible ancestor to show an
	// unattended prompt in, so reusing it would make an archived
	// conversation indistinguishable from every task ever run and would
	// leave a child's permission question with nowhere to appear.
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
	// Permissions is how this conversation answers permission questions,
	// where it differs from the daemon's defaults. See Permissions.
	Permissions Permissions `json:"permissions,omitempty"`
	// Effort is this conversation's own answer to how hard the model
	// should think, overriding the profile's. Empty means the profile
	// decides, which is what every session starts as.
	//
	// Per session rather than per profile because the question belongs to
	// the work, not to the model: the same model answering "which file is
	// this in" and "why does this deadlock" wants different amounts of
	// reasoning, and one is a profile people would otherwise have to
	// duplicate to get both.
	Effort string `json:"effort,omitempty"`
	// Efforts is the same answer given per model, and it is what the
	// clients write now.
	//
	// One conversation can change model — the agent dropdown does it, and
	// a fallback does it without being asked — and the amount of
	// reasoning that suits a model is a property of the model as much as
	// of the work. A single value meant that picking xhigh for a muse and
	// then switching to a Claude carried a word that family has no step
	// for, and switching back lost the muse's answer. Keyed by model id.
	//
	// Effort above is still read when this holds nothing for the model in
	// hand: it is what conversations set before this existed, and
	// dropping it would silently reset them.
	Efforts map[string]string `json:"efforts,omitempty"`

	// Profiles is the model this conversation chose, per agent, as a
	// profile name.
	//
	// A profile rather than a bare model id, and that is the whole
	// design. A model does not travel alone: it comes with the provider
	// that serves it, the token ceiling that fits it, the context window
	// it really has. Storing "use claude-opus-5 here" against an agent
	// pointed at a local vLLM would name a model that provider cannot
	// serve, so what is stored is the profile that already knows all of
	// it — and the agent keeps its own prompt, its own tools and its own
	// permissions, which is what makes this a model choice rather than
	// an agent switch.
	//
	// Keyed by agent for the reason Efforts is keyed by model: agents
	// are pointed at models that suit them, and a choice made while
	// talking to one should not follow you to another.
	Profiles map[string]string `json:"profiles,omitempty"`

	// MCPOff names the MCP servers this conversation has turned off.
	//
	// Per conversation rather than daemon-wide, the way the permission
	// switches and the effort are: a server that is noisy or slow is
	// noisy for the job in hand, and turning it off for every
	// conversation on the machine is a bigger answer than the question.
	// The alternative, before this, was editing config.json and running
	// "/reset-mcp" — which stops it everywhere and needs a file edit.
	//
	// A set rather than a list of the ones left on, so a server added to
	// the config later arrives on, which is what somebody adding one
	// means.
	MCPOff map[string]bool `json:"mcp_off,omitempty"`
}

// Permissions is a session's own answer to the four permission switches.
//
// Per session rather than per daemon, for the same reason the workspace
// is: two conversations on one daemon are two projects, and "do not ask
// me about this one" is a thing said about a project. A skip flipped on
// for a throwaway experiment used to silence the prompts in the
// conversation editing something that mattered.
//
// A nil field means this session has not been asked the question and
// follows the daemon's default from config.json. That is what makes the
// default still worth setting, and it is why these are pointers: false
// and unset have to be different, or turning a switch off in one session
// would be indistinguishable from never having touched it.
type Permissions struct {
	// SkipAll allows every prompt that would have asked, the workspace
	// boundary included.
	SkipAll *bool `json:"skip_all,omitempty"`
	// SkipTools allows every tool prompt and leaves the boundary alone,
	// which is the useful middle: work without being interrupted about
	// this project, and still be asked before anything leaves it.
	SkipTools *bool `json:"skip_tools,omitempty"`
	// ReadOutside and WriteOutside allow reads and writes outside this
	// session's workspace without asking.
	ReadOutside  *bool `json:"read_outside,omitempty"`
	WriteOutside *bool `json:"write_outside,omitempty"`
}

// Switch names one of the four, so setting one is a value rather than a
// field name spelled out at each call site.
type Switch string

const (
	SwitchSkipAll      Switch = "skip_all"
	SwitchSkipTools    Switch = "skip_tools"
	SwitchReadOutside  Switch = "read_outside"
	SwitchWriteOutside Switch = "write_outside"
)

// Switches lists them in the order a client should show them: the two
// blanket ones first, then the two that survive the second blanket.
func Switches() []Switch {
	return []Switch{SwitchSkipAll, SwitchSkipTools, SwitchReadOutside, SwitchWriteOutside}
}

// Get returns this session's own answer for one switch, or nil when it
// has none and the daemon's default applies.
func (p Permissions) Get(sw Switch) *bool {
	switch sw {
	case SwitchSkipAll:
		return p.SkipAll
	case SwitchSkipTools:
		return p.SkipTools
	case SwitchReadOutside:
		return p.ReadOutside
	case SwitchWriteOutside:
		return p.WriteOutside
	}
	return nil
}

// set writes one switch. A nil value clears it, which is how a session
// goes back to following the daemon's default rather than pinning the
// same value the default happens to have today.
func (p *Permissions) set(sw Switch, v *bool) bool {
	switch sw {
	case SwitchSkipAll:
		p.SkipAll = v
	case SwitchSkipTools:
		p.SkipTools = v
	case SwitchReadOutside:
		p.ReadOutside = v
	case SwitchWriteOutside:
		p.WriteOutside = v
	default:
		return false
	}
	return true
}

type subscriber struct {
	ch chan events.Event
	// lost is closed the first time an event cannot be handed to this
	// subscriber because its buffer is full.
	//
	// A dropped event used to be the end of the story: the writer moved
	// on, and the reader was never told. Every event is one token of
	// model output, so a client that falls behind for a moment loses the
	// middle of a reply — and then loses turn.done as well, which is what
	// clears the spinner. What that looks like is a message that stops
	// halfway and a turn that never ends.
	//
	// Closing this is how the reader finds out. It ends the stream, and
	// the client reconnects with Last-Event-ID and replays what it missed
	// from the log, which is a machinery that already exists.
	lost     chan struct{}
	lostOnce sync.Once
}

// markLost reports that this subscriber missed an event. Safe to call
// from any number of writers; only the first does anything.
func (s *subscriber) markLost() {
	s.lostOnce.Do(func() { close(s.lost) })
}

type sessionState struct {
	meta Session
	// log is this session's events, and for a conversation on the shelf
	// it is empty until somebody wants it. See loaded.
	log     []events.Event
	nextSeq uint64
	// logPath is where log came from, or "" for a store with no
	// directory. Kept so a deferred read has somewhere to read from.
	logPath string
	// loaded says whether log is this session's events or merely empty.
	//
	// Nothing under an archived conversation is read at startup — not
	// the conversation, and not the background tasks and scheduled runs
	// that happened inside it, which are sessions of their own with logs
	// as long as the work they did. Everything the session list needs is
	// in the metadata file beside each log — title, workspace, when it
	// was put away — and the events are wanted only when the
	// conversation is retrieved or opened, which for a shelf is rarely
	// and for most of the shelf never. Measured
	// on a home with five live conversations and a hundred archived ones
	// of 3,000 events each, two background tasks apiece — the shape a
	// busy month leaves behind: the daemon answered its first request in
	// 2.9s holding 1.8 GB with every log read at startup, and in 0.18s
	// holding 109 MB with the shelf left on disk.
	//
	// False only for a session left unread. Everything that touches log
	// or nextSeq calls loadDeferred first, so nothing downstream has to
	// know this exists.
	loaded bool
	// hasImages says log holds tool results whose images were left on
	// disk (thinImages), so a reader that needs them reads the file
	// (EventsWhole).
	hasImages bool
	// joined is the fragments each delta in log stands for that was kept
	// in the place of a finished reply's (collapseReply), by its index
	// in log: a reader that resumes in the middle of that reply is sent
	// the ones it has not had (Events).
	joined map[int][]events.Fragment
	// whole is log as the start read it, images and all, until the
	// histories have been rebuilt from it (ForgetWhole). Rebuilding them
	// from the file again took a start 0.4 s longer on 124 MB of
	// screenshots.
	whole     []events.Event
	subs      map[int]*subscriber
	nextSubID int
	file      *os.File // nil if not persisted
}

// loadDeferred reads a session's log if it has not been read yet, and is
// called before the lock rather than under it.
//
// Two things it must not do, both learned the hard way.
//
// It must not read the file with s.mu held. That is the one mutex in the
// store: every Append, every fan-out to a subscriber, every list. A
// megabyte of JSON parsed inside it stops the model's output reaching
// every other conversation in the process for as long as it takes, and
// the read this exists for is of the largest logs there are.
//
// And it must not swallow the failure. A read error that leaves the
// session present and empty leaves nextSeq at zero, and the next Append
// hands out seq 1 into a file that already ends at six thousand — two
// events with one sequence number, which breaks `since=` replay and
// Last-Event-ID resume for that session permanently. That is the exact
// corruption parseLog's comment describes. A missing file is the one
// tolerated case, because a session with no log is an empty session and
// always was; every other error is returned, the session stays unread so
// a transient one can be retried, and the caller refuses rather than
// writes.
func (s *Store) loadDeferred(sessionID string) error {
	s.mu.Lock()
	st, ok := s.sessions[sessionID]
	if !ok || st.loaded {
		s.mu.Unlock()
		return nil
	}
	if st.logPath == "" {
		st.loaded = true
		s.mu.Unlock()
		return nil
	}
	path := st.logPath
	mark := st.nextSeq
	s.mu.Unlock()

	log, nextSeq, err := readLog(path)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	// Looked up again: the session can have been deleted, reloaded or
	// read by somebody else while the file was being read. Installing
	// over a load that already happened would put back a copy of the log
	// from before whatever was appended in between.
	//
	// So would installing over a load, an append and an archive that all
	// came in between: unloaded again, and past what was read here. The
	// session keeps its last number while its log is away, so a number that
	// moved says the read is short, and the caller reads again
	// (lockLoaded). Installed, it handed that number out a second time.
	if st, ok := s.sessions[sessionID]; ok && !st.loaded && st.nextSeq == mark {
		st.log, st.hasImages = thinLog(log)
		st.log, st.joined = collapseLog(st.log)
		st.nextSeq = max(nextSeq, mark)
		st.loaded = true
		fillLastActive(st)
	}
	return nil
}

// lockLoaded returns sessionID's state with its log in memory and s.mu
// held. Archive can put a log away between loadDeferred and the lock, and
// a reader that went on read an empty log for a conversation with events.
// So the flag is checked under the lock, and the load repeated until it
// holds. (Found by review.)
func (s *Store) lockLoaded(sessionID string) (*sessionState, error) {
	for {
		if err := s.loadDeferred(sessionID); err != nil {
			return nil, err
		}
		s.mu.Lock()
		st, ok := s.sessions[sessionID]
		if !ok {
			s.mu.Unlock()
			return nil, fmt.Errorf("session %s not found", sessionID)
		}
		if st.loaded {
			return st, nil
		}
		s.mu.Unlock()
	}
}

// LastActive is when work last happened in the session, or when it was
// made if none has: the time a session list shows.
func (s Session) LastActive() time.Time {
	if s.LastActiveAt != nil {
		return *s.LastActiveAt
	}
	return s.CreatedAt
}

// isWork is an event that marks work in a session: a message sent, or a
// turn ending. What the session list's time is.
func isWork(typ events.Type) bool {
	switch typ {
	case events.TypeUserMessage, events.TypeTurnDone, events.TypeTurnCancelled:
		return true
	}
	return false
}

// fillLastActive sets LastActiveAt from the log, which is what says it:
// the record's own value, if it has one, is only what some write of the
// record happened to carry. A log with no work in it leaves the record's
// value. Called with s.mu held, or before the session is in the store.
func fillLastActive(st *sessionState) {
	for i := len(st.log) - 1; i >= 0; i-- {
		if isWork(st.log[i].Type) && !st.log[i].Timestamp.IsZero() {
			at := st.log[i].Timestamp
			st.meta.LastActiveAt = &at
			return
		}
	}
}

// readLog reads a session's log from disk. A file that is not there is an
// empty log.
func readLog(path string) ([]events.Event, uint64, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("read session log: %w", err)
	}
	log, nextSeq := parseLog(data)
	return log, nextSeq, nil
}

// parseLog reads an event log into memory.
//
// Read with a Reader, not a Scanner. A Scanner has a maximum line length
// and nothing here truncates tool output, so one `cat` of a large file
// writes a line past any cap that could be chosen — and a Scanner
// reports that by stopping, which is indistinguishable from reaching the
// end of the file.
//
// The consequence was not a truncated transcript but a corrupted log.
// Every later event was dropped, nextSeq was restored below the highest
// seq actually in the file, and appends after the restart handed out
// numbers the file already contained. Two events with one seq breaks
// `since=` replay and Last-Event-ID resume for that session permanently,
// and nothing reported a problem: restore returned no error at all.
func parseLog(data []byte) ([]events.Event, uint64) {
	var log []events.Event
	var nextSeq uint64
	r := bufio.NewReader(bytes.NewReader(data))
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			var ev events.Event
			// A line that does not parse is skipped, not fatal: the last
			// line of a log whose write was interrupted is a partial one,
			// and losing it is right — losing everything after it is not.
			ok := json.Unmarshal(bytes.TrimSpace(line), &ev) == nil
			if !ok {
				ev, ok = gluedEvent(bytes.TrimSpace(line))
			}
			if ok {
				log = append(log, ev)
				if ev.Seq > nextSeq {
					nextSeq = ev.Seq
				}
			}
		}
		if err != nil {
			break // io.EOF, or a final line with no newline
		}
	}
	return log, nextSeq
}

// gluedEvent finds a whole event at the end of a line that does not parse.
// A write interrupted mid-line leaves no newline, so the first append
// after the restart lands on the end of the torn line, and that event was
// dropped with it at the start after. It begins at an `{"seq":`, the first
// field of every event; the first such place from which the rest of the
// line parses is the event. (Found by review.)
//
// Read side, not a newline written at restore: a write to a log outside a
// turn can land in a log another daemon is still appending to.
func gluedEvent(line []byte) (events.Event, bool) {
	marker := []byte(`{"seq":`)
	for at := 1; at < len(line); {
		i := bytes.Index(line[at:], marker)
		if i < 0 {
			break
		}
		at += i
		var ev events.Event
		if json.Unmarshal(line[at:], &ev) == nil && ev.Seq > 0 {
			return ev, true
		}
		at++
	}
	return events.Event{}, false
}

// Store holds all sessions in memory, optionally persisting each session's
// event log to <dir>/<sessionID>.jsonl for crash recovery.
type Store struct {
	mu       sync.Mutex
	sessions map[string]*sessionState
	dir      string // empty = no persistence
	// groups is the ordered list of group names, deciding which groups
	// exist and what order they appear in.
	groups []string
	// warnedClosed keeps the note below to one line per store.
	warnedClosed bool
	// warnedWrite does the same for a log write that failed.
	warnedWrite bool
	// onWork is OnWork's function, nil for none.
	onWork func(sessionID string)
	// writeMeta persists one session's metadata, or nil for the real
	// writeSessionMeta. Tests set it to fail on demand: making a real
	// directory unwritable needs a non-root POSIX account and behaves
	// differently on Windows, so a suite that depends on it runs
	// nowhere reliably.
	writeMeta func(dir string, meta Session) error
	// writeGroups persists the group list, or nil for writeGroupsFile.
	// Tests set it to simulate persistence failure.
	writeGroups func(dir string, groups []string) error
}

// Session logs are the conversation itself: every prompt, every reply,
// every tool result, and since compaction began recording its summary in
// full, a condensed copy of all of it in one event. They were written
// 0644 in a 0755 directory, which on a shared machine is every other
// account on it. The checkpoint blobs next door have been 0700 since they
// were added — the tighter answer was already in this package, applied to
// the copies of files and not to the conversations about them.
const (
	logDirMode  = 0o700
	logFileMode = 0o600
)

func NewStore(persistDir string) (*Store, error) {
	if persistDir != "" {
		if err := os.MkdirAll(persistDir, logDirMode); err != nil {
			return nil, fmt.Errorf("create session dir: %w", err)
		}
		// A directory that already exists keeps the mode it was made
		// with, so creating it tighter only helps a new install. Every
		// conversation written before this is in the old one.
		tightenLogs(persistDir)
	}
	return &Store{
		sessions: map[string]*sessionState{},
		dir:      persistDir,
	}, nil
}

// CreateSession creates a new session with no recorded workspace. parentID
// is empty for a top-level (user-facing) session, or set when this is a
// background task spawned by another session.
func (s *Store) CreateSession(id, parentID, agent string, visible bool) (*Session, error) {
	return s.CreateSessionIn(id, parentID, agent, "", visible)
}

// CreateSessionIn is CreateSession plus the workspace directory to stamp on
// the session — see Session.Workspace. The daemon uses this so a session
// list can show where each conversation was started.
func (s *Store) CreateSessionIn(id, parentID, agent, workspace string, visible bool) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.sessions[id]; exists {
		return nil, fmt.Errorf("session %s already exists", id)
	}

	// Nothing new starts under an archived conversation, and this one
	// check is most of the enforcement.
	//
	// Every way work begins in a session ends up here: a Task spawn, a
	// synchronous delegation, a scheduled run. Each of those could have
	// its own "is it archived" test, and each would be a check-then-act
	// with an interval an archive could land in. This shares the store's
	// mutex with Archive's write, so a child cannot be created under a
	// conversation being archived and an archive cannot slip past a
	// creation already committed. The callers keep their own checks for
	// the message they produce; this is the one that cannot be raced.
	if parentID != "" {
		if parent, ok := s.sessions[parentID]; ok && parent.meta.ArchivedAt != nil {
			return nil, fmt.Errorf("session %s is archived", parentID)
		}
	}

	meta := Session{
		ID:        id,
		ParentID:  parentID,
		Visible:   visible,
		Agent:     agent,
		Workspace: workspace,
		CreatedAt: time.Now().UTC(),
	}

	st := &sessionState{
		meta: meta,
		subs: map[int]*subscriber{},
		// Nothing to read: this conversation starts here.
		loaded: true,
	}

	if s.dir != "" {
		f, err := os.OpenFile(filepath.Join(s.dir, id+".jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, logFileMode)
		if err != nil {
			return nil, fmt.Errorf("open session log: %w", err)
		}
		st.file = f
		st.logPath = filepath.Join(s.dir, id+".jsonl")
		if err := writeSessionMeta(s.dir, meta); err != nil {
			_ = f.Close()
			return nil, err
		}
	}

	s.sessions[id] = st
	metaCopy := detach(meta)
	return &metaCopy, nil
}

// tightenLogs narrows an existing session directory and everything in it.
//
// Best effort and silent: a file somebody has deliberately opened up, or
// one owned by another account on a shared machine, is not a reason to
// refuse to start — and a store that would not open is a worse answer
// than one whose permissions are as they were.
//
// Only the modes this package writes are narrowed, and only downwards.
// os.Chmod on a file already at 0600 costs one syscall and changes
// nothing, which is the common case after the first run.
func tightenLogs(dir string) {
	if info, err := os.Stat(dir); err == nil && info.Mode().Perm()&0o077 != 0 {
		_ = os.Chmod(dir, logDirMode)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !(strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".meta.json") || name == "groups.json") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Mode().Perm()&0o077 == 0 {
			continue
		}
		_ = os.Chmod(filepath.Join(dir, name), logFileMode)
	}
}

// writeSessionMeta persists Session metadata (everything Append's jsonl
// event log doesn't capture — Agent/Title/Visible/ParentID/CreatedAt) to
// <dir>/<id>.meta.json, so a restart can reconstruct the session list and
// its per-session settings, not just replay the event log. Rewritten
// wholesale on every metadata change (CreateSession/SetAgent/SetTitle);
// small enough that this is simpler and safer than patching in place.
// The rewrite replaces the file rather than writing into it; see
// writeFileAtomic.
func writeSessionMeta(dir string, meta Session) error {
	data, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("marshal session meta: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(dir, meta.ID+".meta.json"), data); err != nil {
		return fmt.Errorf("write session meta: %w", err)
	}
	return nil
}

// The temporary file writeFileAtomic writes before renaming it into place
// is named tempPrefix, a random number, then tempSuffix. The name ends in
// ".tmp", so it matches none of the names the directory is read by:
// LoadAllFromDisk's "*.meta.json", and tightenLogs' ".jsonl", ".meta.json"
// and "groups.json". The prefix is this writer's alone; the daemon's
// handoff manifest in the same directory is ".handoff.json", written
// through ".handoff.json.tmp".
const (
	tempPrefix = ".write-"
	tempSuffix = ".tmp"
)

// writeFileAtomic replaces path with data. A restart after a crash, a kill
// or a power loss finds the old file or the new one, whole, and never a
// truncated one. os.WriteFile truncates the file and then writes it, and a
// stop between the two left a zero-length <id>.meta.json, which
// LoadAllFromDisk cannot parse and so drops the session from the list
// while its log stays on disk.
//
// The bytes go to a temporary file in path's own directory, so the rename
// stays on one filesystem. The file is flushed to the disk and closed, and
// then renamed over path, which replaces an existing file on Windows too.
// It is created at logFileMode, the mode of every file in the directory.
// Every failure removes it. A temporary file a stop leaves behind is never
// read, and removeStaleTemps deletes it at a later start.
//
// The directory is not synced: os.File.Sync on a directory fails on
// Windows. After a power loss the rename can therefore be missing, and
// path then holds the previous version, whole.
//
// The flush is the cost. It is F_FULLFSYNC on macOS, measured at about
// 4 ms a file. SetOrder writes one file per session whose place changes,
// under the store's lock: of 100 sessions, 8 ms when one card moves one
// place, and 410 ms when the last moves to the top and every place
// changes.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), tempPrefix+"*"+tempSuffix)
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Chmod(logFileMode); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		return fail(err)
	}
	if err := os.Rename(name, path); err != nil {
		return fail(err)
	}
	return nil
}

// staleTempAge is how old a temporary file must be before removeStaleTemps
// deletes it. A daemon handing itself to a newer one is still writing while
// the newer one loads, so a young temporary file can be a write in flight,
// and deleting it would fail that write's rename. A write takes
// milliseconds, so an hour is far past any write still running.
const staleTempAge = time.Hour

// removeStaleTemps deletes the temporary files writeFileAtomic left behind
// when it was stopped between creating one and renaming it. Only regular
// files named by tempPrefix and tempSuffix are removed, and only those
// older than staleTempAge. Best effort and silent, as tightenLogs is: such
// a file is never read, so one that stays costs only its few bytes.
func removeStaleTemps(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || len(name) <= len(tempPrefix)+len(tempSuffix) ||
			!strings.HasPrefix(name, tempPrefix) || !strings.HasSuffix(name, tempSuffix) {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < staleTempAge {
			continue
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// ErrSessionNotFound says the store has no session by that name. It is a
// sentinel because the difference between "no such session" and every
// other refusal is the difference between a 404 and a 400, and matching
// on the text of an error message to tell them apart breaks the first
// time a group is called something like "session".
var ErrSessionNotFound = errors.New("no such session")

// ErrPersist marks a refusal that came from the disk rather than from the
// request. The difference decides whether a caller is told to fix what it
// sent or told that the machine is in trouble, and it cannot be recovered
// from the error's shape: a marshalling failure and a full disk both come
// back as a plain error, and answering either with "bad request" sends
// somebody to check a group name that was never wrong.
var ErrPersist = errors.New("could not be written")

func writeGroupsFile(dir string, groups []string) error {
	payload := struct {
		Names []string `json:"names"`
	}{
		Names: groups,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal groups: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(dir, "groups.json"), data); err != nil {
		return fmt.Errorf("write groups: %w", err)
	}
	return nil
}

// readGroupsFile answers with the names, and with whether there was a file
// to read at all. The difference matters: a file saying there are no
// groups is a statement, and no file is the absence of one.
func readGroupsFile(dir string) (names []string, present bool, err error) {
	data, err := os.ReadFile(filepath.Join(dir, "groups.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read groups: %w", err)
	}
	var payload struct {
		Names []string `json:"names"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, true, fmt.Errorf("parse groups: %w", err)
	}
	return payload.Names, true, nil
}

// maxGroupNameRunes is the longest a group name may be, counted in
// characters rather than bytes. A name is a label in a side panel, so the
// limit is there to stop a paste of a whole paragraph, not to ration
// space — and a byte limit would ration it unevenly, refusing a Korean or
// Japanese name at a third the length of an English one.
const maxGroupNameRunes = 100

// validateGroups refuses a group list that cannot be drawn or told apart:
// an empty name, one padded with whitespace (two names that look identical
// in the panel), one carrying a control character or newline (which would
// break the row it is drawn in), one longer than maxGroupNameRunes, or a
// name used twice. Every refusal names the offending name, because the
// person who typed it is the only one who can fix it.
func validateGroups(names []string) ([]string, error) {
	result := make([]string, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, raw := range names {
		if raw == "" {
			return nil, fmt.Errorf("invalid group name %q: a group name cannot be empty", raw)
		}
		if strings.TrimSpace(raw) != raw {
			return nil, fmt.Errorf("invalid group name %q: a group name cannot start or end with a space", raw)
		}
		if utf8.RuneCountInString(raw) > maxGroupNameRunes {
			return nil, fmt.Errorf("invalid group name %q: longer than %d characters", raw, maxGroupNameRunes)
		}
		for _, r := range raw {
			if unicode.IsControl(r) {
				return nil, fmt.Errorf("invalid group name %q: contains a control character or newline", raw)
			}
		}
		if seen[raw] {
			return nil, fmt.Errorf("invalid group name %q: named twice in the same list", raw)
		}
		seen[raw] = true
		result = append(result, raw)
	}
	return result, nil
}

func (s *Store) writeGroupsLocked(groups []string) error {
	var err error
	if s.writeGroups != nil {
		err = s.writeGroups(s.dir, groups)
	} else {
		err = writeGroupsFile(s.dir, groups)
	}
	if err != nil {
		return fmt.Errorf("the group list %w: %w", ErrPersist, err)
	}
	return nil
}

// reconcileGroupsLocked clears any session group that names a group the
// list does not have, and writes the correction back. Called once, from
// LoadAllFromDisk, while nothing else can be holding the store.
func (s *Store) reconcileGroupsLocked() []string {
	var moved []string
	for id, st := range s.sessions {
		if st.meta.Group == "" || s.hasGroupLocked(st.meta.Group) {
			continue
		}
		was := st.meta.Group
		st.meta.Group = ""
		if s.dir != "" {
			if err := s.writeMetaLocked(detach(st.meta)); err != nil {
				// It keeps the name it had: the file still says so, and
				// claiming otherwise would be the store contradicting the
				// directory. The next start tries again.
				st.meta.Group = was
				continue
			}
		}
		moved = append(moved, id)
	}
	sort.Strings(moved)
	return moved
}

// groupsInUseLocked is every group name some session is in, sorted. It is
// what the group list can be rebuilt from when the file holding it cannot
// be read.
// adoptGroupsInUseLocked adds to the list every group a session is in that
// the list does not already have, and answers with the names it added. A
// name the store would refuse to create is not adopted: it cannot have
// come from this store, and reconcileGroupsLocked clears it instead.
func (s *Store) adoptGroupsInUseLocked() []string {
	var adopted []string
	for _, name := range s.groupsInUseLocked() {
		if s.hasGroupLocked(name) {
			continue
		}
		if _, err := validateGroups(append(append([]string(nil), s.groups...), name)); err != nil {
			continue
		}
		s.groups = append(s.groups, name)
		adopted = append(adopted, name)
	}
	return adopted
}

func (s *Store) groupsInUseLocked() []string {
	seen := map[string]bool{}
	var names []string
	for _, st := range s.sessions {
		if st.meta.Group != "" && !seen[st.meta.Group] {
			seen[st.meta.Group] = true
			names = append(names, st.meta.Group)
		}
	}
	sort.Strings(names)
	return names
}

func (s *Store) hasGroupLocked(name string) bool {
	for _, g := range s.groups {
		if g == name {
			return true
		}
	}
	return false
}

func (s *Store) Get(id string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[id]
	if !ok {
		return nil, fmt.Errorf("session %s not found", id)
	}
	metaCopy := detach(st.meta)
	return &metaCopy, nil
}

// writeMetaLocked persists one session's metadata through the test
// hook when one is set. Called with s.mu held, like every other path
// that touches the record.
func (s *Store) writeMetaLocked(meta Session) error {
	if s.writeMeta != nil {
		return s.writeMeta(s.dir, meta)
	}
	return writeSessionMeta(s.dir, meta)
}

// updateMetaLocked applies mutate to one session's record, persists it,
// and restores the previous record when the write fails. The file is
// the record: what a restart would restore must be what the store
// claims, so a failed write cannot leave a value behind in memory.
//
// Every single-record setter goes through here rather than each keeping
// its own rollback, which is how SetAgent shipped without one while
// Archive two screens down had it.
func (s *Store) updateMetaLocked(st *sessionState, mutate func(*Session)) (*Session, error) {
	prev := snapshotMeta(st.meta)
	mutate(&st.meta)
	if s.dir == "" {
		metaCopy := detach(st.meta)
		return &metaCopy, nil
	}
	metaCopy := detach(st.meta)
	if err := s.writeMetaLocked(metaCopy); err != nil {
		st.meta = prev
		return nil, err
	}
	return &metaCopy, nil
}

// snapshotMeta copies the record so a failed persist can put it back.
// detach covers the maps; the permission answers are pointers, and a
// plain struct copy would leave the snapshot sharing them with the live
// record, so each answer gets its own bool.
func snapshotMeta(meta Session) Session {
	out := detach(meta)
	out.Permissions = clonePermissions(meta.Permissions)
	return out
}

// clonePermissions copies each answer into a bool of its own. Kept next
// to the snapshot because that is the only caller that needs the
// pointers to be distinct rather than merely read.
func clonePermissions(p Permissions) Permissions {
	out := p
	for _, f := range []*(*bool){&out.SkipAll, &out.SkipTools, &out.ReadOutside, &out.WriteOutside} {
		if *f != nil {
			v := **f
			*f = &v
		}
	}
	return out
}

// SetAgent changes which agent a session sends future messages as —
// e.g. switching a session from "plan" to "build" mid-conversation.
// Message history is untouched; only the agent used for the *next*
// SendMessage call changes, so every send re-reads Session.Agent fresh
// instead of reusing the agent an earlier send ran as. A switch can land
// while a turn is still running, and the message queued behind it is a
// turn of its own that has to run as the current agent.
func (s *Store) SetAgent(sessionID, agent string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	return s.updateMetaLocked(st, func(m *Session) { m.Agent = agent })
}

// SetTitle renames a session — purely cosmetic (a user-facing label for
// the session picker), doesn't affect resolution or resumption, both of
// which are always by ID.
func (s *Store) SetTitle(sessionID, title string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	return s.updateMetaLocked(st, func(m *Session) { m.Title = title })
}

// SetWorkspace records dir as the session's current workspace. The daemon
// calls this when the workspace changes while this session is the open
// one, so the session list keeps naming where the conversation actually
// is, and so selecting the session later restores that directory instead
// of the one it happened to be created in.
func (s *Store) SetWorkspace(sessionID, dir string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	return s.updateMetaLocked(st, func(m *Session) { m.Workspace = dir })
}

// SetPermission records this session's own answer to one permission
// switch, or clears it (v nil) so the daemon's default applies again.
//
// Persisted with the rest of the session's metadata, so reopening a
// conversation reopens it configured the way it was left. That is the
// same promise the workspace makes, and it is the reason these are on
// the session at all: the setting describes the work, not the process.
func (s *Store) SetPermission(sessionID string, sw Switch, v *bool) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	// Validated against a throwaway first: the unknown-switch error must
	// come back with nothing mutated, and the helper below has no way
	// to report a failure to apply.
	var probe Permissions
	if !probe.set(sw, v) {
		return nil, fmt.Errorf("unknown permission switch %q", sw)
	}
	return s.updateMetaLocked(st, func(m *Session) { m.Permissions.set(sw, v) })
}

// SetEffort records this conversation's own reasoning level for one
// model, or clears it back to the profile's with "".
//
// The model is part of the key. A conversation that switches model — by
// the agent dropdown, or by a fallback nobody asked for — should find
// the answer it gave for the model it is on, not the one it gave for
// another.
//
// An empty model writes the conversation-wide value instead, which is
// what the setting was before it was per model and what still answers
// for a model with no entry of its own.
func (s *Store) SetEffort(sessionID, model, effort string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	return s.updateMetaLocked(st, func(m *Session) {
		switch {
		case model == "":
			m.Effort = effort
		case effort == "":
			delete(m.Efforts, model)
			if len(m.Efforts) == 0 {
				m.Efforts = nil
			}
			// And the conversation-wide answer that predates this, because
			// that is what would still be in force for this model after the
			// entry went: leaving it makes "back to the profile's" a request
			// that changes nothing, on exactly the conversations the field
			// exists for. It goes for the other models too, which is right —
			// it was one answer given before there were per-model ones, and
			// the person is now saying they do not want it.
			m.Effort = ""
		default:
			if m.Efforts == nil {
				m.Efforts = map[string]string{}
			}
			m.Efforts[model] = effort
		}
	})
}

// EffortFor is the level this conversation has chosen for one model, or
// "" when it has not chosen one. The per-model answer first, then the
// conversation-wide one that predates it.
func (s *Store) EffortFor(sessionID, model string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return ""
	}
	if e, ok := st.meta.Efforts[model]; ok && e != "" {
		return e
	}
	return st.meta.Effort
}

// detach is a Session with nothing shared with the one in the store.
//
// Session is copied by value everywhere it leaves this package, which
// was enough while every field was a value. Efforts is a map, and a
// value copy shares the map header: a caller ranging over a listed
// session's levels while another goroutine sets one is a data race, and
// it is not hypothetical — the daemon lists sessions on one request
// while another sets the level. Detected by the race detector on
// exactly that pair.
//
// Called with s.mu held, on every path that hands a Session out.
func detach(meta Session) Session {
	meta.Efforts = cloneEfforts(meta.Efforts)
	meta.Profiles = cloneEfforts(meta.Profiles)
	meta.MCPOff = cloneFlags(meta.MCPOff)
	return meta
}

// cloneFlags is cloneEfforts for a set. Its own function because Go
// generics would buy one line here and cost the reader a type parameter
// in a file that has none.
func cloneFlags(m map[string]bool) map[string]bool {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// SetMCPEnabled turns one MCP server on or off for a conversation.
func (s *Store) SetMCPEnabled(sessionID, server string, on bool) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	if server == "" {
		return nil, fmt.Errorf("a server has to be named")
	}
	return s.updateMetaLocked(st, func(m *Session) {
		if on {
			delete(m.MCPOff, server)
			if len(m.MCPOff) == 0 {
				m.MCPOff = nil
			}
		} else {
			if m.MCPOff == nil {
				m.MCPOff = map[string]bool{}
			}
			m.MCPOff[server] = true
		}
	})
}

// MCPOffIn is the servers this conversation has turned off.
func (s *Store) MCPOffIn(sessionID string) map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil
	}
	return cloneFlags(st.meta.MCPOff)
}

// SetSessionProfile records the profile this conversation uses for one
// agent, or clears it with "" so the agent's own applies again.
func (s *Store) SetSessionProfile(sessionID, agent, profile string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	if agent == "" {
		return nil, fmt.Errorf("a profile is chosen for an agent, and none was named")
	}
	return s.updateMetaLocked(st, func(m *Session) {
		if profile == "" {
			delete(m.Profiles, agent)
			if len(m.Profiles) == 0 {
				m.Profiles = nil
			}
		} else {
			if m.Profiles == nil {
				m.Profiles = map[string]string{}
			}
			m.Profiles[agent] = profile
		}
	})
}

// ProfileFor is the profile this conversation chose for one agent, or ""
// when it has not chosen one.
func (s *Store) ProfileFor(sessionID, agent string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return ""
	}
	return st.meta.Profiles[agent]
}

// cloneEfforts copies the map so a returned Session cannot be used to
// reach into the live one, in either direction.
func cloneEfforts(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// Delete removes one session from the store and, if persisted, deletes its
// on-disk JSONL log. It does not cascade: see DeleteTree for the operation
// a user's "delete this conversation" actually means.
// Dir is where sessions are persisted, or "" for a store that keeps
// nothing on disk. Exported for the checkpoint sidecar, which lives
// beside the logs and has to go when they do.
func (s *Store) Dir() string { return s.dir }

func (s *Store) Delete(sessionID string) error {
	s.mu.Lock()
	st, ok := s.sessions[sessionID]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("session %s not found", sessionID)
	}
	delete(s.sessions, sessionID)
	dir := s.dir
	if st.file != nil {
		_ = st.file.Close()
	}
	// Everyone still reading this session is told, the same way a
	// subscriber that falls behind is told. Otherwise they sat on a
	// stream that would never produce another event and never end,
	// holding the connection until the client itself gave up.
	for _, sub := range st.subs {
		sub.markLost()
	}
	st.subs = map[int]*subscriber{}
	s.mu.Unlock()

	if dir != "" {
		// The rewind pre-images go with the log they belong to. Left
		// behind they are unreachable — nothing but this session's own
		// events names them — and they are copies of the user's files.
		//
		// The metadata first, and every removal tried: it is what the next
		// start reads a session from. A log another process held on
		// Windows stopped the delete before it, the session was already
		// gone from this store, so a second delete said "not found", and
		// it came back at the next start. (Found by review.)
		var errs []error
		if err := os.Remove(filepath.Join(dir, sessionID+".meta.json")); err != nil && !os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("remove session meta: %w", err))
		}
		if err := os.RemoveAll(filepath.Join(dir, sessionID+".checkpoints")); err != nil && !os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("remove session checkpoints: %w", err))
		}
		if err := os.Remove(filepath.Join(dir, sessionID+".jsonl")); err != nil && !os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("remove session log: %w", err))
		}
		return errors.Join(errs...)
	}
	return nil
}

// DeleteAll removes every session in the store — visible sessions and
// background-task children alike — and their persisted files, if any.
// Unlike Delete, callers that need to refuse this while some session has
// a turn in-flight (see daemon.handleDeleteAllSessions) must check that
// themselves first; DeleteAll itself has no such guard.
func (s *Store) DeleteAll() error {
	s.mu.Lock()
	ids := make([]string, 0, len(s.sessions))
	for id := range s.sessions {
		ids = append(ids, id)
	}
	s.mu.Unlock()

	for _, id := range ids {
		// Gone already is gone: a delete of one conversation can be under
		// way beside this. Stopped at it, the rest stayed.
		if err := s.Delete(id); err != nil && !strings.Contains(err.Error(), "not found") {
			return fmt.Errorf("delete session %s: %w", id, err)
		}
	}
	return nil
}

// Descendants returns every session below sessionID, deepest first.
//
// Deepest first because that is the order they can be removed in: a
// caller walking the result and deleting as it goes never removes a
// parent before the children that name it, so a walk interrupted halfway
// leaves a tree with a root rather than a set of orphans.
func (s *Store) Descendants(sessionID string) []string {
	byParent := map[string][]string{}
	s.mu.Lock()
	for id, st := range s.sessions {
		if st.meta.ParentID != "" {
			byParent[st.meta.ParentID] = append(byParent[st.meta.ParentID], id)
		}
	}
	s.mu.Unlock()

	var out []string
	var walk func(string)
	seen := map[string]bool{sessionID: true}
	walk = func(id string) {
		for _, child := range byParent[id] {
			// A cycle cannot happen through CreateSession, which only
			// ever names an existing parent, but a store rehydrated from
			// files on disk is only as well-formed as the files.
			if seen[child] {
				continue
			}
			seen[child] = true
			walk(child)
			out = append(out, child)
		}
	}
	walk(sessionID)
	return out
}

// DeleteTree removes sessionID and every session below it.
//
// This is what deleting a conversation means. A background task runs in a
// session of its own, invisible and unlisted, and deleting only the one
// the user can see left every one of those behind: a log file and a
// metadata entry per task, unreachable through any list, accumulating one
// per delete. Callers that need to stop the work first must do so before
// calling this; the store only owns the records.
//
// Children go first, so an interruption leaves a reachable tree rather
// than orphans, and a child that has already gone is not an error.
func (s *Store) DeleteTree(sessionID string) error {
	for _, id := range s.Descendants(sessionID) {
		if err := s.Delete(id); err != nil && !strings.Contains(err.Error(), "not found") {
			return fmt.Errorf("delete child session %s: %w", id, err)
		}
	}
	return s.Delete(sessionID)
}

// ListVisible returns all top-level (visible:true) sessions that are not
// archived — i.e. the ones a user picks from when resuming, not
// background tasks and not the ones put away — newest first.
func (s *Store) ListVisible() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Session
	for _, st := range s.sessions {
		if st.meta.Visible && st.meta.ArchivedAt == nil {
			out = append(out, detach(st.meta))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		// Hand-placed sessions keep the position they were dragged to;
		// everything else stays newest-first. Unplaced sessions sort above
		// placed ones (Order 0), so a session created after the list was
		// arranged appears at the top instead of below an arrangement it
		// was never part of.
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// SetOrder places the given sessions in the panel, in the order given.
//
// Every visible session is renumbered, not just the ones named: a partial
// order is one where two sessions can hold the same position, and the
// tie-break behind it is creation time, which is the very thing dragging is
// overriding. Unknown ids are an error rather than a silent skip — a client
// asking to arrange a session that no longer exists is out of date, and its
// idea of the order is not one to write down.
func (s *Store) SetOrder(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	at := make(map[string]int, len(ids))
	for i, id := range ids {
		st, ok := s.sessions[id]
		if !ok {
			return fmt.Errorf("session %s not found", id)
		}
		if st.meta.ArchivedAt != nil {
			// Its own message, because the fix is its own: retrieve it,
			// rather than wonder why a conversation you can see is "not in
			// the session list".
			return fmt.Errorf("session %s is archived", id)
		}
		if !st.meta.Visible {
			return fmt.Errorf("session %s is not in the session list", id)
		}
		at[id] = i + 1
	}

	// Anything visible the client did not mention keeps its relative place
	// after the ones it did, rather than jumping to the top: it is a
	// session that appeared between the drag and this request, and moving
	// it under the user's hands is the one thing a reorder must not do.
	var rest []Session
	for id, st := range s.sessions {
		if st.meta.Visible && st.meta.ArchivedAt == nil && at[id] == 0 {
			rest = append(rest, st.meta)
		}
	}
	sort.Slice(rest, func(i, j int) bool {
		if rest[i].Order != rest[j].Order {
			return rest[i].Order < rest[j].Order
		}
		return rest[i].CreatedAt.After(rest[j].CreatedAt)
	})
	for i, meta := range rest {
		at[meta.ID] = len(ids) + i + 1
	}

	// Snapshot first: a write can fail partway down the list, after the
	// files of the sessions before it were rewritten. Memory goes back,
	// and so do those files, so the store and the directory agree and a
	// restart shows the list this call found. They used to stay
	// rewritten, and the list a restart showed was half arranged while
	// the store had claimed the old one.
	//
	// A file that will not go back either keeps the new place, in memory
	// as on disk, and the error names it. Claiming the old place for it
	// would last only until the next restart.
	//
	// A session already at its place is not written again. Its file holds
	// that place: a write replaces the file whole or leaves it as it was,
	// and memory follows the file whenever a write fails. Every write is a
	// flush to the disk (see writeFileAtomic), so a drag past one
	// neighbour writes two files, not one per visible session.
	prev := make(map[string]int, len(at))
	for id := range at {
		prev[id] = s.sessions[id].meta.Order
	}
	var written []string
	for id, pos := range at {
		st := s.sessions[id]
		if st.meta.Order == pos {
			continue
		}
		st.meta.Order = pos
		if s.dir == "" {
			continue
		}
		if err := s.writeMetaLocked(st.meta); err != nil {
			for rid, order := range prev {
				s.sessions[rid].meta.Order = order
			}
			var kept []string
			var keptErr error
			for _, wid := range written {
				if perr := s.writeMetaLocked(s.sessions[wid].meta); perr != nil {
					s.sessions[wid].meta.Order = at[wid]
					kept = append(kept, wid)
					if keptErr == nil {
						keptErr = perr
					}
				}
			}
			if len(kept) == 0 {
				return err
			}
			sort.Strings(kept)
			return fmt.Errorf("%w; the earlier order could not be put back either, so the new place stays on disk and in the list for %s: %w", err, strings.Join(kept, ", "), keptErr)
		}
		written = append(written, id)
	}
	return nil
}

// AllSessions returns every session regardless of Visible — unlike
// ListVisible, this also includes background-task child sessions. Used by
// callers that need to rehydrate every session's in-memory state (e.g.
// agent.Loop's conversation history) after a restart, not just the ones a
// user would pick from.
func (s *Store) AllSessions() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, 0, len(s.sessions))
	for _, st := range s.sessions {
		out = append(out, detach(st.meta))
	}
	return out
}

// Children returns sessions spawned by parentID (background tasks).
func (s *Store) Children(parentID string) []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Session
	for _, st := range s.sessions {
		if st.meta.ParentID == parentID {
			out = append(out, detach(st.meta))
		}
	}
	return out
}

// Append adds an event to the session's log, persists it if configured, and
// fans it out to live subscribers. Returns the stored event with its seq.
func (s *Store) Append(sessionID string, typ events.Type, data map[string]any) (events.Event, error) {
	// Before the lock, and before nextSeq is read: a deferred log is the
	// one place that number is written down, and appending without it
	// hands out seq 1 to a session whose file already ends at 6,000.
	// A log that cannot be read refuses the append rather than
	// corrupting the file with a sequence number it cannot know.
	st, err := s.lockLoaded(sessionID)
	if err != nil {
		return events.Event{}, err
	}

	ev := events.Event{
		Seq:       st.nextSeq + 1,
		Session:   sessionID,
		Type:      typ,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}
	// Encoded before anything is taken: an event the log cannot hold is
	// refused, where it used to be kept in memory, reported appended,
	// and gone at the next start. (Found by review.)
	var line []byte
	if st.file != nil {
		b, err := json.Marshal(ev)
		if err != nil {
			s.mu.Unlock()
			return events.Event{}, fmt.Errorf("session %s: %s event cannot be written to the log: %w", sessionID, typ, err)
		}
		line = append(b, '\n')
	}
	st.nextSeq++
	// Written under the same lock that handed out the seq, which is what
	// makes the file's order the log's order.
	//
	// Outside it, two appends could take seq N and N+1 and then reach the
	// file in the opposite order — routine rather than exotic: a
	// background task writes task.status to its parent while that parent's
	// turn is streaming deltas. Measured at ~55 inverted lines per 200
	// concurrent appends. Restoring reads the file in file order, so the
	// in-memory log came back out of sequence and every seq-based lookup
	// after it — `since=`, Last-Event-ID resume, the tail cut — was
	// working against an unsorted list.
	//
	// It also closes the window where Delete could close the file between
	// the unlock and the write, since Delete takes this same lock.
	//
	// The cost is a small buffered write inside the lock. The fanout to
	// subscribers below already runs here, and nothing in this function
	// waits on anything but memory and one Write syscall.
	//
	// Before the log and the fanout, because what they are given depends
	// on it: a tool's images go to the file only once they are on it.
	if st.file != nil {
		// A write that fails (a full disk) keeps the event in memory, as
		// a closed log does, and says so once. (Found by review.)
		if _, err := st.file.Write(line); err != nil {
			if !s.warnedWrite {
				s.warnedWrite = true
				fmt.Fprintf(os.Stderr, "session %s: the log could not be written (%v); events from here on may be only in memory\n", sessionID, err)
			}
		} else if thin, ok := thinImages(ev); ok {
			ev, st.hasImages = thin, true
		}
	} else if s.dir != "" && !s.warnedClosed {
		// A store with a directory whose session has no file is a session
		// whose log was closed under a writer that is still going. That
		// used to be impossible; a handoff made it possible, and the
		// silence made it invisible — a model's whole reply went to a nil
		// handle and the conversation came back next start ending at the
		// user's message.
		//
		// Once per store, because if it happens at all it happens for
		// every delta of every remaining turn, and one line is the signal.
		s.warnedClosed = true
		fmt.Fprintf(os.Stderr,
			"session %s: the log was closed while this conversation was still being written; "+
				"events from here on are only in memory\n", sessionID)
	}
	if st.whole != nil {
		// Kept whole until the histories are rebuilt from it.
		st.whole = append(st.whole, events.Event{Seq: ev.Seq, Session: ev.Session, Type: ev.Type, Timestamp: ev.Timestamp, Data: data})
	}
	st.log = append(st.log, ev)
	if typ == events.TypeMessagePartEnd {
		st.log, st.joined = collapseReply(st.log, st.joined)
	}
	work := isWork(typ)
	if work {
		at := ev.Timestamp
		st.meta.LastActiveAt = &at
	}

	// Delivered while still holding the lock. The sends are
	// non-blocking, so this cannot stall behind a slow reader, and it
	// removes the window in which unsubscribe could close a channel
	// between the snapshot and the send — a send on a closed channel is a
	// panic, and this one would take the daemon down.
	for _, sub := range st.subs {
		select {
		case sub.ch <- ev:
		default:
			// The reader is behind. Still do not block the writer — a
			// stalled browser tab must not hold up the model — but do not
			// pretend nothing happened either: this event is gone for
			// this subscriber, and every event carries meaning it cannot
			// reconstruct. Telling it costs one reconnect and a replay
			// from the log; not telling it costs the rest of the turn.
			sub.markLost()
		}
	}
	onWork := s.onWork
	s.mu.Unlock()

	if work && onWork != nil {
		onWork(sessionID)
	}
	return ev, nil
}

// OnWork sets what is told, after the event is in the log, when work
// happens in a session (a message sent, a turn ended): the daemon tells
// its clients the session's new time. Called outside the store's lock,
// on the goroutine that appended.
func (s *Store) OnWork(fn func(sessionID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onWork = fn
}

// Broadcast fans an event out to a session's live subscribers without
// recording it: no seq, no place in the log, nothing written to disk.
//
// For things that are only true right now — the live tokens-per-second
// readout is the case this exists for. Such an event fires once a second
// during a long generation, and appending it would grow the log (and the
// file behind it) by hundreds of entries that say nothing about what was
// said, and would replay as a burst of stale numbers on reconnect.
//
// Seq stays 0, which is how the SSE layer knows not to give it an `id:`
// line: a transient event must never become the Last-Event-ID a browser
// resumes the real log from.
func (s *Store) Broadcast(sessionID string, typ events.Type, data map[string]any) {
	s.mu.Lock()
	st, ok := s.sessions[sessionID]
	if !ok {
		s.mu.Unlock()
		return
	}
	ev := events.Event{
		Session:   sessionID,
		Type:      typ,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}
	for _, sub := range st.subs {
		select {
		case sub.ch <- ev:
		default:
			// Dropping a transient event costs nothing and must NOT count
			// as falling behind: another one is along in a second, it
			// carries no history, and tearing down a working stream over
			// a missed tokens-per-second reading would be absurd.
		}
	}
	s.mu.Unlock()
}

// Events returns all events with seq > since, for catch-up on
// (re)connection.
func (s *Store) Events(sessionID string, since uint64) ([]events.Event, error) {
	st, err := s.lockLoaded(sessionID)
	if err != nil {
		return nil, err
	}
	defer s.mu.Unlock()
	var out []events.Event
	// A finished reply whose fragments are held as one delta, numbered at
	// or before since, with fragments after it: the reader is owed those,
	// as one delta where the first of them was (events.Rest). That is what
	// it was sent when the log held every fragment, and it opens the reply
	// above the calls it asked for.
	var rest *events.Event
	for i, ev := range st.log {
		if ev.Seq > since {
			if rest != nil && ev.Seq > rest.Seq {
				out, rest = append(out, *rest), nil
			}
			out = append(out, ev)
			continue
		}
		if frags, ok := st.joined[i]; ok {
			if r, ok := events.Rest(ev, frags, since); ok {
				if rest != nil {
					out = append(out, *rest)
				}
				rest = &r
			}
		}
	}
	if rest != nil {
		out = append(out, *rest)
	}
	return out, nil
}

// EventsWhole is Events(sessionID, 0) with the images tools gave back,
// for what rebuilds a model's history from the log or copies it: a
// restart, a retrieve, a rewind, a redo, a fork. The log in memory keeps
// only their kind (thinImages), so the images are read from the file and
// put back on the results they belong to (WithImages).
func (s *Store) EventsWhole(sessionID string) ([]events.Event, error) {
	st, err := s.lockLoaded(sessionID)
	if err != nil {
		return nil, err
	}
	if st.whole != nil {
		defer s.mu.Unlock()
		return slices.Clone(st.whole), nil
	}
	evs := slices.Clone(st.log)
	s.mu.Unlock()
	return s.WithImages(sessionID, evs)
}

// WithImages is evs, events of sessionID's log, with the images tools gave
// back put back from the file: for a caller that took the events under a
// lock of its own and reads the file outside it. Only tool results' lines
// are parsed, and each image is decoded once, straight to its bytes.
func (s *Store) WithImages(sessionID string, evs []events.Event) ([]events.Event, error) {
	s.mu.Lock()
	st, ok := s.sessions[sessionID]
	if !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	path, thin := st.logPath, st.hasImages
	s.mu.Unlock()
	if !thin || path == "" {
		return evs, nil
	}
	images, err := readToolImages(path)
	if err != nil {
		return nil, err
	}
	evs = slices.Clone(evs)
	for i, ev := range evs {
		// Only a result whose images were left on the file.
		if _, listed := ev.Data["images"].([]any); ev.Type != events.TypeToolEnd || !listed {
			continue
		}
		id, _ := ev.Data["tool_use_id"].(string)
		k := toolImagesKey{ev.Seq, id}
		if q := images[k]; len(q) > 0 {
			if len(q[0]) > 0 {
				ev.Data = maps.Clone(ev.Data)
				ev.Data["images"] = q[0]
				evs[i] = ev
			}
			images[k] = q[1:]
		}
	}
	return evs, nil
}

// toolImagesKey is a tool result in a log: its seq, and the call it
// answers, for a damaged log that repeats a seq.
type toolImagesKey struct {
	seq uint64
	id  string
}

// readToolImages is the images of every tool result in the log file at
// path that lists any, by result, in the order the file has them: a
// damaged log can repeat a seq and a call's id both, so a result that
// lists images and has no bytes for them keeps its place, empty. A line
// that does not parse is read as parseLog reads it: the event glued onto
// its end, or none. An image with no bytes is not one: a fork of a log
// whose images could not be put back copies their kind alone. A file that
// is not there is an error, as any other: the images are in it, and
// nowhere else.
func readToolImages(path string) (map[toolImagesKey][][]events.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read session log: %w", err)
	}
	type result struct {
		Seq  uint64      `json:"seq"`
		Type events.Type `json:"type"`
		Data struct {
			ID     string         `json:"tool_use_id"`
			Images []events.Image `json:"images"`
		} `json:"data"`
	}
	out := map[toolImagesKey][][]events.Image{}
	for len(data) > 0 {
		line := data
		if n := bytes.IndexByte(data, '\n'); n >= 0 {
			line, data = data[:n], data[n+1:]
		} else {
			data = nil
		}
		if !bytes.Contains(line, []byte(`"tool.end"`)) || !bytes.Contains(line, []byte(`"images"`)) {
			continue
		}
		line = bytes.TrimSpace(line)
		var ev result
		if json.Unmarshal(line, &ev) != nil {
			// Glued: see gluedEvent.
			ev = result{}
			marker := []byte(`{"seq":`)
			for at := 1; at < len(line); at++ {
				i := bytes.Index(line[at:], marker)
				if i < 0 {
					break
				}
				at += i
				if json.Unmarshal(line[at:], &ev) == nil && ev.Seq > 0 {
					break
				}
				ev = result{}
			}
		}
		if ev.Type != events.TypeToolEnd || len(ev.Data.Images) == 0 {
			continue
		}
		imgs := slices.DeleteFunc(ev.Data.Images, func(img events.Image) bool { return len(img.Data) == 0 })
		k := toolImagesKey{ev.Seq, ev.Data.ID}
		out[k] = append(out[k], imgs)
	}
	return out, nil
}

// thinImages is a tool result without the bytes of the images it gave
// back: their kind is kept, as [{"media_type"}], and the images
// themselves are on the log file and in the model's history. A
// screenshot is about half a megabyte, and the log in memory held every
// one a conversation had taken: 124 MB of them, read back at every start,
// in the conversations open on one computer. Nothing reads them from
// here: clients draw a tool's result from its text, and what needs the
// images reads the file (EventsWhole). The images a person attaches to a
// message stay, because the transcript draws them.
func thinImages(ev events.Event) (events.Event, bool) {
	if ev.Type != events.TypeToolEnd {
		return ev, false
	}
	var kinds []any
	heavy := false
	switch imgs := ev.Data["images"].(type) {
	case []events.Image:
		for _, img := range imgs {
			kinds = append(kinds, map[string]any{"media_type": img.MediaType})
			heavy = heavy || len(img.Data) > 0
		}
	case []any:
		for _, it := range imgs {
			m, _ := it.(map[string]any)
			mt, _ := m["media_type"].(string)
			kinds = append(kinds, map[string]any{"media_type": mt})
			d, _ := m["data"].(string)
			heavy = heavy || d != ""
		}
	}
	if !heavy {
		return ev, false
	}
	ev.Data = maps.Clone(ev.Data)
	ev.Data["images"] = kinds
	return ev, true
}

// collapseReply is log with the fragments of the reply that just ended, the
// last event, collapsed as a replay collapses them
// (events.CollapseFinishedDeltas): every delta of a finished reply is in
// its end whole, and each was held as an event of its own, 450 bytes for a
// few characters, for as long as the conversation was open. Reply by reply
// here gives what the whole log gives when it is read back, since nothing
// carries over a reply's end. The file keeps every fragment. joined takes
// the fragments of the delta kept, if one is.
func collapseReply(log []events.Event, joined map[int][]events.Fragment) ([]events.Event, map[int][]events.Fragment) {
	from := len(log) - 1
	for from > 0 && log[from-1].Type != events.TypeMessagePartEnd {
		from--
	}
	kept, frags := events.CollapseKeepingFragments(log[from:])
	for i, f := range frags {
		if joined == nil {
			joined = map[int][]events.Fragment{}
		}
		joined[from+i] = f
	}
	if len(kept) == len(log)-from {
		return log, joined
	}
	n := from + copy(log[from:], kept)
	clear(log[n:])
	return log[:n], joined
}

// collapseLog is a log read from its file as it is held in memory: the
// fragments of its finished replies collapsed (collapseReply), and what
// each delta kept stands for. In an array of its own size, not the one
// sized for every fragment.
func collapseLog(log []events.Event) ([]events.Event, map[int][]events.Fragment) {
	kept, frags := events.CollapseKeepingFragments(log)
	if len(kept) == len(log) {
		return log, frags
	}
	return slices.Clone(kept), frags
}

// thinLog is log with thinImages applied, and whether it changed anything.
func thinLog(log []events.Event) ([]events.Event, bool) {
	changed := false
	for i, ev := range log {
		if thin, ok := thinImages(ev); ok {
			log[i], changed = thin, true
		}
	}
	return log, changed
}

// EventsOnce is Events(sessionID, 0) for a reader passing over logs nobody
// has open. A log that is not in memory, an archived conversation's, is
// read from its file and left there. Events keeps what it reads, so adding
// up the usage of every conversation once brought the whole shelf into
// memory for as long as the daemon ran.
func (s *Store) EventsOnce(sessionID string) ([]events.Event, error) {
	s.mu.Lock()
	st, ok := s.sessions[sessionID]
	if !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	if st.loaded || st.logPath == "" {
		defer s.mu.Unlock()
		return slices.Clone(st.log), nil
	}
	path := st.logPath
	s.mu.Unlock()
	log, _, err := readLog(path)
	return log, err
}

// EventsBack calls visit with sessionID's events, newest first, until
// visit returns false or the log runs out. It answers a question about
// the end of a log, such as what happened since the last message, without
// copying the whole log the way Events does. visit runs with the store
// locked and must not call back into it.
func (s *Store) EventsBack(sessionID string, visit func(events.Event) bool) error {
	st, err := s.lockLoaded(sessionID)
	if err != nil {
		return err
	}
	defer s.mu.Unlock()
	for i := len(st.log) - 1; i >= 0; i-- {
		if !visit(st.log[i]) {
			return nil
		}
	}
	return nil
}

// LastSeq is the seq of the last event appended to sessionID's log, 0 for
// a log with none. Every event appended after this returns has a larger
// seq, within this process: see the note on another daemon appending to
// the same log in internal/daemon/sse.go.
func (s *Store) LastSeq(sessionID string) (uint64, error) {
	st, err := s.lockLoaded(sessionID)
	if err != nil {
		return 0, err
	}
	defer s.mu.Unlock()
	return st.nextSeq, nil
}

// Subscribe returns a channel of live events, a channel closed if this
// subscriber ever misses one, and an unsubscribe func.
//
// Callers should first call Events(since) to catch up, then Subscribe to
// avoid missing events in the gap.
//
// The middle return value is the part that has to be honoured. Delivery
// is best effort — a reader that stops reading must never stall the
// model — so an event can be dropped, and a dropped event is not
// recoverable from the stream itself. When that channel closes, the only
// correct response is to stop trusting this stream: drop it, and catch
// up with Events(since) on a fresh one. Ignoring it means showing a
// conversation with a hole in it, and quite possibly missing the event
// that says the turn ended.
func (s *Store) Subscribe(sessionID string) (<-chan events.Event, <-chan struct{}, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, nil, nil, fmt.Errorf("session %s not found", sessionID)
	}

	id := st.nextSubID
	st.nextSubID++
	// A generous buffer, because every token of model output is one event
	// and 64 of them is well under a second of a local model talking. The
	// lost signal below is the correctness guarantee; this is what keeps
	// it from firing during ordinary use.
	sub := &subscriber{ch: make(chan events.Event, 4096), lost: make(chan struct{})}
	st.subs[id] = sub

	unsub := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(st.subs, id)
		close(sub.ch)
	}
	return sub.ch, sub.lost, unsub, nil
}

// LoadAllFromDisk restores every session found in dir (one <id>.meta.json +
// <id>.jsonl pair each) into a fresh, persisting Store — e.g. at daemon
// startup, so a restart doesn't wipe the session list the way a bare
// NewStore(dir) would. A directory with no sessions yet (or that doesn't
// exist) just yields an empty, working Store, same as NewStore.
//
// A <id>.jsonl with no matching <id>.meta.json (a log from before this
// sidecar file existed, or one that failed to write) is skipped with a
// warning appended to the returned slice rather than failing the whole
// restore — one corrupt session shouldn't take every other session down
// with it.
// Reload replaces what this store holds for one session with what is on
// disk, and tells anyone streaming it to reconnect.
//
// For the moment a session changes hands between two processes. A
// daemon handing itself to a newer version keeps writing the sessions
// whose turns it is still finishing, and the new daemon loaded those
// sessions at startup, before the last of that writing happened: its
// copy of the log is short and its next sequence number is stale, and
// the first event it appended would collide with one already on disk.
// So the new daemon does not touch such a session until the old one has
// released it, and then reads it again rather than trusting the copy.
//
// Subscribers are told the way a lagging one is told, because the log
// they were reading is being replaced under them; they reconnect from
// their last sequence and replay from the fresh copy.
//
// The fresh copy is opened and read first, and put in place of the old
// one in a single step, so the session is in the store and whole
// throughout. It used to be deleted and then added back, and anything
// that looked in between was told it did not exist: a send got 404, and
// a client opening the session or listing sessions did not find it. Put
// in unread, as startup does, it was there and empty: a caller that had
// checked the old copy just before it was replaced read no events, or
// appended one numbered from one into a file that went past it. A copy
// that cannot be opened or read leaves the old one in place.
//
// And one that is behind by the time it is ready is read again. A write
// here while the file was being read went to the old copy and the file,
// so the fresh copy lacks it and would hand its sequence number out a
// second time. A takeover keeps this daemon's writers out of the session
// until the read is done, so this is the case that should not happen; a
// session that goes on changing is reported rather than corrupted.
func (s *Store) Reload(id string) error {
	if s.dir == "" {
		return nil
	}
	for range reloadAttempts {
		s.mu.Lock()
		before := s.sessions[id]
		var mark uint64
		if before != nil {
			mark = before.nextSeq
		}
		s.mu.Unlock()

		fresh, err := openOne(s.dir, id)
		if err != nil {
			return err
		}
		var log []events.Event
		if log, fresh.nextSeq, err = readLog(fresh.logPath); err != nil {
			_ = fresh.file.Close()
			return err
		}
		fresh.log, fresh.hasImages = thinLog(log)
		fresh.log, fresh.joined = collapseLog(fresh.log)
		fresh.loaded = true
		fillLastActive(fresh)

		s.mu.Lock()
		if cur := s.sessions[id]; cur != before || (cur != nil && cur.nextSeq != mark) {
			s.mu.Unlock()
			_ = fresh.file.Close()
			continue
		}
		if before != nil {
			if before.file != nil {
				_ = before.file.Close()
			}
			for _, sub := range before.subs {
				sub.markLost()
			}
		}
		s.sessions[id] = fresh
		s.mu.Unlock()
		return nil
	}
	return fmt.Errorf("session %s: %w", id, ErrReloadRaced)
}

// reloadAttempts is how many times Reload reads a session that changes
// while it is read before it gives up.
const reloadAttempts = 3

// ErrReloadRaced says a session kept being written while Reload read it.
var ErrReloadRaced = errors.New("kept changing while it was re-read")

// EndAllStreams tells every subscriber of every session to reconnect.
//
// A process that has stopped serving cannot hold streams open, and the
// streams cannot simply be cut: a client reads a cut connection as the
// daemon being gone and shows a reply that stops halfway. Marking each
// lost is the signal the clients already handle — reconnect from the
// last sequence and replay — and once the new daemon is on the port,
// that reconnect lands on it.
func (s *Store) EndAllStreams() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.sessions {
		for _, sub := range st.subs {
			sub.markLost()
		}
		st.subs = map[int]*subscriber{}
	}
}

// Close releases every session's log file and ends every stream.
//
// Two callers, for the same Windows reason: an open file cannot be
// deleted there. A test needs it so the temporary directory holding a
// store's logs can be removed. A daemon needs it when it retires — the
// comment here used to say a daemon never did, which was true only while
// one daemon existed at a time. After a handoff the retiring one goes on
// living (it is the window, or the terminal the TUI is in) and every log
// it still holds open is one the successor cannot delete. See
// daemon.Retire.
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.sessions {
		for _, sub := range st.subs {
			sub.markLost()
		}
		st.subs = map[int]*subscriber{}
		if st.file != nil {
			_ = st.file.Close()
			st.file = nil
		}
	}
}

func LoadAllFromDisk(dir string) (*Store, []error, error) {
	s, err := NewStore(dir)
	if err != nil {
		return nil, nil, err
	}
	if dir == "" {
		return s, nil, nil
	}
	removeStaleTemps(dir, time.Now())

	// Listed, not globbed: a "[" in the directory's own path is pattern
	// syntax to Glob, and a store under "proj[1]" loaded no session at
	// all. (Found by review.)
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, fmt.Errorf("list session metadata: %w", err)
	}
	var metaFiles []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".meta.json") {
			metaFiles = append(metaFiles, filepath.Join(dir, e.Name()))
		}
	}

	// Two passes, and the order is the point. A background task's session
	// carries no archived flag of its own — Archive refuses anything that
	// is not a conversation — so whether its log is wanted depends on a
	// parent that the glob may not have reached yet. So every metadata
	// file is read first, the shelved set is computed from the parent
	// links that gives us, and only then are the logs read.
	var warnings []error
	for _, metaPath := range metaFiles {
		id := strings.TrimSuffix(filepath.Base(metaPath), ".meta.json")
		if err := s.restoreOne(dir, id); err != nil {
			warnings = append(warnings, fmt.Errorf("session %s: %w", id, err))
		}
	}
	// The group list, and then the one reconciliation that keeps every
	// later read honest.
	//
	// A session records its group by name, so the list and the sessions
	// are two records of the same thing and either can be behind. The list
	// read here is therefore the file's names *plus* any name a session is
	// still in — because the only ways those differ are a call that was
	// half written and a file that was lost or edited, and in every one of
	// them the memberships are the better evidence. Adding to the list
	// costs a group that should have gone still being there, which anyone
	// can delete again; the other direction costs an arrangement somebody
	// made by hand, which nothing can give back.
	//
	// What is still corrected, once, before anything can read it, is a
	// session naming something that could never be a group — a name a
	// hand-edited file put there that the store would refuse to create.
	// That cannot be adopted, so it is cleared.
	savedGroups, listPresent, readErr := readGroupsFile(dir)
	listErr := readErr
	if listErr == nil {
		if validGroups, err := validateGroups(savedGroups); err != nil {
			listErr = err
		} else {
			s.groups = validGroups
		}
	}
	adopted := s.adoptGroupsInUseLocked()
	s.reconcileGroupsLocked()
	switch {
	case listErr != nil && len(adopted) > 0:
		warnings = append(warnings, fmt.Errorf("groups: %w; rebuilt the list from the %d group(s) the sessions are in: the order they were drawn in is lost, and any group that was empty is gone", listErr, len(adopted)))
	case listErr != nil:
		warnings = append(warnings, fmt.Errorf("groups: %w", listErr))
	case !listPresent && len(adopted) > 0:
		warnings = append(warnings, fmt.Errorf("groups: there is no groups.json, but %d group(s) are still named by sessions (%s); the list was rebuilt from them, so the order they were drawn in is lost", len(adopted), strings.Join(adopted, ", ")))
	case len(adopted) > 0:
		warnings = append(warnings, fmt.Errorf("groups: %d group(s) named by sessions were missing from groups.json (%s) and have been put back; a group change was probably interrupted partway", len(adopted), strings.Join(adopted, ", ")))
	}
	shelved := s.ShelvedIDs()
	s.mu.Lock()
	var toRead []*sessionState
	for id, st := range s.sessions {
		if !shelved[id] {
			toRead = append(toRead, st)
		}
	}
	s.mu.Unlock()
	for _, st := range toRead {
		if err := s.readLog(st); err != nil {
			warnings = append(warnings, err)
		}
	}
	return s, warnings, nil
}

// ShelvedIDs is every session that is archived or sits under one.
//
// A conversation is put away with everything that ran inside it, and
// only the conversation carries the flag: its background tasks and its
// scheduled runs are separate sessions, invisible, each with a log as
// long as the work it did. Anything that treats a shelved conversation
// as cold has to treat those the same way or it is reading the larger
// half of what it meant to leave alone.
//
// The walk is up, from each session towards its root, and capped: a
// parent link that somehow forms a cycle must not hang the daemon at
// startup. Nothing legitimate nests more than a few deep.
func (s *Store) ShelvedIDs() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	archived := make(map[string]bool)
	parent := make(map[string]string, len(s.sessions))
	for id, st := range s.sessions {
		if st.meta.ArchivedAt != nil {
			archived[id] = true
		}
		parent[id] = st.meta.ParentID
	}
	shelved := make(map[string]bool, len(archived))
	const maxDepth = 16
	for id := range s.sessions {
		at := id
		for hop := 0; at != "" && hop < maxDepth; hop++ {
			if archived[at] {
				shelved[id] = true
				break
			}
			at = parent[at]
		}
	}
	return shelved
}

// readLog fills a session's events from the file recorded on it.
func (s *Store) readLog(st *sessionState) error {
	if st.logPath == "" {
		s.mu.Lock()
		st.loaded = true
		s.mu.Unlock()
		return nil
	}
	data, err := os.ReadFile(st.logPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("session %s: read session log: %w", st.meta.ID, err)
	}
	var log []events.Event
	var nextSeq uint64
	if err == nil {
		log, nextSeq = parseLog(data)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !st.loaded {
		whole := slices.Clone(log)
		st.log, st.hasImages = thinLog(log)
		st.log, st.joined = collapseLog(st.log)
		if st.hasImages {
			st.whole = whole
		}
		st.nextSeq = nextSeq
		st.loaded = true
		fillLastActive(st)
	}
	return nil
}

// ForgetWhole lets go of the logs as the start read them, once the
// histories have been rebuilt from them. See sessionState.whole.
func (s *Store) ForgetWhole() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.sessions {
		st.whole = nil
	}
}

// PutAway lets go of every log that has a file to come back from, as
// Archive does for one conversation. It is for a store whose daemon has
// handed its sessions to another: that daemon stays in its process (the
// window, or the terminal the TUI is in) for as long as the process runs,
// with a copy of every conversation that nothing reads again. A read
// after this reads the file, as it does for a conversation on the shelf.
func (s *Store) PutAway() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.sessions {
		if st.logPath != "" {
			st.log, st.whole, st.joined = nil, nil, nil
			st.loaded = false
		}
	}
}

// restoreOne loads one session's metadata into s, opening its jsonl file
// in append mode so future Append calls continue the same file. The
// events themselves are read later; see LoadAllFromDisk.
func (s *Store) restoreOne(dir, id string) error {
	st, err := openOne(dir, id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.sessions[id] = st
	s.mu.Unlock()
	return nil
}

// openOne reads one session's metadata and opens its log for appending,
// for restoreOne and Reload to put in the store.
func openOne(dir, id string) (*sessionState, error) {
	metaData, err := os.ReadFile(filepath.Join(dir, id+".meta.json"))
	if err != nil {
		return nil, fmt.Errorf("read meta: %w", err)
	}
	var meta Session
	if err := json.Unmarshal(metaData, &meta); err != nil {
		return nil, fmt.Errorf("parse meta: %w", err)
	}
	if meta.ID == "" {
		meta.ID = id
	}

	f, err := os.OpenFile(filepath.Join(dir, id+".jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, logFileMode)
	if err != nil {
		return nil, fmt.Errorf("open session log: %w", err)
	}

	// The events are not read here. Whether they are wanted at all
	// depends on whether this session is under a conversation somebody
	// put away, and that is not knowable until every metadata file has
	// been read — see LoadAllFromDisk, which reads the logs of everything
	// outside the shelved set as soon as it can answer that, and
	// loadDeferred, which reads the rest on the first request for them.
	return &sessionState{
		meta:    meta,
		subs:    map[int]*subscriber{},
		file:    f,
		logPath: filepath.Join(dir, id+".jsonl"),
	}, nil
}

// TailSince returns the seq to replay from so a client sees roughly the
// last n events, starting at a turn boundary.
//
// Opening a long conversation used to replay every event in it. The
// daemon is not what makes that slow — 7,680 events left it in 47ms —
// but the client then has to build the whole transcript, which measured
// at 751ms in a headless DOM and is worse in a real one, where every
// growing markdown re-render costs a reparse and a relayout. Since none
// of that history is on screen when the panel opens, the cheapest way to
// show the end of a conversation is not to send the beginning.
//
// The boundary matters as much as the count. Cutting at an arbitrary
// event can land between a tool call and its result, or part-way through
// a reply, and the transcript then opens on a fragment with a spinner
// that never resolves. So the cut is moved back to the most recent user
// message at or before it: the tail begins where someone asked
// something, which is where a conversation reads from.
//
// Bounded at 2n, because one turn can be longer than the whole window
// and "start at a turn boundary" must not become "send everything".
//
// n counts entries the reader will actually see, which is not the same as
// entries in the log. Nearly every event in a busy log is one
// message.part.delta — one fragment of streamed text, a few characters
// each — and every one of them was counted. So a single 2,000-token reply
// was 2,000 events, a tail of 400 landed inside it, and re-opening a
// conversation showed the last paragraph of the last answer and nothing
// else: the whole conversation above it, gone. Deltas are excluded from
// the count here and dropped from the replay in the daemon (they are
// superseded by the message.part.end that carries the same text whole), so
// n now means roughly what a reader would call n messages.
func (s *Store) TailSince(sessionID string, n int) (uint64, error) {
	if n <= 0 {
		return 0, nil
	}
	st, err := s.lockLoaded(sessionID)
	if err != nil {
		return 0, err
	}
	defer s.mu.Unlock()

	// The positions of the events that count, oldest first.
	counted := make([]int, 0, len(st.log))
	for i, ev := range st.log {
		if ev.Type != events.TypeMessagePartDelta {
			counted = append(counted, i)
		}
	}
	if len(counted) <= n {
		return 0, nil
	}

	start := counted[len(counted)-n]
	limitIdx := len(counted) - 2*n
	if limitIdx < 0 {
		limitIdx = 0
	}
	for i := len(counted) - n; i >= limitIdx; i-- {
		if st.log[counted[i]].Type == events.TypeUserMessage {
			start = counted[i]
			break
		}
	}
	// A cut that found no prompt within 2n can land inside a model
	// message, on one of its tool.start events or its end. The message's
	// fragments and earlier calls lie just before it, and are taken too:
	// cut off, the reply arrived as its end alone, drawn below the calls
	// it asked for. Every message ends with its message.part.end, so this
	// stops at the end of the one before.
	for start > 0 && isInsideMessage(st.log[start-1].Type) {
		start--
	}
	if start == 0 {
		return 0, nil
	}
	// The seq *before* the first event to send: Events(since) is
	// exclusive, and this is fed straight to it.
	return st.log[start-1].Seq, nil
}

// isInsideMessage reports whether an event of this type comes between a
// model message's first fragment and its end.
func isInsideMessage(t events.Type) bool {
	return t == events.TypeMessagePartDelta || t == events.TypeToolStart
}

// Archiving.
//
// A shelf, not a bin. Everything a session has is kept: its title, its
// workspace, its permissions, its effort, its place in the list, its event
// log, the open file handle and the subscribers reading it. What changes is
// that it leaves the list, and that nothing new starts in it — which is
// enforced under this mutex by CreateSessionIn, not by a test each caller
// remembers to make.
//
// Appending still works, deliberately. A background task that outlives the
// archive still writes its status, a schedule still records that it was
// missed, and a client reading the transcript keeps reading it. The store
// refuses to start work, never to record what happened.

// Archive puts a conversation away and returns it. Archiving one that is
// already archived keeps the first timestamp and is not an error: two
// clients pressing the button is not a conflict worth an error page.
func (s *Store) Archive(sessionID string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	// A task's session is in no list, so archiving it hides nothing, and
	// its parent's turn is waiting on it.
	if !st.meta.Visible {
		return nil, fmt.Errorf("session %s is a background task, not a conversation", sessionID)
	}
	if st.meta.ArchivedAt != nil {
		metaCopy := detach(st.meta)
		return &metaCopy, nil
	}
	now := time.Now().UTC()
	// The group is kept, not cleared. An archived conversation is not in
	// the panel, so its group shows nowhere and clearing it would change
	// nothing a person can see — except on the day they retrieve it, when
	// the arrangement they had made would be gone and nothing would say
	// why. Retrieve restores the list rank with some care; the group comes
	// back the same way, by never having left.
	st.meta.ArchivedAt = &now
	metaCopy := detach(st.meta)
	if s.dir != "" {
		if err := s.writeMetaLocked(metaCopy); err != nil {
			st.meta.ArchivedAt = nil // the file is the record; do not claim a write that failed
			return nil, err
		}
	}
	// The events go back to the file they came from, so a daemon that has
	// been running for a week is not still holding the conversations
	// somebody put away on Monday. The same read a restart now defers
	// brings them back; see sessionState.loaded.
	//
	// The whole tree: the background tasks and scheduled runs that
	// happened inside this conversation are separate sessions with logs
	// of their own, and on a busy conversation they are the larger half.
	//
	// Only where there is a file. A store with no directory has nowhere
	// to read them back from, and dropping them there would make
	// archiving a delete.
	for id, child := range s.sessions {
		if id != sessionID && !s.underLocked(id, sessionID) {
			continue
		}
		if child.logPath != "" {
			child.log, child.whole, child.joined = nil, nil, nil
			child.loaded = false
		}
	}
	return &metaCopy, nil
}

// underLocked reports whether id sits under root, by the parent links.
// Called with s.mu held, and capped for the same reason ShelvedIDs is.
func (s *Store) underLocked(id, root string) bool {
	const maxDepth = 16
	at := id
	for hop := 0; at != "" && hop < maxDepth; hop++ {
		st, ok := s.sessions[at]
		if !ok {
			return false
		}
		if st.meta.ParentID == root {
			return true
		}
		at = st.meta.ParentID
	}
	return false
}

// Retrieve brings a conversation back and returns it. Retrieving one that
// is not archived is a no-op success, and leaves the order alone.
//
// The rank comes back, not the number. A session archived from third place
// returns to third place if the list has not moved; if it has, it lands as
// close as the remaining information allows, because the number it was
// holding may now belong to something else. Exact would require recording
// what the whole list looked like at archive time, which is a snapshot that
// is wrong the moment anything else is dragged.
func (s *Store) Retrieve(sessionID string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	if st.meta.ArchivedAt == nil {
		metaCopy := detach(st.meta)
		return &metaCopy, nil
	}
	want := st.meta.Order
	was := st.meta.ArchivedAt
	st.meta.ArchivedAt = nil

	// The active list as it now stands, without this one, in list order.
	active := make([]Session, 0, len(s.sessions))
	for id, other := range s.sessions {
		if id != sessionID && other.meta.Visible && other.meta.ArchivedAt == nil {
			active = append(active, other.meta)
		}
	}
	sort.Slice(active, func(i, j int) bool {
		if active[i].Order != active[j].Order {
			return active[i].Order < active[j].Order
		}
		return active[i].CreatedAt.After(active[j].CreatedAt)
	})

	// Order 0 means it was never placed by hand, and those sort to the
	// top, so that is where it goes back.
	at := max(min(want, len(active)+1), 1)
	if want == 0 {
		at = 1
	}
	order := make([]string, 0, len(active)+1)
	for i := range len(active) + 1 {
		if i == at-1 {
			order = append(order, sessionID)
		}
		if i < len(active) {
			order = append(order, active[i].ID)
		}
	}
	if err := s.renumberLocked(order, func() { st.meta.ArchivedAt = was }); err != nil {
		// A write failed partway. The flag is put back rather than report
		// a session as retrieved when its meta file may still say
		// otherwise: the file is the record, and the next restart reads it.
		return nil, err
	}
	// Detached like every other copy the store hands out: the maps are
	// the store's own, and a caller reading them raced the next change.
	// (Found by review.)
	metaCopy := detach(s.sessions[sessionID].meta)
	return &metaCopy, nil
}

// renumberLocked writes a dense 1..N order over the ids given, which the
// caller has already established are exactly the active sessions. Factored
// out of SetOrder so "dense over the active list" is defined once and
// Retrieve cannot drift from it.
func (s *Store) renumberLocked(order []string, undo func()) error {
	// Same partial-write hazard as SetOrder: undo restores the caller's
	// own change when this fails, the orders touched before the failure
	// go back here, and so do the files already written, so the session
	// is exactly as it was on disk too. Memory alone went back before,
	// and a retrieved session whose write was first came back unarchived
	// at the next start. (Found by review.)
	prev := make(map[string]int, len(order))
	for _, id := range order {
		if st, ok := s.sessions[id]; ok {
			prev[id] = st.meta.Order
		}
	}
	var written []string
	for i, id := range order {
		st, ok := s.sessions[id]
		if !ok {
			continue
		}
		st.meta.Order = i + 1
		if s.dir != "" {
			if err := s.writeMetaLocked(st.meta); err != nil {
				for rid, want := range prev {
					if rst, ok := s.sessions[rid]; ok {
						rst.meta.Order = want
					}
				}
				undo()
				var kept []string
				for _, wid := range written {
					if perr := s.writeMetaLocked(s.sessions[wid].meta); perr != nil {
						kept = append(kept, wid)
					}
				}
				if len(kept) > 0 {
					return fmt.Errorf("%w; the files of %s could not be put back either", err, strings.Join(kept, ", "))
				}
				return err
			}
			written = append(written, id)
		}
	}
	return nil
}

// ListArchived returns the archived conversations, most recently put away
// first. Order is the active list's arrangement and means nothing here, so
// the archive sorts by when things were shelved.
func (s *Store) ListArchived() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Session
	for _, st := range s.sessions {
		if st.meta.Visible && st.meta.ArchivedAt != nil {
			out = append(out, detach(st.meta))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].ArchivedAt.Equal(*out[j].ArchivedAt) {
			return out[i].ArchivedAt.After(*out[j].ArchivedAt)
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// GroupRename says that one name in the submitted list is the old list's
// name under a new spelling, rather than a group that was deleted and a
// different group that was created. From is the name that is going away;
// To is the name in the new list that inherits its sessions.
//
// It is stated rather than inferred. A session records which group it is
// in by name, so a rename has to carry its members across, and the only
// evidence a wholesale list submission leaves behind is that one name
// vanished while another appeared. Reading that as a rename guesses: the
// same two-name difference is produced by deleting one group and creating
// another, and by a second window creating a group while this one renamed
// a different group. Guessing wrong here empties a group silently, which
// is the one outcome worth ruling out. The caller knows which it did, so
// the caller says so.
type GroupRename struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// SetGroups replaces the ordered list of group names wholesale.
//
// Like SetOrder, the whole list is submitted at once rather than one
// creation or one move at a time: the list decides both which groups
// exist and what order they are drawn in. A name that was in the old list
// and is not in the new one is deleted, and the sessions that were in it
// are left ungrouped, keeping their order and everything else.
//
// A rename is the exception, and must be named in rename — see
// GroupRename for why it is not worked out from the two lists.
func (s *Store) SetGroups(names []string, rename *GroupRename) error {
	validated, err := validateGroups(names)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	keep := make(map[string]bool, len(validated))
	for _, g := range validated {
		keep[g] = true
	}

	// A rename that renames nothing is not an error, just nothing to do.
	if rename != nil && rename.From == rename.To {
		rename = nil
	}
	if rename != nil {
		switch {
		case !s.hasGroupLocked(rename.From):
			return fmt.Errorf("cannot rename group %q: there is no group by that name", rename.From)
		case !keep[rename.To]:
			return fmt.Errorf("cannot rename group %q to %q: the new name is not in the submitted list", rename.From, rename.To)
		case keep[rename.From]:
			return fmt.Errorf("cannot rename group %q to %q: the old name is still in the submitted list", rename.From, rename.To)
		}
	}

	// Every session this call moves is worked out first, so a write that
	// fails has an exact set to put back rather than a list to re-derive
	// from state that has already changed.
	moved := make(map[string]string) // session id -> the group it was in
	for id, st := range s.sessions {
		was := st.meta.Group
		switch {
		case was == "":
		case rename != nil && was == rename.From:
			moved[id] = was
			st.meta.Group = rename.To
		case !keep[was]:
			moved[id] = was
			st.meta.Group = ""
		}
	}

	prevGroups := s.groups
	s.groups = validated
	if s.dir == "" {
		return nil
	}

	// The list first. If it will not write, nothing happened at all and
	// memory goes back to match.
	if err := s.writeGroupsLocked(validated); err != nil {
		s.putGroupsBackLocked(prevGroups, moved)
		return err
	}

	// Then one file per session that moved, and this is where a disk can
	// fail halfway. There is no way to write several files at once, so the
	// question is not whether this call can be partial — it can — but what
	// the store says about itself afterwards.
	//
	// It says the truth. Every session whose file was written keeps its new
	// group in memory, because the file has it; every session whose file
	// was not written is put back, because the file still has the old one.
	// Memory ends up mirroring the directory exactly, and the error names
	// the sessions that did not move so the caller can say so and try
	// again. The tempting alternative — roll everything back — would leave
	// memory claiming an old group for a session whose file on disk says
	// otherwise, and that lie would outlive the error by surviving into the
	// next restart.
	var refused []string
	var firstErr error
	for id := range moved {
		if err := s.writeMetaLocked(detach(s.sessions[id].meta)); err != nil {
			s.sessions[id].meta.Group = moved[id]
			refused = append(refused, id)
			if firstErr == nil {
				firstErr = fmt.Errorf("session metadata %w: %w", ErrPersist, err)
			}
		}
	}
	if firstErr != nil {
		// The list is one file, so unlike the metadata it can be rewritten
		// to describe whatever the directory ended up holding.
		//
		// What it must describe is every group a session is still in. Half
		// of a rename is the case that shows why: one session's file now
		// says "job" and another's still says "work", and a list holding
		// only one of those names would leave the other session pointing
		// at nothing — to be quietly unfiled by the next reconcile, which
		// is a membership destroyed by a failure that never touched it.
		// So the list keeps both: the names that were asked for, plus any
		// name a session still carries. The half that happened is visible
		// as two groups rather than one, which is what happened, and
		// repeating the call finishes the job.
		// Unless nothing moved at all, in which case the call simply did
		// not happen and the list goes back to what it was. Leaving the
		// requested names behind would hand back an empty group nobody
		// asked to keep, as the visible result of a failure.
		final := prevGroups
		if len(refused) < len(moved) || len(moved) == 0 {
			final = append([]string(nil), validated...)
		}
		inFinal := make(map[string]bool, len(final))
		for _, g := range final {
			inFinal[g] = true
		}
		// In the order they had before, so a list that is briefly longer
		// than intended is not also shuffled.
		for _, g := range prevGroups {
			if inFinal[g] {
				continue
			}
			for _, st := range s.sessions {
				if st.meta.Group == g {
					final = append(final, g)
					inFinal[g] = true
					break
				}
			}
		}
		s.groups = final
		// The file may refuse the rewrite, and then it is behind — but not
		// wrong in a way that survives, because the next start reads the
		// file and adds back every group a session is in, which is exactly
		// this list. Memory holding it now is memory holding the answer
		// the directory will give.
		_ = s.writeGroupsLocked(final)
		// Only now, and only for anything the list still cannot account
		// for. Whatever it moves is named too: a session that was moved
		// and then unmoved by a failure somewhere else is exactly the one
		// the caller would never think to look at.
		stranded := s.reconcileGroupsLocked()
		sort.Strings(refused)
		msg := fmt.Sprintf("%d session(s) could not be moved (%s)", len(refused), strings.Join(refused, ", "))
		if len(stranded) > 0 {
			msg += fmt.Sprintf("; %d more were left ungrouped (%s)", len(stranded), strings.Join(stranded, ", "))
		}
		return fmt.Errorf("%s: %w", msg, firstErr)
	}
	return nil
}

// putGroupsBackLocked undoes what SetGroups did to memory. The file is the
// record: a write that failed must not leave the store claiming it worked.
func (s *Store) putGroupsBackLocked(groups []string, moved map[string]string) {
	s.groups = groups
	for id, was := range moved {
		if st, ok := s.sessions[id]; ok {
			st.meta.Group = was
		}
	}
}

// GetGroups returns a copy of the ordered group list.
func (s *Store) GetGroups() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.groups...)
}

// SetSessionGroup sets the group for a session, or clears it when group is "".
// The group must exist in the store's group list unless empty.
func (s *Store) SetSessionGroup(sessionID, group string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// The session is looked up first. Both refusals are real, but only one
	// of them says anything about the session the caller named, and asking
	// about a session that is not here should answer that whichever group
	// was mentioned.
	st, ok := s.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("session %s: %w", sessionID, ErrSessionNotFound)
	}
	if st.meta.ArchivedAt != nil {
		return nil, fmt.Errorf("session %s is archived", sessionID)
	}
	// The name is used exactly as given. Everywhere else a padded name is
	// refused rather than tidied, and trimming here would be the one path
	// that turns "  " into "take it out of its group" — a typo answered
	// with a silent unfiling instead of a refusal.
	if group != "" && !s.hasGroupLocked(group) {
		return nil, fmt.Errorf("group %q not found", group)
	}

	sess, err := s.updateMetaLocked(st, func(m *Session) {
		m.Group = group
	})
	if err != nil {
		// Marked, so the caller can tell a group that does not exist from
		// a disk that would not take the change. Only this method and
		// SetGroups do it: the rest of the store returns the write error
		// as it came, and the shared rollback test holds them to that.
		return nil, fmt.Errorf("session metadata %w: %w", ErrPersist, err)
	}
	return sess, nil
}
