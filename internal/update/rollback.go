package update

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// An update undone when the new version does not start.
//
// selfInstall checks that the new binary runs (its version) before it
// takes the name. A binary that passes that and then fails before it is
// serving, through a bad build or a config the new version reads
// differently, used to leave the install broken: the old process kept
// serving, but the file on disk was the new one, so the next start failed
// the same way, and every start after it.
//
// So the binary an install replaces is kept until the new one has been
// seen serving. A handoff that waited for the successor and did not see it
// ready calls RollBack, which puts the old binary back under the name and
// checks that it runs. One that saw it ready calls Settle, which lets the
// kept copy go.
//
// Only where something waits for the successor: the handoffs, at startup
// and after /update, in the terminal, a headless daemon and the window.
// A start that execs into the new version, or a restart, leaves nobody to
// see it fail, and is not rolled back. Ready is the whole bar: a version
// that crashes after it began serving is not undone either.

// kept is what an install left to put back.
type kept struct {
	// previous is the old binary: a link to it (or a copy) beside the
	// name, or on Windows the aside name it was moved to. Empty when the
	// name was free, or when keeping it failed.
	previous string
	// fresh is an install onto a name nothing held: a first staged copy.
	// Undoing it is removing it.
	fresh bool
}

var (
	keptMu  sync.Mutex
	keptFor = map[string]kept{}
)

func remember(exe string, k kept) {
	keptMu.Lock()
	defer keptMu.Unlock()
	keptFor[filepath.Clean(exe)] = k
}

func take(exe string) (kept, bool) {
	keptMu.Lock()
	defer keptMu.Unlock()
	k, ok := keptFor[filepath.Clean(exe)]
	delete(keptFor, filepath.Clean(exe))
	return k, ok
}

// ErrNothingToRollBack is RollBack for a binary this process did not
// install.
var ErrNothingToRollBack = errors.New("this process installed no update there to undo")

// keepPrevious keeps the binary at exe beside it, for a RollBack: a hard
// link where the file system allows one (no second copy on disk), and a
// copy where it does not. Empty when neither worked, and the install then
// goes ahead without a way back, as it always did.
func keepPrevious(exe string) string {
	prev := exe + ".previous"
	_ = os.Remove(prev)
	if err := os.Link(exe, prev); err == nil {
		return prev
	}
	if err := copyPrevious(exe, prev); err == nil {
		return prev
	}
	_ = os.Remove(prev)
	return ""
}

func copyPrevious(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}

// RollBack undoes the install this process made at binary, after its new
// version failed to start. The successor must have ended first: the
// handoffs that call this wait for it. It reports, as a sentence, what is
// there now.
func RollBack(binary string) (string, error) {
	k, ok := take(binary)
	if !ok {
		// A link to the file the record is kept under: the macOS command,
		// a link into LocalCode.app. The file, not the link, is what is put
		// back, or the link would become a second copy.
		binary = resolvedExecutable(binary)
		k, ok = take(binary)
	}
	if !ok {
		return "", ErrNothingToRollBack
	}
	// Which version did not start, read before it is gone, so the next
	// start does not install it again (DidNotStart).
	if failed, err := VersionOf(binary); err == nil {
		markDidNotStart(failed)
	}
	if k.fresh {
		if err := retryWhileHeld(func() error { return os.Remove(binary) }); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("the new localcode at %s could not be removed: %w", binary, err)
		}
		return "the new localcode staged at " + binary + " was removed, and the installed one runs instead", nil
	}
	if k.previous == "" {
		return "", fmt.Errorf("the previous localcode was not kept, so the new one is still at %s", binary)
	}
	// One rename puts the old binary under the name, over the new one.
	if err := retryWhileHeld(func() error { return os.Rename(k.previous, binary) }); err != nil {
		return "", fmt.Errorf("the previous localcode could not be put back at %s (it is at %s): %w", binary, k.previous, err)
	}
	if err := runsAtAll(binary); err != nil {
		return "", fmt.Errorf("the previous localcode was put back at %s and does not run: %w", binary, err)
	}
	return "the previous version is back at " + binary, nil
}

// Settle lets the copy kept for a RollBack go, once the new version at
// binary has been seen serving. On Windows the copy is the running
// image's aside name, which nobody can remove while this process runs: it
// stays for SweepAside, as it always has.
func Settle(binary string) {
	k, ok := take(binary)
	if !ok {
		k, ok = take(resolvedExecutable(binary))
	}
	if !ok || k.previous == "" || runtime.GOOS == "windows" {
		return
	}
	_ = os.Remove(k.previous)
}

// retryWhileHeld runs op until it succeeds, for up to 20 seconds on
// Windows, where a file a process that has just ended had open stays held
// for a moment after it ends. Once elsewhere.
func retryWhileHeld(op func() error) error {
	err := op()
	if runtime.GOOS != "windows" {
		return err
	}
	deadline := time.Now().Add(20 * time.Second)
	for err != nil && !errors.Is(err, fs.ErrNotExist) && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		err = op()
	}
	return err
}

// The versions that did not start.
//
// A start that updates installs the newest release. If that release does
// not start here, and is undone, the next start would install it again
// and fail the same way, every start. So a version undone by RollBack is
// written down, and InstallAtStartup passes it over. /update, asked for by
// a person, still installs it.

// maxFailed is how many such versions are remembered, newest last.
const maxFailed = 10

// failedFile is where they are listed, one to a line. A variable so a
// test can point it at a directory of its own.
var failedFile = func() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "localcode", "did-not-start"), nil
}

func failedVersions() []string {
	path, err := failedFile()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func markDidNotStart(version string) {
	if version == "" || DidNotStart(version) {
		return
	}
	path, err := failedFile()
	if err != nil {
		return
	}
	list := append(failedVersions(), version)
	if len(list) > maxFailed {
		list = list[len(list)-maxFailed:]
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(path, []byte(strings.Join(list, "\n")+"\n"), 0o644)
}

// DidNotStart reports whether version was installed here and undone
// because it did not start.
func DidNotStart(version string) bool {
	for _, v := range failedVersions() {
		if v == version {
			return true
		}
	}
	return false
}
