package appctl

import (
	"errors"
	"strings"
	"testing"
)

func TestATokenNamesItsWindowUnderItsSecretOnly(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	id := WindowID{Handle: 0x1234_5678_9abc, PID: 4242, Created: 133_700_000_000_000_000}
	tok := SignToken(secret, id)
	got, err := ParseToken(secret, tok)
	if err != nil || got != id {
		t.Fatalf("ParseToken = %+v, %v; want %+v", got, err, id)
	}
	if _, err := ParseToken([]byte("another secret, another daemon.."), tok); !errors.Is(err, ErrBadToken) {
		t.Errorf("a token from another daemon was taken: %v", err)
	}
	if _, err := ParseToken(nil, tok); !errors.Is(err, ErrBadToken) {
		t.Errorf("a token was taken without a secret: %v", err)
	}
	// No changed character names another window. (One in the unused
	// bits of base64's last character can still decode to the same
	// bytes, which are what is signed, so it may still parse as id.)
	for i := len(tokenPrefix); i < len(tok); i++ {
		c := byte('A')
		if tok[i] == 'A' {
			c = 'B'
		}
		bad := tok[:i] + string(c) + tok[i+1:]
		if got, err := ParseToken(secret, bad); err == nil && got != id {
			t.Fatalf("a token changed at %d names %+v", i, got)
		}
	}
	for _, bad := range []string{"", "w1.", "w2." + strings.TrimPrefix(tok, tokenPrefix), tok + "AA", "w1.!!!!"} {
		if _, err := ParseToken(secret, bad); !errors.Is(err, ErrBadToken) {
			t.Errorf("%q was taken: %v", bad, err)
		}
	}
	// The same window under the same secret is the same token; another
	// process start is another token.
	if SignToken(secret, id) != tok {
		t.Error("signing is not deterministic")
	}
	later := id
	later.Created++
	if SignToken(secret, later) == tok {
		t.Error("a new process with the same handle and pid has the same token")
	}
}
