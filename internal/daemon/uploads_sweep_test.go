package daemon

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"localcode/internal/events"
)

// Conversation ids shaped as the daemon makes them: an id is what a log
// is searched for, so a one-letter id would be found in every log.
const (
	upA = "s-1790000000000000001"
	upB = "s-1790000000000000002"
)

// uploadsWorld is a daemon whose sessions are on disk and whose uploads
// are under a directory of the test's, with conversations to drop files
// in.
type uploadsWorld struct {
	d   *Daemon
	srv *httptest.Server
	dir string
}

func newUploadsWorld(t *testing.T, ids ...string) *uploadsWorld {
	t.Helper()
	d, store, _ := handoffDaemon(t)
	d.UploadsDir = filepath.Join(t.TempDir(), "uploads")
	srv := httptest.NewServer(d.Handler())
	t.Cleanup(srv.Close)
	// Before the sessions directory is removed: on Windows a log a sweep
	// still reads cannot be.
	t.Cleanup(func() { sweepIdle(t, d) })
	for _, id := range ids {
		if _, err := store.CreateSession(id, "", "general-purpose", true); err != nil {
			t.Fatal(err)
		}
	}
	return &uploadsWorld{d: d, srv: srv, dir: d.UploadsDir}
}

// upload sends a file to conversation id and returns the status.
func (w *uploadsWorld) upload(t *testing.T, id, name string) int {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", name)
	part.Write([]byte("contents of " + name))
	mw.Close()
	resp, err := http.Post(w.srv.URL+"/api/sessions/"+id+"/uploads", mw.FormDataContentType(), &body)
	if err != nil {
		t.Error(err)
		return 0
	}
	resp.Body.Close()
	return resp.StatusCode
}

// drop uploads a file to conversation id and returns its path.
func (w *uploadsWorld) drop(t *testing.T, id, name string) string {
	t.Helper()
	if code := w.upload(t, id, name); code != http.StatusOK {
		t.Fatalf("upload to %s: %d", id, code)
	}
	path := filepath.Join(w.dir, id, name)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// mention writes a message naming path into conversation id's log, as the
// prompt box writes "[attached file: <path>]".
func (w *uploadsWorld) mention(t *testing.T, id, path string) {
	t.Helper()
	if _, err := w.d.Loop.Store.Append(id, events.TypeUserMessage, map[string]any{"text": "[attached file: " + path + "]"}); err != nil {
		t.Fatal(err)
	}
}

func (w *uploadsWorld) delete(t *testing.T, id string) {
	t.Helper()
	if code, body := deleteRequest(t, w.srv.URL+"/api/sessions/"+id); code != http.StatusNoContent {
		t.Fatalf("delete %s: %d %s", id, code, body)
	}
	// The sweep the delete started runs in the background; this one runs
	// after it, under the same lock, and decides the same.
	sweepIdle(t, w.d)
	w.d.sweepUploads()
}

func (w *uploadsWorld) kept(id string) bool {
	_, err := os.Stat(filepath.Join(w.dir, id))
	return err == nil
}

// sweepIdle waits for the sweeps deletes started to end.
func sweepIdle(t *testing.T, d *Daemon) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; {
		d.uploadSweep.mu.Lock()
		running := d.uploadSweep.running
		d.uploadSweep.mu.Unlock()
		if !running {
			return
		}
		if time.Now().After(end) {
			t.Fatal("a sweep of uploads did not end within 10s")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A deleted conversation's dropped files go with it. They were never
// removed, not even with the conversation.
func TestADeletedConversationsUploadsGoWithIt(t *testing.T) {
	w := newUploadsWorld(t, upA, upB)
	w.mention(t, upA, w.drop(t, upA, "notes.txt"))
	w.drop(t, upB, "other.txt")
	w.delete(t, upA)
	if w.kept(upA) {
		t.Error("the deleted conversation's uploads are still there")
	}
	if !w.kept(upB) {
		t.Error("another conversation's uploads went too")
	}
	if _, err := os.Stat(filepath.Join(w.dir, uploadsGone, upA)); !os.IsNotExist(err) {
		t.Errorf("the mark stayed: %v", err)
	}
}

// A fork names its source's files, and a fork of the fork names them too:
// they stay while a conversation naming them does, and go with the last
// one. So does a path pasted into an unrelated conversation, and one in
// an archived conversation's log.
func TestUploadsAConversationStillNamesAreKept(t *testing.T) {
	w := newUploadsWorld(t, upA, upB)
	path := w.drop(t, upA, "notes.txt")
	w.mention(t, upA, path)
	w.mention(t, upB, path)
	fork := func(id string) string {
		resp := post(t, w.srv, "/api/sessions/"+id+"/fork", "")
		var out struct {
			ID string `json:"id"`
		}
		json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if out.ID == "" {
			t.Fatalf("fork of %s: %d", id, resp.StatusCode)
		}
		return out.ID
	}
	f1 := fork(upA)
	f2 := fork(f1)

	w.delete(t, upA)
	if !w.kept(upA) {
		t.Fatal("files a fork names went with their source")
	}
	w.delete(t, upB)
	w.delete(t, f1)
	if !w.kept(upA) {
		t.Fatal("files a fork of a fork names went")
	}
	if resp := post(t, w.srv, "/api/sessions/"+f2+"/archive", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("archive: %d", resp.StatusCode)
	}
	w.d.sweepUploads()
	if !w.kept(upA) {
		t.Fatal("files an archived conversation names went")
	}
	w.delete(t, f2)
	if w.kept(upA) {
		t.Error("the files stayed after the last conversation naming them went")
	}
}

// A path is found in whatever form a log holds it: inside a tool's input,
// which is JSON inside the event's JSON, so a Windows path's backslashes
// are escaped twice; with forward slashes; in another letter case, as
// Windows takes it.
func TestUploadsAreKeptForAPathInAnyForm(t *testing.T) {
	for name, form := range map[string]func(string) string{
		"in a tool's input": func(p string) string {
			in, _ := json.Marshal(map[string]string{"path": strings.ReplaceAll(p, "/", `\`)})
			return string(in)
		},
		"with forward slashes": filepath.ToSlash,
		"in capitals":          strings.ToUpper,
	} {
		t.Run(name, func(t *testing.T) {
			w := newUploadsWorld(t, upA, upB)
			path := w.drop(t, upA, "notes.txt")
			if _, err := w.d.Loop.Store.Append(upB, events.TypeToolStart, map[string]any{"name": "read_file", "input": form(path)}); err != nil {
				t.Fatal(err)
			}
			w.delete(t, upA)
			if !w.kept(upA) {
				t.Errorf("a path %s did not keep the files", name)
			}
		})
	}
}

// Delete-all takes every conversation's files.
func TestDeletingEveryConversationTakesTheirUploads(t *testing.T) {
	w := newUploadsWorld(t, upA, upB)
	w.mention(t, upB, w.drop(t, upA, "notes.txt"))
	w.drop(t, upB, "other.txt")
	req, _ := http.NewRequest(http.MethodDelete, w.srv.URL+"/api/sessions", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete all: %d", resp.StatusCode)
	}
	sweepIdle(t, w.d)
	w.d.sweepUploads()
	if w.kept(upA) || w.kept(upB) {
		t.Error("uploads stayed after every conversation was deleted")
	}
}

// What is not known to be this daemon's deleted conversation's is left: a
// directory with no mark (from before marks, or a conversation that
// exists), one a daemon with another sessions directory marked, and every
// marked one while a log or the sessions directory cannot be read.
func TestUploadsNotKnownToBeUnusedAreLeft(t *testing.T) {
	w := newUploadsWorld(t, upA, upB)
	w.drop(t, upA, "notes.txt")
	w.drop(t, upB, "notes.txt")
	unmarked := filepath.Join(w.dir, "s-1700000000000000000")
	elsewhere := filepath.Join(w.dir, "s-1700000000000000001")
	for _, dir := range []string{unmarked, elsewhere, filepath.Join(w.dir, uploadsGone)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(w.dir, uploadsGone, filepath.Base(elsewhere)), []byte(filepath.Join(t.TempDir(), "sessions")), 0o600)

	if runtime.GOOS != "windows" {
		storeDir := w.d.Loop.Store.Dir()
		log := filepath.Join(storeDir, upB+".jsonl")
		if err := os.Chmod(log, 0); err != nil {
			t.Fatal(err)
		}
		w.delete(t, upA)
		os.Chmod(log, 0o600)
		if !w.kept(upA) {
			t.Error("uploads went while a log could not be read")
		}
		if err := os.Chmod(storeDir, 0o300); err != nil {
			t.Fatal(err)
		}
		w.d.sweepUploads()
		os.Chmod(storeDir, 0o700)
		if !w.kept(upA) {
			t.Error("uploads went while the sessions directory could not be read")
		}
		w.d.sweepUploads()
	} else {
		w.delete(t, upA)
	}
	for _, dir := range []string{unmarked, elsewhere} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s went: %v", dir, err)
		}
	}
	if w.kept(upA) {
		t.Error("the deleted conversation's uploads stayed")
	}
}

// A dropped file is never taken for the mark a delete leaves: the marks
// are kept apart from the conversations' directories. A file named as a
// mark once was had its contents written over by a delete.
func TestADroppedFileIsNeverAMark(t *testing.T) {
	w := newUploadsWorld(t, upA, upB)
	path := w.drop(t, upA, ".conversation-deleted")
	w.mention(t, upB, path)
	w.delete(t, upA)
	if data, err := os.ReadFile(path); err != nil || string(data) != "contents of .conversation-deleted" {
		t.Errorf("the dropped file is %q (%v)", data, err)
	}
}

// A sweep waits for a fork in flight. The fork has read its source and
// not yet written its own log when the source is deleted: a sweep then
// found the source's log gone and the fork's not yet naming the files,
// and removed the files the fork was about to name.
func TestASweepWaitsForAForkToBeWritten(t *testing.T) {
	w := newUploadsWorld(t, upA)
	w.mention(t, upA, w.drop(t, upA, "notes.txt"))
	forkSnapshotBarrier = func() {
		forkSnapshotBarrier = nil
		if code, body := deleteRequest(t, w.srv.URL+"/api/sessions/"+upA); code != http.StatusNoContent {
			t.Errorf("delete the source: %d %s", code, body)
		}
		// Long enough for a sweep the delete started to have removed them.
		for end := time.Now().Add(time.Second); time.Now().Before(end) && w.kept(upA); {
			time.Sleep(10 * time.Millisecond)
		}
	}
	t.Cleanup(func() { forkSnapshotBarrier = nil })
	resp := post(t, w.srv, "/api/sessions/"+upA+"/fork", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		t.Fatalf("fork: %d", resp.StatusCode)
	}
	sweepIdle(t, w.d)
	w.d.sweepUploads()
	if !w.kept(upA) {
		t.Error("the files the fork names went while it was being written")
	}
}

// A conversation made again under a deleted one's id has the directory as
// its own: before a sweep looks, and while one decides. A file it drops
// waits for a sweep deciding and takes the mark off.
func TestAConversationMadeAgainKeepsTheDirectory(t *testing.T) {
	w := newUploadsWorld(t, upA, upB)
	w.mention(t, upB, w.drop(t, upA, "notes.txt"))
	w.delete(t, upA)
	if _, err := w.d.Loop.Store.CreateSession(upA, "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	w.delete(t, upB)
	if !w.kept(upA) {
		t.Fatal("a conversation's uploads went while it exists")
	}

	w2 := newUploadsWorld(t, upA, upB)
	w2.mention(t, upB, w2.drop(t, upA, "old.txt"))
	w2.delete(t, upA)
	w2.d.uploadsMu.Lock()
	if _, err := w2.d.Loop.Store.CreateSession(upA, "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	dropped := make(chan int, 1)
	go func() { dropped <- w2.upload(t, upA, "new.txt") }()
	select {
	case <-dropped:
		t.Fatal("a file was dropped while a sweep decided")
	case <-time.After(100 * time.Millisecond):
	}
	w2.d.uploadsMu.Unlock()
	if code := <-dropped; code != http.StatusOK {
		t.Fatalf("upload: %d", code)
	}
	if _, err := os.Stat(filepath.Join(w2.dir, uploadsGone, upA)); !os.IsNotExist(err) {
		t.Errorf("the mark is still on a conversation that dropped a file: %v", err)
	}
	w2.delete(t, upB)
	if _, err := os.Stat(filepath.Join(w2.dir, upA, "new.txt")); err != nil {
		t.Errorf("the file the conversation made again dropped went: %v", err)
	}
}

// Across the edge of a piece read from a log.
func TestAnIDAcrossAPiecesEdgeIsFound(t *testing.T) {
	dir := t.TempDir()
	pad := strings.Repeat("x", 1<<20-10)
	os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(pad+`{"text":"`+upA+`"}`), 0o600)
	mentioned, ok := mentionedInLogs(dir, []string{upA})
	if !ok || !mentioned[upA] {
		t.Errorf("an id across a piece's edge was not found: %v %v", mentioned, ok)
	}
}

// An upload whose conversation is deleted while its body is still being
// read is refused. It wrote the file into a directory the delete had just
// marked and took the mark off, so no sweep looked at it again.
func TestAnUploadTheConversationIsDeletedDuringIsRefused(t *testing.T) {
	w := newUploadsWorld(t, upA)
	w.drop(t, upA, "notes.txt")
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	done := make(chan int, 1)
	go func() {
		resp, err := http.Post(w.srv.URL+"/api/sessions/"+upA+"/uploads", mw.FormDataContentType(), pr)
		if err != nil {
			done <- 0
			return
		}
		resp.Body.Close()
		done <- resp.StatusCode
	}()
	part, _ := mw.CreateFormFile("file", "late.txt")
	part.Write([]byte("late"))
	// The handler has the conversation by now and is reading the body.
	time.Sleep(100 * time.Millisecond)
	w.delete(t, upA)
	mw.Close()
	pw.Close()
	if code := <-done; code != http.StatusNotFound {
		t.Errorf("an upload to a conversation deleted meanwhile answered %d", code)
	}
	sweepIdle(t, w.d)
	if _, err := os.Stat(filepath.Join(w.dir, upA, "late.txt")); !os.IsNotExist(err) {
		t.Errorf("the late file is there: %v", err)
	}
}

// An upload whose conversation is deleted after the upload found it, and
// before it wrote, leaves nothing behind: the mark comes after the file.
// A mark made beside the upload was missed when the upload made the
// directory after it, or taken off by the upload, and the file stayed for
// good (seen in about one try in a hundred, without a hook).
func TestAnUploadAndADeleteAtOnceLeaveNothing(t *testing.T) {
	w := newUploadsWorld(t, upA)
	uploadProbe = func(id string) {
		uploadProbe = nil
		if code, body := deleteRequest(t, w.srv.URL+"/api/sessions/"+id); code != http.StatusNoContent {
			t.Errorf("delete %s: %d %s", id, code, body)
		}
	}
	t.Cleanup(func() { uploadProbe = nil })
	if code := w.upload(t, upA, "race.txt"); code != http.StatusOK {
		t.Fatalf("upload: %d", code)
	}
	sweepIdle(t, w.d)
	w.d.sweepUploads()
	if w.kept(upA) {
		t.Error("the uploads of a conversation deleted while one was written stayed")
	}
}
