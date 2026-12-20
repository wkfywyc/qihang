/* qihang frontend: pure CSS Grid tiles, no UI framework, zero hardcoded UI text.
   Every visible string comes from the Go i18n dictionary via t(key). */

const state = {
  lang: 'en',
  langPreference: '',
  strings: {},
  themePref: '',
  themeEff: 'dark',
  appearance: null,
  floatAppearance: null,
  matches: [],
  platformStatuses: {},
  statusOptions: [],
  hotkeyOptions: [],
  hotkeySupported: true,
  apps: [],
  platforms: [],
  categories: [],
  icons: {},
  appDataDir: '',
  extraKeywords: [],
  ruleCount: 0,
  windows: [],
  stats: {},
  versions: {},
  activeTab: 'apps',
  contextTarget: null,
  drawerOpen: false,
  paletteOpen: false,
  paletteItems: [],
  paletteIndex: 0,
  iconTarget: null,
  suppressClickUntil: 0,
  dragging: false,
};

const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => Array.from(document.querySelectorAll(sel));

function t(key, vars) {
  let s = state.strings[key] || key;
  if (vars) {
    Object.keys(vars).forEach((k) => {
      s = s.split('{' + k + '}').join(String(vars[k]));
    });
  }
  return s;
}

function setStatus(s) { $('#status-text').textContent = s; }

function initial(name) {
  const s = (name || '?').trim();
  if (!s) return '?';
  const first = s.codePointAt(0);
  if (first > 0x2e80) return String.fromCodePoint(first);
  const parts = s.split(/[\s\-_.]+/).filter(Boolean);
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase();
  return s.slice(0, 2).toUpperCase();
}

function iconNode(item, color) {
  const data = state.icons[item.id] || item.iconData;
  if (data) {
    const img = document.createElement('img');
    img.src = data;
    img.alt = '';
    img.draggable = false;
    return img;
  }
  const ph = document.createElement('div');
  ph.className = 'placeholder';
  ph.style.background = color && /^#[0-9a-f]{6}$/i.test(color) ? color : '#4c8dff';
  ph.textContent = initial(item.name);
  return ph;
}

function isAppItem(item) {
  return state.apps.some((a) => a.id === item.id);
}

/* ------------------------------------------------------- long-press tile drag
   Win10 Start feel: 420ms hold to lift the tile out of the grid, a dashed
   placeholder holds its slot, neighbours slide aside (FLIP), release commits
   the whole group's order to Go. Tiles never leave their own grid, so a
   platform tile cannot accidentally change category. */
function collectOrder(kind) {
  const host = kind === 'apps'
    ? $('#apps-grid')
    : $('#platform-groups');
  const scope = kind === 'apps' ? [host] : Array.from(host.querySelectorAll('.grid'));
  const ids = [];
  scope.forEach((grid) => {
    if (!grid) return;
    grid.querySelectorAll('.tile[data-id]').forEach((el) => {
      if (!el.classList.contains('dragging')) ids.push(el.dataset.id);
    });
  });
  return ids;
}

let dragAbort = null; // one global escape hatch for pointer releases outside a tile
let pendingRerender = false;
function attachLongPressDrag(tile, kind) {
  let timer = null;
  let active = false;
  let ph = null;
  let grid = null;
  let pointerId = null;
  let startX = 0, startY = 0, offX = 0, offY = 0;

  const moveGhost = (x, y) => {
    tile.style.left = (x - offX) + 'px';
    tile.style.top = (y - offY) + 'px';
  };

  const slideNeighbours = (before) => {
    before.forEach(([el, a]) => {
      const b = el.getBoundingClientRect();
      const dx = a.left - b.left, dy = a.top - b.top;
      if (Math.abs(dx) < 1 && Math.abs(dy) < 1) return;
      el.style.transition = 'none';
      el.style.transform = `translate(${dx}px, ${dy}px)`;
      requestAnimationFrame(() => {
        el.style.transition = 'transform .16s ease';
        el.style.transform = '';
      });
    });
  };

  const place = (x, y) => {
    const under = document.elementFromPoint(x, y);
    const target = under && under.closest ? under.closest('.tile[data-id]') : null;
    if (!target || target === ph || target === tile || target.parentElement !== grid) return;
    const siblings = Array.from(grid.children).filter(
      (el) => el !== tile && (el.classList.contains('tile') || el.classList.contains('drag-placeholder')));
    const before = siblings.map((el) => [el, el.getBoundingClientRect()]);
    const r = target.getBoundingClientRect();
    grid.insertBefore(ph, x < r.left + r.width / 2 ? target : target.nextSibling);
    slideNeighbours(before);
  };

  const finish = () => {
    clearTimeout(timer);
    timer = null;
    if (!active) return;
    active = false;
    state.dragging = false;
    document.body.classList.remove('drag-mode');
    tile.classList.remove('dragging');
    tile.style.width = tile.style.height = tile.style.left = tile.style.top = '';
    tile.style.transform = '';
    if (ph && ph.parentNode) {
      grid.insertBefore(tile, ph);
      ph.remove();
    }
    try { tile.releasePointerCapture(pointerId); } catch (_) { /* already gone */ }
    call('SetOrder', kind, collectOrder(kind));
    state.suppressClickUntil = Date.now() + 350;
    setStatus(t('status.ready'));
    if (dragAbort === abort) dragAbort = null;
    if (pendingRerender) {
      pendingRerender = false;
      queueMicrotask(() => { renderApps(); renderPlatforms(); });
    }
  };

  const abort = () => {
    if (timer) { clearTimeout(timer); timer = null; }
    if (active) finish();
  };

  tile.addEventListener('pointerdown', (e) => {
    if (e.button !== 0 || state.dragging) return;
    pointerId = e.pointerId;
    dragAbort = abort;
    // Capture from the very first move: without this, releasing outside the
    // tile before 420ms leaves the long-press timer and drag state stuck.
    try { tile.setPointerCapture(e.pointerId); } catch (_) { /* optional */ }
    startX = e.clientX; startY = e.clientY;
    const r = tile.getBoundingClientRect();
    offX = e.clientX - r.left; offY = e.clientY - r.top;
    timer = setTimeout(() => {
      if (state.dragging) return;
      state.dragging = true;
      active = true;
      grid = tile.parentElement;
      ph = document.createElement('div');
      ph.className = 'tile drag-placeholder';
      ph.style.height = r.height + 'px';
      grid.insertBefore(ph, tile);
      tile.classList.add('dragging'); // position:fixed lifts it out of the grid flow
      tile.style.width = r.width + 'px';
      tile.style.height = r.height + 'px';
      moveGhost(startX, startY);
      document.body.classList.add('drag-mode');
      setStatus(t('tile.dragActive') + ' · ' + t('status.drag'));
      try { tile.setPointerCapture(pointerId); } catch (_) { /* optional */ }
    }, 420);
  });

  tile.addEventListener('pointermove', (e) => {
    if (!active) {
      if (timer && Math.hypot(e.clientX - startX, e.clientY - startY) > 9) {
        clearTimeout(timer);
        timer = null;
      }
      return;
    }
    moveGhost(e.clientX, e.clientY);
    place(e.clientX, e.clientY);
  });
  tile.addEventListener('pointerup', finish);
  tile.addEventListener('pointercancel', finish);
  tile.addEventListener('lostpointercapture', finish);
}

/* --------------------------------------------------------------- tile render */

function makeTile(item, opts) {
  const tile = document.createElement('div');
  tile.className = 'tile';
  tile.dataset.id = item.id;
  tile.dataset.kind = opts.kind;
  tile.tabIndex = 0;
  tile.setAttribute('role', 'button');
  tile.setAttribute('aria-label', item.name || item.id || '');
  tile.appendChild(iconNode(item, opts.color));
  const label = document.createElement('div');
  label.className = 'label';
  label.textContent = item.name;
  label.title = item.name;
  tile.appendChild(label);
  if (opts.source) {
    const src = document.createElement('div');
    src.className = 'source';
    src.textContent = opts.source;
    tile.appendChild(src);
  }
  if (opts.statusKey) {
    const badge = document.createElement('div');
    badge.className = 'badge';
    badge.textContent = t(opts.statusKey);
    tile.appendChild(badge);
  }
  const activate = () => {
    if (Date.now() < state.suppressClickUntil || state.dragging) return;
    opts.onClick();
  };
  tile.addEventListener('click', activate);
  tile.addEventListener('keydown', (e) => {
    if (e.target !== tile) return;
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      activate();
    } else if (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) {
      e.preventDefault();
      if (state.dragging) return;
      const r = tile.getBoundingClientRect();
      showContextMenu(r.left + 12, r.top + 12, opts.menu || []);
    }
  });
  tile.addEventListener('contextmenu', (e) => {
    e.preventDefault();
    if (state.dragging) return;
    showContextMenu(e.clientX, e.clientY, opts.menu || []);
  });
  attachLongPressDrag(tile, opts.kind);
  return tile;
}

function addTile(labelKey, handler) {
  const tile = document.createElement('div');
  tile.className = 'tile add-tile';
  tile.tabIndex = 0;
  tile.setAttribute('role', 'button');
  tile.setAttribute('aria-label', t(labelKey));
  const plus = document.createElement('div');
  plus.className = 'plus';
  plus.textContent = '＋';
  tile.appendChild(plus);
  const label = document.createElement('div');
  label.className = 'label';
  label.dataset.i18n = labelKey;
  label.textContent = t(labelKey);
  tile.appendChild(label);
  tile.addEventListener('click', handler);
  tile.addEventListener('keydown', (e) => {
    if (e.target !== tile) return;
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      handler();
    }
  });
  return tile;
}

function renderApps() {
  // A full DOM rebuild mid-drag would release pointer capture and persist the
  // pre-drag order. Wait until finish() has committed the new order.
  if (state.dragging) { pendingRerender = true; return; }
  const grid = $('#apps-grid');
  grid.innerHTML = '';
  $('#apps-empty').classList.toggle('hidden', state.apps.length > 0);
  state.apps.forEach((a) => {
    grid.appendChild(makeTile(a, {
      kind: 'apps',
      source: a.source,
      onClick: () => call('Launch', a.id),
      menu: [
        { key: 'menu.open', fn: () => call('Launch', a.id) },
        { key: 'menu.customIcon', fn: () => openIconDialog(a, null) },
        { key: 'menu.rename', fn: () => promptRename(a.id, a.name) },
        { key: 'menu.reveal', fn: () => call('Reveal', a.id) },
        { sep: true },
        { key: a.isManual ? 'menu.remove' : 'menu.hide', danger: true, fn: () => call('Remove', a.id) },
      ],
    }));
  });
  grid.appendChild(addTile('apps.add', () => call('AddFiles')));
}

function renderPlatforms() {
  if (state.dragging) { pendingRerender = true; return; }
  const host = $('#platform-groups');
  host.innerHTML = '';
  state.categories.forEach((cat) => {
    // state.platforms already carries the user's drag order; filter keeps it.
    const list = state.platforms.filter((p) => p.category === cat);
    if (!list.length) return;
    const h = document.createElement('div');
    h.className = 'group-title';
    h.textContent = t('category.' + cat);
    host.appendChild(h);
    const grid = document.createElement('div');
    grid.className = 'grid';
    list.forEach((p) => {
      grid.appendChild(makeTile(p, {
        kind: 'platforms',
        color: p.color,
        statusKey: p.statusKey,
        onClick: () => call('OpenPlatform', p.id),
        menu: [
          { key: 'menu.openInternal', fn: () => call('OpenPlatform', p.id) },
          { key: 'menu.openExternal', fn: () => call('OpenPlatformExternal', p.id) },
          { key: 'menu.customIcon', fn: () => openIconDialog(p, p.color) },
          { key: 'platforms.customUrl', fn: () => promptPlatformURL(p) },
          { sep: true },
          { key: 'menu.rename', fn: () => promptRename(p.id, p.name) },
          { key: 'menu.remove', danger: true, fn: () => call('Remove', p.id) },
        ],
      }));
    });
    host.appendChild(grid);
  });
  const addGrid = document.createElement('div');
  addGrid.className = 'grid';
  addGrid.appendChild(addTile('platforms.add', () => promptAddPlatform()));
  host.appendChild(addGrid);
}

function updateCounts() {
  const manual = state.apps.filter((a) => a.isManual).length;
  $('#counts').textContent = t('apps.count', { n: state.apps.length, m: manual })
    + ' · ' + t('platforms.count', { n: state.platforms.length });
  $('#btn-windows').textContent = t('status.windows', { n: state.windows.length });
}

function applyI18n() {
  $$('[data-i18n]').forEach((el) => { el.textContent = t(el.dataset.i18n); });
  $$('[data-i18n-title]').forEach((el) => { el.title = t(el.dataset.i18nTitle); });
  document.documentElement.lang = state.lang;
  document.title = t('app.title');
  $('#settings-data-dir').textContent = t('settings.dataDir', { path: state.appDataDir });
  $('#drawer-search-hint').textContent = t('search.hint');
  $('#keyword-input').placeholder = t('drawer.rules.placeholder');
  $('#palette-input').placeholder = t('search.placeholder');
  $('#drawer-version').textContent = t('drawer.about.version', {
    version: state.versions.version || '0.2.0',
    go: state.versions.goVersion || '—',
    wails: state.versions.wailsVersion || 'v2',
  });
  renderStats();
  renderKeywords();
  renderWindows();
  renderIconDialog();
  if (state.paletteOpen) renderPaletteResults();
  $('#lang-select').value = state.langPreference || '';
  $('#theme-select').value = state.themePref;
  renderMaterialOptions();
  if (state.floatAppearance) renderFloatOptions();
  renderFloatTileOptions(); // translated group/auto labels survive a language switch
  updateCounts(); // overwrites the {n} template left by data-i18n on #btn-windows
}

function renderAll() {
  applyI18n();
  renderApps();
  renderPlatforms();
}

/* ------------------------------------------------------------ context / modal */

function showContextMenu(x, y, items) {
  const menu = $('#context-menu');
  menu.innerHTML = '';
  items.forEach((it) => {
    if (it.sep) {
      menu.appendChild(document.createElement('hr'));
      return;
    }
    const b = document.createElement('button');
    b.textContent = t(it.key);
    if (it.danger) b.className = 'danger';
    b.addEventListener('click', () => { menu.classList.add('hidden'); it.fn(); });
    menu.appendChild(b);
  });
  menu.style.left = Math.min(x, window.innerWidth - 210) + 'px';
  menu.style.top = Math.min(y, window.innerHeight - 240) + 'px';
  menu.classList.remove('hidden');
}

function closeModal() {
  $('#modal-layer').classList.add('hidden');
  $('#modal-layer').innerHTML = '';
}

function showModal(titleKey, fields, hintKey, onSubmit) {
  const layer = $('#modal-layer');
  layer.innerHTML = '';
  const idPrefix = 'modal-field-' + (++modalSeq) + '-';
  const box = document.createElement('div');
  box.className = 'modal';
  box.setAttribute('role', 'dialog');
  box.setAttribute('aria-modal', 'true');
  box.setAttribute('aria-label', t(titleKey));
  const h = document.createElement('h3');
  h.textContent = t(titleKey);
  box.appendChild(h);
  const inputs = [];
  fields.forEach((f, idx) => {
    const label = document.createElement('label');
    label.textContent = t(f.label);
    label.htmlFor = idPrefix + idx;
    box.appendChild(label);
    const input = document.createElement('input');
    input.id = idPrefix + idx;
    input.type = 'text';
    input.value = f.value || '';
    input.placeholder = f.placeholder ? t(f.placeholder) : '';
    box.appendChild(input);
    inputs.push(input);
  });
  if (hintKey) {
    const note = document.createElement('p');
    note.className = 'note';
    note.textContent = t(hintKey);
    box.appendChild(note);
  }
  const actions = document.createElement('div');
  actions.className = 'modal-actions';
  const cancel = document.createElement('button');
  cancel.className = 'tool';
  cancel.textContent = t('dialog.cancel');
  cancel.addEventListener('click', closeModal);
  const ok = document.createElement('button');
  ok.className = 'tool';
  ok.textContent = t('dialog.ok');
  let submitting = false;
  const submit = () => {
    if (submitting) return;
    submitting = true;
    Promise.resolve()
      .then(() => onSubmit(inputs.map((i) => i.value)))
      .then(() => { submitting = false; closeModal(); },
        () => { submitting = false; }); // keep the modal open on validation errors
  };
  ok.addEventListener('click', submit);
  actions.appendChild(cancel);
  actions.appendChild(ok);
  box.appendChild(actions);
  layer.appendChild(box);
  layer.classList.remove('hidden');
  if (inputs[0]) { inputs[0].focus(); inputs[0].select(); }
  box.addEventListener('keydown', (e) => {
    // Only an Enter on a text field submits; Enter on Cancel/OK keeps the
    // browser's native button activation. Ignore IME composition confirms.
    if (e.key === 'Enter' && !e.isComposing && e.target && e.target.tagName === 'INPUT') {
      e.preventDefault();
      submit();
    }
    if (e.key === 'Escape') {
      e.stopPropagation(); // do not also close the settings drawer
      closeModal();
    }
  });
}

let modalSeq = 0;

function promptRename(id, current) {
  showModal('dialog.rename.title',
    [{ label: 'dialog.rename.label', value: current }],
    null,
    (v) => callStrict('Rename', id, v[0]));
}

function promptPlatformURL(p) {
  showModal('platforms.customUrl',
    [{ label: 'dialog.addPlatform.url', value: p.url }],
    'dialog.addPlatform.hint',
    (v) => callStrict('SetPlatformURL', p.id, v[0]));
}

function promptAddPlatform() {
  showModal('dialog.addPlatform.title',
    [
      { label: 'dialog.addPlatform.name' },
      { label: 'dialog.addPlatform.url', value: 'https://' },
      { label: 'dialog.addPlatform.color', value: '#4C8DFF' },
    ],
    'dialog.addPlatform.hint',
    (v) => callStrict('AddPlatform', v[0], v[1], v[2]));
}

/* ------------------------------------------------------ custom icon dialog */

function openIconDialog(item, color) {
  $('#context-menu').classList.add('hidden');
  state.iconTarget = { item: Object.assign({}, item), color: color || null };
  renderIconDialog();
  $('#icon-layer').classList.remove('hidden');
}

function closeIconDialog() {
  state.iconTarget = null;
  $('#icon-layer').classList.add('hidden');
}

function renderIconDialog() {
  const d = state.iconTarget;
  if (!d) return;
  $('#icon-title').textContent = t('icon.title', { name: d.item.name });
  const app = isAppItem(d.item);
  $('#icon-official').textContent = t(app ? 'icon.officialApp' : 'icon.official');
  $('#icon-official-hint').textContent = t(app ? 'icon.officialAppHint' : 'icon.officialHint');
  const prev = $('#icon-preview');
  prev.innerHTML = '';
  prev.appendChild(iconNode(d.item, d.color));
}

async function chooseOfficialIcon() {
  const d = state.iconTarget;
  if (!d) return;
  const u = await call('FetchOfficialIcon', d.item.id);
  if (!u) { setStatus(t('icon.officialFailed')); return; }
  state.icons[d.item.id] = u;
  d.item.iconData = u;
  renderIconDialog();
}

async function chooseLocalIcon() {
  const d = state.iconTarget;
  if (!d) return;
  const u = await call('PickIconFile', d.item.id);
  if (!u) return; // cancelled or invalid: Go already reported the reason
  state.icons[d.item.id] = u;
  d.item.iconData = u;
  renderIconDialog();
}

async function resetIcon() {
  const d = state.iconTarget;
  if (!d) return;
  if (await call('ClearCustomIcon', d.item.id) === undefined) return;
  delete state.icons[d.item.id];
  d.item.iconData = '';
  renderIconDialog();
}

/* -------------------------------------------------- D1 match explanations */
async function refreshMatches() {
  const m = await call('GetMatchReasons');
  state.matches = m || [];
  renderMatches();
}
function renderMatches() {
  const host = $('#drawer-matches');
  if (!host) return;
  host.innerHTML = '';
  if (!state.matches.length) {
    const p = document.createElement('p');
    p.className = 'note';
    p.textContent = t('drawer.matches.empty');
    host.appendChild(p);
    return;
  }
  for (const m of state.matches) {
    const row = document.createElement('div');
    row.className = 'match-row';
    const name = document.createElement('span');
    name.className = 'match-name';
    name.textContent = m.name;
    const detail = document.createElement('span');
    detail.className = 'match-detail';
    detail.textContent = m.manual
      ? t('match.field.manual')
      : (m.keyword ? t('match.keyword') + m.keyword + ' · ' : '') + t('match.field') + t(m.fieldKey || 'match.field.none');
    row.appendChild(name); row.appendChild(detail);
    host.appendChild(row);
  }
}

/* ------------------------------------------------------- F2 global hotkey */
function renderHotkeyOptions(current) {
  const sel = $('#hotkey-combo');
  if (!sel) return;
  sel.innerHTML = '';
  state.hotkeyOptions.forEach((k) => {
    const o = document.createElement('option');
    o.value = k;
    o.textContent = t('hotkey.' + k);
    sel.appendChild(o);
  });
  if (current) sel.value = current;
  sel.disabled = !state.hotkeySupported;
  const note = $('#hotkey-unsupported');
  if (note) note.hidden = state.hotkeySupported;
}
async function refreshComposition() {
  const ok = await call('GetBackdropCapable');
  const note = $('#composited-note');
  if (note) note.textContent = t(ok === false ? 'settings.compositedOff' : 'settings.compositedOn');
}

async function refreshHotkey() {
  const [current, options, ok] = await Promise.all([
    call('GetHotkey'), call('HotkeyOptions'), call('HotkeySupported'),
  ]);
  state.hotkeyOptions = options && options.length ? options : ['none', 'alt+space'];
  state.hotkeySupported = ok !== false;
  renderHotkeyOptions(current || 'none');
}

/* ------------------------------------------------------ D2 local badges */
async function refreshBadges() {
  const [statuses, options] = await Promise.all([
    call('GetPlatformStatuses'), call('StatusOptions'),
  ]);
  state.platformStatuses = statuses || {};
  state.statusOptions = options || [''];
  renderBadgeForm();
}
function renderBadgeForm() {
  const plat = $('#badge-platform'), stateSel = $('#badge-state');
  if (!plat || !stateSel) return;
  const keep = plat.value;
  plat.innerHTML = '';
  (state.platforms || []).forEach((p) => {
    const o = document.createElement('option');
    o.value = p.id; o.textContent = p.name;
    plat.appendChild(o);
  });
  if (keep && Array.from(plat.options).some((o) => o.value === keep)) plat.value = keep;
  stateSel.innerHTML = '';
  state.statusOptions.forEach((k) => {
    const o = document.createElement('option');
    o.value = k;
    o.textContent = k ? t(k) : t('badge.none');
    stateSel.appendChild(o);
  });
  syncBadgeState();
}
function syncBadgeState() {
  const sel = $('#badge-state');
  if (sel) sel.value = state.platformStatuses[$('#badge-platform').value] || '';
}
function saveBadge() {
  const id = $('#badge-platform').value;
  const key = $('#badge-state').value;
  call('SetPlatformStatus', id, key).then(refreshBadges);
}

/* ------------------------------------------------------------ settings drawer */

function openDrawer() {
  state.drawerOpen = true;
  $('#drawer').classList.remove('hidden');
  $('#drawer-overlay').classList.remove('hidden');
  $('#drawer').setAttribute('aria-hidden', 'false');
  refreshWindows();
  renderStats();
  refreshMatches();
  refreshBadges();
  refreshHotkey();
  refreshFloatPosition();
}

function closeDrawer() {
  state.drawerOpen = false;
  $('#drawer').classList.add('hidden');
  $('#drawer-overlay').classList.add('hidden');
  $('#drawer').setAttribute('aria-hidden', 'true');
}

async function refreshWindows() {
  const w = await call('GetWindows');
  state.windows = w || [];
  renderWindows();
  updateCounts();
}

function renderWindows() {
  const host = $('#drawer-windows');
  if (!host) return;
  host.innerHTML = '';
  if (!state.windows.length) {
    const p = document.createElement('p');
    p.className = 'note';
    p.textContent = t('drawer.windows.empty');
    host.appendChild(p);
    return;
  }
  state.windows.forEach((w) => {
    const local = state.platforms.find((p) => p.id === w.id);
    const row = document.createElement('div');
    row.className = 'window-row';
    const name = document.createElement('span');
    name.className = 'wname';
    name.textContent = local ? local.name : w.name;
    name.title = w.url;
    row.appendChild(name);
    const focus = document.createElement('button');
    focus.className = 'tool';
    focus.textContent = t('drawer.windows.focus');
    focus.addEventListener('click', () => call('FocusWindow', w.id));
    const ext = document.createElement('button');
    ext.className = 'tool';
    ext.textContent = '↗';
    ext.title = t('drawer.windows.openExternal');
    ext.addEventListener('click', () => call('OpenPlatformExternal', w.id));
    if (!w.url) ext.classList.add('hidden'); // mini window has no external URL
    const close = document.createElement('button');
    close.className = 'tool';
    close.textContent = t('drawer.windows.close');
    close.addEventListener('click', () => call('CloseWindow', w.id));
    row.appendChild(focus);
    row.appendChild(ext);
    row.appendChild(close);
    host.appendChild(row);
  });
}

function renderStats() {
  const s = state.stats || {};
  const el = $('#drawer-rule-stats');
  if (el) {
    el.textContent = t('drawer.rules.stats', { n: s.scanned || 0, ms: s.lastScanMs || 0 })
      + ' · ' + t('drawer.rules.builtin', { n: state.ruleCount || 0 })
      + ' · ' + t('drawer.rules.user', { n: state.extraKeywords.length });
  }
  const srcEl = $('#drawer-rule-sources');
  if (srcEl) {
    const src = s.sources || {};
    const parts = Object.keys(src).sort().map((k) => k + ' ' + src[k]);
    srcEl.textContent = t('drawer.rules.sources', {
      sources: parts.length ? parts.join(' · ') : '—',
    });
  }
}

function renderKeywords() {
  const host = $('#drawer-keywords');
  if (!host) return;
  host.innerHTML = '';
  state.extraKeywords.forEach((k) => {
    const chip = document.createElement('span');
    chip.className = 'chip';
    chip.appendChild(document.createTextNode(k));
    const x = document.createElement('button');
    x.type = 'button';
    x.textContent = '×';
    x.title = t('drawer.rules.remove');
    x.addEventListener('click', () => {
      state.extraKeywords = state.extraKeywords.filter((v) => v !== k);
      call('SetExtraKeywords', state.extraKeywords);
      renderKeywords();
      renderStats();
    });
    chip.appendChild(x);
    host.appendChild(chip);
  });
}

function addKeyword() {
  const input = $('#keyword-input');
  const v = input.value.trim().toLowerCase();
  if (!v || v.length > 64 || state.extraKeywords.includes(v)) { input.value = ''; return; }
  state.extraKeywords = state.extraKeywords.concat([v]);
  input.value = '';
  call('SetExtraKeywords', state.extraKeywords);
  renderKeywords();
  renderStats();
}

async function copyDiagnostics() {
  const d = await call('Diagnostics');
  if (!d) return;
  try {
    await navigator.clipboard.writeText(JSON.stringify(d, null, 2));
    setStatus(t('drawer.data.copied'));
  } catch (_) {
    setStatus(t('drawer.data.diagFailed'));
  }
}

/* ------------------------------------------------------------- command palette */

function paletteCandidates() {
  const q = $('#palette-input').value.trim().toLowerCase();
  const all = []
    .concat(state.apps.map((a) => Object.assign({ _kind: 'apps' }, a)))
    .concat(state.platforms.map((p) => Object.assign({ _kind: 'platforms' }, p)));
  return all.filter((x) => !q
    || (x.name || '').toLowerCase().includes(q)
    || (x.id || '').toLowerCase().includes(q)).slice(0, 60);
}

function openPalette() {
  state.paletteOpen = true;
  state.paletteIndex = 0;
  $('#palette').classList.remove('hidden');
  $('#palette-input').value = '';
  renderPaletteResults();
  $('#palette-input').focus();
}

function closePalette() {
  state.paletteOpen = false;
  $('#palette').classList.add('hidden');
}

function renderPaletteResults() {
  const host = $('#palette-results');
  state.paletteItems = paletteCandidates();
  if (state.paletteIndex >= state.paletteItems.length) state.paletteIndex = 0;
  host.innerHTML = '';
  if (!state.paletteItems.length) {
    const e = document.createElement('div');
    e.className = 'palette-empty';
    e.textContent = t('search.empty');
    host.appendChild(e);
    return;
  }
  let group = '';
  state.paletteItems.forEach((item, idx) => {
    if (item._kind !== group) {
      group = item._kind;
      const g = document.createElement('div');
      g.className = 'palette-group';
      g.textContent = t(group === 'apps' ? 'search.apps' : 'search.platforms');
      host.appendChild(g);
    }
    const row = document.createElement('div');
    row.className = 'palette-item' + (idx === state.paletteIndex ? ' active' : '');
    row.appendChild(iconNode(item, item.color));
    const n = document.createElement('span');
    n.className = 'pname';
    n.textContent = item.name;
    row.appendChild(n);
    const k = document.createElement('span');
    k.className = 'pkind';
    k.textContent = t(group === 'apps' ? 'tab.apps' : 'tab.platforms');
    row.appendChild(k);
    row.addEventListener('click', () => runPaletteItem(idx));
    row.addEventListener('mouseenter', () => {
      state.paletteIndex = idx;
      // Move the highlight with the pointer so Enter activates what the user
      // is actually hovering.
      host.querySelectorAll('.palette-item').forEach((el, i) => {
        el.classList.toggle('active', i === idx);
      });
    });
    host.appendChild(row);
  });
}

function scrollPaletteActive() {
  const active = document.querySelector('#palette-results .palette-item.active');
  if (active && active.scrollIntoView) active.scrollIntoView({ block: 'nearest' });
}

function runPaletteItem(idx) {
  const item = state.paletteItems[idx];
  if (!item) return;
  closePalette();
  call(item._kind === 'apps' ? 'Launch' : 'OpenPlatform', item.id);
}

/* --------------------------------------------------------------- appearance */

function systemDark() {
  return !!(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
}
function effectiveFor(pref) {
  if (pref === 'dark' || pref === 'light') return pref;
  return systemDark() ? 'dark' : 'light';
}

/* The material presets and all their numbers come from Go on every change.
   The frontend never owns a second copy of the palette. */
function specFor(key) {
  const list = (state.appearance && state.appearance.materials) || [];
  for (const m of list) if (m.key === key) return m;
  return null;
}
function renderMaterialOptions() {
  const sel = $('#material-select');
  if (!sel || !state.appearance) return;
  sel.innerHTML = '';
  (state.appearance.materials || []).forEach((m) => {
    const o = document.createElement('option');
    o.value = m.key;
    o.textContent = t(m.nameKey);
    sel.appendChild(o);
  });
  sel.value = state.appearance.selected;
}
function clamp01(v) { return Math.max(0, Math.min(1, Number(v) || 0)); }

/* ---------------------------------------------------------- appearance vars
   One resolver, two scopes. "main" writes to <html>; "float" writes only to
   its own preview element, so the independent floating-window look can never
   leak into the workbench CSS. */
const FOLLOW_VALUE = '__follow__';

function appearanceVars(d) {
  const base = specFor(d.selected) || {};
  const sp = Object.assign({}, base, { alpha: d.alpha });
  // Light/dark is the other axis: an "auto" preset (solid) follows
  // the resolved effective theme and derives its dark plate from the same
  // combination rule, not from a second hard-coded palette.
  const dark = d.effective === 'dark';
  const auto = sp.theme === 'auto';
  const tint = (auto && dark) ? [20, 22, 28] : (sp.tint || [255, 255, 255]);
  const hair = (auto && dark) ? .10 : (sp.hair || 0);
  const hair2 = (auto && dark) ? .06 : (sp.hair2 || 0);
  const shadow = (auto && dark) ? clamp01((sp.shadow || 0) * 2.8) : (sp.shadow || 0);
  // The CSS-layer frosted look is self-contained: backdrop-filter blurs the
  // gradients painted behind the tiles, and that works on EVERY WebView2
  // build. Only true desktop see-through needs OS window composition, which
  // is what `composited` now honestly reports (see appearanceState). Never
  // kill the blur or force the plate opaque just because the OS build cannot
   // composite — that made all presets look identical and unblurred.
  const composited = d.composited !== false;
  const plate = clamp01(sp.alpha);
  const plateRGBA = (a) => `rgba(${tint[0]},${tint[1]},${tint[2]},${a})`;
  const cardRGBA = (a) => dark ? `rgba(255,255,255,${a})` : plateRGBA(a);
  const white = (a) => `rgba(255,255,255,${clamp01(a)})`;
  const tile = clamp01((auto && dark) ? .10 : (sp.tile != null ? sp.tile : plate + .16));
  return { sp, dark, composited, vars: {
    '--glass-bg': plateRGBA(plate),
    '--glass-surface': plateRGBA(clamp01(plate + (dark ? .14 : .20))),
    '--glass-card': cardRGBA(tile),
    '--glass-card-hover': cardRGBA(clamp01(tile + .10)),
    '--glass-border': white(hair),
    '--glass-hair': white(hair),
    '--glass-hair2': white(hair2),
    '--glass-shadow-color': `rgba(0,0,0,${clamp01(shadow)})`,
    '--glass-shadow': `0 12px 40px rgba(0,0,0,${clamp01(shadow)})`,
    '--glass-blur': `${sp.blur || 0}px`,
    '--glass-sat': String(sp.sat || 1),
    '--glass-grain': String(clamp01(sp.grain)),
    '--glass-grain-fallback': composited ? 'none' : (dark
      ? 'linear-gradient(135deg, rgba(255,255,255,.06), rgba(255,255,255,0) 42%, rgba(255,255,255,.03))'
      : 'linear-gradient(135deg, rgba(255,255,255,.30), rgba(255,255,255,0) 42%, rgba(16,24,40,.035))'),
    '--glass-text': dark ? '#eef1f6' : '#1c2028',
    '--glass-muted': dark ? '#a8b0c0' : '#5b6472',
  } };
}
function applyVars(style, vars) {
  Object.keys(vars).forEach((k) => style.setProperty(k, vars[k]));
}

/* --------------------------------------------------------- float scope UI */
function renderFloatOptions() {
  const sel = $('#float-material-select');
  if (!sel || !state.floatAppearance) return;
  sel.innerHTML = '';
  const first = document.createElement('option');
  first.value = FOLLOW_VALUE;
  first.textContent = t('settings.floatFollowOption');
  sel.appendChild(first);
  (state.floatAppearance.materials || []).forEach((m) => {
    const o = document.createElement('option');
    o.value = m.key;
    o.textContent = t(m.nameKey);
    sel.appendChild(o);
  });
  const cur = state.floatAppearance;
  sel.value = cur.follows ? FOLLOW_VALUE : cur.selected;
}
function paintFloatAppearance(d) {
  if (!d) return;
  state.floatAppearance = d;
  const { sp, vars } = appearanceVars(d);
  const preview = $('#float-preview');
  if (preview) {
    applyVars(preview.style, vars);
    preview.dataset.frosted = sp.frosted ? 'true' : 'false';
    preview.dataset.theme = d.effective;
  }
  const sel = $('#float-material-select');
  if (sel && sel.options.length === 0) renderFloatOptions();
  if (sel) sel.value = d.follows ? FOLLOW_VALUE : d.selected;
  const follow = $('#float-follow');
  if (follow) follow.checked = d.follows;
  const slider = $('#float-glass-alpha');
  if (slider) {
    slider.value = String(Math.round(d.alpha * 100));
    slider.disabled = d.follows;
  }
  const show = $('.float-alpha-row');
  if (show) show.classList.toggle('disabled', d.follows);
  const val = $('#float-glass-alpha-value');
  if (val) val.textContent = Number(d.alpha).toFixed(2);
}
function previewFloatAlpha(a) {
  if (!state.floatAppearance) return;
  paintFloatAppearance(Object.assign({}, state.floatAppearance, { alpha: a }));
}
function commitFloatAppearance(key, alpha) {
  call('SetFloatAppearance', key, alpha, effectiveFor(state.themePref));
}

/* ------------------------------------------- float content & position UI
   The mini window has no title bar and cannot be dragged any more, so the
   four launch buttons and its top-left corner are picked here instead. */
const FLOAT_TILE_SLOTS = 4;

function floatTileSelects() {
  const out = [];
  for (let i = 1; i <= FLOAT_TILE_SLOTS; i++) {
    const sel = $('#float-tile-' + i);
    if (sel) out.push(sel);
  }
  return out;
}

/* Rebuild all four pickers from state.apps + state.platforms. `keep` is an
   optional array of tile ids (one per slot); when omitted the current DOM
   selection is preserved, same as renderBadgeForm. */
function renderFloatTileOptions(keep) {
  const selects = floatTileSelects();
  if (!selects.length) return;
  selects.forEach((sel, idx) => {
    const current = keep ? (keep[idx] || '') : (sel.value || '');
    sel.innerHTML = '';
    const auto = document.createElement('option');
    auto.value = '';
    auto.textContent = t('settings.floatTilesAuto');
    sel.appendChild(auto);
    const addGroup = (labelKey, items) => {
      if (!items || !items.length) return;
      const group = document.createElement('optgroup');
      group.label = t(labelKey);
      items.forEach((item) => {
        const o = document.createElement('option');
        o.value = item.id;
        o.textContent = item.name || item.id;
        group.appendChild(o);
      });
      sel.appendChild(group);
    };
    addGroup('tab.apps', state.apps || []);
    addGroup('tab.platforms', state.platforms || []);
    if (current && Array.from(sel.options).some((o) => o.value === current)) sel.value = current;
    else sel.value = '';
  });
}

async function refreshFloatTiles() {
  const ids = await call('GetFloatTiles');
  if (Array.isArray(ids)) renderFloatTileOptions(ids);
  else renderFloatTileOptions(); // Go refused: keep whatever is on screen
}

function fillFloatPosition(pos) {
  if (!pos) return;
  const coord = (v) => {
    const n = Math.trunc(Number(v));
    return Number.isFinite(n) && n > 0 ? n : 0;
  };
  const x = $('#float-pos-x'), y = $('#float-pos-y');
  if (x) x.value = String(coord(pos.x));
  if (y) y.value = String(coord(pos.y));
}

async function refreshFloatPosition() {
  fillFloatPosition(await call('GetFloatPosition'));
}

function commitFloatTiles() {
  const ids = floatTileSelects().map((s) => s.value).filter((v) => v !== '');
  call('SetFloatTiles', ids).then(() => refreshFloatTiles());
}

function floatCoordOf(el) {
  const n = Math.trunc(Number(el.value));
  return Number.isFinite(n) && n > 0 ? n : 0; // non-numeric or negative -> 0
}

function commitFloatPosition() {
  const x = $('#float-pos-x'), y = $('#float-pos-y');
  if (!x || !y) return;
  call('SetFloatPosition', floatCoordOf(x), floatCoordOf(y))
    .then(() => refreshFloatPosition()); // Go is authoritative: read it back
}

/* --------------------------------------------------------- main scope UI */
function paintAppearance(d) {
  if (!d) return;
  if (d.scope === 'float') { paintFloatAppearance(d); return; }
  state.appearance = d;
  const { sp, vars, composited } = appearanceVars(d);
  applyVars(document.documentElement.style, vars);
  document.documentElement.dataset.composited = composited ? 'true' : 'false';
  document.documentElement.dataset.material = d.selected;
  document.documentElement.dataset.frosted = sp.frosted ? 'true' : 'false';
  const sel = $('#material-select');
  if (sel && sel.options.length === 0) renderMaterialOptions();
  if (sel) sel.value = d.selected;
  const slider = $('#glass-alpha');
  if (slider) slider.value = String(Math.round(d.alpha * 100));
  const val = $('#glass-alpha-value');
  if (val) val.textContent = Number(d.alpha).toFixed(2);
  paintTheme(state.themePref, d.effective);
}

/* Dragging the slider repaints instantly without a single config write. */
function previewAlpha(a) {
  if (!state.appearance) return;
  paintAppearance(Object.assign({}, state.appearance, { alpha: a }));
}
function commitAppearance(key, alpha) {
  call('SetAppearance', key, alpha, effectiveFor(state.themePref));
}

function paintTheme(pref, eff) {
  state.themePref = pref || '';
  state.themeEff = eff || effectiveFor(state.themePref);
  document.documentElement.dataset.theme = state.themeEff;
  $('#theme-select').value = state.themePref;
  $('#btn-quick-theme').textContent = state.themeEff === 'dark' ? '☀' : '☾';
}
function applyTheme(pref, eff) {
  paintTheme(pref, eff);
  call('SetTheme', state.themePref, eff);
}
function quickToggleTheme() {
  const next = state.themeEff === 'dark' ? 'light' : 'dark';
  const sp = specFor(state.appearance && state.appearance.selected);
  // Presets that lock light/dark must yield, or the ☾/☀ button looks broken.
  if (sp && (sp.theme === 'dark' || sp.theme === 'light')) {
    commitAppearance('solid', state.appearance.alphaOverride || 0);
  }
  applyTheme(next, next); // an explicit choice, no longer following the OS
}

/* ------------------------------------------------------------- click wiggle
   One delegated capture-phase listener covers every control, including tiles
   rebuilt by renderApps / renderPlatforms. The icon (not the frame) sways for
   two beats; suppressed clicks from long-press drag never animate. */
function wiggleIcon(el) {
  if (!el) return;
  if (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  el.classList.remove('wiggle');
  void el.offsetWidth; // force a restart when the same control is clicked twice
  el.classList.add('wiggle');
  const done = () => {
    el.classList.remove('wiggle');
    el.removeEventListener('animationend', done);
  };
  el.addEventListener('animationend', done);
}
function wiggleTarget(from) {
  if (!from || !from.closest) return null;
  const host = from.closest('.tile, .tool, .status-btn, .tab, .icon-btn, .palette-row, .context-menu button');
  if (!host) return null;
  if (host.classList.contains('tile')) {
    return host.querySelector('img, .placeholder, .plus');
  }
  return host; // status-bar glyphs and icon buttons are themselves the symbol
}
document.addEventListener('click', (e) => {
  if (Date.now() < state.suppressClickUntil || state.dragging) return;
  wiggleIcon(wiggleTarget(e.target));
}, true);

/* ------------------------------------------------------------------ bindings */

async function invoke(method, ...args) {
  const api = window.go && window.go.main && window.go.main.App;
  if (!api || typeof api[method] !== 'function') throw new Error('binding not ready');
  return await api[method](...args);
}

function errorText(e) {
  return (e && e.message) ? e.message : String(e);
}

async function call(method, ...args) {
  try {
    return await invoke(method, ...args);
  } catch (e) {
    setStatus(errorText(e));
    return undefined;
  }
}

// Same as call(), but rejects after reporting the error. Used where the
// caller must keep UI state (a modal, a select) unchanged until Go succeeds.
async function callStrict(method, ...args) {
  try {
    return await invoke(method, ...args);
  } catch (e) {
    setStatus(errorText(e));
    throw e;
  }
}

function switchTab(name) {
  state.activeTab = name;
  $$('.tab').forEach((b) => b.classList.toggle('active', b.dataset.tab === name));
  $$('.panel').forEach((p) => p.classList.toggle('active', p.id === 'panel-' + name));
}

function bindUI() {
  $$('.tab').forEach((b) => b.addEventListener('click', () => switchTab(b.dataset.tab)));
  $('#win-min').addEventListener('click', () => window.runtime.WindowMinimise());
  $('#win-close').addEventListener('click', () => window.runtime.Quit());
  $('#btn-add-apps').addEventListener('click', () => call('AddFiles'));
  $('#btn-rescan').addEventListener('click', () => call('Rescan'));
  $('#btn-restore').addEventListener('click', () => call('RestoreHidden'));
  $('#btn-datadir').addEventListener('click', () => call('OpenDataDir'));
  $('#btn-add-platform').addEventListener('click', promptAddPlatform);
  $('#btn-reload-platforms').addEventListener('click', () => call('ReloadPlatforms'));

  $('#btn-settings').addEventListener('click', () => state.drawerOpen ? closeDrawer() : openDrawer());
  $('#drawer-close').addEventListener('click', closeDrawer);
  $('#drawer-overlay').addEventListener('click', closeDrawer);
  $('#btn-quick-theme').addEventListener('click', quickToggleTheme);
  $('#btn-search').addEventListener('click', openPalette);
  $('#btn-open-search').addEventListener('click', openPalette);
  $('#btn-windows').addEventListener('click', openDrawer);

  $('#lang-select').addEventListener('change', (e) => {
    const previous = state.langPreference;
    const next = e.target.value;
    state.langPreference = next;
    callStrict('SetLang', next).then(() => {}, () => {
      // Failed to persist/apply: restore the authoritative preference.
      state.langPreference = previous;
      $('#lang-select').value = previous || '';
    });
  });
  $('#theme-select').addEventListener('change', (e) => {
    applyTheme(e.target.value, effectiveFor(e.target.value));
  });
  $('#material-select').addEventListener('change', (e) => {
    // Send the stored override (0 = use the new preset's own default), never
    // the previous preset's resolved alpha.
    commitAppearance(e.target.value, state.appearance ? (state.appearance.alphaOverride || 0) : 0);
  });
  $('#glass-alpha').addEventListener('input', (e) => {
    previewAlpha(Number(e.target.value) / 100);
  });
  $('#glass-alpha').addEventListener('change', (e) => {
    const a = Number(e.target.value) / 100;
    previewAlpha(a);
    commitAppearance(state.appearance ? state.appearance.selected : 'solid', a);
  });
  $('#hotkey-combo').addEventListener('change', (e) => {
    call('SetHotkey', e.target.value).then(() => call('GetHotkey')).then((v) => {
      if (v !== undefined) renderHotkeyOptions(v); // revert if registration failed
    });
  });
  $('#btn-toggle-float').addEventListener('click', () => call('ToggleFloat'));
  $('#float-auto-show').addEventListener('change', (e) => {
    call('SetFloatAutoShow', e.target.checked).then(() => {
      call('GetFloatAutoShow').then((v) => { if (v !== undefined) e.target.checked = v; });
    });
  });
  $('#auto-start').addEventListener('change', (e) => {
    call('SetAutoStart', e.target.checked).then(() => {
      // The OS is authoritative: revert the checkbox if the write failed.
      call('GetAutoStart').then((v) => { if (v !== undefined) e.target.checked = v; });
    });
  });
  $('#popup-over-fullscreen').addEventListener('change', (e) => {
    // The checkbox means "keep quiet"; Go stores the opposite (pop up over full-screen).
    call('SetPopupOverFullscreen', !e.target.checked).then(() => {
      call('GetPopupOverFullscreen').then((v) => { if (v !== undefined) e.target.checked = !v; });
    });
  });
  $('#float-material-select').addEventListener('change', (e) => {
    const key = e.target.value;
    if (key === FOLLOW_VALUE) {
      commitFloatAppearance(FOLLOW_VALUE, 0);
      return;
    }
    commitFloatAppearance(key, state.floatAppearance ? (state.floatAppearance.alphaOverride || 0) : 0);
  });
  $('#float-follow').addEventListener('change', (e) => {
    if (e.target.checked) commitFloatAppearance(FOLLOW_VALUE, 0);
    else {
      const cur = state.floatAppearance;
      // Breaking "follow" starts from the look currently on screen; a later
      // material change still uses the stored override.
      commitFloatAppearance(
        cur ? cur.selected : 'solid',
        cur ? (cur.follows ? cur.alpha : (cur.alphaOverride || 0)) : 0);
    }
  });
  $('#float-glass-alpha').addEventListener('input', (e) => {
    previewFloatAlpha(Number(e.target.value) / 100);
  });
  $('#float-glass-alpha').addEventListener('change', (e) => {
    const a = Number(e.target.value) / 100;
    previewFloatAlpha(a);
    commitFloatAppearance(
      state.floatAppearance ? state.floatAppearance.selected : 'solid', a);
  });
  floatTileSelects().forEach((sel) => sel.addEventListener('change', commitFloatTiles));
  $('#float-pos-x').addEventListener('change', commitFloatPosition);
  $('#float-pos-y').addEventListener('change', commitFloatPosition);

  $('#btn-close-all-windows').addEventListener('click', () => call('CloseAllWindows'));
  $('#btn-add-keyword').addEventListener('click', addKeyword);
  $('#keyword-input').addEventListener('keydown', (e) => { if (e.key === 'Enter') addKeyword(); });
  $('#btn-rescan-2').addEventListener('click', () => call('Rescan'));
  $('#btn-datadir-2').addEventListener('click', () => call('OpenDataDir'));
  $('#btn-refresh-icons').addEventListener('click', () => call('RefreshFavicons'));
  $('#btn-reset-platforms').addEventListener('click', () => call('ResetPlatforms'));
  $('#btn-copy-diag').addEventListener('click', copyDiagnostics);
  $('#btn-export-config').addEventListener('click', () => call('ExportConfig'));
  $('#btn-import-config').addEventListener('click', () => {
    // ImportConfig resolves after a cancel too; only a rejected call (shown in
    // the status bar) skips the reload, so the UI always mirrors Go on success.
    callStrict('ImportConfig').then(async () => {
      const b = await call('Bootstrap');
      await refreshFromBootstrap(b);
    }, () => {});
  });
  $('#badge-platform').addEventListener('change', syncBadgeState);
  $('#btn-save-badge').addEventListener('click', saveBadge);

  $('#palette-input').addEventListener('input', () => { state.paletteIndex = 0; renderPaletteResults(); });
  $('#palette-input').addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      state.paletteIndex = Math.max(0, Math.min(state.paletteIndex + 1, state.paletteItems.length - 1));
      renderPaletteResults();
      scrollPaletteActive();
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      state.paletteIndex = Math.max(state.paletteIndex - 1, 0);
      renderPaletteResults();
      scrollPaletteActive();
    } else if (e.key === 'Enter') {
      e.preventDefault();
      runPaletteItem(state.paletteIndex);
    }
  });
  $('#palette').addEventListener('click', (e) => { if (e.target.id === 'palette') closePalette(); });

  $('#icon-official').addEventListener('click', chooseOfficialIcon);
  $('#icon-from-file').addEventListener('click', chooseLocalIcon);
  $('#icon-reset').addEventListener('click', resetIcon);
  $('#icon-close').addEventListener('click', closeIconDialog);
  $('#icon-done').addEventListener('click', closeIconDialog);
  $('#icon-layer').addEventListener('click', (e) => { if (e.target.id === 'icon-layer') closeIconDialog(); });

  // Safety net for pointer releases that never reach the originating tile.
  document.addEventListener('pointerup', () => { if (dragAbort) dragAbort(); });
  document.addEventListener('pointercancel', () => { if (dragAbort) dragAbort(); });

  document.addEventListener('click', (e) => {
    if (!e.target.closest('#context-menu')) $('#context-menu').classList.add('hidden');
  });
  $('#modal-layer').addEventListener('click', (e) => {
    if (e.target.id === 'modal-layer') closeModal();
  });
  document.addEventListener('keydown', (e) => {
    const mod = e.ctrlKey || e.metaKey;
    if (mod && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      state.paletteOpen ? closePalette() : openPalette();
      return;
    }
    if (mod && e.key === ',') {
      e.preventDefault();
      state.drawerOpen ? closeDrawer() : openDrawer();
      return;
    }
    if (e.key === 'Escape') {
      if (state.paletteOpen) closePalette();
      else if ($('#icon-layer').classList.contains('hidden') === false) closeIconDialog();
      else if (!$('#modal-layer').classList.contains('hidden')) closeModal();
      else if (state.drawerOpen) closeDrawer();
      else $('#context-menu').classList.add('hidden');
    }
  });

  // OS-level drops are handled by Wails OnFileDrop in Go. This is a secondary
  // path for WebViews that expose File.path, and it prevents stray navigation.
  document.addEventListener('dragover', (e) => e.preventDefault());
  document.addEventListener('drop', (e) => {
    e.preventDefault();
    const paths = Array.from(e.dataTransfer.files || [])
      .map((f) => f.path || '')
      .filter(Boolean);
    if (paths.length) call('AddDropped', paths);
  });
}

let rerenderQueued = false;
function scheduleRerender() {
  if (rerenderQueued) return;
  rerenderQueued = true;
  queueMicrotask(() => {
    rerenderQueued = false;
    renderApps();
    renderPlatforms();
  });
}

function bindEvents() {
  const rt = window.runtime;
  rt.EventsOn('apps:list', (apps) => {
    state.apps = apps || []; renderApps(); updateCounts();
    if (state.drawerOpen) refreshMatches();
    renderFloatTileOptions();
  });
  rt.EventsOn('platforms:list', (list) => {
    state.platforms = list || []; renderPlatforms(); updateCounts();
    if (state.drawerOpen) renderBadgeForm();
    renderFloatTileOptions();
  });
  rt.EventsOn('icons:ready', (map) => {
    Object.assign(state.icons, map || {});
    renderApps();
  });
  rt.EventsOn('platform:icon', (d) => {
    if (d && d.id) {
      state.icons[d.id] = d.iconData;
      renderPlatforms();
      renderIconDialog();
    }
  });
  rt.EventsOn('icon:changed', (d) => {
    if (!d || !d.id) return;
    if (d.iconData) state.icons[d.id] = d.iconData;
    else delete state.icons[d.id];
    const a = state.apps.find((x) => x.id === d.id);
    if (a) a.iconData = d.iconData;
    const p = state.platforms.find((x) => x.id === d.id);
    if (p) p.iconData = d.iconData;
    if (state.iconTarget && state.iconTarget.item.id === d.id) {
      state.iconTarget.item.iconData = d.iconData;
    }
    renderIconDialog();
    scheduleRerender();
  });
  rt.EventsOn('lang:changed', (d) => {
    if (!d) return;
    state.lang = d.lang;
    if (d.preference !== undefined) state.langPreference = d.preference || '';
    state.strings = d.strings || {};
    renderAll(); // full, instant re-translation including open dialogs
    // Dynamic drawer labels (hotkey names, badge states, match reasons,
    // composited note) are built from state, not data-i18n, so refresh them.
    refreshHotkey();
    refreshComposition();
    if (state.drawerOpen) { refreshBadges(); refreshMatches(); }
  });
  rt.EventsOn('theme:changed', (d) => {
    if (!d) return;
    paintTheme(d.preference, d.effective); // no SetTheme call back: avoids a loop
  });
  rt.EventsOn('appearance:changed', (d) => {
    if (!d) return;
    paintAppearance(d); // Go is authoritative: no SetAppearance call back
  });
  rt.EventsOn('windows:changed', (d) => {
    state.windows = d || [];
    renderWindows();
    updateCounts();
  });
  rt.EventsOn('scan:stats', (d) => {
    state.stats = d || {};
    renderStats();
  });
  rt.EventsOn('status', (s) => setStatus(s));
}

function waitForRuntime() {
  return new Promise((resolve) => {
    const tick = () => {
      if (window.runtime && window.go && window.go.main && window.go.main.App) resolve();
      else setTimeout(tick, 30);
    };
    tick();
  });
}

// applyBootstrap installs Go's authoritative snapshot into the frontend state.
// Shared by first paint and by the post-import reload so imported rules,
// rule lists, language preference and flags can never leave stale UI behind.
function applyBootstrap(b) {
  if (!b) return;
  state.lang = b.lang || state.lang;
  state.langPreference = b.langPreference || '';
  state.strings = b.strings || {};
  state.apps = b.apps || [];
  state.platforms = b.platforms || [];
  state.categories = b.categories || [];
  state.appDataDir = b.appDataDir || '';
  state.extraKeywords = b.extraKeywords || [];
  state.ruleCount = b.ruleCount || 0;
  state.stats = {
    lastScanAt: b.lastScanAt || 0,
    lastScanMs: b.lastScanMs || 0,
    sources: b.sources || {},
    scanned: b.scanned || 0,
  };
  state.versions = {
    version: b.version || '0.2.0',
    goVersion: b.goVersion || '—',
    wailsVersion: b.wailsVersion || 'v2',
  };
  state.icons = {};
  state.platforms.forEach((p) => { if (p.iconData) state.icons[p.id] = p.iconData; });
  state.apps.forEach((a) => { if (a.iconData) state.icons[a.id] = a.iconData; });
}

// refreshFromBootstrap reads every secondary setting in parallel instead of a
// long chain of awaits, then repaints. Also used after ImportConfig.
async function refreshFromBootstrap(b) {
  if (!b) return;
  applyBootstrap(b);
  const eff = effectiveFor(b.theme || '');
  applyTheme(b.theme || '', eff);
  const [ap, fp, auto, floatAuto, popup] = await Promise.all([
    call('GetAppearance', eff),
    call('GetFloatAppearance', eff),
    call('GetAutoStart'),
    call('GetFloatAutoShow'),
    call('GetPopupOverFullscreen'),
  ]);
  if (ap) paintAppearance(ap);
  if (fp) paintFloatAppearance(fp);
  $('#auto-start').checked = !!auto;
  $('#float-auto-show').checked = !!floatAuto;
  $('#popup-over-fullscreen').checked = !popup;
  renderAll();
  await Promise.all([
    refreshFloatTiles(), refreshFloatPosition(), refreshHotkey(), refreshComposition(),
  ]);
  refreshWindows();
  if (state.drawerOpen) { refreshMatches(); refreshBadges(); }
}

(async function init() {
  await waitForRuntime();
  // Fetch the snapshot before wiring handlers, then paint immediately and fill
  // in the secondary settings in parallel.
  const b = await call('Bootstrap');
  bindUI();
  bindEvents();
  if (b) {
    applyBootstrap(b);
    renderAll();
  } else {
    applyTheme('', effectiveFor(''));
    renderAll();
  }
  await refreshFromBootstrap(b);
  if (window.matchMedia) {
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = () => { if (!state.themePref) applyTheme('', effectiveFor('')); };
    if (mq.addEventListener) mq.addEventListener('change', onChange);
    else if (mq.addListener) mq.addListener(onChange);
  }
})();
