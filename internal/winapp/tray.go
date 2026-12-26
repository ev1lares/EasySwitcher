//go:build windows

package winapp

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmTray        = wmApp + 1
	wmOpenSet     = wmApp + 2
	wmReapply     = wmApp + 3
	wmQuitApp     = wmApp + 4
	wmBalloon     = wmApp + 5
	trayUID       = 1
	idToggle      = 1001
	idExcludeWord = 1002
	idExcludeApp  = 1003
	idSettings    = 1004
	idUpdate      = 1005
	idQuit        = 1006
	timerID       = 1
)

type iconKey struct {
	code string
	on   bool
}

// makeIconSize turns the rendered badge into an icon handle.
func makeIconSize(code string, on bool, size int) uintptr {
	px := renderIconPixels(code, on, size)
	color, _, _ := pCreateBitmap.Call(uintptr(size), uintptr(size), 1, 32, uintptr(unsafe.Pointer(&px[0])))
	maskBits := make([]byte, ((size+15)/16)*2*size) // 1 bpp, WORD-aligned rows, all zero
	mask, _, _ := pCreateBitmap.Call(uintptr(size), uintptr(size), 1, 1, uintptr(unsafe.Pointer(&maskBits[0])))
	ii := iconInfo{FIcon: 1, HbmMask: mask, HbmColor: color}
	h, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	pDeleteObject.Call(color)
	pDeleteObject.Call(mask)
	return h
}

// trayIcon returns a cached icon at the size Windows wants for the tray.
func (a *App) trayIcon(code string, on bool) uintptr {
	k := iconKey{code, on}
	if h := a.icons[k]; h != 0 {
		return h
	}
	n, _, _ := pGetSystemMetrics.Call(smCxSmIcon)
	size := int(n)
	if size < 16 {
		size = 16
	}
	h := makeIconSize(code, on, size)
	if a.icons == nil {
		a.icons = map[iconKey]uintptr{}
	}
	a.icons[k] = h
	return h
}

func (a *App) trayData(icon uintptr, tip string) *notifyIconData {
	d := &notifyIconData{
		CbSize: uint32(unsafe.Sizeof(notifyIconData{})),
		HWnd:   a.hwnd, UID: trayUID,
		Flags: nifMessage | nifIcon | nifTip, CallbackMessage: wmTray, HIcon: icon,
	}
	t, _ := windows.UTF16FromString(tip)
	copy(d.SzTip[:127], t)
	return d
}

// tipText is the tray tooltip: current layout and, when the app is idle, why.
func (a *App) tipText() string {
	code := "??"
	if a.curOK {
		code = a.curLang.Code()
	}
	tip := "EasySwitcher: " + code
	switch {
	case !a.cfg.Get().Enabled:
		tip += " (выключено в настройках)"
	case a.eng.guarded.Load():
		r, _ := a.eng.reason.Load().(string)
		if r == "" {
			r = "эта программа"
		}
		tip += " (не работает: " + r + ")"
	}
	return tip
}

func (a *App) setTray(add bool) {
	code := "??"
	if a.curOK {
		code = a.curLang.Code()
	}
	on := a.cfg.Get().Enabled && !a.eng.guarded.Load()
	tip := a.tipText()
	a.lastTip = tip
	op := uintptr(nimModify)
	if add {
		op = nimAdd
	}
	pShellNotifyIcon.Call(op, uintptr(unsafe.Pointer(a.trayData(a.trayIcon(code, on), tip))))
}

func (a *App) removeTray() {
	pShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(a.trayData(0, ""))))
	for k, h := range a.icons {
		if h != 0 {
			pDestroyIcon.Call(h)
		}
		delete(a.icons, k)
	}
}

func (a *App) showMenu() {
	m, _, _ := pCreatePopupMenu.Call()
	defer pDestroyMenu.Call(m)
	s := a.cfg.Get()

	flags := uintptr(mfString)
	if s.Enabled {
		flags |= mfChecked
	}
	pAppendMenu.Call(m, flags, idToggle, uintptr(unsafe.Pointer(utf16("Включено"))))
	pAppendMenu.Call(m, mfSeparator, 0, 0)

	w, _ := a.eng.lastWord.Load().(string)
	label := "Не переключать последнее слово"
	f := uintptr(mfString)
	if w != "" {
		label = "Не переключать «" + w + "»"
	} else {
		f |= mfGrayed
	}
	pAppendMenu.Call(m, f, idExcludeWord, uintptr(unsafe.Pointer(utf16(label))))

	app, _ := a.eng.lastApp.Load().(string)
	f = mfString
	label = "Отключить в этой программе"
	if app != "" {
		label = "Отключить в " + baseName(app)
	} else {
		f |= mfGrayed
	}
	pAppendMenu.Call(m, f, idExcludeApp, uintptr(unsafe.Pointer(utf16(label))))
	pAppendMenu.Call(m, mfSeparator, 0, 0)
	pAppendMenu.Call(m, mfString, idSettings, uintptr(unsafe.Pointer(utf16("Настройки…"))))
	pAppendMenu.Call(m, mfString, idUpdate, uintptr(unsafe.Pointer(utf16("Обновить из файла…"))))
	pAppendMenu.Call(m, mfSeparator, 0, 0)
	pAppendMenu.Call(m, mfString, idQuit, uintptr(unsafe.Pointer(utf16("Выход"))))

	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(uintptr(a.hwnd))
	cmd, _, _ := pTrackPopupMenu.Call(m, tpmReturnCmd|tpmNoNotify|tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, uintptr(a.hwnd), 0)
	postMessage(a.hwnd, 0, 0, 0)

	switch cmd {
	case idToggle:
		a.cfg.Update(func(s *settingsT) { s.Enabled = !s.Enabled })
		a.reapply()
	case idExcludeWord:
		if w != "" {
			a.cfg.Update(func(s *settingsT) { s.AddWord(w) })
		}
	case idExcludeApp:
		if app != "" {
			a.cfg.Update(func(s *settingsT) { s.AddApp(app) })
			a.reapply()
		}
	case idSettings:
		a.openSettings()
	case idUpdate:
		go a.updateFromFile(0)
	case idQuit:
		postMessage(a.hwnd, wmQuitApp, 0, 0)
	}
}
