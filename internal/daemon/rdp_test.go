package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"localcode/internal/rdp"
)

// The remote desktop panel's routes. The connections are the window's
// (internal/rdp); a fake window stands in here, so these run everywhere.

type fakeWindowRDP struct {
	mu       sync.Mutex
	conns    []rdp.Conn
	connects []rdp.ConnectRequest
	closed   []string
}

func (f *fakeWindowRDP) State(context.Context) (rdp.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return rdp.State{Version: rdp.ProtocolVersion, Conns: append([]rdp.Conn(nil), f.conns...)}, nil
}

func (f *fakeWindowRDP) Connect(_ context.Context, req rdp.ConnectRequest) (rdp.Conn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connects = append(f.connects, req)
	c := rdp.Conn{ID: "r1", Session: req.Session, Host: req.Host, Port: req.Port, User: req.User, By: req.By, State: rdp.StateConnecting}
	f.conns = append(f.conns, c)
	return c, nil
}

func (f *fakeWindowRDP) Close(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, id)
	return nil
}

func (f *fakeWindowRDP) CloseSession(_ context.Context, s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, "session:"+s)
	return nil
}

func (f *fakeWindowRDP) CloseAll(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, "all")
	return nil
}

func (f *fakeWindowRDP) Screenshot(context.Context, string) (rdp.Shot, error) {
	return rdp.Shot{}, rdp.ErrHidden
}

func (f *fakeWindowRDP) Input(context.Context, string, []rdp.Event) error { return nil }
func (f *fakeWindowRDP) Park(context.Context, string) (rdp.Conn, error) {
	return rdp.Conn{}, rdp.ErrUnsupported
}

func (f *fakeWindowRDP) closedList() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.closed, " ")
}

func rdpDaemon(t *testing.T) (*Daemon, *httptest.Server, *fakeWindowRDP) {
	t.Helper()
	d := newTestDaemon(t, "http://127.0.0.1:1")
	f := &fakeWindowRDP{}
	d.RDP = f
	d.Loop.Config.SetRDPRuntime(true)
	srv := httptest.NewServer(d.Handler())
	t.Cleanup(srv.Close)
	for _, id := range []string{"s1", "s2"} {
		if _, err := d.Loop.Store.CreateSessionIn(id, "", "general-purpose", t.TempDir(), true); err != nil {
			t.Fatal(err)
		}
	}
	return d, srv, f
}

func rdpURL(srv *httptest.Server, session, rest string) string {
	return srv.URL + "/api/sessions/" + session + "/rdp" + rest
}

type rdpPoll struct {
	Available bool       `json:"available"`
	Reason    string     `json:"reason"`
	Conns     []rdp.Conn `json:"conns"`
	Held      []string   `json:"held"`
	Want      *rdpWant   `json:"want"`
}

func pollRDP(t *testing.T, srv *httptest.Server, session string) rdpPoll {
	t.Helper()
	resp := sshRequest(t, "GET", rdpURL(srv, session, ""), nil, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("poll: %d", resp.StatusCode)
	}
	var p rdpPoll
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestThePanelConnectsListsHoldsAndCloses(t *testing.T) {
	d, srv, f := rdpDaemon(t)
	resp := sshRequest(t, "POST", rdpURL(srv, "s1", "/connect"), map[string]any{"host": "build-01:4000", "user": "me"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("connect: %d", resp.StatusCode)
	}
	var c rdp.Conn
	json.NewDecoder(resp.Body).Decode(&c)
	if c.ID != "r1" || len(f.connects) != 1 {
		t.Fatalf("%+v %+v", c, f.connects)
	}
	if req := f.connects[0]; req.Session != "s1" || req.Host != "build-01" || req.Port != 4000 || req.User != "me" || req.By != rdp.ByPerson {
		t.Errorf("asked the window for %+v", req)
	}
	p := pollRDP(t, srv, "s1")
	if !p.Available || len(p.Conns) != 1 || p.Conns[0].ID != "r1" {
		t.Fatalf("%+v", p)
	}
	if other := pollRDP(t, srv, "s2"); len(other.Conns) != 0 {
		t.Errorf("another conversation sees %+v", other.Conns)
	}
	if resp := sshRequest(t, "POST", rdpURL(srv, "s1", "/r1/hold"), map[string]any{"held": true}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("hold: %d", resp.StatusCode)
	}
	if !d.RDPPanel().Held("r1") {
		t.Error("not held")
	}
	if p := pollRDP(t, srv, "s1"); len(p.Held) != 1 || p.Held[0] != "r1" {
		t.Errorf("held %v", p.Held)
	}
	if resp := sshRequest(t, "POST", rdpURL(srv, "s2", "/r1/hold"), map[string]any{"held": false}, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("another conversation let go of it: %d", resp.StatusCode)
	}
	if resp := sshRequest(t, "DELETE", rdpURL(srv, "s2", "/r1"), map[string]any{}, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("another conversation closed it: %d", resp.StatusCode)
	}
	if resp := sshRequest(t, "DELETE", rdpURL(srv, "s1", "/r1"), map[string]any{}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("close: %d", resp.StatusCode)
	}
	if f.closedList() != "r1" || d.RDPPanel().Held("r1") {
		t.Errorf("closed %q, held %v", f.closedList(), d.RDPPanel().Held("r1"))
	}
}

func TestThePollSaysAWindowShowsTheConversationAndWhatTheModelWants(t *testing.T) {
	d, srv, _ := rdpDaemon(t)
	panel := d.RDPPanel()
	if panel.Viewing("s1") {
		t.Fatal("viewing before any poll")
	}
	p := pollRDP(t, srv, "s1")
	if p.Want != nil {
		t.Errorf("a want before any: %+v", p.Want)
	}
	if !panel.Viewing("s1") || panel.Viewing("s2") {
		t.Error("the poll did not say which conversation a window shows")
	}
	panel.Show("s1", "r7")
	p = pollRDP(t, srv, "s1")
	if p.Want == nil || p.Want.ID != "r7" || p.Want.Seq == 0 {
		t.Fatalf("want %+v", p.Want)
	}
	first := p.Want.Seq
	panel.Show("s1", "r7")
	if p := pollRDP(t, srv, "s1"); p.Want.Seq <= first {
		t.Errorf("asking again did not move the sequence: %d then %d", first, p.Want.Seq)
	}
	// With the setting off a poll does not count as a window showing it.
	d.Loop.Config.SetRDPRuntime(false)
	pollRDP(t, srv, "s1")
	if panel.Viewing("s1") {
		t.Error("viewing with the setting off")
	}
}

func TestConnectRefusals(t *testing.T) {
	d, srv, f := rdpDaemon(t)
	for _, body := range []map[string]any{
		{"host": ""},
		{"host": "피씨"},
		{"host": "a b"},
		{"host": "pc:99999"},
		{"host": "pc:4000", "port": 5000},
		{"host": "[fe80::1"},
		{"host": "pc", "user": "a\nb"},
	} {
		if resp := sshRequest(t, "POST", rdpURL(srv, "s1", "/connect"), body, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%v: %d", body, resp.StatusCode)
		}
	}
	// Not JSON: a form another site could post.
	req, _ := http.NewRequest("POST", rdpURL(srv, "s1", "/connect"), strings.NewReader("host=pc"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("a form: %v %v", resp, err)
	}
	d.Loop.Config.SetRDPRuntime(false)
	if resp := sshRequest(t, "POST", rdpURL(srv, "s1", "/connect"), map[string]any{"host": "pc"}, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("with the setting off: %d", resp.StatusCode)
	}
	if len(f.connects) != 0 {
		t.Errorf("connected anyway: %+v", f.connects)
	}
}

func TestRDPTarget(t *testing.T) {
	for _, c := range []struct {
		in   string
		port int
		host string
		want int
	}{
		{"pc", 0, "pc", 0},
		{" pc:4000 ", 0, "pc", 4000},
		{"pc:4000", 4000, "pc", 4000},
		{"[fe80::1]:3390", 0, "fe80::1", 3390},
		{"[fe80::1]", 0, "fe80::1", 0},
		{"fe80::1", 0, "fe80::1", 0},
		{"10.0.0.5", 3391, "10.0.0.5", 3391},
	} {
		h, p, err := RDPTarget(c.in, c.port)
		if err != nil || h != c.host || p != c.want {
			t.Errorf("RDPTarget(%q, %d) = %q, %d, %v", c.in, c.port, h, p, err)
		}
	}
	for _, bad := range []string{"", ":4000", "pc:0", "pc:04000", "pc:x", "[fe80::1]x", "[fe80::1]:0"} {
		if _, _, err := RDPTarget(bad, 0); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestTurningRDPOffClosesEveryConnection(t *testing.T) {
	d, srv, f := rdpDaemon(t)
	d.RDPPanel().Show("s1", "r1")
	resp := sshRequest(t, "POST", srv.URL+"/api/settings/rdp", map[string]any{"enabled": false}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d", resp.StatusCode)
	}
	var got map[string]any
	json.NewDecoder(resp.Body).Decode(&got)
	if got["rdp"] != false || d.Loop.Config.RDPLive() {
		t.Errorf("%v live=%v", got, d.Loop.Config.RDPLive())
	}
	if f.closedList() != "all" {
		t.Errorf("closed %q", f.closedList())
	}
	if p := pollRDP(t, srv, "s1"); p.Want != nil {
		t.Errorf("a want outlived the setting: %+v", p.Want)
	}
}

func TestArchivingAConversationClosesItsConnections(t *testing.T) {
	_, srv, f := rdpDaemon(t)
	if resp := sshRequest(t, "POST", srv.URL+"/api/sessions/s1/archive", map[string]any{}, nil); resp.StatusCode/100 != 2 {
		t.Fatalf("archive: %d", resp.StatusCode)
	}
	if !strings.Contains(f.closedList(), "session:s1") {
		t.Errorf("closed %q", f.closedList())
	}
}

func TestADaemonWithNoWindowHasNoRemoteDesktops(t *testing.T) {
	d := newTestDaemon(t, "http://127.0.0.1:1")
	d.Loop.Config.SetRDPRuntime(true)
	srv := httptest.NewServer(d.Handler())
	t.Cleanup(srv.Close)
	if _, err := d.Loop.Store.CreateSessionIn("s1", "", "general-purpose", t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	if p := pollRDP(t, srv, "s1"); p.Available || p.Reason == "" {
		t.Errorf("%+v", p)
	}
	if resp := sshRequest(t, "POST", rdpURL(srv, "s1", "/connect"), map[string]any{"host": "pc"}, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("connect: %d", resp.StatusCode)
	}
	resp := sshRequest(t, "GET", srv.URL+"/api/settings", nil, nil)
	var s map[string]any
	json.NewDecoder(resp.Body).Decode(&s)
	if s["rdp_available"] != false || s["rdp"] != true {
		t.Errorf("settings say rdp=%v available=%v", s["rdp"], s["rdp_available"])
	}
}
