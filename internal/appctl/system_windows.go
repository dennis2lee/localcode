//go:build windows

package appctl

import (
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The daemon's own place (integrity, session, input desktop) and what a
// window's process is (image, creation time, integrity).

const (
	integrityMedium = 0x2000
	integrityHigh   = 0x3000

	tokenElevationTypeDefault = 1
	tokenElevationTypeFull    = 2

	wtsCurrentSession = 0xFFFFFFFF
	wtsConnectState   = 8
	wtsActive         = 0

	uoiName = 2

	desktopReadObjects = 0x0001
)

// integrityOf is the integrity level RID of a process token: 0x1000 low,
// 0x2000 medium, 0x3000 high, 0x4000 system.
func integrityOf(tok windows.Token) (uint32, bool) {
	var n uint32
	_ = windows.GetTokenInformation(tok, windows.TokenIntegrityLevel, nil, 0, &n)
	if n == 0 || n > 4096 {
		return 0, false
	}
	buf := make([]byte, n)
	if err := windows.GetTokenInformation(tok, windows.TokenIntegrityLevel, &buf[0], n, &n); err != nil {
		return 0, false
	}
	label := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buf[0]))
	sid := label.Label.Sid
	if sid == nil || !sid.IsValid() || sid.SubAuthorityCount() == 0 {
		return 0, false
	}
	return sid.SubAuthority(uint32(sid.SubAuthorityCount()) - 1), true
}

// ownIntegrity is the daemon's own integrity level.
func ownIntegrity() (uint32, bool) {
	return integrityOf(windows.GetCurrentProcessToken())
}

// procInfo is what is known of a window's process.
type procInfo struct {
	pid       uint32
	path      string
	exe       string
	created   uint64
	integrity uint32
	// tokenOK: the token could be read, so integrity is known.
	tokenOK bool
}

// processInfo opens a process for the little a medium process may read of
// any other: its image path, its creation time and its integrity.
func processInfo(pid uint32) (procInfo, bool) {
	p := procInfo{pid: pid}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return p, false
	}
	defer windows.CloseHandle(h)
	for _, size := range []int{512, windows.MAX_LONG_PATH} {
		buf := make([]uint16, size)
		n := uint32(len(buf))
		if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err == nil {
			p.path = windows.UTF16ToString(buf[:n])
			p.exe = filepath.Base(p.path)
			break
		}
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err == nil {
		p.created = uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime)
	}
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err == nil {
		p.integrity, p.tokenOK = integrityOf(tok)
		tok.Close()
	}
	return p, true
}

// inputDesktopName is the name of the desktop that takes input now:
// "Default" for the person's, "Winlogon" for the lock screen and the
// administrator prompt's secure desktop, "" when it cannot be opened at
// all (which the secure desktops also do to a medium process).
func inputDesktopName() string {
	d, _, _ := procOpenInputDesktop.Call(0, 0, desktopReadObjects)
	if d == 0 {
		return ""
	}
	defer procCloseDesktop.Call(d)
	var buf [128]uint16
	var need uint32
	r, _, _ := procGetUserObjectInformation.Call(d, uoiName, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2), uintptr(unsafe.Pointer(&need)))
	if r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

// sessionState is this process's session and whether it is active.
func sessionState() (uint32, bool) {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		return 0, false
	}
	var buf uintptr
	var n uint32
	r, _, _ := procWTSQuerySessionInformationW.Call(0, wtsCurrentSession, wtsConnectState, uintptr(unsafe.Pointer(&buf)), uintptr(unsafe.Pointer(&n)))
	if r == 0 || buf == 0 {
		return session, false
	}
	defer procWTSFreeMemory.Call(buf)
	if n < 4 {
		return session, false
	}
	return session, *(*int32)(at(buf)) == wtsActive
}

// hostState measures the daemon's place for AvailabilityReason.
func hostState(allowElevated bool) HostState {
	var h HostState
	if il, ok := ownIntegrity(); !ok || il > integrityMedium {
		h.Elevated = true
		if ok && il == integrityHigh {
			h.By = ownElevation()
			// The end-to-end test on a CI runner: lifted only at an
			// administrator's level, and only where it would be refused.
			// A runner whose account has no administrator boundary goes
			// through the rule a person's daemon does.
			h.Elevated = !allowElevated || h.By == ElevatedAccount
		}
	}
	h.Session, h.SessionActive = sessionState()
	h.Desktop = inputDesktopName()
	return h
}

// ownElevation is how this process came to run as administrator, from
// its token's elevation type. Read only at an administrator's level: a
// service's token has the default type too. The default type says only
// that the token has no linked half; the account having no administrator
// boundary is read from the system.
func ownElevation() ElevatedBy {
	var v, n uint32
	if err := windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenElevationType, (*byte)(unsafe.Pointer(&v)), uint32(unsafe.Sizeof(v)), &n); err != nil {
		return ElevatedUnknown
	}
	switch v {
	case tokenElevationTypeFull:
		return ElevatedStarted
	case tokenElevationTypeDefault:
		if uacOff() || builtinAdministrator() {
			return ElevatedAccount
		}
	}
	return ElevatedUnknown
}

// uacOff reports User Account Control turned off (EnableLUA 0), where
// every program of an administrator runs as administrator. A missing
// value is the default, on.
func uacOff() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("EnableLUA")
	return err == nil && v == 0
}

// builtinAdministrator reports this process running as an account's
// built-in Administrator (relative id 500). With a default-type token
// Windows has not filtered it, so every program of it runs as
// administrator; a filtered one has the full and limited types instead.
func builtinAdministrator() bool {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || u.User.Sid == nil {
		return false
	}
	sid := u.User.Sid
	n := sid.SubAuthorityCount()
	return n > 0 && sid.SubAuthority(uint32(n)-1) == 500
}

// ownImagePath is this program's image path, for refusing the desktop
// window when it is a process apart from the daemon (after an update the
// window fronts a newer daemon started beside it).
func ownImagePath() string {
	info, ok := processInfo(windows.GetCurrentProcessId())
	if !ok {
		return ""
	}
	return strings.ToLower(info.path)
}
