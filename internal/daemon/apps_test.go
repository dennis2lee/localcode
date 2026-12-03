package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/agent"
	"localcode/internal/appctl"
	"localcode/internal/appctl/appctltest"
	"localcode/internal/config"
)

// The routes of apps on this computer. The windows are a fake desktop
// (appctltest), so these run on every platform; the Windows backend has
// its own tests in internal/appctl.

type appsTestClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *appsTestClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *appsTestClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type appsHarness struct {
	d    *Daemon
	srv  *httptest.Server
	back *appctltest.Backend
	m    *appctl.Manager
	clk  *appsTestClock
}

func appsDaemon(t *testing.T) *appsHarness {
	t.Helper()
	d := newTestDaemon(t, "http://127.0.0.1:1")
	back := appctltest.New()
	m := appctl.NewManager(back)
	clk := &appsTestClock{t: time.Now()}
	m.SetClock(clk.now)
	d.Apps = m
	d.Loop.Apps = m
	d.Loop.AppsSnapshots = t.TempDir()
	d.SetAppsListen("127.0.0.1", true)
	d.Loop.Config.SetAppsRuntime(true)
	srv := httptest.NewServer(d.Handler())
	t.Cleanup(srv.Close)
	for _, id := range []string{"s1", "s2"} {
		if _, err := d.Loop.Store.CreateSessionIn(id, "", "general-purpose", t.TempDir(), true); err != nil {
			t.Fatal(err)
		}
	}
	return &appsHarness{d: d, srv: srv, back: back, m: m, clk: clk}
}

// present is the person's click just now.
func (h *appsHarness) present() { h.back.Touch(h.clk.now()) }

func (h *appsHarness) url(session, rest string) string {
	return h.srv.URL + "/api/sessions/" + session + "/apps" + rest
}

func appsNotepad(handle uint64) appctl.Window {
	return appctl.Window{Handle: handle, PID: uint32(1000 + handle), Exe: "notepad.exe", Path: `C:\Windows\notepad.exe`, Title: fmt.Sprintf("Note %d - Notepad", handle)}
}

func decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return v
}

func (h *appsHarness) connect(t *testing.T, session string, handle uint64) *http.Response {
	t.Helper()
	h.present()
	return sshRequest(t, "POST", h.url(session, "/connect"), map[string]any{"token": appctltest.Token(handle)}, nil)
}

type appsPoll struct {
	Enabled   bool          `json:"enabled"`
	Available bool          `json:"available"`
	Reason    string        `json:"reason"`
	Apps      []appctl.Conn `json:"apps"`
	Held      []string      `json:"held"`
	Want      *appctl.Want  `json:"want"`
}

func (h *appsHarness) poll(t *testing.T, session string) appsPoll {
	t.Helper()
	resp := sshRequest(t, "GET", h.url(session, ""), nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("poll: %d", resp.StatusCode)
	}
	return decode[appsPoll](t, resp)
}

func TestThePickerListsWindowsAndSaysWhichAreRefused(t *testing.T) {
	h := appsDaemon(t)
	h.back.Add(appsNotepad(1))
	h.back.Add(appsNotepad(2))
	term := appctl.Window{Handle: 3, PID: 3, Exe: "WindowsTerminal.exe", Title: "pwsh\u202e", Refused: "a terminal"}
	h.back.Add(term)
	calc := appsNotepad(4)
	calc.Exe = "calc.exe"
	h.back.Add(calc)
	h.d.Loop.Config.AddPermissionRuleRuntime(config.AppsInputToolName, config.PermissionRule{Match: "calc.exe connect", Decision: "deny"})
	if resp := h.connect(t, "s1", 1); resp.StatusCode != http.StatusOK {
		t.Fatalf("connect: %d", resp.StatusCode)
	}
	resp := sshRequest(t, "GET", h.srv.URL+"/api/apps/windows?session=s1", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d", resp.StatusCode)
	}
	wins := decode[[]appctl.Window](t, resp)
	if len(wins) != 4 {
		t.Fatalf("%+v", wins)
	}
	byHandle := map[uint64]appctl.Window{}
	for _, w := range wins {
		byHandle[w.Handle] = w
	}
	if w := byHandle[1]; w.Refused != "connected to this conversation as a1" || w.Token == "" {
		t.Errorf("a window this conversation has: %+v", w)
	}
	if w := byHandle[2]; w.Refused != "" {
		t.Errorf("a window nobody has: %+v", w)
	}
	if w := byHandle[3]; w.Refused != "a terminal" || strings.Contains(w.Title, "\u202e") {
		t.Errorf("a refused window: %+v", w)
	}
	if w := byHandle[4]; !strings.Contains(w.Refused, "calc.exe connect") {
		t.Errorf("a window a deny rule covers: %+v", w)
	}
	resp = sshRequest(t, "GET", h.srv.URL+"/api/apps/windows?session=s2", nil, nil)
	for _, w := range decode[[]appctl.Window](t, resp) {
		if w.Handle == 1 && !strings.Contains(w.Refused, "connected to the conversation") {
			t.Errorf("another conversation's window: %+v", w)
		}
	}
	// Off: nothing is listed.
	h.d.Loop.Config.SetAppsRuntime(false)
	if resp := sshRequest(t, "GET", h.srv.URL+"/api/apps/windows", nil, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("with apps off: %d", resp.StatusCode)
	}
	h.d.Loop.Config.SetAppsRuntime(true)
	h.back.SetAvailable(false, "the computer is locked")
	if resp := sshRequest(t, "GET", h.srv.URL+"/api/apps/windows", nil, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("with the desktop locked: %d", resp.StatusCode)
	}
}

func TestAConnectIsThePersonsAlone(t *testing.T) {
	h := appsDaemon(t)
	h.back.Add(appsNotepad(1))
	h.back.Add(appsNotepad(2))
	calc := appsNotepad(3)
	calc.Exe = "calc.exe"
	h.back.Add(calc)
	connectURL := h.url("s1", "/connect")
	body := map[string]any{"token": appctltest.Token(1)}

	// Nobody at the keyboard: a script the model runs.
	h.clk.add(appctl.PresenceWindow + time.Second)
	if resp := sshRequest(t, "POST", connectURL, body, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("with nobody at the computer: %d", resp.StatusCode)
	}
	resp := h.connect(t, "s1", 1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("connect: %d", resp.StatusCode)
	}
	if c := decode[appctl.Conn](t, resp); c.ID != "a1" || c.Exe != "notepad.exe" || c.State != appctl.StateConnected {
		t.Errorf("%+v", c)
	}
	// One window, one conversation; the refusal names the other.
	resp = h.connect(t, "s2", 1)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("a window another conversation has: %d", resp.StatusCode)
	}
	if e := decode[map[string]string](t, resp); !strings.Contains(e["error"], "a1") {
		t.Errorf("%v", e)
	}
	for _, c := range []struct {
		name string
		body map[string]any
		want int
	}{
		{"a forged token", map[string]any{"token": "tok-999"}, http.StatusBadRequest},
		{"no token", map[string]any{}, http.StatusBadRequest},
	} {
		h.present()
		if resp := sshRequest(t, "POST", connectURL, c.body, nil); resp.StatusCode != c.want {
			t.Errorf("%s: %d", c.name, resp.StatusCode)
		}
	}
	h.d.Loop.Config.AddPermissionRuleRuntime(config.AppsInputToolName, config.PermissionRule{Match: "calc.exe *", Decision: "deny"})
	if resp := h.connect(t, "s1", 3); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("a window a deny rule covers: %d", resp.StatusCode)
	}
	// Not JSON: a form another site could post.
	req, _ := http.NewRequest("POST", connectURL, strings.NewReader("token=tok-2"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("a form: %v %v", resp, err)
	}
	h.d.Loop.Config.SetAppsRuntime(false)
	if resp := h.connect(t, "s1", 2); resp.StatusCode != http.StatusConflict {
		t.Errorf("with apps off: %d", resp.StatusCode)
	}
	h.d.Loop.Config.SetAppsRuntime(true)
	if _, err := h.d.Loop.Store.Archive("s2"); err != nil {
		t.Fatal(err)
	}
	if resp := h.connect(t, "s2", 2); resp.StatusCode != http.StatusForbidden {
		t.Errorf("an archived conversation: %d", resp.StatusCode)
	}
	if resp := h.connect(t, "nope", 2); resp.StatusCode != http.StatusNotFound {
		t.Errorf("no such conversation: %d", resp.StatusCode)
	}
	if got := h.m.All(); len(got) != 1 {
		t.Errorf("connected %+v", got)
	}
}

func TestThePollMarksTheConversationViewedAndSaysWhatItHas(t *testing.T) {
	h := appsDaemon(t)
	tg := h.back.Add(appsNotepad(1))
	if h.m.Viewing("s1") {
		t.Fatal("viewed before any poll")
	}
	p := h.poll(t, "s1")
	if !p.Enabled || !p.Available || len(p.Apps) != 0 || p.Want != nil {
		t.Errorf("%+v", p)
	}
	if !h.m.Viewing("s1") || h.m.Viewing("s2") {
		t.Error("the poll did not say which conversation is shown")
	}
	h.connect(t, "s1", 1)
	h.m.FirstAction("s1", "a1")
	if _, err := h.m.Hold("s1", "a1", true); err != nil {
		t.Fatal(err)
	}
	p = h.poll(t, "s1")
	if len(p.Apps) != 1 || p.Apps[0].ID != "a1" || p.Apps[0].State != appctl.StateHeld || len(p.Held) != 1 || p.Want == nil || p.Want.ID != "a1" {
		t.Errorf("%+v", p)
	}
	if other := h.poll(t, "s2"); len(other.Apps) != 0 {
		t.Errorf("another conversation sees %+v", other.Apps)
	}
	// A locked desktop: the apps stay, shown locked, and why.
	h.back.SetAvailable(false, "the computer is locked")
	h.m.Hold("s1", "a1", true)
	p = h.poll(t, "s1")
	if p.Available || p.Reason != "the computer is locked" {
		t.Errorf("%+v", p)
	}
	h.back.SetAvailable(true, "")
	h.present()
	if _, err := h.m.Hold("s1", "a1", false); err != nil {
		t.Fatal(err)
	}
	h.back.SetAvailable(false, "the computer is locked")
	if p := h.poll(t, "s1"); p.Apps[0].State != appctl.StateLocked || p.Apps[0].Reason != "the computer is locked" {
		t.Errorf("%+v", p.Apps)
	}
	h.back.SetAvailable(true, "")
	// The poll notices a window that went.
	tg.Set(func(t *appctltest.Target) { t.Err = fmt.Errorf("%w: the window closed", appctl.ErrGone) })
	if p := h.poll(t, "s1"); p.Apps[0].State != appctl.StateEnded || !strings.Contains(p.Apps[0].Ended, "the window closed") {
		t.Errorf("%+v", p.Apps)
	}
	// Off, a poll does not say the conversation is shown.
	h.d.Loop.Config.SetAppsRuntime(false)
	h.clk.add(appctl.ViewingFresh + time.Second)
	h.poll(t, "s1")
	if h.m.Viewing("s1") {
		t.Error("viewed with apps off")
	}
	if resp := sshRequest(t, "GET", h.url("nope", ""), nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("no such conversation: %d", resp.StatusCode)
	}
}

func TestHoldReleaseAndDisconnect(t *testing.T) {
	h := appsDaemon(t)
	tg := h.back.Add(appsNotepad(1))
	h.connect(t, "s1", 1)
	if resp := sshRequest(t, "POST", h.url("s1", "/a1/hold"), map[string]any{"held": true}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("hold: %d", resp.StatusCode)
	}
	if c, _, _ := h.m.Get("s1", "a1"); !c.Held {
		t.Error("not held")
	}
	h.clk.add(appctl.PresenceWindow + time.Second)
	if resp := sshRequest(t, "POST", h.url("s1", "/a1/hold"), map[string]any{"held": false}, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("a release with nobody at the computer: %d", resp.StatusCode)
	}
	h.present()
	resp := sshRequest(t, "POST", h.url("s1", "/a1/hold"), map[string]any{"held": false}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("release: %d", resp.StatusCode)
	}
	if got := decode[map[string]any](t, resp); got["app"] != "a1" || got["held"] != false {
		t.Errorf("%v", got)
	}
	if resp := sshRequest(t, "POST", h.url("s2", "/a1/hold"), map[string]any{"held": true}, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("another conversation held it: %d", resp.StatusCode)
	}
	if resp := sshRequest(t, "DELETE", h.url("s2", "/a1"), map[string]any{}, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("another conversation disconnected it: %d", resp.StatusCode)
	}
	if resp := sshRequest(t, "DELETE", h.url("s1", "/a1"), map[string]any{}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("disconnect: %d", resp.StatusCode)
	}
	if !tg.Closed || len(h.m.All()) != 0 {
		t.Error("the window was not let go")
	}
	if resp := sshRequest(t, "DELETE", h.url("s1", "/a1"), map[string]any{}, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("twice: %d", resp.StatusCode)
	}
}

func TestTheSwitchIsInTheSettingsAndOffDisconnectsEverything(t *testing.T) {
	h := appsDaemon(t)
	h.back.Add(appsNotepad(1))
	h.back.Add(appsNotepad(2))
	h.connect(t, "s1", 1)
	h.connect(t, "s2", 2)
	settings := decode[map[string]any](t, sshRequest(t, "GET", h.srv.URL+"/api/settings", nil, nil))
	if settings["apps"] != true || settings["apps_available"] != true || settings["apps_reason"] != "" {
		t.Errorf("settings say apps=%v available=%v reason=%v", settings["apps"], settings["apps_available"], settings["apps_reason"])
	}
	// On is refused while an app action settles; off never is.
	_, done, err := h.m.Begin(context.Background(), "s1", "a1")
	if err != nil {
		t.Fatal(err)
	}
	if resp := sshRequest(t, "POST", h.srv.URL+"/api/settings/apps", map[string]any{"enabled": true}, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("on while an action is in flight: %d", resp.StatusCode)
	}
	resp := sshRequest(t, "POST", h.srv.URL+"/api/settings/apps", map[string]any{"enabled": false}, nil)
	done()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("off while an action is in flight: %d", resp.StatusCode)
	}
	if got := decode[map[string]any](t, resp); got["apps"] != false || got["applied"] != true {
		t.Errorf("%v", got)
	}
	if h.d.Loop.Config.AppsLive() || len(h.m.All()) != 0 {
		t.Errorf("off left live=%v apps=%+v", h.d.Loop.Config.AppsLive(), h.m.All())
	}
	h.d.Apps = nil
	settings = decode[map[string]any](t, sshRequest(t, "GET", h.srv.URL+"/api/settings", nil, nil))
	if settings["apps_available"] != false || settings["apps_reason"] == "" {
		t.Errorf("no manager: available=%v reason=%v", settings["apps_available"], settings["apps_reason"])
	}
}

func TestTheDaemonWideListNamesEachConversation(t *testing.T) {
	h := appsDaemon(t)
	h.back.Add(appsNotepad(1))
	h.connect(t, "s1", 1)
	if _, err := h.d.Loop.Store.SetTitle("s1", "Taxes"); err != nil {
		t.Fatal(err)
	}
	resp := sshRequest(t, "GET", h.srv.URL+"/api/apps", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d", resp.StatusCode)
	}
	rows := decode[[]map[string]any](t, resp)
	if len(rows) != 1 || rows[0]["session"] != "s1" || rows[0]["session_title"] != "Taxes" || rows[0]["id"] != "a1" || rows[0]["exe"] != "notepad.exe" || rows[0]["title"] != "Note 1 - Notepad" {
		t.Errorf("%v", rows)
	}
}

func TestArchiveAndDeleteDisconnectAConversationsApps(t *testing.T) {
	h := appsDaemon(t)
	for i := uint64(1); i <= 3; i++ {
		h.back.Add(appsNotepad(i))
	}
	h.connect(t, "s1", 1)
	h.connect(t, "s2", 2)
	if resp := sshRequest(t, "POST", h.srv.URL+"/api/sessions/s1/archive", map[string]any{}, nil); resp.StatusCode/100 != 2 {
		t.Fatalf("archive: %d", resp.StatusCode)
	}
	if len(h.m.List("s1")) != 0 || len(h.m.List("s2")) != 1 {
		t.Errorf("archive: s1 %+v s2 %+v", h.m.List("s1"), h.m.List("s2"))
	}
	pics := agent.AppsSnapshotDir(h.d.Loop.AppsSnapshots, "s2")
	if err := os.MkdirAll(pics, 0o700); err != nil {
		t.Fatal(err)
	}
	if resp := sshRequest(t, "DELETE", h.srv.URL+"/api/sessions/s2", nil, nil); resp.StatusCode/100 != 2 {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	if len(h.m.List("s2")) != 0 {
		t.Errorf("delete left %+v", h.m.List("s2"))
	}
	if _, err := os.Stat(pics); !os.IsNotExist(err) {
		t.Error("a deleted conversation's pictures were kept")
	}
	if _, err := h.d.Loop.Store.CreateSessionIn("s3", "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	h.connect(t, "s3", 3)
	if resp := sshRequest(t, "DELETE", h.srv.URL+"/api/sessions", nil, nil); resp.StatusCode/100 != 2 {
		t.Fatalf("delete all: %d", resp.StatusCode)
	}
	if got := h.m.All(); len(got) != 0 {
		t.Errorf("delete all left %+v", got)
	}
}

// While an app action is in flight and for two seconds after, nothing
// the model's input could have clicked in localcode's own window is
// taken: answers, rules, settings, switches, the workspace, a connect.
func TestNothingIsApprovedWhileAnAppActionSettles(t *testing.T) {
	h := appsDaemon(t)
	h.back.Add(appsNotepad(1))
	h.back.Add(appsNotepad(2))
	h.connect(t, "s1", 1)
	h.clk.add(appctl.ActionSettle)
	writes := []struct {
		method, path string
		body         map[string]any
	}{
		{"POST", "/api/sessions/s1/permissions/p-nope", map[string]any{"allow": true, "scope": "always"}},
		{"POST", "/api/permissions/rules", map[string]any{"tool": "bash", "match": "*", "decision": "allow"}},
		{"POST", "/api/permissions/rules/remove", map[string]any{"tool": "bash", "match": "*", "decision": "allow"}},
		{"POST", "/api/permissions/skip", map[string]any{"enabled": true}},
		{"POST", "/api/sessions/s1/permissions", map[string]any{"switch": "skip_all", "enabled": true}},
		{"POST", "/api/settings/smart-agent", map[string]any{"enabled": true}},
		{"POST", "/api/settings/ssh", map[string]any{"enabled": true}},
		{"POST", "/api/workspace", map[string]any{"path": t.TempDir()}},
		{"POST", "/api/sessions/s1/agent", map[string]any{"agent": "build"}},
		{"POST", "/api/sessions/s1/apps/connect", map[string]any{"token": appctltest.Token(2)}},
	}
	_, done, err := h.m.Begin(context.Background(), "s1", "a1")
	if err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		for _, wr := range writes {
			h.present()
			resp := sshRequest(t, wr.method, h.srv.URL+wr.path, wr.body, nil)
			if resp.StatusCode != http.StatusConflict {
				t.Errorf("%s: %s %s: %d", when, wr.method, wr.path, resp.StatusCode)
				continue
			}
			if e := decode[map[string]string](t, resp); !strings.Contains(e["error"], "answer again") {
				t.Errorf("%s: %s %s: %v", when, wr.method, wr.path, e)
			}
		}
	}
	check("in flight")
	if skip, _ := h.d.Loop.Config.PermissionsSnapshot(); skip {
		t.Fatal("a switch moved while an app action was in flight")
	}
	// Reads go on.
	if resp := sshRequest(t, "GET", h.srv.URL+"/api/settings", nil, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("a read: %d", resp.StatusCode)
	}
	done()
	h.clk.add(appctl.ActionSettle - 100*time.Millisecond)
	check("just after")
	h.clk.add(200 * time.Millisecond)
	h.present()
	if resp := sshRequest(t, "POST", h.srv.URL+"/api/permissions/skip", map[string]any{"enabled": false}, nil); resp.StatusCode == http.StatusConflict {
		t.Errorf("a person answering a moment later was refused")
	}
	if resp := h.connect(t, "s1", 2); resp.StatusCode != http.StatusOK {
		t.Errorf("a connect a moment later: %d", resp.StatusCode)
	}
}

func TestTheSettledRoutesAreReadFromTheDecodedPath(t *testing.T) {
	for _, c := range []struct {
		method, target string
		want           bool
	}{
		{"POST", "/api/settings/ssh", true},
		{"POST", "/api/%73ettings/ssh", true},
		{"POST", "/api/settings/apps", false},
		{"POST", "/api/permissions/rules", true},
		{"POST", "/api/sessions/s1/permissions", true},
		{"POST", "/api/sessions/s1/permissions/p1", true},
		{"POST", "/api/sessions/s1/agent", true},
		{"POST", "/api/sessions/s1/apps/connect", true},
		{"POST", "/api/sessions/s1/apps/a1/hold", false},
		{"POST", "/api/sessions/s1/messages", false},
		{"POST", "/api/workspace", true},
		{"GET", "/api/settings", false},
		{"DELETE", "/api/sessions/s1/apps/a1", false},
	} {
		r := httptest.NewRequest(c.method, c.target, nil)
		if got := appsSettledRoute(r); got != c.want {
			t.Errorf("%s %s: %v", c.method, c.target, got)
		}
	}
}

// A request from another computer reaches none of it.
func TestAClientOnAnotherComputerIsRefused(t *testing.T) {
	h := appsDaemon(t)
	h.back.Add(appsNotepad(1))
	h.connect(t, "s1", 1)
	remote := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.7:51000"
		r.Host = "127.0.0.1"
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.d.Handler().ServeHTTP(w, r)
		return w
	}
	for _, c := range [][3]string{
		{"GET", "/api/apps/windows", ""},
		{"GET", "/api/apps", ""},
		{"POST", "/api/sessions/s1/apps/connect", `{"token":"tok-1"}`},
		{"POST", "/api/sessions/s1/apps/a1/hold", `{"held":false}`},
		{"DELETE", "/api/sessions/s1/apps/a1", `{}`},
	} {
		if w := remote(c[0], c[1], c[2]); w.Code != http.StatusForbidden {
			t.Errorf("%s %s from another computer: %d %s", c[0], c[1], w.Code, w.Body)
		}
	}
	w := remote("GET", "/api/sessions/s1/apps", "")
	var p appsPoll
	json.NewDecoder(w.Body).Decode(&p)
	if w.Code != http.StatusOK || p.Available || len(p.Apps) != 0 {
		t.Errorf("the poll from another computer: %d %+v", w.Code, p)
	}
	if h.m.Viewing("s1") {
		t.Error("a poll from another computer said the conversation is shown here")
	}
}

func TestAnAppsPictureIsServedToItsConversation(t *testing.T) {
	h := appsDaemon(t)
	dir := agent.AppsSnapshotDir(h.d.Loop.AppsSnapshots, "s1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := "20261203-101010-001.png"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("\x89PNG"), 0o600); err != nil {
		t.Fatal(err)
	}
	if resp := sshRequest(t, "GET", h.srv.URL+"/api/sessions/s1/snapshots/"+name, nil, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("its own conversation: %d", resp.StatusCode)
	}
	if resp := sshRequest(t, "GET", h.srv.URL+"/api/sessions/s2/snapshots/"+name, nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("another conversation: %d", resp.StatusCode)
	}
}

func TestADaemonWithNoAppsSaysSo(t *testing.T) {
	d := newTestDaemon(t, "http://127.0.0.1:1")
	d.Loop.Config.SetAppsRuntime(true)
	srv := httptest.NewServer(d.Handler())
	t.Cleanup(srv.Close)
	if _, err := d.Loop.Store.CreateSessionIn("s1", "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	resp := sshRequest(t, "GET", srv.URL+"/api/sessions/s1/apps", nil, nil)
	if p := decode[appsPoll](t, resp); p.Available || p.Reason == "" {
		t.Errorf("%+v", p)
	}
	for _, c := range [][2]string{{"GET", "/api/apps/windows"}, {"POST", "/api/sessions/s1/apps/connect"}} {
		if resp := sshRequest(t, c[0], srv.URL+c[1], map[string]any{"token": "x"}, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s: %d", c[0], c[1], resp.StatusCode)
		}
	}
	if resp := sshRequest(t, "GET", srv.URL+"/api/apps", nil, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("the daemon-wide list: %d", resp.StatusCode)
	}
}
