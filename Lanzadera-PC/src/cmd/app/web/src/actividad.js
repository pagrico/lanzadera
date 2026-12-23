
// =========================================================================
// Actividad: cuánto y a qué se juega
// =========================================================================
function sessions() { return S.sess = S.sess || call('sessions').catch(() => { S.sess = null; return []; }); }
const dayKey = d => `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
const dayAgo = n => { const d = new Date(); d.setHours(12, 0, 0, 0); d.setDate(d.getDate() - n); return d; };

// Segundos por día y juego. shortcut: una partida cuenta entera en el día en
// que empezó; repartirla entre dos días si alguna vez hace falta esa precisión.
function byDay(list) {
  const out = {};
  for (const s of list) {
    if (!byId(s.id) || byId(s.id).section === 'media') continue;
    const k = dayKey(new Date(s.start * 1000));
    const d = out[k] = out[k] || { total: 0, games: {} };
    d.total += s.secs; d.games[s.id] = (d.games[s.id] || 0) + s.secs;
  }
  return out;
}
// Días seguidos jugando (si hoy aún no se ha jugado, la racha sigue viva).
function streak(days) {
  let n = 0, i = days[dayKey(dayAgo(0))] ? 0 : 1;
  while (days[dayKey(dayAgo(i))]) { n++; i++; }
  return n;
}
async function loadActivity() {
  S.act = byDay(await sessions());
  if (S.page === 'activity') softRender();
}
function renderActivity() {
  if (!S.act) { S.act = {}; S.pageFocus.activity = S.pageFocus.activity || 'ac:b:13'; loadActivity(); }
  const days = S.act, sum = (a, b) => { let t = 0; for (let i = a; i < b; i++) t += (days[dayKey(dayAgo(i))] || {}).total || 0; return t; };
  const week = sum(0, 7), prev = sum(7, 14), st = streak(days);
  const g = games(), total = g.reduce((a, i) => a + (i.playSeconds || 0), 0);
  const T = S.troph || { games: {}, recent: [] };
  const done = Object.values(T.games).reduce((a, x) => a + x[0], 0);
  const top = sortItems(g.filter(i => i.playSeconds), 'played').slice(0, 8);
  const any = Object.keys(days).length > 0;
  const diff = week - prev;
  const lead = !any ? 'Desde ahora Lanzadera apunta cada partida: las que abras desde aquí y las que abras desde Steam.'
    : !week ? 'Esta semana todavía no has jugado.'
      : !prev || Math.abs(diff) < 600 ? `Esta semana llevas ${playTime(week)}.` : `Esta semana llevas ${playTime(week)}, ${playTime(Math.abs(diff))} ${diff > 0 ? 'más' : 'menos'} que la anterior.`;

  // Últimos 14 días
  const N = 14, bars = Array.from({ length: N }, (_, i) => { const d = dayAgo(N - 1 - i); return { d, v: days[dayKey(d)] }; });
  const max = Math.max(3600, ...bars.map(b => b.v ? b.v.total : 0)), hours = Math.ceil(max / 3600);
  const say = b => { const n = b.d.toLocaleDateString('es-ES', { weekday: 'long', day: 'numeric', month: 'long' }); return n[0].toUpperCase() + n.slice(1) + ': ' + (b.v ? playTime(Math.max(60, b.v.total)) + ' (' + Object.entries(b.v.games).sort((x, y) => y[1] - x[1]).slice(0, 3).map(([id]) => byId(id).name).join(', ') + ')' : 'sin jugar'); };
  const chart = `<div class="bars" style="--n:${N}"><span class="bmax">${hours} h</span>${bars.map((b, i) => `<button class="bar" data-f data-key="ac:b:${i}" data-ha="" data-say="${esc(say(b))}" aria-label="${esc(say(b))}"><i style="height:${b.v ? Math.max(2, b.v.total / (hours * 3600) * 100) : 0}%"></i><small>${b.d.getDate()}</small></button>`).join('')}</div><p class="bsay" id="bsay">${esc(say([...bars].reverse().find(b => b.v) || bars[N - 1]))}</p>`;

  // Medio año, una columna por semana (lunes arriba)
  const W = 26, dow = (new Date().getDay() + 6) % 7, cells = [];
  for (let i = W * 7 - 7 + dow; i >= 0; i--) {
    const d = dayAgo(i), v = (days[dayKey(d)] || {}).total || 0;
    cells.push(`<i class="q${!v ? 0 : v < 1800 ? 1 : v < 5400 ? 2 : v < 10800 ? 3 : 4}" title="${esc(d.toLocaleDateString('es-ES', { day: 'numeric', month: 'long' }))}: ${v ? playTime(Math.max(60, v)) : 'sin jugar'}"></i>`);
  }
  const fig = (v, l) => `<div class="fst"><dt>${l}</dt><dd>${v}</dd></div>`;
  $('#p-activity').innerHTML = `
    <div class="phead"><h1>Actividad</h1></div>
    <p class="lead">${esc(lead)}</p>
    <dl class="fstats">${fig(week ? playTime(week) : '0 min', 'Últimos 7 días')}${fig(`${st} ${st === 1 ? 'día' : 'días'}`, 'Racha')}${fig(total ? playTime(total) : '0 min', 'En total')}${fig(done, 'Logros')}</dl>
    <div class="acgrid${any ? '' : ' solo'}">
      ${any ? `<section><div class="sec"><h2>Últimos 14 días</h2></div>${chart}
        <div class="sec"><h2>Medio año</h2></div><div class="cal" role="img" aria-label="Días jugados en los últimos seis meses: ${Object.keys(days).length}">${cells.join('')}</div>
        <div class="calk">Menos<i class="q0"></i><i class="q1"></i><i class="q2"></i><i class="q3"></i><i class="q4"></i>Más</div></section>` : ''}
      <section><div class="sec"><h2>Los que más juegas</h2></div>
        ${top.length ? `<div class="rank">${top.map((i, k) => `<button class="rk" data-f data-item="${i.id}" data-act="ficha" data-key="ac:t:${i.id}" data-ha="Ver ficha" data-hx="Opciones"><span class="rn">${k + 1}</span><span class="ra">${i.cover ? `<img src="${img(i.cover)}" alt="">` : genArt(i)}</span><span class="rt"><b>${esc(i.name)}</b><span class="meter"><i style="width:${i.playSeconds / top[0].playSeconds * 100}%"></i></span></span><span class="rv">${playTime(i.playSeconds)}</span></button>`).join('')}</div>` : '<p class="sub">Cuando juegues a algo, aparecerá aquí.</p>'}</section>
    </div>
    ${T.recent.length ? row('ach', 'Últimos logros', done, T.recent.map((a, i) => { const it = byId(a.item); return `<button class="achc" data-f data-item="${a.item}" data-act="ficha" data-key="ac:a:${i}" data-ha="Ver juego">${a.icon ? `<img src="${esc(a.icon)}" alt="" loading="lazy">` : `<span class="noi">${ic('trophy')}</span>`}<span><b>${esc(a.name)}</b><span>${esc(it ? it.name : '')}</span><small>${esc(relTime(a.when))}</small></span></button>`; }).join('')) : ''}`;
}

// =========================================================================
// Buscador: juegos, multimedia, modos, ajustes y acciones
// =========================================================================
function palIndex() {
  const go = (label, icon, run, words = '') => ({ label, icon, run, sub: '', words });
  return [
    ...games().map(i => ({ item: i, label: i.name, sub: [i.platform, i.playSeconds ? playTime(i.playSeconds) : ''].filter(Boolean).join(' · '), run: () => openFicha(i.id), words: (i.tags || []).join(' '), rank: 3 })),
    ...medias().map(i => ({ item: i, label: i.name, sub: 'Multimedia', run: () => launch(i.id), words: '', rank: 2 })),
    ...modes().map(m => ({ ...go(m.name, 'monitor', () => applyModeNow(m), 'pantalla monitor modo'), sub: 'Modo de pantalla' })),
    go('Elegir un juego al azar', 'dice', openRandom, 'ruleta sorpresa aleatorio'),
    go('Modo ambiente', 'image', () => ambient(true), 'salvapantallas reloj'),
    go('Importar juegos instalados', 'import', () => openImport(), 'steam epic gog ubisoft'),
    go('Añadir un juego', 'plus', () => openAddGame()),
    go('Añadir un servicio', 'plus', () => openAddMedia(), 'web multimedia'),
    go(S.fs ? 'Salir de pantalla completa' : 'Pantalla completa', 'full', toggleFullscreen, 'modo tv'),
    go('Guía de controles', 'pad', () => openControls(), 'ayuda botones mando teclado'),
    go('Pantallas y modos', 'monitor', () => goPage('displays'), 'monitor tv resolucion'),
    go('Actividad', 'stats', () => goPage('activity'), 'horas estadisticas logros racha'),
    ...SCATS.map(c => ({ ...go(c.label, c.icon, () => { S.setCat = c.id; goPage('settings'); }, c.short + ' ' + c.desc), sub: 'Ajustes' })),
  ];
}
// Puntúa: empieza por, una palabra empieza por, contiene, está en las palabras clave.
function palScore(e, q) {
  const n = norm(e.label);
  const s = n.startsWith(q) ? 40 : n.includes(' ' + q) ? 30 : n.includes(q) ? 20 : norm(' ' + e.words + ' ' + e.sub).includes(' ' + q) ? 8 : initials(e.label).toLowerCase().startsWith(q) && q.length > 1 ? 15 : 0;
  return s && s + (e.rank || 0);
}
function openPalette() {
  if (topModal()) return;
  const all = palIndex();
  let hits = [];
  const m = openModal({
    cls: 'pal', focus: 'pl:q',
    html: `<label class="palq">${ic('search')}<input data-f data-key="pl:q" data-enter="__plgo" placeholder="Busca un juego, un modo, un ajuste…" spellcheck="false" autocomplete="off" aria-label="Buscar"></label><div class="body palr"></div>`,
  });
  const inp = m.el.querySelector('input'), box = m.el.querySelector('.palr');
  const draw = () => {
    const q = norm(inp.value.trim());
    hits = q ? all.map(e => [palScore(e, q), e]).filter(x => x[0]).sort((a, b) => b[0] - a[0]).slice(0, 9).map(x => x[1])
      : [...sortItems(games().filter(i => i.lastPlayed), 'recent').slice(0, 4).map(i => all.find(e => e.item === i)), ...all.filter(e => !e.item && !e.sub).slice(0, 4)];
    box.innerHTML = hits.map((e, i) => `<button class="mi" data-f data-act="__plpick" data-i="${i}" data-key="pl:${i}" data-ha="Abrir">${e.item ? `<span class="pala ${e.item.section === 'media' ? 'w' : ''}">${e.item.cover ? `<img src="${img(e.item.cover)}" alt="">` : genArt(e.item, true)}</span>` : `<span class="pali">${ic(e.icon)}</span>`}<span>${esc(e.label)}</span>${e.sub ? `<span class="r">${esc(e.sub)}</span>` : ''}</button>`).join('')
      || `<p class="sub" style="padding:1rem">Nada con «${esc(inp.value)}». Prueba con otra palabra.</p>`;
  };
  m.go = i => { const e = hits[i]; if (!e) return; m.close(true); e.run(); };
  inp.addEventListener('input', draw);
  draw();
  if (S.input === 'pad') openOSK(inp);
}
ACT.search = () => openPalette();
ACT.__plgo = () => topModal().go(0);
ACT.__plpick = (el, d) => topModal().go(+d.i);

// =========================================================================
// Modo ambiente: tus juegos a pantalla completa con el reloj
// =========================================================================
const AMB = { on: false, last: Date.now(), t: 0, i: 0, list: [] };
const touched = () => { AMB.last = Date.now(); };
function ambient(on) {
  if (on === AMB.on) return;
  AMB.on = on; touched();
  const el = $('#amb');
  clearInterval(AMB.t);
  el.classList.toggle('on', on);
  if (!on) { setTimeout(() => { if (!AMB.on) el.innerHTML = ''; }, 700); return; }
  AMB.at = Date.now();
  AMB.list = games().filter(i => i.hero).sort(() => Math.random() - .5);
  AMB.i = 0;
  el.innerHTML = '<div class="ambi"></div><div class="ambt"><b></b><span></span></div><div class="ambl"></div>';
  ambNext();
  AMB.t = setInterval(ambNext, 14000);
}
function ambClock() {
  const c = $('#amb .ambt'); if (!c) return;
  c.firstChild.textContent = new Date().toLocaleTimeString('es-ES', { hour: 'numeric', minute: '2-digit', hour12: S.set.clock24 === false }).replace(/\s*[ap]\.?\s*m\.?/i, '');
  c.lastChild.textContent = longDate();
}
function ambNext() {
  ambClock();
  const it = AMB.list[AMB.i++ % (AMB.list.length || 1)];
  if (!it) return;
  const im = new Image();
  im.onload = () => {
    const box = $('#amb .ambi'); if (!box) return;
    im.className = 'k' + AMB.i % 3; im.alt = '';
    box.append(im);
    requestAnimationFrame(() => im.classList.add('on'));
    while (box.children.length > 2) box.firstChild.remove();
    $('#amb .ambl').innerHTML = it.logo ? `<img src="${img(it.logo)}" alt="${esc(it.name)}">` : esc(it.name);
    // El reloj cambia de esquina para no marcar la pantalla.
    $('#amb').dataset.c = AMB.i % 2;
  };
  im.src = img(it.hero);
}
setInterval(() => {
  if (AMB.on) { ambClock(); return; }
  const min = S.set.ambient === 'off' ? 0 : +(S.set.ambient || 5);
  if (!S.ready || !min || Date.now() - AMB.last < min * 60000) return;
  if (document.hidden || !document.hasFocus() || (S.playing || []).length || document.querySelector('video:not([muted])')?.paused === false) return;
  ambient(true);
}, 5000);
// Cualquier gesto lo quita (y ese primer gesto no hace nada más).
for (const ev of ['mousemove', 'mousedown', 'wheel', 'keydown']) window.addEventListener(ev, e => {
  touched();
  if (!AMB.on || (ev === 'mousemove' && (Date.now() - AMB.at < 800 || Math.abs(e.movementX) + Math.abs(e.movementY) < 3))) return;
  e.stopPropagation(); if (e.cancelable && ev !== 'wheel') e.preventDefault();
  ambient(false);
}, { capture: true, passive: ev === 'wheel' });
ACT.ambient = () => ambient(true);

// ---------- Estado del PC en Inicio ------------------------------------------
async function pcTick(first) {
  const el = $('#pcw');
  if (S.page !== 'home' || !el || document.hidden || AMB.on || (first !== true && !document.hasFocus())) return;
  let p; try { p = await call('pcStats'); } catch { return; }
  S.pc = p;
  const now = $('#pcw'); if (now) now.innerHTML = pcMeters();
}
function pcMeters() {
  const p = S.pc, m = (l, v, t) => `<span class="pm"><small>${l}</small><span class="meter"><i style="width:${v < 0 ? 0 : Math.min(100, v)}%"></i></span><b>${t}</b></span>`;
  if (!p) return m('CPU', 0, '…') + m('RAM', 0, '…');
  return (p.gpu >= 0 ? m('GPU', p.gpu, `${p.gpu} %${p.gpuTemp > 0 ? ` · ${p.gpuTemp}°` : ''}`) : '') + m('CPU', p.cpu, p.cpu < 0 ? '…' : Math.round(p.cpu) + ' %') +
    (p.ramAll ? m('RAM', p.ramUsed / p.ramAll * 100, `${(p.ramUsed / 2 ** 30).toFixed(0)} de ${(p.ramAll / 2 ** 30).toFixed(0)} GB`) : '');
}
setInterval(() => pcTick(), 3000);
