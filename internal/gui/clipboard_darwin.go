//go:build gui && darwin

package gui

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#include <stdlib.h>

// The general pasteboard's text, malloc'd, or NULL when it holds none.
static char *lcPasteboardRead(void) {
  @autoreleasepool {
    NSString *s = [[NSPasteboard generalPasteboard] stringForType:NSPasteboardTypeString];
    if (s == nil) return NULL;
    const char *u = [s UTF8String];
    return u ? strdup(u) : NULL;
  }
}

static int lcPasteboardWrite(const char *text) {
  @autoreleasepool {
    NSString *s = [NSString stringWithUTF8String:text];
    if (s == nil) return 0;
    NSPasteboard *pb = [NSPasteboard generalPasteboard];
    [pb clearContents];
    return [pb setString:s forType:NSPasteboardTypeString] ? 1 : 0;
  }
}
*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"
)

// clipboardRead is the system pasteboard's text, "" when it holds none.
func clipboardRead() (string, error) {
	p := C.lcPasteboardRead()
	if p == nil {
		return "", nil
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p), nil
}

// clipboardWrite puts text on the system pasteboard. A NUL cannot cross
// into Cocoa, and no terminal text holds one: it is left out.
func clipboardWrite(text string) error {
	cs := C.CString(strings.ReplaceAll(text, "\x00", ""))
	defer C.free(unsafe.Pointer(cs))
	if C.lcPasteboardWrite(cs) == 0 {
		return errors.New("the pasteboard did not take the text")
	}
	return nil
}

const clipboardAvailable = true
