//go:build windows

package games

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// ScanAll looks for installed games in Steam, Epic Games and GOG. It only
// reads files and the registry.
func ScanAll() []Game {
	var all []Game

	// Steam
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		root, _, _ := k.GetStringValue("SteamPath")
		k.Close()
		if root != "" {
			root = filepath.FromSlash(root)
			libs := []string{root}
			if b, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf")); err == nil {
				libs = append(libs, ParseSteamLibraries(string(b))...)
			}
			all = append(all, ScanSteam(libs)...)
		}
	}

	// Epic Games
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	all = append(all, ScanEpic(filepath.Join(pd, `Epic\EpicGamesLauncher\Data\Manifests`))...)

	// GOG Galaxy
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\GOG.com\Games`, registry.ENUMERATE_SUB_KEYS); err == nil {
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			sk, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\GOG.com\Games\`+n, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			name, _, _ := sk.GetStringValue("gameName")
			path, _, _ := sk.GetStringValue("path")
			sk.Close()
			if name != "" && path != "" {
				all = append(all, Game{Name: name, Dir: filepath.Clean(path), Source: "GOG"})
			}
		}
	}
	return Dedup(all)
}
