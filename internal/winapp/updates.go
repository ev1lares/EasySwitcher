//go:build windows

package winapp

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"easyswitcher/internal/updater"
)

const (
	updateRepo   = "ev1lares/EasySwitcher"
	updateAPI    = "https://api.github.com"
	updatePubB64 = "lEc/ft3ghHFw0O3V+AdXPEddqMCJrl4ltNBL01JHXmk="

	updateFirstDelay = 30 * time.Second
	updateEvery      = 6 * time.Hour

	nifInfo         = 0x10
	niifInfo        = 0x1
	nimUserClick    = 0x405 // NIN_BALLOONUSERCLICK
	wmUIPage        = wmApp + 11
	aboutPage       = 3
	downloadTimeout = 3 * time.Minute
)

type updateState struct {
	mu       sync.Mutex
	info     UpdateInfo
	rel      *updater.Release
	notified string
	busy     bool
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

func updatePub() ed25519.PublicKey {
	b, _ := base64.StdEncoding.DecodeString(updatePubB64)
	return ed25519.PublicKey(b)
}

func (a *App) Update() UpdateInfo {
	a.up.mu.Lock()
	defer a.up.mu.Unlock()
	return a.up.info
}

func (a *App) setUpdate(f func(*UpdateInfo)) {
	a.up.mu.Lock()
	f(&a.up.info)
	a.up.mu.Unlock()
	a.refreshUI()
}

// startUpdateLoop checks for updates shortly after start and then every few hours.
func (a *App) startUpdateLoop() {
	go func() {
		time.Sleep(updateFirstDelay)
		for {
			if !a.cfg.Get().NoUpdates {
				a.checkUpdates(false)
			}
			time.Sleep(updateEvery)
		}
	}()
}

func (a *App) CheckUpdates() { go a.checkUpdates(true) }

func (a *App) checkUpdates(manual bool) {
	a.up.mu.Lock()
	if a.up.busy || a.up.info.Status == UpInstalling {
		a.up.mu.Unlock()
		return
	}
	a.up.busy = true
	a.up.mu.Unlock()
	defer func() { a.up.mu.Lock(); a.up.busy = false; a.up.mu.Unlock() }()

	if manual {
		a.setUpdate(func(i *UpdateInfo) { *i = UpdateInfo{Status: UpChecking} })
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	rel, err := updater.Check(ctx, httpClient, updateAPI, updateRepo)
	switch {
	case err == updater.ErrNoRelease:
		a.setUpdate(func(i *UpdateInfo) { *i = UpdateInfo{Status: UpLatest} })
	case err != nil:
		if manual {
			msg := "Нет связи с GitHub. Проверьте интернет и попробуйте ещё раз."
			a.setUpdate(func(i *UpdateInfo) { *i = UpdateInfo{Status: UpError, Err: msg} })
		} else {
			a.setUpdate(func(i *UpdateInfo) {
				if i.Status == UpChecking {
					*i = UpdateInfo{}
				}
			})
		}
	case updater.Newer(rel.Version, Version):
		a.up.mu.Lock()
		a.up.rel = rel
		first := a.up.notified != rel.Version
		a.up.notified = rel.Version
		a.up.mu.Unlock()
		a.setUpdate(func(i *UpdateInfo) {
			*i = UpdateInfo{Status: UpAvailable, Version: rel.Version, Notes: rel.Notes}
		})
		if first && !a.eng.guarded.Load() {
			postMessage(a.hwnd, wmBalloon, 0, 0)
		}
	default:
		a.setUpdate(func(i *UpdateInfo) { *i = UpdateInfo{Status: UpLatest} })
	}
}

// InstallUpdate downloads, verifies and applies the offered update.
func (a *App) InstallUpdate() {
	a.up.mu.Lock()
	rel := a.up.rel
	ok := rel != nil && a.up.info.Status == UpAvailable
	a.up.mu.Unlock()
	if !ok {
		return
	}
	a.setUpdate(func(i *UpdateInfo) { i.Status = UpInstalling })
	go func() {
		fail := func(msg string) {
			a.setUpdate(func(i *UpdateInfo) { i.Status, i.Err = UpError, msg })
		}
		ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
		defer cancel()
		data, err := updater.Download(ctx, &http.Client{}, rel, updatePub())
		if err != nil {
			fail("Не удалось скачать обновление: " + err.Error())
			return
		}
		dir := filepath.Join(a.exeDir, "data")
		_ = os.MkdirAll(dir, 0o755)
		tmp := filepath.Join(dir, "update.zip")
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			fail("Не удалось сохранить файл: " + err.Error())
			return
		}
		defer os.Remove(tmp)
		if err := applyZip(tmp, a.exeDir, a.exePath); err != nil {
			fail("Не удалось установить: " + err.Error())
			return
		}
		_ = exec.Command(a.exePath, "--restart").Start()
		postMessage(a.hwnd, wmQuitApp, 0, 0)
	}()
}

// balloon shows a tray notification; clicking it opens the About page.
func (a *App) balloon() {
	a.up.mu.Lock()
	v := a.up.info.Version
	a.up.mu.Unlock()
	if v == "" {
		return
	}
	code := "??"
	if a.curOK {
		code = a.curLang.Code()
	}
	on := a.cfg.Get().Enabled && !a.eng.guarded.Load()
	d := a.trayData(a.trayIcon(code, on), a.tipText())
	d.Flags |= nifInfo
	d.InfoFlags = niifInfo
	t, _ := windows.UTF16FromString("Доступна версия " + v)
	copy(d.SzInfoTitle[:63], t)
	m, _ := windows.UTF16FromString("Нажмите, чтобы посмотреть, что нового, и обновить.")
	copy(d.SzInfo[:255], m)
	pShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(d)))
}
