package update

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The install an update makes is undone when its new version does not
// start (rollback.go).

func installOver(t *testing.T, exe, version string) {
	t.Helper()
	archive := tarball(t, t.TempDir(), "localcode-"+version+"-linux-amd64.tar.gz", map[string]string{
		"localcode": "#!/bin/sh\necho " + version + "\n",
	})
	if err := selfInstall(archive, exe); err != nil {
		t.Fatalf("install %s: %v", version, err)
	}
}

func withFailedFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "did-not-start")
	was := failedFile
	failedFile = func() (string, error) { return path, nil }
	t.Cleanup(func() { failedFile = was })
	return path
}

func TestARollBackPutsThePreviousBinaryBack(t *testing.T) {
	needsUnix(t)
	withFailedFile(t)
	exe := installed(t, t.TempDir(), "0.1.0")
	installOver(t, exe, "0.2.0")
	if got := says(t, exe); got != "0.2.0" {
		t.Fatalf("the install did not take: %q", got)
	}
	if _, err := os.Stat(exe + ".previous"); err != nil {
		t.Fatalf("the previous binary was not kept: %v", err)
	}

	now, err := RollBack(exe)
	if err != nil {
		t.Fatalf("RollBack: %v", err)
	}
	if got := says(t, exe); got != "0.1.0" {
		t.Fatalf("after the rollback the binary says %q (%s)", got, now)
	}
	if _, err := os.Stat(exe + ".previous"); !os.IsNotExist(err) {
		t.Fatalf("the kept copy is still beside it: %v", err)
	}
	if !DidNotStart("0.2.0") {
		t.Error("the version that did not start is not remembered, so the next start installs it again")
	}
	if _, err := RollBack(exe); !errors.Is(err, ErrNothingToRollBack) {
		t.Fatalf("a second rollback: %v", err)
	}
}

func TestSettlingLetsTheKeptCopyGo(t *testing.T) {
	needsUnix(t)
	withFailedFile(t)
	exe := installed(t, t.TempDir(), "0.1.0")
	installOver(t, exe, "0.2.0")
	Settle(exe)
	if _, err := os.Stat(exe + ".previous"); !os.IsNotExist(err) {
		t.Fatalf("the kept copy outlived the new version starting: %v", err)
	}
	if got := says(t, exe); got != "0.2.0" {
		t.Fatalf("settling changed the binary: %q", got)
	}
	if _, err := RollBack(exe); !errors.Is(err, ErrNothingToRollBack) {
		t.Fatalf("a rollback after settling: %v", err)
	}
	if DidNotStart("0.2.0") {
		t.Error("a version that started is remembered as one that did not")
	}
}

// A first staged copy, onto a name nothing held: undoing it removes it,
// and the installed copy is what runs.
func TestRollingBackAFreshInstallRemovesIt(t *testing.T) {
	needsUnix(t)
	withFailedFile(t)
	exe := filepath.Join(t.TempDir(), "localcode")
	installOver(t, exe, "0.2.0")
	now, err := RollBack(exe)
	if err != nil {
		t.Fatalf("RollBack: %v", err)
	}
	if _, err := os.Stat(exe); !os.IsNotExist(err) {
		t.Fatalf("the staged copy is still there: %v", err)
	}
	if !strings.Contains(now, "removed") {
		t.Errorf("the report does not say it was removed: %q", now)
	}
}

func TestNothingInstalledNothingToRollBack(t *testing.T) {
	if _, err := RollBack(filepath.Join(t.TempDir(), "localcode")); !errors.Is(err, ErrNothingToRollBack) {
		t.Fatalf("got %v", err)
	}
}

// The list of versions that did not start is short and newest last.
func TestTheVersionsThatDidNotStartAreKeptShort(t *testing.T) {
	withFailedFile(t)
	for i := 0; i < maxFailed+3; i++ {
		markDidNotStart("0.0." + string(rune('a'+i)))
	}
	if DidNotStart("0.0.a") {
		t.Error("the oldest entries were not dropped")
	}
	if !DidNotStart("0.0." + string(rune('a'+maxFailed+2))) {
		t.Error("the newest entry is missing")
	}
	markDidNotStart("")
	if DidNotStart("") {
		t.Error("an empty version was recorded")
	}
}

// The command on macOS is a link into LocalCode.app, and the record of an
// install is kept under the file. A rollback or a settle asked about the
// link finds it, and a rollback leaves the link a link.
func TestRollBackAndSettleThroughTheLink(t *testing.T) {
	needsUnix(t)
	withFailedFile(t)
	dir := t.TempDir()
	inner := filepath.Join(dir, "LocalCode.app", "Contents", "MacOS")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(inner, "localcode-bin")
	link := filepath.Join(dir, "localcode")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	archive := tarball(t, t.TempDir(), "localcode-0.201.0-darwin-universal.tar.gz", map[string]string{
		"localcode": "#!/bin/sh\necho 0.201.0\n",
	})
	install := func() Outcome {
		t.Helper()
		if err := os.WriteFile(exe, []byte("#!/bin/sh\necho 0.200.0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		out, err := apply(archive, func() (string, error) { return resolvedExecutable(link), nil }, false)
		if err != nil || !out.Replaced {
			t.Fatalf("apply: %+v, %v", out, err)
		}
		return out
	}

	install()
	if _, err := RollBack(link); err != nil {
		t.Fatalf("RollBack(link): %v", err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the rollback made the link something else (%v, %v)", fi, err)
	}
	if got := says(t, link); got != "0.200.0" {
		t.Errorf("after the rollback the command says %q", got)
	}

	out := install()
	Settle(link)
	if _, err := os.Stat(out.Binary + ".previous"); !os.IsNotExist(err) {
		t.Errorf("Settle(link) left %s.previous: %v", out.Binary, err)
	}
}
