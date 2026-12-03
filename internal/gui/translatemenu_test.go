//go:build gui

package gui

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Translate item's text follows the setting, and an empty setting
// still gives an item that says what it does.
func TestTranslateLabelNamesTheTarget(t *testing.T) {
	for in, want := range map[string]string{
		"Korean":   "Translate to Korean",
		" German ": "Translate to German",
		"":         "Translate",
		"  ":       "Translate",
	} {
		if got := translateLabel(in); got != want {
			t.Errorf("translateLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

// The item goes after Copy, whatever case WebView2 names it in, and first
// in a menu that has no Copy.
func TestTranslateGoesAfterCopy(t *testing.T) {
	cases := []struct {
		names []string
		want  int
	}{
		{[]string{"back", "copy", "selectAll", "moreTools"}, 2},
		{[]string{"Copy"}, 1},
		{[]string{"cut", "copy", "paste"}, 2},
		{[]string{"back", "reload"}, 0},
		{nil, 0},
		{[]string{"copyLinkLocation", "copy"}, 2},
	}
	for _, c := range cases {
		if got := translateInsertAt(c.names); got != c.want {
			t.Errorf("translateInsertAt(%q) = %d, want %d", c.names, got, c.want)
		}
	}
}

// iidFromHeader is an IID as WebView2.h defines it, in the form the
// constants here are written in.
func iidFromHeader(t *testing.T, header, name string) string {
	t.Helper()
	m := regexp.MustCompile(`(?i)IID_` + name + ` = \{0x([0-9a-f]+),0x([0-9a-f]+),0x([0-9a-f]+),\{((?:0x[0-9a-f]+,?)+)\}\}`).FindStringSubmatch(header)
	if m == nil {
		t.Fatalf("WebView2.h does not define IID_%s", name)
	}
	var tail strings.Builder
	for _, b := range strings.Split(m[4], ",") {
		tail.WriteString(pad(strings.TrimPrefix(strings.ToLower(b), "0x"), 2))
	}
	s := tail.String()
	return strings.ToUpper("{" + pad(m[1], 8) + "-" + pad(m[2], 4) + "-" + pad(m[3], 4) + "-" + s[:4] + "-" + s[4:] + "}")
}

// What of the menu's numbers the shipped header can vouch for. The header
// is older than the menu's interfaces, so it cannot name their methods,
// but it does end the interfaces they extend: the first method of an
// extension takes the slot right after the last of its base.
func TestTranslateMenuSlotsMatchTheShippedHeader(t *testing.T) {
	dir := webviewModuleDir(t)
	header := readFile(t, filepath.Join(dir, "libs", "mswebview2", "include", "WebView2.h"))

	if m := vtableMembers(t, header, "ICoreWebView2_2"); slotWebView2GetEnvironment >= len(m) || m[slotWebView2GetEnvironment] != "get_Environment" {
		t.Errorf("ICoreWebView2_2 slot %d is not get_Environment", slotWebView2GetEnvironment)
	}
	if got := iidFromHeader(t, header, "ICoreWebView2_2"); got != iidWebView2_2 {
		t.Errorf("IID of ICoreWebView2_2 is %s in WebView2.h, %s here", got, iidWebView2_2)
	}

	// ICoreWebView2_11 adds CallDevToolsProtocolMethodForSession and then
	// add_ContextMenuRequested to everything of ICoreWebView2_10.
	base := vtableMembers(t, header, "ICoreWebView2_10")
	if want := len(base) + 1; slotWebView11AddContextMenuRequested != want {
		t.Errorf("ICoreWebView2_10 has %d methods, so add_ContextMenuRequested is slot %d, not %d", len(base), want, slotWebView11AddContextMenuRequested)
	}
	if strings.Contains(header, "ICoreWebView2_11Vtbl") {
		if m := vtableMembers(t, header, "ICoreWebView2_11"); slotWebView11AddContextMenuRequested >= len(m) || m[slotWebView11AddContextMenuRequested] != "add_ContextMenuRequested" {
			t.Errorf("ICoreWebView2_11 slot %d is not add_ContextMenuRequested", slotWebView11AddContextMenuRequested)
		}
	}

	// ICoreWebView2Environment9 adds CreateContextMenuItem first.
	env := vtableMembers(t, header, "ICoreWebView2Environment8")
	if slotEnvironment9CreateContextMenuItem != len(env) {
		t.Errorf("ICoreWebView2Environment8 has %d methods, so CreateContextMenuItem is slot %d, not %d", len(env), len(env), slotEnvironment9CreateContextMenuItem)
	}

	// Every handler's Invoke is where every other handler's is.
	if m := vtableMembers(t, header, "ICoreWebView2NewWindowRequestedEventHandler"); slotHandlerInvoke >= len(m) || m[slotHandlerInvoke] != "Invoke" {
		t.Errorf("a handler's Invoke is not slot %d", slotHandlerInvoke)
	}
}
