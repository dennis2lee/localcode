package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"localcode/internal/config"
	"localcode/internal/rdp"
)

// The remote desktop panel: connections to other Windows computers,
// through Windows' own Remote Desktop client, in the desktop window on
// Windows. The connections are the window's (internal/rdp); the daemon
// reaches them through d.RDP, and keeps only what is about the panels
// showing them: which conversations a window is showing, which connection
// the model asked to see, and which ones the person holds.
//
// The panel polls GET /api/sessions/{id}/rdp while it can show remote
// desktops. That poll is also how the daemon knows a window is showing the
// conversation, which is the condition for the model being offered the
// rdp tool (rdpPanel.Viewing).

// rdpViewFresh is how long a panel's poll says a window shows a
// conversation. The panel polls every second or so.
const rdpViewFresh = 4 * time.Second

type rdpPanelState struct {
	mu    sync.Mutex
	views map[string]time.Time
	want  map[string]rdpWant
	seq   int
	held  map[string]bool
	// watching is when a desktop window that can show remote desktops,
	// on screen, last polled /api/away; waiting is each conversation
	// whose call waits to be shown again, and since when; using is each
	// conversation whose turn works in a connection out of sight.
	watching time.Time
	waiting  map[string]time.Time
	using    map[string]rdpUse
}

// rdpUse is a conversation working in a connection out of sight: the
// connection, and when it last did.
type rdpUse struct {
	conn string
	at   time.Time
}

type rdpWant struct {
	ID  string `json:"id"`
	Seq int    `json:"seq"`
}

// rdpPanel is the panel as the rdp tool reaches it (agent.RDPPanel).
type rdpPanel struct{ d *Daemon }

// RDPPanel is what Loop.RDP is set to.
func (d *Daemon) RDPPanel() rdpPanel { return rdpPanel{d} }

func (p rdpPanel) Host() rdp.Host { return p.d.RDP }

func (p rdpPanel) Viewing(sessionID string) bool {
	s := &p.d.rdpPanel
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.views[sessionID]
	return ok && time.Since(at) < rdpViewFresh
}

func (p rdpPanel) Show(sessionID, connID string) {
	s := &p.d.rdpPanel
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.want == nil {
		s.want = map[string]rdpWant{}
	}
	s.seq++
	s.want[sessionID] = rdpWant{ID: connID, Seq: s.seq}
}

func (p rdpPanel) Watching() bool {
	s := &p.d.rdpPanel
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.watching.IsZero() && time.Since(s.watching) < rdpViewFresh
}

func (p rdpPanel) Waiting(sessionID string, on bool) {
	s := &p.d.rdpPanel
	s.mu.Lock()
	defer s.mu.Unlock()
	if !on {
		delete(s.waiting, sessionID)
		return
	}
	if s.waiting == nil {
		s.waiting = map[string]time.Time{}
	}
	if _, ok := s.waiting[sessionID]; !ok {
		s.waiting[sessionID] = time.Now()
	}
}

func (p rdpPanel) Using(sessionID, connID string) {
	s := &p.d.rdpPanel
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.using == nil {
		s.using = map[string]rdpUse{}
	}
	u := s.using[sessionID]
	if connID != "" {
		u.conn = connID
	}
	u.at = time.Now()
	s.using[sessionID] = u
}

// uses is each conversation working in a connection out of sight.
func (p rdpPanel) uses() map[string]rdpUse {
	s := &p.d.rdpPanel
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]rdpUse, len(s.using))
	for id, u := range s.using {
		out[id] = u
	}
	return out
}

// setWatching records a desktop window that can show remote desktops, on
// screen, polling /api/away.
func (p rdpPanel) setWatching() {
	s := &p.d.rdpPanel
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watching = time.Now()
}

// waits is each conversation a call waits in to be shown again, and
// since when.
func (p rdpPanel) waits() map[string]time.Time {
	s := &p.d.rdpPanel
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]time.Time, len(s.waiting))
	for id, at := range s.waiting {
		out[id] = at
	}
	return out
}

func (p rdpPanel) Held(connID string) bool {
	s := &p.d.rdpPanel
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.held[connID]
}

func (d *Daemon) rdpGuard(w http.ResponseWriter, r *http.Request) bool {
	return d.sameSiteGuard(w, r, "the remote desktop panel")
}

// rdpFor answers with the conversation's id, or writes why there is none.
func (d *Daemon) rdpFor(w http.ResponseWriter, r *http.Request, mustBeOn bool) (string, bool) {
	if !d.rdpGuard(w, r) {
		return "", false
	}
	id := r.PathValue("id")
	if d.RDP == nil {
		writeError(w, http.StatusNotFound, errors.New("this localcode has no remote desktop panel: it is in the desktop window on Windows only"))
		return "", false
	}
	sess, err := d.Loop.Store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return "", false
	}
	if mustBeOn {
		if !d.Loop.Config.RDPLive() {
			writeError(w, http.StatusConflict, errors.New("remote desktops are off; turn them on in the settings window or with /rdp on"))
			return "", false
		}
		if refuseArchived(w, sess) {
			return "", false
		}
	}
	return id, true
}

// handleRDPState is the panel's poll: the conversation's connections, the
// one the model last asked the panel to show, and the ones held.
func (d *Daemon) handleRDPState(w http.ResponseWriter, r *http.Request) {
	if !d.rdpGuard(w, r) {
		return
	}
	id := r.PathValue("id")
	resp := map[string]any{"available": false, "conns": []rdp.Conn{}}
	if d.RDP == nil {
		resp["reason"] = "this localcode has no remote desktop panel"
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if _, err := d.Loop.Store.Get(id); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	st, err := d.RDP.State(ctx)
	if err != nil {
		resp["reason"] = err.Error()
		writeJSON(w, http.StatusOK, resp)
		return
	}
	s := &d.rdpPanel
	s.mu.Lock()
	if s.views == nil {
		s.views = map[string]time.Time{}
	}
	if d.Loop.Config.RDPLive() {
		s.views[id] = time.Now()
	} else {
		delete(s.views, id)
	}
	// Shown again: its work out of sight is in front of the person.
	delete(s.using, id)
	want, hasWant := s.want[id]
	var held []string
	var mine []rdp.Conn
	live := map[string]bool{}
	for _, c := range st.Conns {
		live[c.ID] = true
		if c.Session == id {
			mine = append(mine, c)
			if s.held[c.ID] {
				held = append(held, c.ID)
			}
		}
	}
	// A hold on a connection that is gone goes with it.
	for cid := range s.held {
		if !live[cid] {
			delete(s.held, cid)
		}
	}
	s.mu.Unlock()
	resp["available"] = true
	if mine != nil {
		resp["conns"] = mine
	}
	resp["held"] = held
	if hasWant {
		resp["want"] = want
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleRDPConnect is the person opening a connection from the panel. It
// asks nothing: Windows asks them for the password.
func (d *Daemon) handleRDPConnect(w http.ResponseWriter, r *http.Request) {
	id, ok := d.rdpFor(w, r, true)
	if !ok {
		return
	}
	var req struct {
		Host string `json:"host"`
		Port int    `json:"port"`
		User string `json:"user"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	host, port, err := RDPTarget(req.Host, req.Port)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user := strings.TrimSpace(req.User)
	if strings.ContainsAny(user, "\r\n\t") {
		writeError(w, http.StatusBadRequest, errors.New("a user name is one line"))
		return
	}
	c, err := d.RDP.Connect(r.Context(), rdp.ConnectRequest{Session: id, Host: host, Port: port, User: user, By: rdp.ByPerson})
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, rdp.ErrLimit) || errors.Is(err, rdp.ErrBadInput) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// RDPTarget reads what was typed for a connection: a host, "host:port",
// or "[v6]:port", with port given apart or not at all. The host is
// printable ASCII, so what is shown is what is connected to.
func RDPTarget(raw string, port int) (string, int, error) {
	host := strings.TrimSpace(raw)
	if host == "" {
		return "", 0, errors.New("no host")
	}
	if strings.HasPrefix(host, "[") {
		end := strings.Index(host, "]")
		if end < 0 {
			return "", 0, fmt.Errorf("%q: an IPv6 address in brackets needs its closing bracket", raw)
		}
		rest := host[end+1:]
		host = host[1:end]
		if rest != "" {
			p, err := parsePort(strings.TrimPrefix(rest, ":"))
			if err != nil || !strings.HasPrefix(rest, ":") {
				return "", 0, fmt.Errorf("%q: after the address comes :port", raw)
			}
			if port != 0 && port != p {
				return "", 0, errors.New("give the port once: in the host or apart")
			}
			port = p
		}
	} else if strings.Count(host, ":") == 1 {
		h, ps, _ := strings.Cut(host, ":")
		p, err := parsePort(ps)
		if err != nil {
			return "", 0, fmt.Errorf("%q: %v", raw, err)
		}
		if port != 0 && port != p {
			return "", 0, errors.New("give the port once: in the host or apart")
		}
		host, port = h, p
	}
	if host == "" {
		return "", 0, errors.New("no host")
	}
	for _, r := range host {
		if r > unicode.MaxASCII || !unicode.IsPrint(r) || unicode.IsSpace(r) {
			return "", 0, fmt.Errorf("%q: a host is printable ASCII with no spaces (write an international name in its xn-- form)", host)
		}
	}
	if port < 0 || port > 65535 {
		return "", 0, fmt.Errorf("port %d is not a port", port)
	}
	return host, port, nil
}

func parsePort(s string) (int, error) {
	p, err := strconv.Atoi(s)
	if err != nil || p < 1 || p > 65535 || strconv.Itoa(p) != s {
		return 0, fmt.Errorf("%q is not a port", s)
	}
	return p, nil
}

// rdpConnOf is the connection the path names, if it is the conversation's.
func (d *Daemon) rdpConnOf(ctx context.Context, w http.ResponseWriter, session, connID string) (rdp.Conn, bool) {
	st, err := d.RDP.State(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return rdp.Conn{}, false
	}
	for _, c := range st.Conns {
		if c.ID == connID && c.Session == session {
			return c, true
		}
	}
	writeError(w, http.StatusNotFound, fmt.Errorf("no connection %q in this conversation", connID))
	return rdp.Conn{}, false
}

// handleRDPClose ends a connection and takes its tab away.
func (d *Daemon) handleRDPClose(w http.ResponseWriter, r *http.Request) {
	id, ok := d.rdpFor(w, r, false)
	if !ok {
		return
	}
	c, ok := d.rdpConnOf(r.Context(), w, id, r.PathValue("conn"))
	if !ok {
		return
	}
	if err := d.RDP.Close(r.Context(), c.ID); err != nil && !errors.Is(err, rdp.ErrNoConn) {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	d.rdpPanel.mu.Lock()
	delete(d.rdpPanel.held, c.ID)
	d.rdpPanel.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"closed": c.ID})
}

// handleRDPHold is the person holding a connection, or letting go: while
// held the model's actions in it are refused, screenshots included.
func (d *Daemon) handleRDPHold(w http.ResponseWriter, r *http.Request) {
	id, ok := d.rdpFor(w, r, false)
	if !ok {
		return
	}
	var req struct {
		Held bool `json:"held"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	c, ok := d.rdpConnOf(r.Context(), w, id, r.PathValue("conn"))
	if !ok {
		return
	}
	s := &d.rdpPanel
	s.mu.Lock()
	if s.held == nil {
		s.held = map[string]bool{}
	}
	if req.Held {
		s.held[c.ID] = true
	} else {
		delete(s.held, c.ID)
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"conn": c.ID, "held": req.Held})
}

// handleSetRDP turns the remote desktop panel on or off live and persists
// it. Off closes every connection. Saved where there is no panel too, so
// a config.json shared with a Windows machine says what that machine does.
func (d *Daemon) handleSetRDP(w http.ResponseWriter, r *http.Request) {
	if !d.rdpGuard(w, r) {
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	d.Loop.Config.SetRDPRuntime(req.Enabled)
	if !req.Enabled {
		d.closeRDPAll()
	}
	seq, held := d.settingsChanged()
	resp := map[string]any{"rdp": held["rdp"], "seq": seq, "epoch": d.settingsEpoch, "applied": true, "persisted": true}
	if d.Broker.ConfigPath != "" {
		if err := config.SetRDPInFile(d.Broker.ConfigPath, req.Enabled); err != nil {
			resp["persisted"] = false
			resp["error"] = notPersisted(err)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// CloseRDP closes every remote desktop connection, for "/rdp off".
func (d *Daemon) CloseRDP() { d.closeRDPAll() }

// closeRDPAll closes every connection, for the setting going off.
func (d *Daemon) closeRDPAll() {
	if d.RDP == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := d.RDP.CloseAll(ctx); err != nil {
		log.Printf("rdp: close all: %v", err)
	}
	d.rdpPanel.mu.Lock()
	d.rdpPanel.held = nil
	d.rdpPanel.want = nil
	d.rdpPanel.using = nil
	d.rdpPanel.mu.Unlock()
}

// closeRDP closes the connections of every session in ids, as an archive
// or a delete of the conversation does.
func (d *Daemon) closeRDP(ids []string) {
	if d.RDP == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, id := range ids {
		if err := d.RDP.CloseSession(ctx, id); err != nil {
			log.Printf("rdp: close %s: %v", id, err)
		}
	}
	d.rdpPanel.mu.Lock()
	for _, id := range ids {
		delete(d.rdpPanel.want, id)
		delete(d.rdpPanel.views, id)
		delete(d.rdpPanel.using, id)
	}
	d.rdpPanel.mu.Unlock()
}
