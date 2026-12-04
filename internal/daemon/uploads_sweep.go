package daemon

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// A deleted conversation's dropped files are removed, unless a session
// log still on disk mentions the conversation's id.
//
// They were never removed, not even with their conversation. They cannot
// simply go with it: a fork copies its source's events, and with them the
// "[attached file: <path>]" lines that name the source's directory, so
// deleting the source took the files its forks refer to. A path pasted
// into another conversation, or given to a tool, is the same case without
// a fork.
//
// The rule is about the id, not the path. The directory is named for the
// conversation, so every mention of a file in it mentions the id, in
// whatever form a log holds the path: escaped once or twice inside JSON
// (a tool's input is a JSON string inside the event), with either slash,
// in any letter case Windows accepts. An id is letters, digits and
// hyphens, which JSON never escapes. Matched without regard to case. A
// log that mentions the id for another reason (a fork records its
// source's) keeps the files too, which errs the safe way.
//
// So a deleted conversation is marked (uploadsGone, holding the sessions
// directory it was deleted from), and a sweep removes the uploads of
// each marked conversation that has no metadata in that directory and
// that no log there mentions. A conversation kept because a log mentioned
// it is looked at again at every later delete, so its files go once the
// last log mentioning it does. A log or a directory that cannot be read
// keeps everything.
//
// The sweep holds uploadsMu while it decides and removes. A fork
// read-holds it while it copies, so a sweep never decides between a
// fork's read of its source and the copy reaching the fork's own log, and
// an upload read-holds it and takes the mark off its conversation. A path
// pasted into another conversation while a sweep runs is not waited for.
//
// A conversation that is not marked is never touched: one deleted before
// this existed, or one another daemon's conversations use. A daemon with
// another sessions directory (a test's) writes marks naming its own, and
// other daemons leave them alone.

// uploadsGone is the directory, under UploadsDir, that holds a mark for
// each deleted conversation whose uploads are still there: a file named
// for the conversation, holding the sessions directory it was deleted
// from. Apart from the conversations' own directories, so no dropped
// file can be taken for a mark, and the dot keeps it from being a
// conversation's (no id starts with one; forgetUploads skips any that
// does).
const uploadsGone = ".deleted"

// uploadSweep runs one sweep at a time, and one more after it for every
// delete that came while it ran. pending is the conversations deleted
// since, to mark. Its own lock, not uploadsMu: a fork read-holds that one
// for as long as it copies.
type uploadSweep struct {
	mu      sync.Mutex
	running bool
	again   bool
	pending []string
}

// forgetUploads has the conversations just deleted marked and swept, in
// the background.
//
// Marked by the sweep, under uploadsMu, and not here: an upload that
// found its conversation before the delete holds the lock read while it
// writes, and a mark made beside it was either missed (no directory yet,
// so nothing to mark) or taken off again by the upload. Under the lock,
// the mark comes after the upload's file, or the upload finds the
// conversation gone.
func (d *Daemon) forgetUploads(ids []string) {
	if d.UploadsDir == "" || d.Loop == nil || d.Loop.Store == nil || d.Loop.Store.Dir() == "" {
		return
	}
	s := &d.uploadSweep
	s.mu.Lock()
	s.pending = append(s.pending, ids...)
	s.mu.Unlock()
	d.sweepUploadsLater()
}

// markUploads marks the conversations deleted since the last sweep that
// have uploads. Called with uploadsMu held.
func (d *Daemon) markUploads() {
	s := &d.uploadSweep
	s.mu.Lock()
	ids := s.pending
	s.pending = nil
	s.mu.Unlock()
	storeDir := d.Loop.Store.Dir()
	marks := filepath.Join(d.UploadsDir, uploadsGone)
	for _, id := range ids {
		if id == "" || id != filepath.Base(id) || strings.HasPrefix(id, ".") {
			continue
		}
		if st, err := os.Stat(filepath.Join(d.UploadsDir, id)); err != nil || !st.IsDir() {
			continue
		}
		if os.MkdirAll(marks, 0o700) == nil {
			_ = writeFileAtomic(filepath.Join(marks, id), []byte(storeDir))
		}
	}
}

// unmarkUploads takes the mark off conversation id: it is a conversation
// again, dropping files. Called with uploadsMu read-held.
func (d *Daemon) unmarkUploads(id string) {
	if d.UploadsDir == "" {
		return
	}
	_ = os.Remove(filepath.Join(d.UploadsDir, uploadsGone, id))
}

// sweepUploadsLater runs sweepUploads in the background, coalescing the
// requests that come while one runs into one run after it.
func (d *Daemon) sweepUploadsLater() {
	s := &d.uploadSweep
	s.mu.Lock()
	if s.running {
		s.again = true
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()
	go func() {
		for {
			d.sweepUploads()
			s.mu.Lock()
			if !s.again {
				s.running = false
				s.mu.Unlock()
				return
			}
			s.again = false
			s.mu.Unlock()
		}
	}()
}

// sweepUploads removes the uploads of every conversation this daemon's
// sessions directory marked that is not there again and that no session
// log there mentions.
func (d *Daemon) sweepUploads() {
	d.uploadsMu.Lock()
	defer d.uploadsMu.Unlock()
	d.markUploads()
	storeDir := d.Loop.Store.Dir()
	marks := filepath.Join(d.UploadsDir, uploadsGone)
	entries, err := os.ReadDir(marks)
	if err != nil {
		return
	}
	// ours reports whether id is marked by this sessions directory and
	// has no conversation in it.
	ours := func(id string) bool {
		mark, err := os.ReadFile(filepath.Join(marks, id))
		if err != nil || string(mark) != storeDir {
			return false
		}
		_, err = os.Stat(filepath.Join(storeDir, id+".meta.json"))
		return os.IsNotExist(err)
	}
	var gone []string
	for _, e := range entries {
		// Not a mark being written (writeFileAtomic's temporary file).
		if id := e.Name(); !e.IsDir() && !strings.HasPrefix(id, ".") && ours(id) {
			gone = append(gone, id)
		}
	}
	if len(gone) == 0 {
		return
	}
	mentioned, ok := mentionedInLogs(storeDir, gone)
	if !ok {
		return
	}
	for _, id := range gone {
		// Looked at again just before: a conversation of that id can
		// have been made while the logs were read.
		if mentioned[id] || !ours(id) {
			continue
		}
		if os.RemoveAll(filepath.Join(d.UploadsDir, id)) == nil {
			_ = os.Remove(filepath.Join(marks, id))
		}
	}
}

// mentionedInLogs reports which of ids a session log in storeDir
// mentions, without regard to letter case. ok is false when the
// directory or a log in it could not be read, and then nothing is known.
func mentionedInLogs(storeDir string, ids []string) (mentioned map[string]bool, ok bool) {
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		return nil, false
	}
	mentioned = map[string]bool{}
	for _, e := range entries {
		if len(mentioned) == len(ids) {
			break
		}
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		found, err := fileMentions(filepath.Join(storeDir, e.Name()), ids, mentioned)
		if err != nil {
			return nil, false
		}
		for _, id := range found {
			mentioned[id] = true
		}
	}
	return mentioned, true
}

// fileMentions reads path in pieces and returns the ids, not yet in skip,
// that it holds in any letter case.
func fileMentions(path string, ids []string, skip map[string]bool) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Deleted since it was listed: it mentions nothing.
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	longest := 0
	lower := make([][]byte, len(ids))
	for i, id := range ids {
		lower[i] = bytes.ToLower([]byte(id))
		longest = max(longest, len(id))
	}
	var found []string
	have := map[string]bool{}
	buf := make([]byte, 0, 1<<20+longest)
	chunk := make([]byte, 1<<20)
	for {
		n, rerr := f.Read(chunk)
		buf = append(buf, bytes.ToLower(chunk[:n])...)
		for i, id := range ids {
			if !skip[id] && !have[id] && bytes.Contains(buf, lower[i]) {
				have[id] = true
				found = append(found, id)
			}
		}
		if rerr == io.EOF {
			return found, nil
		}
		if rerr != nil {
			return nil, rerr
		}
		// What may be the start of an id cut off at the piece's end.
		if keep := longest - 1; len(buf) > keep {
			buf = append(buf[:0], buf[len(buf)-keep:]...)
		}
	}
}
