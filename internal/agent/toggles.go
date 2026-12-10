package agent

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/session"
	"localcode/internal/tools"
	"localcode/internal/when"
)

// The three switches that decide how a turn behaves had one home each,
// and two of those homes were a window.
//
// Smart Agent could be flipped with "/config smart_agent on", which no
// help text mentioned, so in practice it was the settings panel. Skip
// permissions had no command at all: the panel was the only way, which
// means the TUI could not reach it. Auto delegation had the /config
// spelling and the panel's pill.
//
// So this file gives each one a command of its own, and does it on the
// daemon rather than in a client, because the switch is daemon state and
// because writing it once is what keeps the TUI and the Web UI saying
// the same thing about it.
//
// Each also persists, which /config never did. That was the older
// inconsistency: the panel wrote the choice to config.json and the
// command did not, so the same switch survived a restart or not
// depending on which of the two you had used. A toggle that forgets is
// not a toggle. When the file cannot be written the change still
// applies and the reply says both halves, for the reason the settings
// endpoint answers 200 with applied and persisted separately: a change
// reported as not having happened, which did, is worse than one
// reported as unsaved.

// toggleArg reads "on", "off", or neither. An absent argument means
// "flip it", which is what makes these toggles rather than setters: the
// common use is one word at the prompt, not a word and a state.
func toggleArg(arg string, current bool) (want bool, ok bool) {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "":
		return !current, true
	case "on", "true", "yes":
		return true, true
	case "off", "false", "no":
		return false, true
	}
	return false, false
}

// routeSmartAgent answers "/smart-agent [on|off]".
func (l *Loop) routeSmartAgent(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/smart-agent")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.SmartAgentEnabled())
	if !valid {
		return true, l.replyText(sessionID, "usage: /smart-agent [on|off]")
	}
	l.SetSmartAgentEnabled(want)

	var b strings.Builder
	fmt.Fprintf(&b, "smart_agent: %s", onOff(want))
	b.WriteString(l.persist(func(path string) error { return config.SetSmartAgentInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

// routeBrowser answers "/browser [on|off]".
func (l *Loop) routeBrowser(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/browser")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	if first, rest, _ := strings.Cut(arg, " "); strings.EqualFold(first, "restore") {
		return true, l.browserRestore(sessionID, rest)
	}
	want, valid := toggleArg(arg, l.Config.BrowserLive())
	if !valid {
		return true, l.replyText(sessionID, browserUsage)
	}
	l.Config.SetBrowserRuntime(want)
	if !want && l.CloseBrowser != nil {
		// Off means off now, as it does from the settings window.
		l.CloseBrowser()
	}

	var b strings.Builder
	fmt.Fprintf(&b, "browser: %s", onOff(want))
	if want {
		b.WriteString("\nThe model is offered the browser in a conversation open in the desktop window, where it is shown in the browser panel beside the conversation, one tab per conversation.")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetBrowserInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

const browserUsage = "usage: /browser [on|off], or /browser restore [on|off]"

// browserRestore answers "/browser restore [on|off]": whether a restart
// opens each conversation's browser tabs again.
func (l *Loop) browserRestore(sessionID, arg string) error {
	want, valid := toggleArg(arg, l.Config.BrowserRestoreLive())
	if !valid {
		return l.replyText(sessionID, browserUsage)
	}
	l.Config.SetBrowserRestoreRuntime(want)
	if l.SetBrowserRestore != nil {
		l.SetBrowserRestore(want)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "browser restore: %s", onOff(want))
	if want {
		b.WriteString("\nWhen localcode starts again, each conversation's browser tabs open again when a desktop window shows its browser panel.")
	} else {
		b.WriteString("\nBrowser tabs end with localcode and are not opened again when it starts.")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetBrowserRestoreInFile(path, want) }))
	l.announceConfig(sessionID)
	return l.replyText(sessionID, b.String())
}

// routeSSH answers "/ssh [on|off]" and "/ssh restore [on|off]".
func (l *Loop) routeSSH(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/ssh")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	if first, rest, _ := strings.Cut(arg, " "); strings.EqualFold(first, "restore") {
		return true, l.sshRestore(sessionID, rest)
	}
	want, valid := toggleArg(arg, l.Config.SSHLive())
	if !valid {
		return true, l.replyText(sessionID, sshUsage)
	}
	l.Config.SetSSHRuntime(want)
	if !want && l.CloseSSH != nil {
		// Off means off now: every connection closes, as it does from the
		// settings window.
		l.CloseSSH()
	}

	var b strings.Builder
	fmt.Fprintf(&b, "ssh: %s", onOff(want))
	if want {
		b.WriteString("\nThe model is offered the ssh tool. Its connections are shown in the SSH panel of the desktop window and the Web UI, where you can watch, type, and answer passwords and host keys.")
	} else {
		b.WriteString("\nEvery SSH connection was closed.")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetSSHInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

const sshUsage = "usage: /ssh [on|off], or /ssh restore [on|off]"

// sshRestore answers "/ssh restore [on|off]": whether a restart brings
// each conversation's SSH terminals back.
func (l *Loop) sshRestore(sessionID, arg string) error {
	want, valid := toggleArg(arg, l.Config.SSHRestoreLive())
	if !valid {
		return l.replyText(sessionID, sshUsage)
	}
	l.Config.SetSSHRestoreRuntime(want)
	if l.SetSSHRestore != nil {
		l.SetSSHRestore(want)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "ssh restore: %s", onOff(want))
	if want {
		b.WriteString("\nWhen localcode starts again, each conversation's SSH connections are opened again, each in the directory its shell was in.")
	} else {
		b.WriteString("\nSSH connections end with localcode and are not opened again when it starts.")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetSSHRestoreInFile(path, want) }))
	l.announceConfig(sessionID)
	return l.replyText(sessionID, b.String())
}

// routePowerShell answers "/powershell [on|off]".
func (l *Loop) routePowerShell(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/powershell")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.Config.PowerShellLive())
	if !valid {
		return true, l.replyText(sessionID, "usage: /powershell [on|off]")
	}
	l.Config.SetPowerShellRuntime(want)
	if !want && l.ClosePowerShell != nil {
		l.ClosePowerShell()
	}

	var b strings.Builder
	fmt.Fprintf(&b, "powershell: %s", onOff(want))
	switch {
	case want && l.PowerShell == nil:
		b.WriteString("\nSaved, and it does nothing here: the PowerShell panel is Windows only.")
	case want:
		b.WriteString("\nThe model is offered the powershell tool. Its terminals are shown in the PowerShell panel of the desktop window and the Web UI, where you can watch and type.")
	default:
		b.WriteString("\nEvery PowerShell terminal was closed.")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetPowerShellInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

// routeRDP answers "/rdp [on|off]".
func (l *Loop) routeRDP(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/rdp")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.Config.RDPLive())
	if !valid {
		return true, l.replyText(sessionID, "usage: /rdp [on|off]")
	}
	l.Config.SetRDPRuntime(want)
	if !want && l.CloseRDP != nil {
		l.CloseRDP()
	}

	var b strings.Builder
	fmt.Fprintf(&b, "rdp: %s", onOff(want))
	switch {
	case want && (l.RDP == nil || l.RDP.Host() == nil):
		b.WriteString("\nSaved, and it does nothing here: remote desktops are in the desktop window on Windows only.")
	case want:
		b.WriteString("\nThe model is offered the rdp tool while the desktop window shows the conversation. Its connections are shown in the remote desktop panel, where you can watch and work in them.")
	default:
		b.WriteString("\nEvery remote desktop connection was closed.")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetRDPInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

// appsUsage is the usage line of "/apps".
const appsUsage = "usage: /apps [on|off|list|connect [filter]|hold <id>|release <id>|disconnect <id>], or /connect-app [filter]"

// appsConnectReply answers a connect that reached the daemon: connecting
// is a pick the person makes in a client's picker, which the clients open
// for these lines before sending them.
const appsConnectReply = "Connecting a window is done in the picker: + connect app in the Apps section of the right panel, or /connect-app in the terminal. This client did not open it."

// routeApps answers "/apps [on|off|list|connect [filter]|hold <id>|
// release <id>|disconnect <id>]" and "/connect-app [filter]".
//
// A line the Command tool runs is the model's words, so through it the
// model may not connect a window, hold or release one, or turn apps on:
// each is the person's say over what the model reaches. Off, list and
// disconnect only take reach away, and stay open to it.
func (l *Loop) routeApps(ctx context.Context, sessionID, text string) (bool, error) {
	byModel := inCommandRun(ctx)
	if _, ok := matchToggleCommand(text, "/connect-app"); ok {
		l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})
		if byModel {
			return true, l.replyText(sessionID, appsNotByModel)
		}
		return true, l.replyText(sessionID, appsConnectReply)
	}
	arg, ok := matchToggleCommand(text, "/apps")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	verb, rest, _ := strings.Cut(arg, " ")
	rest = strings.TrimSpace(rest)
	switch strings.ToLower(verb) {
	case "list":
		return true, l.replyText(sessionID, l.appsList(sessionID))
	case "connect":
		if byModel {
			return true, l.replyText(sessionID, appsNotByModel)
		}
		return true, l.replyText(sessionID, appsConnectReply)
	case "hold", "release":
		if byModel {
			return true, l.replyText(sessionID, appsNotByModel)
		}
		return true, l.replyText(sessionID, l.appsHold(sessionID, rest, strings.EqualFold(verb, "hold")))
	case "disconnect":
		return true, l.replyText(sessionID, l.appsDisconnect(sessionID, rest))
	}

	want, valid := toggleArg(arg, l.Config.AppsLive())
	if !valid {
		return true, l.replyText(sessionID, appsUsage)
	}
	if want && byModel {
		return true, l.replyText(sessionID, appsNotByModel)
	}
	// The settings route's two refusals, for the command too: on only
	// from this computer, and only on a daemon that serves this computer
	// alone. (Found by review.)
	if want && fromRemoteClient(ctx) {
		return true, l.replyText(sessionID, "refused: apps on this computer are turned on only from this computer")
	}
	if want && l.Apps != nil && !l.Apps.LoopbackOnly() {
		return true, l.replyText(sessionID, "refused: apps on this computer work only while localcode serves this computer alone, and this one serves other devices too")
	}
	l.Config.SetAppsRuntime(want)
	if !want && l.CloseApps != nil {
		l.CloseApps()
	}

	var b strings.Builder
	fmt.Fprintf(&b, "apps: %s", onOff(want))
	switch {
	case want && l.Apps == nil:
		b.WriteString("\nSaved, and it does nothing here: apps on this computer are part of the daemon, and this localcode has none.")
	case want:
		// On macOS, the system's own question for the Accessibility
		// permission, once, while it is missing.
		l.Apps.RequestAccess()
		if ok, why := l.Apps.Available(); !ok {
			b.WriteString("\nSaved, and apps cannot work here now: " + why + ".")
		} else {
			b.WriteString("\nThe model is offered the apps tool in a conversation open in localcode on this computer. Nothing is connected until you connect a window: + connect app in the Apps section of the right panel, or /connect-app.")
		}
	default:
		b.WriteString("\nEvery app was disconnected.")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetAppsInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

// remoteClientKey marks a message sent from another device.
type remoteClientKey struct{}

// WithRemoteClient marks ctx as carrying a message from a client that is
// not on this computer. The daemon sets it; "/apps on" is refused under
// it.
func WithRemoteClient(ctx context.Context) context.Context {
	return context.WithValue(ctx, remoteClientKey{}, true)
}

func fromRemoteClient(ctx context.Context) bool {
	v, _ := ctx.Value(remoteClientKey{}).(bool)
	return v
}

// appsNotByModel refuses what only the person may do.
const appsNotByModel = "the model may not connect, hold or release an app, or turn apps on: those are the user's to do"

// appsList is "/apps list": the conversation's apps.
func (l *Loop) appsList(sessionID string) string {
	if l.Apps == nil {
		return "apps on this computer are not part of this localcode"
	}
	apps := l.Apps.List(sessionID)
	if len(apps) == 0 {
		return "No app is connected to this conversation. Connect one with + connect app, or /connect-app."
	}
	var b strings.Builder
	for _, c := range apps {
		fmt.Fprintf(&b, "%s  %s  %q  %s", c.ID, c.Exe, c.Title, c.State)
		if c.Ended != "" {
			fmt.Fprintf(&b, " (%s)", c.Ended)
		}
		b.WriteByte('\n')
	}
	b.WriteString("/apps hold <id> keeps the model out of one; /apps release <id> lets it back; /apps disconnect <id> ends it.")
	return b.String()
}

// appsHold is "/apps hold <id>" and "/apps release <id>". A release needs
// the person at this computer: the key that sent the line counts.
func (l *Loop) appsHold(sessionID, id string, held bool) string {
	if l.Apps == nil {
		return "apps on this computer are not part of this localcode"
	}
	if id == "" {
		return appsUsage
	}
	c, err := l.Apps.Hold(sessionID, id, held)
	if err != nil {
		return err.Error()
	}
	if held {
		return fmt.Sprintf("%s (%s) is held: the model neither acts in it nor reads it until you release it.", c.ID, c.Exe)
	}
	return fmt.Sprintf("%s (%s) is released: the model may work in it again.", c.ID, c.Exe)
}

// appsDisconnect is "/apps disconnect <id>".
func (l *Loop) appsDisconnect(sessionID, id string) string {
	if l.Apps == nil {
		return "apps on this computer are not part of this localcode"
	}
	if id == "" {
		return appsUsage
	}
	if err := l.Apps.Disconnect(sessionID, id); err != nil {
		return err.Error()
	}
	return id + " is disconnected."
}

// routeOrchestrate answers "/orchestrate [on|off]".
func (l *Loop) routeOrchestrate(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/orchestrate")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.OrchestrateEnabled())
	if !valid {
		return true, l.replyText(sessionID, "usage: /orchestrate [on|off]")
	}
	l.SetOrchestrateEnabled(want)

	var b strings.Builder
	fmt.Fprintf(&b, "orchestrate: %s", onOff(want))
	// Who can be delegated to is the useful half: "on" alone does not say
	// what it turned on, and the built-in specialists need a profile to
	// run on. Turning it on with nowhere to delegate is inert, and saying
	// so beats letting it read as a change that took effect.
	if want {
		agents := l.delegatableAgents(context.Background())
		if len(agents) < 2 {
			b.WriteString("\n(no profiles configured, so no specialist agents could be created, and there is nobody to delegate to; see docs/USAGE.md)")
		} else {
			fmt.Fprintf(&b, " (%s)", strings.Join(agentNamesOf(agents), ", "))
			fmt.Fprintf(&b, "\nDelegation is offered now: Task for one question, TaskBackground and TaskCollect for several at once, and Orchestrate for a plan of up to %d stages and %d agent turns. Each plan asks first unless permission is pre-approved.", maxStages, maxRunAgents)
		}
	}
	b.WriteString(l.persist(func(path string) error { return config.SetOrchestrateInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

// routeAutoDelegate answers "/auto-delegate [on|off]".
func (l *Loop) routeAutoDelegate(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/auto-delegate")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.AutoDelegateEnabled())
	if !valid {
		return true, l.replyText(sessionID, "usage: /auto-delegate [on|off]")
	}
	l.SetAutoDelegateEnabled(want)

	var b strings.Builder
	fmt.Fprintf(&b, "auto_delegate: %s", onOff(want))
	// Where prompts are going is the useful half, and turning it on with
	// nothing configured is inert, so say so rather than let it read as
	// a change that took effect.
	if cfg := l.Config.AutoDelegateSnapshot(); cfg != nil && cfg.Agent != "" {
		fmt.Fprintf(&b, " (-> %s)", cfg.Agent)
	} else if want {
		b.WriteString("\n(no auto_delegate block in config.json, so nothing will be delegated; see docs/USAGE.md)")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetAutoDelegateEnabledInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

// The four permission switches, and why they are four.
//
// There used to be one: skip_permissions, daemon-wide, every ask turned
// into an allow. It is the setting most likely to be flipped on for one
// task and forgotten, and while it was on the model could write anywhere
// on the machine without a word — including into a project this
// conversation was never told about.
//
// So the blanket is split. skip_tools is the one people actually want:
// stop interrupting me about this project, and still ask before anything
// leaves it. read-outside and write-outside are the two halves of
// leaving, separate because they are not the same risk. skip_all is what
// it always was, and is now the only one that crosses the boundary.
//
// All four are per session (see session.Permissions), which is why these
// four commands set the conversation they are typed in rather than the
// daemon. config.json still holds the defaults for a session that has
// not answered.

// routeSkipPermissions answers "/permission-skip-all [on|off]".
func (l *Loop) routeSkipPermissions(sessionID, text string) (bool, error) {
	return l.routeSwitch(sessionID, text, "/permission-skip-all", session.SwitchSkipAll, func(b *strings.Builder, want bool) {
		if !want {
			return
		}
		// What it does and what it does not, because "skip permissions"
		// reads like "skip all safety" and it is not: a deny rule still
		// denies, and the credential guards are deny-class.
		b.WriteString("\nEvery prompt that would have asked is now allowed in this conversation, shell" +
			"\ncommands and reads and writes outside the workspace included. Rules that deny still" +
			"\ndeny, and the credential-file guards are unaffected." +
			"\nFor the same thing without the last part, use /permission-skip-tools.")
	})
}

// routeSkipTools answers "/permission-skip-tools [on|off]".
func (l *Loop) routeSkipTools(sessionID, text string) (bool, error) {
	return l.routeSwitch(sessionID, text, "/permission-skip-tools", session.SwitchSkipTools, func(b *strings.Builder, want bool) {
		if !want {
			return
		}
		b.WriteString("\nEvery tool prompt in this conversation is now allowed, and the workspace boundary" +
			"\nis not: a path that leaves " + l.SessionDir(sessionID) + " is still a question." +
			"\nAnswer that one for good with /read-outside or /write-outside.")
	})
}

// routeReadOutside answers "/read-outside [on|off|mem-clear]".
func (l *Loop) routeReadOutside(sessionID, text string) (bool, error) {
	return l.routeOutside(sessionID, text, "/read-outside", session.SwitchReadOutside, tools.OutsideRead)
}

// routeWriteOutside answers "/write-outside [on|off|mem-clear]".
func (l *Loop) routeWriteOutside(sessionID, text string) (bool, error) {
	return l.routeOutside(sessionID, text, "/write-outside", session.SwitchWriteOutside, tools.OutsideWrite)
}

// routeOutside is the two boundary commands, which differ only in which
// half they are about. Both take one argument the other two do not:
// mem-clear, which forgets the individual directories approved at a
// prompt without touching the switch. The two retractions are different
// and somebody who approved one directory by mistake should not have to
// change a setting to take it back.
func (l *Loop) routeOutside(sessionID, text, name string, sw session.Switch, class tools.OutsideClass) (bool, error) {
	arg, ok := matchToggleCommand(text, name)
	if !ok {
		return false, nil
	}
	if !strings.EqualFold(strings.TrimSpace(arg), "mem-clear") {
		return l.routeSwitch(sessionID, text, name, sw, func(b *strings.Builder, want bool) {
			if want {
				fmt.Fprintf(b, "\nReaching outside %s to %s no longer asks, in this conversation.", l.SessionDir(sessionID), class)
			} else {
				fmt.Fprintf(b, "\nEach new directory outside %s will be asked about once.", l.SessionDir(sessionID))
			}
		})
	}

	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})
	if l.ForgetOutside == nil {
		return true, l.replyText(sessionID, "this build has no permission broker, so there is nothing remembered to clear")
	}
	n := l.ForgetOutside(sessionID, class)
	if l.OnPermissionsChanged != nil {
		l.OnPermissionsChanged(sessionID)
	}
	if n == 0 {
		return true, l.replyText(sessionID, fmt.Sprintf("%s mem-clear: nothing was remembered.", name))
	}
	return true, l.replyText(sessionID, fmt.Sprintf(
		"%s mem-clear: forgot %d approved director%s. The next %s outside the workspace asks again.",
		name, n, plural(n, "y", "ies"), class))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// routeSwitch is the shape all four share: read the argument, set this
// session's own answer, say what it is now and what that means.
//
// Setting the session rather than the daemon is the change these
// commands carry. A switch flipped here used to be flipped for every
// conversation on the machine, so "skip permissions while I do this one
// thing" also skipped them in the window editing something that
// mattered.
func (l *Loop) routeSwitch(sessionID, text, name string, sw session.Switch, explain func(*strings.Builder, bool)) (bool, error) {
	arg, ok := matchToggleCommand(text, name)
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	now, from := l.Permissions.Effective(sessionID, sw)
	want, valid := toggleArg(arg, now)
	if !valid {
		return true, l.replyText(sessionID, fmt.Sprintf("usage: %s [on|off]", name))
	}
	if err := l.Permissions.Set(sessionID, sw, &want); err != nil {
		return true, l.replyText(sessionID, fmt.Sprintf("could not set %s: %v", sw, err))
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s (this conversation)", sw, onOff(want))
	if want == now && from == SourceDefault {
		// It already read this way, from config.json. Saying so stops
		// "on" being read as a change that did something.
		fmt.Fprintf(&b, "\nIt already was, from config.json; it is now this conversation's own setting.")
	}
	if explain != nil {
		explain(&b, want)
	}
	if l.OnPermissionsChanged != nil {
		l.OnPermissionsChanged(sessionID)
	}
	return true, l.replyText(sessionID, b.String())
}

// persist writes the change to config.json when there is one to write,
// and returns the sentence to add to the reply.
//
// Empty when it saved, because a toggle that worked has nothing to say.
// The two failure cases are distinguished: no file to write to is a
// setup fact and lasts until the next restart; a write that failed is a
// problem with the file.
func (l *Loop) persist(write func(path string) error) string {
	if l.ConfigPath == "" {
		return "\n(this run only: no config.json to save it in)"
	}
	if err := write(l.ConfigPath); err != nil {
		return fmt.Sprintf("\n(applied for this run, but could not be saved to %s: %v)", l.ConfigPath, err)
	}
	return ""
}

// announceConfig records the change in this conversation's log, the same
// shape "/config" emits, and tells every client on the daemon.
//
// Both, because they answer different questions. The session event is
// history: it says this conversation is the one the switch was flipped
// in, and it replays. The broadcast is the live one, and it is the only
// half that reaches a client looking at another session or at no session
// at all, which is where a second window sat showing the old state.
func (l *Loop) announceConfig(sessionID string) {
	appsOK, appsWhy := l.AppsAvailability()
	l.Store.Append(sessionID, events.TypeConfigChanged, map[string]any{
		"auto_compact_enabled": l.AutoCompactEnabled(),
		"show_tps":             l.ShowTPS(),
		"auto_delegate":        l.AutoDelegateEnabled(),
		"smart_agent":          l.SmartAgentEnabled(),
		"orchestrate":          l.OrchestrateEnabled(),
		"browser":              l.Config.BrowserLive(),
		"browser_restore":      l.Config.BrowserRestoreLive(),
		"ssh":                  l.Config.SSHLive(),
		"ssh_restore":          l.Config.SSHRestoreLive(),
		"powershell":           l.Config.PowerShellLive(),
		"rdp":                  l.Config.RDPLive(),
		"apps":                 l.Config.AppsLive(),
		"apps_available":       appsOK,
		"apps_reason":          appsWhy,
	})
	l.announceSettings()
}

// announceSettings tells every client on the daemon what all the
// switches are now.
func (l *Loop) announceSettings() {
	if l.OnSettingsChanged != nil {
		l.OnSettingsChanged()
	}
}

// matchToggleCommand recognizes "/name" and "/name <arg>", matching the
// name case-insensitively the way every other command here does.
func matchToggleCommand(text, name string) (arg string, ok bool) {
	t := strings.TrimSpace(text)
	if strings.EqualFold(t, name) {
		return "", true
	}
	rest, found := strings.CutPrefix(strings.ToLower(t), strings.ToLower(name)+" ")
	if !found {
		return "", false
	}
	// The original case, not the lowercased copy used for matching.
	return strings.TrimSpace(t[len(name)+1:]), rest != ""
}

// SlashCommand is one command the daemon answers itself, for a client
// that wants to list or complete them.
type SlashCommand struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Usage is the argument form, without the name: "[on|off]",
	// "<profile>", "[on|off|<percent>]". Empty for a command that takes
	// none.
	//
	// Here rather than in each client's help text, which is the whole
	// point of this field. Every command used to be written down three
	// times — this list, the terminal's serverSideHelpText, the Web UI's
	// HELP_TEXT — and two of the three were prose somebody had to
	// remember to edit. The guard tests caught the omissions, four times
	// in one afternoon, which is evidence of the duplication rather than
	// a defence of it. Both clients render this now.
	Usage string `json:"usage,omitempty"`
}

// SlashCommands is every command SendMessage intercepts before the text
// reaches a model.
//
// Declared rather than derived from commandRoutes, which holds closures
// and no names. Two lists that can disagree is the fault this is one
// step away from, so the test beside it walks this list through the
// router and requires every entry to be answered locally.
//
// It exists because a client cannot complete what it cannot name. The
// clients knew the skills and the custom commands, both of which they
// fetch, and nothing about the commands the daemon answers itself, so
// "/smart-agent" was the one kind of command the completion could not
// finish.
func SlashCommands() []SlashCommand {
	return []SlashCommand{
		{Name: "skill", Description: "list installed skills", Usage: "[<name> [args]]"},
		{Name: "init", Description: "scan the repository and write or improve AGENTS.md", Usage: "[what to focus on]"},
		{Name: "review", Description: "read what changed and say what is wrong with it; nothing is modified", Usage: "[staged|head|<revision>|<range>|<path>]"},
		{Name: "memory", Description: "show what memory holds and where; tidy asks the model to merge, correct and retire notes", Usage: "[tidy]"},
		{Name: "config", Description: "show settings, or change one with /config <name> on|off", Usage: "[<name> on|off]"},
		{Name: "smart-agent", Description: "turn the Smart Agent bundle on or off", Usage: "[on|off]"},
		{Name: "browser", Description: "let the model use the web browser shown in the desktop window's browser panel; /browser restore on|off says whether a restart opens its tabs again", Usage: "[on|off|restore [on|off]]"},
		{Name: "ssh", Description: "let the model open SSH connections and work in them, shown in the SSH panel; /ssh restore on|off says whether a restart opens them again", Usage: "[on|off|restore [on|off]]"},
		{Name: "powershell", Description: "let the model work in PowerShell on this computer, shown in the PowerShell panel (Windows)", Usage: "[on|off]"},
		{Name: "rdp", Description: "let the model work in remote desktops, shown in the desktop window's remote desktop panel (Windows)", Usage: "[on|off]"},
		{Name: "apps", Description: "let the model read and operate windows on this computer that you connect to the conversation (Windows); list, hold, release or disconnect them", Usage: "[on|off|list|connect [filter]|hold <id>|release <id>|disconnect <id>]"},
		{Name: "connect-app", Description: "pick a window on this computer to connect to this conversation (Windows)", Usage: "[filter]"},
		{Name: "orchestrate", Description: "turn delegation on or off: the specialists, Task, TaskBackground, TaskCollect and Orchestrate", Usage: "[on|off]"},
		{Name: "workflow", Description: "saved orchestration plans: list them, show one, run one by name, resume a run, save the last plan, delete one", Usage: "[list|show <name>|run <name> [args]|resume [run]|save <name>|delete <name>]"},
		{Name: "auto-delegate", Description: "turn auto-delegation on or off", Usage: "[on|off]"},
		{Name: "permission-skip-all", Description: "allow every prompt in this conversation, the workspace boundary included", Usage: "[on|off]"},
		{Name: "permission-skip-tools", Description: "allow every tool prompt, but still ask before leaving the workspace", Usage: "[on|off]"},
		{Name: "effort", Description: "how hard the model is asked to think in this conversation: off, low, medium, high", Usage: "[off|low|medium|high|xhigh|default]"},
		{Name: "model", Description: "which model answers in this conversation, apart from which agent does; /model <profile> chooses one", Usage: "[<profile>|<agent>|default]"},
		{Name: "debate", Description: "have other agents review this one's work, round after round: /debate <reviewer>[,<reviewer>] [rounds] <what to do>", Usage: "<reviewer>[,<reviewer>] [rounds] <what to do>"},
		{Name: "schedule", Description: "book a prompt for later: /schedule <when> <what to do>; also cancel and rename", Usage: "<when> <what to do>"},
		{Name: "show-scheduled-task", Description: "list the prompts booked for later in this conversation"},
		{Name: "read-outside", Description: "reading outside the workspace: on, off, or mem-clear to forget approved directories", Usage: "[on|off|mem-clear]"},
		{Name: "write-outside", Description: "writing outside the workspace: on, off, or mem-clear to forget approved directories", Usage: "[on|off|mem-clear]"},
		{Name: "keep-going", Description: "toggle the carry-on nudge for muse models", Usage: "[on|off]"},
		{Name: "thinking", Description: "whether the clients paint the model's reasoning while it arrives", Usage: "[on|off]"},
		{Name: "fold-thinking", Description: "draw a model's reasoning as a labelled block that folds when the answer starts", Usage: "[on|off]"},
		{Name: "timestamps", Description: "whether a time is shown beside each message", Usage: "[on|off]"},
		{Name: "repeat-limit", Description: "how many nothing-new steps end a turn; /repeat-limit off turns the guard off", Usage: "[on|off|<steps>]"},
		{Name: "debug-log", Description: "write every model request and response to a file per prompt, in this workspace"},
		{Name: "auto-compact", Description: "toggle auto-compaction, or set its threshold with a percent", Usage: "[on|off|<percent>]"},
		{Name: "update", Description: "install the newest release and move the daemon onto it; the terminal keeps running"},
		{Name: "mcps", Description: "which MCP servers this conversation uses, and turning one off here", Usage: "[on|off <server>]"},
		{Name: "reset-mcp", Description: "reconnect MCP servers and pick up config changes without a restart; with a name, reconnect that server alone", Usage: "[server]"},
		{Name: "reset-skills", Description: "reload skills from disk without a restart"},
		{Name: "status", Description: "what is attached: MCP servers and whether they are working, skills, custom commands, agents"},
		{Name: "debug", Description: "what this build is, in a block to paste into a bug report"},
		{Name: "workspace", Description: "the directory this conversation works in; /workspace <path> moves it", Usage: "[<path>]"},
		{Name: "compact", Description: "summarize the conversation now, optionally with instructions", Usage: "[instructions]"},
		{Name: "clear", Description: "start the model fresh: it keeps none of this conversation, and the conversation keeps all of it"},
		{Name: "rewind", Description: "undo the last turn, and the files write_file and edit changed in it"},
		{Name: "redo", Description: "put back the turn /rewind just undid, while the rewind is still the last thing that happened"},
		{Name: "model-invocable", Description: "whether the model may run this session's commands itself", Usage: "[on|off]"},
		{Name: "usage", Description: "cumulative token usage per model; /usage all|today|week|month counts every conversation", Usage: "[all|today|week|month]"},
		{Name: "export", Description: "write this conversation to a Markdown file", Usage: "[path]"},
		{Name: "llm-doctor", Description: "probe a muse or gemma server: its facts, four canaries, what differs from the baseline; /llm-doctor baseline keeps the last run", Usage: "[baseline]"},
		{Name: "context", Description: "what the next request is made of; /context all, /context <id>", Usage: "[all|<id>]"},
	}
}

// routeThinking and routeTimestamps answer the two display switches.
//
// On the daemon rather than in each client, for the reason show_tps is:
// two clients watching the same conversation showing different amounts
// of it is a difference nobody asked for, and a preference kept in a
// browser is lost on the next machine. What they change is how a
// transcript is drawn, so nothing here acts on them — the clients read
// them off the settings event.
func (l *Loop) routeThinking(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/thinking")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.ShowThinking())
	if !valid {
		return true, l.replyText(sessionID, "usage: /thinking [on|off]")
	}
	l.SetShowThinking(want)

	var b strings.Builder
	fmt.Fprintf(&b, "show_thinking: %s", onOff(want))
	// What it does and does not do, because "off" could be read as
	// asking the model to stop reasoning, which is /effort's job.
	b.WriteString("\nThis is what the clients paint, not what the model does: turning it off hides reasoning " +
		"rather than deleting anything.")
	if l.FoldThinkingEnabled() {
		b.WriteString(" Folded reasoning blocks are still kept in the log while fold_thinking is on.")
	}
	b.WriteString(" /effort changes how much reasoning there is.")
	b.WriteString(l.persist(func(path string) error { return config.SetShowThinkingInFile(path, want) }))

	// announceConfig tells every client too; a second announcement here
	// sent every client the same snapshot twice.
	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

func (l *Loop) routeTimestamps(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/timestamps")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.ShowTimestamps())
	if !valid {
		return true, l.replyText(sessionID, "usage: /timestamps [on|off]")
	}
	l.SetShowTimestamps(want)

	var b strings.Builder
	fmt.Fprintf(&b, "show_timestamps: %s", onOff(want))
	b.WriteString(l.persist(func(path string) error { return config.SetShowTimestampsInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

// routeKeepGoing answers "/keep-going [on|off]".
func (l *Loop) routeKeepGoing(sessionID, agentName, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/keep-going")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.KeepGoingEnabled())
	if !valid {
		return true, l.replyText(sessionID, "usage: /keep-going [on|off]")
	}
	l.SetKeepGoingEnabled(want)

	var b strings.Builder
	fmt.Fprintf(&b, "keep_going: %s", onOff(want))
	// The scope is the part worth a sentence: the switch is daemon-wide
	// and the feature is one family's. Someone turning it on while every
	// profile runs another model has changed nothing, and should hear
	// that from the reply rather than from the absence of any effect.
	b.WriteString("\nApplies only to models whose id contains \"muse\"; other models are never nudged.")
	// And what that means here, which is the half somebody on another
	// model had no way to find out. The switch is daemon-wide and the
	// default is a family table, so "on" answered nothing about the
	// conversation it was typed in: a model outside the table needs a
	// keep_going on its profile, and nothing said so.
	profileName, profile := l.profileOrZero(agentName)
	switch budget := l.effectiveKeepGoing(profile); {
	case budget > 0:
		fmt.Fprintf(&b, "\nThis conversation is on %s, which gets %d carry-on(s).", modelName(profile), budget)
	case profile.Model == "":
		// Nothing resolved, so there is nothing true to say about it.
	case !keepGoingApplies(profile.Model):
		fmt.Fprintf(&b, "\nThis conversation is on %s, which is not in that family, so it is never nudged. "+
			"To give it a budget anyway, set \"keep_going\" on the %q profile in config.json.",
			modelName(profile), profileName)
	case !want:
		fmt.Fprintf(&b, "\nThis conversation is on %s, which the switch would apply to.", modelName(profile))
	default:
		fmt.Fprintf(&b, "\nThis conversation is on %s, and its %q profile sets keep_going to %d.",
			modelName(profile), profileName, profile.KeepGoing)
	}
	if want && !l.anyMuseProfile() {
		b.WriteString("\n(no configured profile currently runs a muse model, so nothing changes until one does)")
	}
	b.WriteString(l.persist(func(path string) error { return config.SetKeepGoingInFile(path, want) }))

	l.announceSettings()
	return true, l.replyText(sessionID, b.String())
}

// anyMuseProfile reports whether any configured profile runs a model the
// keep-going feature applies to.
func (l *Loop) anyMuseProfile() bool {
	for _, p := range l.Config.Profiles {
		if keepGoingApplies(p.Model) {
			return true
		}
	}
	return false
}

// routeRepeatLimit answers "/repeat-limit [off|<steps>]".
//
// A number rather than a switch, because the two things a person means
// by "turn it off" are different sizes. One is "this model re-reads to
// think; give it room", which is a bigger number. The other is "never
// end a turn for this", which is zero. Both are spelled here, and the
// reply says what a repeat is, since the notice that led someone to
// this command was read as "one call three times" and is not.
func (l *Loop) routeRepeatLimit(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/repeat-limit")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	arg = strings.ToLower(strings.TrimSpace(arg))
	current := l.RepeatLimit()
	if arg == "" {
		var b strings.Builder
		if current == 0 {
			b.WriteString("repeat_limit: off. A turn is never ended for repeating itself.")
		} else {
			fmt.Fprintf(&b, "repeat_limit: %d. A turn ends after %d steps in a row that only repeat tool calls it has already made.", current, current)
		}
		b.WriteString("\nusage: /repeat-limit [on|off|<steps>]; on is " + strconv.Itoa(config.RepeatLimitOn) + ".")
		return true, l.replyText(sessionID, b.String())
	}

	var want int
	switch arg {
	case "off", "0", "false", "no":
		want = 0
	case "on", "true", "yes":
		want = config.RepeatLimitOn
	case "default":
		want = config.DefaultRepeatLimit
	default:
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 || n > config.MaxRepeatLimit {
			return true, l.replyText(sessionID, fmt.Sprintf(
				"usage: /repeat-limit [on|off|<steps>], steps between 1 and %d.", config.MaxRepeatLimit))
		}
		want = n
	}
	l.SetRepeatLimit(want)

	var b strings.Builder
	if want == 0 {
		b.WriteString("repeat_limit: off. A turn is never ended for repeating itself; a model that will not stop runs until you stop it.")
	} else {
		fmt.Fprintf(&b, "repeat_limit: %d. A turn ends after %d steps in a row that only repeat tool calls it has already made. "+
			"Alternating between two reads counts: each step adds nothing new.", want, want)
	}
	b.WriteString(l.persist(func(path string) error { return config.SetRepeatLimitInFile(path, want) }))
	l.announceSettings()
	return true, l.replyText(sessionID, b.String())
}

// routeAutoCompact answers "/auto-compact [on|off|<percent>]".
//
// A number both sets the threshold and turns the feature on, because
// "/auto-compact 70" is somebody asking for compaction at 70%, and
// honouring the number while leaving the switch off would honour the
// letter of it and not the request.
func (l *Loop) routeAutoCompact(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/auto-compact")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	if n, err := strconv.Atoi(strings.TrimSpace(arg)); err == nil {
		if n < 10 || n > 95 {
			return true, l.replyText(sessionID,
				"usage: /auto-compact [on|off|<percent>], percent between 10 and 95.\nBelow 10 would compact almost every turn; above 95 would never fire, which is what off is for.")
		}
		l.SetCompactPercent(n)
		l.SetAutoCompactEnabled(true)
		var b strings.Builder
		fmt.Fprintf(&b, "auto_compact: on, at %d%% of the context window", n)
		b.WriteString(l.persist(func(path string) error { return config.SetAutoCompactInFile(path, true, n) }))
		l.announceConfig(sessionID)
		return true, l.replyText(sessionID, b.String())
	}

	want, valid := toggleArg(arg, l.AutoCompactEnabled())
	if !valid {
		return true, l.replyText(sessionID, "usage: /auto-compact [on|off|<percent>]")
	}
	l.SetAutoCompactEnabled(want)
	var b strings.Builder
	fmt.Fprintf(&b, "auto_compact: %s", onOff(want))
	if want {
		fmt.Fprintf(&b, " (at %d%% of the context window; /auto-compact <percent> changes it)", l.CompactPercent())
	}
	b.WriteString(l.persist(func(path string) error { return config.SetAutoCompactInFile(path, want, 0) }))
	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

// routeResetMCP answers "/reset-mcp": stop the MCP servers, re-read
// their configuration, and reconnect, without restarting localcode. With
// a server's name, "/reset-mcp <server>" reconnects that server alone, as
// it is configured now, and leaves the others running.
//
// A hook rather than an implementation, because everything it needs
// lives above this package: the manager, the tool registry swap, the
// config re-read. The daemon wires it; a Loop without one says so.
func (l *Loop) routeResetMCP(sessionID, text string) (bool, error) {
	trimmed := strings.TrimSpace(text)
	cmd, server, _ := strings.Cut(trimmed, " ")
	if !strings.EqualFold(cmd, "/reset-mcp") {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})
	if server = strings.TrimSpace(server); server != "" {
		if l.RetryMCP == nil {
			return true, l.replyText(sessionID, "this build has no per-server MCP retry wired; /reset-mcp reconnects every server")
		}
		report, err := l.RetryMCP(server)
		if err != nil {
			return true, l.replyText(sessionID, "MCP retry failed: "+err.Error())
		}
		return true, l.replyText(sessionID, report)
	}
	if l.ReloadMCP == nil {
		return true, l.replyText(sessionID, "this build has no MCP reload wired; restart localcode to apply MCP changes")
	}
	report, err := l.ReloadMCP()
	if err != nil {
		return true, l.replyText(sessionID, "MCP reload failed: "+err.Error())
	}
	return true, l.replyText(sessionID, report)
}

// routeUpdate answers "/update": install the newest release and come back
// on it.
//
// A hook rather than an implementation, like the two reloads above. What
// is different is that this one cannot finish what it started in this
// process — the point of it is that the process is replaced — so the
// reply has to be written and appended before the restart it describes,
// not after.
func (l *Loop) routeUpdate(sessionID, text string) (bool, error) {
	if !strings.EqualFold(strings.TrimSpace(text), "/update") {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})
	if l.SelfUpdate == nil {
		// A TUI attached to somebody else's daemon, or a build with no
		// installer wired. Naming the reason rather than the symptom: the
		// program that would be replaced is not the one this conversation
		// is running in.
		return true, l.replyText(sessionID,
			"this localcode cannot install updates for itself. "+
				"A daemon reached over --server is not this machine's to replace, "+
				"and a packaged build is updated by its package manager.")
	}
	report, err := l.SelfUpdate(sessionID)
	if err != nil {
		return true, l.replyText(sessionID, "update: "+err.Error())
	}
	return true, l.replyText(sessionID, report)
}

// routeResetSkills answers "/reset-skills": reload the skills from disk
// so an edited or newly installed one applies without a restart.
func (l *Loop) routeResetSkills(sessionID, text string) (bool, error) {
	if !strings.EqualFold(strings.TrimSpace(text), "/reset-skills") {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})
	if l.ReloadSkills == nil {
		return true, l.replyText(sessionID, "this build has no skill reload wired; restart localcode to apply skill changes")
	}
	report, err := l.ReloadSkills()
	if err != nil {
		return true, l.replyText(sessionID, "skill reload failed: "+err.Error())
	}
	return true, l.replyText(sessionID, report)
}

// routeSchedule answers "/schedule <when> <prompt>" and
// "/schedule cancel <id>".
//
// The time is read by internal/when, not by the model, and the reply
// echoes what was read. That echo is the whole reason parsing is allowed
// to guess at all: a misread time is caught here, before the work is
// booked, rather than by the work not happening.
//
// A line the Command tool runs is the one way the model's words reach this
// route, and the prompt in it is the model's as much as one passed to the
// Schedule tool is. It is booked the same way, as text, and refused from a
// scheduled turn for the same reason: see ScheduleTool.Execute. A line a
// person typed is neither.
func (l *Loop) routeSchedule(ctx context.Context, sessionID, agentName, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/schedule")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})
	if l.Schedules == nil {
		return true, l.replyText(sessionID, "this build has no scheduler")
	}
	if arg == "" {
		return true, l.replyText(sessionID, "usage: /schedule <when> <what to do>\n"+when.Examples+
			"\n\"/schedule cancel <id>\" removes one, \"/schedule rename <id> <name>\" labels one,"+
			"\nand \"/show-scheduled-task\" lists them.")
	}
	if _, found := strings.CutPrefix(strings.ToLower(arg), "rename "); found {
		rest := strings.TrimSpace(arg[len("rename "):])
		id, name, _ := strings.Cut(rest, " ")
		if id == "" {
			return true, l.replyText(sessionID, "usage: /schedule rename <id> <name>  (an empty name clears it)")
		}
		entry, ok := l.Schedules.Rename(sessionID, id, strings.TrimSpace(name))
		if !ok {
			return true, l.replyText(sessionID, fmt.Sprintf("no scheduled task %q in this conversation", id))
		}
		if entry.Name == "" {
			return true, l.replyText(sessionID, "cleared the name of "+id)
		}
		return true, l.replyText(sessionID, fmt.Sprintf("%s is now %q", id, entry.Name))
	}
	if _, found := strings.CutPrefix(strings.ToLower(arg), "cancel "); found {
		// Sliced from the original rather than the lowercased copy: an id
		// is case-sensitive and only the prefix was being matched loosely.
		id := strings.TrimSpace(arg[len("cancel "):])
		if l.Schedules.Cancel(sessionID, id) {
			return true, l.replyText(sessionID, "cancelled "+id)
		}
		return true, l.replyText(sessionID, fmt.Sprintf("no scheduled task %q in this conversation", id))
	}

	byModel := inCommandRun(ctx)
	if byModel && Unattended(ctx) {
		return true, l.replyText(sessionID, scheduledTurnCannotBook)
	}

	now := time.Now()
	at, rule, prompt, err := when.Parse(arg, now)
	if err != nil {
		return true, l.replyText(sessionID, err.Error())
	}
	prompt, lim, err := takeLimits(prompt, now)
	if err != nil {
		return true, l.replyText(sessionID, err.Error())
	}
	if strings.TrimSpace(prompt) == "" {
		return true, l.replyText(sessionID, "that says when but not what to do")
	}
	opts, err := lim.options(rule, at)
	if err != nil {
		return true, l.replyText(sessionID, err.Error())
	}
	var entry Scheduled
	if byModel {
		entry, err = l.Schedules.AddByModel(sessionID, agentName, prompt, at, opts)
	} else {
		entry, err = l.Schedules.Add(sessionID, agentName, prompt, at, opts)
	}
	if err != nil {
		return true, l.replyText(sessionID, err.Error())
	}

	var b strings.Builder
	fmt.Fprintf(&b, "scheduled for %s\n  %s\n  %s", when.Format(at, now), promptSummary(prompt), entry.ID)
	// What "repeating" actually committed to. Named every time, because
	// the difference between ten runs and every day until it is deleted
	// is the whole of what somebody needs to have agreed to.
	if d := describeLimits(opts); d != "" {
		fmt.Fprintf(&b, "\n  %s", d)
	}
	// Said every time, because it is the one promise this feature does
	// not make and the one people assume it does.
	b.WriteString("\n\nIt runs only while localcode is running. If this machine is asleep or" +
		"\nlocalcode is closed at that moment, the task is reported as missed rather than" +
		"\nrun late. " + runNote(l.SessionDir(sessionID), prompt, byModel))
	if byModel && commandShaped(prompt) {
		b.WriteString("\n\n" + sentAsText)
	}
	// No separate announcement: Add already wrote schedule.created to
	// this conversation's log, which is where a client's row comes from.
	return true, l.replyText(sessionID, b.String())
}

// routeShowScheduled answers "/show-scheduled-task".
func (l *Loop) routeShowScheduled(sessionID, text string) (bool, error) {
	if _, ok := matchToggleCommand(text, "/show-scheduled-task"); !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})
	if l.Schedules == nil {
		return true, l.replyText(sessionID, "this build has no scheduler")
	}
	list := l.Schedules.List(sessionID)
	if len(list) == 0 {
		return true, l.replyText(sessionID, "no scheduled tasks in this conversation.\n"+
			"Book one with \"/schedule <when> <what to do>\". "+when.Examples)
	}
	now := time.Now()
	var b strings.Builder
	fmt.Fprintf(&b, "%d scheduled task(s) in this conversation:\n\n", len(list))
	for _, e := range list {
		b.WriteString(Describe(e, now))
		b.WriteString("\n\n")
	}
	b.WriteString("\"/schedule cancel <id>\" removes one. They run only while localcode is running.")
	return true, l.replyText(sessionID, strings.TrimRight(b.String(), "\n"))
}

// routeModelInvocable answers "/model-invocable [on|off]": whether the
// model may run this session's commands itself.
//
// The switch and what it lets through are separate on purpose. This
// changes only whether the capability is on; which commands are reachable
// stays where it was written, so turning it off in a hurry does not throw
// away the choices somebody made.
func (l *Loop) routeModelInvocable(sessionID, text string) (bool, error) {
	arg, ok := matchToggleCommand(text, "/model-invocable")
	if !ok {
		return false, nil
	}
	l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{"text": text, "local": true})

	want, valid := toggleArg(arg, l.ModelInvocableEnabled())
	if !valid {
		return true, l.replyText(sessionID, "usage: /model-invocable [on|off]")
	}
	l.SetModelInvocableEnabled(want)

	var b strings.Builder
	fmt.Fprintf(&b, "model_invocable: %s", onOff(want))
	if want {
		names := l.modelCommands()
		if len(names) == 0 {
			b.WriteString("\n(nothing is opted in yet, so this changes nothing until something is: " +
				"name a built-in in config.json's \"model_commands\", or put \"model_invocable: true\" " +
				"in a custom command's or a skill's frontmatter)")
		} else {
			fmt.Fprintf(&b, "\nThe model may now run: %s", strings.Join(names, ", "))
			// The sentence worth saying every time it goes on. A command
			// is what a person types, and the model decides what to run
			// after reading files, command output and whatever an MCP
			// server returned.
			b.WriteString("\nEach runs as a turn of its own in this conversation. " +
				"The model chooses when, from what it has read — so anything on that list is reachable " +
				"from text the model did not write.")
		}
		if refused := l.refusedInvocable(); len(refused) > 0 {
			fmt.Fprintf(&b, "\nNot offered: %s", strings.Join(refused, "; "))
		}
	}
	b.WriteString(l.persist(func(path string) error { return config.SetModelInvocableInFile(path, want) }))

	l.announceConfig(sessionID)
	return true, l.replyText(sessionID, b.String())
}

// refusedInvocable names each command that asked to be model-invocable
// and was not allowed to be, with the reason.
//
// Said rather than left as a frontmatter line that quietly did nothing:
// somebody who wrote model_invocable and finds their command missing from
// the list deserves to know it was read and refused.
func (l *Loop) refusedInvocable() []string {
	var out []string
	for _, c := range l.CommandList() {
		if c.Refused != "" {
			out = append(out, "/"+c.Name+" — "+c.Refused)
		}
	}
	return out
}
