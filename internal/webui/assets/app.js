const ICON_TRASH = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18"></path><path d="M8 6V4h8v2"></path><path d="M19 6l-1 14H6L5 6"></path><path d="M10 11v5"></path><path d="M14 11v5"></path></svg>';

function boot(root, host) {
  const base = (host.getAttribute('data-api') || '').replace(/\/+$/, '');
  const API = base + '/api/v1';
  const $ = sel => root.querySelector(sel);
  const channelGrid = $('#channelGrid');
  const vlessList = $('#vlessList');
  const powerButton = $('#powerButton');
  const powerLabel = $('#powerLabel');
  const powerHover = $('#powerHover');
  const autostartToggle = $('#autostartToggle');
  const overall = $('#overall');
  const overallText = $('#overallText');
  const toastEl = $('#toast');
  const dialog = $('#confirmDialog');
  const dialogTitle = $('#dialogTitle');
  const dialogText = $('#dialogText');
  const dialogConfirm = $('#dialogConfirm');
  const dialogCancel = $('#dialogCancel');
  const dialogIcon = $('#dialogIcon');
  const formError = $('#formError');
  const linkInput = $('#linkInput');
  let current = null;
  let pendingAction = null;
  let toastTimer = null;
  let offline = false;
  let busy = false;
  let powerPending = null;
  let autostartPending = false;
  let eventSource = null;
  let lastSearchError = '';
  let lastWarpHtml = '';
  let lastVlessHtml = '';

  function esc(value) {
    return String(value == null ? '' : value).replace(/[&<>"']/g, ch => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch]));
  }

  function showToast(text) {
    toastEl.textContent = text;
    toastEl.classList.add('show');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => toastEl.classList.remove('show'), 3600);
  }

  function fmtTime(value) {
    if (!value) return '—';
    const d = new Date(value);
    if (isNaN(d.getTime())) return String(value);
    return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
  }

  function fmtSpeed(value) {
    if (value == null || !isFinite(Number(value))) return '—';
    return Number(value).toFixed(1).replace('.', ',');
  }

  function fmtLatency(value) {
    if (value == null || !isFinite(Number(value))) return '—';
    return String(Math.round(Number(value)));
  }

  async function request(path, options) {
    const opts = Object.assign({ method: 'GET' }, options || {});
    opts.headers = Object.assign({ 'Content-Type': 'application/json' }, opts.headers || {});
    if (opts.body && typeof opts.body !== 'string') opts.body = JSON.stringify(opts.body);
    let res;
    try {
      res = await fetch(API + path, opts);
    } catch (e) {
      throw new Error('Нет связи с панелью транспорта');
    }
    let data = null;
    try { data = await res.json(); } catch (e) { data = null; }
    if (!res.ok) {
      throw new Error((data && data.error && data.error.message) || 'Операция не выполнена');
    }
    return data;
  }

  async function perform(path, options, okText) {
    if (busy) return;
    busy = true;
    try {
      await request(path, options);
      if (okText) showToast(okText);
    } catch (e) {
      showToast(e.message || String(e));
    } finally {
      busy = false;
    }
  }

  function askConfirm(options) {
    dialogTitle.textContent = options.title;
    dialogText.textContent = options.text;
    dialogConfirm.textContent = options.confirmLabel;
    dialogIcon.textContent = options.icon || '?';
    dialogIcon.classList.toggle('danger', options.danger !== false);
    pendingAction = options.onConfirm;
    if (typeof dialog.showModal === 'function') dialog.showModal();
    else if (window.confirm(options.title + '\n\n' + options.text)) options.onConfirm();
  }

  function closeConfirm() {
    pendingAction = null;
    if (dialog.open) dialog.close();
  }

  function renderPower(state) {
    const t = (state && state.transport) || {};
    let mode = 'running';
    let label = 'запущено';
    let hover = 'остановить?';
    if (offline) {
      mode = 'offline';
      label = 'нет связи';
      hover = '';
    } else if (powerPending === 'stop') {
      mode = 'stopping';
      label = 'остановка';
      hover = '';
    } else if (powerPending === 'start') {
      mode = 'starting';
      label = 'запуск';
      hover = '';
    } else if (t.enabled === false || t.state === 'stopped') {
      mode = 'stopped';
      label = 'остановлено';
      hover = 'запустить?';
    } else if (t.state === 'starting') {
      mode = 'starting';
      label = 'запуск';
      hover = '';
    }
    powerButton.className = 'power-btn ' + mode;
    powerButton.disabled = mode === 'offline' || mode === 'starting' || mode === 'stopping';
    powerLabel.textContent = label;
    powerHover.textContent = hover;
    powerButton.title = t.message || '';
    if (autostartToggle) {
      autostartToggle.checked = !!t.autostart;
      autostartToggle.disabled = offline || autostartPending;
    }
  }

  function renderOverall(state) {
    const t = (state && state.transport) || {};
    let cls = 'starting';
    let text = t.message || 'Подключение…';
    if (offline) {
      cls = 'down';
      text = 'Связь с панелью потеряна';
    } else if (t.enabled === false || t.state === 'stopped') {
      cls = 'stopped';
      text = 'Транспорт остановлен';
    } else if (t.state === 'up') {
      cls = '';
      text = 'Транспорт работает';
    } else if (t.state === 'degraded') {
      cls = 'degraded';
      text = t.message || 'Транспорт работает с перебоями';
    } else if (t.state === 'down') {
      cls = 'down';
      text = t.message || 'Транспорт недоступен';
    } else if (t.state === 'starting') {
      cls = 'starting';
      text = t.message || 'Запуск транспорта';
    }
    overall.className = 'overall' + (cls ? ' ' + cls : '');
    overallText.textContent = text;
  }

  function channelCard(kind, ch, state) {
    const isPrimary = kind === 'primary';
    const role = isPrimary ? 'Основной' : 'Резервный';
    const roleClass = isPrimary ? 'badge-primary' : 'badge-reserve';
    const working = ch.state === 'working' || ch.state === 'ready';
    let status = 'Проверяется';
    let statusClass = 'badge-reserve';
    if (working) {
      status = isPrimary ? 'Работает' : 'Готов';
      statusClass = isPrimary ? 'badge-ok' : 'badge-reserve';
    } else if (ch.state === 'stopped') {
      status = 'Остановлен';
      statusClass = 'badge-reserve';
    } else if (ch.state === 'down') {
      status = 'Не отвечает';
      statusClass = 'badge-down';
    }
    const searching = !!(state.warp && state.warp.searching);
    const inactive = !!(state.transport && state.transport.enabled === false);
    const canSwitch = isPrimary && !inactive && state.warp && state.warp.reserve && state.warp.reserve.state === 'ready' && !searching;
    const canDeletePrimary = isPrimary && !inactive && !searching && state.warp && state.warp.reserve;
    const disabled = (searching || inactive) ? ' disabled' : '';
    return `
      <article class="card channel ${isPrimary ? 'channel-primary' : 'channel-reserve'}${ch.state === 'down' ? ' channel-down' : ''}">
        <div class="channel-top">
          <div class="badges">
            <span class="badge ${roleClass}">${role}</span>
            <span class="badge ${statusClass}"><span class="status-dot"></span>${status}</span>
          </div>
        </div>
        <div class="endpoint-block">
          <div class="endpoint-label">Эндпоинт</div>
          <div class="endpoint">${esc(ch.endpoint)}</div>
        </div>
        <dl class="telemetry">
          <div><dt>Задержка</dt><dd>${fmtLatency(ch.latency_ms)} <small>мс</small></dd></div>
          <div><dt>Скорость</dt><dd>${fmtSpeed(ch.speed_mbps)} <small>Мбит/с</small></dd></div>
          <div><dt>Проверено</dt><dd class="time">${esc(fmtTime(ch.checked))}</dd></div>
        </dl>
        <div class="channel-actions">
          ${isPrimary
            ? `<button class="btn btn-secondary" type="button" data-action="switch"${canSwitch ? '' : ' disabled'}>Перейти на резерв</button>
               <button class="btn btn-danger-ghost" type="button" data-action="delete-primary"${canDeletePrimary ? '' : ' disabled'}>${ICON_TRASH} Удалить основной</button>`
            : `<button class="btn btn-secondary" type="button" data-action="replace-reserve"${disabled}>Заменить резерв</button>
               <button class="btn btn-danger-ghost" type="button" data-action="delete-reserve"${disabled}>${ICON_TRASH} Удалить резервный</button>`
          }
        </div>
      </article>`;
  }

  function searchingCard(search) {
    const s = search || {};
    const done = Number(s.done || 0);
    const total = Number(s.total || 0);
    const error = s.error || '';
    const note = s.note || 'Проверяем кандидатов и выбираем лучшего. Основной канал продолжает работать.';
    const percent = total > 0 ? Math.max(0, Math.min(100, Math.round(done / total * 100))) : 0;
    const meta = total > 0
      ? `Проверено ${done} из ${total}` + (s.endpoint ? ` · ${s.endpoint}` : '')
      : 'Проверяем список WARP-эндпоинтов';
    if (error) {
      return `
        <article class="card channel channel-empty">
          <span class="badge badge-reserve">Резервный слот</span>
          <h3>Новый резерв не найден</h3>
          <p>${esc(error)}</p>
          <div class="channel-actions">
            <button class="btn btn-secondary" type="button" data-action="replace-reserve">Искать резерв</button>
          </div>
        </article>`;
    }
    return `
      <article class="card channel channel-searching" aria-live="polite">
        <div class="spinner" aria-hidden="true"></div>
        <div class="search-copy">
          <span class="badge badge-reserve">Резервный слот</span>
          <h3>Идёт автопоиск нового резерва</h3>
          <p>${esc(note)}</p>
          <div class="search-progress" aria-hidden="true"><span style="width:${percent}%"></span></div>
          <p class="search-meta">${esc(meta)}</p>
        </div>
      </article>`;
  }

  function renderWarp(state) {
    const w = state.warp || {};
    let html = '';
    if (w.primary) {
      html += channelCard('primary', w.primary, state);
    } else if (!w.searching) {
      html += `<article class="card channel channel-empty"><h3>Основной WARP-канал не задан</h3><p>${esc((state.transport && state.transport.message) || 'Основной канал ещё не настроен.')}</p></article>`;
    }
    if (w.reserve) {
      html += channelCard('reserve', w.reserve, state);
    } else if (w.searching) {
      html += searchingCard(w.search);
    } else if (w.primary) {
      const err = w.search && w.search.error;
      html += err ? searchingCard(w.search) : `<article class="card channel channel-empty"><span class="badge badge-reserve">Резервный слот</span><h3>Резервный слот пуст</h3><p>Нажмите «Заменить резерв», чтобы запустить автопоиск нового канала.</p><div class="channel-actions"><button class="btn btn-secondary" type="button" data-action="replace-reserve">Искать резерв</button></div></article>`;
    }
    if (html !== lastWarpHtml) {
      channelGrid.innerHTML = html;
      lastWarpHtml = html;
    }
  }

  function renderVless(state) {
    const items = Array.isArray(state.vless) ? state.vless : [];
    let html;
    if (!items.length) {
      html = '<li class="empty-state"><strong>Ссылок пока нет</strong>Добавьте VLESS-ссылку, чтобы поднять тоннель до VDS.</li>';
    } else {
      const transportDown = state.transport && state.transport.state === 'down';
      const transportStopped = state.transport && (state.transport.enabled === false || state.transport.state === 'stopped');
      html = items.map((item, i) => {
        const primary = !!item.primary;
        const active = !!item.active;
        let status = 'Ожидает';
        let statusClass = 'state-wait';
        if (transportStopped) {
          status = 'Остановлена';
          statusClass = 'state-wait';
        } else if (active) {
          status = 'Активна';
          statusClass = 'state-active';
        } else if (primary && transportDown) {
          status = 'Недоступна';
          statusClass = 'state-down';
        }
        const role = primary ? 'Основная' : 'Резерв';
        const roleClass = primary ? 'badge-primary' : 'badge-reserve';
        return `
          <li class="vless-row${primary ? ' is-primary' : ''}">
            <span class="order" aria-label="Позиция ${i + 1}">${i + 1}</span>
            <div class="server">
              <div class="host">${esc(item.host)}${item.port ? ':' + esc(item.port) : ''}</div>
              <div class="meta">${esc(item.flow || 'xtls-rprx-vision')} · Reality</div>
            </div>
            <span class="badge ${roleClass}">${role}</span>
            <span class="state ${statusClass}"><span class="status-dot"></span>${status}</span>
            <div class="row-actions">
              <button class="icon-btn" type="button" data-up="${esc(item.id)}" aria-label="Переместить выше" title="Переместить выше"${i === 0 ? ' disabled' : ''}>↑</button>
              <button class="icon-btn" type="button" data-down="${esc(item.id)}" aria-label="Переместить ниже" title="Переместить ниже"${i === items.length - 1 ? ' disabled' : ''}>↓</button>
              <button class="btn btn-danger-ghost btn-small" type="button" data-delete="${esc(item.id)}">${ICON_TRASH} Удалить</button>
            </div>
          </li>`;
      }).join('');
    }
    if (html !== lastVlessHtml) {
      vlessList.innerHTML = html;
      lastVlessHtml = html;
    }
  }

  function renderConnection(state) {
    const c = state.connection || {};
    const proxy = c.proxy_url || c.proxy_address || 'socks5://127.0.0.1:10810';
    const dns = (c.dns_address || '127.0.0.53') + ':' + (c.dns_port || 53);
    const proxyEl = $('#proxyValue');
    const dnsEl = $('#dnsValue');
    const copyProxy = $('#copyProxy');
    const copyDNS = $('#copyDNS');
    if (proxyEl) proxyEl.textContent = proxy;
    if (dnsEl) dnsEl.textContent = dns;
    if (copyProxy) copyProxy.dataset.copy = proxy;
    if (copyDNS) copyDNS.dataset.copy = dns;
  }

  function render(state) {
    current = state;
    renderPower(state);
    renderOverall(state);
    renderWarp(state);
    renderVless(state);
    renderConnection(state);
  }

  function renderOffline() {
    renderPower(current);
    renderOverall(current);
  }

  function handleWarpAction(action) {
    const w = current && current.warp ? current.warp : {};
    if (action === 'switch') {
      askConfirm({
        title: 'Перейти на резервный канал?',
        text: 'Резервный станет основным и начнёт нести весь трафик. Старый основной будет удалён; на освободившееся место резерва сразу начнётся автопоиск.',
        confirmLabel: 'Перейти на резерв',
        onConfirm: () => perform('/warp/switch-reserve', { method: 'POST' }, 'Переход на резерв выполнен')
      });
      return;
    }
    if (action === 'delete-primary') {
      askConfirm({
        title: 'Удалить основной канал?',
        text: 'Трафик сначала безопасно перейдёт на резервный канал. Затем основной будет удалён, а на освободившееся место резерва сразу начнётся автопоиск.',
        confirmLabel: 'Удалить и перейти',
        onConfirm: () => perform('/warp/primary', { method: 'DELETE' }, 'Основной канал удалён, трафик на резерве')
      });
      return;
    }
    if (action === 'replace-reserve' || action === 'delete-reserve') {
      const replace = action === 'replace-reserve';
      askConfirm({
        title: replace ? 'Заменить резервный канал?' : 'Удалить резервный канал?',
        text: replace
          ? 'Текущий резерв будет удалён, основной продолжит работать без перерыва. На освободившееся место сразу начнётся автопоиск нового резерва.'
          : 'Резерв будет удалён, основной продолжит работать без перерыва. Сразу начнётся автопоиск нового резерва.',
        confirmLabel: replace ? 'Заменить резерв' : 'Удалить и искать',
        onConfirm: () => perform(replace ? '/warp/replace-reserve' : '/warp/reserve', { method: replace ? 'POST' : 'DELETE' }, replace ? 'Запущен поиск нового резерва' : 'Резерв удалён, запущен поиск')
      });
    }
  }

  powerButton.addEventListener('click', async () => {
    if (!current || offline || powerPending) return;
    const t = current.transport || {};
    const running = t.enabled !== false && t.state !== 'stopped';
    const action = running ? 'stop' : 'start';
    powerPending = action;
    renderPower(current);
    try {
      await request('/transport/' + action, { method: 'POST' });
      powerPending = null;
      try {
        render(await request('/state'));
      } catch (e) {
        renderPower(current);
      }
    } catch (e) {
      powerPending = null;
      showToast(e.message || String(e));
      renderPower(current);
    }
  });

  autostartToggle.addEventListener('change', async () => {
    if (!current || autostartPending) return;
    if (!current.transport) current.transport = {};
    const wanted = autostartToggle.checked;
    const previous = !!current.transport.autostart;
    current.transport.autostart = wanted;
    autostartPending = true;
    renderPower(current);
    try {
      await request('/transport/autostart', { method: 'POST', body: { enabled: wanted } });
      showToast(wanted ? 'Автозапуск включён' : 'Автозапуск выключен');
    } catch (e) {
      current.transport.autostart = previous;
      showToast(e.message || String(e));
    } finally {
      autostartPending = false;
      renderPower(current);
    }
  });

  channelGrid.addEventListener('click', event => {
    const btn = event.target.closest('[data-action]');
    if (!btn || btn.disabled) return;
    handleWarpAction(btn.dataset.action);
  });

  dialogConfirm.addEventListener('click', () => {
    const action = pendingAction;
    closeConfirm();
    if (action) action();
  });
  dialogCancel.addEventListener('click', closeConfirm);
  dialog.addEventListener('click', event => {
    if (event.target === dialog) closeConfirm();
  });

  vlessList.addEventListener('click', event => {
    const up = event.target.closest('[data-up]');
    const down = event.target.closest('[data-down]');
    const del = event.target.closest('[data-delete]');
    if (up && !up.disabled) {
      perform('/vless/' + encodeURIComponent(up.dataset.up) + '/move', { method: 'POST', body: { dir: -1 } }, 'Порядок ссылок изменён');
      return;
    }
    if (down && !down.disabled) {
      perform('/vless/' + encodeURIComponent(down.dataset.down) + '/move', { method: 'POST', body: { dir: 1 } }, 'Порядок ссылок изменён');
      return;
    }
    if (del) {
      const id = del.dataset.delete;
      const items = current && Array.isArray(current.vless) ? current.vless : [];
      const idx = items.findIndex(x => x.id === id);
      if (idx < 0) return;
      const item = items[idx];
      const primary = !!item.primary;
      const next = items[idx + 1];
      askConfirm({
        title: primary ? 'Удалить основную ссылку?' : 'Удалить резервную ссылку?',
        text: primary
          ? (next
              ? 'Основной станет следующая ссылка — ' + next.host + ':' + next.port + '. Трафик переключится на неё. Ссылка будет удалена.'
              : 'Это последняя VLESS-ссылка. Туннели до VDS перестанут работать, пока вы не добавите новую.')
          : 'Резервная ссылка будет удалена. Основная и её приоритет не изменятся.',
        confirmLabel: primary && next ? 'Удалить и переключить' : 'Удалить',
        onConfirm: () => perform('/vless/' + encodeURIComponent(id), { method: 'DELETE' }, primary && next ? 'Основной стала следующая ссылка' : 'Ссылка удалена')
      });
    }
  });

  $('#addForm').addEventListener('submit', async event => {
    event.preventDefault();
    const raw = linkInput.value.trim();
    formError.hidden = true;
    if (!raw) {
      formError.textContent = 'Вставьте VLESS-ссылку.';
      formError.hidden = false;
      linkInput.focus();
      return;
    }
    if (busy) return;
    busy = true;
    try {
      await request('/vless', { method: 'POST', body: { url: raw } });
      linkInput.value = '';
      showToast('Ссылка добавлена в резерв');
    } catch (e) {
      formError.textContent = e.message || String(e);
      formError.hidden = false;
      linkInput.focus();
    } finally {
      busy = false;
    }
  });

  function switchTab(name) {
    root.querySelectorAll('.tab').forEach(tab => {
      const active = tab.dataset.tab === name;
      tab.setAttribute('aria-selected', active ? 'true' : 'false');
    });
    const warp = $('#view-warp');
    const vless = $('#view-vless');
    if (warp) warp.hidden = name !== 'warp';
    if (vless) vless.hidden = name !== 'vless';
    try { localStorage.setItem('warp-transport.tab', name); } catch (e) {}
  }
  root.querySelectorAll('.tab').forEach(tab => {
    tab.addEventListener('click', () => switchTab(tab.dataset.tab));
  });
  try {
    const saved = location.hash === '#vless' ? 'vless' : (location.hash === '#warp' ? 'warp' : localStorage.getItem('warp-transport.tab'));
    if (saved === 'vless' || saved === 'warp') switchTab(saved);
  } catch (e) {}

  async function copyText(text, label) {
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
    showToast(ok ? label + ' скопирован' : 'Не удалось скопировать автоматически');
  }
  root.querySelectorAll('[data-copy]').forEach(btn => {
    btn.addEventListener('click', () => copyText(btn.dataset.copy || '', btn.dataset.label || 'Текст'));
  });

  host.setTheme = v => v ? host.setAttribute('data-theme', v) : host.removeAttribute('data-theme');
  host.goTab = switchTab;
  host.reload = async () => {
    try { render(await request('/state')); } catch (e) { showToast(e.message || String(e)); }
  };

  function connect() {
    if (eventSource) eventSource.close();
    eventSource = new EventSource(API + '/events');
    eventSource.addEventListener('state', event => {
      try {
        offline = false;
        render(JSON.parse(event.data));
      } catch (e) {}
    });
    eventSource.onopen = () => {
      offline = false;
      if (current) render(current);
    };
    eventSource.onerror = () => {
      offline = true;
      renderOffline();
    };
  }

  async function start() {
    try {
      render(await request('/state'));
    } catch (e) {
      offline = true;
      renderOffline();
    }
    connect();
  }
  start();
}
