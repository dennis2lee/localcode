package daemon

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"localcode/internal/appctl"
	"localcode/internal/rdp"
)

// Work the model does in conversations a window does not show, for the
// strip above the transcript (js/away.js): a conversation whose turn
// works in apps on this computer while no client shows it, with its apps
// so the strip can hold them; a conversation whose turn works in a remote
// desktop out of sight, with its connections; and a conversation whose
// remote desktop call waits for it to be shown again.
//
// The poll is also how the daemon knows that a window on this computer is
// on screen to show this. ?visible=1 from a client on this computer
// stamps the apps manager's Watching; with &rdp=1, from a desktop window
// that can show remote desktops, the remote desktop panel's too. A turn
// that started with apps keeps them while Watching (agent.appsReach). A
// turn that started with remote desktops goes on in them out of sight, or
// waits for its conversation, while the panel's is (agent.RDPTool.reach).
// A page without the strip never polls, so it never lets work go on out
// of its sight.

// awayFresh is how long after its last call in apps a conversation whose
// turn has ended stays in the strip.
const awayFresh = 30 * time.Second

type awayApp struct {
	ID    string `json:"id"`
	Exe   string `json:"exe"`
	Title string `json:"title"`
	Held  bool   `json:"held"`
	State string `json:"state"`
}

type awayConn struct {
	ID    string `json:"id"`
	Host  string `json:"host"`
	Held  bool   `json:"held"`
	State string `json:"state"`
}

type awayRow struct {
	Session string `json:"session"`
	Title   string `json:"title,omitempty"`
	// Kind is "apps": the model works in apps there; or "rdp": it works
	// in a remote desktop there, or a call waits for the conversation to
	// be shown (Waits).
	Kind string `json:"kind"`
	// App is the app the model last worked in, of Apps.
	App  string    `json:"app,omitempty"`
	Apps []awayApp `json:"apps,omitempty"`
	// Busy: its turn is still running. Asking: it waits for an answer.
	Busy   bool `json:"busy"`
	Asking bool `json:"asking"`
	// Since is when an rdp row started waiting, in Unix milliseconds.
	Since int64 `json:"since,omitempty"`
	Waits bool  `json:"waits,omitempty"`
	// Conn is the connection the model last worked in out of sight, of
	// Conns, the conversation's connections, for Hold.
	Conn  string     `json:"conn,omitempty"`
	Conns []awayConn `json:"conns,omitempty"`
}

func (d *Daemon) handleAway(w http.ResponseWriter, r *http.Request) {
	if !d.sameSiteGuard(w, r, "work out of sight") {
		return
	}
	if !loopbackClient(r) {
		writeError(w, http.StatusForbidden, errors.New("refused: work out of sight answers only a client on this computer"))
		return
	}
	rows := []awayRow{}
	q := r.URL.Query()
	visible := q.Get("visible") == "1"
	busy := map[string]bool{}
	for _, id := range d.turns.running() {
		busy[id] = true
	}
	asking := d.askingSessions()
	title := func(id string) string {
		if s, err := d.Loop.Store.Get(id); err == nil {
			return appctl.Printable(strings.TrimSpace(s.Title), 80)
		}
		return ""
	}
	if d.Apps != nil && d.Loop.Config.AppsLive() {
		if ok, _ := d.appsAvailability(); ok && visible {
			d.Apps.SetWatching()
		}
		for _, a := range d.Apps.Aways() {
			if !busy[a.Session] && time.Since(a.At) > awayFresh {
				continue
			}
			var apps []awayApp
			for _, c := range d.Apps.List(a.Session) {
				apps = append(apps, awayApp{ID: c.ID, Exe: c.Exe, Title: c.Title, Held: c.Held, State: c.State})
			}
			if len(apps) == 0 {
				continue
			}
			rows = append(rows, awayRow{Session: a.Session, Title: title(a.Session), Kind: "apps", App: a.App, Apps: apps, Busy: busy[a.Session], Asking: asking[a.Session]})
		}
	}
	if d.RDP != nil && d.Loop.Config.RDPLive() {
		panel := d.RDPPanel()
		if visible && q.Get("rdp") == "1" {
			panel.setWatching()
		}
		waits := panel.waits()
		uses := map[string]rdpUse{}
		for id, u := range panel.uses() {
			if busy[id] || time.Since(u.at) <= awayFresh {
				uses[id] = u
			}
		}
		conns := map[string][]awayConn{}
		if len(uses) > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			st, err := d.RDP.State(ctx)
			cancel()
			if err == nil {
				held := map[string]bool{}
				d.rdpPanel.mu.Lock()
				for id, on := range d.rdpPanel.held {
					held[id] = on
				}
				d.rdpPanel.mu.Unlock()
				for _, c := range st.Conns {
					if _, ok := uses[c.Session]; ok && c.State != rdp.StateEnded {
						conns[c.Session] = append(conns[c.Session], awayConn{ID: c.ID, Host: appctl.Printable(c.Address(), 80), Held: held[c.ID], State: c.State})
					}
				}
			}
		}
		ids := map[string]bool{}
		for id := range waits {
			ids[id] = true
		}
		for id := range uses {
			if len(conns[id]) > 0 {
				ids[id] = true
			}
		}
		for id := range ids {
			row := awayRow{Session: id, Title: title(id), Kind: "rdp", Busy: busy[id], Asking: asking[id]}
			if at, ok := waits[id]; ok {
				row.Waits, row.Since = true, at.UnixMilli()
			}
			if u, ok := uses[id]; ok && len(conns[id]) > 0 {
				row.Conn, row.Conns = u.conn, conns[id]
			}
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Session != rows[j].Session {
			return rows[i].Session < rows[j].Session
		}
		return rows[i].Kind < rows[j].Kind
	})
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
}
