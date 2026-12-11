package rdp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client is the window's host API, for a daemon in another process.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// NewClient reaches the host API at addr (host:port) with token.
func NewClient(addr, token string) *Client {
	return &Client{
		base:  "http://" + addr,
		token: token,
		// No proxy, whatever the environment says: the host is on this
		// machine's loopback, and a proxy would be handed the token.
		http: &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 60 * time.Second},
	}
}

// remoteError is an error the host answered with: its words, and the
// sentinel its code names, so errors.Is works across the API.
type remoteError struct {
	msg  string
	kind error
}

func (e *remoteError) Error() string { return e.msg }
func (e *remoteError) Unwrap() error { return e.kind }

func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("the desktop window's remote desktop is not answering: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var we wireError
		if json.Unmarshal(data, &we) == nil && we.Error != "" {
			return &remoteError{msg: we.Error, kind: errorCodes[we.Code]}
		}
		if resp.StatusCode == http.StatusNotFound {
			// The API's own refusals carry a code; a request it does not
			// serve at all is an older window's.
			return fmt.Errorf("%w (%s %s)", ErrUnsupported, method, path)
		}
		return fmt.Errorf("the desktop window's remote desktop answered %s", resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

// ErrVersion is a window whose host API is not the version this daemon
// speaks.
var ErrVersion = errors.New("the desktop window's remote desktop is another version of localcode's; open the window again")

func (c *Client) State(ctx context.Context) (State, error) {
	var st State
	if err := c.call(ctx, http.MethodGet, "/v1/state", nil, &st); err != nil {
		return State{}, err
	}
	if st.Version != ProtocolVersion {
		return State{}, fmt.Errorf("%w (it speaks %d, this localcode %d)", ErrVersion, st.Version, ProtocolVersion)
	}
	return st, nil
}

func (c *Client) Connect(ctx context.Context, req ConnectRequest) (Conn, error) {
	var conn Conn
	err := c.call(ctx, http.MethodPost, "/v1/connect", req, &conn)
	return conn, err
}

func (c *Client) Close(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, "/v1/close", map[string]any{"id": id}, nil)
}

func (c *Client) CloseSession(ctx context.Context, session string) error {
	return c.call(ctx, http.MethodPost, "/v1/close", map[string]any{"session": session}, nil)
}

func (c *Client) CloseAll(ctx context.Context) error {
	return c.call(ctx, http.MethodPost, "/v1/close", map[string]any{"all": true}, nil)
}

func (c *Client) Screenshot(ctx context.Context, id string) (Shot, error) {
	var shot Shot
	err := c.call(ctx, http.MethodPost, "/v1/screenshot", map[string]any{"id": id}, &shot)
	return shot, err
}

func (c *Client) Input(ctx context.Context, id string, events []Event) error {
	return c.call(ctx, http.MethodPost, "/v1/input", map[string]any{"id": id, "events": events}, nil)
}

func (c *Client) Park(ctx context.Context, id string) (Conn, error) {
	var conn Conn
	err := c.call(ctx, http.MethodPost, "/v1/park", map[string]any{"id": id}, &conn)
	return conn, err
}

var _ Host = (*Client)(nil)
