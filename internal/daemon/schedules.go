package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"localcode/internal/agent"
	"localcode/internal/when"
	"strings"
)

// Work booked for later, over HTTP.
//
// The list is read once when a conversation is opened; after that a
// client follows the schedule.* events on that conversation's own stream,
// the same way the background-task rows work. There is no separate
// broadcast, because a schedule belongs to a conversation and not to the
// daemon.

func (d *Daemon) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := d.Loop.Store.Get(id); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	list := []agent.Scheduled{}
	if d.Loop.Schedules != nil {
		list = append(list, d.Loop.Schedules.List(id)...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedules": list})
}

// handleSeenSchedule records that somebody opened the result. It is the
// third state of the row's light: blinking while it waits, solid once
// there is something to read, grey once it has been read.
func (d *Daemon) handleSeenSchedule(w http.ResponseWriter, r *http.Request) {
	if d.Loop.Schedules == nil {
		writeError(w, http.StatusNotFound, errNoScheduler)
		return
	}
	d.Loop.Schedules.MarkSeen(r.PathValue("id"), r.PathValue("sid"))
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteSchedule removes a booked task, and the session its run
// left behind if there is one.
//
// Both, because the row and the transcript are the same thing to the
// person clicking Delete: leaving the run session behind would leave a
// conversation nothing lists and nothing can reach, which is how the
// background tasks accumulated orphans before their own delete went
// through the ordinary session delete.
func (d *Daemon) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	if d.Loop.Schedules == nil {
		writeError(w, http.StatusNotFound, errNoScheduler)
		return
	}
	id, sid := r.PathValue("id"), r.PathValue("sid")
	entry, found := d.Loop.Schedules.Get(id, sid)
	// A turn somebody started in a kept run's conversation is writing to
	// it: refused, all or nothing, before anything is removed, as a task
	// delete refuses (deleteTasks). Exclusive, so a message arriving for a
	// run being deleted is refused rather than queued.
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	var held []string
	defer func() {
		for _, run := range held {
			d.turns.end(run)
		}
	}()
	if found {
		// The runs and the tasks under them, each once: a conversation's
		// delete stops a task's work, not a turn somebody started in it.
		var claim []string
		for _, run := range scheduleRuns(entry) {
			claim = append(claim, run)
			claim = append(claim, d.Loop.Store.Descendants(run)...)
		}
		for _, id := range uniqueStrings(claim) {
			if !d.turns.beginExclusive(id, cancel) {
				writeError(w, http.StatusConflict, fmt.Errorf("%s, a run of this scheduled task or a task it started, has a turn in progress", id))
				return
			}
			held = append(held, id)
		}
	}
	if !d.Loop.Schedules.Cancel(id, sid) {
		writeError(w, http.StatusNotFound, errNoSuchSchedule)
		return
	}
	if found {
		// Every run transcript the booking kept, not only the latest: a
		// repeat keeps several (Keep), and the older ones were left behind
		// where nothing listed them. With the tasks a run started, as the
		// retention cap prunes them, stopped first as a conversation's
		// delete stops them (handleDeleteSession).
		//
		// Best effort: a run session that is already gone is not an error
		// worth failing the delete over, and the row is removed either way.
		runs := scheduleRuns(entry)
		ids, release := d.Loop.StopSessionTrees(runs)
		for _, run := range runs {
			_ = d.Loop.Store.DeleteTree(run)
		}
		var gone []string
		for _, id := range ids {
			if _, err := d.Loop.Store.Get(id); err != nil {
				gone = append(gone, id)
			}
		}
		d.forgetDeleted(gone)
		release()
	}
	w.WriteHeader(http.StatusNoContent)
}

// scheduleRuns is every run session a booking kept: its history and its
// latest run, each once. The history can name a run twice: a run that
// failed before its session was made is recorded with the run before it.
func scheduleRuns(e agent.Scheduled) []string {
	runs := append([]string(nil), e.History...)
	if e.RunSession != "" {
		runs = append(runs, e.RunSession)
	}
	return uniqueStrings(runs)
}

// uniqueStrings is ss in order with each one once, and no empty one.
func uniqueStrings(ss []string) []string {
	var out []string
	for _, s := range ss {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

var (
	errNoScheduler    = errors.New("this daemon has no scheduler")
	errNoSuchSchedule = errors.New("no such scheduled task")
)

// handleBookSchedule is the window's Schedule button: the moment and the
// request arrive as two fields.
//
// Two fields rather than one string is the whole difference from
// "/schedule". At a prompt the split between the two has to be guessed —
// where does "내일 아침에" end and the request begin — and here there is
// nothing to guess. The time is still parsed by the same parser, so the
// two ways of booking cannot disagree about what "내일 아침" means.
func (d *Daemon) handleBookSchedule(w http.ResponseWriter, r *http.Request) {
	if d.Loop.Schedules == nil {
		writeError(w, http.StatusNotFound, errNoScheduler)
		return
	}
	id := r.PathValue("id")
	sess, err := d.Loop.Store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if refuseArchived(w, sess) {
		return
	}
	var req struct {
		When   string `json:"when"`
		Prompt string `json:"prompt"`
		// The limits on a repeating booking. Ignored when `when` names no
		// repeat; the endpoint says so rather than booking a single run
		// somebody thinks will happen ten times.
		Times int    `json:"times"`
		Until string `json:"until"`
		// Keep is a pointer because 0 is a real answer — keep no
		// transcripts at all — and has to be told apart from the field
		// being absent, which means the default.
		Keep *int `json:"keep"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	now := time.Now()
	at, rule, err := when.ParseTime(req.When, now)
	if err != nil {
		// 400 with the parser's own sentence: it names which kind of no
		// this is, which is the half a status code cannot carry.
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Prompt) == "" {
		writeError(w, http.StatusBadRequest, errors.New("say what to do at that time"))
		return
	}
	opts, err := agent.BuildRepeatOptions(rule, at, now, req.Times, req.Until, req.Keep)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	agentName := sess.Agent
	if agentName == "" {
		agentName = "general-purpose"
	}
	entry, err := d.Loop.Schedules.Add(id, agentName, strings.TrimSpace(req.Prompt), at, opts)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"schedule":  entry,
		"human":     when.Format(at, now),
		"repeat":    agent.DescribeRepeat(opts),
		"workspace": d.Loop.SessionDir(id),
	})
}

// handlePreviewSchedule answers "what would that time mean", without
// booking anything.
//
// It exists so the window can show the answer while somebody is still
// typing it. That echo is the whole reason the parser is allowed to guess
// at all: a misread moment is caught before the work is booked rather
// than by the work not happening. Answered by the daemon rather than by a
// second parser in the page, because two parsers that disagree about
// "내일 아침" is the bug this is meant to prevent.
func (d *Daemon) handlePreviewSchedule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		When string `json:"when"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	now := time.Now()
	at, rule, err := when.ParseTime(req.When, now)
	if err != nil {
		// 200 with the reason: this is a preview of something being
		// typed, and a red status code for a half-typed word is noise.
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "detail": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"at":    at,
		"human": when.Format(at, now),
		// So the dialog can show the repeat fields only when the time
		// somebody is typing actually asks for one.
		"repeat": rule.String(),
	})
}

// handleRenameSchedule sets a booked task's name, the panel's own label
// for it. Cosmetic, like a session's title: nothing resolves by it.
func (d *Daemon) handleRenameSchedule(w http.ResponseWriter, r *http.Request) {
	if d.Loop.Schedules == nil {
		writeError(w, http.StatusNotFound, errNoScheduler)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	entry, ok := d.Loop.Schedules.Rename(r.PathValue("id"), r.PathValue("sid"), req.Name)
	if !ok {
		writeError(w, http.StatusNotFound, errNoSuchSchedule)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}
