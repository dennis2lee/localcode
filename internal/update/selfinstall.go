package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"localcode/internal/childproc"
)

// maxBinary caps what will be unpacked out of a release archive. The
// download was checked against GitHub's SHA-256 before it got here, so
// this is not about a hostile file; it is about not filling a home
// directory with a decompression bomb if the archive is ever wrong.
const maxBinary = 512 << 20

// selfInstall replaces exe with the localcode binary inside archive.
//
// This is what makes a root-free install a complete one. Somebody who
// unpacked localcode into ~/.local/bin owns that file, so replacing it
// needs no package manager, no password, and no second copy on the
// machine — and the one thing that would leave a half-installed program
// behind, writing into a file another process is executing, is exactly
// what rename avoids: the running localcode keeps the inode it started
// from and the new binary takes the name.
//
// The new binary is asked for its version before it takes the name. An
// archive built for the wrong architecture unpacks perfectly and then
// fails to execute, and finding that out after the rename means the
// person is left with an install that does not start.
func selfInstall(archive, exe string) error {
	// Windows holds an open image lock on the running .exe: it cannot be
	// written or deleted. It can be renamed, which is the whole trick, and
	// the one every self-updating program on the platform uses: the
	// running image keeps its file under a new name and the new file takes
	// the old one. The rename happens below, right before the new binary
	// takes the name; the leftover is removed on the next update, or by
	// whoever finds it, since the process holding it is the one that
	// cannot.
	// Inside LocalCode.app too. The bundle has no signature of its own to
	// break (only the binary is signed, and it brings its signature), and
	// nothing else in it names a version: the launcher, the icon and an
	// Info.plist with no version in it are the same in every release.

	// The archive is opened before anything is written: a file that turns
	// out not to be a localcode tarball should leave the install
	// directory exactly as it was, not a stray temp file behind.
	src, entry, done, err := openBinary(archive)
	if err != nil {
		return err
	}
	defer done()

	if reason := flavorMismatch(exe, entry); reason != "" && !payloadHasWindow(archive) {
		return fmt.Errorf("%w: %s", errWrongFlavor, reason)
	}

	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".localcode-update-*")
	if err != nil {
		// The usual reason: localcode lives somewhere only root can
		// write, which is the case the .deb covers.
		return fmt.Errorf("%s is not writable by this user: %w", dir, err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return err
	}
	if err := runsAtAll(tmpPath); err != nil {
		return err
	}
	// What is there now is kept until the new one has been seen serving,
	// so a successor that fails before that can be undone (RollBack).
	k := kept{fresh: true}
	if _, err := os.Stat(exe); err == nil {
		k.fresh = false
		if runtime.GOOS == "windows" {
			aside, err := moveAside(exe)
			if err != nil {
				return err
			}
			k.previous = aside
		} else {
			k.previous = keepPrevious(exe)
		}
	}
	if err := os.Rename(tmpPath, exe); err != nil {
		// On Windows the old binary has already been moved aside, and
		// nothing would be left under the name: put it back.
		if runtime.GOOS == "windows" && k.previous != "" {
			_ = os.Rename(k.previous, exe)
		}
		if runtime.GOOS != "windows" && k.previous != "" {
			_ = os.Remove(k.previous)
		}
		return fmt.Errorf("could not put the new binary in place: %w", err)
	}
	remember(exe, k)
	return nil
}

// moveAside renames the running binary out of the way so the new one can
// take its name. Windows only: it permits renaming a running image and
// forbids deleting one.
//
// The name is not simply exe+".old", and the difference is a second
// update in one session. The first update renamed this process's own
// running image to that name, and this process — the window, or the
// terminal holding the TUI — is still alive holding it. Remove then fails
// silently, and the rename onto it fails with access denied, because
// MoveFileEx has to delete the destination first. Every second update
// inside one run answered "could not move the running binary aside".
//
// So the aside name gets out of the way of the one before it. Which
// leaves files behind; sweepAside clears them next start, when nothing
// holds them.
func moveAside(exe string) (string, error) {
	candidates := []string{exe + ".old"}
	for i := 1; i <= 9; i++ {
		candidates = append(candidates, fmt.Sprintf("%s.old.%d", exe, i))
	}
	var lastErr error
	for _, old := range candidates {
		// A leftover held by nobody: taking the name back keeps the
		// directory from filling up over a long-lived session.
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err == nil {
			return old, nil
		} else {
			lastErr = err
		}
	}
	return "", fmt.Errorf("could not move the running binary aside: %w", lastErr)
}

// SweepAside deletes the copies moveAside left behind, and is safe to
// call at any time: a copy some process still holds simply refuses and
// stays for the next sweep.
func SweepAside(exe string) {
	if runtime.GOOS != "windows" {
		return
	}
	_ = os.Remove(exe + ".old")
	for i := 1; i <= 9; i++ {
		_ = os.Remove(fmt.Sprintf("%s.old.%d", exe, i))
	}
}

// errWrongFlavor is returned when the binary in the release archive cannot
// take the target executable's name because the target is a desktop-window build.
var errWrongFlavor = errors.New("cannot replace desktop-window build with console payload")

// flavorMismatch says why the binary named entry must not take the
// name exe, or "" when it may.
//
// On Windows the release archives only carry the console build; the
// desktop-window build is produced by CI and ships in the MSI. Allowing an
// update to unpack a console binary over a desktop-window file leaves a
// program that runs the TUI instead of opening a window. The macOS
// archive's binary has the window (see payloadHasWindow), and
// LocalCode.app's file is localcode-bin, which this does not match.
func flavorMismatch(exe, entry string) string {
	if isWindowBuild(exe) && !isWindowBuild(entry) {
		exeBase := cleanBase(exe)
		entryBase := cleanBase(entry)
		return fmt.Sprintf("%s is the console build and cannot replace desktop-window build %s", entryBase, exeBase)
	}
	return ""
}

// payloadHasWindow says whether the release archive's binary has the
// desktop window in it. The macOS archives do: build/package-mac.sh builds
// one binary with the gui tag for both of them. So a macOS file named
// localcode-gui (make gui-mac) may take it.
func payloadHasWindow(archive string) bool {
	return strings.Contains(strings.ToLower(cleanBase(archive)), "-darwin-")
}

func isWindowBuild(name string) bool {
	base := cleanBase(name)
	return strings.EqualFold(base, "localcode-gui.exe") || strings.EqualFold(base, "localcode-gui")
}

func cleanBase(path string) string {
	path = strings.ReplaceAll(filepath.ToSlash(path), "\\", "/")
	return filepath.Base(path)
}

// openBinary finds the localcode binary inside a release tarball and
// returns a reader positioned at it, the name it had in the archive, and
// the close to run when the caller is done with it.
//
// Only a plain file called "localcode" at the root of the archive counts,
// which is also how the bare-binary tarball is told apart from the macOS
// .app one: every entry in that one starts with "LocalCode.app/".
//
// The name is returned because the caller has to know what it is about to
// write before it writes it: the archives carry the console build, and
// there is a file it must not be given the name of. See flavorMismatch.
func openBinary(archive string) (io.Reader, string, func(), error) {
	if strings.EqualFold(filepath.Ext(archive), ".zip") {
		return openZipBinary(archive)
	}
	f, err := os.Open(archive)
	if err != nil {
		return nil, "", nil, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, "", nil, fmt.Errorf("%s is not a gzip archive: %w", filepath.Base(archive), err)
	}
	done := func() { gz.Close(); f.Close() }

	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			done()
			return nil, "", nil, err
		}
		name := filepath.Clean(h.Name)
		if h.Typeflag != tar.TypeReg || name != "localcode" {
			continue
		}
		if h.Size > maxBinary {
			done()
			return nil, "", nil, fmt.Errorf("the binary in %s is %d bytes, which is not a localcode", filepath.Base(archive), h.Size)
		}
		return io.LimitReader(tr, maxBinary), name, done, nil
	}
	done()
	return nil, "", nil, fmt.Errorf("%s contains no localcode binary", filepath.Base(archive))
}

// openZipBinary is openBinary for the Windows archive, which holds one
// file, localcode.exe, at its root.
func openZipBinary(archive string) (io.Reader, string, func(), error) {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return nil, "", nil, fmt.Errorf("%s is not a zip archive: %w", filepath.Base(archive), err)
	}
	for _, zf := range zr.File {
		name := filepath.Clean(zf.Name)
		if name != "localcode.exe" && name != "localcode" {
			continue
		}
		if zf.UncompressedSize64 > maxBinary {
			zr.Close()
			return nil, "", nil, fmt.Errorf("the binary in %s is %d bytes, which is not a localcode", filepath.Base(archive), zf.UncompressedSize64)
		}
		rc, err := zf.Open()
		if err != nil {
			zr.Close()
			return nil, "", nil, err
		}
		return io.LimitReader(rc, maxBinary), name, func() { rc.Close(); zr.Close() }, nil
	}
	zr.Close()
	return nil, "", nil, fmt.Errorf("%s contains no localcode binary", filepath.Base(archive))
}

// runsAtAll checks that the downloaded binary starts on this machine.
func runsAtAll(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	childproc.Hide(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("the downloaded localcode does not run here (%v): %s", err, strings.TrimSpace(string(out)))
	}
	if strings.TrimSpace(string(out)) == "" {
		return errors.New("the downloaded localcode printed no version")
	}
	return nil
}

// currentBinary is the file this process is running from, with symlinks
// resolved: installing over the symlink would replace the link with a
// binary and leave the real file behind, still on PATH somewhere.
func currentBinary() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return resolvedExecutable(exe), nil
}

// resolvedExecutable is exe with symlinks resolved, or exe when they
// cannot be. On macOS os.Executable is the path the program was started
// by, which for the command in a terminal is the link on PATH into
// LocalCode.app.
func resolvedExecutable(exe string) string {
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}
