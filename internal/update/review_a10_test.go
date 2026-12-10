package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// a10Mirror is a Bitbucket raw directory as a RoundTripper: the listing,
// one asset, and its checksum, each only at the path and ref it is
// published at.
type a10Mirror struct {
	asked []string
	sum   string
}

func (m *a10Mirror) RoundTrip(req *http.Request) (*http.Response, error) {
	m.asked = append(m.asked, req.URL.String())
	body, code := "", http.StatusOK
	ref := req.URL.Query().Get("at") == "refs/heads/master"
	switch {
	case req.URL.Path == "/raw/LocalCode/" && ref:
		body = "100644 blob 83dbdeaeb2deada3fcc18e5119ada299756e5e0f\tlocalcode-0.129.0-linux-amd64.tar.gz\n"
	case req.URL.Path == "/raw/LocalCode/localcode-0.129.0-linux-amd64.tar.gz.sha256" && ref:
		body = m.sum + "  localcode-0.129.0-linux-amd64.tar.gz\n"
	default:
		code = http.StatusNotFound
	}
	return &http.Response{
		Status:     http.StatusText(code),
		StatusCode: code,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

// A Bitbucket raw directory keeps its ref in the query, and every asset
// URL keeps it. The checksum beside an asset is at the asset's path plus
// ".sha256", with the same ref: appended after the query, the suffix
// went into the ref, the mirror answered 404, and a published checksum
// was never used. (Found by review.)
func TestAChecksumBesideAMirrorsAssetKeepsItsRef(t *testing.T) {
	const sum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	m := &a10Mirror{sum: sum}
	c := Checker{Client: &http.Client{Transport: m}}
	ctx := context.Background()

	rel, err := c.LatestFromURL(ctx, "http://mirror.test/raw/LocalCode/?at=refs/heads/master")
	if err != nil {
		t.Fatalf("LatestFromURL: %v", err)
	}
	if len(rel.Assets) != 1 {
		t.Fatalf("assets = %d, want 1", len(rel.Assets))
	}
	asset := rel.Assets[0].URL
	if got := c.DigestFor(ctx, asset); got != "sha256:"+sum {
		t.Errorf("DigestFor(%q) = %q, want the published checksum; asked at %q", asset, got, m.asked[len(m.asked)-1])
	}
	for _, c := range []struct{ in, want string }{
		{"http://m.test/a.tar.gz", "http://m.test/a.tar.gz.sha256"},
		{"http://m.test/a.tar.gz?at=refs/heads/x", "http://m.test/a.tar.gz.sha256?at=refs/heads/x"},
	} {
		if got := sidecarURL(c.in); got != c.want {
			t.Errorf("sidecarURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The command-only install runs the download before it replaces anything,
// as the app install does: one that passed its checksum and does not run
// here was installed over a command that did. (Found by review.)
func TestInstallScriptKeepsTheCommandWhenTheNewOneDoesNotRun(t *testing.T) {
	needsUnix(t)
	home := t.TempDir()
	exe := filepath.Join(home, ".local", "bin", "localcode")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho 0.198.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := tarball(t, t.TempDir(), "release.tar.gz", map[string]string{
		"localcode": "#!/bin/sh\nexit 1\n",
	})
	bad, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bad)
	digest := hex.EncodeToString(sum[:])
	// On macOS only a release before the app was a command alone.
	srv, args := fakeRelease(t, "0.199.0", bad, digest), []string(nil)
	if runtime.GOOS == "darwin" {
		srv = fakeReleaseOf(t, "0.199.0", "localcode-0.199.0-darwin-universal.tar.gz", bad, digest)
		args = []string{"--version", "0.199.0"}
	}
	out, err := runInstall(t, home, srv, args...)
	if err == nil {
		t.Fatalf("a command that does not run was installed:\n%s", out)
	}
	if !strings.Contains(out, "does not run") {
		t.Errorf("the failure does not say what was wrong: %q", out)
	}
	if got := says(t, exe); got != "0.198.0" {
		t.Errorf("the installed command was replaced: it says %q", got)
	}
}
