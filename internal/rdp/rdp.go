// Package rdp is the remote desktop panel: connections to other Windows
// machines through Windows' own Remote Desktop client, shown in a panel of
// the desktop window, where the model and the person both work in them.
//
// Windows only, and the desktop window only. The client is the Remote
// Desktop ActiveX control in mstscax.dll, hosted in the window process
// (native_windows.go). Nothing here speaks the RDP protocol: signing in,
// the server's certificate, the keyboard layout and the clipboard are all
// Windows' own, and a password is typed into Windows' own prompt, never
// into localcode.
//
// The control lives in the window process, and the daemon behind the
// window is not always that process: after an update the window fronts a
// newer daemon started beside it (cmd/localcode/gui_swap.go). So the
// daemon reaches the controls through Host, which is the native host
// itself when the daemon runs in the window process, and an HTTP client
// of the window's own loopback listener (server.go, client.go) when it
// does not. Connections belong to the window process, and so outlive a
// daemon being replaced.
//
// The page decides where a connection is drawn, through a binding of the
// window (lcRDPView): the control is a native window laid over the
// panel's view, above the page. The page hides it while anything of its
// own is over the panel, since nothing on the page can be drawn above a
// native window.
package rdp

import (
	"context"
	"errors"
	"fmt"
)

// ProtocolVersion is the version of the window's host API. A daemon
// refuses a host that answers with another, rather than guessing what an
// older or newer window means.
const ProtocolVersion = 1

// Who opened a connection.
const (
	ByModel  = "model"
	ByPerson = "person"
)

// A connection's state.
const (
	// StateConnecting is from Connect until Windows reports the sign-in
	// complete. Windows' own prompts (the password, a certificate it
	// cannot verify) are answered in this state.
	StateConnecting = "connecting"
	// StateConnected is a signed-in session.
	StateConnected = "connected"
	// StateEnded is a connection that is over; Ended says why. It stays
	// listed until it is closed.
	StateEnded = "ended"
)

// Conn is one connection the window holds.
type Conn struct {
	ID      string `json:"id"`
	Session string `json:"session"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	User    string `json:"user,omitempty"`
	By      string `json:"by"`
	State   string `json:"state"`
	// Ended is why a connection ended, in Windows' words.
	Ended string `json:"ended,omitempty"`
	// Width and Height are the view's size in pixels, which is the size
	// of a screenshot and the space a click's coordinates are in.
	Width  int `json:"width"`
	Height int `json:"height"`
	// Shown is whether the panel draws this connection on screen now.
	Shown bool `json:"shown"`
	// Parked is whether the connection is drawn out of sight, in a
	// window of its own off every screen (Host.Park), while the panel
	// shows another conversation.
	Parked bool `json:"parked,omitempty"`
	// Prompt is whether a Windows dialog for this connection is open: the
	// password, or a certificate it could not verify.
	Prompt bool `json:"prompt,omitempty"`
	// PersonAt is when the person last worked in this connection, in
	// Unix milliseconds: a key or a click while its view had the focus.
	PersonAt int64 `json:"person_at,omitempty"`
}

// Address is host:port, as the connection's subject reads it.
func (c Conn) Address() string { return Address(c.Host, c.Port) }

// Address is a host and port as one string, the port always written.
func Address(host string, port int) string {
	if port == 0 {
		port = DefaultPort
	}
	if containsColon(host) {
		return fmt.Sprintf("[%s]:%d", host, port)
	}
	return fmt.Sprintf("%s:%d", host, port)
}

func containsColon(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return true
		}
	}
	return false
}

// DefaultPort is Remote Desktop's port.
const DefaultPort = 3389

// State is everything the window holds.
type State struct {
	Version int `json:"version"`
	// Parks is whether the window can draw a connection out of sight
	// (Host.Park). The window of an older localcode leaves it out.
	Parks bool   `json:"parks,omitempty"`
	Conns []Conn `json:"conns"`
}

// ConnectRequest opens a connection.
type ConnectRequest struct {
	Session string `json:"session"`
	Host    string `json:"host"`
	Port    int    `json:"port,omitempty"`
	User    string `json:"user,omitempty"`
	By      string `json:"by"`
}

// Event is one piece of input for a connection. Coordinates are in the
// view's pixels (Conn.Width by Conn.Height).
type Event struct {
	// Kind is click, move, drag, wheel, keys or text.
	Kind string `json:"kind"`
	X    int    `json:"x,omitempty"`
	Y    int    `json:"y,omitempty"`
	// ToX and ToY are where a drag ends.
	ToX int `json:"to_x,omitempty"`
	ToY int `json:"to_y,omitempty"`
	// Button is left, right or middle, for click and drag.
	Button string `json:"button,omitempty"`
	// Count is 2 for a double click.
	Count int `json:"count,omitempty"`
	// Delta is the wheel's turn in notches, up (or right) positive.
	Delta int `json:"delta,omitempty"`
	// Horizontal turns the wheel sideways.
	Horizontal bool `json:"horizontal,omitempty"`
	// Keys is a combination for keys: "Enter", "ctrl+a".
	Keys string `json:"keys,omitempty"`
	// Text is typed by text.
	Text string `json:"text,omitempty"`
}

// Shot is a screenshot of a connection's view.
type Shot struct {
	PNG    []byte `json:"png"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Host is the window's connections, as the daemon reaches them.
type Host interface {
	State(ctx context.Context) (State, error)
	Connect(ctx context.Context, req ConnectRequest) (Conn, error)
	// Close ends a connection and forgets it.
	Close(ctx context.Context, id string) error
	// CloseSession closes every connection of a conversation.
	CloseSession(ctx context.Context, session string) error
	// CloseAll closes every connection.
	CloseAll(ctx context.Context) error
	// Screenshot captures a connection's view. It fails with ErrHidden
	// while the view is neither on screen nor parked: Windows draws
	// nothing for a control it is not showing.
	Screenshot(ctx context.Context, id string) (Shot, error)
	// Input sends events to a connection, in order, all or none: each is
	// checked against the view first.
	Input(ctx context.Context, id string, events []Event) error
	// Park draws a connection the panel does not show in a window of its
	// own, off every screen, at its view's size, so a screenshot and
	// input work while the panel shows another conversation. A
	// connection on screen or parked already is answered as it is. The
	// panel showing it again takes it back. A window of a localcode
	// before this fails with ErrUnsupported.
	Park(ctx context.Context, id string) (Conn, error)
}

// Errors a host answers with. Each crosses the HTTP API by its code.
var (
	ErrNoConn   = errors.New("no such connection")
	ErrHidden   = errors.New("the connection is not on screen in the remote desktop panel")
	ErrNotReady = errors.New("the connection is not signed in")
	ErrPrompt   = errors.New("a Windows prompt for this connection is open")
	ErrLimit    = errors.New("too many connections")
	ErrBadInput = errors.New("invalid input")
	// ErrUnsupported is a request the window's host API does not have:
	// the window is an older localcode's, still open after an update.
	ErrUnsupported = errors.New("the desktop window's remote desktop is an older localcode's and cannot do this; it can once the app is restarted")
)

var errorCodes = map[string]error{
	"no_conn":   ErrNoConn,
	"hidden":    ErrHidden,
	"not_ready": ErrNotReady,
	"prompt":    ErrPrompt,
	"limit":     ErrLimit,
	"bad_input": ErrBadInput,
}

func codeOf(err error) string {
	for code, e := range errorCodes {
		if errors.Is(err, e) {
			return code
		}
	}
	return ""
}

// Limits on connections, as for SSH terminals.
const (
	MaxPerSession = 8
	MaxTotal      = 32
)
