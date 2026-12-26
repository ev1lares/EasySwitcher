//go:build windows

package winapp

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"easyswitcher/internal/config"
	"easyswitcher/internal/dict"
	"easyswitcher/internal/games"
	"easyswitcher/internal/layout"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Version is shown in the About page.
const Version = "1.2.0"

type settingsT = config.Settings

// App ties the pieces together.
type App struct {
	cfg     *config.Store
	eng     *Engine
	hwnd    windows.HWND
	icon    uintptr
	curLang layout.Lang
	curOK   bool
	guardOn bool

	exePath string
	exeDir  string
	taskbar uint32
	ticks   int
	lastTip string

	icons map[iconKey]uintptr // cached tray icons, destroyed at exit

	up     updateState
	uiPage atomic.Int32 // page to show when the window opens (-1 = default)

	uiHwnd     atomic.Uintptr // settings window handle (0 when closed)
	uiStarting atomic.Bool
}

const (
	appClass     = "EasySwitcherMsg"
	runKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName = "EasySwitcher"

	startupApprovedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

func hasArg(name string) bool {
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, name) {
			return true
		}
	}
	return false
}

func setAutostart(on bool, exePath string) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if on {
		_ = k.SetStringValue(runValueName, `"`+exePath+`" --autostart`)
	} else {
		_ = k.DeleteValue(runValueName)
	}
}

// approveAutostart clears a "disabled in Task Manager / Settings > Startup"
// flag, which would otherwise silently stop the Run entry from working.
func approveAutostart() {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, startupApprovedKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	v := make([]byte, 12)
	v[0] = 2 // enabled
	_ = k.SetBinaryValue(runValueName, v)
}

// Run starts the application and blocks until it exits.
func Run() {
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	// Remove leftovers of a previous update.
	if olds, _ := filepath.Glob(filepath.Join(exeDir, "*.old")); len(olds) > 0 {
		for _, o := range olds {
			_ = os.Remove(o)
		}
	}

	// Single instance: ask the running copy to open its settings.
	// After an update the new copy starts while the old one is still closing,
	// so with --restart it waits for the mutex instead of giving up.
	for i := 0; ; i++ {
		h, err := windows.CreateMutex(nil, false, utf16Ptr("Local\\EasySwitcherSingleton"))
		if err == windows.ERROR_ALREADY_EXISTS {
			_ = windows.CloseHandle(h)
			if hasArg("--restart") && i < 40 {
				time.Sleep(250 * time.Millisecond)
				continue
			}
			if fw, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(utf16(appClass))), 0); fw != 0 {
				postMessage(windows.HWND(fw), wmOpenSet, 0, 0)
			}
			return
		}
		break // the handle stays open for the life of the process
	}

	pSetProcessDPIAware.Call() // crisp tray icon and window on scaled displays
	runtime.LockOSThread()

	settingsPath := filepath.Join(exeDir, "data", "settings.json")
	_, statErr := os.Stat(settingsPath)
	firstRun := statErr != nil
	cfg := config.Open(settingsPath)
	if firstRun {
		cfg.Save()
	}

	d, err := dict.Load()
	if err != nil {
		pMessageBox.Call(0, uintptr(unsafe.Pointer(utf16("Не удалось загрузить словари: "+err.Error()))), uintptr(unsafe.Pointer(utf16("EasySwitcher"))), 0x10)
		return
	}

	a := &App{cfg: cfg, exePath: exePath, exeDir: exeDir}
	a.eng = newEngine(cfg, d)
	a.eng.playSound = playClick

	a.createWindow()
	a.taskbar = uint32(registerMsg("TaskbarCreated"))

	// Keep the autostart entry in place when the user wants it.
	setAutostart(cfg.Get().Autostart, exePath)
	if firstRun && cfg.Get().Autostart {
		approveAutostart()
	}

	go func() {
		a.eng.setGames(games.ScanAll())
		postMessage(a.hwnd, wmReapply, 0, 0)
	}()

	a.uiPage.Store(-1)
	a.startUpdateLoop()
	a.eng.startEvents()
	a.eng.refresh(true)
	a.updateLang()
	a.setTray(true)
	pSetTimer.Call(uintptr(a.hwnd), timerID, 400, 0)

	if firstRun && !hasArg("--autostart") {
		a.openSettings()
	}

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	a.eng.stop()
	a.removeTray()
}

func utf16Ptr(s string) *uint16 { return utf16(s) }

func registerMsg(name string) uintptr {
	r, _, _ := pRegisterWindowMsg.Call(uintptr(unsafe.Pointer(utf16(name))))
	return r
}

func (a *App) createWindow() {
	inst, _, _ := pGetModuleHandle.Call(0)
	cb := syscall.NewCallback(a.wndProc)
	wc := wndClassEx{
		WndProc:   cb,
		Instance:  inst,
		ClassName: utf16(appClass),
	}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	// Plain hidden top-level window (not message-only, so it receives
	// TaskbarCreated broadcasts).
	h, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(utf16(appClass))), uintptr(unsafe.Pointer(utf16("EasySwitcher"))), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	a.hwnd = windows.HWND(h)
}

func (a *App) reapply() { postMessage(a.hwnd, wmReapply, 0, 0) }

func (a *App) wndProc(hwnd, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case wmTray:
		switch uint32(l) {
		case wmRButtonUp:
			a.showMenu()
		case wmLButtonUp:
			a.openSettings()
		case nimUserClick:
			a.openSettingsPage(aboutPage)
		}
		return 0
	case wmTimer:
		a.tick()
		return 0
	case wmBalloon:
		a.balloon()
		return 0
	case wmOpenSet:
		a.openSettings()
		return 0
	case wmReapply:
		a.eng.refresh(true)
		a.updateLang()
		a.setTray(false)
		return 0
	case wmQuitApp:
		a.removeTray()
		pPostQuitMessage.Call(0)
		return 0
	}
	if a.taskbar != 0 && uint32(m) == a.taskbar {
		a.setTray(true)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, m, w, l)
	return r
}

// updateLang refreshes the cached layout; it ignores the shell and our own
// windows so clicking the tray does not flip the indicator.
func (a *App) updateLang() bool {
	fg := foregroundWindow()
	if fg == 0 {
		return false
	}
	_, pid := windowThreadPID(fg)
	if pid == a.eng.ownPID || shellClasses[windowClass(fg)] {
		return false
	}
	l, ok := currentLang()
	changed := l != a.curLang || ok != a.curOK
	a.curLang, a.curOK = l, ok
	if ok && l != layout.EN {
		a.eng.prefer.Store(int32(l))
	}
	return changed
}

func (a *App) tick() {
	a.ticks++
	changed := a.updateLang()
	if a.ticks%4 == 0 { // ~1.6 s: catches fullscreen toggles without a focus change
		a.eng.refresh(false)
	}
	if changed || a.tipText() != a.lastTip {
		a.setTray(false)
	}
}
