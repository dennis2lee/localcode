package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// linkOrSkip makes a symbolic link, or skips the test where the system
// will not (Windows without the privilege).
func linkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
}

func physical(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The directory a "d" answer covers is where the file is, not where its
// link sits. Named by the link's parent, the prompt offered the workspace
// itself, and a directory approved earlier covered every link inside it.
func TestOutsideDirIsWhereALinkLeads(t *testing.T) {
	ws, outside := t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkOrSkip(t, secret, filepath.Join(ws, "link.txt"))
	linkOrSkip(t, filepath.Join(outside, "new.txt"), filepath.Join(ws, "dangling.txt"))
	if err := os.Mkdir(filepath.Join(outside, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkOrSkip(t, filepath.Join(outside, "sub"), filepath.Join(ws, "linkdir"))

	ctx := WithWorkingDir(context.Background(), ws)
	want := physical(t, outside)
	for _, subject := range []string{"link.txt", "dangling.txt", filepath.Join(ws, "link.txt")} {
		if got := OutsideDir(ctx, subject); got != want {
			t.Errorf("OutsideDir(%q) = %q, want the target's directory %q", subject, got, want)
		}
	}
	if got, want := OutsideDir(ctx, "linkdir"), filepath.Join(want, "sub"); got != want {
		t.Errorf("OutsideDir(link to a directory) = %q, want %q", got, want)
	}
	// An ordinary file and a file not written yet: their own directory.
	if got, want := OutsideDir(ctx, "plain.txt"), physical(t, ws); got != want {
		t.Errorf("OutsideDir(new file) = %q, want %q", got, want)
	}
}

// An absolute pattern with a wildcard in its first element lists the
// root. Its fixed part used to be "", which the boundary reads as a tool
// with nothing to say, so "/*" listed the root and nothing asked.
func TestARootWildcardGlobIsAQuestionAboutTheRoot(t *testing.T) {
	if filepath.Separator != '/' {
		t.Skip("POSIX patterns")
	}
	ws, outside := t.TempDir(), t.TempDir()
	ctx := WithWorkingDir(context.Background(), ws)
	real := physical(t, outside)
	// "/private/var/..." becomes "/[p]rivate/var/.../*".
	bracketed := "/[" + real[1:2] + "]" + real[2:] + "/*"
	for _, pattern := range []string{"/*", bracketed} {
		in, _ := json.Marshal(map[string]string{"pattern": pattern})
		subject := Glob{}.Subject(in)
		if subject != "/" {
			t.Errorf("Subject(%q) = %q, want /", pattern, subject)
		}
		if !OutsideWorkspace(ctx, subject) {
			t.Errorf("%q is not outside the workspace", pattern)
		}
	}
}

// A wildcard that passes through a directory link out of the workspace
// does not list the other directory; "link/*", whose fixed part is the
// link, is the call that asks. A link to a directory inside the
// workspace is still listed through.
func TestGlobLeavesOutWhatALinkOutOfTheWorkspaceReaches(t *testing.T) {
	ws, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "leak.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "src", "kept.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	linkOrSkip(t, outside, filepath.Join(ws, "link"))
	linkOrSkip(t, filepath.Join(ws, "src"), filepath.Join(ws, "alias"))

	patterns := []string{"[l]ink/*", "*/*"}
	if runtime.GOOS != "windows" {
		// A backslash escapes the next letter: the pattern is a pattern,
		// not the literal path it reads as. (Found by review.)
		patterns = append(patterns, `l\ink/le\ak.txt`)
	}
	for _, smart := range []bool{false, true} {
		ctx := WithSmartAgent(WithWorkingDir(context.Background(), ws), smart)
		for _, pattern := range patterns {
			in, _ := json.Marshal(map[string]string{"pattern": pattern})
			res := Glob{}.Execute(ctx, in)
			if strings.Contains(res.Content, "leak.txt") {
				t.Errorf("smart=%v %q listed a directory outside the workspace:\n%s", smart, pattern, res.Content)
			}
			if !strings.Contains(res.Content, "link out of the workspace") {
				t.Errorf("smart=%v %q did not say what it left out:\n%s", smart, pattern, res.Content)
			}
		}
		in, _ := json.Marshal(map[string]string{"pattern": "[a]lias/*"})
		if res := (Glob{}).Execute(ctx, in); !strings.Contains(res.Content, "kept.txt") {
			t.Errorf("smart=%v a link inside the workspace was not listed through:\n%s", smart, res.Content)
		}
	}
}

// A file link inside the searched tree that leads out of the workspace is
// not opened, and the answer names it. A link to a file inside the
// workspace is searched as before.
func TestGrepDoesNotFollowALinkOutOfTheWorkspace(t *testing.T) {
	ws, outside := t.TempDir(), t.TempDir()
	creds := filepath.Join(outside, "creds.txt")
	if err := os.WriteFile(creds, []byte("TOKEN=outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "real.txt"), []byte("TOKEN=inside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkOrSkip(t, creds, filepath.Join(ws, "innocent.txt"))
	linkOrSkip(t, filepath.Join(ws, "real.txt"), filepath.Join(ws, "alias.txt"))

	for _, smart := range []bool{false, true} {
		ctx := WithSmartAgent(WithWorkingDir(context.Background(), ws), smart)
		in, _ := json.Marshal(map[string]string{"pattern": "TOKEN", "path": "."})
		res := Grep{}.Execute(ctx, in)
		if strings.Contains(res.Content, "outside") {
			t.Errorf("smart=%v grep read through a link out of the workspace:\n%s", smart, res.Content)
		}
		if !strings.Contains(res.Content, "did not follow innocent.txt") {
			t.Errorf("smart=%v grep did not name the link it left alone:\n%s", smart, res.Content)
		}
		if !strings.Contains(res.Content, "alias.txt:1:TOKEN=inside") {
			t.Errorf("smart=%v a link inside the workspace was not searched:\n%s", smart, res.Content)
		}
	}

	// The link named as the path is a question the boundary asked, and
	// once it is asked the grep reads it.
	ctx := WithWorkingDir(context.Background(), ws)
	in, _ := json.Marshal(map[string]string{"pattern": "TOKEN", "path": "innocent.txt"})
	if res := (Grep{}).Execute(ctx, in); !strings.Contains(res.Content, "TOKEN=outside") {
		t.Errorf("grep of the link's own path did not read it:\n%s", res.Content)
	}
}

// An empty file read with Smart Agent on is an empty answer, not a read
// past the end.
func TestReadingAnEmptyFileIsNotAnError(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "__init__.py"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, smart := range []bool{false, true} {
		ctx := WithSmartAgent(WithWorkingDir(context.Background(), ws), smart)
		res := ReadFile{}.Execute(ctx, json.RawMessage(`{"path":"__init__.py"}`))
		if res.IsError {
			t.Errorf("smart=%v: %q", smart, res.Content)
		}
	}
	ctx := WithSmartAgent(WithWorkingDir(context.Background(), ws), true)
	if res := (ReadFile{}).Execute(ctx, json.RawMessage(`{"path":"__init__.py","offset":2}`)); !res.IsError {
		t.Errorf("offset 2 of an empty file is past its end, got %q", res.Content)
	}
}
