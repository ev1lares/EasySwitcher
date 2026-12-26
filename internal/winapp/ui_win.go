//go:build windows

package winapp

import (
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"easyswitcher/internal/games"

	"golang.org/x/sys/windows"
)

var (
	pGetDpiForSystem   = user32.NewProc("GetDpiForSystem")
	pBeginPaint        = user32.NewProc("BeginPaint")
	pEndPaint          = user32.NewProc("EndPaint")
	pInvalidateRect    = user32.NewProc("InvalidateRect")
	pShowWindow        = user32.NewProc("ShowWindow")
	pIsIconic          = user32.NewProc("IsIconic")
	pAdjustWindowRect  = user32.NewProc("AdjustWindowRectEx")
	pLoadCursor        = user32.NewProc("LoadCursorW")
	pSetCursor         = user32.NewProc("SetCursor")
	pTrackMouseEvent   = user32.NewProc("TrackMouseEvent")
	pKillTimer         = user32.NewProc("KillTimer")
	pSendMessage       = user32.NewProc("SendMessageW")
	pOpenClipboard     = user32.NewProc("OpenClipboard")
	pCloseClipboard    = user32.NewProc("CloseClipboard")
	pGetClipboardData  = user32.NewProc("GetClipboardData")
	pSetDIBitsToDevice = gdi32.NewProc("SetDIBitsToDevice")
	pGlobalLock        = kernel32.NewProc("GlobalLock")
	pGlobalUnlock      = kernel32.NewProc("GlobalUnlock")
)

const (
	uiClass = "EasySwitcherUI"

	wmClose       = 0x0010
	wmPaint       = 0x000F
	wmEraseBkgnd  = 0x0014
	wmSetCursor   = 0x0020
	wmSetIcon     = 0x0080
	wmChar        = 0x0102
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmMouseWheel  = 0x020A
	wmMouseLeave  = 0x02A3
	wmUIRefresh   = wmApp + 10

	caretTimerID = 2

	wsUI = 0x00C00000 | 0x00080000 | 0x00020000 // CAPTION | SYSMENU | MINIMIZEBOX
)

type paintStruct struct {
	HDC       uintptr
	Erase     int32
	Paint     rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type bitmapInfoHeader struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Compression   uint32
	SizeImage     uint32
	XPels, YPels  int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type trackMouse struct {
	Size  uint32
	Flags uint32
	Hwnd  uintptr
	Hover uint32
}

// uiWindow is the native window that hosts the software-rendered settings UI.
type uiWindow struct {
	app    *App
	hwnd   windows.HWND
	ui     *UI
	r      *Renderer
	scale  float64
	buf    []byte
	mx, my float64
	track  bool
}

var uiClassOnce sync.Once
var uiCurrent atomic.Pointer[uiWindow]

func (w *uiWindow) invalidate() { pInvalidateRect.Call(uintptr(w.hwnd), 0, 0) }

func loword(v uintptr) int { return int(int16(v & 0xFFFF)) }
func hiword(v uintptr) int { return int(int16((v >> 16) & 0xFFFF)) }

func (w *uiWindow) proc(hwnd, m, wp, lp uintptr) uintptr {
	switch uint32(m) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		w.paint()
		return 0
	case wmMouseMove:
		w.mx, w.my = float64(loword(lp))/w.scale, float64(hiword(lp))/w.scale
		if !w.track {
			t := trackMouse{Flags: 2, Hwnd: hwnd}
			t.Size = uint32(unsafe.Sizeof(t))
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&t)))
			w.track = true
		}
		if w.ui.MouseMove(w.mx, w.my) {
			w.invalidate()
		}
		return 0
	case wmMouseLeave:
		w.track = false
		if w.ui.MouseMove(-1, -1) {
			w.invalidate()
		}
		return 0
	case wmSetCursor:
		if loword(lp) == 1 { // HTCLIENT
			id := uintptr(32512)
			switch w.ui.CursorAt(w.mx, w.my) {
			case CursorHand:
				id = 32649
			case CursorIBeam:
				id = 32513
			}
			cur, _, _ := pLoadCursor.Call(0, id)
			pSetCursor.Call(cur)
			return 1
		}
	case wmLButtonDown:
		x, y := float64(loword(lp))/w.scale, float64(hiword(lp))/w.scale
		w.ui.Click(x, y, w.r)
		w.ui.MouseMove(x, y)
		w.invalidate()
		return 0
	case wmMouseWheel:
		if w.ui.Wheel(float64(hiword(wp)) / 120) {
			w.ui.MouseMove(w.mx, w.my)
			w.invalidate()
		}
		return 0
	case wmChar:
		w.ui.Char(rune(wp))
		w.invalidate()
		return 0
	case wmKeyDown:
		if w.key(int(wp)) {
			w.invalidate()
			return 0
		}
	case wmTimer:
		if wp == caretTimerID && w.ui.BlinkCaret() {
			w.invalidate()
		}
		return 0
	case wmUIRefresh:
		w.invalidate()
		return 0
	case wmUIPage:
		w.ui.SetPage(int(wp))
		w.invalidate()
		return 0
	case wmDestroy:
		pKillTimer.Call(uintptr(hwnd), caretTimerID)
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, m, wp, lp)
	return r
}

func (w *uiWindow) key(vk int) bool {
	ctrl := keyDown(vkControl)
	switch {
	case vk == 0x1B: // Esc
		postMessage(w.hwnd, wmClose, 0, 0)
		return false
	case ctrl && vk == 'A':
		w.ui.KeyPress(KeySelectAll)
	case ctrl && vk == 'V':
		w.ui.Paste(clipboardText(w.hwnd))
	case vk == 0x08:
		w.ui.KeyPress(KeyBackspace)
	case vk == 0x2E:
		w.ui.KeyPress(KeyDelete)
	case vk == 0x25:
		w.ui.KeyPress(KeyLeft)
	case vk == 0x27:
		w.ui.KeyPress(KeyRight)
	case vk == 0x24:
		w.ui.KeyPress(KeyHome)
	case vk == 0x23:
		w.ui.KeyPress(KeyEnd)
	case vk == 0x0D:
		w.ui.KeyPress(KeyEnter)
	default:
		return false
	}
	return true
}

func clipboardText(owner windows.HWND) string {
	if r, _, _ := pOpenClipboard.Call(uintptr(owner)); r == 0 {
		return ""
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(13) // CF_UNICODETEXT
	if h == 0 {
		return ""
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer pGlobalUnlock.Call(h)
	var u []uint16
	for i := 0; i < 4096; i++ {
		c := *(*uint16)(unsafe.Pointer(p + uintptr(i)*2))
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return windows.UTF16ToString(u)
}

func (w *uiWindow) paint() {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&ps)))
	w.ui.Draw(w.r)

	img := w.r.img
	b := img.Bounds()
	if need := len(img.Pix); len(w.buf) != need {
		w.buf = make([]byte, need)
	}
	src, dst := img.Pix, w.buf
	for i := 0; i+3 < len(src); i += 4 { // RGBA -> BGRA
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], 255
	}
	bi := bitmapInfoHeader{Width: int32(b.Dx()), Height: -int32(b.Dy()), Planes: 1, Bits: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	pSetDIBitsToDevice.Call(hdc, 0, 0, uintptr(b.Dx()), uintptr(b.Dy()), 0, 0, 0, uintptr(b.Dy()),
		uintptr(unsafe.Pointer(&dst[0])), uintptr(unsafe.Pointer(&bi)), 0)
}

func registerUIClass(a *App) {
	uiClassOnce.Do(func() {
		inst, _, _ := pGetModuleHandle.Call(0)
		cb := syscall.NewCallback(func(hwnd, m, wp, lp uintptr) uintptr {
			if w := uiCurrent.Load(); w != nil && w.hwnd != 0 {
				return w.proc(hwnd, m, wp, lp)
			}
			r, _, _ := pDefWindowProc.Call(hwnd, m, wp, lp)
			return r
		})
		cur, _, _ := pLoadCursor.Call(0, 32512)
		wc := wndClassEx{WndProc: cb, Instance: inst, ClassName: utf16(uiClass), Cursor: cur}
		wc.CbSize = uint32(unsafe.Sizeof(wc))
		pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

func (a *App) openSettings() { a.openSettingsPage(-1) }

// openSettingsPage shows the settings window (one at a time), optionally on a given page.
func (a *App) openSettingsPage(page int) {
	if h := a.uiHwnd.Load(); h != 0 && page >= 0 {
		pPostMessage.Call(h, wmUIPage, uintptr(page), 0)
	} else if page >= 0 {
		a.uiPage.Store(int32(page))
	}
	if h := a.uiHwnd.Load(); h != 0 {
		if r, _, _ := pIsIconic.Call(h); r != 0 {
			pShowWindow.Call(h, 9) // SW_RESTORE
		}
		pSetForegroundWindow.Call(h)
		return
	}
	if !a.uiStarting.CompareAndSwap(false, true) {
		return
	}
	go func() {
		runtime.LockOSThread()
		defer a.uiStarting.Store(false)
		a.runSettingsWindow()
	}()
}

func (a *App) runSettingsWindow() {
	registerUIClass(a)

	scale := 1.0
	if r, _, _ := pGetDpiForSystem.Call(); r != 0 {
		scale = float64(r) / 96
	}
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	if fit := (float64(sh) - 110) / uiH; fit < scale { // keep it on small screens
		scale = fit
	}
	if fit := (float64(sw) - 40) / uiW; fit < scale {
		scale = fit
	}
	if scale < 0.6 {
		scale = 0.6
	}
	cw, ch := int(uiW*scale+.5), int(uiH*scale+.5)
	rc := rect{0, 0, int32(cw), int32(ch)}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), wsUI, 0, 0)
	ow, oh := int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
	x, y := (int(sw)-ow)/2, (int(sh)-oh)/2-10
	if y < 0 {
		y = 0
	}

	w := &uiWindow{app: a, scale: scale, mx: -1, my: -1}
	w.ui = newUI(a)
	if pg := a.uiPage.Swap(-1); pg >= 0 {
		w.ui.SetPage(int(pg))
	}
	w.r = newRenderer(cw, ch, scale)
	uiCurrent.Store(w)
	defer uiCurrent.Store(nil)

	inst, _, _ := pGetModuleHandle.Call(0)
	h, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(utf16(uiClass))), uintptr(unsafe.Pointer(utf16("EasySwitcher"))),
		wsUI|0x10000000, // WS_VISIBLE
		uintptr(x), uintptr(y), uintptr(ow), uintptr(oh), 0, 0, inst, 0)
	if h == 0 {
		return
	}
	w.hwnd = windows.HWND(h)
	a.uiHwnd.Store(h)
	defer a.uiHwnd.Store(0)
	darkTitle(w.hwnd)
	for _, sz := range []struct{ kind, px uintptr }{{1, 32}, {0, 16}} {
		if ic := makeIconSize("EN", true, int(sz.px)); ic != 0 {
			pSendMessage.Call(h, wmSetIcon, sz.kind, ic) // owned by the window class for the app's lifetime
		}
	}
	pSetTimer.Call(h, caretTimerID, 530, 0)
	pSetForegroundWindow.Call(h)

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func darkTitle(hw windows.HWND) {
	one := uint32(1)
	pDwmSetWindowAttribute.Call(uintptr(hw), 20, uintptr(unsafe.Pointer(&one)), 4) // immersive dark mode
	cap := uint32(0x0014080c)                                                      // caption colour #0c0814 (BGR)
	pDwmSetWindowAttribute.Call(uintptr(hw), 35, uintptr(unsafe.Pointer(&cap)), 4)
	txt := uint32(0x00fafafa)
	pDwmSetWindowAttribute.Call(uintptr(hw), 36, uintptr(unsafe.Pointer(&txt)), 4)
}

// ---- Host implementation -------------------------------------------------

func (a *App) refreshUI() {
	if h := a.uiHwnd.Load(); h != 0 {
		pPostMessage.Call(h, wmUIRefresh, 0, 0)
	}
}

func (a *App) Settings() *settingsT { return a.cfg.Get() }
func (a *App) Games() []games.Game  { return a.eng.games() }

func (a *App) SetBool(key string, v bool) {
	a.cfg.Update(func(s *settingsT) {
		switch key {
		case "enabled":
			s.Enabled = v
		case "autostart":
			s.Autostart = v
		case "sound":
			s.Sound = v
		case "detectGames":
			s.DetectGames = v
		case "checkUpdates":
			s.NoUpdates = !v
		}
	})
	if key == "autostart" {
		setAutostart(v, a.exePath)
		if v {
			approveAutostart()
		}
	}
	a.reapply()
}

func (a *App) SetLang(code string, v bool) {
	a.cfg.Update(func(s *settingsT) { s.Langs[code] = v })
	a.reapply()
}

func (a *App) AddWord(w string)    { a.cfg.Update(func(s *settingsT) { s.AddWord(w) }) }
func (a *App) RemoveWord(w string) { a.cfg.Update(func(s *settingsT) { s.RemoveWord(w) }) }

func (a *App) AddApp(p string) {
	a.cfg.Update(func(s *settingsT) { s.AddApp(p) })
	a.reapply()
}

func (a *App) RemoveApp(n string) {
	a.cfg.Update(func(s *settingsT) { s.RemoveApp(n) })
	a.reapply()
}

func (a *App) SetGameBlocked(dir string, blocked bool) {
	a.cfg.Update(func(s *settingsT) { s.SetGameAllowed(dir, !blocked) })
	a.reapply()
}

func (a *App) Rescan() {
	go func() {
		a.eng.setGames(games.ScanAll())
		a.reapply()
		a.refreshUI()
	}()
}

func (a *App) PickExe() string {
	p := pickFile(windows.HWND(a.uiHwnd.Load()), "Выберите программу или игру", "Программы (*.exe)|*.exe|Все файлы|*.*")
	if p != "" {
		a.AddApp(p)
	}
	return p
}

func (a *App) UpdateFromFile()        { a.updateFromFile(windows.HWND(a.uiHwnd.Load())) }
func (a *App) Info() (string, string) { return Version, a.exeDir }

var enumResult []RunningApp

var enumCb = syscall.NewCallback(func(h, l uintptr) uintptr {
	hw := windows.HWND(h)
	if v, _, _ := pIsWindowVisible.Call(h); v == 0 {
		return 1
	}
	title := windowTitle(hw)
	if title == "" {
		return 1
	}
	_, pid := windowThreadPID(hw)
	p := imagePath(pid)
	if p == "" {
		return 1
	}
	enumResult = append(enumResult, RunningApp{Name: baseName(p), Path: p, Title: title})
	return 1
})

// Running lists visible top-level windows' programs (one entry per program).
// Only called from the UI thread.
func (a *App) Running() []RunningApp {
	enumResult = nil
	pEnumWindows.Call(enumCb, 0)
	seen := map[string]bool{}
	var out []RunningApp
	for _, r := range enumResult {
		k := strings.ToLower(r.Name)
		if seen[k] || strings.EqualFold(r.Name, baseName(a.exePath)) || strings.EqualFold(r.Name, "explorer.exe") {
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}
