//go:build !windows

package desktop

func extractNativeHWND(any) (uintptr, bool)  { return 0, false }
func applyNativeChromeAsync(uintptr, bool)   {}
func applyNativeTitleBar(uintptr, bool)      {}
func applyNativeIcon(uintptr)                {}
