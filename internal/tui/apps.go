package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"localcode/internal/client"
	"localcode/internal/events"
)

// Apps on this computer, in the terminal: "/connect-app [filter]" and
// "/apps connect [filter]" open the picker over the windows on the
// daemon's computer, and the rest of /apps (list, hold, release,
// disconnect, on, off) goes to the daemon as any other command does.
//
// Connecting is the person's own act. The daemon refuses a connect that
// no key or click at its computer came just before, so the picker is the
// only way in from here, and a row is connected by the Enter the person
// presses on it.
//
// While the setting is on and the daemon can reach its computer's
// windows, this client also polls the conversation's apps, as the Web
// UI's Apps section does. That poll is what tells the daemon somebody has
// the conversation on screen, the condition for the model being offered
// the apps tool, so without it a conversation followed only here could
// connect a window that the model was never allowed to see.

// appsPollEvery is how often the conversation's apps are asked for. The
// daemon offers the tool while a poll came within the last 6 seconds. A
// variable so a test need not wait.
var appsPollEvery = 2 * time.Second

// appsPickerRE reads the two forms that open the picker. The rest of
// /apps is the daemon's.
var appsPickerRE = regexp.MustCompile(`(?is)^/(?:connect-app|apps[ \t]+connect)(?:\s+(.*))?$`)

// appPickerForm returns the filter of a "/connect-app [filter]" or
// "/apps connect [filter]", and whether text is one.
func appPickerForm(text string) (string, bool) {
	m := appsPickerRE.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// appsConnectAsConnectApp rewrites "/apps connect [filter]" as
// "/connect-app [filter]", so the one table entry answers both. Anything
// else comes back as it was.
func appsConnectAsConnectApp(text string) string {
	fields := strings.Fields(text)
	if len(fields) < 2 || !strings.EqualFold(fields[0], "/apps") || !strings.EqualFold(fields[1], "connect") {
		return text
	}
	filter, _ := appPickerForm(text)
	if filter == "" {
		return "/connect-app"
	}
	return "/connect-app " + filter
}

// appWindowsMsg is the window list, for the picker, with the filter the
// command gave.
type appWindowsMsg struct {
	windows []client.AppWindow
	filter  string
	err     error
}

// appConnectedMsg is the daemon's answer to a connect.
type appConnectedMsg struct {
	app client.App
	err error
}

// appsPollDueMsg brings the next poll due.
type appsPollDueMsg struct{}

// appsStateMsg is a poll's answer.
type appsStateMsg struct {
	sessionID string
	state     client.AppsState
	err       error
}

// fetchAppWindows asks the daemon for the windows, to open the picker on.
func (m Model) fetchAppWindows(filter string) tea.Cmd {
	return call(m.client.ListAppWindows, func(ws []client.AppWindow, err error) tea.Msg {
		return appWindowsMsg{windows: ws, filter: filter, err: err}
	})
}

// connectApp connects the window a picker row names to this conversation.
func (m Model) connectApp(token string) tea.Cmd {
	c, id := m.client, m.sessionID
	return call(func(ctx context.Context) (client.App, error) {
		return c.ConnectApp(ctx, id, token)
	}, func(a client.App, err error) tea.Msg {
		return appConnectedMsg{app: a, err: err}
	})
}

// visibleRow makes a title a window chose for itself safe to draw on one
// row: every character a terminal would act on is written as an escape,
// and a line break or tab is a space.
func visibleRow(s string) string {
	s = events.VisibleText(s)
	return strings.Join(strings.Fields(s), " ")
}

// appWindowItems turns the window list into picker rows. A window the
// daemon refuses is listed, greyed, with its reason, so a person looking
// for it learns why it cannot be picked rather than wondering where it
// went.
func appWindowItems(ws []client.AppWindow) []pickerItem {
	items := make([]pickerItem, 0, len(ws))
	for _, w := range ws {
		if w.Token == "" && w.Refused == "" {
			continue
		}
		label := visibleRow(w.Title)
		if label == "" {
			label = "(no title)"
		}
		detail := visibleRow(w.Exe)
		if w.Minimized {
			detail += ", minimized"
		}
		it := pickerItem{id: w.Token, label: label, match: visibleRow(w.Path)}
		switch {
		case w.Refused != "":
			it.disabled = visibleRow(w.Refused)
			detail += "  cannot be connected: " + it.disabled
		case w.Warn != "":
			detail += "  " + visibleRow(w.Warn)
		}
		it.detail = detail
		items = append(items, it)
	}
	return items
}

func (m Model) handleAppWindows(msg appWindowsMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.errMsg = fmt.Sprintf("apps: the windows could not be listed: %v", msg.err)
		return m, nil
	}
	cmd := m.openPicker(&picker{
		title: "Connect an app to this conversation",
		items: appWindowItems(msg.windows),
		onPick: func(m *Model, it pickerItem) tea.Cmd {
			return m.connectApp(it.id)
		},
	}, "No window on this computer can be listed.")
	if m.picker != nil && msg.filter != "" {
		m.picker.filter = msg.filter
		m.picker.applyFilter()
	}
	if m.picker != nil {
		m.picker.selectFirstEnabled()
	}
	return m, cmd
}

func (m Model) handleAppConnected(msg appConnectedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		// The daemon's own words: the window is another conversation's,
		// nobody was seen at the computer, the window has changed.
		m.errMsg = fmt.Sprintf("not connected: %v", msg.err)
		return m, nil
	}
	a := msg.app
	what := strings.TrimSpace(visibleRow(a.Exe) + " " + quoteTitle(a.Title))
	if what == "" {
		what = "the window"
	}
	if a.ID != "" {
		m.appendLocal(fmt.Sprintf("Connected %s as %s. The model can read it now; /apps hold %s keeps it out, /apps disconnect %s ends it.",
			what, a.ID, a.ID, a.ID))
	} else {
		m.appendLocal(fmt.Sprintf("Connected %s.", what))
	}
	return m, m.startAppsPoll()
}

func quoteTitle(t string) string {
	t = visibleRow(t)
	if t == "" {
		return ""
	}
	return fmt.Sprintf("%q", t)
}

// appsWanted is whether this client should be polling: the setting on,
// and the daemon able to reach its computer's windows.
func (m Model) appsWanted() bool {
	return m.appsSetting && m.appsAvailable && m.sessionID != ""
}

// startAppsPoll starts the poll loop if it should run and is not running.
// One loop at most: it reschedules itself after each answer and ends on
// the first due tick that finds the setting off.
func (m *Model) startAppsPoll() tea.Cmd {
	if !m.appsWanted() || m.appsPolling {
		return nil
	}
	m.appsPolling = true
	return m.pollApps()
}

func (m Model) pollApps() tea.Cmd {
	c, id := m.client, m.sessionID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), apiCallTimeout)
		defer cancel()
		st, err := c.SessionApps(ctx, id)
		return appsStateMsg{sessionID: id, state: st, err: err}
	}
}

func (m Model) handleAppsState(msg appsStateMsg) (tea.Model, tea.Cmd) {
	// A daemon that will never answer this client: one that is not on
	// this computer refuses (403), and one from before apps has no route
	// (404, 405). Asking every two seconds would change nothing.
	var se *client.StatusError
	if errors.As(msg.err, &se) && (se.Status == http.StatusForbidden || se.Status == http.StatusNotFound || se.Status == http.StatusMethodNotAllowed) {
		m.appsPolling = false
		return m, nil
	}
	if msg.err == nil && msg.sessionID == m.sessionID {
		m.apps = msg.state
	}
	return m, tea.Tick(appsPollEvery, func(time.Time) tea.Msg { return appsPollDueMsg{} })
}

func (m Model) handleAppsPollDue() (tea.Model, tea.Cmd) {
	if !m.appsWanted() {
		m.appsPolling = false
		m.apps = client.AppsState{}
		return m, nil
	}
	return m, m.pollApps()
}

// noteAppsSettings takes in the apps setting from a settings read or a
// settings.changed snapshot. A field the source did not carry is nil and
// left as it was.
func (m *Model) noteAppsSettings(setting, available *bool) {
	if setting != nil {
		m.appsSetting = *setting
	}
	if available != nil {
		m.appsAvailable = *available
	}
}
