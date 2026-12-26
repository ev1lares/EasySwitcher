// Package games finds installed games by reading the library files of the
// common stores. It only reads files and the registry; it never touches
// running processes.
package games

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Game is an installed game.
type Game struct {
	Name   string `json:"name"`
	Dir    string `json:"dir"`
	Source string `json:"source"`
}

var (
	reVdfPath = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	reName    = regexp.MustCompile(`"name"\s+"([^"]*)"`)
	reDir     = regexp.MustCompile(`"installdir"\s+"([^"]*)"`)
)

// ParseSteamLibraries extracts library folders from libraryfolders.vdf text.
func ParseSteamLibraries(vdf string) []string {
	var out []string
	for _, m := range reVdfPath.FindAllStringSubmatch(vdf, -1) {
		out = append(out, strings.ReplaceAll(m[1], `\\`, `\`))
	}
	return out
}

// ParseSteamManifest reads name and install dir from an appmanifest_*.acf.
func ParseSteamManifest(acf string) (name, installDir string) {
	if m := reName.FindStringSubmatch(acf); m != nil {
		name = m[1]
	}
	if m := reDir.FindStringSubmatch(acf); m != nil {
		installDir = m[1]
	}
	return
}

func isSteamTool(name string) bool {
	l := strings.ToLower(name)
	return strings.Contains(l, "steamworks") || strings.HasPrefix(l, "proton") ||
		strings.Contains(l, "steam linux runtime") || strings.Contains(l, "redistributable")
}

// ScanSteam lists games in the given Steam library roots (folders that contain "steamapps").
func ScanSteam(libs []string) []Game {
	var out []Game
	for _, lib := range libs {
		files, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			name, dir := ParseSteamManifest(string(b))
			if name == "" || dir == "" || isSteamTool(name) {
				continue
			}
			out = append(out, Game{Name: name, Dir: filepath.Join(lib, "steamapps", "common", dir), Source: "Steam"})
		}
	}
	return out
}

// ScanEpic lists games from the Epic Games Launcher manifests folder.
func ScanEpic(manifests string) []Game {
	var out []Game
	files, _ := filepath.Glob(filepath.Join(manifests, "*.item"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var m struct {
			DisplayName     string `json:"DisplayName"`
			InstallLocation string `json:"InstallLocation"`
		}
		if json.Unmarshal(b, &m) != nil || m.DisplayName == "" || m.InstallLocation == "" {
			continue
		}
		out = append(out, Game{Name: m.DisplayName, Dir: filepath.Clean(m.InstallLocation), Source: "Epic Games"})
	}
	return out
}

// Dedup sorts by name and removes duplicate folders.
func Dedup(in []Game) []Game {
	seen := map[string]bool{}
	var out []Game
	for _, g := range in {
		k := strings.ToLower(g.Dir)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// InDir reports whether path lies inside dir (case-insensitive, Windows style).
func InDir(path, dir string) bool {
	p := strings.ToLower(strings.ReplaceAll(path, "/", `\`))
	d := strings.ToLower(strings.ReplaceAll(dir, "/", `\`))
	d = strings.TrimRight(d, `\`) + `\`
	return strings.HasPrefix(p, d)
}
