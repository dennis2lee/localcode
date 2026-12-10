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
// Applications, never in the machine's /Applications.
func runInstallEnv(t *testing.T, home string, srv *httptest.Server, env []string, args ...string) (string, error) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", append([]string{script}, args...)...)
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
	body, digest := installArchive(t, "0.49.0")
	srv := fakeRelease(t, "0.49.0", body, digest)

	out, err := runInstall(t, home, srv)
	if err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	exe := filepath.Join(home, ".local", "bin", "localcode")
	if got := says(t, exe); got != "0.49.0" {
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
	body, _ := installArchive(t, "0.49.0")
	srv := fakeRelease(t, "0.49.0", body, strings.Repeat("a", 64))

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
	body, digest := installArchive(t, "0.49.0")
	srv := fakeRelease(t, "0.49.0", body, digest)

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
	installed(t, bin, "0.48.0")

	body, digest := installArchive(t, "0.49.0")
	srv := fakeRelease(t, "0.49.0", body, digest)
	if out, err := runInstall(t, home, srv, "--version", "0.49.0"); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	if got := says(t, filepath.Join(bin, "localcode")); got != "0.49.0" {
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
	body, digest := installArchive(t, "0.49.0")
	srv := fakeRelease(t, "0.49.0", body, digest)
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
	body, digest := installArchive(t, "0.49.0")
	srv := fakeRelease(t, "0.49.0", body, digest)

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
	if got := says(t, link); got != "0.49.0" {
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
	installed(t, bin, "0.48.0")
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

	body, digest := installArchive(t, "0.49.0")
	srv := fakeRelease(t, "0.49.0", body, digest)
	if out, err := runInstall(t, home, srv); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	link := filepath.Join(bin, "localcode")
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("%s is not a link (%v, %v)", link, fi, err)
	}
	if got := says(t, link); got != "0.49.0" {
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
	body, digest := installArchive(t, "0.49.0")
	srv := fakeRelease(t, "0.49.0", body, digest)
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
	good, goodDigest := installArchive(t, "0.48.0")
	if out, err := runInstall(t, home, fakeRelease(t, "0.48.0", good, goodDigest)); err != nil {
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
	out, err := runInstall(t, home, fakeRelease(t, "0.49.0", bad, hex.EncodeToString(sum[:])))
	if err == nil {
		t.Fatalf("an app that does not run was installed:\n%s", out)
	}
	if !strings.Contains(out, "does not run") {
		t.Errorf("the failure does not say what was wrong: %q", out)
	}
	if got := says(t, filepath.Join(home, ".local", "bin", "localcode")); got != "0.48.0" {
		t.Errorf("the installed app was replaced: the command says %q", got)
	}
}

func needsDarwin(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("install.sh installs LocalCode.app on macOS only")
	}
}
