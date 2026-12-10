package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"localcode/internal/config"
	"localcode/internal/sshterm"
	"localcode/internal/tools"
)

// The model working in SSH connections, shown in the SSH panel of the
// desktop window and the Web UI, where the person watches, types, holds
// a terminal, and answers what only they may answer: host keys,
// passwords, passphrases.
//
// Offered while the ssh setting is on, in a turn somebody can answer
// (not a scheduled one: a password question there would wait for
// nobody). Unlike the browser it does not need the panel on screen: a
// connection the model is working in should not vanish because the person
// looked at another conversation.
//
// It asks inside Execute rather than through the registry's gate, under
// three rule names: ssh_connect for where a connection goes, ssh for a
// command (resolved as a bash line is), and ssh_input for typed text and
// keys, asked every time. Asking there is what lets it look at the
// terminal again after the answer: a person who typed in it while the
// question was open has changed what the approval was for.

// SSHToolName is the tool's name.
const SSHToolName = config.SSHToolName

// sshOffered reports whether this turn is offered the ssh tool.
func (l *Loop) sshOffered(ctx context.Context) bool {
	if l.Config == nil || !l.Config.SSHLive() || l.SSH == nil || Unattended(ctx) || launchedUnattended(ctx) {
		return false
	}
	id, ok := SessionIDFromContext(ctx)
	if !ok {
		return false
	}
	scope, ok := l.sshScope(id)
	// A task's terminals end with the turn the task manager started (see
	// withTaskTurn): a turn started in its session another way is not
	// offered ssh.
	return ok && (scope.owner == "" || taskTurn(ctx) == id)
}

// sshScope is where session id's SSH terminals are. A conversation's are
// in its own panel. A task's (a sub-agent, a background task, an
// orchestration stage, at any depth) are in the panel of the
// conversation at the top of its chain of parents, owned by the task:
// no panel shows a task's own session, and the conversation's terminals
// are another worker's screen. False when that chain cannot be followed
// to its top.
func (l *Loop) sshScope(id string) (termScope, bool) {
	if l.Store == nil {
		return termScope{panel: id}, true
	}
	sess, err := l.Store.Get(id)
	if err != nil || sess.ParentID == "" {
		return termScope{panel: id}, true
	}
	seen := map[string]bool{id: true}
	at := sess.ParentID
	for range maxParentWalk {
		if seen[at] {
			return termScope{}, false
		}
		seen[at] = true
		up, err := l.Store.Get(at)
		if err != nil {
			return termScope{}, false
		}
		if up.ParentID == "" {
			return termScope{panel: at, owner: id}, true
		}
		at = up.ParentID
	}
	return termScope{}, false
}

// termScope is where a turn's terminals are, and whose: the conversation
// whose panel shows them, and the task that opened them ("" for the
// conversation's own model, and for the person).
type termScope struct {
	panel string
	owner string
}

// SSHTool drives the conversation's SSH terminals.
type SSHTool struct {
	termTool
}

// NewSSHTool returns the tool.
func NewSSHTool(loop *Loop) SSHTool { return SSHTool{termTool{loop: loop, kind: &sshKind}} }

// termKind is what differs between the two tools that work in terminals
// shown in a panel: the ssh tool and the powershell tool. Everything an
// action does once it has a terminal is the same code (termTool).
type termKind struct {
	// tool is the tool's name, and the rule name its commands are
	// decided under.
	tool string
	// input is the rule name typed text and keys are asked under.
	input string
	// panel is where the person sees the terminals, as a refusal names it.
	panel string
	// manager is the loop's manager of these terminals.
	manager func(*Loop) *sshterm.Manager
	// posix is whether a terminal's shell splits a line as bash does.
	posix func(sshterm.Info) bool
	// where names a terminal in a question to the person.
	where func(sshterm.Info) string
}

var sshKind = termKind{
	tool:    config.SSHToolName,
	input:   config.SSHInputToolName,
	panel:   "SSH panel",
	manager: func(l *Loop) *sshterm.Manager { return l.SSH },
	posix:   remotePOSIX,
	where:   func(i sshterm.Info) string { return "ssh " + i.Target },
}

// termTool is the actions a terminal tool shares.
type termTool struct {
	loop *Loop
	kind *termKind
}

func (t termTool) manager() *sshterm.Manager { return t.kind.manager(t.loop) }

func (SSHTool) Name() string { return SSHToolName }

func (SSHTool) Description() string {
	return `Work on other machines over SSH, in terminals shown to the user in the SSH panel of the app. The user sees the same screen and can type in it too. A terminal stays connected for as long as this conversation exists in the running app, between your turns, so a shell keeps its directory, variables and running programs.

Actions:
- connect {host, user?, port?}: open a connection and its shell. host may be an alias from the user's ~/.ssh/config. Host keys, passwords and passphrases are answered by the user in the panel; the call waits for them. Returns the terminal's id (t1, t2, ...).
- run {command, terminal?, timeout?}: type a one-line command and Enter, and wait until it finishes (timeout in seconds, default 120, at most 600). Returns its output and exit status. A command still running at the timeout keeps running: use wait, read, or key ctrl+c.
- type {text, enter?, terminal?}: type text into whatever runs in the terminal (an editor, a REPL, a program's question, a nested shell such as sudo -i), then Enter when enter is true. At the shell's own prompt, commands go through run: type there takes no line end, and key only line-editing keys.
- key {keys, terminal?}: press keys, space-separated: "ctrl+c", "Enter", "Escape", "Up", "Tab", "q", "ctrl+d", "F1".
- read {terminal?, scrollback?}: the screen as text, and up to scrollback earlier lines.
- wait {terminal?, seconds?, for?}: wait until text for is on the screen, or the running command finishes (default 10 seconds, at most 300).
- list: this conversation's terminals and their state.
- close {terminal}: end a connection you opened.

terminal defaults to the one you used or connected last.

A task (a sub-agent or a background task) connects terminals of its own, in the SSH panel of the conversation that started it, and sees and uses only those; they end when the task ends. In that conversation, list shows a task's terminals too: read and wait work in them, input does not.

Never ask the user for a password, passphrase or one-time code in the conversation, and never type one: when a command waits for one, tell the user to type it in the SSH panel. When the user is typing in a terminal or holds it, your input there is refused; say what you need and wait. In a shell where run reports exit statuses, history expansion is off: "!" and "^" are typed as they are.`
}

func (SSHTool) InputSchema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{
"action":{"type":"string","enum":["connect","run","type","key","read","wait","list","close"]},
"host":{"type":"string","description":"connect: a host name, address, or ~/.ssh/config alias; user@host and host:port are read too"},
"user":{"type":"string"},
"port":{"type":"integer"},
"terminal":{"type":"string","description":"a terminal id such as t1; the last one used when left out"},
"command":{"type":"string"},
"timeout":{"type":"integer","description":"run: seconds to wait, default 120, at most 600"},
"text":{"type":"string"},
"enter":{"type":"boolean"},
"keys":{"type":"string"},
"scrollback":{"type":"integer","description":"read: earlier lines to include, at most 500"},
"seconds":{"type":"number"},
"for":{"type":"string","description":"wait: text to wait for on the screen"}
},"required":["action"]}`)
}

// RequiresPermission is false: the tool asks inside Execute, with the
// subject each action has (see the file comment). A deny rule for "ssh"
// with no subject ("*") still refuses every call at the gate.
func (SSHTool) RequiresPermission(json.RawMessage) bool { return false }

type sshInput struct {
	Action     string  `json:"action"`
	Host       string  `json:"host"`
	User       string  `json:"user"`
	Port       int     `json:"port"`
	Terminal   string  `json:"terminal"`
	Command    string  `json:"command"`
	Timeout    int     `json:"timeout"`
	Text       string  `json:"text"`
	Enter      bool    `json:"enter"`
	Keys       string  `json:"keys"`
	Scrollback int     `json:"scrollback"`
	Seconds    float64 `json:"seconds"`
	For        string  `json:"for"`
}

func (SSHTool) Describe(input json.RawMessage) string {
	var in sshInput
	_ = json.Unmarshal(input, &in)
	switch in.Action {
	case "connect":
		return "ssh: connect to " + in.Host
	case "run":
		return "ssh: run " + in.Command
	default:
		return "ssh: " + in.Action
	}
}

func sshError(format string, args ...any) tools.Result {
	return tools.Result{Content: fmt.Sprintf(format, args...), IsError: true}
}

func sshRefused(err error) tools.Result {
	return tools.Result{Content: err.Error(), IsError: true, Refused: true}
}

func (t SSHTool) Execute(ctx context.Context, input json.RawMessage) tools.Result {
	var in sshInput
	if err := json.Unmarshal(input, &in); err != nil {
		return sshError("invalid input: %v", err)
	}
	sessionID, ok := SessionIDFromContext(ctx)
	if !ok {
		return sshError("ssh has no conversation to belong to")
	}
	if t.loop == nil || !t.loop.sshOffered(ctx) {
		return tools.Result{Content: "ssh is not available: it is off, or this turn has nobody to answer its questions", IsError: true, Refused: true}
	}
	scope, ok := t.loop.sshScope(sessionID)
	if !ok {
		return tools.Result{Content: "ssh is not available: the conversation that started this task cannot be found", IsError: true, Refused: true}
	}
	switch in.Action {
	case "connect":
		return t.connect(ctx, scope, in)
	case "list":
		return t.list(scope)
	}
	term := t.terminal(scope, in.Terminal)
	if term == nil {
		switch {
		case in.Terminal != "" && scope.owner != "":
			return sshError("no terminal %q of this task; a task works only in terminals it opened (connect opens one); list shows them", in.Terminal)
		case in.Terminal != "":
			return sshError("no terminal %q in this conversation; list shows them", in.Terminal)
		case scope.owner != "":
			return sshError("this task has no SSH terminal; connect first")
		}
		return sshError("this conversation has no SSH terminal; connect first")
	}
	if term.Owner != scope.owner {
		// Only the conversation's own model reaches here (a task sees only
		// its own): the terminal is a task's, which may be typing in it.
		switch in.Action {
		case "run", "type", "key", "close":
			return tools.Result{Content: fmt.Sprintf("terminal %s was opened by task %s and is its to type in: read and wait work there, run, type, key and close do not. Connect a terminal of your own instead.", term.ID, term.Owner), IsError: true, Refused: true}
		}
	}
	if refusal := t.hostDenied(term); refusal != "" {
		return tools.Result{Content: refusal, IsError: true, Refused: true}
	}
	switch in.Action {
	case "run":
		return t.run(ctx, term, in)
	case "type":
		return t.typeText(ctx, term, in)
	case "key":
		return t.key(ctx, term, in)
	case "read":
		n := max(0, min(500, in.Scrollback))
		r, err := term.Read(n, true)
		if err != nil {
			return sshRefused(err)
		}
		return tools.Result{Content: t.kind.formatRead(r)}
	case "wait":
		return t.wait(ctx, term, in)
	case "close":
		return t.close(scope, term)
	}
	return sshError("unknown action %q", in.Action)
}

// terminal is the terminal id, or the scope's default, among those the
// scope may see: a task sees only the ones it opened.
func (t termTool) terminal(s termScope, id string) *sshterm.Terminal {
	m := t.manager()
	if id == "" {
		return m.DefaultFor(s.panel, s.owner)
	}
	term := m.Get(s.panel, id)
	if term != nil && s.owner != "" && term.Owner != s.owner {
		return nil
	}
	return term
}

// SSHConnectSubject is connectSubject, for the daemon's check just before
// a connection is made.
func SSHConnectSubject(r sshterm.Route) string { return connectSubject(r) }

// connectSubject is what ssh_connect rules match: the alias asked for
// when it is not the host itself, the target as user@host:port, and each
// jump host, so a rule names a host by either name.
func connectSubject(r sshterm.Route) string {
	var b strings.Builder
	if !strings.EqualFold(r.Asked.Host, r.Target.Host) {
		b.WriteString(r.Asked.Host + " ")
	}
	b.WriteString(r.Target.String())
	for i, h := range r.Hops {
		if i == 0 {
			b.WriteString(" via ")
		} else {
			b.WriteString(",")
		}
		b.WriteString(h.String())
	}
	return b.String()
}

// hostDenied is the refusal for a terminal whose host a deny rule for
// ssh_connect covers, whoever opened it: the rule keeps the model off
// that host, including through a connection the person made.
func (t SSHTool) hostDenied(term *sshterm.Terminal) string {
	if t.loop.Config == nil {
		return ""
	}
	r, err := t.loop.SSH.RouteTo(term.Spec)
	if err != nil {
		return ""
	}
	if t.loop.Config.DeniedAnywhere(config.SSHConnectToolName, connectSubject(r)) {
		return fmt.Sprintf("terminal %s is on %s, which a permission rule for %q denies", term.ID, r.Target.Host, config.SSHConnectToolName)
	}
	return ""
}

// printableHost refuses a host name that is not printable ASCII, so the
// question shown to the person says exactly what will be connected to.
func printableHost(s string) error {
	for _, r := range s {
		if r > unicode.MaxASCII || !unicode.IsPrint(r) || unicode.IsSpace(r) {
			return fmt.Errorf("%q: a host name is printable ASCII with no spaces (write an international name in its xn-- form)", s)
		}
	}
	return nil
}

func (t SSHTool) connect(ctx context.Context, s termScope, in sshInput) tools.Result {
	host := strings.TrimSpace(in.Host)
	if host == "" {
		return sshError("connect needs a host")
	}
	if err := printableHost(host + in.User); err != nil {
		return sshError("%v", err)
	}
	spec := host
	if in.User != "" && !strings.Contains(host, "@") {
		spec = in.User + "@" + spec
	}
	if in.Port != 0 {
		if strings.Contains(spec, ":") && !strings.HasPrefix(spec, "[") && strings.Count(spec, ":") == 1 {
			return sshError("give the port once: in host or in port")
		}
		if h := spec[strings.LastIndex(spec, "@")+1:]; strings.Count(h, ":") > 1 && !strings.HasPrefix(h, "[") {
			// A bare IPv6 address: the port goes after it in brackets,
			// or the port is read as part of the address.
			spec = spec[:len(spec)-len(h)] + "[" + h + "]"
		}
		spec += ":" + strconv.Itoa(in.Port)
	}
	route, err := t.loop.SSH.RouteTo(spec)
	if err != nil {
		return sshError("%v", err)
	}
	subject := connectSubject(route)
	describe := "ssh: connect to " + subject
	if ok, why := t.loop.Tools.PermitNamed(ctx, config.SSHConnectToolName, subject, describe, false); !ok {
		return tools.Result{Content: why, IsError: true, Refused: true}
	}
	term, err := t.loop.SSH.OpenOwned(s.panel, s.owner, spec, sshterm.ByModel, subject)
	if err != nil {
		return sshError("%v", err)
	}
	if err := term.WaitConnected(ctx); err != nil {
		if ctx.Err() != nil {
			t.loop.SSH.Remove(s.panel, term.ID, "the turn was stopped while connecting")
			return tools.CancelledResult()
		}
		return sshError("%s: %v", spec, err)
	}
	// The shell's first prompt, and its integration line, before the
	// first run: the screen returned is the one the model will type into.
	settle, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for settle.Err() == nil {
		info := term.Info()
		if info.Integrated || info.Shell != "" && info.Shell != "bash" && info.Shell != "zsh" {
			break
		}
		select {
		case <-term.Changed():
		case <-settle.Done():
		}
	}
	term.WaitPrompt(settle, 3*time.Second)
	r, err := term.Read(0, true)
	if err != nil {
		return tools.Result{Content: fmt.Sprintf("Connected: terminal %s, %s. %v", term.ID, term.Info().Target, err)}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Connected: terminal %s, %s (%s).\n", term.ID, r.Info.Target, r.Info.Server)
	b.WriteString(integrationNote(r.Info))
	b.WriteString("\n\n")
	b.WriteString(formatScreen(r))
	return tools.Result{Content: b.String()}
}

func integrationNote(i sshterm.Info) string {
	if i.Integrated {
		return fmt.Sprintf("The shell (%s) reports when each command ends, so run returns exit statuses.", i.Shell)
	}
	shell := i.Shell
	if shell == "" {
		shell = "the shell"
	}
	return fmt.Sprintf("%s does not report when a command ends (only bash and zsh do, through a line localcode typed into them), so run returns when output stops, with no exit status.", shell)
}

// remotePOSIX reports whether the terminal's shell splits a command line
// as bash does, which an allow rule decided segment by segment relies on.
func remotePOSIX(i sshterm.Info) bool {
	return i.Integrated && (i.Shell == "bash" || i.Shell == "zsh")
}

func (t termTool) run(ctx context.Context, term *sshterm.Terminal, in sshInput) tools.Result {
	if err := sshterm.CheckCommand(in.Command); err != nil {
		return sshError("%v", err)
	}
	timeout := 120 * time.Second
	if in.Timeout > 0 {
		timeout = time.Duration(min(in.Timeout, 600)) * time.Second
	}
	info := term.Info()
	gen := term.PersonGen()
	describe := fmt.Sprintf("%s (%s): run %s", t.kind.where(info), term.ID, in.Command)
	if t.kind.tool == config.SSHToolName {
		describe += "\nA grant for this command covers it on every host."
	}
	once := false
	if t.kind.tool == config.PowerShellToolName && t.loop.Config.PowerShellNeedsAPerson(ctx, in.Command) {
		// Asked even with skip_permissions on (see PowerShellNeedsAPerson),
		// and every time: an answer "for this session" would stand for
		// lines nobody read, which is what the question is for.
		ctx, once = tools.WithFirmAsk(ctx), true
		describe += "\nAsked although permission prompts are skipped, and every time: a deny rule is set for powershell, and this line is more than one plain command."
	}
	ok, why := t.loop.Tools.PermitNamed(config.WithRemoteShell(ctx, t.kind.posix(info)), t.kind.tool, in.Command, describe, once)
	if !ok {
		return tools.Result{Content: why, IsError: true, Refused: true}
	}
	res, err := term.Run(ctx, in.Command, timeout, gen)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return tools.CancelledResult()
		}
		return sshRefused(err)
	}
	return tools.Result{Content: formatRun(term.ID, res, timeout, t.kind.panel)}
}

func formatRun(id string, res sshterm.RunResult, timeout time.Duration, panel string) string {
	var b strings.Builder
	switch {
	case res.Ended != "":
		fmt.Fprintf(&b, "Terminal %s ended while the command ran: %s.", id, res.Ended)
	case res.Alt:
		b.WriteString("The command took over the screen (a full-screen program). Use read to see it, key to work it, and wait for it to end.")
	case res.Asking:
		b.WriteString("Output stopped at what may be a question for input (a password prompt, a yes/no). If it asks for a password, passphrase or code, tell the user to type it in the " + panel + "; otherwise answer with type or key.")
	case res.TimedOut:
		fmt.Fprintf(&b, "Still running after %s; it keeps running. Use wait, read, or key ctrl+c.", timeout)
	case res.Lost:
		b.WriteString("No end reported yet, and the output has stopped at what looks like a prompt. The command may still be running (a progress line), or it started a nested shell (sudo -i, su, ssh, docker exec), which reports nothing. The next run waits for the end: use read and wait to see which, key ctrl+c to stop it, or type with enter to work in a nested shell.")
	case res.Finished:
		fmt.Fprintf(&b, "Exit status %s (%s).", res.Status, res.Took)
	default:
		fmt.Fprintf(&b, "Output stopped (%s); the shell does not report when commands end, so the exit status is not known.", res.Took)
	}
	if res.Person {
		b.WriteString(" The user typed in the terminal while the command ran.")
	}
	if res.Output != "" {
		b.WriteString("\n\n" + res.Output)
	}
	return b.String()
}

func (t termTool) typeText(ctx context.Context, term *sshterm.Terminal, in sshInput) tools.Result {
	if in.Text == "" && !in.Enter {
		return sshError("type needs text")
	}
	info := term.Info()
	gen := term.PersonGen()
	subject := "type " + in.Text
	shown := in.Text
	if in.Enter {
		subject += "\n"
		shown += " then Enter"
	}
	if refusal := t.deniedLines(ctx, info, in.Text, in.Enter); refusal != "" {
		return tools.Result{Content: refusal, IsError: true, Refused: true}
	}
	describe := fmt.Sprintf("%s (%s): type %q", t.kind.where(info), term.ID, shown)
	if ok, why := t.loop.Tools.PermitNamed(ctx, t.kind.input, subject, describe, true); !ok {
		return tools.Result{Content: why, IsError: true, Refused: true}
	}
	if err := term.Type(in.Text, in.Enter, gen); err != nil {
		return sshRefused(err)
	}
	return t.afterInput(ctx, term, "Typed.")
}

func (t termTool) key(ctx context.Context, term *sshterm.Terminal, in sshInput) tools.Result {
	if strings.TrimSpace(in.Keys) == "" {
		return sshError("key needs keys")
	}
	if _, err := sshterm.ParseKeys(in.Keys); err != nil {
		return sshError("%v", err)
	}
	info := term.Info()
	gen := term.PersonGen()
	describe := fmt.Sprintf("%s (%s): press %s", t.kind.where(info), term.ID, in.Keys)
	if ok, why := t.loop.Tools.PermitNamed(ctx, t.kind.input, "key "+in.Keys, describe, true); !ok {
		return tools.Result{Content: why, IsError: true, Refused: true}
	}
	if err := term.Keys(in.Keys, gen); err != nil {
		return sshRefused(err)
	}
	return t.afterInput(ctx, term, "Pressed.")
}

// deniedLines is the refusal for typed text whose lines, each sent with
// Enter, a deny rule for "ssh" covers. At the shell's own prompt a
// command goes through run (the terminal refuses a line end there), so
// this is for a nested shell (sudo -i, ssh) or a program reading lines:
// a line the rules deny is not sent there either. A command put together
// key by key is not seen; docs/USAGE.md says so.
func (t termTool) deniedLines(ctx context.Context, info sshterm.Info, text string, enter bool) string {
	if t.loop.Config == nil {
		return ""
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	if !enter {
		// The last line has no Enter: it is not sent as a line yet.
		lines = lines[:len(lines)-1]
	}
	posix := config.WithRemoteShell(ctx, t.kind.posix(info))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if t.loop.Config.ResolvePermissionFor(posix, t.kind.tool, line, true) == config.DecisionDeny {
			return fmt.Sprintf("%q, sent as a line, is a command a permission rule for %q denies", line, t.kind.tool)
		}
	}
	return ""
}

// afterInput waits a moment for the screen to answer what was typed, and
// returns it.
func (t termTool) afterInput(ctx context.Context, term *sshterm.Terminal, what string) tools.Result {
	quiet, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	for {
		select {
		case <-term.Changed():
			continue
		case <-time.After(300 * time.Millisecond):
		case <-quiet.Done():
		}
		break
	}
	r, err := term.Read(0, true)
	if err != nil {
		return tools.Result{Content: what + " " + err.Error()}
	}
	return tools.Result{Content: what + "\n\n" + formatScreen(r)}
}

func (t termTool) wait(ctx context.Context, term *sshterm.Terminal, in sshInput) tools.Result {
	d := 10 * time.Second
	if in.Seconds > 0 {
		d = time.Duration(min(in.Seconds, 300) * float64(time.Second))
	}
	met, err := term.Wait(ctx, d, in.For)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return tools.CancelledResult()
		}
		return sshRefused(err)
	}
	r, err := term.Read(0, true)
	if err != nil {
		return sshRefused(err)
	}
	head := "Waited " + d.String() + "; nothing changed what was waited for."
	if met {
		head = "Done waiting."
		if in.For != "" {
			head = fmt.Sprintf("%q is on the screen.", in.For)
		}
	}
	return tools.Result{Content: head + "\n\n" + t.kind.formatRead(r)}
}

func (t termTool) close(s termScope, term *sshterm.Terminal) tools.Result {
	info := term.Info()
	if info.Held {
		return sshRefused(sshterm.ErrHeld)
	}
	if info.Opener == sshterm.ByPerson {
		return sshRefused(fmt.Errorf("terminal %s was opened by the user; ask them to close it", term.ID))
	}
	t.manager().Remove(s.panel, term.ID, "closed by the model")
	return tools.Result{Content: "Closed terminal " + term.ID + "."}
}

func (t termTool) list(s termScope) tools.Result {
	var b strings.Builder
	for _, term := range t.manager().List(s.panel) {
		if s.owner != "" && term.Owner != s.owner {
			continue
		}
		line := t.kind.describe(term.Info())
		if term.Owner != s.owner {
			line += ", opened by task " + term.Owner + ": read and wait work in it, input does not"
		}
		b.WriteString(line + "\n")
	}
	if b.Len() == 0 {
		if s.owner != "" {
			return tools.Result{Content: "No " + t.kind.label() + " terminals of this task."}
		}
		return tools.Result{Content: "No " + t.kind.label() + " terminals in this conversation."}
	}
	return tools.Result{Content: strings.TrimRight(b.String(), "\n")}
}

// label is the kind as a list names it.
func (k *termKind) label() string {
	if k.tool == config.SSHToolName {
		return "SSH"
	}
	return "PowerShell"
}

// describe is one terminal as list and read describe it.
func (k *termKind) describe(i sshterm.Info) string { return describeTerminal(i, k.panel) }

func (k *termKind) formatRead(r sshterm.ReadResult) string { return formatRead(r, k.panel) }

func describeTerminal(i sshterm.Info, panel string) string {
	where := i.Target
	if where == "" {
		where = i.Spec
	}
	parts := []string{i.ID, where, string(i.State)}
	if i.State == sshterm.StateEnded && i.Reason != "" {
		parts = append(parts, "("+i.Reason+")")
	}
	if i.Question != nil {
		parts = append(parts, "waiting for the user to answer in the "+panel)
	}
	if i.Held {
		parts = append(parts, "held by the user")
	}
	if i.Running {
		parts = append(parts, "a command is running")
	}
	if i.Alt {
		parts = append(parts, "a full-screen program is running")
	}
	if i.Opener == sshterm.ByPerson {
		parts = append(parts, "opened by the user")
	}
	if i.Restored && i.State != sshterm.StateEnded {
		parts = append(parts, restoredNote(i))
	}
	return strings.Join(parts, ", ")
}

// restoredNote says what a terminal a restart reconnected brought back:
// a new shell, and its directory or why not.
func restoredNote(i sshterm.Info) string {
	const head = "reconnected when localcode restarted (a new shell: nothing that ran in the old one is running"
	if i.RestoreDir == "" {
		return head + ")"
	}
	switch i.RestoreResult {
	case sshterm.RestoreReturned:
		return fmt.Sprintf("%s; back in %s)", head, i.RestoreDir)
	case sshterm.RestoreFailed:
		return fmt.Sprintf("%s; it could not go back to %s)", head, i.RestoreDir)
	case sshterm.RestoreNotTried:
		return fmt.Sprintf("%s; it did not go back to %s: the shell is not bash or zsh at a prompt, or the user typed first)", head, i.RestoreDir)
	case sshterm.RestoreUnconfirmed:
		return fmt.Sprintf("%s; a cd back to %s was typed, and the shell has not said where it is)", head, i.RestoreDir)
	}
	return fmt.Sprintf("%s; going back to %s)", head, i.RestoreDir)
}

func formatScreen(r sshterm.ReadResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Screen (%dx%d, cursor at line %d, column %d):\n", r.Info.Cols, r.Info.Rows, r.CursorY+1, r.CursorX+1)
	b.WriteString(strings.Join(r.Screen, "\n"))
	return b.String()
}

func formatRead(r sshterm.ReadResult, panel string) string {
	var b strings.Builder
	b.WriteString(describeTerminal(r.Info, panel))
	if r.RunningFor > 0 {
		fmt.Fprintf(&b, " for %s", r.RunningFor)
	}
	b.WriteString(".\n")
	if r.Info.Title != "" {
		fmt.Fprintf(&b, "Title: %s\n", r.Info.Title)
	}
	if len(r.Scrollback) > 0 {
		fmt.Fprintf(&b, "Earlier lines (%d):\n%s\n", len(r.Scrollback), strings.Join(r.Scrollback, "\n"))
	}
	b.WriteString(formatScreen(r))
	return b.String()
}
