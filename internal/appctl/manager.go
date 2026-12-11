package appctl

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Manager is the daemon's state for apps, the same on every platform:
// which windows are connected to which conversation, which ones the
// person holds, which conversations a client on this computer is showing,
// whether an app action is in flight, and the one lock that lets one app
// act at a time. The backend does the reading and the input; everything
// here is bookkeeping a test can drive with a fake backend
// (appctltest). Connections are memory only: a daemon restart or an
// update ends them.

// Limits and clocks.
const (
	// MaxPerConversation and MaxConnected bound the apps connected: four
	// to a conversation, sixteen in all.
	MaxPerConversation = 4
	MaxConnected       = 16
	// PresenceWindow is how recent the person's own key or click has to
	// be for a connect or a release of a hold: somebody is at this
	// computer. A program running here while they type passes too, a
	// command the model runs included (USAGE states the limit).
	PresenceWindow = 3 * time.Second
	// ActionSettle is how long after an app action the daemon still
	// refuses an answer to a question, a rule or setting change, a
	// connect and a release: input the model sent may still be on its
	// way to localcode's own window.
	ActionSettle = 2 * time.Second
	// ViewingFresh is how long a client's poll says a conversation is
	// shown on this computer. Clients poll every 2 seconds.
	ViewingFresh = 6 * time.Second
	// PersonQuiet is how long after the person worked in an app the
	// model's input to it is refused.
	PersonQuiet = 10 * time.Second
	// TitleMax is how many characters of a window title are kept.
	TitleMax = 120
)

// The states a connected app is in, as the poll reports it.
const (
	StateConnected = "connected"
	StateHeld      = "held"
	// StateLocked: the computer is locked, or its desktop is not the
	// person's (a UAC prompt, the secure desktop). The connection stays;
	// every call is refused until the desktop is back.
	StateLocked = "locked"
	StateEnded  = "ended"
)

// Errors of the manager's own. As with the contract's, the text is what
// is shown.
var (
	// ErrLimit: four apps in this conversation, or sixteen in all.
	ErrLimit = errors.New("too many apps connected")
	// ErrNoApp: no app with that id in this conversation.
	ErrNoApp = errors.New("no such app")
	// ErrAbsent: nobody used this computer's keyboard or mouse just now.
	ErrAbsent = errors.New("not at the computer")
	// ErrSettling: an app action is in flight or has just ended.
	ErrSettling = errors.New("an app action just ran; answer again")
)

// TakenError is a connect of a window another conversation has.
type TakenError struct {
	// Session and ID are the conversation and the app id it has the
	// window as.
	Session, ID string
}

func (e *TakenError) Error() string {
	return fmt.Sprintf("this window is connected to another conversation (%s, as %s); disconnect it there first", e.Session, e.ID)
}

// Conn is one connected window, as the poll and the tool see it.
type Conn struct {
	// ID names the app in its conversation: "a1", "a2", never reused
	// while the daemon runs, so an element id from an app that went
	// cannot reach the next one.
	ID      string `json:"id"`
	Session string `json:"session"`
	Title   string `json:"title"`
	Exe     string `json:"exe"`
	Path    string `json:"path"`
	PID     uint32 `json:"pid"`
	Handle  uint64 `json:"handle"`
	Class   string `json:"class,omitempty"`
	Browser bool   `json:"browser,omitempty"`
	// AskEach: every action in it asks (Window.AskEach).
	AskEach bool   `json:"ask_each,omitempty"`
	Warn    string `json:"warn,omitempty"`
	Held    bool   `json:"held"`
	// State is one of the State constants.
	State string `json:"state"`
	// Ended says why an ended app ended.
	Ended string `json:"ended,omitempty"`
	// Reason says why a locked app cannot be worked in now.
	Reason string `json:"reason,omitempty"`
	// ConnectedAt is when it was connected, in Unix milliseconds.
	ConnectedAt int64 `json:"connected_at"`
}

// Want is the app the model last acted on for the first time in a
// conversation, so a client shows the panel with it.
type Want struct {
	ID  string `json:"id"`
	Seq int    `json:"seq"`
}

type conn struct {
	info   Conn
	target Target
	// cancel stops the action in flight on this app, nil when none.
	cancel context.CancelFunc
	// reads stops each read and wait under way on this app (BeginRead).
	reads map[int]context.CancelFunc
	// acted: the model has acted on it, and the panel was asked for it.
	acted bool
}

// stopLocked stops the action and every read under way on c.
func (c *conn) stopLocked() {
	if c.cancel != nil {
		c.cancel()
	}
	for _, cancel := range c.reads {
		cancel()
	}
}

// Manager holds the connections. The zero value is not usable; see
// NewManager.
type Manager struct {
	backend Backend
	now     func() time.Time

	mu      sync.Mutex
	conns   []*conn
	next    map[string]int
	viewing map[string]time.Time
	// watching is when a client on this computer last polled what the
	// model does in conversations it does not show (SetWatching).
	watching time.Time
	// away is, per conversation, the app the model last worked in while
	// no client showed the conversation (NoteAway).
	away     map[string]Away
	want     map[string]Want
	wantSeq  int
	listen   string
	loopback bool
	readSeq  int
	inFlight int
	lastAct  time.Time

	// input is the daemon-wide input lock, a channel so a wait for it
	// ends with the call's context.
	input chan struct{}
}

// NewManager returns a manager over b.
func NewManager(b Backend) *Manager {
	return &Manager{
		backend: b,
		now:     time.Now,
		next:    map[string]int{},
		viewing: map[string]time.Time{},
		away:    map[string]Away{},
		want:    map[string]Want{},
		input:   make(chan struct{}, 1),
	}
}

// SetClock replaces the clock, for tests.
func (m *Manager) SetClock(now func() time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.now = now
}

// SetListen records where the daemon listens: the host, and whether only
// this computer can reach it. Apps are available only then, since any
// other address lets another computer read the titles of this one's
// windows and drive them while nobody sits at it.
func (m *Manager) SetListen(host string, loopbackOnly bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listen, m.loopback = host, loopbackOnly
}

// LoopbackOnly reports whether only this computer can reach the daemon,
// as SetListen was told.
func (m *Manager) LoopbackOnly() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loopback
}

// ListenHost is the host the daemon listens on, as SetListen was told.
func (m *Manager) ListenHost() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listen
}

// keyRefuser is a backend whose system refuses other keys than Windows'
// (macOS, where Command is the app's own modifier).
type keyRefuser interface {
	KeyRefusal(k KeyCombo, browser bool) string
}

// KeyRefusal says why the model may never press k in an app on this
// computer, or "" when it may: the backend's own rules where it has them
// (KeyRefusalMac on macOS), Windows' otherwise.
func (m *Manager) KeyRefusal(k KeyCombo, browser bool) string {
	if r, ok := m.backend.(keyRefuser); ok {
		return r.KeyRefusal(k, browser)
	}
	return KeyRefusal(k, browser)
}

// accessRequester is a backend that can have the system ask the person
// for the permission it works under (macOS's Accessibility).
type accessRequester interface {
	CanRequestAccess() bool
	RequestAccess()
}

// CanRequestAccess reports whether apps cannot work for want of a
// permission the system can be asked to have the person give.
func (m *Manager) CanRequestAccess() bool {
	m.mu.Lock()
	loopback := m.loopback
	m.mu.Unlock()
	r, ok := m.backend.(accessRequester)
	return ok && loopback && r.CanRequestAccess()
}

// RequestAccess has the system ask the person for that permission, once
// per run, where the backend can and it is missing. Elsewhere it does
// nothing.
func (m *Manager) RequestAccess() {
	if !m.CanRequestAccess() {
		return
	}
	m.backend.(accessRequester).RequestAccess()
}

// Available reports whether apps can work now, and why not.
func (m *Manager) Available() (bool, string) {
	if ok, why := m.backend.Available(); !ok {
		return false, why
	}
	m.mu.Lock()
	loopback := m.loopback
	m.mu.Unlock()
	if !loopback {
		return false, "apps work only while localcode listens on this computer alone (a loopback address); it was started to listen on another"
	}
	return true, ""
}

// Windows is the picker's list, titles made printable.
func (m *Manager) Windows(ctx context.Context) ([]Window, error) {
	ws, err := m.backend.Windows(ctx)
	if err != nil {
		return nil, err
	}
	for i := range ws {
		ws[i].Title = Printable(ws[i].Title, TitleMax)
	}
	return ws, nil
}

// ConnectedWindow is the app a window is connected as, in any
// conversation.
func (m *Manager) ConnectedWindow(handle uint64, pid uint32) (Conn, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.conns {
		if c.info.State != StateEnded && c.info.Handle == handle && c.info.PID == pid {
			return m.snapshotLocked(c, availability{ok: true}), true
		}
	}
	return Conn{}, false
}

// Settling reports an app action in flight, or one that ended less than
// ActionSettle ago.
func (m *Manager) Settling() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settlingLocked()
}

func (m *Manager) settlingLocked() bool {
	return m.inFlight > 0 || (!m.lastAct.IsZero() && m.now().Sub(m.lastAct) < ActionSettle)
}

// Present is nil when the person is at this computer: a key or click of
// theirs within PresenceWindow, and no app action settling. A connect and
// a release of a hold need it.
func (m *Manager) Present() error {
	if m.Settling() {
		return ErrSettling
	}
	p := m.backend.Presence()
	m.mu.Lock()
	now := m.now()
	m.mu.Unlock()
	if p.LastInput.IsZero() || now.Sub(p.LastInput) > PresenceWindow {
		return fmt.Errorf("%w: connecting an app and releasing a hold are done at this computer, with its own keyboard or mouse; localcode saw no key or click here in the last %d seconds", ErrAbsent, int(PresenceWindow/time.Second))
	}
	return nil
}

// Working reports whether the person used the keyboard or mouse while
// the window was in front, within PersonQuiet: they are working in it.
func (m *Manager) Working(handle uint64) bool {
	p := m.backend.Presence()
	at, ok := p.LastInputIn[handle]
	if !ok || at.IsZero() {
		return false
	}
	m.mu.Lock()
	now := m.now()
	m.mu.Unlock()
	return now.Sub(at) < PersonQuiet
}

// SinceInput is how long ago the person last used the keyboard or mouse
// anywhere, or -1 when no input has been seen.
func (m *Manager) SinceInput() time.Duration {
	p := m.backend.Presence()
	if p.LastInput.IsZero() {
		return -1
	}
	m.mu.Lock()
	now := m.now()
	m.mu.Unlock()
	return now.Sub(p.LastInput)
}

// Connect connects the window token names to the conversation. The
// person has to be present (Present); the backend checks the token is
// still that window and that it is still allowed, and check, when not
// nil, refuses it by what it is (a deny rule). A window is in one
// conversation at a time; connecting it again where it is answers the
// app it already is.
func (m *Manager) Connect(ctx context.Context, session, token string, check func(Window) error) (Conn, error) {
	if err := m.Present(); err != nil {
		return Conn{}, err
	}
	t, err := m.backend.Attach(ctx, token)
	if err != nil {
		return Conn{}, err
	}
	w, err := t.Info(ctx)
	if err != nil {
		t.Close()
		return Conn{}, err
	}
	if w.Refused != "" {
		t.Close()
		return Conn{}, fmt.Errorf("%w: %s", ErrRefused, w.Refused)
	}
	if check != nil {
		if err := check(w); err != nil {
			t.Close()
			return Conn{}, err
		}
	}
	c, kept, err := m.add(session, w, t)
	if err != nil {
		t.Close()
		return Conn{}, err
	}
	if !kept {
		// The window was already this conversation's: the target
		// attached here is not the one kept. Told by add under the lock:
		// read here, c.target races a release that has already closed
		// the kept one.
		t.Close()
	}
	return m.snapshot(c), nil
}

// add keeps a connection, or answers why not, in one step under the lock,
// so two connects at once cannot both pass a limit. kept reports that t
// is the connection's target: false when the window was already this
// conversation's.
func (m *Manager) add(session string, w Window, t Target) (c *conn, kept bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	live, mine := 0, 0
	for _, c := range m.conns {
		if c.info.State == StateEnded {
			continue
		}
		if c.info.Handle == w.Handle && c.info.PID == w.PID {
			if c.info.Session == session {
				return c, false, nil
			}
			return nil, false, &TakenError{Session: c.info.Session, ID: c.info.ID}
		}
		live++
		if c.info.Session == session {
			mine++
		}
	}
	if mine >= MaxPerConversation {
		return nil, false, fmt.Errorf("%w: a conversation has at most %d apps connected; disconnect one first", ErrLimit, MaxPerConversation)
	}
	if live >= MaxConnected {
		return nil, false, fmt.Errorf("%w: at most %d apps are connected in all; disconnect one first", ErrLimit, MaxConnected)
	}
	m.next[session]++
	c = &conn{
		info: Conn{
			ID:          fmt.Sprintf("a%d", m.next[session]),
			Session:     session,
			Title:       Printable(w.Title, TitleMax),
			Exe:         w.Exe,
			Path:        w.Path,
			PID:         w.PID,
			Handle:      w.Handle,
			Class:       w.Class,
			Browser:     w.Browser,
			AskEach:     w.AskEach,
			Warn:        w.Warn,
			State:       StateConnected,
			ConnectedAt: m.now().UnixMilli(),
		},
		target: t,
	}
	m.conns = append(m.conns, c)
	return c, true, nil
}

func (m *Manager) findLocked(session, id string) *conn {
	for _, c := range m.conns {
		if c.info.Session == session && c.info.ID == id {
			return c
		}
	}
	return nil
}

// availability is Available as a snapshot carries it.
type availability struct {
	ok  bool
	why string
}

func (m *Manager) availability() availability {
	ok, why := m.Available()
	return availability{ok, why}
}

// snapshot is a connection as it is reported now.
func (m *Manager) snapshot(c *conn) Conn {
	avail := m.availability()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked(c, avail)
}

func (m *Manager) snapshotLocked(c *conn, avail availability) Conn {
	out := c.info
	switch {
	case out.State == StateEnded:
	case out.Held:
		out.State = StateHeld
	case !avail.ok:
		out.State = StateLocked
		out.Reason = avail.why
	default:
		out.State = StateConnected
	}
	return out
}

// Get is an app of the conversation and its target. An ended app has no
// target.
func (m *Manager) Get(session, id string) (Conn, Target, error) {
	avail := m.availability()
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.findLocked(session, id)
	if c == nil {
		return Conn{}, nil, fmt.Errorf("%w: %q is not an app of this conversation", ErrNoApp, id)
	}
	return m.snapshotLocked(c, avail), c.target, nil
}

// List is the conversation's apps, in the order they were connected.
func (m *Manager) List(session string) []Conn {
	avail := m.availability()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Conn{}
	for _, c := range m.conns {
		if c.info.Session == session {
			out = append(out, m.snapshotLocked(c, avail))
		}
	}
	return out
}

// All is every conversation's apps.
func (m *Manager) All() []Conn {
	avail := m.availability()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Conn{}
	for _, c := range m.conns {
		out = append(out, m.snapshotLocked(c, avail))
	}
	return out
}

// Pick is the app an action names, or, named by nobody, the one app the
// conversation has that has not ended. With several, naming one is
// required: acting in the wrong window is the mistake this prevents.
func (m *Manager) Pick(session, id string) (Conn, error) {
	if id != "" {
		c, _, err := m.Get(session, id)
		return c, err
	}
	var live []Conn
	for _, c := range m.List(session) {
		if c.State != StateEnded {
			live = append(live, c)
		}
	}
	switch len(live) {
	case 0:
		return Conn{}, fmt.Errorf("%w: no app is connected to this conversation", ErrNoApp)
	case 1:
		return live[0], nil
	}
	ids := make([]string, len(live))
	for i, c := range live {
		ids[i] = c.ID
	}
	return Conn{}, fmt.Errorf("%w: more than one app is connected (%v); say which with app", ErrNoApp, ids)
}

// Hold holds an app, or releases it. While held the model neither acts in
// it nor reads it, and holding stops an action under way. Releasing needs
// the person at this computer (Present): a script cannot release it while
// nobody is there.
func (m *Manager) Hold(session, id string, held bool) (Conn, error) {
	if !held {
		if err := m.Present(); err != nil {
			return Conn{}, err
		}
	}
	m.mu.Lock()
	c := m.findLocked(session, id)
	if c == nil {
		m.mu.Unlock()
		return Conn{}, fmt.Errorf("%w: %q is not an app of this conversation", ErrNoApp, id)
	}
	c.info.Held = held
	if held {
		c.stopLocked()
	}
	m.mu.Unlock()
	return m.snapshot(c), nil
}

// Disconnect ends an app's connection and removes it.
func (m *Manager) Disconnect(session, id string) error {
	m.mu.Lock()
	var gone *conn
	for i, c := range m.conns {
		if c.info.Session == session && c.info.ID == id {
			gone = c
			m.conns = append(m.conns[:i], m.conns[i+1:]...)
			break
		}
	}
	m.mu.Unlock()
	if gone == nil {
		return fmt.Errorf("%w: %q is not an app of this conversation", ErrNoApp, id)
	}
	m.release(gone)
	return nil
}

// CloseSession disconnects every app of the conversations named, as an
// archive or a delete of a conversation does.
func (m *Manager) CloseSession(sessions ...string) {
	drop := map[string]bool{}
	for _, s := range sessions {
		drop[s] = true
	}
	m.closeWhere(func(c *conn) bool { return drop[c.info.Session] })
	m.mu.Lock()
	for s := range drop {
		delete(m.viewing, s)
		delete(m.want, s)
		delete(m.away, s)
	}
	m.mu.Unlock()
}

// CloseAll disconnects every app, as turning apps off and localcode
// stopping do. A window whose call was still under way is let go when
// the call ends; CloseAll waits up to closeWait for that, so what the
// connection turned on in the app is turned off before localcode exits.
func (m *Manager) CloseAll() {
	m.closeWhere(func(*conn) bool { return true })
	m.mu.Lock()
	m.want = map[string]Want{}
	m.away = map[string]Away{}
	m.mu.Unlock()
	if w, ok := m.backend.(closeWaiter); ok {
		w.WaitClosed(closeWait)
	}
}

// closeWaiter is a backend that lets a closed window go after the call
// under way on it ends (macOS).
type closeWaiter interface {
	WaitClosed(d time.Duration)
}

// closeWait bounds how long CloseAll waits for calls under way to end.
const closeWait = 2 * time.Second

func (m *Manager) closeWhere(match func(*conn) bool) {
	m.mu.Lock()
	var gone []*conn
	kept := m.conns[:0]
	for _, c := range m.conns {
		if match(c) {
			gone = append(gone, c)
		} else {
			kept = append(kept, c)
		}
	}
	for i := len(kept); i < len(m.conns); i++ {
		m.conns[i] = nil
	}
	m.conns = kept
	m.mu.Unlock()
	for _, c := range gone {
		m.release(c)
	}
}

// release stops what is under way on a connection taken out of the list
// and lets its window go. The target is closed outside the lock: the
// backend's thread for a hung app can take a while to answer.
func (m *Manager) release(c *conn) {
	m.mu.Lock()
	c.stopLocked()
	t := c.target
	c.target = nil
	m.mu.Unlock()
	if t != nil {
		t.Close()
	}
}

// End marks an app ended, with why (the window closed, changed process,
// hid), and lets its window go. The row stays, so the person sees what
// happened, until it is disconnected.
func (m *Manager) End(session, id, why string) {
	m.mu.Lock()
	c := m.findLocked(session, id)
	if c == nil || c.info.State == StateEnded {
		m.mu.Unlock()
		return
	}
	c.info.State = StateEnded
	c.info.Ended = why
	m.mu.Unlock()
	m.release(c)
}

// Refresh asks each live app of the conversation what its window is now:
// a new title is kept, and a window that went ends its app.
func (m *Manager) Refresh(ctx context.Context, session string) {
	type live struct {
		id string
		t  Target
	}
	m.mu.Lock()
	var check []live
	for _, c := range m.conns {
		if c.info.Session == session && c.info.State != StateEnded && c.target != nil {
			check = append(check, live{c.info.ID, c.target})
		}
	}
	m.mu.Unlock()
	for _, l := range check {
		cctx, cancel := context.WithTimeout(ctx, time.Second)
		w, err := l.t.Info(cctx)
		cancel()
		switch {
		case errors.Is(err, ErrGone):
			m.End(session, l.id, err.Error())
		case err == nil:
			m.mu.Lock()
			// A held app keeps the title it had: what the person opens
			// in it while they hold it is theirs.
			if c := m.findLocked(session, l.id); c != nil && c.target == l.t && !c.info.Held {
				c.info.Title = Printable(w.Title, TitleMax)
			}
			m.mu.Unlock()
		}
	}
}

// BeginRead registers a read or a wait on an app, so a hold, a
// disconnect, apps going off, and an archive or delete of the
// conversation stop it, as they stop an action. It neither takes the
// input lock nor counts as an action for Settling: a read sends nothing
// to the window. done is called when the read ends.
func (m *Manager) BeginRead(ctx context.Context, session, id string) (context.Context, func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.findLocked(session, id)
	switch {
	case c == nil:
		return nil, nil, fmt.Errorf("%w: %q is not an app of this conversation", ErrNoApp, id)
	case c.info.State == StateEnded:
		return nil, nil, fmt.Errorf("%w: %s", ErrGone, c.info.Ended)
	case c.info.Held:
		return nil, nil, fmt.Errorf("%w: the user holds %s", ErrBusy, id)
	}
	rctx, cancel := context.WithCancel(ctx)
	if c.reads == nil {
		c.reads = map[int]context.CancelFunc{}
	}
	m.readSeq++
	key := m.readSeq
	c.reads[key] = cancel
	var once sync.Once
	done := func() {
		once.Do(func() {
			m.mu.Lock()
			delete(c.reads, key)
			m.mu.Unlock()
			cancel()
		})
	}
	return rctx, done, nil
}

// Begin takes the daemon-wide input lock for an action on an app, waiting
// for another app's action to end, and marks the action in flight until
// done is called. The context it answers ends when the app is held,
// disconnected or ended, or when ctx ends. done stamps the time the
// action ended, which the daemon's self-approval guard and Present read.
func (m *Manager) Begin(ctx context.Context, session, id string) (context.Context, func(), error) {
	select {
	case m.input <- struct{}{}:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	m.mu.Lock()
	c := m.findLocked(session, id)
	var err error
	switch {
	case c == nil:
		err = fmt.Errorf("%w: %q is not an app of this conversation", ErrNoApp, id)
	case c.info.State == StateEnded:
		err = fmt.Errorf("%w: %s", ErrGone, c.info.Ended)
	case c.info.Held:
		err = fmt.Errorf("%w: the user holds %s", ErrBusy, id)
	}
	if err != nil {
		m.mu.Unlock()
		<-m.input
		return nil, nil, err
	}
	actx, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	m.inFlight++
	m.mu.Unlock()
	var once sync.Once
	done := func() {
		once.Do(func() {
			m.mu.Lock()
			c.cancel = nil
			m.inFlight--
			m.lastAct = m.now()
			m.mu.Unlock()
			cancel()
			<-m.input
		})
	}
	return actx, done, nil
}

// SetViewing records that a client on this computer polled the
// conversation's apps: it is shown there now.
func (m *Manager) SetViewing(session string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.viewing[session] = m.now()
	delete(m.away, session)
}

// Viewing reports whether a client on this computer showed the
// conversation within ViewingFresh. The model is offered the tool only
// then: somebody can see what it does and hold it.
func (m *Manager) Viewing(session string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	at, ok := m.viewing[session]
	return ok && m.now().Sub(at) < ViewingFresh
}

// SetWatching records that a client on this computer, on screen, polled
// what the model does in conversations it does not show: it draws that
// with a Hold of its own. A turn that started with the apps tool keeps
// it while Watching, when its conversation is no longer shown.
func (m *Manager) SetWatching() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.watching = m.now()
}

// Watching reports whether a client did so within ViewingFresh.
func (m *Manager) Watching() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.watching.IsZero() && m.now().Sub(m.watching) < ViewingFresh
}

// Away is the app the model last worked in, in a conversation no client
// showed, and when.
type Away struct {
	Session string    `json:"session"`
	App     string    `json:"app,omitempty"`
	At      time.Time `json:"-"`
}

// NoteAway records the model working in app (or listing, with app "")
// in a conversation no client shows. A client showing the conversation
// again ends the mark (SetViewing).
func (m *Manager) NoteAway(session, app string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := Away{Session: session, App: app, At: m.now()}
	if app == "" {
		a.App = m.away[session].App
	}
	m.away[session] = a
}

// Aways is every conversation marked by NoteAway and not shown since.
func (m *Manager) Aways() []Away {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Away, 0, len(m.away))
	for _, a := range m.away {
		out = append(out, a)
	}
	return out
}

// FirstAction notes the model acting on an app, and the first time it
// does, asks the conversation's clients to show the app (Want).
func (m *Manager) FirstAction(session, id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.findLocked(session, id)
	if c == nil || c.acted {
		return
	}
	c.acted = true
	m.wantSeq++
	m.want[session] = Want{ID: id, Seq: m.wantSeq}
}

// Want is the app the conversation's clients were last asked to show.
func (m *Manager) Want(session string) (Want, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.want[session]
	return w, ok
}
