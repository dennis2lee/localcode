package main

import (
	"context"
	"os"
	"path/filepath"

	"localcode/internal/config"
	"localcode/internal/daemon"
	"localcode/internal/dialog"
)

// The desktop window serves its page on a loopback port of its own unless
// it is given an address: --listen, or window_listen in the person's own
// config. An address beyond this computer is how a browser on another
// device opens the same daemon the window shows, and it brings the rules
// --listen brings to every other mode: no install button, no folder
// dialogs, no apps on this computer, and on Windows no remote desktops.

// envTakeoverListen carries the window's address to a daemon started
// behind it by an update. That daemon is handed a loopback listener of
// its own and sees every client through the window's proxy as this
// computer, so without it it would take itself for one nothing else
// reaches. Taken out of the environment as the process starts, as
// rdp.EnvHost is, so nothing it runs inherits it.
const envTakeoverListen = "LOCALCODE_TAKEOVER_LISTEN"

var (
	// windowListenAddr and windowExposed are the window's address and
	// whether it reaches beyond this computer, set by runGUI before the
	// daemon is built.
	windowListenAddr string
	windowExposed    bool

	// takeoverListen is envTakeoverListen as this process was given it.
	takeoverListen = takeTakeoverListenEnv()
)

func takeTakeoverListenEnv() string {
	v := os.Getenv(envTakeoverListen)
	if v != "" {
		os.Unsetenv(envTakeoverListen)
	}
	return v
}

// windowListen is where the desktop window serves: flagListen when --listen
// was given, "" included, else window_listen from the person's own config file
// (configPath, or ~/.localcode/config.json), else "" for a loopback port
// of the window's own. Never from a project's config, which is read in a
// directory somebody else's repository may have chosen.
func windowListen(configPath, home string, flagListen *string) (string, error) {
	if flagListen != nil {
		return *flagListen, nil
	}
	file := configPath
	if file == "" {
		if home == "" {
			return "", nil
		}
		file = filepath.Join(home, ".localcode", "config.json")
	}
	return config.WindowListenIn(file)
}

// windowServesBeyond reports whether a window serving on listen can be
// reached from another computer.
func windowServesBeyond(listen string) bool {
	return listen != "" && !loopbackOnly(listen)
}

// windowRules sets what the window's daemon may do, given where it serves.
// On loopback the person clicking sits at this computer, so the window has
// what needs that: the install button (installing replaces the program on
// this machine), the folder picker and reveal (a dialog opens in front of
// whoever is here), and apps on this computer. Beyond it a browser on
// another device reaches the same daemon, and none of them is offered:
// they are per daemon, not per request, because a remote browser drives
// them through a conversation as well as through their routes.
func windowRules(d *daemon.Daemon, listen string) {
	local := !windowServesBeyond(listen)
	host := "127.0.0.1"
	if listen != "" {
		host = listenHost(listen)
		d.ListenHost = host
	}
	d.AllowUpdateInstall = local
	d.SetAppsListen(host, local)
	if local && dialog.Available() {
		d.PickDirectory = func(ctx context.Context, startDir string) (string, error) {
			return dialog.PickDirectory(ctx, "Choose a workspace folder", startDir)
		}
		d.RevealDirectory = dialog.RevealDirectory
	}
}

// servesBeyond reports whether this process serves beyond loopback as a
// window or as a daemon started behind one.
func servesBeyond() bool {
	return windowExposed || windowServesBeyond(takeoverListen)
}

// listenSuccessorEnv is the environment entry a daemon started in this
// one's place gets: the window's address, or the one this process was
// given in turn.
func listenSuccessorEnv() []string {
	v := windowListenAddr
	if v == "" {
		v = takeoverListen
	}
	if v == "" {
		return nil
	}
	return []string{envTakeoverListen + "=" + v}
}

// successorListen is the address a daemon started by a handoff applies its
// rules to: the window's, when it was started behind one that has an
// address, else the listener it was handed. A handed listener that already
// serves beyond loopback is what the daemon serves on whatever the
// environment says, so the environment can only narrow the rules.
func successorListen(handed string) string {
	if takeoverListen != "" && loopbackOnly(handed) {
		return takeoverListen
	}
	return handed
}
