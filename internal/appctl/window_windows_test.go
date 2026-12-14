//go:build windows

package appctl

import (
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The window list marks what the backend's rules say of each window:
// File Explorer asks for every action and a browser is a browser. The
// every-action question rests on this mark alone, since the permit check
// reads it from the window.
func TestWindowsWindowMarks(t *testing.T) {
	b := &backend{secret: []byte("k")}
	if w := b.window(facts{exe: "explorer.exe"}); !w.AskEach || w.Browser {
		t.Errorf("File Explorer: ask each %v, browser %v", w.AskEach, w.Browser)
	}
	if w := b.window(facts{exe: "Explorer.EXE"}); !w.AskEach {
		t.Error("File Explorer, named in other case: does not ask each time")
	}
	if w := b.window(facts{exe: "msedge.exe"}); w.AskEach || !w.Browser {
		t.Errorf("Edge: ask each %v, browser %v", w.AskEach, w.Browser)
	}
	if w := b.window(facts{exe: "notepad.exe"}); w.AskEach || w.Browser {
		t.Errorf("Notepad: ask each %v, browser %v", w.AskEach, w.Browser)
	}
}

// At an administrator's level the token says how, and the host state and
// the availability agree with it: the CI runner's processes run as
// administrator, so this reads a real token and the real system there.
func TestWindowsOwnElevationAgreesWithTheHostState(t *testing.T) {
	il, ok := ownIntegrity()
	if !ok || il != integrityHigh {
		t.Skipf("not at an administrator's level (integrity %#x, read %v)", il, ok)
	}
	// What the system says, read here apart from the code under test.
	var typ, n uint32
	if err := windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenElevationType, (*byte)(unsafe.Pointer(&typ)), 4, &n); err != nil {
		t.Fatal(err)
	}
	off := false
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, registry.QUERY_VALUE); err == nil {
		v, _, err := k.GetIntegerValue("EnableLUA")
		off = err == nil && v == 0
		k.Close()
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	rid500 := strings.HasSuffix(u.User.Sid.String(), "-500")
	want := ElevatedUnknown
	switch {
	case typ == 2:
		want = ElevatedStarted
	case typ == 1 && (off || rid500):
		want = ElevatedAccount
	}
	by := ownElevation()
	t.Logf("elevation type %d, EnableLUA 0 %v, %s; by %d (0 unknown, 1 started, 2 account)", typ, off, u.User.Sid, by)
	if by != want {
		t.Errorf("by %d, want %d", by, want)
	}
	h := hostState(false)
	if !h.Elevated || h.By != by {
		t.Fatalf("host state: elevated %v, by %d, want by %d", h.Elevated, h.By, by)
	}
	h.Session, h.SessionActive, h.Desktop = 1, true, "Default"
	if why := AvailabilityReason(h); (why == "") != (by == ElevatedAccount) {
		t.Errorf("by %d: availability %q", by, why)
	}
}
