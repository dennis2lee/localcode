package browser

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// A page that opens dialogs in a loop, in a tab the model is not using,
// keeps the newest few and a count. It kept them all, and handed them all
// to the model's next action.
func TestATabRemembersTheNewestDialogs(t *testing.T) {
	tab := &Tab{}
	if d := tab.TakeDialogs(); len(d) != 0 {
		t.Fatalf("a tab with none gave %q", d)
	}
	tab.noteDialog("alert", "hello")
	if d := tab.TakeDialogs(); len(d) != 1 || d[0] != "alert: hello" {
		t.Fatalf("one dialog: %q", d)
	}

	for i := range keepDialogs {
		tab.noteDialog("alert", fmt.Sprint(i))
	}
	if d := tab.TakeDialogs(); len(d) != keepDialogs || d[0] != "alert: 0" {
		t.Fatalf("as many as are kept: %d, first %q", len(d), d[0])
	}

	for i := range 1000 {
		tab.noteDialog("confirm", fmt.Sprint(i))
	}
	d := tab.TakeDialogs()
	if len(d) != keepDialogs+1 || d[0] != "980 earlier ones" || d[1] != "confirm: 980" || d[keepDialogs] != "confirm: 999" {
		t.Fatalf("a loop of them: %d, %q ... %q", len(d), d[:2], d[len(d)-1])
	}
	if d := tab.TakeDialogs(); len(d) != 0 {
		t.Fatalf("taken twice: %q", d)
	}

	tab.noteDialog("alert", strings.Repeat("가", dialogText+1))
	if d := tab.TakeDialogs(); !utf8.ValidString(d[0]) || d[0] != "alert: "+strings.Repeat("가", dialogText)+"…" {
		t.Errorf("a long message came back as %d bytes", len(d[0]))
	}
}
