//go:build gui

package gui

import "strings"

// The right-click menu's Translate item, on Windows (translatemenu_darwin.go
// has the macOS one).
//
// WebView2 draws the window's right-click menu itself, and tells the host
// before it does (ICoreWebView2_11::ContextMenuRequested), with the items
// it is about to show and what was clicked. When text is selected, the
// window adds an item of its own after Copy, and when it is chosen hands
// the selection to the page (window.lcTranslateSelection), which shows
// the translation (internal/daemon/static/js/translate.js). The menu is
// otherwise WebView2's, More tools included.
//
// The pinned webview_go ships WebView2.h of SDK 1.0.1150.38, which is
// older than the menu's interfaces (1.0.1185). So the numbers below are of
// two kinds. The first method of ICoreWebView2_11 and of
// ICoreWebView2Environment9 comes after every method of the interface
// each extends, and those are in the header: translatemenu_test.go counts
// them. The menu's own interfaces are not, and their slots and IIDs are
// as two independent bindings of the current header have them (wails'
// go-webview2 and twgh/xcgui, read 2026-12-02); a run on Windows reads a
// real menu through them (gui-menu-e2e.yml).
const (
	// ICoreWebView2_2::get_Environment
	slotWebView2GetEnvironment = 67
	// ICoreWebView2_11: the 99 methods of ICoreWebView2_10 (IUnknown's
	// three included), CallDevToolsProtocolMethodForSession, then this.
	slotWebView11AddContextMenuRequested = 100
	// ICoreWebView2Environment9: the 19 methods of Environment8, then this.
	slotEnvironment9CreateContextMenuItem = 19

	// ICoreWebView2ContextMenuRequestedEventArgs
	slotMenuArgsGetMenuItems = 3
	slotMenuArgsGetTarget    = 4
	slotMenuArgsGetLocation  = 5
	// ICoreWebView2ContextMenuTarget
	slotMenuTargetGetHasSelection  = 14
	slotMenuTargetGetSelectionText = 15
	// ICoreWebView2ContextMenuItemCollection
	slotMenuItemsGetCount           = 3
	slotMenuItemsGetValueAtIndex    = 4
	slotMenuItemsInsertValueAtIndex = 6
	// ICoreWebView2ContextMenuItem
	slotMenuItemGetName               = 3
	slotMenuItemGetLabel              = 4
	slotMenuItemAddCustomItemSelected = 14
	// COREWEBVIEW2_CONTEXT_MENU_ITEM_KIND_COMMAND
	menuItemKindCommand = 0

	iidWebView2_2         = "{9E8F0CF8-E670-4B5E-B2BC-73E061E3184C}"
	iidWebView2_11        = "{0BE78E56-C193-4051-B943-23B460C08BDB}"
	iidEnvironment9       = "{F06F41BF-4B5A-49D8-B9F6-FA16CD29F274}"
	contextMenuHandlerIID = "{04D3FE1D-AB87-42FB-A898-DA241D35B63C}"
	customItemHandlerIID  = "{49E1D0BC-FE9E-4481-B7C2-32324AA21998}"
)

// translateLabel is the item's text: the language it translates into, as
// the settings name it.
func translateLabel(target string) string {
	target = strings.TrimSpace(target)
	if target == "" {
		return "Translate"
	}
	return "Translate to " + target
}

// translateInsertAt is where the item goes in a menu whose items have the
// names given: right after Copy, with what is done to a selection, or
// first when the menu has no Copy.
func translateInsertAt(names []string) int {
	for i, n := range names {
		if strings.EqualFold(n, "copy") {
			return i + 1
		}
	}
	return 0
}
