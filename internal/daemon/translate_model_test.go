package daemon

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"localcode/internal/config"
	"localcode/internal/provider"
)

// POST /api/translate's "start" line names the model that translates, as
// "done" does: for a built-in specialist agent, whose profile is its own
// and not the default one (see the comment on profileFor), too.
func TestTheTranslateStartNamesTheModelThatTranslates(t *testing.T) {
	d := newTestDaemon(t, "http://127.0.0.1:1")
	d.Loop.Providers = map[string]provider.Provider{"local": &twoPieceTranslator{}}
	d.Loop.Config.Profiles["smart-deep"] = config.Profile{Provider: "local", Model: "deep-model"}
	d.Loop.Config.SetOrchestrateRuntime(true)
	if !d.Loop.IsTranslateAgent(t.Context(), "oracle") {
		t.Fatal("oracle is not a translate agent; the test is not testing anything")
	}
	d.Loop.Config.SetTranslateRuntime("oracle", "Korean")

	body, _ := json.Marshal(map[string]any{"text": "Hello"})
	req := httptest.NewRequest("POST", "/api/translate", bytes.NewReader(body))
	req.Host = "127.0.0.1"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	d.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	var got []map[string]any
	sc := bufio.NewScanner(rec.Body)
	for sc.Scan() {
		var v map[string]any
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			t.Fatalf("not a line of JSON: %q", sc.Text())
		}
		got = append(got, v)
	}
	var start, done map[string]any
	for _, v := range got {
		switch v["type"] {
		case "start":
			start = v
		case "done":
			done = v
		}
	}
	if start == nil || done == nil {
		t.Fatalf("no start/done in %v", got)
	}
	if done["model"] != "deep-model" {
		t.Fatalf("the specialist's model did not translate: done=%v", done)
	}
	if start["model"] != done["model"] {
		t.Errorf("start names model %q but done names %q", start["model"], done["model"])
	}
}
