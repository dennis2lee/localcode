package rdp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeHost is a Host that remembers what it was asked.
type fakeHost struct {
	mu      sync.Mutex
	conns   []Conn
	closed  []string
	input   [][]Event
	fail    error
	version int
}

func (f *fakeHost) State(context.Context) (State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v := f.version
	if v == 0 {
		v = ProtocolVersion
	}
	return State{Version: v, Parks: true, Conns: append([]Conn(nil), f.conns...)}, f.fail
}

func (f *fakeHost) Connect(_ context.Context, req ConnectRequest) (Conn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return Conn{}, f.fail
	}
	c := Conn{ID: "r1", Session: req.Session, Host: req.Host, Port: req.Port, User: req.User, By: req.By, State: StateConnecting}
	f.conns = append(f.conns, c)
	return c, nil
}

func (f *fakeHost) Close(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, "id:"+id)
	return f.fail
}

func (f *fakeHost) CloseSession(_ context.Context, s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, "session:"+s)
	return f.fail
}

func (f *fakeHost) CloseAll(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, "all")
	return f.fail
}

func (f *fakeHost) Screenshot(_ context.Context, id string) (Shot, error) {
	if f.fail != nil {
		return Shot{}, f.fail
	}
	return Shot{PNG: []byte("\x89PNG" + id), Width: 640, Height: 480}, nil
}

func (f *fakeHost) Input(_ context.Context, id string, events []Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.input = append(f.input, events)
	return f.fail
}

func (f *fakeHost) Park(_ context.Context, id string) (Conn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return Conn{}, f.fail
	}
	for i := range f.conns {
		if f.conns[i].ID == id {
			f.conns[i].Parked = true
			return f.conns[i], nil
		}
	}
	return Conn{}, ErrNoConn
}

func serve(t *testing.T, h Host) (*Client, *httptest.Server) {
	t.Helper()
	token, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewHandler(h, token))
	t.Cleanup(srv.Close)
	return NewClient(strings.TrimPrefix(srv.URL, "http://"), token), srv
}

func TestTheClientReachesTheHostThroughTheAPI(t *testing.T) {
	f := &fakeHost{}
	c, _ := serve(t, f)
	ctx := context.Background()
	conn, err := c.Connect(ctx, ConnectRequest{Session: "s1", Host: "pc", Port: 4000, User: "me", By: ByModel})
	if err != nil {
		t.Fatal(err)
	}
	if conn.ID != "r1" || conn.Host != "pc" || conn.Port != 4000 || conn.By != ByModel {
		t.Fatalf("%+v", conn)
	}
	st, err := c.State(ctx)
	if err != nil || len(st.Conns) != 1 {
		t.Fatalf("%+v %v", st, err)
	}
	shot, err := c.Screenshot(ctx, "r1")
	if err != nil || string(shot.PNG) != "\x89PNGr1" || shot.Width != 640 {
		t.Fatalf("%+v %v", shot, err)
	}
	if err := c.Input(ctx, "r1", []Event{{Kind: "text", Text: "한글"}}); err != nil {
		t.Fatal(err)
	}
	if f.input[0][0].Text != "한글" {
		t.Errorf("%+v", f.input)
	}
	for _, call := range []func() error{
		func() error { return c.Close(ctx, "r1") },
		func() error { return c.CloseSession(ctx, "s1") },
		func() error { return c.CloseAll(ctx) },
	} {
		if err := call(); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(f.closed, " ") != "id:r1 session:s1 all" {
		t.Errorf("closed %v", f.closed)
	}
	parked, err := c.Park(ctx, "r1")
	if err != nil || parked.ID != "r1" || !parked.Parked {
		t.Fatalf("park: %+v %v", parked, err)
	}
	if _, err := c.Park(ctx, "r9"); !errors.Is(err, ErrNoConn) {
		t.Errorf("parking a connection the window does not hold: %v", err)
	}
}

// A window of a localcode before Park answers it as a request it does
// not serve, which reads apart from every refusal of a host that has it.
func TestParkOnAnOlderWindowIsUnsupported(t *testing.T) {
	token, _ := NewToken()
	full := NewHandler(&fakeHost{}, token)
	older := http.NewServeMux()
	older.HandleFunc("/v1/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/park" {
			http.NotFound(w, r)
			return
		}
		full.ServeHTTP(w, r)
	})
	srv := httptest.NewServer(older)
	t.Cleanup(srv.Close)
	c := NewClient(strings.TrimPrefix(srv.URL, "http://"), token)
	if _, err := c.Park(context.Background(), "r1"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an older window: %v", err)
	}
	for _, refusal := range []error{ErrNoConn, ErrHidden, ErrNotReady, ErrPrompt} {
		c, _ := serve(t, &fakeHost{fail: refusal})
		if _, err := c.Park(context.Background(), "r1"); !errors.Is(err, refusal) || errors.Is(err, ErrUnsupported) {
			t.Errorf("%v came back as %v", refusal, err)
		}
	}
}

func TestTheHostsRefusalsKeepTheirKindAcrossTheAPI(t *testing.T) {
	for _, want := range []error{ErrNoConn, ErrHidden, ErrNotReady, ErrPrompt, ErrLimit, ErrBadInput} {
		f := &fakeHost{fail: want}
		c, _ := serve(t, f)
		err := c.Input(context.Background(), "r1", nil)
		if !errors.Is(err, want) {
			t.Errorf("%v came back as %v", want, err)
		}
	}
	f := &fakeHost{fail: errors.New("something of Windows")}
	c, _ := serve(t, f)
	if err := c.Input(context.Background(), "r1", nil); err == nil || !strings.Contains(err.Error(), "something of Windows") {
		t.Errorf("%v", err)
	}
}

func TestAHostOfAnotherVersionIsRefused(t *testing.T) {
	c, _ := serve(t, &fakeHost{version: ProtocolVersion + 1})
	if _, err := c.State(context.Background()); !errors.Is(err, ErrVersion) {
		t.Errorf("%v", err)
	}
}

func TestTheAPIRefusesWithoutTheTokenAndFromABrowser(t *testing.T) {
	f := &fakeHost{}
	_, srv := serve(t, f)
	for name, set := range map[string]func(*http.Request){
		"no token":    func(*http.Request) {},
		"wrong token": func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") },
	} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/state", nil)
		set(req)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, resp.StatusCode)
		}
	}
	// A page in a browser sends an Origin, with or without a token it
	// could not know anyway.
	token, _ := NewToken()
	h := NewHandler(f, token)
	req := httptest.NewRequest(http.MethodGet, "/v1/state", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Origin", "http://example.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("a browser's request: %d", rec.Code)
	}
	// A handler made with no token refuses everything.
	empty := NewHandler(f, "")
	req = httptest.NewRequest(http.MethodGet, "/v1/state", nil)
	req.Header.Set("Authorization", "Bearer ")
	rec = httptest.NewRecorder()
	empty.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("no token at all: %d", rec.Code)
	}
}

func TestTheEnvironmentEntry(t *testing.T) {
	token, _ := NewToken()
	addr, tok, ok := ParseEnv(FormatEnv("127.0.0.1:5000", token))
	if !ok || addr != "127.0.0.1:5000" || tok != token {
		t.Fatalf("%q %q %v", addr, tok, ok)
	}
	for _, bad := range []string{"", "127.0.0.1:5000", "127.0.0.1:5000 short", " " + token, "127.0.0.1:5000 " + token + " extra"} {
		if _, _, ok := ParseEnv(bad); ok {
			t.Errorf("%q was read", bad)
		}
	}
}
