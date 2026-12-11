// Package appctltest is a backend for tests of what is built on
// internal/appctl: windows that are only data, targets that record what
// they were asked to do, and a person whose input a test sets. It is a
// package of its own so the binary never links it.
package appctltest

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"localcode/internal/appctl"
)

// Backend is a fake appctl.Backend.
type Backend struct {
	mu sync.Mutex
	// Avail and Why are what Available answers.
	Avail bool
	Why   string
	// WindowsErr is what Windows answers with, when set.
	WindowsErr error
	// OnAvailable runs on every Available, outside the lock: a test
	// changes the world at an exact step.
	OnAvailable func()
	targets     map[string]*Target
	order       []string
	presence    appctl.Presence
}

// New is a backend that is available, with no windows and nobody at the
// keyboard.
func New() *Backend {
	return &Backend{Avail: true, targets: map[string]*Target{}}
}

// Token is the token of the window with this handle.
func Token(handle uint64) string { return fmt.Sprintf("tok-%d", handle) }

// Add puts a window on the fake desktop and answers its target. The
// target is the one Attach hands out for the window's token.
func (b *Backend) Add(w appctl.Window) *Target {
	b.mu.Lock()
	defer b.mu.Unlock()
	if w.Token == "" {
		w.Token = Token(w.Handle)
	}
	t := &Target{W: w, Change: appctl.Change{Changed: true, Title: w.Title}}
	b.targets[w.Token] = t
	b.order = append(b.order, w.Token)
	return t
}

// Target is the target of a window Add put there.
func (b *Backend) Target(handle uint64) *Target {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.targets[Token(handle)]
}

// SetAvailable sets what Available answers.
func (b *Backend) SetAvailable(ok bool, why string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Avail, b.Why = ok, why
}

// Touch records the person's key or click now, anywhere.
func (b *Backend) Touch(at time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.presence.LastInput = at
}

// TouchIn records the person's input at, while the window with handle
// was in front.
func (b *Backend) TouchIn(handle uint64, at time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.presence.LastInputIn == nil {
		b.presence.LastInputIn = map[uint64]time.Time{}
	}
	b.presence.LastInputIn[handle] = at
	b.presence.LastInput = at
}

func (b *Backend) Available() (bool, string) {
	b.mu.Lock()
	on := b.OnAvailable
	b.mu.Unlock()
	if on != nil {
		on()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Avail, b.Why
}

func (b *Backend) Windows(context.Context) ([]appctl.Window, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.WindowsErr != nil {
		return nil, b.WindowsErr
	}
	out := []appctl.Window{}
	for _, tok := range b.order {
		out = append(out, b.targets[tok].Info0())
	}
	return out, nil
}

func (b *Backend) Attach(_ context.Context, token string) (appctl.Target, error) {
	b.mu.Lock()
	t, ok := b.targets[token]
	b.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("%w: not a window of this desktop (the token is not one this localcode signed)", appctl.ErrRefused)
	}
	if err := t.err(); err != nil {
		return nil, err
	}
	t.mu.Lock()
	t.Attached++
	t.Closed = false
	t.mu.Unlock()
	return t, nil
}

func (b *Backend) Presence() appctl.Presence {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.presence
	if b.presence.LastInputIn != nil {
		p.LastInputIn = map[uint64]time.Time{}
		for k, v := range b.presence.LastInputIn {
			p.LastInputIn[k] = v
		}
	}
	return p
}

// Target is a fake appctl.Target. Every field may be set by a test while
// no call is under way; the methods lock.
type Target struct {
	mu sync.Mutex
	W  appctl.Window
	// Address is the active tab's address a browser reports; URLErr an
	// error in its place. URLs, when not empty, are answered first, one
	// per call, before Address: a page that moves between two checks.
	// Panes are the addresses of the pages shown beside the active tab
	// (a split view, a side panel), reported after it.
	Address string
	URLs    []string
	URLErr  error
	Panes   []string
	// Nodes is what Read and Find answer; TextOut what Text answers.
	Nodes   []appctl.Node
	TextOut string
	// Pic is what Screenshot answers.
	Pic appctl.Picture
	// Change is what every action and Wait answers.
	Change appctl.Change
	// Err, when set, is what every method answers (ErrGone, ...).
	Err error
	// During runs inside every action, before it answers: a test moves
	// a browser to another page there, or holds the action in flight.
	During func(ctx context.Context)
	// DuringRead runs inside every read (Read, Find, Text, Screenshot,
	// Wait), before it answers: a test holds a read in flight there.
	DuringRead func(ctx context.Context)
	// OnCall runs after each call is recorded, outside the lock, with the
	// call as Calls records it: a test changes the world at an exact step.
	OnCall func(call string)
	// ActErr, when set, is what every action answers, while reads and
	// Info still work: a refusal the backend makes at input time.
	ActErr error
	// Calls records every call, as "info", "addresses", "read", "find Button
	// OK", "text e1", "screenshot", "act invoke e1 ", "pointer click
	// e1 0,0 front", "type text hello front", "type combo ctrl+s
	// front", "wait 1s".
	Calls    []string
	Attached int
	Closed   bool
}

// Info0 is the window as Windows lists it, without a call recorded.
func (t *Target) Info0() appctl.Window {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.W
}

func (t *Target) record(call string) {
	t.mu.Lock()
	t.Calls = append(t.Calls, call)
	on := t.OnCall
	t.mu.Unlock()
	if on != nil {
		on(call)
	}
}

// reading runs DuringRead, and answers the read's context ending.
func (t *Target) reading(ctx context.Context) error {
	t.mu.Lock()
	during := t.DuringRead
	t.mu.Unlock()
	if during != nil {
		during(ctx)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("stopped: %w", err)
	}
	return nil
}

func (t *Target) err() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.Err
}

// Did is every call recorded whose text starts with prefix.
func (t *Target) Did(prefix string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, c := range t.Calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// Set changes the target under its lock.
func (t *Target) Set(change func(*Target)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	change(t)
}

func (t *Target) Info(context.Context) (appctl.Window, error) {
	t.record("info")
	if err := t.err(); err != nil {
		return appctl.Window{}, err
	}
	return t.Info0(), nil
}

func (t *Target) Addresses(context.Context) ([]string, error) {
	t.record("addresses")
	if err := t.err(); err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.URLErr != nil {
		return nil, t.URLErr
	}
	if !t.W.Browser {
		return nil, nil
	}
	active := t.Address
	if len(t.URLs) > 0 {
		active = t.URLs[0]
		t.URLs = t.URLs[1:]
	}
	return append([]string{active}, t.Panes...), nil
}

func (t *Target) Read(ctx context.Context, opts appctl.ReadOptions) ([]appctl.Node, error) {
	t.record(fmt.Sprintf("read %s %d", opts.Root, opts.MaxNodes))
	if err := t.err(); err != nil {
		return nil, err
	}
	if err := t.reading(ctx); err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]appctl.Node(nil), t.Nodes...), nil
}

func (t *Target) Find(ctx context.Context, role, name string) ([]appctl.Node, error) {
	t.record("find " + role + " " + name)
	if err := t.err(); err != nil {
		return nil, err
	}
	if err := t.reading(ctx); err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []appctl.Node
	for _, n := range t.Nodes {
		if (role == "" || strings.EqualFold(n.Role, role)) && strings.Contains(strings.ToLower(n.Name), strings.ToLower(name)) {
			out = append(out, n)
		}
	}
	return out, nil
}

func (t *Target) Text(ctx context.Context, element string) (string, error) {
	t.record("text " + element)
	if err := t.err(); err != nil {
		return "", err
	}
	if err := t.reading(ctx); err != nil {
		return "", err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.TextOut, nil
}

func (t *Target) Screenshot(ctx context.Context) (appctl.Picture, error) {
	t.record("screenshot")
	if err := t.err(); err != nil {
		return appctl.Picture{}, err
	}
	if err := t.reading(ctx); err != nil {
		return appctl.Picture{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.Pic, nil
}

// act is what every action does: record, run During, answer.
func (t *Target) act(ctx context.Context, call string) (appctl.Change, error) {
	t.record(call)
	if err := t.err(); err != nil {
		return appctl.Change{}, err
	}
	t.mu.Lock()
	during := t.During
	t.mu.Unlock()
	if during != nil {
		during(ctx)
	}
	if err := ctx.Err(); err != nil {
		return appctl.Change{}, fmt.Errorf("%w: stopped: %v", appctl.ErrBusy, err)
	}
	if err := t.err(); err != nil {
		return appctl.Change{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ActErr != nil {
		return appctl.Change{}, t.ActErr
	}
	return t.Change, nil
}

func (t *Target) Act(ctx context.Context, action, element, value string) (appctl.Change, error) {
	return t.act(ctx, fmt.Sprintf("act %s %s %s", action, element, value))
}

func (t *Target) Pointer(ctx context.Context, p appctl.Pointer, front bool) (appctl.Change, error) {
	call := fmt.Sprintf("pointer %s %s %d,%d", p.Kind, p.Element, p.X, p.Y)
	if p.Kind == "drag" {
		call += fmt.Sprintf(" to %d,%d", p.ToX, p.ToY)
	}
	if p.Kind == "scroll" {
		call += fmt.Sprintf(" %s %d", p.Direction, p.Amount)
	}
	if p.Button != "" {
		call += " " + p.Button
	}
	if front {
		call += " front"
	}
	return t.act(ctx, call)
}

func (t *Target) Type(ctx context.Context, k appctl.Keys, front bool) (appctl.Change, error) {
	call := "type text " + k.Text
	if k.Combo != "" {
		call = "type combo " + k.Combo
	}
	if front {
		call += " front"
	}
	return t.act(ctx, call)
}

func (t *Target) Wait(ctx context.Context, d time.Duration) (appctl.Change, error) {
	t.record(fmt.Sprintf("wait %s", d))
	if err := t.err(); err != nil {
		return appctl.Change{}, err
	}
	if err := t.reading(ctx); err != nil {
		return appctl.Change{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.Change, nil
}

func (t *Target) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Closed = true
}

var (
	_ appctl.Backend = (*Backend)(nil)
	_ appctl.Target  = (*Target)(nil)
)
