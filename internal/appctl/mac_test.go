package appctl

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

// The macOS rules, which every platform tests: they are pure functions of
// what backend_darwin.go measures.

func TestRefuseReasonMac(t *testing.T) {
	for _, c := range []struct {
		bundle, exe string
		flags       WindowFlags
		refused     bool
	}{
		{"com.apple.TextEdit", "TextEdit", 0, false},
		{"com.apple.Safari", "Safari", 0, false},
		{"com.apple.finder", "Finder", 0, false},
		{"com.apple.Terminal", "Terminal", 0, true},
		{"COM.GOOGLECODE.ITERM2", "iTerm2", 0, true},
		{"com.mitchellh.ghostty", "ghostty", 0, true},
		{"com.apple.systempreferences", "System Settings", 0, true},
		{"com.apple.keychainaccess", "Keychain Access", 0, true},
		{"com.apple.ScreenSharing", "Screen Sharing", 0, true},
		{"com.apple.Spotlight", "Spotlight", 0, true},
		{"dev.localcode.gui", "localcode-gui", 0, true},
		{"", "localcode", 0, true},
		{"", "WindowServer", 0, true},
		{"", "some-helper", 0, false},
		// Terminals run without their app bundle (cargo install).
		{"", "alacritty", 0, true},
		{"", "wezterm-gui", 0, true},
		// Password stores, remote desktops and virtual machines.
		{"com.1password.1password", "1Password", 0, true},
		{"com.bitwarden.desktop", "Bitwarden", 0, true},
		{"org.keepassxc.keepassxc", "KeePassXC", 0, true},
		{"com.philandro.anydesk", "AnyDesk", 0, true},
		{"com.realvnc.vncviewer", "VNC Viewer", 0, true},
		{"com.parallels.desktop.console", "Parallels Desktop", 0, true},
		{"com.vmware.fusion", "VMware Fusion", 0, true},
		{"com.utmapp.UTM", "UTM", 0, true},
		{"com.apple.TextEdit", "TextEdit", FlagOwn, true},
		{"com.apple.TextEdit", "TextEdit", FlagInvisible, true},
		{"com.apple.TextEdit", "TextEdit", FlagCloaked, true},
		{"com.apple.TextEdit", "TextEdit", FlagTokenUnreadable, true},
		{"com.apple.TextEdit", "", FlagNoPath, true},
		{"", "Google Chrome", FlagUnresolvedApp, true},
	} {
		why := RefuseReasonMac(c.bundle, c.exe, c.flags)
		if (why != "") != c.refused {
			t.Errorf("%s %s %b: %q", c.bundle, c.exe, c.flags, why)
		}
	}
}

func TestMacBrowsersWarnAndFinderAsks(t *testing.T) {
	for _, b := range []string{"com.apple.Safari", "com.google.Chrome", "org.mozilla.firefox", "com.microsoft.edgemac", "company.thebrowser.Browser"} {
		if !IsBrowserMac(b) || WarnTextMac(b) != warnBrowser {
			t.Errorf("%s: browser %v, warn %q", b, IsBrowserMac(b), WarnTextMac(b))
		}
	}
	if IsBrowserMac("com.apple.TextEdit") || WarnTextMac("com.apple.TextEdit") != "" {
		t.Error("TextEdit is a browser")
	}
	if !AsksEachMac("com.apple.finder") || WarnTextMac("com.apple.finder") != warnFinder {
		t.Error("Finder does not ask each time")
	}
	if AsksEachMac("com.apple.TextEdit") || !AsksEach("Explorer.EXE") || AsksEach("notepad.exe") {
		t.Error("asks each time where it should not, or not where it should")
	}
}

func TestAvailabilityReasonMac(t *testing.T) {
	if why := AvailabilityReasonMac(MacHostState{Trusted: true}); why != "" {
		t.Errorf("trusted: %q", why)
	}
	for _, c := range []struct {
		h    MacHostState
		want string
	}{
		{MacHostState{Trusted: true, Root: true}, "root"},
		{MacHostState{Trusted: true, NoConsole: true}, "not the one on the screen"},
		{MacHostState{Trusted: true, Locked: true}, "locked"},
		{MacHostState{Holder: "Terminal"}, "allowed Terminal to control"},
		{MacHostState{}, "System Settings, Privacy & Security, Accessibility"},
	} {
		if why := AvailabilityReasonMac(c.h); !strings.Contains(why, c.want) {
			t.Errorf("%+v: %q, want it to say %q", c.h, why, c.want)
		}
	}
}

func TestKeyRefusalMac(t *testing.T) {
	for _, c := range []struct {
		keys    string
		browser bool
		refused bool
	}{
		{"cmd+tab", false, true},
		{"cmd+shift+tab", false, true},
		{"cmd+`", false, true},
		{"cmd+space", false, true},
		{"ctrl+space", false, true},
		{"cmd+option+esc", false, true},
		{"ctrl+cmd+q", false, true},
		{"cmd+shift+q", false, true},
		{"cmd+option+h", false, true},
		{"cmd+option+d", false, true},
		{"cmd+f5", false, true},
		{"ctrl+up", false, true},
		{"ctrl+right", false, true},
		{"ctrl+f3", false, true},
		{"ctrl+f2", false, true},
		{"ctrl+f6", false, true},
		{"ctrl+f5", false, false},
		{"cmd+shift+3", false, true},
		{"cmd+shift+4", false, true},
		{"cmd+shift+5", false, true},
		{"cmd+v", false, true},
		{"cmd+shift+v", false, true},
		{"cmd+option+shift+v", false, true},
		{"super+v", false, true},
		{"f12", true, true},
		{"cmd+option+i", true, true},
		{"cmd+option+j", true, true},
		{"cmd+shift+c", true, true},
		{"cmd+option+i", false, false},
		{"cmd+s", false, false},
		{"cmd+w", false, false},
		{"cmd+a", false, false},
		{"cmd+c", false, false},
		{"cmd+z", false, false},
		{"cmd+shift+z", false, false},
		{"option+left", false, false},
		{"cmd+left", false, false},
		{"enter", false, false},
		{"shift+tab", false, false},
		{"esc", false, false},
		{"f12", false, false},
		{"cmd+l", true, false},
		{"cmd+r", true, false},
	} {
		k, err := ParseKeys(c.keys)
		if err != nil {
			t.Fatalf("%q: %v", c.keys, err)
		}
		why := KeyRefusalMac(k, c.browser)
		if (why != "") != c.refused {
			t.Errorf("%q (browser %v): %q", c.keys, c.browser, why)
		}
	}
}

func TestMacComboStrokes(t *testing.T) {
	k, _ := ParseKeys("cmd+shift+s")
	got, err := MacComboStrokes(k, 0x01)
	if err != nil {
		t.Fatal(err)
	}
	want := []MacStroke{
		{Code: macKeyShift, Down: true, Flags: MacFlagShift},
		{Code: macKeyCommand, Down: true, Flags: MacFlagShift | MacFlagCommand},
		{Code: 0x01, Down: true, Flags: MacFlagShift | MacFlagCommand},
		{Code: 0x01, Flags: MacFlagShift | MacFlagCommand},
		{Code: macKeyCommand, Flags: MacFlagShift},
		{Code: macKeyShift},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("cmd+shift+s:\n got %+v\nwant %+v", got, want)
	}
	// A named key's own code wins over the one given.
	k, _ = ParseKeys("Enter")
	got, _ = MacComboStrokes(k, 0x01)
	if len(got) != 2 || got[0].Code != 0x24 || !got[0].Down || got[1].Down || got[0].Flags != 0 {
		t.Errorf("enter: %+v", got)
	}
	// Every modifier, in the order ctrl, option, shift, cmd, released in
	// reverse.
	k, _ = ParseKeys("ctrl+alt+shift+cmd+f1")
	got, _ = MacComboStrokes(k, 0)
	var order []uint16
	for _, s := range got {
		order = append(order, s.Code)
	}
	if !reflect.DeepEqual(order, []uint16{macKeyControl, macKeyOption, macKeyShift, macKeyCommand, 0x7A, 0x7A, macKeyCommand, macKeyShift, macKeyOption, macKeyControl}) {
		t.Errorf("order %x", order)
	}
	if last := got[len(got)-1]; last.Flags != 0 || last.Down {
		t.Errorf("the last stroke leaves %x held", last.Flags)
	}
	for _, name := range []string{"apps", "printscreen", "f21"} {
		k, _ := ParseKeys(name)
		if _, err := MacComboStrokes(k, 0); err == nil {
			t.Errorf("%s has a Mac key", name)
		}
	}
	for _, c := range []struct {
		keys string
		char bool
	}{{"a", true}, {"/", true}, {"plus", true}, {"enter", false}, {"f5", false}, {"apps", false}, {"cmd", false}} {
		k, _ := ParseKeys(c.keys)
		if MacKeyIsChar(k) != c.char {
			t.Errorf("MacKeyIsChar(%q) = %v", c.keys, !c.char)
		}
	}
}

// typed is what chunks type, in the order they type it: text as text, a
// key by name.
func typed(chunks [][]MacStroke) string {
	var b strings.Builder
	for _, c := range chunks {
		for _, s := range c {
			switch {
			case !s.Down:
			case len(s.Text) > 0:
				b.WriteString(string(utf16.Decode(s.Text)))
			case s.Code == macKeyShift:
			case s.Code == 0x24 && s.Flags&MacFlagShift != 0:
				b.WriteString("<S-ret>")
			case s.Code == 0x24:
				b.WriteString("<ret>")
			case s.Code == 0x30:
				b.WriteString("<tab>")
			}
		}
	}
	return b.String()
}

func TestMacTextChunks(t *testing.T) {
	chunks, err := MacTextChunks("hello\r\nworld\tok\x00!", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := typed(chunks); got != "hello<ret>world<tab>ok!" {
		t.Errorf("typed %q", got)
	}
	chunks, _ = MacTextChunks("a\nb", true)
	if got := typed(chunks); got != "a<S-ret>b" {
		t.Errorf("shift enter: %q", got)
	}
	// Korean, an emoji (a surrogate pair) and long text: every event at
	// most macTextUnits units, every chunk at most chunkUnits, no pair
	// split, and nothing lost.
	text := strings.Repeat("한글 입력😀", 30)
	chunks, err = MacTextChunks(text, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := typed(chunks); got != text {
		t.Errorf("typed %q", got)
	}
	for i, c := range chunks {
		units := 0
		for _, s := range c {
			if len(s.Text) > macTextUnits {
				t.Errorf("chunk %d: an event of %d units", i, len(s.Text))
			}
			if n := len(s.Text); n > 0 && utf16.IsSurrogate(rune(s.Text[n-1])) && s.Text[n-1] < 0xDC00 {
				t.Errorf("chunk %d: an event ends inside a surrogate pair", i)
			}
			if s.Down {
				units += len(s.Text)
			}
		}
		if units > chunkUnits {
			t.Errorf("chunk %d: %d units", i, units)
		}
	}
	if _, err := MacTextChunks(strings.Repeat("x", maxTextUnits+1), false); err == nil {
		t.Error("text past the bound was taken")
	}
}

func TestMacControlTypeAndCan(t *testing.T) {
	for _, c := range []struct {
		role, sub string
		want      string
	}{
		{"AXButton", "", "Button"},
		{"AXTextField", "", "Edit"},
		{"AXTextField", "AXSecureTextField", "Edit"},
		{"AXTextField", "AXSearchField", "Edit"},
		{"AXCheckBox", "AXSwitch", "CheckBox"},
		{"AXRadioButton", "AXTabButton", "TabItem"},
		{"AXRow", "AXOutlineRow", "TreeItem"},
		{"AXRow", "AXTableRow", "DataItem"},
		{"AXStaticText", "", "Text"},
		{"AXWebArea", "", "Document"},
		{"AXSheet", "", "Window"},
		{"AXScrollArea", "", "Pane"},
		{"AXSomethingNew", "", "Custom"},
	} {
		if got := RoleName(MacControlType(c.role, c.sub)); got != c.want {
			t.Errorf("%s/%s: %s, want %s", c.role, c.sub, got, c.want)
		}
	}
	for _, c := range []struct {
		e    MacElement
		want []string
	}{
		{MacElement{Role: "AXButton", Actions: []string{"AXPress"}}, []string{"invoke"}},
		{MacElement{Role: "AXCheckBox", Actions: []string{"AXPress"}}, []string{"toggle"}},
		{MacElement{Role: "AXRadioButton", Actions: []string{"AXPress"}}, []string{"select"}},
		{MacElement{Role: "AXTextField", ValueSettable: true, HasText: true}, []string{"set_value", "text"}},
		{MacElement{Role: "AXTextField", Subrole: "AXSecureTextField", ValueSettable: true, HasText: true}, nil},
		{MacElement{Role: "AXRow", Subrole: "AXOutlineRow", SelectedSettable: true, ExpandSettable: true}, []string{"select", "expand", "collapse"}},
		{MacElement{Role: "AXPopUpButton", Actions: []string{"AXPress", "AXShowMenu"}}, []string{"invoke", "expand"}},
		{MacElement{Role: "AXScrollArea"}, []string{"scroll"}},
		{MacElement{Role: "AXGroup"}, nil},
	} {
		if got := MacCan(c.e); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: %v, want %v", c.e, got, c.want)
		}
	}
}
