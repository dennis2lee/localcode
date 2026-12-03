package daemon

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"unicode/utf8"

	"localcode/internal/agent"
	"localcode/internal/config"
)

// The right-click menu's Translate. The page posts the selection, and the
// daemon answers with the translation as it arrives, one JSON object a
// line:
//
//	{"type":"start","agent","model","target"}
//	{"type":"delta","text"}      as the model writes
//	{"type":"done","text","cut"} the whole translation, once
//	{"type":"error","error"}     in place of done
//
// A line at a time rather than one answer at the end, so a long
// selection shows its translation as it is written instead of a spinner
// for as long as the model takes.

func (d *Daemon) handleTranslate(w http.ResponseWriter, r *http.Request) {
	if !d.sameSiteGuard(w, r, "Translate") {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		writeError(w, http.StatusBadRequest, agent.ErrNothingToTranslate)
		return
	}
	if utf8.RuneCountInString(req.Text) > agent.MaxTranslateRunes {
		writeError(w, http.StatusBadRequest, errors.New("the selection is too long to translate at once"))
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	flusher, _ := w.(http.Flusher)
	var mu sync.Mutex
	enc := json.NewEncoder(w)
	line := func(v map[string]any) {
		mu.Lock()
		defer mu.Unlock()
		_ = enc.Encode(v)
		if flusher != nil {
			flusher.Flush()
		}
	}
	// The start line names what Translate settled on, so it is the agent,
	// model and language that translate, whatever changes meanwhile.
	start := func(res agent.TranslateResult) {
		line(map[string]any{"type": "start", "agent": res.Agent, "model": res.Model, "target": res.Target})
	}
	res, err := d.Loop.Translate(r.Context(), req.Text, start, func(delta string) {
		line(map[string]any{"type": "delta", "text": delta})
	})
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		line(map[string]any{"type": "error", "error": err.Error()})
		return
	}
	line(map[string]any{"type": "done", "text": res.Text, "cut": res.Cut, "agent": res.Agent, "model": res.Model, "target": res.Target})
}

// translateTarget is the language translations are into right now.
func translateTarget(d *Daemon) string {
	_, target := d.Loop.Config.TranslateLive()
	return target
}

// validTranslateTarget refuses a language name that is not one: empty,
// longer than a name, or holding a line break or a control character.
func validTranslateTarget(s string) error { return config.ValidTranslateTarget(s) }

// handleSetTranslate changes the translate setting live and persists it:
// the agent whose model translates ("" for the default agent) and the
// language translations are into.
func (d *Daemon) handleSetTranslate(w http.ResponseWriter, r *http.Request) {
	if !d.sameSiteGuard(w, r, "the translate setting") {
		return
	}
	var req struct {
		Agent  string `json:"agent"`
		Target string `json:"target"`
	}
	if err := json.NewDecoder(jsonBody(w, r)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	req.Agent = strings.TrimSpace(req.Agent)
	req.Target = strings.TrimSpace(req.Target)
	if err := validTranslateTarget(req.Target); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Agent != "" && !d.Loop.IsTranslateAgent(r.Context(), req.Agent) {
		writeError(w, http.StatusBadRequest, errors.New("no agent "+req.Agent))
		return
	}
	d.Loop.Config.SetTranslateRuntime(req.Agent, req.Target)
	seq, held := d.settingsChanged()
	resp := map[string]any{
		"translate_agent":  held["translate_agent"],
		"translate_target": held["translate_target"],
		"seq":              seq, "epoch": d.settingsEpoch, "applied": true, "persisted": true,
	}
	if d.Broker.ConfigPath != "" {
		if err := config.SetTranslateInFile(d.Broker.ConfigPath, req.Agent, req.Target); err != nil {
			resp["persisted"] = false
			resp["error"] = notPersisted(err)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}
