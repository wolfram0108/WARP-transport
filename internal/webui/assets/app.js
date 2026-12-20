(function () {
  'use strict';

  const ICON = {
    brand: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3.2 14.4c2.7 0 2.7-4.8 5.4-4.8s2.7 4.8 5.4 4.8 2.7-4.8 5.4-4.8"/><circle cx="3.2" cy="14.4" r="1.35" fill="currentColor" stroke="none"/><circle cx="20.8" cy="9.6" r="1.35" fill="currentColor" stroke="none"/></svg>',
    chart: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 19V5"/><path d="M4 19h16"/><path d="m7 15 3.5-4 3 2.5L19 7"/></svg>',
    shield: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3.2 19 6v5.4c0 4.3-2.9 7.5-7 9.4-4.1-1.9-7-5.1-7-9.4V6l7-2.8Z"/><path d="m9.2 12.1 2 2 3.7-4"/></svg>',
    clock: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="8.5"/><path d="M12 7.6V12l2.8 1.8"/></svg>',
    link: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10 14a4.2 4.2 0 0 0 6 0l2.6-2.6a4.2 4.2 0 0 0-6-6L11 7"/><path d="M14 10a4.2 4.2 0 0 0-6 0l-2.6 2.6a4.2 4.2 0 0 0 6 6L13 17"/></svg>',
    copy: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="8.5" y="8.5" width="11" height="11" rx="2.5"/><path d="M15.5 8.5v-2A2.5 2.5 0 0 0 13 4H6.5A2.5 2.5 0 0 0 4 6.5V13a2.5 2.5 0 0 0 2.5 2.5h2"/></svg>',
    trash: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 7h16"/><path d="M9 7V4.8h6V7"/><path d="m18 7-.9 12.2H6.9L6 7"/><path d="M10 11v4.5M14 11v4.5"/></svg>',
    arrowRight: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14"/><path d="m13 6 6 6-6 6"/></svg>',
    arrowUp: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 19V5"/><path d="m6 11 6-6 6 6"/></svg>',
    arrowDown: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 5v14"/><path d="m6 13 6 6 6-6"/></svg>',
    plus: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>',
    check: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m20 6-11 11-5-5"/></svg>',
    refresh: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 11a8 8 0 0 0-14.5-3.8L4 9"/><path d="M4 4v5h5"/><path d="M4 13a8 8 0 0 0 14.5 3.8L20 15"/><path d="M20 20v-5h-5"/></svg>',
    server: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="4.5" width="17" height="6" rx="2"/><rect x="3.5" y="13.5" width="17" height="6" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/></svg>',
    route: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="6" cy="18.5" r="2"/><circle cx="18" cy="5.5" r="2"/><path d="M8 18.5h5.5a3.5 3.5 0 0 0 0-7h-3a3.5 3.5 0 0 1 0-7H16"/></svg>',
    search: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>',
    info: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="8.5"/><path d="M12 11v5"/><circle cx="12" cy="7.8" r=".9" fill="currentColor" stroke="none"/></svg>',
    alert: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V13"/><circle cx="12" cy="16.4" r=".95" fill="currentColor" stroke="none"/></svg>',
    inbox: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 13.5 6.2 5.8A2 2 0 0 1 8.1 4.4h7.8a2 2 0 0 1 1.9 1.4L20 13.5"/><path d="M4 13.5v3.6a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-3.6h-4.5l-1.2 2h-4.6l-1.2-2H4Z"/></svg>',
    moon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20.5 14.2A8.5 8.5 0 0 1 9.8 3.5a8.5 8.5 0 1 0 10.7 10.7Z"/></svg>',
    sun: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2.8v2M12 19.2v2M2.8 12h2M19.2 12h2M5.5 5.5l1.4 1.4M17.1 17.1l1.4 1.4M18.5 5.5l-1.4 1.4M6.9 17.1l-1.4 1.4"/></svg>'
  };

  const I18N = {
    ru: {
      'app.title': 'WARP-транспорт',
      'brand.warp': 'WARP',
      'brand.transport': 'транспорт',
      'nav.aria': 'Разделы панели',
      'nav.warp': 'WARP',
      'nav.vless': 'Тоннели',
      'header.autostart': 'Автозапуск',
      'power.running': 'запущено',
      'power.stopped': 'остановлено',
      'power.starting': 'запуск',
      'power.stopping': 'остановка',
      'power.offline': 'нет связи',
      'power.stopHover': 'остановить?',
      'power.startHover': 'запустить?',
      'power.hint.running': 'Нажмите, чтобы остановить транспорт',
      'power.hint.stopped': 'Нажмите, чтобы запустить транспорт',
      'lang.code': 'EN',
      'lang.switchToEn': 'Switch to English',
      'lang.switchToRu': 'Переключить на русский',
      'theme.switchToDark': 'Включить тёмную тему',
      'theme.switchToLight': 'Включить светлую тему',
      'common.dash': '—',
      'unit.ms': 'мс',
      'duration.days': '{n} д',
      'duration.hours': '{n} ч',
      'duration.minutes': '{n} мин',
      'duration.seconds': '{n} с',
      'error.network': 'Нет связи с панелью транспорта',
      'error.operation': 'Операция не выполнена',
      'toast.autostartOn': 'Автозапуск включён',
      'toast.autostartOff': 'Автозапуск выключен',
      'warp.eyebrow': 'Панель управления',
      'warp.title': 'WARP-транспорт',
      'warp.subtitle.runningReady': 'Основной канал работает, резерв готов.',
      'warp.subtitle.runningNoReserve': 'Основной канал работает. Резервный слот свободен.',
      'warp.subtitle.runningSearching': 'Основной канал работает, идёт поиск нового резерва.',
      'warp.subtitle.stopped': 'Транспорт остановлен. Запустите его, чтобы вернуть доступ.',
      'stat.transport': 'Транспорт',
      'stat.transportRunning': 'Запущен',
      'stat.transportStopped': 'Остановлен',
      'stat.autostartOn': 'автозапуск включён',
      'stat.autostartOff': 'автозапуск выключен',
      'stat.primary': 'Основной канал',
      'stat.reserve': 'Резервный канал',
      'stat.nowLatency': '{value} мс сейчас',
      'stat.primarySub': 'основной канал',
      'stat.stoppedSub': 'транспорт остановлен',
      'stat.searching': 'идёт поиск',
      'stat.noReserve': 'нет резерва',
      'label.endpoint': 'Эндпоинт',
      'checked.at': 'Проверено в {time}',
      'checked.unknown': 'Проверка не выполнялась',
      'channel.primary': 'Основной',
      'channel.reserve': 'Резервный',
      'channel.status.working': 'Работает',
      'channel.status.ready': 'Готов',
      'channel.status.stopped': 'Остановлен',
      'channel.status.down': 'Не отвечает',
      'channel.status.checking': 'Проверяется',
      'channel.actions.switch': 'Перейти на резерв',
      'channel.actions.deletePrimary': 'Удалить основной',
      'channel.actions.replaceReserve': 'Заменить резерв',
      'channel.actions.deleteReserve': 'Удалить резервный',
      'channel.empty.title': 'Основной WARP-канал не задан',
      'channel.empty.text': 'Основной канал ещё не настроен.',
      'channel.reserveEmpty.title': 'Резервный слот пуст',
      'channel.reserveEmpty.text': 'Нажмите «Заменить резерв», чтобы запустить автопоиск нового канала.',
      'channel.reserveEmpty.action': 'Искать резерв',
      'channel.search.badge': 'Резервный слот',
      'channel.search.title': 'Идёт автопоиск нового резерва',
      'channel.search.note': 'Проверяем кандидатов и выбираем лучшего. Основной канал продолжает работать.',
      'channel.search.progress': 'Проверено {done} из {total}',
      'channel.search.progressNoTotal': 'Проверяем список WARP-эндпоинтов',
      'channel.search.error.title': 'Новый резерв не найден',
      'channel.search.error.action': 'Искать резерв',
      'graph.title': 'Доступность и задержка',
      'graph.subtitle': 'История проверок канала WARP',
      'graph.channelAria': 'Канал для графика',
      'graph.periodAria': 'Период графика',
      'graph.uptime': 'Подключение живёт',
      'graph.avgLatency': 'Средняя задержка',
      'graph.maxLatency': 'Максимум',
      'graph.legendHeight': 'Высота — задержка, мс',
      'graph.legendAvailable': 'Доступно',
      'graph.legendPartial': 'Сбои',
      'graph.legendDown': 'Недоступно',
      'graph.legendNoData': 'Нет данных',
      'graph.footnote': 'Данные: шаг {step} · блок {block}',
      'graph.loading': 'Загружаем историю…',
      'graph.loadError': 'Не удалось загрузить историю доступности',
      'graph.retry': 'Повторить',
      'graph.noChannel': 'Канал ещё не настроен',
      'graph.noData': 'Нет данных за этот период',
      'graph.tooltip.latency': 'Задержка',
      'graph.tooltip.avg': 'средняя',
      'graph.tooltip.max': 'максимум',
      'graph.tooltip.probes': 'Проверок',
      'range.5m': '5 мин',
      'range.1h': 'час',
      'range.24h': 'день',
      'range.7d': 'неделя',
      'range.30d': 'месяц',
      'range.all': 'всё',
      'range.avail.5m': 'Доступность за 5 минут',
      'range.avail.1h': 'Доступность за час',
      'range.avail.24h': 'Доступность за 24 часа',
      'range.avail.7d': 'Доступность за неделю',
      'range.avail.30d': 'Доступность за месяц',
      'range.avail.all': 'Доступность за всё время',
      'status.ok': 'Доступно',
      'status.partial': 'Были сбои',
      'status.down': 'Недоступно',
      'status.nodata': 'Нет данных',
      'connect.title': 'Параметры подключения',
      'connect.subtitle': 'Локальные адреса для приложений на роутере.',
      'connect.proxyLabel': 'SOCKS5-прокси',
      'connect.dnsLabel': 'DNS-вход',
      'connect.copy': 'Копировать',
      'connect.ariaCopyProxy': 'Скопировать адрес SOCKS5-прокси',
      'connect.ariaCopyDns': 'Скопировать адрес DNS-входа',
      'connect.copiedProxy': 'SOCKS5-прокси скопирован',
      'connect.copiedDns': 'DNS-вход скопирован',
      'connect.copyFailed': 'Не удалось скопировать автоматически',
      'connect.note': 'Трафик приложений, использующих этот прокси, идёт через активный WARP-канал.',
      'vlessPreview.title': 'VLESS-тоннели',
      'vlessPreview.subtitle': 'Приоритетный список до VDS.',
      'vlessPreview.open': 'Открыть',
      'vlessPreview.ariaOpen': 'Открыть раздел VLESS-тоннелей',
      'vlessPreview.empty': 'Ссылки ещё не добавлены',
      'vless.countAria': 'Ссылок: {count}',
      'vless.eyebrow': 'Маршрутизация',
      'vless.title': 'VLESS-тоннели',
      'vless.subtitle': 'Приоритетный список ссылок до VDS. Первая ссылка становится основной, остальные ждут своей очереди.',
      'vless.stats.total': 'Всего ссылок',
      'vless.stats.active': 'Активна',
      'vless.stats.queued': 'В очереди',
      'vless.add.title': 'Добавить ссылку',
      'vless.add.subtitle': 'Новая ссылка встаёт в конец очереди как резерв.',
      'vless.add.placeholder': 'Вставьте VLESS-ссылку: vless://…',
      'vless.add.label': 'VLESS-ссылка',
      'vless.add.submit': 'Добавить ссылку',
      'vless.add.emptyError': 'Вставьте VLESS-ссылку.',
      'vless.add.invalidError': 'Не удалось разобрать VLESS-ссылку.',
      'vless.add.success': 'Ссылка добавлена в резерв',
      'vless.list.title': 'Список тоннелей',
      'vless.empty.title': 'Ссылок пока нет',
      'vless.empty.text': 'Добавьте VLESS-ссылку, чтобы поднять тоннель до VDS.',
      'tunnel.role.primary': 'Основная',
      'tunnel.role.reserve': 'Резерв',
      'tunnel.status.active': 'Активна',
      'tunnel.status.waiting': 'Ожидает',
      'tunnel.status.stopped': 'Остановлена',
      'tunnel.status.unavailable': 'Недоступна',
      'tunnel.meta': '{flow} · Reality',
      'tunnel.orderAria': 'Позиция {n}',
      'tunnel.moveUp': 'Переместить выше',
      'tunnel.moveDown': 'Переместить ниже',
      'tunnel.delete': 'Удалить',
      'tunnel.reorderToast': 'Порядок ссылок изменён',
      'tunnel.deleteToast.primaryNext': 'Основной стала следующая ссылка',
      'tunnel.deleteToast.deleted': 'Ссылка удалена',
      'dialog.cancel': 'Отмена',
      'dialog.switch.title': 'Перейти на резервный канал?',
      'dialog.switch.text': 'Резервный станет основным и начнёт нести весь трафик. Старый основной будет удалён; на освободившееся место резерва сразу начнётся автопоиск.',
      'dialog.switch.confirm': 'Перейти на резерв',
      'dialog.switch.toast': 'Переход на резерв выполнен',
      'dialog.deletePrimary.title': 'Удалить основной канал?',
      'dialog.deletePrimary.text': 'Трафик сначала безопасно перейдёт на резервный канал. Затем основной будет удалён, а на освободившееся место резерва сразу начнётся автопоиск.',
      'dialog.deletePrimary.confirm': 'Удалить и перейти',
      'dialog.deletePrimary.toast': 'Основной канал удалён, трафик на резерве',
      'dialog.replaceReserve.title': 'Заменить резервный канал?',
      'dialog.replaceReserve.text': 'Текущий резерв будет удалён, основной продолжит работать без перерыва. На освободившееся место сразу начнётся автопоиск нового резерва.',
      'dialog.replaceReserve.confirm': 'Заменить резерв',
      'dialog.replaceReserve.toast': 'Запущен поиск нового резерва',
      'dialog.deleteReserve.title': 'Удалить резервный канал?',
      'dialog.deleteReserve.text': 'Резерв будет удалён, основной продолжит работать без перерыва. Сразу начнётся автопоиск нового резерва.',
      'dialog.deleteReserve.confirm': 'Удалить и искать',
      'dialog.deleteReserve.toast': 'Резерв удалён, запущен поиск',
      'dialog.deleteTunnel.titlePrimary': 'Удалить основную ссылку?',
      'dialog.deleteTunnel.titleReserve': 'Удалить резервную ссылку?',
      'dialog.deleteTunnel.textPrimaryNext': 'Основной станет следующая ссылка — {host}:{port}. Трафик переключится на неё. Ссылка будет удалена.',
      'dialog.deleteTunnel.textPrimaryLast': 'Это последняя VLESS-ссылка. Туннели до VDS перестанут работать, пока вы не добавите новую.',
      'dialog.deleteTunnel.textReserve': 'Резервная ссылка будет удалена. Основная и её приоритет не изменятся.',
      'dialog.deleteTunnel.confirmPrimaryNext': 'Удалить и переключить',
      'dialog.deleteTunnel.confirmDelete': 'Удалить',
      'footer.version': 'Версия {version}',
      'footer.panel': 'Панель управления WARP-транспортом'
    },
    en: {
      'app.title': 'WARP Transport',
      'brand.warp': 'WARP',
      'brand.transport': 'transport',
      'nav.aria': 'Panel sections',
      'nav.warp': 'WARP',
      'nav.vless': 'Tunnels',
      'header.autostart': 'Autostart',
      'power.running': 'running',
      'power.stopped': 'stopped',
      'power.starting': 'starting',
      'power.stopping': 'stopping',
      'power.offline': 'offline',
      'power.stopHover': 'stop?',
      'power.startHover': 'start?',
      'power.hint.running': 'Click to stop the transport',
      'power.hint.stopped': 'Click to start the transport',
      'lang.code': 'RU',
      'lang.switchToEn': 'Switch to English',
      'lang.switchToRu': 'Переключить на русский',
      'theme.switchToDark': 'Switch to dark theme',
      'theme.switchToLight': 'Switch to light theme',
      'common.dash': '—',
      'unit.ms': 'ms',
      'duration.days': '{n} d',
      'duration.hours': '{n} h',
      'duration.minutes': '{n} min',
      'duration.seconds': '{n} s',
      'error.network': 'No connection to the transport panel',
      'error.operation': 'Operation failed',
      'toast.autostartOn': 'Autostart enabled',
      'toast.autostartOff': 'Autostart disabled',
      'warp.eyebrow': 'Control panel',
      'warp.title': 'WARP Transport',
      'warp.subtitle.runningReady': 'The primary channel is up and the reserve is ready.',
      'warp.subtitle.runningNoReserve': 'The primary channel is up. The reserve slot is free.',
      'warp.subtitle.runningSearching': 'The primary channel is up; a new reserve is being searched for.',
      'warp.subtitle.stopped': 'The transport is stopped. Start it to restore access.',
      'stat.transport': 'Transport',
      'stat.transportRunning': 'Running',
      'stat.transportStopped': 'Stopped',
      'stat.autostartOn': 'autostart on',
      'stat.autostartOff': 'autostart off',
      'stat.primary': 'Primary channel',
      'stat.reserve': 'Reserve channel',
      'stat.nowLatency': '{value} ms now',
      'stat.primarySub': 'primary channel',
      'stat.stoppedSub': 'transport stopped',
      'stat.searching': 'searching',
      'stat.noReserve': 'no reserve',
      'label.endpoint': 'Endpoint',
      'checked.at': 'Checked at {time}',
      'checked.unknown': 'Not checked yet',
      'channel.primary': 'Primary',
      'channel.reserve': 'Reserve',
      'channel.status.working': 'Working',
      'channel.status.ready': 'Ready',
      'channel.status.stopped': 'Stopped',
      'channel.status.down': 'Unreachable',
      'channel.status.checking': 'Checking',
      'channel.actions.switch': 'Switch to reserve',
      'channel.actions.deletePrimary': 'Delete primary',
      'channel.actions.replaceReserve': 'Replace reserve',
      'channel.actions.deleteReserve': 'Delete reserve',
      'channel.empty.title': 'Primary WARP channel is not set',
      'channel.empty.text': 'The primary channel has not been configured yet.',
      'channel.reserveEmpty.title': 'Reserve slot is empty',
      'channel.reserveEmpty.text': 'Press “Replace reserve” to start an automatic search for a new channel.',
      'channel.reserveEmpty.action': 'Find reserve',
      'channel.search.badge': 'Reserve slot',
      'channel.search.title': 'Searching for a new reserve',
      'channel.search.note': 'We are checking candidates and picking the best one. The primary channel keeps working.',
      'channel.search.progress': 'Checked {done} of {total}',
      'channel.search.progressNoTotal': 'Checking the WARP endpoint list',
      'channel.search.error.title': 'No new reserve found',
      'channel.search.error.action': 'Find reserve',
      'graph.title': 'Availability and latency',
      'graph.subtitle': 'WARP channel probe history',
      'graph.channelAria': 'Channel for the chart',
      'graph.periodAria': 'Chart period',
      'graph.uptime': 'Connection uptime',
      'graph.avgLatency': 'Average latency',
      'graph.maxLatency': 'Peak latency',
      'graph.legendHeight': 'Height = latency, ms',
      'graph.legendAvailable': 'Available',
      'graph.legendPartial': 'Partial',
      'graph.legendDown': 'Down',
      'graph.legendNoData': 'No data',
      'graph.footnote': 'Data: step {step} · block {block}',
      'graph.loading': 'Loading history…',
      'graph.loadError': 'Could not load availability history',
      'graph.retry': 'Retry',
      'graph.noChannel': 'Channel is not configured yet',
      'graph.noData': 'No data for this period',
      'graph.tooltip.latency': 'Latency',
      'graph.tooltip.avg': 'avg',
      'graph.tooltip.max': 'max',
      'graph.tooltip.probes': 'Probes',
      'range.5m': '5 min',
      'range.1h': 'hour',
      'range.24h': 'day',
      'range.7d': 'week',
      'range.30d': 'month',
      'range.all': 'all',
      'range.avail.5m': 'Availability over 5 minutes',
      'range.avail.1h': 'Availability over the last hour',
      'range.avail.24h': 'Availability over 24 hours',
      'range.avail.7d': 'Availability over the week',
      'range.avail.30d': 'Availability over the month',
      'range.avail.all': 'Availability all time',
      'status.ok': 'Available',
      'status.partial': 'Partial outages',
      'status.down': 'Unavailable',
      'status.nodata': 'No data',
      'connect.title': 'Connection details',
      'connect.subtitle': 'Local addresses for apps on the router.',
      'connect.proxyLabel': 'SOCKS5 proxy',
      'connect.dnsLabel': 'DNS input',
      'connect.copy': 'Copy',
      'connect.ariaCopyProxy': 'Copy the SOCKS5 proxy address',
      'connect.ariaCopyDns': 'Copy the DNS input address',
      'connect.copiedProxy': 'SOCKS5 proxy copied',
      'connect.copiedDns': 'DNS input copied',
      'connect.copyFailed': 'Could not copy automatically',
      'connect.note': 'Traffic from apps using this proxy goes through the active WARP channel.',
      'vlessPreview.title': 'VLESS tunnels',
      'vlessPreview.subtitle': 'Prioritised list to your VDS.',
      'vlessPreview.open': 'Open',
      'vlessPreview.ariaOpen': 'Open the VLESS tunnels section',
      'vlessPreview.empty': 'No links added yet',
      'vless.countAria': 'Links: {count}',
      'vless.eyebrow': 'Routing',
      'vless.title': 'VLESS tunnels',
      'vless.subtitle': 'A prioritised list of links to your VDS. The first link becomes primary; the rest wait in line.',
      'vless.stats.total': 'Total links',
      'vless.stats.active': 'Active',
      'vless.stats.queued': 'Queued',
      'vless.add.title': 'Add a link',
      'vless.add.subtitle': 'A new link joins the end of the queue as a reserve.',
      'vless.add.placeholder': 'Paste a VLESS link: vless://…',
      'vless.add.label': 'VLESS link',
      'vless.add.submit': 'Add link',
      'vless.add.emptyError': 'Paste a VLESS link.',
      'vless.add.invalidError': 'Could not parse the VLESS link.',
      'vless.add.success': 'Link added as a reserve',
      'vless.list.title': 'Tunnel list',
      'vless.empty.title': 'No links yet',
      'vless.empty.text': 'Add a VLESS link to bring up a tunnel to your VDS.',
      'tunnel.role.primary': 'Primary',
      'tunnel.role.reserve': 'Reserve',
      'tunnel.status.active': 'Active',
      'tunnel.status.waiting': 'Waiting',
      'tunnel.status.stopped': 'Stopped',
      'tunnel.status.unavailable': 'Unavailable',
      'tunnel.meta': '{flow} · Reality',
      'tunnel.orderAria': 'Position {n}',
      'tunnel.moveUp': 'Move up',
      'tunnel.moveDown': 'Move down',
      'tunnel.delete': 'Delete',
      'tunnel.reorderToast': 'Link order changed',
      'tunnel.deleteToast.primaryNext': 'The next link became primary',
      'tunnel.deleteToast.deleted': 'Link deleted',
      'dialog.cancel': 'Cancel',
      'dialog.switch.title': 'Switch to the reserve channel?',
      'dialog.switch.text': 'The reserve will become primary and carry all traffic. The old primary will be deleted, and a new reserve will be searched for immediately.',
      'dialog.switch.confirm': 'Switch to reserve',
      'dialog.switch.toast': 'Switched to the reserve',
      'dialog.deletePrimary.title': 'Delete the primary channel?',
      'dialog.deletePrimary.text': 'Traffic will first move safely to the reserve channel. Then the primary will be deleted, and a new reserve will be searched for immediately.',
      'dialog.deletePrimary.confirm': 'Delete and switch',
      'dialog.deletePrimary.toast': 'Primary deleted; traffic is on the reserve',
      'dialog.replaceReserve.title': 'Replace the reserve channel?',
      'dialog.replaceReserve.text': 'The current reserve will be deleted while the primary keeps working without interruption. A new reserve will be searched for immediately.',
      'dialog.replaceReserve.confirm': 'Replace reserve',
      'dialog.replaceReserve.toast': 'Search for a new reserve started',
      'dialog.deleteReserve.title': 'Delete the reserve channel?',
      'dialog.deleteReserve.text': 'The reserve will be deleted while the primary keeps working without interruption. A new reserve will be searched for immediately.',
      'dialog.deleteReserve.confirm': 'Delete and search',
      'dialog.deleteReserve.toast': 'Reserve deleted; search started',
      'dialog.deleteTunnel.titlePrimary': 'Delete the primary link?',
      'dialog.deleteTunnel.titleReserve': 'Delete the reserve link?',
      'dialog.deleteTunnel.textPrimaryNext': 'The next link — {host}:{port} — will become primary. Traffic will switch to it. This link will be deleted.',
      'dialog.deleteTunnel.textPrimaryLast': 'This is the last VLESS link. Tunnels to your VDS will stop working until you add a new one.',
      'dialog.deleteTunnel.textReserve': 'The reserve link will be deleted. The primary link and its priority will not change.',
      'dialog.deleteTunnel.confirmPrimaryNext': 'Delete and switch',
      'dialog.deleteTunnel.confirmDelete': 'Delete',
      'footer.version': 'Version {version}',
      'footer.panel': 'WARP Transport control panel'
    }
  };

  const RANGE_KEYS = ['5m', '1h', '24h', '7d', '30d', 'all'];

  function boot(root, host) {
    const base = (host.getAttribute('data-api') || '').replace(/\/+$/, '');
    const API = base + '/api/v1';
    const $ = sel => root.querySelector(sel);
    const page = $('#page');
    const dialog = $('#confirmDialog');
    const dialogTitle = $('#dialogTitle');
    const dialogText = $('#dialogText');
    const dialogConfirm = $('#dialogConfirm');
    const dialogCancel = $('#dialogCancel');
    const dialogIcon = $('#dialogIcon');
    const toastEl = $('#toast');

    let lang = 'ru';
    try {
      if (host.getAttribute('data-lang') === 'en' || new URLSearchParams(location.search).get('lang') === 'en') lang = 'en';
    } catch (e) {}
    const THEME_KEY = 'warp-transport.theme';
    let theme = 'light';
    let themeExplicit = false;
    try {
      const savedTheme = localStorage.getItem(THEME_KEY);
      if (savedTheme === 'light' || savedTheme === 'dark') {
        theme = savedTheme;
        themeExplicit = true;
      }
    } catch (e) {}
    if (!themeExplicit && window.matchMedia) {
      theme = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
    }
    let activeTab = 'warp';
    try {
      const saved = location.hash === '#vless' ? 'vless' : (location.hash === '#warp' ? 'warp' : localStorage.getItem('warp-transport.tab'));
      if (saved === 'vless' || saved === 'warp') activeTab = saved;
    } catch (e) {}

    let current = null;
    let offline = false;
    let busy = false;
    let powerPending = null;
    let autostartPending = false;
    let eventSource = null;
    let pendingConfirm = null;
    let toastTimer = null;
    let graphRange = '24h';
    let graphChannel = 'primary';
    let historyData = null;
    let historyLoading = false;
    let historyError = '';
    let historyReqSeq = 0;
    let historySig = '';
    const historyCache = new Map();
    let linkDraft = '';
    let formErrorKey = '';
    let formErrorText = '';
    let lastStatsHtml = '';
    let lastGridHtml = '';
    let lastGraphHtml = '';
    let lastVlessStatsHtml = '';
    let lastVlessListHtml = '';
    let lastVlessCount = '';

    function t(key, vars) {
      const dict = I18N[lang] || I18N.ru;
      let s = dict[key];
      if (s == null) s = I18N.ru[key];
      if (s == null) s = key;
      if (vars) {
        Object.keys(vars).forEach(k => { s = s.split('{' + k + '}').join(String(vars[k])); });
      }
      return s;
    }
    function esc(value) {
      return String(value == null ? '' : value).replace(/[&<>"']/g, ch => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch]));
    }
    function locale() { return lang === 'en' ? 'en-US' : 'ru-RU'; }
    function running() {
      const tr = current && current.transport ? current.transport : {};
      return tr.enabled !== false && tr.state !== 'stopped';
    }
    function fmtInt(value) {
      if (value == null || !isFinite(Number(value))) return t('common.dash');
      return new Intl.NumberFormat(locale(), { maximumFractionDigits: 0 }).format(Math.round(Number(value)));
    }
    function fmtPercent(value) {
      if (value == null || !isFinite(value)) return t('common.dash');
      if (value >= 99.995) return '100';
      const digits = value >= 99 ? 2 : 1;
      return new Intl.NumberFormat(locale(), { minimumFractionDigits: digits, maximumFractionDigits: digits }).format(value);
    }
    function fmtDuration(ms) {
      if (ms == null || !isFinite(ms) || ms < 0) return t('common.dash');
      const total = Math.floor(ms / 1000);
      if (total < 60) return t('duration.seconds', { n: total });
      const d = Math.floor(total / 86400);
      const h = Math.floor((total % 86400) / 3600);
      const m = Math.floor((total % 3600) / 60);
      if (d > 0) return t('duration.days', { n: d }) + (h > 0 ? ' ' + t('duration.hours', { n: h }) : '');
      if (h > 0) return t('duration.hours', { n: h }) + (m > 0 ? ' ' + t('duration.minutes', { n: m }) : '');
      return t('duration.minutes', { n: m });
    }
    function fmtTime(value) {
      if (!value) return t('common.dash');
      const d = new Date(value);
      if (isNaN(d.getTime())) return t('common.dash');
      return new Intl.DateTimeFormat(locale(), { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(d);
    }
    function checkedLabel(value) {
      if (!value) return t('checked.unknown');
      return t('checked.at', { time: fmtTime(value) });
    }
    function niceScale(maxLatency) {
      const scales = [100, 200, 300, 400, 500, 600, 800, 1000, 1200, 1500, 2000];
      return scales.find(s => s >= (maxLatency || 0) * 1.08) || Math.ceil((maxLatency || 100) * 1.2 / 100) * 100;
    }
    function fmtBlockTitle(startSec, endSec, rangeKey) {
      const s = new Date(startSec * 1000);
      const e = new Date(Math.max(startSec, endSec - 1) * 1000);
      if (rangeKey === '5m') {
        return new Intl.DateTimeFormat(locale(), { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(s) + ' – ' + new Intl.DateTimeFormat(locale(), { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(e);
      }
      if (rangeKey === '1h') {
        return new Intl.DateTimeFormat(locale(), { hour: '2-digit', minute: '2-digit' }).format(s) + ' – ' + new Intl.DateTimeFormat(locale(), { hour: '2-digit', minute: '2-digit' }).format(e);
      }
      if (rangeKey === 'all') {
        return new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'short', year: 'numeric' }).format(s) + ' – ' + new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'short', year: 'numeric' }).format(e);
      }
      return new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }).format(s) + ' – ' + new Intl.DateTimeFormat(locale(), { hour: '2-digit', minute: '2-digit' }).format(e);
    }

    async function request(path, options) {
      const opts = Object.assign({ method: 'GET' }, options || {});
      opts.headers = Object.assign({ 'Content-Type': 'application/json' }, opts.headers || {});
      if (opts.body && typeof opts.body !== 'string') opts.body = JSON.stringify(opts.body);
      let res;
      try {
        res = await fetch(API + path, opts);
      } catch (e) {
        throw new Error(t('error.network'));
      }
      let data = null;
      try { data = await res.json(); } catch (e) { data = null; }
      if (!res.ok) {
        throw new Error((data && data.error && data.error.message) || t('error.operation'));
      }
      return data;
    }

    function showToast(text) {
      toastEl.innerHTML = ICON.check + '<span>' + esc(text) + '</span>';
      toastEl.classList.add('show');
      clearTimeout(toastTimer);
      toastTimer = setTimeout(() => toastEl.classList.remove('show'), 3200);
    }

    function applyTheme() {
      if (theme === 'dark') host.setAttribute('data-theme', 'dark');
      else host.removeAttribute('data-theme');
      const bg = theme === 'dark' ? '#0c110f' : '#f2f4f3';
      try {
        if (theme === 'dark') document.documentElement.setAttribute('data-theme', 'dark');
        else document.documentElement.removeAttribute('data-theme');
        document.documentElement.style.colorScheme = theme;
        document.documentElement.style.backgroundColor = bg;
        if (document.body) document.body.style.backgroundColor = bg;
      } catch (e) {}
      const btn = root.querySelector('#themeToggle');
      if (btn) {
        const hint = t(theme === 'dark' ? 'theme.switchToLight' : 'theme.switchToDark');
        btn.innerHTML = theme === 'dark' ? ICON.sun : ICON.moon;
        btn.setAttribute('aria-label', hint);
        btn.title = hint;
      }
    }

    function toggleTheme() {
      theme = theme === 'dark' ? 'light' : 'dark';
      themeExplicit = true;
      try { localStorage.setItem(THEME_KEY, theme); } catch (e) {}
      applyTheme();
    }

    async function copyText(text, kind) {
      let ok = false;
      try {
        if (navigator.clipboard && window.isSecureContext) {
          await navigator.clipboard.writeText(text);
          ok = true;
        }
      } catch (e) { ok = false; }
      if (!ok) {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        root.appendChild(ta);
        ta.select();
        try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
        ta.remove();
      }
      showToast(ok ? t(kind === 'dns' ? 'connect.copiedDns' : 'connect.copiedProxy') : t('connect.copyFailed'));
    }

    function ensureGraphChannel() {
      const w = current && current.warp ? current.warp : {};
      if (graphChannel === 'reserve' && !w.reserve) graphChannel = 'primary';
    }
    function graphEndpoint() {
      if (!current || !current.warp) return '';
      const ch = graphChannel === 'reserve' ? current.warp.reserve : current.warp.primary;
      return ch && ch.endpoint ? ch.endpoint : '';
    }
    function historySignature(state) {
      const w = state && state.warp ? state.warp : {};
      const tr = state && state.transport ? state.transport : {};
      const p = w.primary || {};
      const r = w.reserve || {};
      return [p.endpoint || '', p.state || '', r.endpoint || '', r.state || '', tr.enabled ? '1' : '0', tr.state || ''].join('|');
    }

    function shellHtml() {
      const langHint = lang === 'ru' ? t('lang.switchToEn') : t('lang.switchToRu');
      return `
        <header class="topbar">
          <div class="brand">
            <span class="brand-mark" aria-hidden="true">${ICON.brand}</span>
            <span class="brand-copy"><strong>${esc(t('brand.warp'))}</strong><em>${esc(t('brand.transport'))}</em></span>
          </div>
          <nav class="nav" role="tablist" aria-label="${esc(t('nav.aria'))}">
            <button type="button" role="tab" id="tab-warp" data-tab="warp" aria-controls="view-warp" aria-selected="${activeTab === 'warp' ? 'true' : 'false'}">${esc(t('nav.warp'))}</button>
            <button type="button" role="tab" id="tab-vless" data-tab="vless" aria-controls="view-vless" aria-selected="${activeTab === 'vless' ? 'true' : 'false'}">${esc(t('nav.vless'))}</button>
          </nav>
          <div class="top-actions">
            <label class="pill-control autostart" for="autostartToggle" title="${esc(t('header.autostart'))}">
              <span class="autostart-label">${esc(t('header.autostart'))}</span>
              <input type="checkbox" id="autostartToggle" role="switch" aria-label="${esc(t('header.autostart'))}">
              <span class="switch" aria-hidden="true"></span>
            </label>
            <button class="lang-btn theme-btn" id="themeToggle" type="button">${theme === 'dark' ? ICON.sun : ICON.moon}</button>
            <button class="lang-btn" id="langToggle" type="button" aria-label="${esc(langHint)}" title="${esc(langHint)}">${esc(t('lang.code'))}</button>
            <button class="power running" id="powerButton" type="button">
              <span class="dot" aria-hidden="true"></span>
              <span class="label-default"></span>
              <span class="label-hover"></span>
            </button>
          </div>
        </header>
        <main>
          <section class="view" id="view-warp" role="tabpanel" aria-labelledby="tab-warp"${activeTab === 'warp' ? '' : ' hidden'}>
            <div class="hero">
              <div class="hero-copy">
                <div class="eyebrow">${esc(t('warp.eyebrow'))}</div>
                <h1>${esc(t('warp.title'))}</h1>
                <p id="warpSubtitle"></p>
              </div>
            </div>
            <div id="warpStats"></div>
            <div id="warpGraph"></div>
            <div class="bento" id="warpGrid"></div>
          </section>
          <section class="view" id="view-vless" role="tabpanel" aria-labelledby="tab-vless"${activeTab === 'vless' ? '' : ' hidden'}>
            <div class="hero">
              <div class="hero-copy">
                <div class="eyebrow">${esc(t('vless.eyebrow'))}</div>
                <h1>${esc(t('vless.title'))}</h1>
                <p>${esc(t('vless.subtitle'))}</p>
              </div>
            </div>
            <div id="vlessStats"></div>
            <div class="tunnels">
              <section class="card add-card">
                <div class="card-head">
                  <span class="card-icon" aria-hidden="true">${ICON.plus}</span>
                  <div>
                    <h2 class="card-title">${esc(t('vless.add.title'))}</h2>
                    <p class="card-sub">${esc(t('vless.add.subtitle'))}</p>
                  </div>
                </div>
                <form class="add-form" id="addForm" novalidate>
                  <label class="sr-only" for="linkInput">${esc(t('vless.add.label'))}</label>
                  <div class="link-field">
                    <input class="link-input" id="linkInput" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="${esc(t('vless.add.placeholder'))}" value="${esc(linkDraft)}">
                  </div>
                  <button class="btn btn-dark" type="submit">${ICON.plus}<span>${esc(t('vless.add.submit'))}</span></button>
                </form>
                <p class="form-error" id="formError" role="alert" hidden></p>
              </section>
              <section class="card list-card">
                <div class="list-head">
                  <div class="list-title-wrap">
                    <h2 class="list-title">${esc(t('vless.list.title'))}</h2>
                    <span class="count-pill" id="vlessCount"></span>
                  </div>
                </div>
                <ol class="tunnel-list" id="vlessList"></ol>
              </section>
            </div>
          </section>
        </main>
        <footer class="footer">
          <span id="footerVersion">${esc(t('footer.version', { version: (current && current.version) || t('common.dash') }))}</span>
          <span class="mock-tag">${esc(t('footer.panel'))}</span>
        </footer>`;
    }

    function renderShell() {
      lastStatsHtml = '';
      lastGridHtml = '';
      lastGraphHtml = '';
      lastVlessStatsHtml = '';
      lastVlessListHtml = '';
      lastVlessCount = '';
      page.innerHTML = shellHtml();
      applyTheme();
    }

    function applyTab() {
      const warpView = $('#view-warp');
      const vlessView = $('#view-vless');
      if (warpView) warpView.hidden = activeTab !== 'warp';
      if (vlessView) vlessView.hidden = activeTab !== 'vless';
      root.querySelectorAll('[data-tab]').forEach(tab => {
        tab.setAttribute('aria-selected', tab.dataset.tab === activeTab ? 'true' : 'false');
      });
    }

    function updateTopbar() {
      const powerButton = $('#powerButton');
      if (!powerButton) return;
      const tr = current && current.transport ? current.transport : {};
      let mode = 'running';
      let labelKey = 'power.running';
      let hoverKey = 'power.stopHover';
      let hintKey = 'power.hint.running';
      if (offline) {
        mode = 'offline';
        labelKey = 'power.offline';
        hoverKey = '';
        hintKey = '';
      } else if (powerPending === 'stop') {
        mode = 'stopping';
        labelKey = 'power.stopping';
        hoverKey = '';
        hintKey = '';
      } else if (powerPending === 'start') {
        mode = 'starting';
        labelKey = 'power.starting';
        hoverKey = '';
        hintKey = '';
      } else if (tr.enabled === false || tr.state === 'stopped') {
        mode = 'stopped';
        labelKey = 'power.stopped';
        hoverKey = 'power.startHover';
        hintKey = 'power.hint.stopped';
      } else if (tr.state === 'starting') {
        mode = 'starting';
        labelKey = 'power.starting';
        hoverKey = '';
        hintKey = '';
      }
      powerButton.className = 'power ' + mode;
      powerButton.disabled = mode === 'offline' || mode === 'starting' || mode === 'stopping';
      const label = t(labelKey);
      powerButton.title = hintKey ? t(hintKey) : '';
      powerButton.setAttribute('aria-label', hintKey ? label + '. ' + t(hintKey) : label);
      const def = powerButton.querySelector('.label-default');
      const hov = powerButton.querySelector('.label-hover');
      if (def) def.textContent = label;
      if (hov) hov.textContent = hoverKey ? t(hoverKey) : '';
      const autostart = $('#autostartToggle');
      if (autostart) {
        autostart.checked = !!(current && current.transport && current.transport.autostart);
        autostart.disabled = offline || autostartPending;
      }
      const langBtn = $('#langToggle');
      if (langBtn) {
        const langHint = lang === 'ru' ? t('lang.switchToEn') : t('lang.switchToRu');
        langBtn.textContent = t('lang.code');
        langBtn.setAttribute('aria-label', langHint);
        langBtn.title = langHint;
      }
      applyTab();
    }

    function warpSubtitle() {
      if (!running()) return t('warp.subtitle.stopped');
      const w = current && current.warp ? current.warp : {};
      if (w.searching) return t('warp.subtitle.runningSearching');
      if (w.reserve) return t('warp.subtitle.runningReady');
      return t('warp.subtitle.runningNoReserve');
    }

    function statsHtml() {
      const w = current && current.warp ? current.warp : {};
      const p = w.primary;
      const r = w.reserve;
      const isRunning = running();
      const tr = current && current.transport ? current.transport : {};
      const pStatus = p ? (isRunning ? t('channel.status.working') : t('channel.status.stopped')) : t('common.dash');
      const pSub = p
        ? (isRunning && p.latency_ms != null ? t('stat.nowLatency', { value: fmtInt(p.latency_ms) }) : (isRunning ? t('common.dash') : t('stat.stoppedSub')))
        : t('common.dash');
      let rStatus = t('common.dash');
      let rSub = t('stat.noReserve');
      if (r) {
        rStatus = isRunning ? t('channel.status.ready') : t('channel.status.stopped');
        rSub = isRunning && r.latency_ms != null ? t('stat.nowLatency', { value: fmtInt(r.latency_ms) }) : (isRunning ? t('common.dash') : t('stat.stoppedSub'));
      } else if (w.searching) {
        rSub = t('stat.searching');
      }
      const primaryUptime = p && isRunning && p.uptime_seconds != null ? fmtDuration(p.uptime_seconds * 1000) : t('common.dash');
      return `
        <div class="stats">
          <div class="stat">
            <div class="stat-label">${esc(t('stat.transport'))}</div>
            <div class="stat-value">${esc(isRunning ? t('stat.transportRunning') : t('stat.transportStopped'))}</div>
            <div class="stat-sub">${esc(tr.autostart ? t('stat.autostartOn') : t('stat.autostartOff'))}</div>
          </div>
          <div class="stat">
            <div class="stat-label">${esc(t('stat.primary'))}</div>
            <div class="stat-value">${esc(pStatus)}</div>
            <div class="stat-sub">${esc(pSub)}</div>
          </div>
          <div class="stat">
            <div class="stat-label">${esc(t('stat.reserve'))}</div>
            <div class="stat-value">${esc(rStatus)}</div>
            <div class="stat-sub">${esc(rSub)}</div>
          </div>
          <div class="stat">
            <div class="stat-label">${esc(t('graph.uptime'))}</div>
            <div class="stat-value time">${esc(primaryUptime)}</div>
            <div class="stat-sub">${esc(isRunning ? t('stat.primarySub') : t('stat.stoppedSub'))}</div>
          </div>
        </div>`;
    }

    function statusBadge(kind, ch) {
      const isPrimary = kind === 'primary';
      let labelKey = 'channel.status.checking';
      let cls = 'badge-soft';
      if (ch.state === 'working' || ch.state === 'ready') {
        labelKey = isPrimary ? 'channel.status.working' : 'channel.status.ready';
        cls = isPrimary ? 'badge-mint' : 'badge-ready';
      } else if (ch.state === 'stopped') {
        labelKey = 'channel.status.stopped';
        cls = 'badge-soft';
      } else if (ch.state === 'down') {
        labelKey = 'channel.status.down';
        cls = 'badge-danger';
      }
      return '<span class="badge ' + cls + '"><span class="dot"></span>' + esc(t(labelKey)) + '</span>';
    }

    function channelCard(kind, ch) {
      const isPrimary = kind === 'primary';
      const isRunning = running();
      const searching = !!(current && current.warp && current.warp.searching);
      const disabled = isRunning && !searching ? '' : ' disabled';
      const canSwitch = isPrimary && isRunning && !searching && current.warp.reserve && current.warp.reserve.state === 'ready';
      const canDeletePrimary = isPrimary && isRunning && !searching && !!current.warp.reserve;
      const roleLabel = t(isPrimary ? 'channel.primary' : 'channel.reserve');
      const checked = checkedLabel(ch.checked);
      const uptime = isRunning && ch.uptime_seconds != null ? fmtDuration(ch.uptime_seconds * 1000) : t('common.dash');
      const actions = isPrimary
        ? `<button class="btn btn-light" type="button" data-action="switch"${canSwitch ? '' : ' disabled'}>${ICON.arrowRight}<span>${esc(t('channel.actions.switch'))}</span></button>
           <button class="btn btn-ghost-danger" type="button" data-action="delete-primary"${canDeletePrimary ? '' : ' disabled'}>${ICON.trash}<span>${esc(t('channel.actions.deletePrimary'))}</span></button>`
        : `<button class="btn btn-light" type="button" data-action="replace-reserve"${disabled}>${ICON.refresh}<span>${esc(t('channel.actions.replaceReserve'))}</span></button>
           <button class="btn btn-ghost-danger" type="button" data-action="delete-reserve"${disabled}>${ICON.trash}<span>${esc(t('channel.actions.deleteReserve'))}</span></button>`;
      const glyph = isPrimary ? ICON.chart : ICON.shield;
      const primary = isPrimary ? ' channel-primary' : ' channel-reserve';
      return `
        <article class="card channel${primary}">
          <div class="card-top">
            <div class="badges">
              <span class="badge ${isPrimary ? 'badge-dark' : 'badge-soft'}">${esc(roleLabel)}</span>
              ${statusBadge(kind, ch)}
            </div>
            <span class="card-glyph" aria-hidden="true">${glyph}</span>
          </div>
          <div class="endpoint-block">
            <div class="endpoint-label">${esc(t('label.endpoint'))}</div>
            <div class="endpoint">${esc(ch.endpoint)}</div>
          </div>
          <div class="uptime-block">
            <div class="metric-label">${esc(t('graph.uptime'))}</div>
            <div class="uptime-value">${esc(uptime)}</div>
          </div>
          <div class="card-foot">
            <span class="checked">${ICON.clock}<span>${esc(checked)}</span></span>
            <div class="card-actions">${actions}</div>
          </div>
        </article>`;
    }

    function searchingCard(search) {
      const s = search || {};
      const done = Number(s.done || 0);
      const total = Number(s.total || 0);
      const percent = total > 0 ? Math.max(0, Math.min(100, Math.round(done / total * 100))) : 0;
      const meta = total > 0 ? t('channel.search.progress', { done, total }) : t('channel.search.progressNoTotal');
      const note = s.note || t('channel.search.note');
      if (s.error) {
        return `
          <article class="card channel channel-empty">
            <span class="badge badge-soft">${esc(t('channel.search.badge'))}</span>
            <h3 class="card-title">${esc(t('channel.search.error.title'))}</h3>
            <p class="card-sub">${esc(s.error)}</p>
            <button class="btn btn-soft" type="button" data-action="replace-reserve">${ICON.refresh}<span>${esc(t('channel.search.error.action'))}</span></button>
          </article>`;
      }
      return `
        <article class="card channel channel-searching" aria-live="polite">
          <span class="search-icon" aria-hidden="true">${ICON.search}</span>
          <div class="badges"><span class="badge badge-soft">${esc(t('channel.search.badge'))}</span></div>
          <h3 class="search-title">${esc(t('channel.search.title'))}</h3>
          <p class="search-note">${esc(note)}</p>
          <div class="progress-track" aria-hidden="true"><div class="progress-bar" style="--progress:${percent}%"></div></div>
          <p class="search-meta">${esc(meta)}</p>
        </article>`;
    }

    function emptyChannelCard(primaryEmpty) {
      if (primaryEmpty) {
        return `
          <article class="card channel channel-empty primary-empty">
            <span class="badge badge-soft">${esc(t('channel.primary'))}</span>
            <h3 class="card-title">${esc(t('channel.empty.title'))}</h3>
            <p class="card-sub">${esc(t('channel.empty.text'))}</p>
          </article>`;
      }
      return `
        <article class="card channel channel-empty">
          <span class="badge badge-soft">${esc(t('channel.search.badge'))}</span>
          <h3 class="card-title">${esc(t('channel.reserveEmpty.title'))}</h3>
          <p class="card-sub">${esc(t('channel.reserveEmpty.text'))}</p>
          <button class="btn btn-soft" type="button" data-action="replace-reserve">${ICON.refresh}<span>${esc(t('channel.reserveEmpty.action'))}</span></button>
        </article>`;
    }

    function connectCard() {
      const c = current && current.connection ? current.connection : {};
      const proxy = c.proxy_url || c.proxy_address || '';
      const dns = c.dns_address || '';
      const tile = (kind, labelKey, value, ariaKey) => `
        <div class="param-tile">
          <div class="param-head">
            <span class="param-label">${esc(t(labelKey))}</span>
            <button class="copy-btn" type="button" data-copy="${esc(value)}" data-copy-kind="${kind}" aria-label="${esc(t(ariaKey))}">${ICON.copy}<span>${esc(t('connect.copy'))}</span></button>
          </div>
          <div class="param-value">${esc(value)}</div>
        </div>`;
      return `
        <section class="card connect">
          <div class="card-head">
            <span class="card-icon" aria-hidden="true">${ICON.link}</span>
            <div>
              <h2 class="card-title">${esc(t('connect.title'))}</h2>
              <p class="card-sub">${esc(t('connect.subtitle'))}</p>
            </div>
          </div>
          <div class="param-tiles">
            ${tile('proxy', 'connect.proxyLabel', proxy, 'connect.ariaCopyProxy')}
            ${tile('dns', 'connect.dnsLabel', dns, 'connect.ariaCopyDns')}
          </div>
          <p class="proxy-note">${ICON.info}<span>${esc(t('connect.note'))}</span></p>
        </section>`;
    }

    function vlessStatus(item, isRunning) {
      const tr = current && current.transport ? current.transport : {};
      const transportDown = tr.state === 'down';
      if (!isRunning) return { key: 'tunnel.status.stopped', cls: 'waiting' };
      if (item.active) return { key: 'tunnel.status.active', cls: 'active' };
      if (item.primary && transportDown) return { key: 'tunnel.status.unavailable', cls: 'down' };
      return { key: 'tunnel.status.waiting', cls: 'waiting' };
    }

    function previewCard() {
      const items = Array.isArray(current && current.vless) ? current.vless : [];
      const isRunning = running();
      const rows = items.length
        ? items.map(item => {
            const st = vlessStatus(item, isRunning);
            return `
              <div class="preview-row${item.primary ? ' is-primary' : ''}">
                <span class="preview-dot" aria-hidden="true">${item.primary ? ICON.route : ICON.link}</span>
                <div class="preview-info">
                  <div class="preview-host">${esc(item.host)}${item.port ? ':' + esc(item.port) : ''}</div>
                  <div class="preview-meta">${esc(t('tunnel.meta', { flow: item.flow || 'xtls-rprx-vision' }))}</div>
                </div>
                <span class="preview-status ${st.cls === 'active' ? 'active' : 'waiting'}"><span class="dot"></span>${esc(t(st.key))}</span>
              </div>`;
          }).join('')
        : '<div class="preview-empty">' + esc(t('vlessPreview.empty')) + '</div>';
      return `
        <section class="card preview">
          <div class="preview-head">
            <div class="card-head">
              <span class="card-icon neutral" aria-hidden="true">${ICON.server}</span>
              <div>
                <h2 class="card-title">${esc(t('vlessPreview.title'))}<span class="count-pill" aria-label="${esc(t('vless.countAria', { count: items.length }))}">${items.length}</span></h2>
                <p class="card-sub">${esc(t('vlessPreview.subtitle'))}</p>
              </div>
            </div>
            <button class="preview-link" type="button" data-open-tab="vless" aria-label="${esc(t('vlessPreview.ariaOpen'))}"><span>${esc(t('vlessPreview.open'))}</span>${ICON.arrowRight}</button>
          </div>
          <div class="preview-list">${rows}</div>
        </section>`;
    }

    function graphCardHtml() {
      ensureGraphChannel();
      const w = current && current.warp ? current.warp : {};
      const reserveExists = !!w.reserve;
      const rangeButtons = RANGE_KEYS.map(k => `<button type="button" data-range="${k}" class="${k === graphRange ? 'active' : ''}" aria-pressed="${k === graphRange ? 'true' : 'false'}">${esc(t('range.' + k))}</button>`).join('');
      const channelButtons = `
        <button type="button" data-graph-channel="primary" class="${graphChannel === 'primary' ? 'active' : ''}" aria-pressed="${graphChannel === 'primary' ? 'true' : 'false'}">${esc(t('channel.primary'))}</button>
        <button type="button" data-graph-channel="reserve" class="${graphChannel === 'reserve' ? 'active' : ''}" aria-pressed="${graphChannel === 'reserve' ? 'true' : 'false'}"${reserveExists ? '' : ' disabled'}>${esc(t('channel.reserve'))}</button>`;
      const head = `
        <div class="graph-head">
          <div class="card-head">
            <span class="card-icon" aria-hidden="true">${ICON.chart}</span>
            <div>
              <h2 class="card-title">${esc(t('graph.title'))}</h2>
              <p class="card-sub">${esc(t('graph.subtitle'))}</p>
            </div>
          </div>
          <div class="head-controls">
            <div class="channel-switch" role="group" aria-label="${esc(t('graph.channelAria'))}">${channelButtons}</div>
            <div class="range-tabs" role="group" aria-label="${esc(t('graph.periodAria'))}">${rangeButtons}</div>
          </div>
        </div>`;
      const ep = graphEndpoint();
      const hasData = !!(historyData && historyData.endpoint === ep && historyData.range === graphRange && Array.isArray(historyData.blocks));
      let body = '';
      if (historyError) {
        body = `<div class="chart-empty"><span>${esc(t('graph.loadError'))}</span><button class="btn btn-soft btn-small" type="button" data-retry-history>${ICON.refresh}<span>${esc(t('graph.retry'))}</span></button></div>`;
      } else if (historyLoading && !hasData) {
        body = `<div class="chart-empty">${esc(t('graph.loading'))}</div>`;
      } else if (!ep) {
        body = `<div class="chart-empty">${esc(t('graph.noChannel'))}</div>`;
      } else if (!hasData) {
        body = `<div class="chart-empty">${esc(t('graph.loading'))}</div>`;
      } else if (!historyData.blocks.length) {
        body = `<div class="chart-empty">${esc(t('graph.noData'))}</div>`;
      } else {
        const blocks = historyData.blocks;
        const summary = historyData.summary || {};
        const isRunning = running();
        const avail = summary.availability != null ? fmtPercent(summary.availability) : t('common.dash');
        const uptime = isRunning && summary.uptime_seconds != null ? fmtDuration(summary.uptime_seconds * 1000) : t('common.dash');
        const avgLat = summary.latency_ms != null ? fmtInt(summary.latency_ms) : null;
        const maxLat = summary.latency_max_ms != null ? fmtInt(summary.latency_max_ms) : null;
        const maxAvg = blocks.reduce((m, b) => Math.max(m, b.latency_ms || 0), 0);
        const scale = niceScale(maxAvg);
        const bars = blocks.map((b, i) => {
          let h = 8;
          if (b.latency_ms != null && b.status !== 'nodata') h = Math.max(8, Math.min(60, Math.round((b.latency_ms / scale) * 60)));
          return `<span class="bar ${esc(b.status)}" data-block data-idx="${i}" style="height:${h}px"></span>`;
        }).join('');
        const stepText = fmtDuration((historyData.step_seconds || 0) * 1000);
        const blockText = fmtDuration((historyData.block_seconds || 0) * 1000);
        body = `
          <div class="summary">
            <div class="big-metric">
              <div class="metric-label">${esc(t('range.avail.' + graphRange))}</div>
              <div class="big-value"><span>${esc(avail)}</span>${summary.availability != null ? '<span class="unit">%</span>' : ''}</div>
            </div>
            <div class="big-metric">
              <div class="metric-label">${esc(t('graph.uptime'))}</div>
              <div class="big-value time">${esc(uptime)}</div>
            </div>
            <div class="facts">
              <div class="fact"><span class="metric-label">${esc(t('graph.avgLatency'))}</span><strong>${avgLat != null ? esc(avgLat) + '<small>' + esc(t('unit.ms')) + '</small>' : esc(t('common.dash'))}</strong></div>
              <div class="fact"><span class="metric-label">${esc(t('graph.maxLatency'))}</span><strong>${maxLat != null ? esc(maxLat) + '<small>' + esc(t('unit.ms')) + '</small>' : esc(t('common.dash'))}</strong></div>
            </div>
          </div>
          <div class="chart-zone" data-zone="graph" data-blocks="${blocks.length}">
            <div class="bars-wrap">
              <div class="bars-yaxis" aria-hidden="true"><span>${esc(fmtInt(scale))}</span><span>${esc(fmtInt(Math.round(scale / 2)))}</span><span>0</span></div>
              <div class="bars-track" data-row="bars" style="grid-template-columns:repeat(${blocks.length}, minmax(0, 1fr))">${bars}</div>
            </div>
            <div class="tip" hidden></div>
          </div>
          <div class="legend">
            <span class="legend-item">${esc(t('graph.legendHeight'))}</span>
            <span class="legend-item"><span class="swatch ok"></span>${esc(t('graph.legendAvailable'))}</span>
            <span class="legend-item"><span class="swatch partial"></span>${esc(t('graph.legendPartial'))}</span>
            <span class="legend-item"><span class="swatch down"></span>${esc(t('graph.legendDown'))}</span>
            <span class="legend-item"><span class="swatch nodata"></span>${esc(t('graph.legendNoData'))}</span>
            <span class="legend-note">${esc(t('graph.footnote', { step: stepText, block: blockText }))}</span>
          </div>`;
      }
      return `<section class="card graph-card">${head}${body}</section>`;
    }

    function graphTooltipHtml(block, rangeKey) {
      let html = `<div class="tip-title">${esc(fmtBlockTitle(block.start, block.end, rangeKey))}</div>`;
      const avail = block.availability != null ? fmtPercent(block.availability) + '%' : t('common.dash');
      html += `<div class="tip-row"><span class="tip-name"><span class="tip-dot ${esc(block.status)}"></span>${esc(t('status.' + block.status))}</span><strong>${esc(avail)}</strong></div>`;
      if (block.latency_ms != null) {
        html += `<div class="tip-row"><span>${esc(t('graph.tooltip.latency'))} · ${esc(t('graph.tooltip.avg'))}</span><strong>${esc(fmtInt(block.latency_ms))} ${esc(t('unit.ms'))}</strong></div>`;
        if (block.latency_max_ms != null) html += `<div class="tip-row"><span>${esc(t('graph.tooltip.latency'))} · ${esc(t('graph.tooltip.max'))}</span><strong>${esc(fmtInt(block.latency_max_ms))} ${esc(t('unit.ms'))}</strong></div>`;
      }
      if (block.probes > 0) html += `<div class="tip-row"><span>${esc(t('graph.tooltip.probes'))}</span><strong>${esc(fmtInt(block.probes))}</strong></div>`;
      return html;
    }

    function bindGraph() {
      const zone = $('#warpGraph .chart-zone');
      const data = historyData;
      if (!zone || !data || !Array.isArray(data.blocks)) return;
      const blocks = data.blocks;
      const n = blocks.length;
      if (!n) return;
      const track = zone.querySelector('.bars-track');
      const tip = zone.querySelector('.tip');
      if (!track || !tip) return;
      function hide() {
        tip.hidden = true;
        zone.querySelectorAll('.bar.is-active').forEach(el => el.classList.remove('is-active'));
      }
      zone.addEventListener('mousemove', ev => {
        const rect = track.getBoundingClientRect();
        const x = ev.clientX - rect.left;
        if (x < 0 || x > rect.width) { hide(); return; }
        const idx = Math.min(n - 1, Math.max(0, Math.floor((x / rect.width) * n)));
        zone.querySelectorAll('.bar.is-active').forEach(el => el.classList.remove('is-active'));
        const bar = zone.querySelector(`.bar[data-idx="${idx}"]`);
        if (bar) bar.classList.add('is-active');
        tip.innerHTML = graphTooltipHtml(blocks[idx], data.range);
        tip.hidden = false;
        const zoneRect = zone.getBoundingClientRect();
        const tipW = tip.offsetWidth || 210;
        const tipH = tip.offsetHeight || 96;
        const gap = 14;
        const edge = 4;
        const px = ev.clientX - zoneRect.left;
        const py = ev.clientY - zoneRect.top;
        let left;
        let top = 8;
        if (px + gap + tipW <= zoneRect.width - edge) {
          left = px + gap;
        } else if (px - gap - tipW >= edge) {
          left = px - gap - tipW;
        } else {
          left = Math.max(edge, Math.min(zoneRect.width - tipW - edge, px - tipW / 2));
          const belowTop = py + gap;
          const aboveTop = py - gap - tipH;
          const fitsBelow = zoneRect.top + belowTop + tipH <= window.innerHeight - edge;
          const fitsAbove = zoneRect.top + aboveTop >= edge;
          top = fitsBelow || !fitsAbove ? belowTop : aboveTop;
        }
        tip.style.left = left + 'px';
        tip.style.top = top + 'px';
      });
      zone.addEventListener('mouseleave', hide);
    }

    function renderGraph() {
      if (!current) return;
      const html = graphCardHtml();
      if (html === lastGraphHtml) return;
      const slot = $('#warpGraph');
      if (!slot) return;
      slot.innerHTML = html;
      lastGraphHtml = html;
      bindGraph();
    }

    function renderWarp() {
      if (!current) return;
      const subtitle = $('#warpSubtitle');
      if (subtitle) subtitle.textContent = warpSubtitle();
      const stats = statsHtml();
      if (stats !== lastStatsHtml) {
        const slot = $('#warpStats');
        if (slot) { slot.innerHTML = stats; lastStatsHtml = stats; }
      }
      renderGraph();
      const w = current.warp || {};
      let channels = '';
      if (w.primary) channels += channelCard('primary', w.primary);
      else if (!w.searching) channels += emptyChannelCard(true);
      if (w.reserve) channels += channelCard('reserve', w.reserve);
      else if (w.searching) channels += searchingCard(w.search);
      else if (w.primary) channels += emptyChannelCard(false);
      const grid = channels + connectCard() + previewCard();
      if (grid !== lastGridHtml) {
        const slot = $('#warpGrid');
        if (slot) { slot.innerHTML = grid; lastGridHtml = grid; }
      }
    }

    function tunnelRow(item, i, total, isRunning) {
      const st = vlessStatus(item, isRunning);
      return `
        <li class="tunnel-row${item.primary ? ' is-primary' : ''}">
          <span class="order-badge" aria-label="${esc(t('tunnel.orderAria', { n: i + 1 }))}">${i + 1}</span>
          <div class="tunnel-server">
            <div class="tunnel-host">${esc(item.host)}${item.port ? ':' + esc(item.port) : ''}</div>
            <div class="tunnel-meta">${esc(t('tunnel.meta', { flow: item.flow || 'xtls-rprx-vision' }))}</div>
          </div>
          <div class="tunnel-badges">
            <span class="badge ${item.primary ? 'badge-dark' : 'badge-soft'}">${esc(t(item.primary ? 'tunnel.role.primary' : 'tunnel.role.reserve'))}</span>
          </div>
          <span class="tunnel-status ${st.cls}"><span class="dot"></span>${esc(t(st.key))}</span>
          <div class="tunnel-actions">
            <button class="icon-btn" type="button" data-move="-1" data-id="${esc(item.id)}" aria-label="${esc(t('tunnel.moveUp'))}" title="${esc(t('tunnel.moveUp'))}"${i === 0 ? ' disabled' : ''}>${ICON.arrowUp}</button>
            <button class="icon-btn" type="button" data-move="1" data-id="${esc(item.id)}" aria-label="${esc(t('tunnel.moveDown'))}" title="${esc(t('tunnel.moveDown'))}"${i === total - 1 ? ' disabled' : ''}>${ICON.arrowDown}</button>
            <button class="btn btn-ghost-danger btn-small" type="button" data-delete-tunnel="${esc(item.id)}" aria-label="${esc(t('tunnel.delete'))}" title="${esc(t('tunnel.delete'))}">${ICON.trash}<span>${esc(t('tunnel.delete'))}</span></button>
          </div>
        </li>`;
    }

    function renderVless() {
      if (!current) return;
      const items = Array.isArray(current.vless) ? current.vless : [];
      const isRunning = running();
      const activeCount = isRunning ? items.filter(item => item.active).length : 0;
      const queuedCount = Math.max(0, items.length - activeCount);
      const stats = `
        <div class="stats">
          <div class="stat">
            <div class="stat-label">${esc(t('vless.stats.total'))}</div>
            <div class="stat-value">${items.length}</div>
            <div class="stat-sub">${esc(t('vlessPreview.subtitle'))}</div>
          </div>
          <div class="stat">
            <div class="stat-label">${esc(t('vless.stats.active'))}</div>
            <div class="stat-value">${activeCount}</div>
            <div class="stat-sub">${esc(t('tunnel.status.active'))}</div>
          </div>
          <div class="stat">
            <div class="stat-label">${esc(t('vless.stats.queued'))}</div>
            <div class="stat-value">${queuedCount}</div>
            <div class="stat-sub">${esc(t('tunnel.status.waiting'))}</div>
          </div>
        </div>`;
      if (stats !== lastVlessStatsHtml) {
        const slot = $('#vlessStats');
        if (slot) { slot.innerHTML = stats; lastVlessStatsHtml = stats; }
      }
      const countEl = $('#vlessCount');
      if (countEl) {
        const countHtml = String(items.length);
        if (countHtml !== lastVlessCount) {
          countEl.textContent = countHtml;
          lastVlessCount = countHtml;
        }
        countEl.setAttribute('aria-label', t('vless.countAria', { count: items.length }));
      }
      const listHtml = items.length
        ? items.map((item, i) => tunnelRow(item, i, items.length, isRunning)).join('')
        : `<li class="empty"><span class="empty-icon" aria-hidden="true">${ICON.inbox}</span><strong>${esc(t('vless.empty.title'))}</strong><p>${esc(t('vless.empty.text'))}</p></li>`;
      if (listHtml !== lastVlessListHtml) {
        const slot = $('#vlessList');
        if (slot) { slot.innerHTML = listHtml; lastVlessListHtml = listHtml; }
      }
    }

    function updateFormError() {
      const el = $('#formError');
      if (!el) return;
      const text = formErrorKey ? t(formErrorKey) : formErrorText;
      if (text) {
        el.innerHTML = ICON.alert + '<span>' + esc(text) + '</span>';
        el.hidden = false;
      } else {
        el.innerHTML = '';
        el.hidden = true;
      }
    }

    function renderAll() {
      document.documentElement.lang = lang;
      document.title = t('app.title');
      applyTheme();
      updateTopbar();
      if (current) {
        renderWarp();
        renderVless();
      }
      const footerVersion = $('#footerVersion');
      if (footerVersion) {
        footerVersion.textContent = t('footer.version', { version: (current && current.version) || t('common.dash') });
      }
      updateFormError();
    }

    async function loadHistory(force) {
      if (!current) return;
      ensureGraphChannel();
      const ep = graphEndpoint();
      if (!ep) {
        historyData = null;
        historyError = '';
        historyLoading = false;
        renderGraph();
        return;
      }
      const key = ep + '|' + graphRange;
      if (!force && historyCache.has(key)) {
        historyData = historyCache.get(key);
        historyError = '';
        historyLoading = false;
        renderGraph();
        return;
      }
      const seq = ++historyReqSeq;
      historyLoading = true;
      historyError = '';
      renderGraph();
      try {
        const data = await request('/availability?endpoint=' + encodeURIComponent(ep) + '&range=' + encodeURIComponent(graphRange));
        if (seq !== historyReqSeq) return;
        historyCache.set(key, data);
        historyData = data;
        historyError = '';
      } catch (e) {
        if (seq !== historyReqSeq) return;
        historyData = null;
        historyError = e.message || String(e);
      } finally {
        if (seq === historyReqSeq) {
          historyLoading = false;
          renderGraph();
        }
      }
    }

    async function reloadState() {
      try {
        const state = await request('/state');
        handleState(state);
      } catch (e) {
        showToast(e.message || String(e));
      }
    }

    function handleState(state) {
      offline = false;
      current = state;
      ensureGraphChannel();
      renderAll();
      const sig = historySignature(state);
      if (sig !== historySig) {
        historySig = sig;
        loadHistory(true);
      }
    }

    async function perform(path, options, okKey) {
      if (busy) return;
      busy = true;
      try {
        await request(path, options);
        if (okKey) showToast(t(okKey));
        await reloadState();
      } catch (e) {
        showToast(e.message || String(e));
      } finally {
        busy = false;
      }
    }

    function askConfirm(opts) {
      pendingConfirm = opts.onConfirm || null;
      dialogTitle.textContent = opts.title;
      dialogText.textContent = opts.text;
      dialogCancel.textContent = t('dialog.cancel');
      dialogConfirm.textContent = opts.confirmLabel;
      dialogConfirm.className = 'btn ' + (opts.danger ? 'btn-danger' : 'btn-dark');
      dialogIcon.className = 'dialog-icon' + (opts.danger ? ' danger' : '');
      dialogIcon.innerHTML = opts.danger ? ICON.trash : ICON.route;
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else if (window.confirm(opts.title + '\n\n' + opts.text)) { const fn = pendingConfirm; pendingConfirm = null; if (fn) fn(); }
    }

    function closeConfirm() {
      pendingConfirm = null;
      if (dialog.open) dialog.close();
    }

    function handleWarpAction(action) {
      if (!running()) return;
      if (action === 'switch') {
        askConfirm({
          title: t('dialog.switch.title'),
          text: t('dialog.switch.text'),
          confirmLabel: t('dialog.switch.confirm'),
          danger: false,
          onConfirm: () => perform('/warp/switch-reserve', { method: 'POST' }, 'dialog.switch.toast')
        });
        return;
      }
      if (action === 'delete-primary') {
        askConfirm({
          title: t('dialog.deletePrimary.title'),
          text: t('dialog.deletePrimary.text'),
          confirmLabel: t('dialog.deletePrimary.confirm'),
          danger: true,
          onConfirm: () => perform('/warp/primary', { method: 'DELETE' }, 'dialog.deletePrimary.toast')
        });
        return;
      }
      if (action === 'replace-reserve' || action === 'delete-reserve') {
        const replace = action === 'replace-reserve';
        askConfirm({
          title: t(replace ? 'dialog.replaceReserve.title' : 'dialog.deleteReserve.title'),
          text: t(replace ? 'dialog.replaceReserve.text' : 'dialog.deleteReserve.text'),
          confirmLabel: t(replace ? 'dialog.replaceReserve.confirm' : 'dialog.deleteReserve.confirm'),
          danger: !replace,
          onConfirm: () => perform(replace ? '/warp/replace-reserve' : '/warp/reserve', { method: replace ? 'POST' : 'DELETE' }, replace ? 'dialog.replaceReserve.toast' : 'dialog.deleteReserve.toast')
        });
      }
    }

    async function handlePower() {
      if (!current || offline || powerPending) return;
      const tr = current.transport || {};
      const isRunning = tr.enabled !== false && tr.state !== 'stopped';
      const action = isRunning ? 'stop' : 'start';
      powerPending = action;
      updateTopbar();
      try {
        await request('/transport/' + action, { method: 'POST' });
        powerPending = null;
        await reloadState();
      } catch (e) {
        powerPending = null;
        showToast(e.message || String(e));
        updateTopbar();
      }
    }

    async function handleAutostart(wanted) {
      if (!current || autostartPending) return;
      if (!current.transport) current.transport = {};
      const previous = !!current.transport.autostart;
      current.transport.autostart = wanted;
      autostartPending = true;
      updateTopbar();
      try {
        await request('/transport/autostart', { method: 'POST', body: { enabled: wanted } });
        showToast(wanted ? t('toast.autostartOn') : t('toast.autostartOff'));
        await reloadState();
      } catch (e) {
        current.transport.autostart = previous;
        showToast(e.message || String(e));
      } finally {
        autostartPending = false;
        renderAll();
      }
    }

    function handleMove(id, dir) {
      if (!id) return;
      perform('/vless/' + encodeURIComponent(id) + '/move', { method: 'POST', body: { dir: Number(dir) } }, 'tunnel.reorderToast');
    }

    function confirmDeleteTunnel(id) {
      const items = current && Array.isArray(current.vless) ? current.vless : [];
      const idx = items.findIndex(item => item.id === id);
      if (idx < 0) return;
      const item = items[idx];
      const next = items[idx + 1];
      const primary = !!item.primary;
      const title = t(primary ? 'dialog.deleteTunnel.titlePrimary' : 'dialog.deleteTunnel.titleReserve');
      let text;
      let confirmLabel;
      if (primary) {
        if (next) {
          text = t('dialog.deleteTunnel.textPrimaryNext', { host: next.host, port: next.port });
          confirmLabel = t('dialog.deleteTunnel.confirmPrimaryNext');
        } else {
          text = t('dialog.deleteTunnel.textPrimaryLast');
          confirmLabel = t('dialog.deleteTunnel.confirmDelete');
        }
      } else {
        text = t('dialog.deleteTunnel.textReserve');
        confirmLabel = t('dialog.deleteTunnel.confirmDelete');
      }
      askConfirm({
        title: title,
        text: text,
        confirmLabel: confirmLabel,
        danger: true,
        onConfirm: () => perform('/vless/' + encodeURIComponent(id), { method: 'DELETE' }, primary && next ? 'tunnel.deleteToast.primaryNext' : 'tunnel.deleteToast.deleted')
      });
    }

    async function handleAddSubmit(event) {
      event.preventDefault();
      const input = $('#linkInput');
      const raw = (input ? input.value : linkDraft).trim();
      linkDraft = raw;
      formErrorKey = '';
      formErrorText = '';
      if (!raw) {
        formErrorKey = 'vless.add.emptyError';
        updateFormError();
        if (input) input.focus();
        return;
      }
      if (busy) return;
      busy = true;
      try {
        await request('/vless', { method: 'POST', body: { url: raw } });
        linkDraft = '';
        if (input) input.value = '';
        formErrorKey = '';
        formErrorText = '';
        updateFormError();
        showToast(t('vless.add.success'));
        await reloadState();
      } catch (e) {
        formErrorText = e.message || String(e);
        updateFormError();
        if (input) input.focus();
      } finally {
        busy = false;
      }
    }

    function setTab(name, focus) {
      if (name !== 'warp' && name !== 'vless') return;
      activeTab = name;
      try { history.replaceState(null, '', '#' + name); } catch (e) {}
      try { localStorage.setItem('warp-transport.tab', name); } catch (e) {}
      applyTab();
      if (current) {
        if (name === 'warp') renderWarp();
        else renderVless();
      }
      if (focus) {
        const tab = root.querySelector('[data-tab="' + name + '"]');
        if (tab) tab.focus({ preventScroll: true });
      }
    }

    function toggleLang() {
      lang = lang === 'ru' ? 'en' : 'ru';
      closeConfirm();
      renderShell();
      renderAll();
      const btn = root.querySelector('#langToggle');
      if (btn) btn.focus({ preventScroll: true });
    }

    function connect() {
      if (eventSource) eventSource.close();
      eventSource = new EventSource(API + '/events');
      eventSource.addEventListener('state', event => {
        try {
          handleState(JSON.parse(event.data));
        } catch (e) {}
      });
      eventSource.onopen = () => {
        offline = false;
        if (current) renderAll();
        else updateTopbar();
      };
      eventSource.onerror = () => {
        offline = true;
        updateTopbar();
      };
    }

    async function start() {
      renderShell();
      updateTopbar();
      try {
        const state = await request('/state');
        current = state;
        offline = false;
        ensureGraphChannel();
        historySig = historySignature(state);
        renderAll();
        loadHistory(true);
      } catch (e) {
        offline = true;
        current = null;
        renderShell();
        updateTopbar();
      }
      connect();
    }

    root.addEventListener('click', event => {
      const rangeBtn = event.target.closest('[data-range]');
      if (rangeBtn) {
        const next = rangeBtn.dataset.range;
        if (next && next !== graphRange) {
          graphRange = next;
          historyData = historyCache.get((graphEndpoint() || '') + '|' + graphRange) || null;
          historyError = '';
          historyLoading = false;
          renderGraph();
          loadHistory(true);
          const btn = root.querySelector('#warpGraph [data-range="' + next + '"]');
          if (btn) btn.focus({ preventScroll: true });
        }
        return;
      }
      const graphCh = event.target.closest('[data-graph-channel]');
      if (graphCh && !graphCh.disabled) {
        const next = graphCh.dataset.graphChannel;
        if (next && next !== graphChannel) {
          graphChannel = next;
          historyData = historyCache.get((graphEndpoint() || '') + '|' + graphRange) || null;
          historyError = '';
          historyLoading = false;
          renderGraph();
          loadHistory(true);
          const btn = root.querySelector('#warpGraph [data-graph-channel="' + next + '"]');
          if (btn) btn.focus({ preventScroll: true });
        }
        return;
      }
      if (event.target.closest('[data-retry-history]')) { loadHistory(true); return; }
      const tab = event.target.closest('[data-tab]');
      if (tab) { setTab(tab.dataset.tab, true); return; }
      const openTab = event.target.closest('[data-open-tab]');
      if (openTab) { setTab(openTab.dataset.openTab, true); return; }
      const copy = event.target.closest('[data-copy]');
      if (copy) { copyText(copy.dataset.copy || '', copy.dataset.copyKind || 'proxy'); return; }
      if (event.target.closest('#powerButton')) { handlePower(); return; }
      if (event.target.closest('#langToggle')) { toggleLang(); return; }
      if (event.target.closest('#themeToggle')) { toggleTheme(); return; }
      const action = event.target.closest('[data-action]');
      if (action && !action.disabled) { handleWarpAction(action.dataset.action); return; }
      const move = event.target.closest('[data-move]');
      if (move && !move.disabled) { handleMove(move.dataset.id, move.dataset.move); return; }
      const del = event.target.closest('[data-delete-tunnel]');
      if (del) confirmDeleteTunnel(del.dataset.deleteTunnel);
    });

    root.addEventListener('change', event => {
      if (event.target && event.target.id === 'autostartToggle') {
        handleAutostart(!!event.target.checked);
      }
    });

    root.addEventListener('input', event => {
      if (event.target && event.target.id === 'linkInput') {
        linkDraft = event.target.value;
        if (formErrorKey || formErrorText) {
          formErrorKey = '';
          formErrorText = '';
          updateFormError();
        }
      }
    });

    root.addEventListener('submit', event => {
      if (event.target && event.target.id === 'addForm') handleAddSubmit(event);
    });

    root.addEventListener('keydown', event => {
      const tab = event.target.closest('[data-tab]');
      if (!tab) return;
      if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight' && event.key !== 'Home' && event.key !== 'End') return;
      event.preventDefault();
      const tabs = Array.from(root.querySelectorAll('[data-tab]'));
      let idx = tabs.indexOf(tab);
      if (event.key === 'ArrowRight') idx = (idx + 1) % tabs.length;
      if (event.key === 'ArrowLeft') idx = (idx - 1 + tabs.length) % tabs.length;
      if (event.key === 'Home') idx = 0;
      if (event.key === 'End') idx = tabs.length - 1;
      setTab(tabs[idx].dataset.tab, true);
    });

    dialogCancel.addEventListener('click', closeConfirm);
    dialogConfirm.addEventListener('click', () => {
      const fn = pendingConfirm;
      pendingConfirm = null;
      if (dialog.open) dialog.close();
      if (fn) fn();
    });
    dialog.addEventListener('click', event => {
      if (event.target === dialog) closeConfirm();
    });

    host.goTab = name => setTab(name, false);
    host.reload = reloadState;
    host.setTheme = value => {
      theme = value === 'dark' ? 'dark' : 'light';
      themeExplicit = true;
      try { localStorage.setItem(THEME_KEY, theme); } catch (e) {}
      applyTheme();
    };
    if (window.matchMedia) {
      try {
        const mq = window.matchMedia('(prefers-color-scheme: dark)');
        const onSystemTheme = event => {
          if (themeExplicit) return;
          theme = event.matches ? 'dark' : 'light';
          applyTheme();
        };
        if (mq.addEventListener) mq.addEventListener('change', onSystemTheme);
        else if (mq.addListener) mq.addListener(onSystemTheme);
      } catch (e) {}
    }
    applyTheme();
    start();
  }

  class WarpTransportPanel extends HTMLElement {
    connectedCallback() {
      if (this.shadowRoot) return;
      const root = this.attachShadow({ mode: 'open' });
      const style = document.createElement('style');
      style.textContent = CSS;
      root.appendChild(style);
      const frag = document.createElement('div');
      frag.innerHTML = HTML;
      while (frag.firstChild) root.appendChild(frag.firstChild);
      boot(root, this);
    }
  }
  if (!customElements.get('warp-transport-panel')) {
    customElements.define('warp-transport-panel', WarpTransportPanel);
  }
})();
const warpOpsBar = document.getElementById('warpOpsBar');
if (warpOpsBar) {
  const statusEl = document.getElementById('warpOpsStatus');
  const renderRefreshInfo = async (prefix) => {
    try {
      const state = await (await fetch('/api/v1/state')).json();
      const p = state.provisioning || {};
      const bits = [prefix];
      if (p.refresh_path) bits.push('путь: ' + p.refresh_path);
      if (p.refresh_at) bits.push('следующее: ' + p.refresh_at);
      if (p.expires_at) bits.push('до: ' + p.expires_at);
      if (p.refresh_error) bits.push('ошибка: ' + p.refresh_error);
      statusEl.textContent = bits.filter(Boolean).join(' · ');
    } catch (_) {
      statusEl.textContent = prefix;
    }
  };
  document.getElementById('warpRefreshBtn').addEventListener('click', async () => {
    try {
      const r = await fetch('/api/v1/warp/refresh', {method: 'POST'});
      await renderRefreshInfo(r.ok ? 'Обновление WARP запущено' : 'Не удалось запустить обновление');
    } catch (_) { statusEl.textContent = 'Не удалось запустить обновление'; }
  });
  document.getElementById('warpRestoreBtn').addEventListener('click', async () => {
    try {
      const r = await fetch('/api/v1/warp/restore', {method: 'POST'});
      await renderRefreshInfo(r.ok ? 'Предыдущие WARP-профили применены' : 'Нет предыдущих WARP-профилей');
    } catch (_) { statusEl.textContent = 'Нет предыдущих WARP-профилей'; }
  });
  renderRefreshInfo('WARP');
}
