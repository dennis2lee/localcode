package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"localcode/internal/client"
)

// Every route the Web UI calls, against a window that has handed its
// daemon to another process.
//
// This is the test the folder button needed and did not have. After an
// update the window serves the page's requests through successorProxy,
// and that mode had never been exercised end to end: it only became
// reachable at all in v0.101.0, when the successor stopped dying seconds
// after it started. The first thing anybody clicked in it was broken,
// because the proxy's copy of a route had drifted from the daemon's.
//
// So: a real daemon behind a real proxy, and every URL in
// internal/daemon/static/js/api.js driven through it. The point is not
// what each one returns but that none of them reaches a handler that no
// longer matches what the page sends. The coverage guard below keeps the
// two lists together, so a route added to the page cannot quietly go
// untested here.

// probe is one request the page makes. ok lists the answers that mean it
// reached a handler which understood it; anything else is drift.
//
// 404 is never an ok answer for a route that exists: through this proxy
// it means the window swallowed the path or never forwarded it. Where an
// id is invented, "the daemon says no such thing" IS the pass — the
// request got to the daemon — so those carry 400/404 deliberately, with
// a note saying which.
type probe struct {
	method, path, body string
	ok                 []int
	note               string
}

func TestEveryRouteThePageCallsWorksThroughTheWindowProxy(t *testing.T) {
	front, sid, schedID, work, dialogs := windowOnAProxy(t)

	call := func(method, path, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, front+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		buf := make([]byte, 2048)
		n, _ := resp.Body.Read(buf)
		return resp.StatusCode, string(buf[:n])
	}

	only := func(codes ...int) []int { return codes }
	probes := []probe{
		{method: "GET", path: "/api/agents", ok: only(200)},
		{method: "GET", path: "/api/commands", ok: only(200)},
		{method: "GET", path: "/api/skills", ok: only(200)},
		{method: "GET", path: "/api/slash-commands", ok: only(200)},
		{method: "GET", path: "/api/settings", ok: only(200)},
		{method: "GET", path: "/api/version", ok: only(200)},
		{method: "GET", path: "/api/mcp-servers", ok: only(200)},
		{method: "GET", path: "/api/usage?window=all", ok: only(200)},
		{method: "GET", path: "/api/sessions", ok: only(200)},
		{method: "GET", path: "/api/sessions?archived=1", ok: only(200)},
		{method: "GET", path: "/api/sessions/" + sid + "/schedules", ok: only(200)},
		{method: "GET", path: "/api/sessions/" + sid + "/effort", ok: only(200)},
		{method: "GET", path: "/api/sessions/" + sid + "/permissions", ok: only(200)},

		// The three the window keeps for itself, because they open a
		// native dialog and a dialog belongs to the window somebody is
		// looking at rather than to a daemon with no window.
		{method: "GET", path: "/api/workspace?session=" + sid, ok: only(200)},
		{method: "POST", path: "/api/workspace/browse", body: `{"start":"` + jsonPath(work) + `"}`, ok: only(200, 204)},
		{method: "POST", path: "/api/workspace/reveal?session=" + sid, body: `{}`, ok: only(200)},
		{method: "POST", path: "/api/workspace", body: `{"path":"` + jsonPath(work) + `","session_id":"` + sid + `"}`, ok: only(200)},

		{method: "POST", path: "/api/settings/keep-going", body: `{"enabled":false}`, ok: only(200, 204)},
		{method: "POST", path: "/api/settings/fold-thinking", body: `{"enabled":false}`, ok: only(200, 204)},
		{method: "POST", path: "/api/settings/repeat-limit", body: `{"limit":0}`, ok: only(200, 204)},
		{method: "POST", path: "/api/settings/smart-agent", body: `{"enabled":false}`, ok: only(200, 204)},
		{method: "POST", path: "/api/settings/browser", body: `{"enabled":false}`, ok: only(200)},
		{method: "POST", path: "/api/settings/browser-restore", body: `{"enabled":true}`, ok: only(200)},
		// Refused with the browser off, which is the point here: the
		// route reaches the daemon, and no profile is copied by a test.
		{method: "POST", path: "/api/browser/import", body: `{}`, ok: only(409)},
		{method: "POST", path: "/api/settings/ssh", body: `{"enabled":false}`, ok: only(200)},
		{method: "POST", path: "/api/settings/ssh-restore", body: `{"enabled":true}`, ok: only(200)},
		// Through the SSH routes' own guard as well: the window's proxy
		// keeps the Host an address, which the guard accepts.
		{method: "GET", path: "/api/ssh", ok: only(200)},
		{method: "DELETE", path: "/api/sessions/" + sid + "/ssh/t-nope", body: `{}`,
			ok: only(404), note: "no such terminal"},
		{method: "POST", path: "/api/settings/powershell", body: `{"enabled":false}`, ok: only(200)},
		{method: "GET", path: "/api/powershell", ok: only(200)},
		// 404 either way: no PowerShell here (macOS, Linux), or no such
		// terminal (Windows).
		{method: "DELETE", path: "/api/sessions/" + sid + "/powershell/t-nope", body: `{}`,
			ok: only(404), note: "no such terminal, or no PowerShell"},
		{method: "POST", path: "/api/settings/rdp", body: `{"enabled":false}`, ok: only(200)},
		// No remote desktop host in a test: the poll answers that it is
		// not available, and a close finds nothing to close.
		{method: "GET", path: "/api/sessions/" + sid + "/rdp", ok: only(200)},
		{method: "DELETE", path: "/api/sessions/" + sid + "/rdp/r-nope", body: `{}`,
			ok: only(404), note: "no remote desktop host here"},
		// Apps on this computer: off, as a test's config leaves it, and on
		// most machines that run this out of reach as well. The poll and
		// the daemon-wide list answer; the window list and a connect are
		// refused while it is off; an invented app is not found. Every one
		// is a loopback request with an address for a Host, which the
		// apps routes' own guard asks for.
		{method: "POST", path: "/api/settings/apps", body: `{"enabled":false}`, ok: only(200)},
		{method: "GET", path: "/api/apps", ok: only(200)},
		{method: "GET", path: "/api/apps/windows", ok: only(200, 409), note: "apps are off"},
		{method: "GET", path: "/api/sessions/" + sid + "/apps", ok: only(200)},
		{method: "POST", path: "/api/sessions/" + sid + "/apps/connect", body: `{"token":"t-nope"}`,
			ok: only(400, 409), note: "apps are off, and the token is invented"},
		{method: "POST", path: "/api/sessions/" + sid + "/apps/a-nope/hold", body: `{"held":true}`,
			ok: only(404, 409), note: "no such app, or apps are off"},
		{method: "DELETE", path: "/api/sessions/" + sid + "/apps/a-nope", body: `{}`,
			ok: only(404, 409), note: "no such app, or apps are off"},
		{method: "POST", path: "/api/settings/translate", body: `{"agent":"","target":"Korean"}`, ok: only(200)},
		// A blank selection: refused by the daemon's handler, which is the
		// pass. The stream itself is the proxy's to flush (FlushInterval).
		{method: "POST", path: "/api/translate", body: `{"text":"  "}`, ok: only(400), note: "nothing selected"},
		{method: "POST", path: "/api/settings/orchestrate", body: `{"enabled":false}`, ok: only(200, 204)},
		{method: "POST", path: "/api/settings/model-invocable", body: `{"enabled":false}`, ok: only(200, 204)},
		{method: "POST", path: "/api/settings/auto-delegate", body: `{"enabled":false}`, ok: only(200, 204)},
		{method: "POST", path: "/api/permissions/skip", body: `{"enabled":false}`, ok: only(200, 204)},
		{method: "POST", path: "/api/permissions/rules", body: `{"tool":"bash","match":"echo *","decision":"allow"}`, ok: only(200, 204)},
		{method: "POST", path: "/api/permissions/rules/remove", body: `{"tool":"bash","match":"echo *","decision":"allow"}`, ok: only(200, 204)},

		{method: "POST", path: "/api/schedules/preview", body: `{"when":"tomorrow 9am"}`, ok: only(200)},
		{method: "POST", path: "/api/sessions/" + sid + "/effort", body: `{"level":""}`, ok: only(200, 204),
			note: "the empty level clears it, which every model accepts"},
		{method: "POST", path: "/api/sessions/" + sid + "/permissions", body: `{"switch":"skip_tools","enabled":false}`, ok: only(200, 204)},
		{method: "POST", path: "/api/sessions/" + sid + "/permissions/forget", body: `{"class":"read"}`, ok: only(200, 204)},
		{method: "POST", path: "/api/sessions/" + sid + "/agent", body: `{"agent":"general-purpose"}`, ok: only(200, 204)},
		{method: "POST", path: "/api/sessions/" + sid + "/rename", body: `{"title":"renamed"}`, ok: only(200, 204)},
		{method: "POST", path: "/api/sessions/" + sid + "/cancel", body: `{}`, ok: only(200, 204, 409)},
		{method: "POST", path: "/api/sessions/" + sid + "/detach", body: `{}`, ok: only(200, 204),
			note: "nothing is delegated here, so it answers that there was nothing to let go of"},
		{method: "POST", path: "/api/sessions/order", body: `{"ids":["` + sid + `"]}`, ok: only(200, 204)},
		{method: "GET", path: "/api/sessions/groups", ok: only(200)},
		{method: "POST", path: "/api/sessions/groups", body: `{"names":["work"]}`, ok: only(200, 204)},
		{method: "POST", path: "/api/sessions/" + sid + "/group", body: `{"group":"work"}`, ok: only(200, 204),
			note: "the group above is made first, so this one lands rather than being refused for not existing"},
		{method: "POST", path: "/api/sessions/" + sid + "/messages", body: `{"text":"hello"}`,
			ok:   only(200, 202),
			note: "the turn fails later against a provider that is not there; being accepted is the route working"},

		{method: "POST", path: "/api/sessions/" + sid + "/schedules/" + schedID + "/rename", body: `{"name":"nightly"}`, ok: only(200, 204)},
		{method: "POST", path: "/api/sessions/" + sid + "/schedules/" + schedID + "/seen", body: `{}`, ok: only(200, 204)},

		// Invented ids. Reaching the daemon and being told there is no
		// such request, task or answer is the pass: a 502, or a 404 from
		// the proxy's own mux, would not be.
		{method: "POST", path: "/api/sessions/" + sid + "/permissions/p-nope", body: `{"allow":false,"scope":"once"}`,
			ok: only(200, 204, 400, 404, 409), note: "no such pending request"},
		{method: "POST", path: "/api/sessions/" + sid + "/input/a-nope", body: `{"answer":"x"}`,
			ok: only(200, 204, 400, 404, 409), note: "no such question"},
		{method: "POST", path: "/api/tasks/t-nope/cancel", body: `{}`,
			ok: only(200, 204, 400, 404), note: "no such task"},
		{method: "DELETE", path: "/api/sessions/" + sid + "/tasks/t-nope",
			ok: only(204, 404), note: "no such row in the task panel"},
		{method: "DELETE", path: "/api/sessions/" + sid + "/tasks", ok: only(200), note: "a panel with no rows"},

		// Reachable and refused is a pass: it proves the route is the
		// daemon's rather than something the window ate. This daemon is
		// not one a client may install an update on.
		{method: "GET", path: "/api/update", ok: only(200, 500, 502, 503), note: "asks GitHub; offline is fine"},
		{method: "POST", path: "/api/update/install", ok: only(403)},
	}

	// Destructive, so last, and in this order: the schedule belongs
	// to the session, and the session to the list.
	//
	// A table of their own, because every one after the first needs the
	// session idle, and the message probe above left a turn running in
	// it. See waitForTheTurnToEnd for what is waited on between the two.
	last := []probe{
		{method: "DELETE", path: "/api/sessions/" + sid + "/schedules/" + schedID, ok: only(200, 204)},
		{method: "POST", path: "/api/sessions/" + sid + "/archive", ok: only(200, 204)},
		{method: "POST", path: "/api/sessions/" + sid + "/retrieve", ok: only(200, 204)},
		{method: "POST", path: "/api/sessions/" + sid + "/fork", ok: only(200, 201)},
		{method: "DELETE", path: "/api/sessions/" + sid, ok: only(200, 204)},
		{method: "DELETE", path: "/api/sessions", ok: only(200, 204)},
	}

	drive := func(table []probe) {
		for _, p := range table {
			status, body := call(p.method, p.path, p.body)
			okd := false
			for _, c := range p.ok {
				if status == c {
					okd = true
				}
			}
			if !okd {
				where := p.method + " " + p.path
				if p.note != "" {
					where += " (" + p.note + ")"
				}
				t.Errorf("%s: %d %s (want one of %v)", where, status, strings.TrimSpace(body), p.ok)
			}
		}
	}
	drive(probes)
	waitForTheTurnToEnd(t, front, sid)
	drive(last)

	// The two dialogs really were the window's, and the folder button
	// asked for the session's own workspace rather than anything a caller
	// put in the body.
	if *dialogs.picked == "" {
		t.Error("the folder picker was never opened by the window")
	}
	if *dialogs.revealed != work {
		t.Errorf("the folder button opened %q, want the session's workspace %q", *dialogs.revealed, work)
	}

	assertCoversAPIJS(t, append(probes, last...), sid, schedID, "p-nope", "a-nope", "t-nope")
}

// waitForTheTurnToEnd returns once the daemon lists the session as idle,
// and fails the test if that takes longer than a minute.
//
// The daemon answers the message probe as soon as the turn is registered
// and runs it afterwards, on a goroutine of its own. Until that goroutine
// lets go, the daemon answers 409 to archiving the session, retrieving
// it, forking it, deleting it, and deleting every session. That 409 is
// the daemon being right about a turn in progress. It says nothing about
// the window, which is what those probes are there to show, so it is not
// among their accepted answers and the test waits here instead.
//
// How long the turn takes to fail against a provider that is not there
// is the scheduler's to decide. On the CI macOS runner under -race it
// outlasted every probe between the message and the archive, and all
// five were refused. So the wait is on the condition and not on the
// clock: the busy flag in GET /api/sessions is read from the tracker
// those five handlers ask, and nothing after the message probe starts
// another turn, so a session seen idle once stays idle. The pause below
// spaces the questions and decides nothing.
//
// The minute bounds a failure and estimates nothing: on an idle machine
// the turn is over in milliseconds. Failing here names the wait, where
// the package's own timeout would only dump goroutines.
func waitForTheTurnToEnd(t *testing.T, front, sid string) {
	t.Helper()
	const limit = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	// Asked through the window, as everything else here is.
	window := client.New(front)
	for answers := 0; ; answers++ {
		busy, listed, err := window.SessionBusy(ctx, sid)
		switch {
		case ctx.Err() != nil:
			t.Fatalf("waited %s for the turn the message probe started in session %s to end: "+
				"GET /api/sessions answered %d times and listed it as busy in every one", limit, sid, answers)
		case err != nil:
			t.Fatalf("asking whether the turn in session %s has ended: %v", sid, err)
		case !listed:
			// Not something to wait out: a session the list does not
			// have is not going to be said idle by it.
			t.Fatalf("GET /api/sessions does not list session %s, so nothing says whether its turn has ended", sid)
		case !busy:
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// assertCoversAPIJS keeps the table above and the page's own list of URLs
// from drifting apart.
//
// api.js is the only place the Web UI builds an /api/... string, which is
// what makes this checkable: a route added there and not probed here is a
// route that goes through the window untested, and that is exactly the
// gap the folder button fell into.
func assertCoversAPIJS(t *testing.T, probes []probe, ids ...string) {
	t.Helper()
	// From this file's own path, not the working directory: the test
	// moves into a temporary workspace, which is the whole point of it.
	_, here, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate this test file")
	}
	root := filepath.Dir(filepath.Dir(filepath.Dir(here)))
	src, err := os.ReadFile(filepath.Join(root, "internal", "daemon", "static", "js", "api.js"))
	if err != nil {
		t.Fatalf("read api.js: %v", err)
	}
	call := regexp.MustCompile("api\\(\\s*'(GET|POST|DELETE|PUT|PATCH)'\\s*,\\s*(`[^`]*`|'[^']*')")
	interp := regexp.MustCompile(`\$\{[^}]*\}`)

	probed := map[string]bool{}
	for _, p := range probes {
		probed[p.method+" "+pattern(p.path, ids)] = true
	}
	// Driven in windowOnAProxy rather than in the table, because the rest
	// of the table needs what they return.
	probed["POST /api/sessions"] = true
	probed["POST /api/sessions/{}/schedules"] = true

	var missing []string
	for _, m := range call.FindAllStringSubmatch(string(src), -1) {
		method, raw := m[1], strings.Trim(m[2], "`'")
		want := method + " " + pattern(interp.ReplaceAllString(raw, "{}"), nil)
		if !probed[want] {
			missing = append(missing, want)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("the page calls %d route(s) this test never drives through the window proxy:\n  %s\n"+
			"Add a probe for each, or the window can break them the way it broke the folder button.",
			len(missing), strings.Join(missing, "\n  "))
	}
}

// pattern reduces a concrete URL to the shape api.js writes: no query,
// and each id this test is holding replaced by the placeholder an
// interpolation leaves behind.
//
// The ids are passed in rather than recognised by shape. A session is
// "s-1788…" and a schedule is "s1", which no single rule separates from a
// path segment the page writes literally — and a rule that guessed wrong
// would either hide a gap or invent one.
func pattern(p string, ids []string) string {
	p = strings.SplitN(p, "?", 2)[0]
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		for _, id := range ids {
			if seg == id {
				parts[i] = "{}"
				break
			}
		}
	}
	return strings.Join(parts, "/")
}

// jsonPath makes a filesystem path safe to paste into a JSON string,
// which on Windows means the separators.
func jsonPath(p string) string {
	b, _ := json.Marshal(p)
	return strings.Trim(string(b), `"`)
}

type openedDialogs struct{ picked, revealed *string }

// windowOnAProxy builds the situation under test: a real daemon in the
// position of the successor, and a real successorProxy in the position of
// the window in front of it. Returns the front's URL, a session and a
// schedule to address the per-id routes to, the workspace, and what the
// native dialogs were asked to open.
func windowOnAProxy(t *testing.T) (front, sessionID, scheduleID, workspace string, dialogs openedDialogs) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	work := t.TempDir()
	t.Chdir(work)

	// A provider that is configured and never answers: nothing here needs
	// a model, and a turn that cannot connect is still a turn the daemon
	// accepted.
	cfgDir := filepath.Join(home, ".localcode")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `{
	  "providers": {"local": {"type": "openai-compat", "base_url": "http://127.0.0.1:1/v1", "api_key": "x"}},
	  "profiles": {"local": {"provider": "local", "model": "m", "max_tokens": 256}},
	  "default_profile": "local",
	  "auto_update": false,
	  "agents": {"general-purpose": {"profile": "local", "description": "the one this test switches to"}}
	}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	d, cleanup, err := buildDaemon(context.Background(), "", nil)
	if err != nil {
		t.Fatalf("build the daemon: %v", err)
	}
	t.Cleanup(cleanup)

	// The successor: a daemon in another process, which is why it has no
	// dialogs of its own. Leaving these nil is the point — the proxy is
	// what makes the page believe the window still has them.
	backend := httptest.NewServer(d.Handler())
	t.Cleanup(backend.Close)

	// No window opens on the machine running the suite.
	var picked, revealed string
	restorePick, restoreReveal := pickDirectory, revealDirectory
	pickDirectory = func(_ context.Context, _, start string) (string, error) { picked = start; return work, nil }
	revealDirectory = func(_ context.Context, dir string) error { revealed = dir; return nil }
	t.Cleanup(func() { pickDirectory, revealDirectory = restorePick, restoreReveal })

	f := httptest.NewServer(successorProxy(strings.TrimPrefix(backend.URL, "http://"), nil))
	t.Cleanup(f.Close)

	// The two answers have the id in different places: a session is the
	// object, a booking is wrapped in one.
	post := func(path, body string, at ...string) string {
		t.Helper()
		resp, err := http.Post(f.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var got map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
			t.Fatalf("POST %s: %s: %v", path, resp.Status, err)
		}
		for _, key := range at {
			nested, ok := got[key].(map[string]any)
			if !ok {
				t.Fatalf("POST %s: %s has no %q object: %v", path, resp.Status, key, got)
			}
			got = nested
		}
		id, _ := got["id"].(string)
		if id == "" {
			t.Fatalf("POST %s: %s gave no id: %v", path, resp.Status, got)
		}
		return id
	}

	sid := post("/api/sessions", `{"agent":"general-purpose"}`)
	schedID := post("/api/sessions/"+sid+"/schedules", `{"when":"tomorrow 9am","prompt":"run make check"}`, "schedule")

	return f.URL, sid, schedID, work, openedDialogs{picked: &picked, revealed: &revealed}
}
