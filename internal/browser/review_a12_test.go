package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A browser whose Target.setAutoAttach failed was published anyway, with
// no target guarded: its pages loaded what the deny rules had not been
// asked about.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12ABrowserWhoseGuardFailsIsNotUsed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in browser is a shell script")
	}
	ws := devToolsURL(t, func(c command, answer func(map[string]any, string)) {
		switch c.Method {
		case "Target.setAutoAttach":
			answer(nil, "auto-attach failed")
		case "Target.createTarget":
			answer(map[string]any{"targetId": "T1"}, "")
		case "Target.attachToTarget":
			answer(map[string]any{"sessionId": "S1"}, "")
		default:
			answer(map[string]any{}, "")
		}
	})
	u, _ := url.Parse(ws)
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, profileNameFile), []byte("Default\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	chrome := filepath.Join(t.TempDir(), "stand-in-chrome")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%s\\n%s\\n' > '%s/DevToolsActivePort'\nexec sleep 30\n", u.Port(), u.Path, dataDir)
	if err := os.WriteFile(chrome, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	m := NewManager(Options{ChromePath: chrome, DataDir: dataDir, Block: func(string) bool { return false }})
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if tab, err := m.Tab(ctx, "c1"); err == nil || !strings.Contains(err.Error(), "could not be guarded") {
		t.Fatalf("Tab = %v, %v; want the guard's failure", tab, err)
	}
	// The browser was killed, and the files that say it runs went with it.
	for _, name := range []string{"DevToolsActivePort", ownerFile} {
		if _, err := os.Stat(filepath.Join(dataDir, name)); err == nil {
			t.Errorf("%s is left behind by the browser that was killed", name)
		}
	}
}

// A target attached and detached before guardTarget put its handlers in:
// the detach dropped none, and the handlers stayed for the browser's life.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12ATargetThatGoesBeforeItsSetupLeavesNoHandlers(t *testing.T) {
	sb, _ := newScriptedBrowser(t, nil, nil)
	m, p := managerOn(sb)
	before := sb.conn.HandlerCount()
	for i := range 20 {
		attach, _ := json.Marshal(map[string]any{
			"sessionId":  fmt.Sprintf("ephemeral-%d", i),
			"targetInfo": map[string]string{"targetId": fmt.Sprintf("frame-%d", i), "type": "iframe"},
		})
		detach, _ := json.Marshal(map[string]string{"sessionId": fmt.Sprintf("ephemeral-%d", i)})
		// In the read loop's order: the attach, then at once the detach.
		m.attached(p, attach, "A")
		forgetDetached(p, detach)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		p.guardMu.Lock()
		left := len(p.setting)
		p.guardMu.Unlock()
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d setups never finished", left)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if after := sb.conn.HandlerCount(); after != before {
		t.Errorf("handlers: %d before, %d after every target went", before, after)
	}
}

// A scheme with no "//" had https:// put in front: "mailto:a@b.c" went to
// b.c. "ABOUT:BLANK" was not about:blank.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12NormalizeURLReadsASchemeWithoutSlashes(t *testing.T) {
	for _, raw := range []string{"mailto:user@example.com", "data:text/html,<b>x</b>", "vbscript:msgbox(1)", "about:version", "intranet:/x"} {
		if got, err := NormalizeURL(raw); err == nil {
			t.Errorf("NormalizeURL(%q) = %q; want a refusal", raw, got)
		}
	}
	want := map[string]string{
		"ABOUT:BLANK":         "about:blank",
		"localhost:3000":      "https://localhost:3000",
		"example.com:8080/x":  "https://example.com:8080/x",
		"intranet:8080?q=1":   "https://intranet:8080?q=1",
		"example.com":         "https://example.com",
		"https://example.com": "https://example.com",
	}
	if runtime.GOOS != "windows" {
		want["file:/etc/hosts"] = "file:///etc/hosts"
	}
	for raw, w := range want {
		if got, err := NormalizeURL(raw); err != nil || got != w {
			t.Errorf("NormalizeURL(%q) = %q, %v; want %q", raw, got, err, w)
		}
	}
}

// Closing a conversation's last tab, from the panel or by the page itself,
// kept the files it had opened: a later tab opened them without asking.
// One the conversation is still adopting keeps them.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12ClosingTheLastTabForgetsTheOpenedFiles(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.html")
	allowed := func(m *Manager) bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.fileOK["c1"]) > 0
	}

	sb, _ := newScriptedBrowser(t, nil, nil)
	m, _ := managerOn(sb)
	m.AllowFile("c1", outside)
	if err := m.CloseTabID(context.Background(), "c1", "A"); err != nil {
		t.Fatal(err)
	}
	if allowed(m) {
		t.Error("closing the last tab from the panel kept the opened file")
	}

	sb, _ = newScriptedBrowser(t, nil, nil)
	m, p := managerOn(sb)
	m.AllowFile("c1", outside)
	m.destroyed(p, "A")
	deadline := time.Now().Add(10 * time.Second)
	for {
		m.mu.Lock()
		gone := m.convs["c1"] == nil
		m.mu.Unlock()
		if gone {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the closed page was never dropped")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if allowed(m) {
		t.Error("a last tab that closed itself kept the opened file")
	}

	sb, _ = newScriptedBrowser(t, nil, nil)
	m, _ = managerOn(sb)
	m.AllowFile("c1", outside)
	m.mu.Lock()
	m.adopting["B"] = "c1"
	m.mu.Unlock()
	if err := m.CloseTabID(context.Background(), "c1", "A"); err != nil {
		t.Fatal(err)
	}
	if !allowed(m) {
		t.Error("a page the conversation is still adopting lost the opened file")
	}
}

// A browser that was closed left DevToolsActivePort and localcode-owner on
// the profile, and another localcode read them as a browser in use for as
// long as this process lived. An owner that is another process stays.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12AClosedBrowserLeavesTheProfileFree(t *testing.T) {
	dir := t.TempDir()
	port, owner := filepath.Join(dir, "DevToolsActivePort"), filepath.Join(dir, ownerFile)
	p := &process{dataDir: dir, exited: make(chan struct{})}
	close(p.exited)
	for _, who := range []string{fmt.Sprint(os.Getpid()), "1"} {
		if err := os.WriteFile(port, []byte("9222\n/devtools/browser/x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(owner, []byte(who+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		p.close()
		if _, err := os.Stat(port); err == nil {
			t.Errorf("owner %s: DevToolsActivePort is left after the browser exited", who)
		}
		_, err := os.Stat(owner)
		if mine := who != "1"; mine && err == nil {
			t.Error("this process's owner file is left after its browser exited")
		} else if !mine && err != nil {
			t.Error("another process's owner file was removed")
		}
	}
}
