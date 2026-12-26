# EasySwitcher

Automatic keyboard layout switcher for Windows 10/11, like Punto Switcher.
Supports **English / Русский / Українська**. No cloud, no telemetry, all files
stay in the install folder.

Автопереключатель раскладки для Windows (EN/RU/UA): исправляет слово после
пробела, Enter или Tab, если оно набрано не в той раскладке.

## Возможности

- Определение языка по словарям частот (английский, русский, украинский), слова вне словарей не трогает.
- Исправление слов из одной буквы (`z` → «я», «ш» → `I`) с учётом предыдущего слова.
- Список слов-исключений и список программ, где переключение выключено.
- **Игры:** при полноэкранном окне, окнах известных игровых движков и играх из Steam, Epic и GOG хук клавиатуры полностью снимается, программа ничего не отправляет и не читает чужих процессов. Гарантировать совместимость с любым античитом нельзя.
- Значок в трее (EN/RU/UA), тихий звук при исправлении, автозапуск, обновление из `update.zip`.
- Настройки хранятся в `data\settings.json` рядом с программой.
- Окно настроек нарисовано самой программой (без WebView).

## Сборка

Нужен Go 1.23+ и (для установщика) NSIS.

```sh
# exe (можно собирать и на Linux/macOS)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-H=windowsgui -s -w" -o EasySwitcher.exe .

# тесты логики
go test ./internal/...

# установщик
cd installer && makensis installer.nsi    # -> ../dist/EasySwitcher-Setup.exe

# архив обновления
zip -j dist/EasySwitcher-update.zip EasySwitcher.exe
```

Версию меняйте в `internal/winapp/app.go` (`Version`) и `installer/installer.nsi` (`VER`).

## Структура

- `internal/layout` — таблицы клавиш и решение о переключении (`Decide`, `DecideSingle`).
- `internal/dict` — встроенные словари частот.
- `internal/config` — настройки (неизменяемые снимки, атомарная запись).
- `internal/games` — поиск игр Steam / Epic / GOG.
- `internal/winapp` — Windows: хук клавиатуры, трей, окно настроек, обновление.

## Лицензии

Код — MIT (`LICENSE`). Словари — CC BY-SA 4.0, данные проекта wordfreq (`NOTICE.md`).
