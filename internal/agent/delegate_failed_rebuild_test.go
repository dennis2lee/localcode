package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"localcode/internal/events"
	"localcode/internal/provider"
)

// shapeOf is a history as its roles and texts, which is what the two
// ways of getting one are compared by.
func shapeOf(h []provider.Message) []string {
	var out []string
	for _, m := range h {
		var text []string
		for _, b := range m.Content {
			text = append(text, b.Text)
		}
		out = append(out, string(m.Role)+": "+strings.Join(text, " | "))
	}
	return out
}

// A turn handed to a sub-agent that failed is in the history as the
// prompt and the failure, said as the reply. The log had the prompt and
// an error, and a history rebuilt from it (a restart, a retrieve, a
// rewind) had the prompt with no reply: the next message then followed it
// as a second message from the person, and the model was sent the two as
// one.
func TestAFailedDelegationIsRebuiltAsItWasLive(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(req.Body).Decode(&body)
		if body.Model == "small-model" {
			http.Error(w, `{"error":{"message":"no such model"}}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", "hello to you")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer model.Close()

	loop, store := newDelegateLoop(t, model.URL, "find *")
	runTurn(t, loop, store, "s1", "find the config loader")
	if err := loop.SendMessage(context.Background(), "s1", "general-purpose", "hello"); err != nil {
		t.Fatal(err)
	}
	live := shapeOf(loop.history("s1"))
	if len(live) != 4 || !strings.Contains(live[1], "delegation to") {
		t.Fatalf("the live history is not a failed delegation and a turn after it: %q", live)
	}
	evs, err := store.EventsWhole("s1")
	if err != nil {
		t.Fatal(err)
	}
	if got := shapeOf(rehydrateHistory(applyRewinds(evs))); !reflect.DeepEqual(got, live) {
		t.Errorf("rebuilt:\n  %s\nlive:\n  %s", strings.Join(got, "\n  "), strings.Join(live, "\n  "))
	}
}

// Only the delegation's own failure is the reply. Another error that lands
// in the log while the sub-agent works is not: taken for it, the answer
// that followed was a second reply to one prompt.
func TestAnErrorBesideADelegationIsNotItsReply(t *testing.T) {
	ev := func(typ events.Type, data map[string]any) events.Event {
		return events.Event{Type: typ, Data: data}
	}
	got := shapeOf(rehydrateHistory([]events.Event{
		ev(events.TypeUserMessage, map[string]any{"text": "find the loader"}),
		ev(events.TypeDelegated, map[string]any{"agent": "explore", "prompt": "find the loader"}),
		ev(events.TypeError, map[string]any{"error": "a background task failed"}),
		ev(events.TypeMessagePartDelta, map[string]any{"text": "in loop.go"}),
		ev(events.TypeMessagePartEnd, map[string]any{"text": "in loop.go"}),
		// And a failure with no delegation before it in its turn is an
		// error like any other.
		ev(events.TypeUserMessage, map[string]any{"text": "and now?"}),
		ev(events.TypeError, map[string]any{"error": delegationFailed + `"explore" failed: no`}),
	}))
	want := []string{"user: find the loader", "assistant: in loop.go", "user: and now?"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rebuilt %q, want %q", got, want)
	}
}
