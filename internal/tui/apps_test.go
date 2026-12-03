package tui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"localcode/internal/client"
	"localcode/internal/events"
)

// Apps on this computer, in the terminal: the picker over the windows on
// the daemon's computer, the two commands that open it, the rest of /apps
// going to the daemon, and the poll that tells the daemon this client has
// the conversation on screen.

// appsDaemon is a daemon with the apps routes, recording what it is asked.
type appsDaemon struct {
	mu       sync.Mutex
	calls    []string
	bodies   map[string]string
	windows  string
	connect  func(w http.ResponseWriter, body string)
	appsPoll func(w http.ResponseWriter)
}

func (d *appsDaemon) record(r *http.Request) string {
	b, _ := io.ReadAll(r.Body)
	d.mu.Lock()
	defer d.mu.Unlock()
	call := r.Method + " " + r.URL.Path
	d.calls = append(d.calls, call)
	if d.bodies == nil {
		d.bodies = map[string]string{}
	}
	d.bodies[call] = string(b)
	return string(b)
}

func (d *appsDaemon) called(call string) (string, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.calls {
		if c == call {
			return d.bodies[call], true
		}
	}
	return "", false
}

func (d *appsDaemon) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := d.record(r)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/apps/windows":
			_, _ = io.WriteString(w, d.windows)
		case r.Method == http.MethodPost && r.URL.Path == "/api/sessions/s1/apps/connect":
			if d.connect != nil {
				d.connect(w, body)
				return
			}
			_, _ = io.WriteString(w, `{"id":"a1","title":"notes.txt - Notepad","exe":"notepad.exe","state":"connected"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/sessions/s1/apps":
			if d.appsPoll != nil {
				d.appsPoll(w)
				return
			}
			_, _ = io.WriteString(w, `{"available":true,"apps":[]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/sessions/s1/messages":
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"status":"accepted"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

const someWindows = `[
 {"token":"tok-notepad","exe":"notepad.exe","path":"C:\\Windows\\System32\\notepad.exe","title":"notes.txt - Notepad"},
 {"token":"tok-term","exe":"WindowsTerminal.exe","path":"C:\\Program Files\\WindowsApps\\WindowsTerminal.exe","title":"PowerShell",
  "refused":"a terminal: the model would reach localcode itself through it"},
 {"token":"tok-edge","exe":"msedge.exe","path":"C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe","title":"Inbox - Mail",
  "warn":"The model can reach every tab of this window, signed in as you, including tabs opened later."}
]`

func appsModel(t *testing.T, d *appsDaemon) Model {
	t.Helper()
	srv := d.server(t)
	return New(client.New(srv.URL), "s1", "general-purpose", make(chan events.Event), false)
}

// feedCmd runs a command and feeds what it returns back into the model,
// one level deep: enough for a request whose answer opens a picker.
func feedCmd(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		t.Fatal("no command to run")
	}
	updated, _ := m.Update(cmd())
	return updated.(Model)
}

func TestConnectAppOpensThePickerWithRefusedWindowsGreyed(t *testing.T) {
	d := &appsDaemon{windows: someWindows}
	m := appsModel(t, d)
	m, cmd := pressEnterWith(t, m, "/connect-app")
	m = feedCmd(t, m, cmd)
	if m.picker == nil {
		t.Fatal("/connect-app did not open a picker")
	}
	if _, ok := d.called("GET /api/apps/windows"); !ok {
		t.Fatal("the picker was not built from GET /api/apps/windows")
	}
	if len(m.picker.items) != 3 {
		t.Fatalf("picker has %d rows, want all three windows, the refused one included", len(m.picker.items))
	}
	term := m.picker.items[1]
	if term.disabled == "" || !strings.Contains(term.detail, "cannot be connected: a terminal") {
		t.Errorf("the terminal is not greyed with its reason: %+v", term)
	}
	if !strings.Contains(m.picker.items[2].detail, "every tab of this window") {
		t.Errorf("the browser's warning is not on its row: %q", m.picker.items[2].detail)
	}
	view := m.pickerView(120, 12)
	if !strings.Contains(view, "× PowerShell") {
		t.Errorf("the refused row is not marked in the view:\n%s", view)
	}

	// Enter on the refused row keeps the list open and connects nothing.
	m = tapKey(t, m, tea.KeyDown)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.picker == nil {
		t.Fatal("Enter on a refused window closed the picker")
	}
	if cmd != nil {
		cmd()
	}
	if _, ok := d.called("POST /api/sessions/s1/apps/connect"); ok {
		t.Fatal("a refused window was sent to connect")
	}

	// Enter on one that can be connected connects it, by its token.
	m = tapKey(t, m, tea.KeyDown)
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.picker != nil {
		t.Error("connecting left the picker open")
	}
	m = feedCmd(t, m, cmd)
	body, ok := d.called("POST /api/sessions/s1/apps/connect")
	if !ok {
		t.Fatal("Enter on a window did not connect it")
	}
	var sent struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(body), &sent); err != nil || sent.Token != "tok-edge" {
		t.Errorf("connect body = %q, want the browser's token", body)
	}
	if !strings.Contains(m.transcriptText(), "Connected notepad.exe \"notes.txt - Notepad\" as a1") {
		t.Errorf("the connection is not reported:\n%s", m.transcriptText())
	}
}

func TestAppsConnectOpensThePickerNarrowedByItsFilter(t *testing.T) {
	d := &appsDaemon{windows: someWindows}
	for _, typed := range []string{"/apps connect inbox", "/connect-app inbox", "/APPS Connect   inbox"} {
		m := appsModel(t, d)
		m, cmd := pressEnterWith(t, m, typed)
		m = feedCmd(t, m, cmd)
		if m.picker == nil {
			t.Fatalf("%s did not open a picker", typed)
		}
		if m.picker.filter != "inbox" {
			t.Errorf("%s: filter = %q, want inbox", typed, m.picker.filter)
		}
		if len(m.picker.items) != 1 || m.picker.items[0].id != "tok-edge" {
			t.Errorf("%s: rows = %+v, want the mail window alone", typed, m.picker.items)
		}
	}
	// The full path is matched too, though the row does not show it.
	m := appsModel(t, d)
	m, cmd := pressEnterWith(t, m, "/connect-app System32")
	m = feedCmd(t, m, cmd)
	if len(m.picker.items) != 1 || m.picker.items[0].id != "tok-notepad" {
		t.Errorf("filtering by the path left %+v, want Notepad", m.picker.items)
	}
}

func TestTheRestOfAppsGoesToTheDaemon(t *testing.T) {
	for _, typed := range []string{"/apps", "/apps list", "/apps hold a1", "/apps release a1", "/apps disconnect a1", "/apps on", "/connect-apps"} {
		if _, ok := dispatchLocalCommand(&Model{}, typed); ok {
			t.Errorf("%s was answered by this client; it is the daemon's", typed)
		}
		d := &appsDaemon{windows: someWindows}
		m := appsModel(t, d)
		m, cmd := pressEnterWith(t, m, typed)
		if m.picker != nil {
			t.Errorf("%s opened the picker", typed)
		}
		if cmd == nil {
			t.Fatalf("%s sent nothing", typed)
		}
		// The send is batched with the spinner; run what can be run.
		drain(cmd)
		body, ok := d.called("POST /api/sessions/s1/messages")
		if !ok || !strings.Contains(body, typed) {
			t.Errorf("%s did not go to the daemon as the text typed (body %q)", typed, body)
		}
	}
}

// drain runs a command and, for a batch, each command in it, without
// following ticks: enough to see the requests a keypress makes.
func drain(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				if c == nil {
					continue
				}
				inner := make(chan struct{})
				go func(c tea.Cmd) { c(); close(inner) }(c)
				select {
				case <-inner:
				case <-time.After(5 * time.Second):
				}
			}
		}
	case <-time.After(5 * time.Second):
	}
}

func TestConnectAppOpensDuringATurnAndOverAQuestion(t *testing.T) {
	d := &appsDaemon{windows: someWindows}
	m := appsModel(t, d)
	m.waiting = true
	m, cmd := pressEnterWith(t, m, "/connect-app")
	m = feedCmd(t, m, cmd)
	if m.picker == nil {
		t.Fatal("/connect-app was refused while a turn ran; the model may be waiting for exactly this window")
	}

	m = appsModel(t, d)
	m.asking = &pendingAsk{id: "q1", question: "connect Notepad, then say so"}
	m, cmd = pressEnterWith(t, m, "/apps connect")
	if m.asking == nil {
		t.Fatal("/apps connect was taken as the answer to the model's question")
	}
	m = feedCmd(t, m, cmd)
	if m.picker == nil {
		t.Fatal("/apps connect did not open the picker over a question")
	}
}

func TestARefusedConnectSaysWhyInTheDaemonsWords(t *testing.T) {
	d := &appsDaemon{windows: someWindows, connect: func(w http.ResponseWriter, _ string) {
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":"this window is connected to \"other session\""}`)
	}}
	m := appsModel(t, d)
	m, cmd := pressEnterWith(t, m, "/connect-app")
	m = feedCmd(t, m, cmd)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = feedCmd(t, updated.(Model), cmd)
	if !strings.Contains(m.errMsg, `this window is connected to "other session"`) {
		t.Errorf("errMsg = %q, want the daemon's reason", m.errMsg)
	}
}

func TestAListTheDaemonRefusesIsSaid(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":"apps are off; turn them on with /apps on"}`)
	}))
	defer srv.Close()
	m := New(client.New(srv.URL), "s1", "general-purpose", make(chan events.Event), false)
	m, cmd := pressEnterWith(t, m, "/connect-app")
	m = feedCmd(t, m, cmd)
	if m.picker != nil {
		t.Error("a refused list opened a picker")
	}
	if !strings.Contains(m.errMsg, "apps are off") {
		t.Errorf("errMsg = %q, want the daemon's refusal", m.errMsg)
	}
}

// A window names itself, and a title can hold what a terminal acts on.
func TestAWindowTitleIsDrawnAsText(t *testing.T) {
	items := appWindowItems([]client.AppWindow{{Token: "t", Exe: "evil.exe", Title: "a\x1b[2Jb\u202ec\nd"}})
	if len(items) != 1 {
		t.Fatalf("rows = %d", len(items))
	}
	label := items[0].label
	for _, bad := range []string{"\x1b", "\u202e", "\n"} {
		if strings.Contains(label, bad) {
			t.Errorf("the label keeps %q: %q", bad, label)
		}
	}
	if !strings.Contains(label, `\x1b`) || !strings.Contains(label, `\u202e`) {
		t.Errorf("the escapes are not shown as text: %q", label)
	}
}

func TestTheHelpNamesThePicker(t *testing.T) {
	help := newTestModel().renderHelp()
	if !strings.Contains(help, "/connect-app") || !strings.Contains(help, "/apps connect") {
		t.Errorf("the help does not name the picker:\n%s", help)
	}
}

// The poll is what tells the daemon this client shows the conversation,
// which is when the model is offered the apps tool. It runs while the
// setting is on and the daemon can reach its computer's windows.
func TestThePollRunsWhileAppsAreOnAndAvailable(t *testing.T) {
	d := &appsDaemon{}
	m := appsModel(t, d)
	updated, cmd := m.Update(settingsMsg{settings: client.Settings{Apps: true, AppsAvailable: false}})
	m = updated.(Model)
	if cmd != nil || m.appsPolling {
		t.Fatal("polling with the daemon unable to reach windows")
	}
	updated, cmd = m.Update(settingsMsg{settings: client.Settings{Apps: true, AppsAvailable: true}})
	m = updated.(Model)
	if cmd == nil || !m.appsPolling {
		t.Fatal("not polling with apps on and available")
	}
	msg := cmd()
	if _, ok := d.called("GET /api/sessions/s1/apps"); !ok {
		t.Fatal("the poll did not ask for the conversation's apps")
	}
	updated, next := m.Update(msg)
	m = updated.(Model)
	if next == nil {
		t.Fatal("an answer scheduled no next poll")
	}
	// A second start while the loop runs starts nothing.
	if again := m.startAppsPoll(); again != nil {
		t.Error("a second poll loop started beside the first")
	}

	// Turned off elsewhere: the next due tick ends the loop.
	updated, _ = m.Update(eventMsg{gen: m.streamGen, ev: events.Event{Type: events.TypeSettingsChanged, Data: map[string]any{"apps": false}}})
	m = updated.(Model)
	updated, cmd = m.Update(appsPollDueMsg{})
	m = updated.(Model)
	if cmd != nil || m.appsPolling {
		t.Error("the poll went on with apps off")
	}
	// And on again: it starts.
	updated, cmd = m.Update(eventMsg{gen: m.streamGen, ev: events.Event{Type: events.TypeSettingsChanged, Data: map[string]any{"apps": true}}})
	m = updated.(Model)
	if !m.appsPolling || cmd == nil {
		t.Error("apps turned on elsewhere did not start the poll")
	}
}

func TestThePollStopsForADaemonThatWillNotAnswerIt(t *testing.T) {
	d := &appsDaemon{appsPoll: func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":"apps answer only a client on this computer"}`)
	}}
	m := appsModel(t, d)
	updated, cmd := m.Update(settingsMsg{settings: client.Settings{Apps: true, AppsAvailable: true}})
	m = updated.(Model)
	updated, next := m.Update(cmd())
	m = updated.(Model)
	if next != nil || m.appsPolling {
		t.Error("the poll went on asking a daemon that refuses this client")
	}
}
