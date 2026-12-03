//go:build gui && windows

package gui

import (
	"encoding/json"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	webview "github.com/webview/webview_go"
	"golang.org/x/sys/windows"
)

// The Windows half of translatemenu.go. Every call here is made on the
// window's thread: WebView2 calls the handlers there, and the page's
// binding runs there too, so the state below needs no lock.

var (
	// menuEval runs script in the page.
	menuEval func(string)
	// menuLabel is the item's text, which the page sets as the setting
	// changes (lcSetTranslateTarget).
	menuLabel = translateLabel("")
	// menuEnv makes the item: the environment as ICoreWebView2Environment9.
	menuEnv uintptr
	// menuPending is what the menu on screen was opened on, for the item
	// to hand the page when it is chosen.
	menuPending struct {
		text string
		x, y int32
	}
	// menuSeen is what the last menu held, for the window's own tests.
	menuSeen struct {
		names    []string
		inserted int
	}

	contextMenuTable   [4]uintptr
	contextMenuHandler = comObject{table: &contextMenuTable}
	customItemTable    [4]uintptr
	customItemHandler  = comObject{table: &customItemTable}

	iidContextMenuSink = mustGUID(contextMenuHandlerIID)
	iidCustomItemSink  = mustGUID(customItemHandlerIID)
)

func init() {
	sinkQI := func(own windows.GUID) uintptr {
		return syscall.NewCallback(func(this, riid, out uintptr) uintptr {
			if out == 0 {
				return eInvalidArg
			}
			if riid != 0 {
				id := (*windows.GUID)(unsafe.Pointer(riid))
				if *id == iidIUnknown || *id == own {
					*(*uintptr)(unsafe.Pointer(out)) = this
					return 0
				}
			}
			*(*uintptr)(unsafe.Pointer(out)) = 0
			return eNoInterface
		})
	}
	contextMenuTable[0] = sinkQI(iidContextMenuSink)
	contextMenuTable[1] = syscall.NewCallback(sinkAddRef)
	contextMenuTable[2] = syscall.NewCallback(sinkRelease)
	contextMenuTable[slotHandlerInvoke] = syscall.NewCallback(menuRequested)
	customItemTable[0] = sinkQI(iidCustomItemSink)
	customItemTable[1] = syscall.NewCallback(sinkAddRef)
	customItemTable[2] = syscall.NewCallback(sinkRelease)
	customItemTable[slotHandlerInvoke] = syscall.NewCallback(menuChosen)
}

func comQI(obj uintptr, iid string) (uintptr, bool) {
	id := mustGUID(iid)
	var out uintptr
	if hr := comCall(obj, 0, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&out))); failed(hr) || out == 0 {
		return 0, false
	}
	return out, true
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

// takeString is a string WebView2 allocated, freed once read.
func takeString(p *uint16) string {
	if p == nil {
		return ""
	}
	s := windows.UTF16PtrToString(p)
	windows.CoTaskMemFree(unsafe.Pointer(p))
	return s
}

// installTranslateMenu adds the Translate item to w's right-click menu.
// Best effort: a WebView2 too old for the menu's interfaces (before
// runtime 95) keeps its menu as it is, and frameLog says why.
func installTranslateMenu(w webview.WebView) {
	handle, ok := webviewHandle(w)
	if !ok {
		frameLog("translate menu: cannot reach the webview handle (%T)", w)
		return
	}
	controller := browserController(handle)
	if controller == 0 {
		frameLog("translate menu: the webview has no browser controller")
		return
	}
	var core uintptr
	if hr := comCall(controller, slotControllerGetCoreWebView2, uintptr(unsafe.Pointer(&core))); failed(hr) || core == 0 {
		frameLog("translate menu: get_CoreWebView2 failed (hr=%#x)", uint32(hr))
		return
	}
	// Only asked for the two interfaces below, which hold references of
	// their own.
	defer comRelease(core)
	core11, ok := comQI(core, iidWebView2_11)
	if !ok {
		frameLog("translate menu: this WebView2 has no ICoreWebView2_11; the menu stays as it is")
		return
	}
	core2, ok := comQI(core, iidWebView2_2)
	if !ok {
		comRelease(core11)
		frameLog("translate menu: this WebView2 has no ICoreWebView2_2")
		return
	}
	var env uintptr
	hr := comCall(core2, slotWebView2GetEnvironment, uintptr(unsafe.Pointer(&env)))
	comRelease(core2)
	if failed(hr) || env == 0 {
		comRelease(core11)
		frameLog("translate menu: get_Environment failed (hr=%#x)", uint32(hr))
		return
	}
	env9, ok := comQI(env, iidEnvironment9)
	comRelease(env)
	if !ok {
		comRelease(core11)
		frameLog("translate menu: the environment has no ICoreWebView2Environment9")
		return
	}
	var token int64
	if hr := comCall(core11, slotWebView11AddContextMenuRequested, uintptr(unsafe.Pointer(&contextMenuHandler)), uintptr(unsafe.Pointer(&token))); failed(hr) {
		comRelease(env9)
		comRelease(core11)
		frameLog("translate menu: add_ContextMenuRequested failed (hr=%#x)", uint32(hr))
		return
	}
	// The handler is registered; the webview keeps what it needs of
	// core11. env9 is kept for as long as the window lives, to make the
	// item with.
	comRelease(core11)
	menuEnv = env9
	menuEval = func(js string) { w.Eval(js) }
	// The page says which language its setting names, for the item's text.
	_ = w.Bind("lcSetTranslateTarget", func(target string) error {
		menuLabel = translateLabel(target)
		return nil
	})
	frameLog("translate menu installed")
}

// menuRequested is ContextMenuRequested: WebView2 about to show its menu.
// With text selected, the item goes in after Copy. Nothing else of the
// menu is touched, and a step that fails leaves it as WebView2 made it.
func menuRequested(this, sender, args uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			frameLog("translate menu: %v", r)
			ret = 0
		}
	}()
	var target uintptr
	if hr := comCall(args, slotMenuArgsGetTarget, uintptr(unsafe.Pointer(&target))); failed(hr) || target == 0 {
		return 0
	}
	defer comRelease(target)
	var has int32
	if hr := comCall(target, slotMenuTargetGetHasSelection, uintptr(unsafe.Pointer(&has))); failed(hr) || has == 0 {
		return 0
	}
	var sel *uint16
	if hr := comCall(target, slotMenuTargetGetSelectionText, uintptr(unsafe.Pointer(&sel))); failed(hr) {
		return 0
	}
	text := takeString(sel)
	if strings.TrimSpace(text) == "" {
		return 0
	}
	var pt struct{ x, y int32 }
	comCall(args, slotMenuArgsGetLocation, uintptr(unsafe.Pointer(&pt)))
	var items uintptr
	if hr := comCall(args, slotMenuArgsGetMenuItems, uintptr(unsafe.Pointer(&items))); failed(hr) || items == 0 {
		return 0
	}
	defer comRelease(items)
	var count uint32
	if hr := comCall(items, slotMenuItemsGetCount, uintptr(unsafe.Pointer(&count))); failed(hr) {
		return 0
	}
	names := make([]string, 0, count)
	for i := uint32(0); i < count; i++ {
		var item uintptr
		if hr := comCall(items, slotMenuItemsGetValueAtIndex, uintptr(i), uintptr(unsafe.Pointer(&item))); failed(hr) || item == 0 {
			names = append(names, "")
			continue
		}
		var name *uint16
		comCall(item, slotMenuItemGetName, uintptr(unsafe.Pointer(&name)))
		names = append(names, takeString(name))
		comRelease(item)
	}
	at := translateInsertAt(names)
	label, err := windows.UTF16PtrFromString(menuLabel)
	if err != nil || menuEnv == 0 {
		return 0
	}
	var item uintptr
	if hr := comCall(menuEnv, slotEnvironment9CreateContextMenuItem, uintptr(unsafe.Pointer(label)), 0, menuItemKindCommand, uintptr(unsafe.Pointer(&item))); failed(hr) || item == 0 {
		frameLog("translate menu: CreateContextMenuItem failed (hr=%#x)", uint32(hr))
		return 0
	}
	defer comRelease(item)
	var token int64
	if hr := comCall(item, slotMenuItemAddCustomItemSelected, uintptr(unsafe.Pointer(&customItemHandler)), uintptr(unsafe.Pointer(&token))); failed(hr) {
		frameLog("translate menu: add_CustomItemSelected failed (hr=%#x)", uint32(hr))
		return 0
	}
	if hr := comCall(items, slotMenuItemsInsertValueAtIndex, uintptr(at), item); failed(hr) {
		frameLog("translate menu: InsertValueAtIndex failed (hr=%#x)", uint32(hr))
		return 0
	}
	menuPending.text, menuPending.x, menuPending.y = text, pt.x, pt.y
	menuSeen.names, menuSeen.inserted = names, at
	return 0
}

// menuChosen is the item chosen: the selection goes to the page, which
// translates it beside where it was. The point is where the menu was
// opened, in the window's pixels; the page reads it in its own.
func menuChosen(this, sender, args uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			frameLog("translate menu: %v", r)
			ret = 0
		}
	}()
	text, err := json.Marshal(menuPending.text)
	if err != nil || menuEval == nil {
		return 0
	}
	menuEval(fmt.Sprintf("window.lcTranslateSelection && window.lcTranslateSelection(%s, %d, %d, true)", text, menuPending.x, menuPending.y))
	return 0
}
