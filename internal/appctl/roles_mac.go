package appctl

// macOS Accessibility roles as the control types a read shows, and what
// an element can do, decided here so every platform tests it. The model
// sees the same role names on every platform (Button, Edit, ListItem),
// and the shared read rules (collapses, repeatsParent) apply unchanged.

// macRoles are AXRole values and their control types.
var macRoles = map[string]int32{
	"AXButton":             50000,
	"AXMenuButton":         50000,
	"AXColorWell":          50000,
	"AXDisclosureTriangle": 50000,
	"AXCheckBox":           50002,
	"AXComboBox":           50003,
	"AXPopUpButton":        50003,
	"AXTextField":          50004,
	"AXTextArea":           50004,
	"AXDateField":          50004,
	"AXTimeField":          50004,
	"AXLink":               50005,
	"AXImage":              50006,
	"AXRow":                50007,
	"AXList":               50008,
	"AXMenu":               50009,
	"AXMenuBar":            50010,
	"AXMenuItem":           50011,
	"AXMenuBarItem":        50011,
	"AXProgressIndicator":  50012,
	"AXBusyIndicator":      50012,
	"AXLevelIndicator":     50012,
	"AXRelevanceIndicator": 50012,
	"AXRadioButton":        50013,
	"AXScrollBar":          50014,
	"AXSlider":             50015,
	"AXIncrementor":        50016,
	"AXStepper":            50016,
	"AXTabGroup":           50018,
	"AXStaticText":         50020,
	"AXHeading":            50020,
	"AXToolbar":            50021,
	"AXHelpTag":            50022,
	"AXOutline":            50023,
	"AXGroup":              50026,
	"AXRadioGroup":         50026,
	"AXCell":               50026,
	"AXColumn":             50026,
	"AXSplitter":           50027,
	"AXValueIndicator":     50027,
	"AXHandle":             50027,
	"AXGrowArea":           50027,
	"AXGrid":               50028,
	"AXWebArea":            50030,
	"AXWindow":             50032,
	"AXSheet":              50032,
	"AXDrawer":             50033,
	"AXPopover":            50033,
	"AXSplitGroup":         50033,
	"AXScrollArea":         50033,
	"AXLayoutArea":         50033,
	"AXMatte":              50033,
	"AXRuler":              50033,
	"AXBrowser":            50033,
	"AXTable":              50036,
}

// MacControlType is the control type a read shows for an element with
// this AXRole and AXSubrole: Custom for a role this table does not know.
func MacControlType(role, subrole string) int32 {
	switch subrole {
	case "AXTabButton":
		return 50019 // TabItem
	case "AXOutlineRow":
		return 50024 // TreeItem
	case "AXTableRow":
		return 50029 // DataItem
	case "AXSwitch", "AXToggle":
		return 50002 // CheckBox
	case "AXSearchField", "AXSecureTextField":
		return ctEdit
	}
	if ct, ok := macRoles[role]; ok {
		return ct
	}
	return 50025 // Custom
}

// MacElement is what a read learned of one element that decides what it
// can do.
type MacElement struct {
	Role, Subrole string
	// Actions are its AXActionNames.
	Actions []string
	// ValueSettable, SelectedSettable, ExpandSettable: AXValue,
	// AXSelected, and AXExpanded or AXDisclosing can be set.
	ValueSettable, SelectedSettable, ExpandSettable bool
	// HasText: it holds text a text read returns (a field, a text area,
	// a page).
	HasText bool
}

// MacCan lists what an element can do, in the words of Node.Can.
func MacCan(e MacElement) []string {
	has := func(name string) bool {
		for _, a := range e.Actions {
			if a == name {
				return true
			}
		}
		return false
	}
	var can []string
	add := func(s string) {
		for _, c := range can {
			if c == s {
				return
			}
		}
		can = append(can, s)
	}
	ct := MacControlType(e.Role, e.Subrole)
	press := has("AXPress") || has("AXConfirm")
	switch {
	case ct == 50002 && press: // CheckBox, switch
		add("toggle")
	case (ct == 50013 || ct == 50019) && press: // RadioButton, TabItem
		add("select")
	case e.Role == "AXDisclosureTriangle" && press:
		add("expand")
		add("collapse")
	case press:
		add("invoke")
	}
	if has("AXPick") {
		add("select")
	}
	if e.SelectedSettable {
		add("select")
	}
	if e.ExpandSettable {
		add("expand")
		add("collapse")
	}
	if has("AXShowMenu") && (ct == 50003 || e.Role == "AXMenuBarItem" || e.Role == "AXMenuItem") {
		add("expand")
	}
	if e.ValueSettable && e.Subrole != "AXSecureTextField" {
		add("set_value")
	}
	if e.Role == "AXScrollArea" {
		add("scroll")
	}
	if e.HasText && e.Subrole != "AXSecureTextField" {
		add("text")
	}
	return can
}

// MacHasText reports whether an element of this role holds text a text
// read returns.
func MacHasText(role string) bool {
	switch role {
	case "AXTextField", "AXTextArea", "AXStaticText", "AXWebArea", "AXComboBox":
		return true
	}
	return false
}
