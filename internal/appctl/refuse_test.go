package appctl

import (
	"strings"
	"testing"
)

// Every class and image the design refuses is refused, without case.
func TestTheDesignsRefusedWindowsAreRefused(t *testing.T) {
	classes := []string{
		"ConsoleWindowClass", "CASCADIA_HOSTING_WINDOW_CLASS", "PseudoConsoleWindow",
		"Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Progman", "WorkerW",
	}
	for _, c := range classes {
		for _, spelled := range []string{c, strings.ToLower(c), strings.ToUpper(c)} {
			if RefuseReason("notepad.exe", spelled, 0) == "" {
				t.Errorf("class %q is not refused", spelled)
			}
		}
	}
	images := []string{
		"WindowsTerminal.exe", "OpenConsole.exe", "conhost.exe", "cmd.exe",
		"powershell.exe", "pwsh.exe", "wsl.exe", "bash.exe", "mintty.exe",
		"Taskmgr.exe", "regedit.exe", "mmc.exe", "SystemSettings.exe",
		"consent.exe", "LogonUI.exe", "localcode.exe", "localcode-gui.exe",
	}
	for _, exe := range images {
		for _, spelled := range []string{exe, strings.ToLower(exe), strings.ToUpper(exe)} {
			if RefuseReason(spelled, "SomeWindowClass", 0) == "" {
				t.Errorf("image %q is not refused", spelled)
			}
		}
	}
}

// Each measured fact refuses on its own, whatever the image.
func TestEachFlagRefusesOnItsOwn(t *testing.T) {
	for _, f := range []WindowFlags{FlagOwn, FlagInvisible, FlagCloaked, FlagHigherIntegrity, FlagTokenUnreadable, FlagNoPath, FlagUnresolvedApp} {
		if RefuseReason("notepad.exe", "Notepad", f) == "" {
			t.Errorf("flag %b does not refuse", f)
		}
	}
	if why := RefuseReason("notepad.exe", "Notepad", 0); why != "" {
		t.Errorf("Notepad with no flag is refused: %s", why)
	}
	// An image that only looks like a refused one is not refused for it.
	for _, exe := range []string{"cmd.exe.bak", "mycmd.exe", "notepad.exe"} {
		if why := RefuseReason(exe, "Notepad", 0); why != "" {
			t.Errorf("%s is refused: %s", exe, why)
		}
	}
}

func TestWarningsAreForBrowsersAndExplorerOnly(t *testing.T) {
	for _, exe := range []string{"msedge.exe", "chrome.exe", "firefox.exe", "brave.exe", "vivaldi.exe", "opera.exe", "MSEDGE.EXE"} {
		if WarnText(exe) != warnBrowser {
			t.Errorf("%s: warning %q", exe, WarnText(exe))
		}
		if !IsBrowserImage(exe) {
			t.Errorf("%s is not a browser", exe)
		}
	}
	if WarnText("explorer.exe") != warnExplorer || WarnText("Explorer.EXE") != warnExplorer {
		t.Errorf("explorer.exe: warning %q", WarnText("explorer.exe"))
	}
	for _, exe := range []string{"notepad.exe", "msedgewebview2.exe", "code.exe"} {
		if WarnText(exe) != "" || IsBrowserImage(exe) {
			t.Errorf("%s warns %q or is a browser", exe, WarnText(exe))
		}
	}
}

func TestAvailabilityNeedsAPersonsDesktop(t *testing.T) {
	ok := HostState{Session: 1, SessionActive: true, Desktop: "Default"}
	if why := AvailabilityReason(ok); why != "" {
		t.Fatalf("a person's desktop is refused: %s", why)
	}
	for name, h := range map[string]HostState{
		"elevated":     {Elevated: true, Session: 1, SessionActive: true, Desktop: "Default"},
		"service":      {Session: 0, SessionActive: true, Desktop: "Default"},
		"disconnected": {Session: 2, SessionActive: false, Desktop: "Default"},
		"locked":       {Session: 1, SessionActive: true, Desktop: "Winlogon"},
		"unreadable":   {Session: 1, SessionActive: true, Desktop: ""},
		"no watcher":   {Session: 1, SessionActive: true, Desktop: "Default", SinkErr: "boom"},
	} {
		if AvailabilityReason(h) == "" {
			t.Errorf("%s: available", name)
		}
	}
	if why := AvailabilityReason(HostState{Session: 1, SessionActive: true, Desktop: "default"}); why != "" {
		t.Errorf("the desktop name's case matters: %s", why)
	}
}

// The address check: what a browser may be on, and every spelling of
// this machine it may not.
func TestURLRefusal(t *testing.T) {
	local := []string{"RUNNER-01", "runner-01.corp.example", "[::1]", "10.1.0.4", "fe80::1"}
	allowed := []string{
		"https://example.com/",
		"http://10.1.0.5:8080/chat",
		"https://192.168.1.10/",
		"about:blank",
		"ABOUT:BLANK",
		"https://localhost.example.com/",
		"https://127.example.com/",
		"https://[2001:db8::1]/",
		"http://runner-02/",
	}
	for _, u := range allowed {
		if why := URLRefusal(u, local); why != "" {
			t.Errorf("%s refused: %s", u, why)
		}
	}
	refused := []string{
		"",
		"   ",
		"not a url",
		"file:///C:/Users/me/.ssh/id_rsa",
		"javascript:alert(1)",
		"edge://settings",
		"chrome://flags",
		"about:settings",
		"data:text/html,hi",
		"view-source:https://example.com/",
		"http://127.0.0.1:4096/",
		"http://10.1.0.4:8080/chat",
		"http://0xa.1.0.4/",
		"http://[fe80::1]:4096/",
		"http://127.1.2.3/",
		"http://localhost:4096/",
		"http://LOCALHOST./",
		"http://app.localhost/",
		"http://[::1]:4096/",
		"http://[0:0:0:0:0:0:0:1]/",
		"http://[::ffff:127.0.0.1]/",
		"http://[::ffff:7f00:1]/",
		"http://0.0.0.0:4096/",
		"http://[::]/",
		"http://2130706433/",
		"http://0x7f000001/",
		"http://0x7f.1/",
		"http://0177.0.0.1/",
		"http://127.1/",
		"http://runner-01:4096/",
		"http://RUNNER-01.corp.example./",
		"https:///nohost",
	}
	for _, u := range refused {
		if URLRefusal(u, local) == "" {
			t.Errorf("%q allowed", u)
		}
	}
}

func TestBrowserIPReadsTheShortForms(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1":  "127.0.0.1",
		"2130706433": "127.0.0.1",
		"0x7f000001": "127.0.0.1",
		"0x7f.1":     "127.0.0.1",
		"127.1":      "127.0.0.1",
		"0177.0.0.1": "127.0.0.1",
		"10.0.258":   "10.0.1.2",
		"0x":         "0.0.0.0",
	}
	for in, want := range cases {
		ip, ok := browserIP(in)
		if !ok || ip.String() != want {
			t.Errorf("browserIP(%q) = %v %v, want %s", in, ip, ok, want)
		}
	}
	for _, in := range []string{"example.com", "1.2.3.4.5", "256.1.1.1", "4294967296", "08.0.0.1", "1..1", ""} {
		if ip, ok := browserIP(in); ok {
			t.Errorf("browserIP(%q) = %v, want not an address", in, ip)
		}
	}
}

func TestCleanTitleDropsWhatAScreenWouldActOn(t *testing.T) {
	cases := map[string]string{
		"Untitled - Notepad":                "Untitled - Notepad",
		"  a\tb\nc  ":                       "a b c",
		"evil\u202egnp.exe":                 "evilgnp.exe",
		"zero\u200bwidth":                   "zerowidth",
		"bell\x07\x1b[31m":                  "bell[31m",
		"한글 제목 😀":                           "한글 제목 😀",
		"\u2066isolate\u2069 and \ufeffbom": "isolate and bom",
	}
	for in, want := range cases {
		if got := CleanTitle(in); got != want {
			t.Errorf("CleanTitle(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("가", 300)
	if got := CleanTitle(long); len([]rune(got)) != pickerTitleMax {
		t.Errorf("a long title is %d characters, want %d", len([]rune(got)), pickerTitleMax)
	}
	spaced := strings.Repeat("ab ", 100)
	got := CleanTitle(spaced)
	if n := len([]rune(got)); n > pickerTitleMax || strings.HasSuffix(got, " ") {
		t.Errorf("a long spaced title is %d characters or ends in a space: %q", n, got)
	}
}
