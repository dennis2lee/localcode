package agent

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"localcode/internal/browser"
	"localcode/internal/config"
	"localcode/internal/tools"
)

// standInBrowser is a program that stands in for Chrome: it writes the
// DevTools port of a server that answers each command with answer, and
// waits to be killed. Returns the program and the profile directory.
func standInBrowser(t *testing.T, answer func(method string) (map[string]any, string)) (string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in browser is a shell script")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
		rw.Flush()
		var mu sync.Mutex
		write := func(p []byte) {
			hdr := []byte{0x81}
			if len(p) < 126 {
				hdr = append(hdr, byte(len(p)))
			} else {
				hdr = append(hdr, 126, byte(len(p)>>8), byte(len(p)))
			}
			mu.Lock()
			defer mu.Unlock()
			_, _ = conn.Write(append(hdr, p...))
		}
		for {
			var b [2]byte
			if _, err := io.ReadFull(rw, b[:]); err != nil {
				return
			}
			n := int(b[1] & 0x7F)
			if n == 126 {
				var ext [2]byte
				if _, err := io.ReadFull(rw, ext[:]); err != nil {
					return
				}
				n = int(binary.BigEndian.Uint16(ext[:]))
			}
			var mask [4]byte
			if _, err := io.ReadFull(rw, mask[:]); err != nil {
				return
			}
			p := make([]byte, n)
			if _, err := io.ReadFull(rw, p); err != nil {
				return
			}
			for i := range p {
				p[i] ^= mask[i%4]
			}
			if b[0]&0x0F == 8 {
				return
			}
			var req struct {
				ID     int64  `json:"id"`
				Method string `json:"method"`
			}
			if json.Unmarshal(p, &req) != nil {
				continue
			}
			result, fail := answer(req.Method)
			msg := map[string]any{"id": req.ID, "result": result}
			if fail != "" {
				msg = map[string]any{"id": req.ID, "error": map[string]any{"code": -32000, "message": fail}}
			}
			out, _ := json.Marshal(msg)
			write(out)
		}
	}))
	t.Cleanup(srv.Close)
	port := strings.TrimPrefix(srv.URL, "http://127.0.0.1:")
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "localcode-profile"), []byte("Default\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	chrome := filepath.Join(t.TempDir(), "stand-in-chrome")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%s\\n/devtools/browser/stand-in\\n' > '%s/DevToolsActivePort'\nexec sleep 30\n", port, dataDir)
	if err := os.WriteFile(chrome, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return chrome, dataDir
}

// standInAnswer is an ordinary browser's answer: one page, one session.
func standInAnswer(method string) (map[string]any, string) {
	switch method {
	case "Target.createTarget":
		return map[string]any{"targetId": "T1"}, ""
	case "Target.attachToTarget":
		return map[string]any{"sessionId": "S1"}, ""
	}
	return map[string]any{}, ""
}

// A page whose address could not be read was taken as allowed: a read of a
// page a rule denies returned its text.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12APageWhoseAddressCannotBeReadIsNotRead(t *testing.T) {
	chrome, dir := standInBrowser(t, func(method string) (map[string]any, string) {
		switch method {
		case "Target.getTargetInfo":
			return nil, "temporary target error"
		case "Runtime.evaluate":
			return map[string]any{"result": map[string]any{"value": map[string]any{
				"url": "https://bank.example/account", "title": "Bank", "text": "ACCOUNT-SECRET-BALANCE", "elements": []any{},
			}}}, ""
		}
		return standInAnswer(method)
	})
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	loop.Config.AddPermissionRuleRuntime("browser", config.PermissionRule{Match: "*bank*", Decision: config.DecisionDeny})
	loop.BrowserViewing = func(string) bool { return true }
	loop.Config.SetBrowserRuntime(true)
	manager := browser.NewManager(browser.Options{ChromePath: chrome, DataDir: dir, Block: BrowserBlock(loop)})
	defer manager.Close()
	in, _ := json.Marshal(map[string]any{"action": "read"})
	res := NewBrowserTool(loop, manager).Execute(WithSessionID(context.Background(), "s1"), in)
	if !res.Refused || strings.Contains(res.Content, "ACCOUNT-SECRET-BALANCE") || !strings.Contains(res.Content, "address could not be read") {
		t.Errorf("read with no address: %+v", res)
	}
}

// An agent whose own rule allows the browser, and a top-level rule that
// denies file pages. A navigate to an outside file asked to read it and
// opened it for the conversation before the deny refused the load.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA12ATopLevelDenyRefusesANavigateBeforeAnythingIsAsked(t *testing.T) {
	chrome, dir := standInBrowser(t, standInAnswer)
	base := t.TempDir()
	work, outside := filepath.Join(base, "work"), filepath.Join(base, "outside")
	for _, d := range []string{work, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	far := filepath.Join(outside, "far.html")
	if err := os.WriteFile(far, []byte("<title>Far</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	loop.Config.AddPermissionRuleRuntime("browser", config.PermissionRule{Match: "file://*", Decision: config.DecisionDeny})
	loop.Config.Agents = map[string]config.AgentConfig{
		"helper": {Permission: map[string]config.ToolPermission{
			"browser": {Rules: []config.PermissionRule{{Match: "*", Decision: config.DecisionAllow}}},
		}},
	}
	asks := &askLog{allow: true}
	reg := tools.NewRegistry(asks.handle)
	reg.Register(tools.ReadFile{})
	reg.Resolver = tools.ComposeResolver(func(ctx context.Context, tool, subject string, static bool) tools.Decision {
		return tools.Decision(loop.Config.ResolvePermissionFor(ctx, tool, subject, static))
	}, tools.Policy{
		SkipAll:        func(context.Context) bool { return false },
		SkipTools:      func(context.Context) bool { return false },
		OutsideAllowed: func(context.Context, tools.OutsideClass) bool { return false },
	})
	loop.Tools = reg
	manager := browser.NewManager(browser.Options{ChromePath: chrome, DataDir: dir, Block: BrowserBlock(loop), FileRoot: func(string) string { return work }})
	defer manager.Close()
	loop.BrowserViewing = func(string) bool { return true }
	loop.Config.SetBrowserRuntime(true)
	reg.Register(NewBrowserTool(loop, manager))
	ctx := config.WithAgent(tools.WithWorkingDir(WithSessionID(context.Background(), "s1"), work), "helper")
	in, _ := json.Marshal(map[string]any{"action": "navigate", "url": far})
	res := reg.Call(ctx, BrowserToolName, in, "call-1")
	if len(asks.asks) != 0 || !res.Refused || !strings.Contains(res.Content, "denied by a permission rule") {
		t.Errorf("navigate: %+v, %d question(s) asked; want a refusal and none", res, len(asks.asks))
	}
}
