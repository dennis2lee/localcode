package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// scripts/install.sh is the install for a machine where nobody has root.
// It is shell, so nothing else in this repo would notice it breaking:
// these tests run the real script against a fake GitHub and a fake
// release, and check what lands in the fake home directory.

// fakeRelease serves a releases API and the tarball it advertises, and
// returns the server. digest is what the API claims the tarball hashes to,
// which the caller can make wrong on purpose.
func fakeRelease(t *testing.T, version string, body []byte, digest string) *httptest.Server {
	t.Helper()
	asset := "localcode-" + version + "-linux-amd64.tar.gz"
	if runtime.GOOS == "darwin" {
		asset = "LocalCode-" + version + "-darwin-universal-app.tar.gz"
	}
	return fakeReleaseOf(t, version, asset, body, digest)
}

// fakeReleaseOf is fakeRelease with the asset named.
func fakeReleaseOf(t *testing.T, version, asset string, body []byte, digest string) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	type jsonAsset struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
		Size   int    `json:"size"`
		URL    string `json:"browser_download_url"`
	}
	// Decoys either side of the real one: the script has to pick by name,
	// not by position, and must not walk off with the .deb.
	assets := []jsonAsset{
		{Name: "localcode-" + version + "-linux-amd64.deb", Digest: "sha256:" + strings.Repeat("0", 64), URL: srv.URL + "/dl/deb"},
		{Name: asset, Digest: "sha256:" + digest, Size: len(body), URL: srv.URL + "/dl/" + asset},
		{Name: "localcode-" + version + "-windows-amd64.msi", Digest: "sha256:" + strings.Repeat("1", 64), URL: srv.URL + "/dl/msi"},
	}
	rel, err := json.Marshal(map[string]any{
		"tag_name": "v" + version,
		"html_url": srv.URL + "/releases/v" + version,
		"assets":   assets,
	})
	if err != nil {
		t.Fatal(err)
	}

	mux.HandleFunc("/repos/o/r/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(rel)
	})
	mux.HandleFunc("/repos/o/r/releases/tags/v"+version, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(rel)
	})
	mux.HandleFunc("/dl/"+asset, func(w http.ResponseWriter, r *http.Request) { w.Write(body) })
	mux.HandleFunc("/dl/deb", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("a debian package")) })
	mux.HandleFunc("/dl/msi", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("an installer")) })
	return srv
}

// runInstall runs the script with a home directory of its own and returns
// its combined output.
func runInstall(t *testing.T, home string, srv *httptest.Server, args ...string) (string, error) {
	t.Helper()
	return runInstallEnv(t, home, srv, nil, args...)
}

// runInstallEnv is runInstall with more environment, which wins over the
// test process's own. LocalCode.app goes in the home directory's own
// Applications, never in the machine's /Applications. It runs in home, so
// a relative path stays in it.
func runInstallEnv(t *testing.T, home string, srv *httptest.Server, env []string, args ...string) (string, error) {
	t.Helper()
	return runInstallIn(t, home, home, srv, env, args...)
}

func runInstallIn(t *testing.T, cwd, home string, srv *httptest.Server, env []string, args ...string) (string, error) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", append([]string{script}, args...)...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"LOCALCODE_API="+srv.URL,
		"LOCALCODE_REPO=o/r",
		"LOCALCODE_DIR="+filepath.Join(home, ".local", "bin"),
		"LOCALCODE_APP_DIR="+filepath.Join(home, "Applications"),
	)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// installArchive is the archive install.sh downloads on this system: the
// bare binary on Linux, LocalCode.app on macOS.
func installArchive(t *testing.T, version string) ([]byte, string) {
	t.Helper()
	dir := t.TempDir()
	entries := map[string]string{"localcode": "#!/bin/sh\necho " + version + "\n"}
	if runtime.GOOS == "darwin" {
		entries = map[string]string{
			"LocalCode.app/Contents/MacOS/localcode-bin": "#!/bin/sh\necho " + version + "\n",
			"LocalCode.app/Contents/MacOS/LocalCode":     "#!/bin/sh\nexec \"$(dirname \"$0\")/localcode-bin\" --gui \"$@\"\n",
			"LocalCode.app/Contents/Info.plist":          "<plist/>",
		}
	}
	path := tarball(t, dir, "release.tar.gz", entries)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	return body, hex.EncodeToString(sum[:])
}

func TestInstallScriptPutsLocalcodeUnderTheUsersOwnHome(t *testing.T) {
	needsUnix(t)
	home := t.TempDir()
	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)

	out, err := runInstall(t, home, srv)
	if err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	exe := filepath.Join(home, ".local", "bin", "localcode")
	if got := says(t, exe); got != "0.249.0" {
		t.Errorf("installed localcode says %q", got)
	}
	info, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Errorf("the installed binary is not executable: %v", info.Mode())
	}
	// Nothing was written outside the home directory it was given, which
	// is the entire promise of this install.
	if !strings.Contains(out, exe) {
		t.Errorf("the output does not say where it installed: %q", out)
	}
	if strings.Contains(out, "sudo") {
		t.Errorf("a root-free install asked for root: %q", out)
	}
}

// The release API publishes a SHA-256 per asset. A download that does not
// match it is not something to chmod +x and put on PATH.
func TestInstallScriptRefusesATamperedDownload(t *testing.T) {
	needsUnix(t)
	home := t.TempDir()
	body, _ := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, strings.Repeat("a", 64))

	out, err := runInstall(t, home, srv)
	if err == nil {
		t.Fatalf("a download that failed its checksum was installed:\n%s", out)
	}
	if !strings.Contains(out, "checksum mismatch") {
		t.Errorf("the failure does not say what was wrong: %q", out)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "localcode")); !os.IsNotExist(err) {
		t.Error("a localcode was installed anyway")
	}
}

func TestInstallScriptUninstallsWhatItInstalled(t *testing.T) {
	needsUnix(t)
	home := t.TempDir()
	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)

	if out, err := runInstall(t, home, srv); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	out, err := runInstall(t, home, srv, "--uninstall")
	if err != nil {
		t.Fatalf("install.sh --uninstall: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "localcode")); !os.IsNotExist(err) {
		t.Error("the binary is still there after --uninstall")
	}
	// Config and sessions are not this script's to delete, and it says so.
	if !strings.Contains(out, ".localcode") {
		t.Errorf("the output does not say the config was left alone: %q", out)
	}
}

// Installing over a copy that is already there is the upgrade path, and it
// has to work while the old one is running.
func TestInstallScriptReplacesAnEarlierInstall(t *testing.T) {
	needsUnix(t)
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	installed(t, bin, "0.248.0")

	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)
	if out, err := runInstall(t, home, srv, "--version", "0.249.0"); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	if got := says(t, filepath.Join(bin, "localcode")); got != "0.249.0" {
		t.Errorf("the earlier install was not replaced: %q", got)
	}
	entries, err := os.ReadDir(bin)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the install left something else in %s: %v", bin, entries)
	}
}

// The PATH line goes in the file the login shell reads. zsh, the default
// on macOS, never reads ~/.bashrc, and the hint used to name only that,
// so a Mac user followed it and still had no localcode on PATH. The next
// step for a first install, a config, is named too.
func TestInstallScriptNamesTheShellsOwnStartupFile(t *testing.T) {
	needsUnix(t)
	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)
	for shell, rc := range map[string]string{"/bin/zsh": ".zshrc", "/bin/bash": ".bashrc", "": ".bashrc"} {
		home := t.TempDir()
		out, err := runInstallEnv(t, home, srv, []string{"SHELL=" + shell})
		if err != nil {
			t.Fatalf("install.sh with SHELL=%q: %v\n%s", shell, err, out)
		}
		if want := ">> " + filepath.Join(home, rc); !strings.Contains(out, want) {
			t.Errorf("SHELL=%q: the PATH hint does not append to %s:\n%s", shell, rc, out)
		}
		if !strings.Contains(out, "#first-run") {
			t.Errorf("SHELL=%q: a first install is not pointed at a config:\n%s", shell, out)
		}
	}
}

// On macOS the command and the Dock app are one install: LocalCode.app,
// and ~/.local/bin/localcode a link to the program inside it, so an update
// of either is an update of both.
func TestInstallScriptLinksTheCommandIntoTheApp(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)

	out, err := runInstall(t, home, srv)
	if err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	app := filepath.Join(home, "Applications", "LocalCode.app")
	inner := filepath.Join(app, "Contents", "MacOS", "localcode-bin")
	link := filepath.Join(home, ".local", "bin", "localcode")
	if got, err := os.Readlink(link); err != nil || got != inner {
		t.Fatalf("%s links to %q (%v), want %s", link, got, err, inner)
	}
	if got := says(t, link); got != "0.249.0" {
		t.Errorf("the command says %q", got)
	}
	if _, err := os.Stat(filepath.Join(app, "Contents", "Info.plist")); err != nil {
		t.Errorf("the app was not installed whole: %v", err)
	}
	if !strings.Contains(out, app) {
		t.Errorf("the output does not say where the app went: %q", out)
	}
}

// Installing again replaces the app where it is, so the Dock keeps finding
// it, and a regular file left on PATH by an earlier install becomes the
// link. Nothing is left beside either.
func TestInstallScriptReplacesTheAppAndTheOldCommand(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	installed(t, bin, "0.248.0")
	apps := filepath.Join(home, "Applications")
	// A file only the old app has. Not Contents/MacOS/localcode, the old
	// Terminal launcher's name: the default APFS volume finds the new
	// LocalCode launcher by that name.
	oldInner := filepath.Join(apps, "LocalCode.app", "Contents", "Resources")
	if err := os.MkdirAll(oldInner, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(oldInner, "only-in-the-old-app")
	if err := os.WriteFile(stale, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)
	if out, err := runInstall(t, home, srv); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	link := filepath.Join(bin, "localcode")
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("%s is not a link (%v, %v)", link, fi, err)
	}
	if got := says(t, link); got != "0.249.0" {
		t.Errorf("the command says %q", got)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a file of the old app is still there: %v", err)
	}
	for dir, want := range map[string]int{bin: 1, apps: 1} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != want {
			t.Errorf("the install left something else in %s: %v", dir, entries)
		}
	}
}

func TestInstallScriptUninstallRemovesTheAppItLinksTo(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)
	if out, err := runInstall(t, home, srv); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	out, err := runInstall(t, home, srv, "--uninstall")
	if err != nil {
		t.Fatalf("install.sh --uninstall: %v\n%s", err, out)
	}
	if _, err := os.Lstat(filepath.Join(home, ".local", "bin", "localcode")); !os.IsNotExist(err) {
		t.Error("the link is still there after --uninstall")
	}
	if _, err := os.Stat(filepath.Join(home, "Applications", "LocalCode.app")); !os.IsNotExist(err) {
		t.Error("the app is still there after --uninstall")
	}
}

// An app whose program does not run here (a Mac older than the release
// supports) is not installed over one that does.
func TestInstallScriptKeepsTheAppWhenTheNewOneDoesNotRun(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	good, goodDigest := installArchive(t, "0.248.0")
	if out, err := runInstall(t, home, fakeRelease(t, "0.248.0", good, goodDigest)); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}

	path := tarball(t, t.TempDir(), "release.tar.gz", map[string]string{
		"LocalCode.app/Contents/MacOS/localcode-bin": "#!/bin/sh\nexit 1\n",
		"LocalCode.app/Contents/Info.plist":          "<plist/>",
	})
	bad, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bad)
	out, err := runInstall(t, home, fakeRelease(t, "0.249.0", bad, hex.EncodeToString(sum[:])))
	if err == nil {
		t.Fatalf("an app that does not run was installed:\n%s", out)
	}
	if !strings.Contains(out, "does not run") {
		t.Errorf("the failure does not say what was wrong: %q", out)
	}
	if got := says(t, filepath.Join(home, ".local", "bin", "localcode")); got != "0.248.0" {
		t.Errorf("the installed app was replaced: the command says %q", got)
	}
}

// The link on PATH names the app by an absolute path, so it works from
// any directory even when LOCALCODE_APP_DIR was relative.
func TestInstallScriptLinksByAnAbsolutePath(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)
	if out, err := runInstallEnv(t, home, srv, []string{"LOCALCODE_APP_DIR=apps"}); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	link := filepath.Join(home, ".local", "bin", "localcode")
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(target) {
		t.Errorf("%s links to %q, which is relative", link, target)
	}
	if got := says(t, link); got != "0.249.0" {
		t.Errorf("the command says %q", got)
	}
}

// --uninstall removes an app only by an absolute link target. A relative
// one is read from the directory the script runs in, not the link's, and
// names some other folder.
func TestInstallScriptUninstallIgnoresARelativeTarget(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	inner := filepath.Join(home, "apps", "LocalCode.app", "Contents", "MacOS")
	for _, dir := range []string{bin, inner} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	installed(t, inner, "0.248.0")
	if err := os.Rename(filepath.Join(inner, "localcode"), filepath.Join(inner, "localcode-bin")); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join("..", "..", "apps", "LocalCode.app", "Contents", "MacOS", "localcode-bin")
	if err := os.Symlink(rel, filepath.Join(bin, "localcode")); err != nil {
		t.Fatal(err)
	}
	// What the relative target names from the directory the script runs in.
	cwd := filepath.Join(home, "w")
	other := filepath.Join(cwd, "..", "..", "apps", "LocalCode.app")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}

	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := runInstallIn(t, cwd, home, srv, nil, "--uninstall"); err != nil {
		t.Fatalf("install.sh --uninstall: %v\n%s", err, out)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("--uninstall removed %s, which the link does not point at: %v", other, err)
	}
	if _, err := os.Lstat(filepath.Join(bin, "localcode")); !os.IsNotExist(err) {
		t.Error("the link is still there after --uninstall")
	}
}

// A LocalCode.app that is a link to nothing (an app moved away) is
// replaced like any other.
func TestInstallScriptReplacesADanglingAppLink(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	apps := filepath.Join(home, "Applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "gone", "LocalCode.app"), filepath.Join(apps, "LocalCode.app")); err != nil {
		t.Fatal(err)
	}
	body, digest := installArchive(t, "0.249.0")
	if out, err := runInstall(t, home, fakeRelease(t, "0.249.0", body, digest)); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	if got := says(t, filepath.Join(home, ".local", "bin", "localcode")); got != "0.249.0" {
		t.Errorf("the command says %q", got)
	}
}

// A folder for the command that cannot be written stops the install
// before the app is replaced, so the two are never left on two versions.
func TestInstallScriptLeavesTheAppWhenTheCommandFolderIsReadOnly(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	old, oldDigest := installArchive(t, "0.248.0")
	if out, err := runInstall(t, home, fakeRelease(t, "0.248.0", old, oldDigest)); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	bin := filepath.Join(home, ".local", "bin")
	if err := os.Chmod(bin, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(bin, 0o755) })

	body, digest := installArchive(t, "0.249.0")
	out, err := runInstall(t, home, fakeRelease(t, "0.249.0", body, digest))
	if err == nil {
		t.Fatalf("installed with %s read-only:\n%s", bin, out)
	}
	if !strings.Contains(out, "install.sh: cannot write "+bin) {
		t.Errorf("the failure does not name the folder: %q", out)
	}
	inner := filepath.Join(home, "Applications", "LocalCode.app", "Contents", "MacOS", "localcode-bin")
	if got := says(t, inner); got != "0.248.0" {
		t.Errorf("the app was replaced anyway: it says %q", got)
	}
	entries, err := os.ReadDir(filepath.Join(home, "Applications"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the failed install left something beside the app: %v", entries)
	}
}

// A release before 0.200.0 has no window in its LocalCode.app and an
// updater that does not write inside one, so --version naming one installs
// the command alone, as those releases did.
func TestInstallScriptInstallsAnOldReleaseAsTheCommandAlone(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	path := tarball(t, t.TempDir(), "release.tar.gz", map[string]string{
		"localcode": "#!/bin/sh\necho 0.199.0\n",
	})
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	srv := fakeReleaseOf(t, "0.199.0", "localcode-0.199.0-darwin-universal.tar.gz", body, hex.EncodeToString(sum[:]))
	if out, err := runInstall(t, home, srv, "--version", "0.199.0"); err != nil {
		t.Fatalf("install.sh --version 0.199.0: %v\n%s", err, out)
	}
	exe := filepath.Join(home, ".local", "bin", "localcode")
	if fi, err := os.Lstat(exe); err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("%s is not a file (%v, %v)", exe, fi, err)
	}
	if got := says(t, exe); got != "0.199.0" {
		t.Errorf("the command says %q", got)
	}
	if _, err := os.Stat(filepath.Join(home, "Applications")); !os.IsNotExist(err) {
		t.Errorf("an app was installed for a release before 0.200.0: %v", err)
	}
}

// cd prints the directory it found through CDPATH, which would put two
// lines into the app's folder.
func TestInstallScriptIgnoresCDPATH(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	body, digest := installArchive(t, "0.249.0")
	srv := fakeRelease(t, "0.249.0", body, digest)
	if out, err := runInstallEnv(t, home, srv, []string{"CDPATH=.:/tmp", "LOCALCODE_APP_DIR=apps"}); err != nil {
		t.Fatalf("install.sh with CDPATH set: %v\n%s", err, out)
	}
	if got := says(t, filepath.Join(home, ".local", "bin", "localcode")); got != "0.249.0" {
		t.Errorf("the command says %q", got)
	}
}

// A first install whose link cannot take the command's name leaves no
// LocalCode.app behind.
func TestInstallScriptFirstInstallRemovesTheAppWhenTheLinkFails(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := installed(t, bin, "0.248.0")
	// Immutable: the folder can be written, the name cannot be replaced.
	if out, err := exec.Command("chflags", "uchg", existing).CombinedOutput(); err != nil {
		t.Skipf("chflags uchg: %v (%s)", err, out)
	}
	t.Cleanup(func() { exec.Command("chflags", "nouchg", existing).Run() })

	body, digest := installArchive(t, "0.249.0")
	out, err := runInstall(t, home, fakeRelease(t, "0.249.0", body, digest))
	if err == nil {
		t.Fatalf("installed over an immutable command:\n%s", out)
	}
	if _, err := os.Lstat(filepath.Join(home, "Applications", "LocalCode.app")); !os.IsNotExist(err) {
		t.Errorf("the failed first install left LocalCode.app behind: %v\n%s", err, out)
	}
}

// --uninstall with a link to an app that is already gone removes the link
// and does not claim to have removed the app.
func TestInstallScriptUninstallSaysOnlyWhatItRemoved(t *testing.T) {
	needsDarwin(t)
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(home, "Applications", "LocalCode.app")
	if err := os.Symlink(filepath.Join(app, "Contents", "MacOS", "localcode-bin"), filepath.Join(bin, "localcode")); err != nil {
		t.Fatal(err)
	}
	body, digest := installArchive(t, "0.249.0")
	out, err := runInstall(t, home, fakeRelease(t, "0.249.0", body, digest), "--uninstall")
	if err != nil {
		t.Fatalf("install.sh --uninstall: %v\n%s", err, out)
	}
	if strings.Contains(out, "removed "+app) {
		t.Errorf("--uninstall said it removed an app that was not there:\n%s", out)
	}
	if _, err := os.Lstat(filepath.Join(bin, "localcode")); !os.IsNotExist(err) {
		t.Error("the link is still there after --uninstall")
	}
}

func needsDarwin(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("install.sh installs LocalCode.app on macOS only")
	}
}
