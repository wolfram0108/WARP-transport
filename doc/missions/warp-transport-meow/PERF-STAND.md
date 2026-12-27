---
title: "Стенд производительности WARP/VLESS: условия и результаты"
description: "Как измерялась нагрузка на CPU клиента и пропускная способность VLESS с WARP и без него; локальный anchor-home, замеры и отрицательные результаты."
type: reference
status: active
updated: 2026-12-27
scope: [warp-transport]
tags: [mission, stand, performance, vless, warp, cpu, anchor-home]
---

# Стенд производительности WARP/VLESS

Документ — журнал стенда для новых сессий: что уже измерено, при каких условиях, какие выводы допустимы и что осталось незавершённым. Все времена UTC, дата 2026-12-27.

## Главный вывод

**Узкое место скорости на client1 — обработка VLESS/Reality на CPU mipsle, а не пропускная способность WARP.** Это доказано парным замером на локальном стенде: сырой WARP до того же сервера даёт 86–112 Мбит/с, а VLESS через тот же WARP — 7.9 Мбит/с; VLESS без WARP напрямую — 9.0 Мбит/с. WARP добавляет ~10% CPU на МиБ, но основной расход CPU создаёт VLESS-клиент.

## Стенд

- **Клиент:** client1 (OpenWrt 24.10.2, mipsel_24kc, `pppoe-wan`, прямой доступ из home-LAN). Штатный `meow`/`warpk-*` не останавливался.
- **Локальный VLESS/HTTP-сервер:** LXC 223 `anchor-home` на Proxmox `server`, `192.168.1.223`, x86_64, 1 vCPU, 512 МБ, выход в интернет через домашний канал router01.
- **Публикация для обоих путей:** временный DNAT на `router01` с внешнего IP `91.144.171.204` на порты `anchor-home`. client1 достигает `91.144.171.204` и напрямую (WAN), и через `warpk-a/b` (WARP).
- **Цель внутри протокола:** plain HTTP на реальный IP `104.18.37.228` с `Host: speed.cloudflare.com`, `/__down?bytes=...`. IP передан клиентом явно: на `anchor-home` системный DNS отдаёт fake-IP `198.18.0.119` (main LAN/podkop), и Xray freedom-outbound его блокирует (`blocked target: ... fake-IP, blackholing`). Это причина, почему первые VLESS-замеры через anchor-home давали 0 байт; лечится передачей уже разрешённого IP цели, не правкой Xray.
- **CPU:** тики процесса из `/proc/<pid>/stat` (поля 14+15, HZ=100) до/после передачи; HZ=100. `CPU-секунды = ticks/100`. Для Xray mipsle CPU/wall >100% — используются несколько потоков.

## 1. Эталон канала: сырой TCP/HTTP без VLESS

50 МиБ (`52 428 800` байт), plain HTTP с `anchor-home:24446` через `router01:24446`, `curl -o /dev/null`, все ответы HTTP 200.

| Маршрут | Время, с | Б/с | Мбит/с |
|---|---:|---:|---:|
| direct, без WARP (`pppoe-wan`) | 1.991 | 26 328 573 | **210.63** |
| `warpk-a`, raw через WARP | 3.746 | 13 994 436 | **111.96** |
| `warpk-b`, raw через WARP | 4.841 | 10 830 642 | **86.65** |

Вывод: публичный DNAT + путь до `anchor-home` исправны; WARP-путь через оба слота пропускает >80 Мбит/с, то есть не является ограничением на уровне канала.

## 2. VLESS Reality/TCP на локальном стенде: direct vs WARP

**Одинаковые условия:** один `xray-core` на client1 (`26.12.22`, `Xray-linux-mips32le.zip → xray_softfloat`, Go 1.27.5, linux/mipsle); сервер `anchor-home` Xray `26.7.28` amd64, VLESS TCP Reality, `flow=""` (без Vision), `streamSettings` без TLS после Reality; один UUID/SNI `git.s38.dev`/shortId; SOCKS5 на localhost; plain HTTP-цель 20 МиБ (`20 971 520` байт) на `104.18.37.228` с Host `speed.cloudflare.com`; один и тот же `curl`. Разница только в маршруте outbound: без mark (direct через `pppoe-wan`) vs `sockopt.mark=0x51a` (через `warpk-a`).

| Метрика (20 МиБ) | Direct, без WARP | Через WARP `warpk-a` | Разница |
|---|---:|---:|---:|
| Получено, байт | 20 971 520 | 20 971 520 | — |
| Время wall, с | **18.727** | **21.309** | +13.8% |
| Скорость | 1 119 882 Б/с = **8.959 Мбит/с** | 984 154 Б/с = **7.873 Мбит/с** | −12.1% |
| CPU процесса Xray, с | **25.82** | **28.34** | **+2.52 с (+9.8%)** |
| CPU на МиБ, с/МиБ | **1.291** | **1.417** | **+0.126 (+9.8%)** |
| CPU/wall | 137.7% | 132.9% | — |

Контрольный короткий запрос 256 КиБ: direct HTTP 200 за 0.640 с, WARP HTTP 200 за 1.021 с. До этого — сырой TLS-fallback до того же anchor-home: direct `303` 0.566 с; через `warpk-a` 0.999 с; через `warpk-b` 1.333 с.

Выводы:
- VLESS-клиент на mipsle упирается в CPU уже **без WARP**: 25.82 с CPU на 20 МиБ и только ~9 Мбит/с при сыром канале 210 Мбит/с.
- WARP добавляет измеримую, но небольшую часть: ~+10% CPU на МиБ и +13.8% времени.
- Сервер и канал не виноваты: до anchor-home direct 210.63 Мбит/с, через те же `warpk` 86–112 Мбит/с.

### Важные ограничения этого замера

- Использован **Xray-core**, не `meow`/`sing-box`: `sing-box 1.13.18-extended` и `meow` не установили VLESS-сессию к тестовому Xray 26.7.28 на anchor-home (сервер предупреждал о минимальной версии Reality-клиента Xray v26.3.27); это отдельно не отлаживалось.
- Серверный CPU Xray на anchor-home в момент этих 20 МиБ не снимался; вывод основан на паре direct/WARP на одном клиенте и на том, что x86-сервер в отдельном локальном тесте держит ~114 Мбит/с VLESS.
- `routing_mark=0x51a` ведёт через `warpk-a` согласно текущей разметке проекта.

## 3. Ранее полученные данные на внешнем euserver07 (историческая справка, НЕ парный замер)

Все замеры на client1 через WARP до `213.193.199.99:443` (`VLESS Reality/Vision`), плюс отдельные замеры других ядер. Использованы как поиск, но не как доказательство «WARP vs без WARP», потому что прямого стабильного канала client1→euserver07 нет.

- сырой WARP TCP до VDS (временный HTTP на VDS, 50 МиБ): `warpk-a` 49.9 Мбит/с, `warpk-b` 58.8 Мбит/с;
- `meow` Vision на 20 МиБ: 11.5–11.8 Мбит/с, CPU `meow` 13.36–14.36 с за ~14.5 с (~92–97% одного ядра);
- `meow` Reality/TCP без Vision (порт `24443`): 11.19 Мбит/с, CPU 15.04 с за 15.51 с;
- `sing-box 1.13.18-extended` (Vision, mark 0x51b): 13.61 Мбит/с, CPU 16.13 с за 12.35 с;
- `xray-core 26.12.22` (Vision, mark 0x51b): 8.27 Мбит/с, CPU 27.63 с за 20.3 с;
- Xray на самом VDS (x86_64, loopback без WARP, только как справка): 113.84 Мбит/с;
- прямой HTTPS client1→euserver07: нестабилен (1 успех из 3, затем таймауты); ping напрямую 91–95 мс, через туннель 82–90 мс;
- прямой VLESS без WARP через `sing-box` на client1: единичные успешные короткие запросы, затем dial timeout; 8/8 попыток 1 МиБ — 0 байт. Парный замер на euserver07 поэтому невозможен.

Отдельно: задержка сырого TLS через WARP до `euserver07` вариативна (2–5 с против 0.4–0.6 с до Cloudflare и 0.6 с напрямую) на части эндпоинтов; это отдельный блокер по CHARTER п. 18, не объясняемый WARP-каналом вообще.

## 4. Незавершённые/отрицательные результаты

- **Shadowsocks AES-256-GCM** на `anchor-home:24445` (Xray inbound `shadowsocks`, method `aes-256-gcm`) был поднят и опубликован через `router01` правилом `wt_test_ss`; замер через `sing-box` на client1 (direct vs WARP, 20 МиБ, цель IP `104.18.37.228`) **не завершён**: вызовы обрывались, результатов нет. Это следующий кандидат: лёгкий AEAD без TLS/Reality.
- `sing-box`/`meow` к anchor-home Xray 26.7.28 не подключались; для них нужен совместимый сервер (или старый Xray/sing-box сервер).
- Прочие лёгкие кандидаты не проверялись: Shadowsocks-2022, VLESS Encryption (новый Xray), Trojan/TLS, VLESS TCP без TLS (диагностический потолок), WireGuard/AmneziaWG как транспорт для VLESS.

## 5. Временные ресурсы (проверить и убрать)

После экспериментов на стенде могли остаться:
- на `anchor-home` (LXC 223): `/tmp/xray-test`, `/tmp/wt-anchor-ss.json`, `/tmp/wt-anchor-ss.pid`, `/tmp/wt-anchor-ss.log`, `/tmp/wtweb` (файл blob 50 МиБ), `/tmp/wtweb.pid`, `/tmp/wtweb.log`; процессы Xray shadowsocks `:24445` и python http.server `:24446`;
- на `router01`: uci-правила `firewall.wt_test_ss`, `firewall.wt_test_raw` (и, возможно, `firewall.wt_test_vless`), после `uci commit firewall` и reload; удалять `uci -q delete firewall.wt_test_<имя>` и reload;
- на client1: `/tmp/wt-ss-*.json`, `/tmp/wt-ss*.log`, возможно `/tmp/xray-test` (удалён в 19:59, проверить), временные конфиги `sing-box`/`xray`;
- на euserver07: тестовый inbound `:24443` и правило ufw `24443/tcp`, `/tmp`-скрипты; на client1/EU также остатки прежних тестов.

Уборка обязательна до завершения работ; production `:443` на euserver07 не менялся.
