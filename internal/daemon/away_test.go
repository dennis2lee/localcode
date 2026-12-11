package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"localcode/internal/rdp"
)

// GET /api/away: what the model does in conversations a window does not
// show, and how the daemon learns that a window on this computer is on
// screen to show it.

type awayPoll struct {
	Rows []awayRow `json:"rows"`
}

func getAway(t *testing.T, srv *httptest.Server, query string) awayPoll {
	t.Helper()
	resp := sshRequest(t, "GET", srv.URL+"/api/away"+query, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("away: %d", resp.StatusCode)
	}
	return decode[awayPoll](t, resp)
}

func TestTheStripsPollSaysWhereTheModelWorksInAppsOutOfSight(t *testing.T) {
	h := appsDaemon(t)
	h.back.Add(appsNotepad(1))
	if resp := h.connect(t, "s1", 1); resp.StatusCode != http.StatusOK {
		t.Fatalf("connect: %d", resp.StatusCode)
	}
	if _, err := h.d.Loop.Store.SetTitle("s1", "Fix the ‮report"); err != nil {
		t.Fatal(err)
	}

	// A page in the background lets nothing go on.
	if p := getAway(t, h.srv, "?visible=0"); len(p.Rows) != 0 || h.m.Watching() {
		t.Fatalf("a poll from a hidden page: %+v, watching %v", p, h.m.Watching())
	}
	if p := getAway(t, h.srv, "?visible=1"); len(p.Rows) != 0 || !h.m.Watching() {
		t.Fatalf("a poll on screen: %+v, watching %v", p, h.m.Watching())
	}
	// The strip's poll shows no conversation.
	if h.m.Viewing("s2") {
		t.Error("the strip's poll showed a conversation")
	}

	h.m.NoteAway("s1", "a1")
	p := getAway(t, h.srv, "?visible=1")
	if len(p.Rows) != 1 {
		t.Fatalf("one conversation away: %+v", p)
	}
	r := p.Rows[0]
	if r.Session != "s1" || r.Kind != "apps" || r.App != "a1" || len(r.Apps) != 1 || r.Apps[0].ID != "a1" || r.Apps[0].Exe != "notepad.exe" || r.Apps[0].Held {
		t.Errorf("the row: %+v", r)
	}
	// A title is somebody's text: one line, nothing hidden in it.
	if r.Title != "Fix the report" {
		t.Errorf("the title: %q", r.Title)
	}
	// Held from the strip.
	if resp := sshRequest(t, "POST", h.url("s1", "/a1/hold"), map[string]any{"held": true}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("hold: %d", resp.StatusCode)
	}
	if p := getAway(t, h.srv, "?visible=1"); len(p.Rows) != 1 || !p.Rows[0].Apps[0].Held {
		t.Errorf("after the hold: %+v", p)
	}
	// An ended turn's row goes 30 seconds after its last call.
	h.clk.add(-(awayFresh + time.Second))
	h.m.NoteAway("s1", "a1")
	h.clk.add(awayFresh + time.Second)
	if p := getAway(t, h.srv, "?visible=1"); len(p.Rows) != 0 {
		t.Errorf("31 seconds after the last call, no turn: %+v", p)
	}
	// A turn still running keeps it.
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !h.d.turns.begin("s1", cancel) {
		t.Fatal("begin")
	}
	defer h.d.turns.end("s1")
	if p := getAway(t, h.srv, "?visible=1"); len(p.Rows) != 1 || !p.Rows[0].Busy {
		t.Errorf("31 seconds after the last call, the turn running: %+v", p)
	}
	// Shown again: the row goes.
	h.m.SetViewing("s1")
	if p := getAway(t, h.srv, "?visible=1"); len(p.Rows) != 0 {
		t.Errorf("after the conversation was shown: %+v", p)
	}
	// Apps off: no rows, and the poll keeps nothing going.
	h.m.NoteAway("s1", "a1")
	h.d.Loop.Config.SetAppsRuntime(false)
	h.clk.add(10 * time.Second)
	if p := getAway(t, h.srv, "?visible=1"); len(p.Rows) != 0 || h.m.Watching() {
		t.Errorf("apps off: %+v, watching %v", p, h.m.Watching())
	}
}

func TestTheStripsPollAnswersOnlyThisComputer(t *testing.T) {
	h := appsDaemon(t)
	h.back.Add(appsNotepad(1))
	h.connect(t, "s1", 1)
	h.m.NoteAway("s1", "a1")
	r := httptest.NewRequest("GET", "/api/away?visible=1&rdp=1", nil)
	r.RemoteAddr = "192.0.2.7:51000"
	r.Host = "127.0.0.1"
	w := httptest.NewRecorder()
	h.d.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "notepad") {
		t.Fatalf("another computer was answered: %d %s", w.Code, w.Body.String())
	}
	if h.m.Watching() {
		t.Error("another computer's poll let work go on out of sight")
	}
}

func TestTheStripsPollSaysWhichRemoteDesktopCallsWait(t *testing.T) {
	d, srv, _ := rdpDaemon(t)
	panel := d.RDPPanel()
	if p := getAway(t, srv, "?visible=1"); len(p.Rows) != 0 || panel.Watching() {
		t.Fatalf("a window with no remote desktop panel: %+v, watching %v", p, panel.Watching())
	}
	if getAway(t, srv, "?visible=0&rdp=1"); panel.Watching() {
		t.Fatal("a hidden window let a call wait")
	}
	getAway(t, srv, "?visible=1&rdp=1")
	if !panel.Watching() {
		t.Fatal("a window on screen with the panel did not")
	}
	panel.Waiting("s2", true)
	panel.Waiting("s2", true)
	p := getAway(t, srv, "?visible=1&rdp=1")
	if len(p.Rows) != 1 || p.Rows[0].Session != "s2" || p.Rows[0].Kind != "rdp" || p.Rows[0].Since == 0 || !p.Rows[0].Waits {
		t.Fatalf("one call waiting: %+v", p)
	}
	since := p.Rows[0].Since
	time.Sleep(5 * time.Millisecond)
	panel.Waiting("s2", true)
	if p := getAway(t, srv, "?visible=1&rdp=1"); p.Rows[0].Since != since {
		t.Errorf("a second mark moved since: %d, then %d", since, p.Rows[0].Since)
	}
	panel.Waiting("s2", false)
	if p := getAway(t, srv, "?visible=1&rdp=1"); len(p.Rows) != 0 {
		t.Errorf("after the wait: %+v", p)
	}
	// A poll lets a call wait for 4 seconds.
	d.rdpPanel.mu.Lock()
	d.rdpPanel.watching = time.Now().Add(-(rdpViewFresh + time.Second))
	d.rdpPanel.mu.Unlock()
	if panel.Watching() {
		t.Error("watching five seconds after the last poll")
	}
	// Remote desktops off: no rows.
	panel.Waiting("s2", true)
	d.Loop.Config.SetRDPRuntime(false)
	if p := getAway(t, srv, "?visible=1&rdp=1"); len(p.Rows) != 0 {
		t.Errorf("remote desktops off: %+v", p)
	}
}

func TestTheStripsPollNamesARemoteDesktopUsedOutOfSight(t *testing.T) {
	d, srv, f := rdpDaemon(t)
	panel := d.RDPPanel()
	f.mu.Lock()
	f.conns = []rdp.Conn{
		{ID: "r1", Session: "s2", Host: "pc", Port: 3389, State: rdp.StateConnected, Parked: true},
		{ID: "r2", Session: "s2", Host: "<b>srv</b>", Port: 4000, State: rdp.StateConnected},
		{ID: "r3", Session: "s1", Host: "mine", Port: 3389, State: rdp.StateConnected, Shown: true},
	}
	f.mu.Unlock()
	panel.Using("s2", "")
	panel.Using("s2", "r1")
	panel.Using("s2", "")
	d.rdpPanel.mu.Lock()
	d.rdpPanel.held = map[string]bool{"r2": true}
	d.rdpPanel.mu.Unlock()
	p := getAway(t, srv, "?visible=1&rdp=1")
	if len(p.Rows) != 1 {
		t.Fatalf("rows %+v", p.Rows)
	}
	r := p.Rows[0]
	if r.Session != "s2" || r.Kind != "rdp" || r.Waits || r.Conn != "r1" || len(r.Conns) != 2 {
		t.Fatalf("the row %+v", r)
	}
	if r.Conns[0].Host != "pc:3389" || r.Conns[0].Held || !r.Conns[1].Held || r.Conns[1].Host != "<b>srv</b>:4000" {
		t.Errorf("its connections %+v", r.Conns)
	}
	// A call that waits too: one row, waiting.
	panel.Waiting("s2", true)
	if p := getAway(t, srv, "?visible=1&rdp=1"); len(p.Rows) != 1 || !p.Rows[0].Waits || p.Rows[0].Conn != "r1" {
		t.Errorf("using and waiting: %+v", p.Rows)
	}
	panel.Waiting("s2", false)
	// Shown again: the row goes.
	pollRDP(t, srv, "s2")
	if p := getAway(t, srv, "?visible=1&rdp=1"); len(p.Rows) != 0 {
		t.Errorf("after the conversation was shown: %+v", p.Rows)
	}
	// An old mark, with the turn over, goes; so does one whose
	// connections are all gone.
	panel.Using("s2", "r1")
	d.rdpPanel.mu.Lock()
	u := d.rdpPanel.using["s2"]
	u.at = time.Now().Add(-(awayFresh + time.Second))
	d.rdpPanel.using["s2"] = u
	d.rdpPanel.mu.Unlock()
	if p := getAway(t, srv, "?visible=1&rdp=1"); len(p.Rows) != 0 {
		t.Errorf("an old mark: %+v", p.Rows)
	}
	panel.Using("s2", "r1")
	f.mu.Lock()
	f.conns[0].State, f.conns[1].State = rdp.StateEnded, rdp.StateEnded
	f.mu.Unlock()
	if p := getAway(t, srv, "?visible=1&rdp=1"); len(p.Rows) != 0 {
		t.Errorf("its connections all ended: %+v", p.Rows)
	}
	f.mu.Lock()
	f.conns = f.conns[2:]
	f.mu.Unlock()
	if p := getAway(t, srv, "?visible=1&rdp=1"); len(p.Rows) != 0 {
		t.Errorf("no connections left: %+v", p.Rows)
	}
	// Archiving the conversation clears its mark.
	panel.Using("s2", "r1")
	d.closeRDP([]string{"s2"})
	d.rdpPanel.mu.Lock()
	_, kept := d.rdpPanel.using["s2"]
	d.rdpPanel.mu.Unlock()
	if kept {
		t.Error("the mark outlived the conversation's connections")
	}
	// So does turning remote desktops off.
	panel.Using("s2", "r1")
	d.closeRDPAll()
	d.rdpPanel.mu.Lock()
	left := len(d.rdpPanel.using)
	d.rdpPanel.mu.Unlock()
	if left != 0 {
		t.Error("a mark outlived turning remote desktops off")
	}
}
