//go:build gui && darwin

package gui

import (
	"strings"
	"testing"
)

// The macOS item goes into WebKit's menu after Copy, only when Copy is
// there and enabled (something is selected), once, and chosen, runs the
// page's hook. A menu without a selection is left as WebKit made it.
func TestTranslateMenuItemOnMacOS(t *testing.T) {
	setTranslateTitle(translateLabel("Korean"))
	defer setTranslateTitle(translateLabel(""))

	at, title, ran := translateMenuProbe(
		[]string{"WKMenuItemIdentifierLookUp", "", "WKMenuItemIdentifierCopy", "WKMenuItemIdentifierShareMenu"},
		[]bool{true, true, true, true})
	if at != 3 {
		t.Errorf("the item went in at %d, want 3: right after Copy", at)
	}
	if title != "Translate to Korean" {
		t.Errorf("the item reads %q", title)
	}
	if ran != translateChosenScript || !strings.Contains(ran, "window.lcTranslateMenuChosen") {
		t.Errorf("choosing the item ran %q", ran)
	}

	for _, c := range []struct {
		name    string
		ids     []string
		enabled []bool
	}{
		// WebKit gives Cut no identifier of its own.
		{"Copy disabled: a text box with nothing selected", []string{"", "WKMenuItemIdentifierCopy", "WKMenuItemIdentifierPaste"}, []bool{false, false, true}},
		{"no Copy: a right click on nothing", []string{"WKMenuItemIdentifierReload", "WKMenuItemIdentifierInspectElement"}, []bool{true, true}},
		{"an item titled like Copy is not WebKit's Copy", []string{"", ""}, []bool{true, true}},
	} {
		if at, _, _ := translateMenuProbe(c.ids, c.enabled); at != -1 {
			t.Errorf("%s: the item went in at %d", c.name, at)
		}
	}
}
