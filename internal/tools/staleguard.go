package tools

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// A write refused when the file changed since this conversation last saw it.
//
// write_file replaces a whole file with what the model holds of it, and
// edit replaces text the model chose by what it last read. Either one,
// made after somebody else changed the file (the person in their editor,
// another conversation, a command), is made on a version the model has
// not seen: write_file throws that change away, and edit can land in code
// whose meaning moved under it. Its exact match proves only that the old
// text is still there.
//
// So each conversation remembers the content it last saw of each file:
// the bytes its own read_file returned, or what the file held after its
// own write_file or edit and the post_tool_use hooks that follow it (a
// formatter's change is this program's own, and counts as seen). A write
// tool on a file whose content is no longer that is refused, with what
// to do: read it again. A file the conversation never read or wrote is
// not refused: there is no version to be behind.
//
// It is in memory: a restart, or an update's handoff, starts every
// conversation with nothing recorded, so nothing is refused. And it is a
// guard, not a lock: a change made between the check and the write by a
// program outside this one is not seen. Writes this process makes to one
// file go one at a time, from the check through the hooks to the record,
// so two conversations cannot both pass the check on the same version.
// IMPROVEMENTS item 35.

// FileGuard is Registry.Files.
type FileGuard interface {
	// Saw records data as what path held when a read returned it.
	Saw(ctx context.Context, path string, data []byte)
	// Hold is called before a write tool runs on path. refusal is the
	// tool's answer in its place, or "" to go ahead. release is called
	// once the write and its hooks are done, wrote telling whether the
	// write succeeded. It is never nil.
	Hold(ctx context.Context, path string) (release func(wrote bool), refusal string)
}

type fileGuardKey struct{}

func withFileGuard(ctx context.Context, g FileGuard) context.Context {
	if g == nil {
		return ctx
	}
	return context.WithValue(ctx, fileGuardKey{}, g)
}

// sawFile is what a read tool calls with the bytes it read.
func sawFile(ctx context.Context, path string, data []byte) {
	if g, ok := ctx.Value(fileGuardKey{}).(FileGuard); ok {
		g.Saw(ctx, path, data)
	}
}

// NewFileGuard returns the guard for a registry whose calls carry the
// conversation they belong to, as sessionOf reads it. A call with no
// conversation is neither recorded nor refused.
func NewFileGuard(sessionOf func(context.Context) (string, bool)) FileGuard {
	return &fileGuard{
		sessionOf: sessionOf,
		seen:      map[string]map[string][sha256.Size]byte{},
		locks:     map[string]*pathLock{},
	}
}

type fileGuard struct {
	sessionOf func(context.Context) (string, bool)

	mu    sync.Mutex
	seen  map[string]map[string][sha256.Size]byte // conversation -> file -> content
	locks map[string]*pathLock
}

type pathLock struct {
	mu    sync.Mutex
	users int
}

func (g *fileGuard) session(ctx context.Context) string {
	if g.sessionOf == nil {
		return ""
	}
	id, ok := g.sessionOf(ctx)
	if !ok {
		return ""
	}
	return id
}

// fileKey is the one name for a file however it is reached: through a
// symlink, or (on the systems whose file systems ignore case by default)
// in another case. Two names for one file must not keep two records, or a
// change made through one would pass a check made through the other.
func fileKey(path string) string {
	key := filepath.Clean(path)
	if p, err := resolvePhysical(path); err == nil {
		key = p
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key
}

func (g *fileGuard) Saw(ctx context.Context, path string, data []byte) {
	sid := g.session(ctx)
	if sid == "" {
		return
	}
	g.record(sid, fileKey(path), sha256.Sum256(data))
}

func (g *fileGuard) record(sid, key string, sum [sha256.Size]byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	files := g.seen[sid]
	if files == nil {
		files = map[string][sha256.Size]byte{}
		g.seen[sid] = files
	}
	files[key] = sum
}

func (g *fileGuard) forget(sid, key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.seen[sid], key)
}

// Forget drops what a conversation saw: it is deleted.
func (g *fileGuard) Forget(sid string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.seen, sid)
}

func (g *fileGuard) recorded(sid, key string) ([sha256.Size]byte, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	sum, ok := g.seen[sid][key]
	return sum, ok
}

// lock takes key's lock, and returns its release.
func (g *fileGuard) lock(key string) func() {
	g.mu.Lock()
	l := g.locks[key]
	if l == nil {
		l = &pathLock{}
		g.locks[key] = l
	}
	l.users++
	g.mu.Unlock()
	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		g.mu.Lock()
		l.users--
		if l.users == 0 {
			delete(g.locks, key)
		}
		g.mu.Unlock()
	}
}

func (g *fileGuard) Hold(ctx context.Context, path string) (func(bool), string) {
	sid := g.session(ctx)
	if sid == "" {
		return func(bool) {}, ""
	}
	key := fileKey(path)
	unlock := g.lock(key)
	release := func(wrote bool) {
		defer unlock()
		if !wrote {
			return
		}
		sum, err := hashFile(path)
		switch {
		case err == nil:
			g.record(sid, key, sum)
		case errors.Is(err, fs.ErrNotExist):
			g.forget(sid, key)
		}
	}
	want, ok := g.recorded(sid, key)
	if !ok {
		return release, ""
	}
	got, err := hashFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		unlock()
		return func(bool) {}, fmt.Sprintf("%s was removed after this conversation last read it. "+
			"Check whether it should exist before writing it again: list its directory, or read it if it is back.", path)
	case err != nil:
		// Unreadable now: the tool's own attempt says why, better than a
		// guess here would.
		return release, ""
	case got != want:
		unlock()
		return func(bool) {}, fmt.Sprintf("%s has changed since this conversation last read it: by the person, "+
			"another conversation, or a command. Read it again, then make the change on what it holds now.", path)
	}
	return release, ""
}

// hashFile is the SHA-256 of path's content, read as a stream, so a large
// file costs no more memory than a small one.
func hashFile(path string) ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}
