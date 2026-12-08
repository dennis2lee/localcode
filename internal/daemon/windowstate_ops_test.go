package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"localcode/internal/filelock"
)

// The table js/itemops.js is held to as well.
func TestWindowStateOpsCases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "window_state_ops.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []struct {
			Name  string            `json:"name"`
			Value *string           `json:"value"`
			Ops   []json.RawMessage `json:"ops"`
			Want  *string           `json:"want"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Cases) < 30 {
		t.Fatalf("%d cases; the table is not what this test reads", len(doc.Cases))
	}
	for _, c := range doc.Cases {
		ops := []json.RawMessage{}
		ops = append(ops, c.Ops...)
		body, _ := json.Marshal(map[string]any{"ops": ops})
		wr, err := parseWindowStateWrite(body)
		if err != nil {
			t.Errorf("%s: refused: %v", c.Name, err)
			continue
		}
		got := wr.to(c.Value)
		show := func(s *string) string {
			if s == nil {
				return "null"
			}
			return *s
		}
		if show(got) != show(c.Want) || (got == nil) != (c.Want == nil) {
			t.Errorf("%s:\n got %s\nwant %s", c.Name, show(got), show(c.Want))
		}
	}
}

func putWindowState(t *testing.T, srv *httptest.Server, body any) (int, map[string]*string) {
	t.Helper()
	data, _ := json.Marshal(body)
	status, out := windowStateRequest(t, "PUT", srv.URL+"/api/window/state", string(data), nil)
	if status != http.StatusOK {
		return status, nil
	}
	var answer struct {
		Kept map[string]*string `json:"kept"`
	}
	if err := json.Unmarshal([]byte(out), &answer); err != nil {
		t.Fatalf("answer %q: %v", out, err)
	}
	return status, answer.Kept
}

func ops(list ...map[string]any) map[string]any {
	if list == nil {
		list = []map[string]any{}
	}
	return map[string]any{"ops": list}
}

// Two windows, each with its own daemon on the one file. Each changes one
// item of the same value, starting from the copy its page read when it
// began. The daemon makes the change to the file's value, so neither puts
// back the other's item, and each answer says what the file now holds.
func TestAChangeIsMadeToTheValueTheFileHasNow(t *testing.T) {
	_, srvA, path := windowStateDaemon(t)
	b := newTestDaemon(t, "http://127.0.0.1:9/v1")
	b.WindowStatePath = path
	srvB := httptest.NewServer(b.Handler())
	t.Cleanup(srvB.Close)

	if status, _ := putWindowState(t, srvA, map[string]any{"localcode.panelWidths": `{"left":200,"right":200}`}); status != http.StatusNoContent {
		t.Fatalf("a value: %d, want 204", status)
	}
	_, kept := putWindowState(t, srvB, map[string]any{"localcode.panelWidths": ops(map[string]any{"op": "merge", "fields": map[string]any{"right": 300}})})
	if got := kept["localcode.panelWidths"]; got == nil || *got != `{"left":200,"right":300}` {
		t.Errorf("the second window's answer: %v", kept)
	}
	status, kept := putWindowState(t, srvA, map[string]any{
		"localcode.panelWidths":     ops(map[string]any{"op": "merge", "fields": map[string]any{"left": 300}}),
		"localcode.collapsedGroups": ops(map[string]any{"op": "add", "items": []string{"work"}}),
		"localcode.zoom":            "1.25",
	})
	if status != http.StatusOK {
		t.Fatalf("changes: %d, want 200", status)
	}
	if got := kept["localcode.panelWidths"]; got == nil || *got != `{"left":300,"right":300}` {
		t.Errorf("the first window's change put back the second's item: %v", kept)
	}
	if got := kept["localcode.collapsedGroups"]; got == nil || *got != `["work"]` {
		t.Errorf("folds: %v", kept)
	}
	if _, has := kept["localcode.zoom"]; has {
		t.Errorf("the answer names a value that was written whole: %v", kept)
	}
	a := getWindowState(t, srvA)
	if a.Kept == nil || (*a.Kept)["localcode.zoom"] != "1.25" || (*a.Kept)["localcode.panelWidths"] != `{"left":300,"right":300}` {
		t.Errorf("the file: %v", a.Kept)
	}

	// A change to nothing the file has is answered with null.
	_, kept = putWindowState(t, srvA, map[string]any{"localcode.panelViews": ops()})
	if v, has := kept["localcode.panelViews"]; !has || v != nil {
		t.Errorf("no changes to a name the file does not have: %v", kept)
	}
}

// Many changes from two daemons at once, each to a different item of one
// value: every one is in the file afterwards. The two hold their own
// in-process lock, so it is the lock on the file that keeps one from
// writing over the other.
func TestChangesFromTwoDaemonsAtOnceAllLand(t *testing.T) {
	_, srvA, path := windowStateDaemon(t)
	b := newTestDaemon(t, "http://127.0.0.1:9/v1")
	b.WindowStatePath = path
	srvB := httptest.NewServer(b.Handler())
	t.Cleanup(srvB.Close)

	const each = 25
	var wg sync.WaitGroup
	for i := 0; i < each; i++ {
		for _, srv := range []*httptest.Server{srvA, srvB} {
			name := fmt.Sprintf("%s-%d", srv.URL, i)
			wg.Add(1)
			go func() {
				defer wg.Done()
				body, _ := json.Marshal(map[string]any{"localcode.collapsedGroups": ops(map[string]any{"op": "add", "items": []string{name}})})
				req, _ := http.NewRequest("PUT", srv.URL+"/api/window/state", bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("PUT %s: %v", name, err)
					return
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Errorf("PUT %s: %d", name, resp.StatusCode)
				}
			}()
		}
	}
	wg.Wait()
	a := getWindowState(t, srvA)
	if a.Kept == nil {
		t.Fatal("nothing kept")
	}
	var folds []string
	if err := json.Unmarshal([]byte((*a.Kept)["localcode.collapsedGroups"]), &folds); err != nil {
		t.Fatal(err)
	}
	if len(folds) != 2*each {
		t.Errorf("%d of %d changes are in the file", len(folds), 2*each)
	}
}

// A change that leaves the value as it is does not write the file:
// opening a conversation sends one every time.
func TestAChangeThatChangesNothingWritesNothing(t *testing.T) {
	_, srv, path := windowStateDaemon(t)
	entry := map[string]any{"op": "entry", "id": "s1", "change": map[string]bool{}, "else": []string{"right"}, "keep": 200}
	putWindowState(t, srv, map[string]any{"localcode.panelViews": ops(entry)})
	// The same content in another layout: a write would put it back as
	// this daemon lays the file out.
	relaid := `{"localcode.panelViews":"[[\"s1\",[\"right\"]]]"}`
	if err := os.WriteFile(path, []byte(relaid), 0o600); err != nil {
		t.Fatal(err)
	}
	status, kept := putWindowState(t, srv, map[string]any{"localcode.panelViews": ops(entry)})
	if status != http.StatusOK || kept["localcode.panelViews"] == nil || *kept["localcode.panelViews"] != `[["s1",["right"]]]` {
		t.Fatalf("%d %v", status, kept)
	}
	if data, _ := os.ReadFile(path); string(data) != relaid {
		t.Errorf("a change that changed nothing wrote the file:\n%s", data)
	}
	putWindowState(t, srv, map[string]any{"localcode.panelViews": ops(map[string]any{"op": "drop", "id": "s1"})})
	if data, _ := os.ReadFile(path); string(data) == relaid {
		t.Errorf("a change that changed something did not write the file")
	}
}

// What the page never sends is refused, and nothing of the request is
// written.
func TestTheWindowStateRefusesChangesThePageWouldNotSend(t *testing.T) {
	_, srv, path := windowStateDaemon(t)
	for name, body := range map[string]string{
		"changes not in a list":                     `{"localcode.x":{"ops":{"op":"add","items":["a"]}}}`,
		"no list of changes":                        `{"localcode.x":{"ops":null}}`,
		"an object that is not changes":             `{"localcode.x":{"value":"a"}}`,
		"a field beside the changes":                `{"localcode.x":{"ops":[],"also":1}}`,
		"a change it does not know":                 `{"localcode.x":{"ops":[{"op":"toggle","items":["a"]}]}}`,
		"a field a change does not have":            `{"localcode.x":{"ops":[{"op":"add","items":["a"],"where":1}]}}`,
		"set with no value":                         `{"localcode.x":{"ops":[{"op":"set"}]}}`,
		"set with a number":                         `{"localcode.x":{"ops":[{"op":"set","value":1}]}}`,
		"init of nothing":                           `{"localcode.x":{"ops":[{"op":"init","value":null}]}}`,
		"merge with no fields":                      `{"localcode.x":{"ops":[{"op":"merge"}]}}`,
		"merge with a list":                         `{"localcode.x":{"ops":[{"op":"merge","fields":[1]}]}}`,
		"add with no items":                         `{"localcode.x":{"ops":[{"op":"add"}]}}`,
		"add of a number":                           `{"localcode.x":{"ops":[{"op":"add","items":[1]}]}}`,
		"add of null":                               `{"localcode.x":{"ops":[{"op":"add","items":[null]}]}}`,
		"remove of null":                            `{"localcode.x":{"ops":[{"op":"remove","items":["a",null]}]}}`,
		"an entry made with null":                   `{"localcode.x":{"ops":[{"op":"entry","id":"a","else":[null],"keep":5}]}}`,
		"rename with no to":                         `{"localcode.x":{"ops":[{"op":"rename","from":"a"}]}}`,
		"an entry with no id":                       `{"localcode.x":{"ops":[{"op":"entry","else":[],"keep":5}]}}`,
		"an entry that keeps nothing":               `{"localcode.x":{"ops":[{"op":"entry","id":"a","else":[],"keep":0}]}}`,
		"an entry that keeps too many":              `{"localcode.x":{"ops":[{"op":"entry","id":"a","else":[],"keep":10001}]}}`,
		"an entry change that is not true or false": `{"localcode.x":{"ops":[{"op":"entry","id":"a","change":{"ssh":1},"else":[],"keep":5}]}}`,
		"drop with no id":                           `{"localcode.x":{"ops":[{"op":"drop"}]}}`,
		"a good name beside a bad one":              `{"localcode.zoom":"1.5","localcode.x":{"ops":[{"op":"nope"}]}}`,
	} {
		if status, out := windowStateRequest(t, "PUT", srv.URL+"/api/window/state", body, nil); status != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", name, status, out)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a refused request left a file (stat: %v)", err)
	}

	// A change that would make a value larger than one may be is refused
	// whole, though the request itself is small enough.
	putWindowState(t, srv, map[string]any{"localcode.zoom": "1.5"})
	items := make([]string, 0, 400)
	for i := 0; i < cap(items); i++ {
		items = append(items, fmt.Sprintf("%04d%s", i, strings.Repeat("g", 700)))
	}
	status, _ := putWindowState(t, srv, map[string]any{
		"localcode.collapsedGroups": ops(map[string]any{"op": "add", "items": items}),
		"localcode.zoom":            "2",
	})
	if status != http.StatusRequestEntityTooLarge {
		t.Errorf("a value made too large: %d, want 413", status)
	}
	if a := getWindowState(t, srv); a.Kept == nil || (*a.Kept)["localcode.zoom"] != "1.5" || len(*a.Kept) != 1 {
		t.Errorf("part of a refused request was written: %v", a.Kept)
	}
}

// A write that cannot have the lock in time writes nothing, and says so:
// the page tries again.
func TestAWriteWaitsForTheLockAndThenGivesUp(t *testing.T) {
	_, srv, path := windowStateDaemon(t)
	defer func(w time.Duration) { windowStateLockWait = w }(windowStateLockWait)
	windowStateLockWait = 200 * time.Millisecond
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	release, err := filelock.Hold(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock"), 0o600, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	status, _ := putWindowState(t, srv, map[string]any{"localcode.zoom": "1.5"})
	if status != http.StatusServiceUnavailable || time.Since(start) < windowStateLockWait {
		t.Errorf("a write under another's lock: %d after %v", status, time.Since(start))
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("written under another's lock (stat: %v)", err)
	}
	release()
	if status, _ := putWindowState(t, srv, map[string]any{"localcode.zoom": "1.5"}); status != http.StatusNoContent {
		t.Errorf("a write once the lock is free: %d", status)
	}
}

// The page's first read, which it waits for before it draws, does not wait
// for a write that waits for another daemon's lock.
func TestAReadDoesNotWaitForAWriteWaitingOnTheLock(t *testing.T) {
	d, srv, path := windowStateDaemon(t)
	defer func(w time.Duration) { windowStateLockWait = w }(windowStateLockWait)
	windowStateLockWait = 30 * time.Second
	putWindowState(t, srv, map[string]any{"localcode.zoom": "1.25"})
	release, err := filelock.Hold(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock"), 0o600, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	put := func(body string) <-chan int {
		done := make(chan int, 1)
		go func() {
			req, _ := http.NewRequest("PUT", srv.URL+"/api/window/state", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				done <- 0
				return
			}
			res.Body.Close()
			done <- res.StatusCode
		}()
		return done
	}
	putDone := put(`{"localcode.zoom":"1.5"}`)
	// The write holds this daemon's own lock once it waits for the file's.
	waitUntil(t, "the write waits for the lock", func() bool {
		if d.windowStateMu.TryLock() {
			d.windowStateMu.Unlock()
			return false
		}
		return true
	})

	got := make(chan string, 1)
	go func() {
		res, err := http.Get(srv.URL + "/api/window/state")
		if err != nil {
			got <- err.Error()
			return
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		got <- fmt.Sprint(res.StatusCode, " ", strings.TrimSpace(string(body)))
	}()
	select {
	case out := <-got:
		if !strings.HasPrefix(out, "200 ") || !strings.Contains(out, `"localcode.zoom":"1.25"`) {
			t.Errorf("the read beside a waiting write: %s", out)
		}
	case <-time.After(5 * time.Second):
		t.Error("the read waited for a write that waits for another daemon's lock")
	}
	release()
	if status := <-putDone; status != http.StatusNoContent {
		t.Errorf("the write once the lock is free: %d", status)
	}
}
