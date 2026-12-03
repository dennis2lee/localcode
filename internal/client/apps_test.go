package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The window list is read as the list itself, or wrapped in an object, so
// a daemon that wraps it later is still read.
func TestListAppWindowsReadsTheListEitherWay(t *testing.T) {
	for _, body := range []string{
		`[{"token":"t1","exe":"notepad.exe","path":"C:\\Windows\\notepad.exe","title":"Untitled"},{"token":"t2","exe":"cmd.exe","title":"x","refused":"a terminal"}]`,
		`{"windows":[{"token":"t1","exe":"notepad.exe","path":"C:\\Windows\\notepad.exe","title":"Untitled"},{"token":"t2","exe":"cmd.exe","title":"x","refused":"a terminal"}]}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/api/apps/windows" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, body)
		}))
		got, err := New(srv.URL).ListAppWindows(context.Background())
		srv.Close()
		if err != nil {
			t.Fatalf("ListAppWindows(%s): %v", body, err)
		}
		if len(got) != 2 || got[0].Token != "t1" || got[0].Path != `C:\Windows\notepad.exe` || got[1].Refused != "a terminal" {
			t.Errorf("ListAppWindows(%s) = %+v", body, got)
		}
	}
}

// Connecting posts the token to the conversation's route, the id as one
// path segment, and a refusal keeps the daemon's words and its status.
func TestConnectAppPostsTheToken(t *testing.T) {
	var path, token string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		var body struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		token = body.Token
		w.Header().Set("Content-Type", "application/json")
		if body.Token == "taken" {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":"this window is connected to another conversation"}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"a1","title":"Untitled - Notepad","exe":"notepad.exe","state":"connected"}`)
	}))
	defer srv.Close()

	c := New(srv.URL)
	app, err := c.ConnectApp(context.Background(), "s/1", "tok")
	if err != nil {
		t.Fatalf("ConnectApp: %v", err)
	}
	if path != "/api/sessions/s%2F1/apps/connect" || token != "tok" {
		t.Errorf("sent %s with token %q", path, token)
	}
	if app.ID != "a1" || app.Exe != "notepad.exe" || app.State != "connected" {
		t.Errorf("ConnectApp = %+v", app)
	}

	_, err = c.ConnectApp(context.Background(), "s1", "taken")
	var se *StatusError
	if !errors.As(err, &se) || se.Status != http.StatusConflict {
		t.Fatalf("a refused connect = %v, want a 409 StatusError", err)
	}
	if want := "this window is connected to another conversation"; !strings.Contains(err.Error(), want) {
		t.Errorf("the refusal %q lost the daemon's words %q", err.Error(), want)
	}
}

func TestSessionAppsReadsThePoll(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/sessions/s1/apps" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"available":true,"apps":[{"id":"a1","title":"t","exe":"notepad.exe","state":"ended","ended":"the window closed"}],"held":["a1"]}`)
	}))
	defer srv.Close()
	st, err := New(srv.URL).SessionApps(context.Background(), "s1")
	if err != nil {
		t.Fatalf("SessionApps: %v", err)
	}
	if !st.Available || len(st.Apps) != 1 || st.Apps[0].Ended != "the window closed" || len(st.Held) != 1 {
		t.Errorf("SessionApps = %+v", st)
	}
}
