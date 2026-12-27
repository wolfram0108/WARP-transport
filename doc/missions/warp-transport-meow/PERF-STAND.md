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

## 4a. Матрица протоколов на `sing-box 1.13 extended` (client1 → anchor-home, 20 МиБ, цель IP `104.18.37.228` + Host `speed.cloudflare.com`)

Одинаковый объём 20 МиБ, SOCKS5, один `sing-box`; порты anchor-home опубликованы через router01 DNAT. Режим WARP — `routing_mark=0x51a` через `warpk-a`.

| Протокол / транспорт | Direct без WARP | Через WARP |
|---|---|---|
| VLESS TCP **без TLS/Reality** (`:24444`) | **1.909 с, 10 985 990 Б/с = 87.89 Мбит/с**, CPU 1.74 с | **1.903 с, 11 019 500 Б/с = 88.16 Мбит/с**, CPU 1.77 с |
| Shadowsocks AES-256-GCM (`:24445`) | 12.659 с, 1 656 708 Б/с = **13.25 Мбит/с**, CPU 17.24 с | 20.00 с (лимит curl) отдано 16 456 322 Б из 20 971 520, 822 716 Б/с = **6.58 Мбит/с**, CPU 13.88 с |
| VMess TCP none (`:24448`) | не установился (`000`, 0 Б) | не установился (`000`, 0 Б) — конфиг требует отдельной отладки |

Контрольные 256 КиБ: VLESS none direct и WARP оба `200`; SS оба `200`; VMess оба `000`.

**Вывод:** на одном client1 и одном канале VLESS без TLS/Reality проходит ~88 Мбит/с и без WARP, и через WARP при CPU всего 1.74–1.77 с на 20 МиБ (~0.087 с/МиБ). Основную стоимость CPU создаёт именно Reality/TLS-слой (у Xray Reality 25.82 с/20 МиБ, у sing-box Shadowsocks AES 17.24 с/20 МиБ; оба протокола сильно уступают). WARP сам по себе добавляет к VLESS-none лишь ~0.03 с CPU (~1.7%) и не снижает скорость (88 Мбит/с), то есть **не WARP и не TCP-транспорт — узкое место, а крипто-обвязка Reality/TLS на mipsle**. Требуются лёгкие шифрованные протоколы с дешёвым AEAD/без двойного TLS (либо оптимизированный crypto backend), а не VLESS без шифрования (он непригоден для реальной эксплуатации, только эталон).

## 4b. Штатный `meow` на том же локальном стенде (главный парный замер)

`/usr/bin/meow` (тот же бинарник, что использует служба) на client1, отдельный процесс, YAML в стиле штатного: один VLESS Reality/TCP-прокси без flow на `anchor-home` через публичный `91.144.171.204:24444`; SOCKS mixed-port localhost; plain HTTP 20 МиБ на IP `104.18.37.228` с Host `speed.cloudflare.com`; `curl` один и тот же. Direct — proxy без `routing-mark` (pppoe-wan); WARP — `routing-mark: 1306` (`warpk-a`). CPU — `/proc/<pid>/stat` 14+15, HZ=100.

| Метрика (20 МиБ, реальный `meow`) | Direct без WARP | Через WARP `warpk-a` | Разница |
|---|---:|---:|---:|
| Получено, байт | 20 971 520 | 20 971 520 | — |
| Время wall, с | **13.393** | **15.939** | +19.0% |
| Скорость | 1 565 810 Б/с = **12.526 Мбит/с** | 1 315 711 Б/с = **10.526 Мбит/с** | −16.0% |
| CPU процесса, с | **13.55** | **15.32** | +1.77 с (**+13.1%**) |
| CPU на МиБ, с/МиБ | **0.6775** | **0.7660** | **+13.1%** |
| CPU/wall | ~101% (одно ядро) | ~96% (одно ядро) | — |

Короткий контроль 256 КиБ: direct `200` TTFB 0.661 с; WARP `200` TTFB 0.893 с.

**Вывод (на штатном meow, одинаковые условия):** уже без WARP `meow` упирается в одно ядро mipsle и даёт лишь 12.5 Мбит/с при 100% CPU на фоне сырого канала 210 Мбит/с; через WARP — 10.5 Мбит/с и +13% CPU на МиБ. WARP добавляет часть нагрузки (~13%), но основной предел — сам VLESS/Reality в meow на mipsle. Это согласуется с косвенным замером Xray (25.8 с CPU) и протокольной матрицей (VLESS без TLS/Reality — 88 Мбит/с при 1.74 с CPU).

## 4c. Trojan/TLS и Hysteria2 через реальный `meow` на локальном стенде (20 МиБ)

Сервер: `sing-box 1.14.11` linux-amd64 на `anchor-home`, самоподписанный сертификат; Trojan/TCP `:24446` и Hysteria2/UDP `:24447`, опубликованы DNAT на router01 (`wt_trojan`, `wt_hy2`). Клиент: штатный `/usr/bin/meow` на client1, отдельные YAML, `skip-cert-verify: true`, `sni: git.s38.dev`, SOCKS localhost; цель та же — plain HTTP 20 МиБ на `104.18.37.228` (`Host: speed.cloudflare.com`). Direct — без mark, WARP — `routing-mark: 1306` (`warpk-a`).

| Протокол (`meow`) | Direct без WARP | Через WARP `warpk-a` |
|---|---|---|
| **Trojan/TLS (TCP)** | **3.076 с, 6 818 141 Б/с = 54.55 Мбит/с**, CPU **2.94 с** (~95% одного ядра) | **4.097 с, 5 118 476 Б/с = 40.95 Мбит/с**, CPU **2.87 с** |
| **Hysteria2 (UDP/QUIC)** | **4.469 с, 4 692 807 Б/с = 37.54 Мбит/с**, CPU **4.95 с** (>1 ядра) | короткий запрос `000` за 0.662 с, поток `000`; через WARP в этом стенде не поднялась (UDP/QUIC+DNAT/WARP не отлажено) |

Короткий контроль 256 КиБ: Trojan direct `200` TTFB 0.898 с, WARP `200` TTFB 1.070 с; Hysteria2 direct `200` TTFB 0.617 с, WARP `000`.

**Вывод:** Trojan/TLS на `meow` в 4.3 раза быстрее Reality по скорости direct (54.55 против 12.53 Мбит/с) при CPU 2.94 с против 13.55 с; через WARP — 40.95 Мбит/с при 2.87 с CPU против 10.53 Мбит/с / 15.32 с у Reality. Trojan уже близок к цели ≥50 Мбит/с (direct проходит, через WARP 40.95 — на 18% ниже) и является лучшим шифрованным кандидатом из проверенных. Hysteria2 direct 37.5 Мбит/с (медленнее Trojan), WARP-режим не работает в текущем стенде.

## 4d. VLESS поверх обычного TLS (без Reality) через реальный `meow`

Сервер: Xray 26.7.28 amd64 на `anchor-home:24446`, VLESS TCP + TLS, self-signed RSA2048 CN `git.s38.dev`; DNAT router01 `wt_vlesh`. Клиент `/usr/bin/meow` на client1, VLESS proxy `tls: true`, `skip-cert-verify: true`, `servername: git.s38.dev`, `client-fingerprint: chrome`, без Reality; цель/объём те же (20 МиБ plain HTTP на IP `104.18.37.228`, Host `speed.cloudflare.com`). Direct без mark; WARP mark 1306.

| VLESS+TLS (`meow`) | Direct без WARP | Через WARP `warpk-a` |
|---|---:|---:|
| Время, с | **3.386** | **4.770** |
| Скорость | 6 193 445 Б/с = **49.55 Мбит/с** | 4 396 772 Б/с = **35.17 Мбит/с** |
| CPU процесса, с | **3.13** | **3.37** |
| CPU/МиБ | 0.1565 | 0.1685 |

Контроль 256 КиБ: direct `200` TTFB 0.673 с; WARP `200` TTFB 0.991 с.

**Вывод:** замена Reality на обычный TLS в VLESS даёт ускорение в 4 раза относительно Reality (49.55 против 12.53 direct; 35.17 против 10.53 WARP) и снижает CPU в 4–4.5 раза. Это почти совпадает с Trojan/TLS (54.55/40.95) — TLS-слой в `meow` быстрый, тяжёлой была именно Reality-обвязка. До ≥50 Мбит/с через WARP не хватает ~30%: следующий шаг — подбор TLS cipher (ChaCha20 vs AES-GCM), сертификат ECDSA, отпечаток/версия TLS; VLESS Encryption ещё не измерен.

## 5. Итог для выбора протокола (2026-12-27)

Главная причина низкой скорости на client1 — CPU mipsle на крипто-обработке протокола, не WARP. Лучшие шифрованные варианты на реальном `meow`: Trojan/TLS (54.55 Мбит/с direct, 40.95 WARP) и VLESS+TLS (49.55 direct, 35.17 WARP). VLESS TCP без TLS/Reality (87.9–88.2 Мбит/с) оставлен только как лабораторный эталон и не годится для выдачи клиентам из-за отсутствия шифрования. Reality в `meow`/Xray на mipsle слишком дорог (8–12 Мбит/с). Для разработки на EU VDS формируются три dev-конфига: `wt-dev-vless-tls` (VLESS TCP+TLS, без flow), `wt-dev-vless-tls-vision` (VLESS TCP+TLS, Vision), `wt-dev-trojan-tls` (Trojan/TCP+TLS); самоподписанный сертификат, отдельные порты и реквизиты только в dev-зоне/`.env`. Цель после оптимизации TLS: ≥50 Мбит/с direct и через WARP.

## 6. Временные ресурсы (проверить и убрать)

После экспериментов на стенде могли остаться:
- на `anchor-home` (LXC 223): `/tmp/xray-test`, `/tmp/wt-anchor-ss.json`, `/tmp/wt-anchor-ss.pid`, `/tmp/wt-anchor-ss.log`, `/tmp/wtweb` (файл blob 50 МиБ), `/tmp/wtweb.pid`, `/tmp/wtweb.log`; процессы Xray shadowsocks `:24445` и python http.server `:24446`;
- на `router01`: uci-правила `firewall.wt_test_ss`, `firewall.wt_test_raw` (и, возможно, `firewall.wt_test_vless`), после `uci commit firewall` и reload; удалять `uci -q delete firewall.wt_test_<имя>` и reload;
- на client1: `/tmp/wt-ss-*.json`, `/tmp/wt-ss*.log`, возможно `/tmp/xray-test` (удалён в 19:59, проверить), временные конфиги `sing-box`/`xray`;
- на euserver07: тестовый inbound `:24443` и правило ufw `24443/tcp`, `/tmp`-скрипты; на client1/EU также остатки прежних тестов.

Уборка обязательна до завершения работ; production `:443` на euserver07 не менялся.

## 7. Проверка трёх dev-конфигов на EU VDS через реальный `meow` (WARP)

2026-12-27 ~20:30 UTC. Конфиги на EU `213.193.199.99`: VLESS+TLS без flow `:24451`, VLESS+TLS с Vision `:24451`, Trojan+TLS `:24452`; self-signed ECDSA, `skip-cert-verify`. Клиент `/usr/bin/meow`, YAML из `warp-transport-dev/dev-tunnels/`, `routing-mark: 1306` (`warpk-a`). Цель plain HTTP на IP `104.18.37.228` с `Host: speed.cloudflare.com`; поток 10 МиБ.

| Dev-конфиг | TTFB 256 КиБ | 10 МиБ: время | Скорость | CPU `meow` |
|---|---:|---:|---:|---:|
| `wt-dev-vless-tls` | 200 / 0.573 с | 2.215 с | 4 734 135 Б/с = **37.87 Мбит/с** | 1.48 с |
| `wt-dev-vless-tls-vision` | 200 / 0.570 с | 2.102 с | 4 989 405 Б/с = **39.92 Мбит/с** | **1.11 с** |
| `wt-dev-trojan-tls` | 200 / 0.569 с | 2.233 с | 4 696 477 Б/с = **37.57 Мбит/с** | 1.41 с |

Все три работают через WARP. Лучший результат — **VLESS+TLS с Vision**: 39.92 Мбит/с и наименьший CPU (1.11 с на 10 МиБ); отставание от цели ≥50 Мбит/с — ~20%, требуется оптимизация TLS (шифр/отпечаток/слот). Реквизиты — только в `.env` (`WT_DEV_*`) и `warp-transport-dev/dev-tunnels/`.

## 8. Интеграция VLESS+TLS+Vision в приложение (v10, коммит `614ae39`)

Парсер `internal/vless/parse.go` принимает `security=tls` и `allowInsecure=1`; рендерер `internal/meow/yaml.go` для TLS не пишет `reality-opts`, при insecure добавляет `skip-cert-verify: true`. Сборка v10 установлена на оба клиента; оба переведены на dev-ссылку `WT_DEV_VLESS_TLS_VISION` (`213.193.199.99:24451`, Vision), состояние `vless: port 24451, flow xtls-rprx-vision, primary:true, active:true, healthy:true`.

| Клиент | SOCKS 10 МиБ через приложение (WARP) | Скорость |
|---|---:|---:|
| client1 | 1.964 с | 5 339 816 Б/с = **42.72 Мбит/с** |
| client2 | 2.006 с | 5 226 956 Б/с = **41.82 Мбит/с** |

Оба HTTP 200, Tailscale на client2 жив. До цели ≥50 Мбит/с через WARP остаётся ~15%. Reality на тех же клиентах давал ~10 Мбит/с.

## 9. Перебор слота и TLS-отпечатка для VLESS+TLS+Vision (client1, dev EU:24451, 10 МиБ)

- Оба WARP-слота при отпечатке chrome: `warpk-a` (mark 1306) 4 709 001 Б/с = 37.67 Мбит/с, CPU 1.35 с; `warpk-b` (mark 1307) 4 703 587 Б/с = 37.63 Мбит/с, CPU 1.31 с (~60% одного ядра). Слоты равны; полной загрузки CPU нет.
- Отпечатки (chrome): chrome 35.99, firefox 39.66, safari 38.77, ios 37.26, **android 41.64 (лучший)**, edge 40.55 Мбит/с. Все HTTP 200.
- Ни один отпечаток не дал ≥50 Мбит/с; дальше проверять сырой потолок текущего WARP-пути до EU (сырой HTTP/TCP к временному файлу на EU) и серверный TLS/cipher, а не только клиент.
