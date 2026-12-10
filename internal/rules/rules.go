// Package rules implements opencode-style AGENTS.md project/user rules
// files: a plain Markdown file with build/test/architecture/convention
// notes that gets folded into the system prompt automatically, with
// CLAUDE.md accepted as an equal second name. The project file is found
// by walking up from the session's directory; the user-level one comes
// from the home root internal/userdirs chose. It also supports
// Claude Code's "@path/to/import" syntax for splicing other files in.
package rules

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"localcode/internal/userdirs"
)

const sectionHeader = "Project/user rules:"

// maxImportDepth caps recursive "@path" imports (an imported file can
// itself import others), matching Claude Code's own limit.
const maxImportDepth = 4

// maxImportBytes bounds what imports add to the prompt, every splice of
// every rules file counted together. An import past it stays as written.
// Unbounded, one import of a large file, or of a device that never ends,
// made the prompt as large as the file, on every turn.
const maxImportBytes = 192 << 10

var projectNames = []string{"AGENTS.md", "CLAUDE.md"}

// Load finds the nearest project-level rules file (searching dir and its
// parent directories up to and including the git repo root, or the
// filesystem root if there's no repo) and the global rules files (both
// names, in whichever home root internal/userdirs chose), expands any
// "@path"
// imports in each, and returns a system-prompt section combining whichever
// were found. Returns "" if none exist.
//
// dir is the directory the session is working in, not the process's — two
// sessions in two projects get their own project's rules, and moving a
// session's workspace moves which AGENTS.md/CLAUDE.md it obeys. It is read
// per turn rather than cached at startup, so editing the file takes effect
// on the next message instead of on the next restart.
//
// A project file's imports stay inside its repository (or, outside one,
// its own directory). The file comes with the code, and a repository
// someone cloned could otherwise import "@~/.ssh/id_ed25519" into the
// prompt, which goes to the model's provider. The global files are the
// person's own and reach anywhere.
func Load(dir, home string) string {
	var found []string
	left := maxImportBytes
	if project, projectDir := findProjectRules(dir); project != "" {
		im := importer{home: home, within: physical(repoRoot(projectDir)), left: &left}
		found = append(found, im.expand(project, projectDir, 1))
	}
	for _, g := range findGlobalRules(home) {
		im := importer{home: home, left: &left}
		found = append(found, im.expand(g.content, filepath.Dir(g.path), 1))
	}
	if len(found) == 0 {
		return ""
	}
	return sectionHeader + "\n\n" + strings.Join(found, "\n\n") + "\n"
}

func findProjectRules(cwd string) (content, dir string) {
	d := cwd
	for {
		for _, name := range projectNames {
			data, err := os.ReadFile(filepath.Join(d, name))
			if err == nil {
				return string(data), d
			}
		}
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return "", "" // reached the repo root without finding one, stop climbing
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", "" // reached the filesystem root
		}
		d = parent
	}
}

// repoRoot is the repository a project rules file is in: the nearest
// directory at or above dir with a .git, or dir itself outside one.
func repoRoot(dir string) string {
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return dir
		}
		d = parent
	}
}

// physical is p with its links resolved, or p where that fails.
func physical(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// globalFile is one user-level rules file that exists.
type globalFile struct {
	path    string
	content string
}

// findGlobalRules reads the global rules out of one home directory, the
// first root that exists (internal/userdirs picks it: ~/.claude, else
// ~/.opencode, else ~/.localcode). Skills and commands are read from every
// root instead; see userdirs.SkillDirs and userdirs.CommandDirs.
//
// One root rather than all of them, because a person's standing
// instructions are a single voice. Two roots' worth spliced together is
// two sets of conventions in one prompt, and the second set is the one
// nobody remembers writing.
//
// The cost is real and was once a bug report: this used to read
// ~/.localcode/AGENTS.md and ~/.claude/CLAUDE.md together, precisely
// because taking only the first meant anyone who set up localcode after
// using Claude Code silently lost the file they had already written. The
// same loss is possible again, in the other direction — a ~/.claude wins
// and a ~/.localcode/AGENTS.md stops being read. What makes it liveable
// is that it is no longer silent: startup logs which root it chose, and
// the rules section names the file it read.
//
// Inside the winning root both names are read, since AGENTS.md and
// CLAUDE.md are two names for one thing and a root that has both meant
// both.
func findGlobalRules(home string) []globalFile {
	root := userdirs.At(home).Path
	var out []globalFile
	for _, name := range projectNames {
		p := filepath.Join(root, name)
		if data, err := os.ReadFile(p); err == nil {
			out = append(out, globalFile{path: p, content: string(data)})
		}
	}
	return out
}

var (
	fencedBlockPattern = regexp.MustCompile("(?s)```.*?```")
	inlineCodePattern  = regexp.MustCompile("`[^`\n]*`")
	// At the start of a line or after a space, so the "@" of an address
	// (someone@example.com) is not an import of example.com.
	importPattern = regexp.MustCompile(`(^|\s)@(\S+)`)
)

// importer expands the imports of one rules file: "@path/to/file"
// references become that file's contents (recursively expanded up to
// maxImportDepth), with relative paths resolved against the directory of
// the file containing the reference, not the process cwd, and "~/"
// against home. References inside fenced code blocks or inline code spans
// are left untouched, so mentioning a path in backticks doesn't trigger
// an import. An unreadable or missing import is left as literal text
// rather than erroring: a rules file shouldn't break the whole system
// prompt over a typo.
type importer struct {
	home string
	// within, when set, is the directory every import must resolve
	// into, its links resolved. See Load.
	within string
	// left is what imports may still add, shared by every file Load
	// reads. See maxImportBytes.
	left *int
}

func (im importer) expand(content, baseDir string, depth int) string {
	if depth > maxImportDepth {
		return content
	}
	return withCodeProtected(content, func(text string) string {
		return importPattern.ReplaceAllStringFunc(text, func(match string) string {
			m := importPattern.FindStringSubmatch(match)
			lead, ref := m[1], m[2]
			path, data, ok := im.read(resolveImportPath(ref, baseDir, im.home))
			if !ok {
				return match
			}
			return lead + im.expand(data, filepath.Dir(path), depth+1)
		})
	})
}

// read is the file an import names, with its links resolved: a regular
// file, inside im.within when that is set, and no larger than what is
// left. A device or a pipe could be read without end.
func (im importer) read(path string) (string, string, bool) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", false
	}
	if im.within != "" && !inside(im.within, real) {
		return "", "", false
	}
	// Before the open, which waits for a writer on a pipe.
	if fi, err := os.Stat(real); err != nil || !fi.Mode().IsRegular() {
		return "", "", false
	}
	f, err := os.Open(real)
	if err != nil {
		return "", "", false
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return "", "", false
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(*im.left)+1))
	if err != nil || len(data) > *im.left {
		return "", "", false
	}
	*im.left -= len(data)
	return real, string(data), true
}

// inside reports whether path is root or under it. Case is ignored on
// Windows, whose file names ignore it.
func inside(root, path string) bool {
	if runtime.GOOS == "windows" {
		root, path = strings.ToLower(root), strings.ToLower(path)
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func resolveImportPath(ref, baseDir, home string) string {
	switch {
	case strings.HasPrefix(ref, "~/"):
		return filepath.Join(home, ref[len("~/"):])
	case filepath.IsAbs(ref):
		return ref
	default:
		return filepath.Join(baseDir, ref)
	}
}

// withCodeProtected runs fn over content with fenced code blocks and
// inline code spans temporarily swapped out for placeholders, then
// restores them verbatim in fn's output — so fn never sees "@" references
// that were only ever meant as literal text inside code.
func withCodeProtected(content string, fn func(string) string) string {
	var fenced, inline []string

	withoutFences := fencedBlockPattern.ReplaceAllStringFunc(content, func(m string) string {
		fenced = append(fenced, m)
		return fmt.Sprintf("\x00FENCE%d\x00", len(fenced)-1)
	})
	withoutInline := inlineCodePattern.ReplaceAllStringFunc(withoutFences, func(m string) string {
		inline = append(inline, m)
		return fmt.Sprintf("\x00CODE%d\x00", len(inline)-1)
	})

	out := fn(withoutInline)

	for i, s := range inline {
		out = strings.ReplaceAll(out, fmt.Sprintf("\x00CODE%d\x00", i), s)
	}
	for i, s := range fenced {
		out = strings.ReplaceAll(out, fmt.Sprintf("\x00FENCE%d\x00", i), s)
	}
	return out
}
