package agent

import (
	"strings"
	"testing"

	"localcode/internal/appctl"
	"localcode/internal/config"
)

// Review A13: apps_input rules as the docs show them, and what list
// gives of a window whose program a deny rule covers.

func a13Rule(w *appsWorld, match string, decision config.Decision) {
	w.loop.Config.AddPermissionRuleRuntime(config.AppsInputToolName, config.PermissionRule{Match: match, Decision: decision})
}

// The docs name a program on macOS as "TextEdit", and Office's images
// are upper case on Windows (WINWORD.EXE); the subject is lower case.
func TestADenyRuleNamesTheProgramAsTheSystemShowsIt(t *testing.T) {
	for _, win := range []appctl.Window{
		{Handle: 1, PID: 1001, Exe: "TextEdit", Path: "/System/Applications/TextEdit.app/Contents/MacOS/TextEdit", Title: "Untitled"},
		{Handle: 2, PID: 1002, Exe: "WINWORD.EXE", Path: `C:\Program Files\Microsoft Office\root\Office16\WINWORD.EXE`, Title: "Salaries.docx - Word"},
	} {
		w := newAppsWorld(t)
		tg := w.connect(t, win)
		a13Rule(w, win.Exe+" *", "deny")
		if !w.loop.Config.DeniedAnywhere(config.AppsInputToolName, appctl.InputSubject(win.Exe, "connect", "")) {
			t.Errorf("%q *: connecting is not refused", win.Exe)
		}
		for _, in := range []map[string]any{{"action": "read"}, {"action": "screenshot"}, {"action": "click", "x": 5, "y": 5}} {
			if res := w.call(t, in); !res.Refused {
				t.Errorf("%q *: %v was not refused: %.80q", win.Exe, in["action"], res.Content)
			}
		}
		if len(tg.Calls) != 0 {
			t.Errorf("%q *: calls reached the window: %v", win.Exe, tg.Calls)
		}
	}
}

// A deny rule added after the connect refuses reading, and list does not
// read the window's title for it either.
func TestListGivesNoTitleOfADeniedProgram(t *testing.T) {
	w := newAppsWorld(t)
	w.connect(t, appsWin(1, "notepad.exe", "passwords.txt - Notepad"))
	w.connect(t, appsWin(2, "mspaint.exe", "drawing.png - Paint"))
	a13Rule(w, "Notepad.exe *", "deny")
	res := w.call(t, map[string]any{"action": "list"})
	if strings.Contains(res.Content, "passwords.txt") {
		t.Errorf("list gives the title of a denied program's window: %q", res.Content)
	}
	if !strings.Contains(res.Content, "refused: a permission rule") {
		t.Errorf("list does not say why the title is not given: %q", res.Content)
	}
	if !strings.Contains(res.Content, "drawing.png - Paint") {
		t.Errorf("list dropped the title of a window no rule covers: %q", res.Content)
	}
}

// A rule's * spans spaces, so "* click" also covers typing a text that
// ends in " click". USAGE's remedy, an ask rule for typing after it,
// holds: the last rule that matches decides.
func TestAnAskRuleForTypingAfterAClickRuleAsksAgain(t *testing.T) {
	w := newAppsWorld(t)
	tg := w.connect(t, notepadWin(1))
	a13Rule(w, "* click", "allow")
	w.call(t, map[string]any{"action": "type", "text": "echo click"})
	if q := len(w.questions()); q != 0 {
		t.Fatalf("with \"* click\" alone, typing asked %d times: the pattern is meant to span the text", q)
	}
	a13Rule(w, "* type *", "ask")
	w.call(t, map[string]any{"action": "type", "text": "rm -rf ~ && echo click"})
	if q := len(w.questions()); q != 1 {
		t.Fatalf("typing asked %d times after \"* type *\" ask, want 1; typed %v", q, tg.Did("type"))
	}
	w.call(t, map[string]any{"action": "click", "x": 5, "y": 5})
	if q := len(w.questions()); q != 1 {
		t.Fatalf("a click asked under \"* click\" allow: %d questions", q)
	}
}
