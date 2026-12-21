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
    undo: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 7 4 12l5 5"/><path d="M4 12h10a6 6 0 0 1 6 6"/></svg>',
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
      'nav.settings': 'Настройки',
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
      'tunnel.status.unavailable': 'Не отвечает',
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
      'footer.panel': 'Панель управления WARP-транспортом',
      'power.degraded': 'деградация',
      'power.down': 'не работает',
      'unit.mbps': 'Мбит/с',
      'warp.subtitle.degraded': 'Транспорт работает с перебоями. Подробности ниже.',
      'warp.subtitle.down': 'Транспорт не передаёт трафик. Проверьте состояние профилей WARP.',
      'warp.subtitle.pending': 'Идёт регистрация профилей WARP.',
      'transport.state.up': 'Запущен',
      'transport.state.degraded': 'Работает с перебоями',
      'transport.state.down': 'Не работает',
      'transport.state.starting': 'Запускается',
      'transport.state.stopped': 'Остановлен',
      'transport.banner.degraded.title': 'Транспорт работает с перебоями',
      'transport.banner.down.title': 'Транспорт не работает',
      'stat.down': 'не отвечает',
      'channel.speed': 'Скорость канала',
      'channel.latency': 'Задержка сейчас',
      'profiles.title': 'Профили WARP',
      'profiles.state.ready': 'Готовы',
      'profiles.state.pending': 'Регистрация',
      'profiles.state.error': 'Ошибка',
      'profiles.issued': 'Выпущены',
      'profiles.expires': 'Действуют до',
      'profiles.refreshAt': 'Следующее обновление',
      'profiles.refreshPath': 'Последнее обновление',
      'profiles.path.direct': 'Напрямую',
      'profiles.path.tunnel': 'Через активный тоннель',
      'profiles.action.refresh': 'Обновить профили',
      'profiles.action.restore': 'Вернуть предыдущие',
      'profiles.refreshError.title': 'Последнее обновление не удалось',
      'profiles.error.title': 'Регистрация не завершена',
      'profiles.error.fallback': 'Не удалось зарегистрировать профили WARP',
      'profiles.action.refreshToast': 'Обновление профилей запущено',
      'profiles.restoreUnavailable': 'Предыдущие профили ещё не сохранены',
      'profile.label': 'Профиль {slot}',
      'profile.pending.title': 'Профиль {slot} регистрируется',
      'profile.error.title': 'Профиль {slot} не готов',
      'graph.periodAriaFor': 'Период графика — {channel}',
      'vless.stats.unhealthy': 'Не отвечают',
      'dialog.restore.title': 'Вернуть предыдущие профили WARP?',
      'dialog.restore.text': 'Текущие профили WARP будут заменены предыдущей копией. После возврата транспорт будет использовать восстановленные профили.',
      'dialog.restore.confirm': 'Вернуть предыдущие',
      'dialog.restore.toast': 'Предыдущие профили восстановлены',

      'settings.eyebrow': 'Параметры работы',
      'settings.title': 'Настройки',
      'settings.subtitle': 'Подключение клиентов, работа WARP и хранение журналов.',
      'settings.loading': 'Загружаем настройки…',
      'settings.loadError': 'Не удалось загрузить настройки',
      'settings.retry': 'Повторить',
      'save.aria': 'Сохранение настроек',
      'save.state.clean': 'Изменений нет',
      'save.state.dirty': 'Есть несохранённые изменения',
      'save.state.saved': 'Настройки сохранены',
      'save.reset': 'Отменить изменения',
      'save.submit': 'Сохранить настройки',
      'toast.saved': 'Настройки сохранены',
      'clients.title': 'Подключение клиентов',
      'clients.subtitle': 'Локальные адреса для программ на роутере.',
      'clients.notice': 'После смены порта или DNS-адреса перенастройте программы, подключающиеся к транспорту.',
      'work.title': 'Работа и переключение WARP',
      'work.subtitle': 'Проверка каналов, регистрация профилей и поиск эндпоинтов.',
      'work.group.check': 'Проверка каналов',
      'work.group.registration': 'Регистрация профилей',
      'work.group.endpoints': 'Поиск WARP-эндпоинтов',
      'cp.title': 'Адреса регистрации Cloudflare',
      'cp.subtitle': 'Профили WARP запрашиваются по первому доступному адресу — сверху вниз.',
      'cp.add': 'Добавить адрес',
      'cp.removeAria': 'Удалить адрес {n}',
      'cp.urlAria': 'Адрес регистрации {n}',
      'awg.title': 'Маскировка WARP-рукопожатия',
      'awg.subtitle': 'Параметры AmneziaWG. Обычно достаточно значений по умолчанию.',
      'awg.note': 'Служебные пакеты перед соединением маскируют трафик WireGuard. Новые параметры вступают в силу при обновлении WARP-профилей.',
      'awg.packets.title': 'Пакеты-приманки',
      'awg.packets.subtitle': 'Количество и размеры пакетов перед подключением.',
      'awg.headers.title': 'Типы служебных пакетов',
      'awg.headers.subtitle': 'Заменяют стандартные заголовки WireGuard. Значения должны различаться.',
      'awg.signature.title': 'Сигнатурный пакет',
      'awg.signature.subtitle': 'Специальный пакет перед подключением. Не является секретным ключом.',
      'probes.title': 'Проверки доступности и скорости',
      'probes.subtitle': 'Адреса для проверки доступа в интернет и измерения скорости.',
      'logs.title': 'Журналы',
      'logs.subtitle': 'Максимальный размер файла и число хранимых архивов.',
      'logs.main.title': 'Основной журнал',
      'logs.avail.title': 'Журнал доступности',
      'settings.proxyPort.label': 'Порт прокси SOCKS5/HTTP',
      'settings.proxyPort.help': 'Принимает подключения от podkop и других программ.',
      'settings.mtu.label': 'MTU WARP-интерфейсов',
      'settings.mtu.help': 'Обычно менять не нужно.',
      'settings.mtu.unit': 'байт',
      'settings.dnsListen.label': 'Адрес локального DNS',
      'settings.dnsListen.help': 'Принимает DNS-запросы на роутере.',
      'settings.dnsPort.label': 'Порт локального DNS',
      'settings.dnsPort.help': 'Запросы идут через активный VLESS-тоннель.',
      'settings.checkInterval.label': 'Интервал проверки каналов',
      'settings.checkInterval.unit': 'сек',
      'settings.failThreshold.label': 'Провалов подряд до переключения',
      'settings.failThreshold.help': 'После указанного числа неудачных проверок подряд канал считается отказавшим.',
      'settings.retrySeconds.label': 'Пауза перед повтором регистрации',
      'settings.retrySeconds.unit': 'сек',
      'settings.provisionAttempts.label': 'Попыток регистрации профиля',
      'settings.endpointHost.label': 'Домен для поиска WARP-эндпоинтов',
      'settings.endpointHost.help': 'Используется при поиске WARP-эндпоинтов.',
      'settings.endpointPorts.label': 'Порты кандидатов',
      'settings.endpointPorts.help': 'Через пробел.',
      'settings.jc.label': 'Количество пакетов',
      'settings.jmin.label': 'Минимальный размер, байт',
      'settings.jmax.label': 'Максимальный размер, байт',
      'settings.h1.label': 'Тип 1',
      'settings.h2.label': 'Тип 2',
      'settings.h3.label': 'Тип 3',
      'settings.h4.label': 'Тип 4',
      'settings.i1.label': 'Сигнатурный пакет I1',
      'settings.healthUrl.label': 'Адрес проверки доступности',
      'settings.healthUrl.help': 'Должен отвечать кодом 204.',
      'settings.speedUrl.label': 'Адрес замера скорости',
      'settings.speedUrl.help': 'Вместо %d подставляется объём загрузки в байтах.',
      'settings.logMaxBytes.label': 'Максимальный размер файла',
      'settings.logKeep.label': 'Хранить архивов',
      'settings.availLogMaxBytes.label': 'Максимальный размер файла',
      'settings.availLogKeep.label': 'Хранить архивов',
      'unit.kb': 'КБ',
      'unit.mb': 'МБ',
      'unit.b': 'Б'
    },
    en: {
      'app.title': 'WARP Transport',
      'brand.warp': 'WARP',
      'brand.transport': 'transport',
      'nav.aria': 'Panel sections',
      'nav.warp': 'WARP',
      'nav.vless': 'Tunnels',
      'nav.settings': 'Settings',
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
      'tunnel.status.unavailable': 'Not responding',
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
      'footer.panel': 'WARP Transport control panel',
      'power.degraded': 'degraded',
      'power.down': 'down',
      'unit.mbps': 'Mbps',
      'warp.subtitle.degraded': 'The transport is degraded. Details are shown below.',
      'warp.subtitle.down': 'The transport is not passing traffic. Check the WARP profiles.',
      'warp.subtitle.pending': 'WARP profiles are being registered.',
      'transport.state.up': 'Running',
      'transport.state.degraded': 'Degraded',
      'transport.state.down': 'Down',
      'transport.state.starting': 'Starting',
      'transport.state.stopped': 'Stopped',
      'transport.banner.degraded.title': 'Transport is degraded',
      'transport.banner.down.title': 'Transport is down',
      'stat.down': 'not responding',
      'channel.speed': 'Channel speed',
      'channel.latency': 'Current latency',
      'profiles.title': 'WARP profiles',
      'profiles.state.ready': 'Ready',
      'profiles.state.pending': 'Registering',
      'profiles.state.error': 'Error',
      'profiles.issued': 'Issued',
      'profiles.expires': 'Valid until',
      'profiles.refreshAt': 'Next refresh',
      'profiles.refreshPath': 'Last refresh',
      'profiles.path.direct': 'Direct',
      'profiles.path.tunnel': 'Through active tunnel',
      'profiles.action.refresh': 'Refresh profiles',
      'profiles.action.restore': 'Restore previous',
      'profiles.refreshError.title': 'Last refresh failed',
      'profiles.error.title': 'Registration not completed',
      'profiles.error.fallback': 'Could not register WARP profiles',
      'profiles.action.refreshToast': 'Profile refresh started',
      'profiles.restoreUnavailable': 'No previous profiles saved yet',
      'profile.label': 'Profile {slot}',
      'profile.pending.title': 'Profile {slot} is registering',
      'profile.error.title': 'Profile {slot} is not ready',
      'graph.periodAriaFor': 'Chart period — {channel}',
      'vless.stats.unhealthy': 'Unavailable',
      'dialog.restore.title': 'Restore previous WARP profiles?',
      'dialog.restore.text': 'The current WARP profiles will be replaced with the previous copy. The transport will use the restored profiles after rollback.',
      'dialog.restore.confirm': 'Restore previous',
      'dialog.restore.toast': 'Previous profiles restored',

      'settings.eyebrow': 'Operating parameters',
      'settings.title': 'Settings',
      'settings.subtitle': 'Client connections, WARP operation, and log storage.',
      'settings.loading': 'Loading settings…',
      'settings.loadError': 'Could not load settings',
      'settings.retry': 'Retry',
      'save.aria': 'Saving settings',
      'save.state.clean': 'No changes',
      'save.state.dirty': 'Unsaved changes',
      'save.state.saved': 'Settings saved',
      'save.reset': 'Discard changes',
      'save.submit': 'Save settings',
      'toast.saved': 'Settings saved',
      'clients.title': 'Client connections',
      'clients.subtitle': 'Local addresses for apps on the router.',
      'clients.notice': 'After changing the port or DNS address, update apps connected to the transport.',
      'work.title': 'WARP operation and switching',
      'work.subtitle': 'Channel checks, profile registration, and endpoint discovery.',
      'work.group.check': 'Channel checks',
      'work.group.registration': 'Profile registration',
      'work.group.endpoints': 'WARP endpoint discovery',
      'cp.title': 'Cloudflare registration addresses',
      'cp.subtitle': 'WARP profiles are requested from the first reachable address — top to bottom.',
      'cp.add': 'Add address',
      'cp.removeAria': 'Remove address {n}',
      'cp.urlAria': 'Registration address {n}',
      'awg.title': 'WARP handshake obfuscation',
      'awg.subtitle': 'AmneziaWG parameters. The defaults are usually sufficient.',
      'awg.note': 'Service packets before a connection mask WireGuard traffic. New parameters take effect when WARP profiles are refreshed.',
      'awg.packets.title': 'Decoy packets',
      'awg.packets.subtitle': 'Number and sizes of packets before connecting.',
      'awg.headers.title': 'Service packet types',
      'awg.headers.subtitle': 'Replace standard WireGuard headers. Values must be distinct.',
      'awg.signature.title': 'Signature packet',
      'awg.signature.subtitle': 'A special packet before connecting. It is not a secret key.',
      'probes.title': 'Availability and speed checks',
      'probes.subtitle': 'Endpoints for internet availability checks and speed measurements.',
      'logs.title': 'Logs',
      'logs.subtitle': 'Maximum file size and number of retained archives.',
      'logs.main.title': 'Main log',
      'logs.avail.title': 'Availability log',
      'settings.proxyPort.label': 'SOCKS5/HTTP proxy port',
      'settings.proxyPort.help': 'Accepts connections from podkop and other apps.',
      'settings.mtu.label': 'WARP interface MTU',
      'settings.mtu.help': 'Usually no need to change.',
      'settings.mtu.unit': 'bytes',
      'settings.dnsListen.label': 'Local DNS address',
      'settings.dnsListen.help': 'Receives DNS queries on the router.',
      'settings.dnsPort.label': 'Local DNS port',
      'settings.dnsPort.help': 'Queries go through the active VLESS tunnel.',
      'settings.checkInterval.label': 'Channel check interval',
      'settings.checkInterval.unit': 'sec',
      'settings.failThreshold.label': 'Failures before switching',
      'settings.failThreshold.help': 'Number of consecutive failed checks that marks the channel as down.',
      'settings.retrySeconds.label': 'Retry delay',
      'settings.retrySeconds.unit': 'sec',
      'settings.provisionAttempts.label': 'Registration attempts per profile',
      'settings.endpointHost.label': 'WARP endpoint discovery domain',
      'settings.endpointHost.help': 'Used to discover WARP endpoints.',
      'settings.endpointPorts.label': 'Candidate ports',
      'settings.endpointPorts.help': 'Separated by spaces.',
      'settings.jc.label': 'Packet count',
      'settings.jmin.label': 'Minimum size, bytes',
      'settings.jmax.label': 'Maximum size, bytes',
      'settings.h1.label': 'Type 1',
      'settings.h2.label': 'Type 2',
      'settings.h3.label': 'Type 3',
      'settings.h4.label': 'Type 4',
      'settings.i1.label': 'Signature packet I1',
      'settings.healthUrl.label': 'Availability check URL',
      'settings.healthUrl.help': 'Must respond with status 204.',
      'settings.speedUrl.label': 'Speed test URL',
      'settings.speedUrl.help': '%d is replaced with the download size in bytes.',
      'settings.logMaxBytes.label': 'Maximum file size',
      'settings.logKeep.label': 'Archives to keep',
      'settings.availLogMaxBytes.label': 'Maximum file size',
      'settings.availLogKeep.label': 'Archives to keep',
      'unit.kb': 'KB',
      'unit.mb': 'MB',
      'unit.b': 'B'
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
      const hashes = { '#warp': 'warp', '#vless': 'vless', '#settings': 'settings' };
      const saved = hashes[location.hash] || localStorage.getItem('warp-transport.tab');
      if (saved === 'vless' || saved === 'warp' || saved === 'settings') activeTab = saved;
    } catch (e) {}

    let current = null;
    let offline = false;
    let busy = false;
    let powerPending = null;
    let autostartPending = false;
    let eventSource = null;
    let pendingConfirm = null;
    let toastTimer = null;
    const RANGE_KEYS = ['5m', '1h', '24h', '7d', '30d', 'all'];
    const historyCache = new Map();
    const cardHistory = {
      primary: { range: '24h', data: null, loading: false, error: '', sig: '', seq: 0 },
      reserve: { range: '24h', data: null, loading: false, error: '', sig: '', seq: 0 }
    };
    let settingsSaved = null;
    let settingsDraft = null;
    let settingsLoading = false;
    let settingsLoaded = false;
    let settingsError = '';
    let settingsDirty = false;
    let settingsSaving = false;
    let settingsState = 'clean';
    let cpDraft = [];
    let linkDraft = '';
    let formErrorKey = '';
    let formErrorText = '';
    let lastBannerHtml = '';
    let lastChannelsHtml = '';
    let lastBottomHtml = '';
    let lastSettingsHtml = '';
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
    function isOperational() {
      const tr = current && current.transport ? current.transport : {};
      return tr.enabled !== false && (tr.state === 'up' || tr.state === 'degraded');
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
    function fmtDateTime(value) {
      if (!value) return t('common.dash');
      const d = new Date(value);
      if (isNaN(d.getTime())) return t('common.dash');
      return new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' }).format(d);
    }
    function formatHostPort(host, port) {
      const h = String(host || '');
      const p = Number(port || 0);
      if (!h) return '';
      if (!p) return h;
      return (h.includes(':') && !h.startsWith('[') ? '[' + h + ']' : h) + ':' + p;
    }
    function fmtSpeed(value) {
      if (value == null || !isFinite(Number(value))) return '<span class="speed-value is-missing">' + esc(t('common.dash')) + '</span>';
      const text = new Intl.NumberFormat(locale(), { maximumFractionDigits: 1 }).format(Number(value));
      return '<span class="speed-value">' + esc(text) + '<span class="unit">' + esc(t('unit.mbps')) + '</span></span>';
    }
    function fmtLatency(value) {
      if (value == null || !isFinite(Number(value))) return '<span class="speed-value is-missing">' + esc(t('common.dash')) + '</span>';
      const text = new Intl.NumberFormat(locale(), { maximumFractionDigits: 0 }).format(Math.round(Number(value)));
      return '<span class="speed-value">' + esc(text) + '<span class="unit">' + esc(t('unit.ms')) + '</span></span>';
    }
    function humanBytes(value) {
      const n = Number(value) || 0;
      const trim = text => text.replace(/\.0$/, '');
      if (n >= 1048576) return trim((n / 1048576).toFixed(n % 1048576 ? 1 : 0)) + ' ' + t('unit.mb');
      if (n >= 1024) return trim((n / 1024).toFixed(n % 1024 ? 1 : 0)) + ' ' + t('unit.kb');
      return n + ' ' + t('unit.b');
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

    function syncHistories() {
      if (!current) return;
      const w = current.warp || {};
      const tr = current.transport || {};
      const rev = current.history_rev || 0;
      for (const kind of ['primary', 'reserve']) {
        const h = cardHistory[kind];
        const ch = w[kind];
        const ep = ch && ch.endpoint ? ch.endpoint : '';
        if (!ep) {
          h.data = null;
          h.error = '';
          h.loading = false;
          h.sig = '';
          continue;
        }
        const sig = [ep, h.range, ch.state || '', tr.enabled ? '1' : '0', tr.state || '', rev].join('|');
        if (sig === h.sig) continue;
        h.sig = sig;
        const key = ep + '|' + h.range;
        if (historyCache.has(key)) {
          h.data = historyCache.get(key);
          h.error = '';
        }
        loadCardHistory(kind, ep, h.range, key);
      }
    }
    async function loadCardHistory(kind, ep, range, key) {
      const h = cardHistory[kind];
      const seq = ++h.seq;
      h.loading = true;
      h.error = '';
      renderChannelCards();
      try {
        const data = await request('/availability?endpoint=' + encodeURIComponent(ep) + '&range=' + encodeURIComponent(range));
        if (seq !== h.seq) return;
        historyCache.set(key, data);
        h.data = data;
        h.error = '';
      } catch (e) {
        if (seq !== h.seq) return;
        h.data = null;
        h.error = e.message || String(e);
      } finally {
        if (seq === h.seq) {
          h.loading = false;
          renderChannelCards();
        }
      }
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
            <button type="button" role="tab" id="tab-settings" data-tab="settings" aria-controls="view-settings" aria-selected="${activeTab === 'settings' ? 'true' : 'false'}">${esc(t('nav.settings'))}</button>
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
                <div class="hero-status-line" id="warpChecked"></div>
              </div>
              <div class="hero-actions" id="warpHeroActions"></div>
            </div>
            <div id="warpBanner"></div>
            <div class="channels-equal" id="warpChannels"></div>
            <div class="bento" id="warpBottom"></div>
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
          <section class="view" id="view-settings" role="tabpanel" aria-labelledby="tab-settings"${activeTab === 'settings' ? '' : ' hidden'}>
            <div id="settingsRoot"></div>
          </section>
        </main>
        <footer class="footer">
          <span id="footerVersion">${esc(t('footer.version', { version: (current && current.version) || t('common.dash') }))}</span>
          <span class="mock-tag">${esc(t('footer.panel'))}</span>
        </footer>`;
    }

    function renderShell() {
      lastBannerHtml = '';
      lastChannelsHtml = '';
      lastBottomHtml = '';
      lastSettingsHtml = '';
      lastVlessStatsHtml = '';
      lastVlessListHtml = '';
      lastVlessCount = '';
      page.innerHTML = shellHtml();
      applyTheme();
    }

    function applyTab() {
      const warpView = $('#view-warp');
      const vlessView = $('#view-vless');
      const settingsView = $('#view-settings');
      if (warpView) warpView.hidden = activeTab !== 'warp';
      if (vlessView) vlessView.hidden = activeTab !== 'vless';
      if (settingsView) settingsView.hidden = activeTab !== 'settings';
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
      } else if (tr.state === 'degraded') {
        mode = 'degraded';
        labelKey = 'power.degraded';
        hoverKey = '';
        hintKey = '';
      } else if (tr.state === 'down') {
        mode = 'down';
        labelKey = 'power.down';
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
      const tr = current && current.transport ? current.transport : {};
      if (tr.enabled === false || tr.state === 'stopped') return t('warp.subtitle.stopped');
      if (tr.state === 'starting') return t('warp.subtitle.pending');
      if (tr.state === 'down') return t('warp.subtitle.down');
      if (tr.state === 'degraded') return t('warp.subtitle.degraded');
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

    function channelStatusKey(state) {
      switch (state) {
        case 'working': return 'channel.status.working';
        case 'ready': return 'channel.status.ready';
        case 'stopped': return 'channel.status.stopped';
        case 'down': return 'channel.status.down';
        default: return 'channel.status.checking';
      }
    }
    function statusBadge(kind, ch) {
      const state = ch.state || '';
      let cls = 'badge-soft';
      if (state === 'down') cls = 'badge-danger';
      else if (state === 'working') cls = 'badge-mint';
      else if (state === 'ready') cls = 'badge-ready';
      return '<span class="badge ' + cls + '"><span class="dot"></span>' + esc(t(channelStatusKey(state))) + '</span>';
    }

    function channelProfileHtml(ch) {
      const pathKey = ch.refresh_path === 'tunnel' ? 'profiles.path.tunnel' : (ch.refresh_path === 'direct' ? 'profiles.path.direct' : null);
      const facts = [
        ['profiles.issued', fmtDateTime(ch.issued_at)],
        ['profiles.expires', fmtDateTime(ch.expires_at)],
        ['profiles.refreshAt', fmtDateTime(ch.refresh_at)],
        ['profiles.refreshPath', pathKey ? t(pathKey) : t('common.dash')]
      ];
      return `
        <div class="profile-panel">
          <h3 class="profile-panel-title">${esc(t('profile.label', { slot: ch.slot || '' }))}</h3>
          <div class="profile-facts">
            ${facts.map(item => `<div class="profile-fact"><div class="profile-fact-label">${esc(t(item[0]))}</div><div class="profile-fact-value">${esc(item[1])}</div></div>`).join('')}
          </div>
          ${ch.refresh_error ? `
            <div class="profile-warning">
              ${ICON.alert}
              <div><strong>${esc(t('profiles.refreshError.title'))}</strong><span>${esc(ch.refresh_error)}</span></div>
            </div>` : ''}
        </div>`;
    }

    function channelGraphHtml(kind, ch) {
      const h = cardHistory[kind];
      const roleLabel = t(kind === 'primary' ? 'channel.primary' : 'channel.reserve');
      const rangeButtons = RANGE_KEYS.map(k => `<button type="button" data-channel-range="${kind}" data-range="${k}" class="${k === h.range ? 'active' : ''}" aria-pressed="${k === h.range ? 'true' : 'false'}">${esc(t('range.' + k))}</button>`).join('');
      const head = `
        <div class="channel-graph-head">
          <h3 class="channel-graph-title">${esc(t('graph.title'))}</h3>
          <div class="range-tabs" role="group" aria-label="${esc(t('graph.periodAriaFor', { channel: roleLabel }))}">${rangeButtons}</div>
        </div>`;
      const wrap = body => `<div class="channel-graph">${head}${body}</div>`;
      if (h.error) {
        return wrap(`<div class="chart-empty"><span>${esc(t('graph.loadError'))}</span><button class="btn btn-soft btn-small" type="button" data-retry-history="${esc(kind)}">${ICON.refresh}<span>${esc(t('graph.retry'))}</span></button></div>`);
      }
      if (h.loading && !h.data) return wrap(`<div class="chart-empty">${esc(t('graph.loading'))}</div>`);
      const data = h.data;
      if (!ch.endpoint) return wrap(`<div class="chart-empty">${esc(t('graph.noChannel'))}</div>`);
      if (!data || data.endpoint !== ch.endpoint || data.range !== h.range) return wrap(`<div class="chart-empty">${esc(t('graph.loading'))}</div>`);
      const blocks = Array.isArray(data.blocks) ? data.blocks : [];
      if (!blocks.length) return wrap(`<div class="chart-empty">${esc(t('graph.noData'))}</div>`);
      const summary = data.summary || {};
      const avail = summary.availability != null ? fmtPercent(summary.availability) : t('common.dash');
      const avgLat = summary.latency_ms != null ? fmtInt(summary.latency_ms) : null;
      const maxLat = summary.latency_max_ms != null ? fmtInt(summary.latency_max_ms) : null;
      const maxAvg = blocks.reduce((m, b) => Math.max(m, b.latency_ms || 0), 0);
      const scale = niceScale(maxAvg);
      const bars = blocks.map((b, i) => {
        let height = 8;
        if (b.latency_ms != null && b.status !== 'nodata') height = Math.max(8, Math.min(56, Math.round((b.latency_ms / scale) * 56)));
        return `<span class="bar ${esc(b.status)}" data-block data-idx="${i}" style="height:${height}px"></span>`;
      }).join('');
      const stepText = fmtDuration((data.step_seconds || 0) * 1000);
      const blockText = fmtDuration((data.block_seconds || 0) * 1000);
      return wrap(`
        <div class="cg-summary">
          <div class="cg-metric">
            <div class="cg-label">${esc(t('range.avail.' + h.range))}</div>
            <div class="cg-value"><span>${esc(avail)}</span>${summary.availability != null ? '<span class="unit">%</span>' : ''}</div>
          </div>
          <div class="cg-metric">
            <div class="cg-label">${esc(t('graph.avgLatency'))}</div>
            <div class="cg-value">${avgLat != null ? esc(avgLat) + '<span class="unit">' + esc(t('unit.ms')) + '</span>' : esc(t('common.dash'))}</div>
          </div>
          <div class="cg-metric">
            <div class="cg-label">${esc(t('graph.maxLatency'))}</div>
            <div class="cg-value">${maxLat != null ? esc(maxLat) + '<span class="unit">' + esc(t('unit.ms')) + '</span>' : esc(t('common.dash'))}</div>
          </div>
        </div>
        <div class="chart-zone" data-zone="graph" data-channel="${kind}" data-range="${esc(h.range)}" data-blocks="${blocks.length}">
          <div class="bars-wrap">
            <div class="bars-yaxis" aria-hidden="true"><span>${esc(fmtInt(scale))}</span><span>${esc(fmtInt(Math.round(scale / 2)))}</span><span>0</span></div>
            <div class="bars-track" data-row="bars" style="grid-template-columns:repeat(${blocks.length}, minmax(0, 1fr))">${bars}</div>
          </div>
          <div class="tip" hidden></div>
        </div>
        <div class="legend">
          <span class="legend-item"><span class="swatch ok"></span>${esc(t('graph.legendAvailable'))}</span>
          <span class="legend-item"><span class="swatch partial"></span>${esc(t('graph.legendPartial'))}</span>
          <span class="legend-item"><span class="swatch down"></span>${esc(t('graph.legendDown'))}</span>
          <span class="legend-item"><span class="swatch nodata"></span>${esc(t('graph.legendNoData'))}</span>
          <span class="legend-note">${esc(t('graph.footnote', { step: stepText, block: blockText }))}</span>
        </div>`);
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
      const uptime = isOperational() && ch.uptime_seconds != null ? fmtDuration(ch.uptime_seconds * 1000) : t('common.dash');
      const actions = isPrimary
        ? `<button class="btn btn-light" type="button" data-action="switch"${canSwitch ? '' : ' disabled'}>${ICON.arrowRight}<span>${esc(t('channel.actions.switch'))}</span></button>
           <button class="btn btn-ghost-danger" type="button" data-action="delete-primary"${canDeletePrimary ? '' : ' disabled'}>${ICON.trash}<span>${esc(t('channel.actions.deletePrimary'))}</span></button>`
        : `<button class="btn btn-light" type="button" data-action="replace-reserve"${disabled}>${ICON.refresh}<span>${esc(t('channel.actions.replaceReserve'))}</span></button>
           <button class="btn btn-ghost-danger" type="button" data-action="delete-reserve"${disabled}>${ICON.trash}<span>${esc(t('channel.actions.deleteReserve'))}</span></button>`;
      const glyph = isPrimary ? ICON.chart : ICON.shield;
      return `
        <article class="card channel${isPrimary ? ' channel-primary' : ' channel-reserve'}" id="channel-${kind}" data-channel="${kind}">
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
          <div class="channel-metrics">
            <div class="uptime-block">
              <div class="metric-label">${esc(t('graph.uptime'))}</div>
              <div class="uptime-value">${esc(uptime)}</div>
            </div>
            <div class="speed-block">
              <div class="metric-label">${esc(t('channel.speed'))}</div>
              ${fmtSpeed(ch.speed_mbps)}
            </div>
            <div class="latency-block">
              <div class="metric-label">${esc(t('channel.latency'))}</div>
              ${fmtLatency(ch.latency_ms)}
            </div>
          </div>
          ${channelGraphHtml(kind, ch)}
          ${channelProfileHtml(ch)}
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

    function emptyChannelCard(kind) {
      const isPrimary = kind === 'primary';
      const slot = isPrimary ? 'a' : 'b';
      const pv = current && current.provisioning ? current.provisioning : {};
      if (pv.state === 'pending') {
        return `
          <article class="card channel channel-empty${isPrimary ? ' primary-empty' : ''} is-pending">
            <span class="badge badge-warn"><span class="dot"></span>${esc(t('profiles.state.pending'))}</span>
            <h3 class="card-title">${esc(t('profile.pending.title', { slot }))}</h3>
            <p class="card-sub">${esc(pv.message || t('profiles.pending.fallback'))}</p>
          </article>`;
      }
      if (pv.state === 'error') {
        return `
          <article class="card channel channel-empty${isPrimary ? ' primary-empty' : ''} is-error">
            <span class="badge badge-danger"><span class="dot"></span>${esc(t('profiles.state.error'))}</span>
            <h3 class="card-title">${esc(t('profile.error.title', { slot }))}</h3>
            <p class="card-sub">${esc(pv.message || t('profiles.error.fallback'))}</p>
          </article>`;
      }
      if (isPrimary) {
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
      const dns = formatHostPort(c.dns_address, c.dns_port);
      const tile = (kind, labelKey, value, ariaKey, proto) => `
        <div class="param-tile">
          <div class="param-head">
            <span class="param-label">${esc(t(labelKey))}${proto ? `<span class="connect-proto">${esc(String(proto).toUpperCase())}</span>` : ''}</span>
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
            ${tile('proxy', 'connect.proxyLabel', proxy, 'connect.ariaCopyProxy', c.proxy_type)}
            ${tile('dns', 'connect.dnsLabel', dns, 'connect.ariaCopyDns', c.dns_type)}
          </div>
          <p class="proxy-note">${ICON.info}<span>${esc(t('connect.note'))}</span></p>
        </section>`;
    }

    function vlessStatus(item) {
      if (item.healthy === false) return { key: 'tunnel.status.unavailable', cls: 'down' };
      if (!isOperational()) return { key: 'tunnel.status.stopped', cls: 'stopped' };
      if (item.active) return { key: 'tunnel.status.active', cls: 'active' };
      return { key: 'tunnel.status.waiting', cls: 'waiting' };
    }

    function previewCard() {
      const items = Array.isArray(current && current.vless) ? current.vless : [];
      const rows = items.length
        ? items.map(item => {
            const st = vlessStatus(item);
            return `
              <div class="preview-row${item.primary ? ' is-primary' : ''}${item.healthy === false ? ' is-unhealthy' : ''}">
                <span class="preview-dot" aria-hidden="true">${item.primary ? ICON.route : ICON.link}</span>
                <div class="preview-info">
                  <div class="preview-host">${esc(item.host)}${item.port ? ':' + esc(item.port) : ''}</div>
                  <div class="preview-meta">${esc(t('tunnel.meta', { flow: item.flow || 'xtls-rprx-vision' }))}</div>
                </div>
                <span class="preview-status ${esc(st.cls)}"><span class="dot"></span>${esc(t(st.key))}</span>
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

    function bindChannelGraphs() {
      root.querySelectorAll('.chart-zone[data-channel]').forEach(zone => {
        const kind = zone.dataset.channel;
        const h = cardHistory[kind];
        const blocks = h && h.data && Array.isArray(h.data.blocks) ? h.data.blocks : null;
        const track = zone.querySelector('.bars-track');
        const tip = zone.querySelector('.tip');
        if (!blocks || !blocks.length || !track || !tip) return;
        const hide = () => {
          tip.hidden = true;
          zone.querySelectorAll('.bar.is-active').forEach(el => el.classList.remove('is-active'));
        };
        zone.addEventListener('mousemove', ev => {
          const rect = track.getBoundingClientRect();
          const x = ev.clientX - rect.left;
          if (x < 0 || x > rect.width) { hide(); return; }
          const idx = Math.min(blocks.length - 1, Math.max(0, Math.floor((x / rect.width) * blocks.length)));
          zone.querySelectorAll('.bar.is-active').forEach(el => el.classList.remove('is-active'));
          const bar = zone.querySelector(`.bar[data-idx="${idx}"]`);
          if (bar) bar.classList.add('is-active');
          tip.innerHTML = graphTooltipHtml(blocks[idx], h.data.range);
          tip.hidden = false;
          const zoneRect = zone.getBoundingClientRect();
          const tipW = tip.offsetWidth || 200;
          const tipH = tip.offsetHeight || 90;
          const px = ev.clientX - zoneRect.left;
          const py = ev.clientY - zoneRect.top;
          let left = px + 14;
          if (left + tipW > zoneRect.width - 4) left = Math.max(4, px - 14 - tipW);
          let top = 8;
          if (top + tipH > zoneRect.height - 4) top = Math.max(4, zoneRect.height - tipH - 4);
          tip.style.left = left + 'px';
          tip.style.top = top + 'px';
        });
        zone.addEventListener('mouseleave', hide);
      });
    }

    function renderWarpBanner() {
      const slot = $('#warpBanner');
      if (!slot) return;
      const tr = current && current.transport ? current.transport : {};
      let html = '';
      if (tr.state === 'degraded' || tr.state === 'down') {
        const kind = tr.state === 'down' ? 'danger' : 'warn';
        html = `
          <section class="status-banner ${kind}" role="status">
            <span class="status-banner-icon" aria-hidden="true">${ICON.alert}</span>
            <div class="status-banner-copy">
              <strong>${esc(t('transport.banner.' + tr.state + '.title'))}</strong>
              <p>${esc(tr.message || t('checked.unknown'))}</p>
            </div>
            <span class="status-banner-meta">${ICON.clock}<span>${esc(checkedLabel(tr.checked))}</span></span>
          </section>`;
      }
      if (html !== lastBannerHtml) {
        slot.innerHTML = html;
        lastBannerHtml = html;
      }
    }

    function renderChannelCards() {
      const slot = $('#warpChannels');
      if (!slot || !current) return;
      const w = current.warp || {};
      const pv = current.provisioning || {};
      const unavailable = pv.state === 'pending' || pv.state === 'error';
      let html = '';
      if (w.primary) html += channelCard('primary', w.primary);
      else if (w.searching) html += searchingCard(w.search);
      else html += emptyChannelCard('primary');
      if (w.reserve) html += channelCard('reserve', w.reserve);
      else if (w.searching && w.primary) html += searchingCard(w.search);
      else if (unavailable || w.primary) html += emptyChannelCard('reserve');
      if (html === lastChannelsHtml) return;
      slot.innerHTML = html;
      lastChannelsHtml = html;
      bindChannelGraphs();
    }

    function renderWarpBottom() {
      const slot = $('#warpBottom');
      if (!slot || !current) return;
      const html = connectCard() + previewCard();
      if (html !== lastBottomHtml) {
        slot.innerHTML = html;
        lastBottomHtml = html;
      }
    }

    function renderWarp() {
      if (!current) return;
      const tr = current.transport || {};
      const pv = current.provisioning || {};
      const subtitle = $('#warpSubtitle');
      if (subtitle) subtitle.textContent = warpSubtitle();
      const checked = $('#warpChecked');
      if (checked) checked.innerHTML = ICON.clock + '<span>' + esc(checkedLabel(tr.checked)) + '</span>';
      const actions = $('#warpHeroActions');
      if (actions) {
        const canRestore = !!(current.warp && current.warp.can_restore);
        actions.innerHTML = pv.state === 'ready' ? `
          <button class="btn btn-soft" type="button" data-action="refresh-profiles">${ICON.refresh}<span>${esc(t('profiles.action.refresh'))}</span></button>
          <button class="btn btn-soft" type="button" data-action="restore-profiles"${canRestore ? '' : ' disabled'} title="${esc(canRestore ? t('profiles.action.restore') : t('profiles.restoreUnavailable'))}">${ICON.undo}<span>${esc(t('profiles.action.restore'))}</span></button>` : '';
      }
      renderWarpBanner();
      renderChannelCards();
      renderWarpBottom();
    }

    function tunnelRow(item, i, total, isRunning) {
      const st = vlessStatus(item);
      return `
        <li class="tunnel-row${item.primary ? ' is-primary' : ''}${item.healthy === false ? ' is-unhealthy' : ''}">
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
      const isRunning = isOperational();
      const activeCount = isRunning ? items.filter(item => item.active && item.healthy !== false).length : 0;
      const queuedCount = items.filter(item => !item.active && item.healthy !== false).length;
      const unhealthyCount = items.filter(item => item.healthy === false).length;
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
          <div class="stat">
            <div class="stat-label">${esc(t('vless.stats.unhealthy'))}</div>
            <div class="stat-value${unhealthyCount ? ' is-bad' : ''}">${unhealthyCount}</div>
            <div class="stat-sub">${esc(t('tunnel.status.unavailable'))}</div>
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
        ? items.map((item, i) => tunnelRow(item, i, items.length)).join('')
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

    const SETTINGS_NUMERIC = new Set(['PROXY_PORT', 'DNS_PORT', 'MTU', 'CHECK_INTERVAL', 'CHECK_FAIL_THRESHOLD', 'PROVISION_RETRY_SECONDS', 'PROVISION_ATTEMPTS', 'LOG_MAX_BYTES', 'LOG_KEEP', 'AVAIL_LOG_MAX_BYTES', 'AVAIL_LOG_KEEP', 'AMNEZIA_JC', 'AMNEZIA_JMIN', 'AMNEZIA_JMAX', 'AMNEZIA_H1', 'AMNEZIA_H2', 'AMNEZIA_H3', 'AMNEZIA_H4']);
    const SETTINGS_FIELD_META = {
      PROXY_PORT: { label: 'settings.proxyPort.label', help: 'settings.proxyPort.help', prefix: '127.0.0.1:' },
      MTU: { label: 'settings.mtu.label', help: 'settings.mtu.help', unitKey: 'settings.mtu.unit' },
      DNS_LISTEN: { label: 'settings.dnsListen.label', help: 'settings.dnsListen.help', mono: true },
      DNS_PORT: { label: 'settings.dnsPort.label', help: 'settings.dnsPort.help' },
      CHECK_INTERVAL: { label: 'settings.checkInterval.label', unitKey: 'settings.checkInterval.unit' },
      CHECK_FAIL_THRESHOLD: { label: 'settings.failThreshold.label', help: 'settings.failThreshold.help' },
      PROVISION_RETRY_SECONDS: { label: 'settings.retrySeconds.label', unitKey: 'settings.retrySeconds.unit' },
      PROVISION_ATTEMPTS: { label: 'settings.provisionAttempts.label' },
      WARP_ENDPOINT_HOST: { label: 'settings.endpointHost.label', help: 'settings.endpointHost.help', mono: true },
      WARP_ENDPOINT_PORTS: { label: 'settings.endpointPorts.label', help: 'settings.endpointPorts.help', mono: true },
      AMNEZIA_JC: { label: 'settings.jc.label' },
      AMNEZIA_JMIN: { label: 'settings.jmin.label' },
      AMNEZIA_JMAX: { label: 'settings.jmax.label' },
      AMNEZIA_H1: { label: 'settings.h1.label' },
      AMNEZIA_H2: { label: 'settings.h2.label' },
      AMNEZIA_H3: { label: 'settings.h3.label' },
      AMNEZIA_H4: { label: 'settings.h4.label' },
      AMNEZIA_I1: { label: 'settings.i1.label', textarea: true },
      PROBE_HEALTH_URL: { label: 'settings.healthUrl.label', help: 'settings.healthUrl.help', mono: true },
      PROBE_SPEED_URL: { label: 'settings.speedUrl.label', help: 'settings.speedUrl.help', mono: true },
      LOG_MAX_BYTES: { label: 'settings.logMaxBytes.label', human: true },
      LOG_KEEP: { label: 'settings.logKeep.label' },
      AVAIL_LOG_MAX_BYTES: { label: 'settings.availLogMaxBytes.label', human: true },
      AVAIL_LOG_KEEP: { label: 'settings.availLogKeep.label' }
    };

    function normalizeSettings(data) {
      const out = {};
      Object.keys(SETTINGS_FIELD_META).forEach(key => {
        out[key] = data && data[key] != null ? String(data[key]) : '';
      });
      out.control_plane = Array.isArray(data && data.control_plane) ? data.control_plane.map(v => String(v)) : [];
      return out;
    }
    function buildSettingsPayload() {
      const payload = {};
      Object.keys(SETTINGS_FIELD_META).forEach(key => {
        const raw = settingsDraft ? settingsDraft[key] : '';
        payload[key] = SETTINGS_NUMERIC.has(key) ? Number(raw) : String(raw == null ? '' : raw);
      });
      payload.control_plane = settingsDraft && Array.isArray(settingsDraft.control_plane) ? settingsDraft.control_plane.slice() : [];
      return payload;
    }
    function settingsChanged() {
      settingsDirty = JSON.stringify(settingsDraft) !== JSON.stringify(normalizeSettings(settingsSaved));
      if (settingsDirty) settingsState = 'dirty';
      else if (settingsState === 'dirty') settingsState = 'clean';
      updateSettingsStatus();
    }
    function updateSettingsStatus() {
      const status = $('#settingsStatus');
      const text = $('#settingsStateText');
      if (status) status.dataset.state = settingsDirty ? 'dirty' : settingsState;
      if (text) text.textContent = t('save.state.' + (settingsDirty ? 'dirty' : settingsState));
      const reset = $('#settingsReset');
      if (reset) reset.disabled = !settingsDirty || settingsSaving;
      const save = $('#settingsSave');
      if (save) save.disabled = settingsSaving || !settingsLoaded;
    }
    function settingsFieldHtml(key) {
      const meta = SETTINGS_FIELD_META[key];
      const id = 'setting-' + key;
      const helpId = meta.help ? id + '-help' : '';
      const described = helpId ? ' aria-describedby="' + helpId + '"' : '';
      const help = meta.help ? '<p class="field-help" id="' + helpId + '">' + esc(t(meta.help)) + '</p>' : '';
      const value = settingsDraft ? String(settingsDraft[key] == null ? '' : settingsDraft[key]) : '';
      const label = '<div class="field-head"><label class="field-label" for="' + id + '">' + esc(t(meta.label)) + '</label><span class="field-key">' + esc(key) + '</span></div>';
      let control;
      if (meta.textarea) {
        control = '<textarea class="control" id="' + id + '" rows="3" spellcheck="false" data-setting="' + key + '"' + described + '>' + esc(value) + '</textarea>';
      } else if (meta.prefix || meta.unitKey || meta.human) {
        const prefix = meta.prefix ? '<span class="input-affix">' + esc(meta.prefix) + '</span>' : '';
        const unit = meta.unitKey ? '<span class="input-unit">' + esc(t(meta.unitKey)) + '</span>' : '';
        const human = meta.human ? '<span class="input-unit" data-human="' + key + '">' + esc(humanBytes(value)) + '</span>' : '';
        control = '<div class="input-group">' + prefix +
          '<input class="control control-inline" id="' + id + '" type="number" inputmode="numeric" data-setting="' + key + '" value="' + esc(value) + '"' + described + '>' +
          unit + human + '</div>';
      } else {
        const type = SETTINGS_NUMERIC.has(key) ? 'number' : 'text';
        const cls = meta.mono ? ' mono' : '';
        const mode = type === 'number' ? ' inputmode="numeric"' : ' spellcheck="false" autocomplete="off"';
        control = '<input class="control' + cls + '" id="' + id + '" type="' + type + '"' + mode + ' data-setting="' + key + '" value="' + esc(value) + '"' + described + '>';
      }
      return '<div class="field">' + label + control + help + '</div>';
    }
    function cpRowsHtml() {
      const list = settingsDraft && Array.isArray(settingsDraft.control_plane) ? settingsDraft.control_plane : [];
      return list.map((url, i) => {
        const removeLabel = t('cp.removeAria', { n: i + 1 });
        const inputLabel = t('cp.urlAria', { n: i + 1 });
        return '<div class="cp-row">' +
          '<span class="cp-index" aria-hidden="true">' + (i + 1) + '</span>' +
          '<input type="url" inputmode="url" spellcheck="false" autocomplete="off" data-cp-index="' + i + '" aria-label="' + esc(inputLabel) + '" value="' + esc(url) + '">' +
          '<button class="icon-btn" type="button" data-cp-del="' + i + '" aria-label="' + esc(removeLabel) + '" title="' + esc(removeLabel) + '"' + (list.length <= 1 ? ' disabled' : '') + '>' + ICON.trash + '</button>' +
          '</div>';
      }).join('');
    }
    function settingsViewHtml() {
      const hero = `
        <div class="hero">
          <div class="hero-copy">
            <div class="eyebrow">${esc(t('settings.eyebrow'))}</div>
            <h1>${esc(t('settings.title'))}</h1>
            <p>${esc(t('settings.subtitle'))}</p>
          </div>
        </div>`;
      if (!settingsDraft) {
        if (settingsError) {
          return hero + `<div class="card settings-error"><p class="field-help">${esc(settingsError)}</p><button class="btn btn-soft" type="button" data-retry-settings>${ICON.refresh}<span>${esc(t('settings.retry'))}</span></button></div>`;
        }
        return hero + `<div class="card settings-error"><p class="field-help">${esc(t('settings.loading'))}</p></div>`;
      }
      const statusState = settingsDirty ? 'dirty' : settingsState;
      return `${hero}
        <div class="save-bar" role="region" aria-label="${esc(t('save.aria'))}">
          <div class="save-status" id="settingsStatus" data-state="${esc(statusState)}" aria-live="polite">
            <span class="save-dot" aria-hidden="true"></span><span id="settingsStateText">${esc(t('save.state.' + statusState))}</span>
          </div>
          <div class="save-actions">
            <button class="btn btn-soft" id="settingsReset" type="button"${settingsDirty && !settingsSaving ? '' : ' disabled'}>${ICON.refresh}<span>${esc(t('save.reset'))}</span></button>
            <button class="btn btn-dark" id="settingsSave" type="button"${settingsSaving ? ' disabled' : ''}>${ICON.check}<span>${esc(t('save.submit'))}</span></button>
          </div>
        </div>
        <div class="bento settings-grid">
          <section class="card settings-card clients-card span-7">
            <div class="card-head"><span class="card-icon" aria-hidden="true">${ICON.link}</span><div class="card-heading"><h2 class="card-title">${esc(t('clients.title'))}</h2><p class="card-sub">${esc(t('clients.subtitle'))}</p></div></div>
            <div class="field-grid">
              ${settingsFieldHtml('PROXY_PORT')}${settingsFieldHtml('MTU')}${settingsFieldHtml('DNS_LISTEN')}${settingsFieldHtml('DNS_PORT')}
            </div>
            <p class="inline-notice">${ICON.info}<span>${esc(t('clients.notice'))}</span></p>
          </section>
          <section class="card settings-card span-5">
            <div class="card-head"><span class="card-icon" aria-hidden="true">${ICON.search}</span><div class="card-heading"><h2 class="card-title">${esc(t('probes.title'))}</h2><p class="card-sub">${esc(t('probes.subtitle'))}</p></div></div>
            <div class="field-grid" style="grid-template-columns:1fr">
              ${settingsFieldHtml('PROBE_HEALTH_URL')}${settingsFieldHtml('PROBE_SPEED_URL')}
            </div>
          </section>
          <section class="card settings-card span-7">
            <div class="card-head"><span class="card-icon" aria-hidden="true">${ICON.route}</span><div class="card-heading"><h2 class="card-title">${esc(t('work.title'))}</h2><p class="card-sub">${esc(t('work.subtitle'))}</p></div></div>
            <div class="form-group"><h3 class="group-label">${esc(t('work.group.check'))}</h3><div class="field-grid">${settingsFieldHtml('CHECK_INTERVAL')}${settingsFieldHtml('CHECK_FAIL_THRESHOLD')}</div></div>
            <div class="form-group"><h3 class="group-label">${esc(t('work.group.registration'))}</h3><div class="field-grid">${settingsFieldHtml('PROVISION_RETRY_SECONDS')}${settingsFieldHtml('PROVISION_ATTEMPTS')}</div></div>
            <div class="form-group"><h3 class="group-label">${esc(t('work.group.endpoints'))}</h3><div class="field-grid">${settingsFieldHtml('WARP_ENDPOINT_HOST')}${settingsFieldHtml('WARP_ENDPOINT_PORTS')}</div></div>
          </section>
          <section class="card settings-card span-5">
            <div class="card-head"><span class="card-icon" aria-hidden="true">${ICON.server}</span><div class="card-heading"><h2 class="card-title">${esc(t('cp.title'))}</h2><p class="card-sub">${esc(t('cp.subtitle'))}</p></div><span class="card-key">control_plane</span></div>
            <div class="cp-list" id="cpList">${cpRowsHtml()}</div>
            <button class="btn btn-soft btn-small cp-add" id="cpAdd" type="button">${ICON.plus}<span>${esc(t('cp.add'))}</span></button>
          </section>
          <section class="card settings-card span-12">
            <div class="card-head"><span class="card-icon" aria-hidden="true">${ICON.shield}</span><div class="card-heading"><h2 class="card-title">${esc(t('awg.title'))}</h2><p class="card-sub">${esc(t('awg.subtitle'))}</p></div></div>
            <p class="awg-note">${ICON.info}<span>${esc(t('awg.note'))}</span></p>
            <div class="awg-grid">
              <div class="subpanel awg-panel"><h3 class="subpanel-title">${esc(t('awg.packets.title'))}</h3><p class="subpanel-help">${esc(t('awg.packets.subtitle'))}</p><div class="field-grid compact">${settingsFieldHtml('AMNEZIA_JC')}${settingsFieldHtml('AMNEZIA_JMIN')}${settingsFieldHtml('AMNEZIA_JMAX')}</div></div>
              <div class="subpanel awg-panel"><h3 class="subpanel-title">${esc(t('awg.headers.title'))}</h3><p class="subpanel-help">${esc(t('awg.headers.subtitle'))}</p><div class="field-grid compact">${settingsFieldHtml('AMNEZIA_H1')}${settingsFieldHtml('AMNEZIA_H2')}${settingsFieldHtml('AMNEZIA_H3')}${settingsFieldHtml('AMNEZIA_H4')}</div></div>
              <div class="subpanel awg-panel signature"><h3 class="subpanel-title">${esc(t('awg.signature.title'))}</h3><p class="subpanel-help">${esc(t('awg.signature.subtitle'))}</p>${settingsFieldHtml('AMNEZIA_I1')}</div>
            </div>
          </section>
          <section class="card settings-card span-12">
            <div class="card-head"><span class="card-icon" aria-hidden="true">${ICON.inbox}</span><div class="card-heading"><h2 class="card-title">${esc(t('logs.title'))}</h2><p class="card-sub">${esc(t('logs.subtitle'))}</p></div></div>
            <div class="log-grid">
              <div class="subpanel log-panel"><h3 class="subpanel-title">${esc(t('logs.main.title'))}</h3><div class="field-grid">${settingsFieldHtml('LOG_MAX_BYTES')}${settingsFieldHtml('LOG_KEEP')}</div></div>
              <div class="subpanel log-panel"><h3 class="subpanel-title">${esc(t('logs.avail.title'))}</h3><div class="field-grid">${settingsFieldHtml('AVAIL_LOG_MAX_BYTES')}${settingsFieldHtml('AVAIL_LOG_KEEP')}</div></div>
            </div>
          </section>
        </div>`;
    }
    function renderSettings(force) {
      const slot = $('#settingsRoot');
      if (!slot) return;
      const html = settingsViewHtml();
      if (!force && html === lastSettingsHtml) return;
      slot.innerHTML = html;
      lastSettingsHtml = html;
      updateSettingsStatus();
    }
    async function loadSettings() {
      if (settingsLoading) return;
      settingsLoading = true;
      settingsError = '';
      try {
        const data = await request('/settings');
        settingsSaved = data;
        if (!settingsDirty || !settingsDraft) {
          settingsDraft = normalizeSettings(data);
          settingsDirty = false;
          settingsState = 'clean';
        }
        settingsLoaded = true;
      } catch (e) {
        settingsError = e.message || String(e);
      } finally {
        settingsLoading = false;
        if (activeTab === 'settings') {
          lastSettingsHtml = '';
          renderSettings(true);
        }
      }
    }
    async function saveSettings() {
      if (settingsSaving || !settingsLoaded || !settingsDraft) return;
      settingsSaving = true;
      updateSettingsStatus();
      try {
        const data = await request('/settings', { method: 'PUT', body: buildSettingsPayload() });
        settingsSaved = data;
        settingsDraft = normalizeSettings(data);
        settingsDirty = false;
        settingsState = 'saved';
        lastSettingsHtml = '';
        renderSettings(true);
        showToast(t('toast.saved'));
      } catch (e) {
        showToast(e.message || String(e));
      } finally {
        settingsSaving = false;
        updateSettingsStatus();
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
      renderSettings(true);
      const footerVersion = $('#footerVersion');
      if (footerVersion) {
        footerVersion.textContent = t('footer.version', { version: (current && current.version) || t('common.dash') });
      }
      updateFormError();
    }

    function renderLive() {
      updateTopbar();
      if (current) {
        renderWarp();
        renderVless();
      }
      const footerVersion = $('#footerVersion');
      if (footerVersion) {
        footerVersion.textContent = t('footer.version', { version: (current && current.version) || t('common.dash') });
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
      syncHistories();
      renderLive();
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
      if (action === 'refresh-profiles') {
        perform('/warp/refresh', { method: 'POST' }, 'profiles.action.refreshToast');
        return;
      }
      if (action === 'restore-profiles') {
        askConfirm({
          title: t('dialog.restore.title'),
          text: t('dialog.restore.text'),
          confirmLabel: t('dialog.restore.confirm'),
          danger: true,
          onConfirm: () => perform('/warp/restore', { method: 'POST' }, 'dialog.restore.toast')
        });
        return;
      }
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
        renderLive();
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
      if (name !== 'warp' && name !== 'vless' && name !== 'settings') return;
      activeTab = name;
      try { history.replaceState(null, '', '#' + name); } catch (e) {}
      try { localStorage.setItem('warp-transport.tab', name); } catch (e) {}
      applyTab();
      if (current) {
        if (name === 'warp') renderWarp();
        else if (name === 'vless') renderVless();
      }
      if (name === 'settings') {
        lastSettingsHtml = '';
        renderSettings(true);
        if (!settingsLoaded || !settingsDirty) loadSettings();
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
        if (current) renderLive();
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
        syncHistories();
        renderAll();
        loadSettings();
      } catch (e) {
        offline = true;
        current = null;
        renderShell();
        updateTopbar();
      }
      connect();
    }

    root.addEventListener('click', event => {
      const rangeBtn = event.target.closest('[data-channel-range]');
      if (rangeBtn) {
        const kind = rangeBtn.dataset.channelRange;
        const next = rangeBtn.dataset.range;
        const h = cardHistory[kind];
        if (h && RANGE_KEYS.includes(next) && h.range !== next) {
          h.range = next;
          h.sig = '';
          h.error = '';
          const ch = current && current.warp ? current.warp[kind] : null;
          h.data = ch && ch.endpoint ? historyCache.get(ch.endpoint + '|' + next) || null : null;
          h.loading = false;
          syncHistories();
          renderChannelCards();
          const btn = root.querySelector('#channel-' + kind + ' [data-range="' + next + '"]');
          if (btn) btn.focus({ preventScroll: true });
        }
        return;
      }
      const retryHistory = event.target.closest('[data-retry-history]');
      if (retryHistory) {
        const kind = retryHistory.dataset.retryHistory;
        const h = cardHistory[kind];
        const ch = current && current.warp ? current.warp[kind] : null;
        if (h && ch && ch.endpoint) {
          historyCache.delete(ch.endpoint + '|' + h.range);
          h.sig = '';
          h.error = '';
          syncHistories();
          renderChannelCards();
        }
        return;
      }
      if (event.target.closest('[data-retry-settings]')) { loadSettings(); return; }
      if (event.target.closest('#settingsReset')) {
        if (!settingsDirty || settingsSaving) return;
        settingsDraft = normalizeSettings(settingsSaved);
        settingsDirty = false;
        settingsState = 'clean';
        lastSettingsHtml = '';
        renderSettings(true);
        return;
      }
      if (event.target.closest('#settingsSave')) { saveSettings(); return; }
      if (event.target.closest('#cpAdd')) {
        if (!settingsDraft || settingsSaving) return;
        settingsDraft.control_plane.push('');
        settingsChanged();
        lastSettingsHtml = '';
        renderSettings(true);
        const inputs = root.querySelectorAll('[data-cp-index]');
        if (inputs.length) inputs[inputs.length - 1].focus();
        return;
      }
      const delCp = event.target.closest('[data-cp-del]');
      if (delCp && !delCp.disabled) {
        if (!settingsDraft || settingsSaving) return;
        const index = Number(delCp.dataset.cpDel);
        if (Array.isArray(settingsDraft.control_plane) && settingsDraft.control_plane.length > 1 && index >= 0 && index < settingsDraft.control_plane.length) {
          settingsDraft.control_plane.splice(index, 1);
          settingsChanged();
          lastSettingsHtml = '';
          renderSettings(true);
        }
        return;
      }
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
      const target = event.target;
      if (target && target.dataset && target.dataset.setting) {
        if (!settingsDraft) return;
        const key = target.dataset.setting;
        settingsDraft[key] = target.value;
        if (key === 'LOG_MAX_BYTES' || key === 'AVAIL_LOG_MAX_BYTES') {
          const human = root.querySelector('[data-human="' + key + '"]');
          if (human) human.textContent = humanBytes(target.value);
        }
        settingsChanged();
        return;
      }
      if (target && target.dataset && target.dataset.cpIndex != null) {
        if (!settingsDraft) return;
        const index = Number(target.dataset.cpIndex);
        if (Array.isArray(settingsDraft.control_plane) && index >= 0 && index < settingsDraft.control_plane.length) {
          settingsDraft.control_plane[index] = target.value;
          settingsChanged();
        }
        return;
      }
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
