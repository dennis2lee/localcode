package appctl_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/appctl"
	"localcode/internal/appctl/appctltest"
)

// clock is a time a test moves by hand.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// newManager is a manager over a fake desktop with a person who just
// clicked, on a daemon that listens on loopback.
func newManager(t *testing.T) (*appctl.Manager, *appctltest.Backend, *clock) {
	t.Helper()
	b := appctltest.New()
	m := appctl.NewManager(b)
	c := &clock{t: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
	m.SetClock(c.now)
	m.SetListen("127.0.0.1", true)
	b.Touch(c.now())
	return m, b, c
}

func notepad(handle uint64) appctl.Window {
	return appctl.Window{Handle: handle, PID: uint32(handle) + 1000, Exe: "notepad.exe", Path: `C:\Windows\notepad.exe`, Title: fmt.Sprintf("Note %d - Notepad", handle)}
}

func TestAConnectNeedsThePersonAtTheComputer(t *testing.T) {
	m, b, clk := newManager(t)
	b.Add(notepad(1))
	clk.add(appctl.PresenceWindow + time.Second)
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil); !errors.Is(err, appctl.ErrAbsent) {
		t.Fatalf("a connect with no key or click in the last 3 seconds: %v", err)
	}
	b.Touch(clk.now())
	c, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != "a1" || c.Session != "s1" || c.Exe != "notepad.exe" || c.State != appctl.StateConnected {
		t.Errorf("%+v", c)
	}
}

func TestAConnectRightAfterAnAppActionIsRefused(t *testing.T) {
	m, b, clk := newManager(t)
	b.Add(notepad(1))
	b.Add(notepad(2))
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil); err != nil {
		t.Fatal(err)
	}
	_, done, err := m.Begin(context.Background(), "s1", "a1")
	if err != nil {
		t.Fatal(err)
	}
	if !m.Settling() {
		t.Error("an action in flight is not settling")
	}
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(2), nil); !errors.Is(err, appctl.ErrSettling) {
		t.Errorf("a connect while an action is in flight: %v", err)
	}
	done()
	clk.add(appctl.ActionSettle - 100*time.Millisecond)
	b.Touch(clk.now())
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(2), nil); !errors.Is(err, appctl.ErrSettling) {
		t.Errorf("a connect within 2 seconds of an action: %v", err)
	}
	clk.add(200 * time.Millisecond)
	b.Touch(clk.now())
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(2), nil); err != nil {
		t.Errorf("a connect after the action settled: %v", err)
	}
}

func TestAWindowTheBackendRefusesIsNotConnected(t *testing.T) {
	m, b, _ := newManager(t)
	w := notepad(1)
	w.Refused = "a console host"
	tg := b.Add(w)
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil); !errors.Is(err, appctl.ErrRefused) || !strings.Contains(err.Error(), "console") {
		t.Fatalf("%v", err)
	}
	if !tg.Closed {
		t.Error("the refused window's target was left attached")
	}
	if _, err := m.Connect(context.Background(), "s1", "forged", nil); !errors.Is(err, appctl.ErrRefused) {
		t.Errorf("a token the backend never signed: %v", err)
	}
	// And a check of the caller's (a deny rule) refuses it by what it is.
	b.Add(notepad(2))
	deny := func(w appctl.Window) error { return fmt.Errorf("%w: denied %s", appctl.ErrRefused, w.Exe) }
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(2), deny); err == nil {
		t.Error("a window the check refuses was connected")
	}
	if got := m.List("s1"); len(got) != 0 {
		t.Errorf("connected: %+v", got)
	}
}

func TestAWindowIsInOneConversationAtATime(t *testing.T) {
	m, b, _ := newManager(t)
	b.Add(notepad(1))
	first, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil)
	if err != nil {
		t.Fatal(err)
	}
	var taken *appctl.TakenError
	if _, err := m.Connect(context.Background(), "s2", appctltest.Token(1), nil); !errors.As(err, &taken) || taken.Session != "s1" || taken.ID != "a1" {
		t.Fatalf("a second conversation took the window: %v", err)
	}
	again, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil)
	if err != nil || again.ID != first.ID {
		t.Errorf("connecting the same window again in its conversation: %+v %v", again, err)
	}
	if n := len(m.List("s1")); n != 1 {
		t.Errorf("%d apps after connecting one window twice", n)
	}
	// Once it is gone from s1, s2 may have it.
	if err := m.Disconnect("s1", "a1"); err != nil {
		t.Fatal(err)
	}
	if c, err := m.Connect(context.Background(), "s2", appctltest.Token(1), nil); err != nil || c.ID != "a1" {
		t.Errorf("%+v %v", c, err)
	}
}

func TestFourAppsToAConversationAndSixteenInAll(t *testing.T) {
	m, b, _ := newManager(t)
	for h := uint64(1); h <= 20; h++ {
		b.Add(notepad(h))
	}
	ctx := context.Background()
	for h := uint64(1); h <= 4; h++ {
		if _, err := m.Connect(ctx, "s1", appctltest.Token(h), nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Connect(ctx, "s1", appctltest.Token(5), nil); !errors.Is(err, appctl.ErrLimit) {
		t.Fatalf("a fifth app in one conversation: %v", err)
	}
	h := uint64(5)
	for s := 2; s <= 4; s++ {
		for i := 0; i < 4; i++ {
			if _, err := m.Connect(ctx, fmt.Sprintf("s%d", s), appctltest.Token(h), nil); err != nil {
				t.Fatal(err)
			}
			h++
		}
	}
	if _, err := m.Connect(ctx, "s5", appctltest.Token(h), nil); !errors.Is(err, appctl.ErrLimit) {
		t.Fatalf("a seventeenth app: %v", err)
	}
	// An ended app counts toward neither.
	m.End("s1", "a1", "the window closed")
	if _, err := m.Connect(ctx, "s1", appctltest.Token(h), nil); err != nil {
		t.Errorf("after one ended: %v", err)
	}
}

// Found by review of the remote desktop panel, and the same shape here:
// two connects at once both passed a limit checked before either kept
// its connection.
func TestConnectsAtOnceDoNotPassTheLimit(t *testing.T) {
	m, b, _ := newManager(t)
	for h := uint64(1); h <= 12; h++ {
		b.Add(notepad(h))
	}
	var wg sync.WaitGroup
	for h := uint64(1); h <= 12; h++ {
		wg.Add(1)
		go func(h uint64) {
			defer wg.Done()
			_, _ = m.Connect(context.Background(), "s1", appctltest.Token(h), nil)
		}(h)
	}
	wg.Wait()
	if n := len(m.List("s1")); n != appctl.MaxPerConversation {
		t.Errorf("%d apps connected to one conversation", n)
	}
}

func TestIdsAreNeverReusedInAConversation(t *testing.T) {
	m, b, _ := newManager(t)
	b.Add(notepad(1))
	b.Add(notepad(2))
	ctx := context.Background()
	if _, err := m.Connect(ctx, "s1", appctltest.Token(1), nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Disconnect("s1", "a1"); err != nil {
		t.Fatal(err)
	}
	c, err := m.Connect(ctx, "s1", appctltest.Token(2), nil)
	if err != nil || c.ID != "a2" {
		t.Errorf("the next app after a1 went is %+v %v", c, err)
	}
	other, err := m.Connect(ctx, "s2", appctltest.Token(1), nil)
	if err != nil || other.ID != "a1" {
		t.Errorf("another conversation counts from its own a1: %+v %v", other, err)
	}
}

func TestPickNeedsAnIdWhenThereAreSeveral(t *testing.T) {
	m, b, _ := newManager(t)
	b.Add(notepad(1))
	b.Add(notepad(2))
	ctx := context.Background()
	if _, err := m.Pick("s1", ""); !errors.Is(err, appctl.ErrNoApp) {
		t.Errorf("with none: %v", err)
	}
	if _, err := m.Connect(ctx, "s1", appctltest.Token(1), nil); err != nil {
		t.Fatal(err)
	}
	if c, err := m.Pick("s1", ""); err != nil || c.ID != "a1" {
		t.Errorf("with one: %+v %v", c, err)
	}
	if _, err := m.Connect(ctx, "s1", appctltest.Token(2), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Pick("s1", ""); err == nil || !strings.Contains(err.Error(), "a1") || !strings.Contains(err.Error(), "a2") {
		t.Errorf("with two: %v", err)
	}
	if _, err := m.Pick("s2", "a1"); !errors.Is(err, appctl.ErrNoApp) {
		t.Errorf("another conversation's app: %v", err)
	}
	// An ended one is not picked for the model.
	m.End("s1", "a1", "the window closed")
	if c, err := m.Pick("s1", ""); err != nil || c.ID != "a2" {
		t.Errorf("with one ended: %+v %v", c, err)
	}
}

func TestAHoldStopsTheActionUnderWayAndAReleaseNeedsThePerson(t *testing.T) {
	m, b, clk := newManager(t)
	b.Add(notepad(1))
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil); err != nil {
		t.Fatal(err)
	}
	actx, done, err := m.Begin(context.Background(), "s1", "a1")
	if err != nil {
		t.Fatal(err)
	}
	if c, err := m.Hold("s1", "a1", true); err != nil || !c.Held || c.State != appctl.StateHeld {
		t.Fatalf("%+v %v", c, err)
	}
	select {
	case <-actx.Done():
	default:
		t.Error("holding the app left its action running")
	}
	done()
	if _, _, err := m.Begin(context.Background(), "s1", "a1"); !errors.Is(err, appctl.ErrBusy) {
		t.Errorf("an action on a held app: %v", err)
	}
	// A release right after the action is refused, and so is one with
	// nobody at the keyboard.
	if _, err := m.Hold("s1", "a1", false); !errors.Is(err, appctl.ErrSettling) {
		t.Errorf("a release while the action settles: %v", err)
	}
	clk.add(appctl.PresenceWindow + time.Second)
	if _, err := m.Hold("s1", "a1", false); !errors.Is(err, appctl.ErrAbsent) {
		t.Errorf("a release with nobody at the computer: %v", err)
	}
	b.Touch(clk.now())
	if c, err := m.Hold("s1", "a1", false); err != nil || c.Held {
		t.Errorf("%+v %v", c, err)
	}
}

func TestOneAppActsAtATime(t *testing.T) {
	m, b, _ := newManager(t)
	b.Add(notepad(1))
	b.Add(notepad(2))
	ctx := context.Background()
	for h := uint64(1); h <= 2; h++ {
		if _, err := m.Connect(ctx, fmt.Sprintf("s%d", h), appctltest.Token(h), nil); err != nil {
			t.Fatal(err)
		}
	}
	_, done, err := m.Begin(ctx, "s1", "a1")
	if err != nil {
		t.Fatal(err)
	}
	wait, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, _, err := m.Begin(wait, "s2", "a1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a second app acted while the first did: %v", err)
	}
	got := make(chan error, 1)
	go func() {
		_, done2, err := m.Begin(ctx, "s2", "a1")
		if err == nil {
			done2()
		}
		got <- err
	}()
	done()
	done() // twice is once
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the second app never got the lock")
	}
}

func TestEndKeepsTheRowAndLetsTheWindowGo(t *testing.T) {
	m, b, _ := newManager(t)
	tg := b.Add(notepad(1))
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil); err != nil {
		t.Fatal(err)
	}
	tg.Set(func(t *appctltest.Target) { t.Err = fmt.Errorf("%w: the window closed", appctl.ErrGone) })
	m.Refresh(context.Background(), "s1")
	got := m.List("s1")
	if len(got) != 1 || got[0].State != appctl.StateEnded || !strings.Contains(got[0].Ended, "the window closed") {
		t.Fatalf("%+v", got)
	}
	if !tg.Closed {
		t.Error("an ended app's window was not let go")
	}
	if _, _, err := m.Begin(context.Background(), "s1", "a1"); !errors.Is(err, appctl.ErrGone) {
		t.Errorf("an action on an ended app: %v", err)
	}
	if err := m.Disconnect("s1", "a1"); err != nil || len(m.List("s1")) != 0 {
		t.Errorf("an ended app could not be disconnected: %v", err)
	}
}

func TestRefreshKeepsANewTitlePrintable(t *testing.T) {
	m, b, _ := newManager(t)
	tg := b.Add(notepad(1))
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil); err != nil {
		t.Fatal(err)
	}
	tg.Set(func(t *appctltest.Target) { t.W.Title = "new\u202etitle\n" + strings.Repeat("x", 300) })
	m.Refresh(context.Background(), "s1")
	got := m.List("s1")[0].Title
	if strings.ContainsAny(got, "\u202e\n") || len([]rune(got)) != appctl.TitleMax {
		t.Errorf("%q", got)
	}
}

func TestALockedDesktopShowsEveryAppLocked(t *testing.T) {
	m, b, _ := newManager(t)
	b.Add(notepad(1))
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil); err != nil {
		t.Fatal(err)
	}
	b.SetAvailable(false, "the computer is locked")
	if got := m.List("s1"); got[0].State != appctl.StateLocked {
		t.Errorf("%+v", got)
	}
	if ok, why := m.Available(); ok || why != "the computer is locked" {
		t.Errorf("%v %q", ok, why)
	}
}

func TestAppsNeedALoopbackListener(t *testing.T) {
	m, _, _ := newManager(t)
	m.SetListen("0.0.0.0", false)
	if ok, why := m.Available(); ok || !strings.Contains(why, "loopback") {
		t.Errorf("%v %q", ok, why)
	}
}

func TestCloseSessionAndCloseAll(t *testing.T) {
	m, b, _ := newManager(t)
	var targets []*appctltest.Target
	for h := uint64(1); h <= 3; h++ {
		targets = append(targets, b.Add(notepad(h)))
	}
	ctx := context.Background()
	for i, s := range []string{"s1", "s1", "s2"} {
		if _, err := m.Connect(ctx, s, appctltest.Token(uint64(i+1)), nil); err != nil {
			t.Fatal(err)
		}
	}
	m.SetViewing("s1")
	m.FirstAction("s1", "a1")
	m.CloseSession("s1")
	if len(m.List("s1")) != 0 || len(m.List("s2")) != 1 || !targets[0].Closed || !targets[1].Closed || targets[2].Closed {
		t.Fatalf("close s1: %+v %+v", m.List("s1"), m.List("s2"))
	}
	if m.Viewing("s1") {
		t.Error("a closed conversation is still viewed")
	}
	if _, ok := m.Want("s1"); ok {
		t.Error("a closed conversation still wants an app shown")
	}
	m.CloseAll()
	if len(m.All()) != 0 || !targets[2].Closed {
		t.Errorf("close all: %+v", m.All())
	}
}

func TestViewingIsFreshForSixSeconds(t *testing.T) {
	m, _, clk := newManager(t)
	if m.Viewing("s1") {
		t.Fatal("viewed before any poll")
	}
	m.SetViewing("s1")
	clk.add(appctl.ViewingFresh - time.Second)
	if !m.Viewing("s1") {
		t.Error("not viewed five seconds after a poll")
	}
	clk.add(2 * time.Second)
	if m.Viewing("s1") {
		t.Error("viewed seven seconds after the last poll")
	}
}

func TestWatchingIsFreshForSixSeconds(t *testing.T) {
	m, _, clk := newManager(t)
	if m.Watching() {
		t.Fatal("watching before any poll")
	}
	m.SetWatching()
	clk.add(appctl.ViewingFresh - time.Second)
	if !m.Watching() {
		t.Error("not watching five seconds after a poll")
	}
	clk.add(2 * time.Second)
	if m.Watching() {
		t.Error("watching seven seconds after the last poll")
	}
	// Watching is not viewing any conversation.
	m.SetWatching()
	if m.Viewing("s1") {
		t.Error("a strip's poll showed a conversation")
	}
}

func TestAnAwayMarkLastsUntilTheConversationIsShown(t *testing.T) {
	m, b, clk := newManager(t)
	b.Add(notepad(1))
	b.Add(notepad(2))
	ctx := context.Background()
	for _, s := range []string{"s1", "s2"} {
		if _, err := m.Connect(ctx, s, appctltest.Token(map[string]uint64{"s1": 1, "s2": 2}[s]), nil); err != nil {
			t.Fatal(err)
		}
		b.Touch(clk.now())
	}
	if got := m.Aways(); len(got) != 0 {
		t.Fatalf("marks before any: %+v", got)
	}
	m.NoteAway("s1", "a1")
	at := clk.now()
	clk.add(time.Second)
	// A list keeps the app the model last worked in.
	m.NoteAway("s1", "")
	got := m.Aways()
	if len(got) != 1 || got[0].Session != "s1" || got[0].App != "a1" || !got[0].At.Equal(at.Add(time.Second)) {
		t.Fatalf("after a call and a list: %+v", got)
	}
	m.NoteAway("s2", "")
	if got := m.Aways(); len(got) != 2 {
		t.Fatalf("two conversations: %+v", got)
	}
	// Shown again: the mark goes.
	m.SetViewing("s1")
	if got := m.Aways(); len(got) != 1 || got[0].Session != "s2" {
		t.Errorf("after s1 is shown: %+v", got)
	}
	// Its apps closed: so does the mark.
	m.CloseSession("s2")
	if got := m.Aways(); len(got) != 0 {
		t.Errorf("after s2's apps close: %+v", got)
	}
	m.NoteAway("s1", "a1")
	m.CloseAll()
	if got := m.Aways(); len(got) != 0 {
		t.Errorf("after every app closes: %+v", got)
	}
}

func TestTheFirstActionOnAnAppAsksForItToBeShown(t *testing.T) {
	m, b, _ := newManager(t)
	b.Add(notepad(1))
	b.Add(notepad(2))
	ctx := context.Background()
	for h := uint64(1); h <= 2; h++ {
		if _, err := m.Connect(ctx, "s1", appctltest.Token(h), nil); err != nil {
			t.Fatal(err)
		}
	}
	m.FirstAction("s1", "a1")
	w1, ok := m.Want("s1")
	if !ok || w1.ID != "a1" {
		t.Fatalf("%+v %v", w1, ok)
	}
	m.FirstAction("s1", "a1")
	if w, _ := m.Want("s1"); w != w1 {
		t.Errorf("a second action asked again: %+v", w)
	}
	m.FirstAction("s1", "a2")
	if w, _ := m.Want("s1"); w.ID != "a2" || w.Seq <= w1.Seq {
		t.Errorf("%+v", w)
	}
}

func TestWorkingIsInputWhileTheWindowWasInFront(t *testing.T) {
	m, b, clk := newManager(t)
	if m.Working(1) {
		t.Fatal("working with no input in the window")
	}
	b.TouchIn(1, clk.now())
	if !m.Working(1) || m.Working(2) {
		t.Error("input in window 1 did not count for it alone")
	}
	clk.add(appctl.PersonQuiet + time.Second)
	if m.Working(1) {
		t.Error("still working eleven seconds after the last input")
	}
	if d := m.SinceInput(); d != appctl.PersonQuiet+time.Second {
		t.Errorf("since input %s", d)
	}
}

// A read or a wait is registered so taking the app back stops it, as it
// stops an action; it holds no input lock and is not an action the
// daemon's guard waits out.
func TestAReadEndsWhenThePersonTakesTheAppBack(t *testing.T) {
	for _, c := range []struct {
		name string
		stop func(m *appctl.Manager)
	}{
		{"hold", func(m *appctl.Manager) { m.Hold("s1", "a1", true) }},
		{"disconnect", func(m *appctl.Manager) { m.Disconnect("s1", "a1") }},
		{"end", func(m *appctl.Manager) { m.End("s1", "a1", "the window closed") }},
		{"close the conversation", func(m *appctl.Manager) { m.CloseSession("s1") }},
		{"close all", func(m *appctl.Manager) { m.CloseAll() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, b, _ := newManager(t)
			b.Add(notepad(1))
			b.Add(notepad(2))
			ctx := context.Background()
			if _, err := m.Connect(ctx, "s1", appctltest.Token(1), nil); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Connect(ctx, "s2", appctltest.Token(2), nil); err != nil {
				t.Fatal(err)
			}
			rctx, done, err := m.BeginRead(ctx, "s1", "a1")
			if err != nil {
				t.Fatal(err)
			}
			defer done()
			if m.Settling() {
				t.Error("a read is an action for the guard")
			}
			wait, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			if _, done2, err := m.Begin(wait, "s2", "a1"); err != nil {
				t.Errorf("a read holds the input lock: %v", err)
			} else {
				done2()
			}
			// Another read of the same app goes on beside it.
			_, done3, err := m.BeginRead(ctx, "s1", "a1")
			if err != nil {
				t.Fatal(err)
			}
			done3()
			select {
			case <-rctx.Done():
				t.Fatal("the read ended before anything stopped it")
			default:
			}
			c.stop(m)
			select {
			case <-rctx.Done():
			case <-time.After(5 * time.Second):
				t.Fatal("the read went on")
			}
		})
	}
	m, b, _ := newManager(t)
	b.Add(notepad(1))
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil); err != nil {
		t.Fatal(err)
	}
	m.Hold("s1", "a1", true)
	if _, _, err := m.BeginRead(context.Background(), "s1", "a1"); !errors.Is(err, appctl.ErrBusy) {
		t.Errorf("a read of a held app: %v", err)
	}
	if _, _, err := m.BeginRead(context.Background(), "s1", "a9"); !errors.Is(err, appctl.ErrNoApp) {
		t.Errorf("a read of no app: %v", err)
	}
}

func TestRefreshLeavesAHeldAppsTitleAsItWas(t *testing.T) {
	m, b, _ := newManager(t)
	tg := b.Add(notepad(1))
	if _, err := m.Connect(context.Background(), "s1", appctltest.Token(1), nil); err != nil {
		t.Fatal(err)
	}
	m.Hold("s1", "a1", true)
	tg.Set(func(t *appctltest.Target) { t.W.Title = "Secret - Notepad" })
	m.Refresh(context.Background(), "s1")
	if got := m.List("s1")[0].Title; got != "Note 1 - Notepad" {
		t.Errorf("a held app's title moved to %q", got)
	}
	// A held window that closes still ends.
	tg.Set(func(t *appctltest.Target) { t.Err = fmt.Errorf("%w: the window closed", appctl.ErrGone) })
	m.Refresh(context.Background(), "s1")
	if got := m.List("s1")[0]; got.State != appctl.StateEnded {
		t.Errorf("%+v", got)
	}
}

// macLike is the fake backend with what the macOS backend adds: its own
// key rules, and a permission the system can be asked for.
type macLike struct {
	*appctltest.Backend
	missing bool
	asked   int
}

func (*macLike) KeyRefusal(k appctl.KeyCombo, browser bool) string {
	return appctl.KeyRefusalMac(k, browser)
}

func (b *macLike) CanRequestAccess() bool { return b.missing }

func (b *macLike) RequestAccess() {
	if b.missing {
		b.asked++
	}
}

func TestTheManagerUsesTheBackendsOwnRules(t *testing.T) {
	plain := appctl.NewManager(appctltest.New())
	mac := &macLike{Backend: appctltest.New(), missing: true}
	m := appctl.NewManager(mac)
	cmdS, _ := appctl.ParseKeys("cmd+s")
	cmdTab, _ := appctl.ParseKeys("cmd+tab")
	if plain.KeyRefusal(cmdS, false) == "" || m.KeyRefusal(cmdS, false) != "" {
		t.Error("cmd+s: Windows refuses the Windows key, macOS lets the app have Command")
	}
	if m.KeyRefusal(cmdTab, false) == "" {
		t.Error("cmd+tab is let through on macOS")
	}
	if plain.CanRequestAccess() {
		t.Error("a backend with nothing to ask says it can ask")
	}
	plain.RequestAccess()
	m.SetListen("0.0.0.0", false)
	if m.CanRequestAccess() {
		t.Error("a permission is offered while apps cannot work for the address")
	}
	m.RequestAccess()
	if mac.asked != 0 {
		t.Error("the permission was asked for while apps cannot work for the address")
	}
	m.SetListen("127.0.0.1", true)
	if !m.CanRequestAccess() {
		t.Error("the permission to ask for is not reported")
	}
	m.RequestAccess()
	mac.missing = false
	m.RequestAccess()
	if mac.asked != 1 || m.CanRequestAccess() {
		t.Errorf("asked %d times", mac.asked)
	}
}
