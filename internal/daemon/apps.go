package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"localcode/internal/appctl"
	"localcode/internal/config"
)

// Apps on this computer: application windows the person connects to a
// conversation, for its model to read and operate (internal/appctl, and
// the apps tool in internal/agent). The daemon holds the connections in
// d.Apps, a manager over this platform's backend, and serves what the
// clients draw them from:
//
//   - the picker's list of windows, each with a token naming that exact
//     window;
//   - the connect, which only the person makes: a client on this
//     computer, the person's own key or click within 3 seconds, and no app
//     action within 2;
//   - each conversation's state, polled every 2 seconds by a client
//     showing it, which is also how the daemon knows a client on this
//     computer shows the conversation (the tool is offered only then);
//   - hold, release and disconnect.
//
// Every route answers only a client on this computer, through the same
// same-site rules as the SSH panel's. No event goes in a session's log:
// connections end with the daemon, and a log row about one would outlive
// it.

// appsGuard refuses a request another site could have made, and one from
// another computer: a window list names what the person has open, and
// only somebody at this computer may connect, hold or release.
func (d *Daemon) appsGuard(w http.ResponseWriter, r *http.Request) bool {
	if !d.sameSiteGuard(w, r, "apps on this computer") {
		return false
	}
	if !loopbackClient(r) {
		writeError(w, http.StatusForbidden, errors.New("refused: apps on this computer answer only a client on this computer"))
		return false
	}
	return true
}

// loopbackClient reports a request from this computer.
func loopbackClient(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// appsAvailability is whether apps can work here now, and why not.
func (d *Daemon) appsAvailability() (bool, string) {
	if d.Apps == nil {
		return false, "this localcode has no apps on this computer"
	}
	return d.Apps.Available()
}

// appsSupported reports whether this computer has apps at all; on one
// that does, the settings show why they cannot work now, since a person
// can change that.
func (d *Daemon) appsSupported() bool { return d.Apps != nil && appctl.Supported() }

// appsRequestable reports whether turning apps on has the system ask the
// person for the permission they lack (macOS's Accessibility), so the
// switch can be turned on although apps cannot work yet.
func (d *Daemon) appsRequestable() bool { return d.Apps != nil && d.Apps.CanRequestAccess() }

// SetAppsListen tells apps where the daemon listens: they work only while
// nothing but this computer can reach it.
func (d *Daemon) SetAppsListen(host string, loopbackOnly bool) {
	if d.Apps != nil {
		d.Apps.SetListen(host, loopbackOnly)
	}
}

// appsFor answers the conversation a per-conversation route names, or
// writes why there is none. mustBeOn also requires apps on and working,
// and the conversation not archived: what a connect needs.
func (d *Daemon) appsFor(w http.ResponseWriter, r *http.Request, mustBeOn bool) (string, bool) {
	if !d.appsGuard(w, r) {
		return "", false
	}
	if d.Apps == nil {
		writeError(w, http.StatusNotFound, errors.New("this localcode has no apps on this computer"))
		return "", false
	}
	id := r.PathValue("id")
	sess, err := d.Loop.Store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return "", false
	}
	if mustBeOn {
		if !d.Loop.Config.AppsLive() {
			writeError(w, http.StatusConflict, errors.New("apps on this computer are off; turn them on in the settings window or with /apps on"))
			return "", false
		}
		if refuseArchived(w, sess) {
			return "", false
		}
		if ok, why := d.Apps.Available(); !ok {
			writeError(w, http.StatusConflict, errors.New(why))
			return "", false
		}
	}
	return id, true
}

// appsConnectDenied is the refusal for connecting a window an apps_input
// deny rule covers, or nil.
func (d *Daemon) appsConnectDenied(win appctl.Window) error {
	subject := appctl.InputSubject(win.Exe, "connect", "")
	if d.Loop.Config.DeniedAnywhere(config.AppsInputToolName, subject) {
		return fmt.Errorf("%w: a permission rule for %q denies %s", appctl.ErrRefused, config.AppsInputToolName, subject)
	}
	return nil
}

// conversationTitle is how a refusal names another conversation.
func (d *Daemon) conversationTitle(id string) string {
	if s, err := d.Loop.Store.Get(id); err == nil && strings.TrimSpace(s.Title) != "" {
		return fmt.Sprintf("%q", appctl.Printable(s.Title, 80))
	}
	return id
}

// handleAppsWindows is the picker's list: every window a person can pick,
// each marked refused (and why) when it cannot be connected, here or by a
// rule or because another conversation has it. ?session= names the
// conversation picking, so a window it has already is said to be its.
func (d *Daemon) handleAppsWindows(w http.ResponseWriter, r *http.Request) {
	if !d.appsGuard(w, r) {
		return
	}
	if d.Apps == nil {
		writeError(w, http.StatusNotFound, errors.New("this localcode has no apps on this computer"))
		return
	}
	if !d.Loop.Config.AppsLive() {
		writeError(w, http.StatusConflict, errors.New("apps on this computer are off; turn them on in the settings window or with /apps on"))
		return
	}
	if ok, why := d.Apps.Available(); !ok {
		writeError(w, http.StatusConflict, errors.New(why))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	wins, err := d.Apps.Windows(ctx)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, appctl.ErrUnavailable) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	picking := r.URL.Query().Get("session")
	for i := range wins {
		if wins[i].Refused != "" {
			continue
		}
		if c, ok := d.Apps.ConnectedWindow(wins[i].Handle, wins[i].PID); ok {
			if c.Session == picking {
				wins[i].Refused = "connected to this conversation as " + c.ID
			} else {
				wins[i].Refused = "connected to the conversation " + d.conversationTitle(c.Session)
			}
			continue
		}
		if err := d.appsConnectDenied(wins[i]); err != nil {
			wins[i].Refused = strings.TrimPrefix(err.Error(), appctl.ErrRefused.Error()+": ")
		}
	}
	if wins == nil {
		wins = []appctl.Window{}
	}
	writeJSON(w, http.StatusOK, wins)
}

// handleAppsLive is every connected app, in any conversation, for the
// settings window.
func (d *Daemon) handleAppsLive(w http.ResponseWriter, r *http.Request) {
	if !d.appsGuard(w, r) {
		return
	}
	type row struct {
		Session      string `json:"session"`
		SessionTitle string `json:"session_title,omitempty"`
		ID           string `json:"id"`
		Exe          string `json:"exe"`
		Title        string `json:"title"`
		State        string `json:"state"`
	}
	out := []row{}
	if d.Apps != nil {
		for _, c := range d.Apps.All() {
			conv := ""
			if s, err := d.Loop.Store.Get(c.Session); err == nil {
				conv = s.Title
			}
			out = append(out, row{Session: c.Session, SessionTitle: conv, ID: c.ID, Exe: c.Exe, Title: c.Title, State: c.State})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleAppsState is a client's poll of the conversation's apps: the
// switch, whether apps can work here and why not, the apps, the ids held,
// and the app the model last asked to see. From a client on this
// computer, with apps on and working, it also says the conversation is
// shown here, which is when the model is offered the tool.
func (d *Daemon) handleAppsState(w http.ResponseWriter, r *http.Request) {
	if !d.sameSiteGuard(w, r, "apps on this computer") {
		return
	}
	id := r.PathValue("id")
	if _, err := d.Loop.Store.Get(id); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	enabled := d.Loop.Config.AppsLive()
	resp := map[string]any{"enabled": enabled, "available": false, "apps": []appctl.Conn{}, "held": []string{}}
	ok, why := d.appsAvailability()
	if ok && !loopbackClient(r) {
		ok, why = false, "apps on this computer answer only a client on this computer"
	}
	resp["available"] = ok
	if !ok {
		resp["reason"] = why
	}
	if d.Apps == nil || !loopbackClient(r) {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if enabled && ok {
		d.Apps.SetViewing(id)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	d.Apps.Refresh(ctx, id)
	apps := d.Apps.List(id)
	held := []string{}
	for _, c := range apps {
		if c.Held {
			held = append(held, c.ID)
		}
	}
	resp["apps"] = apps
	resp["held"] = held
	if want, has := d.Apps.Want(id); has {
		resp["want"] = want
	}
	writeJSON(w, http.StatusOK, resp)
}

// appsStatus is the status an error from the manager or the backend is
// answered with. Nobody at the keyboard is a 409 with the other "not
// now" answers: the same request from the person succeeds.
func appsStatus(err error) int {
	var taken *appctl.TakenError
	switch {
	case errors.As(err, &taken), errors.Is(err, appctl.ErrSettling), errors.Is(err, appctl.ErrAbsent),
		errors.Is(err, appctl.ErrLimit), errors.Is(err, appctl.ErrUnavailable), errors.Is(err, appctl.ErrBusy):
		return http.StatusConflict
	case errors.Is(err, appctl.ErrRefused):
		return http.StatusBadRequest
	case errors.Is(err, appctl.ErrNoApp), errors.Is(err, appctl.ErrGone):
		return http.StatusNotFound
	}
	return http.StatusBadGateway
}

// handleAppsConnect is the person connecting the window a picker's token
// names. The backend checks the token is still that window and that it is
// still allowed; the manager that the person is here and the limits; and
// a deny rule for "<image> connect" refuses it.
func (d *Daemon) handleAppsConnect(w http.ResponseWriter, r *http.Request) {
	id, ok := d.appsFor(w, r, true)
	if !ok {
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		writeError(w, http.StatusBadRequest, errors.New("invalid request body: a token from the window list"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	c, err := d.Apps.Connect(ctx, id, req.Token, d.appsConnectDenied)
	if err != nil {
		var taken *appctl.TakenError
		if errors.As(err, &taken) {
			err = fmt.Errorf("this window is connected to the conversation %s as %s; disconnect it there first", d.conversationTitle(taken.Session), taken.ID)
			writeError(w, http.StatusConflict, err)
			return
		}
		writeError(w, appsStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// handleAppsHold holds an app, or releases it. A release needs the person
// at this computer, as a connect does.
func (d *Daemon) handleAppsHold(w http.ResponseWriter, r *http.Request) {
	id, ok := d.appsFor(w, r, false)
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
	c, err := d.Apps.Hold(id, r.PathValue("app"), req.Held)
	if err != nil {
		writeError(w, appsStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"app": c.ID, "held": c.Held, "state": c.State})
}

// handleAppsDisconnect ends an app's connection and removes its row.
func (d *Daemon) handleAppsDisconnect(w http.ResponseWriter, r *http.Request) {
	id, ok := d.appsFor(w, r, false)
	if !ok {
		return
	}
	app := r.PathValue("app")
	if err := d.Apps.Disconnect(id, app); err != nil {
		writeError(w, appsStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"disconnected": app})
}

// handleSetApps turns apps on or off live and persists it. Off
// disconnects every app, and is never refused: it is how the person stops
// the model. On is refused while an app action settles, as every other
// setting is (appsSettleGate).
func (d *Daemon) handleSetApps(w http.ResponseWriter, r *http.Request) {
	if !d.sameSiteGuard(w, r, "apps on this computer") {
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Enabled && d.Apps != nil && d.Apps.Settling() {
		writeError(w, http.StatusConflict, appctl.ErrSettling)
		return
	}
	// On only from this computer, and only on a daemon that serves this
	// computer alone. Turned on from another device, or where apps cannot
	// work, the switch was saved to config.json and was on at the next
	// start that serves this computer alone, which nobody here chose. Off
	// is open from anywhere: it is how someone stops the model. (Found by
	// review.)
	if req.Enabled && !loopbackClient(r) {
		writeError(w, http.StatusForbidden, errors.New("refused: apps on this computer are turned on only from this computer"))
		return
	}
	if req.Enabled && d.Apps != nil && !d.Apps.LoopbackOnly() {
		writeError(w, http.StatusConflict, errors.New("apps on this computer work only while localcode serves this computer alone, and this one serves other devices too"))
		return
	}
	d.Loop.Config.SetAppsRuntime(req.Enabled)
	if !req.Enabled {
		d.closeAppsAll()
	} else if d.Apps != nil {
		// On macOS, the system's own question for the Accessibility
		// permission, once, while it is missing.
		d.Apps.RequestAccess()
	}
	seq, held := d.settingsChanged()
	resp := map[string]any{"apps": held["apps"], "seq": seq, "epoch": d.settingsEpoch, "applied": true, "persisted": true}
	if d.Broker.ConfigPath != "" {
		if err := config.SetAppsInFile(d.Broker.ConfigPath, req.Enabled); err != nil {
			resp["persisted"] = false
			resp["error"] = notPersisted(err)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// CloseApps disconnects every app, for "/apps off".
func (d *Daemon) CloseApps() { d.closeAppsAll() }

func (d *Daemon) closeAppsAll() {
	if d.Apps != nil {
		d.Apps.CloseAll()
	}
}

// closeApps disconnects the apps of every conversation in ids, as an
// archive or a delete does; a delete also removes their pictures.
func (d *Daemon) closeApps(ids []string, deleted bool) {
	if d.Apps != nil {
		d.Apps.CloseSession(ids...)
	}
	if deleted {
		for _, id := range ids {
			d.Loop.RemoveAppsSnapshots(id)
		}
	}
}

// appsSettleGate refuses, while an app action is in flight and for
// ActionSettle after it, every write the model's input could have made
// through one of localcode's own windows, but the few that stop or
// restrict the model (appsOpenRoute). A list of what to refuse was found
// by review to leave out scheduling a prompt, answering the model's
// question, starting a task and opening a shell, so the rule is the other
// way round: a write waits unless it is named as open, and a route added
// later waits too. Input reaches only the connected window, and
// localcode's own windows, terminals and pages on this computer are
// refused, so this is the second wall, not the first. A person answering
// a moment later succeeds.
func (d *Daemon) appsSettleGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d.Apps != nil && appsSettledRoute(r) && d.Apps.Settling() {
			writeError(w, http.StatusConflict, appctl.ErrSettling)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// appsSettledRoute reports a write appsSettleGate holds off: every
// request but a read and an open route. Read from the path as the mux
// matches it, decoded.
func appsSettledRoute(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return !appsOpenRoute(r.Method, r.URL.Path)
}

// appsOpenRoute reports a write left open while an app action settles:
// one that stops or restricts the model, an ordinary message, or the
// page's own layout, none of which approves anything.
//
//   - POST /api/settings/apps: its handler refuses turning apps on (as
//     it does from another computer, or on a daemon another computer can
//     reach), and never turning them off.
//   - POST .../apps/{app}/hold: the manager refuses a release then.
//   - DELETE .../apps/{app}: a disconnect.
//   - POST .../cancel and POST /api/tasks/{task}/cancel: stopping a turn
//     or a task; DELETE .../tasks and .../tasks/{task}: removing tasks,
//     running ones included. Deleting a conversation is not: the one
//     whose app action runs has a turn in progress and is refused
//     anyway, so it stops nothing, and any other is destroyed.
//   - POST .../messages: an ordinary message. A command or a "!" line is
//     refused then by the loop (appsSettlingRefusal).
//   - PUT /api/window/state and the panels' size posts: the page writes
//     them as it lays itself out (showing an app's panel is one), they
//     grant nothing, and a refused window state is lost.
func appsOpenRoute(method, p string) bool {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	switch {
	case method == http.MethodPost && p == "/api/settings/apps",
		method == http.MethodPut && p == "/api/window/state",
		method == http.MethodPost && len(parts) == 4 && parts[0] == "api" && parts[1] == "tasks" && parts[3] == "cancel":
		return true
	}
	if len(parts) < 3 || parts[0] != "api" || parts[1] != "sessions" {
		return false
	}
	rest := parts[3:]
	switch method {
	case http.MethodDelete:
		switch {
		case len(rest) == 1 && rest[0] == "tasks",
			len(rest) == 2 && rest[0] == "tasks",
			len(rest) == 2 && rest[0] == "apps":
			return true
		}
	case http.MethodPost:
		switch {
		case len(rest) == 1 && (rest[0] == "cancel" || rest[0] == "messages"),
			len(rest) == 3 && rest[0] == "apps" && rest[2] == "hold",
			len(rest) == 3 && (rest[0] == "ssh" || rest[0] == "powershell") && rest[2] == "size",
			len(rest) == 2 && rest[0] == "browser" && rest[1] == "size":
			return true
		}
	}
	return false
}
