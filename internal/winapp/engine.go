//go:build windows

package winapp

import (
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	utf16enc "unicode/utf16"
	"unsafe"

	"easyswitcher/internal/config"
	"easyswitcher/internal/dict"
	"easyswitcher/internal/games"
	"easyswitcher/internal/layout"

	"golang.org/x/sys/windows"
)

// gameClasses are window classes of common game engines. Matching them lets
// the guard decide without even opening the process.
var gameClasses = map[string]bool{
	"UnrealWindow": true, "UnityWndClass": true, "SDL_app": true, "Valve001": true,
	"CryENGINE": true, "LWJGL": true, "Respawn001": true, "FNLWNDCLASS": true,
}

var shellClasses = map[string]bool{
	"Progman": true, "WorkerW": true, "Shell_TrayWnd": true, "Shell_SecondaryTrayWnd": true,
}

const (
	typingIdle  = 5 * time.Second         // a pause this long starts a new word
	busyTimeout = 1500 * time.Millisecond // safety: never hold the keyboard longer
)

type queuedKey struct {
	scan uint16
	vk   uint16
	ext  bool
	down bool
	key  layout.Key
	word bool
}

type gameEntry struct {
	prefix string // lower-case folder with a trailing backslash
}

// Engine is the keyboard side of the app. The hook, the foreground events and
// all typing state live on the single message-loop thread; only the
// correction goroutine and the busy queue are shared (guarded by qmu).
type Engine struct {
	cfg   *config.Store
	dicts *dict.Dicts

	hook   uintptr
	winEvt uintptr

	guarded atomic.Bool
	reason  atomic.Value // string: why the guard is on (shown in the tray tooltip)
	ownPID  uint32

	// typing state (hook thread only)
	keys    []layout.Key
	lastKey time.Time
	swallow map[uint32]bool

	lastWord atomic.Value // string: last typed word, current layout text
	prefer   atomic.Int32 // layout.Lang of the RU/UK layout used last

	ctx   layout.Lang // language of the previous word in this sentence (hook thread; NumLangs = none)
	ctxAt time.Time

	busy      atomic.Bool
	busySince atomic.Int64 // unix nano
	qmu       sync.Mutex
	queue     []queuedKey
	pend      []layout.Key

	// foreground cache (hook thread only)
	lastFG  windows.HWND
	fgPID   uint32
	fgPath  string
	fgLower string
	lastApp atomic.Value // string: last non-own, non-shell program path

	gmu       sync.RWMutex
	gameList  []games.Game
	gameDirs  []gameEntry
	playSound func()

	hookCb  uintptr
	eventCb uintptr
}

func newEngine(cfg *config.Store, d *dict.Dicts) *Engine {
	e := &Engine{cfg: cfg, dicts: d, swallow: map[uint32]bool{}}
	e.ownPID = windows.GetCurrentProcessId()
	e.prefer.Store(int32(layout.RU))
	e.ctx = layout.NumLangs
	e.lastWord.Store("")
	e.reason.Store("")
	e.lastApp.Store("")
	e.hookCb = syscall.NewCallback(e.hookProc)
	e.eventCb = syscall.NewCallback(e.winEventProc)
	return e
}

func (e *Engine) games() []games.Game {
	e.gmu.RLock()
	defer e.gmu.RUnlock()
	return e.gameList
}

func (e *Engine) setGames(g []games.Game) {
	dirs := make([]gameEntry, 0, len(g))
	for _, x := range g {
		d := strings.ToLower(strings.ReplaceAll(x.Dir, "/", `\`))
		dirs = append(dirs, gameEntry{prefix: strings.TrimRight(d, `\`) + `\`})
	}
	e.gmu.Lock()
	e.gameList, e.gameDirs = g, dirs
	e.gmu.Unlock()
}

// ---- guard ---------------------------------------------------------------

func isFullscreen(h windows.HWND) bool {
	style, _, _ := pGetWindowLongPtr.Call(uintptr(h), uintptr(^uintptr(15))) // GWL_STYLE = -16
	if style&wsCaption == wsCaption {
		return false
	}
	var r rect
	if ok, _, _ := pGetWindowRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r))); ok == 0 {
		return false
	}
	mon, _, _ := pMonitorFromWindow.Call(uintptr(h), monitorDefaultToNearest)
	if mon == 0 {
		return false
	}
	mi := monitorInfo{CbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return false
	}
	return r.Left <= mi.Monitor.Left && r.Top <= mi.Monitor.Top &&
		r.Right >= mi.Monitor.Right && r.Bottom >= mi.Monitor.Bottom
}

// describeWindow names a window without opening its process: the title comes
// from the window itself, so nothing is attached to a possible game.
func describeWindow(kind string, h windows.HWND) string {
	t := []rune(windowTitle(h))
	if len(t) == 0 {
		return kind
	}
	if len(t) > 32 {
		t = append(t[:31], '…')
	}
	return kind + ": " + string(t)
}

// guardDecision says whether the foreground window must be left alone and
// records why. Order matters: window class and size first (no process handle
// is needed, so a possible game is never touched), program lists last.
func (e *Engine) guardDecision(fg windows.HWND) bool {
	e.reason.Store("")
	if fg == 0 {
		return false
	}
	_, pid := windowThreadPID(fg)
	if pid == e.ownPID {
		e.reason.Store("окно EasySwitcher")
		return true // never convert text typed into our own window
	}
	cls := windowClass(fg)
	if shellClasses[cls] {
		return false
	}
	if gameClasses[cls] {
		e.reason.Store(describeWindow("игра", fg))
		return true
	}
	if isFullscreen(fg) {
		e.reason.Store(describeWindow("полный экран", fg))
		return true
	}
	if pid != e.fgPID || e.fgPath == "" {
		e.fgPID = pid
		e.fgPath = imagePath(pid)
		e.fgLower = strings.ToLower(e.fgPath)
	}
	if e.fgPath == "" {
		return false
	}
	e.lastApp.Store(e.fgPath)
	s := e.cfg.Get()
	name := baseName(e.fgPath)
	if s.HasApp(name) {
		e.reason.Store(name)
		return true
	}
	if s.DetectGames {
		e.gmu.RLock()
		defer e.gmu.RUnlock()
		for i, g := range e.gameDirs {
			if strings.HasPrefix(e.fgLower, g.prefix) && !s.GameAllowed(e.gameList[i].Dir) {
				e.reason.Store(name)
				return true
			}
		}
	}
	return false
}

// refresh re-evaluates the guard and installs or removes the keyboard hook.
// When the hook is off nothing observes the keyboard at all.
func (e *Engine) refresh(force bool) {
	if force {
		e.fgPID = 0
	}
	fg := foregroundWindow()
	e.lastFG = fg
	g := e.guardDecision(fg)
	e.guarded.Store(g)
	want := e.cfg.Get().Enabled && !g
	if want && e.hook == 0 {
		h, _, _ := pSetWindowsHookEx.Call(whKeyboardLL, e.hookCb, mustModule(), 0)
		e.hook = h
		e.resetTyping()
	} else if !want && e.hook != 0 {
		pUnhookWindowsHookEx.Call(e.hook)
		e.hook = 0
		e.resetTyping()
	}
}

func mustModule() uintptr {
	h, _, _ := pGetModuleHandle.Call(0)
	return h
}

func (e *Engine) startEvents() {
	h, _, _ := pSetWinEventHook.Call(eventSystemForeground, eventSystemForeground, 0, e.eventCb, 0, 0, winEventOutOfContext)
	e.winEvt = h
}

func (e *Engine) stop() {
	if e.hook != 0 {
		pUnhookWindowsHookEx.Call(e.hook)
		e.hook = 0
	}
	if e.winEvt != 0 {
		pUnhookWinEvent.Call(e.winEvt)
		e.winEvt = 0
	}
}

func (e *Engine) winEventProc(hook, event, hwnd, idObject, idChild, thread, ms uintptr) uintptr {
	e.refresh(false)
	return 0
}

func (e *Engine) resetTyping() {
	e.keys = e.keys[:0]
	e.ctx = layout.NumLangs
	for k := range e.swallow {
		delete(e.swallow, k)
	}
}

// ---- layouts -------------------------------------------------------------

func hklFor(l layout.Lang) uintptr {
	for _, h := range keyboardLayouts() {
		if lg, ok := layout.FromLangID(uint16(h & 0xffff)); ok && lg == l {
			return h
		}
	}
	return 0
}

// currentLang returns the layout language of the foreground window's thread.
func currentLang() (layout.Lang, bool) {
	fg := foregroundWindow()
	if fg == 0 {
		return 0, false
	}
	tid, _ := windowThreadPID(fg)
	return layout.FromLangID(uint16(keyboardLayoutOf(tid) & 0xffff))
}

func (e *Engine) lookup(langs map[string]bool) layout.Lookup {
	return func(l layout.Lang, w string) (float64, bool) {
		if !langs[l.String()] {
			return 0, false
		}
		return e.dicts.Lookup(l, w)
	}
}

// ---- keyboard hook -------------------------------------------------------

func next(code, wParam, lParam uintptr) uintptr {
	r, _, _ := pCallNextHookEx.Call(0, code, wParam, lParam)
	return r
}

func (e *Engine) hookProc(code, wParam, lParam uintptr) (ret uintptr) {
	// A panic here would take the whole keyboard down with the process.
	defer func() {
		if r := recover(); r != nil {
			e.releaseBusy()
			ret = next(code, wParam, lParam)
		}
	}()
	if int32(code) < 0 {
		return next(code, wParam, lParam)
	}
	kb := (*kbdLLHook)(unsafe.Pointer(lParam))
	if kb.Flags&llkhfInjected != 0 {
		return next(code, wParam, lParam)
	}
	down := wParam == wmKeyDown || wParam == wmSysKeyDown
	up := wParam == wmKeyUp || wParam == wmSysKeyUp
	ext := kb.Flags&1 != 0

	if e.busy.Load() { // a correction is running: hold keys, replay afterwards
		if time.Since(time.Unix(0, e.busySince.Load())) > busyTimeout {
			e.releaseBusy() // watchdog: never leave the keyboard stuck
			return next(code, wParam, lParam)
		}
		if up {
			delete(e.swallow, kb.ScanCode)
		}
		e.qmu.Lock()
		e.queue = append(e.queue, queuedKey{scan: uint16(kb.ScanCode), vk: uint16(kb.VkCode), ext: ext, down: down,
			key: e.effectiveKey(uint16(kb.ScanCode)), word: layout.IsWordKey(uint16(kb.ScanCode)) && !ext})
		e.qmu.Unlock()
		return 1
	}
	if p := e.takePend(); p != nil {
		e.keys = append(e.keys[:0], p...)
		e.lastKey = time.Now()
	}
	if up {
		if e.swallow[kb.ScanCode] {
			delete(e.swallow, kb.ScanCode)
			return 1
		}
		return next(code, wParam, lParam)
	}
	if !down {
		return next(code, wParam, lParam)
	}

	// The foreground event can arrive after the first key of a new window:
	// re-check here so a game never sees the hook.
	if foregroundWindow() != e.lastFG {
		e.refresh(false)
		if e.hook == 0 {
			return next(code, wParam, lParam)
		}
	}

	if keyDown(vkControl) || keyDown(vkMenu) || keyDown(vkLWin) || keyDown(vkRWin) {
		e.keys = e.keys[:0]
		return next(code, wParam, lParam)
	}

	switch kb.VkCode {
	case vkSpace, vkReturn, vkTab:
		if e.tryCorrect(kb) {
			return 1
		}
		e.keys = e.keys[:0]
	case vkBack:
		if n := len(e.keys); n > 0 {
			e.keys = e.keys[:n-1]
		}
	case vkShift, 0xA0, 0xA1, vkCapital:
		// modifiers do not change the word
	default:
		if !ext && layout.IsWordKey(uint16(kb.ScanCode)) {
			if time.Since(e.lastKey) > typingIdle {
				e.keys = e.keys[:0]
			}
			e.keys = append(e.keys, e.effectiveKey(uint16(kb.ScanCode)))
			e.lastKey = time.Now()
		} else {
			e.keys = e.keys[:0]
		}
	}
	return next(code, wParam, lParam)
}

func (e *Engine) releaseBusy() {
	e.qmu.Lock()
	e.queue, e.pend = nil, nil
	e.busy.Store(false)
	e.qmu.Unlock()
}

func (e *Engine) effectiveKey(scan uint16) layout.Key {
	shift := keyDown(vkShift)
	if cur, ok := currentLang(); ok && layout.IsLetter(scan, cur) && capsOn() {
		shift = !shift
	}
	return layout.Key{Scan: scan, Shift: shift}
}

// tryCorrect runs on the hook thread when a word boundary key goes down.
// It returns true when it takes over the key (the word will be re-typed).
func (e *Engine) tryCorrect(kb *kbdLLHook) bool {
	n := len(e.keys)
	endOfSentence := kb.VkCode != vkSpace
	if n < 1 || time.Since(e.lastKey) > typingIdle {
		if endOfSentence {
			e.ctx = layout.NumLangs
		}
		return false
	}
	cur, ok := currentLang()
	if !ok {
		return false
	}
	if cur != layout.EN {
		e.prefer.Store(int32(cur))
	}
	s := e.cfg.Get()
	if !s.Langs[cur.String()] {
		return false
	}
	ctx := e.ctx
	if time.Since(e.ctxAt) > typingIdle {
		ctx = layout.NumLangs
	}
	prefer := layout.Lang(e.prefer.Load())
	e.lastWord.Store(strings.ToLower(layout.Render(e.keys, cur)))
	var res layout.Result
	if n == 1 {
		enabled := func(l layout.Lang) bool { return s.Langs[l.String()] }
		res = layout.DecideSingle(e.keys[0], cur, ctx, prefer, enabled, s.HasWord)
	} else {
		res = layout.Decide(e.keys, cur, e.lookup(s.Langs), s.HasWord, prefer)
	}
	// Remember the language of this word for the next one.
	final := cur
	if res.Switch {
		final = res.Target
	}
	e.ctx, e.ctxAt = final, time.Now()
	if endOfSentence {
		e.ctx = layout.NumLangs
	}
	if !res.Switch {
		return false
	}
	hkl := hklFor(res.Target)
	if hkl == 0 {
		return false
	}
	trail := layout.Render(e.keys[res.Core:], cur)
	e.keys = e.keys[:0]
	e.swallow[kb.ScanCode] = true
	e.busySince.Store(time.Now().UnixNano())
	e.busy.Store(true)
	go e.correct(foregroundWindow(), n, res.Text+trail, hkl, uint16(kb.ScanCode), kb.Flags&1 != 0, s.Sound, strings.ToLower(res.Typed))
	return true
}

// correct re-types the word. It runs off the hook thread so the hook returns
// immediately (Windows drops slow low-level hooks).
func (e *Engine) correct(fg windows.HWND, nKeys int, text string, hkl uintptr, bScan uint16, bExt bool, sound bool, typedLower string) {
	defer func() {
		if r := recover(); r != nil {
			e.releaseBusy()
		}
	}()
	time.Sleep(8 * time.Millisecond)
	sendBackspaces(nKeys)
	sendText(text)
	time.Sleep(15 * time.Millisecond)
	postMessage(fg, wmInputLangChangeRequest, 0, hkl)
	time.Sleep(45 * time.Millisecond)
	sendScan(bScan, bExt, true)
	sendScan(bScan, bExt, false)
	if sound && e.playSound != nil {
		e.playSound()
	}
	e.lastWord.Store(typedLower)

	// Replay keys the user typed meanwhile and remember the ones that start
	// the next word, so the buffer stays in step.
	var pend []layout.Key
	for {
		e.qmu.Lock()
		q := e.queue
		e.queue = nil
		if len(q) == 0 {
			e.pend = pend
			e.busy.Store(false)
			e.qmu.Unlock()
			return
		}
		e.qmu.Unlock()
		for _, k := range q {
			sendScan(k.scan, k.ext, k.down)
			if !k.down {
				continue
			}
			switch {
			case k.vk == vkShift || k.vk == 0xA0 || k.vk == 0xA1 || k.vk == vkCapital:
			case k.word:
				pend = append(pend, k.key)
			default:
				pend = pend[:0]
			}
		}
	}
}

func (e *Engine) takePend() []layout.Key {
	e.qmu.Lock()
	p := e.pend
	e.pend = nil
	e.qmu.Unlock()
	return p
}

// ---- input injection -----------------------------------------------------

func sendInputs(in []kbInput) {
	if len(in) == 0 {
		return
	}
	pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}

func sendBackspaces(n int) {
	in := make([]kbInput, 0, n*2)
	for i := 0; i < n; i++ {
		in = append(in,
			kbInput{Type: inputKeyboard, Vk: vkBack, Scan: 0x0E},
			kbInput{Type: inputKeyboard, Vk: vkBack, Scan: 0x0E, Flags: keyeventfKeyUp})
	}
	sendInputs(in)
}

func sendText(s string) {
	u := utf16enc.Encode([]rune(s))
	in := make([]kbInput, 0, len(u)*2)
	for _, c := range u {
		in = append(in,
			kbInput{Type: inputKeyboard, Scan: c, Flags: keyeventfUnicode},
			kbInput{Type: inputKeyboard, Scan: c, Flags: keyeventfUnicode | keyeventfKeyUp})
	}
	sendInputs(in)
}

func sendScan(scan uint16, ext bool, down bool) {
	f := uint32(keyeventfScanCode)
	if ext {
		f |= 0x0001 // KEYEVENTF_EXTENDEDKEY
	}
	if !down {
		f |= keyeventfKeyUp
	}
	sendInputs([]kbInput{{Type: inputKeyboard, Scan: scan, Flags: f}})
}
