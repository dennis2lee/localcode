package appctl

import (
	"strconv"
	"strings"
)

// UI Automation control types by name, how a read shapes the tree, and
// the element ids a connection hands out. Pure, so every platform tests
// it; uia_windows.go feeds it what UI Automation answered.

// controlTypes are UIA_*ControlTypeId (UIAutomationClient.h) and their
// names as the model sees them.
var controlTypes = map[int32]string{
	50000: "Button", 50001: "Calendar", 50002: "CheckBox", 50003: "ComboBox",
	50004: "Edit", 50005: "Hyperlink", 50006: "Image", 50007: "ListItem",
	50008: "List", 50009: "Menu", 50010: "MenuBar", 50011: "MenuItem",
	50012: "ProgressBar", 50013: "RadioButton", 50014: "ScrollBar",
	50015: "Slider", 50016: "Spinner", 50017: "StatusBar", 50018: "Tab",
	50019: "TabItem", 50020: "Text", 50021: "ToolBar", 50022: "ToolTip",
	50023: "Tree", 50024: "TreeItem", 50025: "Custom", 50026: "Group",
	50027: "Thumb", 50028: "DataGrid", 50029: "DataItem", 50030: "Document",
	50031: "SplitButton", 50032: "Window", 50033: "Pane", 50034: "Header",
	50035: "HeaderItem", 50036: "Table", 50037: "TitleBar", 50038: "Separator",
	50039: "SemanticZoom", 50040: "AppBar",
}

const (
	ctEdit     int32 = 50004
	ctListItem int32 = 50007
	ctText     int32 = 50020
	ctGroup    int32 = 50026
	ctDocument int32 = 50030
	ctWindow   int32 = 50032
	ctPane     int32 = 50033
)

// RoleName is a control type's name, or "Control(<id>)" for one this
// table does not know.
func RoleName(ct int32) string {
	if n, ok := controlTypes[ct]; ok {
		return n
	}
	return "Control(" + strconv.Itoa(int(ct)) + ")"
}

// RoleMatches reports whether a control type answers to role as the model
// wrote it: the name without case, "" matching every type.
func RoleMatches(ct int32, role string) bool {
	role = strings.TrimSpace(role)
	return role == "" || strings.EqualFold(RoleName(ct), role)
}

// collapses reports whether a read leaves a node out and shows its one
// child in its place: an unnamed Group or Pane with exactly one child is
// layout, and a chain of them is most of a modern app's depth.
func collapses(ct int32, name string, children int) bool {
	return (ct == ctGroup || ct == ctPane) && strings.TrimSpace(name) == "" && children == 1
}

// repeatsParent reports whether a read leaves a Text node out: one that
// only says its parent's name again, as a button's label does.
func repeatsParent(ct int32, name, parentName string) bool {
	return ct == ctText && name != "" && strings.TrimSpace(name) == strings.TrimSpace(parentName)
}

// elementIDs names elements for one connection: the same element (by its
// UI Automation runtime id) keeps its id for as long as it exists, so the
// model can read, then act on "e12". Each id holds what the element was
// when it was named, so an id whose element changed underneath is told
// apart (ErrStale), and a payload: the element reference on Windows,
// released through drop when the id is forgotten.
type elementIDs[T any] struct {
	next  int
	byKey map[string]string
	byID  map[string]*elementEntry[T]
	order []string // ids, oldest first, for eviction
	max   int
	drop  func(T)
}

type elementEntry[T any] struct {
	key  string
	name string
	ct   int32
	el   T
}

func newElementIDs[T any](max int, drop func(T)) *elementIDs[T] {
	return &elementIDs[T]{byKey: map[string]string{}, byID: map[string]*elementEntry[T]{}, max: max, drop: drop}
}

// runtimeKey is a runtime id as a map key.
func runtimeKey(rid []int32) string {
	var b strings.Builder
	for i, v := range rid {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strconv.FormatInt(int64(v), 10))
	}
	return b.String()
}

// name gives the element with runtime id key its id, keeping the one it
// had. The ids table owns el from here: the previous payload of the same
// id is dropped, and so is el when the key is empty (an element with no
// runtime id cannot be named again, so it gets no id).
func (m *elementIDs[T]) name(key, name string, ct int32, el T) string {
	if key == "" {
		if m.drop != nil {
			m.drop(el)
		}
		return ""
	}
	if id, ok := m.byKey[key]; ok {
		e := m.byID[id]
		if m.drop != nil {
			m.drop(e.el)
		}
		e.el, e.name, e.ct = el, name, ct
		return id
	}
	m.next++
	id := "e" + strconv.Itoa(m.next)
	m.byKey[key] = id
	m.byID[id] = &elementEntry[T]{key: key, name: name, ct: ct, el: el}
	m.order = append(m.order, id)
	for len(m.byID) > m.max && len(m.order) > 0 {
		m.forget(m.order[0])
	}
	return id
}

// get is the entry an id names, or nil.
func (m *elementIDs[T]) get(id string) *elementEntry[T] {
	return m.byID[strings.TrimSpace(id)]
}

// forget drops one id and its payload.
func (m *elementIDs[T]) forget(id string) {
	e, ok := m.byID[id]
	if !ok {
		return
	}
	delete(m.byID, id)
	delete(m.byKey, e.key)
	for i, o := range m.order {
		if o == id {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	if m.drop != nil {
		m.drop(e.el)
	}
}

// clear drops every id and payload. Ids are never reused, so an id
// from before still reads as gone rather than naming another element.
func (m *elementIDs[T]) clear() {
	for _, id := range append([]string(nil), m.order...) {
		m.forget(id)
	}
}

// still reports whether what an element is now matches what it was when
// it was named: the same control type and name. A list row whose text
// changed is another row to the model.
func (e *elementEntry[T]) still(name string, ct int32) bool {
	return e.ct == ct && e.name == name
}
