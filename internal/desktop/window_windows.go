//go:build windows

package desktop

import (
	"syscall"
	"unsafe"

	gio "gioui.org/app"
)

var (
	dwmapi                       = syscall.NewLazyDLL("dwmapi.dll")
	procDwmSetWindowAttribute    = dwmapi.NewProc("DwmSetWindowAttribute")
	user32                       = syscall.NewLazyDLL("user32.dll")
	procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
	procPostMessageW             = user32.NewProc("PostMessageW")
)

const (
	dwmwaUseImmersiveDarkMode = 20
	wmSetIcon                 = 0x0080
	iconSmall                 = 0
	iconBig                   = 1
)

func extractNativeHWND(ev any) (uintptr, bool) {
	ve, ok := ev.(gio.Win32ViewEvent)
	if !ok || !ve.Valid() {
		return 0, false
	}
	return ve.HWND, true
}

// applyNativeChromeAsync sets the window icon and DWM dark/light title bar on a
// separate goroutine using PostMessageW so Gio's Win32ViewEvent handler never deadlocks.
func applyNativeChromeAsync(hwnd uintptr, dark bool) {
	if hwnd == 0 {
		return
	}
	go func() {
		applyNativeTitleBar(hwnd, dark)
		applyNativeIcon(hwnd)
	}()
}

func applyNativeTitleBar(hwnd uintptr, dark bool) {
	if hwnd == 0 {
		return
	}
	var val uint32
	if dark {
		val = 1
	}
	_, _, _ = procDwmSetWindowAttribute.Call(
		hwnd,
		dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&val)),
		unsafe.Sizeof(val),
	)
}

func applyNativeIcon(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	setIcon := func(size int, iconKind uintptr) {
		pngData, err := RenderBrandPNG(size)
		if err != nil || len(pngData) == 0 {
			return
		}
		hicon, _, _ := procCreateIconFromResourceEx.Call(
			uintptr(unsafe.Pointer(&pngData[0])),
			uintptr(len(pngData)),
			1,          // TRUE = icon (not cursor)
			0x00030000, // version
			uintptr(size),
			uintptr(size),
			0,
		)
		if hicon != 0 {
			// PostMessageW is asynchronous and never deadlocks WndProc.
			_, _, _ = procPostMessageW.Call(hwnd, wmSetIcon, iconKind, hicon)
		}
	}
	setIcon(32, iconSmall)
	setIcon(256, iconBig)
}
