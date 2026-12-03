//go:build gui && darwin

package gui

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <stdlib.h>

// The right-click menu's Translate item, on macOS.
//
// WebKit builds the window's right-click menu, then hands it to the web
// view's willOpenMenu:withEvent: before it is shown: the hook AppKit
// gives a view to change a menu about to open. WKWebView's own is
// replaced by one that calls it and then adds the item after Copy, when
// Copy is there and enabled: when text is selected, in the page or in a
// text box. WebKit names its items: Copy is WKMenuItemIdentifierCopy.
//
// The menu says that something is selected, not what: the page reads
// that itself as the menu opens (a contextmenu listener in
// static/js/translate.js), and the item, chosen, calls the page's
// window.lcTranslateMenuChosen. Everything here runs on the main thread:
// AppKit opens menus and calls their actions there.

static NSString *lcTranslateTitle;  // the item's text
static NSString *lcTranslateScript; // what the item runs in the page
static IMP lcWillOpenMenuNext;      // the hook this one replaced

@interface LCTranslateMenuTarget : NSObject
- (void)translateSelection:(NSMenuItem *)sender;
@end

@implementation LCTranslateMenuTarget
- (void)translateSelection:(NSMenuItem *)sender {
  id view = [sender representedObject];
  if (view != nil && lcTranslateScript != nil &&
      [view respondsToSelector:@selector(evaluateJavaScript:completionHandler:)]) {
    [view evaluateJavaScript:lcTranslateScript completionHandler:nil];
  }
}
@end

static LCTranslateMenuTarget *lcTranslateTarget;

// lcTitle is the item's text. The page sets it through a binding, which
// need not run on the main thread, so it is read and written under a lock.
static NSString *lcTitle(void) {
  @synchronized([LCTranslateMenuTarget class]) {
    return [[(lcTranslateTitle ? lcTranslateTitle : @"Translate") retain] autorelease];
  }
}

// lcTranslateInsert adds the item to menu, for view, after an enabled
// Copy. It returns where the item went, or -1 when it was not added.
static long lcTranslateInsert(NSMenu *menu, id view) {
  if (menu == nil || lcTranslateTarget == nil) return -1;
  NSArray<NSMenuItem *> *items = [menu itemArray];
  for (NSUInteger i = 0; i < [items count]; i++) {
    if ([[items[i] identifier] isEqualToString:@"LCMenuItemIdentifierTranslate"]) return -1;
  }
  for (NSUInteger i = 0; i < [items count]; i++) {
    NSMenuItem *copy = items[i];
    if (![[copy identifier] isEqualToString:@"WKMenuItemIdentifierCopy"]) continue;
    if (![copy isEnabled]) return -1;
    NSMenuItem *item = [[[NSMenuItem alloc] initWithTitle:lcTitle()
                                                   action:@selector(translateSelection:)
                                            keyEquivalent:@""] autorelease];
    [item setTarget:lcTranslateTarget];
    [item setRepresentedObject:view];
    [item setIdentifier:@"LCMenuItemIdentifierTranslate"];
    [item setEnabled:YES];
    [menu insertItem:item atIndex:i + 1];
    return (long)(i + 1);
  }
  return -1;
}

// For the window's own test: what the last menu held (its items'
// identifiers, one per line, empty for none) and where the item went;
// and, when asked, the item chosen and the menu closed once it is open.
static NSString *lcLastMenuIDs;
static long lcLastMenuAt = -1;
static int lcAutoChoose;

static void lcWillOpenMenu(id self, SEL cmd, NSMenu *menu, NSEvent *event) {
  if (lcWillOpenMenuNext != NULL) {
    ((void (*)(id, SEL, NSMenu *, NSEvent *))lcWillOpenMenuNext)(self, cmd, menu, event);
  }
  long at = lcTranslateInsert(menu, self);
  NSMutableArray<NSString *> *ids = [NSMutableArray array];
  for (NSMenuItem *it in [menu itemArray]) [ids addObject:([it identifier] ? [it identifier] : @"")];
  @synchronized([LCTranslateMenuTarget class]) {
    [lcLastMenuIDs release];
    lcLastMenuIDs = [[ids componentsJoinedByString:@"\n"] retain];
    lcLastMenuAt = at;
  }
  if (lcAutoChoose) {
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 500 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
      if (at >= 0 && at < [menu numberOfItems]) [menu performActionForItemAtIndex:at];
      [menu cancelTracking];
    });
  }
}

static char *lcLastMenu(long *at) {
  @synchronized([LCTranslateMenuTarget class]) {
    *at = lcLastMenuAt;
    return strdup(lcLastMenuIDs ? [lcLastMenuIDs UTF8String] : "");
  }
}

static void lcSetAutoChoose(int on) { lcAutoChoose = on; }

// lcRightClick presses and lets go of the right button at x, y of the
// window's web view, in its points from the top left, as AppKit hands a
// click to the window. For the window's own test.
static void lcRightClick(void *win, double x, double y) {
  NSWindow *w = (__bridge NSWindow *)win;
  NSView *v = [w contentView];
  if (w == nil || v == nil) return;
  NSPoint at = NSMakePoint(x, [v isFlipped] ? y : [v bounds].size.height - y);
  NSPoint p = [v convertPoint:at toView:nil];
  NSEventType types[] = {NSEventTypeRightMouseDown, NSEventTypeRightMouseUp};
  for (int i = 0; i < 2; i++) {
    NSEvent *e = [NSEvent mouseEventWithType:types[i]
                                    location:p
                               modifierFlags:0
                                   timestamp:[[NSProcessInfo processInfo] systemUptime]
                                windowNumber:[w windowNumber]
                                     context:nil
                                 eventNumber:0
                                  clickCount:1
                                    pressure:(i == 0 ? 1.0 : 0.0)];
    [w sendEvent:e];
  }
}

// lcInstallTranslateMenu replaces WKWebView's willOpenMenu:withEvent:,
// once. When WKWebView has no method of its own by that name, it is
// given one, so NSView's, which every other view uses, is left alone.
static int lcInstallTranslateMenu(const char *script) {
  if (lcTranslateScript != nil) return 1;
  Class cls = NSClassFromString(@"WKWebView");
  SEL sel = @selector(willOpenMenu:withEvent:);
  Method m = cls ? class_getInstanceMethod(cls, sel) : NULL;
  if (m == NULL) return 0;
  lcTranslateScript = [[NSString alloc] initWithUTF8String:script];
  lcTranslateTarget = [[LCTranslateMenuTarget alloc] init];
  IMP inherited = method_getImplementation(m);
  if (class_addMethod(cls, sel, (IMP)lcWillOpenMenu, method_getTypeEncoding(m))) {
    lcWillOpenMenuNext = inherited;
  } else {
    lcWillOpenMenuNext = method_setImplementation(m, (IMP)lcWillOpenMenu);
  }
  return 1;
}

// lcSetTranslateTitle sets the item's text.
static void lcSetTranslateTitle(const char *title) {
  NSString *s = [[NSString alloc] initWithUTF8String:title];
  if (s == nil) return;
  @synchronized([LCTranslateMenuTarget class]) {
    [lcTranslateTitle release];
    lcTranslateTitle = s;
  }
}

// For the tests: a menu as WebKit makes one, items named by identifier
// (empty for none), each enabled or not; the item added to it; and the
// item chosen, against a stand-in view that keeps the script it is
// asked to run.

@interface LCScriptRecorder : NSObject
@property(copy) NSString *script;
- (void)evaluateJavaScript:(NSString *)js completionHandler:(id)done;
@end

@implementation LCScriptRecorder
- (void)evaluateJavaScript:(NSString *)js completionHandler:(id)done {
  self.script = js;
}
@end

static long lcTranslateProbe(const char **ids, const int *enabled, int n, char **title, char **ran) {
  @autoreleasepool {
    NSMenu *menu = [[[NSMenu alloc] initWithTitle:@""] autorelease];
    [menu setAutoenablesItems:NO];
    for (int i = 0; i < n; i++) {
      NSMenuItem *it = [[[NSMenuItem alloc] initWithTitle:[NSString stringWithFormat:@"item %d", i]
                                                   action:NULL
                                            keyEquivalent:@""] autorelease];
      if (ids[i][0] != 0) [it setIdentifier:[NSString stringWithUTF8String:ids[i]]];
      [it setEnabled:enabled[i] != 0];
      [menu addItem:it];
    }
    LCScriptRecorder *view = [[[LCScriptRecorder alloc] init] autorelease];
    long at = lcTranslateInsert(menu, view);
    *title = NULL;
    *ran = NULL;
    if (at < 0) return at;
    // A second look at the same menu adds nothing.
    if (lcTranslateInsert(menu, view) != -1) return -2;
    NSMenuItem *item = [menu itemAtIndex:at];
    *title = strdup([[item title] UTF8String]);
    // Chosen as a menu chooses: its action, sent to its target.
    [[item target] performSelector:[item action] withObject:item];
    *ran = strdup(view.script ? [view.script UTF8String] : "");
    return at;
  }
}
*/
import "C"

import (
	"fmt"
	"os"
	"strings"
	"unsafe"

	webview "github.com/webview/webview_go"
)

// translateChosenScript is what the item runs in the page when chosen.
const translateChosenScript = "window.lcTranslateMenuChosen && window.lcTranslateMenuChosen()"

// installTranslateMenu adds the Translate item to the right-click menu of
// the window's web view. The page says which language its setting names,
// for the item's text.
func installTranslateMenu(w webview.WebView) {
	if !installTranslateHook() {
		fmt.Fprintln(os.Stderr, "translate menu: WKWebView has no willOpenMenu:withEvent:; the menu stays as it is")
		return
	}
	_ = w.Bind("lcSetTranslateTarget", func(target string) error {
		setTranslateTitle(translateLabel(target))
		return nil
	})
	fmt.Fprintln(os.Stderr, "translate menu installed")
}

// installTranslateHook replaces WKWebView's menu hook, once.
func installTranslateHook() bool {
	script := C.CString(translateChosenScript)
	defer C.free(unsafe.Pointer(script))
	return C.lcInstallTranslateMenu(script) != 0
}

func setTranslateTitle(title string) {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	C.lcSetTranslateTitle(t)
}

// translateMenuSeen is what the last menu held, by its items'
// identifiers ("" for an item with none), and where the item went (-1:
// not added). For the window's own test.
func translateMenuSeen() (ids []string, at int) {
	var cat C.long
	c := C.lcLastMenu(&cat)
	defer C.free(unsafe.Pointer(c))
	return strings.Split(C.GoString(c), "\n"), int(cat)
}

// translateMenuAutoChoose makes every menu choose the item, when it was
// added, and close, half a second after it opens. For the window's own
// test, which has no person to choose it.
func translateMenuAutoChoose(on bool) {
	v := C.int(0)
	if on {
		v = 1
	}
	C.lcSetAutoChoose(v)
}

// translateMenuRightClick right-clicks the web view of win at x, y, in
// the page's pixels at a zoom of one. On the main thread. For the
// window's own test.
func translateMenuRightClick(win unsafe.Pointer, x, y float64) {
	C.lcRightClick(win, C.double(x), C.double(y))
}

// translateMenuProbe puts the item into a menu whose items have the
// identifiers given, enabled as given, and chooses it. It reports where
// the item went (-1: not added), its text, and the script it ran. For the
// tests: it needs no window and no web view.
func translateMenuProbe(ids []string, enabled []bool) (at int, title, ran string) {
	if !installTranslateHook() {
		return -3, "", ""
	}
	n := len(ids)
	cids := make([]*C.char, n+1)
	cen := make([]C.int, n+1)
	for i, id := range ids {
		cids[i] = C.CString(id)
		defer C.free(unsafe.Pointer(cids[i]))
		if enabled[i] {
			cen[i] = 1
		}
	}
	var ct, cr *C.char
	r := C.lcTranslateProbe((**C.char)(unsafe.Pointer(&cids[0])), &cen[0], C.int(n), &ct, &cr)
	if ct != nil {
		title = C.GoString(ct)
		C.free(unsafe.Pointer(ct))
	}
	if cr != nil {
		ran = C.GoString(cr)
		C.free(unsafe.Pointer(cr))
	}
	return int(r), title, ran
}
