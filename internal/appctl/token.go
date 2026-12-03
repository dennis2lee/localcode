package appctl

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// A window token names one exact window for Attach: its handle, its
// process id and the process's creation time, signed with the daemon's
// secret. Handles and process ids are reused; the creation time is what
// tells a new process from the one the person picked. The signature is
// what keeps a caller from connecting a window the picker never offered
// (a model reaching the API could otherwise name any handle).

const tokenPrefix = "w1."

// WindowID is what a token names.
type WindowID struct {
	Handle uint64
	PID    uint32
	// Created is the process creation time as a FILETIME (100 ns since
	// 1601).
	Created uint64
}

func tokenPayload(id WindowID) []byte {
	b := make([]byte, 20)
	binary.LittleEndian.PutUint64(b[0:], id.Handle)
	binary.LittleEndian.PutUint32(b[8:], id.PID)
	binary.LittleEndian.PutUint64(b[12:], id.Created)
	return b
}

func tokenMAC(secret, payload []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("localcode appctl window token v1\x00"))
	m.Write(payload)
	return m.Sum(nil)
}

// SignToken is the token for id under secret.
func SignToken(secret []byte, id WindowID) string {
	p := tokenPayload(id)
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(append(p, tokenMAC(secret, p)...))
}

// ErrBadToken is a token this daemon did not sign, or that is damaged.
var ErrBadToken = errors.New("not a window from the list; list the windows again")

// ParseToken checks a token's signature and reads what it names.
func ParseToken(secret []byte, tok string) (WindowID, error) {
	if len(secret) == 0 {
		return WindowID{}, fmt.Errorf("%w (no secret)", ErrBadToken)
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(tok), tokenPrefix)
	if !ok {
		return WindowID{}, ErrBadToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil || len(raw) != 20+sha256.Size {
		return WindowID{}, ErrBadToken
	}
	p, mac := raw[:20], raw[20:]
	if !hmac.Equal(mac, tokenMAC(secret, p)) {
		return WindowID{}, ErrBadToken
	}
	return WindowID{
		Handle:  binary.LittleEndian.Uint64(p[0:]),
		PID:     binary.LittleEndian.Uint32(p[8:]),
		Created: binary.LittleEndian.Uint64(p[12:]),
	}, nil
}
