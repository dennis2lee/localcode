// Package client is the HTTP+SSE client the TUI (and, in principle, any
// other client) uses to talk to the core daemon. It holds no conversation
// state itself — the daemon is the source of truth; this just translates
// Go calls into HTTP requests and SSE event streams.
package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"localcode/internal/agent"
	"localcode/internal/events"
	"localcode/internal/session"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New(baseURL string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), HTTP: http.DefaultClient}
}

func (c *Client) doJSON(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		var apiErr struct {
			Error string `json:"error"`
			Held  string `json:"held"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&apiErr)
		msg := fmt.Sprintf("%s %s: %d", method, path, resp.StatusCode)
		if apiErr.Error != "" {
			msg += ": " + apiErr.Error
		}
		return &StatusError{Status: resp.StatusCode, Message: msg, Held: apiErr.Held}
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			if errors.Is(err, io.EOF) {
				return errEmptyBody
			}
			return err
		}
	}
	return nil
}

// errEmptyBody is a 2xx answer with nothing in it where a body was read.
// Its own error, so a caller can tell it from a connection closed before
// any answer, which comes back from the transport as an EOF too.
var errEmptyBody = errors.New("empty response body")

// StatusError is a non-2xx API response, keeping the HTTP status
// inspectable so callers can branch on it (409 busy, say) without
// matching substrings of the message.
type StatusError struct {
	Status  int
	Message string
	// Held names the command the daemon refused to hand to a running
	// turn, or "". It is what tells this 409 from the ordinary one,
	// which means the opposite: an ordinary 409 is "a turn is running,
	// send this again when it ends", and answering both the same way is
	// how "/clear" typed during a long turn vanished and arrived later.
	Held string
}

func (e *StatusError) Error() string { return e.Message }

// IsHeld reports whether err is the daemon refusing a command that must
// not be handed to a running turn. It has to be shown, never queued.
func IsHeld(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status == http.StatusConflict && se.Held != ""
}

// IsNotPending reports whether err is the daemon saying the question an
// answer was for is not waiting on one: answered already, or left in the
// log by a turn that ended without resolving it.
func IsNotPending(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status == http.StatusNotFound
}

// IsBusy reports whether err is the daemon refusing a message because the
// session already has a turn in flight — the one error a client should
// queue-and-retry rather than surface.
func IsBusy(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status == http.StatusConflict && se.Held == ""
}

func (c *Client) CreateSession(ctx context.Context, agentName string) (session.Session, error) {
	var sess session.Session
	err := c.doJSON(ctx, http.MethodPost, "/api/sessions", map[string]string{"agent": agentName}, &sess)
	return sess, err
}

// ListSessions returns every top-level (visible) session, newest first,
// so a caller can offer the user a choice to resume one instead of
// always creating a new session.
func (c *Client) ListSessions(ctx context.Context) ([]session.Session, error) {
	var out []session.Session
	err := c.doJSON(ctx, http.MethodGet, "/api/sessions", nil, &out)
	return out, err
}

// SessionBusy reports whether the daemon is running a turn in a session
// now, and whether it knows the session at all. Read off the session
// list, which is where the daemon says it: the session record itself
// has no such field, because busy is the daemon's state and not the
// conversation's.
func (c *Client) SessionBusy(ctx context.Context, sessionID string) (busy, found bool, err error) {
	var out []struct {
		ID   string `json:"id"`
		Busy bool   `json:"busy"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/sessions", nil, &out); err != nil {
		return false, false, err
	}
	for _, s := range out {
		if s.ID == sessionID {
			return s.Busy, true, nil
		}
	}
	return false, false, nil
}

// AgentInfo is one configured agent, as offered by the daemon's agent
// picker (GET /api/agents) — enough to build a Tab-cycle or dropdown
// without exposing that agent's system prompt or tool restrictions. Model
// is the underlying model ID its profile resolves to (e.g.
// "us.anthropic.claude-sonnet-4-6"), for display next to the agent name.
type AgentInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Model       string `json:"model,omitempty"`
}

// ListAgents returns every agent configured on the daemon, sorted by name.
func (c *Client) ListAgents(ctx context.Context) ([]AgentInfo, error) {
	var out []AgentInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/agents", nil, &out)
	return out, err
}

// SwitchAgent changes which agent sessionID sends future messages as.
// Conversation history is untouched — only the model/system prompt/tool
// scope used for the next message changes. This is what backs Tab-cycling
// between e.g. "plan" and "build" mid-conversation.
func (c *Client) SwitchAgent(ctx context.Context, sessionID, agentName string) (session.Session, error) {
	var sess session.Session
	err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/agent", map[string]string{"agent": agentName}, &sess)
	return sess, err
}

// RenameSession sets sessionID's cosmetic Title (session picker display
// only — resolution/resumption is always by ID).
func (c *Client) RenameSession(ctx context.Context, sessionID, title string) (session.Session, error) {
	var sess session.Session
	err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/rename", map[string]string{"title": title}, &sess)
	return sess, err
}

// ForkSession copies sessionID into a new top-level conversation holding
// everything this one has so far, and returns it. What the Web UI's fork
// button does; here so the terminal can do it too.
func (c *Client) ForkSession(ctx context.Context, sessionID string) (session.Session, error) {
	var sess session.Session
	err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/fork", nil, &sess)
	return sess, err
}

// NewSessionFn adapts CreateSession to the one-return shape the TUI's
// call helper takes. The default agent, since a conversation started
// because the last one was archived has no reason to be anything else.
func (c *Client) NewSessionFn() func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		sess, err := c.CreateSession(ctx, "")
		return sess.ID, err
	}
}

// ListArchivedSessions is the other half of the session list: the
// conversations that have been put away. Same endpoint and same row shape
// as ListSessions, told apart by the query, so a client cannot end up with
// two ideas of what a session is.
func (c *Client) ListArchivedSessions(ctx context.Context) ([]session.Session, error) {
	var out []session.Session
	err := c.doJSON(ctx, http.MethodGet, "/api/sessions?archived=1", nil, &out)
	return out, err
}

// EffortView is how hard the model is asked to think in one
// conversation, on the model it is on, plus the levels that model tells
// apart. Mirrors agent.EffortView.
type EffortView struct {
	Model  string   `json:"model"`
	Agent  string   `json:"agent"`
	Level  string   `json:"level"`
	Source string   `json:"source"`
	Levels []string `json:"levels"`
	Note   string   `json:"note"`
}

// SessionUsage is what a conversation and every session below it spent.
func (c *Client) SessionUsage(ctx context.Context, sessionID string) (agent.UsageSummary, error) {
	var out agent.UsageSummary
	err := c.doJSON(ctx, http.MethodGet, "/api/sessions/"+sessionID+"/usage", nil, &out)
	return out, err
}

// GetEffort reads the level in force for a conversation.
func (c *Client) GetEffort(ctx context.Context, sessionID string) (EffortView, error) {
	var out EffortView
	err := c.doJSON(ctx, http.MethodGet, "/api/sessions/"+sessionID+"/effort", nil, &out)
	return out, err
}

// SetEffort records a level for the model this conversation is on, or
// clears it with "" so the profile's answer applies again.
func (c *Client) SetEffort(ctx context.Context, sessionID, level string) (EffortView, error) {
	var out EffortView
	err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/effort",
		map[string]string{"level": level}, &out)
	return out, err
}

// ModelChoice is one profile a conversation could answer on. Mirrors
// agent.ModelChoice.
type ModelChoice struct {
	Profile  string `json:"profile"`
	Model    string `json:"model"`
	Provider string `json:"provider"`
	Current  bool   `json:"current,omitempty"`
}

// ModelView is which model a conversation answers on, apart from which
// agent is answering, plus everything this config can reach. Mirrors
// agent.ModelView.
type ModelView struct {
	Agent    string        `json:"agent"`
	Profile  string        `json:"profile"`
	Model    string        `json:"model"`
	Provider string        `json:"provider"`
	Source   string        `json:"source"`
	Choices  []ModelChoice `json:"choices"`
}

// GetModel reads which model a conversation answers on, and what this
// config could reach instead.
func (c *Client) GetModel(ctx context.Context, sessionID string) (ModelView, error) {
	var out ModelView
	err := c.doJSON(ctx, http.MethodGet, "/api/sessions/"+sessionID+"/model", nil, &out)
	return out, err
}

// SetModel points a conversation at one of the config's profiles, or
// clears the choice with "" so the agent's own applies again.
func (c *Client) SetModel(ctx context.Context, sessionID, profile string) (ModelView, error) {
	var out ModelView
	err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/model",
		map[string]string{"profile": profile}, &out)
	return out, err
}

// ArchiveSession puts a conversation away. Everything it had is kept and
// RetrieveSession brings it back; what changes is that it leaves the list
// and nothing new starts in it.
//
// Refused with a conflict error while a turn, a background task or a
// scheduled run is going in it. The error names what is running, because
// the answer is to wait for it or cancel it.
func (c *Client) ArchiveSession(ctx context.Context, sessionID string) (*session.Session, error) {
	var out session.Session
	if err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/archive", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RetrieveSession brings an archived conversation back into the list.
func (c *Client) RetrieveSession(ctx context.Context, sessionID string) (*session.Session, error) {
	var out session.Session
	if err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/retrieve", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteSession removes sessionID (and its persisted log, if any)
// entirely. Fails with a conflict error if the session has a turn in
// progress.
func (c *Client) DeleteSession(ctx context.Context, sessionID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/sessions/"+sessionID, nil, nil)
}

// DeleteAllSessions removes every session on the daemon — visible sessions
// and background-task children alike. Fails with a conflict error if any
// session has a turn in progress (nothing is deleted in that case).
func (c *Client) DeleteAllSessions(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/sessions", nil, nil)
}

// CommandInfo is one loaded custom slash command, as offered by the
// daemon's GET /api/commands — for a /help listing or autocomplete.
// Running the command still goes through SendMessage like any other text.
type CommandInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// ListCommands returns every custom command loaded on the daemon, sorted
// by name.
func (c *Client) ListCommands(ctx context.Context) ([]CommandInfo, error) {
	var out []CommandInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/commands", nil, &out)
	return out, err
}

// SkillInfo is one installed skill, as offered by the daemon's
// GET /api/skills, for a listing or for completing "/<skill name>".
// Invoking a skill still goes through SendMessage like any other text.
type SkillInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// ListSkills returns every skill installed on the daemon, sorted by name.
func (c *Client) ListSkills(ctx context.Context) ([]SkillInfo, error) {
	var out []SkillInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/skills", nil, &out)
	return out, err
}

// SlashCommandInfo is one command the daemon answers itself, from
// GET /api/slash-commands. Clients use it to complete "/<name>" without
// keeping their own copy of the list.
type SlashCommandInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Usage is the argument form, so a client can render help without
	// keeping a paragraph of its own. See agent.SlashCommand.
	Usage string `json:"usage,omitempty"`
}

// ListSlashCommands returns the daemon's own slash commands.
func (c *Client) ListSlashCommands(ctx context.Context) ([]SlashCommandInfo, error) {
	var out []SlashCommandInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/slash-commands", nil, &out)
	return out, err
}

// Version returns the version string of the daemon this client is
// attached to — not necessarily the local binary's own version, since a
// TUI can be pointed at a remote daemon via --server.
func (c *Client) Version(ctx context.Context) (string, error) {
	var out struct {
		Version string `json:"version"`
	}
	err := c.doJSON(ctx, http.MethodGet, "/api/version", nil, &out)
	return out.Version, err
}

// Settings is the daemon's current live "/config" settings, the part of
// GET /api/settings a Go client reads.
type Settings struct {
	AutoCompactEnabled bool `json:"auto_compact_enabled"`
	ShowTPS            bool `json:"show_tps"`
	// ShowThinking is whether reasoning is drawn. A pointer, because a
	// daemon older than the key answers without it, and a plain false
	// would read that as "hide".
	ShowThinking *bool `json:"show_thinking,omitempty"`
	// Apps is the apps setting, and AppsAvailable whether the daemon can
	// reach its computer's windows. A client polls a conversation's apps
	// while both are true.
	Apps          bool `json:"apps,omitempty"`
	AppsAvailable bool `json:"apps_available,omitempty"`
}

// GetSettings fetches the daemon's current process-global settings — for
// a client that just opened to know the current state without waiting for
// a settings.changed event.
func (c *Client) GetSettings(ctx context.Context) (Settings, error) {
	var out Settings
	err := c.doJSON(ctx, http.MethodGet, "/api/settings", nil, &out)
	return out, err
}

// AppWindow is one top-level window on the daemon's computer, as the apps
// picker lists it (GET /api/apps/windows). The JSON of appctl.Window.
type AppWindow struct {
	// Token names this exact window for ConnectApp. Signed by the
	// daemon, and good only while the window is the same one.
	Token  string `json:"token"`
	Handle uint64 `json:"handle,omitempty"`
	PID    uint32 `json:"pid,omitempty"`
	// Exe is the image name (notepad.exe), Path the full image path.
	Exe   string `json:"exe"`
	Path  string `json:"path,omitempty"`
	Title string `json:"title"`
	Class string `json:"class,omitempty"`
	// Minimized: the window is minimized now.
	Minimized bool `json:"minimized,omitempty"`
	// Refused is why the window cannot be connected; empty when it can.
	Refused string `json:"refused,omitempty"`
	// Warn is what the person should know before connecting it.
	Warn    string `json:"warn,omitempty"`
	Browser bool   `json:"browser,omitempty"`
}

// App is one window connected to a conversation: what the connect call
// answers with, and one row of the conversation's apps.
type App struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Exe   string `json:"exe"`
	Path  string `json:"path,omitempty"`
	// State is connected or ended, or a word for a state between
	// (locked, not responding); Ended says why one ended.
	State string `json:"state,omitempty"`
	Ended string `json:"ended,omitempty"`
	Held  bool   `json:"held,omitempty"`
}

// AppsState is a conversation's apps as the daemon has them now (GET
// /api/sessions/{id}/apps). Asking is also what tells the daemon a client
// shows the conversation, which is when the model is offered the apps
// tool.
type AppsState struct {
	Available bool     `json:"available"`
	Reason    string   `json:"reason,omitempty"`
	Apps      []App    `json:"apps"`
	Held      []string `json:"held,omitempty"`
}

// ListAppWindows lists the windows on the daemon's computer a person can
// connect, the ones it refuses included, each with its reason.
//
// Read either as the list itself or as {"windows": [...]}, so a daemon
// that wraps the list later is still read.
func (c *Client) ListAppWindows(ctx context.Context) ([]AppWindow, error) {
	var raw json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, "/api/apps/windows", nil, &raw); err != nil {
		return nil, err
	}
	var list []AppWindow
	if err := json.Unmarshal(raw, &list); err == nil {
		return list, nil
	}
	var wrapped struct {
		Windows []AppWindow `json:"windows"`
	}
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return nil, fmt.Errorf("read the window list: %w", err)
	}
	return wrapped.Windows, nil
}

// ConnectApp connects the window token names to a conversation. Only the
// person may: the daemon refuses unless a key or a click at its computer
// came just before, so this is called from a key the person pressed.
func (c *Client) ConnectApp(ctx context.Context, sessionID, token string) (App, error) {
	var out App
	err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+url.PathEscape(sessionID)+"/apps/connect",
		map[string]string{"token": token}, &out)
	if errors.Is(err, errEmptyBody) {
		return out, nil
	}
	return out, err
}

// SessionApps reads a conversation's apps.
func (c *Client) SessionApps(ctx context.Context, sessionID string) (AppsState, error) {
	var out AppsState
	err := c.doJSON(ctx, http.MethodGet, "/api/sessions/"+url.PathEscape(sessionID)+"/apps", nil, &out)
	return out, err
}

// ListMCPServers returns the names of every MCP server currently
// connected to the daemon (empty if none are configured).
//
// The endpoint returns a state object per server, not a bare name, so
// decoding straight into []string could never succeed — nothing called
// this, which is the only reason it went unnoticed.
func (c *Client) ListMCPServers(ctx context.Context) ([]string, error) {
	var states []struct {
		Name string `json:"name"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/mcp-servers", nil, &states); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(states))
	for _, s := range states {
		names = append(names, s.Name)
	}
	return names, nil
}

// UploadFile uploads a file's contents to sessionID (drag-and-drop
// attachments), returning its absolute path on the daemon's machine — the
// caller then splices a reference to that path into the next chat
// message so the model can read it with its own file tools.
func (c *Client) UploadFile(ctx context.Context, sessionID, filename string, data io.Reader) (string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("build multipart form: %w", err)
	}
	if _, err := io.Copy(part, data); err != nil {
		return "", fmt.Errorf("copy file data: %w", err)
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("close multipart form: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/sessions/"+sessionID+"/uploads", &buf)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		var apiErr struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&apiErr)
		return "", fmt.Errorf("upload %s: %d: %s", sessionID, resp.StatusCode, apiErr.Error)
	}

	var out struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	return out.Path, nil
}

// Receipt is the daemon's answer to a message it took.
type Receipt struct {
	// Status is "accepted" (a turn starts for it) or "injected" (handed
	// to the turn running).
	Status string
	// Seq is the log's last seq at the moment the daemon took the
	// message, when HasSeq. A turn end with a larger seq was written
	// after that, and a stop that drops the message is one of those; a
	// turn end at or below it came first. An older daemon sends none.
	Seq    uint64
	HasSeq bool
}

// SendMessage posts a prompt, and says what the daemon did with it.
func (c *Client) SendMessage(ctx context.Context, sessionID, text string) (Receipt, error) {
	var out struct {
		Status string  `json:"status"`
		Seq    *uint64 `json:"seq"`
	}
	// An empty body is a message taken with nothing said about it.
	if err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/messages", map[string]string{"text": text}, &out); err != nil && !errors.Is(err, errEmptyBody) {
		return Receipt{}, err
	}
	r := Receipt{Status: out.Status}
	if out.Seq != nil {
		r.Seq, r.HasSeq = *out.Seq, true
	}
	return r, nil
}

// ResolvePermission answers a pending permission request. scope is one of
// "" or "once" (this call only), "session" (don't ask again this
// session), or "always" (don't ask again ever — writes a rule to
// config.json server-side).
func (c *Client) ResolvePermission(ctx context.Context, sessionID, permID string, allow bool, scope string) error {
	path := fmt.Sprintf("/api/sessions/%s/permissions/%s", sessionID, permID)
	return c.doJSON(ctx, http.MethodPost, path, map[string]any{"allow": allow, "scope": scope}, nil)
}

// AnswerQuestion replies to a mid-turn question from the model.
func (c *Client) AnswerQuestion(ctx context.Context, sessionID, askID, answer string) error {
	path := fmt.Sprintf("/api/sessions/%s/input/%s", sessionID, askID)
	return c.doJSON(ctx, http.MethodPost, path, map[string]any{"answer": answer}, nil)
}

// CancelTurn stops the turn currently running for a session. Cancelling
// an idle session is a no-op, not an error.
func (c *Client) CancelTurn(ctx context.Context, sessionID string) error {
	path := fmt.Sprintf("/api/sessions/%s/cancel", sessionID)
	return c.doJSON(ctx, http.MethodPost, path, map[string]string{}, nil)
}

// DetachChild lets go of the synchronous sub-agents blocking a
// conversation and names them, or reports that there was none.
func (c *Client) DetachChild(ctx context.Context, sessionID string) ([]string, bool, error) {
	var out struct {
		Detached bool     `json:"detached"`
		TaskID   string   `json:"task_id"`
		TaskIDs  []string `json:"task_ids"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/detach", nil, &out)
	ids := out.TaskIDs
	if len(ids) == 0 && out.TaskID != "" {
		// A daemon from before task_ids, which let go of one at a time.
		ids = []string{out.TaskID}
	}
	return ids, out.Detached, err
}

func (c *Client) SpawnTask(ctx context.Context, sessionID, agentName, prompt string) (string, error) {
	var out struct {
		TaskID string `json:"task_id"`
	}
	body := map[string]string{"agent": agentName, "prompt": prompt}
	err := c.doJSON(ctx, http.MethodPost, "/api/sessions/"+sessionID+"/tasks", body, &out)
	return out.TaskID, err
}

func (c *Client) ListTasks(ctx context.Context, sessionID string) ([]agent.SessionSummary, error) {
	var out []agent.SessionSummary
	err := c.doJSON(ctx, http.MethodGet, "/api/sessions/"+sessionID+"/tasks", nil, &out)
	return out, err
}

// TaskOutput returns everything taskID's model has produced so far —
// readable mid-run, since a task is just a session with an event log.
func (c *Client) TaskOutput(ctx context.Context, taskID string) (string, error) {
	var out struct {
		Output string `json:"output"`
	}
	err := c.doJSON(ctx, http.MethodGet, "/api/tasks/"+taskID+"/output", nil, &out)
	return out.Output, err
}

func (c *Client) CancelTask(ctx context.Context, taskID string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/tasks/"+taskID+"/cancel", map[string]string{}, nil)
}

// StreamEvents follows a session's event stream for as long as ctx lives,
// reconnecting whenever the connection ends and resuming from the last
// seq it saw, so no event is missed and none is delivered twice.
//
// Reconnecting is not a nicety. The daemon deliberately ends a stream
// that has fallen behind — see session.Store.Subscribe — because the
// alternative is silently skipping events, and every event is a piece of
// the model's reply. A client that treats the end of the stream as the
// end of the conversation shows a reply that stops halfway and a turn
// that never finishes.
func (c *Client) StreamEvents(ctx context.Context, sessionID string, since uint64) <-chan events.Event {
	return c.streamEvents(ctx, sessionID, since, false)
}

// TypeReconnected marks the moment a followed stream came back after it
// had ended or failed to open. It is the client's own event, never the
// daemon's: Seq 0, no data, delivered in order just before the first
// event the new connection brings. Declared here rather than in package
// events because nothing on the wire ever carries it.
const TypeReconnected events.Type = "client.reconnected"

// StreamEventsMarkingReconnects is StreamEvents with one addition: every
// time the stream comes back after it had ended or failed to open, it
// delivers a TypeReconnected event first. That is the one moment a
// client can know the daemon behind the stream may be a different
// process, one that never ran the turn the client was waiting on. See
// the TUI's lost-turn check.
func (c *Client) StreamEventsMarkingReconnects(ctx context.Context, sessionID string, since uint64) <-chan events.Event {
	return c.streamEvents(ctx, sessionID, since, true)
}

func (c *Client) streamEvents(ctx context.Context, sessionID string, since uint64, mark bool) <-chan events.Event {
	out := make(chan events.Event, 256)
	go func() {
		defer close(out)
		last := since
		// interrupted is whether the stream has ended or failed since
		// it was first opened: a connection that opens after that is a
		// reconnect.
		interrupted := false
		for {
			ch, err := c.SubscribeEvents(ctx, sessionID, last)
			if err == nil && mark && interrupted {
				select {
				case out <- events.Event{Type: TypeReconnected}:
				case <-ctx.Done():
					return
				}
			}
			if err == nil {
				for ev := range ch {
					if ev.Seq > 0 {
						last = ev.Seq
					}
					select {
					case out <- ev:
					case <-ctx.Done():
						return
					}
				}
			}
			// Either the connection failed to open or it ended. Both are
			// retried: a daemon that is briefly down comes back, and a
			// stream the daemon dropped is exactly the case this exists
			// for. The pause keeps a hard-down daemon from becoming a
			// spin loop.
			interrupted = true
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}()
	return out
}

// SubscribeEvents opens one SSE connection to the session's event stream
// starting after `since`, and returns a channel of decoded events. The
// channel closes when the context is cancelled or the connection ends.
// Prefer StreamEvents, which reconnects and resumes; this is the single
// attempt underneath it.
func (c *Client) SubscribeEvents(ctx context.Context, sessionID string, since uint64) (<-chan events.Event, error) {
	url := fmt.Sprintf("%s/api/sessions/%s/events?since=%d", c.BaseURL, sessionID, since)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect events stream: %w", err)
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, fmt.Errorf("events stream returned %d", resp.StatusCode)
	}

	out := make(chan events.Event, 64)
	go func() {
		defer close(out)
		defer resp.Body.Close()

		// A Reader, not a Scanner, because one event has no length limit
		// worth choosing.
		//
		// This was a Scanner capped at 1MB, and nothing truncates tool
		// output anywhere in internal/tools — so a single `cat` of a
		// large file put a longer-than-1MB line on the wire. Scan then
		// stopped and returned false, which is indistinguishable from a
		// clean EOF without checking Err(), which nothing did. The stream
		// closed, StreamEvents reconnected a second later from the seq
		// *before* the oversized event, the daemon replayed that same
		// event, and it failed again — once a second, forever. The TUI
		// stopped updating at that point and a restart did not clear it,
		// since resume starts at seq 0 and meets the same event on the
		// way back. The browser was unaffected, EventSource having no
		// such cap, so it presented as "the TUI hangs on big output".
		reader := bufio.NewReader(resp.Body)
		for {
			line, err := reader.ReadString('\n')
			// ReadString returns what it has along with the error, so a
			// final line with no trailing newline is still processed.
			if line != "" {
				line = strings.TrimRight(line, "\r\n")
				if data, ok := strings.CutPrefix(line, "data: "); ok {
					var ev events.Event
					if jsonErr := json.Unmarshal([]byte(data), &ev); jsonErr == nil {
						select {
						case out <- ev:
						case <-ctx.Done():
							return
						}
					}
				}
			}
			if err != nil {
				return
			}
		}
	}()

	return out, nil
}
