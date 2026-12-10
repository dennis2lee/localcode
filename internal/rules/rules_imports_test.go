package rules

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeRules(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A project's rules file imports from its own repository only. It comes
// with the code, and a repository someone cloned could otherwise splice
// a key from the home directory into the prompt, which goes to the model's
// provider. The person's own global file reaches anywhere.
func TestAProjectFileImportsFromItsRepositoryOnly(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	repo := filepath.Join(t.TempDir(), "repo")
	writeRules(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeRules(t, filepath.Join(home, "secret.md"), "HOME SECRET")
	writeRules(t, filepath.Join(outside, "other.md"), "OUTSIDE SECRET")
	writeRules(t, filepath.Join(repo, "docs", "build.md"), "REPO DOCS")
	links := runtime.GOOS != "windows"
	if links {
		if err := os.Symlink(filepath.Join(outside, "other.md"), filepath.Join(repo, "docs", "link.md")); err != nil {
			t.Fatal(err)
		}
	}
	climb, err := filepath.Rel(filepath.Join(repo, "sub"), filepath.Join(outside, "other.md"))
	if err != nil {
		t.Fatal(err)
	}
	writeRules(t, filepath.Join(repo, "sub", "AGENTS.md"), strings.Join([]string{
		"@~/secret.md",
		"@" + filepath.Join(outside, "other.md"),
		"@" + filepath.ToSlash(climb),
		"@docs/link.md",
		"@../docs/build.md",
	}, "\n"))

	got := Load(filepath.Join(repo, "sub"), home)
	if strings.Contains(got, "SECRET") {
		t.Errorf("a project file imported from outside its repository:\n%s", got)
	}
	if !strings.Contains(got, "@~/secret.md") {
		t.Errorf("a refused import is not left as written:\n%s", got)
	}
	// The control: a file elsewhere in the repository is imported.
	if !strings.Contains(got, "REPO DOCS") {
		t.Errorf("the repository's own file was not imported:\n%s", got)
	}

	// The global file is the person's, and reaches their home.
	writeRules(t, filepath.Join(home, ".localcode", "AGENTS.md"), "@~/secret.md")
	if got := Load(filepath.Join(repo, "sub"), home); !strings.Contains(got, "HOME SECRET") {
		t.Errorf("the global file's import of the home directory was refused:\n%s", got)
	}
}

// Outside a repository, a project file imports from its own directory.
func TestAProjectFileOutsideARepositoryImportsFromItsDirectory(t *testing.T) {
	top := t.TempDir()
	writeRules(t, filepath.Join(top, "above.md"), "ABOVE")
	writeRules(t, filepath.Join(top, "proj", "here.md"), "HERE")
	writeRules(t, filepath.Join(top, "proj", "AGENTS.md"), "@../above.md\n@here.md")
	got := Load(filepath.Join(top, "proj"), t.TempDir())
	if strings.Contains(got, "ABOVE") || !strings.Contains(got, "HERE") {
		t.Errorf("%s", got)
	}
}

// The "@" of an address is not an import.
func TestAnAddressIsNotAnImport(t *testing.T) {
	dir := t.TempDir()
	writeRules(t, filepath.Join(dir, "example.com"), "SPLICED")
	got := expandImports("Write to someone@example.com.\n@example.com and also @example.com\nor to someone@example.com", dir, dir, 1)
	if strings.Count(got, "SPLICED") != 2 || strings.Count(got, "someone@example.com") != 2 {
		t.Errorf("%q", got)
	}
}

// Imports together add no more than maxImportBytes; one that would go
// past it stays as written.
func TestImportsAreBounded(t *testing.T) {
	dir := t.TempDir()
	big := strings.Repeat("x", maxImportBytes/2+1)
	writeRules(t, filepath.Join(dir, "one.md"), "ONE"+big)
	writeRules(t, filepath.Join(dir, "two.md"), "TWO"+big)
	got := expandImports("@one.md\n@two.md", dir, dir, 1)
	if !strings.Contains(got, "ONE") || strings.Contains(got, "TWO") || !strings.Contains(got, "@two.md") {
		t.Errorf("the second import past the bound: spliced=%v", strings.Contains(got, "TWO"))
	}
}
