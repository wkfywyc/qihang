/* Qihang mini floating window (B2).
   This page runs in a native WebView window, NOT the Wails workbench, so there
   is no window.go binding. It talks to the loopback-only server in
   internal/browser/float_server.go through two JSON endpoints, and reuses the
   exact same --glass-* variable names as app.js so the independent float
   appearance (TODO.md section C) applies here verbatim.

   The window is fixed at 260x260. Pressing anywhere and moving past a small
   threshold drags it: the native layer owns the frame, so this page sends
   screen-space pointer deltas (moveFloat) and persists the final spot
   (moveFloatEnd). A press that stays inside the threshold is an ordinary click.
   It paints the four launcher tiles (straight from snap.tiles, chosen by the
   app layer) plus one close button. */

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
  // Tiles follow the preset exactly like the workbench's --glass-card, with
  // no artificial floor: the mini window is meant to read as glass, and its
  // tiles only carry a name and an icon. The credential/billing guardrail
  // lives one layer down — platform windows keep an opaque WebView2 in the
  // C/Win32 layer — so it does not need to be restated here.
  const tile = clamp01((auto && dark) ? .10 : (sp.tile != null ? sp.tile : plate + .16));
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

/* Only two i18n keys are allowed on this page: the window title and the close
   button's accessible name. Everything else the mini window shows (tile names)
   comes from the data, not from locale strings. */
function applyI18n() {
  const close = $('#mini-close');
  if (close) {
    close.title = t('float.close');
    close.setAttribute('aria-label', t('float.close'));
  }
  document.title = t('float.windowTitle');
  document.documentElement.lang = (snap && snap.lang) || 'en';
}

function iconNode(item) {
  const box = document.createElement('div');
  box.className = 'mini-tile-icon';
  if (item.iconData) {
    const img = document.createElement('img');
    img.src = item.iconData; img.alt = '';
    img.draggable = false; /* a native image drag would cancel the window drag */
    box.appendChild(img);
  } else {
    box.style.background = item.color || '#7C5CFF';
    box.textContent = (item.name || '?').trim().charAt(0).toUpperCase();
  }
  return box;
}

/* snap.tiles is owned by the app layer and carries up to four tiles:
   {id, name, iconData, color, act} with act "launch" or "openPlatform". */
function renderTiles() {
  const host = $('#mini-grid');
  host.innerHTML = '';
  const tiles = (snap && Array.isArray(snap.tiles)) ? snap.tiles.slice(0, 4) : [];
  tiles.forEach((item) => {
    const tile = document.createElement('button');
    tile.type = 'button';
    tile.className = 'mini-tile';
    tile.appendChild(iconNode(item));
    const name = document.createElement('span');
    name.className = 'mini-tile-name';
    name.textContent = item.name || item.id;
    tile.appendChild(name);
    tile.addEventListener('click', () => send(item.act, item.id));
    host.appendChild(tile);
  });
}

async function send(action, id, dx, dy) {
  if (!action) return;
  const body = { action: action, id: id || '' };
  if (Number.isFinite(dx)) body.dx = Math.trunc(dx);
  if (Number.isFinite(dy)) body.dy = Math.trunc(dy);
  try {
    await fetch('/api/action', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
  } catch (e) { /* status line is in the workbench; keep the mini window calm */ }
}

let refreshing = false;
async function refresh(force) {
  // One request in flight is enough; a slow response must never overlap a
  // newer poll and overwrite fresher state with an older snapshot.
  if (refreshing) return;
  refreshing = true;
  try {
    const r = await fetch('/api/state', { cache: 'no-store' });
    if (!r.ok) return;
    const d = await r.json();
    const sig = JSON.stringify([d.lang, d.appearance, d.tiles]);
    if (!force && sig === signature) return;
    signature = sig; snap = d;
    applyI18n();
    paintAppearance(d.appearance);
    renderTiles();
  } catch (e) { /* loopback server starts with the window; retry on next tick */ }
  finally { refreshing = false; }
}

$('#mini-close').addEventListener('click', () => send('close'));

/* Dragging. A press anywhere on the window only becomes a drag once the pointer
   has travelled more than DRAG_THRESHOLD; below that it stays a normal click,
   so tiles and the close button keep working. The native layer moves the
   window; this page only reports how far the pointer travelled. screenX/
   screenY are used on purpose: once the window moves under the cursor,
   clientX/clientY shift by the opposite amount and the window would oscillate.
   Moves are coalesced to one POST per animation frame, and the requests are
   serialised so they reach the server in order. */
const DRAG_THRESHOLD = 6;
let drag = null; /* { pointerId, startX, startY, lastX, lastY, active } */
let accDx = 0, accDy = 0, rafId = 0;
let justDragged = false;
let actionQueue = Promise.resolve();

function enqueueAction(fn) {
  actionQueue = actionQueue.then(fn, fn);
  return actionQueue;
}

/* Send whatever has accumulated. Only the integer part is posted; the
   fractional remainder stays put so many tiny moves never round away. */
function flushDrag() {
  if (rafId) { cancelAnimationFrame(rafId); rafId = 0; }
  const dx = Math.trunc(accDx), dy = Math.trunc(accDy);
  accDx -= dx; accDy -= dy;
  if (!dx && !dy) return;
  enqueueAction(() => send('moveFloat', '', dx, dy));
}

function scheduleDragFlush() {
  if (rafId) return;
  rafId = requestAnimationFrame(() => { rafId = 0; flushDrag(); });
}

function endDrag() {
  if (!drag) return;
  const wasActive = drag.active;
  drag = null;
  if (!wasActive) return; /* under the threshold: let the normal click through */
  justDragged = true;
  document.body.classList.remove('mini-dragging');
  flushDrag();
  enqueueAction(() => send('moveFloatEnd', ''));
}

const miniRoot = $('#mini-root');
if (miniRoot) {
  miniRoot.addEventListener('pointerdown', (e) => {
    /* Any position (buttons included) may start a press; no capture and no
       preventDefault yet, so a press that does not move stays a click. */
    if (drag && drag.active) return;
    if (e.button !== 0) return;
    justDragged = false; /* a new press starts a fresh click/drag decision */
    drag = { pointerId: e.pointerId, startX: e.screenX, startY: e.screenY,
             lastX: e.screenX, lastY: e.screenY, active: false };
    accDx = 0; accDy = 0;
  });
  miniRoot.addEventListener('pointermove', (e) => {
    if (!drag || e.pointerId !== drag.pointerId) return;
    if (e.pointerType === 'mouse' && e.buttons === 0) {
      /* The release fell outside the page: drop the pending press (or end a
         live drag) instead of hijacking the next hover move. */
      if (drag.active) endDrag(); else drag = null;
      return;
    }
    if (!drag.active) {
      const dx = e.screenX - drag.startX, dy = e.screenY - drag.startY;
      if (Math.hypot(dx, dy) <= DRAG_THRESHOLD) return;
      drag.active = true;
      e.preventDefault();
      try { miniRoot.setPointerCapture(e.pointerId); } catch (err) {}
      document.body.classList.add('mini-dragging');
      /* Hand the whole travel since pointerdown to the window so it never
         lags one threshold behind the cursor. */
      accDx += dx; accDy += dy;
      drag.lastX = e.screenX;
      drag.lastY = e.screenY;
      scheduleDragFlush();
      return;
    }
    accDx += e.screenX - drag.lastX;
    accDy += e.screenY - drag.lastY;
    drag.lastX = e.screenX;
    drag.lastY = e.screenY;
    scheduleDragFlush();
  });
  ['pointerup', 'pointercancel', 'lostpointercapture'].forEach((type) => {
    miniRoot.addEventListener(type, (e) => {
      if (!drag || e.pointerId !== drag.pointerId) return;
      endDrag();
    });
  });
  /* A drag that ends over a button can still produce one click; swallow only
     that leftover click. Ordinary clicks have justDragged === false. */
  miniRoot.addEventListener('click', (e) => {
    if (!justDragged) return;
    justDragged = false;
    if (e.detail === 0) return; /* keyboard activation, not the drag's click */
    e.preventDefault();
    e.stopPropagation();
  }, true);
}

/* No push channel into a native WebView: a cheap no-store poll keeps the mini
   tiles, language and float appearance in step with the workbench. */
refresh(true);
setInterval(() => refresh(false), 3000);
