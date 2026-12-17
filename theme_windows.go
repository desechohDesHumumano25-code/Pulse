package main

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	theme         = light
	themePath     string
	brushes       [2][4]uintptr
	makeBrush     = gdi.NewProc("CreateSolidBrush")
	deleteBrush   = gdi.NewProc("DeleteObject")
	setColor      = gdi.NewProc("SetTextColor")
	setBackground = gdi.NewProc("SetBkColor")
	setBkMode     = gdi.NewProc("SetBkMode")
	selectObject  = gdi.NewProc("SelectObject")
	fillRect      = user.NewProc("FillRect")
	drawText      = user.NewProc("DrawTextW")
	drawFocus     = user.NewProc("DrawFocusRect")
	drawEdge      = user.NewProc("DrawEdge")
	redrawWindow  = user.NewProc("RedrawWindow")
)

const (
	wmEraseBkgnd     = 0x14
	wmDrawItem       = 0x2b
	wmCtlColorEdit   = 0x133
	wmCtlColorList   = 0x134
	wmCtlColorStatic = 0x138
)

type drawItem struct {
	ctlType, ctlID, itemID, action, state uint32
	wnd, dc                               uintptr
	bounds                                rect
	data                                  uintptr
}

func rgb(r, g, b uintptr) uintptr { return r | g<<8 | b<<16 }

func themeIndex() int {
	if theme == dark {
		return 1
	}
	return 0
}

func initTheme(path string) {
	themePath = path
	if b, e := os.ReadFile(path); e == nil {
		theme = parseTheme(string(b))
	}
	for i, palette := range [2][4]uintptr{
		{rgb(244, 246, 249), rgb(255, 255, 255), rgb(227, 234, 242), rgb(202, 224, 247)},
		{rgb(21, 24, 30), rgb(31, 36, 44), rgb(46, 54, 67), rgb(65, 79, 99)},
	} {
		for j, color := range palette {
			brushes[i][j], _, _ = makeBrush.Call(color)
		}
	}
}
func freeTheme() {
	for i := range brushes {
		for j, b := range brushes[i] {
			if b != 0 {
				deleteBrush.Call(b)
				brushes[i][j] = 0
			}
		}
	}
}
func themeLabel() string {
	if theme == dark {
		return tr("theme_dark")
	}
	return tr("theme_light")
}
func toggleTheme() {
	theme = theme.next()
	set(app.buttons[idTheme], themeLabel())
	redrawWindow.Call(app.hwnd, 0, 0, 0x0085)
	e := os.MkdirAll(filepath.Dir(themePath), 0755)
	if e == nil {
		e = os.WriteFile(themePath, []byte(theme), 0600)
	}
	if e != nil {
		status("theme_save")
	}
}
func themeMessage(h uintptr, m uint32, w, l uintptr) (uintptr, bool) {
	i := themeIndex()
	fg, disabled := rgb(22, 32, 45), rgb(80, 92, 107)
	if i == 1 {
		fg, disabled = rgb(238, 242, 248), rgb(170, 183, 199)
	}
	switch m {
	case wmEraseBkgnd:
		if b := brushes[i][0]; b != 0 {
			var r rect
			getRect.Call(h, uintptr(unsafe.Pointer(&r)))
			fillRect.Call(w, uintptr(unsafe.Pointer(&r)), b)
			return 1, true
		}
	case wmCtlColorStatic, wmCtlColorEdit, wmCtlColorList:
		j, bg := 0, rgb(244, 246, 249)
		if i == 1 {
			bg = rgb(21, 24, 30)
		}
		if m != wmCtlColorStatic {
			j, bg = 1, rgb(255, 255, 255)
			if i == 1 {
				bg = rgb(31, 36, 44)
			}
		}
		if b := brushes[i][j]; b != 0 {
			setColor.Call(w, fg)
			setBackground.Call(w, bg)
			return b, true
		}
	case wmDrawItem:
		if l == 0 {
			break
		}
		d := (*drawItem)(unsafe.Pointer(l))
		if d.ctlType != 4 {
			break
		}
		r := d.bounds
		j := 2
		if d.state&1 != 0 {
			j = 3
		}
		if d.state&4 != 0 {
			fg = disabled
		}
		fillRect.Call(d.dc, uintptr(unsafe.Pointer(&r)), brushes[i][j])
		if i == 0 {
			edge := uintptr(5)
			if j == 3 {
				edge = 10
			}
			drawEdge.Call(d.dc, uintptr(unsafe.Pointer(&r)), edge, 15)
		}
		setColor.Call(d.dc, fg)
		setBkMode.Call(d.dc, 1)
		font := sm(d.wnd, 0x31, 0, 0)
		old := uintptr(0)
		if font != 0 {
			old, _, _ = selectObject.Call(d.dc, font)
		}
		if label, err := syscall.UTF16PtrFromString(textOf(d.wnd)); err == nil {
			drawText.Call(d.dc, uintptr(unsafe.Pointer(label)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x825)
		}
		if old != 0 {
			selectObject.Call(d.dc, old)
		}
		if d.state&0x10 != 0 {
			r.L += 3
			r.R -= 3
			r.T += 3
			r.B -= 3
			drawFocus.Call(d.dc, uintptr(unsafe.Pointer(&r)))
		}
		return 1, true
	}
	return 0, false
}
