//go:build gui

package gui

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
)

// The system clipboard, for the terminal panels (SSH, PowerShell): their
// copy and paste read and write it directly, rather than through the
// engine's editing commands, which in the macOS window did not reach a
// terminal's text (see test/gui-macos-e2e/ssh.sh).
//
// The window binds two functions, lcClipboardRead and lcClipboardWrite,
// and a binding is there for every page the window loads, whatever its
// site. Reading the clipboard is reading whatever was copied last, a
// password included, so the functions answer only a call that carries a
// token made at launch, and the token is put only into pages of the
// window's own origin (clipboardInit): a page from anywhere else that the
// window came to show has the functions and not the token.

// newClipboardToken is a token no page can guess.
func newClipboardToken() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// clipboardAllowed is a call carrying the token.
func clipboardAllowed(token, got string) bool {
	return token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(got)) == 1
}

// clipboardInit is the script every page runs as it starts: the token,
// for a page of origin only.
func clipboardInit(origin, token string) string {
	o, _ := json.Marshal(origin)
	t, _ := json.Marshal(token)
	return `if (location.origin === ` + string(o) + `) { Object.defineProperty(window, "lcClipboardToken", { value: ` + string(t) + ` }); }`
}
