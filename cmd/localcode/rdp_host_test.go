package main

import (
	"os"
	"strings"
	"testing"

	"localcode/internal/rdp"
)

// A daemon behind the desktop window reaches the window's remote desktop
// connections through the host API its environment names, and hands the
// same entry to a daemon it is replaced by. The entry is out of its own
// environment from the start, so nothing it runs inherits it.
func TestTheWindowsHostAPIGoesToEachSuccessorAndNowhereElse(t *testing.T) {
	token, err := rdp.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	entry := rdp.FormatEnv("127.0.0.1:41234", token)
	t.Setenv(rdp.EnvHost, entry)
	got := takeRDPHostEnv()
	if got != entry {
		t.Fatalf("took %q", got)
	}
	if v, ok := os.LookupEnv(rdp.EnvHost); ok {
		t.Errorf("still in the environment, for every program the daemon runs: %q", v)
	}

	old := rdpHostEnv
	t.Cleanup(func() { rdpHostEnv = old })
	rdpHostEnv = got
	if _, ok := rdpHost().(*rdp.Client); !ok {
		t.Errorf("the daemon's host is %T, not the window's API", rdpHost())
	}
	env := rdpSuccessorEnv()
	if len(env) != 1 || env[0] != rdp.EnvHost+"="+entry {
		t.Errorf("a successor gets %q", env)
	}

	// Not behind a window: no host, and nothing handed on.
	rdpHostEnv = ""
	if h := rdpHost(); h != nil {
		t.Errorf("a host from nowhere: %T", h)
	}
	if env := rdpSuccessorEnv(); env != nil {
		t.Errorf("a successor gets %q", env)
	}
	// A value that is not one is ignored rather than dialled.
	rdpHostEnv = "127.0.0.1:1 " + strings.Repeat("x", 8)
	if h := rdpHost(); h != nil {
		t.Errorf("a host from a malformed entry: %T", h)
	}
}
