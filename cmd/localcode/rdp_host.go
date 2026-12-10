package main

import (
	"os"

	"localcode/internal/gui"
	"localcode/internal/rdp"
)

// The desktop window's remote desktop connections, as the daemon reaches
// them. In the window process they are the window's own (gui.RDPHost).
// A daemon started behind the window by an update finds the window's host
// API in its environment (rdp.EnvHost), which is taken out of the
// environment as the process starts, so nothing it runs inherits it, and
// put back for a daemon it is replaced by in turn.

// rdpHostEnv is rdp.EnvHost as this process was given it.
var rdpHostEnv = takeRDPHostEnv()

func takeRDPHostEnv() string {
	v := os.Getenv(rdp.EnvHost)
	if v != "" {
		os.Unsetenv(rdp.EnvHost)
	}
	return v
}

// rdpHost is the remote desktop connections for the daemon being built,
// or nil where there are none: not behind a desktop window on Windows,
// and not behind one that serves other devices, whose browsers would
// drive the person's remote desktops through a conversation.
func rdpHost() rdp.Host {
	if servesBeyond() {
		return nil
	}
	if h := gui.RDPHost(); h != nil {
		return h
	}
	if addr, token, ok := rdp.ParseEnv(rdpHostEnv); ok {
		return rdp.NewClient(addr, token)
	}
	return nil
}

// rdpSuccessorEnv is the environment entry a daemon started in this one's
// place gets, so it can reach the same window's connections.
func rdpSuccessorEnv() []string {
	if servesBeyond() {
		return nil
	}
	v := gui.RDPHostEnv()
	if v == "" {
		v = rdpHostEnv
	}
	if v == "" {
		return nil
	}
	return []string{rdp.EnvHost + "=" + v}
}
