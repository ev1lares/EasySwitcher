# EasySwitcher

**Automatic keyboard layout switcher for Windows 10/11.** Type in the wrong layout and EasySwitcher fixes the word for you after you press Space, Enter or Tab. Works with **English, Russian and Ukrainian**.

No cloud, no telemetry, no accounts. Everything the app creates stays in its own folder. The only network request is an optional update check against GitHub Releases (it can be turned off in the settings).

## Features

- **Smart detection.** Uses built-in word-frequency dictionaries for English, Russian and Ukrainian. Words that don't look like any language (names, slang, codes, passwords) are left alone.
- **One-letter words.** `z` becomes "я", Russian "ш" becomes `I`, other single letters are converted based on the previous word.
- **Exceptions.** Add words that must never be changed, and programs where the app should stay off. Quick "Don't switch this word" item in the tray menu.
- **Games are safe by design.** In fullscreen windows, known game-engine windows and games found in Steam, Epic and GOG libraries, the keyboard hook is removed completely: nothing is sent, no other process is opened or read. The settings show every detected game and let you add your own. (No tool can promise compatibility with every anti-cheat, but the app is built to be inert in games.)
- **Tray icon** with the current layout (EN / RU / UA). A grey icon means inactive, and the tooltip tells you why.
- **Quiet sound** on correction, reliable autostart, dark violet settings window.
- **Portable data.** Settings live in `data\settings.json` next to the program. No registry settings except autostart.
- **Updates.** The app checks GitHub Releases, shows the changelog and asks before installing. Updates are verified with an Ed25519 signature, and a failed update is rolled back. Offline? Use "Обновить из файла…" (Update from file) in the tray menu or on the About page. Your settings are never overwritten.

## Install

1. Download **EasySwitcher-Setup.exe** from the [latest release](../../releases/latest).
2. Run it. No administrator rights needed. The default folder is `%LOCALAPPDATA%\Programs\EasySwitcher`.

You need the English (US), Russian and Ukrainian keyboard layouts added in Windows.

### Update

The app checks for updates by itself and asks before installing. You can also use the **About** page → **Check for updates** (the button is labeled "Проверить"), or install `EasySwitcher-update.zip` from the latest release manually via tray menu → **Обновить из файла…**.

## Build from source

Requires Go 1.23+ (and [NSIS](https://nsis.sourceforge.io/) for the installer). The `.exe` can be built on Windows, Linux or macOS.

```sh
# executable
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-H=windowsgui -s -w" -o EasySwitcher.exe .

# tests (core logic)
go test ./internal/...

# installer -> dist/EasySwitcher-Setup.exe
cd installer && makensis installer.nsi

# update package
zip -j dist/EasySwitcher-update.zip EasySwitcher.exe
```

The icon is embedded from `rsrc_windows_amd64.syso` (generated from `assets/icon.ico` with [rsrc](https://github.com/akavel/rsrc)).

Version number: `internal/winapp/app.go` (`Version`) and `installer/installer.nsi` (`VER`).

### Project layout

| Path | Purpose |
|---|---|
| `internal/layout` | Key tables and the switching decision (`Decide`, `DecideSingle`) |
| `internal/dict` | Embedded word-frequency dictionaries |
| `internal/config` | Settings (immutable snapshots, atomic saves) |
| `internal/games` | Steam / Epic / GOG game detection |
| `internal/winapp` | Windows part: keyboard hook, tray, settings window, updates |
| `internal/updater` | Update check (GitHub Releases) and signature verification |
| `installer` | NSIS installer script |
| `tools/sign` | Release signing tool (Ed25519) |

The settings window is drawn by the app itself, so no WebView or other runtime is required.

## Known limitations

- Windows only.
- Words that are valid in both Russian and Ukrainian are resolved using the language you used last.
- Not every Windows version and keyboard setup has been tested. Please [open an issue](../../issues) if something misbehaves.
- Because the app uses a keyboard hook, some antivirus programs may warn about it, especially for unsigned builds.

## Development

This project was designed and built together with Claude (Anthropic's AI assistant), which wrote the code. It has been tested only partially, so bugs are possible; please report them in Issues.

## License

Source code: [MIT](LICENSE). Dictionaries are derived from [wordfreq](https://github.com/rspeer/wordfreq) and licensed under CC BY-SA 4.0, see [NOTICE.md](NOTICE.md).

## Publishing a release (maintainers)

1. Bump `Version` in `internal/winapp/app.go` and `VER` in `installer/installer.nsi`, build the exe, then create `EasySwitcher-update.zip` with `EasySwitcher.exe` at its root.
2. Sign it: `go run ./tools/sign file private.key EasySwitcher-update.zip` creates `EasySwitcher-update.zip.sig`. Keep `private.key` secret and never commit it. The matching public key is embedded in `internal/winapp/updates.go`.
3. Create a GitHub release with tag `vX.Y.Z`. The release description is shown to users as the changelog. Attach `EasySwitcher-Setup.exe`, `EasySwitcher-update.zip` and `EasySwitcher-update.zip.sig`.
