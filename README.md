# WARP-транспорт

WARP-транспорт — служба для роутеров OpenWrt, которая организует устойчивый выход в интернет через цепочку **AmneziaWG → Cloudflare WARP → VLESS/Reality → VDS** и предоставляет локальный SOCKS5-прокси и DNS для клиентов роутера.

Основные задачи:

- держать внешний WARP-канал через ядро AmneziaWG и автоматически заменять его при отказе;
- поддерживать основной и резервный WARP-каналы с автоматическим поиском нового резерва;
- работать с произвольным списком VLESS-тоннелей: первый в списке основной, остальные резервные;
- автоматически переключать трафик на рабочий VLESS-тоннель и возвращать приоритет основной ссылке после восстановления;
- управлять всем через веб-интерфейс в LuCI или по адресу `http://<роутер>:8090/`.

Поддерживаются OpenWrt **24.10** (`opkg`, пакеты `.ipk`) и **25.12** (`apk`, пакеты `.apk`), архитектуры `aarch64_cortex-a53`, `mipsel_24kc` и `x86_64`.

## Установка и обновление

Установка одной командой:

```sh
wget -qO- https://raw.githubusercontent.com/wolfram0108/WARP-transport/master/install.sh | sh
```

Скрипт сам определяет версию OpenWrt, архитектуру и target, устанавливает недостающие зависимости, `warp-transport` и AmneziaWG, после чего запускает службу. Уже установленный `/usr/bin/sing-box` используется повторно, если это `sing-box-extended` версии не ниже `1.13.14-extended-2.5.2`; второй `sing-box` не устанавливается. `sing-box-extended` скачивается только при отсутствии `/usr/bin/sing-box`.

Повторный запуск этой же команды обновляет приложение до актуальной версии из репозитория.

Удаление:

```sh
wget -qO- https://raw.githubusercontent.com/wolfram0108/WARP-transport/master/install.sh | sh -s -- remove
```

При удалении пакет и служба убираются, конфигурация в `/etc/warp-transport` сохраняется.

## Использование

После установки откройте **LuCI → Services → WARP-транспорт**. Автономная страница доступна по адресу `http://<роутер>:8090/`.

### Вкладка «WARP»

![Вкладка WARP](assets/warp-tab-masked.png)

Показывает основной и резервный WARP-каналы: состояние, эндпоинт, задержку, скорость в Мбит/с и время проверки.

Доступные действия:

- **Перейти на резерв** — резервный канал становится основным, старый основной удаляется, свободный слот сразу уходит в автопоиск;
- **Заменить резерв** — освобождает резервный слот и запускает поиск нового канала;
- **Удалить основной** — безопасно переводит трафик на резерв, удаляет основной и ищет новый резерв;
- **Удалить резервный** — оставляет основной работать и запускает поиск нового резерва.

Если резервный канал перестал отвечать при работающем основном, он автоматически заменяется. Если основной канал отсутствует или не отвечает, его место занимает резерв, а освободившийся слот заполняется автопоиском.

Ниже показаны параметры для подключения клиентов:

- SOCKS5: `socks5://127.0.0.1:10810`
- DNS: `127.0.0.53:53`

### Вкладка «Тоннели»

![Вкладка Тоннели](assets/vless-tunnels-masked.png)

Содержит упорядоченный список VLESS-ссылок.

- Первая ссылка — основная и имеет высший приоритет.
- Остальные ссылки — резервные по порядку.
- Ссылки можно добавлять, удалять и перемещать вверх/вниз.
- При недоступности активной ссылки трафик переходит на следующую рабочую; после восстановления основной трафик возвращается на неё.
- При перемещении ссылки на первое место она становится основной.

### Логи

Демон и `sing-box` пишут в `/var/log/warp-transport.log`. Ротация выполняется по размеру:

- `LOG_MAX_BYTES` — максимальный размер текущего файла (по умолчанию `524288` байт);
- `LOG_KEEP` — количество архивных копий `.1` … `.N` (по умолчанию `3`).

Параметры задаются в `/etc/warp-transport/config`.

## Архитектура и функции

- **`warp-transportd`** — Go-демон: конфигурирование, supervisor, проверка каналов, автопоиск, API и встроенный веб-интерфейс.
- **AmneziaWG в ядре** — два интерфейса `warpk-a` и `warpk-b`, привязанные к меткам маршрутизации; интерфейсы создаются заново, без изменения живого интерфейса.
- **`sing-box-extended`** — VLESS/Reality-выходы через основной WARP-канал, локальный SOCKS5 и DNS-вход.
- **WARP-профили** — при отсутствии `warp.json` демон сам регистрирует профили `a`, `b` и `probe` через Cloudflare API, создаёт список эндпоинтов и конфигурацию по умолчанию.
- **VLESS-список** — хранится в `/etc/warp-transport/state.json`; полные ссылки не отдаются в API и интерфейс.
- **Автопоиск** — проверяет WARP-эндпоинты через `probe`-профиль, измеряет задержку и скорость, выбирает лучшего кандидата и заполняет свободный слот.
- **Веб-интерфейс** — встроенный компонент `<warp-transport-panel>` с изолированным оформлением; вкладка LuCI загружает его с демона. Состояние передаётся потоком SSE только при изменениях.
- **API** — `GET /api/v1/state`, `GET /api/v1/events` и команды управления WARP/VLESS по `/api/v1/warp/*` и `/api/v1/vless/*`.
- **Данные** — `/etc/warp-transport/state.json`, `/etc/warp-transport/channels.json`, `/etc/warp-transport/warp.json`, `/etc/warp-transport/endpoints`, `/etc/warp-transport/config`.

## Сборка

Релизные пакеты `.ipk` (OpenWrt 24.10) и `.apk` (OpenWrt 25.12) для `aarch64_cortex-a53`, `x86_64` и `mipsel_24kc` собираются автоматически в GitHub Actions при пуше тега `vX.Y.Z` и публикуются в GitHub Releases вместе с `SHA256SUMS`. Установщик `install.sh` скачивает пакет из релиза и проверяет контрольную сумму.

Локальная сборка требует Go, Python 3 и `apk-tools` 3 из OpenWrt SDK 25.12 для `.apk`. Из каталога проекта:

```powershell
$env:GOOS='linux'; $env:GOARCH='mipsle'; $env:GOMIPS='softfloat'; $env:CGO_ENABLED='0'
go build -trimpath -ldflags '-s -w -X main.version=0.2.7' -o build/warp-transportd-mipsel ./cmd/warp-transportd
python packaging/build_repo.py --binary build/warp-transportd-mipsel --version 0.2.7 --arch mipsel_24kc --out dist/opkg/mipsel_24kc
```

Для x86_64:

```powershell
$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
go build -trimpath -ldflags '-s -w -X main.version=0.2.7' -o build/warp-transportd-amd64 ./cmd/warp-transportd
python packaging/build_repo.py --binary build/warp-transportd-amd64 --version 0.2.7 --arch x86_64 --out dist/opkg/x86_64 --sing-box-binary build/no-sing-box
```

Пакет `.apk` собирается тем же скриптом с `--format apk` и `--apk-tool /path/to/openwrt-sdk/staging_dir/host/bin/apk`:

```powershell
python packaging/build_repo.py --binary build/warp-transportd-amd64 --version 0.2.7 --arch x86_64 --format apk --apk-tool /path/to/openwrt-sdk/staging_dir/host/bin/apk --out dist/apk/x86_64
```
