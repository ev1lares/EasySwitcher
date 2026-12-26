//go:build windows

package winapp

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func pickFile(owner windows.HWND, title, filter string) string {
	buf := make([]uint16, 1024)
	// Build a double-NUL terminated filter string.
	parts := strings.Split(filter, "|")
	var fl []uint16
	for _, p := range parts {
		u, _ := windows.UTF16FromString(p)
		fl = append(fl, u...) // includes trailing NUL
	}
	fl = append(fl, 0)
	ofn := openFileName{
		Owner:  owner,
		Filter: &fl[0],
		File:   &buf[0], MaxFile: uint32(len(buf)),
		Title: utf16(title),
		Flags: ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir,
	}
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := pGetOpenFileName.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// updateFromFile applies an update.zip over the install folder. The running
// executable is renamed first (Windows allows that), then the app restarts.
func (a *App) updateFromFile(owner windows.HWND) {
	path := pickFile(owner, "Выберите файл обновления", "Обновление EasySwitcher (*.zip)|*.zip|Все файлы|*.*")
	if path == "" {
		return
	}
	if err := applyZip(path, a.exeDir, a.exePath); err != nil {
		pMessageBox.Call(0, uintptr(unsafe.Pointer(utf16("Не удалось применить обновление:\n"+err.Error()))), uintptr(unsafe.Pointer(utf16("EasySwitcher"))), 0x10)
		return
	}
	_ = exec.Command(a.exePath, "--restart").Start()
	postMessage(a.hwnd, wmQuitApp, 0, 0)
}

func applyZip(zipPath, dir, exePath string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	type item struct {
		f        *zip.File
		dst, tmp string
	}
	var items []item
	for _, f := range zr.File {
		n := filepath.FromSlash(f.Name)
		if f.FileInfo().IsDir() || strings.EqualFold(filepath.Base(n), "settings.json") {
			continue // never overwrite the user's settings
		}
		if filepath.IsAbs(n) || strings.Contains(n, "..") || filepath.VolumeName(n) != "" {
			return os.ErrInvalid
		}
		dst := filepath.Join(dir, n)
		items = append(items, item{f, dst, dst + ".new"})
	}
	if len(items) == 0 {
		return errors.New("в архиве нет файлов программы")
	}

	cleanup := func() {
		for _, it := range items {
			_ = os.Remove(it.tmp)
		}
	}
	// 1. Unpack everything next to its destination first.
	for _, it := range items {
		if err := os.MkdirAll(filepath.Dir(it.dst), 0o755); err != nil {
			cleanup()
			return err
		}
		if err := extract(it.f, it.tmp); err != nil {
			cleanup()
			return err
		}
	}
	// 2. Swap in; a running exe can be renamed but not overwritten. On any
	// failure put the old files back.
	var done []item
	rollback := func() {
		for i := len(done) - 1; i >= 0; i-- {
			d := done[i]
			_ = os.Remove(d.dst)
			_ = os.Rename(d.dst+".old", d.dst)
		}
		cleanup()
	}
	for _, it := range items {
		if _, err := os.Stat(it.dst); err == nil {
			_ = os.Remove(it.dst + ".old")
			if err := os.Rename(it.dst, it.dst+".old"); err != nil {
				rollback()
				return err
			}
		}
		if err := os.Rename(it.tmp, it.dst); err != nil {
			_ = os.Rename(it.dst+".old", it.dst)
			rollback()
			return err
		}
		done = append(done, it)
	}
	return nil
}

func extract(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, rc); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}
