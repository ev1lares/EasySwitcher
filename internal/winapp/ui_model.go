package winapp

import (
	"math"
	"strings"
	"unicode"

	"easyswitcher/internal/config"
	"easyswitcher/internal/games"
)

// Logical window size and layout metrics (device pixels = logical * scale).
const (
	uiW, uiH = 900.0, 620.0
	sideW    = 216.0
	contX    = sideW + 32
	contW    = uiW - contX - 32
	rowH     = 56.0
)

// RunningApp is a visible program offered in the "running programs" list.
type RunningApp struct{ Name, Path, Title string }

// Update statuses shown on the About page.
const (
	UpIdle = iota
	UpChecking
	UpLatest
	UpAvailable
	UpInstalling
	UpError
)

// UpdateInfo is the state of the update check.
type UpdateInfo struct {
	Status  int
	Version string // newest version when available
	Notes   string // plain-text changelog
	Err     string
}

// Host is everything the settings window needs from the application.
type Host interface {
	Settings() *config.Settings
	Games() []games.Game
	Running() []RunningApp
	SetBool(key string, v bool) // enabled, autostart, sound, detectGames
	SetLang(code string, v bool)
	AddWord(w string)
	RemoveWord(w string)
	AddApp(pathOrName string)
	RemoveApp(name string)
	SetGameBlocked(dir string, blocked bool)
	Rescan()
	PickExe() string
	UpdateFromFile()
	Info() (version, dir string)
	Update() UpdateInfo
	CheckUpdates()
	InstallUpdate()
}

// Key is an editing key for the text field.
type Key int

const (
	KeyLeft Key = iota
	KeyRight
	KeyHome
	KeyEnd
	KeyBackspace
	KeyDelete
	KeyEnter
	KeySelectAll
)

// Cursor kinds returned by CursorAt.
const (
	CursorArrow = iota
	CursorHand
	CursorIBeam
)

type hit struct {
	x, y, w, h float64
	id         string
}

type textInput struct {
	text  []rune
	caret int
	sel   bool // everything selected
}

// UI is an immediate-mode settings window: Draw paints the current page and
// records the clickable areas; the input methods change state.
type UI struct {
	host Host

	page    int
	hover   string
	scroll  float64
	maxScr  float64
	hits    []hit
	focus   bool
	caretOn bool
	input   textInput
	showRun bool
	running []RunningApp
}

func newUI(h Host) *UI { return &UI{host: h, caretOn: true} }

var pageNames = []string{"Основные", "Слова-исключения", "Программы", "О программе"}

// ---- drawing helpers -----------------------------------------------------

func (u *UI) addHit(x, y, w, h float64, id string) { u.hits = append(u.hits, hit{x, y, w, h, id}) }

func (u *UI) card(r *Renderer, x, y, w, h float64) {
	r.fillRR(x, y, w, h, 16, colCard, nil)
	r.strokeRR(x, y, w, h, 16, 1, colCardLn)
}

func (u *UI) sep(r *Renderer, x, y, w float64) { r.fillRR(x, y, w, 1/r.s, 0, colLine, nil) }

func (u *UI) toggle(r *Renderer, x, cy float64, on bool, id string) {
	y := cy - 12
	if on {
		c2 := colV2
		r.glow(x, y, 42, 24, 12, 7, colV1.withA(.55))
		r.fillRR(x, y, 42, 24, 12, colV1, &c2)
	} else {
		r.fillRR(x, y, 42, 24, 12, c(255, 255, 255, .16), nil)
	}
	kx := x + 3
	if on {
		kx = x + 21
	}
	r.fillRR(kx, y+3, 18, 18, 9, c(0, 0, 0, .25), nil) // soft shadow
	r.fillRR(kx, y+2.5, 18, 18, 9, c(255, 255, 255, 1), nil)
	u.addHit(x-4, y-6, 50, 36, id)
}

func (u *UI) button(r *Renderer, x, y, w, h float64, label, id string, primary bool) {
	hov := u.hover == id
	if primary {
		c2 := colV2.withA(.78)
		r.glow(x, y, w, h, 12, 9, colV1.withA(.38))
		r.fillRR(x, y, w, h, 12, colV1.withA(.92), &c2)
		r.strokeRR(x, y, w, h, 12, 1, c(255, 255, 255, .22))
		if hov {
			r.fillRR(x, y, w, h, 12, c(255, 255, 255, .10), nil)
		}
	} else {
		a := .07
		if hov {
			a = .12
		}
		r.fillRR(x, y, w, h, 12, c(255, 255, 255, a), nil)
		r.strokeRR(x, y, w, h, 12, 1, c(255, 255, 255, .18))
	}
	px := 14.0
	if h < 40 {
		px = 13
	}
	tw := r.measure(label, px, true)
	r.text(x+(w-tw)/2, y+h/2, label, px, true, c(255, 255, 255, 1))
	u.addHit(x, y, w, h, id)
}

func (u *UI) buttonW(r *Renderer, label string, small bool) float64 {
	px := 14.0
	if small {
		px = 13
	}
	return r.measure(label, px, true) + 40
}

func (u *UI) rowText(r *Renderer, x, cy float64, title, sub string, maxW float64) {
	if sub == "" {
		r.text(x, cy, r.fit(title, 15, false, maxW), 15, false, colFg)
		return
	}
	r.text(x, cy-10, r.fit(title, 15, false, maxW), 15, false, colFg)
	r.text(x, cy+10, r.fit(sub, 13, false, maxW), 13, false, colFg2)
}

func (u *UI) closeBtn(r *Renderer, right, cy float64, id string) {
	x, y := right-32, cy-16
	if u.hover == id {
		r.fillRR(x, y, 32, 32, 10, colHover.withA(.10), nil)
	}
	tw := r.measure("×", 22, false)
	r.text(x+(32-tw)/2, cy-1, "×", 22, false, colFg2)
	u.addHit(x, y, 32, 32, id)
}

func (u *UI) pill(r *Renderer, right, cy float64, label string, strong bool) float64 {
	w := r.measure(label, 12, true) + 20
	x := right - w
	if strong {
		r.fillRR(x, cy-11, w, 22, 11, colV2.withA(.20), nil)
		r.text(x+10, cy, label, 12, true, c(221, 214, 254, 1))
	} else {
		r.fillRR(x, cy-11, w, 22, 11, c(255, 255, 255, .09), nil)
		r.text(x+10, cy, label, 12, true, c(255, 255, 255, .72))
	}
	return w
}

func (u *UI) section(r *Renderer, x, y float64, label string) {
	r.text(x, y+8, strings.ToUpper(label), 12, true, colFg3)
}

func (u *UI) header(r *Renderer, y *float64, title, sub string) {
	r.text(contX, *y+15, title, 24, true, colFg)
	r.text(contX, *y+46, sub, 14, false, colFg2)
	*y += 66
}

func (u *UI) wrap(r *Renderer, s string, px, maxW float64) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(s) {
		t := w
		if cur != "" {
			t = cur + " " + w
		}
		if cur != "" && r.measure(t, px, false) > maxW {
			lines = append(lines, cur)
			cur = w
		} else {
			cur = t
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func (u *UI) note(r *Renderer, y *float64, s string) {
	for _, l := range u.wrap(r, s, 13, contW) {
		r.text(contX, *y+9, l, 13, false, colFg3)
		*y += 20
	}
}

// ---- Draw ----------------------------------------------------------------

// Draw paints the whole window.
func (u *UI) Draw(r *Renderer) {
	r.begin()
	u.hits = u.hits[:0]
	u.drawSidebar(r)

	r.setClip(sideW, 0, uiW-sideW, uiH)
	y := 24 - u.scroll
	switch u.page {
	case 0:
		u.pageGeneral(r, &y)
	case 1:
		u.pageWords(r, &y)
	case 2:
		u.pageApps(r, &y)
	case 3:
		u.pageAbout(r, &y)
	}
	total := y + u.scroll + 24
	u.maxScr = math.Max(0, total-uiH)
	if u.scroll > u.maxScr {
		u.scroll = u.maxScr
	}
	if u.maxScr > 0 { // slim scroll bar
		th := math.Max(40, uiH*uiH/total)
		ty := (uiH - th) * u.scroll / u.maxScr
		r.fillRR(uiW-9, ty+2, 4, th-4, 2, c(255, 255, 255, .22), nil)
	}
	r.setClip(0, 0, uiW, uiH)
}

func (u *UI) drawSidebar(r *Renderer) {
	r.fillRR(0, 0, sideW, uiH, 0, c(255, 255, 255, .03), nil)
	r.fillRR(sideW-1/r.s, 0, 1/r.s, uiH, 0, colLine, nil)

	c2 := colV3
	r.glow(24, 22, 24, 24, 8, 8, colV2.withA(.5))
	r.fillRR(24, 22, 24, 24, 8, colV1, &c2)
	r.text(58, 34, "EasySwitcher", 15, true, colFg)

	for i, name := range pageNames {
		x, y, w, h := 12.0, 68+float64(i)*44, sideW-24, 40.0
		id := "nav:" + string(rune('0'+i))
		switch {
		case u.page == i:
			r.fillRR(x, y, w, h, 12, colV2.withA(.18), nil)
			r.strokeRR(x, y, w, h, 12, 1, colV2.withA(.38))
			r.fillRR(x+8, y+11, 3, 18, 1.5, colV2, nil)
			r.text(x+22, y+h/2, name, 14, true, c(255, 255, 255, 1))
		case u.hover == id:
			r.fillRR(x, y, w, h, 12, colHover, nil)
			r.text(x+22, y+h/2, name, 14, false, c(255, 255, 255, .85))
		default:
			r.text(x+22, y+h/2, name, 14, false, c(255, 255, 255, .68))
		}
		u.addHit(x, y, w, h, id)
	}
}

func (u *UI) pageGeneral(r *Renderer, y *float64) {
	s := u.host.Settings()
	u.header(r, y, "Основные", "Общие настройки автопереключения.")

	rows := []struct {
		title, sub, key string
		on              bool
	}{
		{"Автопереключение включено", "Можно быстро выключить из меню в трее", "enabled", s.Enabled},
		{"Запускать вместе с Windows", "Программа стартует сама и следит, чтобы запись не пропала", "autostart", s.Autostart},
		{"Тихий звук при исправлении", "Короткий сигнал, когда слово заменено", "sound", s.Sound},
		{"Проверять обновления", "Через GitHub, установка только с вашего согласия", "checkUpdates", !s.NoUpdates},
	}
	h := rowH * float64(len(rows))
	u.card(r, contX, *y, contW, h)
	for i, row := range rows {
		cy := *y + rowH*float64(i) + rowH/2
		if i > 0 {
			u.sep(r, contX+1, *y+rowH*float64(i), contW-2)
		}
		u.rowText(r, contX+18, cy, row.title, row.sub, contW-120)
		u.toggle(r, contX+contW-18-42, cy, row.on, "sw:"+row.key)
	}
	*y += h + 16

	u.card(r, contX, *y, contW, rowH+68)
	u.rowText(r, contX+18, *y+rowH/2, "Языки", "Между какими раскладками переключать", contW-36)
	cx := contX + 18
	for _, l := range []struct{ code, label, name string }{{"EN", "EN", "English (US)"}, {"RU", "RU", "Русский"}, {"UK", "UA", "Українська"}} {
		w := u.chip(r, cx, *y+rowH+8, l.label, l.name, s.Langs[l.code], "lang:"+l.code)
		cx += w + 10
	}
	*y += rowH + 68 + 16
	u.note(r, y, "Слово исправляется после пробела, Enter или Tab. Если оно не похоже ни на один язык или подходит сразу к двум, раскладка не меняется.")
}

func (u *UI) chip(r *Renderer, x, y float64, badge, name string, on bool, id string) float64 {
	bw := r.measure(badge, 11, true) + 12
	w := 14 + bw + 10 + r.measure(name, 14, false) + 16
	h := 40.0
	if on {
		r.fillRR(x, y, w, h, 12, colV2.withA(.18), nil)
		r.strokeRR(x, y, w, h, 12, 1, colV2.withA(.42))
	} else {
		r.fillRR(x, y, w, h, 12, c(255, 255, 255, .05), nil)
		r.strokeRR(x, y, w, h, 12, 1, c(255, 255, 255, .12))
		if u.hover == id {
			r.fillRR(x, y, w, h, 12, colHover, nil)
		}
	}
	bc := c(255, 255, 255, .10)
	if on {
		bc = colV2.withA(.35)
	}
	r.fillRR(x+14, y+h/2-10, bw, 20, 6, bc, nil)
	r.text(x+14+6, y+h/2, badge, 11, true, c(255, 255, 255, 1))
	tc := colFg2
	if on {
		tc = c(255, 255, 255, 1)
	}
	r.text(x+14+bw+10, y+h/2, name, 14, false, tc)
	u.addHit(x, y, w, h, id)
	return w
}

func (u *UI) pageWords(r *Renderer, y *float64) {
	s := u.host.Settings()
	u.header(r, y, "Слова-исключения", "Эти слова приложение не переключает автоматически.")

	// input + add button
	bw := u.buttonW(r, "Добавить", false)
	fw := contW - bw - 10
	u.field(r, contX, *y, fw, 44)
	u.button(r, contX+fw+10, *y, bw, 44, "Добавить", "word:add", true)
	*y += 44 + 16

	n := len(s.Words)
	listH := 36.0
	if n == 0 {
		listH += rowH
	} else {
		listH += 44 * float64(n)
	}
	u.card(r, contX, *y, contW, listH)
	label := plural(n, "слово", "слова", "слов")
	r.text(contX+18, *y+18, strings.ToUpper(itoa(n)+" "+label), 12, true, colFg3)
	u.sep(r, contX+1, *y+36, contW-2)
	if n == 0 {
		r.text(contX+18, *y+36+rowH/2, "Список пуст. Слова можно добавить и из меню в трее.", 14, false, colFg3)
	}
	for i, w := range s.Words {
		cy := *y + 36 + 44*float64(i) + 22
		if i > 0 {
			u.sep(r, contX+1, cy-22, contW-2)
		}
		r.text(contX+18, cy, r.fit(w, 15, false, contW-100), 15, false, colFg)
		u.closeBtn(r, contX+contW-8, cy, "word:del:"+w)
	}
	*y += listH + 16
}

// field draws the single-line text input.
func (u *UI) field(r *Renderer, x, y, w, h float64) {
	r.fillRR(x, y, w, h, 12, colInputBg, nil)
	ln := c(255, 255, 255, .14)
	if u.focus {
		ln = colV2.withA(.75)
		r.glow(x, y, w, h, 12, 6, colV1.withA(.25))
	}
	r.strokeRR(x, y, w, h, 12, 1, ln)
	cy := y + h/2
	txt := string(u.input.text)
	if txt == "" {
		r.text(x+16, cy, "Введите слово", 14, false, colFg3)
	} else {
		if u.input.sel && u.focus {
			tw := r.measure(txt, 14, false)
			r.fillRR(x+16, cy-10, tw, 20, 4, colV1.withA(.55), nil)
		}
		r.text(x+16, cy, txt, 14, false, c(255, 255, 255, 1))
	}
	if u.focus && u.caretOn && !u.input.sel {
		cx := x + 16 + r.measure(string(u.input.text[:u.input.caret]), 14, false)
		r.fillRR(cx, cy-9, 1.5, 18, 0, c(255, 255, 255, .95), nil)
	}
	u.addHit(x, y, w, h, "input")
}

func (u *UI) pageApps(r *Renderer, y *float64) {
	s := u.host.Settings()
	gl := u.host.Games()
	u.header(r, y, "Программы", "В этих программах и играх автопереключение отключено.")

	u.card(r, contX, *y, contW, rowH)
	u.rowText(r, contX+18, *y+rowH/2, "Определять игры автоматически", "Полноэкранные окна, игровые движки и игры из Steam, Epic и GOG", contW-120)
	u.toggle(r, contX+contW-18-42, *y+rowH/2, s.DetectGames, "sw:detectGames")
	*y += rowH + 22

	u.section(r, contX, *y, "Найденные игры ("+itoa(len(gl))+")")
	*y += 24
	gh := rowH
	if len(gl) > 0 {
		gh = rowH * float64(len(gl))
	}
	u.card(r, contX, *y, contW, gh)
	if len(gl) == 0 {
		r.text(contX+18, *y+rowH/2, "Игры не найдены. Добавьте их вручную ниже.", 14, false, colFg3)
	}
	for i, g := range gl {
		cy := *y + rowH*float64(i) + rowH/2
		if i > 0 {
			u.sep(r, contX+1, cy-rowH/2, contW-2)
		}
		blocked := !s.GameAllowed(g.Dir)
		tx := contX + contW - 18 - 42
		u.toggle(r, tx, cy, blocked, "game:"+g.Dir)
		label := "Разрешено"
		if blocked {
			label = "Не работает"
		}
		pw := u.pill(r, tx-12, cy, label, blocked)
		u.rowText(r, contX+18, cy, g.Name, g.Source+" · "+g.Dir, contW-36-pw-70)
	}
	*y += gh + 12
	u.button(r, contX, *y, u.buttonW(r, "Обновить список игр", true), 34, "Обновить список игр", "rescan", false)
	*y += 34 + 24

	u.section(r, contX, *y, "Ваши программы")
	*y += 24
	ah := rowH
	if len(s.Apps) > 0 {
		ah = rowH * float64(len(s.Apps))
	}
	u.card(r, contX, *y, contW, ah)
	if len(s.Apps) == 0 {
		r.text(contX+18, *y+rowH/2, "Список пуст.", 14, false, colFg3)
	}
	for i, a := range s.Apps {
		cy := *y + rowH*float64(i) + rowH/2
		if i > 0 {
			u.sep(r, contX+1, cy-rowH/2, contW-2)
		}
		u.mark(r, contX+18, cy, a.Name)
		u.rowText(r, contX+18+36+14, cy, a.Name, a.Path, contW-18-36-14-60)
		u.closeBtn(r, contX+contW-8, cy, "app:del:"+a.Name)
	}
	*y += ah + 12
	w1 := u.buttonW(r, "+ Выбрать файл .exe", false)
	u.button(r, contX, *y, w1, 44, "+ Выбрать файл .exe", "pick", false)
	w2 := u.buttonW(r, "Из запущенных программ", false)
	u.button(r, contX+w1+10, *y, w2, 44, "Из запущенных программ", "run", false)
	*y += 44 + 16

	if u.showRun {
		rh := 48.0
		n := len(u.running)
		h := rh * float64(max(n, 1))
		u.card(r, contX, *y, contW, h)
		if n == 0 {
			r.text(contX+18, *y+rh/2, "Нет открытых окон.", 14, false, colFg3)
		}
		for i, a := range u.running {
			cy := *y + rh*float64(i) + rh/2
			if i > 0 {
				u.sep(r, contX+1, cy-rh/2, contW-2)
			}
			bw := u.buttonW(r, "Добавить", true)
			u.button(r, contX+contW-12-bw, cy-17, bw, 34, "Добавить", "run:add:"+a.Path, false)
			u.rowText(r, contX+18, cy, a.Name, a.Title, contW-36-bw-12)
		}
		*y += h + 16
	}
}

func (u *UI) mark(r *Renderer, x, cy float64, name string) {
	r.fillRR(x, cy-18, 36, 36, 10, colV2.withA(.16), nil)
	r.strokeRR(x, cy-18, 36, 36, 10, 1, colV2.withA(.28))
	ini := strings.ToUpper(firstRunes(name, 2))
	tw := r.measure(ini, 13, true)
	r.text(x+(36-tw)/2, cy, ini, 13, true, c(221, 214, 254, 1))
}

func (u *UI) pageAbout(r *Renderer, y *float64) {
	ver, dir := u.host.Info()
	up := u.host.Update()
	u.header(r, y, "О программе", "EasySwitcher "+ver)

	u.card(r, contX, *y, contW, rowH)
	u.rowText(r, contX+18, *y+rowH/2, "Папка программы", dir, contW-36)
	*y += rowH + 22

	u.section(r, contX, *y, "Обновление")
	*y += 24

	title, sub, btn, btnID := "", "", "", ""
	primary := false
	switch up.Status {
	case UpChecking:
		title, sub = "Проверяем обновления…", "Подождите несколько секунд"
	case UpLatest:
		title, sub, btn, btnID = "У вас последняя версия", "Установлена "+ver, "Проверить снова", "up:check"
	case UpAvailable:
		title, sub, btn, btnID, primary = "Доступна версия "+up.Version, "Установлена "+ver, "Обновить", "up:install", true
	case UpInstalling:
		title, sub = "Устанавливаем обновление…", "Программа перезапустится сама"
	case UpError:
		title, sub, btn, btnID = "Не удалось обновить", up.Err, "Повторить", "up:check"
	default:
		title, sub, btn, btnID = "Проверка обновлений", "Установлена "+ver, "Проверить", "up:check"
	}

	// changelog lines (wrapped) for the "available" state
	var lines []string
	if up.Status == UpAvailable && up.Notes != "" {
		for _, ln := range strings.Split(up.Notes, "\n") {
			if ln == "" {
				lines = append(lines, "")
				continue
			}
			lines = append(lines, u.wrap(r, ln, 14, contW-36)...)
		}
	}
	notesH := 0.0
	if len(lines) > 0 {
		notesH = 44
		for _, l := range lines {
			if l == "" {
				notesH += 10
			} else {
				notesH += 22
			}
		}
		notesH += 6
	}
	h := rowH*2 + notesH
	u.card(r, contX, *y, contW, h)

	bw := 0.0
	if btn != "" {
		bw = u.buttonW(r, btn, true)
		u.button(r, contX+contW-18-bw, *y+rowH/2-17, bw, 34, btn, btnID, primary)
	}
	u.rowText(r, contX+18, *y+rowH/2, title, sub, contW-bw-60)

	if notesH > 0 {
		ny := *y + rowH
		u.sep(r, contX+1, ny, contW-2)
		r.text(contX+18, ny+24, "ЧТО НОВОГО", 12, true, colFg3)
		cy := ny + 52
		for _, l := range lines {
			if l == "" {
				cy += 10
				continue
			}
			r.text(contX+18, cy, l, 14, false, colFg)
			cy += 22
		}
	}

	fy := *y + rowH + notesH
	u.sep(r, contX+1, fy, contW-2)
	fb := u.buttonW(r, "Обновить из файла…", true)
	u.rowText(r, contX+18, fy+rowH/2, "Обновление из файла", "Выберите update.zip, если нет доступа к интернету", contW-fb-60)
	u.button(r, contX+contW-18-fb, fy+rowH/2-17, fb, 34, "Обновить из файла…", "upd", false)
	*y += h + 16
	u.note(r, y, "Программа обращается к GitHub, чтобы узнать о новой версии: отправляется только ваш IP-адрес. Обновление проверяется цифровой подписью и ставится только по вашей кнопке.")
}

// SetPage opens the given page (used when the window is raised from a notification).
func (u *UI) SetPage(i int) {
	if i >= 0 && i < len(pageNames) {
		u.page, u.scroll, u.showRun, u.focus = i, 0, false, false
	}
}

// ---- input ---------------------------------------------------------------

func (u *UI) hitAt(x, y float64) string {
	for i := len(u.hits) - 1; i >= 0; i-- {
		h := u.hits[i]
		if x >= h.x && x < h.x+h.w && y >= h.y && y < h.y+h.h {
			// content hits must lie inside the right pane
			if !strings.HasPrefix(h.id, "nav:") && x < sideW {
				continue
			}
			return h.id
		}
	}
	return ""
}

// MouseMove returns true when the hovered element changed (needs a repaint).
func (u *UI) MouseMove(x, y float64) bool {
	id := u.hitAt(x, y)
	if id == u.hover {
		return false
	}
	u.hover = id
	return true
}

// CursorAt reports which mouse cursor fits the position.
func (u *UI) CursorAt(x, y float64) int {
	switch id := u.hitAt(x, y); {
	case id == "":
		return CursorArrow
	case id == "input":
		return CursorIBeam
	default:
		return CursorHand
	}
}

// Wheel scrolls the page; delta is in "notches" (positive = up).
func (u *UI) Wheel(notches float64) bool {
	old := u.scroll
	u.scroll = math.Max(0, math.Min(u.maxScr, u.scroll-notches*56))
	return u.scroll != old
}

// Click handles a left click at logical position (x, y). The renderer is
// needed to place the caret inside the text field.
func (u *UI) Click(x, y float64, r *Renderer) {
	id := u.hitAt(x, y)
	u.focus = id == "input"
	u.input.sel = false
	if id != "input" {
		u.caretOn = true
	}
	switch {
	case id == "input":
		if u.input.caret > len(u.input.text) {
			u.input.caret = len(u.input.text)
		}
		rel := x - (contX + 16)
		best, bd := 0, math.MaxFloat64
		for i := 0; i <= len(u.input.text); i++ {
			d := math.Abs(r.measure(string(u.input.text[:i]), 14, false) - rel)
			if d < bd {
				best, bd = i, d
			}
		}
		u.input.caret = best
	case strings.HasPrefix(id, "nav:"):
		u.page = int(id[4] - '0')
		u.scroll = 0
		u.showRun = false
		u.focus = false
	case strings.HasPrefix(id, "sw:"):
		key := strings.TrimPrefix(id, "sw:")
		s := u.host.Settings()
		var cur bool
		switch key {
		case "enabled":
			cur = s.Enabled
		case "autostart":
			cur = s.Autostart
		case "sound":
			cur = s.Sound
		case "detectGames":
			cur = s.DetectGames
		case "checkUpdates":
			cur = !s.NoUpdates
		}
		u.host.SetBool(key, !cur)
	case strings.HasPrefix(id, "lang:"):
		code := strings.TrimPrefix(id, "lang:")
		u.host.SetLang(code, !u.host.Settings().Langs[code])
	case id == "word:add":
		u.addWord()
	case strings.HasPrefix(id, "word:del:"):
		u.host.RemoveWord(strings.TrimPrefix(id, "word:del:"))
	case strings.HasPrefix(id, "app:del:"):
		u.host.RemoveApp(strings.TrimPrefix(id, "app:del:"))
	case strings.HasPrefix(id, "game:"):
		dir := strings.TrimPrefix(id, "game:")
		u.host.SetGameBlocked(dir, u.host.Settings().GameAllowed(dir))
	case id == "rescan":
		u.host.Rescan()
	case id == "pick":
		u.host.PickExe()
	case id == "run":
		u.showRun = !u.showRun
		if u.showRun {
			u.running = u.host.Running()
		}
	case strings.HasPrefix(id, "run:add:"):
		u.host.AddApp(strings.TrimPrefix(id, "run:add:"))
		u.showRun = false
	case id == "upd":
		u.host.UpdateFromFile()
	case id == "up:check":
		u.host.CheckUpdates()
	case id == "up:install":
		u.host.InstallUpdate()
	}
}

func (u *UI) addWord() {
	w := strings.TrimSpace(string(u.input.text))
	if w != "" {
		u.host.AddWord(w)
	}
	u.input = textInput{}
}

// Focused reports whether the text field has the keyboard.
func (u *UI) Focused() bool { return u.focus && u.page == 1 }

// Char inserts a typed character into the text field.
func (u *UI) Char(ch rune) {
	if !u.Focused() || !unicode.IsPrint(ch) || len(u.input.text) >= 64 {
		return
	}
	if u.input.sel {
		u.input = textInput{}
	}
	t := u.input.text
	i := u.input.caret
	t = append(t[:i:i], append([]rune{ch}, t[i:]...)...)
	u.input.text, u.input.caret = t, i+1
	u.caretOn = true
}

// Paste inserts clipboard text (first line only).
func (u *UI) Paste(s string) {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	for _, ch := range s {
		u.Char(ch)
	}
}

// KeyPress handles editing keys.
func (u *UI) KeyPress(k Key) {
	if !u.Focused() {
		return
	}
	in := &u.input
	u.caretOn = true
	switch k {
	case KeySelectAll:
		in.sel = len(in.text) > 0
	case KeyEnter:
		u.addWord()
	case KeyLeft:
		if in.sel {
			in.sel, in.caret = false, 0
		} else if in.caret > 0 {
			in.caret--
		}
	case KeyRight:
		if in.sel {
			in.sel, in.caret = false, len(in.text)
		} else if in.caret < len(in.text) {
			in.caret++
		}
	case KeyHome:
		in.sel, in.caret = false, 0
	case KeyEnd:
		in.sel, in.caret = false, len(in.text)
	case KeyBackspace:
		switch {
		case in.sel:
			*in = textInput{}
		case in.caret > 0:
			in.text = append(in.text[:in.caret-1], in.text[in.caret:]...)
			in.caret--
		}
	case KeyDelete:
		switch {
		case in.sel:
			*in = textInput{}
		case in.caret < len(in.text):
			in.text = append(in.text[:in.caret], in.text[in.caret+1:]...)
		}
	}
}

// BlinkCaret toggles the caret; returns true if a repaint is needed.
func (u *UI) BlinkCaret() bool {
	if !u.Focused() {
		return false
	}
	u.caretOn = !u.caretOn
	return true
}

// ---- small helpers -------------------------------------------------------

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func plural(n int, one, few, many string) string {
	n10, n100 := n%10, n%100
	switch {
	case n10 == 1 && n100 != 11:
		return one
	case n10 >= 2 && n10 <= 4 && (n100 < 10 || n100 >= 20):
		return few
	}
	return many
}

func firstRunes(s string, n int) string {
	rs := []rune(s)
	if len(rs) > n {
		rs = rs[:n]
	}
	return string(rs)
}
