//go:build windows

package appctl

import (
	"context"
	"testing"
	"unsafe"
)

// The structures handed to Windows by address, at the sizes and offsets
// the SDK headers give them on 64-bit Windows (amd64 and arm64 alike). A
// wrong size here is input that Windows refuses or misreads, and SendInput
// in particular fails whole when cbSize is not its INPUT's.
func TestTheWindowsStructsHaveTheirSDKSizes(t *testing.T) {
	var in inputRec
	var k keybdInput
	var m mouseInput
	cases := []struct {
		name      string
		got, want uintptr
	}{
		{"INPUT", unsafe.Sizeof(in), 40},
		{"INPUT.u", unsafe.Offsetof(in.u), 8},
		{"MOUSEINPUT", unsafe.Sizeof(m), 32},
		{"MOUSEINPUT.dwExtraInfo", unsafe.Offsetof(m.extra), 24},
		{"KEYBDINPUT, padded to the union", unsafe.Sizeof(k), 32},
		{"KEYBDINPUT.dwExtraInfo", unsafe.Offsetof(k.extra), 16},
		{"VARIANT", unsafe.Sizeof(variant{}), 24},
		{"RAWINPUTHEADER", unsafe.Sizeof(rawInputHeader{}), 24},
		{"RAWINPUTDEVICE", unsafe.Sizeof(rawInputDevice{}), 16},
		{"GUITHREADINFO", unsafe.Sizeof(guiThreadInfo{}), 72},
		{"RECT", unsafe.Sizeof(rect{}), 16},
		{"POINT", unsafe.Sizeof(point{}), 8},
		{"BITMAPINFOHEADER", unsafe.Sizeof(bitmapInfoHeader{}), 40},
		{"WNDCLASSEXW", unsafe.Sizeof(wndClassEx{}), 80},
		{"MSG", unsafe.Sizeof(winMsg{}), 48},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s is %d bytes (or at offset %d), want %d", c.name, c.got, c.got, c.want)
		}
	}
}

// IUIAutomationElement declares each property's current getter, then
// the same 32 properties' cached getters in the same order. The slots
// here keep that shape; TestAppsUIASlots pins them against Windows.
func TestTheElementSlotsKeepTheHeadersShape(t *testing.T) {
	pairs := [][2]int{
		{slotElemCurrentProcessID, 52},
		{slotElemCurrentControlType, slotElemCachedControlType},
		{slotElemCurrentName, slotElemCachedName},
		{slotElemCurrentHasKeyboardFocus, slotElemCachedHasKeyboardFocus},
		{slotElemCurrentIsEnabled, slotElemCachedIsEnabled},
		{slotElemCurrentIsPassword, slotElemCachedIsPassword},
		{slotElemCurrentNativeWindow, slotElemCachedNativeWindow},
		{slotElemCurrentIsOffscreen, slotElemCachedIsOffscreen},
		{slotElemCurrentFrameworkID, slotElemCachedFrameworkID},
		{slotElemCurrentBoundingRect, slotElemCachedBoundingRect},
		{30, slotElemCachedClassName},
	}
	for _, p := range pairs {
		if p[1]-p[0] != 32 {
			t.Errorf("current slot %d and cached slot %d are not 32 apart", p[0], p[1])
		}
	}
	// IUIAutomation has 58 slots with IUnknown's; IUIAutomation2's first
	// is the next.
	if slotGetAutoSetFocus != 58 || slotPutAutoSetFocus != 59 {
		t.Errorf("IUIAutomation2 starts at %d", slotGetAutoSetFocus)
	}
	// Each BuildCache twin of a walker step is six slots after it.
	if slotWalkerGetFirstChildBuildCache-slotWalkerGetFirstChild != 6 ||
		slotWalkerGetNextSiblingBuildCache-slotWalkerGetNextSibling != 6 ||
		slotWalkerGetParentBuildCache-slotWalkerGetParent != 6 {
		t.Error("the walker's BuildCache slots are not six after their twins")
	}
}

// The backend starts on any Windows machine and says whether it can
// work, without the end to end gate: this runs in gui-windows.yml.
func TestTheBackendStartsAndSaysWhetherItCanWork(t *testing.T) {
	// Not t.Logf: the backend's threads outlive the test.
	b := New(Options{})
	ok, why := b.Available()
	t.Logf("available: %v %s", ok, why)
	if !ok && why == "" {
		t.Error("unavailable without a reason")
	}
	p := b.Presence()
	if p.LastInputIn == nil {
		t.Error("Presence has no map")
	}
	if !ok {
		return
	}
	ws, err := b.Windows(context.Background())
	if err != nil {
		t.Fatalf("Windows: %v", err)
	}
	for _, w := range ws {
		if w.Token == "" || w.Exe == "" && w.Refused == "" {
			t.Errorf("a listed window has no token, or no image and no refusal: %+v", w)
		}
		if len([]rune(w.Title)) > pickerTitleMax {
			t.Errorf("a title is %d characters long", len([]rune(w.Title)))
		}
	}
	t.Logf("%d windows listed", len(ws))
}
