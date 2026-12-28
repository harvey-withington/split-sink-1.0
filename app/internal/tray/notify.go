package tray

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The window class and icon number that systray uses. It has no notifications
// of its own, so Notify adds one to its icon.
const (
	windowClass = "SystrayClass"
	iconID      = 100
)

const (
	nimModify = 0x1
	nifInfo   = 0x10
	niifInfo  = 0x1
	niifError = 0x3
)

var (
	findWindowEx    = windows.NewLazySystemDLL("user32.dll").NewProc("FindWindowExW")
	shellNotifyIcon = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
)

// notifyIconData is NOTIFYICONDATAW.
type notifyIconData struct {
	size            uint32
	window          windows.HWND
	id              uint32
	flags           uint32
	callbackMessage uint32
	icon            windows.Handle
	tip             [128]uint16
	state           uint32
	stateMask       uint32
	info            [256]uint16
	version         uint32
	infoTitle       [64]uint16
	infoFlags       uint32
	guid            windows.GUID
	balloonIcon     windows.Handle
}

// Notify shows a Windows notification, for what happens without the window.
func (t *Tray) Notify(title, text string, problem bool) error {
	<-t.ready
	window := iconWindow()
	if window == 0 {
		return errors.New("the tray icon has no window")
	}
	data := notifyIconData{window: window, id: iconID, flags: nifInfo, infoFlags: niifInfo}
	if problem {
		data.infoFlags = niifError
	}
	data.size = uint32(unsafe.Sizeof(data))
	put(data.infoTitle[:], title)
	put(data.info[:], text)
	if ok, _, err := shellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&data))); ok == 0 {
		return err
	}
	return nil
}

// iconWindow finds the window of this process's tray icon.
func iconWindow() windows.HWND {
	class, err := windows.UTF16PtrFromString(windowClass)
	if err != nil {
		return 0
	}
	var window uintptr
	for {
		window, _, _ = findWindowEx.Call(0, window, uintptr(unsafe.Pointer(class)), 0)
		if window == 0 {
			return 0
		}
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(windows.HWND(window), &pid); err == nil && pid == uint32(os.Getpid()) {
			return windows.HWND(window)
		}
	}
}

// put copies text into a fixed field, cut to fit with its closing zero.
func put(field []uint16, text string) {
	runes := []rune(text)
	for {
		encoded, err := windows.UTF16FromString(string(runes))
		if err != nil {
			return // it holds a zero, which no message of ours does
		}
		if len(encoded) <= len(field) {
			copy(field, encoded)
			return
		}
		runes = append(runes[:max(0, len(runes)-1-(len(encoded)-len(field)))], '…')
	}
}
