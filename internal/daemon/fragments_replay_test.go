package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"localcode/internal/events"
)

// replayed opens sessionID's event stream with query and returns the
// first n logged events it is sent, each as "seq type text".
func replayed(t *testing.T, srvURL, sessionID, query string, n int) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srvURL+"/api/sessions/"+sessionID+"/events"+query, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	defer resp.Body.Close()
	var out []string
	scanner := bufio.NewScanner(resp.Body)
	for len(out) < n && scanner.Scan() {
		line, ok := strings.CutPrefix(scanner.Text(), "data: ")
		if !ok {
			continue
		}
		var ev struct {
			Seq  uint64 `json:"seq"`
			Type string `json:"type"`
			Data struct {
				Text string `json:"text"`
			} `json:"data"`
		}
		if json.Unmarshal([]byte(line), &ev) == nil && ev.Seq > 0 {
			out = append(out, strings.TrimSpace(fmt.Sprintf("%d %s %s", ev.Seq, ev.Type, ev.Data.Text)))
		}
	}
	return out
}

// A finished reply's fragments are not held in memory, and a stream is
// sent what it was sent when they were. From the start: the reply that
// asked for a tool as one fragment where it began, and every other reply
// as its end. From inside a finished reply that asked for a tool: the
// fragments the stream has not had, joined, then the calls and the end,
// so that the reply is drawn above its calls. From inside any other
// finished reply: its end.
func TestAStreamIsSentAFinishedReplyWithoutItsFragmentsHeld(t *testing.T) {
	d := newTestDaemon(t, "http://127.0.0.1:1")
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()
	store := d.Loop.Store
	if _, err := store.CreateSession("s1", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	for _, step := range [][2]string{
		{"message.user", "look"},
		{"message.part.delta", "Let "}, {"message.part.delta", "me "}, {"message.part.delta", "look."},
		{"tool.start", ""}, {"message.part.end", "Let me look."}, {"tool.end", ""},
		{"message.part.delta", "Found "}, {"message.part.delta", "it."}, {"message.part.end", "Found it."},
		{"turn.done", ""},
		{"message.user", "more"}, {"message.part.delta", "Still "}, {"message.part.delta", "writing"},
	} {
		data := map[string]any{}
		if step[1] != "" {
			data["text"] = step[1]
		}
		if _, err := store.Append("s1", events.Type(step[0]), data); err != nil {
			t.Fatal(err)
		}
	}
	held, err := store.Events("s1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(held); n != 10 {
		t.Errorf("%d events are held, want 10 of the 14 written", n)
	}

	want := []string{
		"1 message.user look", "2 message.part.delta Let me look.", "5 tool.start", "6 message.part.end Let me look.",
		"7 tool.end", "10 message.part.end Found it.", "11 turn.done",
		"12 message.user more", "13 message.part.delta Still", "14 message.part.delta writing",
	}
	if got := replayed(t, srv.URL, "s1", "?since=0", len(want)); !slices.Equal(got, want) {
		t.Errorf("from the start:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	// From inside the reply that asked for a tool, and from inside the
	// one that did not.
	inside := []string{"4 message.part.delta look.", "5 tool.start", "6 message.part.end Let me look.", "7 tool.end"}
	if got := replayed(t, srv.URL, "s1", "?since=3", len(inside)); !slices.Equal(got, inside) {
		t.Errorf("from inside a reply with a call: %q, want %q", got, inside)
	}
	if got := replayed(t, srv.URL, "s1", "?since=8", 2); !slices.Equal(got, want[5:7]) {
		t.Errorf("from inside a reply: %q, want %q", got, want[5:7])
	}
	// From inside the reply still arriving: its fragments are the only
	// text there is.
	if got := replayed(t, srv.URL, "s1", "?since=13", 1); !slices.Equal(got, want[9:]) {
		t.Errorf("from inside the reply still arriving: %q, want %q", got, want[9:])
	}
}

// A task's output has a reply that asked for a tool once, its text ahead
// of what the call says.
func TestATaskOutputShowsAReplyWithACallOnce(t *testing.T) {
	d := newTestDaemon(t, "http://127.0.0.1:1")
	store := d.Loop.Store
	if _, err := store.CreateSession("conv", "", "general-purpose", true); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateSessionIn("rev1", "conv", "plan", "", false); err != nil {
		t.Fatal(err)
	}
	store.Append("rev1", events.TypeUserMessage, map[string]any{"text": "review round 1"})
	store.Append("rev1", events.TypeMessagePartDelta, map[string]any{"text": "I read "})
	store.Append("rev1", events.TypeMessagePartDelta, map[string]any{"text": "the plan."})
	store.Append("rev1", events.TypeToolStart, map[string]any{
		"name": "Verdict", "input": `{"approved":false,"findings":"found a race in round 1"}`,
	})
	store.Append("rev1", events.TypeMessagePartEnd, map[string]any{"text": "I read the plan."})
	store.Append("rev1", events.TypeMessagePartDelta, map[string]any{"text": "A second "})
	store.Append("rev1", events.TypeMessagePartDelta, map[string]any{"text": "reply."})
	store.Append("rev1", events.TypeMessagePartEnd, map[string]any{"text": "A second reply."})

	rec := httptest.NewRecorder()
	d.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tasks/rev1/output", nil))
	var body struct {
		Output string `json:"output"`
	}
	json.Unmarshal(rec.Body.Bytes(), &body)
	if want := "I read the plan.\n[verdict: not approved]\nfound a race in round 1\n\nA second reply."; body.Output != want {
		t.Errorf("output = %q, want %q", body.Output, want)
	}
}
