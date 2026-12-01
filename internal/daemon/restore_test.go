package daemon

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"localcode/internal/config"
	"localcode/internal/sshterm"
)

// Keeping each conversation's SSH terminals on disk for a restart, and
// taking them back: whose files a starting daemon takes, what it does with
// them, and the hand-over in an update.

// fastRestoreKeeping shortens the keeper's clocks for a test.
func fastRestoreKeeping(t *testing.T) {
	t.Helper()
	oldKeep, oldWatch := restoreKeepEvery, restoreWatchEvery
	restoreKeepEvery, restoreWatchEvery = 20*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { restoreKeepEvery, restoreWatchEvery = oldKeep, oldWatch })
}

// restoreDaemon is sshDaemon keeping its terminals in dir.
func restoreDaemon(t *testing.T, dir string) *Daemon {
	t.Helper()
	d, _, _ := sshDaemon(t)
	d.SSHRestoreDir = dir
	t.Cleanup(d.ReleaseRestore)
	return d
}

// sshRec is an SSH file.
type sshRec = restoreRecord[sshterm.SavedConv]

func readRecord(t *testing.T, dir, conv string) (sshRec, bool) {
	t.Helper()
	var rec sshRec
	data, err := os.ReadFile(filepath.Join(dir, conv+".json"))
	if err == nil {
		err = json.Unmarshal(data, &rec)
	}
	if os.IsNotExist(err) {
		return rec, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return rec, true
}

func writeRecord(t *testing.T, dir, conv string, rec any) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(rec)
	if err := os.WriteFile(filepath.Join(dir, conv+".json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// goneProcess is the pid of a process that has exited.
func goneProcess(t *testing.T) int {
	t.Helper()
	name, args := "true", []string{}
	if runtime.GOOS == "windows" {
		name, args = "cmd", []string{"/c", "exit"}
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Run(); err != nil {
		t.Skip(err)
	}
	return cmd.Process.Pid
}

// liveProcess is the pid of a process that runs until the test ends.
func liveProcess(t *testing.T) int {
	t.Helper()
	name, args := "sleep", []string{"60"}
	if runtime.GOOS == "windows" {
		name, args = "ping", []string{"-n", "60", "127.0.0.1"}
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return cmd.Process.Pid
}

func savedOne(addr string) sshterm.SavedConv {
	return sshterm.SavedConv{Last: "t3", Terminals: []sshterm.Saved{{ID: "t3", Spec: "me@" + addr, Opener: sshterm.ByPerson, Dir: "/srv/a"}}}
}

func TestTheTerminalsAreKeptOnDiskWhileTheDaemonRuns(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	d := restoreDaemon(t, dir)
	d.StartRestore(0)
	term, err := d.SSH.Open("s1", "me@"+silentServer(t), sshterm.ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the file written", func() bool { _, ok := readRecord(t, dir, "s1"); return ok })
	rec, _ := readRecord(t, dir, "s1")
	if rec.Owner.PID != os.Getpid() || rec.Owner.Released || len(rec.State.Terminals) != 1 || rec.State.Terminals[0].ID != term.ID {
		t.Fatalf("record %+v", rec)
	}
	if info, err := os.Stat(filepath.Join(dir, "s1.json")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v", info.Mode(), err)
	}
	// Closed, the conversation has none left, and its file goes.
	d.SSH.Remove("s1", term.ID, "test")
	waitUntil(t, "the file removed", func() bool { _, ok := readRecord(t, dir, "s1"); return !ok })
}

func TestAStopReleasesTheTerminalsAndTheNextDaemonRestoresThem(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	first := restoreDaemon(t, dir)
	first.StartRestore(0)
	if _, err := first.SSH.Open("s1", "me@"+addr, sshterm.ByPerson); err != nil {
		t.Fatal(err)
	}
	first.ReleaseRestore()
	first.SSH.CloseAll("stopped", true)
	rec, ok := readRecord(t, dir, "s1")
	if !ok || !rec.Owner.Released || len(rec.State.Terminals) != 1 {
		t.Fatalf("after the stop: %+v %v", rec, ok)
	}
	// Closing after the release does not take the file away.
	time.Sleep(5 * restoreKeepEvery)
	if _, ok := readRecord(t, dir, "s1"); !ok {
		t.Fatal("the release was undone")
	}

	next := restoreDaemon(t, dir)
	next.StartRestore(0)
	terms := next.SSH.List("s1")
	if len(terms) != 1 || terms[0].ID != "t1" || !terms[0].Info().Restored {
		t.Fatalf("restored %v", terms)
	}
	// And kept again, as the next daemon's own.
	waitUntil(t, "rewritten by the next daemon", func() bool {
		rec, ok := readRecord(t, dir, "s1")
		return ok && !rec.Owner.Released && rec.Owner.Token == next.sshKeeper.token
	})
}

func TestAStartTakesOnlyWhatNoRunningDaemonHolds(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: liveProcess(t), Token: "other"}, State: savedOne(addr)})
	d := restoreDaemon(t, dir)
	d.StartRestore(0)
	if terms := d.SSH.List("s1"); len(terms) != 0 {
		t.Fatalf("took a running daemon's terminals: %v", terms)
	}
	if rec, ok := readRecord(t, dir, "s1"); !ok || rec.Owner.Token != "other" {
		t.Fatalf("the running daemon's file changed: %+v %v", rec, ok)
	}
}

func TestAStartTakesTheFilesOfADaemonThatIsGone(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: goneProcess(t), Token: "crashed"}, State: savedOne(addr)})
	d := restoreDaemon(t, dir)
	d.StartRestore(0)
	terms := d.SSH.List("s1")
	if len(terms) != 1 || terms[0].ID != "t3" {
		t.Fatalf("restored %v", terms)
	}
	if i := terms[0].Info(); i.RestoreDir != "/srv/a" || d.SSH.Default("s1") != terms[0] {
		t.Fatalf("info %+v", i)
	}
}

// What a start takes and cannot restore it drops: nothing would ever take
// it later.
func TestAStartDropsWhatItShouldNotRestore(t *testing.T) {
	fastRestoreKeeping(t)
	addr := silentServer(t)
	for name, prepare := range map[string]func(d *Daemon){
		"ssh off":     func(d *Daemon) { d.Loop.Config.SetSSHRuntime(false) },
		"restore off": func(d *Daemon) { d.Loop.Config.SetSSHRestoreRuntime(false) },
		"archived": func(d *Daemon) {
			if _, err := d.Loop.Store.Archive("s1"); err != nil {
				t.Fatal(err)
			}
		},
		"no such conversation": func(d *Daemon) {},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "restore")
			conv := "s1"
			if name == "no such conversation" {
				conv = "s9"
			}
			writeRecord(t, dir, conv, sshRec{Owner: restoreOwner{Released: true}, State: savedOne(addr)})
			d := restoreDaemon(t, dir)
			prepare(d)
			d.StartRestore(0)
			if terms := d.SSH.List(conv); len(terms) != 0 {
				t.Fatalf("restored %v", terms)
			}
			if _, ok := readRecord(t, dir, conv); ok {
				t.Fatal("left on disk")
			}
		})
	}
}

func TestAStartTakesWhatAnotherStartLeftHalfTaken(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: goneProcess(t)}, State: savedOne(addr)})
	taken := filepath.Join(dir, "s1.json"+restoreTakenSuffix+"deadbeef")
	if err := os.Rename(filepath.Join(dir, "s1.json"), taken); err != nil {
		t.Fatal(err)
	}
	// A moment ago it is a start still at work, and left alone.
	d := restoreDaemon(t, dir)
	d.StartRestore(0)
	if len(d.SSH.List("s1")) != 0 {
		t.Fatal("took a file another start is reading")
	}
	old := time.Now().Add(-2 * time.Minute)
	os.Chtimes(taken, old, old)
	next := restoreDaemon(t, dir)
	next.StartRestore(0)
	if len(next.SSH.List("s1")) != 1 {
		t.Fatal("not restored")
	}
	if _, err := os.Stat(taken); !os.IsNotExist(err) {
		t.Fatalf("left behind: %v", err)
	}
}

func TestAnUnreadableFileIsDropped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "restore")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "s1.json"), []byte("{not json"), 0o600)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("left alone"), 0o600)
	d := restoreDaemon(t, dir)
	d.StartRestore(0)
	if _, err := os.Stat(filepath.Join(dir, "s1.json")); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatalf("another file was taken: %v", err)
	}
}

func TestTurningRestoreOffRemovesTheFilesAndOnWritesThemAgain(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	d := restoreDaemon(t, dir)
	d.StartRestore(0)
	if _, err := d.SSH.Open("s1", "me@"+silentServer(t), sshterm.ByPerson); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "written", func() bool { _, ok := readRecord(t, dir, "s1"); return ok })

	d.Loop.Config.SetSSHRestoreRuntime(false)
	d.SetSSHRestore(false)
	if _, ok := readRecord(t, dir, "s1"); ok {
		t.Fatal("kept with restore off")
	}
	time.Sleep(5 * restoreKeepEvery)
	if _, ok := readRecord(t, dir, "s1"); ok {
		t.Fatal("written again with restore off")
	}
	d.SetSSHRestore(true)
	if _, ok := readRecord(t, dir, "s1"); !ok {
		t.Fatal("not written when turned on")
	}
}

func TestTheSettingsRouteTurnsRestoreOffAndSavesIt(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	d, srv, _ := sshDaemon(t)
	d.SSHRestoreDir = dir
	t.Cleanup(d.ReleaseRestore)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(cfgPath, []byte(`{"ssh": true}`), 0o600)
	d.Broker.ConfigPath = cfgPath
	d.StartRestore(0)
	if _, err := d.SSH.Open("s1", "me@"+silentServer(t), sshterm.ByPerson); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "written", func() bool { _, ok := readRecord(t, dir, "s1"); return ok })

	resp := sshRequest(t, "POST", srv.URL+"/api/settings/ssh-restore", map[string]any{"enabled": false}, nil)
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if resp.StatusCode != 200 || body["ssh_restore"] != false || body["persisted"] != true {
		t.Fatalf("answer %d %v", resp.StatusCode, body)
	}
	if d.Loop.Config.SSHRestoreLive() {
		t.Fatal("still on")
	}
	if _, ok := readRecord(t, dir, "s1"); ok {
		t.Fatal("file kept")
	}
	saved, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(saved), `"ssh_restore": false`) {
		t.Fatalf("config.json %s", saved)
	}
	// Another site cannot move it.
	resp = sshRequest(t, "POST", srv.URL+"/api/settings/ssh-restore", map[string]any{"enabled": true}, map[string]string{"Sec-Fetch-Site": "cross-site"})
	resp.Body.Close()
	if resp.StatusCode != 403 || d.Loop.Config.SSHRestoreLive() {
		t.Fatalf("cross-site: %d", resp.StatusCode)
	}
	// And the settings say where it stands.
	resp = sshRequest(t, "GET", srv.URL+"/api/settings", nil, nil)
	body = map[string]any{}
	json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if body["ssh_restore"] != false {
		t.Fatalf("settings %v", body["ssh_restore"])
	}
}

// An update: the successor takes nothing its predecessor holds until the
// predecessor releases it, at the end of its drain, and then takes it.
func TestASuccessorTakesItsPredecessorsTerminalsWhenTheyAreReleased(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	pred := liveProcess(t)
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: pred, Token: "old"}, State: savedOne(addr)})
	d := restoreDaemon(t, dir)
	d.StartRestore(pred)
	time.Sleep(5 * restoreWatchEvery)
	if len(d.SSH.List("s1")) != 0 {
		t.Fatal("taken while the predecessor holds it")
	}
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: pred, Token: "old", Released: true}, State: savedOne(addr)})
	waitUntil(t, "restored after the release", func() bool { return len(d.SSH.List("s1")) == 1 })
}

func TestASuccessorTakesItsPredecessorsTerminalsWhenItIsGone(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	name, args := "sleep", []string{"1"}
	if runtime.GOOS == "windows" {
		name, args = "ping", []string{"-n", "2", "127.0.0.1"}
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	pred := cmd.Process.Pid
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: pred, Token: "old"}, State: savedOne(addr)})
	d := restoreDaemon(t, dir)
	d.StartRestore(pred)
	cmd.Wait()
	waitUntil(t, "restored after the predecessor exited", func() bool { return len(d.SSH.List("s1")) == 1 })
}

// Retire hands the terminals over: released on disk, then closed here.
func TestRetireReleasesAndClosesTheTerminals(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	d := restoreDaemon(t, dir)
	d.StartRestore(0)
	term, err := d.SSH.Open("s1", "me@"+silentServer(t), sshterm.ByPerson)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d.Retire(ctx, "9.9.9", 4242)
	if term.Info().State != sshterm.StateEnded {
		t.Fatalf("still %s", term.Info().State)
	}
	rec, ok := readRecord(t, dir, "s1")
	if !ok || !rec.Owner.Released || len(rec.State.Terminals) != 1 {
		t.Fatalf("record %+v %v", rec, ok)
	}
}

// A daemon that never began serving (thrown away for a startup update)
// neither takes nor writes anything.
func TestADaemonThatNeverServedLeavesTheFilesAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "restore")
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{Released: true}, State: savedOne(silentServer(t))})
	d := restoreDaemon(t, dir)
	d.ReleaseRestore()
	d.SSH.CloseAll("thrown away", true)
	if rec, ok := readRecord(t, dir, "s1"); !ok || !rec.Owner.Released || len(rec.State.Terminals) != 1 {
		t.Fatalf("record %+v %v", rec, ok)
	}
}

func TestSSHRestoreIsOnUnlessSetOff(t *testing.T) {
	var c config.Config
	if !c.SSHRestoreLive() {
		t.Fatal("unset is off")
	}
	c.SetSSHRestoreRuntime(false)
	if c.SSHRestoreLive() {
		t.Fatal("off is on")
	}
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(end) {
			t.Fatalf("not within 5s: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A conversation this daemon has terminals in, whose file another daemon
// released: the other daemon's terminals are opened here, not written
// over.
func TestARunningDaemonTakesAReleasedFileBeforeWritingOverIt(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	d := restoreDaemon(t, dir)
	d.StartRestore(0)
	if _, err := d.SSH.Open("s1", "me@"+addr, sshterm.ByPerson); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "written", func() bool { _, ok := readRecord(t, dir, "s1"); return ok })
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: 1, Token: "other", Released: true}, State: savedOne(addr)})
	waitUntil(t, "the other daemon's terminal opened here", func() bool { return len(d.SSH.List("s1")) == 2 })
	waitUntil(t, "both written as this daemon's", func() bool {
		rec, ok := readRecord(t, dir, "s1")
		return ok && rec.Owner.Token == d.sshKeeper.token && len(rec.State.Terminals) == 2
	})
}

// At its stop, the same file is written with both daemons' terminals.
func TestAStopKeepsAReleasedFileItWritesOver(t *testing.T) {
	fastRestoreKeeping(t)
	dir := filepath.Join(t.TempDir(), "restore")
	addr := silentServer(t)
	d := restoreDaemon(t, dir)
	d.StartRestore(0)
	if _, err := d.SSH.Open("s1", "me@"+addr, sshterm.ByPerson); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "written", func() bool { _, ok := readRecord(t, dir, "s1"); return ok })
	d.sshKeeper.mu.Lock()
	writeRecord(t, dir, "s1", sshRec{Owner: restoreOwner{PID: 1, Token: "other", Released: true}, State: savedOne(addr)})
	d.sshKeeper.mu.Unlock()
	d.ReleaseRestore()
	rec, ok := readRecord(t, dir, "s1")
	if !ok || !rec.Owner.Released || len(rec.State.Terminals) != 2 {
		t.Fatalf("record %+v %v", rec, ok)
	}
}
