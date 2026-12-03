package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localcode/internal/provider"
)

// Translate's routes. The model is a fake that writes the translation in
// two pieces.

type twoPieceTranslator struct{ req provider.ChatRequest }

func (p *twoPieceTranslator) Chat(_ context.Context, req provider.ChatRequest) (<-chan provider.StreamEvent, error) {
	p.req = req
	ch := make(chan provider.StreamEvent, 3)
	ch <- provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "안녕"}
	ch <- provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: "하세요"}
	close(ch)
	return ch, nil
}

func translateDaemon(t *testing.T) (*Daemon, *httptest.Server, *twoPieceTranslator) {
	t.Helper()
	d := newTestDaemon(t, "http://127.0.0.1:1")
	p := &twoPieceTranslator{}
	d.Loop.Providers = map[string]provider.Provider{"local": p}
	srv := httptest.NewServer(d.Handler())
	t.Cleanup(srv.Close)
	return d, srv, p
}

func TestTranslateAnswersALineAtATime(t *testing.T) {
	d, srv, p := translateDaemon(t)
	d.Loop.Config.SetTranslateRuntime("plan", "Korean")
	resp := sshRequest(t, "POST", srv.URL+"/api/translate", map[string]any{"text": "Hello"}, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/x-ndjson") {
		t.Fatalf("%d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	var got []map[string]any
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		var v map[string]any
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			t.Fatalf("not a line of JSON: %q", sc.Text())
		}
		got = append(got, v)
	}
	if len(got) != 4 {
		t.Fatalf("%d lines: %v", len(got), got)
	}
	if got[0]["type"] != "start" || got[0]["agent"] != "plan" || got[0]["model"] != "test-model" || got[0]["target"] != "Korean" {
		t.Errorf("start %v", got[0])
	}
	if got[1]["type"] != "delta" || got[1]["text"] != "안녕" || got[2]["text"] != "하세요" {
		t.Errorf("deltas %v %v", got[1], got[2])
	}
	if got[3]["type"] != "done" || got[3]["text"] != "안녕하세요" || got[3]["cut"] != false {
		t.Errorf("done %v", got[3])
	}
	if !strings.Contains(p.req.System, "into Korean") {
		t.Errorf("the model was not told the language: %q", p.req.System)
	}
}

func TestTranslateRefusesNothingAndAnotherSite(t *testing.T) {
	_, srv, p := translateDaemon(t)
	if resp := sshRequest(t, "POST", srv.URL+"/api/translate", map[string]any{"text": "  "}, nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("nothing selected: %d", resp.StatusCode)
	}
	req, _ := http.NewRequest("POST", srv.URL+"/api/translate", strings.NewReader("text=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("a form from another site: %v %v", resp, err)
	}
	if p.req.Model != "" {
		t.Error("a refused request reached the model")
	}
}

func TestTheTranslateSettingIsCheckedAppliedAndSaved(t *testing.T) {
	d, srv, _ := translateDaemon(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"default_profile":"balanced"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d.Broker.ConfigPath = cfgPath
	resp := sshRequest(t, "POST", srv.URL+"/api/settings/translate", map[string]any{"agent": "build", "target": "Korean"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d", resp.StatusCode)
	}
	var ans map[string]any
	json.NewDecoder(resp.Body).Decode(&ans)
	if ans["translate_agent"] != "build" || ans["translate_target"] != "Korean" || ans["persisted"] != true {
		t.Errorf("%v", ans)
	}
	if agent, target := d.Loop.Config.TranslateLive(); agent != "build" || target != "Korean" {
		t.Errorf("live %q %q", agent, target)
	}
	raw, _ := os.ReadFile(cfgPath)
	var file map[string]any
	json.Unmarshal(raw, &file)
	if tr, _ := file["translate"].(map[string]any); tr["agent"] != "build" || tr["target"] != "Korean" || file["default_profile"] != "balanced" {
		t.Errorf("config.json %s", raw)
	}
	resp = sshRequest(t, "GET", srv.URL+"/api/settings", nil, nil)
	var s map[string]any
	json.NewDecoder(resp.Body).Decode(&s)
	if s["translate_agent"] != "build" || s["translate_target"] != "Korean" {
		t.Errorf("settings say %v %v", s["translate_agent"], s["translate_target"])
	}
	for _, body := range []map[string]any{
		{"agent": "build", "target": ""},
		{"agent": "build", "target": "Korean\nEnglish"},
		{"agent": "build", "target": strings.Repeat("x", 41)},
		{"agent": "no-such-agent", "target": "Korean"},
	} {
		if resp := sshRequest(t, "POST", srv.URL+"/api/settings/translate", body, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%v: %d", body, resp.StatusCode)
		}
	}
	if agent, target := d.Loop.Config.TranslateLive(); agent != "build" || target != "Korean" {
		t.Errorf("a refused change moved it: %q %q", agent, target)
	}
	// The default agent needs no declaration.
	if resp := sshRequest(t, "POST", srv.URL+"/api/settings/translate", map[string]any{"agent": "", "target": "Japanese"}, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("the default agent: %d", resp.StatusCode)
	}
}
