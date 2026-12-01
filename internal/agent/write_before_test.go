package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localcode/internal/events"
	"localcode/internal/provider"
	"localcode/internal/tools"
)

// A write_file that replaces a file records what the file held in its
// tool.end event, for the clients' diff, and that text never reaches the
// model: not in the live result, and not in a history rebuilt from the
// log after a restart.
func TestAReplacedFilesOldTextIsInTheEventAndNotInTheHistory(t *testing.T) {
	dir := t.TempDir()
	const old = "alpha\nbeta-secret-old-line\ngamma\n"
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	asked := false
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		if !asked {
			asked = true
			args, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "alpha\nbeta\ngamma\n"})
			call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{
				map[string]any{"index": 0, "id": "c1", "function": map[string]any{"name": "write_file", "arguments": string(args)}},
			}}}}})
			fmt.Fprintf(w, "data: %s\n\n", call)
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n")
		} else {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"done\"}}]}\n\n")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		w.(http.Flusher).Flush()
	}))
	defer srv.Close()

	loop := newSmartLoop(t, srv.URL)
	loop.Tools.Register(tools.WriteFile{})
	loop.Tools.Resolver = func(context.Context, tools.Query) tools.Outcome {
		return tools.Outcome{Decision: tools.DecisionAllow}
	}
	if _, err := loop.Store.CreateSessionIn("s-w", "", "general-purpose", dir, true); err != nil {
		t.Fatalf("create session: %v", err)
	}
	if err := loop.SendMessage(context.Background(), "s-w", "general-purpose", "fix a.txt"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	evs, err := loop.Store.Events("s-w", 0)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	var before any
	var ended bool
	for _, e := range evs {
		if e.Type == events.TypeToolEnd {
			ended = true
			before = e.Data["before"]
			if isErr, _ := e.Data["is_error"].(bool); isErr {
				t.Fatalf("write_file failed: %v", e.Data["content"])
			}
		}
	}
	if !ended {
		t.Fatal("the turn never ran write_file")
	}
	if before != old {
		t.Errorf("tool.end carries before=%#v, want the file's old text", before)
	}
	if len(seen) < 2 {
		t.Fatalf("the model was asked %d times, want a second request carrying the result", len(seen))
	}
	if strings.Contains(seen[1], "beta-secret-old-line") {
		t.Error("the old text reached the model in the live request")
	}
	for _, msg := range rehydrateHistory(evs) {
		for _, b := range msg.Content {
			if b.Type == provider.BlockToolResult && strings.Contains(b.ToolResultContent, "beta-secret-old-line") {
				t.Error("the old text is in the history rebuilt from the log")
			}
		}
	}
}
