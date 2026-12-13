/* Qihang mini floating window (B2).
   This page runs in a native WebView window, NOT the Wails workbench, so there
   is no window.go binding. It talks to the loopback-only server in
   internal/browser/float_server.go through two JSON endpoints, and reuses the
   exact same --glass-* variable names as app.js so the independent float
   appearance (TODO.md section C) applies here verbatim. */

const $ = (s) => document.querySelector(s);
const clamp01 = (v) => Math.max(0, Math.min(1, Number(v) || 0));
let snap = null, signature = '';

function t(key) { return (snap && snap.strings && snap.strings[key]) || key; }

function specFor(key) {
  const list = (snap && snap.appearance && snap.appearance.materials) || [];
  return list.find((m) => m.key === key) || {};
}

/* Same derivation as app.js appearanceVars, on the FLOAT scope only. */
function appearanceVars(a) {
  const base = specFor(a.selected);
  const sp = Object.assign({}, base, { alpha: a.alpha });
  const dark = a.effective === 'dark';
  const auto = sp.theme === 'auto';
  const tint = (auto && dark) ? [20, 22, 28] : (sp.tint || [255, 255, 255]);
  const hair = (auto && dark) ? .10 : (sp.hair || 0);
  const hair2 = (auto && dark) ? .06 : (sp.hair2 || 0);
  const shadow = (auto && dark) ? clamp01((sp.shadow || 0) * 2.8) : (sp.shadow || 0);
  // Keep the CSS-layer frosted look on every WebView2 build; only true
  // desktop see-through depends on OS composition (honestly reported by
  // appearanceState). The opaque theme base set natively when not composited
  // is what the plate composites over, so no .86 opacity floor is needed.
  const composited = a.composited !== false;
  const plate = clamp01(sp.alpha);
  const plateRGBA = (x) => `rgba(${tint[0]},${tint[1]},${tint[2]},${x})`;
  const cardRGBA = (x) => dark ? `rgba(255,255,255,${x})` : plateRGBA(x);
  const white = (x) => `rgba(255,255,255,${clamp01(x)})`;
  // Guardrail: tiles carry names and click targets. Never let them drop
  // below .82 even when the glass plate is much more translucent — the same
  // "content stays legible" rule as the workbench's console/credential areas.
  const tile = Math.max(.82, clamp01((auto && dark) ? .10 : (sp.tile != null ? sp.tile : plate + .16)));
  return { sp, composited, vars: {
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
    '--glass-grain-fallback': composited ? 'none' : (a.effective === 'dark'
      ? 'linear-gradient(135deg, rgba(255,255,255,.06), rgba(255,255,255,0) 42%, rgba(255,255,255,.03))'
      : 'linear-gradient(135deg, rgba(255,255,255,.30), rgba(255,255,255,0) 42%, rgba(16,24,40,.035))'),
    '--glass-text': dark ? '#eef1f6' : '#1c2028',
    '--glass-muted': dark ? '#a8b0c0' : '#5b6472',
  } };
}

function paintAppearance(a) {
  const { sp, vars, composited } = appearanceVars(a);
  Object.keys(vars).forEach((k) => document.documentElement.style.setProperty(k, vars[k]));
  document.documentElement.dataset.composited = composited ? 'true' : 'false';
  document.documentElement.dataset.theme = a.effective;
  document.documentElement.dataset.material = a.selected;
  document.documentElement.dataset.frosted = sp.frosted ? 'true' : 'false';
  document.documentElement.dataset.follows = a.follows ? 'true' : 'false';
}

function applyI18n() {
  $('#mini-title').textContent = t('float.title');
  $('#mini-search').placeholder = t('float.search');
  $('#mini-open').textContent = t('float.openWorkbench');
  $('#mini-close').textContent = t('float.hide');
  document.title = t('float.windowTitle');
}

function iconNode(item, color) {
  const box = document.createElement('div');
  box.className = 'mini-tile-icon';
  if (item.iconData) {
    const img = document.createElement('img');
    img.src = item.iconData; img.alt = '';
    box.appendChild(img);
  } else {
    box.style.background = color || '#7C5CFF';
    box.textContent = (item.name || '?').trim().charAt(0).toUpperCase();
  }
  return box;
}

function candidates() {
  const q = ($('#mini-search').value || '').trim().toLowerCase();
  const all = []
    .concat((snap.apps || []).map((a) => Object.assign({ _act: 'launch' }, a)))
    .concat((snap.platforms || []).map((p) => Object.assign({ _act: 'openPlatform' }, p)));
  return all.filter((x) => !q || (x.name || '').toLowerCase().includes(q)
    || (x.id || '').toLowerCase().includes(q)).slice(0, 8);
}

function renderTiles() {
  const host = $('#mini-grid');
  host.innerHTML = '';
  const items = candidates();
  if (!items.length) {
    const p = document.createElement('p');
    p.className = 'mini-empty';
    p.textContent = t('float.empty');
    host.appendChild(p);
    return;
  }
  items.forEach((item) => {
    const tile = document.createElement('button');
    tile.type = 'button';
    tile.className = 'mini-tile';
    tile.appendChild(iconNode(item, item.color));
    const name = document.createElement('span');
    name.className = 'mini-tile-name';
    name.textContent = item.name || item.id;
    tile.appendChild(name);
    tile.addEventListener('click', () => send(item._act, item.id));
    host.appendChild(tile);
  });
}

async function send(action, id) {
  try {
    await fetch('/api/action', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action: action, id: id || '' }),
    });
  } catch (e) { /* status line is in the workbench; keep the mini window calm */ }
}

async function refresh(force) {
  try {
    const r = await fetch('/api/state', { cache: 'no-store' });
    if (!r.ok) return;
    const d = await r.json();
    const sig = JSON.stringify([d.lang, d.appearance, d.apps, d.platforms]);
    if (!force && sig === signature) return;
    signature = sig; snap = d;
    applyI18n();
    paintAppearance(d.appearance);
    renderTiles();
  } catch (e) { /* loopback server starts with the window; retry on next tick */ }
}

$('#mini-search').addEventListener('input', renderTiles);
$('#mini-refresh').addEventListener('click', () => refresh(true));
$('#mini-open').addEventListener('click', () => send('show'));
$('#mini-close').addEventListener('click', () => send('close'));

/* No push channel into a native WebView: a cheap no-store poll keeps the mini
   tiles, language and float appearance in step with the workbench. */
refresh(true);
setInterval(() => refresh(false), 3000);
