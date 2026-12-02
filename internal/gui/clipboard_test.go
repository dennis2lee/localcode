//go:build gui

package gui

import (
	"strings"
	"testing"
)

// The window's clipboard answers only its own pages: a call must carry the
// token, and the token is put only into a page of the window's origin.

func TestTheClipboardAnswersOnlyACallWithTheToken(t *testing.T) {
	tok := newClipboardToken()
	if len(tok) != 32 || tok == newClipboardToken() {
		t.Fatalf("token %q", tok)
	}
	if !clipboardAllowed(tok, tok) {
		t.Fatal("the token itself refused")
	}
	for _, got := range []string{"", tok[:31], tok + "x", strings.ToUpper(tok)} {
		if clipboardAllowed(tok, got) {
			t.Errorf("%q allowed", got)
		}
	}
	if clipboardAllowed("", "") {
		t.Error("no token allowed a call with none")
	}
}

func TestTheTokenGoesOnlyToPagesOfTheWindowsOrigin(t *testing.T) {
	js := clipboardInit("http://127.0.0.1:4096", `a"b`)
	for _, want := range []string{
		`if (location.origin === "http://127.0.0.1:4096")`,
		`Object.defineProperty(window, "lcClipboardToken", { value: "a\"b" })`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("%s\nmissing %s", js, want)
		}
	}
	// The token appears once, inside the check.
	if strings.Index(js, "lcClipboardToken") < strings.Index(js, "location.origin") {
		t.Errorf("the token is set before the origin is checked: %s", js)
	}
}
