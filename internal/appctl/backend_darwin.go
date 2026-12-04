//go:build darwin

package appctl

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The macOS backend: the window list, connecting, and what is known of
// the person at the computer. Windows are the window server's (a
// CGWindowID, its owner's process id and that process's start), read and
// operated through the Accessibility API, pictured with
// CGWindowListCreateImage, and given input posted at the session level,
// where the person's own input is counted apart from it.

// CGWindowListOption values.
const (
	cgListAll                    uint32 = 0
	cgListOnScreenOnly           uint32 = 1 << 0
	cgListIncludingWindow        uint32 = 1 << 3
	cgListExcludeDesktopElements uint32 = 1 << 4
)

// CGEventSourceStateID values.
const (
	cgStatePrivate   int32 = -1
	cgStateHIDSystem int32 = 1
)

// personEventTypes are the CGEventType values counted as the person's
// input: keys, modifiers, mouse buttons, moves and drags, the wheel,
// tablets, gestures, and system keys (volume, brightness). Not
// kCGEventNull (0): the window server counts one in the hardware state,
// now and then, when a process posts its first events, and it is nobody's
// input. Not kCGAnyInputEventType either, which includes it.
var personEventTypes = []uint32{1, 2, 3, 4, 5, 6, 7, 10, 11, 12, 14, 18, 19, 20, 22, 23, 24, 25, 26, 27, 29, 30, 31}

// inputCount is the number of the person's input events the hardware
// state has counted. Events posted at the session level are not in it.
func inputCount() uint64 {
	var n uint64
	for _, t := range personEventTypes {
		n += uint64(cgEventSourceCounter(cgStateHIDSystem, t))
	}
	return n
}

// heldDown reports a key or mouse button the person holds now, in the
// hardware state, which posted events do not change. Autorepeat is not
// counted as input, so a held key is looked for on its own.
func heldDown() bool {
	for code := uint16(0); code < 128; code++ {
		if cgEventSourceKeyState(cgStateHIDSystem, code) {
			return true
		}
	}
	for b := uint32(0); b < 3; b++ {
		if cgEventSourceButtonState(cgStateHIDSystem, b) {
			return true
		}
	}
	return false
}

type backend struct {
	secret []byte
	logf   func(string, ...any)
	ownPID int32
	ownUID uint32
	// ownPath is this program's resolved path.
	ownPath string
	loadErr error
	// src posts every event: a private state, so the person's held
	// modifiers are not merged into the model's keys.
	src uintptr

	mu   sync.Mutex
	live map[*target]struct{}

	// inputLock is the daemon-wide input lock: one app acts at a time.
	inputLock chan struct{}

	watch      presenceWatch
	watchOnce  sync.Once
	promptOnce sync.Once
	recordOnce sync.Once

	holderOnce sync.Once
	holder     string

	infoMu  sync.Mutex
	bundles map[string]string

	namesMu sync.Mutex
	names   []string
	namesAt time.Time

	// logged are the lines logOnce wrote.
	logMu  sync.Mutex
	logged map[string]bool

	// enhanced are the apps whose full Accessibility tree connections
	// turned on (enhance), by process run; enhanceMu is held across the
	// calls that turn it on and off.
	enhanceMu sync.Mutex
	enhanced  map[procKey]*enhancement

	// actedOn is, by app run, the connected window the model's last
	// input or action went to, and when it began (ownMenus).
	actedMu sync.Mutex
	actedOn map[procKey]acting

	// closing counts the closed targets waiting for their call to end
	// to be let go (Close, WaitClosed).
	closing sync.WaitGroup
}

// WaitClosed waits up to d for every closed target to be let go.
func (b *backend) WaitClosed(d time.Duration) {
	done := make(chan struct{})
	go func() {
		b.closing.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}

// acting is the model's last input or action in an app run: the
// connected window it went to, and when it began.
type acting struct {
	t  *target
	at time.Time
}

// noteActed records that the model's input or action on t began at at.
func (b *backend) noteActed(t *target, at time.Time) {
	b.actedMu.Lock()
	defer b.actedMu.Unlock()
	if b.actedOn == nil {
		b.actedOn = map[procKey]acting{}
	}
	b.actedOn[procKey{t.pid, t.created}] = acting{t, at}
}

// actedAt is when the model's last input or action in t's app began,
// when it went to t; zero when it went to another connected window of
// the app, or there was none.
func (b *backend) actedAt(t *target) time.Time {
	b.actedMu.Lock()
	defer b.actedMu.Unlock()
	if a := b.actedOn[procKey{t.pid, t.created}]; a.t == t {
		return a.at
	}
	return time.Time{}
}

// forgetActed drops what noteActed kept of t.
func (b *backend) forgetActed(t *target) {
	b.actedMu.Lock()
	defer b.actedMu.Unlock()
	if k := (procKey{t.pid, t.created}); b.actedOn[k].t == t {
		delete(b.actedOn, k)
	}
}

// enhancement is one app run's tree turned on: how many connections
// count on it, and the attributes they set, to unset.
type enhancement struct {
	n  int
	on []*cfConst
}

// logOnce logs line the first time it comes: what is the same on every
// listing (a process that never answers) is logged once, not every few
// seconds.
func (b *backend) logOnce(line string) {
	b.logMu.Lock()
	seen := b.logged[line]
	if !seen {
		if b.logged == nil || len(b.logged) >= 1024 {
			b.logged = map[string]bool{}
		}
		b.logged[line] = true
	}
	b.logMu.Unlock()
	if !seen {
		b.logf("%s", line)
	}
}

// procKey is one run of a process: its pid and its start time.
type procKey struct {
	pid     int32
	created uint64
}

// supported: macOS has a backend.
const supported = true

// New returns the macOS backend. Nothing runs until it is first used: the
// watch on the person's input starts with the first list, connect or
// presence check.
func New(opts Options) Backend {
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	secret := append([]byte(nil), opts.Secret...)
	if len(secret) == 0 {
		secret = make([]byte, 32)
		_, _ = rand.Read(secret)
	}
	b := &backend{
		secret:    secret,
		logf:      logf,
		ownPID:    int32(os.Getpid()),
		ownUID:    uint32(os.Geteuid()),
		live:      map[*target]struct{}{},
		inputLock: make(chan struct{}, 1),
		bundles:   map[string]string{},
	}
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		b.ownPath = exe
	}
	b.loadErr = macLoad()
	return b
}

// start sets up what every use needs once: the Accessibility timeout,
// the event source, and the watch on the person's input.
func (b *backend) start() {
	if b.loadErr != nil {
		return
	}
	b.watchOnce.Do(func() {
		sys := axCreateSystemWide()
		// Every Accessibility call into an app is bounded: one that does
		// not answer is not responding, not a hang.
		axSetMessagingTimeout(sys, axMessagingTimeout)
		release(sys)
		b.src = cgEventSourceCreate(cgStatePrivate)
		if b.src != 0 {
			// The person's own keyboard and mouse are never held back
			// while the model's events go in.
			cgEventSourceSetSuppression(b.src, 0)
		}
		b.watch.start()
	})
}

func (b *backend) host() MacHostState {
	h := MacHostState{Root: os.Geteuid() == 0}
	if b.loadErr != nil {
		return h
	}
	h.Trusted = axIsProcessTrusted() != 0
	d := cgSessionCopyCurrentDict()
	if d == 0 {
		h.NoConsole = true
	} else {
		if !dictBool(d, cgSessionOnConsoleKey.get()) {
			h.NoConsole = true
		}
		h.Locked = dictBool(d, cgSessionLockedKey.get())
		release(d)
	}
	h.Holder = b.trustHolder()
	return h
}

func (b *backend) Available() (bool, string) {
	if b.loadErr != nil {
		return false, b.loadErr.Error()
	}
	if why := AvailabilityReasonMac(b.host()); why != "" {
		return false, why
	}
	return true, ""
}

func (b *backend) available() error {
	if ok, why := b.Available(); !ok {
		return fmt.Errorf("%w: %s", ErrUnavailable, why)
	}
	return nil
}

// trustHolder names the app macOS asks the person to trust: the app
// responsible for this process, which is the outermost app among it and
// the processes that started it. Terminal for a localcode started in
// Terminal, LocalCode.app's own included (its launcher opens Terminal);
// the desktop window's app when that started it from Finder.
func (b *backend) trustHolder() string {
	b.holderOnce.Do(func() {
		pid := int32(os.Getpid())
		for i := 0; i < 32 && pid > 1; i++ {
			p, ok := procInfo(pid)
			if !ok {
				break
			}
			if name := appName(p.path); name != "" {
				b.holder = name
			}
			pid = p.ppid
		}
	})
	return b.holder
}

// appDir is the .app directory a program path is inside, or "". Its
// extension is matched without case, as the file system does.
func appDir(path string) string {
	i := strings.Index(strings.ToLower(path), ".app/")
	if i < 0 {
		return ""
	}
	return path[:i+len(".app")]
}

// appName is the name of the .app a program path is inside, or "".
func appName(path string) string {
	dir := appDir(path)
	if dir == "" {
		return ""
	}
	return strings.TrimSuffix(filepath.Base(dir), filepath.Ext(dir))
}

// proc is what is known of a process.
type proc struct {
	created uint64
	uid     uint32
	ppid    int32
	path    string
}

// procInfo reads a process's start time (microseconds since 1970), owner
// and parent from the kernel, and its program path.
func procInfo(pid int32) (proc, bool) {
	if pid <= 0 {
		return proc{}, false
	}
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", int(pid))
	if err != nil || kp.Proc.P_pid != pid {
		return proc{}, false
	}
	st := kp.Proc.P_starttime
	p := proc{
		created: uint64(st.Sec)*1_000_000 + uint64(st.Usec),
		uid:     kp.Eproc.Ucred.Uid,
		ppid:    kp.Eproc.Ppid,
	}
	if procPidpath != nil {
		buf := make([]byte, 4096)
		if n := procPidpath(pid, unsafe.Pointer(&buf[0]), uint32(len(buf))); n > 0 && int(n) <= len(buf) {
			p.path = string(buf[:n])
		}
	}
	return p, true
}

// bundleFor is the bundle identifier of the app process pid (started at
// created) runs, or "" for a program with none or one that could not be
// read: what macOS has for the running app, else what the app the
// program's path is inside says. Answers found are kept by process; an
// answer not found is asked again next time.
func (b *backend) bundleFor(pid int32, created uint64, path string) string {
	key := fmt.Sprintf("%d:%d", pid, created)
	b.infoMu.Lock()
	id, ok := b.bundles[key]
	b.infoMu.Unlock()
	if ok {
		return id
	}
	if id = runningBundleID(pid); id == "" {
		id = bundleOf(path)
	}
	if id != "" {
		b.infoMu.Lock()
		if len(b.bundles) > 4096 {
			clear(b.bundles)
		}
		b.bundles[key] = id
		b.infoMu.Unlock()
	}
	return id
}

// bundleOf is the bundle identifier of the app a program path is inside,
// or "" for a program with none or an app whose own description could not
// be read.
func bundleOf(path string) string {
	dir := appDir(path)
	if dir == "" {
		return ""
	}
	raw := []byte(dir)
	url := cfURLCreateFromFileSystemRep(0, unsafe.Pointer(&raw[0]), int64(len(raw)), 1)
	runtime.KeepAlive(raw)
	if url == 0 {
		return ""
	}
	defer release(url)
	bun := cfBundleCreate(0, url)
	if bun == 0 {
		return ""
	}
	defer release(bun)
	return goStr(cfBundleGetIdentifier(bun))
}

// isElectron reports whether an app bundle is built on Electron, whose
// windows are Chromium pages: a line break there is Shift+Return.
func isElectron(path string) bool {
	dir := appDir(path)
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "Contents", "Frameworks", "Electron Framework.framework"))
	return err == nil
}

// cgWindow is one window server window.
type cgWindow struct {
	wid      uint32
	pid      int32
	layer    int64
	bounds   cgRect
	onscreen bool
	// alpha is the window's opacity; a window at 0 shows nothing.
	alpha float64
}

// cgWindows lists the window server's windows, front to back, with opt
// (cgListAll or cgListIncludingWindow with rel).
func cgWindows(opt, rel uint32) []cgWindow {
	list := cgWindowListCopyWindowInfo(opt, rel)
	if list == 0 {
		return nil
	}
	defer release(list)
	var out []cgWindow
	for _, d := range cfArray(list) {
		wid, ok1 := dictInt(d, cgWindowNumber)
		pid, ok2 := dictInt(d, cgWindowOwnerPID)
		if !ok1 || !ok2 {
			continue
		}
		layer, _ := dictInt(d, cgWindowLayer)
		w := cgWindow{wid: uint32(wid), pid: int32(pid), layer: layer, onscreen: dictBool(d, cgWindowIsOnscreen), alpha: 1}
		if a, ok := dictFloat(d, cgWindowAlpha); ok {
			w.alpha = a
		}
		if bd := cfDictionaryGetValue(d, cgWindowBounds); bd != 0 {
			cgRectMakeWithDictionary(bd, &w.bounds)
		}
		out = append(out, w)
	}
	return out
}

// cgWindowByID is one window's entry now, if it is there: asked for
// alone, else looked for in the whole list, which also holds a minimized
// window.
func cgWindowByID(wid uint32) (cgWindow, bool) {
	for _, w := range cgWindows(cgListIncludingWindow, wid) {
		if w.wid == wid {
			return w, true
		}
	}
	for _, w := range cgWindows(cgListAll, 0) {
		if w.wid == wid {
			return w, true
		}
	}
	return cgWindow{}, false
}

// onscreenFront is every window on the screen, front to back.
func onscreenFront() []cgWindow {
	return cgWindows(cgListOnScreenOnly|cgListExcludeDesktopElements, 0)
}

// frontWindow is the frontmost ordinary window on the screen, 0 when none.
func frontWindow() uint32 {
	for _, w := range onscreenFront() {
		if w.layer == 0 {
			return w.wid
		}
	}
	return 0
}

// facts is one window measured.
type facts struct {
	wid       uint32
	pid       int32
	created   uint64
	title     string
	path      string
	exe       string
	bundle    string
	minimized bool
	bounds    cgRect
	flags     WindowFlags
}

func (f facts) refused() string { return RefuseReasonMac(f.bundle, f.exe, f.flags) }

// axWindow is one of an app's Accessibility windows, with what the list
// needs of it.
type axWindow struct {
	el        uintptr
	wid       uint32
	title     string
	subrole   string
	minimized bool
}

// appWindows are an app's Accessibility windows that the window server
// knows by number, each element retained for the caller, and whether the
// app is hidden. A window whose number cannot be read is left out.
func appWindows(app uintptr) (wins []axWindow, hidden bool, code int32) {
	els, code := attrElements(app, attrWindows)
	if code != axSuccess {
		return nil, false, code
	}
	hidden, _ = attrBool(app, attrHidden)
	for _, el := range els {
		wid, code := windowNumber(el)
		if code != axSuccess {
			release(el)
			continue
		}
		min, _ := attrBool(el, attrMinimized)
		wins = append(wins, axWindow{
			el:        el,
			wid:       wid,
			title:     attrString(el, attrTitle),
			subrole:   attrString(el, attrSubrole),
			minimized: min,
		})
	}
	return wins, hidden, axSuccess
}

// listed reports whether a window of this subrole is one a person picks:
// an app's ordinary windows and dialogs, not its palettes and panels,
// which are reached through the window they belong to.
func listed(subrole string) bool {
	switch subrole {
	case "AXStandardWindow", "AXDialog", "AXSystemDialog", "":
		return true
	}
	return false
}

// measure reads one window's facts now, from what the window server and
// the app say of it. aw is the app's Accessibility window for it.
func (b *backend) measure(w cgWindow, aw axWindow, hidden bool) facts {
	f := facts{wid: w.wid, pid: w.pid, title: aw.title, minimized: aw.minimized, bounds: w.bounds}
	p, ok := procInfo(w.pid)
	if !ok {
		f.flags |= FlagNoPath | FlagTokenUnreadable
		return f
	}
	f.created, f.path = p.created, p.path
	f.exe = filepath.Base(p.path)
	f.bundle = b.bundleFor(w.pid, p.created, p.path)
	if f.path == "" {
		f.flags |= FlagNoPath
		f.exe = ""
	}
	if f.bundle == "" && appDir(f.path) != "" {
		// An app that cannot be told apart cannot be judged: a browser
		// taken for another app would have no page checked.
		f.flags |= FlagUnresolvedApp
	}
	if w.pid == b.ownPID || (b.ownPath != "" && f.path == b.ownPath) {
		f.flags |= FlagOwn
	}
	if p.uid != b.ownUID {
		f.flags |= FlagTokenUnreadable
	}
	switch {
	case hidden:
		f.flags |= FlagInvisible
	case !w.onscreen && !aw.minimized:
		// Neither on the screen nor minimized: on another Space, or a
		// full-screen window the person is not looking at.
		f.flags |= FlagCloaked
	}
	return f
}

func (b *backend) window(f facts) Window {
	w := Window{
		Token:     SignToken(b.secret, WindowID{Handle: uint64(f.wid), PID: uint32(f.pid), Created: f.created}),
		Handle:    uint64(f.wid),
		PID:       uint32(f.pid),
		Exe:       f.exe,
		Path:      f.path,
		Title:     CleanTitle(f.title),
		Class:     f.bundle,
		Minimized: f.minimized,
		Refused:   f.refused(),
		Browser:   IsBrowserMac(f.bundle),
		AskEach:   AsksEachMac(f.bundle),
	}
	if w.Refused == "" {
		w.Warn = WarnTextMac(f.bundle)
	}
	return w
}

// KeyRefusal is macOS's: Command is the app's own modifier there.
func (b *backend) KeyRefusal(k KeyCombo, browser bool) string { return KeyRefusalMac(k, browser) }

// CanRequestAccess reports whether apps cannot work for want of the
// Accessibility permission, which RequestAccess has macOS ask for.
func (b *backend) CanRequestAccess() bool {
	if b.loadErr != nil {
		return false
	}
	// The permission is the only thing missing: asking for it while the
	// screen is locked, or for a session not on the screen, puts a
	// prompt where nobody can answer it, and apps would still not work.
	h := b.host()
	return !h.Trusted && !h.Root && !h.NoConsole && !h.Locked
}

// RequestAccess has macOS ask the person, once per run and only while
// localcode is not allowed, to let it control the computer: the system's
// own dialog, which also adds localcode (or the terminal it runs in) to
// the Accessibility list in System Settings. The daemon calls it while
// apps are on and cannot work for want of the permission.
func (b *backend) RequestAccess() {
	if !b.CanRequestAccess() {
		return
	}
	b.promptOnce.Do(func() {
		opts := cfDict(axTrustedCheckOptionPrompt, cfBooleanTrue)
		axIsProcessTrustedWithOptions(opts)
		release(opts)
	})
}

// Windows lists the windows a person can pick, front to back: each app's
// ordinary windows and dialogs, on this Space or minimized. Refused
// windows are listed with the reason; windows on another Space, as
// refused.
func (b *backend) Windows(ctx context.Context) ([]Window, error) {
	b.start()
	if err := b.available(); err != nil {
		return nil, err
	}
	all := cgWindows(cgListAll|cgListExcludeDesktopElements, 0)
	type appInfo struct {
		wins   map[uint32]axWindow
		hidden bool
	}
	apps := map[int32]*appInfo{}
	defer func() {
		for _, a := range apps {
			for _, w := range a.wins {
				release(w.el)
			}
		}
	}()
	var out []Window
	for _, w := range all {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if w.layer != 0 || w.pid <= 0 || w.bounds.Size.W <= 1 || w.bounds.Size.H <= 1 {
			continue
		}
		a, seen := apps[w.pid]
		if !seen {
			a = &appInfo{wins: map[uint32]axWindow{}}
			apps[w.pid] = a
			app := axCreateApplication(w.pid)
			wins, hidden, code := appWindows(app)
			release(app)
			if code != axSuccess && code != axErrNoValue && code != axErrAttributeUnsupported {
				b.logOnce(fmt.Sprintf("apps: windows of process %d: Accessibility error %d", w.pid, code))
			}
			a.hidden = hidden
			for _, aw := range wins {
				if old, dup := a.wins[aw.wid]; dup {
					release(old.el)
				}
				a.wins[aw.wid] = aw
			}
		}
		aw, ok := a.wins[w.wid]
		if !ok || !listed(aw.subrole) {
			continue
		}
		out = append(out, b.window(b.measure(w, aw, a.hidden)))
	}
	return out, nil
}

// find is the window wid of process pid as it is now: the window
// server's entry, and the app's Accessibility window for it, retained.
func (b *backend) find(wid uint32, pid int32) (cgWindow, axWindow, bool, error) {
	w, ok := cgWindowByID(wid)
	if !ok || w.pid != pid {
		return cgWindow{}, axWindow{}, false, fmt.Errorf("%w: the window closed", ErrGone)
	}
	app := axCreateApplication(pid)
	defer release(app)
	wins, hidden, code := appWindows(app)
	if code == axErrCannotComplete {
		return cgWindow{}, axWindow{}, false, fmt.Errorf("%w: the app did not answer", ErrNotResponding)
	}
	var found axWindow
	for _, aw := range wins {
		if aw.wid == wid && found.el == 0 {
			found = aw
			continue
		}
		release(aw.el)
	}
	if found.el == 0 {
		return cgWindow{}, axWindow{}, false, fmt.Errorf("%w: the window closed", ErrGone)
	}
	return w, found, hidden, nil
}

// Attach connects the window a token names, after checking it is still
// that window (the same number, process and process start) and still
// allowed.
func (b *backend) Attach(ctx context.Context, token string) (Target, error) {
	b.start()
	if err := b.available(); err != nil {
		return nil, err
	}
	if axGetWindow == nil {
		return nil, fmt.Errorf("%w: this macOS does not let localcode tell an app's windows apart", ErrUnavailable)
	}
	id, err := ParseToken(b.secret, token)
	if err != nil {
		return nil, err
	}
	w, aw, hidden, err := b.find(uint32(id.Handle), int32(id.PID))
	if err != nil {
		return nil, err
	}
	f := b.measure(w, aw, hidden)
	if f.created != id.Created {
		release(aw.el)
		return nil, fmt.Errorf("%w: the window closed", ErrGone)
	}
	if why := f.refused(); why != "" {
		release(aw.el)
		return nil, fmt.Errorf("%w: %s", ErrRefused, why)
	}
	browser := IsBrowserMac(f.bundle)
	t := &target{
		b:          b,
		wid:        f.wid,
		pid:        f.pid,
		created:    f.created,
		exe:        f.exe,
		path:       f.path,
		bundle:     f.bundle,
		browser:    browser,
		shiftEnter: browser || isElectron(f.path),
		app:        axCreateApplication(f.pid),
		win:        aw.el,
	}
	t.ids = newElementIDs[uintptr](4000, release)
	t.info = b.window(f)
	// Chromium and Electron build their pages' accessibility tree only
	// for a client that asks for it: AXManualAccessibility for Electron,
	// AXEnhancedUserInterface for Chrome. Safari shows its pages without
	// either, and gets neither.
	var asks []*cfConst
	if !strings.HasPrefix(strings.ToLower(f.bundle), "com.apple.safari") {
		if t.shiftEnter {
			asks = append(asks, manualAccessibility)
		}
		if browser {
			asks = append(asks, enhancedUI)
		}
	}
	t.enhanced = b.enhance(t.app, procKey{f.pid, f.created}, asks...)
	b.mu.Lock()
	b.live[t] = struct{}{}
	b.mu.Unlock()
	return t, nil
}

var (
	manualAccessibility = newConst("AXManualAccessibility")
	enhancedUI          = newConst("AXEnhancedUserInterface")
)

// enhance has an app build the Accessibility tree of its pages, as it
// does for VoiceOver, by setting attrs on it, and reports whether this
// connection counts on it: Chrome builds the tree only once
// AXEnhancedUserInterface is set on the app (AXManualAccessibility is not
// enough) and answers the set as not implemented while doing it, Electron
// on AXManualAccessibility. The tree costs the app memory and time, so
// the last connection to that run of the app to close turns off what it
// turned on (unenhance). An attribute already on, a screen reader's, or
// one the app does not answer for, is left alone.
func (b *backend) enhance(app uintptr, k procKey, attrs ...*cfConst) bool {
	if len(attrs) == 0 {
		return false
	}
	b.enhanceMu.Lock()
	defer b.enhanceMu.Unlock()
	if e := b.enhanced[k]; e != nil {
		e.n++
		return true
	}
	e := &enhancement{n: 1}
	for _, a := range attrs {
		on, code := attrBool(app, a)
		if (code == axSuccess && on) || code == axErrCannotComplete {
			continue
		}
		axSetAttributeValue(app, a.get(), cfBooleanTrue)
		e.on = append(e.on, a)
	}
	if len(e.on) == 0 {
		return false
	}
	if b.enhanced == nil {
		b.enhanced = map[procKey]*enhancement{}
	}
	b.enhanced[k] = e
	return true
}

// unenhance is a connection that counts on k's tree closing: the last
// one turns off what was turned on, while that run of the app still runs
// (a new run under the same pid turned on its own).
func (b *backend) unenhance(app uintptr, k procKey) {
	b.enhanceMu.Lock()
	defer b.enhanceMu.Unlock()
	e := b.enhanced[k]
	if e == nil {
		return
	}
	if e.n > 1 {
		e.n--
		return
	}
	delete(b.enhanced, k)
	if p, ok := procInfo(k.pid); !ok || p.created != k.created {
		return
	}
	for _, a := range e.on {
		axSetAttributeValue(app, a.get(), cfBooleanFalse)
	}
}

func (b *backend) forget(t *target) {
	b.mu.Lock()
	delete(b.live, t)
	b.mu.Unlock()
}

// Presence is the person's last input, anywhere and in each connected
// window.
func (b *backend) Presence() Presence {
	b.start()
	last, in := b.watch.snapshot()
	p := Presence{LastInput: last, LastInputIn: map[uint64]time.Time{}}
	b.mu.Lock()
	defer b.mu.Unlock()
	for t := range b.live {
		if at, ok := in[t.wid]; ok {
			p.LastInputIn[uint64(t.wid)] = at
		}
	}
	return p
}

// localNames are this machine's names, refused as a browser's host: its
// host name, short and with .local, and its addresses.
func (b *backend) localNames() []string {
	b.namesMu.Lock()
	defer b.namesMu.Unlock()
	if time.Since(b.namesAt) < time.Minute && b.names != nil {
		return b.names
	}
	var names []string
	if h, err := os.Hostname(); err == nil && h != "" {
		names = append(names, h)
		short, _, _ := strings.Cut(h, ".")
		if short != h {
			names = append(names, short)
		}
		names = append(names, short+".local")
	}
	for _, a := range LocalAddresses() {
		names = append(names, a.String())
	}
	b.names, b.namesAt = names, time.Now()
	return names
}

// presenceWatch follows the person's input: a look every 50 ms at the
// hardware input count, noting when it grew and which window was in front
// then and at the look before (a switch between looks could have come
// after input in either).
type presenceWatch struct {
	mu    sync.Mutex
	count uint64
	last  time.Time
	in    map[uint32]time.Time
	front uint32
	ticks int
	// stop, set by a test before start, ends the looks when closed, and
	// done is closed once they have ended. localcode looks until it exits.
	stop, done chan struct{}
}

func (w *presenceWatch) start() {
	w.mu.Lock()
	w.count = inputCount()
	w.in = map[uint32]time.Time{}
	w.front = frontWindow()
	stop, done := w.stop, make(chan struct{})
	w.done = done
	w.mu.Unlock()
	go func() {
		defer close(done)
		t := time.NewTicker(50 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				w.look()
			case <-stop:
				return
			}
		}
	}()
}

func (w *presenceWatch) look() {
	n := inputCount()
	w.mu.Lock()
	changed := n != w.count
	w.ticks++
	refresh := changed || w.ticks%10 == 0
	w.mu.Unlock()
	if !refresh {
		return
	}
	front := frontWindow()
	now := time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	if changed {
		w.count = n
		w.last = now
		w.in[front] = now
		w.in[w.front] = now
	}
	w.front = front
}

// lastAny is the time of the person's last input anywhere.
func (w *presenceWatch) lastAny() time.Time {
	n := inputCount()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.unseenLocked(n) {
		return time.Now()
	}
	return w.last
}

// lastIn is the time of the person's last input while window wid was in
// front.
func (w *presenceWatch) lastIn(wid uint32) time.Time {
	n := inputCount()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.unseenLocked(n) {
		// Which window had it is not known yet: any could have.
		return time.Now()
	}
	return w.in[wid]
}

// unseenLocked reports whether the input count is n while the last look
// saw another: input the watch, looking every 50 ms, has not seen yet,
// which is the person's now.
func (w *presenceWatch) unseenLocked(n uint64) bool {
	return w.in != nil && n != w.count
}

func (w *presenceWatch) snapshot() (time.Time, map[uint32]time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	in := make(map[uint32]time.Time, len(w.in))
	for k, v := range w.in {
		in[k] = v
	}
	return w.last, in
}
