/* =========================================================================
   Domótica — los dispositivos de Alexa (luces, enchufes, persianas, tele…),
   las rutinas y «Decir a Alexa». Todo con mando, teclado o ratón:
     A  encender / apagar (o abrir opciones)
     Y  ajustar brillo o posición (← → cambian, A termina)
     X  más opciones (color, subir/bajar, decirle algo a Alexa…)
   ========================================================================= */
Object.assign(P, {
  house: '<path d="M3 10.5 12 3l9 7.5"/><path d="M5 9v11h14V9"/><path d="M9.5 20v-4.5a2.5 2.5 0 0 1 5 0V20"/>',
  bulb: '<path d="M9 18h6M10 21h4"/><path d="M12 3a6 6 0 0 0-3.6 10.8c.7.6 1.1 1.3 1.1 2.2h5c0-.9.4-1.6 1.1-2.2A6 6 0 0 0 12 3z"/>',
  plug: '<path d="M9 2v5M15 2v5"/><path d="M6 7h12v4a6 6 0 0 1-12 0z"/><path d="M12 17v5"/>',
  blind: '<path d="M3 4h18"/><path d="M5 4v9h14V4"/><path d="M5 7.5h14M5 10.5h14"/><path d="M12 13v4"/><circle cx="12" cy="18.5" r="1.5"/>',
  alexa: '<circle cx="12" cy="12" r="9"/><path d="M8.5 15.5c1-2.6 2.2-4.6 3.5-6.5 1.2 2.1 2.2 4 3 6.5"/><path d="M7 17.5c2.8 1.4 7.2 1.4 10 0"/>',
  echo: '<rect x="6" y="3" width="12" height="18" rx="6"/><path d="M9 7h6"/><circle cx="12" cy="14" r="2.5"/>',
  refresh: '<path d="M20 11a8 8 0 0 0-14.3-4.9L3 9"/><path d="M3 4v5h5"/><path d="M4 13a8 8 0 0 0 14.3 4.9L21 15"/><path d="M21 20v-5h-5"/>',
  say: '<path d="M4 5h16v11H9l-5 4z"/><path d="M8 9.5h8M8 12.5h5"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  palette: '<path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.6-.8 1.6-1.6 0-.5-.2-.8-.4-1.1-.3-.3-.4-.6-.4-1.1 0-.9.7-1.6 1.6-1.6H16a5 5 0 0 0 5-5c0-4.2-4-7.6-9-7.6z"/><circle cx="7.5" cy="11" r="1.2" fill="currentColor"/><circle cx="10.5" cy="7" r="1.2" fill="currentColor"/><circle cx="15" cy="7.5" r="1.2" fill="currentColor"/>',
  arrowup: '<path d="M12 19V5M6 11l6-6 6 6"/>',
  arrowdown: '<path d="M12 5v14M6 13l6 6 6-6"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
});

const DZ_KIND = {
  light: { icon: 'bulb', one: 'luz', many: 'Luces', on: 'Encendida', off: 'Apagada', col: '#ffcf70' },
  plug: { icon: 'plug', one: 'enchufe', many: 'Enchufes', on: 'Encendido', off: 'Apagado', col: '#3ddc84' },
  blind: { icon: 'blind', one: 'persiana', many: 'Persianas', on: 'Abierta', off: 'Cerrada', col: '#7cc4ff' },
  tv: { icon: 'tv', one: 'tele', many: 'Tele y multimedia', on: 'Encendida', off: 'Apagada', col: '#a48bff' },
  other: { icon: 'house', one: 'dispositivo', many: 'Otros dispositivos', on: 'Encendido', off: 'Apagado', col: '#f472b6' },
};
const DZ_COLORS = [
  ['temp', 'warm_white', 'Blanco cálido', '#ffd8a0'], ['temp', 'white', 'Blanco', '#fff4e5'], ['temp', 'cool_white', 'Blanco frío', '#dfeeff'],
  ['col', 'red', 'Rojo', '#ff4d4d'], ['col', 'orange', 'Naranja', '#ff9b3d'], ['col', 'yellow', 'Amarillo', '#ffe14d'], ['col', 'green', 'Verde', '#4ddb7a'],
  ['col', 'cyan', 'Cian', '#4de3e8'], ['col', 'blue', 'Azul', '#4d7cff'], ['col', 'purple', 'Morado', '#a35cff'], ['col', 'pink', 'Rosa', '#ff6fb5'],
];

const DZ = { status: null, home: null, states: {}, loading: false, err: '', statesAt: 0, pend: {} };

const dzHas = (d, a) => (d.actions || []).includes(a);
const dzPower = d => dzHas(d, 'turnOn') || dzHas(d, 'turnOff');
const dzDev = id => DZ.home && DZ.home.devices.find(d => d.id === id);
const dzLevelKind = d => dzHas(d, 'setBrightness') ? 'bri' : dzHas(d, 'setPercentage') ? 'pct' : '';

async function dzLoad(refresh) {
  if (DZ.loading) return;
  DZ.loading = true;
  try {
    DZ.status = await call('alexaStatus');
    if (DZ.status.connected && !DZ.status.busy && (refresh || !DZ.home)) {
      DZ.err = '';
      DZ.home = await call('alexaHome', !!refresh);
      DZ.states = {};
      await dzLoadStates();
    }
  } catch (e) {
    DZ.err = e.message;
    if (/caducado|Conecta primero/.test(e.message)) DZ.home = null;
  }
  DZ.loading = false;
  if (S.page === 'domotica') softRender();
}

async function dzLoadStates() {
  if (!DZ.home || !DZ.home.devices.length) return;
  try {
    const st = await call('alexaStates', DZ.home.devices.map(d => d.id));
    // Lo que se acaba de pulsar manda unos segundos (Alexa tarda en enterarse).
    for (const id in st) if (DZ.pend[id] && Date.now() - DZ.pend[id] < 5000) delete st[id];
    Object.assign(DZ.states, st);
    DZ.statesAt = Date.now();
  } catch (e) { if (/caducado/.test(e.message)) { DZ.err = e.message; DZ.home = null; } }
}

// Sondeo: estados cada 5 s mientras se ve la página; estado de la conexión
// cada segundo mientras Lanzadera termina de conectar la cuenta.
setInterval(async () => {
  if (!S.ready || S.page !== 'domotica' || document.hidden) return;
  if (DZ.status && DZ.status.busy) { await dzLoad(false); return; }
  if (!DZ.home || DZ.loading || Date.now() - DZ.statesAt < 4500) return;
  const before = JSON.stringify(DZ.states);
  await dzLoadStates();
  if (JSON.stringify(DZ.states) !== before && !dzAdjusting()) softRender();
}, 1000);
window.__onAlexa = st => { DZ.status = st; DZ.home = null; if (st && st.connected && !st.error) toast('Alexa conectada', 'ok', 'alexa'); dzLoad(true); };

// ---------- Página ---------------------------------------------------------------
function renderDomotica() {
  const el = $('#p-domotica');
  if (!DZ.status) { el.innerHTML = dzSkeleton('Cargando…'); dzLoad(false); return; }
  if (DZ.status.busy) { el.innerHTML = dzSkeleton('Conectando con tu cuenta de Alexa…'); return; }
  if (!DZ.status.connected) { el.innerHTML = dzConnectHTML(); return; }
  if (!DZ.home) {
    el.innerHTML = DZ.err ? dzErrorHTML(DZ.err) : dzSkeleton('Buscando tus dispositivos…');
    if (!DZ.err) dzLoad(false);
    return;
  }
  const H = DZ.home;
  const devs = H.devices;
  const count = k => devs.filter(d => d.kind === k);
  const onCount = list => list.filter(d => (DZ.states[d.id] || {}).on).length;
  const lights = count('light'), plugs = count('plug');
  const echo = H.echos.find(e => e.serial === H.echo) || H.echos.find(e => e.online) || H.echos[0];
  const stat = (v, l) => `<div class="gst"><b>${esc(String(v))}</b><small>${esc(l)}</small></div>`;
  let html = `
    <section class="ghead dzhead">
      <div class="ght"><h1>Domótica</h1><p>Tu casa con Alexa${DZ.status.name ? ' · cuenta de ' + esc(DZ.status.name) : ''}</p></div>
      <div class="gstats">${lights.length ? stat(onCount(lights) + '/' + lights.length, 'luces') : ''}${plugs.length ? stat(onCount(plugs) + '/' + plugs.length, 'enchufes') : ''}${stat(devs.length, devs.length === 1 ? 'dispositivo' : 'dispositivos')}${stat(H.routines.length, 'rutinas')}</div>
    </section>
    <div class="toolbar gbar">
      <button class="btn pri" data-f data-act="dzSay" data-key="dz:say" data-ha="Escribir">${ic('say')}Decir a Alexa</button>
      <button class="chip" data-f data-act="dzEcho" data-key="dz:echo" data-ha="Cambiar altavoz">${ic('echo')}${echo ? 'Altavoz: ' + esc(echo.name) : 'Sin altavoz Echo'}</button>
      <div class="spacer"></div>
      <button class="chip" data-f data-act="dzRefresh" data-key="dz:ref" data-ha="Actualizar">${ic('refresh')}Actualizar</button>
      <button class="chip" data-f data-act="dzAccount" data-key="dz:acc" data-ha="Opciones">${ic('alexa')}Cuenta</button>
    </div>`;
  if (H.warn) html += `<div class="dzwarn">${ic('alert')}<span>${esc(H.warn)}</span></div>`;
  if (DZ.err) html += `<div class="dzwarn">${ic('alert')}<span>${esc(DZ.err)}</span></div>`;
  for (const k of ['light', 'plug', 'blind', 'tv', 'other']) {
    const list = count(k);
    if (!list.length) continue;
    const K = DZ_KIND[k];
    const on = onCount(list);
    html += `<section class="dzsec"><h2>${ic(K.icon)}${esc(K.many)}<small>${k === 'blind' ? list.length : on + ' de ' + list.length + ' ' + (k === 'light' ? 'encendidas' : 'encendidos')}</small></h2>
      <div class="dzgrid">${list.map(dzCard).join('')}</div></section>`;
  }
  if (!devs.length) html += `<div class="empty dzempty"><h3>No hay dispositivos</h3><div>Los que añadas en la app de Alexa (luces, enchufes, persianas…) aparecerán aquí. Pulsa «Actualizar» cuando los tengas.</div></div>`;
  if (H.routines.length) {
    html += `<section class="dzsec"><h2>${ic('magic')}Rutinas<small>se ejecutan en ${esc(echo ? echo.name : 'tu Echo')}</small></h2>
      <div class="dzrgrid">${H.routines.map((r, i) => `<button class="rcard" data-f data-act="dzRoutine" data-id="${esc(r.id)}" data-key="dz:r:${esc(r.id)}" data-ha="Ejecutar" style="--rc:${['#7c5cff', '#3b82f6', '#06b6d4', '#22c55e', '#f59e0b', '#ec4899'][i % 6]}"><span class="ri">${ic('play')}</span><b>${esc(r.name)}</b></button>`).join('')}</div></section>`;
  }
  html += `<section class="dzsec"><h2>${ic('say')}Pedírselo a Alexa<small>Alexa lo hace y contesta en tu Echo</small></h2>
    <div class="dzsay">${dzSuggestions().map((t, i) => `<button class="chip" data-f data-act="dzSayText" data-t="${esc(t)}" data-key="dz:s:${i}" data-ha="Decir">${ic('alexa')}${esc(t)}</button>`).join('')}
      <button class="chip" data-f data-act="dzSay" data-key="dz:s:new" data-ha="Escribir">${ic('kbd')}Otra cosa…</button></div></section>`;
  el.innerHTML = html;
}

function dzSuggestions() {
  const devs = DZ.home.devices, has = k => devs.some(d => d.kind === k);
  const out = [];
  if (has('light')) out.push('Apaga todas las luces', 'Enciende todas las luces');
  if (has('blind')) out.push('Sube todas las persianas', 'Baja todas las persianas');
  if (has('plug')) out.push('Apaga todos los enchufes');
  out.push('¿Qué tiempo hace hoy?');
  return out;
}

function dzSkeleton(msg) {
  return `<section class="ghead dzhead"><div class="ght"><h1>Domótica</h1><p>${esc(msg)}</p></div></section>
    <div class="dzgrid dzskel">${'<div class="hcard sk"></div>'.repeat(6)}</div>`;
}

function dzConnectHTML() {
  const err = DZ.status.error;
  return `<section class="dzhero">
    <div class="dzorb">${ic('alexa')}</div>
    <h1>Tu casa, desde Lanzadera</h1>
    <p>Conecta tu cuenta de Amazon y controla desde el sofá, con el mando, las luces, los enchufes, las persianas y la tele que ya usas con Alexa. También puedes lanzar tus rutinas o pedirle cosas a Alexa.</p>
    <div class="dzsteps">
      <div><b>1</b><span>Inicias sesión en la página de Amazon, aquí mismo</span></div>
      <div><b>2</b><span>Lanzadera se añade a tu cuenta como un dispositivo más</span></div>
      <div><b>3</b><span>Salen tus dispositivos y rutinas</span></div>
    </div>
    ${err ? `<div class="dzwarn">${ic('alert')}<span>${esc(err)}</span></div>` : ''}
    <div class="dzbtns">
      <button class="btn pri" data-f data-act="dzLogin" data-v="0" data-key="dz:login" data-ha="Conectar">${ic('alexa')}Conectar con Alexa</button>
      ${err ? `<button class="btn" data-f data-act="dzLogin" data-v="1" data-key="dz:login2" data-ha="Probar">${ic('restart')}Probar el acceso alternativo</button>` : ''}
    </div>
    <small>Necesitarás el teclado para escribir tu correo y tu contraseña (con el mando, B vuelve a Lanzadera). La contraseña se escribe en la página de Amazon: Lanzadera no la ve ni la guarda. Lo que guarda va cifrado y solo funciona con tu usuario de Windows. Puedes quitar el acceso cuando quieras desde aquí o en Amazon › Gestionar contenido y dispositivos.</small>
  </section>`;
}

function dzErrorHTML(msg) {
  return `<section class="dzhero small"><div class="dzorb bad">${ic('alert')}</div><h1>No se pudo hablar con Alexa</h1><p>${esc(msg)}</p>
    <div class="dzbtns"><button class="btn pri" data-f data-act="dzRefresh" data-key="dz:retry" data-ha="Reintentar">${ic('refresh')}Reintentar</button>
    <button class="btn" data-f data-act="dzLogin" data-v="0" data-key="dz:relogin" data-ha="Conectar">${ic('alexa')}Volver a conectar</button></div></section>`;
}

function dzCard(d) {
  const K = DZ_KIND[d.kind] || DZ_KIND.other;
  const st = DZ.states[d.id];
  const known = !!st;
  const on = known && st.on === true;
  const lvl = dzLevelKind(d);
  const level = !known ? -1 : lvl === 'bri' ? st.bri : lvl === 'pct' ? st.pct : -1;
  let txt = '';
  if (known && st.reach === false) txt = 'Sin conexión';
  else if (d.kind === 'blind') txt = known && st.pct >= 0 ? (st.pct <= 0 ? 'Cerrada' : st.pct >= 100 ? 'Abierta' : 'Abierta al ' + st.pct + '%') : (dzPower(d) && known && st.on != null ? (on ? K.on : K.off) : 'Subir o bajar');
  else if (known && st.on != null) txt = on ? K.on + (lvl === 'bri' && st.bri >= 0 ? ' · ' + st.bri + '%' : '') : K.off;
  else txt = dzPower(d) ? '…' : 'Con Alexa';
  const col = (on && st.color) || K.col;
  const lit = on || (d.kind === 'blind' && level > 0);
  const ha = dzPower(d) && d.kind !== 'blind' ? (on ? 'Apagar' : 'Encender') : 'Opciones';
  const hy = lvl ? (lvl === 'bri' ? 'Brillo' : 'Posición') : '';
  return `<button class="hcard k-${d.kind} ${lit ? 'on' : ''} ${known && st.reach === false ? 'off' : ''}" data-f data-act="dzMain" data-id="${esc(d.id)}" data-key="dz:d:${esc(d.id)}" data-ha="${ha}" data-actx="dzMenu" data-hx="Más opciones" ${hy ? `data-acty="dzAdjust" data-hy="${hy}"` : ''} style="--hc:${col}">
    <span class="hico">${ic(K.icon)}</span>
    <span class="htx"><b>${esc(d.name)}</b><small>${esc(txt)}</small></span>
    ${dzPower(d) && d.kind !== 'blind' ? `<span class="hsw ${on ? 'on' : ''}"><i></i></span>` : ''}
    ${lvl ? `<span class="hbar"><i style="width:${Math.max(0, level)}%"></i></span>` : ''}
  </button>`;
}

// ---------- Acciones ------------------------------------------------------------
async function dzDo(id, action, params = {}, optimistic) {
  const d = dzDev(id);
  if (!d) return;
  const prev = DZ.states[id] ? { ...DZ.states[id] } : null;
  if (optimistic) { DZ.states[id] = { bri: -1, pct: -1, reach: true, ...(DZ.states[id] || {}), ...optimistic }; DZ.pend[id] = Date.now(); softRender(); }
  try {
    await call('alexaControl', id, action, params);
    DZ.pend[id] = Date.now();
  } catch (e) {
    if (prev) DZ.states[id] = prev; else delete DZ.states[id];
    delete DZ.pend[id];
    toast(e.message, 'err');
    softRender();
  }
}

async function dzSayText(text, quiet) {
  try { await call('alexaSay', text); if (!quiet) toast('Alexa: «' + text + '»', 'ok', 'alexa'); setTimeout(() => { DZ.statesAt = 0; }, 2500); }
  catch (e) { toast(e.message, 'err'); }
}

function dzToggle(d) {
  const st = DZ.states[d.id] || {};
  const on = !st.on;
  if (dzPower(d)) return dzDo(d.id, on ? 'turnOn' : 'turnOff', {}, { on });
  return dzSayText((on ? 'enciende ' : 'apaga ') + d.name);
}

Object.assign(ACT, {
  dzLogin: async (el, d) => {
    try { const url = await call('alexaLogin', +d.v || 0); location.href = url; }
    catch (e) { toast(e.message, 'err'); }
  },
  dzRefresh: () => { DZ.home = null; DZ.err = ''; softRender(); dzLoad(true); },
  dzMain: (el, d) => {
    const dev = dzDev(d.id); if (!dev) return;
    if (dev.kind === 'blind' || !dzPower(dev) && dev.kind !== 'tv' && dev.kind !== 'plug' && dev.kind !== 'light') return dzMenu(dev);
    dzToggle(dev);
  },
  dzMenu: (el, d) => { const dev = dzDev(d.id); if (dev) dzMenu(dev); },
  dzAdjust: (el, d) => { const dev = dzDev(d.id); if (dev) dzAdjust(dev); },
  dzRoutine: async (el, d) => {
    const r = DZ.home.routines.find(x => x.id === d.id);
    try { await call('alexaRoutine', d.id); toast('Rutina «' + (r ? r.name : '') + '» en marcha', 'ok', 'magic'); setTimeout(() => { DZ.statesAt = 0; }, 3000); }
    catch (e) { toast(e.message, 'err'); }
  },
  dzSay: async () => {
    const t = await promptBox('Decir a Alexa', 'Escríbelo como se lo dirías en voz alta', '', { placeholder: 'Ej.: pon las luces del salón al 30 %', ok: 'Decir', help: 'Alexa lo hará y te contestará por el altavoz elegido.' });
    if (t) dzSayText(t);
  },
  dzSayText: (el, d) => dzSayText(d.t),
  dzEcho: () => {
    const H = DZ.home; if (!H) return;
    if (!H.echos.length) { toast('No hay ningún altavoz Echo en tu cuenta', 'err'); return; }
    openMenu({
      title: 'Altavoz para rutinas y «Decir a Alexa»', items: H.echos.map(e => ({
        id: e.serial, icon: e.serial === H.echo ? 'check' : 'echo', label: e.name, right: e.online ? '' : 'desconectado',
        run: async () => { await call('alexaSetEcho', e.serial); H.echo = e.serial; softRender(); },
      })),
    });
  },
  dzAccount: () => openMenu({
    title: 'Cuenta de Alexa' + (DZ.status && DZ.status.name ? ' · ' + DZ.status.name : ''), items: [
      { id: 'ref', icon: 'refresh', label: 'Volver a cargar dispositivos y rutinas', run: () => ACT.dzRefresh() },
      { id: 're', icon: 'alexa', label: 'Volver a iniciar sesión', run: () => ACT.dzLogin(null, { v: 0 }) },
      '-',
      { id: 'out', icon: 'exit', label: 'Desconectar Alexa de Lanzadera', danger: true, run: async () => {
        if (!await confirmBox('Desconectar Alexa', 'Lanzadera borrará el acceso guardado. Para quitarlo también de tu cuenta: Amazon › Gestionar contenido y dispositivos › Dispositivos › «Lanzadera».', 'Desconectar', true)) return;
        await call('alexaLogout'); DZ.status = null; DZ.home = null; DZ.states = {}; softRender();
      } },
    ],
  }),
});

function dzMenu(d) {
  const K = DZ_KIND[d.kind] || DZ_KIND.other;
  const st = DZ.states[d.id] || {};
  const items = [];
  const direct = dzPower(d);
  if (d.kind === 'blind') {
    const pct = dzHas(d, 'setPercentage');
    items.push({ id: 'up', icon: 'arrowup', label: 'Subir', run: () => pct ? dzDo(d.id, 'setPercentage', { percentage: 100 }, { pct: 100 }) : direct ? dzDo(d.id, 'turnOn', {}, { on: true }) : dzSayText('sube ' + d.name) });
    items.push({ id: 'down', icon: 'arrowdown', label: 'Bajar', run: () => pct ? dzDo(d.id, 'setPercentage', { percentage: 0 }, { pct: 0 }) : direct ? dzDo(d.id, 'turnOff', {}, { on: false }) : dzSayText('baja ' + d.name) });
    items.push({ id: 'stop', icon: 'stop', label: 'Parar', run: () => dzSayText('para ' + d.name) });
    if (pct) items.push({ id: 'pos', icon: 'blind', label: 'Posición…', run: () => dzAdjust(d) });
  } else {
    items.push({ id: 'on', icon: 'power', label: 'Encender', run: () => direct ? dzDo(d.id, 'turnOn', {}, { on: true }) : dzSayText('enciende ' + d.name) });
    items.push({ id: 'off', icon: 'power', label: 'Apagar', run: () => direct ? dzDo(d.id, 'turnOff', {}, { on: false }) : dzSayText('apaga ' + d.name) });
    if (dzHas(d, 'setBrightness')) items.push({ id: 'bri', icon: 'sun', label: 'Brillo…', right: st.bri >= 0 ? st.bri + '%' : '', run: () => dzAdjust(d) });
    if (dzHas(d, 'setColor') || dzHas(d, 'setColorTemperature')) items.push({ id: 'col', icon: 'palette', label: 'Color…', run: () => setTimeout(() => dzColorMenu(d), 0) });
  }
  items.push('-', { id: 'say', icon: 'say', label: 'Pedirle algo a Alexa sobre «' + d.name + '»…', run: async () => {
    const t = await promptBox('Decir a Alexa', 'Sobre «' + d.name + '»', 'pon ' + d.name + ' ', { ok: 'Decir' });
    if (t) dzSayText(t);
  } });
  openMenu({
    head: `<div class="mhead dzmh" style="--hc:${K.col}"><span class="hico">${ic(K.icon)}</span><div><b>${esc(d.name)}</b><span class="sub">${esc([d.maker, d.desc].filter(Boolean).join(' · ') || K.one)}</span></div></div>`,
    items,
  });
}

function dzColorMenu(d) {
  const list = DZ_COLORS.filter(c => c[0] === 'temp' ? (dzHas(d, 'setColorTemperature') || dzHas(d, 'setColor')) : dzHas(d, 'setColor'));
  const m = openModal({
    cls: 'dzcol', style: 'width:min(34rem,94vw)',
    html: `<header><h2>${ic('palette')} Color de ${esc(d.name)}</h2></header><div class="body"><div class="dzswatches">${list.map(c =>
      `<button class="dzsw" data-f data-act="__dzcol" data-k="${c[0]}" data-v="${c[1]}" data-c="${c[3]}" data-key="dzc:${c[1]}" data-ha="Elegir" style="--sw:${c[3]}"><i></i><span>${esc(c[2])}</span></button>`).join('')}</div></div>`,
  });
  m.dev = d;
}
ACT.__dzcol = (el, x) => {
  const m = topModal(); if (!m || !m.dev) return;
  const d = m.dev;
  m.close();
  if (x.k === 'temp' && dzHas(d, 'setColorTemperature')) dzDo(d.id, 'setColorTemperature', { colorTemperatureName: x.v }, { on: true, color: x.c });
  else dzDo(d.id, 'setColor', { colorName: x.v }, { on: true, color: x.c });
};

// ---------- Ajuste de brillo / posición -------------------------------------------
let dzAdjModal = null;
const dzAdjusting = () => !!(dzAdjModal && S.modals.includes(dzAdjModal));

function dzAdjust(d) {
  const kind = dzLevelKind(d);
  if (!kind) return;
  const st = DZ.states[d.id] || {};
  let v = kind === 'bri' ? (st.bri >= 0 ? st.bri : (st.on ? 100 : 50)) : (st.pct >= 0 ? st.pct : 50);
  const K = DZ_KIND[d.kind] || DZ_KIND.other;
  let t = 0;
  const send = () => {
    clearTimeout(t);
    t = setTimeout(() => {
      if (kind === 'bri') dzDo(d.id, 'setBrightness', { brightness: v }, { bri: v, on: v > 0 });
      else dzDo(d.id, 'setPercentage', { percentage: v }, { pct: v });
    }, 320);
  };
  const paint = () => {
    const el = m.el;
    el.querySelector('.dzbig b').textContent = v + '%';
    el.querySelector('.dzslide i').style.width = v + '%';
    el.style.setProperty('--lv', v / 100);
  };
  const m = openModal({
    cls: 'dzadj', style: `width:min(38rem,94vw);--hc:${(st.on && st.color) || K.col}`,
    html: `<header><h2>${ic(kind === 'bri' ? 'sun' : 'blind')} ${kind === 'bri' ? 'Brillo' : 'Posición'} · ${esc(d.name)}</h2></header>
      <div class="body"><div class="dzbig"><span class="hico">${ic(K.icon)}</span><b></b></div>
      <div class="dzslide" data-f data-act="__dzdone" data-key="dza:s" data-ha="Terminar"><i></i></div>
      <div class="dzadjb"><button class="btn" data-f data-act="__dzadj" data-d="-10" data-key="dza:-">−10</button>
        ${[0, 25, 50, 75, 100].map(p => `<button class="chip" data-f data-act="__dzadj" data-p="${p}" data-key="dza:${p}">${p}%</button>`).join('')}
        <button class="btn" data-f data-act="__dzadj" data-d="10" data-key="dza:+">+10</button></div>
      <p class="sub dzhelp">${S.input === 'pad' ? '← → para cambiar · A o B para terminar' : 'Flechas ← → para cambiar · Intro o Esc para terminar'}</p></div>`,
    focus: 'dza:s',
    onButton(b, rep) {
      if (b === 'left' || b === 'right') { v = Math.max(0, Math.min(100, v + (b === 'left' ? -5 : 5))); paint(); send(); snd('move'); return true; }
      return false;
    },
    onClose: () => { dzAdjModal = null; softRender(); },
  });
  m.set = nv => { v = Math.max(0, Math.min(100, nv)); paint(); send(); };
  m.get = () => v;
  dzAdjModal = m;
  const sl = m.el.querySelector('.dzslide');
  const fromMouse = e => { const r = sl.getBoundingClientRect(); m.set(Math.round(((e.clientX - r.left) / r.width) * 20) * 5); };
  sl.addEventListener('mousedown', e => { fromMouse(e); const mv = ev => fromMouse(ev); const up = () => { removeEventListener('mousemove', mv); removeEventListener('mouseup', up); }; addEventListener('mousemove', mv); addEventListener('mouseup', up); });
  m.el.addEventListener('wheel', e => { e.preventDefault(); m.set(v + (e.deltaY < 0 ? 5 : -5)); }, { passive: false });
  paint();
}
ACT.__dzdone = () => { if (dzAdjModal) dzAdjModal.close(); };
ACT.__dzadj = (el, x) => { const m = dzAdjModal; if (!m) return; if (x.p != null) m.set(+x.p); else m.set(m.get() + (+x.d)); };
