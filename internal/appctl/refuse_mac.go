package appctl

import "strings"

// Which windows the macOS backend refuses and warns about, and when it
// cannot work at all. Pure functions of what backend_darwin.go measured,
// so every platform tests the rules, as refuse.go does for Windows.
//
// On macOS an app is named by its bundle identifier (com.apple.Terminal),
// which a rename of the .app does not change; the process name is the
// fallback for a program with no bundle. Window.Class carries the bundle
// identifier there.

// refusedBundles are apps refused whatever their window: what a shell or
// a script can be run from, the system's own tools and surfaces, password
// stores, remote desktops, and localcode itself. Compared without case.
var refusedBundles = map[string]string{
	// Terminals.
	"com.apple.terminal":      "a terminal: a shell runs anything",
	"com.googlecode.iterm2":   "a terminal: a shell runs anything",
	"dev.warp.warp-stable":    "a terminal: a shell runs anything",
	"dev.warp.warp":           "a terminal: a shell runs anything",
	"com.mitchellh.ghostty":   "a terminal: a shell runs anything",
	"net.kovidgoyal.kitty":    "a terminal: a shell runs anything",
	"org.alacritty":           "a terminal: a shell runs anything",
	"io.alacritty":            "a terminal: a shell runs anything",
	"com.github.wez.wezterm":  "a terminal: a shell runs anything",
	"co.zeit.hyper":           "a terminal: a shell runs anything",
	"org.tabby":               "a terminal: a shell runs anything",
	"com.panic.prompt3":       "a terminal: a shell runs anything",
	"com.termius-dmg.mac":     "a terminal: a shell runs anything",
	"com.apple.scripteditor2": "a script editor: a script runs anything",
	"com.apple.automator":     "a script runner: a workflow runs anything",
	"com.apple.shortcuts":     "a script runner: a shortcut runs anything",
	// System tools.
	"com.apple.systempreferences": "a system tool",
	"com.apple.activitymonitor":   "a system tool",
	"com.apple.diskutility":       "a system tool",
	"com.apple.directoryutility":  "a system tool",
	"com.apple.keychainaccess":    "a password store",
	"com.apple.passwords":         "a password store",
	"com.1password.1password":     "a password store",
	"com.agilebits.onepassword7":  "a password store",
	"com.bitwarden.desktop":       "a password store",
	"org.keepassxc.keepassxc":     "a password store",
	// Remote desktops and virtual machines: what they show is another
	// computer, driven by keys this one sends.
	"com.apple.screensharing":       "a remote desktop",
	"com.apple.remotedesktop":       "a remote desktop",
	"com.microsoft.rdc.macos":       "a remote desktop",
	"com.microsoft.rdc.mac":         "a remote desktop",
	"com.teamviewer.teamviewer":     "a remote desktop",
	"com.philandro.anydesk":         "a remote desktop",
	"com.realvnc.vncviewer":         "a remote desktop",
	"com.parallels.desktop.console": "a virtual machine",
	"com.vmware.fusion":             "a virtual machine",
	"com.utmapp.utm":                "a virtual machine",
	"org.virtualbox.app.virtualbox": "a virtual machine",
	// The system's own surfaces and prompts.
	"com.apple.loginwindow":                 "the sign-in screen",
	"com.apple.securityagent":               "a system password prompt",
	"com.apple.localauthentication.uiagent": "a system password prompt",
	"com.apple.dock":                        "the Dock",
	"com.apple.systemuiserver":              "the menu bar",
	"com.apple.controlcenter":               "Control Center",
	"com.apple.notificationcenterui":        "Notification Center",
	"com.apple.spotlight":                   "Spotlight",
	"com.apple.windowmanager":               "the window manager",
	"com.apple.wallpaper.agent":             "the desktop",
	// localcode's own: LocalCode.app, and the Terminal launcher that
	// releases before 0.200.0 shipped under the same name.
	"dev.localcode.gui": "localcode itself",
	"dev.localcode.app": "localcode itself",
}

// refusedProcesses are process names refused when the program has no
// bundle identifier (a helper started from a terminal, a window server
// surface). Compared without case.
var refusedProcesses = map[string]string{
	// Terminals built or installed without their app bundle (cargo
	// install, a source build).
	"alacritty":     "a terminal: a shell runs anything",
	"wezterm-gui":   "a terminal: a shell runs anything",
	"wezterm":       "a terminal: a shell runs anything",
	"kitty":         "a terminal: a shell runs anything",
	"ghostty":       "a terminal: a shell runs anything",
	"rio":           "a terminal: a shell runs anything",
	"localcode":     "localcode itself",
	"localcode-gui": "localcode itself",
	"windowserver":  "the window server",
	"loginwindow":   "the sign-in screen",
	"securityagent": "a system password prompt",
	"coreautha":     "a system password prompt",
	"screencapture": "the screenshot tool",
}

// macBrowsers are the browsers whose pages are read and checked before
// every call (URLRefusal), as browserImages are on Windows.
var macBrowsers = map[string]bool{
	"com.apple.safari":                    true,
	"com.apple.safaritechnologypreview":   true,
	"com.google.chrome":                   true,
	"com.google.chrome.beta":              true,
	"com.google.chrome.dev":               true,
	"com.google.chrome.canary":            true,
	"com.google.chrome.for.testing":       true,
	"org.chromium.chromium":               true,
	"com.microsoft.edgemac":               true,
	"com.microsoft.edgemac.beta":          true,
	"com.microsoft.edgemac.dev":           true,
	"com.microsoft.edgemac.canary":        true,
	"org.mozilla.firefox":                 true,
	"org.mozilla.firefoxdeveloperedition": true,
	"org.mozilla.nightly":                 true,
	"com.brave.browser":                   true,
	"com.brave.browser.beta":              true,
	"com.brave.browser.nightly":           true,
	"com.vivaldi.vivaldi":                 true,
	"com.operasoftware.opera":             true,
	"company.thebrowser.browser":          true,
}

const warnFinder = "Finder reaches every folder and can open programs. Each action asks."

// RefuseReasonMac says why a macOS window may not be connected or acted
// on, or "" when it may. bundle is the app's bundle identifier ("" for a
// program without one), exe its process name.
func RefuseReasonMac(bundle, exe string, flags WindowFlags) string {
	switch {
	case flags&FlagOwn != 0:
		return "localcode's own window"
	case flags&FlagInvisible != 0:
		return "the window is hidden"
	case flags&FlagCloaked != 0:
		return "the window is on another Space"
	case flags&FlagTokenUnreadable != 0:
		return "the app runs as another user or as root"
	case flags&FlagNoPath != 0:
		return "the app's program file could not be named"
	case flags&FlagUnresolvedApp != 0:
		return "the app could not be identified"
	}
	if why, ok := refusedBundles[strings.ToLower(bundle)]; ok {
		return why
	}
	if why, ok := refusedProcesses[strings.ToLower(exe)]; ok {
		return why
	}
	return ""
}

// WarnTextMac is what the picker tells the person before they connect a
// window of this app, or "".
func WarnTextMac(bundle string) string {
	b := strings.ToLower(bundle)
	switch {
	case IsBrowserMac(b):
		return warnBrowser
	case b == "com.apple.finder":
		return warnFinder
	}
	return ""
}

// IsBrowserMac reports whether the app with this bundle identifier is a
// browser whose pages are checked before every call: a listed browser,
// or a web app one of them installed, which runs as an app of its own
// (Chromium's "<browser>.app.<id>", Safari's "com.apple.Safari.WebApp.<id>"
// under the "com.apple.Safari.WebApp" host).
func IsBrowserMac(bundle string) bool {
	b := strings.ToLower(bundle)
	if macBrowsers[b] || b == "com.apple.safari.webapp" || strings.HasPrefix(b, "com.apple.safari.webapp.") {
		return true
	}
	if i := strings.Index(b, ".app."); i > 0 {
		return macBrowsers[b[:i]]
	}
	return false
}

// AsksEachMac reports whether every action in the app asks, whatever the
// answers before: Finder, as File Explorer on Windows.
func AsksEachMac(bundle string) bool { return strings.EqualFold(bundle, "com.apple.finder") }

// MacHostState is what the macOS backend measured of its own place.
type MacHostState struct {
	// Trusted: the process may use the Accessibility API and post
	// input (System Settings, Privacy & Security, Accessibility).
	Trusted bool
	// Root: localcode runs as root, which no person's apps do.
	Root bool
	// NoConsole: the session is not the one on the screen (fast user
	// switching put another user there, or this is an SSH login).
	NoConsole bool
	// Locked: the screen is locked or the screen saver asks for a
	// password.
	Locked bool
	// Holder is the app the person grants Accessibility to: LocalCode
	// for the desktop window, the terminal localcode was started from
	// otherwise.
	Holder string
}

// AvailabilityReasonMac says why the macOS backend cannot work in this
// state, or "" when it can.
func AvailabilityReasonMac(h MacHostState) string {
	switch {
	case h.Root:
		return "localcode runs as root; apps on this computer need it to run as you"
	case h.NoConsole:
		return "this macOS session is not the one on the screen"
	case h.Locked:
		return "the screen is locked"
	case !h.Trusted:
		holder := h.Holder
		if holder == "" {
			holder = "the app localcode runs in"
		}
		return "macOS has not allowed " + holder + " to control this computer: turn it on in System Settings, Privacy & Security, Accessibility (after an update of an unsigned app, turn it off and on again)"
	}
	return ""
}
