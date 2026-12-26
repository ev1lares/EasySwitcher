package winapp

import (
	"image/png"
	"os"
	"testing"
	"time"

	"easyswitcher/internal/config"
	"easyswitcher/internal/games"
)

type fakeHost struct{ s config.Settings }

func (f *fakeHost) Settings() *config.Settings { return &f.s }
func (f *fakeHost) Games() []games.Game {
	return []games.Game{{"Dota 2", `D:\Steam\steamapps\common\dota 2 beta`, "Steam"}, {"Counter-Strike 2", `D:\Steam\steamapps\common\Counter-Strike Global Offensive`, "Steam"}, {"Fortnite", `C:\Epic Games\Fortnite`, "Epic"}}
}
func (f *fakeHost) Running() []RunningApp {
	return []RunningApp{{"Code.exe", "C:\\x\\Code.exe", "main.go - Visual Studio Code"}, {"Telegram.exe", "C:\\t\\Telegram.exe", "Telegram"}}
}
func (f *fakeHost) SetBool(string, bool)        {}
func (f *fakeHost) SetLang(string, bool)        {}
func (f *fakeHost) AddWord(string)              {}
func (f *fakeHost) RemoveWord(string)           {}
func (f *fakeHost) AddApp(string)               {}
func (f *fakeHost) RemoveApp(string)            {}
func (f *fakeHost) SetGameBlocked(string, bool) {}
func (f *fakeHost) Rescan()                     {}
func (f *fakeHost) PickExe() string             { return "" }
func (f *fakeHost) UpdateFromFile()             {}
func (f *fakeHost) Update() UpdateInfo {
	return UpdateInfo{Status: UpAvailable, Version: "1.2.0", Notes: "EasySwitcher 1.2.0\n\n• Автообновление: программа сама находит новые версии и показывает, что изменилось.\n• Исправлено переключение слов из одной буквы.\n• Слова «ща», «ой», «ну» больше не меняются."}
}
func (f *fakeHost) CheckUpdates()  {}
func (f *fakeHost) InstallUpdate() {}
func (f *fakeHost) Info() (string, string) {
	return "1.1.0", `C:\Users\me\AppData\Local\Programs\EasySwitcher`
}

func TestPreview(t *testing.T) {
	out := os.Getenv("PREVIEW_DIR")
	if out == "" {
		t.Skip()
	}
	h := &fakeHost{s: config.Default()}
	h.s.Words = []string{"yt", "gg", "ez"}
	h.s.Apps = []config.App{{Name: "Code.exe", Path: `C:\x\Code.exe`}}
	h.s.GamesAllowed = []string{`C:\Epic Games\Fortnite`}
	u := newUI(h)
	scale := 1.5
	r := newRenderer(int(uiW*scale), int(uiH*scale), scale)
	for p := 0; p < 4; p++ {
		u.page = p
		u.scroll = 0
		if p == 1 {
			u.focus = true
			u.input.text = []rune("привет")
			u.input.caret = 6
		}
		if p == 2 {
			u.showRun = true
			u.running = h.Running()
		}
		t0 := time.Now()
		u.Draw(r)
		t.Logf("page %d draw %v", p, time.Since(t0))
		f, _ := os.Create(out + "/p" + itoa(p) + ".png")
		png.Encode(f, r.img)
		f.Close()
	}
}
