/* =========================================================================
   Pantallas: modos de pantalla y sonido (antes «Configurador de Pantallas»)
   ========================================================================= */

// ---------- Controles genéricos: selector (‹ valor ›) e interruptor ----------
const SEL = {};
const TGL = {};
let ctlSeq = 0;
function selCtl(opts, value, onChange, o = {}) {
  const id = 'c' + (++ctlSeq);
  SEL[id] = { opts, value, onChange, title: o.title || o.label };
  const cur = (opts.find(x => x[0] === value) || [null, o.unknown || '—'])[1];
  return `<button class="srow sel ${o.cls || ''}" data-f data-sel="${id}" data-key="${esc(o.key || id)}" data-ha="Elegir" ${o.disabled ? 'disabled' : ''}>
    <span class="lbl"><b>${esc(o.label)}</b>${o.sub ? `<small>${esc(o.sub)}</small>` : ''}</span>
    <span class="cyc"><span class="arr">‹</span><span class="cv">${esc(cur)}</span><span class="arr">›</span></span></button>`;
}
function tglCtl(label, on, onToggle, o = {}) {
  const id = 't' + (++ctlSeq);
  TGL[id] = { on: !!on, onToggle };
  return `<button class="srow ${o.cls || ''}" data-f data-act="__tgl" data-t="${id}" data-key="${esc(o.key || id)}" data-ha="Cambiar">
    <span class="lbl"><b>${esc(label)}</b>${o.sub ? `<small>${esc(o.sub)}</small>` : ''}</span><span class="sw ${on ? 'on' : ''}"></span></button>`;
}
ACT.__tgl = (el, d) => {
  const t = TGL[d.t]; if (!t) return;
  t.on = !t.on;
  el.querySelector('.sw').classList.toggle('on', t.on);
  t.onToggle(t.on, el);
};
function selSet(el, s, v) {
  s.value = v;
  const cv = el.querySelector('.cv');
  if (cv) cv.textContent = (s.opts.find(x => x[0] === v) || [null, '—'])[1];
  s.onChange(v, el);
}
function selCycle(el, dir) {
  const s = SEL[el.dataset.sel]; if (!s || el.disabled || !s.opts.length) return;
  let i = s.opts.findIndex(x => x[0] === s.value);
  if (i < 0) i = dir > 0 ? -1 : 0;
  const n = s.opts[(i + dir + s.opts.length) % s.opts.length][0];
  snd('move');
  selSet(el, s, n);
}
function selMenu(el) {
  const s = SEL[el.dataset.sel]; if (!s || el.disabled) return;
  const key = el.dataset.key;
  openMenu({
    title: s.title, width: '30rem', items: s.opts.map((o, i) => ({
      id: 'o' + i, icon: o[0] === s.value ? 'check' : 'chev', label: o[1],
      run: () => {
        const cur = document.querySelector(`[data-key="${CSS.escape(key)}"]`) || el;
        selSet(cur, SEL[cur.dataset.sel] || s, o[0]);
      },
    })),
  });
}

// ---------- Estado ---------------------------------------------------------------
const ORIENT = ['Horizontal', 'Vertical', 'Horizontal (volteada)', 'Vertical (volteada)'];
const MODE_COMBOS = [['guide', 'Botón Xbox (Guía)'], ['back+start', 'View + Menú'], ['lb+rb+start', 'LB + RB + Menú'], ['lb+rb+back', 'LB + RB + View'], ['', 'Desactivado']];
let msLoading = null;
async function loadModes() {
  if (msLoading) return msLoading;
  msLoading = (async () => {
    try { S.ms = await call('modesState'); } catch (e) { S.ms = S.ms || null; }
    msLoading = null;
    if (typeof renderTopButtons === 'function') renderTopButtons();
    if (typeof refreshHomeWidgets === 'function') refreshHomeWidgets();
    return S.ms;
  })();
  return msLoading;
}
const modes = () => (S.ms && S.ms.config && S.ms.config.modes) || [];
const modeById = id => modes().find(m => m.id === id);
const monById = id => ((S.ms && S.ms.monitors) || []).find(m => m.id === id);
const monNumber = id => { const i = ((S.ms && S.ms.monitors) || []).findIndex(m => m.id === id); return i < 0 ? '–' : i + 1; };

window.__onModesChanged = async () => { await loadModes(); renderTopButtons(); if (S.page === 'displays' || S.page === 'home') softRender(); };
window.__onApplied = (id, err) => {
  const m = modeById(id);
  if (err) { snd('err'); toast((m ? m.name + ': ' : '') + err, 'err'); }
  else toast((m ? m.name : 'Modo') + ' aplicado', 'ok', 'monitor');
  S.applyingMode = null;
  loadModes().then(() => softRender());
};
window.__goPage = p => { closeAllModals(); goPage(p); };

async function saveModes(silent) {
  try {
    S.ms.hotkeyErrors = await call('saveModes', S.ms.config) || {};
    if (!silent) { const errs = Object.values(S.ms.hotkeyErrors); if (errs.length) toast('Atajo: ' + errs[0], 'err'); }
  } catch (e) { toast('No se pudo guardar: ' + e.message, 'err'); }
}

async function applyModeNow(m) {
  if (!m) return;
  S.applyingMode = m.id;
  toast('Aplicando ' + m.name + '…', 'ok', 'monitor');
  try { await call('applyMode', m); call('vibrate', 120).catch(() => { }); } catch (e) { toast(e.message, 'err'); S.applyingMode = null; }
}

// ---------- Resúmenes ------------------------------------------------------------
function audioName(list, id) { const d = (list || []).find(x => x.id === id); return d ? d.name : (id ? 'Dispositivo no conectado' : ''); }
function modeSummary(m) {
  const lines = [];
  const on = (m.displays || []).filter(d => d.enabled);
  if (on.length) {
    lines.push(['monitor', on.map(d => {
      const mon = monById(d.monitorId);
      const nm = mon ? mon.name : (d.name || 'Pantalla');
      return (d.primary && on.length > 1 ? '★ ' : '') + nm + (d.width ? ` · ${d.width}×${d.height}` : '') + (d.refresh ? ` · ${d.refresh} Hz` : '');
    }).join('  +  ')]);
  } else if ((m.displays || []).length) lines.push(['alert', 'No enciende ninguna pantalla']);
  if (m.audioOut) lines.push(['volume', audioName(S.ms && S.ms.audioOut, m.audioOut) + (m.volume != null ? ` · ${m.volume}\u00a0%` : '')]);
  const opens = (m.launch || []).filter(l => l.path && l.action !== 'close').map(l => launchLabel(l.path));
  if (opens.length) lines.push(['play', 'Abre ' + opens.join(', ')]);
  if (m.openLauncher) lines.push(['rocket', m.openLauncher === 'fullscreen' ? 'Abre Lanzadera a pantalla completa' : 'Abre Lanzadera en una ventana']);
  else if (m.launcherView) lines.push(['rocket', m.launcherView === 'fullscreen' ? 'Lanzadera a pantalla completa' : 'Lanzadera en ventana']);
  return lines;
}
function launchLabel(p) {
  p = String(p || '').trim();
  if (/^steam:\/\/.*bigpicture/i.test(p)) return 'Steam Big Picture';
  if (/^steam:\/\/rungameid\/(\d+)/i.test(p)) { const id = +p.match(/(\d+)/)[1]; const g = S.items.find(i => i.steamAppId === id); return g ? g.name : 'juego de Steam'; }
  const it = S.items.find(i => i.target && i.target === p); if (it) return it.name;
  if (/^https?:\/\//i.test(p)) { try { return new URL(p).hostname.replace(/^www\./, ''); } catch (e) { return p; } }
  return p.split(/[\\/]/).pop().replace(/\.(exe|lnk|url)$/i, '');
}

// ---------- Página «Pantallas» -----------------------------------------------------
function modeCard(m, ctx, compact) {
  const active = S.ms && S.ms.config.lastMode === m.id;
  const auto = m.autoProcess || m.autoDisplay;
  const sum = compact ? [] : modeSummary(m);
  const c = m.color || '#4f8cff';
  return `<button class="mcard ${compact ? 'compact' : ''} ${active ? 'active' : ''}" data-f data-mode="${m.id}" data-act="__mapply" data-key="${ctx}:${m.id}" data-ha="${active ? 'Volver a aplicar' : 'Activar'}" data-hx="Opciones" data-hy="Editar" data-acty="__medit" data-actx="__mmenu" style="--mc:${c};--mcr:${rgb(c)}">
    ${compact ? '' : `<div class="mviz">${modeLayoutHTML(m)}</div>`}
    <div class="mtop"><span class="mdot"></span><span class="mname">${esc(m.name || 'Sin nombre')}</span>${active ? '<span class="mlive">Activo</span>' : ''}</div>
    ${compact ? `<div class="mhk">${m.hotkey ? `<span class="kc">${esc(m.hotkey)}</span>` : '&nbsp;'}</div>` :
      `<div class="msum">${sum.map(([i, t]) => `<div>${ic(i)}<span>${esc(t)}</span></div>`).join('') || '<div class="sub">Sin cambios configurados</div>'}</div>
       <div class="mfoot">${m.hotkey ? `<span class="kc">${esc(m.hotkey)}</span>` : ''}${auto ? '<span class="mtag">Auto</span>' : ''}${S.applyingMode === m.id ? '<span class="mtag">Aplicando…</span>' : ''}</div>`}
  </button>`;
}
// layoutHTML dibuja pantallas a escala (como en Configuración de Windows).
// list: [{x, y, w, h, n, primary, on, label}]
function layoutHTML(list, cls = '') {
  if (!list.length) return `<div class="lay empty ${cls}">${ic('monitor')}<span>Sin pantallas</span></div>`;
  // Las que no tienen posición se colocan en fila a la derecha.
  let nx = list.some(d => d.x != null) ? Math.max(...list.filter(d => d.x != null).map(d => d.x + d.w)) + 120 : 0;
  list = list.map(d => { if (d.x != null) return d; const o = { ...d, x: nx, y: 0 }; nx += d.w + 120; return o; });
  const minX = Math.min(...list.map(d => d.x)), minY = Math.min(...list.map(d => d.y));
  const maxX = Math.max(...list.map(d => d.x + d.w)), maxY = Math.max(...list.map(d => d.y + d.h));
  const W = maxX - minX || 1, H = maxY - minY || 1;
  return `<div class="lay ${cls}" style="--ar:${(W / H).toFixed(3)}"><div class="layin">${list.map(d => `<div class="lmon ${d.on ? '' : 'off'} ${d.primary ? 'pri' : ''}" style="left:${(d.x - minX) / W * 100}%;top:${(d.y - minY) / H * 100}%;width:${d.w / W * 100}%;height:${d.h / H * 100}%">
      <span class="ln">${d.n}</span>${d.label ? `<span class="ll">${esc(d.label)}</span>` : ''}${d.primary ? '<span class="lp">★</span>' : ''}</div>`).join('')}</div></div>`;
}
function modeLayoutHTML(m) {
  const on = (m.displays || []).filter(d => d.enabled);
  return layoutHTML(on.map(d => {
    const mon = monById(d.monitorId) || {};
    const w = d.width || mon.w || 1920, h = d.height || mon.h || 1080;
    const rot = (d.orientation || 0) % 2 === 1;
    return { x: d.autoPosition || d.x == null ? null : d.x, y: d.y || 0, w: rot ? h : w, h: rot ? w : h, n: monNumber(d.monitorId), primary: d.primary && on.length > 1, on: true, label: '' };
  }), 'sm');
}
function renderDisplays() {
  const el = $('#p-displays');
  if (!S.ms) {
    el.innerHTML = '<div class="spin"></div><p class="sub" style="text-align:center">Leyendo pantallas y sonido…</p>';
    loadModes().then(() => { if (S.page === 'displays') { renderDisplays(); focusFirst(el, S.pageFocus.displays); } });
    return;
  }
  const c = S.ms.config;
  const act = modeById(c.lastMode);
  const mons = S.ms.monitors || [];
  const live = mons.filter(m => m.active).map(m => ({ x: m.x, y: m.y, w: (m.orientation || 0) % 2 ? m.h : m.w, h: (m.orientation || 0) % 2 ? m.w : m.h, n: monNumber(m.id), primary: m.primary && mons.filter(x => x.active).length > 1, on: true, label: m.name }));
  const ac = act ? act.color || '#4f8cff' : '#64748b';
  const sum = act ? modeSummary(act) : [];
  const qa = (act_, key, icon, label, sub) => `<button class="dxqa" data-f data-act="${act_}" data-key="${key}" data-ha="${esc(label)}"><span class="dxqi">${ic(icon)}</span><span><b>${esc(label)}</b>${sub ? `<small>${esc(sub)}</small>` : ''}</span></button>`;
  const hk = k => c[k] ? ` · ${c[k]}` : '';
  el.innerHTML = `<div class="dx">
    ${S.ms.migrated && !S.set.modesMigratedSeen ? `<div class="note-box">${ic('info')}<span>Tus modos del <b>Configurador de Pantallas</b> se han importado. A partir de ahora todo funciona desde Lanzadera: atajos, mando, bandeja y accesos directos.</span><button class="btn sm" data-f data-act="__mmigok" data-key="d:migok">Entendido</button></div>` : ''}
    ${S.ms.oldRunning ? `<div class="note-box warn">${ic('alert')}<span>El antiguo <b>Configurador de Pantallas</b> sigue abierto. Ciérralo para que los atajos y el mando no se pisen: ahora todo lo hace Lanzadera.</span><button class="btn sm" data-f data-act="__mcloseold" data-key="d:closeold">Cerrarlo</button></div>` : ''}
    <section class="dxhero" style="--mc:${ac};--mcr:${rgb(ac)}">
      <div class="dxnow">
        <span class="dxkick"><span class="dxpulse"></span>${act ? 'Modo activo' : 'Sin modo activo'}</span>
        <h1>${esc(act ? act.name : 'Configuración actual')}</h1>
        <div class="dxsum">${sum.map(([i, t]) => `<div>${ic(i)}<span>${esc(t)}</span></div>`).join('') || `<div>${ic('monitor')}<span>${mons.filter(m => m.active).length} pantallas encendidas</span></div>`}</div>
        <div class="dxtags">${act && act.hotkey ? `<span class="kc">${esc(act.hotkey)}</span>` : ''}${act && (act.autoProcess || act.autoDisplay) ? '<span class="mtag">Automático</span>' : ''}<span class="mtag">${modes().length} modos</span></div>
      </div>
      <div class="dxlive"><span class="dxcap">Ahora mismo</span>${layoutHTML(live, 'lg')}</div>
    </section>
    <div class="dxqas">
      ${qa('__mnext', 'd:next', 'chev', 'Siguiente modo', c.cycleHotkey || '')}
      ${qa('__mundo', 'd:undo', 'restart', 'Deshacer cambio', c.undoHotkey || '')}
      ${qa('__mident', 'd:ident', 'monitor', 'Identificar pantallas', 'Muestra el número en cada una')}
      ${qa('__msel', 'd:sel', 'pad', 'Menú rápido', c.selectorHotkey || '')}
      ${qa('__mset', 'd:set', 'settings', 'Atajos y mando', 'Ajustes › Atajos y modos')}
    </div>
    <div class="dxsec"><div><h2>Tus modos<span class="n">${modes().length}</span></h2><p>Pulsa uno para activarlo. ${S.input === 'pad' ? 'Y: editar · X: más opciones' : 'Clic derecho o Mayús+F10 para más opciones'}</p></div>
      <button class="btn pri" data-f data-act="__mnew" data-key="d:new" data-ha="Crear">${ic('plus')}Nuevo modo</button></div>
    <div class="grid mgrid dxmodes">${modes().map(m => modeCard(m, 'd')).join('')}
      <button class="mcard addm" data-f data-act="__mnew" data-key="d:addcard" data-ha="Crear"><div>${ic('plus')}<span>Nuevo modo</span><small>Guarda cómo están ahora tus pantallas y el sonido</small></div></button></div>
    <div class="dxsec"><div><h2>Pantallas conectadas<span class="n">${mons.length}</span></h2><p>${mons.filter(m => m.active).length} encendidas · pulsa una para ver su número en la pantalla</p></div></div>
    <div class="dxmons">${mons.map((mon, i) => `<button class="dxmon ${mon.active ? '' : 'off'}" data-f data-act="__mident" data-key="d:mon:${esc(mon.id)}" data-ha="Identificar">
        <span class="dxmi"><span class="dxscreen">${i + 1}</span><span class="dxstand"></span></span>
        <span class="dxmt"><b>${esc(mon.name)}${mon.primary && mon.active ? '<span class="tag ok">Principal</span>' : ''}</b>
          <small>${esc(mon.connector || '')}${mon.active ? '' : ' · apagada'}</small>
          ${mon.active ? `<span class="dxspecs"><span>${mon.w}×${mon.h}</span><span>${mon.hz} Hz</span>${mon.scale ? `<span>${mon.scale} %</span>` : ''}${mon.hdrOn ? '<span class="hdr">HDR</span>' : ''}</span>` : ''}</span></button>`).join('') || '<div class="sub">No se detectan pantallas.</div>'}</div>
    ${S.ms.error ? `<p class="sub" style="color:var(--warn)">${esc(S.ms.error)}</p>` : ''}
  </div>`;
}
ACT.__mapply = (el, d) => { applyModeNow(modeById(d.mode)); };
ACT.__medit = (el, d) => openModeEditor(modeById(d.mode));
ACT.__mmenu = (el, d) => openModeMenu(d.mode);
ACT.__mnext = () => call('nextMode');
ACT.__mundo = () => call('undoMode');
ACT.__mident = () => call('identify');
ACT.__msel = () => call('openSelector');
ACT.__mset = () => { S.setCat = 'keys'; goPage('settings'); const el = document.querySelector('[data-key="s:showHotkey"]'); if (el) focusEl(el); };
ACT.__mcloseold = async () => { await call('closeOldConfigurador'); await loadModes(); softRender(); toast('Configurador de Pantallas cerrado'); };
ACT.__mmigok = () => { saveSettings({ modesMigratedSeen: true }); softRender(); };
ACT.__mnew = async () => {
  if (!S.ms) await loadModes();
  let m;
  try { m = await call('captureMode'); } catch (e) { toast(e.message, 'err'); return; }
  const used = new Set(modes().map(x => x.color));
  m.name = 'Nuevo modo'; m.color = (S.ms.modeColors || []).find(c => !used.has(c)) || '#4f8cff'; m.hotkey = '';
  m.launch = m.launch || [];
  openModeEditor(m, true);
};

function openModeMenu(id) {
  const m = modeById(id); if (!m) return;
  const c = S.ms.config;
  const idx = c.modes.indexOf(m);
  openMenu({
    head: `<div class="mhead"><span class="mdot big" style="background:${esc(m.color || '#4f8cff')}"></span><div><b>${esc(m.name)}</b><span class="sub">${m.hotkey ? esc(m.hotkey) : 'Sin atajo'}${c.lastMode === m.id ? ' · activo' : ''}</span></div></div>`,
    items: [
      { id: 'apply', icon: 'play', label: 'Activar', run: () => applyModeNow(m) },
      { id: 'edit', icon: 'edit', label: 'Editar', run: () => openModeEditor(m) },
      { id: 'dup', icon: 'copy', label: 'Duplicar', run: async () => { const d = JSON.parse(JSON.stringify(m)); d.id = ''; d.name = m.name + ' (copia)'; d.hotkey = ''; c.modes.splice(idx + 1, 0, d); await saveModes(); await loadModes(); softRender(); toast('Modo duplicado'); } },
      { id: 'lnk', icon: 'link', label: 'Crear acceso directo en el escritorio', run: async () => { try { const p = await call('modeShortcut', m); toast('Acceso directo creado: ' + p.split('\\').pop()); } catch (e) { toast(e.message, 'err'); } } },
      { id: 'left', icon: 'up', label: 'Mover antes', disabled: idx === 0, run: async () => { c.modes.splice(idx, 1); c.modes.splice(idx - 1, 0, m); await saveModes(true); softRender(); } },
      { id: 'right', icon: 'chev', label: 'Mover después', disabled: idx === c.modes.length - 1, run: async () => { c.modes.splice(idx, 1); c.modes.splice(idx + 1, 0, m); await saveModes(true); softRender(); } },
      '-',
      { id: 'del', icon: 'trash', label: 'Eliminar modo', danger: true, run: () => deleteMode(m) },
    ],
  });
}
async function deleteMode(m) {
  if (!(await confirmBox(`¿Eliminar «${m.name}»?`, 'Los accesos directos que activen este modo dejarán de funcionar.', 'Eliminar', true))) return false;
  S.ms.config.modes = S.ms.config.modes.filter(x => x.id !== m.id);
  S.items.filter(i => i.displayMode === m.id).forEach(i => { i.displayMode = ''; call('saveItem', i).catch(() => { }); });
  await saveModes(true); softRender(); toast('Modo eliminado');
  return true;
}

// ---------- Grabar atajos de teclado ---------------------------------------------------
const KEYCODES = { Space: 'Espacio', Enter: 'Enter', Tab: 'Tab', Insert: 'Insert', Delete: 'Supr', Home: 'Inicio', End: 'Fin', PageUp: 'RePág', PageDown: 'AvPág', ArrowLeft: 'Izquierda', ArrowRight: 'Derecha', ArrowUp: 'Arriba', ArrowDown: 'Abajo', Pause: 'Pausa', NumpadMultiply: 'Num*', NumpadAdd: 'Num+', NumpadSubtract: 'Num-', NumpadDecimal: 'Num.', NumpadDivide: 'Num/', Comma: ',', Period: '.', Minus: '-', Equal: '+', BracketRight: '+', Slash: '-' };
function keyName(e) {
  const c = e.code;
  if (/^Key[A-Z]$/.test(c)) return c.slice(3);
  if (/^Digit[0-9]$/.test(c)) return c.slice(5);
  if (/^Numpad[0-9]$/.test(c)) return 'Num' + c.slice(6);
  if (/^F([1-9]|1[0-9]|2[0-4])$/.test(c)) return c;
  return KEYCODES[c] || null;
}
function keycaps(v) { return v ? v.split(/\+(?=.)/).map(k => `<span class="kc">${esc(k)}</span>`).join('<span class="kplus">+</span>') : '<span class="sub">Sin atajo</span>'; }
function recordHotkey(title, current) {
  return new Promise(res => {
    let done = false;
    const m = openModal({
      style: 'width:min(34rem,92vw)',
      html: `<header><h2>${esc(title)}</h2></header><div class="body" style="text-align:center">
        <p class="sub" style="margin-top:0">Pulsa en el teclado la combinación que quieras (Ctrl, Alt, Shift o Win + una tecla). Funcionará desde cualquier programa o juego.</p>
        <div class="hkbox">${keycaps(current)}</div><div class="hkmsg sub">Esperando…</div></div>
        <footer><button class="btn left" data-f data-act="__hkclear" data-key="hk:clear">${ic('trash')}Quitar atajo</button><button class="btn" data-f data-act="__close" data-key="hk:cancel">Cancelar</button></footer>`,
      focus: 'hk:cancel',
      onButton: b => { if (b === 'x') { m.answer(''); return true; } return false; },
      onClose: () => { if (!done) res(null); },
    });
    m.answer = v => { done = true; m.close(); res(v); };
    m.keyHandler = e => {
      e.preventDefault(); e.stopPropagation();
      const mods = [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Win'].filter(Boolean);
      if (e.key === 'Escape' && !mods.length) { m.close(); return; }
      if ((e.key === 'Backspace' || e.key === 'Delete') && !mods.length) { m.answer(''); return; }
      const k = keyName(e);
      const box = m.el.querySelector('.hkbox'), msg = m.el.querySelector('.hkmsg');
      if (!k) { box.innerHTML = mods.length ? keycaps(mods.join('+') + '+…') : keycaps(current); return; }
      if (!mods.length && !/^F\d+$/.test(k) && k !== 'Pausa') { msg.textContent = 'Añade Ctrl, Alt, Shift o Win'; return; }
      const v = [...mods, k].join('+');
      box.innerHTML = keycaps(v);
      setTimeout(() => m.answer(v), 250);
    };
  });
}
ACT.__hkclear = () => { const m = topModal(); m && m.answer && m.answer(''); };

// ---------- Editor de modos ------------------------------------------------------
// Deja exactamente una pantalla principal entre las encendidas.
function fixPrimary(d) {
  const en = (d.displays || []).filter(x => x.enabled);
  (d.displays || []).forEach(x => { if (!x.enabled) x.primary = false; });
  if (!en.length) return;
  let p = en.find(x => x.primary && monById(x.monitorId)) || en.find(x => x.primary) || en.find(x => monById(x.monitorId)) || en[0];
  en.forEach(x => x.primary = x === p);
}
function isAutoPos(d) { const e = (d.displays || []).filter(x => x.enabled && monById(x.monitorId)); return !e.length || e.some(x => x.autoPosition); }
function sizeOf(x) {
  const mon = monById(x.monitorId) || {};
  let w = x.width || mon.w || 1920, h = x.height || mon.h || 1080;
  if ((x.orientation || 0) % 2 === 1) [w, h] = [h, w];
  return [w, h];
}
function layoutOf(d) {
  const act = (d.displays || []).filter(x => x.enabled && monById(x.monitorId));
  if (!isAutoPos(d)) return act.map(x => { const [w, h] = sizeOf(x); return { d: x, x: x.x || 0, y: x.y || 0, w, h }; });
  const pri = act.find(x => x.primary) || act[0];
  const order = [pri, ...act.filter(x => x !== pri).sort((a, b) => (monById(a.monitorId).x || 0) - (monById(b.monitorId).x || 0))].filter(Boolean);
  let x = 0;
  return order.map(o => { const [w, h] = sizeOf(o); const r = { d: o, x, y: 0, w, h }; x += w; return r; });
}
function snapRect(r, others) {
  if (!others.length) return;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const overlaps = (x, y) => others.some(o => x < o.x + o.w && x + r.w > o.x && y < o.y + o.h && y + r.h > o.y);
  const near = (v, t) => Math.abs(v - t) < Math.max(r.w, r.h) * 0.08 ? t : v;
  let best = null;
  const cand = (x, y) => { if (overlaps(x, y)) return; const dd = (x - r.x) ** 2 + (y - r.y) ** 2; if (!best || dd < best.dd) best = { x, y, dd }; };
  for (const o of others) {
    const y = near(clamp(r.y, o.y - r.h + 1, o.y + o.h - 1), o.y);
    const x = near(clamp(r.x, o.x - r.w + 1, o.x + o.w - 1), o.x);
    cand(o.x - r.w, y); cand(o.x + o.w, y); cand(x, o.y - r.h); cand(x, o.y + o.h);
  }
  if (!best) best = { x: Math.max(...others.map(q => q.x + q.w)), y: 0 };
  r.x = best.x; r.y = best.y;
}
function normalizePos(rects) {
  const p = rects.find(r => r.d.primary) || rects[0]; if (!p) return;
  const dx = p.d.x, dy = p.d.y;
  rects.forEach(r => { r.d.x -= dx; r.d.y -= dy; });
}
function relPos(d, x) {
  const L = layoutOf(d); const r = L.find(q => q.d === x); const p = L.find(q => q.d.primary);
  if (!r || !p || r === p) return '';
  if (r.x >= p.x + p.w) return 'right';
  if (r.x + r.w <= p.x) return 'left';
  if (r.y + r.h <= p.y) return 'above';
  if (r.y >= p.y + p.h) return 'below';
  return 'custom';
}
function setRelPos(d, x, where) {
  const L = layoutOf(d); const r = L.find(q => q.d === x); const p = L.find(q => q.d.primary);
  if (!r || !p) return;
  if (where === 'right') { r.x = p.x + p.w; r.y = p.y; }
  else if (where === 'left') { r.x = p.x - r.w; r.y = p.y; }
  else if (where === 'above') { r.x = p.x; r.y = p.y - r.h; }
  else if (where === 'below') { r.x = p.x; r.y = p.y + p.h; }
  snapRect(r, L.filter(o => o !== r));
  L.forEach(o => { o.d.x = Math.round(o.x); o.d.y = Math.round(o.y); });
  normalizePos(L);
}

function openModeEditor(mode, isNew) {
  if (!mode) return;
  if (!S.ms) { loadModes().then(() => openModeEditor(mode, isNew)); return; }
  const d = JSON.parse(JSON.stringify(mode));
  d.displays = d.displays || []; d.launch = d.launch || [];
  fixPrimary(d);
  let m, procList = null;
  const sec = (title, body, extra = '') => `<section class="esec"><h3>${title}${extra}</h3>${body}</section>`;
  function monitorBlock(mon) {
    const x = d.displays.find(y => y.monitorId === mon.id);
    const state = !x ? '' : (x.enabled ? 'on' : 'off');
    const isPri = x && x.enabled && x.primary;
    let h = `<div class="monblock ${state === 'on' ? '' : 'dim'} ${isPri ? 'pri' : ''}"><div class="mbhead"><span class="badge2">${monNumber(mon.id)}</span><span class="lbl"><b>${esc(mon.name)}</b><small>${esc(mon.connector)} · ahora ${mon.active ? 'encendida' : 'apagada'}${mon.primary ? ' y principal' : ''}</small></span>${isPri ? '<span class="pritag">★ Principal en este modo</span>' : ''}</div><div class="mbgrid">`;
    h += selCtl([['', 'No tocar'], ['on', 'Encendida'], ['off', 'Apagada']], state, v => {
      if (!v) { d.displays = d.displays.filter(y => y.monitorId !== mon.id); fixPrimary(d); }
      else {
        let y = d.displays.find(z => z.monitorId === mon.id);
        if (!y) { y = { monitorId: mon.id, name: mon.name, enabled: true, primary: false, width: mon.w, height: mon.h, refresh: mon.hz, orientation: mon.orientation, x: mon.x, y: mon.y, autoPosition: isAutoPos(d), scale: 0, hdr: 0 }; d.displays.push(y); }
        y.enabled = v === 'on';
        fixPrimary(d);
        if (y.enabled && !isAutoPos(d) && !y.primary) setRelPos(d, y, 'right');
      }
      render();
    }, { label: 'En este modo', key: 'me:st:' + mon.id });
    if (x && x.enabled) {
      const modesV = mon.modes || [];
      const seen = new Set(); const res = [];
      for (const v of modesV) { const k = v.w + 'x' + v.h; if (!seen.has(k)) { seen.add(k); res.push(v); } }
      const resOpts = [['', 'No cambiar'], ...res.map((r, i) => [r.w + 'x' + r.h, `${r.w} × ${r.h}${i === 0 ? ' ★' : ''}`])];
      const curRes = x.width ? x.width + 'x' + x.height : '';
      if (curRes && !resOpts.some(o => o[0] === curRes)) resOpts.push([curRes, `${x.width} × ${x.height}`]);
      h += selCtl(resOpts, curRes, v => { if (!v) { x.width = x.height = x.refresh = 0; } else { [x.width, x.height] = v.split('x').map(Number); x.refresh = 0; } render(); }, { label: 'Resolución', key: 'me:res:' + mon.id, sub: modesV.length ? '' : 'Enciende la pantalla una vez para ver sus resoluciones' });
      const hzs = [...new Set(modesV.filter(v => v.w === x.width && v.h === x.height).map(v => v.hz))].sort((a, b) => b - a);
      const hzOpts = [[0, 'Máxima'], ...hzs.map(z => [z, z + ' Hz'])];
      if (x.refresh && !hzs.includes(x.refresh)) hzOpts.push([x.refresh, x.refresh + ' Hz']);
      h += selCtl(hzOpts, x.refresh || 0, v => { x.refresh = v; }, { label: 'Frecuencia', key: 'me:hz:' + mon.id, disabled: !x.width });
      h += selCtl(ORIENT.map((o, i) => [i, o]), x.orientation || 0, v => { x.orientation = v; render(); }, { label: 'Orientación', key: 'me:or:' + mon.id });
      const scales = (mon.scales && mon.scales.length) ? mon.scales : [100, 125, 150, 175, 200, 225, 250, 300];
      const scOpts = [[0, 'No cambiar'], ...scales.map(v => [v, v + ' %' + (v === mon.scale ? ' (actual)' : '')])];
      if (x.scale && !scales.includes(x.scale)) scOpts.push([x.scale, x.scale + ' %']);
      h += selCtl(scOpts, x.scale || 0, v => { x.scale = v; }, { label: 'Escala', key: 'me:sc:' + mon.id });
      if (mon.hdrSupport || x.hdr) h += selCtl([[0, 'No cambiar'], [1, 'Activado'], [2, 'Desactivado']], x.hdr || 0, v => { x.hdr = v; }, { label: 'HDR', key: 'me:hdr:' + mon.id });
      if (!isAutoPos(d) && !x.primary) {
        h += selCtl([['right', 'A la derecha de la principal'], ['left', 'A la izquierda'], ['above', 'Encima'], ['below', 'Debajo'], ['custom', 'Personalizada (arrastrada)']], relPos(d, x) || 'custom', v => { if (v !== 'custom') setRelPos(d, x, v); render(); }, { label: 'Posición', key: 'me:pos:' + mon.id });
      }
    }
    return h + '</div></div>';
  }
  function primarySel() {
    const en = d.displays.filter(x => x.enabled);
    if (!en.length) return selCtl([['', 'Ninguna pantalla encendida']], '', () => { }, { label: 'Pantalla principal', key: 'me:prim', disabled: true });
    const opts = en.map(x => { const mon = monById(x.monitorId); return [x.monitorId, mon ? `${monNumber(mon.id)} · ${mon.name}` : `${x.name || 'Pantalla'} (desconectada ahora)`]; });
    const cur = (en.find(x => x.primary) || {}).monitorId || '';
    return selCtl(opts, cur, v => {
      d.displays.forEach(x => x.primary = x.monitorId === v);
      if (!isAutoPos(d)) normalizePos(layoutOf(d));
      render();
    }, { label: 'Pantalla principal', key: 'me:prim', sub: 'Donde aparecen la barra de tareas, los juegos y las ventanas nuevas' });
  }
  function body() {
    const ms = S.ms;
    let h = '';
    // General
    h += sec('General', `<div class="frow2">
        <div class="field" style="flex:1"><label>Nombre</label><div class="inp"><input data-f data-key="me:name" data-fld="name" value="${esc(d.name)}" spellcheck="false" maxlength="60"></div></div>
        <button class="srow hkrow" data-f data-act="__mehk" data-key="me:hk" data-ha="Grabar atajo" data-hx="${d.hotkey ? 'Quitar' : ''}" data-actx="${d.hotkey ? '__mehkclear' : ''}"><span class="lbl"><b>Atajo de teclado</b><small>${(ms.hotkeyErrors || {})[d.id] ? esc(ms.hotkeyErrors[d.id]) : 'Funciona desde cualquier programa'}</small></span><span class="kcs">${keycaps(d.hotkey)}</span></button></div>
      <div><span class="flabel">Color</span><div class="colors">${(ms.modeColors || []).map(c => `<button class="swatch ${d.color === c ? 'on' : ''}" style="background:${c}" data-f data-act="__mecol" data-v="${c}" data-key="me:col:${c}"></button>`).join('')}</div></div>`);
    // Lanzadera
    h += sec('Lanzadera', selCtl([['', 'No'], ['window', 'Sí, en una ventana'], ['fullscreen', 'Sí, a pantalla completa (modo TV)']], d.openLauncher || '', v => { d.openLauncher = v; }, { label: 'Abrir Lanzadera al activar este modo', key: 'me:ol', sub: 'Perfecto para un «Modo TV»: enciende la tele y abre tus juegos y series' }) +
      selCtl([['', 'No cambiar'], ['window', 'En una ventana'], ['fullscreen', 'A pantalla completa']], d.launcherView || '', v => { d.launcherView = v; }, { label: 'Cómo se queda Lanzadera en este modo', key: 'me:lv', sub: 'Si Lanzadera está abierta (o la abres después), se pone así al activar el modo. Por ejemplo, «En una ventana» para el modo Ordenador' }) +
      tglCtl('Minimizar Lanzadera al salir de este modo', d.hideLauncherOnExit, on => { d.hideLauncherOnExit = on; }, { key: 'me:hl' }));
    // Pantallas
    const mons = ms.monitors || [];
    const offline = d.displays.filter(x => !monById(x.monitorId));
    h += sec('Pantallas', `<div class="ebtns"><button class="btn sm" data-f data-act="__mecap" data-key="me:cap">${ic('copy')}Copiar cómo está ahora</button><button class="btn sm" data-f data-act="__mident" data-key="me:ident">${ic('monitor')}Identificar</button></div>
      ${selCtl([['auto', 'Automática (en fila desde la principal)'], ['manual', 'Manual']], isAutoPos(d) ? 'auto' : 'manual', v => {
        if (v === 'auto') d.displays.forEach(x => x.autoPosition = true);
        else { const L = layoutOf(d); d.displays.forEach(x => { x.autoPosition = false; const r = L.find(q => q.d === x); if (r) { x.x = r.x; x.y = r.y; } }); }
        render();
      }, { label: 'Colocación de las pantallas', key: 'me:pos', sub: 'En manual puedes arrastrarlas con el ratón o elegir su posición' })}
      ${primarySel()}
      <div class="canvas" id="mecanvas"></div>
      ${mons.map(monitorBlock).join('')}
      ${offline.map(x => `<div class="monblock dim"><div class="mbhead"><span class="badge2">–</span><span class="lbl"><b>${esc(x.name || 'Pantalla')}</b><small>Desconectada ahora · ${x.enabled ? 'encendida' : 'apagada'} en este modo</small></span><button class="btn sm" data-f data-act="__merm" data-id="${esc(x.monitorId)}" data-key="me:rm:${esc(x.monitorId)}">Quitar</button></div></div>`).join('')}`);
    // Sonido
    const aopts = (list, val) => { const o = [['', 'No cambiar'], ...(list || []).map(x => [x.id, x.name + (x.default ? ' (actual)' : '')])]; if (val && !o.some(q => q[0] === val)) o.push([val, 'Dispositivo no conectado ahora']); return o; };
    const vols = [[null, 'No cambiar'], ...Array.from({ length: 21 }, (_, i) => [i * 5, i * 5 + ' %'])];
    if (d.volume != null && d.volume % 5) vols.push([d.volume, d.volume + ' %']);
    h += sec('Sonido', selCtl(aopts(ms.audioOut, d.audioOut), d.audioOut || '', v => { d.audioOut = v; }, { label: 'Salida (altavoces, auriculares, TV…)', key: 'me:ao' }) +
      selCtl(aopts(ms.audioIn, d.audioIn), d.audioIn || '', v => { d.audioIn = v; }, { label: 'Entrada (micrófono)', key: 'me:ai' }) +
      selCtl(vols, d.volume == null ? null : d.volume, v => { d.volume = v; }, { label: 'Volumen de la salida', key: 'me:vol' }) +
      selCtl([[null, 'No cambiar'], [true, 'Silenciado'], [false, 'Activado']], d.micMute == null ? null : d.micMute, v => { d.micMute = v; }, { label: 'Micrófono', key: 'me:mic' }));
    // Programas
    const li = d.launch.map((it, i) => {
      const close = it.action === 'close';
      return `<div class="litem"><div class="lhead">${selCtl([['open', '▶ Abrir'], ['close', '■ Cerrar']], close ? 'close' : 'open', v => { it.action = v; if (v === 'close') it.closeOnExit = false; render(); }, { label: launchLabel(it.path) || (close ? 'Cerrar un programa' : 'Abrir algo'), key: 'me:la:' + i })}
        <button class="btn sm danger" data-f data-act="__melrm" data-i="${i}" data-key="me:lrm:${i}">${ic('x')}</button></div>
        <div class="frow"><div class="field"><div class="inp"><input data-f data-key="me:lp:${i}" data-lfld="path" data-i="${i}" value="${esc(it.path)}" placeholder="${close ? 'Programa a cerrar (p. ej. kodi.exe) o steam://open/bigpicture' : 'Programa, archivo o enlace (steam://, https://…)'}" spellcheck="false" data-osk="path"></div></div>
        <button class="btn sm" data-f data-act="__melpick" data-i="${i}" data-key="me:lpick:${i}">${ic('folder')}Examinar</button>
        ${close ? '' : `<button class="btn sm" data-f data-act="__mellib" data-i="${i}" data-key="me:llib:${i}">${ic('library')}De Lanzadera</button>`}</div>
        ${close ? '' : `<div class="frow"><div class="field"><div class="inp"><input data-f data-key="me:la2:${i}" data-lfld="args" data-i="${i}" value="${esc(it.args || '')}" placeholder="Argumentos (opcional)" spellcheck="false"></div></div></div>` + tglCtl('Cerrarlo al salir de este modo', it.closeOnExit, on => { it.closeOnExit = on; render(); }, { key: 'me:lce:' + i, sub: /bigpicture/i.test(it.path) ? 'Saldrá de Big Picture sin cerrar Steam' : (/^https?:/i.test(it.path) ? 'Las webs no se pueden cerrar automáticamente' : '') }) +
          (it.closeOnExit && !/^[a-z]+:\/\//i.test(it.path || '') ? `<div class="frow"><div class="field"><div class="inp"><input data-f data-key="me:lpn:${i}" data-lfld="processName" data-i="${i}" value="${esc(it.processName || '')}" placeholder="Proceso a cerrar (automático si es un .exe)" spellcheck="false"></div></div></div>` : '')}
      </div>`;
    }).join('');
    h += sec('Programas al activar este modo', (li || '<p class="sub" style="margin:0 0 .6rem">Nada. Puedes abrir o cerrar programas, juegos o webs al activar el modo.</p>') +
      `<div class="ebtns"><button class="btn sm" data-f data-act="__meladd" data-v="open" data-key="me:ladd">${ic('plus')}Abrir algo</button><button class="btn sm" data-f data-act="__meladd" data-v="close" data-key="me:lclose">${ic('x')}Cerrar algo</button>
      <button class="btn sm" data-f data-act="__melbp" data-key="me:lbp">${ic('rocket')}Steam Big Picture</button><button class="btn sm" data-f data-act="__mellibnew" data-key="me:llibnew">${ic('library')}Algo de mi biblioteca</button></div>`);
    // Automático
    const dispOpts = [['', 'Nunca'], ...mons.map(mon => [mon.id, `${monNumber(mon.id)} · ${mon.name} (${mon.connector})`])];
    if (d.autoDisplay && !dispOpts.some(o => o[0] === d.autoDisplay)) dispOpts.push([d.autoDisplay, 'Pantalla desconectada ahora']);
    h += sec('Activación automática', `<div class="frow"><div class="field"><label>Al abrir estos programas (nombre del .exe, separados por comas)</label><div class="inp"><input data-f data-key="me:ap" data-fld="autoProcess" value="${esc(d.autoProcess || '')}" placeholder="p. ej. kodi.exe, steam.exe" spellcheck="false"></div></div>
        <button class="btn sm" data-f data-act="__meappick" data-key="me:appick">${ic('folder')}Elegir</button><button class="btn sm" data-f data-act="__meaprun" data-key="me:aprun">${ic('app')}Abiertos ahora</button></div>
      ${procList ? `<div class="chips" style="margin:.2rem 0 .6rem">${procList.slice(0, 40).map(a => `<button class="chip" data-f data-act="__meapadd" data-v="${esc(a)}" data-key="me:pa:${esc(a)}">${esc(a)}</button>`).join('') || '<span class="sub">No se encontraron programas.</span>'}</div>` : ''}
      ${selCtl(dispOpts, d.autoDisplay || '', v => { d.autoDisplay = v; }, { label: 'Al conectar o encender la pantalla', key: 'me:ad' })}
      ${tglCtl('Volver al modo anterior al cerrar el programa o desconectar la pantalla', d.autoRevert, on => { d.autoRevert = on; }, { key: 'me:ar' })}
      ${ms.config.autoSwitch ? '' : '<p class="sub" style="color:var(--warn)">La activación automática está desactivada en Ajustes › Modos de pantalla.</p>'}`);
    return h;
  }
  function readFields() {
    if (!m) return;
    m.el.querySelectorAll('[data-fld]').forEach(inp => { d[inp.dataset.fld] = inp.value; });
    m.el.querySelectorAll('[data-lfld]').forEach(inp => { const it = d.launch[+inp.dataset.i]; if (it) it[inp.dataset.lfld] = inp.value; });
  }
  function render(focusKey) {
    readFields();
    const f = focused(); const fk = focusKey || (f && f.dataset.key);
    const b = m.el.querySelector('.body'); const st = b.scrollTop;
    b.innerHTML = body();
    b.scrollTop = st;
    drawCanvas();
    const el = fk && m.el.querySelector(`[data-key="${CSS.escape(fk)}"]`);
    if (el) focusEl(el, { silent: true, scroll: !!focusKey }); else if (!m.el.querySelector('.focus')) focusFirst(m.el);
  }
  function drawCanvas() {
    const cv = m.el.querySelector('#mecanvas'); if (!cv) return;
    const rects = layoutOf(d);
    if (!rects.length) { cv.innerHTML = '<div class="empty-canvas">Este modo no enciende ninguna pantalla conectada</div>'; return; }
    const pad = 22, W = cv.clientWidth - pad * 2, H = cv.clientHeight - pad * 2;
    const minX = Math.min(...rects.map(r => r.x)), minY = Math.min(...rects.map(r => r.y));
    const maxX = Math.max(...rects.map(r => r.x + r.w)), maxY = Math.max(...rects.map(r => r.y + r.h));
    const sc = Math.min(W / (maxX - minX), H / (maxY - minY), 0.12);
    const offX = pad + (W - (maxX - minX) * sc) / 2 - minX * sc, offY = pad + (H - (maxY - minY) * sc) / 2 - minY * sc;
    const manual = !isAutoPos(d);
    cv.innerHTML = rects.map((r, i) => {
      const mon = monById(r.d.monitorId);
      return `<div class="mon ${r.d.primary ? 'pri' : ''} ${manual ? 'drag' : ''}" data-i="${i}" style="left:${offX + r.x * sc}px;top:${offY + r.y * sc}px;width:${r.w * sc - 4}px;height:${r.h * sc - 4}px">
        ${r.d.primary ? '<span class="star">★ Principal</span>' : ''}<span class="n">${monNumber(mon.id)}</span><span class="l">${esc(mon.name)}</span><span class="l">${r.w}×${r.h}</span></div>`;
    }).join('');
    cv.title = 'Haz clic en una pantalla para hacerla principal' + (manual ? '; arrástrala para moverla' : '');
    if (!manual) {
      cv.querySelectorAll('.mon').forEach(el => el.onclick = () => { const r = rects[+el.dataset.i]; d.displays.forEach(q => q.primary = q === r.d); render(); });
      return;
    }
    cv.querySelectorAll('.mon').forEach(el => {
      el.onpointerdown = ev => {
        const r = rects[+el.dataset.i];
        el.setPointerCapture(ev.pointerId); el.classList.add('dragging');
        const sx = ev.clientX, sy = ev.clientY, ox = r.x, oy = r.y;
        el.onpointermove = e => { r.x = ox + (e.clientX - sx) / sc; r.y = oy + (e.clientY - sy) / sc; el.style.left = (offX + r.x * sc) + 'px'; el.style.top = (offY + r.y * sc) + 'px'; };
        el.onpointerup = e => {
          el.onpointermove = el.onpointerup = null;
          if (Math.abs(e.clientX - sx) + Math.abs(e.clientY - sy) < 5) {
            d.displays.forEach(q => q.primary = q === r.d);
            normalizePos(rects); render(); return;
          }
          snapRect(r, rects.filter(o => o !== r));
          rects.forEach(o => { o.d.x = Math.round(o.x); o.d.y = Math.round(o.y); });
          normalizePos(rects);
          render();
        };
      };
    });
  }
  async function save(andApply) {
    readFields();
    d.name = (d.name || '').trim() || 'Modo sin nombre';
    const c = S.ms.config;
    const i = c.modes.findIndex(x => x.id && x.id === d.id);
    if (i >= 0) c.modes[i] = d; else c.modes.push(d);
    await saveModes();
    await loadModes();
    const saved = modes().find(x => x.name === d.name && (x.id === d.id || !d.id || isNew)) || modes()[modes().length - 1];
    m.close();
    toast(isNew ? 'Modo creado' : 'Modo guardado');
    softRender();
    if (andApply) applyModeNow(saved);
  }
  m = openModal({
    style: 'width:min(64rem,96vw);height:min(56rem,95vh)',
    html: `<header><span class="mdot big" style="background:${esc(d.color || '#4f8cff')}"></span><h2>${isNew ? 'Nuevo modo' : 'Editar modo'}</h2></header><div class="body" style="flex:1"></div>
      <footer>${isNew ? '' : `<button class="btn danger left" data-f data-act="__medel" data-key="me:del">${ic('trash')}Eliminar</button>`}
      ${isNew ? '' : `<button class="btn" data-f data-act="__melnk" data-key="me:lnk">${ic('link')}Acceso directo</button>`}
      <button class="btn" data-f data-act="__close" data-key="me:cancel">Cancelar</button>
      <button class="btn" data-f data-act="__mesave" data-v="apply" data-key="me:apply">${ic('play')}Guardar y aplicar</button>
      <button class="btn pri" data-f data-act="__mesave" data-key="me:save">${ic('check')}Guardar</button></footer>`,
    backLabel: 'Cancelar', noFocus: true, onStart: () => save(false),
  });
  m.me = { d, render, readFields, save, isNew, setProcs(l) { procList = l; }, mode };
  render();
  focusFirst(m.el, 'me:name');
}
const me = () => topModal().me;
ACT.__mesave = (el, dd) => me().save(dd.v === 'apply');
ACT.__medel = async () => { const m = topModal(); if (await deleteMode(m.me.mode)) m.close(); };
ACT.__melnk = async () => { const e = me(); e.readFields(); try { const p = await call('modeShortcut', e.d); toast('Acceso directo creado: ' + p.split('\\').pop()); } catch (er) { toast(er.message, 'err'); } };
ACT.__mecol = (el, dd) => { const e = me(); e.readFields(); e.d.color = dd.v; topModal().el.querySelector('header .mdot').style.background = dd.v; e.render(el.dataset.key); };
ACT.__mehk = async el => { const e = me(); e.readFields(); const v = await recordHotkey('Atajo para «' + (e.d.name || 'modo') + '»', e.d.hotkey); if (v !== null) { e.d.hotkey = v; e.render('me:hk'); } };
ACT.__mehkclear = () => { const e = me(); e.readFields(); e.d.hotkey = ''; e.render('me:hk'); };
ACT.__mecap = async () => {
  const e = me();
  if (!(await confirmBox('¿Copiar cómo está tu PC ahora?', 'Las pantallas y la salida de sonido de este modo se sustituirán por la configuración actual.', 'Copiar'))) return;
  try { const c = await call('captureMode'); e.readFields(); e.d.displays = c.displays || []; e.d.audioOut = c.audioOut; e.render(); toast('Configuración actual copiada'); } catch (er) { toast(er.message, 'err'); }
};
ACT.__merm = (el, dd) => { const e = me(); e.readFields(); e.d.displays = e.d.displays.filter(x => x.monitorId !== dd.id); e.render(); };
ACT.__meladd = (el, dd) => { const e = me(); e.readFields(); e.d.launch.push({ action: dd.v, path: '', args: '', closeOnExit: false, processName: '' }); e.render('me:lp:' + (e.d.launch.length - 1)); };
ACT.__melbp = () => { const e = me(); e.readFields(); e.d.launch.push({ action: 'open', path: 'steam://open/bigpicture', args: '', closeOnExit: true, processName: '' }); e.render('me:la:' + (e.d.launch.length - 1)); };
ACT.__melrm = (el, dd) => { const e = me(); e.readFields(); e.d.launch.splice(+dd.i, 1); e.render('me:ladd'); };
ACT.__melpick = async (el, dd) => {
  const e = me(); const it = e.d.launch[+dd.i];
  const p = await pickFile(it.action === 'close' ? 'Elige el programa a cerrar' : 'Elige qué abrir', 'exe');
  if (!p) return;
  e.readFields();
  it.path = it.action === 'close' ? p.split('\\').pop() : p;
  e.render(el.dataset.key);
};
function itemTarget(it) {
  if (it.kind === 'steam') return 'steam://rungameid/' + it.steamAppId;
  return it.target;
}
function pickFromLibrary(title) {
  return new Promise(res => {
    let done = false;
    const list = sortItems(S.items.filter(i => !i.hidden), 'az');
    const m = openMenu({
      title, width: '34rem', items: list.map(i => ({ id: i.id, icon: i.section === 'media' ? 'media' : 'games', label: i.name, right: i.platform || (i.section === 'media' ? 'Multimedia' : ''), run: () => { done = true; res(i); } })),
    });
    const oc = m.close;
    m.close = s => { oc(s); if (!done) setTimeout(() => { if (!done) res(null); }, 0); };
  });
}
ACT.__mellib = async (el, dd) => {
  const e = me(); const it = e.d.launch[+dd.i];
  const g = await pickFromLibrary('Abrir algo de Lanzadera'); if (!g) return;
  e.readFields(); it.path = itemTarget(g); it.args = g.args || '';
  e.render(el.dataset.key);
};
ACT.__mellibnew = async () => {
  const e = me();
  const g = await pickFromLibrary('Abrir algo de Lanzadera'); if (!g) return;
  e.readFields(); e.d.launch.push({ action: 'open', path: itemTarget(g), args: g.args || '', closeOnExit: false, processName: '' });
  e.render('me:la:' + (e.d.launch.length - 1));
};
function addProc(e, name) {
  e.readFields();
  const list = (e.d.autoProcess || '').split(',').map(x => x.trim()).filter(Boolean);
  if (!list.some(x => x.toLowerCase() === name.toLowerCase())) list.push(name);
  e.d.autoProcess = list.join(', ');
  e.render();
}
ACT.__meappick = async () => { const e = me(); const p = await pickFile('Elige el programa', 'exe'); if (p) addProc(e, p.split('\\').pop()); };
ACT.__meaprun = async () => { const e = me(); try { e.setProcs(await call('runningApps')); e.render(); } catch (er) { toast(er.message, 'err'); } };
ACT.__meapadd = (el, dd) => addProc(me(), dd.v);

// ---------- Ajustes de modos (en la página Ajustes) ------------------------------------
function modesSettingsHTML() {
  if (!S.ms) return `<div class="sgroup"><h3>Modos de pantalla</h3><div class="spin"></div></div>`;
  const c = S.ms.config; const errs = S.ms.hotkeyErrors || {};
  const hk = (k, owner, title, sub) => `<button class="srow" data-f data-act="__shk" data-k="${k}" data-key="s:${k}" data-ha="Grabar atajo" data-hx="${c[k] ? 'Quitar' : ''}" data-actx="${c[k] ? '__shkclear' : ''}"><span class="lbl"><b>${esc(title)}</b><small${errs[owner] ? ' style="color:var(--bad)"' : ''}>${esc(errs[owner] || sub)}</small></span><span class="kcs">${keycaps(c[k])}</span></button>`;
  let combos = MODE_COMBOS.filter(o => o[0] === '' || o[0] !== (S.set.summonCombo || ''));
  if ((c.gamepadCombo || '').startsWith('custom:')) combos = [[c.gamepadCombo, 'Personalizada' + (S.comboLabel ? ': ' + S.comboLabel : '')], ...combos];
  return `<div class="sgroup"><h3>Modos de pantalla y atajos</h3>
    ${hk('showHotkey', 'show', 'Abrir u ocultar Lanzadera', 'Desde cualquier programa')}
    ${hk('cycleHotkey', 'cycle', 'Siguiente modo de pantalla', 'Recorre los modos en orden')}
    ${hk('undoHotkey', 'undo', 'Deshacer el último cambio de modo', 'Pulsa otra vez para rehacer')}
    ${hk('selectorHotkey', 'selector', 'Menú rápido (modos de pantalla y acciones)', 'Flechas, Intro y Esc')}
    ${selCtl(combos, c.gamepadCombo || '', v => { c.gamepadCombo = v; saveModes(); }, { label: 'Botón del mando para el menú rápido', key: 's:gamepadCombo', sub: 'Funciona aunque estés en un juego. En él: A elige, B cierra, X activa o desactiva el ratón con el mando, Y abre Lanzadera.' })}
    <button class="srow" data-f data-act="__spadrec" data-key="s:padrec" data-ha="Grabar"><span class="lbl"><b>Grabar combinación personalizada con el mando</b><small>Mantén los botones que quieras a la vez y suéltalos</small></span>${ic('pad')}</button>
    ${tglCtl('Vibrar al cambiar de modo', c.gamepadVibrate, on => { c.gamepadVibrate = on; saveModes(true); }, { key: 's:gamepadVibrate' })}
    ${selCtl([['osd', 'Aviso en pantalla'], ['notif', 'Notificación de Windows'], ['none', 'Ninguno']], c.feedback || 'osd', v => { c.feedback = v; saveModes(true); }, { label: 'Aviso al cambiar de modo', key: 's:feedback' })}
    ${tglCtl('Activación automática de modos', c.autoSwitch, on => { c.autoSwitch = on; saveModes(true); }, { key: 's:autoSwitch', sub: 'Al abrir un programa o conectar una pantalla' })}
    <button class="srow" data-f data-act="__swindisp" data-key="s:windisp" data-ha="Abrir"><span class="lbl"><b>Más opciones de pantalla de Windows</b><small>Brillo, luz nocturna, calibración HDR…</small></span>${ic('ext')}</button>
  </div>`;
}
ACT.__shk = async (el, d) => {
  const c = S.ms.config;
  const v = await recordHotkey(el.querySelector('b').textContent, c[d.k]);
  if (v === null) return;
  c[d.k] = v; await saveModes(); softRender();
};
ACT.__shkclear = async (el, d) => { S.ms.config[d.k] = ''; await saveModes(true); softRender(); };
ACT.__swindisp = () => call('openDisplaySettings');
ACT.__spadrec = el => {
  el.querySelector('small').textContent = 'Pulsa los botones en el mando y suéltalos…';
  call('padRecord');
};
window.__onPadRecorded = async (value, label, err) => {
  if (err) { toast('No se grabó la combinación: ' + err, 'err'); softRender(); return; }
  const mask = value;
  if (S.set.summonCombo === mask) { toast('Esa combinación ya trae Lanzadera al frente', 'err'); return; }
  S.ms.config.gamepadCombo = mask; S.comboLabel = label;
  await saveModes(true);
  toast('Combinación guardada: ' + label + (label.includes('+') ? '' : '. Ojo: es un solo botón, también se activará al jugar.'));
  softRender();
};
