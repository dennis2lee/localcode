package appctl

import "testing"

func TestRoleNamesAndMatching(t *testing.T) {
	if RoleName(50000) != "Button" || RoleName(50040) != "AppBar" || RoleName(50030) != "Document" {
		t.Error("the control type table is off")
	}
	if len(controlTypes) != 41 {
		t.Errorf("%d control types, want UIA's 41 (50000 to 50040)", len(controlTypes))
	}
	for id := int32(50000); id <= 50040; id++ {
		if _, ok := controlTypes[id]; !ok {
			t.Errorf("control type %d has no name", id)
		}
	}
	if RoleName(99999) != "Control(99999)" {
		t.Errorf("unknown: %q", RoleName(99999))
	}
	if !RoleMatches(50000, "button") || !RoleMatches(50000, "") || RoleMatches(50000, "Edit") {
		t.Error("RoleMatches")
	}
}

func TestReadShapingRules(t *testing.T) {
	if !collapses(ctGroup, "", 1) || !collapses(ctPane, "  ", 1) {
		t.Error("an unnamed single-child group or pane does not collapse")
	}
	if collapses(ctGroup, "Toolbar", 1) || collapses(ctGroup, "", 2) || collapses(ctEdit, "", 1) {
		t.Error("a named, multi-child or non-layout node collapses")
	}
	if !repeatsParent(ctText, "Send", "Send") || repeatsParent(ctText, "Send", "Cancel") ||
		repeatsParent(ctEdit, "Send", "Send") || repeatsParent(ctText, "", "") {
		t.Error("repeatsParent")
	}
}

// An element keeps its id while it exists; ids are never reused; the
// table owns and drops what it holds.
func TestElementIDsAreStableAndOwnTheirPayload(t *testing.T) {
	var dropped []int
	m := newElementIDs(3, func(v int) { dropped = append(dropped, v) })
	a := m.name(runtimeKey([]int32{42, 1, 7}), "OK", 50000, 1)
	b := m.name(runtimeKey([]int32{42, 1, 8}), "Cancel", 50000, 2)
	if a == "" || b == "" || a == b {
		t.Fatalf("ids %q %q", a, b)
	}
	// The same element read again keeps its id; the old payload goes.
	if again := m.name(runtimeKey([]int32{42, 1, 7}), "OK", 50000, 3); again != a {
		t.Errorf("the same element got %q, had %q", again, a)
	}
	if len(dropped) != 1 || dropped[0] != 1 {
		t.Errorf("dropped %v, want [1]", dropped)
	}
	if e := m.get(a); e == nil || e.el != 3 || !e.still("OK", 50000) || e.still("OK", 50004) || e.still("Okay", 50000) {
		t.Errorf("entry %+v", e)
	}
	// No runtime id: no id, and the payload is dropped at once.
	if id := m.name("", "x", 50020, 9); id != "" {
		t.Errorf("an element without a runtime id got %q", id)
	}
	if dropped[len(dropped)-1] != 9 {
		t.Errorf("the unnamed element was not dropped: %v", dropped)
	}
	// Past the bound, the oldest goes.
	c := m.name("k3", "c", 1, 4)
	d := m.name("k4", "d", 1, 5)
	if m.get(a) != nil {
		t.Errorf("the oldest id %s survived past the bound", a)
	}
	if m.get(b) == nil || m.get(c) == nil || m.get(d) == nil {
		t.Error("a newer id was evicted")
	}
	m.forget(b)
	if m.get(b) != nil {
		t.Error("a forgotten id is still there")
	}
	m.clear()
	if m.get(c) != nil || m.get(d) != nil {
		t.Error("clear left an id")
	}
	// After clear an id from before is gone, not someone else's.
	e := m.name(runtimeKey([]int32{42, 1, 7}), "OK", 50000, 6)
	if e == a {
		t.Errorf("an id was reused: %s", e)
	}
	if m.get(a) != nil {
		t.Error("an old id names an element")
	}
}
