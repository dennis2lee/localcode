package appctl

import (
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Which windows may not be connected or acted on, what the picker warns
// about, and when the backend as a whole cannot work. Pure functions of
// what the Windows backend measured, so every platform tests the rules;
// backend_windows.go measures and calls them on connect and again before
// every action.

// WindowFlags are the measured facts about a window that refuse it,
// beside its image name and class.
type WindowFlags uint32

const (
	// FlagOwn: the window belongs to localcode itself (this process, or
	// the desktop window's).
	FlagOwn WindowFlags = 1 << iota
	// FlagInvisible: not visible now.
	FlagInvisible
	// FlagCloaked: hidden by the compositor (another virtual desktop, a
	// suspended app).
	FlagCloaked
	// FlagHigherIntegrity: the process runs at a higher integrity level
	// than the daemon. Windows would drop most input to it silently.
	FlagHigherIntegrity
	// FlagTokenUnreadable: the process token could not be opened, which
	// is how a higher integrity level usually shows.
	FlagTokenUnreadable
	// FlagNoPath: the image path could not be resolved.
	FlagNoPath
	// FlagUnresolvedApp: a Store app's frame whose app process could not
	// be found (minimized or suspended), so the image named is only the
	// frame host's. On macOS: an app whose bundle could not be read.
	FlagUnresolvedApp
)

// refusedClasses are window classes refused whatever process owns them:
// console and terminal hosts (a shell is everything at once), and the
// shell's own surfaces (taskbar, desktop), which explorer.exe owns too.
var refusedClasses = map[string]string{
	"consolewindowclass":            "a console window: a shell runs anything",
	"cascadia_hosting_window_class": "a terminal window: a shell runs anything",
	"pseudoconsolewindow":           "a terminal window: a shell runs anything",
	"shell_traywnd":                 "the taskbar",
	"shell_secondarytraywnd":        "the taskbar",
	"progman":                       "the desktop",
	"workerw":                       "the desktop",
}

// refusedImages are images refused whatever their window class.
var refusedImages = map[string]string{
	"windowsterminal.exe": "a terminal: a shell runs anything",
	"openconsole.exe":     "a terminal: a shell runs anything",
	"conhost.exe":         "a console host: a shell runs anything",
	"cmd.exe":             "a shell",
	"powershell.exe":      "a shell",
	"pwsh.exe":            "a shell",
	"wsl.exe":             "a shell",
	"bash.exe":            "a shell",
	"mintty.exe":          "a terminal: a shell runs anything",
	// Terminals with windows of their own, which no console class
	// catches.
	"alacritty.exe":   "a terminal: a shell runs anything",
	"wezterm-gui.exe": "a terminal: a shell runs anything",
	"hyper.exe":       "a terminal: a shell runs anything",
	"tabby.exe":       "a terminal: a shell runs anything",
	"termius.exe":     "a terminal: a shell runs anything",
	"mobaxterm.exe":   "a terminal: a shell runs anything",
	"putty.exe":       "a terminal: a shell runs anything",
	// A shell with a window of its own (WPF), so no console class
	// catches it.
	"powershell_ise.exe": "a shell",
	"taskmgr.exe":        "a system tool",
	"regedit.exe":        "a system tool",
	"mmc.exe":            "a system tool",
	"systemsettings.exe": "a system tool",
	"msconfig.exe":       "a system tool",
	"control.exe":        "a system tool",
	"procexp.exe":        "a system tool",
	"procexp64.exe":      "a system tool",
	"1password.exe":      "a password store",
	"bitwarden.exe":      "a password store",
	"keepassxc.exe":      "a password store",
	"keepass.exe":        "a password store",
	// Remote desktops and virtual machines: what they show is another
	// computer, driven by keys this one sends.
	"mstsc.exe":        "a remote desktop",
	"msrdc.exe":        "a remote desktop",
	"anydesk.exe":      "a remote desktop",
	"teamviewer.exe":   "a remote desktop",
	"vncviewer.exe":    "a remote desktop",
	"vmware.exe":       "a virtual machine",
	"vmplayer.exe":     "a virtual machine",
	"virtualboxvm.exe": "a virtual machine",
	"vmconnect.exe":    "a virtual machine",
	"consent.exe":      "the administrator prompt",
	"logonui.exe":      "the sign-in screen",
	// localcode's own images, for a desktop window that is another
	// process than the daemon (after an update the window fronts a newer
	// daemon started beside it).
	"localcode.exe":     "localcode itself",
	"localcode-gui.exe": "localcode itself",
}

// browserImages are the browsers whose active tab is read and checked
// before every call (URLRefusal).
var browserImages = map[string]bool{
	"msedge.exe":  true,
	"chrome.exe":  true,
	"firefox.exe": true,
	"brave.exe":   true,
	"vivaldi.exe": true,
	"opera.exe":   true,
}

const (
	warnBrowser  = "The model can reach every tab of this window, signed in as you, including tabs opened later."
	warnExplorer = "File Explorer reaches every folder and can open programs. Each action asks."
)

// RefuseReason says why a window may not be connected or acted on, or ""
// when it may. exe is the image name (notepad.exe), class the window
// class; both are compared without case.
func RefuseReason(exe, class string, flags WindowFlags) string {
	switch {
	case flags&FlagOwn != 0:
		return "localcode's own window"
	case flags&FlagInvisible != 0:
		return "the window is hidden"
	case flags&FlagCloaked != 0:
		return "the window is not on this desktop (cloaked)"
	case flags&FlagTokenUnreadable != 0:
		return "the app runs as another user or as administrator (its access could not be read)"
	case flags&FlagHigherIntegrity != 0:
		return "the app runs above localcode's level (as administrator, or as the system)"
	case flags&FlagNoPath != 0:
		return "the app's program file could not be named"
	case flags&FlagUnresolvedApp != 0:
		return "the app in this frame could not be named (minimized or suspended)"
	}
	if why, ok := refusedClasses[strings.ToLower(class)]; ok {
		return why
	}
	if why, ok := refusedImages[strings.ToLower(exe)]; ok {
		return why
	}
	return ""
}

// WarnText is what the picker tells the person before they connect a
// window of this image, or "".
func WarnText(exe string) string {
	e := strings.ToLower(exe)
	switch {
	case browserImages[e]:
		return warnBrowser
	case e == "explorer.exe":
		return warnExplorer
	}
	return ""
}

// AsksEach reports whether every action in a window of exe asks the
// person: File Explorer, which reaches every folder and can open
// programs.
func AsksEach(exe string) bool { return strings.EqualFold(exe, "explorer.exe") }

// IsBrowserImage reports whether exe is a browser whose active tab is
// checked before every call.
func IsBrowserImage(exe string) bool { return browserImages[strings.ToLower(exe)] }

// ElevatedBy says how an elevated daemon came to run as administrator,
// so the refusal can say what to do about it.
type ElevatedBy int

const (
	// ElevatedUnknown: the token did not say, the daemon runs above an
	// administrator's level (a service), or the account has the
	// administrator boundary and something started localcode across it
	// another way.
	ElevatedUnknown ElevatedBy = iota
	// ElevatedStarted: it was started across the account's administrator
	// boundary (Run as administrator, or from a program that runs as
	// administrator). Windows' "full" elevation type. Refused: windows
	// the person raised to administrator through a consent prompt would
	// be in reach.
	ElevatedStarted
	// ElevatedAccount: the account has no administrator boundary, so every
	// program of it runs as administrator: User Account Control is off,
	// or this is the built-in Administrator account. Windows' "default"
	// elevation type at an administrator's level, with one of those two
	// read from the system. Not refused: there is no lower level to start
	// localcode at, and the windows it reaches are the ones any program of
	// the account reaches. Windows above an administrator's level (the
	// system's) stay out of reach.
	ElevatedAccount
)

// HostState is what Available measured of the daemon's own place.
type HostState struct {
	// Elevated: the daemon runs above medium integrity. UIPI keeps a
	// process's input out of windows above its own level only, so an
	// elevated daemon reaches administrators' windows.
	Elevated bool
	// By is how it came to be elevated.
	By ElevatedBy
	// Session is the Windows session id; 0 is the services' session,
	// which has no desktop a person sees.
	Session uint32
	// SessionActive: the session is the active console or remote
	// session (WTSActive), not disconnected.
	SessionActive bool
	// Desktop is the name of the input desktop; "Default" is the
	// person's. A locked screen, the administrator prompt and the
	// secure attention screen are other desktops, or unreadable ("").
	Desktop string
	// SinkErr is why the input watcher could not start, or "".
	SinkErr string
}

// AvailabilityReason says why the backend cannot work in this state, or
// "" when it can.
func AvailabilityReason(h HostState) string {
	switch {
	case h.Elevated && h.By == ElevatedStarted:
		return "localcode was started as administrator (Run as administrator, or from a window that runs as administrator); apps on this computer need it to run as you: close every localcode window and terminal, and start it again from the Start menu"
	case h.Elevated && h.By != ElevatedAccount:
		return "localcode runs as administrator; apps on this computer need it to run as you, without elevation"
	case h.Session == 0:
		return "localcode runs as a service, with no desktop"
	case !h.SessionActive:
		return "this Windows session is disconnected"
	case !strings.EqualFold(h.Desktop, "Default"):
		return "the screen is locked, or Windows is showing a secure prompt"
	case h.SinkErr != "":
		return "the keyboard and mouse watcher could not start: " + h.SinkErr
	}
	return ""
}

// URLRefusal says why a browser whose active tab is at raw may not be
// read or acted on, or "" when it may. local are names and addresses of
// this machine beside the loopback ones every machine has (its host
// names, its interfaces' addresses, the daemon's listen host); names are
// compared without case, addresses as addresses.
//
// The address is refused when it cannot be read, when the scheme is not
// http or https (about:blank aside), and when the host is this machine:
// localcode's own Web UI is served there, and a model that could drive it
// could answer its own permission questions.
func URLRefusal(raw string, local []string) string {
	return urlRefusal(raw, local, "the active tab")
}

// paneSubject names, in a refusal, a page a browser window shows beside
// its active tab, so the refusal does not blame the tab.
const paneSubject = "a page shown beside the active tab (a split view, a side panel or developer tools)"

// urlRefusal is URLRefusal for the page subject names.
func urlRefusal(raw string, local []string, subject string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "the address of " + subject + " could not be read"
	}
	if strings.EqualFold(raw, "about:blank") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return "the address of " + subject + " could not be read"
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return subject + " is not a web page (" + strings.ToLower(u.Scheme) + ":)"
	}
	host := HostOfURL(u)
	if host == "" {
		return "the address of " + subject + " has no host"
	}
	if IsLocalHost(host, local) {
		return subject + " is on this computer (" + host + "), where localcode itself is served"
	}
	return ""
}

// HostOfURL is u's host as compared: lower case, without brackets, port
// or a trailing dot.
func HostOfURL(u *url.URL) string {
	h := strings.ToLower(u.Hostname())
	// Every trailing dot: "localhost.." reaches localhost too.
	return strings.TrimRight(h, ".")
}

// IsLocalHost reports whether host names this machine: localhost and its
// subdomains, a loopback or unspecified address in any spelling a browser
// accepts, or one of local.
func IsLocalHost(host string, local []string) bool {
	host = strings.TrimRight(strings.ToLower(strings.Trim(host, "[]")), ".")
	if host == "" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip, ok := browserIP(host); ok && localIP(ip) {
		return true
	}
	for _, l := range local {
		l = strings.TrimRight(strings.ToLower(strings.Trim(strings.TrimSpace(l), "[]")), ".")
		if l == "" {
			continue
		}
		if l == host {
			return true
		}
		// Compare addresses as addresses: "::1" and "0:0::1" are one.
		if a, ok := browserIP(l); ok {
			if b, ok := browserIP(host); ok && a == b {
				return true
			}
		}
	}
	return false
}

// localIP reports whether ip reaches this machine from itself whatever
// its interfaces: loopback, unspecified, or one of those mapped into
// IPv6.
func localIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsUnspecified()
}

// browserIP reads host as an address the way a browser's URL parser does,
// which takes more than dotted quads: "2130706433", "0x7f.1" and
// "0177.0.0.1" are all 127.0.0.1 there.
func browserIP(host string) (netip.Addr, bool) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip, true
	}
	parts := strings.Split(host, ".")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	if len(parts) == 0 || len(parts) > 4 {
		return netip.Addr{}, false
	}
	nums := make([]uint64, len(parts))
	for i, p := range parts {
		n, ok := ipv4Number(p)
		if !ok {
			return netip.Addr{}, false
		}
		nums[i] = n
	}
	// Every part but the last is one byte; the last fills the rest.
	for _, n := range nums[:len(nums)-1] {
		if n > 255 {
			return netip.Addr{}, false
		}
	}
	last := nums[len(nums)-1]
	if last >= 1<<(8*(5-len(nums))) {
		return netip.Addr{}, false
	}
	var v uint64
	for _, n := range nums[:len(nums)-1] {
		v = v<<8 | n
	}
	v = v<<(8*(5-len(nums))) | last
	var b [4]byte
	b[0], b[1], b[2], b[3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
	return netip.AddrFrom4(b), true
}

// ipv4Number reads one part of a URL host as WHATWG's IPv4 parser does:
// decimal, 0x hex, or 0-prefixed octal.
func ipv4Number(p string) (uint64, bool) {
	if p == "" {
		return 0, false
	}
	base := 10
	switch {
	case len(p) >= 2 && (p[:2] == "0x" || p[:2] == "0X"):
		p, base = p[2:], 16
		if p == "" {
			return 0, true
		}
	case len(p) >= 2 && p[0] == '0':
		p, base = p[1:], 8
	}
	n, err := strconv.ParseUint(p, base, 64)
	if err != nil || n > 1<<32 {
		return 0, false
	}
	return n, true
}

// LocalAddresses are the addresses of this machine's interfaces, for a
// caller that resolves a host name and compares what it gets.
func LocalAddresses() []netip.Addr {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			out = append(out, p.Addr().Unmap())
		}
	}
	return out
}

// pickerTitleMax bounds a window title as the picker and the tool show
// it.
const pickerTitleMax = 120

// CleanTitle is a window title as shown: control, format (bidirectional
// and zero-width) and other invisible characters dropped, runs of space
// made one, cut to 120 characters. A title is chosen by the app, and an
// app can put anything in it.
func CleanTitle(s string) string {
	var b strings.Builder
	n := 0
	space := false
	for _, r := range s {
		if r == utf8.RuneError {
			continue
		}
		if unicode.IsSpace(r) {
			space = b.Len() > 0
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) ||
			unicode.Is(unicode.Variation_Selector, r) ||
			unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) {
			continue
		}
		if space {
			if n+1 >= pickerTitleMax {
				break
			}
			b.WriteByte(' ')
			n++
			space = false
		}
		if n >= pickerTitleMax {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// AddressBarURL is what a browser's address bar shows, as an address to
// check. The bar leaves out "http://" and "https://" for a web page, so a
// host and path with no scheme is taken as https. It shows every other
// scheme, so "javascript:123" or "data:1" is that scheme, never a host
// named javascript on port 123: a word before a colon is read as a host
// with a port only when the word could only be a host (localhost, a name
// with a dot, an address) and digits follow the colon. Anything else
// keeps its scheme, which URLRefusal then refuses unless it is http,
// https or about:blank.
func AddressBarURL(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.Contains(v, "://") {
		return v
	}
	if strings.HasPrefix(v, "[") {
		return "https://" + v
	}
	scheme, rest, ok := strings.Cut(v, ":")
	if !ok || !isSchemeName(scheme) {
		return "https://" + v
	}
	hostLike := strings.EqualFold(scheme, "localhost") || strings.Contains(scheme, ".")
	if hostLike && startsWithDigits(rest) {
		return "https://" + v
	}
	return v
}

// sameAddress reports whether a page's address and what the address bar
// shows (read through AddressBarURL) are one page: host and port, path
// and query alike. The scheme is left aside, since the bar leaves
// "http://" out and AddressBarURL then puts "https://" in, and so are a
// trailing slash and the fragment.
func sameAddress(page, bar string) bool {
	p, err := url.Parse(strings.TrimSpace(page))
	if err != nil || p.Host == "" {
		return false
	}
	b, err := url.Parse(strings.TrimSpace(bar))
	if err != nil {
		return false
	}
	return strings.EqualFold(p.Host, b.Host) &&
		strings.TrimSuffix(p.EscapedPath(), "/") == strings.TrimSuffix(b.EscapedPath(), "/") &&
		p.RawQuery == b.RawQuery
}

// isSchemeName reports whether s can be a URL scheme: a letter, then
// letters, digits, "+", "-" or ".".
func isSchemeName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.'):
		default:
			return false
		}
	}
	return true
}

func startsWithDigits(s string) bool { return s != "" && s[0] >= '0' && s[0] <= '9' }

// otherProgram is how a message to the model names a window that is not
// the connected app's. Never by its program or its class: that would
// tell the model what else the person has open (a password manager, a
// bank), which is none of its business. The daemon's log names it.
const otherProgram = "another program"

// Refusals of input naming the connected app, and of what else is on the
// screen only that it is another program.
func notInFrontReason(exe string) string {
	return exe + " is no longer in front (" + otherProgram + " came forward)"
}

func focusElsewhereReason() string {
	return "the keyboard focus is in " + otherProgram + "'s window"
}

func coveredReason(exe string, x, y int32) string {
	return otherProgram + "'s window is over " + exe + " at (" + strconv.Itoa(int(x)) + ", " + strconv.Itoa(int(y)) + ")"
}

// sameApp reports whether a Store app's frame still hosts the app it
// hosted at connect: the same process, started at the same time. A frame
// whose app process cannot be found now (a minimized or suspended app
// leaves its frame) is not a change; resolved is false then.
func sameApp(wantPID uint32, wantCreated uint64, gotPID uint32, gotCreated uint64, resolved bool) bool {
	if !resolved {
		return true
	}
	return gotPID == wantPID && gotCreated == wantCreated
}
