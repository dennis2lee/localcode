package rdp

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// The host API: how a daemon in another process reaches the window's
// connections. The window serves it on a loopback listener of its own and
// hands its address and a token to the daemon it starts (EnvHost). Every
// request carries the token; a request a browser sends (it has an Origin)
// is refused before the token is read, so a web page cannot reach it
// whatever port it guesses.

// EnvHost is the environment variable a daemon started behind the window
// finds the host API in: "127.0.0.1:port token". The daemon removes it
// from its environment as it reads it, so no program it starts inherits
// it, and hands it on to a daemon it is replaced by.
const EnvHost = "LOCALCODE_RDP_HOST"

// FormatEnv is the value of EnvHost.
func FormatEnv(addr, token string) string { return addr + " " + token }

// ParseEnv reads EnvHost's value.
func ParseEnv(v string) (addr, token string, ok bool) {
	addr, token, ok = strings.Cut(strings.TrimSpace(v), " ")
	if !ok || addr == "" || len(token) < 32 || strings.ContainsAny(token, " \t\r\n") {
		return "", "", false
	}
	return addr, token, true
}

// NewToken is a token for the host API.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// maxRequest bounds a request body: the largest is a text input, which
// the tool caps far below this.
const maxRequest = 1 << 20

// NewHandler serves h to callers that send token.
func NewHandler(h Host, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/state", func(w http.ResponseWriter, r *http.Request) {
		st, err := h.State(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, st)
	})
	mux.HandleFunc("POST /v1/connect", func(w http.ResponseWriter, r *http.Request) {
		var req ConnectRequest
		if !readJSON(w, r, &req) {
			return
		}
		c, err := h.Connect(r.Context(), req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, c)
	})
	mux.HandleFunc("POST /v1/close", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID      string `json:"id"`
			Session string `json:"session"`
			All     bool   `json:"all"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		var err error
		switch {
		case req.All:
			err = h.CloseAll(r.Context())
		case req.Session != "":
			err = h.CloseSession(r.Context(), req.Session)
		default:
			err = h.Close(r.Context(), req.ID)
		}
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, struct{}{})
	})
	mux.HandleFunc("POST /v1/screenshot", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID string `json:"id"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		shot, err := h.Screenshot(r.Context(), req.ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, shot)
	})
	mux.HandleFunc("POST /v1/input", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     string  `json:"id"`
			Events []Event `json:"events"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		if err := h.Input(r.Context(), req.ID, req.Events); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, struct{}{})
	})
	mux.HandleFunc("POST /v1/park", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID string `json:"id"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		c, err := h.Park(r.Context(), req.ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, c)
	})
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		got := []byte(r.Header.Get("Authorization"))
		if token == "" || subtle.ConstantTimeCompare(got, want) != 1 {
			http.Error(w, "refused", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxRequest+1))
	if err != nil || len(body) > maxRequest {
		writeError(w, errors.New("the request is too large"))
		return false
	}
	if err := json.Unmarshal(body, v); err != nil {
		writeError(w, errors.Join(ErrBadInput, err))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

type wireError struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

func writeError(w http.ResponseWriter, err error) {
	code := codeOf(err)
	status := http.StatusInternalServerError
	switch code {
	case "no_conn":
		status = http.StatusNotFound
	case "bad_input":
		status = http.StatusBadRequest
	case "hidden", "not_ready", "prompt", "limit":
		status = http.StatusConflict
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(wireError{Error: err.Error(), Code: code})
}
