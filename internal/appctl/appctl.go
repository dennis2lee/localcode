// Package appctl lets a conversation's model read and operate an
// application window on the computer the daemon runs on, after the person
// connected that window: its controls and text through UI Automation on
// Windows and the Accessibility API on macOS, a picture of it, and
// pointer and keyboard input.
//
// This file is the platform-neutral contract. The Windows backend is in
// the *_windows.go files, the macOS backend in the *_darwin.go files;
// every other platform gets a backend that is never available
// (stub_other.go). The policy that does not need the
// platform (which windows and keys are refused, the address check for
// browsers, the fence around content, element ids, picture scaling) is in
// policy.go so every platform tests it.
//
// See docs/USAGE.md, "Apps on this computer", for what the person sees.
package appctl

import (
	"context"
	"errors"
	"time"
)

// Errors a caller tells apart. Each wraps a reason meant for the person or
// the model, so the text of the error is what is shown.
var (
	// ErrUnavailable: the backend cannot work here now (not Windows, an
	// elevated daemon, no interactive desktop, a locked screen).
	ErrUnavailable = errors.New("apps unavailable")
	// ErrRefused: this window may not be connected or acted on.
	ErrRefused = errors.New("refused")
	// ErrGone: the window closed, changed process, or hid.
	ErrGone = errors.New("window gone")
	// ErrBusy: the person is working in the window, or input is in flight.
	ErrBusy = errors.New("busy")
	// ErrNotResponding: the app did not answer in time.
	ErrNotResponding = errors.New("not responding")
	// ErrStale: an element id whose element no longer exists or changed.
	ErrStale = errors.New("element gone; read again")
)

// Rect is a rectangle in the pixels of the window's last picture: left,
// top, width and height, from the window's top left.
type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Window is one top-level window as the picker shows it.
type Window struct {
	// Token names this exact window (handle, process id and process
	// creation time), signed by the backend, for Connect.
	Token string `json:"token"`
	// Handle is the window handle, for logs only.
	Handle uint64 `json:"handle"`
	PID    uint32 `json:"pid"`
	// Exe is the image name (notepad.exe); Path the full image path.
	Exe  string `json:"exe"`
	Path string `json:"path"`
	// Title is the window title, printable characters only, cut.
	Title string `json:"title"`
	Class string `json:"class"`
	// Minimized: the window is minimized now.
	Minimized bool `json:"minimized,omitempty"`
	// Refused is why the window cannot be connected; empty when it can.
	Refused string `json:"refused,omitempty"`
	// Warn is what the person should know before connecting it.
	Warn string `json:"warn,omitempty"`
	// Browser: a web browser, whose active tab is checked on every call.
	Browser bool `json:"browser,omitempty"`
	// AskEach: every action in the window asks the person, whatever the
	// rules say (a file manager, which reaches every folder and can open
	// programs).
	AskEach bool `json:"ask_each,omitempty"`
}

// Node is one control in a Read.
type Node struct {
	// ID names the element for later actions on this connection ("e12").
	ID    string `json:"id"`
	Depth int    `json:"depth"`
	// Role is the UI Automation control type name: Button, Edit, ...
	Role  string `json:"role"`
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
	Rect  Rect   `json:"rect"`
	// Framework is the UIA framework id: Win32, WPF, XAML, Chrome, ...
	Framework string `json:"framework,omitempty"`
	Enabled   bool   `json:"enabled"`
	Focused   bool   `json:"focused,omitempty"`
	Offscreen bool   `json:"offscreen,omitempty"`
	Password  bool   `json:"password,omitempty"`
	// Can lists the actions the element supports: invoke, set_value,
	// toggle, expand, collapse, select, scroll, text.
	Can []string `json:"can,omitempty"`
}

// ReadOptions bounds a Read.
type ReadOptions struct {
	// Root is an element id to read below; empty reads the window.
	Root string
	// MaxNodes bounds the nodes returned (default 300, at most 800).
	MaxNodes int
}

// Picture is a screenshot, scaled to fit the model's image limits.
type Picture struct {
	PNG []byte
	// W and H are the picture's size, the space of every coordinate.
	W, H int
	// Scale is window pixels per picture pixel (>= 1).
	Scale float64
}

// Pointer is one pointer action, in picture pixels, or on an element.
type Pointer struct {
	// Kind: click, double, drag, move, scroll.
	Kind string
	// Element, when set, is acted on at its centre as measured now.
	Element string
	X, Y    int
	ToX     int
	ToY     int
	// Button: left (default), right, middle.
	Button string
	// Direction and Amount for scroll.
	Direction string
	Amount    int
}

// Keys is typing or a key combination.
type Keys struct {
	// Text is typed as characters; Combo is one key or combination
	// ("Enter", "ctrl+a"). Exactly one is set.
	Text  string
	Combo string
}

// Change is what an action left different, or nothing seen.
type Change struct {
	Title   string `json:"title,omitempty"`
	Focus   string `json:"focus,omitempty"`
	Changed bool   `json:"changed"`
}

// Presence is what the backend knows of the person at the computer.
type Presence struct {
	// LastInput is the time of the last physical key or pointer input
	// anywhere; zero when none has been seen since start.
	LastInput time.Time
	// LastInputIn maps a connected window's handle to the time of the
	// last physical input while it was in front.
	LastInputIn map[uint64]time.Time
}

// Backend lists windows and attaches to one.
type Backend interface {
	// Available reports whether the backend can work now, and why not.
	Available() (bool, string)
	// Windows lists the top-level windows a person can pick from.
	Windows(ctx context.Context) ([]Window, error)
	// Attach connects to the window a token from Windows names, after
	// checking it is still that window and still allowed.
	Attach(ctx context.Context, token string) (Target, error)
	// Presence reports the person's recent physical input.
	Presence() Presence
}

// Target is one connected window. Every method checks first that the
// window is still the one connected (handle, process, creation time),
// visible and not cloaked, and that the desktop is the person's.
type Target interface {
	// Info is the window as it is now.
	Info(ctx context.Context) (Window, error)
	// Addresses are the addresses of every page a browser window shows:
	// the active tab's first, then each one beside it (a split view, a
	// side panel, docked developer tools). None for a window that is not
	// a browser. A page whose address cannot be read is an error.
	Addresses(ctx context.Context) ([]string, error)
	Read(ctx context.Context, opts ReadOptions) ([]Node, error)
	Find(ctx context.Context, role, name string) ([]Node, error)
	Text(ctx context.Context, element string) (string, error)
	Screenshot(ctx context.Context) (Picture, error)
	// Act applies a UIA pattern action to an element: invoke, toggle,
	// expand, collapse, select, focus, set_value (text in value).
	Act(ctx context.Context, action, element, value string) (Change, error)
	// Pointer and Type inject input. They take the front only when the
	// caller allowed it (front) and the person has been quiet; they stop
	// when the person uses the keyboard or mouse.
	Pointer(ctx context.Context, p Pointer, front bool) (Change, error)
	Type(ctx context.Context, k Keys, front bool) (Change, error)
	// Wait waits up to d for the window to change.
	Wait(ctx context.Context, d time.Duration) (Change, error)
	// Close releases everything held for the window.
	Close()
}

// Options configure a backend.
type Options struct {
	// Secret signs window tokens; random per daemon start.
	Secret []byte
	// Logf receives diagnostics; nil discards them.
	Logf func(format string, args ...any)
}

// Supported reports whether this platform has a backend at all: Windows
// and macOS. Elsewhere apps never work, whatever the setting says.
func Supported() bool { return supported }

// New returns this platform's backend: backend_windows.go on Windows,
// backend_darwin.go on macOS, stub_other.go elsewhere, where Available
// always reports false.
// (Declared per platform; this comment is the contract.)
