package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"localcode/internal/config"
	"localcode/internal/provider"
	"localcode/internal/rdp"
	"localcode/internal/tools"
)

// The model working in remote desktops: other Windows computers, through
// Windows' own Remote Desktop client, shown in the remote desktop panel of
// the desktop window on Windows, where the person watches and can work
// too.
//
// Offered while the setting is on, a desktop window that can show remote
// desktops is showing the conversation, and the turn has somebody in
// front of it (not a scheduled run, not a delegated sub-agent): Windows
// asks that person for the password and about a certificate it cannot
// verify. The model works in a connection the panel has on screen, since
// that is the one the person can see; or, in a turn that started with the
// tool, after the window switched to another conversation, in one drawn
// out of sight (rdp.Host.Park) while a strip on screen names the
// conversation, with Hold (js/away.js).
//
// It asks inside Execute, under two rule names: rdp_connect for where a
// connection goes, and rdp_input for clicks, keys and text, by the
// connection's address, so an answer for the session covers working in
// that one desktop. Screenshots ask nothing: the picture is of a desktop
// the model was let into.

// RDPToolName is the tool's name.
const RDPToolName = config.RDPToolName

// RDPPanel is the remote desktop panel as the tool reaches it.
type RDPPanel interface {
	// Host is the window's connections, or nil when no window with a
	// remote desktop panel can be reached.
	Host() rdp.Host
	// Viewing reports whether a desktop window that can show remote
	// desktops is showing the conversation.
	Viewing(sessionID string) bool
	// Show asks that window to show the connection in its panel, the
	// panel shown if it was hidden.
	Show(sessionID, connID string)
	// Held reports whether the person holds the connection: the model
	// keeps out of it until they let go.
	Held(connID string) bool
	// Watching reports whether a desktop window that can show remote
	// desktops, on screen, polled what the model does in conversations
	// it does not show (js/away.js): it tells the person a turn waits.
	Watching() bool
	// Waiting marks the conversation as waiting to be shown again, or
	// clears the mark.
	Waiting(sessionID string, on bool)
	// Using marks the conversation as working in a connection out of
	// sight, for the strip; connID "" keeps the connection marked before.
	Using(sessionID, connID string)
}

// rdpPersonQuiet is how long after the person last worked in a
// connection the model may act in it again.
const rdpPersonQuiet = 10 * time.Second

// rdpOffered reports whether this turn is offered the rdp tool.
func (l *Loop) rdpOffered(ctx context.Context) bool {
	ok, _ := l.rdpOffer(ctx)
	return ok
}

// rdpNotShown is the refusal for a conversation no window shows.
const rdpNotShown = "no desktop window shows this conversation now (the user may have switched to another conversation). Switching to another conversation does not close its connections. Ask the user to show this conversation again, then try again"

// rdpOffer reports whether this turn is offered the rdp tool, and why
// not. The model passes the reason on to the person, so a window that
// switched to another conversation reads apart from the setting turned
// off. A turn that started with the tool goes on out of sight, or waits
// for its conversation to be shown again (RDPTool.reach).
func (l *Loop) rdpOffer(ctx context.Context) (bool, string) {
	if ok, why := l.rdpBase(ctx); !ok {
		return false, why
	}
	id, _ := SessionIDFromContext(ctx)
	if !l.RDP.Viewing(id) {
		return false, rdpNotShown
	}
	return true, ""
}

// rdpTurnKey keeps in a turn's context whether it started with the rdp
// tool offered (pinRDP).
type rdpTurnKey struct{}

type rdpTurn struct {
	sessionID string
	offered   bool
}

// pinRDP records whether the turn starting in sessionID is offered the
// rdp tool.
func (l *Loop) pinRDP(ctx context.Context, sessionID string) context.Context {
	ok, _ := l.rdpOffer(WithSessionID(ctx, sessionID))
	return context.WithValue(ctx, rdpTurnKey{}, rdpTurn{sessionID: sessionID, offered: ok})
}

// rdpTurnOffered is whether this turn is offered the rdp tool: what was
// recorded at its start for this conversation, or the answer now.
func (l *Loop) rdpTurnOffered(ctx context.Context) bool {
	sessionID, ok := SessionIDFromContext(ctx)
	if pin, pinned := ctx.Value(rdpTurnKey{}).(rdpTurn); ok && pinned && pin.sessionID == sessionID {
		return pin.offered
	}
	return l.rdpOffered(ctx)
}

// rdpWaits reports whether a call refused only because its conversation
// is not shown may go on out of sight, or wait for it to be shown again:
// the turn started with the tool, and a window on screen tells the person
// (js/away.js).
func (l *Loop) rdpWaits(ctx context.Context) bool {
	if ok, _ := l.rdpBase(ctx); !ok {
		return false
	}
	id, _ := SessionIDFromContext(ctx)
	pin, _ := ctx.Value(rdpTurnKey{}).(rdpTurn)
	return pin.offered && pin.sessionID == id && !l.RDP.Viewing(id) && l.RDP.Watching()
}

// How long a call waits for its conversation to be shown again, and how
// often it looks.
var (
	rdpWaitMax  = 30 * time.Minute
	rdpWaitPoll = 500 * time.Millisecond
)

// reach is the refusal for a call now, or nil, and whether it goes on out
// of sight. A call whose conversation is not shown, in a turn that
// started with the tool (rdpWaits), goes on out of sight when goOn and
// the window can draw it there (rdpParks), the conversation marked as
// using a remote desktop; otherwise it waits for the conversation to be
// shown again, up to rdpWaitMax, marked as waiting meanwhile. prefix
// starts a refusal.
func (t RDPTool) reach(ctx context.Context, sessionID, prefix string, goOn bool) (bool, *tools.Result) {
	l := t.loop
	ok, why := l.rdpOffer(ctx)
	if ok {
		return false, nil
	}
	if !l.rdpWaits(ctx) {
		r := rdpRefused("%s: %s", prefix, why)
		return false, &r
	}
	if goOn {
		parks, err := l.rdpParks(ctx)
		if err != nil {
			r := rdpError("the remote desktop panel: %v", err)
			return false, &r
		}
		if parks {
			l.RDP.Using(sessionID, "")
			return true, nil
		}
	}
	l.RDP.Waiting(sessionID, true)
	defer l.RDP.Waiting(sessionID, false)
	deadline := time.Now().Add(rdpWaitMax)
	for {
		select {
		case <-ctx.Done():
			r := tools.CancelledResult()
			return false, &r
		case <-time.After(rdpWaitPoll):
		}
		if ok, why = l.rdpOffer(ctx); ok {
			return false, nil
		}
		if !l.rdpWaits(ctx) {
			r := rdpRefused("%s: %s", prefix, why)
			return false, &r
		}
		if time.Now().After(deadline) {
			r := rdpRefused("%s: %s (waited %s for it)", prefix, why, rdpWaitMax)
			return false, &r
		}
	}
}

// rdpParks is whether the window can draw a connection out of sight. The
// window of an older localcode cannot, and calls there wait as they did.
func (l *Loop) rdpParks(ctx context.Context) (bool, error) {
	host := l.RDP.Host()
	if host == nil {
		return false, nil
	}
	st, err := host.State(ctx)
	return st.Parks, err
}

// rdpBase is rdpOffer but for the conversation being shown.
func (l *Loop) rdpBase(ctx context.Context) (bool, string) {
	switch {
	case l.Config == nil || l.RDP == nil || l.RDP.Host() == nil:
		return false, "this localcode has no remote desktop panel: it is in the desktop window on Windows only"
	case !l.Config.RDPLive():
		return false, "remote desktops are off; the user turns them on with /rdp on or in the settings window"
	case Unattended(ctx):
		return false, "remote desktops are for a conversation somebody is in, not for a turn nobody is watching"
	}
	id, ok := SessionIDFromContext(ctx)
	if !ok {
		return false, "the call has no conversation"
	}
	if l.Store != nil {
		if sess, err := l.Store.Get(id); err == nil && sess.ParentID != "" {
			return false, "remote desktops belong to the conversation the user is in, not to delegated work"
		}
	}
	return true, ""
}

// RDPTool drives the conversation's remote desktops.
type RDPTool struct {
	loop  *Loop
	shots *rdpShots
}

// rdpShots is the size of the view in the model's last screenshot of each
// connection: a point the model read off a picture of another size is
// not where it thinks.
type rdpShots struct {
	mu    sync.Mutex
	sizes map[string][2]int
}

func (s *rdpShots) set(id string, w, h int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sizes[id] = [2]int{w, h}
}

func (s *rdpShots) get(id string) ([2]int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.sizes[id]
	return v, ok
}

// NewRDPTool returns the tool.
func NewRDPTool(loop *Loop) RDPTool {
	return RDPTool{loop: loop, shots: &rdpShots{sizes: map[string][2]int{}}}
}

func (RDPTool) Name() string { return RDPToolName }

func (RDPTool) Description() string {
	return `Work in remote desktops: other Windows computers, through Windows' own Remote Desktop client. Each connection is shown to the user in the remote desktop panel of the app, and they can watch and work in it too. Windows asks the user, not you, for the password and about a server certificate it cannot verify. If the user switches the app to another conversation during your turn, you go on in the connections already open while the app shows them a strip naming this conversation, with Hold; a new connection waits until they show this conversation again.

Actions:
- connect {host, port?, user?}: open a connection and show it in the panel. Returns once signed in, which waits for the user to answer Windows (up to 3 minutes).
- list: this conversation's connections.
- screenshot: a picture of the connection as the panel shows it, saved as a PNG file and shown to the user in the conversation. A model that is sent images also gets the image. The picture's size is the view's: every x and y below is in its pixels, from the top left.
- click {x, y, button?, double?}: click the point; button is left (the default), right or middle; double for a double click.
- drag {x, y, to_x, to_y, button?}: press at one point, move to the other, release.
- move {x, y}: move the pointer there without clicking.
- scroll {x, y, direction, amount?}: turn the wheel over the point: up, down, left or right, amount notches (default 3).
- type {text}: type text where the focus is. A line break is Enter and a tab is Tab; anything else arrives as the character itself.
- key {keys}: a key or combination: "Enter", "Escape", "ctrl+a", "alt+F4", "win+r", "shift+Tab", "ctrl+shift+Escape".
- wait {seconds}: wait up to 10 seconds for the desktop to change.
- close: end the connection.
Every action but connect and list works in connection (an id from list), or the one the panel shows when none is given.

Look before you act and after: take a screenshot first, and again after a step to see what it did. A click is refused when the view has changed size since your last screenshot; take another.`
}

func (RDPTool) InputSchema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{
"action":{"type":"string","enum":["connect","list","screenshot","click","drag","move","scroll","type","key","wait","close"]},
"connection":{"type":"string","description":"a connection id from list; the one the panel shows when omitted"},
"host":{"type":"string"},
"port":{"type":"integer"},
"user":{"type":"string","description":"connect: the user to sign in as, DOMAIN\\user or user@domain"},
"x":{"type":"integer"},"y":{"type":"integer"},
"to_x":{"type":"integer"},"to_y":{"type":"integer"},
"button":{"type":"string","enum":["left","right","middle"]},
"double":{"type":"boolean"},
"direction":{"type":"string","enum":["up","down","left","right"]},
"amount":{"type":"integer"},
"text":{"type":"string"},
"keys":{"type":"string"},
"seconds":{"type":"number"}
},"required":["action"]}`)
}

// RequiresPermission is false: the tool asks inside Execute, with the
// subject each action has (see the file comment). A deny rule for "rdp"
// still refuses every call at the gate.
func (RDPTool) RequiresPermission(json.RawMessage) bool { return false }

type rdpInput struct {
	Action     string  `json:"action"`
	Connection string  `json:"connection"`
	Host       string  `json:"host"`
	Port       int     `json:"port"`
	User       string  `json:"user"`
	X          *int    `json:"x"`
	Y          *int    `json:"y"`
	ToX        *int    `json:"to_x"`
	ToY        *int    `json:"to_y"`
	Button     string  `json:"button"`
	Double     bool    `json:"double"`
	Direction  string  `json:"direction"`
	Amount     int     `json:"amount"`
	Text       string  `json:"text"`
	Keys       string  `json:"keys"`
	Seconds    float64 `json:"seconds"`
}

func (RDPTool) Describe(input json.RawMessage) string {
	var in rdpInput
	_ = json.Unmarshal(input, &in)
	switch in.Action {
	case "connect":
		return "rdp: connect to " + rdp.Address(in.Host, in.Port)
	case "type":
		return "rdp: type into the remote desktop"
	case "key":
		return "rdp: press " + in.Keys
	default:
		return "rdp: " + in.Action
	}
}

func rdpError(format string, args ...any) tools.Result {
	return tools.Result{Content: fmt.Sprintf(format, args...), IsError: true}
}

func rdpRefused(format string, args ...any) tools.Result {
	return tools.Result{Content: fmt.Sprintf(format, args...), IsError: true, Refused: true}
}

// rdpTextLimit bounds one type action. Text goes key by key, and a long
// one is better sent through a file the remote side can open.
const rdpTextLimit = 4000

func (t RDPTool) Execute(ctx context.Context, input json.RawMessage) tools.Result {
	var in rdpInput
	if err := json.Unmarshal(input, &in); err != nil {
		return rdpError("invalid input: %v", err)
	}
	sessionID, ok := SessionIDFromContext(ctx)
	if !ok {
		return rdpError("the remote desktop has no conversation to belong to")
	}
	if t.loop == nil {
		return rdpRefused("the remote desktop is not available here")
	}
	// Out of sight, everything but a new connection goes on: Windows
	// asks the person for its password.
	away, r := t.reach(ctx, sessionID, "the remote desktop is not available", in.Action != "connect")
	if r != nil {
		return *r
	}
	host := t.loop.RDP.Host()
	switch in.Action {
	case "connect":
		return t.connect(ctx, host, sessionID, in)
	case "list":
		return t.list(ctx, host, sessionID)
	case "wait":
		d := time.Duration(in.Seconds * float64(time.Second))
		if d <= 0 {
			d = time.Second
		}
		d = min(d, 10*time.Second)
		select {
		case <-ctx.Done():
			return tools.CancelledResult()
		case <-time.After(d):
		}
		return tools.Result{Content: fmt.Sprintf("Waited %.1f seconds.", d.Seconds())}
	}
	conn, res := t.pick(ctx, host, sessionID, in.Connection)
	if res != nil {
		return *res
	}
	if away {
		t.loop.RDP.Using(sessionID, conn.ID)
	}
	if refusal := t.hostDenied(conn); refusal != "" {
		return rdpRefused("%s", refusal)
	}
	if in.Action == "close" {
		// As the ssh and powershell tools refuse a terminal's close: a
		// connection the person holds is theirs while they hold it, and
		// one they opened is theirs to end. Not workable's checks: an
		// ended connection the model opened is closed all the same.
		switch {
		case t.loop.RDP.Held(conn.ID):
			return rdpRefused("the user holds connection %s: they are working in it, and keep you out until they let go", conn.ID)
		case conn.By == rdp.ByPerson:
			return rdpRefused("connection %s was opened by the user; ask them to close it", conn.ID)
		}
		if err := host.Close(ctx, conn.ID); err != nil {
			return rdpError("close: %v", err)
		}
		return tools.Result{Content: fmt.Sprintf("Closed connection %s to %s.", conn.ID, conn.Address())}
	}
	events, res := t.events(conn, in)
	if res != nil {
		return *res
	}
	if in.Action != "screenshot" {
		// Asked before the panel is brought to the connection, so the
		// question is answered with the person's own view in front of
		// them; everything below is checked again after the answer.
		subject := conn.Address()
		describe := fmt.Sprintf("rdp: %s on %s", t.Describe(input)[len("rdp: "):], subject)
		if ok, why := t.loop.Tools.PermitNamed(ctx, config.RDPInputToolName, subject, describe, false); !ok {
			return rdpRefused("%s", why)
		}
		// The answer can take a while, and what it was for can change
		// meanwhile: the setting turned off, a deny rule for the host
		// added. Both are asked again before anything is sent.
		if away, r = t.reach(ctx, sessionID, "the remote desktop is not available any more", true); r != nil {
			return *r
		}
		if away {
			t.loop.RDP.Using(sessionID, conn.ID)
		}
		if refusal := t.hostDenied(conn); refusal != "" {
			return rdpRefused("%s", refusal)
		}
	}
	if away {
		conn, res = t.outOfSight(ctx, host, sessionID, conn.ID)
	} else {
		conn, res = t.onScreen(ctx, host, sessionID, conn.ID)
	}
	if res != nil {
		return *res
	}
	if in.Action == "screenshot" {
		return t.screenshot(ctx, host, conn)
	}
	if events == nil {
		return rdpError("unknown action %q", in.Action)
	}
	if usesPoint(in.Action) {
		size, seen := t.shots.get(conn.ID)
		if !seen {
			return rdpRefused("take a screenshot of connection %s first: a point is in the pixels of its view", conn.ID)
		}
		if size != [2]int{conn.Width, conn.Height} {
			return rdpRefused("the view of connection %s is now %dx%d; your last screenshot was %dx%d, so its points are not where they were. Take another screenshot.", conn.ID, conn.Width, conn.Height, size[0], size[1])
		}
	}
	if err := host.Input(ctx, conn.ID, events); err != nil {
		if errors.Is(err, rdp.ErrBadInput) {
			return rdpError("%s: %v", in.Action, err)
		}
		return t.notNow(conn, err)
	}
	return tools.Result{Content: t.done(conn, in)}
}

func usesPoint(action string) bool {
	switch action {
	case "click", "drag", "move", "scroll":
		return true
	}
	return false
}

// events is an action as the input it sends, checked before anything is
// asked. A screenshot sends none.
func (t RDPTool) events(conn rdp.Conn, in rdpInput) ([]rdp.Event, *tools.Result) {
	bad := func(format string, args ...any) ([]rdp.Event, *tools.Result) {
		r := rdpError(format, args...)
		return nil, &r
	}
	point := func() (int, int, bool) {
		if in.X == nil || in.Y == nil {
			return 0, 0, false
		}
		return *in.X, *in.Y, true
	}
	switch in.Action {
	case "screenshot":
		return nil, nil
	case "click":
		x, y, ok := point()
		if !ok {
			return bad("click needs x and y")
		}
		count := 1
		if in.Double {
			count = 2
		}
		return []rdp.Event{{Kind: "click", X: x, Y: y, Button: in.Button, Count: count}}, nil
	case "move":
		x, y, ok := point()
		if !ok {
			return bad("move needs x and y")
		}
		return []rdp.Event{{Kind: "move", X: x, Y: y}}, nil
	case "drag":
		x, y, ok := point()
		if !ok || in.ToX == nil || in.ToY == nil {
			return bad("drag needs x, y, to_x and to_y")
		}
		return []rdp.Event{{Kind: "drag", X: x, Y: y, ToX: *in.ToX, ToY: *in.ToY, Button: in.Button}}, nil
	case "scroll":
		x, y, ok := point()
		if !ok {
			return bad("scroll needs x and y: the point the wheel turns over")
		}
		amount := in.Amount
		if amount <= 0 {
			amount = 3
		}
		if amount > 20 {
			return bad("amount is at most 20 notches")
		}
		e := rdp.Event{Kind: "wheel", X: x, Y: y}
		switch in.Direction {
		case "up", "":
			e.Delta = amount
		case "down":
			e.Delta = -amount
		case "left":
			e.Delta, e.Horizontal = -amount, true
		case "right":
			e.Delta, e.Horizontal = amount, true
		default:
			return bad("direction is up, down, left or right")
		}
		return []rdp.Event{e}, nil
	case "type":
		if in.Text == "" {
			return bad("type needs text")
		}
		if n := len([]rune(in.Text)); n > rdpTextLimit {
			return bad("type sends at most %d characters at a time; this was %d", rdpTextLimit, n)
		}
		return []rdp.Event{{Kind: "text", Text: in.Text}}, nil
	case "key":
		if strings.TrimSpace(in.Keys) == "" {
			return bad("key needs keys")
		}
		if _, err := rdp.KeyStrokes(in.Keys); err != nil {
			return bad("key: %v", err)
		}
		return []rdp.Event{{Kind: "keys", Keys: in.Keys}}, nil
	}
	return nil, nil
}

// done is what an action that went through reports.
func (t RDPTool) done(conn rdp.Conn, in rdpInput) string {
	at := func() string { return fmt.Sprintf("(%d, %d)", *in.X, *in.Y) }
	switch in.Action {
	case "click":
		what := "Clicked"
		if in.Double {
			what = "Double-clicked"
		}
		if in.Button == "right" || in.Button == "middle" {
			what += " with the " + in.Button + " button"
		}
		return fmt.Sprintf("%s at %s.", what, at())
	case "move":
		return fmt.Sprintf("Moved the pointer to %s.", at())
	case "drag":
		return fmt.Sprintf("Dragged from %s to (%d, %d).", at(), *in.ToX, *in.ToY)
	case "scroll":
		return fmt.Sprintf("Scrolled %s over %s.", strings.TrimSpace(in.Direction+" "), at())
	case "type":
		return fmt.Sprintf("Typed %d characters.", len([]rune(in.Text)))
	case "key":
		return "Pressed " + in.Keys + "."
	}
	return "Done."
}

// pick is the connection an action works in: the one named, or the one
// the panel shows, or the newest the conversation has open.
func (t RDPTool) pick(ctx context.Context, host rdp.Host, sessionID, id string) (rdp.Conn, *tools.Result) {
	st, err := host.State(ctx)
	if err != nil {
		r := rdpError("the remote desktop panel: %v", err)
		return rdp.Conn{}, &r
	}
	var mine []rdp.Conn
	for _, c := range st.Conns {
		if c.Session == sessionID {
			mine = append(mine, c)
		}
	}
	if id != "" {
		for _, c := range mine {
			if c.ID == id {
				return c, nil
			}
		}
		r := rdpError("no connection %q in this conversation; list shows them", id)
		return rdp.Conn{}, &r
	}
	for _, c := range mine {
		if c.Shown {
			return c, nil
		}
	}
	for i := len(mine) - 1; i >= 0; i-- {
		if mine[i].State != rdp.StateEnded {
			return mine[i], nil
		}
	}
	r := rdpError("this conversation has no remote desktop connection; connect first")
	return rdp.Conn{}, &r
}

// hostDenied is the refusal for a connection whose address a deny rule
// for rdp_connect covers, whoever opened it: the rule keeps the model off
// that host, including through a connection the person made.
func (t RDPTool) hostDenied(c rdp.Conn) string {
	if t.loop.Config == nil {
		return ""
	}
	for _, subject := range []string{rdpConnectSubject(c.Host, c.Port, c.User), c.Address()} {
		if t.loop.Config.DeniedAnywhere(config.RDPConnectToolName, subject) {
			return fmt.Sprintf("connection %s is to %s, which a permission rule for %q denies", c.ID, c.Host, config.RDPConnectToolName)
		}
	}
	return ""
}

// rdpConnectSubject is what rdp_connect rules match: user@host:port, or
// host:port with no user named.
func rdpConnectSubject(host string, port int, user string) string {
	addr := rdp.Address(host, port)
	if user != "" {
		return user + "@" + addr
	}
	return addr
}

// onScreen brings the connection onto the panel's view and waits for the
// window to say it is there, then checks it can be worked in: signed in,
// no Windows prompt open, not held, and the person not working in it.
func (t RDPTool) onScreen(ctx context.Context, host rdp.Host, sessionID, id string) (rdp.Conn, *tools.Result) {
	deadline := time.Now().Add(rdpShowWait)
	asked := false
	for {
		st, err := host.State(ctx)
		if err != nil {
			r := rdpError("the remote desktop panel: %v", err)
			return rdp.Conn{}, &r
		}
		var conn rdp.Conn
		found := false
		for _, c := range st.Conns {
			if c.ID == id && c.Session == sessionID {
				conn, found = c, true
			}
		}
		if !found {
			r := rdpError("connection %s is gone", id)
			return rdp.Conn{}, &r
		}
		if res := t.workable(conn); res != nil {
			return conn, res
		}
		if conn.Shown {
			return conn, nil
		}
		if !asked {
			t.loop.RDP.Show(sessionID, id)
			asked = true
		}
		if time.Now().After(deadline) {
			r := rdpRefused("connection %s is not on screen: the remote desktop panel is hidden or covered by a localcode window, or the desktop window is minimized. Windows draws nothing for it then, and the user cannot see what you do. Try again once it is on screen.", id)
			return conn, &r
		}
		select {
		case <-ctx.Done():
			r := tools.CancelledResult()
			return conn, &r
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// outOfSight has a connection drawn out of sight (rdp.Host.Park), for a
// call that goes on while its conversation is not shown, and checks it can
// be worked in.
func (t RDPTool) outOfSight(ctx context.Context, host rdp.Host, sessionID, id string) (rdp.Conn, *tools.Result) {
	conn, res := t.current(ctx, host, sessionID, id)
	if res != nil {
		return conn, res
	}
	if res := t.workable(conn); res != nil {
		return conn, res
	}
	parked, err := host.Park(ctx, id)
	if err != nil {
		r := t.notNow(conn, err)
		return conn, &r
	}
	return parked, nil
}

// current is the conversation's connection id as the window has it now.
func (t RDPTool) current(ctx context.Context, host rdp.Host, sessionID, id string) (rdp.Conn, *tools.Result) {
	st, err := host.State(ctx)
	if err != nil {
		r := rdpError("the remote desktop panel: %v", err)
		return rdp.Conn{}, &r
	}
	for _, c := range st.Conns {
		if c.ID == id && c.Session == sessionID {
			return c, nil
		}
	}
	r := rdpError("connection %s is gone", id)
	return rdp.Conn{}, &r
}

// workable is the refusal for working in a connection now, or nil.
func (t RDPTool) workable(c rdp.Conn) *tools.Result {
	var r tools.Result
	switch {
	case c.State == rdp.StateEnded:
		r = rdpError("connection %s ended: %s", c.ID, c.Ended)
	case c.State != rdp.StateConnected:
		r = rdpRefused("connection %s is still signing in; Windows may be asking the user for the password", c.ID)
	case c.Prompt:
		r = rdpRefused("Windows is asking the user something about connection %s; wait until they have answered", c.ID)
	case t.loop.RDP.Held(c.ID):
		r = rdpRefused("the user holds connection %s: they are working in it, and keep you out until they let go", c.ID)
	case c.PersonAt > 0 && time.Since(time.UnixMilli(c.PersonAt)) < rdpPersonQuiet:
		r = rdpRefused("the user is working in connection %s; try again in a few seconds", c.ID)
	default:
		return nil
	}
	return &r
}

// notNow is a refusal the window answered with.
func (t RDPTool) notNow(c rdp.Conn, err error) tools.Result {
	switch {
	case errors.Is(err, rdp.ErrHidden) && c.Parked:
		return rdpRefused("Windows draws nothing for connection %s now: the desktop window is minimized. Try again once it is restored", c.ID)
	case errors.Is(err, rdp.ErrHidden):
		return rdpRefused("connection %s went off screen; try again once the panel shows it", c.ID)
	case errors.Is(err, rdp.ErrPrompt):
		return rdpRefused("Windows is asking the user something about connection %s; wait until they have answered", c.ID)
	case errors.Is(err, rdp.ErrNotReady):
		return rdpError("connection %s: %v", c.ID, err)
	}
	return rdpError("connection %s: %v", c.ID, err)
}

func (t RDPTool) screenshot(ctx context.Context, host rdp.Host, c rdp.Conn) tools.Result {
	shot, err := host.Screenshot(ctx, c.ID)
	if err != nil {
		return t.notNow(c, err)
	}
	path, err := saveSnapshot(ctx, shot.PNG)
	if err != nil {
		return rdpError("screenshot: %v", err)
	}
	t.shots.set(c.ID, shot.Width, shot.Height)
	text := fmt.Sprintf("Screenshot of connection %s (%s), %dx%d, saved to %s.", c.ID, c.Address(), shot.Width, shot.Height, path)
	res := tools.Result{Content: text, Snapshot: path}
	switch {
	case !viewsImages(ctx):
		res.Content += " This model is not sent images, so it has the file and not the picture."
	case len(shot.PNG) > provider.MaxImageBytes || shot.Width > provider.MaxImageSide || shot.Height > provider.MaxImageSide:
		res.Content += fmt.Sprintf(" It is too big to send to the model (%d bytes; the limits are %d bytes and %d pixels a side), so it has the file and not the picture.", len(shot.PNG), provider.MaxImageBytes, provider.MaxImageSide)
	default:
		res.Images = []provider.Block{provider.ImageBlock("image/png", shot.PNG)}
	}
	return res
}

// printableRDPHost refuses a host that is not printable ASCII, so the
// question shown to the person says exactly what will be connected to.
func printableRDPHost(s string) error {
	for _, r := range s {
		if r > unicode.MaxASCII || !unicode.IsPrint(r) || unicode.IsSpace(r) {
			return fmt.Errorf("%q: a host is printable ASCII with no spaces (write an international name in its xn-- form)", s)
		}
	}
	return nil
}

// rdpSignInWait is how long a connect waits for the user to answer
// Windows' questions and the sign-in to finish.
var rdpSignInWait = 3 * time.Minute

// rdpShowWait is how long an action waits for the panel to bring its
// connection on screen: the panel polls about once a second.
var rdpShowWait = 5 * time.Second

func (t RDPTool) connect(ctx context.Context, host rdp.Host, sessionID string, in rdpInput) tools.Result {
	name := strings.TrimSpace(in.Host)
	if name == "" {
		return rdpError("connect needs a host")
	}
	if h, p, ok := splitRDPHostPort(name); ok {
		if in.Port != 0 && in.Port != p {
			return rdpError("give the port once: in host or in port")
		}
		name, in.Port = h, p
	}
	user := strings.TrimSpace(in.User)
	if err := printableRDPHost(name); err != nil {
		return rdpError("%v", err)
	}
	if strings.ContainsAny(user, "\r\n\t") {
		return rdpError("a user name is one line")
	}
	if in.Port < 0 || in.Port > 65535 {
		return rdpError("port %d is not a port", in.Port)
	}
	subject := rdpConnectSubject(name, in.Port, user)
	if ok, why := t.loop.Tools.PermitNamed(ctx, config.RDPConnectToolName, subject, "rdp: connect to "+subject, false); !ok {
		return rdpRefused("%s", why)
	}
	// As for input: asked again once the question is answered.
	if _, r := t.reach(ctx, sessionID, "the remote desktop is not available any more", false); r != nil {
		return *r
	}
	if t.loop.Config.DeniedAnywhere(config.RDPConnectToolName, subject) || t.loop.Config.DeniedAnywhere(config.RDPConnectToolName, rdp.Address(name, in.Port)) {
		return rdpRefused("a permission rule for %q denies %s", config.RDPConnectToolName, name)
	}
	conn, err := host.Connect(ctx, rdp.ConnectRequest{Session: sessionID, Host: name, Port: in.Port, User: user, By: rdp.ByModel})
	if err != nil {
		return rdpError("connect to %s: %v", subject, err)
	}
	t.loop.RDP.Show(sessionID, conn.ID)
	wait, cancel := context.WithTimeout(ctx, rdpSignInWait)
	defer cancel()
	for {
		st, err := host.State(wait)
		if err == nil {
			for _, c := range st.Conns {
				if c.ID != conn.ID {
					continue
				}
				switch c.State {
				case rdp.StateConnected:
					return tools.Result{Content: fmt.Sprintf("Connected: connection %s to %s, signed in as %s. The view is %dx%d. Take a screenshot to see it.", c.ID, c.Address(), orUnknown(c.User), c.Width, c.Height)}
				case rdp.StateEnded:
					return rdpError("connection %s to %s ended before signing in: %s", c.ID, c.Address(), c.Ended)
				}
			}
		}
		select {
		case <-ctx.Done():
			_ = host.Close(context.Background(), conn.ID)
			return tools.CancelledResult()
		case <-wait.Done():
			return rdpError("connection %s to %s is still signing in after %s: Windows is waiting for the user. It stays in the panel; list shows when it is ready.", conn.ID, conn.Address(), rdpSignInWait)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "the user Windows asked for"
	}
	return s
}

// splitRDPHostPort reads "host:port" and "[v6]:port"; a bare host, or an
// IPv6 address without brackets, is not split.
func splitRDPHostPort(s string) (string, int, bool) {
	if strings.HasPrefix(s, "[") {
		end := strings.Index(s, "]")
		if end < 0 {
			return "", 0, false
		}
		hostPart, rest := s[1:end], s[end+1:]
		if rest == "" {
			return hostPart, 0, true
		}
		if !strings.HasPrefix(rest, ":") {
			return "", 0, false
		}
		var p int
		if _, err := fmt.Sscanf(rest[1:], "%d", &p); err != nil || fmt.Sprint(p) != rest[1:] {
			return "", 0, false
		}
		return hostPart, p, true
	}
	if strings.Count(s, ":") != 1 {
		return "", 0, false
	}
	h, ps, _ := strings.Cut(s, ":")
	var p int
	if _, err := fmt.Sscanf(ps, "%d", &p); err != nil || fmt.Sprint(p) != ps {
		return "", 0, false
	}
	return h, p, true
}

func (t RDPTool) list(ctx context.Context, host rdp.Host, sessionID string) tools.Result {
	st, err := host.State(ctx)
	if err != nil {
		return rdpError("the remote desktop panel: %v", err)
	}
	var b strings.Builder
	for _, c := range st.Conns {
		if c.Session != sessionID {
			continue
		}
		fmt.Fprintf(&b, "%s: %s", c.ID, c.Address())
		if c.User != "" {
			fmt.Fprintf(&b, " as %s", c.User)
		}
		fmt.Fprintf(&b, ", %s", c.State)
		if c.State == rdp.StateEnded && c.Ended != "" {
			fmt.Fprintf(&b, " (%s)", c.Ended)
		}
		if c.Shown {
			fmt.Fprintf(&b, ", on screen at %dx%d", c.Width, c.Height)
		}
		if t.loop.RDP.Held(c.ID) {
			b.WriteString(", held by the user")
		}
		fmt.Fprintf(&b, ", opened by the %s\n", c.By)
	}
	if b.Len() == 0 {
		return tools.Result{Content: "This conversation has no remote desktop connection."}
	}
	return tools.Result{Content: strings.TrimRight(b.String(), "\n")}
}
