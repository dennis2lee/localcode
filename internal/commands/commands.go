// Package commands implements opencode-style custom slash commands: a
// Markdown file with optional YAML frontmatter (description/agent/model)
// whose body is a prompt template, invoked as "/<filename>". The body
// supports "$ARGUMENTS" (the whole argument string), "$1".."$9"
// (positional arguments), "!`shell command`" (inlines the command's
// stdout), and "@path" (inlines a file's contents) — the same expansion
// primitives opencode's commands use.
package commands

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"localcode/internal/skills"
	"log"
	"os"
	"time"

	"localcode/internal/shell"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

type Command struct {
	Name        string
	Description string
	Agent       string
	Model       string
	Body        string
	Path        string

	// ModelInvocable lets the model call this command itself, rather than
	// only the person typing its name. Off unless the file asks for it:
	// the model reads files, command output and whatever an MCP server
	// returned, so anything it can trigger is reachable from text it did
	// not write.
	ModelInvocable bool

	// Refused says why ModelInvocable was asked for and not granted, or
	// "". The command still works when a person types it — what is
	// refused is only the automatic invocation, and the reason is kept so
	// "/commands" can say it rather than leaving a file whose frontmatter
	// silently did nothing.
	Refused string
}

type frontmatter struct {
	Description    string `yaml:"description"`
	Agent          string `yaml:"agent"`
	Model          string `yaml:"model"`
	ModelInvocable bool   `yaml:"model_invocable"`
}

// shellSplice matches the one substitution a model-invocable command may
// not carry.
//
// A "!`cmd`" is run at render time by runShell, which is not the bash
// tool and is gated by nothing: a person typing the command's name has
// already chosen to run whatever is in the file they wrote. A model
// calling it has not, and would have a way to run a shell command that
// the permission gate never sees. So the two are refused together rather
// than the shell call being quietly promoted to a privileged one.
var shellSplice = regexp.MustCompile("!`[^`]*`")

// fileSplice matches an @path splice, as expandPattern reads one.
var fileSplice = regexp.MustCompile(`@\S+`)

// leavesProject reports whether an @path splice names a file outside the
// directory the command runs in: an absolute path, a drive, a home
// directory, or a ".." anywhere in it. A symlink inside the project that
// leads out is not seen here; the directory is not known at load time.
func leavesProject(ref string) bool {
	if filepath.IsAbs(ref) || filepath.VolumeName(ref) != "" || strings.HasPrefix(ref, "/") ||
		strings.HasPrefix(ref, `\`) || strings.HasPrefix(ref, "~") {
		return true
	}
	for _, part := range strings.FieldsFunc(ref, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return true
		}
	}
	return false
}

// checkModelInvocable reports whether a command may be called by the
// model, and why not when it may not.
func checkModelInvocable(fm frontmatter, body string) (bool, string) {
	if !fm.ModelInvocable {
		return false, ""
	}
	if shellSplice.MatchString(body) {
		return false, "model_invocable is refused for a command containing a !`shell command`: " +
			"that runs at render time, without the permission gate the bash tool goes through, " +
			"so a model calling this command would be running a shell command nobody was asked about. " +
			"Remove the splice, or drop model_invocable and keep typing the command yourself."
	}
	// The same reasoning for a file: an @path is read at render time
	// without the question read_file asks about a file outside the
	// workspace, so a command the model may call could hand it any file
	// on the computer. (Found by review.)
	for _, m := range fileSplice.FindAllString(body, -1) {
		if leavesProject(m[1:]) {
			return false, "model_invocable is refused for a command that splices a file from outside its project (" + m + "): " +
				"the file is read at render time, without the question read_file asks before reading outside the workspace. " +
				"Use a path inside the project, or drop model_invocable and keep typing the command yourself."
		}
	}
	return true, ""
}

// LoadAll scans each directory in dirs for "*.md" files, one command per
// file (the filename minus its extension becomes the command name).
// Directories are scanned in order and a name seen in an earlier directory
// wins over the same name in a later one: list them highest first. See
// userdirs.CommandDirs.
//
// A command file that cannot be read or parsed, and a commands directory
// that cannot be listed, is skipped with one log line naming its path and
// the reason, rather than failing the load. Every root is read, so one of
// these may sit in a root that used to be ignored, and a leftover there must
// not stop startup. A command that is skipped does not hold its name: a
// lower one of the same name loads instead.
func LoadAll(dirs ...string) ([]Command, error) {
	var out []Command
	seen := map[string]bool{}
	// The same directory, given twice, is read once, judged by where it
	// really is: the project root and the home root are one directory
	// whenever localcode is run in a home directory, and ~/.opencode/command
	// linked to ~/.claude/commands is one set of files under two names. See
	// internal/skills for the whole of it.
	readDirs := map[string]bool{}

	for _, dir := range dirs {
		key := filepath.Clean(dir)
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			key = real
		}
		if readDirs[key] {
			continue
		}
		readDirs[key] = true
		entries, missing, err := skills.ListDir(dir)
		if missing {
			continue
		}
		if err != nil {
			var pe *fs.PathError
			reason := err.Error()
			if errors.As(err, &pe) {
				reason = pe.Err.Error()
			}
			log.Printf("commands: skipping %s: the commands directory cannot be read: %s", dir, reason)
			continue
		}

		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ".md")
			if seen[name] {
				continue
			}

			path := filepath.Join(dir, e.Name())
			cmd, err := parseCommandFile(path)
			if err != nil {
				// The error names the file already: the read's and the
				// frontmatter's both carry the path.
				log.Printf("commands: skipping %v", err)
				continue
			}
			cmd.Name = name
			seen[name] = true
			out = append(out, cmd)
		}
	}
	return out, nil
}

func parseCommandFile(path string) (Command, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Command{}, err
	}
	// Through the same normaliser skills use, so a command written on
	// Windows keeps its frontmatter instead of sending the YAML to the
	// model as the first lines of its body.
	content := skills.NormalizeMarkdown(string(data))

	var fm frontmatter
	body := content
	if strings.HasPrefix(content, "---\n") {
		rest := content[len("---\n"):]
		if end := strings.Index(rest, "\n---"); end >= 0 {
			if err := yaml.Unmarshal([]byte(rest[:end]), &fm); err != nil {
				return Command{}, fmt.Errorf("%s: parse frontmatter: %w", path, err)
			}
			body = strings.TrimPrefix(rest[end+len("\n---"):], "\n")
		}
	}

	invocable, refused := checkModelInvocable(fm, body)
	return Command{
		Description:    fm.Description,
		Agent:          fm.Agent,
		Model:          fm.Model,
		Body:           body,
		Path:           path,
		ModelInvocable: invocable,
		Refused:        refused,
	}, nil
}

// expandPattern matches, as whole tokens, each construct Expand knows:
// $ARGUMENTS, a positional $1-$9, a !`shell command`, or an @file
// reference. Matching all four in one alternation lets Expand run a single
// left-to-right pass — so substituted content (a shell command's output,
// or an argument value) is never itself re-scanned for further directives.
// That matters for safety: without it, `!`echo @/etc/passwd“ would read
// /etc/passwd, and an argument like "@/secret" spliced via $ARGUMENTS
// would too.
var expandPattern = regexp.MustCompile("\\$ARGUMENTS|\\$[1-9]|!`[^`]*`|@\\S+")

// SegmentKind says where a piece of an expanded command came from.
//
// The kinds exist because an expansion is not one thing. A command body
// can splice a file off the disk and the output of a shell command into
// the middle of its own text, and the result used to leave here as one
// string with nothing to say about which half the person wrote. What
// reads that string is a model, and a model deciding whether to follow
// an instruction needs to know that this sentence came from the command
// and that one came out of a file.
type SegmentKind string

const (
	// SegmentTemplate is the command's own body: what the person who
	// installed the command wrote.
	SegmentTemplate SegmentKind = "template"
	// SegmentArguments is what the person typed after the command name.
	SegmentArguments SegmentKind = "arguments"
	// SegmentFile is the contents of an @path reference.
	SegmentFile SegmentKind = "file"
	// SegmentShell is the stdout of a !`cmd` reference.
	SegmentShell SegmentKind = "shell"
)

// Segment is one piece of an expanded command, with where it came from
// and, for a file or a shell command, what it was.
type Segment struct {
	Kind SegmentKind
	// Ref is the path for a file segment and the command line for a
	// shell segment. Empty for the template and for arguments.
	Ref  string
	Text string
}

// Expand renders cmd's body against the given raw argument string and
// working directory, returning the text the model receives. See
// ExpandSegments for the same expansion with its seams intact.
func Expand(cmd Command, args, cwd string) (string, error) {
	segs, err := ExpandSegments(cmd, args, cwd)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, seg := range segs {
		b.WriteString(seg.Text)
	}
	return b.String(), nil
}

// ExpandSegments renders cmd's body in a single pass and returns it as
// the pieces it was made of: $ARGUMENTS is replaced with args verbatim,
// $1-$9 with whitespace-split positional fields (empty string if not
// supplied), !`cmd` with the stdout of running cmd via the shell
// (cwd-relative, with $ARGUMENTS/$N substituted into the command first),
// and @path with the contents of the file at path (resolved against cwd).
//
// Concatenating the segments reproduces exactly what Expand returns, so
// the wire format is unchanged and the seams are additional information
// rather than a different request.
func ExpandSegments(cmd Command, args, cwd string) ([]Segment, error) {
	fields := strings.Fields(args)
	var expandErr error
	var segs []Segment

	// The template text between matches, accumulated so consecutive
	// literal stretches are one segment rather than one per gap.
	var pending strings.Builder
	flush := func() {
		if pending.Len() > 0 {
			segs = append(segs, Segment{Kind: SegmentTemplate, Text: pending.String()})
			pending.Reset()
		}
	}
	add := func(kind SegmentKind, ref, text string) {
		flush()
		segs = append(segs, Segment{Kind: kind, Ref: ref, Text: text})
	}

	body := cmd.Body
	last := 0
	for _, loc := range expandPattern.FindAllStringIndex(body, -1) {
		if expandErr != nil {
			break
		}
		pending.WriteString(body[last:loc[0]])
		last = loc[1]
		tok := body[loc[0]:loc[1]]
		switch {
		case tok == "$ARGUMENTS":
			add(SegmentArguments, "", args)
		case len(tok) == 2 && tok[0] == '$': // $1-$9
			value := ""
			if i := int(tok[1] - '0'); i >= 1 && i <= len(fields) {
				value = fields[i-1]
			}
			add(SegmentArguments, tok, value)
		case strings.HasPrefix(tok, "!`"):
			cmdStr := substituteArgs(tok[2:len(tok)-1], args, fields)
			out, err := runShell(cmdStr, cwd)
			if err != nil {
				expandErr = err
				break
			}
			add(SegmentShell, cmdStr, out)
		case strings.HasPrefix(tok, "@"):
			ref := tok[1:]
			path := ref
			if !filepath.IsAbs(path) {
				path = filepath.Join(cwd, path)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				expandErr = fmt.Errorf("read @%s: %w", ref, err)
				break
			}
			// The framing is localcode's; only the file's own bytes are
			// the file's, which is what the segment boundary says.
			pending.WriteString("\n--- " + ref + " ---\n")
			add(SegmentFile, ref, string(data))
			pending.WriteString("\n---\n")
		}
	}
	if expandErr != nil {
		return nil, expandErr
	}
	pending.WriteString(body[last:])
	flush()
	return segs, nil
}

// substituteArgs replaces $ARGUMENTS and $1-$9 in a shell command string,
// so a command template can pass its arguments through to the shell (e.g.
// !`grep $1 somefile`). Only used for the shell-command text itself, not
// re-applied to that command's output.
func substituteArgs(s, args string, fields []string) string {
	s = strings.ReplaceAll(s, "$ARGUMENTS", args)
	for i := 1; i <= 9; i++ {
		val := ""
		if i <= len(fields) {
			val = fields[i-1]
		}
		s = strings.ReplaceAll(s, fmt.Sprintf("$%d", i), val)
	}
	return s
}

// embeddedShellTimeout bounds a `!...` expansion inside a slash command.
//
// It had none, while the bash tool has two minutes and hooks have thirty
// seconds — so one command that never returns held the turn open with no
// way to stop it. Generous, because these are ordinarily `git status` and
// the like, and the cost of being wrong is a command reported as timed
// out rather than one that hangs forever.
const embeddedShellTimeout = 30 * time.Second

func runShell(cmdStr, cwd string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), embeddedShellTimeout)
	defer cancel()
	c := shell.Command(ctx, cmdStr)
	c.Dir = cwd
	// Bounded as the bash tool's output is: the whole of it went into one
	// message, 20 MB of it in a test. (Found by review.)
	buf := &cappedBuffer{max: spliceOutputCap}
	c.Stdout = buf
	c.Stderr = buf
	if err := c.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("shell command %q did not finish within %s", cmdStr, embeddedShellTimeout)
		}
		return "", fmt.Errorf("shell command %q: %w", cmdStr, err)
	}
	kept := buf.b.Bytes()
	if buf.dropped > 0 {
		// Not half a character at the cut.
		i := len(kept) - 1
		for i > 0 && len(kept)-i < utf8.UTFMax && !utf8.RuneStart(kept[i]) {
			i--
		}
		if i >= 0 && !utf8.FullRune(kept[i:]) {
			kept = kept[:i]
		}
	}
	out := strings.TrimRight(string(kept), "\n")
	if buf.dropped > 0 {
		out += fmt.Sprintf("\n[%d more bytes of this command's output are not shown]", buf.dropped)
	}
	return out, nil
}

// spliceOutputCap is the most of a !`cmd` splice's output kept, the bash
// tool's own cap.
const spliceOutputCap = 4 << 20

// cappedBuffer keeps the first max bytes written to it and counts the rest.
type cappedBuffer struct {
	b       bytes.Buffer
	max     int
	dropped int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	room := c.max - c.b.Len()
	if room >= len(p) {
		return c.b.Write(p)
	}
	if room > 0 {
		c.b.Write(p[:room])
	}
	c.dropped += len(p) - max(room, 0)
	return len(p), nil
}
