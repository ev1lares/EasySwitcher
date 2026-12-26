//go:build windows

package winapp

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	winmm    = windows.NewLazySystemDLL("winmm.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	pSetWindowsHookEx     = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx  = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx       = user32.NewProc("CallNextHookEx")
	pGetMessage           = user32.NewProc("GetMessageW")
	pTranslateMessage     = user32.NewProc("TranslateMessage")
	pDispatchMessage      = user32.NewProc("DispatchMessageW")
	pPostMessage          = user32.NewProc("PostMessageW")
	pPostQuitMessage      = user32.NewProc("PostQuitMessage")
	pSetWinEventHook      = user32.NewProc("SetWinEventHook")
	pUnhookWinEvent       = user32.NewProc("UnhookWinEvent")
	pGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
	pGetWindowThreadPID   = user32.NewProc("GetWindowThreadProcessId")
	pGetKeyboardLayout    = user32.NewProc("GetKeyboardLayout")
	pGetKeyboardLayoutLst = user32.NewProc("GetKeyboardLayoutList")
	pGetKeyState          = user32.NewProc("GetKeyState")
	pGetAsyncKeyState     = user32.NewProc("GetAsyncKeyState")
	pSendInput            = user32.NewProc("SendInput")
	pGetWindowRect        = user32.NewProc("GetWindowRect")
	pGetWindowLongPtr     = user32.NewProc("GetWindowLongPtrW")
	pGetClassName         = user32.NewProc("GetClassNameW")
	pMonitorFromWindow    = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfo       = user32.NewProc("GetMonitorInfoW")
	pSetTimer             = user32.NewProc("SetTimer")
	pRegisterClassEx      = user32.NewProc("RegisterClassExW")
	pCreateWindowEx       = user32.NewProc("CreateWindowExW")
	pDefWindowProc        = user32.NewProc("DefWindowProcW")
	pDestroyWindow        = user32.NewProc("DestroyWindow")
	pFindWindow           = user32.NewProc("FindWindowW")
	pRegisterWindowMsg    = user32.NewProc("RegisterWindowMessageW")
	pCreatePopupMenu      = user32.NewProc("CreatePopupMenu")
	pAppendMenu           = user32.NewProc("AppendMenuW")
	pTrackPopupMenu       = user32.NewProc("TrackPopupMenu")
	pDestroyMenu          = user32.NewProc("DestroyMenu")
	pGetCursorPos         = user32.NewProc("GetCursorPos")
	pSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	pCreateIconIndirect   = user32.NewProc("CreateIconIndirect")
	pDestroyIcon          = user32.NewProc("DestroyIcon")
	pMessageBox           = user32.NewProc("MessageBoxW")
	pEnumWindows          = user32.NewProc("EnumWindows")
	pIsWindowVisible      = user32.NewProc("IsWindowVisible")
	pGetWindowText        = user32.NewProc("GetWindowTextW")
	pGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	pSetProcessDPIAware   = user32.NewProc("SetProcessDPIAware")

	pShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")

	pCreateBitmap = gdi32.NewProc("CreateBitmap")
	pDeleteObject = gdi32.NewProc("DeleteObject")

	pPlaySound = winmm.NewProc("PlaySoundW")

	pGetOpenFileName = comdlg32.NewProc("GetOpenFileNameW")

	pDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

	pQueryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")
	pGetModuleHandle           = kernel32.NewProc("GetModuleHandleW")
)

const (
	whKeyboardLL = 13

	wmKeyDown                = 0x0100
	wmKeyUp                  = 0x0101
	wmSysKeyDown             = 0x0104
	wmSysKeyUp               = 0x0105
	wmTimer                  = 0x0113
	wmApp                    = 0x8000
	wmCommand                = 0x0111
	wmDestroy                = 0x0002
	wmLButtonUp              = 0x0202
	wmRButtonUp              = 0x0205
	wmInputLangChangeRequest = 0x0050

	llkhfInjected = 0x10

	inputKeyboard     = 1
	keyeventfKeyUp    = 0x0002
	keyeventfUnicode  = 0x0004
	keyeventfScanCode = 0x0008

	vkShift   = 0x10
	vkControl = 0x11
	vkMenu    = 0x12
	vkCapital = 0x14
	vkLWin    = 0x5B
	vkRWin    = 0x5C
	vkBack    = 0x08
	vkReturn  = 0x0D
	vkSpace   = 0x20
	vkTab     = 0x09

	eventSystemForeground = 0x0003
	winEventOutOfContext  = 0

	gwlStyle                = -16
	wsCaption               = 0x00C00000
	monitorDefaultToNearest = 2

	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4

	mfString    = 0x0
	mfChecked   = 0x8
	mfGrayed    = 0x1
	mfSeparator = 0x800

	tpmReturnCmd   = 0x0100
	tpmNoNotify    = 0x0080
	tpmRightButton = 0x0002

	sndAsync     = 0x0001
	sndNoDefault = 0x0002
	sndMemory    = 0x0004

	processQueryLimited = 0x1000
	smCxSmIcon          = 49

	ofnFileMustExist = 0x1000
	ofnPathMustExist = 0x0800
	ofnNoChangeDir   = 0x0008
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

type msg struct {
	Hwnd    windows.HWND
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type kbdLLHook struct {
	VkCode    uint32
	ScanCode  uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type monitorInfo struct {
	CbSize  uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

// kbInput matches INPUT (keyboard variant) on 64-bit Windows: 40 bytes.
type kbInput struct {
	Type  uint32
	_     uint32
	Vk    uint16
	Scan  uint16
	Flags uint32
	Time  uint32
	_     uint32
	Extra uintptr
	_     [8]byte
}

type wndClassEx struct {
	CbSize     uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type notifyIconData struct {
	CbSize           uint32
	HWnd             windows.HWND
	UID              uint32
	Flags            uint32
	CallbackMessage  uint32
	HIcon            uintptr
	SzTip            [128]uint16
	State            uint32
	StateMask        uint32
	SzInfo           [256]uint16
	TimeoutOrVersion uint32
	SzInfoTitle      [64]uint16
	InfoFlags        uint32
	GuidItem         windows.GUID
	HBalloonIcon     uintptr
}

type iconInfo struct {
	FIcon    uint32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type openFileName struct {
	StructSize    uint32
	Owner         windows.HWND
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	FnHook        uintptr
	TemplateName  *uint16
	PvReserved    uintptr
	DwReserved    uint32
	FlagsEx       uint32
}

func utf16(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func foregroundWindow() windows.HWND {
	h, _, _ := pGetForegroundWindow.Call()
	return windows.HWND(h)
}

func windowThreadPID(h windows.HWND) (tid, pid uint32) {
	r, _, _ := pGetWindowThreadPID.Call(uintptr(h), uintptr(unsafe.Pointer(&pid)))
	return uint32(r), pid
}

func keyboardLayoutOf(tid uint32) uintptr {
	r, _, _ := pGetKeyboardLayout.Call(uintptr(tid))
	return r
}

func keyDown(vk int) bool {
	r, _, _ := pGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

func capsOn() bool {
	r, _, _ := pGetKeyState.Call(vkCapital)
	return r&1 != 0
}

func windowClass(h windows.HWND) string {
	var b [256]uint16
	n, _, _ := pGetClassName.Call(uintptr(h), uintptr(unsafe.Pointer(&b[0])), 256)
	return syscall.UTF16ToString(b[:n])
}

func windowTitle(h windows.HWND) string {
	var b [256]uint16
	n, _, _ := pGetWindowText.Call(uintptr(h), uintptr(unsafe.Pointer(&b[0])), 256)
	return syscall.UTF16ToString(b[:n])
}

func postMessage(h windows.HWND, m uint32, w, l uintptr) {
	pPostMessage.Call(uintptr(h), uintptr(m), w, l)
}

// imagePath returns the full path of the executable for pid using the least
// privileged right (PROCESS_QUERY_LIMITED_INFORMATION).
func imagePath(pid uint32) string {
	h, err := windows.OpenProcess(processQueryLimited, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var buf [1024]uint16
	n := uint32(len(buf))
	r, _, _ := pQueryFullProcessImageName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '\\' || p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

func keyboardLayouts() []uintptr {
	n, _, _ := pGetKeyboardLayoutLst.Call(0, 0)
	if n == 0 {
		return nil
	}
	buf := make([]uintptr, n)
	pGetKeyboardLayoutLst.Call(n, uintptr(unsafe.Pointer(&buf[0])))
	return buf
}
