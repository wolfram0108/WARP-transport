---
title: "Цикл 1 — план исполнения и вводные для новой сессии"
description: "Пошаговый план первого полного цикла миссии WARP-транспорта: подготовка, прототип, VM-проверки, короткие клиентские тесты и приёмка."
type: plan
status: draft
updated: 2026-12-28
scope: [warp-transport]
tags: [warp-transport, mission, cycle1, plan, clients]
---

# Цикл 1 — план исполнения и вводные для новой сессии

> Рабочий план, не утверждённое ТЗ. 27.12.2026 владелец дал «делай»: цикл начат. Состояние этапов A–H — в [ROADMAP.md](ROADMAP.md), раздел «ГДЕ СЕЙЧАС»; здесь остаётся порядок работ.

## 1. Порядок чтения в новой сессии

1. `CLAUDE.md` проекта → [CHARTER.md](CHARTER.md) → [ROADMAP.md](ROADMAP.md) → [ENDPOINT-LIFECYCLE.md](ENDPOINT-LIFECYCLE.md) → [PROVISIONING.md](PROVISIONING.md) → [OBSERVABILITY.md](OBSERVABILITY.md) → этот файл.
2. Манифест проекта `warp-transport-dev/requirements.md` читается первым по правилу проекта, но при расхождении действуют последние решения владельца в миссии (манифест устарел: там ещё `sing-box-extended` и тесты только на VM).
3. Секреты и реальные VLESS-ссылки — только в `.env` (`WT_CLIENT_VLESS_1/2`, доступы client2); в логи и документы значения не попадают.
4. Статусы знаний: **ФИКСИРОВАНО** — не пересматривать без решения владельца/доказательства; **РАБОЧАЯ СХЕМА** — проверять и уточнять; **ИССЛЕДОВАНИЕ** — измерять на клиентах и заполнять реестры.

Исходная точка кода: `HEAD = a00bc69` + незакоммиченные изменения поиска/удержания (перечень в ROADMAP). Их нужно сохранить патчем/коммитом вне итогового дерева с согласия владельца; легаси затем удаляется полностью.

## 2. Что уже определено (не переисследовать)

- Главная цель — жизненный цикл WARP-эндпоинтов; вторая — лёгкий `meow-openwrt` для ROM. Шаг 1 использует `meow` только как минимальный исполнитель для VLESS-трафика/прокси; полная логика ядра — шаг 2.
- Два статуса эндпоинта: W (интернет через собственный AmneziaWG-туннель; поиск/допуск без VLESS) и V (VLESS-ссылка через слот до VDS; жёсткий фильтр службы; отказ V выбрасывает `Active`/`Standby`).
- Модель профиля: неизменяемый профиль на одно назначение (`slot-a`, `slot-b`, `probe`), один профиль — один живой интерфейс, адреса неуникальны, регистрация независима, без легаси-совместимости.
- `CandidatePool` — лиды, проверенные по W; TTL только приоритет, не удаление; перед слотом повторная проверка W+V.
- Drain — `graceful`/`forced` через `/connections` и `DELETE /connections/{id}` meow, предохранитель `DRAIN_TIMEOUT` (исследование).
- Владение: слоты `warpk-a/b` (`0x51a/0x51b`, `5181/5182`, pref `120/121`), зонд `wtprobe1` (`0x51c`, `5183`, pref `122`), манифест `/var/run/warp-transport/ownership.json`.
- Поиск: `bootstrap` (три W-verified максимально быстро), `emergency` (немедленно, без паузы), `background` (порции по 10 случайных до рабочего, не трогая `Active`).
- Провижининг: только Cloudflare control-plane; разрешены все методы обхода с самого роутера (SNI/Host, альтернативные хосты/зеркала, edge-IP/порты, DNS/DoH, IPv4/IPv6, свой WARP→VLESS); запрещены только внешние прокси/другие VPN/чужие серверы/готовые `warp.json`.
- Наблюдаемость: NDJSON-самописец в tmpfs без секретов и без флеша; доказательства S1–S5 по нему и отдельному тестовому скрипту.
- Испытания: юнит-тесты чистого ядра; VM — механика, безопасность ядра и инъекции отказов (S3-VM/S4-VM/S5-VM); клиенты client1/client2 — короткими тестами (не длиннее 5 минут каждый) в пределах доступного времени доступа; на клиентах искусственные отказы запрещены; первичный срез через 2–3 минуты; длинные окна и фоновые прогоны не применяются.
- Конечная точка миссии и релиз — в конце ROADMAP: backend, frontend и API на 100% у всех клиентов; до этого релиз не выпускается.

## 3. Очередность работ цикла 1

**Состояние на 2026-12-28:** все этапы A–K и живые проверки закрыты; релиз 1.5 опубликован (`v1.5`, коммит `7510fff`): судья `PASS`, CI зелёный, 8 ассетов релиза сверены по SHA-256, `master` обновлён; все четыре роутера на 1.5, `up`, SOCKS 204. Подробности — в ROADMAP «ГДЕ СЕЙЧАС» и в разделах ниже.

### Этап A. Согласование и сохранение эталона

- Получить «делай», разрешение на сохранение текущих незакоммиченных правок эталоном вне итогового дерева, окно и разрешения на действия у клиентов.
- Зафиксировать `git status`, `HEAD`, перечень изменённых/новых файлов; сохранить патч/коммит эталона; не смешивать со старым кодом.

### Этап B. Домен, хранилище, контракты событий/команд

- Чистые типы состояний/профилей/кандидатов/наблюдений; без логики в типах.
- Хранилище: новый версионируемый формат, атомарная запись через временный файл + rename, права `0600`, без чтения старых полей; сохранение не меняет роли и не нормализует состояние скрытно.
- Каталог событий/команд — строго по `ENDPOINT-LIFECYCLE.md` (единственный источник).
- Ворота: юнит-тесты типов/хранилища; документы синхронизированы.

### Этап C. Чистое ядро решений

- Машина удержания слотов (порог W/V, карантин, promote только сервисного `Standby`, немедленный аварийный поиск), планировщик кандидатов (проверенные/канонические первыми, пропуск живых/карантинных, курсор, bootstrap/emergency/background), правила `CandidatePool`, V-гейт.
- Без I/O, времени и сети внутри; время инъецируется.
- Ворота: юнит-тесты всех переходов и инвариантов I1–I29, включая регрессии по установленным дефектам.

### Этап D. Ядро Linux и сеть

- Адаптер `kernelnet`: создание/удаление AmneziaWG-сессий с нуля, `setconf` один раз до маршрутов/трафика, приватные таблицы/правила/метки, зонд `wtprobe1` со своим пространством имён, владение через `ownership.json`, очистка своих остатков, отказ при чужой коллизии.
- Проверка одинаковых адресов разных профилей; маршрутизация только по метке/таблице.
- Ворота: VM-механика (не oops, не зависших интерфейсов/правил/процессов, отмена/таймаут убирают всё, чужие объекты не затронуты); `dmesg`/`logread` чистые.

### Этап E. Провижининг

- Реализовать по `PROVISIONING.md`: генерация X25519, регистрация официальным способом, реестр стратегий доступа, независимые профили, хранение, срок/ротация/откат, отказ от запрещённых методов.
- Ворота: VM-сценарии управления (прямой путь; SNI/Host; альтернативный хост/порт/DoH как минимум; отказ всех стратегий → честный `unavailable`; частичная регистрация; откат); на клиентах проверить реальные стратегии.

### Этап F. Минимальный адаптер `meow` и сборка x86_64

- Собрать `meow-tiny` x86_64 из закреплённого коммита `02f885415ac622b27f32a06ec0417f06734303b3`; зафиксировать SHA-256 в ROADMAP; проверить на VM.
- Минимальный адаптер по контракту шага 1: фиксированный YAML (`vless-a`/`vless-b`, `routing-mark 0x51a/0x51b`, mixed `127.0.0.1:10810`, локальный API), процесс/готовность `CoreReady`/`CoreExit`, `SelectSlot`, `VerifyVless` через `/proxies/{tag}/delay`, `/connections` и `DELETE /connections/{id}`.
- Ворота: `meow -t`, API, реальный VLESS-трафик через слоты на VM, drain-smoke.

### Этап G. Probe, discovery worker, V-проверка, пул

- W-проба: прямой HTTP через помеченный сокет по заранее разрешённому IP из реестра целей/резолверов; без DNS через слот/Clash/VLESS; любой валидный HTTP-ответ — OK.
- V-проверка через `meow` по закреплённой ссылке слота; движок не готов — `Unknown`.
- Один последовательный воркер, один `wtprobe1`, режимы `bootstrap`/`emergency`/`background`, `CandidatePool` с состояниями и штампом свежести.

### Этап H. Оркестратор, API, самописец, фронтенд

- Единственный цикл владельца состояния; применение команд/событий с epoch/generation; восстановление селектора после `CoreReady`; никакого скрытого promote при сохранении; телеметрия вне критического пути.
- Самописец по `OBSERVABILITY.md` (tmpfs NDJSON, без секретов).
- API сохраняет существующий контракт web/LuCI; фронтенд не изменяется; инвентаризацию контракта выполнить до правок API.

### Этап I. VM-приёмка механики и инъекции отказов

**Статус на 2026-12-28:** на VM142 (24.10.8) и VM143 (25.12.6 apk) пройдены S1 без VLESS и S3-VM/S4-VM/S5-VM с blackhole в приватных таблицах слотов; на VM142 дополнительно проверены реальный трафик mixed/SOCKS, смена MTU с ротацией профилей, отказ при чужом `warpk-a`, target_unavailable, API/SSE/localdns и живой graceful-drain с медленным соединением; на VM143 — локальный DNS `127.0.0.53:53`. Обе VM возвращены в `stand-clean`. Частичная регистрация профилей (успех `probe`, отказ `slot-a`/`slot-b`) закрыта unit-тестом ядра `TestPartialProvisionFailureKeepsOldServiceProfiles` (`11d5415`). Отказы семейств стратегий провижининга проверены вживую на VM142 (b66dec1): отказ direct → `sni-www-edge0-443`; отказ direct+sni-host → `edge0-port1` (временный VM-only nft reject TCP/443); отказ direct+sni-host+edge-IP → `own-tunnel-api` на поднятом VLESS при временном VM-only reject портов провижининга, далее ротация gen2 и `refresh_path:"tunnel"`; evidence `evidence/vm142-2026-12-28/provision-strategies-b66dec1.txt`. Сырьё — `warp-transport-dev/evidence/vm142-2026-12-28/` и `vm143-2026-12-28/`. UI-прокликивание выполнено вживую через computer-use на client1 (Chrome, существующее окно LuCI): вкладки WARP/Тоннели/Настройки, тема, язык EN/RU, диапазон графика неделя/день, черновик MTU 1300→отмена (1280, «Изменений нет»); после кликов client1 `up`, VLESS healthy, SOCKS 204 0.354 с, MTU 1280, панель 919 Б; evidence `clients-2026-12-27/ui-clickthrough-client1-cua.txt`. Live recover мультиссылок проверен вживую на VM142 (`ac8a2a2`): приоритетная ссылка 24451 `WT_DEV_VLESS_TLS_VISION` и резервная 443 Reality `WT_CLIENT_VLESS_1`; временный VM-only `nft` reject TCP/24451 → оба слота переключились на 443 (`vless_link_failover` 06:01:47.37Z), снятие блока → возврат на 24451 после порога OK (`vless_link_recover` 06:01:55.60/55.75Z, 4 успешных пробы), SOCKS 204 0.322/0.341 с (evidence `vm142-2026-12-28/vless-live-recover.txt`). Живой сценарий отмены/таймаута in-flight `Open(ctx)` на VM142 PASS: после реального `ip rule add` (интерфейс+адрес+setconf+маршрут+правило уже созданы) `context.Canceled` и `context.DeadlineExceeded` дали полную уборку `rule del → route flush → link del`, манифест/таблица/интерфейс пусты, `oops=0` (evidence `vm142-2026-12-28/kernelnet-live-cancel.txt`). Частичная регистрация закрыта unit-тестом (`11d5415`), `scheduled_refresh`, отказы стратегий провижининга, all-unavailable, SERVFAIL localdns, резервный публичный UDP DNS и DoH (после исправления bootstrap-IP `ac8a2a2`) проверены вживую на VM142; переустановка той же версии 1.4 исправлена (`2f39302`) и проверена вживую на VM142/VM143 (opkg/apk), а также на client1 (mipsel, бинарник `290a…` → `81b5…`) и client2 (aarch64, `4f83…` → `313b…`): после обновления оба `up`, VLESS healthy, SOCKS 204 (0.371/0.353 с).

- S3-VM (удержание с удалением резерва и поиском замены), S4-VM (удаление основного → замена резервом → поиск запаса), S5-VM (отказ VLESS→VDS при живом W).
- Стимулы только на VM: blackhole в приватной таблице слота / `ip link set down` своего интерфейса; чужие правила не трогать; после теста стимул снять.
- Ворота: полная механика, уборка, отсутствие oops; доказательства — команды, счётчики `tspu-gw`, логи, API; VM возвращены в `stand-clean`.

### Этап J. Клиентский цикл (client1 + client2) короткими тестами

- Предусловия client1/client2 подтверждены; оба клиента работают на master `b66dec1` (`up`, VLESS+TLS+Vision, SOCKS 204). client2: официальный podkop 0.7.24-r1 и `sing-box-tiny 1.12.22-r1` установлены (выключены), Tailscale/SSH независимы, overlay свободно ~18.8 МБ; старый WARP-транспорт вычищен. S1 с чистого старта без VLESS пройден обоими (client1 34.7 с, client2 49.9 с после внешнего WARP-handshake отказа), S2 10 МиБ — 46.54/47.64 Мбит/с.
- Сборки daemon: mipsel_24kc для client1, aarch64_cortex-a53 для client2; установка атомарная с бэкапом и готовым откатом; легаси-совместимости нет. **client2** полностью вычищен от старого WARP-транспорта 27.12.2026. **client1**: замена WARP-транспорта выполняется на месте непосредственно перед тестами (предварительной чистки client1 нет); заменяются только наше приложение и его хвосты, podkop и его `sing-box` не трогаются.
- Запуск обоих клиентов короткими тестами (не длиннее 5 минут каждый) в пределах доступного времени доступа; итерации по 2–3 минуты; после каждой правки единственный повторный короткий срез на обоих клиентах. Длительные фоновые прогоны не проводятся.
- Обязательные замеры: S1 (без VLESS, три W=OK ≤3 мин), S2 (реальный поток VLESS до VDS, Мбит/с по слотам), S3 (3 минуты удержания под реальным трафиком без разрывов), наблюдение естественных S4/V-отказов в пределах коротких проверок (не имитировать на клиенте); самописец + API + нагрузка.
- Доказательства: NDJSON-журнал, состояние API, результаты тестового скрипта, реальные запросы; на клиентах только чтение/установка нашего приложения и реальный трафик, никаких искусственных отказов.

### Этап K. Приёмка, уборка, релиз

- Выполнить критерии и конечную точку ROADMAP: backend/frontend/API на 100% у всех клиентов; доказательства собраны; легаси и временные файлы удалены; стенд `stand-clean`.
- Отчёт владельцу. Релиз — только после конечной точки и отдельного решения владельца.

## 4. Доказательства по критериям

| Критерий | Где | Что собрать |
|---|---|---|
| S1 чистый старт без VLESS | клиенты | время до трёх W=OK; записи `journal_start`, `provision_result`, `candidate_verified(W)×3` |
| S2 VLESS-поток | клиенты | байты/время/Мбит/с по каждому слоту; `v_check` в журнале |
| S3 удержание 3 минуты | клиенты | непрерывный трафик без ошибок; отсутствие `state_transition`/`selector_change` активного слота |
| S3-VM/S4-VM/S5-VM | VM | стимул/время, переходы, drain, поиск замены, счётчики `tspu-gw`, отсутствие oops/зависших ресурсов |
| Конечная точка | клиенты+репозиторий | 100% backend/frontend/API у всех клиентов; прокликивание UI; чистое дерево без легаси |

## 5. Реестры, которые заполняются в цикле

- [ENDPOINT-LIFECYCLE.md](ENDPOINT-LIFECYCLE.md) — «Числовые параметры как предмет исследования» (пороги W/V, периоды, таймауты, карантин, `DRAIN_TIMEOUT`, свежесть пула, скорость/замена).
- [PROVISIONING.md](PROVISIONING.md) — реестр стратегий доступа (что реально сработало у client1/client2, с датой и провайдером).
- [OBSERVABILITY.md](OBSERVABILITY.md) — лимиты журнала и период сэмплов, фактическая нагрузка.
- Каждое значение записывается с источником: клиент/провайдер, дата, метод замера. Стендовые значения не переносятся как норма.

## 6. Чего нельзя делать

- Не менять боевые router01, podkop/Tailscale на клиентах, чужие правила и приложения; не перезагружать узлы без внеполосного доступа.
- Не использовать внешние прокси, другие VPN, серверы владельца/mesh, готовые `warp.json`, чужие генераторы.
- Не имитировать отказы на клиентах; не делать длинных синтетических наблюдений; не хардкодить числовые пороги; не читать легаси-форматы; не выпускать релиз до конечной точки.
- Не менять UI без отдельного решения владельца.

## 7. Что требует явного решения владельца в новой сессии

1. Повторное независимое ревью миссии — по желанию.
2. Решение о релизе — только после конечной точки, отдельно.


### Матрица покрытия инвариантов I1–I29 (2026-12-28)

Составлена по ENDPOINT-LIFECYCLE.md: для каждого инварианта — автоматические проверки и/или live-сырьё. Непокрытых пунктов нет; где определяющим является архитектурный контракт, это указано явно.

| ID | Чем подтверждён |
|---|---|
| I1 | Состояния и роли хранит только `core.Machine`; `kernelnet.Adapter` не содержит ролей/команд ролей; `TestCoreHasNoSleepSynchronizationOrIOImports`, `internal/kernelnet/kernelnet_test.go` (Open/Close только namespace), live S3–S5/rotation |
| I2 | `TestVGateStandbyPromoteActive`, `TestManualSwitchRejectedKeepsTrafficOnActive`, `TestActiveWThresholdPromotesStandbyThenDrains`; live S1/S3/S4/S5 |
| I3 | `TestOpenSequenceAndManifestIntents`, `TestOpenCancelMidwayCleansEverything`, `domain.TestSlotNamespaceMapping`; live kernelnet cancel/timeout |
| I4 | `kernelnet.Open` всегда создаёт новый link и делает один setconf; `TestOpenSequenceAndManifestIntents`, `TestRotationRollsBackToPreviousProfileOnFailure`; live graceful-drain/ротация MTU |
| I5 | `TestOpenSequenceAndManifestIntents`, `TestVGateStandbyPromoteActive`; live S1 (WarpReady→VerifyingV→Standby/Active), kernelnet cancel |
| I6 | `TestRecoverRemovesOwnedLeftoversInClosingOrder`, `TestOpenFailureCleansEverythingAndKeepsNoSecret`; live graceful-drain и kernelnet cancel/timeout (`rule del → route flush → link del`) |
| I7 | `TestSingleWFailureDoesNotClose`, `TestMultiLinkFailoverAndRecovery` (одиночный промах не меняет выбор); live S3 (порог W/V) |
| I8 | `TestTargetUnavailableIsNotAnEndpointFailure`, `TestProbeTargetUnavailableDoesNotQuarantineCandidate`, `TestBootstrapVerificationFailuresRestartSearchWithoutVless`; live target_unavailable и S1 без VLESS |
| I9 | `TestHandshakeOnlyNotAccepted`; live S1 (`candidate_verified` по реальному HTTP, не handshake) |
| I10 | `TestActiveFailureWithoutReserveClearsSelectorAndSearchesEmergency`, `TestActiveProfileRotationUsesHealthyReserveAndRebuildsOldSlot`; live S3/S4 (Active не тронут) |
| I11 | `TestPlanBackgroundRandomBatch`, `TestPlanEmergencyIgnoresQuarantineAndRotates`, `TestPlanBootstrapPreferredThenAnchorsThenRandom`; discovery tests; live S1 (один `wtprobe1`, три кандидата) |
| I12 | `TestBootstrapStopsAtThreeAndRanksByLatency`, `TestEmergencyIgnoresQuarantineInPlanRequest`, `TestBootstrapVerificationFailuresRestartSearchWithoutVless`; live S1/emergency |
| I13 | `TestRotationRollsBackToPreviousProfileOnFailure`, `TestActiveProfileRotationUsesHealthyReserveAndRebuildsOldSlot`; live S4/S5 (старый резерв до проверки кандидата) |
| I14 | `TestQuarantineGrowsAndBounded`, `TestEmergencyIgnoresQuarantineInPlanRequest`, `TestTTLOnlyLowersPriorityNeverDeletes`; live S3 |
| I15 | `orchestrator.TestResourceSampleFields`; по контракту `ResourceSample`/замер скорости не входят в события решений ядра (код-контракт), live S3 под трафиком |
| I16 | `TestOpenCancelMidwayCleansEverything`, `TestStopDuringOpeningClosesPartiallyOpenedSession`, `TestStopCancelsSearchAndLateProbeResultIsIgnored`, `discovery.TestProbeCanceledContextDoesNoKernelWork`; live kernelnet cancel/timeout (реальные объекты) |
| I17 | `storage.TestSaveStateIsPureAndRoundTripsExactly`, `TestFreshStateHasNoRolesOrEndpoints`, `domain`/`storage` round-trip; live сохранение без скрытой нормализации |
| I18 | `TestRestartResetsSessionsAndMarksPoolStale`; live `selector_change result:"reapplied"` после CoreReady/перезапуска движка (vless-live-recover, VM142) |
| I19 | `TestForeignInterfaceIsConflictAndNotTouched`, `TestForeignRuleAtOurPrefIsConflict`; live отказ при чужом `warpk-a` и чистая уборка |
| I20 | `TestRecoverRemovesOwnedLeftoversInClosingOrder`, `TestOpenFailureCleansEverythingAndKeepsNoSecret`; live остановки/отмена: `procs=0 ifaces=0 rules=0`, таблицы пусты, манифест удалён |
| I21 | `TestCoreHasNoSleepSynchronizationOrIOImports` (скан чистых файлов `internal/core`) |
| I22 | `TestBootstrapVerificationFailuresRestartSearchWithoutVless`; live S1 без VLESS (client1 34.7 с, client2 49.9 с, VM143 17.3 с) |
| I23 | `TestVFailThresholdDiscardsSlotEvenWhenWOK`, `TestVGateStandbyPromoteActive`; live S5 (W=OK, V=FAIL → выбрасывание) |
| I24 | `TestVFailThresholdDiscardsSlotEvenWhenWOK`; live S5-VM (V-порог при W=OK, promote/замена слота) |
| I25 | `TestVUnknownWhenCoreNotReadyIsNotFailure`; live S1 без VLESS (V=Unknown не отказ, WarpReady) |
| I26 | `TestBootstrapStopsAtThreeAndRanksByLatency`, `TestPlanBootstrapPreferredThenAnchorsThenRandom`, `TestPlanUsesConfiguredHostEvenWithoutScanUniverse`; live S1 `candidate_verified=3` |
| I27 | `TestTTLOnlyLowersPriorityNeverDeletes`, `TestRestartResetsSessionsAndMarksPoolStale`; live ротация/карантин |
| I28 | `TestVGateStandbyPromoteActive`, `TestVUnknownWhenCoreNotReadyIsNotFailure`, `TestBootstrapVerificationFailuresRestartSearchWithoutVless`, `TestMultiLinkFailoverAndRecovery`; live WarpReady без VLESS и V-гейт |
| I29 | `kernelnet.TestOpenSequenceAndManifestIntents`, `TestOpenCancelMidwayCleansEverything`, `TestRecoverRemovesOwnedLeftoversInClosingOrder`; live kernelnet cancel/timeout (намерения в манифесте до объектов, уборка по манифесту, манифест пуст) |

### Итог раунда 25 (2026-12-28)

Live-механика закрыта полностью: `kernelnet` cancel/timeout in-flight `Open(ctx)` с реальными объектами ядра (VM142), VLESS multi-link failover и recover (VM142), UI-прокликивание через computer-use в существующем окне Chrome на client1 (LuCI: вкладки, тема, язык, диапазоны графика, черновик настроек без сохранения). Матрица I1–I29 сведена выше; `install.sh` проверен на opkg/apk и реальных клиентах; apk+ipk для x86_64, mipsel_24kc, aarch64_cortex-a53 собраны из `ac8a2a2`; client1/client2 обновлены на `ac8a2a2` и отдают одинаковые webui-ассеты. Остаётся только внешний запуск GitHub Actions (YAML синтаксически валиден, jobs build/release; нет локального `gh`/токена/раннера) и отдельное решение владельца о релизе/версии.

### Закрытие недоделки протокола (691e3e6, 2026-12-28)

API снимка (`orchestrator.VlessInfo`) теперь отдаёт несекретные `security` и `insecure`; UI (`app.js`, `tunnelMeta`) выводит `Reality`/`TLS` из ссылки, flow — только если задан, и добавляет «без проверки сертификата»/«certificate check disabled» при `allowInsecure=1`. Хардкод `'{flow} · Reality'` удалён. Тесты: `TestSnapshotVlessExposesTLSInsecureWithoutCredentials`, `TestScriptDerivesTunnelProtocolFromLinkSecurity`; `go vet/test/build` и `node --check` зелёные. client1 переведён на `WT_CLIENT_VLESS_1`, client2 — на `WT_CLIENT_VLESS_2` (443, Reality, `insecure:false`) только после `healthy:true` новой ссылки, старые dev-ссылки удалены; оба `up`, SOCKS 204; UI-метка проверена вживую в Chrome через computer-use: `213.193.199.99:443 · xtls-rprx-vision · Reality`. Все 8 строк ROADMAP со старыми `⚠/⛔` переведены в `✅` с фактическими доказательствами; единственный внешний остаток — запуск GitHub Actions (нет gh/токена/раннера), релиз/версия — решение владельца (1.4 не менялась).

### Чистая установка с нуля (e6805cf, 2026-12-28)

`install.sh` обновляет списки пакетов перед установкой зависимостей и на шаге `curl/ca-bundle` проверяет фактическое наличие `curl` и `/etc/ssl/certs/ca-certificates.crt` (повторяет установку, терпит состояние opkg `deinstall ok installed`). Чистая установка на снапшотах `stand-clean` VM142 (OpenWrt 24.10.8, opkg) и VM143 (25.12.6, apk) без warp-transport/AmneziaWG/meow/curl/списков пакетов — одна команда `install.sh install` из локальной подложки: RC=0, установлены AmneziaWG (модуль загружен), ip-full, meow 0.33.3, warp-transport 1.4 (691e3e6, бинарь `0ed9c633…`), служба запущена, S1 3 кандидата / 2 `WarpReady`, панель 919 Б. На реальных client1/client2 проверялось обновление существующей установки (без сноса рабочей конфигурации); чистая установка подтверждена на чистых VM обеих веток OpenWrt. Evidence: `evidence/vm142-2026-12-28/clean-install-691e3e6.txt`, `evidence/vm143-2026-12-28/clean-install-691e3e6.txt`.

### Финальная переделка приёмки: чистая установка, поиск с нуля, удержание (`589f597`, 2026-12-28)

Предыдущие проверки с восстановленным старым state/профилями и известными endpoint-ами признаны невалидной приёмкой для главной задачи (создание и удержание эндпоинтов): они не демонстрировали поиск с нуля. Переделано на обоих клиентах:

- `install.sh` не содержит версий OpenWrt/AWG: `REL/ARCH/TGT` определяются из `/etc/openwrt_release`; `minver|amneziawg-tools|1.0.20250903` и `source|awg_repos|2Grey/awg-openwrt Slava-Shchipunov/awg-openwrt` заданы данными в `preflight.conf`; `ensure_awg` читает метаданные скачанного пакета, принимает только kmod с поддержкой I1 и tools >= minver, иначе источник пропускается; явный `WARP_TRANSPORT_SIDELOAD_DIR` изолирован от `$PWD`, невалидный локальный пакет не блокирует релиз.
- client1 и client2: удалены `warp-transport`, `meow-tiny`, `amneziawg-tools`, `kmod-amneziawg`, бинарники/конфиг/state/модуль (`ip-full` оставлен — системная зависимость `wireguard-tools`); одна команда `install.sh install` из минимальной подложки скачала и установила AWG `.02-r2` и meow 0.33.3, служба запущена.
- Свежая регистрация профилей и bootstrap-поиск с нуля без старых профилей/пула/endpoint-ов: client1 — 4 `candidate_verified` (bootstrap: 162.159.192.1:1701, 162.159.195.1:1701, 188.114.96.1:1701; затем emergency), 2 `WarpReady`, добавлен `WT_CLIENT_VLESS_1` → `up`, SOCKS 204 0.462 с; client2 — 3 `candidate_verified` (162.159.192.1:1701, 162.159.195.1:1701, 188.114.97.1:1701), 2 `WarpReady`, добавлен `WT_CLIENT_VLESS_2` → `up`, SOCKS 204 0.452 с.
- Удержание 120 с под реальным трафиком на свежих профилях: client1 21/21 SOCKS 204, 5×524288 Б HTTP 200, `w_ok=60/w_fail=0`, `v_ok=60/v_fail=0`, endpoint-ы и `issued_at` без изменений; client2 21/21 SOCKS 204, 5×524288 Б HTTP 200, `w_ok=62/w_fail=0`, `v_ok=62/v_fail=0`, endpoint-ы и `issued_at` без изменений.
- Чистые VM142 (opkg) и VM143 (apk) на `589f597`: `RC=0`, свежий S1 3 кандидата/2 `WarpReady`, панель 919 Б.
- Evidence: `clients-2026-12-27/client1-clean-install-final.txt`, `client2-clean-install-final.txt`; `vm142-2026-12-28/clean-install-final-589f597.txt`, `vm143-2026-12-28/clean-install-final-589f597.txt`.

### Дополнительные чистые установки: router01 и 192.168.1.242 (589f597, 2026-12-28)

- **router01** (192.168.1.1, OpenWrt 25.12.7, aarch64_cortex-a53, mediatek/filogic, apk; до теста — старый легаси-стек `warp-transport 1.4-r1` + `sing-box-extended` и Tachyon 2.0.4). Снесены `warp-transport`, `sing-box-extended`, `amneziawg-tools`, `kmod-amneziawg` (`ip-full` оставлен как системная зависимость `wireguard-tools`/`ddns-scripts`; Tachyon не тронут). После сноса GitHub с router01 стал недоступен через старый прокси, поэтому использована полная локальная подложка (AWG 25.12.7 aarch64 + meow apk + наш apk + SHA256SUMS, скачанные на хосте): `install.sh install` → RC=0 за 39 с, установлены новые AWG `.02-r2` и meow 0.33.3, модуль загружен, служба running. Свежий поиск с нуля: 3 кандидата (`162.159.192.1:2408`, `162.159.192.1:1701`, `162.159.195.1:1701`), 2 `WarpReady`; `ROUTER01_WARP_VLESS_URL` → `up`, SOCKS 204 0.312 с, панель 919 Б, GitHub снова 200, Tachyon жив. Удержание 90 с: 17/17 SOCKS 204, 2×524288 Б HTTP 200, `w_ok=46/w_fail=0`, `v_ok=46/v_fail=0`, endpoint-ы и `issued_at 07:49:44Z` без изменений. Evidence: `router01-2026-12-28/clean-install-final.txt`.
- **192.168.1.242** (OpenWrt 24.10.0, mipsel_24kc, ramips/mt7621, opkg; старый `warp-transport 1.0`, `amneziawg-tools 1.0.20240213`, `kmod-amneziawg 6.6.73-r1`). Старый стек снесён с `ip-full` как системной зависимостью; минимальная подложка: `install.sh install` → RC=0 за 86 с, новые AWG `.02-r2` и meow 0.33.3 установлены; свежий поиск с нуля — 3 кандидата (`162.159.192.1:2408`, `162.159.192.1:1701`, `162.159.195.1:1701`), 2 `WarpReady`; `WT_TEST_VLESS` → `up`, SOCKS 204 0.388 с, панель 919 Б, pier :8088 цел. Удержание 90 с: 17/17 SOCKS 204, 2×524288 Б HTTP 200, `w_ok=47/w_fail=0`, `v_ok=47/v_fail=0`, endpoint-ы и `issued_at 07:46:46Z` без изменений. Evidence: `router242-2026-12-28/clean-install-final.txt`.

### Кандидат релиза 1.5 (`4308e84`, 2026-12-28)

Версия поднята в `install.sh` (`VERSION="1.5"`) и README («Изменения 1.5»); собраны 6 кандидатов (`ipk`+`apk` × `x86_64`, `mipsel_24kc`, `aarch64_cortex-a53`) и `SHA256SUMS` в `warp-transport-dev/builds/release-1.5-candidate/`, без публикации. Приёмка кандидата:

- VM142 (opkg) и VM143 (apk), чистые снапшоты: `install.sh install` RC=0 (173 с / 47 с), установлен `warp-transport 1.5`, свежий S1 с нуля (3 кандидата/2 `WarpReady`), панель 919 Б; VM возвращены в `stand-clean`.
- client1: чистая установка RC=0, `version 1.5`, свежий поиск (bootstrap 3 + emergency, 2 `WarpReady`), `up`, SOCKS 204 0.476 с; удержание 60 с — 11/11 SOCKS 204, 1×524288 Б HTTP 200, endpoint-ы и `issued_at 08:07:48Z` неизменны, `w_ok=32/w_fail=0`, `v_ok=31/v_fail=0`.
- client2: чистая установка, `version 1.5`, свежий поиск 3 кандидата/2 `WarpReady`, `up`, SOCKS 204 0.368 с; удержание 60 с — 11/11 SOCKS 204, 1×524288 Б HTTP 200, endpoint-ы/`issued_at 08:10:45Z` неизменны, `w_ok=30/w_fail=0`, `v_ok=31/v_fail=0`.
- 192.168.1.242: чистая установка, `version 1.5`, свежий поиск 3/2, `up`, SOCKS 204 0.414 с, pier :8088 цел; удержание 60 с — 11/11 SOCKS 204, 1×524288 Б HTTP 200, endpoint-ы/`issued_at 08:12:59Z` неизменны, `w_ok=31/w_fail=0`, `v_ok=31/v_fail=0`.
- router01: полная локальная подложка 25.12.7 aarch64 (AWG/meow/1.5 apk/SHA), чистая установка RC=0 за 40 с, `version 1.5`, свежий поиск 3/2, `up`, SOCKS 204 0.293 с, Tachyon 2 процесса живы; удержание 60 с — 12/12 SOCKS 204, 2×524288 Б HTTP 200, endpoint-ы/`issued_at 08:14:32Z` неизменны, `w_ok=32/w_fail=0`, `v_ok=34/v_fail=0`.
- Evidence: `evidence/release-1.5/{vm142,vm143,client1,client2,router01,router242}.txt`. На момент приёмки кандидата push/tag/публикация не выполнялись; тег `v1.5` в итоге поставлен на `7510fff` (см. «Релиз 1.5»).

### Релиз 1.5 (2026-12-28)

- Судья выпуска `release_judge.py` актуализирован под текущий проект (коммит `7510fff`): манифест `internal/settings/preflight.conf`, список архитектур из матрицы `.github/workflows/release.yml`, проверка текущего manifest-driven retry в `install.sh`. Вердикт `PASS` для `v1.5` на `7510fff`, `release-verdicts/v1.5.json`, блокеров 0.
- CI run `52257741730` (ветка `release-1.5`, `7510fff`): три build-job `success`, `release` skipped.
- Тег `v1.5` на `7510fff` запушен; workflow run `52257945000`: три build-job и release-job `success`. Релиз https://github.com/wolfram0108/WARP-transport/releases/tag/v1.5: 8 ассетов (6 пакетов, `preflight.conf`, `SHA256SUMS`), SHA-256 всех 7 файлов из `SHA256SUMS` и API digest совпали.
- `master` обновлён до `7510fff`; raw `install.sh` отдаёт `VERSION="1.5"`. Все четыре роутера на 1.5, `up`, SOCKS 204, `Tachyon` на router01 и pier :8088 на 242 целы.
