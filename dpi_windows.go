package main

import "unsafe"

const wmDpiChanged = 0x2e0

var (
	dpi             = 96
	uiFont          uintptr
	setDPIContext   = user.NewProc("SetProcessDpiAwarenessContext")
	getDPI          = user.NewProc("GetDpiForWindow")
	setWindowPos    = user.NewProc("SetWindowPos")
	getObject       = gdi.NewProc("GetObjectW")
	makeFont        = gdi.NewProc("CreateFontIndirectW")
	perMonitorAware = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
)

type logFont struct {
	Height, Width, Escapement, Orientation, Weight int32
	Style                                          [8]byte
	Face                                           [32]uint16
}

// initDPI must run before any window exists. Older Windows keeps its own scaling.
func initDPI() {
	if setDPIContext.Find() == nil && getDPI.Find() == nil {
		setDPIContext.Call(perMonitorAware)
	}
}
func px(n int) int { return (n*dpi + 48) / 96 }

func windowDPI(h uintptr) int {
	if getDPI.Find() == nil {
		if n, _, _ := getDPI.Call(h); n != 0 {
			return int(n)
		}
	}
	return 96
}

// setDPI scales the usual 11 px interface font and applies it to every control.
func setDPI(n int) {
	dpi = n
	stock, _, _ := getStock.Call(17)
	var f logFont
	getObject.Call(stock, unsafe.Sizeof(f), uintptr(unsafe.Pointer(&f)))
	f.Height, f.Width = -int32(px(11)), 0
	old := uiFont
	uiFont, _, _ = makeFont.Call(uintptr(unsafe.Pointer(&f)))
	if uiFont == 0 {
		uiFont = stock
	}
	for _, h := range []uintptr{app.searchLabel, app.search, app.list, app.folderLabel, app.folder, app.status, app.info} {
		if h != 0 {
			sm(h, wmSetFont, uiFont, 1)
		}
	}
	for _, h := range app.buttons {
		sm(h, wmSetFont, uiFont, 1)
	}
	if old != 0 {
		deleteBrush.Call(old) // DeleteObject; ignored for stock fonts
	}
}
