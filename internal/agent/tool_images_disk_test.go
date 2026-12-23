package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/provider"
	"localcode/internal/session"
	"localcode/internal/tools"
)

// diskImageLoop is imageLoop over a store with a directory, the only kind
// that leaves a tool's images on disk.
func diskImageLoop(t *testing.T, dir string, turns ...[]provider.StreamEvent) (*Loop, *scriptedProvider) {
	t.Helper()
	store, warnings, err := session.LoadAllFromDisk(dir)
	if err != nil || len(warnings) != 0 {
		t.Fatal(err, warnings)
	}
	t.Cleanup(store.Close)
	if _, err := store.Get("s-1"); err != nil {
		if _, err := store.CreateSession("s-1", "", "general-purpose", true); err != nil {
			t.Fatal(err)
		}
	}
	reg := tools.NewRegistry(nil)
	reg.Register(tools.ViewImage{})
	p := &scriptedProvider{turns: turns}
	cfg := &config.Config{
		Providers:      map[string]config.ProviderConfig{"local": {Type: config.ProviderOpenAICompat, BaseURL: "http://127.0.0.1:1"}},
		Profiles:       map[string]config.Profile{"balanced": {Provider: "local", Model: "claude-sonnet-5-5"}},
		Agents:         map[string]config.AgentConfig{"general-purpose": {Profile: "balanced"}},
		DefaultProfile: "balanced",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	return New(store, reg, map[string]provider.Provider{"local": p}, cfg), p
}

// imageBytesIn is the images of a history, as the bytes of each.
func imageBytesIn(h []provider.Message) [][]byte {
	var out [][]byte
	for _, m := range h {
		for _, b := range m.Content {
			if b.Type == provider.BlockImage {
				out = append(out, b.Data)
			}
		}
	}
	return out
}

// The log in memory keeps a tool's images as their kind alone, and the
// file keeps them whole. A restart, a rewind and a redo send the model
// the image as the turn that took it did. The log in memory held every
// screenshot a conversation had taken, read back at every start.
func TestAToolsImagesStayOnDisk(t *testing.T) {
	dir := t.TempDir()
	input, _ := json.Marshal(map[string]string{"path": writePNG(t)})
	loop, p := diskImageLoop(t, dir,
		toolCall("c1", "view_image", string(input)),
		textReply("A bar chart."),
		textReply("Still a bar chart."),
		textReply("ok"),
	)
	ctx := context.Background()
	if err := loop.SendMessage(ctx, "s-1", "general-purpose", "what is in fig.png?"); err != nil {
		t.Fatal(err)
	}
	thin := func(when string, evs []events.Event) {
		t.Helper()
		for _, ev := range evs {
			if ev.Type != events.TypeToolEnd {
				continue
			}
			imgs, _ := ev.Data["images"].([]any)
			if len(imgs) != 1 {
				t.Fatalf("%s: the result lists %v", when, ev.Data["images"])
			}
			if m, _ := imgs[0].(map[string]any); m["media_type"] != "image/png" || m["data"] != nil {
				t.Errorf("%s: the log in memory holds %v", when, m)
			}
		}
	}
	evs, _ := loop.Store.Events("s-1", 0)
	thin("live", evs)
	whole, err := loop.Store.EventsWhole("s-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := imageBytesIn(rehydrateHistory(whole)); len(got) != 1 || !bytes.Equal(got[0], testPNG) {
		t.Fatalf("the file gives back %d images", len(got))
	}

	// A restart.
	loop, p = diskImageLoop(t, dir, textReply("ok"), textReply("ok"), textReply("ok"))
	loop.RehydrateAll()
	evs, _ = loop.Store.Events("s-1", 0)
	thin("after a restart", evs)
	if got := imageBytesIn(loop.history("s-1")); len(got) != 1 || !bytes.Equal(got[0], testPNG) {
		t.Fatalf("after a restart the history has %d images", len(got))
	}
	// And the start lets go of what it read: images are read from the file
	// from here on, as it is now.
	path := filepath.Join(dir, "s-1.jsonl")
	raw, _ := os.ReadFile(path)
	other := append([]byte(nil), testPNG...)
	other[len(other)-1] = 8
	os.WriteFile(path, bytes.Replace(raw, []byte(base64.StdEncoding.EncodeToString(testPNG)), []byte(base64.StdEncoding.EncodeToString(other)), 1), 0o600)
	if whole, _ := loop.Store.EventsWhole("s-1"); !bytes.Equal(imageBytesIn(rehydrateHistory(whole))[0], other) {
		t.Error("the images the start read are still held")
	}
	os.WriteFile(path, raw, 0o600)

	// A turn, its rewind, and the redo of it.
	if err := loop.SendMessage(ctx, "s-1", "general-purpose", "and now?"); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"/rewind", "/redo"} {
		if err := loop.SendMessage(ctx, "s-1", "general-purpose", cmd); err != nil {
			t.Fatal(err)
		}
		if got := imageBytesIn(loop.history("s-1")); len(got) != 1 || !bytes.Equal(got[0], testPNG) {
			t.Errorf("after %s the history has %d images", cmd, len(got))
		}
	}
	// And the next request carries it.
	if err := loop.SendMessage(ctx, "s-1", "general-purpose", "last?"); err != nil {
		t.Fatal(err)
	}
	reqs := requestsOf(p)
	if got := imageBytesIn(reqs[len(reqs)-1].Messages); len(got) != 1 || !bytes.Equal(got[0], testPNG) {
		t.Errorf("the request after them carries %d images", len(got))
	}
}

// A log whose images cannot be read rebuilds a history without them, and
// says so, rather than one with nothing: a takeover clears the history
// before it rebuilds it.
func TestAHistoryIsRebuiltWithoutImagesItCannotRead(t *testing.T) {
	dir := t.TempDir()
	input, _ := json.Marshal(map[string]string{"path": writePNG(t)})
	loop, _ := diskImageLoop(t, dir, toolCall("c1", "view_image", string(input)), textReply("A bar chart."))
	if err := loop.SendMessage(context.Background(), "s-1", "general-purpose", "what is in fig.png?"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "s-1.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Join(dir, "s-1.jsonl"), 0o600)
	if _, err := loop.Store.EventsWhole("s-1"); err == nil {
		t.Skip("the file can still be read (running as root?)")
	}
	loop.ClearSessionState("s-1")
	loop.RehydrateSession("s-1")
	h := loop.history("s-1")
	if len(h) == 0 || len(imageBytesIn(h)) != 0 {
		t.Errorf("rebuilt to %d messages and %d images", len(h), len(imageBytesIn(h)))
	}
}

// A server that sends no call ids has its calls named call_0, call_1, ...
// in every reply (see callID in internal/provider/openai.go), so a later
// call carries an earlier one's id. The rebuild kept a call's images by
// id and let go of them only when the same id brought new ones, so after
// a restart a result with no image had the image of an earlier call
// under that id sent with it.
func TestARebuiltHistoryGivesAResultOnlyItsOwnImages(t *testing.T) {
	dir := t.TempDir()
	seen, _ := json.Marshal(map[string]string{"path": writePNG(t)})
	missing, _ := json.Marshal(map[string]string{"path": filepath.Join(t.TempDir(), "none.png")})
	loop, _ := diskImageLoop(t, dir,
		toolCall("call_0", "view_image", string(seen)),
		toolCall("call_0", "view_image", string(missing)),
		textReply("One chart, and one file that is not there."),
	)
	if err := loop.SendMessage(context.Background(), "s-1", "general-purpose", "what is in these two?"); err != nil {
		t.Fatal(err)
	}
	perMessage := func(h []provider.Message) []int {
		var out []int
		for _, m := range h {
			n := 0
			for _, b := range m.Content {
				if b.Type == provider.BlockImage {
					n++
				}
			}
			out = append(out, n)
		}
		return out
	}
	live := perMessage(loop.history("s-1"))
	if total := len(imageBytesIn(loop.history("s-1"))); total != 1 {
		t.Fatalf("the live history has %d images, per message %v", total, live)
	}
	whole, err := loop.Store.EventsWhole("s-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := perMessage(rehydrateHistory(whole)); !reflect.DeepEqual(got, live) {
		t.Errorf("images per message: rebuilt %v, live %v", got, live)
	}

	// And through a restart, which is where a person meets it.
	loop, _ = diskImageLoop(t, dir)
	loop.RehydrateAll()
	if got := perMessage(loop.history("s-1")); !reflect.DeepEqual(got, live) {
		t.Errorf("images per message after a restart: %v, live %v", got, live)
	}
}
