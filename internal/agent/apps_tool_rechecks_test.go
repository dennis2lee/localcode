package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/appctl"
	"localcode/internal/appctl/appctltest"
	"localcode/internal/config"
	"localcode/internal/tools"
)

// What can change between an answer and the input it allowed, what an
// answer for a window covers, and what stops a read. Each of these was
// found by review of the first integrated build.

// The page is asked again once the action holds the input lock, right
// before the input: waiting for the person's quiet and for another app's
// action can take seconds, and a page that moved meanwhile is not acted
// in.
func TestAPageThatMovesWhileTheActionWaitsIsNotActedIn(t *testing.T) {
	w := newAppsWorld(t)
	win := appsWin(9, "msedge.exe", "Example - Edge")
	win.Browser = true
	tg := w.connect(t, win)
	w.loop.Config.AddPermissionRuleRuntime(BrowserToolName, config.PermissionRule{Match: "*bank.example*", Decision: config.DecisionDeny})
	// Allowed before the question and after it; denied by the time the
	// input would go.
	tg.Set(func(t *appctltest.Target) {
		t.URLs = []string{"https://example.com/", "https://example.com/"}
		t.Address = "https://bank.example/transfer"
	})
	res := w.call(t, map[string]any{"action": "click", "x": 5, "y": 5})
	if !res.Refused || !strings.Contains(res.Content, "bank.example") {
		t.Errorf("%+v", res)
	}
	if got := tg.Did("pointer"); len(got) != 0 {
		t.Errorf("the click went to a page a deny rule names: %v", got)
	}
}

// And so is everything the answer was checked against: here a deny rule
// added after the check that follows the answer.
func TestARuleAddedWhileTheActionWaitsIsHonoured(t *testing.T) {
	w := newAppsWorld(t)
	tg := w.connect(t, notepadWin(1))
	var once sync.Once
	tg.Set(func(t *appctltest.Target) {
		t.OnCall = func(call string) {
			if call == "info" {
				// The check after the answer reads the window: the rule
				// arrives after that check asked about rules.
				once.Do(func() {
					w.loop.Config.AddPermissionRuleRuntime(config.AppsInputToolName, config.PermissionRule{Match: "notepad.exe *", Decision: config.DecisionDeny})
				})
			}
		}
	})
	res := w.call(t, map[string]any{"action": "click", "x": 1, "y": 1})
	if !res.Refused || !strings.Contains(res.Content, "denies") {
		t.Errorf("%+v", res)
	}
	if got := tg.Did("pointer"); len(got) != 0 {
		t.Errorf("sent after a deny rule: %v", got)
	}
	// Refused under the input lock: the lock is let go.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, done, err := w.m.Begin(ctx, "s1", "a1")
	if err != nil {
		t.Fatalf("the input lock was kept after the refusal: %v", err)
	}
	done()
}

// A deny rule for the tool itself, added while the question is open,
// refuses as one for apps_input does.
func TestADenyRuleForTheAppsToolAddedDuringTheQuestionRefuses(t *testing.T) {
	w := newAppsWorld(t)
	tg := w.connect(t, notepadWin(1))
	w.setDuring(func() {
		w.loop.Config.AddPermissionRuleRuntime(AppsToolName, config.PermissionRule{Match: "*", Decision: config.DecisionDeny})
	})
	res := w.call(t, map[string]any{"action": "click", "x": 1, "y": 1})
	if !res.Refused || !strings.Contains(res.Content, fmt.Sprintf("%q", AppsToolName)) {
		t.Errorf("%+v", res)
	}
	if got := tg.Did("pointer"); len(got) != 0 {
		t.Errorf("sent after the tool was denied: %v", got)
	}
}

// An answer for a window is for that connection: a window disconnected
// and connected again is asked about again, and no answer for a window
// is written to config.json.
func TestAWindowAnswerIsForThatConnectionAndOffersNoAlways(t *testing.T) {
	w := newAppsWorld(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfgPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.broker.ConfigPath = cfgPath
	w.connect(t, notepadWin(1))
	// A client that sends "always" anyway gets an answer for the session.
	w.setAnswer(true, ScopeAlways)
	if res := w.call(t, map[string]any{"action": "click", "app": "a1", "x": 1, "y": 1}); res.IsError {
		t.Fatal(res.Content)
	}
	q := w.questions()
	if len(q) != 1 || q[0]["rule"] != "notepad.exe window a1" || q[0]["can_always"] != false {
		t.Fatalf("asked %v", q)
	}
	if data, _ := os.ReadFile(cfgPath); strings.Contains(string(data), "window") {
		t.Errorf("an answer for a window was written to config.json: %s", data)
	}
	w.forget()
	if res := w.call(t, map[string]any{"action": "click", "app": "a1", "x": 1, "y": 1}); res.IsError {
		t.Fatal(res.Content)
	}
	if q := w.questions(); len(q) != 0 {
		t.Errorf("the answer did not cover its window for the session: %v", q)
	}
	// The same window, disconnected and connected again, is a2.
	if err := w.m.Disconnect("s1", "a1"); err != nil {
		t.Fatal(err)
	}
	w.connect(t, notepadWin(1))
	w.setAnswer(false, ScopeOnce)
	if res := w.call(t, map[string]any{"action": "click", "app": "a2", "x": 1, "y": 1}); !res.Refused {
		t.Errorf("a reconnected window went ahead on the old connection's answer: %+v", res)
	}
	if q := w.questions(); len(q) != 1 || q[0]["rule"] != "notepad.exe window a2" {
		t.Errorf("asked %v", q)
	}
}

// A connection ends with the daemon, and so does an answer for it: a
// daemon started again does not rebuild it from the log, where the next
// a1 would find it.
func TestAWindowAnswerEndsWithTheDaemon(t *testing.T) {
	w := newAppsWorld(t)
	w.connect(t, notepadWin(1))
	w.setAnswer(true, ScopeSession)
	if res := w.call(t, map[string]any{"action": "click", "x": 1, "y": 1}); res.IsError {
		t.Fatal(res.Content)
	}
	w.restartBroker()
	w.forget()
	if res := w.call(t, map[string]any{"action": "click", "x": 1, "y": 1}); res.IsError {
		t.Fatal(res.Content)
	}
	if q := w.questions(); len(q) != 1 {
		t.Errorf("an answer for a window outlived the daemon: %d questions", len(q))
	}
}

// A read under way stops when the person holds the app, disconnects it,
// turns apps off, or archives or deletes the conversation. It neither
// waits for nor holds the input lock, and is not an action the daemon's
// guard waits out.
func TestAReadUnderWayStopsWhenThePersonTakesTheAppBack(t *testing.T) {
	for _, c := range []struct {
		name string
		stop func(w *appsWorld)
	}{
		{"hold", func(w *appsWorld) { w.m.Hold("s1", "a1", true) }},
		{"disconnect", func(w *appsWorld) { w.m.Disconnect("s1", "a1") }},
		{"apps off", func(w *appsWorld) { w.m.CloseAll() }},
		{"the conversation archived or deleted", func(w *appsWorld) { w.m.CloseSession("s1") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newAppsWorld(t)
			tg := w.connect(t, notepadWin(1))
			w.connectTo(t, "s2", notepadWin(2))
			if _, err := w.loop.Store.CreateSession("s2", "", "general-purpose", true); err != nil {
				t.Fatal(err)
			}
			inside := make(chan struct{})
			tg.Set(func(t *appctltest.Target) {
				t.DuringRead = func(ctx context.Context) {
					close(inside)
					select {
					case <-ctx.Done():
					case <-time.After(10 * time.Second):
					}
				}
			})
			got := make(chan tools.Result, 1)
			go func() { got <- w.call(t, map[string]any{"action": "wait", "seconds": 10}) }()
			<-inside
			if w.m.Settling() {
				t.Error("a read counts as an action for the daemon's guard")
			}
			// Another app may act while this one is read.
			lock, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if _, done, err := w.m.Begin(lock, "s2", "a1"); err != nil {
				t.Errorf("a read held the input lock: %v", err)
			} else {
				done()
			}
			start := time.Now()
			c.stop(w)
			select {
			case res := <-got:
				if !res.IsError || !strings.Contains(res.Content, "a1") {
					t.Errorf("%+v", res)
				}
				if d := time.Since(start); d > 2*time.Second {
					t.Errorf("the read stopped %s after the person took the app back", d)
				}
			case <-time.After(15 * time.Second):
				t.Fatal("the read never ended")
			}
		})
	}
}

// While an app is held its title is the one it had: the model is not
// told what the person opened in it.
func TestAHeldAppsTitleIsNotShownToTheModel(t *testing.T) {
	w := newAppsWorld(t)
	tg := w.connect(t, notepadWin(1))
	if _, err := w.m.Hold("s1", "a1", true); err != nil {
		t.Fatal(err)
	}
	tg.Set(func(t *appctltest.Target) { t.W.Title = "Secret Salary 2026.txt - Notepad" })
	w.m.Refresh(context.Background(), "s1")
	res := w.call(t, map[string]any{"action": "list"})
	if strings.Contains(res.Content, "Secret") || strings.Contains(res.Content, "Note 1") {
		t.Errorf("list names a held app's window: %s", res.Content)
	}
	if !strings.Contains(res.Content, "held by the user") {
		t.Errorf("%s", res.Content)
	}
	if got := w.m.List("s1"); got[0].Title != "Note 1 - Notepad" {
		t.Errorf("a held app's title moved: %q", got[0].Title)
	}
}

// What the backend refuses with reaches the model as the backend said
// it, after the app's own id and image: the tool names no other program.
func TestABackendRefusalReachesTheModelUnchanged(t *testing.T) {
	w := newAppsWorld(t)
	tg := w.connect(t, notepadWin(1))
	refusal := fmt.Errorf("%w: another program came forward", appctl.ErrBusy)
	tg.Set(func(t *appctltest.Target) { t.ActErr = refusal })
	res := w.call(t, map[string]any{"action": "click", "x": 1, "y": 1})
	if want := "a1 (notepad.exe): " + refusal.Error(); !res.Refused || res.Content != want {
		t.Errorf("got %q, want %q", res.Content, want)
	}
}
