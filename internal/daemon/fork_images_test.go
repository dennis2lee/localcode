package daemon

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"localcode/internal/events"
	"localcode/internal/session"
)

// A fork copies the images a tool gave back, which the log in memory holds
// as their kind alone, and its next request carries them.
func TestAForkCopiesAToolsImages(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{7}, 64)...)
	b64 := base64.StdEncoding.EncodeToString(png)
	var mu sync.Mutex
	var asked []string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		asked = append(asked, string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	dir := t.TempDir()
	store, err := session.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	d := newTestDaemonOver(t, store, model.URL)
	sees := true
	p := d.Loop.Config.Profiles["balanced"]
	p.Vision = &sees
	d.Loop.Config.Profiles["balanced"] = p
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()

	if _, err := store.CreateSession("src", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct {
		typ  events.Type
		data map[string]any
	}{
		{events.TypeUserMessage, map[string]any{"text": "what is in fig.png?"}},
		{events.TypeToolStart, map[string]any{"tool_use_id": "c1", "name": "view_image", "input": `{"path":"fig.png"}`}},
		{events.TypeToolEnd, map[string]any{"tool_use_id": "c1", "content": "fig.png", "input": `{"path":"fig.png"}`,
			"images": []events.Image{{MediaType: "image/png", Data: png}}}},
		{events.TypeMessagePartEnd, map[string]any{"text": "A bar chart."}},
		{events.TypeTurnDone, nil},
	} {
		if _, err := store.Append("src", e.typ, e.data); err != nil {
			t.Fatal(err)
		}
	}

	resp := post(t, srv, "/api/sessions/src/fork", "")
	var fork session.Session
	json.NewDecoder(resp.Body).Decode(&fork)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("fork: %d", resp.StatusCode)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, fork.ID+".jsonl")); !bytes.Contains(b, []byte(b64)) {
		t.Error("the fork's log does not have the image")
	}
	if err := d.Loop.SendMessage(context.Background(), fork.ID, "general-purpose", "and?"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) == 0 || !strings.Contains(asked[len(asked)-1], b64) {
		t.Error("the fork's next request does not carry the image")
	}
}

// A fork reads the log file for the images outside the turn tracker's
// lock, which every turn on the daemon waits on: read under it, a 67 MB
// log held every turn for 190 ms. What runs under the lock is the copy of
// the log in memory.
func TestAForkReadsTheFileOutsideTheTrackersLock(t *testing.T) {
	src, err := os.ReadFile("sessions.go")
	if err != nil {
		t.Fatal(err)
	}
	code := strings.ReplaceAll(string(src), "\r\n", "\n")
	code = code[strings.Index(code, "func (d *Daemon) handleForkSession("):]
	code = code[:strings.Index(code, "\n}\n")]
	i := strings.Index(code, "d.turns.whileSessionIdle(id, func() error {")
	if i < 0 {
		t.Fatal("the fork no longer reads the log with turns held off")
	}
	held := code[i : i+strings.Index(code[i:], "\n\t})")]
	if strings.Contains(held, "EventsWhole") || strings.Contains(held, "WithImages") || !strings.Contains(held, "Store.Events(id, 0)") {
		t.Errorf("under the tracker's lock the fork reads:\n%s", held)
	}
	if !strings.Contains(code[i+len(held):], "Store.WithImages(id, evs)") {
		t.Error("the fork does not put the images back after the lock")
	}
}
