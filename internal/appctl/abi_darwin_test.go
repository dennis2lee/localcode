//go:build darwin

package appctl

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The macOS bindings called for real, on whatever architecture the test
// binary is (arm64, and amd64 under Rosetta): every value crosses the
// call the way the backend relies on. Nothing here posts input, takes a
// picture, or asks the person for a permission; what needs the
// Accessibility permission is skipped without it.

func TestMacLoad(t *testing.T) {
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	if axGetWindow == nil {
		t.Error("_AXUIElementGetWindow is missing: windows could not be told apart")
	}
}

func TestMacStrings(t *testing.T) {
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"", "AXButton", "한글 입력 테스트", "emoji 😀 and NUL\x00 inside"} {
		ref := cfStr(s)
		if ref == 0 {
			t.Fatalf("cfStr(%q) = 0", s)
		}
		got := goStr(ref)
		release(ref)
		want := s
		if i := strings.IndexByte(s, 0); i >= 0 {
			// The text read back stops at a NUL, as a C string does.
			want = s[:i]
		}
		if got != want {
			t.Errorf("goStr(cfStr(%q)) = %q", s, got)
		}
	}
	a, b := cfStr("a"), cfStr("b")
	arr := cfArrayOf([]uintptr{a, b})
	release(a)
	release(b)
	vals := cfArray(arr)
	if len(vals) != 2 || goStr(vals[0]) != "a" || goStr(vals[1]) != "b" {
		t.Errorf("cfArray = %d values", len(vals))
	}
	release(arr)
	key := cfStr("k")
	d := cfDict(key, cfBooleanTrue)
	if !dictBool(d, key) {
		t.Error("dictBool of a true value is false")
	}
	release(d)
	release(key)
}

func TestMacProcInfo(t *testing.T) {
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	p, ok := procInfo(int32(os.Getpid()))
	if !ok {
		t.Fatal("procInfo of this process failed")
	}
	if p.uid != uint32(os.Geteuid()) || p.ppid != int32(os.Getppid()) {
		t.Errorf("uid %d ppid %d, want %d and %d", p.uid, p.ppid, os.Geteuid(), os.Getppid())
	}
	started := time.UnixMicro(int64(p.created))
	if d := time.Since(started); d < 0 || d > time.Hour {
		t.Errorf("process start %v is not a moment ago", started)
	}
	exe, _ := os.Executable()
	exe, _ = filepath.EvalSymlinks(exe)
	if p.path != exe {
		t.Errorf("path %q, want %q", p.path, exe)
	}
	if _, ok := procInfo(-1); ok {
		t.Error("procInfo(-1) succeeded")
	}
}

func TestMacBundleOf(t *testing.T) {
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	b := New(Options{}).(*backend)
	const textEdit = "/System/Applications/TextEdit.app/Contents/MacOS/TextEdit"
	if _, err := os.Stat(textEdit); err != nil {
		t.Skip("no TextEdit here")
	}
	if got := bundleOf(textEdit); got != "com.apple.TextEdit" {
		t.Errorf("bundleOf(TextEdit) = %q", got)
	}
	if got := bundleOf("/usr/bin/true"); got != "" {
		t.Errorf("bundleOf(/usr/bin/true) = %q", got)
	}
	if got := bundleOf("/nowhere/Gone.app/Contents/MacOS/Gone"); got != "" {
		t.Errorf("bundleOf(an app that is not there) = %q", got)
	}
	// What macOS has for running processes: none for this test, and
	// Finder's own when it runs (read only; nothing is asked of it).
	if got := runningBundleID(int32(os.Getpid())); got != "" {
		t.Errorf("runningBundleID(this test) = %q", got)
	}
	if out, err := exec.Command("pgrep", "-x", "Finder").Output(); err == nil {
		pid, _ := strconv.Atoi(strings.Fields(string(out))[0])
		if got := runningBundleID(int32(pid)); got != "com.apple.finder" {
			t.Errorf("runningBundleID(Finder) = %q", got)
		}
		p, _ := procInfo(int32(pid))
		if got := b.bundleFor(int32(pid), p.created, p.path); got != "com.apple.finder" {
			t.Errorf("bundleFor(Finder) = %q", got)
		}
	}
	// An app's folder is found whatever the case of its extension (the
	// file system ignores it): a Terminal in Term.App is still Terminal.
	dir := t.TempDir()
	const plist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.apple.Terminal</string>
<key>CFBundleExecutable</key><string>Terminal</string>
</dict></plist>`
	for _, name := range []string{"Term.app", "Term.App", "Term.APP"} {
		exe := filepath.Join(dir, name, "Contents", "MacOS", "Terminal")
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := bundleOf(exe); got != "com.apple.Terminal" {
			t.Errorf("bundleOf(%s) = %q", name, got)
		}
	}
	if got := appName("/Applications/LocalCode.app/Contents/MacOS/localcode"); got != "LocalCode" {
		t.Errorf("appName = %q", got)
	}
	// The app macOS asks about is the outermost one this test runs in
	// (the terminal or the editor), or none under launchd alone.
	t.Logf("holder: %q", b.trustHolder())
}

func TestMacWindowList(t *testing.T) {
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	// The window list needs no permission; a session with no screen has
	// none to list.
	all := cgWindows(cgListAll|cgListExcludeDesktopElements, 0)
	for _, w := range all {
		if w.wid == 0 || w.pid <= 0 {
			t.Fatalf("window %+v", w)
		}
		if w.alpha < 0 || w.alpha > 1 {
			t.Errorf("window %d alpha %v", w.wid, w.alpha)
		}
		one, ok := cgWindowByID(w.wid)
		if ok && (one.pid != w.pid || one.wid != w.wid) {
			t.Errorf("cgWindowByID(%d) = %+v, listed %+v", w.wid, one, w)
		}
		break
	}
	if _, ok := cgWindowByID(0xFFFFFFF0); ok {
		t.Error("a window that is not there was found")
	}
}

func TestMacInputState(t *testing.T) {
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	// Reading the counters and the held keys posts nothing.
	a := inputCount()
	b := inputCount()
	if b < a {
		t.Errorf("the input count went down: %d then %d", a, b)
	}
	_ = heldDown()
	_ = isSecureEventInputEnabled()
	if _, ok := cursor(); !ok {
		t.Error("the pointer's place could not be read")
	}
}

func TestMacKeyCodeFor(t *testing.T) {
	if err := macLoad(); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"a", "z", "1", "/", "plus"} {
		f, err := keyCodeFor(k)
		if err != nil {
			t.Errorf("keyCodeFor(%q): %v", k, err)
			continue
		}
		if f.code >= maxCharacterKeyCodes || macCodeNames[f.code] != "" {
			t.Errorf("keyCodeFor(%q) = %#x, a named key", k, f.code)
		}
		if f.plain == "" {
			t.Errorf("keyCodeFor(%q): the key types nothing without Shift", k)
		}
	}
	if _, err := keyCodeFor("한"); err == nil {
		t.Error("a Hangul syllable has a key")
	}
}

func TestMacAvailable(t *testing.T) {
	b := New(Options{}).(*backend)
	// The presence watch reads the input bindings, which the fake tests
	// replace: it ends with this test.
	b.watch.stop = make(chan struct{})
	t.Cleanup(func() {
		close(b.watch.stop)
		b.watch.mu.Lock()
		done := b.watch.done
		b.watch.mu.Unlock()
		if done != nil {
			<-done
		}
	})
	ok, why := b.Available()
	if b.loadErr != nil {
		t.Fatal(b.loadErr)
	}
	if !ok {
		if why == "" {
			t.Error("unavailable with no reason")
		}
		t.Logf("not available here: %s", why)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	wins, err := b.Windows(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range wins {
		if _, err := ParseToken(b.secret, w.Token); err != nil {
			t.Errorf("window %d: token: %v", w.Handle, err)
		}
	}
	t.Logf("%d windows", len(wins))
}
