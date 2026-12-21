//go:build gui && windows

package gui

import (
	"encoding/json"
	"net"
	"net/http"
	"sync"

	webview "github.com/webview/webview_go"

	"localcode/internal/rdp"
)

// The remote desktop panel's connections live here, in the window
// process: each is Windows' Remote Desktop control, a child window of this
// one (internal/rdp). The daemon reaches them directly when it runs in
// this process, and through a loopback listener of this process when it
// runs behind the window after an update (RDPHostEnv).

var (
	rdpMu     sync.Mutex
	rdpNative *rdp.Native
	rdpEnv    string
)

// startRDP makes the host for w and the page's binding to it. Best effort:
// a window that cannot host the control has no remote desktop panel, and
// frameLog says why. On the window's thread, before its loop runs.
func startRDP(w webview.WebView, dispatch func(func())) {
	host, err := rdp.NewNative(uintptr(w.Window()), dispatch, frameLog)
	if err != nil {
		frameLog("remote desktop: %v", err)
		return
	}
	token, err := rdp.NewToken()
	if err != nil {
		frameLog("remote desktop: token: %v", err)
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		frameLog("remote desktop: listen: %v", err)
		return
	}
	go func() { _ = http.Serve(ln, rdp.NewHandler(host, token)) }()
	// Where the page draws a connection: one rectangle, in the window's
	// pixels, or an empty id to draw none. Called on the window's thread.
	w.Bind("lcRDPView", func(spec json.RawMessage) (string, error) {
		var v rdp.ViewSpec
		if err := json.Unmarshal(spec, &v); err != nil {
			return "", err
		}
		return host.View(v), nil
	})
	rdpMu.Lock()
	rdpNative = host
	rdpEnv = rdp.FormatEnv(ln.Addr().String(), token)
	rdpMu.Unlock()
	frameLog("remote desktop host on %s", ln.Addr())
}

// RDPHost is this window's remote desktop connections, or nil when it has
// none.
func RDPHost() rdp.Host {
	rdpMu.Lock()
	defer rdpMu.Unlock()
	if rdpNative == nil {
		return nil
	}
	return rdpNative
}

// RDPHostEnv is the value of rdp.EnvHost for a daemon started behind this
// window, or "" when it has no remote desktop connections to offer.
func RDPHostEnv() string {
	rdpMu.Lock()
	defer rdpMu.Unlock()
	return rdpEnv
}
