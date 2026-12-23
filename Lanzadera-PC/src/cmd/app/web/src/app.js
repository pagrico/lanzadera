'use strict';
/* =========================================================================
   Lanzadera — interfaz. Todo se puede hacer con ratón, teclado o mando.
   ========================================================================= */

// ---------- Utilidades -----------------------------------------------------
const $ = (s, r = document) => r.querySelector(s);
const $$ = (s, r = document) => [...r.querySelectorAll(s)];
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const sleep = ms => new Promise(r => setTimeout(r, ms));
const TOKEN = new URLSearchParams(location.search).get('t') || '';
const norm = s => String(s || '').toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '');

async function realCall(name, ...args) {
  const r = await fetch('/api/' + name, { method: 'POST', headers: { 'X-Token': TOKEN, 'Content-Type': 'application/json' }, body: JSON.stringify(args) });
  if (!r.ok) throw new Error('Error de comunicación (' + r.status + ')');
  const j = await r.json();
  if (!j.ok) throw new Error(j.error || 'Error');
  return j.result;
}
const call = (name, ...args) => window.__MOCK_API ? window.__MOCK_API(name, args) : realCall(name, ...args);
const img = n => !n ? '' : (/^(https?:|data:)/.test(n) ? n : (window.__IMG_BASE || '/img/') + encodeURIComponent(n));

// ---------- Iconos -----------------------------------------------------------
const P = {
  gear: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
  home: '<path d="M3 11 12 4l9 7"/><path d="M5 10v10h14V10"/><path d="M10 20v-5h4v5"/>',
  games: '<path d="M6.5 9.5h4M8.5 7.5v4"/><circle cx="15.5" cy="9.3" r=".9" fill="currentColor" stroke="none"/><circle cx="17.6" cy="11.4" r=".9" fill="currentColor" stroke="none"/><path d="M7 5.5h10a4.8 4.8 0 0 1 4.7 5.7l-1 5.2a2.9 2.9 0 0 1-5.1 1.3L14 16h-4l-1.6 1.7a2.9 2.9 0 0 1-5.1-1.3l-1-5.2A4.8 4.8 0 0 1 7 5.5z"/>',
  media: '<rect x="3" y="5" width="18" height="13" rx="2.5"/><path d="m10 9 5 2.5-5 2.5z"/><path d="M8 21h8"/>',
  settings: '<path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1"/><circle cx="15" cy="6" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="18" r="2"/>',
  power: '<path d="M12 3v8"/><path d="M6.3 6.7a8 8 0 1 0 11.4 0"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
  star: '<path d="m12 3 2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9z"/>',
  starf: '<path fill="currentColor" d="m12 3 2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9z"/>',
  play: '<path fill="currentColor" stroke="none" d="M7 4.5v15a1 1 0 0 0 1.5.9l12-7.5a1 1 0 0 0 0-1.8l-12-7.5A1 1 0 0 0 7 4.5z"/>',
  edit: '<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="m13.5 6.5 4 4"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
  image: '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="m21 16-5-5-9 9"/>',
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  file: '<path d="M6 3h8l5 5v13H6z"/><path d="M14 3v5h5"/>',
  drive: '<rect x="3" y="13" width="18" height="7" rx="2"/><path d="M5 13 7 5h10l2 8"/><circle cx="17" cy="16.5" r=".9" fill="currentColor"/>',
  download: '<path d="M12 4v11M7 10l5 5 5-5M5 20h14"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>',
  link: '<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>',
  ext: '<path d="M14 4h6v6M20 4l-9 9M18 14v5H5V6h5"/>',
  eye: '<path d="M3 12s4-7 9-7 9 7 9 7-4 7-9 7-9-7-9-7z"/><circle cx="12" cy="12" r="3"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  check: '<path d="m5 12 5 5 9-10"/>',
  x: '<path d="M6 6l12 12M18 6 6 18"/>',
  move: '<path d="M12 3v18M3 12h18M9 6l3-3 3 3M9 18l3 3 3-3M6 9l-3 3 3 3M18 9l3 3-3 3"/>',
  magic: '<path d="M12 3l1.8 4.7 4.7 1.8-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8z"/><path d="M19 15l.8 2 2 .8-2 .8-.8 2-.8-2-2-.8 2-.8z"/>',
  import: '<path d="M12 3v12M7 10l5 5 5-5"/><path d="M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>',
  library: '<path d="M4 4h4v16H4zM10 4h4v16h-4z"/><path d="m16 5.2 3.6-.9 2.9 14.6-3.6.9z"/>',
  rocket: '<path d="M5 15c-1.5 1.5-2 5-2 5s3.5-.5 5-2"/><path d="M9 15l-3-3c1-4 5-8 12-9-1 7-5 11-9 12z"/><circle cx="14.5" cy="9.5" r="1.5"/>',
  moon: '<path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z"/>',
  lock: '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
  restart: '<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/>',
  speaker: '<path d="M11 5 6 9H3v6h3l5 4z"/><path d="M15.5 8.5a5 5 0 0 1 0 7M18.5 5.5a9 9 0 0 1 0 13"/>',
  headphones: '<path d="M3 18v-6a9 9 0 0 1 18 0v6"/><path d="M21 19a2 2 0 0 1-2 2h-1v-6h3zM3 19a2 2 0 0 0 2 2h1v-6H3z"/>',
  headset: '<path d="M3 17v-5a9 9 0 0 1 18 0v5"/><path d="M21 18a2 2 0 0 1-2 2h-1v-6h3zM3 18a2 2 0 0 0 2 2h1v-6H3z"/><path d="M18 20c0 1.5-2 2-5 2"/>',
  mic: '<rect x="9" y="2" width="6" height="12" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v4"/>',
  tv: '<rect x="2" y="4" width="20" height="13" rx="2"/><path d="M8 21h8"/>',
  eyeoff: '<path d="M3 3l18 18"/><path d="M10.6 5.1A10 10 0 0 1 12 5c6 0 10 7 10 7a17 17 0 0 1-3.2 3.9M6.6 6.6C3.9 8.4 2 12 2 12s4 7 10 7a9.6 9.6 0 0 0 4.4-1.1"/>',
  shield: '<path d="M12 3l8 3v6c0 4.5-3.4 8.3-8 9-4.6-.7-8-4.5-8-9V6z"/><path d="M9 12l2 2 4-4"/>',
  exit: '<path d="M9 21H5V3h4"/><path d="M16 17l5-5-5-5M21 12H9"/>',
  full: '<path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/>',
  min: '<path d="M5 18h14"/>',
  tray: '<path d="M4 14h4l2 3h4l2-3h4"/><path d="M4 14 6 5h12l2 9v5H4z"/>',
  bksp: '<path d="M21 5H9l-6 7 6 7h12z"/><path d="m13 9 5 5M18 9l-5 5"/>',
  shift: '<path d="M12 4 4 12h4v7h8v-7h4z"/>',
  enter: '<path d="M20 5v7H5"/><path d="m9 8-4 4 4 4"/>',
  up: '<path d="M12 19V5M5 12l7-7 7 7"/>',
  kbd: '<rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M7 14h10"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5h.01"/>',
  alert: '<path d="M12 3 2 20h20z"/><path d="M12 10v4M12 17h.01"/>',
  dots: '<circle cx="5" cy="12" r="1.4" fill="currentColor"/><circle cx="12" cy="12" r="1.4" fill="currentColor"/><circle cx="19" cy="12" r="1.4" fill="currentColor"/>',
  menu: '<path d="M4 7h16M4 12h16M4 17h16"/>',
  view: '<rect x="4" y="4" width="10" height="10" rx="1.5"/><rect x="10" y="10" width="10" height="10" rx="1.5"/>',
  app: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M7 6.5h.01M10 6.5h.01"/>',
  pad: '<path d="M7 6h10a5 5 0 0 1 4.9 6l-.9 4.5a2.7 2.7 0 0 1-4.7 1.2L14.5 16h-5l-1.8 1.7a2.7 2.7 0 0 1-4.7-1.2L2.1 12A5 5 0 0 1 7 6z"/><path d="M7 10v3M5.5 11.5h3"/><circle cx="16" cy="10.5" r=".8" fill="currentColor"/><circle cx="17.8" cy="12.5" r=".8" fill="currentColor"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/>',
  chev: '<path d="m9 6 6 6-6 6"/>',
  stats: '<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>',
  monitor: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>',
  trophy: '<path d="M7 4h10v5a5 5 0 0 1-10 0z"/><path d="M7 6H4v1a4 4 0 0 0 3.4 4M17 6h3v1a4 4 0 0 1-3.4 4M12 14v4M8.5 20h7"/>',
  dice: '<rect x="4" y="4" width="16" height="16" rx="3.5"/><circle cx="8.7" cy="8.7" r="1.1" fill="currentColor" stroke="none"/><circle cx="15.3" cy="15.3" r="1.1" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.1" fill="currentColor" stroke="none"/><circle cx="15.3" cy="8.7" r="1.1" fill="currentColor" stroke="none"/><circle cx="8.7" cy="15.3" r="1.1" fill="currentColor" stroke="none"/>',
  tag: '<path d="M4 4h8l8.5 8.5-8 8L4 12z"/><circle cx="8.3" cy="8.3" r="1.2"/>',
  film: '<rect x="3" y="5" width="18" height="14" rx="2.5"/><path d="M8 5v14M16 5v14M3 12h18"/>',
  sort: '<path d="M4 7h16M4 12h11M4 17h6"/>',
  volume: '<path d="M4 9v6h4l5 4V5L8 9z"/><path d="M16.5 8.5a5 5 0 0 1 0 7M19 6a8.5 8.5 0 0 1 0 12"/>',
};
const ic = (n, cls = '') => `<svg class="${cls}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${P[n] || ''}</svg>`;

// ---------- Estado -----------------------------------------------------------
const S = {
  items: [], set: {}, st: {}, page: 'home', input: 'mouse', heroId: null,
  gf: 'all', gq: '', mq: '', moving: null, pad: { connected: [] }, fs: false,
  modals: [], rowLast: {}, pageFocus: {}, ready: false,
};
const ALL_TABS = [['home', 'Inicio', 'home'], ['games', 'Juegos', 'games'], ['media', 'Multimedia', 'media'], ['activity', 'Actividad', 'stats'], ['domotica', 'Domótica', 'bulb']];
// Domótica se puede ocultar en Ajustes › General.
const tabsNow = () => ALL_TABS.filter(t => t[0] !== 'domotica' || !S.set.hideDomotica);
// Pantallas y Ajustes no están en las pestañas: Pantallas tiene su botón con el modo activo y Ajustes un botón con engranaje.
const PAGES_KEYS = ['home', 'games', 'media', 'displays', 'settings', 'activity', 'domotica'];
const ACCENTS = ['#7c5cff', '#3b82f6', '#06b6d4', '#22c55e', '#f59e0b', '#ef4444', '#ec4899', '#e2e8f0'];
const ITEM_COLORS = ['', '#1f6feb', '#7c3aed', '#db2777', '#dc2626', '#ea580c', '#ca8a04', '#16a34a', '#0d9488', '#334155', '#111827'];
const AUTO_COLORS = ['#3b5bdb', '#7048e8', '#ae3ec9', '#d6336c', '#e8590c', '#f08c00', '#2f9e44', '#0c8599', '#1971c2', '#5f3dc4', '#c2255c', '#087f5b'];
const PLATFORMS = ['PC', 'Steam', 'Epic', 'GOG', 'Xbox', 'Ubisoft', 'EA', 'Battle.net', 'Emulador'];
const SORTS = {
  games: [['recent', 'Jugados recientemente'], ['az', 'A-Z'], ['played', 'Más jugados'], ['added', 'Añadidos recientemente'], ['manual', 'Manual']],
  media: [['manual', 'Manual'], ['az', 'A-Z'], ['recent', 'Usados recientemente']],
};

const byId = id => S.items.find(i => i.id === id);
const games = (all = false) => S.items.filter(i => i.section !== 'media' && (all || !i.hidden || S.set.showHidden));
const medias = (all = false) => S.items.filter(i => i.section === 'media' && (all || !i.hidden || S.set.showHidden));

function sortItems(list, mode) {
  const a = [...list];
  const name = (x, y) => x.name.localeCompare(y.name, 'es', { sensitivity: 'base' });
  switch (mode) {
    case 'az': return a.sort(name);
    case 'recent': return a.sort((x, y) => (y.lastPlayed || 0) - (x.lastPlayed || 0) || (y.addedAt || 0) - (x.addedAt || 0) || name(x, y));
    case 'played': return a.sort((x, y) => (y.playSeconds || 0) - (x.playSeconds || 0) || (y.playCount || 0) - (x.playCount || 0) || name(x, y));
    case 'added': return a.sort((x, y) => (y.addedAt || 0) - (x.addedAt || 0) || name(x, y));
    default: return a.sort((x, y) => (x.order || 0) - (y.order || 0) || (x.addedAt || 0) - (y.addedAt || 0));
  }
}

function hashColor(s) {
  let h = 0;
  for (const c of String(s)) h = (h * 31 + c.charCodeAt(0)) | 0;
  return AUTO_COLORS[Math.abs(h) % AUTO_COLORS.length];
}
function shade(hex, p) {
  const n = parseInt(hex.slice(1), 16);
  const f = v => Math.max(0, Math.min(255, Math.round(v + (p < 0 ? v * p : (255 - v) * p))));
  return '#' + [f(n >> 16), f((n >> 8) & 255), f(n & 255)].map(v => v.toString(16).padStart(2, '0')).join('');
}
function rgb(hex) { const n = parseInt(hex.slice(1), 16); return `${n >> 16},${(n >> 8) & 255},${n & 255}`; }
const initials = s => String(s).split(/\s+/).filter(w => /[\p{L}\p{N}]/u.test(w)).slice(0, 2).map(w => [...w][0]).join('').toUpperCase();

function relTime(ts) {
  if (!ts) return '';
  const d = Date.now() / 1000 - ts;
  if (d < 90) return 'Ahora mismo';
  if (d < 3600) return `Hace ${Math.round(d / 60)} min`;
  if (d < 86400) return `Hace ${Math.round(d / 3600)} h`;
  if (d < 172800) return 'Ayer';
  if (d < 7 * 86400) return `Hace ${Math.round(d / 86400)} días`;
  return new Date(ts * 1000).toLocaleDateString('es-ES', { day: 'numeric', month: 'short', year: 'numeric' });
}
function playTime(s) {
  if (!s) return '';
  const h = Math.floor(s / 3600), m = Math.round((s % 3600) / 60);
  return h ? `${h} h${m ? ' ' + m + ' min' : ''}` : `${m} min`;
}

// ---------- Sonidos ----------------------------------------------------------
let AC = null;
function snd(type) {
  if (!S.set.sounds) return;
  try {
    AC = AC || new AudioContext();
    if (AC.state === 'suspended') AC.resume();
    const t = AC.currentTime;
    const tone = (f1, f2, start, dur, vol, wave = 'sine') => {
      const o = AC.createOscillator(), g = AC.createGain();
      o.type = wave; o.frequency.setValueAtTime(f1, t + start); o.frequency.exponentialRampToValueAtTime(f2, t + start + dur);
      g.gain.setValueAtTime(0.0001, t + start); g.gain.exponentialRampToValueAtTime(vol, t + start + 0.008); g.gain.exponentialRampToValueAtTime(0.0001, t + start + dur);
      o.connect(g); g.connect(AC.destination); o.start(t + start); o.stop(t + start + dur + 0.02);
    };
    switch (type) {
      case 'move': tone(1500, 1400, 0, 0.035, 0.018); break;
      case 'ok': tone(700, 1050, 0, 0.07, 0.04, 'triangle'); break;
      case 'back': tone(620, 420, 0, 0.08, 0.035, 'triangle'); break;
      case 'tab': tone(900, 1100, 0, 0.05, 0.03, 'triangle'); break;
      case 'err': tone(220, 160, 0, 0.16, 0.05, 'square'); break;
      case 'launch': tone(523, 523, 0, 0.12, 0.04, 'triangle'); tone(659, 659, 0.1, 0.12, 0.04, 'triangle'); tone(784, 1046, 0.2, 0.3, 0.045, 'triangle'); break;
    }
  } catch (e) { /* sin audio */ }
}

// ---------- Glifos de botones -----------------------------------------------
const KB = { a: 'Intro', b: 'Esc', x: 'Mayús+F10', y: 'Ctrl+D', lb: 'Ctrl+←', rb: 'Ctrl+→', lt: 'RePág', rt: 'AvPág', start: 'F1', back: 'Ctrl+K', guide: '1', dpad: '←→', r3: 'F11', l3: 'Ctrl+I' };
function glyph(b) {
  if (S.input === 'pad') {
    switch (b) {
      case 'a': case 'b': case 'x': case 'y': return `<span class="g round ${b}">${b.toUpperCase()}</span>`;
      case 'start': return `<span class="g round">${ic('menu')}</span>`;
      case 'back': return `<span class="g round">${ic('view')}</span>`;
      case 'dpad': return `<span class="g">✛</span>`;
      default: return `<span class="g">${b.toUpperCase()}</span>`;
    }
  }
  return `<span class="g key">${KB[b] || b}</span>`;
}

// ---------- Modo de entrada ---------------------------------------------------
function setInput(m) {
  if (S.input === m) return;
  S.input = m;
  document.body.classList.toggle('pad', m === 'pad');
  document.body.classList.toggle('kb', m === 'kb');
  document.body.classList.toggle('mouse', m === 'mouse');
  renderTabs(); updateHints(); updateRowArrows();
  const osk = topModal()?.osk; if (osk) osk.render();
}
let lastMouse = 0;
document.addEventListener('mousemove', e => {
  if (Math.abs(e.movementX) + Math.abs(e.movementY) < 2) return;
  lastMouse = Date.now(); setInput('mouse');
  // Si el ratón ya está sobre un elemento (sin entrar y salir), también lo enfoca.
  const el = e.target.closest && e.target.closest('[data-f]');
  if (el && !el.classList.contains('focus') && !el.matches('input,textarea') && scopeEls().includes(el)) focusEl(el, { scroll: false, silent: true });
});
document.addEventListener('wheel', () => setInput('mouse'), { passive: true });

// =========================================================================
// Foco y navegación espacial
// =========================================================================
function topModal() { return S.modals[S.modals.length - 1] || null; }
function scopeEls() {
  const m = topModal();
  const roots = m ? [m.el] : [$('#top'), $('#p-' + S.page)];
  const out = [];
  for (const r of roots) for (const el of r.querySelectorAll('[data-f]')) {
    if (el.disabled || el.closest('[hidden]')) continue;
    const b = el.getBoundingClientRect();
    if (b.width === 0 && b.height === 0) continue;
    out.push(el);
  }
  return out;
}
function focused() { return $('.focus[data-f]') || null; }

function focusEl(el, opt = {}) {
  if (!el) return;
  const prev = focused();
  if (prev && prev !== el) prev.classList.remove('focus');
  el.classList.add('focus');
  if (document.activeElement !== el) el.focus({ preventScroll: true });
  if (opt.scroll !== false) scrollToEl(el, opt.instant);
  if (prev !== el) {
    if (!opt.silent) snd('move');
    onFocusChange(el);
  }
}
function scrollToEl(el, instant) {
  const behavior = instant || S.input === 'mouse' || calm() ? 'auto' : 'smooth';
  if (el.closest('.stage') || el.closest('.toolbar') || el.closest('.fhero')) { const pg = el.closest('.page, .ficha .body'); if (pg) { pg.scrollTo({ top: 0, behavior }); if (!el.closest('.row')) return; } }
  el.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior });
  // Las filas horizontales mantienen un margen para ver la siguiente tarjeta.
  const row = el.closest('.row');
  if (row) {
    const r = row.getBoundingClientRect(), b = el.getBoundingClientRect();
    const pad = b.width * 0.6;
    if (b.right + pad > r.right) row.scrollBy({ left: b.right + pad - r.right, behavior });
    else if (b.left - pad < r.left && row.scrollLeft > 0) row.scrollBy({ left: b.left - pad - r.left, behavior });
  }
}
function focusFirst(root, key) {
  let el = key ? root.querySelector(`[data-key="${CSS.escape(key)}"]`) : null;
  if (!el) el = root.querySelector('[data-autofocus]');
  if (!el) {
    const els = (root === document ? scopeEls() : [...root.querySelectorAll('[data-f]')]).filter(e => !e.disabled);
    el = els[0];
  }
  if (el) focusEl(el, { silent: true, instant: true });
}

function move(dir) {
  const cur = focused();
  const list = scopeEls();
  if (!cur || !list.includes(cur)) { if (list[0]) focusEl(list[0]); return; }
  const best0 = pickDir(cur, dir, list.filter(el => !topModal() && !cur.closest('#top') ? !el.closest('#top') : true));
  let best = best0;
  if (!best && !topModal() && !cur.closest('#top') && dir === 'up') best = $(`#top [data-tab="${S.page}"]`);
  // En los menús, arriba/abajo dan la vuelta.
  if (!best && topModal() && topModal().el.classList.contains('menu') && (dir === 'up' || dir === 'down')) {
    const items = list.filter(e => e.classList.contains('mi'));
    if (items.length > 1) best = dir === 'up' ? items[items.length - 1] : items[0];
  }
  // Con teclado, en una cuadrícula ←/→ pasan a la fila siguiente o anterior.
  if (!best && (dir === 'left' || dir === 'right') && cur.closest('.grid')) {
    const cells = [...cur.closest('.grid').querySelectorAll('[data-f]')].filter(e => list.includes(e));
    best = cells[cells.indexOf(cur) + (dir === 'right' ? 1 : -1)] || null;
  }
  if (!best) { bump(cur, dir); return; }
  // Al entrar en una fila, volver a la tarjeta que se usó por última vez.
  const row = best.closest('.row[data-rowkey]');
  if (row && row !== cur.closest('.row') && (dir === 'up' || dir === 'down')) {
    const k = S.rowLast[row.dataset.rowkey];
    const last = k && row.querySelector(`[data-key="${CSS.escape(k)}"]`);
    if (last) {
      const lb = last.getBoundingClientRect(), rb = row.getBoundingClientRect();
      if (lb.right > rb.left && lb.left < rb.right) best = last;
    }
  }
  focusEl(best);
}
function pickDir(cur, dir, list) {
  const r = cur.getBoundingClientRect();
  const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
  let best = null, bs = Infinity;
  for (const el of list) {
    if (el === cur) continue;
    const b = el.getBoundingClientRect();
    const bx = b.left + b.width / 2, by = b.top + b.height / 2;
    let main, cross, overlap;
    if (dir === 'left' || dir === 'right') {
      if (dir === 'left' ? !(b.right <= r.left + 2 || (bx < cx && b.left < r.left - 2)) : !(b.left >= r.right - 2 || (bx > cx && b.right > r.right + 2))) continue;
      main = dir === 'left' ? r.left - b.right : b.left - r.right;
      cross = Math.abs(by - cy);
      overlap = b.bottom > r.top + 4 && b.top < r.bottom - 4;
    } else {
      if (dir === 'up' ? !(b.bottom <= r.top + 2 || (by < cy && b.top < r.top - 2)) : !(b.top >= r.bottom - 2 || (by > cy && b.bottom > r.bottom + 2))) continue;
      main = dir === 'up' ? r.top - b.bottom : b.top - r.bottom;
      cross = Math.abs(bx - cx);
      overlap = b.right > r.left + 4 && b.left < r.right - 4;
    }
    main = Math.max(0, main);
    const score = main + (overlap ? cross * 0.25 : cross * 2 + 400);
    if (score < bs) { bs = score; best = el; }
  }
  return best;
}
function bump(el, dir) {
  const d = { left: [-6, 0], right: [6, 0], up: [0, -6], down: [0, 6] }[dir];
  el.animate([{ translate: '0 0' }, { translate: `${d[0]}px ${d[1]}px` }, { translate: '0 0' }], { duration: 160 });
}

function onFocusChange(el) {
  if (el.dataset.scat && S.page === 'settings' && !topModal() && el.dataset.scat !== S.setCat && S.input !== 'mouse') setTimeout(() => { if (focused() === el) setSettingsCat(el.dataset.scat, false); }, 0);
  const row = el.closest('.row[data-rowkey]');
  if (row && el.dataset.key) S.rowLast[row.dataset.rowkey] = el.dataset.key;
  if (!topModal() && el.dataset.key) S.pageFocus[S.page] = el.dataset.key;
  const id = el.dataset.item;
  if (id && !topModal()) {
    const it = byId(id);
    if (it) {
      setBg(it);
      if (S.page === 'home' && el.closest('.dock') && S.heroId !== id) { S.heroId = id; renderHero(); }
    }
  }
  if (el.dataset.say) $('#bsay').textContent = el.dataset.say;
  updateHints();
}

// ---------- Fondo ---------------------------------------------------------------
let bgTimer = 0, bgCur = '', bgFlip = false;
function setBg(it) {
  clearTimeout(bgTimer);
  bgTimer = setTimeout(() => {
    const src = it ? (it.hero || (it.section !== 'media' ? it.cover : '')) : '';
    if (src || (it && it.color)) (src ? artColor(src) : Promise.resolve(it.color)).then(c => { if (bgCur === src) tint(c); }); else tint(null);
    if (src === bgCur) return;
    bgCur = src;
    const a = $('#bgA'), b = $('#bgB');
    if (!src) { a.classList.remove('on'); b.classList.remove('on'); return; }
    const im = new Image();
    im.onload = () => {
      if (bgCur !== src) return;
      const [show, hide] = bgFlip ? [a, b] : [b, a];
      bgFlip = !bgFlip;
      show.style.backgroundImage = `url("${img(src)}")`;
      show.classList.toggle('tall', !it.hero);
      show.classList.add('on'); hide.classList.remove('on');
    };
    im.onerror = () => { if (bgCur === src) { a.classList.remove('on'); b.classList.remove('on'); } };
    im.src = img(src);
  }, 140);
}
// La luz de la interfaz sale del arte del juego que se está mirando.
function tint(c) { document.documentElement.style.setProperty('--gl', c || S.set.accent || '#7c5cff'); }
const COLS = {};
function artColor(src) {
  if (!src) return Promise.resolve(null);
  return COLS[src] = COLS[src] || new Promise(res => {
    const im = new Image();
    im.onerror = () => res(null);
    im.onload = () => {
      try {
        const n = 28, cv = document.createElement('canvas'); cv.width = cv.height = n;
        const cx = cv.getContext('2d', { willReadFrequently: true });
        cx.drawImage(im, 0, 0, n, n);
        res(vivid(cx.getImageData(0, 0, n, n).data));
      } catch (e) { res(null); }
    };
    im.src = img(src);
  });
}
// vivid: el tono que más pesa entre los colores vivos de la imagen (null si es gris).
function vivid(px) {
  const w = Array(24).fill(0), sum = Array(24).fill(0);
  let sat = 0;
  for (let i = 0; i < px.length; i += 4) {
    const r = px[i] / 255, g = px[i + 1] / 255, b = px[i + 2] / 255;
    const mx = Math.max(r, g, b), d = mx - Math.min(r, g, b);
    if (px[i + 3] < 128 || d < .12) continue;
    const h = (mx === r ? ((g - b) / d + 6) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4) * 60;
    const k = Math.floor(h / 15) % 24;
    w[k] += d * d; sum[k] += d * d * h; sat += d * d;
  }
  if (sat < px.length / 4 * .01) return null;
  const k = w.indexOf(Math.max(...w)), h = sum[k] / w[k];
  return `hsl(${Math.round(h)} 72% 56%)`;
}

// =========================================================================
// Entrada: mando, teclado y ratón
// =========================================================================
window.__pad = (name, repeat) => { setInput('pad'); touched(); if (AMB.on) { ambient(false); return; } press(name, repeat); };
window.__padScroll = v => {
  setInput('pad'); touched();
  if (AMB.on) { ambient(false); return; }
  const m = topModal();
  const box = m ? (m.el.querySelector('.body') || m.el) : $('#p-' + S.page);
  box.scrollBy({ top: v * 34, behavior: 'auto' });
};
window.__onPadStatus = s => { S.pad = s; renderPadStatus(); refreshHomeWidgets(); if (S.page === 'settings') softRender(); };
window.__onFullscreen = on => { S.fs = !!on; };
// La combinación del mando minimiza Lanzadera: deshacer lo que abrieran sus botones sueltos.
window.__padCancel = () => { closeAllModals(); const f = document.activeElement; if (f && f.matches && f.matches('input')) f.blur(); };
window.__onShown = () => { touched(); ambient(false); refreshState(); loadExtras(); };
window.__onItemUpdated = it => {
  if (!it || !it.id) return;
  const i = S.items.findIndex(x => x.id === it.id);
  if (i >= 0) S.items[i] = it; else S.items.push(it);
  softRender(); refreshFicha();
};
window.__onAutoArt = p => {
  const el = $('#progress');
  if (!p || p.done >= p.total) { el.classList.remove('on'); return; }
  el.querySelector('span').textContent = `Buscando imágenes ${p.done + 1}/${p.total}${p.name ? ' · ' + p.name : ''}`;
  el.classList.add('on');
};

function press(b, repeat) {
  if ($('#launch').classList.contains('on')) { if (b === 'b' || b === 'a') hideLaunch(); return; }
  const m = topModal();
  if (m && m.onButton && m.onButton(b, repeat) === true) return;
  if (['up', 'down', 'left', 'right'].includes(b)) {
    if (S.moving) { moveItem(b); return; }
    const f = focused();
    if (f && f.dataset.cyc !== undefined && (b === 'left' || b === 'right')) { cycleSetting(f, b === 'left' ? -1 : 1); return; }
    if (f && f.dataset.sel && (b === 'left' || b === 'right')) { selCycle(f, b === 'left' ? -1 : 1); return; }
    move(b); return;
  }
  if (repeat) return;
  switch (b) {
    case 'a': { const f = focused(); if (f) activate(f); else focusFirst(document); break; }
    case 'b': back(); break;
    case 'x': { const f = focused(); if (f) secondary(f, 'x'); break; }
    case 'y': { const f = focused(); if (f) secondary(f, 'y'); break; }
    case 'lb': case 'rb':
      if (m) { m.onTab && m.onTab(b === 'lb' ? -1 : 1); break; }
      if (S.moving) break;
      switchTab(b === 'lb' ? -1 : 1); break;
    case 'lt': case 'rt': for (let i = 0; i < 3; i++) move(b === 'lt' ? 'up' : 'down'); break;
    case 'start': if (!m) openPowerMenu(); else if (m.onStart) m.onStart(); break;
    case 'back': if (!m) openPalette(); break;
    case 'l3': { const f = focused(); if (f && f.dataset.item && !m) { snd('ok'); openFicha(f.dataset.item); } break; }
    case 'guide': closeAllModals(); goPage('home'); break;
    case 'r3': toggleFullscreen(); break;
  }
}

function activate(el) {
  if (el.matches('input,textarea')) {
    if (S.input === 'pad') openOSK(el); else el.focus();
    return;
  }
  if (el.dataset.cyc !== undefined) { cycleSetting(el, 1); return; }
  if (el.dataset.sel) { snd('ok'); selMenu(el); return; }
  const act = el.dataset.act;
  if (act && ACT[act]) { snd(el.dataset.snd || 'ok'); ACT[act](el, el.dataset); }
}
function secondary(el, b) {
  const act = el.dataset['act' + b];
  if (act && ACT[act]) { snd('ok'); ACT[act](el, el.dataset); return; }
  const id = el.dataset.item;
  if (!id || topModal()) return;
  if (b === 'x') openItemMenu(id);
  if (b === 'y') toggleFav(id);
}
function back() {
  if (S.moving) { finishMove(); return; }
  const m = topModal();
  if (m) { snd('back'); if (m.onBack) m.onBack(); else m.close(); return; }
  const f = focused();
  if (f && f.closest('#top')) { if (S.page !== 'home') { snd('back'); goPage('home'); } return; }
  snd('back');
  // Ajustes: desde una opción, B vuelve a la lista de categorías.
  if (S.page === 'settings' && f && f.closest('.sxbody')) { const c = $(`#p-settings [data-key="s:cat:${S.setCat}"]`); if (c) { focusEl(c, { silent: true }); return; } }
  const tab = $(`#top [data-tab="${S.page}"]`);
  if (tab) focusEl(tab, { silent: true });
}

// ---------- Teclado ----------------------------------------------------------
// Flechas para moverse, Intro para abrir, Esc para volver, Tab / Mayús+Tab en
// orden, Inicio / Fin al principio o final de la fila, 1-5 para las secciones,
// Ctrl+← / Ctrl+→ sección anterior / siguiente y, escribiendo letras, se salta
// al juego o elemento cuyo nombre empieza así.
function tabMove(dir) {
  const list = scopeEls();
  if (!list.length) return;
  const cur = focused();
  let i = list.indexOf(cur);
  i = i < 0 ? 0 : (i + dir + list.length) % list.length;
  focusEl(list[i]);
}
function edgeMove(last) {
  const cur = focused();
  const box = (cur && cur.closest('.row, .grid, .settings, .mlist')) || (topModal() ? topModal().el : $('#p-' + S.page));
  const els = [...box.querySelectorAll('[data-f]')].filter(e => scopeEls().includes(e));
  if (els.length) focusEl(last ? els[els.length - 1] : els[0]);
}
const TA = { buf: '', t: 0 };
const fold = s => (s || '').normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().trim();
function elLabel(el) {
  if (el.dataset.item) { const it = byId(el.dataset.item); if (it) return it.name; }
  const b = el.querySelector('b, .name, .lbl b');
  return (b ? b.textContent : el.textContent) || '';
}
function typeAhead(ch) {
  const now = Date.now();
  TA.buf = (now - TA.t > 900 ? '' : TA.buf) + ch;
  TA.t = now;
  const q = fold(TA.buf);
  const list = scopeEls().filter(e => !e.closest('#top') && !e.matches('input,textarea'));
  const cur = focused();
  const start = Math.max(0, list.indexOf(cur));
  // Si se repite la misma letra, va pasando por los que empiezan por ella.
  const same = TA.buf.length > 1 && [...TA.buf].every(c => c === TA.buf[0]);
  const target = same ? fold(TA.buf[0]) : q;
  const order = [...list.slice(start + (same || TA.buf.length === 1 ? 1 : 0)), ...list.slice(0, start + (same || TA.buf.length === 1 ? 1 : 0))];
  const hit = order.find(e => fold(elLabel(e)).startsWith(target)) || order.find(e => fold(elLabel(e)).includes(' ' + target));
  let bub = $('#tabub');
  if (!bub) { bub = document.createElement('div'); bub.id = 'tabub'; document.body.appendChild(bub); }
  bub.textContent = TA.buf;
  bub.classList.toggle('miss', !hit);
  bub.classList.add('on');
  clearTimeout(TA.h);
  TA.h = setTimeout(() => bub.classList.remove('on'), 900);
  if (hit) focusEl(hit);
  else snd('move');
}

document.addEventListener('keydown', e => {
  if (['Shift', 'Control', 'Alt', 'Meta', 'AltGraph'].includes(e.key)) return;
  const t = e.target, inText = t && t.matches && t.matches('input,textarea');
  const m = topModal();
  if (m && m.keyHandler) { m.keyHandler(e); return; }
  if (m && m.osk) { m.osk.key(e); return; }
  setInput('kb');
  const k = e.key;
  if (k.length !== 1 && k !== ' ') TA.buf = ''; // otra tecla corta la búsqueda por nombre
  const ctrl = e.ctrlKey || e.metaKey;
  const go = b => { e.preventDefault(); press(b); };
  if (ctrl && !e.altKey) {
    switch (k.toLowerCase()) {
      case 'k': return go('back');
      case 'f': e.preventDefault(); return m ? undefined : focusSearch();
      case 'i': return go('l3');
      case 'd': return go('y');
      case 'n': e.preventDefault(); return S.page === 'media' ? ACT.addMedia() : ACT.addGame();
      case 'tab': return go(e.shiftKey ? 'lb' : 'rb');
      case 'arrowleft': if (!inText) return go('lb'); return;
      case 'arrowright': if (!inText) return go('rb'); return;
    }
    return;
  }
  switch (k) {
    case 'ArrowUp': return go('up');
    case 'ArrowDown': return go('down');
    case 'ArrowLeft':
      if (inText && !(t.selectionStart === 0 && t.selectionEnd === 0)) return;
      return go('left');
    case 'ArrowRight':
      if (inText && t.selectionStart < t.value.length) return;
      return go('right');
    case 'Enter':
      if (inText) { e.preventDefault(); if (t.dataset.enter && ACT[t.dataset.enter]) ACT[t.dataset.enter](t, t.dataset); else move('down'); return; }
      return go('a');
    case ' ':
      if (inText) return;
      if (TA.buf && Date.now() - TA.t < 900) { e.preventDefault(); typeAhead(' '); return; }
      return go('a');
    case 'Escape': return go('b');
    case 'Backspace': if (!inText) go('b'); return;
    case 'F11': return go('r3');
    case 'F1': return go('start');
    case 'F10': if (e.shiftKey) return go('x'); return;
    case 'Tab': e.preventDefault(); return tabMove(e.shiftKey ? -1 : 1);
    case 'PageUp': return go('lt');
    case 'PageDown': return go('rt');
    case 'Home': if (!inText) { e.preventDefault(); edgeMove(false); } return;
    case 'End': if (!inText) { e.preventDefault(); edgeMove(true); } return;
    case 'ContextMenu': return go('x');
    case 'Delete': { const f = focused(); if (!inText && f && f.dataset.item && !m) { e.preventDefault(); openItemMenu(f.dataset.item); } return; }
  }
  if (inText || e.altKey) return;
  if (k === '/') return go('back');
  // 1-5: ir directamente a una sección.
  if (!m && /^[1-9]$/.test(k) && !(TA.buf && Date.now() - TA.t < 900)) {
    const pk = PAGES_KEYS[+k - 1];
    if (pk) { e.preventDefault(); snd('tab'); goPage(pk, { focusTab: false }); }
    return;
  }
  // Letras: saltar al elemento por su nombre.
  if (k.length === 1 && /[\p{L}\p{N}]/u.test(k)) { e.preventDefault(); typeAhead(k); }
});

// Ratón
document.addEventListener('mouseover', e => {
  if (S.input !== 'mouse' || Date.now() - lastMouse > 400) return;
  const el = e.target.closest('[data-f]');
  if (el && scopeEls().includes(el) && !el.matches('input,textarea')) focusEl(el, { scroll: false, silent: true });
});
document.addEventListener('click', e => {
  const ra = e.target.closest('.rowarrow');
  if (ra) { setInput('mouse'); pageRow(ra); return; }
  const inf = e.target.closest('[data-info]');
  if (inf) { setInput('mouse'); snd('ok'); openFicha(inf.dataset.info); return; }
  const h = e.target.closest('[data-hint]');
  if (h) { press(h.dataset.hint); return; }
  const el = e.target.closest('[data-f]');
  if (!el) return;
  setInput('mouse');
  if (!scopeEls().includes(el)) return;
  focusEl(el, { scroll: false, silent: true });
  if (!el.matches('input,textarea')) activate(el);
});
document.addEventListener('contextmenu', e => {
  e.preventDefault();
  const el = e.target.closest('[data-f]');
  if (el && scopeEls().includes(el)) { setInput('mouse'); focusEl(el, { scroll: false, silent: true }); secondary(el, 'x'); }
});
document.addEventListener('focusin', e => {
  const el = e.target.closest && e.target.closest('[data-f]');
  if (el && !el.classList.contains('focus') && scopeEls().includes(el)) focusEl(el, { scroll: false, silent: true });
});
document.addEventListener('mousedown', e => { if (e.button === 3) { e.preventDefault(); press('b'); } });

// ---------- Ayudas de la barra inferior ---------------------------------------
function updateHints() {
  const m = topModal();
  const f = focused();
  const h = [];
  const add = (b, label) => { if (label) h.push(`<button class="hint" data-hint="${b}">${glyph(b)}<span>${esc(label)}</span></button>`); };
  if (m && m.osk) {
    add('a', 'Pulsar tecla'); add('x', 'Borrar'); add('y', 'Espacio'); add('lb', 'Mayúsculas'); add('rb', 'Símbolos'); add('start', 'Aceptar'); add('b', 'Cerrar');
  } else {
    if (S.moving) { add('dpad', 'Mover'); add('a', 'Colocar aquí'); add('b', 'Terminar'); }
    else {
      const isInput = f && f.matches('input,textarea');
      add('a', f ? (f.dataset.ha || (isInput ? (S.input === 'pad' ? 'Escribir' : '') : 'Seleccionar')) : '');
      if (f && (f.dataset.cyc !== undefined || f.dataset.sel)) add('dpad', 'Cambiar');
      add('x', f && f.dataset.hx);
      add('y', f && f.dataset.hy);
      if (!m && f && f.dataset.item && (byId(f.dataset.item) || {}).section !== 'media' && f.dataset.act !== 'ficha') add('l3', 'Ficha');
      if (m) { add('b', m.backLabel || 'Cerrar'); if (m.tabsLabel) add('lb', m.tabsLabel); }
      else {
        add('b', f && f.closest('#top') ? (S.page !== 'home' ? 'Inicio' : '') : 'Atrás');
        if (S.input !== 'mouse') { add('lb', 'Sección anterior'); add('rb', 'Siguiente'); }
      }
    }
  }
  const right = [];
  if (!m && !S.moving) {
    if (S.input === 'kb' && ['games', 'media'].includes(S.page)) right.push(`<span class="hint"><span class="g key">A-Z</span><span>Ir por nombre</span></span>`);
    right.push(`<button class="hint" data-hint="back">${glyph('back')}<span>Buscar</span></button>`);
    right.push(`<button class="hint" data-hint="start">${glyph('start')}<span>Menú</span></button>`);
  }
  $('#hints').innerHTML = h.join('') + '<span class="sp"></span>' + right.join('');
}

// =========================================================================
// Páginas
// =========================================================================
function renderTabs() {
  const ft = focused(); const ftab = ft && ft.classList.contains('tab') ? ft.dataset.tab : null;
  renderTopButtons();
  $('#tabs').innerHTML = `<span class="tabhint">${glyph('lb')}</span>` + tabsNow().map(([k, label, icon]) =>
    `<button class="tab ${S.page === k ? 'on' : ''}" data-f data-act="tab" data-tab="${k}" data-key="tab:${k}" data-snd="tab" data-ha="Abrir">${ic(icon)}${label}</button>`).join('') +
    `<span class="tabhint">${glyph('rb')}</span>`;
  if (ftab) { const t = $(`.tab[data-tab="${ftab}"]`); if (t) { t.classList.add('focus'); t.focus({ preventScroll: true }); } }
}

// Botones de la barra superior: Pantallas (con el modo activo) y Ajustes.
function renderTopButtons() {
  const d = $('#dpill'), g = $('#gearbtn');
  if (!d || !g) return;
  const act = S.ms && S.ms.config && (S.ms.config.modes || []).find(m => m.id === S.ms.config.lastMode);
  const col = act ? act.color || '#4f8cff' : '#64748b';
  d.style.setProperty('--mc', col);
  d.innerHTML = `${ic('monitor')}<span class="dpt"><small>Pantallas</small><b>${esc(act ? act.name : 'Modos de pantalla')}</b></span><span class="dpdot"></span>`;
  d.classList.toggle('on', S.page === 'displays');
  g.innerHTML = ic('gear');
  g.classList.toggle('on', S.page === 'settings');
}
function goPage(p, opt = {}) {
  if (p === 'domotica' && S.set.hideDomotica) p = 'home';
  if (S.moving) finishMove();
  const changed = S.page !== p;
  S.page = p;
  document.body.dataset.page = p;
  document.body.classList.remove('deep');
  $$('.page').forEach(el => el.classList.toggle('on', el.id === 'p-' + p));
  renderTabs();
  renderPage(p);
  if (opt.focusTab) { focusEl($(`#top [data-tab="${p}"]`), { silent: true }); }
  else if (changed || !focused()) {
    // En Juegos y Multimedia se empieza en la biblioteca, no en la barra de herramientas.
    const pg = $('#p-' + p);
    const remembered = S.pageFocus[p] && pg.querySelector(`[data-key="${CSS.escape(S.pageFocus[p])}"]`);
    const firstCard = !remembered && (pg.querySelector('.grid [data-f]') || [...pg.querySelectorAll('[data-f]')].find(e => !e.matches('input,textarea')));
    if (firstCard) focusEl(firstCard, { silent: true, instant: true });
    else focusFirst(pg, S.pageFocus[p]);
  }
  if (p !== 'home' && p !== 'games' && p !== 'media') setBg(null);
  if (p === 'home') setBg(byId(S.heroId));
  updateHints();
}
function switchTab(d) {
  const T = tabsNow();
  const i = T.findIndex(t => t[0] === S.page);
  const n = T[(i + d + T.length) % T.length][0];
  snd('tab');
  const onTop = focused() && focused().closest('#top');
  goPage(n, { focusTab: onTop });
}

function renderPage(p) {
  ({ home: renderHome, games: renderGames, media: renderMedia, displays: renderDisplays, settings: renderSettings, domotica: renderDomotica, activity: renderActivity })[p]();
  requestAnimationFrame(() => updateRowArrows());
}

// Vuelve a pintar la página actual conservando el foco.
let softT = 0;
function softRender() {
  clearTimeout(softT);
  softT = setTimeout(() => {
    if (!S.ready) return;
    const f = focused();
    const key = f && f.dataset.key;
    const page = $('#p-' + S.page);
    const st = page.scrollTop;
    const rows = {}; $$('.row[data-rowkey]', page).forEach(r => rows[r.dataset.rowkey] = r.scrollLeft);
    const inModal = topModal();
    if (S.page === 'games' && f && f.dataset.key === 'g:q') { renderGameGrid(); return; }
    if (S.page === 'media' && f && f.dataset.key === 'm:q') { renderMediaGrid(); return; }
    renderPage(S.page);
    page.scrollTop = st;
    $$('.row[data-rowkey]', page).forEach(r => { if (rows[r.dataset.rowkey] != null) r.scrollLeft = rows[r.dataset.rowkey]; });
    if (!inModal) {
      const el = key && document.querySelector(`[data-key="${CSS.escape(key)}"]`);
      if (el) focusEl(el, { silent: true, scroll: false }); else if (!focused()) focusFirst(page);
    }
  }, 30);
}

// ---------- Arte de las tarjetas ---------------------------------------------------
function genArt(it, wide) {
  const c = it.color || hashColor(it.name);
  const bg = `background:linear-gradient(150deg,${shade(c, 0.12)},${shade(c, -0.55)})`;
  if (wide) {
    return `<div class="gen" style="${bg}">${it.logo ? `<div class="ico"><img src="${img(it.logo)}" alt=""></div>` : ''}<div class="tt">${esc(it.name)}</div></div>`;
  }
  return `<div class="gen" style="${bg}"><div class="ini">${esc(initials(it.name))}</div>${it.logo ? `<div class="logo"><img src="${img(it.logo)}" alt=""></div>` : ''}<div class="tt">${esc(it.name)}</div></div>`;
}
function metaLine(it) {
  const t = it.playSeconds ? playTime(it.playSeconds) : '';
  if (it.lastPlayed) return [relTime(it.lastPlayed), t].filter(Boolean).join(' · ');
  return [it.platform, it.section === 'media' ? '' : 'Sin estrenar'].filter(Boolean).join(' · ');
}
function gameCard(it, ctx) {
  const art = it.cover ? `<img src="${img(it.cover)}" alt="" loading="lazy" onerror="this.replaceWith(document.createRange().createContextualFragment(window.__gen('${it.id}')))">` : genArt(it);
  const gone = isMissing(it), a = achOf(it), on = isPlaying(it.id);
  return `<button class="card${S.moving && S.moving.id === it.id ? ' moving' : ''}${gone ? ' gone' : ''}" data-f data-item="${it.id}" data-act="launch" data-key="${ctx}:${it.id}" data-ha="${it.kind === 'url' ? 'Abrir' : 'Jugar'}" data-hx="Opciones" data-hy="${it.favorite ? 'Quitar de favoritos' : 'Favorito'}">
    <div class="art">${art}${it.favorite ? `<span class="badge">${ic('starf')}</span>` : ''}${on ? '<span class="plat live">Jugando</span>' : gone ? '<span class="plat">No está en este PC</span>' : ''}${it.hidden ? '<div class="hiddenmark">Oculto</div>' : ''}${a ? `<span class="cach" title="${a[0]} de ${a[1]} logros"><i style="width:${a[0] / a[1] * 100}%"></i></span>` : ''}<span class="cinfo" data-info="${it.id}" title="Ver ficha">${ic('info')}</span></div>
    <div class="name">${esc(it.name)}</div><div class="meta">${esc(metaLine(it)) || '&nbsp;'}</div></button>`;
}
window.__gen = id => { const it = byId(id); return it ? genArt(it, it.section === 'media') : ''; };
function mediaTile(it, ctx) {
  const art = it.cover ? `<img src="${img(it.cover)}" alt="" loading="lazy">` : genArt(it, true);
  return `<button aria-label="${esc(it.name)}" class="tile${S.moving && S.moving.id === it.id ? ' moving' : ''}" data-f data-item="${it.id}" data-act="launch" data-key="${ctx}:${it.id}" data-ha="Abrir" data-hx="Opciones" data-hy="${it.favorite ? 'Quitar de favoritos' : 'Favorito'}">
    <div class="art">${art}${it.kind === 'url' ? `<span class="ext">${ic('ext')}</span>` : ''}${it.favorite ? `<span class="badge" style="right:auto;left:.5rem">${ic('starf')}</span>` : ''}${it.hidden ? '<div class="hiddenmark">Oculto</div>' : ''}</div>
    <div class="name">${it.cover ? esc(it.name) : esc(it.lastPlayed ? relTime(it.lastPlayed) : 'Sin abrir todavía')}</div></button>`;
}
function addCard(kind, key, label) {
  const cls = kind === 'media' ? 'tile' : 'card';
  return `<button class="${cls} addcard" data-f data-act="${kind === 'media' ? 'addMedia' : 'addGame'}" data-key="${key}" data-ha="Añadir"><div class="art"><div>${ic('plus')}${label}</div></div><div class="name">&nbsp;</div></button>`;
}

// ---------- Inicio --------------------------------------------------------------
function greeting() {
  const h = new Date().getHours();
  const g = h < 6 ? 'Buenas noches' : h < 13 ? 'Buenos días' : h < 21 ? 'Buenas tardes' : 'Buenas noches';
  return S.set.userName ? `${g}, ${S.set.userName}` : g;
}
function heroItem() {
  let it = byId(S.heroId);
  if (!it) {
    const g = games();
    it = sortItems(g.filter(x => x.lastPlayed), 'recent')[0] || g.find(x => x.favorite) || g[0] || medias()[0];
    S.heroId = it ? it.id : null;
  }
  return it;
}
function renderHero() {
  const box = $('#hero');
  if (!box) return;
  const it = heroItem();
  const top = `<p class="hgreet">${esc(greeting())}<span>${esc(longDate())}</span></p>`;
  if (!it) {
    box.innerHTML = `${top}<h1>Trae aquí tus juegos</h1>
      <p class="habout">Lanzadera encuentra lo que tienes instalado de Steam, Epic, GOG y Ubisoft, y le pone carátula. También puedes añadir cualquier programa a mano.</p>
      <div class="acts"><button class="btn big pri" data-f data-act="import" data-key="hero:import">${ic('import')}Importar juegos instalados</button><button class="btn big glass" data-f data-act="addGame" data-key="hero:add">${ic('plus')}Añadir juego</button></div>`;
    return;
  }
  const f = focused(), fk = f && box.contains(f) ? f.dataset.key : null;
  const isMedia = it.section === 'media', a = achOf(it), p = isPlaying(it.id);
  const facts = [];
  if (p) facts.push(`<span class="live">Jugando ahora · ${esc(sinceText(p.start))}</span>`);
  if (it.platform) facts.push(`<span>${esc(it.platform)}</span>`);
  if (!p) facts.push(`<span>${it.lastPlayed ? esc(relTime(it.lastPlayed)) : isMedia ? 'Sin abrir todavía' : 'Sin estrenar'}</span>`);
  if (it.playSeconds) facts.push(`<span>${esc(playTime(it.playSeconds))}</span>`);
  if (a) facts.push(`<span class="hach">${ic('trophy')}${a[0]} de ${a[1]}<span class="meter"><i style="width:${a[0] / a[1] * 100}%"></i></span></span>`);
  if (!isMedia && isMissing(it)) facts.push(`<span class="gone">${ic('alert')}No está en este PC</span>`);
  box.innerHTML = `${top}
    <div class="hid" data-id="${it.id}">${it.logo && !isMedia ? `<div class="logo"><img src="${img(it.logo)}" alt="${esc(it.name)}"></div>` : `<h1>${esc(it.name)}</h1>`}
    <div class="facts">${facts.join('')}</div>
    <p class="habout"></p></div>
    <div class="acts">${p ? `<button class="btn big pri hplay" data-f data-act="backToGame" data-id="${it.id}" data-key="hero:play" data-ha="Volver al juego">${ic('play')}Volver al juego</button>`
      : `<button class="btn big pri hplay" data-f data-act="launch" data-id="${it.id}" data-key="hero:play" data-ha="${isMedia ? 'Abrir' : 'Jugar'}">${ic('play')}${isMedia ? 'Abrir' : 'Jugar'}</button>`}
    ${isMedia ? '' : `<button class="btn big glass" data-f data-act="ficha" data-id="${it.id}" data-key="hero:ficha" data-ha="Ver ficha">${ic('info')}Ver ficha</button>`}
    <button class="btn big glass ico" data-f data-act="itemMenu" data-id="${it.id}" data-key="hero:opts" data-ha="Opciones" aria-label="Opciones" title="Opciones">${ic('dots')}</button></div>`;
  if (fk) { const el = box.querySelector(`[data-key="${fk}"]`); if (el) focusEl(el, { silent: true, scroll: false }); }
  if (!isMedia) {
    clearTimeout(S.heroT);
    S.heroT = setTimeout(async () => {
      const g = await infoOf(it.id), el = $('#hero .hid');
      if (g && el && el.dataset.id === it.id) { const h = el.querySelector('.habout'); h.textContent = g.about; h.classList.add('on'); }
    }, INFO[it.id] ? 0 : 350);
  }
}
function longDate() {
  const d = new Date();
  const s = d.toLocaleDateString('es-ES', { weekday: 'long', day: 'numeric', month: 'long' });
  return s.charAt(0).toUpperCase() + s.slice(1);
}
// Panel de estado de Inicio: modo, sonido, mando y biblioteca.
function homeWidgets() {
  const act = S.ms && S.ms.config && (S.ms.config.modes || []).find(m => m.id === S.ms.config.lastMode);
  const p = S.pad || {};
  const padOn = p.connected && p.connected.length;
  const out = S.audio && (S.audio.outputs || []).find(d => d.default);
  const w = (act_, key, icon, color, cap, val, sub) => `<button class="hw" style="--wc:${color}" data-f ${act_} data-key="${key}" data-ha="Abrir"><span class="hwi">${ic(icon)}</span><span class="hwt"><small>${cap}</small><b>${esc(val)}</b><em>${esc(sub)}</em></span></button>`;
  return `<div class="hwrap">
    ${w('data-act="tab" data-tab="displays"', 'h-w:mode', 'monitor', act ? act.color || '#4f8cff' : '#94a3b8', 'Pantallas', act ? act.name : 'Sin modo', act && act.hotkey ? 'Atajo ' + act.hotkey : 'Cambia de modo')}
    ${w('data-act="__hwsound"', 'h-w:sound', 'speaker', '#94a3b8', 'Sonido', out ? out.name : 'Salida de sonido', 'Dispositivos y mezclador')}
    ${w('data-act="__sctl"', 'h-w:pad', 'pad', padOn ? '#3ddc84' : '#94a3b8', 'Mando', padOn ? 'Conectado' : 'Sin mando', padOn ? (p.wired ? 'Con cable' : p.battery >= 0 ? 'Batería ' + ['vacía', 'baja', 'media', 'llena'][p.battery] : 'Inalámbrico') : 'Ver controles')}
    <div class="hw pcw" id="pcw" role="group" aria-label="Estado del PC">${pcMeters()}</div>
  </div>`;
}
function refreshHomeWidgets() {
  const w = $('#p-home .hwrap'); if (!w) return;
  const f = focused(); const k = f && f.closest('.hwrap') ? f.dataset.key : null;
  w.outerHTML = homeWidgets();
  if (k) { const el = $(`#p-home [data-key="${CSS.escape(k)}"]`); if (el) focusEl(el, { silent: true, scroll: false }); }
}
function row(key, title, count, cards) {
  return `<div class="sec"><h2>${title}${count != null ? `<span class="n">${count}</span>` : ''}</h2></div><div class="rowwrap"><span class="rowprog"><i></i></span><button class="rowarrow l" tabindex="-1" aria-label="Anteriores"><span class="knob">${ic('chev')}</span></button><div class="row" data-rowkey="${key}">${cards}</div><button class="rowarrow r" tabindex="-1" aria-label="Siguientes"><span class="knob">${ic('chev')}</span></button></div>`;
}
// Flechas de las filas: con el ratón se pasa de página sin teclado ni mando.
function updateRowArrows(root) {
  $$('.rowwrap', root || document).forEach(w => {
    const r = w.querySelector('.row');
    const max = r.scrollWidth - r.clientWidth;
    const L = r.scrollLeft > 4, R = r.scrollLeft < max - 4;
    w.querySelector('.rowarrow.l').classList.toggle('on', L);
    w.querySelector('.rowarrow.r').classList.toggle('on', R);
    w.classList.toggle('more-l', L);
    w.classList.toggle('more-r', R);
    const th = w.querySelector('.rowprog i');
    if (th && r.scrollWidth > 0) {
      const vis = Math.min(1, r.clientWidth / r.scrollWidth);
      th.style.width = (vis * 100).toFixed(2) + '%';
      th.style.left = (max > 0 ? (r.scrollLeft / max) * (1 - vis) * 100 : 0).toFixed(2) + '%';
    }
  });
}
function pageRow(btn) {
  const r = btn.parentElement.querySelector('.row');
  const dir = btn.classList.contains('l') ? -1 : 1;
  r.scrollBy({ left: dir * Math.max(200, r.clientWidth * 0.85), behavior: 'smooth' });
  snd('move');
}
document.addEventListener('scroll', e => { if (e.target.classList && e.target.classList.contains('row')) updateRowArrows(e.target.parentElement.parentElement); }, true);
window.addEventListener('resize', () => updateRowArrows());
// Si el ratón se queda quieto, las flechas se esconden; al moverlo, vuelven.
let idleT = 0;
document.addEventListener('mousemove', () => {
  document.body.classList.remove('mouseidle');
  clearTimeout(idleT);
  idleT = setTimeout(() => document.body.classList.add('mouseidle'), 1600);
}, { passive: true });
// Rueda del ratón sobre una fila: la mueve de lado (Mayús+rueda o rueda horizontal también).
document.addEventListener('wheel', e => {
  const r = e.target.closest && e.target.closest('.row');
  if (!r || r.scrollWidth <= r.clientWidth + 4) return;
  if (Math.abs(e.deltaX) > Math.abs(e.deltaY)) return; // el panel táctil ya lo hace solo
  if (!e.shiftKey) return;
  e.preventDefault();
  r.scrollBy({ left: e.deltaY, behavior: 'auto' });
}, { passive: false });
function renderHome() {
  const g = games(), m = medias();
  const recent = sortItems(g.filter(x => x.lastPlayed), 'recent');
  // El muelle siempre va lleno: lo último jugado y, detrás, favoritos y novedades.
  const rest = sortItems(g.filter(x => !x.lastPlayed), 'added').sort((a, b) => (b.favorite ? 1 : 0) - (a.favorite ? 1 : 0));
  const dock = [...recent, ...rest].slice(0, 14);
  const inDock = new Set(dock.slice(0, 7));
  const favs = sortItems(g.filter(x => x.favorite), 'az');
  const fresh = sortItems(g.filter(x => !x.lastPlayed && !isMissing(x) && !inDock.has(x)), 'added').slice(0, 20);
  if (!S.audio && typeof loadAudio === 'function') setTimeout(loadAudio, 0);
  let html = `<div class="stage"><div class="hero" id="hero"></div>`;
  if (g.length) html += `<div class="dock">` + row('recent', recent.length ? 'Seguir jugando' : 'Tus juegos', null, dock.map(i => gameCard(i, 'h-rec')).join('') +
    `<button class="card addcard" data-f data-act="tab" data-tab="games" data-key="h-rec:all" data-ha="Ver"><div class="art"><div>${ic('library')}Ver los ${g.length}</div></div><div class="name">&nbsp;</div></button>`) + '</div>';
  html += `</div>${homeWidgets()}`;
  html += row('media', 'Multimedia', null, sortItems(m, S.set.mediaSort).map(i => mediaTile(i, 'h-med')).join('') + addCard('media', 'h-med:add', 'Añadir servicio'));
  if (favs.length) html += row('favs', 'Favoritos', favs.length, favs.map(i => gameCard(i, 'h-fav')).join(''));
  if (fresh.length > 2) html += row('fresh', 'Sin estrenar', fresh.length, fresh.map(i => gameCard(i, 'h-new')).join(''));
  if (modes().length) html += row('modes', 'Modos de pantalla', null, modes().map(mm => modeCard(mm, 'h-mode', true)).join(''));
  $('#p-home').innerHTML = html;
  renderHero();
  if (!S.pc) { pcTick(true); setTimeout(pcTick, 900, true); }
}
$('#p-home').addEventListener('scroll', e => document.body.classList.toggle('deep', e.target.scrollTop > e.target.clientHeight * .25), { passive: true });

// ---------- Juegos --------------------------------------------------------------
function gamesFiltered() {
  let list = S.gf === 'hidden' ? S.items.filter(i => i.section !== 'media' && i.hidden) : games();
  if (S.gf === 'fav') list = list.filter(i => i.favorite);
  else if (S.gf === 'new') list = list.filter(i => !i.lastPlayed);
  else if (S.gf === 'gone') list = list.filter(isMissing);
  else if (S.gf.startsWith('t:')) list = list.filter(i => (i.tags || []).includes(S.gf.slice(2)));
  else if (S.gf.startsWith('p:')) list = list.filter(i => (i.platform || 'Sin plataforma') === S.gf.slice(2));
  if (S.gq) { const q = norm(S.gq); list = list.filter(i => norm(i.name).includes(q)); }
  return sortItems(list, S.set.gamesSort || 'recent');
}
function renderGames() {
  const g = games();
  const plats = {}, tags = {};
  g.forEach(i => { const p = i.platform || 'Sin plataforma'; plats[p] = (plats[p] || 0) + 1; (i.tags || []).forEach(t => tags[t] = (tags[t] || 0) + 1); });
  const hiddenN = S.items.filter(i => i.section !== 'media' && i.hidden).length;
  const count = f => g.filter(f).length;
  const chip = (k, label, n, icon) => n || S.gf === k || k === 'all' ? `<button class="chip gchip ${S.gf === k ? 'on' : ''}" data-f data-act="gfilter" data-v="${esc(k)}" data-key="g:f:${esc(k)}" data-ha="Filtrar">${icon ? ic(icon) : ''}${esc(label)}<span class="gcn">${n}</span></button>` : '';
  const sep = '<span class="csep"></span>';
  const sortLabel = (SORTS.games.find(s => s[0] === (S.set.gamesSort || 'recent')) || SORTS.games[0])[1];
  const sorted = Object.keys(plats).sort();
  $('#p-games').innerHTML = `
    <div class="phead toolbar">
      <h1>Juegos</h1>
      <label class="search gsearch" data-key="g:qbox">${ic('search')}<input id="gq" data-f data-key="g:q" placeholder="Buscar en tu biblioteca" value="${esc(S.gq)}" spellcheck="false" autocomplete="off" aria-label="Buscar en tu biblioteca"></label>
      <button class="btn flat" data-f data-act="sortMenu" data-sec="games" data-key="g:sort" data-ha="Cambiar orden">${ic('sort')}${esc(sortLabel)}</button>
      <div class="spacer"></div>
      <button class="btn flat" data-f data-act="random" data-key="g:random" data-ha="Elegir por mí">${ic('dice')}Elige por mí</button>
      <button class="btn flat" data-f data-act="import" data-key="g:import" data-ha="Importar">${ic('import')}Importar</button>
      <button class="btn pri" data-f data-act="addGame" data-key="g:add" data-ha="Añadir">${ic('plus')}Añadir juego</button>
    </div>
    <div class="chips gchips toolbar">${chip('all', 'Todos', g.length)}${chip('fav', 'Favoritos', count(i => i.favorite), 'starf')}${chip('new', 'Sin estrenar', count(i => !i.lastPlayed))}${chip('gone', 'No están en este PC', count(isMissing))}
      ${Object.keys(tags).length ? sep + Object.keys(tags).sort((a, b) => a.localeCompare(b, 'es')).map(t => chip('t:' + t, t, tags[t], 'tag')).join('') : ''}
      ${sorted.length > 1 ? sep + sorted.map(p => chip('p:' + p, p, plats[p])).join('') : ''}${hiddenN ? sep + chip('hidden', 'Ocultos', hiddenN) : ''}</div>
    <div class="grid" id="ggrid"></div>`;
  $('#gq').addEventListener('input', e => { S.gq = e.target.value; renderGameGrid(); });
  renderGameGrid();
}
function renderGameGrid() {
  const list = gamesFiltered();
  const el = $('#ggrid');
  if (!el) return;
  if (!list.length) {
    el.innerHTML = `<div class="empty" style="grid-column:1/-1">${S.gq || S.gf !== 'all' ? `<h3>No hay resultados</h3><div>Prueba con otro nombre o filtro.</div>` :
      `<h3>Todavía no hay juegos</h3><div>Importa los que ya tienes instalados o añádelos a mano.</div><div class="acts"><button class="btn pri" data-f data-act="import" data-key="g:e:import">${ic('import')}Importar instalados</button><button class="btn" data-f data-act="addGame" data-key="g:e:add">${ic('plus')}Añadir juego</button></div>`}</div>`;
    return;
  }
  el.innerHTML = list.map(i => gameCard(i, 'g')).join('') + (S.gq || S.gf !== 'all' ? '' : addCard('games', 'g:addcard', 'Añadir juego'));
}

// ---------- Multimedia --------------------------------------------------------------
function renderMedia() {
  const sortLabel = (SORTS.media.find(s => s[0] === (S.set.mediaSort || 'manual')) || SORTS.media[0])[1];
  $('#p-media').innerHTML = `
    <div class="phead toolbar">
      <h1>Multimedia</h1>
      <label class="search gsearch">${ic('search')}<input id="mq" data-f data-key="m:q" placeholder="Buscar servicio" value="${esc(S.mq)}" spellcheck="false" autocomplete="off" aria-label="Buscar servicio"></label>
      <button class="btn flat" data-f data-act="sortMenu" data-sec="media" data-key="m:sort" data-ha="Cambiar orden">${ic('sort')}${esc(sortLabel)}</button>
      <div class="spacer"></div>
      <button class="btn pri" data-f data-act="addMedia" data-key="m:add" data-ha="Añadir">${ic('plus')}Añadir servicio</button>
    </div>
    <div class="grid tiles mgrid2" id="mgrid"></div>`;
  $('#mq').addEventListener('input', e => { S.mq = e.target.value; renderMediaGrid(); });
  renderMediaGrid();
}
function renderMediaGrid() {
  let list = medias();
  if (S.mq) { const q = norm(S.mq); list = list.filter(i => norm(i.name).includes(q)); }
  list = sortItems(list, S.set.mediaSort || 'manual');
  const el = $('#mgrid');
  if (!el) return;
  el.innerHTML = list.map(i => mediaTile(i, 'm')).join('') + (S.mq ? '' : addCard('media', 'm:addcard', 'Añadir servicio o web'));
  if (!list.length && S.mq) el.innerHTML = `<div class="empty" style="grid-column:1/-1"><h3>No hay resultados</h3></div>`;
}

function focusSearch() {
  if (S.page !== 'games' && S.page !== 'media') goPage('games');
  const inp = $(S.page === 'media' ? '#mq' : '#gq');
  if (!inp) return;
  focusEl(inp);
  if (S.input === 'pad') openOSK(inp); else inp.focus();
}

// =========================================================================
// Acciones
// =========================================================================
const ACT = {
  tab: (el, d) => goPage(d.tab, { focusTab: !!el.closest('#top') }),
  launch: (el, d) => launch(d.id || d.item),
  itemMenu: (el, d) => openItemMenu(d.id || d.item),
  powerMenu: () => openPowerMenu(),
  addGame: () => openAddGame(),
  addMedia: () => openAddMedia(),
  import: () => openImport(),
  gfilter: (el, d) => { S.gf = d.v; renderGames(); focusFirst($('#p-games'), 'g:f:' + d.v); },
  sortMenu: (el, d) => openSortMenu(d.sec),
};

async function launch(id) {
  const it = byId(id);
  if (!it) return;
  if (S.moving) return;
  showLaunch(it);
  snd('launch');
  try {
    await call('launch', id);
    call('vibrate', 90).catch(() => { });
    setTimeout(hideLaunch, 2600);
  } catch (e) {
    hideLaunch(); snd('err'); toast(e.message, 'err');
  }
}
function showLaunch(it) {
  const media = it.section === 'media';
  const pv = it.cover ? `<img src="${img(it.cover)}" alt="">` : genArt(it, media);
  $('#launch .box').innerHTML = `<div class="pv ${media ? 'wide' : 'cover'}">${pv}</div><h2>${media ? 'Abriendo' : 'Iniciando'} ${esc(it.name)}</h2><div class="lbar"><i></i></div>
    ${it.displayMode && modeById(it.displayMode) && S.ms.config.lastMode !== it.displayMode ? `<div class="sub">${ic('monitor')} Cambiando a ${esc(modeById(it.displayMode).name)}…</div>` : ''}
    <div class="sub">${S.set.minimizeOnLaunch ? 'Lanzadera se minimizará. Muéstrala u ocúltala con ' + (S.set.summonCombo === 'off' ? 'su icono' : comboLabel(S.set.summonCombo)) + '.' : ''}</div>`;
  const L = $('#launch');
  L.style.setProperty('--bgi', it.hero ? `url("${img(it.hero)}")` : 'none');
  L.classList.add('on');
}
function hideLaunch() { $('#launch').classList.remove('on'); }
function comboLabel(c) { return ({ 'back+start': 'View + Menú', guide: 'el botón Xbox', 'lb+rb+start': 'LB + RB + Menú', 'lb+rb+back': 'LB + RB + View' })[c] || ''; }

// replaceItem: el servidor omite los campos en «false», así que se sustituye
// el elemento entero (y se fija el valor cambiado) en vez de mezclarlo.
function replaceItem(it, up, fix) {
  for (const k of Object.keys(it)) delete it[k];
  Object.assign(it, up || {}, fix || {});
}
async function toggleFav(id) {
  const it = byId(id);
  if (!it) return;
  try {
    const on = !it.favorite;
    const up = await call('setFavorite', id, on);
    replaceItem(it, up, { favorite: on });
    snd('ok');
    toast(it.favorite ? `${it.name} añadido a favoritos` : `${it.name} quitado de favoritos`, 'ok', it.favorite ? 'starf' : 'star');
    softRender();
  } catch (e) { toast(e.message, 'err'); }
}

async function refreshState() {
  try {
    const st = await call('state');
    S.st = st; S.items = st.items || []; S.set = st.settings || {}; S.pad = st.pad || S.pad; S.fs = st.fullscreen; S.playing = st.playing || []; S.upd = st.update; renderNow(); renderUpd();
    applySettings(); renderPadStatus(); softRender();
  } catch (e) { }
}

async function saveSettings(patch) {
  Object.assign(S.set, patch);
  applySettings();
  try { await call('saveSettings', S.set); } catch (e) { toast(e.message, 'err'); }
}
function applySettings() {
  const r = document.documentElement.style;
  const ac = S.set.accent || '#7c5cff';
  r.setProperty('--ac', ac); r.setProperty('--acr', rgb(ac)); r.setProperty('--ac2', shade(ac, 0.35));
  const size = { s: ['9.5rem', '14rem'], m: ['11.5rem', '17rem'], l: ['14rem', '21rem'] }[S.set.cardSize || 'm'] || ['11.5rem', '17rem'];
  r.setProperty('--cover-w', size[0]); r.setProperty('--tile-w', size[1]);
  document.body.classList.toggle('plain', S.set.background === 'plain');
  document.body.classList.toggle('calm', !!S.set.lessMotion);
  $('#greet').textContent = S.st.portable ? 'Versión portable (pruebas)' : '';
}

async function toggleFullscreen() {
  try { S.fs = await call('toggleFullscreen'); } catch (e) { }
}

// ---------- Reloj y mando ------------------------------------------------------------
function tick() {
  const d = new Date();
  $('#clock').textContent = d.toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit', hour12: S.set.clock24 === false });
}
function renderPadStatus() {
  const p = S.pad || {};
  const on = p.connected && p.connected.length;
  let bat = '';
  if (on && p.battery >= 0) bat = `<span class="bat" title="Batería">${[0, 1, 2].map(i => `<i class="${p.battery > i ? 'on' : ''}"></i>`).join('')}</span>`;
  $('#padst').className = 'padst' + (on ? '' : ' off');
  $('#padst').innerHTML = ic('pad') + (on ? (p.connected.length > 1 ? `<b>${p.connected.length}</b>` : '') + bat : '');
  $('#padst').title = on ? 'Mando conectado' + (p.wired ? ' (con cable)' : '') : 'Ningún mando conectado';
}

// ---------- Avisos -----------------------------------------------------------------------
function toast(msg, type = 'ok', icon) {
  const t = document.createElement('div');
  t.className = 'toast ' + (type === 'err' ? 'err' : '');
  t.innerHTML = ic(icon || (type === 'err' ? 'alert' : 'check')) + `<span>${esc(msg)}</span>`;
  t.firstChild.style.color = type === 'err' ? 'var(--bad)' : 'var(--ok)';
  $('#toasts').append(t);
  setTimeout(() => { t.style.transition = 'opacity .3s'; t.style.opacity = 0; setTimeout(() => t.remove(), 300); }, type === 'err' ? 5000 : 2800);
}

// =========================================================================
// Modales
// =========================================================================
function openModal(o) {
  const layer = document.createElement('div');
  layer.className = 'layer';
  layer.innerHTML = `<div class="dlg ${o.cls || ''}" style="${o.style || ''}">${o.html}</div>`;
  $('#modals').append(layer);
  const prevKey = focused() && focused().dataset.key;
  const prevEl = focused();
  if (prevEl) prevEl.classList.remove('focus');
  const m = {
    layer, el: layer.firstElementChild, onBack: o.onBack, onButton: o.onButton, onTab: o.onTab, onStart: o.onStart,
    backLabel: o.backLabel, tabsLabel: o.tabsLabel, osk: null,
    close(silent) {
      const i = S.modals.indexOf(m);
      if (i < 0) return;
      S.modals.splice(i, 1);
      layer.classList.remove('on');
      setTimeout(() => layer.remove(), 180);
      const f = focused(); if (f && m.el.contains(f)) f.classList.remove('focus');
      const top = topModal();
      let target = prevEl && document.contains(prevEl) && !prevEl.closest('.layer:not(.on)') ? prevEl : null;
      if (!target && prevKey) target = (top ? top.el : document).querySelector(`[data-key="${CSS.escape(prevKey)}"]`);
      if (target) focusEl(target, { silent: true, scroll: false }); else focusFirst(top ? top.el : document);
      o.onClose && o.onClose(silent);
      updateHints();
    },
  };
  S.modals.push(m);
  layer.addEventListener('mousedown', e => { if (e.target === layer) { m.onBack ? m.onBack() : m.close(); } });
  requestAnimationFrame(() => layer.classList.add('on'));
  o.init && o.init(m);
  if (!o.noFocus) focusFirst(m.el, o.focus);
  updateHints();
  return m;
}
function closeAllModals() { while (S.modals.length) S.modals[S.modals.length - 1].close(true); }

function menuItem(icon, label, act, extra = '') {
  return `<button class="mi ${extra.includes('danger') ? 'danger' : ''}" data-f data-mi="${act}" ${extra}>${ic(icon)}<span>${esc(label)}</span></button>`;
}
// openMenu muestra una lista de opciones y ejecuta la elegida.
function openMenu({ title, head, items, width }) {
  return openModal({
    cls: 'menu', style: width ? `width:${width}` : '',
    html: (head || (title ? `<div class="mhead"><b>${esc(title)}</b></div>` : '')) + `<div class="body" style="padding:0;max-height:70vh">` +
      items.map(i => i === '-' ? '<div class="msep"></div>' : `<button class="mi ${i.danger ? 'danger' : ''}" data-f data-mi="${i.id}" data-ha="${esc(i.ha || 'Seleccionar')}" ${i.disabled ? 'disabled' : ''}>${ic(i.icon)}<span>${esc(i.label)}</span>${i.right ? `<span class="r">${esc(i.right)}</span>` : ''}</button>`).join('') + '</div>',
    init(m) {
      const map = {}; items.forEach(i => { if (i.id) map[i.id] = i; });
      m.el.querySelectorAll('[data-mi]').forEach(b => b.dataset.act = '__mi');
      m.pick = id => { const it = map[id]; if (!it) return; if (!it.keep) m.close(true); it.run && it.run(); };
    },
  });
}
ACT.__mi = el => { const m = topModal(); m && m.pick && m.pick(el.dataset.mi); };

function confirmBox(title, text, ok = 'Aceptar', danger = false) {
  return new Promise(res => {
    let done = false;
    const m = openModal({
      style: 'width:min(30rem,92vw)',
      html: `<header><h2>${esc(title)}</h2></header><div class="body"><p class="sub" style="font-size:1rem;line-height:1.5;margin:0">${esc(text)}</p></div>
        <footer><button class="btn" data-f data-act="__cf" data-v="0" data-key="cf:no">Cancelar</button><button class="btn ${danger ? 'danger' : 'pri'}" data-f data-act="__cf" data-v="1" data-key="cf:yes">${esc(ok)}</button></footer>`,
      focus: danger ? 'cf:no' : 'cf:yes',
      onClose: () => { if (!done) res(false); },
    });
    m.answer = v => { done = true; m.close(); res(v); };
  });
}
ACT.__cf = (el, d) => topModal().answer(d.v === '1');

function promptBox(title, label, value = '', opts = {}) {
  return new Promise(res => {
    let done = false;
    const m = openModal({
      style: 'width:min(36rem,92vw)',
      html: `<header><h2>${esc(title)}</h2></header><div class="body"><div class="field"><label>${esc(label)}</label><div class="inp"><input data-f data-key="pr:v" data-osk="${opts.osk || ''}" data-enter="__pok" value="${esc(value)}" placeholder="${esc(opts.placeholder || '')}" spellcheck="false"></div>${opts.help ? `<div class="help">${esc(opts.help)}</div>` : ''}</div></div>
        <footer><button class="btn" data-f data-act="__pcancel" data-key="pr:no">Cancelar</button><button class="btn pri" data-f data-act="__pok" data-key="pr:ok">${esc(opts.ok || 'Aceptar')}</button></footer>`,
      onClose: () => { if (!done) res(null); },
    });
    m.answer = v => { done = true; m.close(); res(v); };
    const inp = m.el.querySelector('input');
    if (S.input !== 'pad') setTimeout(() => inp.focus(), 50);
  });
}
ACT.__pok = () => { const m = topModal(); if (m && m.answer) m.answer(m.el.querySelector('input').value.trim()); };
ACT.__pcancel = () => { const m = topModal(); m && m.close(); };

// ---------- Menú de un elemento ----------------------------------------------------
function openItemMenu(id) {
  const it = byId(id);
  if (!it) return;
  const media = it.section === 'media';
  const head = `<div class="mhead"><div class="mini ${media ? 'wide' : ''}">${it.cover ? `<img src="${img(it.cover)}">` : genArt(it, media)}</div><div><b>${esc(it.name)}</b><span class="sub">${esc([it.platform, it.lastPlayed ? relTime(it.lastPlayed) : '', it.playSeconds ? playTime(it.playSeconds) : ''].filter(Boolean).join(' · '))}</span></div></div>`;
  const sortKey = media ? 'mediaSort' : 'gamesSort';
  const items = [
    { id: 'play', icon: 'play', label: media ? 'Abrir' : 'Jugar', run: () => launch(id) },
  ];
  if (!media && !fichaModal()) items.push({ id: 'ficha', icon: 'info', label: 'Ver ficha', right: 'Logros, capturas…', run: () => openFicha(id) });
  if (it.displayMode && modeById(it.displayMode)) items.push({ id: 'nomode', icon: 'play', label: (media ? 'Abrir' : 'Jugar') + ' sin cambiar de modo', run: () => { call('openTarget', it).catch(e => toast(e.message, 'err')); } });
  if (it.kind === 'url' && it.openMode !== 'app') items.push({ id: 'app', icon: 'app', label: 'Abrir en ventana de aplicación', run: () => call('openTarget', { ...it, openMode: 'app' }).catch(e => toast(e.message, 'err')) });
  items.push(
    { id: 'fav', icon: it.favorite ? 'star' : 'starf', label: it.favorite ? 'Quitar de favoritos' : 'Añadir a favoritos', run: () => toggleFav(id) },
    ...(media ? [] : [{ id: 'tags', icon: 'tag', label: 'Colecciones', right: (it.tags || []).join(', ').slice(0, 24), run: () => openTags(id) }]),
    { id: 'edit', icon: 'edit', label: 'Editar', run: () => openEditor(it) },
    { id: 'art', icon: 'image', label: media ? 'Cambiar imagen' : 'Cambiar carátula', run: () => quickArt(it) },
    { id: 'move', icon: 'move', label: 'Mover', right: S.set[sortKey] === 'manual' ? '' : 'pasa a orden manual', run: () => { closeAllModals(); startMove(id); } },
  );
  if (it.kind === 'exe' || it.kind === 'lnk' || it.kind === 'steam') items.push({ id: 'loc', icon: 'folder', label: it.kind === 'steam' ? 'Ver en Steam' : 'Abrir ubicación del archivo', run: () => call('openLocation', id).catch(e => toast(e.message, 'err')) });
  items.push(
    '-',
    { id: 'hide', icon: it.hidden ? 'eye' : 'eyeoff', label: it.hidden ? 'Mostrar' : 'Ocultar', run: async () => { const on = !it.hidden; const up = await call('setHidden', id, on); replaceItem(it, up, { hidden: on }); toast(it.hidden ? 'Oculto. Lo verás en el filtro «Ocultos».' : 'Visible de nuevo'); softRender(); } },
  );
  if (it.playCount || it.playSeconds) items.push({ id: 'reset', icon: 'restart', label: 'Borrar estadísticas', run: async () => { if (!(await confirmBox('¿Borrar las estadísticas?', `Se pondrán a cero las horas y las partidas de «${it.name}». Los logros no se tocan.`, 'Borrar', true))) return; await call('resetStats', id); Object.assign(it, { playCount: 0, playSeconds: 0, lastPlayed: 0 }); S.sess = S.act = null; softRender(); refreshFicha(); } });
  items.push({ id: 'del', icon: 'trash', label: 'Quitar de Lanzadera', danger: true, run: () => deleteItem(it) });
  openMenu({ head, items });
}
async function deleteItem(it) {
  if (!(await confirmBox('¿Quitar «' + it.name + '»?', 'Se quitará de Lanzadera. El juego o programa no se desinstala de tu PC.', 'Quitar', true))) return;
  try {
    await call('deleteItem', it.id);
    S.items = S.items.filter(x => x.id !== it.id);
    if (S.heroId === it.id) S.heroId = null;
    if (fichaModal() && fichaModal().ficha.id === it.id) closeAllModals();
    toast('Quitado'); softRender();
    return true;
  } catch (e) { toast(e.message, 'err'); }
}

function openSortMenu(sec) {
  const key = sec === 'media' ? 'mediaSort' : 'gamesSort';
  openMenu({
    title: 'Ordenar por', items: SORTS[sec].map(([k, label]) => ({
      id: k, icon: (S.set[key] || SORTS[sec][0][0]) === k ? 'check' : 'chev', label,
      run: () => { saveSettings({ [key]: k }); renderPage(S.page); focusFirst($('#p-' + S.page), sec === 'media' ? 'm:sort' : 'g:sort'); },
    })),
  });
}

// ---------- Mover (orden manual) ----------------------------------------------------
function startMove(id) {
  const it = byId(id);
  if (!it) return;
  const media = it.section === 'media';
  const key = media ? 'mediaSort' : 'gamesSort';
  if (S.set[key] !== 'manual') {
    // El orden manual parte del orden que se está viendo.
    const cur = media ? sortItems(medias(true), S.set[key] || 'manual') : sortItems(games(true), S.set[key] || 'recent');
    cur.forEach((x, i) => x.order = i);
    saveSettings({ [key]: 'manual' });
  }
  const page = media ? 'media' : 'games';
  if (S.page !== page) { if (page === 'games') { S.gf = 'all'; S.gq = ''; } else S.mq = ''; goPage(page); }
  if (page === 'games' && (S.gf !== 'all' || S.gq)) { S.gf = 'all'; S.gq = ''; renderGames(); }
  S.moving = { id, media };
  softRenderNow(page === 'games' ? 'g:' + id : 'm:' + id);
  toast('Usa las flechas o la cruceta para moverlo. Intro / A para terminar.', 'ok', 'move');
}
function softRenderNow(key) {
  if (S.page === 'games') renderGameGrid(); else renderMediaGrid();
  const el = document.querySelector(`[data-key="${CSS.escape(key)}"]`);
  if (el) focusEl(el, { silent: true });
  updateHints();
}
function moveItem(dir) {
  const media = S.moving.media;
  const list = media ? sortItems(medias(true), 'manual') : sortItems(games(true), 'manual');
  const visible = media ? $$('#mgrid .tile[data-item]') : $$('#ggrid .card[data-item]');
  const cols = visible.length ? visible.filter(e => e.offsetTop === visible[0].offsetTop).length : 1;
  const i = list.findIndex(x => x.id === S.moving.id);
  const j = { left: i - 1, right: i + 1, up: i - cols, down: i + cols }[dir];
  if (i < 0 || j < 0 || j >= list.length) { const f = focused(); f && bump(f, dir); return; }
  const [x] = list.splice(i, 1); list.splice(j, 0, x);
  list.forEach((y, k) => y.order = k);
  snd('move');
  softRenderNow((media ? 'm:' : 'g:') + S.moving.id);
}
function finishMove() {
  if (!S.moving) return;
  const media = S.moving.media;
  const ids = sortItems(media ? medias(true) : games(true), 'manual').map(x => x.id);
  const id = S.moving.id;
  S.moving = null;
  call('reorder', ids).catch(e => toast(e.message, 'err'));
  snd('ok');
  softRenderNow((media ? 'm:' : 'g:') + id);
}
ACT.launch = (el, d) => { if (S.moving) { finishMove(); return; } launch(d.id || d.item); };

// =========================================================================
// Menú de energía / menú rápido
// =========================================================================
function openPowerMenu() {
  openMenu({
    title: 'Menú', items: [
      { id: 'fs', icon: 'full', label: S.fs ? 'Salir de pantalla completa' : 'Pantalla completa (modo TV)', right: S.input === 'pad' ? 'R3' : 'F11', run: () => toggleFullscreen() },
      { id: 'min', icon: 'min', label: 'Minimizar', run: () => call('minimize') },
      { id: 'tray', icon: 'tray', label: 'Ocultar en la bandeja del sistema', run: () => call('hideToTray') },
      { id: 'amb', icon: 'image', label: 'Modo ambiente', right: 'Reloj y tus juegos', run: () => ambient(true) },
      { id: 'ctrl', icon: 'pad', label: 'Guía de controles', run: () => openControls() },
      '-',
      { id: 'sleep', icon: 'moon', label: 'Suspender el PC', run: async () => { if (await confirmBox('¿Suspender el PC?', 'El equipo entrará en suspensión.', 'Suspender')) call('power', 'sleep').catch(e => toast(e.message, 'err')); } },
      { id: 'lock', icon: 'lock', label: 'Bloquear', run: () => call('power', 'lock').catch(e => toast(e.message, 'err')) },
      { id: 'restart', icon: 'restart', label: 'Reiniciar el PC…', run: async () => { if (await confirmBox('¿Reiniciar el PC?', 'Guarda tu trabajo antes. Los programas abiertos se cerrarán.', 'Reiniciar', true)) call('power', 'restart').catch(e => toast(e.message, 'err')); } },
      { id: 'off', icon: 'power', label: 'Apagar el PC…', run: async () => { if (await confirmBox('¿Apagar el PC?', 'Guarda tu trabajo antes. Los programas abiertos se cerrarán.', 'Apagar', true)) call('power', 'shutdown').catch(e => toast(e.message, 'err')); } },
      '-',
      { id: 'quit', icon: 'exit', label: 'Salir de Lanzadera', run: () => call('quit') },
    ],
  });
}

function openControls(only) {
  const r = (g, t) => `<span class="gg">${g}</span><span>${esc(t)}</span>`;
  const pad = S.input === 'pad';
  const k = b => `<span class="g key">${KB[b]}</span>`;
  const pg = b => { const old = S.input; S.input = 'pad'; const s = glyph(b); S.input = old; return s; };
  const head = `<p class="sub" style="margin-top:0">Todo funciona igual con mando, teclado o ratón. La barra inferior siempre muestra qué hace cada botón.</p>
      <div class="ctrls">
        ${r(pg('dpad'), 'Moverse (cruceta o stick izquierdo)')}${r(`<span class="g key">← ↑ → ↓</span>`, 'Moverse (o Tab / Mayús+Tab en orden)')}
        ${r(pg('a'), 'Abrir / jugar / aceptar')}${r(k('a'), 'Abrir / jugar / aceptar (o clic)')}
        ${r(pg('b'), 'Atrás / cerrar')}${r(k('b'), 'Atrás / cerrar (o Retroceso)')}
        ${r(pg('x'), 'Opciones del elemento')}${r(k('x'), 'Opciones (o clic derecho)')}
        ${r(pg('y'), 'Favorito')}${r(k('y'), 'Favorito')}
        ${r(pg('lb') + pg('rb'), 'Cambiar de sección')}${r(k('lb') + k('rb'), 'Cambiar de sección')}
        ${r(pg('lt') + pg('rt'), 'Saltar varias filas')}${r(k('lt') + k('rt'), 'Saltar varias filas')}
        ${r(pg('start'), 'Menú (pantalla completa, apagar…)')}${r(k('start'), 'Menú')}
        ${r(pg('back'), 'Buscar en todo: juegos, modos, ajustes')}${r(k('back'), 'Buscar en todo (o /)')}
        ${r(pg('l3'), 'Ficha del juego: tráiler, logros, horas')}${r(k('l3'), 'Ficha del juego')}
        ${r(pg('r3'), 'Pantalla completa')}${r(k('r3'), 'Pantalla completa')}
        ${r(`<span class="g">RS</span>`, 'Desplazar la página')}${r(`<span class="g key">Ctrl+N</span>`, 'Añadir juego / servicio')}
        ${r('', '')}${r(`<span class="g key">A-Z</span>`, 'Escribir el nombre: salta a ese juego')}
        ${r('', '')}${r(`<span class="g key">1 … 6</span>`, 'Ir a Inicio, Juegos, Multimedia, Pantallas, Ajustes o Actividad')}
        ${r('', '')}${r(`<span class="g key">Ctrl+F</span>`, 'Filtrar la biblioteca por nombre')}
        ${r('', '')}${r(`<span class="g key">Inicio</span><span class="g key">Fin</span>`, 'Primero / último de la fila')}
        ${r('', '')}${r(`<span class="g key">Supr</span>`, 'Opciones del juego (editar, quitar…)')}
        ${r(pg('guide'), 'Menú rápido: modos de pantalla y acciones (configurable)')}${r(`<span class="g key">${S.set.summonCombo === 'off' ? '—' : esc(comboLabel(S.set.summonCombo))}</span>`, 'Mostrar u ocultar Lanzadera (desde cualquier juego)')}
      </div>`;
  const mc = mouseComboText();
  const mouse = `<h3 style="margin:1.4rem 0 .4rem">Ratón con el mando <small style="opacity:.7;font-weight:400">(fuera de Lanzadera${S.set.padMouse ? ', ahora activado' : ', ahora desactivado'})</small></h3>
      <p class="sub" style="margin-top:0">Actívalo o desactívalo ${mc ? 'con <b>' + esc(mc) + '</b>, ' : ''}en el menú rápido (botón ${pg('x')}) o en Ajustes. Se pausa solo dentro de los juegos a pantalla completa.</p>
      <div class="ctrls">
        ${r(`<span class="g">LS</span>`, 'Mover el puntero')}${r(pg('lt') + pg('rt'), 'Mantener: más preciso / más rápido')}
        ${r(pg('a'), 'Clic (mantener = arrastrar)')}${r(pg('b'), 'Clic derecho')}
        ${r(`<span class="g">RS</span>`, 'Desplazar (vertical y horizontal)')}${r(pg('l3'), 'Clic central')}
        ${r(pg('x'), 'Teclado en pantalla (se maneja con el mando)')}${r(pg('y'), 'Intro')}
        ${r(pg('dpad'), 'Flechas del teclado')}${r(pg('back'), 'Esc')}
        ${r(pg('start'), 'Menú Inicio de Windows')}${r(pg('r3'), 'Vista de tareas (cambiar de ventana)')}
        ${r(pg('lb') + pg('rb'), 'Atrás / adelante (navegador)')}${r(pg('guide'), 'Menú rápido (volumen, captura, cerrar app…)')}
      </div>`;
  openModal({
    style: 'width:min(54rem,94vw)',
    html: `<header><h2>${only === 'mouse' ? 'Ratón con el mando' : 'Guía de controles'}</h2></header><div class="body">
      ${only === 'mouse' ? mouse.replace(/^<h3[^]*?<\/h3>/, '') : head + mouse}
      </div><footer><button class="btn pri" data-f data-act="__close" data-key="ctl:ok">Entendido</button></footer>`,
  });
  void pad;
}
ACT.__close = () => { const m = topModal(); m && m.close(); };

// =========================================================================
// Teclado en pantalla
// =========================================================================
const OSK_ROWS = {
  abc: ['1234567890', 'qwertyuiop', 'asdfghjklñ', 'zxcvbnm,.-'],
  sym: ['!?@#&/\\:;"', '()[]{}<>_=', "+*%$€'`~^|", 'áéíóúü¿¡·'],
};
function openOSK(input) {
  const kind = input.dataset.osk || '';
  const orig = input.value;
  const st = { layer: 'abc', shift: false, caps: false };
  const setVal = v => { input.value = v; input.dispatchEvent(new Event('input', { bubbles: true })); render(); };
  const quick = kind === 'url' ? ['https://', 'www.', '.com', '.es', '/'] : (kind === 'path' ? ['C:\\', '\\', '.exe', '%USERPROFILE%'] : []);
  let m;
  const keyHTML = (label, act, cls = '', v = '') => `<button class="k ${cls}" data-f data-act="__osk" data-k="${esc(act)}" data-v="${esc(v)}" data-key="osk:${esc(act)}:${esc(v)}">${label}</button>`;
  function render() {
    const rows = OSK_ROWS[st.layer].map((r, ri) => `<div class="krow">${[...r].map(ch => {
      const c = st.layer === 'abc' && (st.shift || st.caps) ? ch.toUpperCase() : ch;
      return keyHTML(esc(c), 'ch', '', c);
    }).join('')}</div>`).join('');
    const extra = quick.length ? `<div class="krow">${quick.map(q => keyHTML(esc(q), 'ch', 'w2', q)).join('')}</div>` : '';
    const ctrl = `<div class="krow">${keyHTML(ic('shift'), 'shift', 'w2' + (st.shift || st.caps ? ' on' : ''))}${keyHTML(st.layer === 'abc' ? '#+=' : 'abc', 'layer', 'w2')}${keyHTML('Espacio', 'space', 'w6')}${keyHTML(ic('bksp'), 'bksp', 'w2')}${keyHTML(ic('check') + ' Aceptar', 'ok', 'w3 pri')}</div>`;
    const f = focused();
    const fk = f && f.dataset.key;
    m.el.querySelector('.ta').innerHTML = (input.value ? esc(input.value) : `<span class="ph">${esc(input.placeholder || '')}</span>`) + '<span class="car"></span>';
    m.el.querySelector('.keys').innerHTML = extra + rows + ctrl;
    const el = fk && m.el.querySelector(`[data-key="${CSS.escape(fk)}"]`);
    if (el) focusEl(el, { silent: true, scroll: false });
    else if (!m.el.querySelector('.focus')) { const k = m.el.querySelector('[data-k="ch"][data-v="q"]') || m.el.querySelector('[data-k="ch"][data-v="Q"]'); focusEl(k, { silent: true }); }
  }
  const type = ch => {
    setVal(input.value + ch);
    if (st.shift && !st.caps) { st.shift = false; render(); }
  };
  const handle = k => {
    switch (k) {
      case 'shift': if (st.shift && !st.caps) st.caps = true; else if (st.caps) { st.caps = false; st.shift = false; } else st.shift = true; render(); break;
      case 'layer': st.layer = st.layer === 'abc' ? 'sym' : 'abc'; render(); break;
      case 'space': type(' '); break;
      case 'bksp': setVal([...input.value].slice(0, -1).join('')); break;
      case 'ok': done(); break;
    }
  };
  const done = () => { m.close(); if (input.dataset.enter && ACT[input.dataset.enter]) ACT[input.dataset.enter](input, input.dataset); };
  m = openModal({
    cls: 'osk', noFocus: true,
    html: `<header><h2>${ic('kbd')} Escribir</h2></header><div class="body"><div class="ta"></div><div class="keys"></div></div>`,
    onBack: () => m.close(),
    onButton: (b) => {
      if (b === 'x') { snd('back'); handle('bksp'); return true; }
      if (b === 'y') { snd('ok'); handle('space'); return true; }
      if (b === 'lb') { snd('ok'); handle('shift'); return true; }
      if (b === 'rb') { snd('ok'); handle('layer'); return true; }
      if (b === 'start') { snd('ok'); done(); return true; }
      if (b === 'lt') { snd('back'); setVal(''); return true; }
      return false;
    },
  });
  m.osk = {
    render, orig,
    key(e) {
      if (e.ctrlKey && (e.key === 'v' || e.key === 'V')) return;
      e.preventDefault();
      setInput('kb');
      if (e.key === 'Escape') { m.close(); return; }
      if (e.key === 'Enter') { done(); return; }
      if (e.key === 'Backspace') { handle('bksp'); return; }
      if (e.key.startsWith('Arrow')) { press(e.key.slice(5).toLowerCase()); return; }
      if (e.key.length === 1) type(e.key);
    },
  };
  m.handle = handle; m.type = type;
  render();
  updateHints();
}
ACT.__osk = (el, d) => { const m = topModal(); if (!m || !m.osk) return; if (d.k === 'ch') m.type(d.v); else m.handle(d.k); };
document.addEventListener('paste', e => {
  const m = topModal();
  if (m && m.osk) { const t = e.clipboardData.getData('text'); if (t) { e.preventDefault(); m.type(t); } }
});

// =========================================================================
// Explorador de archivos (manejable con mando)
// =========================================================================
const FB_ICON = { desktop: 'app', download: 'download', image: 'image', doc: 'file', menu: 'menu', folder: 'folder', steam: 'library', epic: 'library' };
function fmtSize(n) { if (!n) return ''; const u = ['B', 'KB', 'MB', 'GB']; let i = 0; while (n >= 1024 && i < 3) { n /= 1024; i++; } return n.toFixed(i ? 1 : 0) + ' ' + u[i]; }
function openFileBrowser({ title, filter, start }) {
  return new Promise(res => {
    let done = false, cur = start || S.lastDir || '', data = null;
    const m = openModal({
      cls: 'fb',
      html: `<header><h2>${esc(title)}</h2><button class="btn sm" data-f data-act="__fbnative" data-key="fb:native" data-ha="Usar el explorador de Windows">${ic('app')}Explorador de Windows</button></header>
        <div style="padding:0 1.6rem .4rem;display:flex;gap:.6rem;align-items:center"><button class="btn sm" data-f data-act="__fbup" data-key="fb:up" data-ha="Subir">${ic('up')}Subir</button><div class="path" style="flex:1"></div></div>
        <div class="body" style="flex:1;padding-top:.2rem"><div class="list"></div></div>`,
      backLabel: 'Subir / cerrar',
      onBack: () => { if (cur) load(data && data.parent != null ? data.parent : ''); else m.close(); },
      onClose: () => { if (!done) res(null); },
      onButton: b => { if (b === 'y') { ACT.__fbnative(); return true; } return false; },
    });
    async function load(p) {
      const list = m.el.querySelector('.list');
      list.innerHTML = '<div class="spin"></div>';
      try {
        data = await call('listDir', p, filter || '');
      } catch (e) { toast(e.message, 'err'); if (p !== '') return load(''); return; }
      cur = data.path || '';
      if (cur) S.lastDir = cur;
      m.el.querySelector('.path').textContent = cur ? '\u200e' + cur : 'Este equipo';
      let html = '';
      if (!cur) {
        if (data.places && data.places.length) html += '<div class="fgroup">Lugares</div>' + data.places.map(pl => `<button class="fe dir" data-f data-act="__fbopen" data-p="${esc(pl.path)}" data-dir="1" data-key="fb:${esc(pl.path)}" data-ha="Abrir">${ic(FB_ICON[pl.icon] || 'folder')}<span>${esc(pl.name)}</span></button>`).join('');
        html += '<div class="fgroup">Unidades</div>';
      }
      const ents = data.entries || [];
      html += ents.map(e => `<button class="fe ${e.isDir ? 'dir' : 'file'}" data-f data-act="__fbopen" data-p="${esc(e.path)}" data-dir="${e.isDir ? 1 : 0}" data-key="fb:${esc(e.path)}" data-ha="${e.isDir ? 'Abrir carpeta' : 'Elegir'}">${ic(e.isDir ? (cur ? 'folder' : 'drive') : (filter === 'image' ? 'image' : 'file'))}<span>${esc(e.name)}</span><span class="sz">${e.isDir ? '' : fmtSize(e.size)}</span></button>`).join('');
      if (cur && !ents.length) html += `<div class="empty">No hay ${filter === 'image' ? 'imágenes' : filter === 'exe' ? 'programas' : 'archivos'} en esta carpeta.</div>`;
      list.innerHTML = html;
      m.el.querySelector('.body').scrollTop = 0;
      const first = m.el.querySelector('.list [data-f]') || m.el.querySelector('[data-key="fb:up"]');
      focusEl(first, { silent: true, instant: true });
    }
    m.load = load;
    m.choose = p => { done = true; m.close(); res(p); };
    load(cur);
  });
}
ACT.__fbopen = (el, d) => { const m = topModal(); if (d.dir === '1') m.load(d.p); else m.choose(d.p); };
ACT.__fbup = () => { const m = topModal(); m.onBack(); };
ACT.__fbnative = async () => {
  const m = topModal();
  try {
    const p = await call('pickNative', m.nativeKind || 'exe');
    if (p) m.choose(p);
  } catch (e) { toast(e.message, 'err'); }
};
async function pickFile(title, filter) {
  const pr = openFileBrowser({ title, filter });
  const m = topModal(); m.nativeKind = filter === 'image' ? 'image' : filter === 'zip' ? 'zip' : 'exe';
  return pr;
}

// =========================================================================
// Añadir
// =========================================================================
function openAddGame() {
  const nLaunch = (S.st.launchers || []).filter(l => l.detected).length;
  const t = (act, key, icon, color, title, sub, tag) => `<button class="agt" style="--tc:${color}" data-f data-act="${act}" data-key="ag:${key}" data-ha="Elegir">
      <span class="agi">${ic(icon)}</span><span class="agx"><b>${esc(title)}${tag ? `<span class="agtag">${esc(tag)}</span>` : ''}</b><small>${esc(sub)}</small></span><span class="agc">${ic('chev')}</span></button>`;
  openModal({
    cls: 'agm', style: 'width:min(62rem,95vw)',
    html: `<header class="aghead"><span class="aghi">${ic('games')}</span><div><h2>Añadir juegos</h2><div class="sub">Elige cómo quieres añadirlo. La carátula, el logo y el fondo se buscan solos.</div></div></header>
      <div class="body">
        <button class="agbig" data-f data-act="__agimport" data-key="ag:import" data-ha="Buscar">
          <span class="agbi">${ic('import')}</span>
          <span class="agx"><span class="agtag rec">Recomendado</span><b>Importar los juegos instalados</b><small>Busca en Steam, Epic Games, GOG Galaxy y Ubisoft Connect y los añade todos de una vez, con sus imágenes.</small></span>
          <span class="agstores"><span>Steam</span><span>Epic</span><span>GOG</span><span>Ubisoft</span></span></button>
        <div class="agsec">O añade uno a mano</div>
        <div class="aggrid">
          ${t('__agsteam', 'steam', 'library', '#1b9cff', 'Juego de Steam', 'Búscalo por su nombre en la tienda')}
          ${t('__agexe', 'exe', 'file', '#22c55e', 'Juego del PC', 'Un .exe o un acceso directo')}
          ${t('__agplat', 'plat', 'rocket', '#f59e0b', 'Plataformas', 'Steam Big Picture, Xbox, Epic…', nLaunch ? nLaunch + ' instaladas' : '')}
          ${t('__aguri', 'uri', 'link', '#a855f7', 'Otro lanzador', 'Epic, Ubisoft, Xbox, EA… por dirección')}
          ${t('__agweb', 'web', 'globe', '#ec4899', 'Juego web', 'Se juega en el navegador')}
          ${t('__agmedia', 'media', 'media', '#ef4444', 'Servicio de vídeo', 'Netflix, YouTube, Disney+… (Multimedia)')}
        </div>
      </div>
      <footer><button class="btn" data-f data-act="__close" data-key="ag:cancel">Cancelar</button></footer>`,
  });
}
const agGo = f => () => { topModal().close(); f(); };
ACT.__agimport = agGo(() => openImport());
ACT.__agsteam = agGo(() => openEditor(null, { kind: 'steam', platform: 'Steam' }));
ACT.__agexe = agGo(() => addFromFile('games'));
ACT.__agplat = agGo(() => openLaunchers());
ACT.__aguri = agGo(() => openEditor(null, { kind: 'uri' }));
ACT.__agweb = agGo(() => openEditor(null, { kind: 'url', platform: 'Web' }));
ACT.__agmedia = agGo(() => openAddMedia());
async function addFromFile(section) {
  const p = await pickFile(section === 'media' ? 'Elige la aplicación' : 'Elige el juego o programa', 'exe');
  if (!p) return;
  let info;
  try { info = await call('shortcutInfo', p); } catch (e) { info = { name: p.split('\\').pop().replace(/\.[^.]+$/, ''), kind: 'exe', target: p }; }
  openEditor(null, { section, name: cleanName(info.name), kind: info.kind || 'exe', target: info.target || '', args: info.args || '', workDir: info.workDir || '', steamAppId: info.steamAppId || 0, platform: section === 'media' ? '' : (info.platform || 'PC') });
}
const cleanName = s => String(s || '').replace(/[_.]+/g, ' ').replace(/\s*-\s*Acceso directo$/i, '').replace(/\s+/g, ' ').trim();

function openLaunchers() {
  const ls = S.st.launchers || [];
  openMenu({
    title: 'Añadir plataforma', width: '36rem', items: ls.map((l, i) => ({
      id: 'l' + i, icon: 'rocket', label: l.name, right: l.detected ? 'instalado' : '',
      run: () => quickAdd({ section: 'games', name: l.name, kind: l.kind, target: l.target, platform: l.platform, color: l.color }),
    })),
  });
}
async function quickAdd(it) {
  try {
    const saved = await call('saveItem', it);
    S.items.push(saved);
    toast(`${saved.name} añadido`);
    if (saved.section === 'media') call('autoArt', [saved.id]).catch(() => { });
    softRender();
    return saved;
  } catch (e) { toast(e.message, 'err'); }
}

function openAddMedia() {
  const have = new Set(medias(true).map(i => norm(i.target).replace(/\/$/, '')));
  const presets = S.st.mediaPresets || [];
  const isHave = p => have.has(norm(p.url).replace(/\/$/, ''));
  const free = presets.filter(p => !isHave(p)).length;
  const m = openModal({
    cls: 'agm', style: 'width:min(66rem,95vw);max-height:92vh',
    html: `<header class="aghead"><span class="aghi" style="background:linear-gradient(135deg,#ef4444,#ec4899)">${ic('media')}</span><div><h2>Añadir a Multimedia</h2><div class="sub">Pulsa un servicio para añadirlo con su color y su icono. ${free ? free + ' disponibles' : 'Ya los tienes todos'}.</div></div></header>
      <div class="body">
        <div class="agsec" style="margin-top:.2rem">Servicios populares</div>
        <div class="cat cat2">${presets.map((p, i) => `<button class="ce ${isHave(p) ? 'has' : ''}" style="--pc:${p.color}" data-f data-act="__preset" data-i="${i}" data-key="cat:${i}" data-ha="${isHave(p) ? 'Añadir otra vez' : 'Añadir'}">
          <span class="ceglow"></span><small>${esc(new URL(p.url).hostname.replace(/^www\./, ''))}</small><span class="cen">${esc(p.name)}</span>${isHave(p) ? `<em class="cehas">${ic('check')}Añadido</em>` : `<em class="ceadd">${ic('plus')}</em>`}</button>`).join('')}</div>
        <div class="agsec">O añade otro</div>
        <div class="aggrid">
          <button class="agt" style="--tc:#3fb6ff" data-f data-act="__mweb" data-key="cat:web" data-ha="Elegir"><span class="agi">${ic('globe')}</span><span class="agx"><b>Otra web</b><small>Cualquier dirección: una plataforma, un canal, una radio…</small></span><span class="agc">${ic('chev')}</span></button>
          <button class="agt" style="--tc:#22c55e" data-f data-act="__mapp" data-key="cat:app" data-ha="Elegir"><span class="agi">${ic('app')}</span><span class="agx"><b>Aplicación del PC</b><small>Spotify, Kodi, VLC, Plex… (.exe o acceso directo)</small></span><span class="agc">${ic('chev')}</span></button>
        </div>
      </div>
      <footer><button class="btn" data-f data-act="__close" data-key="cat:cancel">Cancelar</button></footer>`,
  });
  m.presets = presets;
}
ACT.__preset = async (el, d) => {
  const m = topModal(); const p = m.presets[+d.i];
  m.close();
  await quickAdd({ section: 'media', name: p.name, kind: 'url', target: p.url, color: p.color });
};
ACT.__mweb = () => { topModal().close(); openEditor(null, { section: 'media', kind: 'url' }); };
ACT.__mapp = () => { topModal().close(); addFromFile('media'); };

// ---------- Importar -----------------------------------------------------------------
async function openImport() {
  let list = null;
  const sel = new Set();
  const m = openModal({
    cls: 'imp',
    html: `<header><h2>Importar juegos instalados</h2><div class="sub" id="impc"></div></header>
      <div class="body" style="flex:1"><div class="spin"></div><p class="sub" style="text-align:center">Buscando en Steam, Epic Games, GOG y Ubisoft…</p></div>
      <footer><button class="btn left" data-f data-act="__impall" data-key="imp:all">Marcar todos</button><button class="btn" data-f data-act="__close" data-key="imp:cancel">Cancelar</button><button class="btn pri" data-f data-act="__impgo" data-key="imp:go" disabled>Importar</button></footer>`,
  });
  try { list = await call('scanLibraries'); } catch (e) { toast(e.message, 'err'); m.close(); return; }
  if (!S.modals.includes(m)) return;
  list.forEach((d, i) => { if (!d.inLibrary) sel.add(i); });
  const render = () => {
    const body = m.el.querySelector('.body');
    if (!list.length) {
      body.innerHTML = `<div class="empty"><h3>No se encontraron juegos</h3><div>No hay juegos instalados con Steam, Epic Games, GOG Galaxy ni Ubisoft Connect, o están en otra carpeta. Puedes añadirlos a mano con «Añadir».</div></div>`;
    } else {
      const f = focused(); const fk = f && f.dataset.key;
      body.innerHTML = list.map((d, i) => `<button class="irow ${d.inLibrary ? 'dim' : ''}" data-f data-act="__imptoggle" data-i="${i}" data-key="imp:${i}" data-ha="${sel.has(i) ? 'Desmarcar' : 'Marcar'}"><span class="cb ${sel.has(i) ? 'on' : ''}">${ic('check')}</span><span class="nm">${esc(d.name)}${d.inLibrary ? ' <span class="sub">· ya está en Lanzadera</span>' : ''}</span><span class="pf">${esc(d.platform)}</span></button>`).join('');
      const el = fk && body.querySelector(`[data-key="${CSS.escape(fk)}"]`);
      if (el) focusEl(el, { silent: true, scroll: false });
    }
    m.el.querySelector('#impc').textContent = list.length ? `${list.length} encontrados · ${sel.size} marcados` : '';
    const go = m.el.querySelector('[data-key="imp:go"]');
    go.disabled = !sel.size; go.innerHTML = `${ic('import')}Importar${sel.size ? ' (' + sel.size + ')' : ''}`;
    m.el.querySelector('[data-key="imp:all"]').textContent = sel.size === list.length ? 'Desmarcar todos' : 'Marcar todos';
  };
  m.sel = sel; m.list = list; m.render = render;
  render();
  focusFirst(m.el, 'imp:0');
}
ACT.__imptoggle = (el, d) => { const m = topModal(); const i = +d.i; m.sel.has(i) ? m.sel.delete(i) : m.sel.add(i); m.render(); };
ACT.__impall = () => { const m = topModal(); if (m.sel.size === m.list.length) m.sel.clear(); else m.list.forEach((_, i) => m.sel.add(i)); m.render(); };
ACT.__impgo = async () => {
  const m = topModal();
  const chosen = [...m.sel].map(i => m.list[i]);
  if (!chosen.length) return;
  m.close();
  try {
    const added = await call('importDetected', chosen);
    S.items.push(...added);
    toast(`${added.length} ${added.length === 1 ? 'juego importado' : 'juegos importados'}. Buscando carátulas…`, 'ok', 'import');
    if (S.page !== 'games') goPage('games'); else softRender();
  } catch (e) { toast(e.message, 'err'); }
};

// =========================================================================
// Editor de elementos
// =========================================================================
const KIND_LABEL = { exe: 'Programa', steam: 'Steam', uri: 'Lanzador', url: 'Web', epic: 'Epic', lnk: 'Acceso directo' };
const KIND_ICON = { exe: 'file', steam: 'library', uri: 'link', url: 'globe' };
const KIND_HELP = {
  exe: 'Un .exe o un acceso directo de tu PC. Lanzadera puede vigilar cuándo se cierra.',
  steam: 'Busca el juego por su nombre en la tienda de Steam; se abre con Steam.',
  uri: 'Una dirección que abre un lanzador: Epic, Ubisoft, Xbox, EA, Battle.net…',
  url: 'Un juego que se juega en el navegador.',
  murl: 'Una web: Netflix, YouTube, Disney+, Twitch…', mexe: 'Una aplicación del PC: Spotify, Kodi, VLC…', muri: 'Una dirección de app de Windows (spotify:, shell:AppsFolder\\…).',
};
function openEditor(item, defaults = {}) {
  const isNew = !item;
  const d = JSON.parse(JSON.stringify(item || { section: 'games', kind: 'exe', name: '', target: '', ...defaults }));
  if (isNew) Object.assign(d, defaults);
  d.section = d.section || 'games';
  let steamResults = null, steamQ = d.name || '';
  let m;
  const media = () => d.section === 'media';
  const kinds = () => media() ? [['url', 'Web'], ['exe', 'Programa'], ['uri', 'Dirección / app']] : [['exe', 'Programa'], ['steam', 'Steam'], ['uri', 'Lanzador'], ['url', 'Web']];
  const field = (key, label, val, opts = {}) => `<div class="field"><label>${esc(label)}</label><div class="inp"><input data-f data-key="ed:${key}" data-fld="${key}" value="${esc(val ?? '')}" placeholder="${esc(opts.ph || '')}" spellcheck="false" autocomplete="off" ${opts.osk ? `data-osk="${opts.osk}"` : ''} ${opts.enter ? `data-enter="${opts.enter}"` : ''}></div>${opts.help ? `<div class="help">${opts.help}</div>` : ''}</div>`;
  const slot = (kind, title, sub, shape) => {
    const v = d[kind];
    return `<button class="slot" data-f data-act="__edslot" data-k="${kind}" data-key="ed:slot:${kind}" data-ha="Cambiar" data-hx="${v ? 'Quitar' : ''}" data-actx="${v ? '__edslotclear' : ''}"><div class="pv ${shape}">${v ? `<img src="${img(v)}" alt="">` : ic('image')}</div><div><b>${esc(title)}</b><small>${v ? 'Pulsa para cambiar' : esc(sub)}</small></div></button>`;
  };
  function body() {
    let k = '';
    const ek = d.kind === 'epic' || d.kind === 'lnk' ? 'uri' : d.kind;
    const card = (icon, title) => `<div class="edcard"><h4>${ic(icon)}${esc(title)}</h4>`;
    k += card('plus', isNew ? 'Qué vas a añadir' : 'Tipo');
    if (isNew) k += `<div><span class="flabel">Sección</span><div class="seg">${[['games', 'Juegos'], ['media', 'Multimedia']].map(([v, l]) => `<button class="chip ${d.section === v ? 'on' : ''}" data-f data-act="__edset" data-f2="section" data-v="${v}" data-key="ed:sec:${v}">${l}</button>`).join('')}</div></div>`;
    k += `<div><div class="seg">${kinds().map(([v, l]) => `<button class="chip ${ek === v ? 'on' : ''}" data-f data-act="__edset" data-f2="kind" data-v="${v}" data-key="ed:kind:${v}">${KIND_ICON[v] ? ic(KIND_ICON[v]) : ''}${l}</button>`).join('')}</div><div class="help">${esc(KIND_HELP[media() ? 'm' + ek : ek] || '')}</div></div></div>`;
    k += card(media() ? 'media' : 'games', media() ? 'Datos del servicio' : 'Datos del juego');
    k += field('name', 'Nombre', d.name, { ph: media() ? 'Por ejemplo: Netflix' : 'Por ejemplo: Elden Ring' });
    if (ek === 'exe' || d.kind === 'lnk') {
      k += `<div class="frow">${field('target', 'Archivo', d.target, { ph: 'C:\\Juegos\\juego.exe', osk: 'path' })}<button class="btn" data-f data-act="__edbrowse" data-key="ed:browse" style="margin-bottom:.15rem">${ic('folder')}Examinar</button></div>`;
      if (d.kind !== 'lnk') k += field('args', 'Argumentos (opcional)', d.args, { ph: 'Por ejemplo: -fullscreen' });
    } else if (ek === 'steam') {
      k += `<div class="frow">${field('steamq', 'Buscar en la tienda de Steam', steamQ, { ph: 'Nombre del juego', enter: '__edsteam' })}<button class="btn" data-f data-act="__edsteam" data-key="ed:steambtn" style="margin-bottom:.15rem">${ic('search')}Buscar</button></div>`;
      if (steamResults) k += steamResults.length ? `<div class="sres">${steamResults.slice(0, 8).map(r => `<button class="sresc ${d.steamAppId === r.id ? 'on' : ''}" data-f data-act="__edsteampick" data-id="${r.id}" data-n="${esc(r.name)}" data-key="ed:sr:${r.id}" data-ha="Elegir">
          <span class="srimg"><img src="https://shared.cloudflare.steamstatic.com/store_item_assets/steam/apps/${r.id}/header.jpg" alt="" loading="lazy" onerror="this.remove()"><span>${esc(initials(r.name))}</span></span>
          <span class="srt"><b>${esc(r.name)}</b><small>AppID ${r.id}</small></span>${d.steamAppId === r.id ? `<span class="srok">${ic('check')}</span>` : ''}</button>`).join('')}</div>` : '<div class="help">No se encontró ningún juego con ese nombre.</div>';
      k += field('steamAppId', 'AppID de Steam', d.steamAppId || '', { ph: 'Número, p. ej. 1245620', help: 'Se rellena al elegir un resultado. También aparece en la dirección de la tienda: store.steampowered.com/app/<b>1245620</b>' });
    } else if (ek === 'uri') {
      k += field('target', media() ? 'Dirección o aplicación' : 'Dirección del lanzador', d.target, { ph: 'com.epicgames.launcher://apps/…', osk: 'url', help: media() ? 'Cualquier dirección que Windows sepa abrir (p. ej. spotify:, shell:AppsFolder\\…).' : 'Ejemplos: steam://rungameid/570 · com.epicgames.launcher://apps/…?action=launch · uplay://launch/123/0 · shell:AppsFolder\\… (Xbox / Microsoft Store)' });
    } else if (ek === 'url') {
      k += field('target', 'Dirección web', d.target, { ph: 'https://…', osk: 'url' });
      k += `<div><span class="flabel">Abrir con</span><div class="seg">${[['', 'Navegador predeterminado'], ['app', 'Ventana de app'], ['fullscreen', 'Pantalla completa']].map(([v, l]) => `<button class="chip ${(d.openMode || '') === v ? 'on' : ''}" data-f data-act="__edset" data-f2="openMode" data-v="${v}" data-key="ed:om:${v}">${l}</button>`).join('')}</div>${(d.openMode && !S.st.edgeFound) ? '<div class="help" style="color:var(--warn)">No se encontró Microsoft Edge: se usará el navegador predeterminado.</div>' : '<div class="help">«Ventana de app» y «Pantalla completa» usan Microsoft Edge sin barras, ideal para la tele. Sal con Alt+F4.</div>'}</div>`;
    }
    k += `</div>`;
    if (!media()) k += card('library', 'Plataforma') + `<div>${field('platform', 'Plataforma', d.platform, { ph: 'Steam, Epic, PC…' })}<div class="chips" style="margin-top:.5rem">${PLATFORMS.map(p => `<button class="chip ${d.platform === p ? 'on' : ''}" data-f data-act="__edset" data-f2="platform" data-v="${p}" data-key="ed:pl:${p}">${p}</button>`).join('')}</div></div>`;
    if (!media()) k += `</div>`;
    k += card('settings', 'Opciones');
    if (modes().length) k += selCtl([['', 'Ninguno (no cambiar)'], ...modes().map(mm => [mm.id, mm.name])], d.displayMode || '', v => { d.displayMode = v; }, { label: 'Modo de pantalla al abrirlo', key: 'ed:dm', sub: 'Por ejemplo, «Modo TV» antes de jugar en la tele' });
    k += `<div><span class="flabel">Color (si no hay imagen)</span><div class="colors">${ITEM_COLORS.map(c => `<button class="swatch ${(d.color || '') === c ? 'on' : ''}" style="background:${c || `conic-gradient(${AUTO_COLORS.slice(0, 6).join(',')})`}" data-f data-act="__edset" data-f2="color" data-v="${c}" data-key="ed:col:${c || 'auto'}" title="${c ? c : 'Automático'}"></button>`).join('')}</div></div>`;
    k += `<div style="display:flex;gap:.6rem;flex-wrap:wrap">
      <button class="chip ${d.favorite ? 'on' : ''}" data-f data-act="__edtog" data-f2="favorite" data-key="ed:fav">${ic(d.favorite ? 'starf' : 'star')}Favorito</button>
      <button class="chip ${d.hidden ? 'on' : ''}" data-f data-act="__edtog" data-f2="hidden" data-key="ed:hid">${ic('eyeoff')}Oculto</button></div></div>`;

    const right = media()
      ? slot('cover', 'Imagen', 'Horizontal 16:9', 'wide') + slot('logo', 'Icono', 'Se muestra si no hay imagen', 'logo') + slot('hero', 'Fondo', 'Opcional', 'wide')
      : slot('cover', 'Carátula', 'Vertical 2:3', 'cover') + slot('hero', 'Fondo', 'Panorámico, opcional', 'wide') + slot('logo', 'Logotipo', 'Opcional, con transparencia', 'logo');
    const preview = media() ? mediaTile({ ...d, id: '_pv' }, 'pv') : gameCard({ ...d, id: '_pv', name: d.name || 'Sin nombre' }, 'pv');
    return `<div class="form"><div class="fcol">${k}</div><div class="fcol">
      <div><span class="flabel">Vista previa</span><div style="pointer-events:none;width:${media() ? '100%' : '11rem'}" class="pvbox">${preview.replace(/data-f /g, '').replace(/ data-act="[^"]*"/, '')}</div></div>
      <div><span class="flabel">Imágenes</span><div style="display:flex;flex-direction:column;gap:.5rem">${right}</div></div>
      <button class="btn" data-f data-act="__edsearch" data-key="ed:imgsearch">${ic('search')}Buscar imágenes en internet</button>
      <button class="btn" data-f data-act="__edauto" data-key="ed:auto">${ic('magic')}Completar automáticamente</button>
      <div class="help">También puedes arrastrar una imagen aquí o pegarla con Ctrl+V.</div>
    </div></div>`;
  }
  function render(focusKey) {
    readFields();
    const f = focused(); const fk = focusKey || (f && f.dataset.key);
    const b = m.el.querySelector('.body');
    const st = b.scrollTop;
    b.innerHTML = body();
    b.scrollTop = st;
    bindFields();
    const el = fk && b.parentElement.querySelector(`[data-key="${CSS.escape(fk)}"]`);
    if (el) focusEl(el, { silent: true, scroll: !!focusKey });
    m.el.querySelector('header h2').textContent = (isNew ? 'Añadir ' : 'Editar ') + (media() ? 'a Multimedia' : 'juego');
    const sub = m.el.querySelector('header .edsub'); if (sub) sub.textContent = isNew ? (media() ? 'Un servicio de vídeo, una web o una aplicación' : 'Rellena los datos; la carátula se puede buscar sola') : (d.name || '');
  }
  function readFields() {
    if (!m) return;
    m.el.querySelectorAll('[data-fld]').forEach(inp => {
      const k = inp.dataset.fld;
      if (k === 'steamq') steamQ = inp.value;
      else if (k === 'steamAppId') d.steamAppId = parseInt(inp.value, 10) || 0;
      else d[k] = inp.value;
    });
  }
  function bindFields() {
    m.el.querySelectorAll('[data-fld]').forEach(inp => inp.addEventListener('input', () => {
      readFields();
      if (inp.dataset.fld === 'name') {
        const pv = m.el.querySelector('.pvbox .name'); if (pv) pv.textContent = d.name;
        const tt = m.el.querySelector('.pvbox .tt'); if (tt) tt.textContent = d.name;
      }
    }));
  }
  m = openModal({
    style: 'width:min(70rem,96vw);height:min(52rem,94vh)',
    cls: 'edm',
    html: `<header class="edhead"><span class="edhi">${ic(isNew ? 'plus' : 'edit')}</span><div><h2></h2><div class="edsub"></div></div></header><div class="body" style="flex:1"></div>
      <footer>${isNew ? '' : `<button class="btn danger left" data-f data-act="__eddel" data-key="ed:del">${ic('trash')}Quitar</button>`}
      <button class="btn" data-f data-act="__edtest" data-key="ed:test">${ic('play')}Probar</button>
      <button class="btn" data-f data-act="__edcancel" data-key="ed:cancel">Cancelar</button>
      <button class="btn pri" data-f data-act="__edsave" data-key="ed:save">${ic('check')}Guardar</button></footer>`,
    backLabel: 'Cancelar',
    onBack: () => m.close(),
    onStart: () => ACT.__edsave(),
    noFocus: true,
  });
  m.ed = { d, render, readFields, isNew, setSteam(r) { steamResults = r; }, get steamQ() { readFields(); return steamQ; } };
  // Arrastrar o pegar imágenes
  m.el.addEventListener('dragover', e => e.preventDefault());
  m.el.addEventListener('drop', e => {
    e.preventDefault();
    const f = [...(e.dataTransfer.files || [])].find(x => x.type.startsWith('image/'));
    if (f) readImageFile(f, m);
  });
  m.onPaste = e => {
    const f = [...(e.clipboardData.items || [])].find(x => x.type.startsWith('image/'));
    if (f) { e.preventDefault(); readImageFile(f.getAsFile(), m); }
  };
  render();
  focusFirst(m.el, isNew ? (d.kind === 'steam' ? 'ed:steamq' : (d.target ? 'ed:name' : (d.kind === 'exe' ? 'ed:browse' : 'ed:name'))) : 'ed:name');
}
document.addEventListener('paste', e => { const m = topModal(); if (m && m.onPaste) m.onPaste(e); });
function readImageFile(file, m) {
  const r = new FileReader();
  r.onload = async () => {
    try {
      const kind = 'cover';
      const name = await call('saveImageData', r.result, kind);
      m.ed.readFields(); m.ed.d.cover = name; m.ed.render(); toast('Imagen aplicada');
    } catch (e) { toast(e.message, 'err'); }
  };
  r.readAsDataURL(file);
}
const ed = () => topModal().ed;
ACT.__edset = (el, dd) => {
  const e = ed(); e.readFields();
  const v = dd.v;
  if (dd.f2 === 'section') {
    e.d.section = v;
    if (v === 'media' && !['url', 'exe', 'uri'].includes(e.d.kind)) e.d.kind = 'url';
  } else if (dd.f2 === 'kind') {
    e.d.kind = v;
    if (v === 'steam') e.d.platform = e.d.platform || 'Steam';
    if (v === 'url' && e.d.section !== 'media' && !e.d.platform) e.d.platform = 'Web';
  } else e.d[dd.f2] = v;
  e.render(el.dataset.key);
};
ACT.__edtog = (el, dd) => { const e = ed(); e.readFields(); e.d[dd.f2] = !e.d[dd.f2]; e.render(el.dataset.key); };
ACT.__edbrowse = async () => {
  const e = ed();
  const p = await pickFile('Elige el juego o programa', 'exe');
  if (!p) return;
  const info = await call('shortcutInfo', p).catch(() => null);
  e.readFields();
  if (info) {
    e.d.kind = info.kind === 'steam' || info.kind === 'epic' || info.kind === 'uri' || info.kind === 'url' ? (info.kind === 'epic' ? 'uri' : info.kind) : info.kind;
    e.d.target = info.target || ''; e.d.args = info.args || e.d.args; e.d.workDir = info.workDir || '';
    if (info.steamAppId) e.d.steamAppId = info.steamAppId;
    if (!e.d.name) e.d.name = cleanName(info.name);
    if (info.platform && e.d.section !== 'media' && (!e.d.platform || e.d.platform === 'PC')) e.d.platform = info.platform;
  } else e.d.target = p;
  e.render('ed:name');
};
ACT.__edsteam = async () => {
  const e = ed();
  const q = e.steamQ;
  if (!q.trim()) { toast('Escribe el nombre del juego', 'err'); return; }
  try {
    e.setSteam(await call('steamSearch', q));
    e.render();
    const first = topModal().el.querySelector('[data-act="__edsteampick"]');
    if (first) focusEl(first, { silent: true });
  } catch (err) { toast(err.message, 'err'); }
};
ACT.__edsteampick = async (el, dd) => {
  const e = ed(); e.readFields();
  e.d.steamAppId = +dd.id; e.d.kind = 'steam'; e.d.platform = e.d.platform || 'Steam';
  if (!e.d.name || e.isNew) e.d.name = dd.n;
  e.render(el.dataset.key);
  if (!e.d.cover) autoFill(topModal(), true);
};
ACT.__edslot = (el, dd) => {
  const kind = dd.k;
  const outer = topModal();
  const e = outer.ed;
  openMenu({
    title: ({ cover: e.d.section === 'media' ? 'Imagen' : 'Carátula', hero: 'Fondo', logo: e.d.section === 'media' ? 'Icono' : 'Logotipo' })[kind], items: [
      { id: 'web', icon: 'search', label: 'Buscar en internet', run: () => openImagePicker(outer, kind) },
      { id: 'file', icon: 'folder', label: 'Desde un archivo del PC', run: async () => { const p = await pickFile('Elige una imagen', 'image'); if (!p) return; try { const n = await call('importImageFile', p, kind); e.readFields(); e.d[kind] = n; e.render(); } catch (er) { toast(er.message, 'err'); } } },
      { id: 'url', icon: 'link', label: 'Desde una dirección (URL)', run: async () => { const u = await promptBox('Imagen desde internet', 'Dirección de la imagen', '', { osk: 'url', placeholder: 'https://…/imagen.jpg' }); if (!u) return; try { const n = await call('downloadImage', u, kind); e.readFields(); e.d[kind] = n; e.render(); toast('Imagen aplicada'); } catch (er) { toast(er.message, 'err'); } } },
      ...(e.d[kind] ? ['-', { id: 'rm', icon: 'trash', label: 'Quitar imagen', danger: true, run: () => { e.readFields(); e.d[kind] = ''; e.render(); } }] : []),
    ],
  });
};
ACT.__edslotclear = (el, dd) => { const e = ed(); e.readFields(); e.d[dd.k] = ''; e.render(el.dataset.key); };
ACT.__edsearch = () => openImagePicker(topModal(), 'cover');
ACT.__edauto = () => autoFill(topModal(), false);
async function autoFill(m, quiet) {
  const e = m.ed; e.readFields();
  const d = e.d;
  if (!quiet) toast('Buscando imágenes…', 'ok', 'search');
  try {
    let cands;
    if (d.section === 'media') cands = d.kind === 'url' && d.target ? await call('siteImages', d.target) : [];
    else cands = await call('searchImages', d.name || '', d.steamAppId || 0, 'games');
    const want = d.section === 'media' ? [['logo', 'icon']] : [['cover', 'cover'], ['hero', 'hero'], ['logo', 'logo']];
    let n = 0;
    for (const [slotK, kind] of want) {
      if (d[slotK]) continue;
      for (const c of cands.filter(c => c.kind === kind)) {
        try { d[slotK] = await call('downloadImage', c.url, slotK); n++; break; } catch (er) { }
      }
    }
    if (S.modals.includes(m)) e.render();
    if (!quiet) toast(n ? `${n} ${n === 1 ? 'imagen añadida' : 'imágenes añadidas'}` : 'No se encontraron imágenes nuevas. Prueba «Buscar imágenes en internet».', n ? 'ok' : 'err');
  } catch (er) { if (!quiet) toast(er.message, 'err'); }
}
ACT.__edcancel = () => topModal().close();
ACT.__edtest = async () => {
  const e = ed(); e.readFields();
  try { await call('openTarget', e.d); toast('Abriendo…', 'ok', 'play'); } catch (er) { toast(er.message, 'err'); }
};
ACT.__eddel = async () => {
  const m = topModal(); const e = m.ed;
  const it = byId(e.d.id);
  if (it && await deleteItem(it)) m.close();
};
ACT.__edsave = async () => {
  const m = topModal(); const e = m.ed; e.readFields();
  const d = e.d;
  if (d.kind === 'steam') d.target = '';
  try {
    const saved = await call('saveItem', d);
    const i = S.items.findIndex(x => x.id === saved.id);
    if (i >= 0) S.items[i] = saved; else S.items.push(saved);
    m.close();
    toast(e.isNew ? `${saved.name} añadido` : 'Cambios guardados');
    if (e.isNew && !saved.cover && !saved.logo) call('autoArt', [saved.id]).catch(() => { });
    if (e.isNew) {
      const page = saved.section === 'media' ? 'media' : 'games';
      S.pageFocus[page] = (page === 'media' ? 'm:' : 'g:') + saved.id;
      if (S.page !== page && S.page !== 'home') goPage(page);
    }
    softRender();
  } catch (er) { snd('err'); toast(er.message, 'err'); }
};

// Cambiar carátula directamente desde el menú del elemento
function quickArt(it) {
  const fake = {
    ed: {
      d: { ...it }, render() { }, readFields() { },
    },
  };
  openImagePicker(fake, 'cover', async (kind, name) => {
    const up = await call('saveItem', { ...byId(it.id), [kind]: name });
    const i = S.items.findIndex(x => x.id === up.id); if (i >= 0) S.items[i] = up;
    fake.ed.d = { ...up };
    softRender();
  });
}

// ---------- Selector de imágenes de internet ----------------------------------------
const PICK_TABS = {
  games: [['cover', 'Carátulas', 'cover'], ['hero', 'Fondos', 'hero'], ['logo', 'Logotipos', 'logo'], ['wide', 'Horizontales', 'hero']],
  media: [['wide', 'Imágenes', 'cover'], ['icon', 'Iconos', 'logo'], ['hero', 'Fondos', 'hero']],
};
function openImagePicker(owner, slotKind, onPick) {
  const d = owner.ed.d;
  const sec = d.section === 'media' ? 'media' : 'games';
  const tabs = PICK_TABS[sec];
  let tab = (tabs.find(t => t[2] === slotKind) || tabs[0])[0];
  let cands = null, q = d.name || '', loading = false;
  const m = openModal({
    style: 'width:min(76rem,96vw);height:min(54rem,94vh)',
    html: `<header><h2>Imágenes de internet</h2></header>
      <div style="padding:0 1.6rem .6rem;display:flex;gap:.6rem;align-items:flex-end;flex-wrap:wrap">
        <div class="inp" style="flex:1;min-width:16rem"><input data-f data-key="ip:q" value="${esc(q)}" placeholder="${sec === 'media' ? 'Dirección de la web' : 'Nombre del juego'}" data-enter="__ipsearch" spellcheck="false"></div>
        <button class="btn" data-f data-act="__ipsearch" data-key="ip:go">${ic('search')}Buscar</button>
      </div>
      <div style="padding:0 1.6rem .4rem" class="chips" id="iptabs"></div>
      <div class="body" style="flex:1"><div id="ipgrid"></div></div>
      <footer><span class="sub left" id="ipnote" style="align-self:center"></span><button class="btn pri" data-f data-act="__close" data-key="ip:done">${ic('check')}Listo</button></footer>`,
    tabsLabel: 'Tipo de imagen',
    onTab: dir => { const i = tabs.findIndex(t => t[0] === tab); tab = tabs[(i + dir + tabs.length) % tabs.length][0]; snd('tab'); renderTabsP(); renderGrid(); const first = m.el.querySelector('#ipgrid [data-f]'); if (first) focusEl(first, { silent: true }); },
  });
  if (sec === 'media') { q = d.target || d.name || ''; m.el.querySelector('input').value = q; }
  function renderTabsP() {
    m.el.querySelector('#iptabs').innerHTML = `<span class="tabhint" style="align-self:center">${glyph('lb')}</span>` + tabs.map(([k, l]) => {
      const n = cands ? cands.filter(c => c.kind === k).length : '';
      return `<button class="chip ${tab === k ? 'on' : ''}" data-f data-act="__iptab" data-v="${k}" data-key="ip:t:${k}">${l}${n !== '' ? ` <span style="opacity:.6">${n}</span>` : ''}</button>`;
    }).join('') + `<span class="tabhint" style="align-self:center">${glyph('rb')}</span>`;
  }
  function renderGrid() {
    const g = m.el.querySelector('#ipgrid');
    const t = tabs.find(x => x[0] === tab);
    const cur = d[t[2]];
    if (loading) { g.innerHTML = '<div class="spin"></div><p class="sub" style="text-align:center">Buscando…</p>'; return; }
    if (!cands) { g.innerHTML = ''; return; }
    const list = cands.filter(c => c.kind === tab);
    if (!list.length) { g.innerHTML = `<div class="empty"><h3>Nada por aquí</h3><div>${sec === 'games' ? 'Prueba con el nombre exacto del juego (en inglés suele funcionar mejor). Con una clave gratuita de SteamGridDB (Ajustes) hay muchas más imágenes.' : 'Prueba con otra dirección.'}</div></div>`; return; }
    g.innerHTML = `<div class="imgs ${tab === 'cover' ? '' : 'wide'}">${list.map((c, i) => `<button class="ic k-${tab}" data-f data-act="__ippick" data-i="${cands.indexOf(c)}" data-key="ip:${cands.indexOf(c)}" data-ha="Usar esta imagen" title="${esc(c.title)}"><img src="${esc(c.thumb || c.url)}" alt="" loading="lazy" referrerpolicy="no-referrer" onerror="this.closest('.ic').remove()"><span class="src">${esc(c.source)}${c.title ? ' · ' + esc(c.title) : ''}</span>${c.picked ? `<span class="badge" style="color:var(--ok)">${ic('check')}</span>` : ''}</button>`).join('')}</div>`;
    void cur;
  }
  async function search() {
    q = m.el.querySelector('[data-key="ip:q"]').value.trim();
    loading = true; renderGrid();
    try {
      if (sec === 'media') cands = q ? await call('siteImages', q) : [];
      else cands = await call('searchImages', q, q === d.name ? (d.steamAppId || 0) : 0, sec);
    } catch (e) { cands = []; toast(e.message, 'err'); }
    loading = false;
    if (!S.modals.includes(m)) return;
    if (!cands.some(c => c.kind === tab)) { const alt = tabs.find(t => cands.some(c => c.kind === t[0])); if (alt) tab = alt[0]; }
    renderTabsP(); renderGrid();
    m.el.querySelector('#ipnote').textContent = cands.length ? `${cands.length} imágenes · ${sec === 'games' && !S.set.steamGridDbKey ? 'Fuente: Steam' : 'Fuentes: ' + [...new Set(cands.map(c => c.source.split(' ')[0]))].join(', ')}` : '';
    const first = m.el.querySelector('#ipgrid [data-f]');
    if (first) focusEl(first, { silent: true });
  }
  m.search = search;
  m.setTab = v => { tab = v; renderTabsP(); renderGrid(); };
  m.pick = async i => {
    const c = cands[i];
    const slotK = tabs.find(t => t[0] === c.kind)[2];
    const el = m.el.querySelector(`[data-i="${i}"]`);
    if (el) el.style.opacity = .5;
    try {
      const name = await call('downloadImage', c.url, slotK);
      cands.filter(x => tabs.find(t => t[0] === x.kind)[2] === slotK).forEach(x => x.picked = false);
      c.picked = true;
      owner.ed.d[slotK] = name;
      if (onPick) await onPick(slotK, name); else if (S.modals.includes(owner)) owner.ed.render();
      renderGrid();
      const again = m.el.querySelector(`[data-i="${i}"]`); if (again) focusEl(again, { silent: true, scroll: false });
      toast(({ cover: sec === 'media' ? 'Imagen' : 'Carátula', hero: 'Fondo', logo: sec === 'media' ? 'Icono' : 'Logotipo' })[slotK] + ' aplicado' + (slotK === 'cover' && sec !== 'media' ? 'a' : ''));
    } catch (e) { if (el) el.style.opacity = 1; toast(e.message, 'err'); }
  };
  renderTabsP();
  search();
}
ACT.__ipsearch = () => topModal().search();
ACT.__iptab = (el, d) => topModal().setTab(d.v);
ACT.__ippick = (el, d) => topModal().pick(+d.i);

// =========================================================================
// Ajustes
// =========================================================================
const CYC = {
  autostart: [['', 'No'], ['background', 'En segundo plano'], ['window', 'En una ventana'], ['fullscreen', 'En pantalla completa']],
  closeToTray: [[false, 'Cerrar Lanzadera'], [true, 'Seguir en la bandeja']],
  startSection: [['home', 'Inicio'], ['games', 'Juegos'], ['media', 'Multimedia'], ['activity', 'Actividad'], ['displays', 'Pantallas']],
  summonCombo: [['back+start', 'View + Menú'], ['guide', 'Botón Xbox (Guía)'], ['lb+rb+start', 'LB + RB + Menú'], ['lb+rb+back', 'LB + RB + View'], ['off', 'Desactivado']],
  cardSize: [['s', 'Pequeño'], ['m', 'Mediano'], ['l', 'Grande']],
  background: [['hero', 'Imagen del juego'], ['plain', 'Liso']],
  mouseSpeed: [['slow', 'Lenta'], ['normal', 'Normal'], ['fast', 'Rápida'], ['vfast', 'Muy rápida']],
  mouseCombo: [['l3+r3', 'L3 + R3 (pulsar los dos sticks)'], ['lb+rb+y', 'LB + RB + Y'], ['back+x', 'View + X'], ['off', 'Solo desde el menú rápido']],
  mixStep: [['2', '2 %'], ['5', '5 %'], ['10', '10 %']],
  ambient: [['off', 'Nunca'], ['2', 'A los 2 minutos'], ['5', 'A los 5 minutos'], ['10', 'A los 10 minutos'], ['20', 'A los 20 minutos']],
};
const CYC_DEF = { mouseSpeed: 'normal', mouseCombo: 'l3+r3', mixStep: '5', ambient: '5' };
function cycleValue(k) { return k === 'autostart' ? (S.st.autostart || '') : (S.set[k] || CYC_DEF[k] || S.set[k]); }
function mouseComboText() { const v = S.set.mouseCombo || 'l3+r3'; return v === 'off' ? '' : (CYC.mouseCombo.find(o => o[0] === v) || CYC.mouseCombo[0])[1].replace(/ \(.*\)/, ''); }
function renderSettings() {
  if (S.page === 'settings' && S.audio && Date.now() - (S.audioAt || 0) > 5000) { S.audioAt = Date.now(); setTimeout(loadAudio, 0); }
  const tog = (k, title, sub) => `<button class="srow" data-f data-act="__stog" data-k="${k}" data-key="s:${k}" data-ha="Cambiar"><span class="lbl"><b>${esc(title)}</b>${sub ? `<small>${esc(sub)}</small>` : ''}</span><span class="sw ${S.set[k] ? 'on' : ''}"></span></button>`;
  const cyc = (k, title, sub) => {
    const opts = CYC[k]; const v = cycleValue(k);
    const cur = (opts.find(o => o[0] === v) || opts[0])[1];
    return `<button class="srow" data-f data-cyc data-k="${k}" data-key="s:${k}" data-ha="Cambiar"><span class="lbl"><b>${esc(title)}</b>${sub ? `<small>${esc(sub)}</small>` : ''}</span><span class="cyc"><span class="arr">‹</span>${esc(cur)}<span class="arr">›</span></span></button>`;
  };
  const btn = (act, title, sub, icon) => `<button class="srow" data-f data-act="${act}" data-key="s:${act}" data-ha="Abrir"><span class="lbl"><b>${esc(title)}</b>${sub ? `<small>${esc(sub)}</small>` : ''}</span>${ic(icon || 'chev')}</button>`;
  const txt = (k, title, sub, ph) => `<div class="srow" style="cursor:default"><span class="lbl"><b>${esc(title)}</b>${sub ? `<small>${sub}</small>` : ''}</span><input class="txt" data-f data-k="${k}" data-key="s:${k}" data-stxt value="${esc(S.set[k] || '')}" placeholder="${esc(ph || '')}" spellcheck="false" autocomplete="off"></div>`;
  const p = S.pad || {};
  const padTxt = !p.available ? 'XInput no está disponible en este equipo' : (p.connected && p.connected.length ? `Conectado${p.connected.length > 1 ? 's: ' + p.connected.length : ''}${p.wired ? ' · con cable' : p.battery >= 0 ? ' · batería ' + ['vacía', 'baja', 'media', 'llena'][p.battery] : ''}` : 'Ningún mando conectado ahora mismo');
  S.setCat = S.setCat || (() => { try { return localStorage.getItem('lz.setCat') || 'general'; } catch { return 'general'; } })();
  if (!SCATS.find(c => c.id === S.setCat)) S.setCat = 'general';
  const gamebar = S.st.gameBarGuide && S.ms && S.ms.config.gamepadCombo === 'guide';
  const group = (title, body, extra = '') => `<div class="sgroup"${extra}><h3>${esc(title)}</h3>${body}</div>`;
  const C = {
    general: () =>
      group('Tú', txt('userName', 'Tu nombre', 'Para el saludo de Inicio', 'Opcional')) +
      group('Al encender el PC',
        cyc('autostart', 'Iniciar con Windows', S.st.portable ? 'En la versión portable apunta a este archivo' : 'Recomendado «En segundo plano»: así los atajos, el mando y los modos de pantalla funcionan siempre') +
        cyc('startSection', 'Sección al abrir') +
        tog('startFullscreen', 'Abrir en pantalla completa', 'Modo TV: ocupa toda la pantalla, sin bordes')) +
      group('Secciones',
        tglCtl('Mostrar Domótica', !S.set.hideDomotica, on => { saveSettings({ hideDomotica: !on }); renderTabs(); }, { key: 's:domotica', sub: 'Luces, enchufes y rutinas de Alexa. Si la ocultas, la cuenta de Alexa sigue conectada' })) +
      group('Ventana',
        tglCtl('Por encima de todo en pantalla completa', !S.set.noTopmost, on => saveSettings({ noTopmost: !on }), { key: 's:topmost', sub: 'Al traer Lanzadera, ninguna otra ventana se queda delante. Se aparta sola al abrir un juego o cambiar de ventana' }) +
        `<div class="srow note"><span class="lbl"><b>Al cerrar la ventana</b><small>Lanzadera sigue en segundo plano (bandeja). Para cerrarla del todo: icono de la bandeja › Salir.</small></span></div>`) +
      group('Al jugar',
        tog('minimizeOnLaunch', 'Minimizar al abrir un juego o una web') +
        tog('restoreAfterGame', 'Volver a Lanzadera al cerrar el juego', 'También con juegos de Steam, Epic y Ubisoft')),
    pad: () =>
      group('Mando de Xbox',
        tog('gamepadEnabled', 'Usar el mando (Xbox o PlayStation)', padTxt) +
        cyc('summonCombo', 'Mostrar u ocultar Lanzadera con', 'Desde un juego la trae al frente; si ya está delante, la minimiza y vuelves al juego') +
        (gamebar ? btn('__sgamebar', 'El botón Xbox también abre la Barra de juegos', 'La Barra de juegos de Windows se pone encima del menú rápido. Pulsa para que el botón Xbox sea solo de Lanzadera (Win + G la sigue abriendo)', 'pad') : '')) +
      group('Mando de PlayStation', `<div class="srow note"><span class="lbl"><b>DualSense y DualShock 4 funcionan sin instalar nada</b><small>Por cable o Bluetooth. Equivalencias con los botones que ves en pantalla: Cruz = A, Círculo = B, Cuadrado = X, Triángulo = Y, L1/R1 = LB/RB, L2/R2 = LT/RT, Crear y panel táctil = View, Options = Menú, botón PS = Guía. La vibración solo funciona en mandos de Xbox.</small></span></div>`) +
      group('Vibración', tog('vibration', 'Vibración') + btn('__svib', 'Probar vibración', 'Una vibración corta en el mando conectado', 'pad')) +
      group('Ayuda', btn('__sctl', 'Guía de controles', 'Mando, teclado y ratón', 'info')),
    mouse: () =>
      group('Ratón con el mando',
        `<button class="srow" data-f data-act="__spm" data-key="s:padMouse" data-ha="Cambiar"><span class="lbl"><b>Usar el mando como ratón en Windows</b><small>Fuera de Lanzadera: stick izquierdo mueve el puntero, A clic, B clic derecho, stick derecho desplaza, X teclado en pantalla. ${S.set.mouseCombo === 'off' ? 'Actívalo o desactívalo desde el menú rápido.' : 'Actívalo o desactívalo cuando quieras con ' + esc(mouseComboText()) + ' o desde el menú rápido.'}</small></span><span class="sw ${S.set.padMouse ? 'on' : ''}"></span></button>` +
        cyc('mouseSpeed', 'Velocidad del puntero', 'Mantén LT para ir más preciso y RT para ir más rápido') +
        cyc('mouseCombo', 'Activar o desactivar con') +
        tog('mouseInGames', 'Seguir funcionando dentro de los juegos', 'Desactivado (recomendado): se pausa solo cuando hay un juego a pantalla completa delante, para no mover el ratón mientras juegas') +
        btn('__smousehelp', 'Qué hace cada botón', 'Ratón, desplazamiento, teclas y atajos de Windows', 'info')) +
      group('Permisos',
        `<button class="srow" data-f data-act="__sadmin" data-key="s:admin" data-ha="Cambiar"><span class="lbl"><b>Ejecutar siempre como administrador</b><small>${S.st.elevated ? 'Activado: el mando controla también los programas abiertos como administrador (algunos juegos y lanzadores, el Administrador de tareas…). Los juegos y webs se siguen abriendo como usuario normal.' : 'Necesario para que el mando controle programas abiertos como administrador. Windows pide permiso una sola vez; después Lanzadera se abre así sola, sin preguntar.'}</small></span><span class="sw ${S.st.elevated && !S.set.noAdmin ? 'on' : ''}"></span></button>`) +
      group('Programas con regla propia', mouseAppsHTML()),
    sound: () =>
      `<div class="sgroup" id="audiogrp"><h3>Dispositivos</h3>${audioSettingsHTML()}</div>` +
      group('Mezclador de audio', cyc('mixStep', 'Paso del volumen', 'Cuánto sube o baja cada pulsación (mando, flechas o rueda) en el mezclador del menú rápido')),
    keys: () => modesSettingsHTML(),
    look: () =>
      group('Color',
        `<div class="srow note"><span class="lbl"><b>Color de acento</b><small>Se usa en toda Lanzadera y en el menú rápido</small></span><span class="swatches">${ACCENTS.map(c => `<button class="swatch ${S.set.accent === c ? 'on' : ''}" style="--sw:${c}" data-f data-act="__sacc" data-v="${c}" data-key="s:acc:${c}"></button>`).join('')}</span></div>`) +
      group('Biblioteca', cyc('cardSize', 'Tamaño de las carátulas') + cyc('background', 'Fondo') + tog('showHidden', 'Mostrar elementos ocultos')) +
      group('Movimiento',
        cyc('ambient', 'Modo ambiente', 'Si no tocas nada, tus juegos pasan a pantalla completa con el reloj. También evita que la imagen se quede fija en la tele') +
        tglCtl('Tráiler de fondo en las fichas', !S.set.noTrailers, on => saveSettings({ noTrailers: !on }), { key: 's:trailers', sub: 'Sin sonido. Usa internet cada vez que abres una ficha' }) +
        tog('lessMotion', 'Menos animaciones', 'Cambios directos, sin movimientos ni transiciones')) +
      group('Detalles', tog('clock24', 'Reloj de 24 horas') + tog('sounds', 'Sonidos de navegación')),
    library: () =>
      group('Juegos', btn('import', 'Importar juegos instalados', 'Steam, Epic Games, GOG Galaxy y Ubisoft Connect', 'import')) +
      group('Imágenes de internet',
        txt('steamGridDbKey', 'Clave de SteamGridDB (opcional)', 'Sin clave se usan las imágenes oficiales de Steam. Con una clave gratuita hay miles de carátulas, logotipos y fondos, también para juegos que no son de Steam.', 'Pega aquí tu clave') +
        btn('__ssgdb', 'Conseguir una clave gratuita', 'Abre steamgriddb.com en el navegador (inicia sesión y copia la clave «API»)', 'ext') +
        btn('__sautoart', 'Buscar las imágenes que faltan', 'Para todos los juegos y servicios sin carátula', 'magic')) +
      group('Copia de seguridad',
        btn('__sexport', 'Exportar copia de seguridad', 'Guarda biblioteca e imágenes en un .zip en Documentos', 'download') +
        btn('__simport', 'Restaurar copia de seguridad', 'Sustituye la biblioteca actual', 'restart') +
        btn('__sdata', 'Abrir la carpeta de datos', S.st.dataDir || '', 'folder')),
    updates: () => updatesHTML(group),
    about: () =>
      `<div class="sxabout"><div class="sxlogo">${ic('games')}</div><div><b>Lanzadera</b><span>Versión ${esc(S.st.version || '')}${S.st.portable ? ' · Portable' : ''}</span><small>Centro de juegos y multimedia con control híbrido: ratón, teclado y mando de Xbox o PlayStation.</small></div></div>` +
      group('Ayuda', btn('__sctl', 'Guía de controles', 'Mando, teclado y ratón', 'info') + btn('__sdata', 'Abrir la carpeta de datos', S.st.dataDir || '', 'folder')),
  };
  const cat = SCATS.find(c => c.id === S.setCat);
  const nav = SCATS.map(c => `<button class="sxcat ${c.id === S.setCat ? 'on' : ''}" style="--cc:${c.color}" data-f data-scat="${c.id}" data-act="__scat" data-key="s:cat:${c.id}" data-ha="Abrir">
      <span class="sxci">${ic(c.icon)}</span><span class="sxct"><b>${esc(c.label)}</b><small>${esc(c.short)}</small></span></button>`).join('');
  const chips = sxChipsHTML(cat.id);
  $('#p-settings').innerHTML = `<div class="sx">
    <nav class="sxnav"><div class="sxnavh"><span class="sxnavi">${ic('settings')}</span><div><b>Ajustes</b><small>Lanzadera ${esc(S.st.version || '')}</small></div></div>${nav}</nav>
    <section class="sxmain" style="--cc:${cat.color}" data-cat="${cat.id}">
      <header class="sxhero"><span class="sxhi">${ic(cat.icon)}</span><div class="sxht"><h2>${esc(cat.label)}</h2><p>${esc(cat.desc)}</p><div class="sxchips">${chips}</div></div></header>
      <div class="sxbody">${C[cat.id]()}</div>
    </section></div>`;
  $$('#p-settings [data-stxt]').forEach(inp => inp.addEventListener('change', () => saveSettings({ [inp.dataset.k]: inp.value.trim() })));
  $$('#p-settings [data-stxt]').forEach(inp => inp.addEventListener('input', () => { if (inp.dataset.k === 'userName') { S.set.userName = inp.value.trim(); } }));
  $$('#p-settings [data-stxt]').forEach(inp => inp.dataset.enter = '__stxtok');
}
const SCATS = [
  { id: 'general', label: 'General', short: 'Inicio y ventana', icon: 'home', color: '#7c5cff', desc: 'Cómo arranca Lanzadera, cómo se comporta la ventana y qué hace al abrir un juego.' },
  { id: 'pad', label: 'Mando', short: 'Botones y vibración', icon: 'pad', color: '#22c55e', desc: 'El mando de Xbox o de PlayStation (DualSense, DualShock 4) dentro de Lanzadera y la combinación para traerla desde cualquier juego.' },
  { id: 'mouse', label: 'Ratón con el mando', short: 'Controla Windows', icon: 'move', color: '#38bdf8', desc: 'Usa el mando como ratón y teclado fuera de Lanzadera, con reglas para cada programa.' },
  { id: 'sound', label: 'Sonido', short: 'Dispositivos y mezclador', icon: 'speaker', color: '#4f8cff', desc: 'Qué salidas y micrófonos aparecen en el menú rápido y en el móvil, y cómo funciona el mezclador.' },
  { id: 'keys', label: 'Atajos y modos', short: 'Teclado y menú rápido', icon: 'kbd', color: '#f59e0b', desc: 'Atajos de teclado, el botón del mando para el menú rápido y los avisos al cambiar de modo de pantalla.' },
  { id: 'look', label: 'Apariencia', short: 'Color y detalles', icon: 'star', color: '#ec4899', desc: 'El color de acento, el tamaño de las carátulas, el fondo y los pequeños detalles.' },
  { id: 'library', label: 'Biblioteca', short: 'Juegos, imágenes y copias', icon: 'library', color: '#14b8a6', desc: 'Importa juegos, busca carátulas en internet y guarda o restaura una copia de seguridad.' },
  { id: 'updates', label: 'Actualizaciones', short: 'Versiones nuevas', icon: 'download', color: '#8b9cff', desc: 'Pasa a la última versión con un botón. Tu biblioteca, carátulas y ajustes se conservan.' },
  { id: 'about', label: 'Acerca de', short: 'Versión y ayuda', icon: 'info', color: '#94a3b8', desc: 'Información de esta Lanzadera.' },
];
const sxChips = {
  general: () => [[S.st.autostart ? 'Se inicia con Windows' : 'No se inicia con Windows', !!S.st.autostart], [S.st.elevated ? 'Como administrador' : 'Como usuario normal']],
  pad: () => { const p = S.pad || {}; return [[p.connected && p.connected.length ? 'Mando conectado' : 'Sin mando', !!(p.connected && p.connected.length)], [S.set.vibration ? 'Vibración activada' : 'Sin vibración']]; },
  mouse: () => [[S.set.padMouse ? 'Activado' : 'Desactivado', !!S.set.padMouse], [S.st.elevated ? 'Con permisos de administrador' : 'Sin permisos de administrador', S.st.elevated ? true : undefined]],
  sound: () => { const a = S.audio; const o = a && a.outputs.find(d => d.default); const i = a && a.inputs.find(d => d.default); return [o ? ['Salida: ' + o.name, true] : null, i ? ['Micrófono: ' + i.name] : null].filter(Boolean); },
  updates: () => [['Versión ' + (S.st.version || '')], S.upd?.newer ? ['Hay una versión nueva', true] : null].filter(Boolean),
  about: () => [[S.st.portable ? 'Versión portable' : 'Versión instalada']],
};
function sxChipsHTML(id) {
  return (sxChips[id] ? sxChips[id]() : []).map(([t, ok]) => `<span class="sxchip ${ok === true ? 'ok' : ok === false ? 'off' : ''}">${esc(t)}</span>`).join('');
}
function refreshSxChips() { const c = $('#p-settings .sxchips'); if (c && S.setCat) c.innerHTML = sxChipsHTML(S.setCat); }
ACT.__hwsound = () => { S.setCat = 'sound'; goPage('settings'); };
ACT.__scat = (el, d) => { setSettingsCat(d.scat, S.input !== 'mouse'); };
function setSettingsCat(id, focusContent) {
  if (!id || (S.setCat === id && !focusContent)) return;
  const changed = S.setCat !== id;
  S.setCat = id;
  try { localStorage.setItem('lz.setCat', id); } catch { }
  if (changed) {
    const pg = $('#p-settings'); const key = 's:cat:' + id;
    renderSettings();
    const el = pg.querySelector(`[data-key="${CSS.escape(key)}"]`);
    if (el && !focusContent) focusEl(el, { silent: true, scroll: false });
    const body = pg.querySelector('.sxbody'); if (body) body.animate([{ opacity: 0, transform: 'translateY(8px)' }, { opacity: 1, transform: 'none' }], { duration: 180, easing: 'ease-out' });
    pg.scrollTo({ top: 0 });
  }
  if (focusContent) { const f = $('#p-settings .sxbody [data-f]'); if (f) focusEl(f); }
}
ACT.__stxtok = el => { saveSettings({ [el.dataset.k]: el.value.trim() }); toast('Guardado'); };
ACT.__stog = (el, d) => {
  const k = d.k;
  saveSettings({ [k]: !S.set[k] });
  el.querySelector('.sw').classList.toggle('on', !!S.set[k]);
  if (k === 'showHidden') softRender();
  if (k === 'sounds' && S.set.sounds) snd('ok');
};
async function cycleSetting(el, dir) {
  const k = el.dataset.k;
  let opts = CYC[k];
  if (k === 'summonCombo' && S.ms) opts = opts.filter(o => o[0] === 'off' || o[0] !== S.ms.config.gamepadCombo);
  const v = cycleValue(k);
  let i = opts.findIndex(o => o[0] === v); if (i < 0) i = 0;
  const nv = opts[(i + dir + opts.length) % opts.length][0];
  snd('move');
  if (k === 'autostart') {
    try { S.st.autostart = await call('setAutostart', nv); } catch (e) { toast(e.message, 'err'); }
  } else await saveSettings({ [k]: nv });
  el.querySelector('.cyc').innerHTML = `<span class="arr">‹</span>${esc((opts.find(o => o[0] === cycleValue(k)) || opts[0])[1])}<span class="arr">›</span>`;
  if (k === 'cardSize' || k === 'background') applySettings();
  if (k === 'mouseCombo') softRender();
}
ACT.__sacc = (el, d) => { saveSettings({ accent: d.v }); $$('#p-settings .swatch').forEach(s => s.classList.toggle('on', s.dataset.v === d.v)); };
ACT.__svib = () => call('vibrate', 300);
ACT.__spm = async el => {
  const on = !S.set.padMouse;
  try { await call('setPadMouse', on); S.set.padMouse = on; } catch (e) { toast(e.message, 'err'); }
  el.querySelector('.sw').classList.toggle('on', !!S.set.padMouse);
  toast(on ? 'Ratón con el mando activado: funciona fuera de Lanzadera' : 'Ratón con el mando desactivado');
};
ACT.__smousehelp = () => openControls('mouse');

// ---------- Sonido: qué salidas y micrófonos se ven, y con qué nombre ----------
let audioLoading = false;
async function loadAudio() {
  if (audioLoading) return;
  audioLoading = true;
  try { S.audio = await call('audioLists'); } catch (e) { S.audio = { outputs: [], inputs: [], error: e.message }; }
  audioLoading = false;
  refreshHomeWidgets();
  const g = $('#audiogrp');
  if (g && S.page === 'settings') { const k = focused() && focused().dataset.key; g.innerHTML = '<h3>Dispositivos</h3>' + audioSettingsHTML(); refreshSxChips(); if (k && k.startsWith('au:')) { const el = g.querySelector(`[data-key="${CSS.escape(k)}"]`); if (el) focusEl(el, { silent: true, scroll: false }); } }
}
function audioSettingsHTML() {
  if (!S.audio) { loadAudio(); return `<div class="srow" style="cursor:default"><span class="lbl"><b>Buscando dispositivos de sonido…</b></span></div>`; }
  const row = (d, kind) => `<button class="srow audrow ${d.hidden ? 'off' : ''}" data-f data-act="__auhide" data-actx="__auname" data-acty="__auuse" data-id="${esc(d.id)}" data-key="au:${kind}:${esc(d.id)}"
      data-ha="${d.hidden ? 'Mostrar' : 'Ocultar'}" data-hx="Cambiar nombre" data-hy="${d.default ? '' : 'Usar ahora'}">
      <span class="audic">${ic(d.icon || 'speaker')}</span>
      <span class="lbl"><b>${esc(d.name)}${d.default ? '<span class="tag ok">En uso</span>' : ''}</b><small>${d.name !== d.realName ? esc(d.realName) + ' · ' : ''}${d.hidden ? 'Oculto en el menú rápido y en el móvil' : 'Visible en el menú rápido y en el móvil'}</small></span>
      <span class="sw ${d.hidden ? '' : 'on'}"></span></button>`;
  const a = S.audio;
  return `<div class="srow" style="cursor:default"><span class="lbl"><b>Elige qué dispositivos aparecen</b><small>Al cambiar de sonido desde el menú rápido (botón Xbox › Salida de sonido / Micrófono) o desde el móvil solo salen los visibles. ${S.input === 'mouse' ? 'Clic: mostrar u ocultar · clic derecho: cambiar el nombre.' : 'A: mostrar u ocultar · X: cambiar el nombre · Y: usarlo ahora.'} El sonido de cada modo de pantalla se sigue eligiendo en el modo.</small></span></div>
    <div class="audsec">${ic('speaker')}Salidas</div>${a.outputs.map(d => row(d, 'o')).join('') || '<div class="sub" style="padding:.4rem 1rem">Ninguna</div>'}
    <div class="audsec">${ic('mic')}Micrófonos</div>${a.inputs.map(d => row(d, 'i')).join('') || '<div class="sub" style="padding:.4rem 1rem">Ninguno</div>'}
    ${a.error ? `<div class="sub" style="color:var(--bad);padding:.4rem 1rem">${esc(a.error)}</div>` : ''}`;
}
const audioById = id => [...(S.audio?.outputs || []), ...(S.audio?.inputs || [])].find(d => d.id === id);
ACT.__auhide = async (el, d) => {
  const dev = audioById(d.id); if (!dev) return;
  if (!dev.hidden && dev.default) toast('Se oculta, pero mientras esté en uso seguirá apareciendo');
  try { S.audio = await call('setAudioHidden', d.id, !dev.hidden); } catch (e) { toast(e.message, 'err'); }
  loadAudio();
};
ACT.__auname = async (el, d) => {
  const dev = audioById(d.id); if (!dev) return;
  const v = await promptBox('Nombre del dispositivo', 'Cómo quieres verlo (vacío = el de Windows)', dev.name === dev.realName ? '' : dev.name, { placeholder: dev.realName, ok: 'Guardar' });
  if (v === null) return;
  try { S.audio = await call('setAudioName', d.id, v); } catch (e) { toast(e.message, 'err'); }
  loadAudio();
};
ACT.__auuse = async (el, d) => {
  const dev = audioById(d.id); if (!dev || dev.default) return;
  try { S.audio = await call('chooseAudio', d.id); toast('Ahora: ' + dev.name); } catch (e) { toast(e.message, 'err'); }
  loadAudio();
};
const RULE_TXT = { on: 'Ratón siempre activo', off: 'Ratón nunca' };
function mouseAppsHTML() {
  const m = S.set.mouseApps || {};
  const keys = Object.keys(m).sort();
  if (!keys.length) return `<div class="srow" style="cursor:default"><span class="lbl"><b>Programas con regla propia</b><small>Ninguno. Desde un juego, pulsa la combinación del ratón para activarlo solo en ese juego, o usa la tarjeta «Ratón en…» del menú rápido.</small></span></div>`;
  return keys.map(k => `<button class="srow" data-f data-act="__smapp" data-exe="${esc(k)}" data-key="s:mapp:${esc(k)}" data-ha="Cambiar"><span class="lbl"><b>${esc(k)}</b><small>Pulsa para cambiar: siempre activo → nunca → automático (quitar)</small></span><span class="cyc">${esc(RULE_TXT[m[k]] || m[k])}</span></button>`).join('');
}
ACT.__smapp = async (el, d) => {
  const cur = (S.set.mouseApps || {})[d.exe] || '';
  const next = { on: 'off', off: '' }[cur] ?? '';
  try { S.set.mouseApps = await call('setMouseAppRule', d.exe, next) || {}; } catch (e) { toast(e.message, 'err'); }
  softRender();
};
ACT.__sadmin = async () => {
  const on = !(S.st.elevated && !S.set.noAdmin);
  try {
    if (on) { toast('Reiniciando como administrador…'); await call('restartAsAdmin'); }
    else { S.set.noAdmin = true; toast('Reiniciando como usuario normal…'); await call('restartAsUser'); }
  } catch (e) { toast(e.message, 'err'); }
};
ACT.__sgamebar = async () => {
  try { S.st.gameBarGuide = await call('setGameBarGuide', false); toast('Listo: el botón Xbox ya solo abre el menú rápido'); } catch (e) { toast(e.message, 'err'); }
  softRender();
};
window.__onPadMouse = on => {
  if (!S.set) return;
  S.set.padMouse = !!on;
  const sw = document.querySelector('[data-key="s:padMouse"] .sw');
  if (sw) sw.classList.toggle('on', !!on);
};
ACT.__sctl = () => openControls();
ACT.__ssgdb = () => call('openURL', 'https://www.steamgriddb.com/profile/preferences/api');
ACT.__sautoart = () => {
  const ids = S.items.filter(i => i.section === 'media' ? !i.cover && !i.logo : !i.cover).map(i => i.id);
  if (!ids.length) { toast('Todos tienen imagen'); return; }
  call('autoArt', ids); toast(`Buscando imágenes para ${ids.length} elementos…`, 'ok', 'magic');
};
ACT.__sexport = async () => { try { const p = await call('exportBackup'); toast('Copia guardada en ' + p); } catch (e) { toast(e.message, 'err'); } };
ACT.__simport = async () => {
  const p = await pickFile('Elige la copia de seguridad (.zip)', 'zip');
  if (!p) return;
  if (!(await confirmBox('¿Restaurar la copia?', 'Tu biblioteca actual se sustituirá por la de la copia.', 'Restaurar', true))) return;
  try { await call('importBackup', p); await refreshState(); toast('Copia restaurada'); } catch (e) { toast(e.message, 'err'); }
};
ACT.__sdata = () => call('openDataDir');

// =========================================================================
// Bienvenida
// =========================================================================
function openWelcome() {
  const m = openModal({
    style: 'width:min(52rem,94vw)',
    html: `<div class="body" style="padding:2.4rem 2.4rem 1rem;text-align:center">
      <div class="brand" style="justify-content:center;margin-bottom:1.2rem"><div class="mark" style="width:3.4rem;height:3.4rem;border-radius:1rem"><svg viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" style="width:2rem;height:2rem"><path d="M5 19 19 5"/><path d="M9 5h10v10"/></svg></div></div>
      <h1 style="font-size:2.2rem;font-weight:800">Bienvenido a Lanzadera</h1>
      <p class="sub" style="font-size:1.05rem;line-height:1.55;max-width:38rem;margin:.8rem auto 0">Tus juegos, Steam Big Picture y tus plataformas de series en un solo sitio. Úsalo con <b>ratón</b>, <b>teclado</b> o <b>mando de Xbox o PlayStation</b>: todo funciona igual y la barra de abajo te dice qué hace cada botón.</p>
      <p class="sub" style="font-size:.95rem;margin-top:1rem">Desde cualquier juego, pulsa <b>${esc(comboLabel(S.set.summonCombo || 'back+start'))}</b> en el mando para volver aquí.</p>
    </div><footer style="justify-content:center;border:0;padding-bottom:2rem">
      <button class="btn big pri" data-f data-act="__wimp" data-key="w:imp">${ic('import')}Importar mis juegos</button>
      <button class="btn big" data-f data-act="__wok" data-key="w:ok">Empezar</button></footer>`,
    onClose: () => saveSettings({ welcomed: true }),
  });
  void m;
}
ACT.__wimp = () => { topModal().close(); openImport(); };
ACT.__wok = () => topModal().close();

// =========================================================================
// Arranque
// =========================================================================
async function init() {
  try {
    const st = await call('state');
    S.st = st; S.items = st.items || []; S.set = st.settings || {}; S.pad = st.pad || S.pad; S.fs = !!st.fullscreen; S.playing = st.playing || []; S.upd = st.update;
  } catch (e) {
    document.body.innerHTML = `<div class="empty" style="margin-top:20vh"><h3>No se pudo conectar con Lanzadera</h3><div>${esc(e.message)}</div></div>`;
    return;
  }
  applySettings();
  renderPadStatus(); renderNow(); renderUpd(); loadExtras();
  tick(); setInterval(tick, 5000);
  S.ready = true;
  const startPage = S.st.startPage || S.set.startSection || 'home';
  goPage(['home', 'games', 'media', 'activity', 'displays', 'domotica'].includes(startPage) ? startPage : 'home');
  loadModes().then(() => { if (S.page === 'home' || S.page === 'displays' || S.page === 'settings') softRender(); });
  document.querySelector('[data-act="powerMenu"]').innerHTML = ic('power');
  if (!S.set.welcomed) openWelcome();
  if (S.st.updated) {
    toast(`Lanzadera se ha actualizado a la versión ${S.st.updated}`, 'ok', 'check');
    if (S.st.updatedTV && !S.fs) call('setFullscreen', true);
  }
  updateHints();
}
setTimeout(init, 0);
