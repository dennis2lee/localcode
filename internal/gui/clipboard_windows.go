//go:build gui && windows

package gui

import (
	"errors"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                   = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard          = user32.NewProc("OpenClipboard")
	procCloseClipboard         = user32.NewProc("CloseClipboard")
	procEmptyClipboard         = user32.NewProc("EmptyClipboard")
	procGetClipboardData       = user32.NewProc("GetClipboardData")
	procSetClipboardData       = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvail = user32.NewProc("IsClipboardFormatAvailable")
	procGlobalAlloc            = kernel32.NewProc("GlobalAlloc")
	procGlobalFree             = kernel32.NewProc("GlobalFree")
	procGlobalLock             = kernel32.NewProc("GlobalLock")
	procGlobalUnlock           = kernel32.NewProc("GlobalUnlock")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// openClipboard opens the clipboard, waiting a little for another program
// that has it open: it is held for moments at a time.
func openClipboard() error {
	for i := 0; i < 20; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return errors.New("the clipboard is held by another program")
}

// globalPtr is the address GlobalLock returned, as a pointer. The memory
// is the system's, not Go's, so the collector never moves it; the address
// is read out of its variable rather than converted, which go vet takes
// for a pointer made from an integer.
func globalPtr(p uintptr) *uint16 {
	return *(**uint16)(unsafe.Pointer(&p))
}

// clipboardRead is the clipboard's text, "" when it holds none.
func clipboardRead() (string, error) {
	if r, _, _ := procIsClipboardFormatAvail.Call(cfUnicodeText); r == 0 {
		return "", nil
	}
	if err := openClipboard(); err != nil {
		return "", err
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return "", errors.New("the clipboard's text could not be read")
	}
	defer procGlobalUnlock.Call(h)
	return windows.UTF16PtrToString(globalPtr(p)), nil
}

// clipboardWrite puts text on the clipboard. A NUL would end it early,
// and no terminal text holds one: it is left out.
func clipboardWrite(text string) error {
	u := append(utf16.Encode([]rune(strings.ReplaceAll(text, "\x00", ""))), 0)
	size := uintptr(len(u) * 2)
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, size)
	if h == 0 {
		return errors.New("no memory for the clipboard's text")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return errors.New("no memory for the clipboard's text")
	}
	copy(unsafe.Slice(globalPtr(p), len(u)), u)
	procGlobalUnlock.Call(h)
	if err := openClipboard(); err != nil {
		procGlobalFree.Call(h)
		return err
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		// Not taken: the memory is still this program's.
		procGlobalFree.Call(h)
		return errors.New("the clipboard did not take the text")
	}
	return nil
}

const clipboardAvailable = true
