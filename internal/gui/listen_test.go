//go:build gui

package gui

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The window loads its page from an address its socket answers: a
// wildcard bind on 127.0.0.1, an address of one interface on itself.
func TestWindowOriginIsAnAddressTheSocketAnswers(t *testing.T) {
	for bound, want := range map[string]string{
		"127.0.0.1:51678":    "http://127.0.0.1:51678",
		"0.0.0.0:4096":       "http://127.0.0.1:4096",
		"[::]:4096":          "http://127.0.0.1:4096",
		":4096":              "http://127.0.0.1:4096",
		"192.168.1.20:4096":  "http://192.168.1.20:4096",
		"[fe80::1%en0]:4096": "http://[fe80::1%en0]:4096",
		"[2001:db8::7]:4096": "http://[2001:db8::7]:4096",
	} {
		if got := windowOrigin(bound); got != want {
			t.Errorf("windowOrigin(%q) = %q, want %q", bound, got, want)
		}
	}
}

// An address somebody set is bound or refused, never swapped for another,
// and never written down as the remembered loopback port.
func TestBindWindowKeepsTheAddressItWasGiven(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	portFile := filepath.Join(home, ".localcode", "window-port")

	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if lns, _, err := bindWindow(held.Addr().String()); err == nil {
		closeAll(lns)
		t.Fatalf("bound %s although it is taken", held.Addr())
	} else if !strings.Contains(err.Error(), held.Addr().String()) {
		t.Errorf("the error does not name the address: %v", err)
	}

	lns, origin, err := bindWindow("0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(lns[0].Addr().String())
	closeAll(lns)
	if origin != "http://127.0.0.1:"+port {
		t.Errorf("origin %q for a wildcard bind on port %s", origin, port)
	}
	if _, err := os.Stat(portFile); !os.IsNotExist(err) {
		t.Errorf("a set address was remembered as the window's port: %v", err)
	}

	lns, origin, err = bindWindow("")
	if err != nil {
		t.Fatal(err)
	}
	closeAll(lns)
	data, err := os.ReadFile(portFile)
	if err != nil {
		t.Fatalf("the window's own port was not remembered: %v", err)
	}
	if !strings.HasPrefix(origin, "http://127.0.0.1:") || !strings.HasSuffix(origin, ":"+string(data)) {
		t.Errorf("origin %q, remembered port %q", origin, data)
	}
}

// A wildcard address holds 127.0.0.1 on its port as well, where the window
// loads its page, so no other program can take this computer's
// connections to it. One that already has that address stops the window.
func TestAWildcardWindowHoldsItsLoopbackAddress(t *testing.T) {
	lns, origin, err := bindWindow("0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(lns[0].Addr().String())
	if origin != "http://127.0.0.1:"+port {
		t.Errorf("origin %q", origin)
	}
	if other, err := net.Listen("tcp", "127.0.0.1:"+port); err == nil {
		other.Close()
		t.Errorf("another program could bind 127.0.0.1:%s beside the window", port)
	}
	closeAll(lns)

	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	_, port, _ = net.SplitHostPort(held.Addr().String())
	if lns, _, err := bindWindow("0.0.0.0:" + port); err == nil {
		closeAll(lns)
		t.Fatalf("the window started with 127.0.0.1:%s held by another program", port)
	} else if !strings.Contains(err.Error(), "0.0.0.0:"+port) {
		t.Errorf("the error does not name the address: %v", err)
	}

	// An address of one interface is that address alone.
	lns, origin, err = bindWindow("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer closeAll(lns)
	if len(lns) != 1 || !strings.HasPrefix(origin, "http://127.0.0.1:") {
		t.Errorf("%d listeners, origin %q", len(lns), origin)
	}
}

func closeAll(lns []net.Listener) {
	for _, ln := range lns {
		ln.Close()
	}
}
