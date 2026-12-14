package appctl

import (
	"net/url"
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

// An elevated daemon is refused when it was started across the account's
// administrator boundary, with what to do about it, or when how is not
// known. On an account with no such boundary it is not refused.
func TestAnElevatedDaemonByHow(t *testing.T) {
	for by, want := range map[ElevatedBy]string{
		ElevatedStarted: "start it again from the Start menu",
		ElevatedUnknown: "localcode runs as administrator;",
	} {
		h := HostState{Elevated: true, By: by, Session: 1, SessionActive: true, Desktop: "Default"}
		if why := AvailabilityReason(h); !strings.Contains(why, want) {
			t.Errorf("by %d: %q, want %q in it", by, why, want)
		}
	}
	account := HostState{Elevated: true, By: ElevatedAccount, Session: 1, SessionActive: true, Desktop: "Default"}
	if why := AvailabilityReason(account); why != "" {
		t.Errorf("an account with no administrator boundary: %s", why)
	}
	// The rest of the place still counts.
	account.Desktop = "Winlogon"
	if AvailabilityReason(account) == "" {
		t.Error("an account with no administrator boundary, at a locked screen: available")
	}
	// Not elevated, how says nothing.
	if why := AvailabilityReason(HostState{By: ElevatedStarted, Session: 1, SessionActive: true, Desktop: "Default"}); why != "" {
		t.Errorf("not elevated: %s", why)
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
		// Every trailing dot, as the address check strips them: found
		// by the second review, where one was stripped here.
		"http://localhost...:4096/",
		"http://RUNNER-01..:4096/",
	}
	for _, u := range refused {
		if URLRefusal(u, local) == "" {
			t.Errorf("%q allowed", u)
		}
	}
}

// Each of the three takes every trailing dot off, on its own: the
// address check above would pass with one of them taking one.
func TestEveryTrailingDotIsTakenOff(t *testing.T) {
	u, _ := url.Parse("http://LocalHost...:4096/")
	if got := HostOfURL(u); got != "localhost" {
		t.Errorf("HostOfURL = %q", got)
	}
	if !IsLocalHost("localhost...", nil) || !IsLocalHost("127.0.0.1..", nil) {
		t.Error("a loopback name with dots after it is not this computer")
	}
	if !IsLocalHost("runner-01", []string{"RUNNER-01.."}) {
		t.Error("one of this computer's names, written with dots after it, is not this computer")
	}
}

// A page shown beside the active tab is refused as that page: the
// refusal does not tell the model its active tab is what was refused.
func TestARefusedPaneIsNamedAsThePane(t *testing.T) {
	for _, u := range []string{"edge://settings", "http://localhost:4096/", "", "https:///nohost"} {
		tab, pane := urlRefusal(u, nil, "the active tab"), urlRefusal(u, nil, paneSubject)
		if tab == "" || pane == "" {
			t.Fatalf("%q: tab %q, pane %q", u, tab, pane)
		}
		if strings.Contains(pane, "the active tab is") || strings.Contains(pane, "of the active tab") || !strings.Contains(pane, "beside the active tab") {
			t.Errorf("%q: the pane's refusal blames the tab: %s", u, pane)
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

// Review round 1: a WPF shell, and system tools and Remote Desktop, were
// connectable.
func TestTheReviewsMissingImagesAreRefused(t *testing.T) {
	for _, exe := range []string{"powershell_ise.exe", "PowerShell_ISE.exe", "msconfig.exe", "control.exe", "mstsc.exe", "procexp.exe", "procexp64.exe"} {
		if RefuseReason(exe, "HwndWrapper[PowerShell_ISE.exe;;1]", 0) == "" {
			t.Errorf("%s is not refused", exe)
		}
	}
}

// Windows refuses the kinds of app macOS refuses: password stores, remote
// desktops, virtual machines and terminals with windows of their own,
// named in any case.
func TestWindowsRefusesTheKindsMacOSRefuses(t *testing.T) {
	for exe, want := range map[string]string{
		"1Password.exe": "a password store", "Bitwarden.exe": "a password store",
		"KeePassXC.exe": "a password store", "KeePass.exe": "a password store",
		"AnyDesk.exe": "a remote desktop", "TeamViewer.exe": "a remote desktop",
		"vncviewer.exe": "a remote desktop", "msrdc.exe": "a remote desktop",
		"vmware.exe": "a virtual machine", "vmplayer.exe": "a virtual machine",
		"VirtualBoxVM.exe": "a virtual machine", "vmconnect.exe": "a virtual machine",
		"alacritty.exe": "a terminal: a shell runs anything", "wezterm-gui.exe": "a terminal: a shell runs anything",
		"Hyper.exe": "a terminal: a shell runs anything", "Tabby.exe": "a terminal: a shell runs anything",
		"Termius.exe": "a terminal: a shell runs anything", "MobaXterm.exe": "a terminal: a shell runs anything",
		"putty.exe": "a terminal: a shell runs anything",
	} {
		if got := RefuseReason(exe, "SomeWindowClass", 0); got != want {
			t.Errorf("%s: %q, want %q", exe, got, want)
		}
	}
	// Every kind of app refused on macOS for what it reaches beyond its
	// window is refused on Windows too.
	windows := map[string]bool{}
	for _, why := range refusedImages {
		windows[why] = true
	}
	for _, why := range []string{"a password store", "a remote desktop", "a virtual machine", "a terminal: a shell runs anything", "a system tool"} {
		mac := false
		for _, w := range refusedBundles {
			mac = mac || w == why
		}
		if !mac || !windows[why] {
			t.Errorf("%q: refused on macOS %v, on Windows %v", why, mac, windows[why])
		}
	}
}

// What the address bar shows becomes an address to check: a host with no
// scheme is a web page, and every other scheme stays the scheme it is.
// (Review round 1: "javascript:123" was read as https://javascript:123,
// a host on port 123, and allowed.)
func TestTheAddressBarIsReadAsTheBrowserShowsIt(t *testing.T) {
	cases := map[string]string{
		"example.com/path":        "https://example.com/path",
		"example.com:8080/x":      "https://example.com:8080/x",
		"localhost:4096":          "https://localhost:4096",
		"127.0.0.1:4096/chat":     "https://127.0.0.1:4096/chat",
		"[::1]:4096/":             "https://[::1]:4096/",
		"intranet/page":           "https://intranet/page",
		"https://example.com/":    "https://example.com/",
		"edge://settings":         "edge://settings",
		"about:blank":             "about:blank",
		"javascript:123":          "javascript:123",
		"javascript:alert(1)":     "javascript:alert(1)",
		"data:123":                "data:123",
		"data:text/html,hi":       "data:text/html,hi",
		"view-source:example.com": "view-source:example.com",
		"  example.com  ":         "https://example.com",
		"":                        "",
	}
	for in, want := range cases {
		if got := AddressBarURL(in); got != want {
			t.Errorf("AddressBarURL(%q) = %q, want %q", in, got, want)
		}
	}
	// And what it becomes is judged as what it is.
	for _, in := range []string{"javascript:123", "data:123", "localhost:4096", "127.0.0.1:4096/chat"} {
		if URLRefusal(AddressBarURL(in), nil) == "" {
			t.Errorf("%q from the address bar is allowed", in)
		}
	}
	if why := URLRefusal(AddressBarURL("example.com/a"), nil); why != "" {
		t.Errorf("example.com from the address bar is refused: %s", why)
	}
}

// A refusal of input names the connected app, and says only "another
// program" of whatever else is in front, on top or has the focus: the
// model is never told what else the person has open. (Review round 1:
// "keepass.exe (Window class) came forward".)
func TestRefusalsNeverNameAnotherProgram(t *testing.T) {
	msgs := []string{notInFrontReason("notepad.exe"), focusElsewhereReason(), coveredReason("notepad.exe", 10, 20)}
	for _, m := range msgs {
		if !strings.Contains(m, otherProgram) {
			t.Errorf("%q does not say %q", m, otherProgram)
		}
		for _, leak := range []string{".exe (", "class"} {
			if strings.Contains(m, leak) {
				t.Errorf("%q names more than the app: %q", m, leak)
			}
		}
	}
	if m := coveredReason("notepad.exe", 10, 20); !strings.Contains(m, "is over notepad.exe at (10, 20)") {
		t.Errorf("covered: %q", m)
	}
}

// A Store app's frame is the app it hosted at connect; a frame whose app
// cannot be found now (minimized, suspended) has not changed.
func TestAStoreFrameKeepsItsApp(t *testing.T) {
	if !sameApp(40, 7, 40, 7, true) || !sameApp(40, 7, 0, 0, false) {
		t.Error("the same app, or no app found, reads as a change")
	}
	if sameApp(40, 7, 41, 7, true) || sameApp(40, 7, 40, 8, true) {
		t.Error("another app in the frame reads as the same")
	}
}

// The page a browser's address bar shows is found among the window's
// pages by its address, as the bar shows it.
func TestThePageTheAddressBarShowsIsFound(t *testing.T) {
	alike := map[string]string{
		"http://10.1.0.106:47815/chat":   "10.1.0.106:47815/chat",
		"https://example.com/":           "example.com",
		"https://Example.com/a?q=1#part": "example.com/a?q=1",
		"https://example.com/a/":         "https://example.com/a",
		"http://[2001:db8::1]:8080/x":    "[2001:db8::1]:8080/x",
		"edge://settings":                "edge://settings",
		"https://example.com/caf%C3%A9":  "example.com/caf%C3%A9",
	}
	for page, bar := range alike {
		if !sameAddress(page, AddressBarURL(bar)) {
			t.Errorf("%q is not the page the bar shows as %q", page, bar)
		}
	}
	unlike := map[string]string{
		"devtools://devtools/bundled/devtools_app.html": "10.1.0.106:47815/chat",
		"http://10.1.0.106:47815/other":                 "10.1.0.106:47815/chat",
		"http://10.1.0.106:47816/chat":                  "10.1.0.106:47815/chat",
		"https://example.com/a?q=2":                     "example.com/a?q=1",
		"":                                              "example.com",
	}
	for page, bar := range unlike {
		if sameAddress(page, AddressBarURL(bar)) {
			t.Errorf("%q is taken for the page the bar shows as %q", page, bar)
		}
	}
}
