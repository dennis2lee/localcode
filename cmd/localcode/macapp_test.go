package main

import (
	"regexp"
	"strings"
	"testing"
)

// The macOS release is one program in two places: LocalCode.app, and the
// localcode command, a link scripts/install.sh makes to the binary inside
// the app. An update replaces that binary and nothing else. Three things
// in build/package-mac.sh hold that together, and a change to any of them
// is quiet: the app would open no window, the link would point at nothing,
// or Finder would name a version the app is no longer running.
func TestMacAppIsTheCommandWithTheWindow(t *testing.T) {
	pkg := string(readRepoFile(t, "build", "package-mac.sh"))
	install := string(readRepoFile(t, "scripts", "install.sh"))

	// The binary has the window in it, or --gui has nothing to open.
	if !regexp.MustCompile(`go build -tags gui `).MatchString(pkg) {
		t.Error("build/package-mac.sh does not build with -tags gui: LocalCode.app would have no window to open")
	}
	// A program named localcode-bin opens the TUI by default (guiByDefault),
	// so the launcher has to ask for the window.
	const launcher = `exec "$DIR/localcode-bin" --gui "$@"`
	if !strings.Contains(pkg, launcher) {
		t.Errorf("build/package-mac.sh's launcher is not %s: launched from the Dock, the app would start the TUI with no terminal", launcher)
	}
	if guiByDefault("localcode-bin", true) {
		t.Error("localcode-bin opens the window by default, so the localcode command, a link to it, would too")
	}
	// The file the link points at, and the one --uninstall recognises.
	if !strings.Contains(pkg, `"$APP/Contents/MacOS/${BIN_NAME}-bin"`) {
		t.Error("build/package-mac.sh no longer puts the binary at Contents/MacOS/localcode-bin")
	}
	if !strings.Contains(install, `ln -s "$APP/Contents/MacOS/localcode-bin"`) {
		t.Error("scripts/install.sh no longer links the command to Contents/MacOS/localcode-bin")
	}
	// An update leaves Info.plist as it was installed.
	for _, key := range []string{"CFBundleVersion", "CFBundleShortVersionString"} {
		if strings.Contains(pkg, "<key>"+key+"</key>") {
			t.Errorf("build/package-mac.sh writes %s: after the first update it names the release the app was installed from, not the one running", key)
		}
	}
}
