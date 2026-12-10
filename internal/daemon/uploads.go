package daemon

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// maxUploadBytes bounds one uploaded file (drag-and-drop attachments,
// mainly) — generous enough for source files/screenshots without letting
// a client exhaust disk space.
const maxUploadBytes = 32 << 20 // 32MB

// uploadFraming is the multipart framing allowed around one file: its
// boundaries, its part headers and the form field name.
const uploadFraming = 64 << 10

// handleUploadFile saves a drag-and-dropped file to
// ~/.localcode/uploads/<session-id>/<sanitized-filename> and returns its
// absolute path, so the caller can splice a reference to it into the next
// chat message (the model then reads it with its own file tools — there's
// no separate "attachment" concept in the wire protocol).
func (d *Daemon) handleUploadFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, err := d.Loop.Store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if refuseArchived(w, sess) {
		return
	}

	// The body is bounded as well as the file: ParseMultipartForm keeps
	// what does not fit in memory in temporary files, so an unbounded body
	// was an unbounded write to the disk before any check below ran. The
	// slack is the multipart framing around one file.
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+uploadFraming)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("upload is over the %d MB limit", maxUploadBytes>>20))
			return
		}
		writeError(w, http.StatusBadRequest, fmt.Errorf("parse upload: %w", err))
		return
	}
	// The temporary files a parse keeps are removed whatever is answered.
	// Go removes them itself only when the parse fails, so an upload
	// refused after it as too large left one behind. (Found by review.)
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf(`missing "file" form field: %w`, err))
		return
	}
	defer file.Close()

	// filepath.Base strips any directory components the client sent, so a
	// crafted filename like "../../etc/passwd" can't escape the uploads
	// dir; "." and ".." themselves are rejected outright.
	name := filepath.Base(header.Filename)
	if name == "" || name == "." || name == ".." {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid filename %q", header.Filename))
		return
	}

	dir, err := d.uploadsDirFor(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// Not while a sweep of deleted conversations' uploads decides, and
	// the conversation is not one of them: a conversation made again under
	// a deleted one's id keeps what it drops (uploads_sweep.go).
	d.uploadsMu.RLock()
	defer d.uploadsMu.RUnlock()
	// Looked up again under the lock: a delete that came while the body
	// was read has marked the conversation, and a file written now would
	// be in a directory no sweep would look at again.
	if _, err := d.Loop.Store.Get(id); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	d.unmarkUploads(id)
	if uploadProbe != nil {
		uploadProbe(id)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("create uploads dir: %w", err))
		return
	}

	path := filepath.Join(dir, name)
	// Written beside and renamed into place, so a refused or failed upload
	// leaves an earlier file of the same name as it was, not removed or
	// cut short, and no half-written file is left under the name.
	dst, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("create %s: %w", path, err))
		return
	}
	defer os.Remove(dst.Name())
	defer dst.Close()
	// The mode os.Create gave it under the usual umask. CreateTemp's 0600
	// would refuse the file to a program the model hands it to that runs
	// as another user, a container's for one.
	if err := dst.Chmod(0o644); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("create %s: %w", path, err))
		return
	}
	// One byte past the limit is read so a file over it can be told apart
	// from one exactly at it. A larger file used to be cut at the limit and
	// answered 200, so the model read a truncated file as the whole of it.
	n, err := io.Copy(dst, io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("write %s: %w", path, err))
		return
	}
	if n > maxUploadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("%s is over the %d MB upload limit", name, maxUploadBytes>>20))
		return
	}
	if err := dst.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("write %s: %w", path, err))
		return
	}
	if err := os.Rename(dst.Name(), path); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("write %s: %w", path, err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}

// uploadsDirFor is the directory conversation id's dropped files go in:
// under UploadsDir, or under the home directory's .localcode/uploads for
// a daemon not given one.
func (d *Daemon) uploadsDirFor(id string) (string, error) {
	root := d.UploadsDir
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir: %w", err)
		}
		root = filepath.Join(home, ".localcode", "uploads")
	}
	return filepath.Join(root, id), nil
}

// uploadProbe is test-only: it runs where an upload has found its
// conversation and is about to write. Nil in every build that is not
// running that test.
var uploadProbe func(id string)
