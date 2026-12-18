//go:build windows

package platform

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Local input method handling for RDP sessions.
//
// FreeRDP's SDL client does not implement the RDP IME channel: keystrokes are
// sent as scancodes, and a local CJK IME consumes them before the client ever
// sees them. The practical workaround is to keep the local IME in English
// while a session runs; SwitchToEnglish does that and returns a restore
// function for when the session ends.

const (
	wmInputLangChangeRequest = 0x0050
	hwndBroadcast            = 0xFFFF
	klfActivate              = 0x0001
	englishUSLayout          = "00000409"
	primaryLanguageEnglish   = 0x09
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procGetKeyboardLayout        = user32.NewProc("GetKeyboardLayout")
	procLoadKeyboardLayoutW      = user32.NewProc("LoadKeyboardLayoutW")
	procPostMessageW             = user32.NewProc("PostMessageW")
)

// SwitchToEnglish activates the US keyboard layout for the foreground window
// and broadcasts the change to every top-level window, so the RDP client that
// is about to start inherits it. The returned restore function switches back
// to the previously active layout, but only while the active layout is still
// English: if the user picked another layout in the meantime their choice is
// not overridden. When the active layout already is English nothing changes
// and the restore function is a no-op.
func SwitchToEnglish() (restore func(), err error) {
	prev := activeLayout()
	if prev == 0 {
		return func() {}, fmt.Errorf("无法读取当前键盘布局")
	}
	if isEnglishLayout(prev) {
		return func() {}, nil
	}

	name, err := windows.UTF16PtrFromString(englishUSLayout)
	if err != nil {
		return func() {}, err
	}
	en, _, callErr := procLoadKeyboardLayoutW.Call(uintptr(unsafe.Pointer(name)), klfActivate)
	if en == 0 {
		return func() {}, fmt.Errorf("加载英文键盘布局失败: %v", callErr)
	}

	requestLayout(uintptr(en))

	// WM_INPUTLANGCHANGEREQUEST is asynchronous. Wait briefly for the
	// foreground window so the client starts with the English layout already
	// active, but never fail the connection because of the wait.
	for i := 0; i < 10; i++ {
		if isEnglishLayout(activeLayout()) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return func() { restoreLayout(prev) }, nil
}

func restoreLayout(prev uintptr) {
	if !isEnglishLayout(activeLayout()) {
		return
	}
	requestLayout(prev)
}

func requestLayout(hkl uintptr) {
	_, _, _ = procPostMessageW.Call(hwndBroadcast, wmInputLangChangeRequest, 0, hkl)
}

// activeLayout returns the keyboard layout of the foreground window's thread.
// The layout of the calling thread is not reliable in Go because goroutines
// migrate between OS threads.
func activeLayout() uintptr {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	tid, _, _ := procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if tid == 0 {
		return 0
	}
	hkl, _, _ := procGetKeyboardLayout.Call(tid)
	return hkl
}

func isEnglishLayout(hkl uintptr) bool {
	return uint16(hkl)&0x03FF == primaryLanguageEnglish
}
