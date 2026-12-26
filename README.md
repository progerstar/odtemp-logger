# ODTemp Logger

Temperature and humidity monitoring application for USB sensor ODTEMP-1.

[Русский](#русский)

## Features

- Real-time temperature and humidity display
- CLI mode for headless systems
- Automatic device reconnection
- Logging to file
- Cross-platform: Windows, macOS, Linux

## Requirements

- USB temperature/humidity sensor ODTEMP-1
- Go 1.27.1+ (for building)

### Linux USB permissions

Install the supplied udev rule once to allow access to the sensor without
running the application as root. From the source directory:

```bash
sudo groupadd --system --force odtemp
sudo install -m 0644 scripts/70-odtemp-logger.rules /etc/udev/rules.d/
sudo udevadm control --reload-rules
```

Unplug and reconnect the sensor. Active local desktop sessions get access
automatically. For a headless or SSH session, also run
`sudo usermod -aG odtemp "$USER"`, then log out and back in. For a service,
add its account to the `odtemp` group and restart the service.

The AppImage includes the same rule. Run
`./odtemp-logger-<version>-linux-<arch>.AppImage --appimage-extract`
(substitute your downloaded filename), then use
`squashfs-root/usr/share/doc/odtemp-logger/70-odtemp-logger.rules` as the source
path in the `install` command above. The AppImage does not install host rules
automatically.

## Building

See [Build.md](Build.md) for platform-specific instructions.

```bash
# Build binary
make build

# Build package
make package

# Run without building
make run

# CLI-only build (nogui tag): no Fyne/OpenGL/X11 dependencies,
# suitable for headless servers; always runs in console mode
make cli
```

### Release packages

The scripts in `scripts/` create ready-to-distribute packages and `.sha256`
files:

```bash
# Linux: an AppImage for the current architecture; appimagetool is required
./scripts/package-linux.sh

# Windows x86-64 (PowerShell and MinGW-w64)
pwsh -File ./scripts/package-windows.ps1

# macOS 12+: a universal DMG for Intel and Apple Silicon
./scripts/package-macos.sh
```

The `odtemp-logger-packages` workflow tests branches and pull requests. A tag
that exactly matches the application version, such as `v1.6.0`, publishes one
GitHub Release containing the AppImage, Windows ZIP, universal DMG, and
checksums. GitHub Actions uses the Go version declared in `go.mod`.

## Usage

### GUI Mode (default)

```bash
./odtemp-logger
```

### CLI Mode

```bash
./odtemp-logger -cli
```

> **Windows** — run `odtemp-logger-cli.exe` from the release ZIP in cmd or PowerShell. It starts in console mode without any flags. The GUI executable has no console, so `odtemp-logger.exe -cli` only writes to the log file.

### Log location

CLI mode writes logs to the current directory. The GUI uses a per-user directory.

| Platform | Default GUI log directory |
|---|---|
| Linux | `$XDG_STATE_HOME/odtemp-logger/logs` or `~/.local/state/odtemp-logger/logs` |
| macOS | `~/Library/Logs/odtemp-logger` |
| Windows | `%LOCALAPPDATA%\odtemp-logger\logs` |

`-path <dir>` overrides either default. `-silent` disables logging and creates no
log directory. Measurement lines show the local time of acquisition to the
millisecond. File write failures are reported on stderr and in the window title.
Console output continues while the file is unavailable.

The log and cloud upload each keep the latest measurement for their own
interval. Each queue holds up to two intervals with readings. If a third
interval starts while both are still queued, its first reading replaces the
oldest interval so the USB reader can keep running.

### Command Line Options

| Flag | Description |
|------|-------------|
| `-cli` | Run without GUI |
| `-path <dir>` | Log file directory |
| `-silent` | Disable logging |
| `-period <sec>` | Log interval in seconds, minimum `0.001` (default: 60) |
| `-cloud-token <write_token>` | Enable cloud-lite upload with write token |
| `-cloud-period <sec>` | Cloud upload interval in seconds, minimum `0.001` (default: 60) |
| `-cloud-url <url>` | cloud-lite base URL (default: `https://cloud.unitx.pro`) |
| `-cloud-device <id>` | cloud-lite device_id (default: `odtemp-1`) |
| `-bootloader` | Switch device to bootloader mode and exit |

Cloud options can also be provided through the environment variables `ODTEMP_CLOUD_TOKEN`, `ODTEMP_CLOUD_PERIOD`, `ODTEMP_CLOUD_URL`, and `ODTEMP_CLOUD_DEVICE` (flags take precedence). Prefer `ODTEMP_CLOUD_TOKEN` over `-cloud-token`: command line arguments are visible to other users via `ps`.

Without a token the application ignores the cloud environment settings. Use
the final server URL. Redirects that turn a POST into a GET are reported as
errors. On window close or Ctrl+C in the CLI, an upload in progress has up to
three seconds to finish.

### Examples

```bash
# Log every 30 seconds to custom directory
./odtemp-logger -cli -path /var/log/temp -period 30

# Fast polling (200ms)
./odtemp-logger -cli -period 0.2

# Silent mode (no log file)
./odtemp-logger -silent

# Upload readings to cloud-lite every 60 seconds
ODTEMP_CLOUD_TOKEN=utx1_... ./odtemp-logger -cli -cloud-period 60 -cloud-device room_01
```

---

# Русский

Приложение для мониторинга температуры/температуры-влажности с USB датчиков ODTEMP-1.

## Возможности

- Отображение температуры или температуры-влажности в реальном времени
- CLI режим для серверов
- Автоматическое переподключение устройства
- Логирование в файл
- Кроссплатформенность: Windows, macOS, Linux

## Требования

- USB датчик ODTEMP-1
- Go 1.27.1+ (для сборки)

### Доступ к USB-датчику в Linux

Один раз установите правило udev, чтобы работать с датчиком без запуска
приложения от root. Из каталога исходников:

```bash
sudo groupadd --system --force odtemp
sudo install -m 0644 scripts/70-odtemp-logger.rules /etc/udev/rules.d/
sudo udevadm control --reload-rules
```

Отключите и снова подключите датчик. Пользователь активного локального
графического сеанса получит доступ автоматически. Для сервера или SSH-сеанса
дополнительно выполните `sudo usermod -aG odtemp "$USER"`, затем выйдите из
сеанса и войдите заново. Для службы добавьте её учётную запись в группу
`odtemp` и перезапустите службу.

Это же правило включено в AppImage. Выполните
`./odtemp-logger-<версия>-linux-<архитектура>.AppImage --appimage-extract`,
подставив имя скачанного файла. Затем в команде `install` выше используйте
исходный путь `squashfs-root/usr/share/doc/odtemp-logger/70-odtemp-logger.rules`.
Сам AppImage не устанавливает правила в систему автоматически.


## Сборка

```bash
# Собрать бинарник
make build

# Собрать пакет
make package

# Запустить без сборки
make run

# CLI-сборка (тег nogui): без зависимостей Fyne/OpenGL/X11,
# подходит для headless-серверов; всегда работает в консольном режиме
make cli
```

### Пакеты для выпуска

Скрипты в `scripts/` создают готовые пакеты и файлы `.sha256`:

```bash
# Linux: AppImage текущей архитектуры; нужен appimagetool
./scripts/package-linux.sh

# Windows x86-64 (PowerShell и MinGW-w64)
pwsh -File ./scripts/package-windows.ps1

# macOS 12+: универсальный DMG для Intel и Apple Silicon
./scripts/package-macos.sh
```

Workflow `odtemp-logger-packages` проверяет ветки и pull request. Тег, точно
совпадающий с версией приложения, например `v1.6.0`, публикует один GitHub
Release с AppImage, Windows ZIP, универсальным DMG и контрольными суммами.
GitHub Actions использует версию Go из `go.mod`.

## Использование

### GUI режим (по умолчанию)

```bash
./odtemp-logger
```

### CLI режим

```bash
./odtemp-logger -cli
```

> **Windows** — запускайте `odtemp-logger-cli.exe` из ZIP-архива релиза в cmd или PowerShell. Он сразу работает в консоли без дополнительных флагов. У GUI-версии нет консоли, поэтому `odtemp-logger.exe -cli` пишет только в файл.

### Расположение логов

В CLI логи записываются в текущую папку. В GUI используется каталог пользователя.

| Платформа | Папка логов GUI по умолчанию |
|---|---|
| Linux | `$XDG_STATE_HOME/odtemp-logger/logs` или `~/.local/state/odtemp-logger/logs` |
| macOS | `~/Library/Logs/odtemp-logger` |
| Windows | `%LOCALAPPDATA%\odtemp-logger\logs` |

Параметр `-path <dir>` задаёт путь в обоих режимах. С флагом `-silent`
приложение не пишет лог и не создаёт папку. В строках измерений указано
местное время получения показания с точностью до миллисекунд. При ошибке
записи файла приложение выводит предупреждение в stderr и в заголовок окна.
Вывод показаний в консоль продолжается.

Для файла и облака приложение выбирает последнее показание за каждый
интервал записи. У каждого получателя своя очередь на два интервала с
данными. Если оба ещё ждут записи, первый замер третьего интервала
вытесняет самый старый интервал. Чтение с USB при этом продолжается.

### Параметры командной строки

| Флаг | Описание |
|------|----------|
| `-cli` | Запуск без GUI |
| `-path <dir>` | Директория для лог-файлов |
| `-silent` | Отключить логирование |
| `-period <сек>` | Интервал записи в секундах, минимум `0,001` (по умолчанию: 60) |
| `-cloud-token <write_token>` | Включить отправку в cloud-lite с write-токеном |
| `-cloud-period <сек>` | Интервал отправки в cloud-lite в секундах, минимум `0,001` (по умолчанию: 60) |
| `-cloud-url <url>` | Base URL cloud-lite (по умолчанию: `https://cloud.unitx.pro`) |
| `-cloud-device <id>` | device_id в cloud-lite (по умолчанию: `odtemp-1`) |
| `-bootloader` | Перевести устройство в загрузчик и выйти |

Cloud-параметры также можно задать через переменные окружения `ODTEMP_CLOUD_TOKEN`, `ODTEMP_CLOUD_PERIOD`, `ODTEMP_CLOUD_URL` и `ODTEMP_CLOUD_DEVICE` (флаги имеют приоритет). Токен лучше передавать через `ODTEMP_CLOUD_TOKEN`, а не `-cloud-token`: аргументы командной строки видны другим пользователям через `ps`.

Без токена приложение игнорирует облачные настройки окружения. Указывайте
конечный URL сервера. Если перенаправление меняет POST на GET, приложение
сообщает об ошибке. При закрытии окна или нажатии Ctrl+C в CLI приложение
ждёт завершения начатой отправки до трёх секунд.

### Примеры

```bash
# Логирование каждые 30 секунд в указанную директорию
./odtemp-logger -cli -path /var/log/temp -period 30

# Частый опрос (200мс)
./odtemp-logger -cli -period 0.2

# Без логирования
./odtemp-logger -silent

# Отправка показаний в cloud-lite каждые 60 секунд
ODTEMP_CLOUD_TOKEN=utx1_... ./odtemp-logger -cli -cloud-period 60 -cloud-device room_01
```
