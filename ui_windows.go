package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user         = systemDLL("user32.dll")
	gdi          = systemDLL("gdi32.dll")
	shell        = systemDLL("shell32.dll")
	dlg          = systemDLL("comdlg32.dll")
	register     = user.NewProc("RegisterClassExW")
	createWindow = user.NewProc("CreateWindowExW")
	defaultWnd   = user.NewProc("DefWindowProcW")
	show         = user.NewProc("ShowWindow")
	update       = user.NewProc("UpdateWindow")
	getMessage   = user.NewProc("GetMessageW")
	translate    = user.NewProc("TranslateMessage")
	dispatch     = user.NewProc("DispatchMessageW")
	quit         = user.NewProc("PostQuitMessage")
	send         = user.NewProc("SendMessageW")
	post         = user.NewProc("PostMessageW")
	setText      = user.NewProc("SetWindowTextW")
	getText      = user.NewProc("GetWindowTextW")
	getTextLen   = user.NewProc("GetWindowTextLengthW")
	setTimer     = user.NewProc("SetTimer")
	killTimer    = user.NewProc("KillTimer")
	move         = user.NewProc("MoveWindow")
	getRect      = user.NewProc("GetClientRect")
	setFocus     = user.NewProc("SetFocus")
	enable       = user.NewProc("EnableWindow")
	loadCursor   = user.NewProc("LoadCursorW")
	module       = kernel.NewProc("GetModuleHandleW")
	getStock     = gdi.NewProc("GetStockObject")
	openDialog   = dlg.NewProc("GetOpenFileNameW")
	dragAccept   = shell.NewProc("DragAcceptFiles")
	dragQuery    = shell.NewProc("DragQueryFileW")
	dragFinish   = shell.NewProc("DragFinish")
	getAsyncKey  = user.NewProc("GetKeyState")
)

const (
	maxShown   = 2000 // rows in the list
	idSearch   = 101
	idList     = 102
	idOpen     = 103
	idFolder   = 104
	idAdd      = 105
	idPlay     = 106
	idPause    = 107
	idStop     = 108
	idPrev     = 109
	idNext     = 110
	idTheme    = 111
	idLanguage = 112
	wmCommand  = 0x111
	wmTimer    = 0x113
	wmSize     = 5
	wmDestroy  = 2
	wmCreate   = 1
	wmDrop     = 0x233
	wmApp      = 0x8000
	wmKeyDown  = 0x100
	wmSetFont  = 0x30
	lbAdd      = 0x180
	lbReset    = 0x184
	lbGetSel   = 0x188
	lbSetSel   = 0x186
	lbInit     = 0x1a8
)

type wndClass struct {
	Size, Style                                               uint32
	Proc                                                      uintptr
	ClassExtra, WndExtra                                      int32
	Instance, Icon, Cursor, Background, Menu, Name, SmallIcon uintptr
}
type msg struct {
	HWND           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}
type rect struct{ L, T, R, B int32 }
type ofn struct {
	Size                                         uint32
	Owner, Instance                              uintptr
	Filter, CustomFilter                         *uint16
	MaxCustFilter, FilterIndex                   uint32
	File                                         *uint16
	MaxFile                                      uint32
	FileTitle                                    uintptr
	MaxFileTitle                                 uint32
	InitialDir, Title                            uintptr
	Flags                                        uint32
	FileOffset, FileExtension                    uint16
	DefExt, CustomData, Hook, Template, Reserved uintptr
	Reserved2, FlagsEx                           uint32
}
type scanResult struct {
	tracks  []track
	err     string
	damaged string
}

var app struct {
	indexLocked                                                                  atomic.Bool
	hwnd, instance, search, list, folder, status, info, searchLabel, folderLabel uintptr
	buttons                                                                      map[int]uintptr
	tracks                                                                       []track
	filtered                                                                     []int
	current                                                                      *session
	currentPath                                                                  string
	startNS                                                                      int64
	decode, render                                                               chan *session
	scanning                                                                     bool
	scan                                                                         chan scanResult
	persistence                                                                  chan []track
	lastStatus, lastInfo                                                         string
	statusMessage, infoMessage                                                   localizedText
	handled                                                                      bool
	queryPending, truncated                                                      bool
	searchTimer                                                                  bool
	indexPath                                                                    string
	indexWarning                                                                 string
}

func set(h uintptr, s string) {
	p := utf(s)
	if p != nil {
		setText.Call(h, uintptr(unsafe.Pointer(p)))
	}
}
func textOf(h uintptr) string {
	n, _, _ := getTextLen.Call(h)
	if n > 32767 {
		n = 32767
	}
	b := make([]uint16, int(n)+1)
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func sm(h uintptr, m uint32, w, l uintptr) uintptr {
	r, _, _ := send.Call(h, uintptr(m), w, l)
	return r
}
func control(class, title string, style, ex uint32, id int) uintptr {
	c, t := utf(class), utf(title)
	h, _, _ := createWindow.Call(uintptr(ex), uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)), uintptr(style|0x50000000), 0, 0, 1, 1, app.hwnd, uintptr(id), app.instance, 0)
	sm(h, wmSetFont, uiFont, 1)
	return h
}
func initControls() {
	app.buttons = map[int]uintptr{}
	app.buttons[idTheme] = control("BUTTON", themeLabel(), 0x1000b, 0, idTheme)
	app.buttons[idLanguage] = control("BUTTON", tr("lang"), 0x1000b, 0, idLanguage)
	app.searchLabel = control("STATIC", tr("search"), 0, 0, 0)
	app.search = control("EDIT", "", 0x10080, 0x200, idSearch)
	app.list = control("LISTBOX", "", 0x10000|0x200000|0x101, 0x200, idList)
	app.folderLabel = control("STATIC", tr("folder"), 0, 0, 0)
	app.folder = control("EDIT", "", 0x10080, 0x200, idFolder)
	for _, b := range buttonLabels {
		app.buttons[b.id] = control("BUTTON", tr(b.key), 0x1000b, 0, b.id)
	}
	app.status = control("STATIC", "", 0x80, 0, 0)
	status("ready")
	app.info = control("STATIC", "", 0x80, 0, 0)
	info("welcome")
	dragAccept.Call(app.hwnd, 1)
	setFocus.Call(app.search)
}
func position(h uintptr, x, y, w, hh int) {
	if w < 1 {
		w = 1
	}
	if hh < 1 {
		hh = 1
	}
	move.Call(h, uintptr(px(x)), uintptr(px(y)), uintptr(px(w)), uintptr(px(hh)), 1)
}
func layout() {
	var r rect
	getRect.Call(app.hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := max(int(r.R)*96/dpi, 360), max(int(r.B)*96/dpi, 270)
	position(app.searchLabel, 12, 12, w-276, 19)
	position(app.buttons[idLanguage], w-254, 7, 104, 24)
	position(app.buttons[idTheme], w-142, 7, 130, 24)
	position(app.search, 12, 34, w-24, 24)
	position(app.list, 12, 65, w-24, h-215)
	y := h - 142
	position(app.folderLabel, 12, y, w-24, 18)
	position(app.folder, 12, y+20, w-144, 24)
	position(app.buttons[idAdd], w-126, y+20, 114, 24)
	y += 51
	ids := []int{idOpen, idPrev, idPlay, idPause, idStop, idNext}
	bw := (w - 24 - 5*4) / 6
	for i, id := range ids {
		position(app.buttons[id], 12+i*(bw+4), y, bw, 26)
	}
	position(app.status, 12, y+32, w-24, 19)
	position(app.info, 12, y+52, w-24, 19)
}
func status(key string, args ...any) {
	app.statusMessage = localizedText{key, args}
	drawStatus()
}
func info(key string, args ...any) {
	app.infoMessage = localizedText{key, args}
	drawInfo()
}
func drawStatus() {
	s := app.statusMessage.render(locale)
	if app.lastStatus != s {
		set(app.status, s)
		app.lastStatus = s
	}
}
func drawInfo() {
	s := app.infoMessage.render(locale)
	if app.lastInfo != s {
		set(app.info, s)
		app.lastInfo = s
	}
}

// searchText lives in the label above the list, so it stays visible during playback.
func searchText() string {
	if app.truncated {
		return localizedText{"search_limit", []any{maxShown}}.render(locale)
	}
	return tr("search")
}
func refresh() {
	q := textOf(app.search)
	app.filtered = searchTracks(app.tracks, q, maxShown+1)
	app.truncated = len(app.filtered) > maxShown
	if app.truncated {
		app.filtered = app.filtered[:maxShown]
	}
	set(app.searchLabel, searchText())
	sm(app.list, 0xb, 0, 0)
	sm(app.list, lbReset, 0, 0)
	sm(app.list, lbInit, uintptr(len(app.filtered)), uintptr(len(app.filtered)*100))
	sel := -1
	for n, i := range app.filtered {
		t := app.tracks[i]
		p := utf(t.Name + "  |  " + filepath.Dir(t.Path))
		if p != nil {
			send.Call(app.list, lbAdd, 0, uintptr(unsafe.Pointer(p)))
		}
		if strings.EqualFold(t.Path, app.currentPath) {
			sel = n
		}
	}
	if sel >= 0 {
		sm(app.list, lbSetSel, uintptr(sel), 0)
	}
	sm(app.list, 0xb, 1, 0)
	user.NewProc("InvalidateRect").Call(app.list, 0, 1)
	if app.current == nil && !app.scanning {
		status("results", len(app.filtered), len(app.tracks))
	}
}
func selected() string {
	n := int(sm(app.list, lbGetSel, 0, 0))
	if n >= 0 && n < len(app.filtered) {
		return app.tracks[app.filtered[n]].Path
	}
	return ""
}
func start(p string) {
	if p == "" {
		return
	}
	if app.current != nil {
		app.current.cancel()
	}
	s := newSession(p)
	app.current = s
	app.currentPath = p
	app.handled = false
	status("opening", filepath.Base(p))
	info("preparing")
	submit(app.decode, s)
	submit(app.render, s)
	setTimer.Call(app.hwnd, 1, 250, 0)
}
func stop() {
	if app.current != nil {
		app.current.cancel()
		app.current.state.Store(stopped)
		app.current = nil
	}
	killTimer.Call(app.hwnd, 1)
	status("stopped")
	info("idle")
}
func step(delta int) {
	if len(app.filtered) == 0 {
		return
	}
	i := -1
	for n, j := range app.filtered {
		if strings.EqualFold(app.tracks[j].Path, app.currentPath) {
			i = n
			break
		}
	}
	if i < 0 {
		if delta < 0 {
			i = len(app.filtered)
		} else {
			i = -1
		}
	}
	i += delta
	if i < 0 || i >= len(app.filtered) {
		return
	}
	sm(app.list, lbSetSel, uintptr(i), 0)
	start(app.tracks[app.filtered[i]].Path)
}
func tick() {
	s := app.current
	if s == nil {
		return
	}
	st := s.state.Load()
	name := filepath.Base(s.path)
	switch st {
	case loading:
		status("opening", name)
	case playing:
		status("playing", name)
	case paused:
		status("paused", name)
		if s.lost.Load() {
			info("device_lost")
			return
		}
	case failed:
		if e := s.err.Load(); e != nil {
			status("error", audioDetail(*e))
		}
		killTimer.Call(app.hwnd, 1)
	case ended:
		status("finished", name)
		killTimer.Call(app.hwnd, 1)
		if !app.handled {
			app.handled = true
			for _, j := range app.filtered {
				if strings.EqualFold(app.tracks[j].Path, app.currentPath) {
					step(1)
					if app.current != s {
						return
					}
					break
				}
			}
		}
	case stopped:
		status("stopped")
		killTimer.Call(app.hwnd, 1)
	}
	secs := s.frames.Load() / rate
	info("pcm", secs/60, secs%60, s.gaps.Load(), s.firstMS.Load())
}
func openFile() {
	var b [32768]uint16
	f := []uint16{}
	for _, s := range []string{tr("filter_audio"), "*.mp3;*.wav;*.flac;*.m4a;*.aac;*.wma;*.aif;*.aiff", tr("filter_all"), "*.*", ""} {
		part, _ := syscall.UTF16FromString(s)
		f = append(f, part...)
	}
	o := ofn{Owner: app.hwnd, Filter: &f[0], FilterIndex: 1, File: &b[0], MaxFile: uint32(len(b)), Flags: 0x1000 | 0x800 | 0x8 | 0x80000}
	o.Size = uint32(unsafe.Sizeof(o))
	r, _, _ := openDialog.Call(uintptr(unsafe.Pointer(&o)))
	runtime.KeepAlive(f)
	runtime.KeepAlive(&b)
	if r != 0 {
		start(syscall.UTF16ToString(b[:]))
	}
}
func addFolder() {
	if app.scanning {
		return
	}
	root := strings.TrimSpace(strings.Trim(textOf(app.folder), "\""))
	if root == "" {
		status("enter_path")
		return
	}
	p, e := filepath.Abs(root)
	if e != nil {
		status("error", e.Error())
		return
	}
	app.scanning = true
	enable.Call(app.buttons[idAdd], 0)
	status("scanning")
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		prio := kernel.NewProc("SetThreadPriority")
		prio.Call(^uintptr(1), uintptr(0xfffffffe))
		defer prio.Call(^uintptr(1), 0)
		var ts []track
		err := filepath.WalkDir(p, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				if path == p {
					return e
				}
				return nil
			}
			if !d.IsDir() && supported(path) {
				ts = append(ts, makeTrack(path))
			}
			return nil
		})
		r := scanResult{tracks: ts}
		if err != nil {
			r.err = err.Error()
		}
		app.scan <- r
		post.Call(app.hwnd, wmApp, 0, 0)
	}()
}
func receiveScan() {
	r := <-app.scan
	app.scanning = false
	enable.Call(app.buttons[idAdd], 1)
	if r.err != "" {
		status("error", r.err)
		return
	}
	seen := make(map[string]bool, len(app.tracks)+len(r.tracks))
	for _, t := range app.tracks {
		seen[strings.ToLower(t.Path)] = true
	}
	for _, t := range r.tracks {
		k := strings.ToLower(t.Path)
		if !seen[k] {
			app.tracks = append(app.tracks, t)
			seen[k] = true
		}
	}
	sort.Slice(app.tracks, func(i, j int) bool { return app.tracks[i].key < app.tracks[j].key })
	refresh()
	snapshot := append([]track(nil), app.tracks...)
	select {
	case app.persistence <- snapshot:
	default:
		select {
		case <-app.persistence:
		default:
		}
		app.persistence <- snapshot
	}
	status("library", len(app.tracks))
}
func saveIndexWorker() {
	for ts := range app.persistence {
		if app.indexLocked.Load() {
			post.Call(app.hwnd, wmApp+2, 0, 0)
			continue
		}
		b, e := json.Marshal(ts)
		if e == nil {
			e = os.MkdirAll(filepath.Dir(app.indexPath), 0700)
		}
		if e == nil {
			tmp := app.indexPath + ".tmp"
			e = os.WriteFile(tmp, b, 0600)
			if e == nil {
				e = os.Rename(tmp, app.indexPath)
			}
			if e != nil {
				os.Remove(tmp)
			}
		}
		if e != nil {
			post.Call(app.hwnd, wmApp+2, 0, 0)
		}
	}
}
func loadIndex() {
	var r scanResult
	b, e := os.ReadFile(app.indexPath)
	if e == nil {
		r.tracks, e = parseIndex(b)
	}
	if e != nil && !os.IsNotExist(e) {
		// Keep the original aside before anything can be saved over it.
		copyPath, err := setAside(app.indexPath, time.Now())
		if err != nil {
			app.indexLocked.Store(true)
			copyPath = app.indexPath
		}
		r.damaged = copyPath
	}
	app.scan <- r
	post.Call(app.hwnd, wmApp+1, 0, 0)
}
func wnd(h uintptr, m uint32, w, l uintptr) uintptr {
	if r, handled := themeMessage(h, m, w, l); handled {
		return r
	}
	switch m {
	case wmCreate:
		app.hwnd = h
		setDPI(windowDPI(h))
		initControls()
		return 0
	case wmSize:
		if app.list != 0 {
			layout()
		}
		return 0
	case wmDpiChanged:
		setDPI(int(w & 0xffff))
		r := (*rect)(unsafe.Pointer(l))
		move.Call(h, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 1)
		layout()
		return 0
	case wmCommand:
		id := int(w & 0xffff)
		notification := w >> 16
		switch id {
		case idLanguage:
			if notification == 0 {
				toggleLanguage()
			}
		case idTheme:
			if notification == 0 {
				toggleTheme()
			}
		case idSearch:
			if notification == 0x300 {
				setTimer.Call(h, 2, 100, 0)
			}
		case idList:
			if notification == 2 {
				start(selected())
			}
		case idOpen:
			openFile()
		case idAdd:
			addFolder()
		case idPlay:
			if p := selected(); p != "" {
				if app.current != nil && app.current.paused.Load() && strings.EqualFold(p, app.currentPath) {
					app.current.paused.Store(false)
				} else {
					start(p)
				}
			} else if app.current != nil {
				app.current.paused.Store(false)
			}
		case idPause:
			if s := app.current; s != nil {
				s.paused.Store(!s.paused.Load())
			}
		case idStop:
			stop()
		case idPrev:
			step(-1)
		case idNext:
			step(1)
		}
		return 0
	case wmTimer:
		if w == 1 {
			tick()
		} else if w == 2 {
			killTimer.Call(h, 2)
			refresh()
		}
		return 0
	case wmApp:
		receiveScan()
		return 0
	case wmApp + 1:
		app.scanning = false
		r := <-app.scan
		if len(app.tracks) == 0 {
			app.tracks = r.tracks
			refresh()
		}
		if r.damaged != "" {
			info("index_damaged", len(r.tracks), filepath.Base(r.damaged))
		}
		enable.Call(app.buttons[idAdd], 1)
		return 0
	case wmApp + 2:
		info("index_save")
		return 0
	case wmDrop:
		var b [32768]uint16
		n, _, _ := dragQuery.Call(w, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
		dragFinish.Call(w)
		if n > 0 {
			p := syscall.UTF16ToString(b[:])
			if supported(p) {
				start(p)
			} else {
				status("unsupported")
			}
		}
		return 0
	case wmDestroy:
		if app.current != nil {
			app.current.cancel()
		}
		freeTheme()
		quit.Call(0)
		return 0
	}
	r, _, _ := defaultWnd.Call(h, uintptr(m), w, l)
	return r
}
func main() {
	runtime.LockOSThread()
	app.decode = make(chan *session, 1)
	app.render = make(chan *session, 1)
	app.scan = make(chan scanResult, 2)
	app.persistence = make(chan []track, 1)
	app.instance, _, _ = module.Call(0)
	app.indexPath = filepath.Join(os.Getenv("LOCALAPPDATA"), "PULSE", "library.json")
	if os.Getenv("LOCALAPPDATA") == "" {
		app.indexPath = filepath.Join(os.TempDir(), "PULSE", "library.json")
	}
	initLanguage(filepath.Join(filepath.Dir(app.indexPath), "language.txt"))
	initTheme(filepath.Join(filepath.Dir(app.indexPath), "theme.txt"))
	defer freeTheme()
	go decoderLoop(app.decode)
	go rendererLoop(app.render)
	initDPI()
	class := utf("PULSE_NATIVE_01")
	title := utf(tr("title"))
	cursor, _, _ := loadCursor.Call(0, 32512)
	wc := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Proc: syscall.NewCallback(wnd), Instance: app.instance, Cursor: cursor, Background: 16, Name: uintptr(unsafe.Pointer(class))}
	r, _, _ := register.Call(uintptr(unsafe.Pointer(&wc)))
	if r == 0 {
		return
	}
	h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)), 0xcf0000, 0x80000000, 0x80000000, 780, 480, 0, 0, app.instance, 0)
	runtime.KeepAlive(class)
	if h == 0 {
		return
	}
	if dpi != 96 {
		setWindowPos.Call(h, 0, 0, 0, uintptr(px(780)), uintptr(px(480)), 0x16) // no move, z-order or activation
	}
	show.Call(h, 5)
	update.Call(h)
	app.scanning = true
	enable.Call(app.buttons[idAdd], 0)
	go saveIndexWorker()
	go loadIndex()
	if len(os.Args) > 1 {
		p, e := filepath.Abs(os.Args[1])
		if e == nil {
			start(p)
		}
	}
	var m msg
	for {
		v, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(v) <= 0 {
			break
		}
		if m.Message == wmKeyDown && m.WParam == 13 {
			if m.HWND == app.search || m.HWND == app.list {
				if m.HWND == app.search {
					killTimer.Call(h, 2)
					refresh()
				}
				if p := selected(); p != "" {
					start(p)
				} else if len(app.filtered) > 0 {
					sm(app.list, lbSetSel, 0, 0)
					start(app.tracks[app.filtered[0]].Path)
				}
				continue
			}
			if m.HWND == app.folder {
				addFolder()
				continue
			}
		}
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
