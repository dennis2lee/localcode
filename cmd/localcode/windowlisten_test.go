package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localcode/internal/appctl"
	"localcode/internal/appctl/appctltest"
	"localcode/internal/daemon"
	"localcode/internal/dialog"
)

// The window's address comes from --listen, else from the person's own
// config file, and never from the project's config in the directory it
// starts in: a repository must not be able to put the API on the network.
func TestWindowListenReadsOnlyThePersonsOwnConfig(t *testing.T) {
	home := t.TempDir()
	project := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(project, ".localcode", "config.json"), `{"window_listen": "0.0.0.0:4096"}`)
	t.Chdir(project)

	if got, err := windowListen("", home, nil); got != "" || err != nil {
		t.Errorf("with only the project's config: %q, %v", got, err)
	}
	own := filepath.Join(home, ".localcode", "config.json")
	write(own, `{"window_listen": "0.0.0.0:5000"}`)
	if got, err := windowListen("", home, nil); got != "0.0.0.0:5000" || err != nil {
		t.Errorf("from the person's own config: %q, %v", got, err)
	}
	named := filepath.Join(home, "named.json")
	write(named, `{"window_listen": "127.0.0.1:6000"}`)
	if got, err := windowListen(named, home, nil); got != "127.0.0.1:6000" || err != nil {
		t.Errorf("from the --config file: %q, %v", got, err)
	}
	if got, err := windowListen(named, home, new("")); got != "" || err != nil {
		t.Errorf(`--listen "" gave %q, %v; want the window's own port`, got, err)
	}
	if got, err := windowListen(named, home, new("0.0.0.0:7000")); got != "0.0.0.0:7000" || err != nil {
		t.Errorf("--listen did not win: %q, %v", got, err)
	}
	write(own, `{"window_listen": "4096"}`)
	if _, err := windowListen("", home, nil); err == nil || !strings.Contains(err.Error(), "window_listen") {
		t.Errorf("a bad value: %v", err)
	}
}

// Beyond this computer the window's daemon offers nothing that needs the
// person to be sitting at it; on loopback it offers all of it.
func TestWindowRulesFollowWhereTheWindowServes(t *testing.T) {
	for _, c := range []struct {
		listen   string
		local    bool
		hostWant string
	}{
		{"", true, ""},
		{"127.0.0.1:4096", true, "127.0.0.1"},
		{"localhost:4096", true, "localhost"},
		{"0.0.0.0:4096", false, "0.0.0.0"},
		{":4096", false, ""},
		{"192.168.1.20:4096", false, "192.168.1.20"},
	} {
		d := &daemon.Daemon{Apps: appctl.NewManager(appctltest.New())}
		windowRules(d, c.listen)
		if d.AllowUpdateInstall != c.local {
			t.Errorf("%q: install allowed %v", c.listen, d.AllowUpdateInstall)
		}
		if ok, why := d.Apps.Available(); ok != c.local {
			t.Errorf("%q: apps available %v (%s)", c.listen, ok, why)
		}
		wantDialogs := c.local && dialog.Available()
		if (d.PickDirectory != nil) != wantDialogs || (d.RevealDirectory != nil) != wantDialogs {
			t.Errorf("%q: picker %v, reveal %v", c.listen, d.PickDirectory != nil, d.RevealDirectory != nil)
		}
		if d.ListenHost != c.hostWant {
			t.Errorf("%q: ListenHost %q, want %q", c.listen, d.ListenHost, c.hostWant)
		}
		if got := windowServesBeyond(c.listen); got == c.local {
			t.Errorf("%q: serves beyond %v", c.listen, got)
		}
	}
}

// Behind a window that serves other devices, the successor answers every
// route itself, the dialogs and the install button included, and the
// refusal of other sites still stands in front of it.
func TestAnExposedWindowKeepsNoRoutesOfItsOwn(t *testing.T) {
	var saw []string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		saw = append(saw, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/api/workspace" {
			json.NewEncoder(w).Encode(map[string]any{"path": "/work", "can_browse": false, "can_reveal": false})
			return
		}
		w.WriteHeader(http.StatusTeapot)
	}))
	defer backend.Close()
	front := httptest.NewServer(exposedSuccessorProxy(strings.TrimPrefix(backend.URL, "http://"), "0.0.0.0:4096"))
	defer front.Close()

	resp, err := http.Get(front.URL + "/api/workspace")
	if err != nil {
		t.Fatal(err)
	}
	var ws map[string]any
	json.NewDecoder(resp.Body).Decode(&ws)
	resp.Body.Close()
	if ws["can_browse"] != false || ws["can_reveal"] != false {
		t.Errorf("the window claimed dialogs it must not open: %v", ws)
	}
	for _, path := range []string{"/api/workspace/browse", "/api/workspace/reveal", "/api/update/install"} {
		resp, err := http.Post(front.URL+path, "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusTeapot {
			t.Errorf("POST %s was answered in front of the successor: %d", path, resp.StatusCode)
		}
	}
	resp, err = http.Get(front.URL + "/api/update")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTeapot {
		t.Errorf("GET /api/update was answered in front of the successor: %d", resp.StatusCode)
	}

	// A page from another site is refused before anything is forwarded.
	before := len(saw)
	req, _ := http.NewRequest("POST", front.URL+"/api/sessions/S1/messages", strings.NewReader(`{}`))
	req.Header.Set("Origin", "http://evil.example")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden || len(saw) != before {
		t.Errorf("another site's page: %d, forwarded %v", resp.StatusCode, saw[before:])
	}
	// A browser on another device, at this computer's address, is not.
	req, _ = http.NewRequest("GET", front.URL+"/api/sessions", nil)
	req.Host = "192.168.1.20:4096"
	req.Header.Set("Origin", "http://192.168.1.20:4096")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTeapot {
		t.Errorf("a browser at the window's address was refused: %d", resp.StatusCode)
	}

	// A window given a name answers to that name, as the daemon given it
	// with --listen does.
	named := httptest.NewServer(exposedSuccessorProxy(strings.TrimPrefix(backend.URL, "http://"), "lc-window.example:4096"))
	defer named.Close()
	req, _ = http.NewRequest("GET", named.URL+"/api/sessions", nil)
	req.Host = "lc-window.example:4096"
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTeapot {
		t.Errorf("a browser at the window's name was refused: %d", resp.StatusCode)
	}
}

// The window's address reaches a daemon started behind it, and only
// through the environment the handoff sets; it does not stay in the
// environment of what that daemon runs.
func TestTheSuccessorAppliesTheWindowsAddress(t *testing.T) {
	saveAddr, saveExposed, saveTakeover := windowListenAddr, windowExposed, takeoverListen
	t.Cleanup(func() { windowListenAddr, windowExposed, takeoverListen = saveAddr, saveExposed, saveTakeover })

	windowListenAddr, takeoverListen = "", ""
	if env := listenSuccessorEnv(); env != nil {
		t.Errorf("a window on its own port passed %v", env)
	}
	if got := successorListen("127.0.0.1:50000"); got != "127.0.0.1:50000" {
		t.Errorf("successorListen = %q", got)
	}

	windowListenAddr = "0.0.0.0:4096"
	if env := listenSuccessorEnv(); len(env) != 1 || env[0] != envTakeoverListen+"=0.0.0.0:4096" {
		t.Errorf("listenSuccessorEnv = %v", env)
	}

	t.Setenv(envTakeoverListen, "0.0.0.0:4096")
	windowListenAddr, takeoverListen = "", takeTakeoverListenEnv()
	if _, ok := os.LookupEnv(envTakeoverListen); ok {
		t.Error("the address stayed in the environment")
	}
	if got := successorListen("127.0.0.1:50000"); got != "0.0.0.0:4096" {
		t.Errorf("the successor applies its rules to %q", got)
	}
	if loopbackOnly(successorListen("127.0.0.1:50000")) {
		t.Error("the successor took itself for loopback only")
	}
	// Passed on again, to a daemon this one hands over to in turn.
	if env := listenSuccessorEnv(); len(env) != 1 || env[0] != envTakeoverListen+"=0.0.0.0:4096" {
		t.Errorf("passed on as %v", env)
	}

	// A loopback address in the environment does not loosen the rules of a
	// daemon handed a listener that serves beyond loopback.
	takeoverListen = "127.0.0.1:9"
	if got := successorListen("0.0.0.0:4096"); got != "0.0.0.0:4096" {
		t.Errorf("a daemon handed 0.0.0.0:4096 applies its rules to %q", got)
	}
}

// Remote desktops are the person's own connections, and a window that
// serves other devices does not give them to the daemon or its successor.
func TestAnExposedWindowHasNoRemoteDesktops(t *testing.T) {
	saveExposed, saveEnv, saveTakeover := windowExposed, rdpHostEnv, takeoverListen
	t.Cleanup(func() { windowExposed, rdpHostEnv, takeoverListen = saveExposed, saveEnv, saveTakeover })
	takeoverListen = ""
	rdpHostEnv = "127.0.0.1:1234 " + strings.Repeat("a", 64)
	windowExposed = false
	if h := rdpHost(); h == nil {
		t.Fatal("the test's host environment is not one rdpHost reads")
	}
	windowExposed = true
	if h := rdpHost(); h != nil {
		t.Errorf("rdpHost = %v", h)
	}
	if env := rdpSuccessorEnv(); env != nil {
		t.Errorf("rdpSuccessorEnv = %v", env)
	}
	windowExposed = false
	if env := rdpSuccessorEnv(); env == nil {
		t.Error("a window on loopback stopped passing its remote desktops on")
	}

	// Nor does a daemon started behind one, whatever it was given.
	takeoverListen = "0.0.0.0:4096"
	if h := rdpHost(); h != nil {
		t.Errorf("behind an exposed window, rdpHost = %v", h)
	}
	if env := rdpSuccessorEnv(); env != nil {
		t.Errorf("behind an exposed window, rdpSuccessorEnv = %v", env)
	}
	takeoverListen = "127.0.0.1:4096"
	if h := rdpHost(); h == nil {
		t.Error("behind a window on loopback, rdpHost = nil")
	}
}
