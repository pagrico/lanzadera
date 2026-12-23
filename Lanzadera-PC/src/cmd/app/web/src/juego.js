
// =========================================================================
// Ficha de un juego, colecciones, ruleta y «jugando ahora»
// =========================================================================
const INFO = {}; // id → promesa con la ficha de la tienda (null si no hay)
function infoOf(id) {
  return INFO[id] = INFO[id] || call('gameInfo', id).catch(() => null);
}
const isMissing = it => (S.missing || []).includes(it.id);
const isPlaying = id => (S.playing || []).find(p => p.id === id);
const achOf = it => S.troph && S.troph.games[it.id];
const allTags = () => [...new Set(S.items.filter(i => i.section !== 'media').flatMap(i => i.tags || []))].sort((a, b) => a.localeCompare(b, 'es'));
// El motor web de Windows abre HLS desde hace poco: si no sabe, no se ofrece el tráiler.
const canTrailer = () => !!document.createElement('video').canPlayType('application/vnd.apple.mpegurl');
const calm = () => S.set.lessMotion || matchMedia('(prefers-reduced-motion: reduce)').matches;

async function loadExtras() {
  const [t, m] = await Promise.all([call('trophies').catch(() => null), call('missingGames').catch(() => [])]);
  const was = JSON.stringify([S.troph, S.missing]);
  S.troph = t; S.missing = m || [];
  if (was !== JSON.stringify([S.troph, S.missing])) { if (S.page === 'home') renderHero(); softRender(); }
}

// ---------- Jugando ahora --------------------------------------------------
window.__onPlaying = list => { S.playing = list || []; renderNow(); if (S.page === 'home') renderHero(); };
window.__onPlayed = (id, secs) => {
  const it = byId(id);
  S.sess = null; // hay una sesión nueva
  if (it) toast(`Has jugado ${playTime(Math.max(60, secs))} a ${it.name}`, 'ok', 'clock');
  loadExtras();
  if (S.page === 'activity') loadActivity();
};
const sinceText = start => playTime(Math.max(60, Date.now() / 1000 - start));
function renderNow() {
  const el = $('#nowp'); if (!el) return;
  const p = (S.playing || [])[0], it = p && byId(p.id);
  el.hidden = !it;
  if (it) el.innerHTML = `<i></i><span><b>${esc(it.name)}</b><small>Jugando · ${sinceText(p.start)}</small></span>`;
}
setInterval(renderNow, 30000);
async function backToGame(id) {
  try { await call('focusGame', id); } catch (e) { snd('err'); toast(e.message, 'err'); }
}
ACT.nowPlaying = () => { const p = (S.playing || [])[0]; if (p) backToGame(p.id); };
ACT.backToGame = (el, d) => backToGame(d.id);

// ---------- Ficha -----------------------------------------------------------
const gb = n => n >= 1e9 ? (n / 1e9).toLocaleString('es-ES', { maximumFractionDigits: n >= 1e10 ? 0 : 1 }) + ' GB' : Math.max(1, Math.round(n / 1e6)) + ' MB';
const dayText = ts => new Date(ts * 1000).toLocaleDateString('es-ES', { day: 'numeric', month: 'long', year: 'numeric' });

function openFicha(id) {
  const it0 = byId(id);
  if (!it0 || it0.section === 'media') return;
  const D = { info: undefined, ach: null, files: null, sess: [] };
  let video = null, vt = 0, closed = false;
  const m = openModal({
    cls: 'ficha', backLabel: 'Volver', focus: 'fi:play', html: `<div class="fart"></div><div class="body"></div>`,
    onButton(b, repeat) {
      if (repeat) return false;
      if (b === 'x') { openItemMenu(id); return true; }
      if (b === 'y') { toggleFav(id).then(paint); return true; }
      return false;
    },
    onClose() { closed = true; clearTimeout(vt); if (video) { video.pause(); video.removeAttribute('src'); video.load(); } },
  });
  m.layer.classList.add('full');
  const art = m.el.querySelector('.fart'), body = m.el.querySelector('.body');
  body.addEventListener('scroll', () => m.el.classList.toggle('deep', body.scrollTop > body.clientHeight * .3), { passive: true });
  const src = it0.hero || it0.cover;
  if (src) art.innerHTML = `<img src="${img(src)}" alt="">`;
  artColor(src).then(c => c && m.el.style.setProperty('--gl', c));

  const stat = (label, val, sub = '') => `<div class="fst"><dt>${label}</dt><dd>${val}${sub ? `<small>${sub}</small>` : ''}</dd></div>`;
  function paint() {
    const it = byId(id);
    if (!it || closed) return;
    const f = focused(), key = f && m.el.contains(f) ? f.dataset.key : null;
    const st = body.scrollTop;
    const g = D.info, a = D.ach, p = isPlaying(id), gone = isMissing(it);
    const sub = [it.platform, g && g.release && g.release.match(/\d{4}/) ? g.release.match(/\d{4}/)[0] : '', g && g.genres.slice(0, 2).join(', ')].filter(Boolean);
    const detail = (k, v) => v ? `<div><dt>${k}</dt><dd>${esc(v)}</dd></div>` : '';
    body.innerHTML = `
      <section class="fhero">
        ${it.logo ? `<div class="flogo"><img src="${img(it.logo)}" alt="${esc(it.name)}"></div>` : `<h1>${esc(it.name)}</h1>`}
        <p class="fsub">${esc(sub.join(' · '))}${gone ? `<span class="gone">${ic('alert')}No está en este PC</span>` : ''}</p>
        <p class="fabout">${g ? esc(g.about) : g === undefined ? '' : 'La tienda de Steam no tiene ficha de este juego.'}</p>
        <div class="acts">
          ${p ? `<button class="btn big pri" data-f data-act="backToGame" data-id="${id}" data-key="fi:play" data-ha="Volver al juego">${ic('play')}Volver al juego</button>`
            : `<button class="btn big pri" data-f data-act="__fiplay" data-key="fi:play" data-ha="Jugar">${ic('play')}Jugar</button>`}
          ${g && g.trailer && canTrailer() ? `<button class="btn big glass" data-f data-act="__fitrailer" data-key="fi:tr" data-ha="Ver tráiler">${ic('film')}Tráiler</button>` : ''}
          <button class="btn big glass ico" data-f data-act="__fifav" data-key="fi:fav" data-ha="${it.favorite ? 'Quitar de favoritos' : 'Favorito'}" aria-label="Favorito" title="Favorito">${ic(it.favorite ? 'starf' : 'star')}</button>
          <button class="btn big glass ico" data-f data-act="__fitags" data-key="fi:tags" data-ha="Colecciones" aria-label="Colecciones" title="Colecciones">${ic('tag')}</button>
          <button class="btn big glass ico" data-f data-act="__fimenu" data-key="fi:opts" data-ha="Opciones" aria-label="Opciones" title="Opciones">${ic('dots')}</button>
        </div>
      </section>
      <dl class="fstats">
        ${stat('Tiempo jugado', p ? sinceText(p.start) : it.playSeconds ? playTime(it.playSeconds) : 'Sin estrenar', p ? 'en esta partida' : '')}
        ${stat('Última vez', it.lastPlayed ? relTime(it.lastPlayed) : 'Nunca')}
        ${a && a.total ? stat('Logros', `${a.done} de ${a.total}`, Math.round(a.done / a.total * 100) + ' %') : it.playCount ? stat('Abierto', `${it.playCount} ${it.playCount === 1 ? 'vez' : 'veces'}`) : ''}
        ${D.files && D.files.bytes ? stat('En el disco', gb(D.files.bytes), esc(D.files.dir.slice(0, 2).toUpperCase())) : ''}
        ${g && g.metacritic ? stat('Metacritic', g.metacritic, 'sobre 100') : ''}
      </dl>
      ${(it.tags || []).length ? `<div class="ftags">${it.tags.map(t => `<button class="chip" data-f data-act="__figo" data-v="${esc(t)}" data-key="fi:t:${esc(t)}" data-ha="Ver colección">${ic('tag')}${esc(t)}</button>`).join('')}</div>` : ''}
      ${g && g.shots.length ? `<div class="sec"><h2>Capturas</h2></div><div class="row shots" data-rowkey="fi:shots">${g.shots.map((s, i) => `<button class="shot" data-f data-act="__fishot" data-i="${i}" data-key="fi:s:${i}" data-ha="Ampliar" aria-label="Captura ${i + 1}"><img src="${esc(s.thumb)}" alt="" loading="lazy"></button>`).join('')}</div>` : ''}
      ${a && a.total ? `<div class="sec"><h2>Logros<span class="n">${a.done} de ${a.total}</span></h2></div><div class="meter"><i style="width:${a.done / a.total * 100}%"></i></div>
        <div class="achs">${a.list.map((x, i) => `<div class="ach ${x.done ? 'done' : ''}" data-f data-key="fi:a:${i}" data-ha="" tabindex="-1">${x.icon ? `<img src="${esc(x.icon)}" alt="" loading="lazy">` : `<span class="noi">${ic('trophy')}</span>`}<div><b>${esc(x.name)}</b><span>${esc(x.desc || (x.done ? '' : 'Logro oculto'))}</span><small>${x.done ? esc(x.when ? relTime(x.when) : 'Conseguido') : ''}${x.done && x.percent ? ' · ' : ''}${x.percent ? `${x.done ? 'lo' : 'Lo'} tiene el ${Math.round(x.percent)} %` : ''}</small></div></div>`).join('')}</div>` : ''}
      <div class="fcols">
        <div><div class="sec"><h2>Tu nota</h2></div>
          <button class="fnote" data-f data-act="__finote" data-key="fi:note" data-ha="Escribir">${it.notes ? esc(it.notes) : '<em>Apunta por dónde vas, un truco o con quién lo juegas.</em>'}</button>
          ${D.sess.length ? `<div class="sec"><h2>Últimas partidas</h2></div><ul class="fsess">${D.sess.slice(0, 6).map(s => `<li><span>${esc(relTime(s.start))}</span><b>${playTime(Math.max(60, s.secs))}</b></li>`).join('')}</ul>` : ''}</div>
        <div><div class="sec"><h2>Detalles</h2></div>
          <dl class="fdet">${g ? detail('Desarrollador', g.developer) + (g.publisher !== g.developer ? detail('Editor', g.publisher) : '') + detail('Género', g.genres.join(', ')) + detail('Lanzamiento', g.release) + detail('Modos', g.features.join(', ')) + detail('Mando', { full: 'Compatible', partial: 'Compatible en parte' }[g.controller] || '') : ''}${detail('Añadido', it.addedAt ? dayText(it.addedAt) : '')}${detail('Carpeta', D.files && D.files.dir)}</dl>
          ${it.kind !== 'steam' ? `<button class="btn sm" data-f data-act="__fipick" data-key="fi:pick" data-ha="Buscar">${ic('search')}${g ? 'No es este juego' : 'Buscar su ficha'}</button>` : ''}</div>
      </div>`;
    body.scrollTop = st;
    if (topModal() === m) {
      const el = key && m.el.querySelector(`[data-key="${CSS.escape(key)}"]`);
      focusEl(el || m.el.querySelector('[data-key="fi:play"]'), { silent: true, scroll: false });
    }
  }
  m.ficha = { id, D, paint };
  function silentTrailer() {
    if (closed || S.set.noTrailers || calm() || !canTrailer() || !D.info || !D.info.trailer) return;
    vt = setTimeout(() => {
      if (closed) return;
      video = document.createElement('video');
      video.muted = true; video.playsInline = true; video.disableRemotePlayback = true;
      video.addEventListener('playing', () => video && video.classList.add('on'), { once: true });
      video.addEventListener('ended', () => video && video.classList.remove('on'));
      video.src = D.info.trailer;
      art.append(video);
      video.play().catch(() => { });
    }, 1800);
  }
  m.stopVideo = () => { clearTimeout(vt); if (video) { video.pause(); video.classList.remove('on'); } };
  paint();
  infoOf(id).then(g => { D.info = g; paint(); silentTrailer(); });
  call('achievements', id).then(a => { D.ach = a; paint(); }).catch(() => { });
  call('gameFiles', id).then(f => { D.files = f; paint(); }).catch(() => { });
  sessions().then(s => { D.sess = s.filter(x => x.id === id).reverse(); if (D.sess.length) paint(); });
}
const fichaModal = () => [...S.modals].reverse().find(m => m.ficha);
const refreshFicha = () => { const m = fichaModal(); if (m) m.ficha.paint(); };
ACT.ficha = (el, d) => openFicha(d.id || d.item);
ACT.__fiplay = () => { const m = fichaModal(); m.stopVideo(); launch(m.ficha.id); };
ACT.__fifav = () => { const m = fichaModal(); toggleFav(m.ficha.id).then(refreshFicha); };
ACT.__fitags = () => openTags(fichaModal().ficha.id);
ACT.__fimenu = () => openItemMenu(fichaModal().ficha.id);
ACT.__figo = (el, d) => { closeAllModals(); S.gf = 't:' + d.v; S.gq = ''; goPage('games'); };
ACT.__finote = async () => {
  const it = byId(fichaModal().ficha.id);
  const v = await promptBox('Tu nota', it.name, it.notes || '', { placeholder: 'Por dónde vas, un truco…', ok: 'Guardar' });
  if (v === null) return;
  try { replaceItem(it, await call('saveItem', { ...it, notes: v })); refreshFicha(); } catch (e) { toast(e.message, 'err'); }
};
ACT.__fipick = async () => {
  const id = fichaModal().ficha.id, it = byId(id);
  const q = await promptBox('Buscar la ficha', 'Nombre en la tienda de Steam', it.name, { ok: 'Buscar' });
  if (!q) return;
  let apps = [];
  try { apps = await call('steamSearch', q) || []; } catch (e) { toast(e.message, 'err'); return; }
  if (!apps.length) { toast('Steam no tiene ningún juego con ese nombre', 'err'); return; }
  openMenu({
    title: '¿Cuál es?', items: apps.slice(0, 10).map(a => ({
      id: String(a.id), icon: 'games', label: a.name, run: async () => {
        try {
          replaceItem(it, await call('saveItem', { ...it, steamAppId: a.id }));
          delete INFO[id];
          const m = fichaModal();
          const g = await infoOf(id);
          if (m) { m.ficha.D.info = g; m.ficha.paint(); }
        } catch (e) { toast(e.message, 'err'); }
      },
    })),
  });
};
ACT.__fishot = (el, d) => {
  const shots = fichaModal().ficha.D.info.shots;
  let i = +d.i;
  const m = openModal({
    cls: 'viewer', html: '<img alt=""><span class="vn"></span><button class="vclose" data-f data-act="__close" data-key="vw:x" data-ha="Cerrar" aria-label="Cerrar"></button>',
    onButton(b) { if (b === 'left' || b === 'right') { show(i + (b === 'left' ? -1 : 1)); return true; } return false; },
    onClose() { const b = document.querySelector(`[data-key="fi:s:${i}"]`); if (b) focusEl(b, { silent: true }); },
  });
  m.layer.classList.add('full');
  const show = n => {
    i = (n + shots.length) % shots.length;
    const im = m.el.querySelector('img');
    im.style.backgroundImage = `url("${shots[i].thumb}")`;
    im.src = shots[i].full;
    im.alt = `Captura ${i + 1} de ${shots.length}`;
    m.el.querySelector('.vn').textContent = `${i + 1} / ${shots.length}`;
  };
  m.el.addEventListener('click', e => { if (e.target.tagName === 'IMG') show(i + (e.offsetX < e.target.clientWidth / 3 ? -1 : 1)); });
  show(i);
};
ACT.__fitrailer = () => {
  const f = fichaModal(), g = f.ficha.D.info;
  f.stopVideo();
  const m = openModal({
    cls: 'viewer', html: `<video src="${esc(g.trailer)}" poster="${esc(g.poster)}" autoplay controls></video><button class="vclose" data-f data-act="__trpause" data-key="tr:p" data-ha="Pausa" aria-label="Pausa"></button>`,
    onButton(b) { if (b === 'left' || b === 'right') { v.currentTime += b === 'left' ? -10 : 10; return true; } return false; },
    onClose() { v.pause(); v.removeAttribute('src'); v.load(); },
  });
  m.layer.classList.add('full');
  const v = m.el.querySelector('video');
  v.volume = .7;
  v.addEventListener('ended', () => m.close());
  v.addEventListener('error', () => { if (S.modals.includes(m)) { m.close(); toast('No se pudo reproducir el tráiler', 'err'); } });
};
ACT.__trpause = () => { const v = topModal().el.querySelector('video'); if (v) v.paused ? v.play() : v.pause(); };

// ---------- Colecciones ------------------------------------------------------
function openTags(id) {
  const it = byId(id);
  if (!it) return;
  const m = openModal({ cls: 'menu', html: `<div class="mhead"><div><b>Colecciones</b><span class="sub">${esc(it.name)}</span></div></div><div class="body" style="padding:0;max-height:60vh"></div>`, noFocus: true });
  const draw = key => {
    const has = new Set(it.tags || []);
    const list = [...new Set([...allTags(), 'Pendientes', 'Terminados'])];
    m.el.querySelector('.body').innerHTML = list.map(t => `<button class="mi" data-f data-act="__tagtog" data-v="${esc(t)}" data-key="tg:${esc(t)}" role="checkbox" aria-checked="${has.has(t)}" data-ha="${has.has(t) ? 'Quitar' : 'Añadir'}"><span class="cb ${has.has(t) ? 'on' : ''}">${ic('check')}</span><span>${esc(t)}</span></button>`).join('') +
      `<div class="msep"></div><button class="mi" data-f data-act="__tagnew" data-key="tg:new" data-ha="Crear">${ic('plus')}<span>Nueva colección…</span></button>`;
    focusFirst(m.el, key);
  };
  const set = async tags => {
    try { replaceItem(it, await call('setTags', id, tags)); } catch (e) { toast(e.message, 'err'); }
    refreshFicha(); softRender();
  };
  m.toggle = async t => { const cur = it.tags || []; await set(cur.includes(t) ? cur.filter(x => x !== t) : [...cur, t]); draw('tg:' + t); };
  m.add = async () => {
    const v = await promptBox('Nueva colección', 'Nombre', '', { placeholder: 'Con amigos, Para el sofá…', ok: 'Crear' });
    if (v) { await set([...(it.tags || []), v]); draw('tg:' + v); }
  };
  draw();
}
ACT.__tagtog = (el, d) => topModal().toggle(d.v);
ACT.__tagnew = () => topModal().add();

// ---------- Ruleta: «¿A qué juego?» --------------------------------------------
function openRandom() {
  const filtered = S.page === 'games' && (S.gf !== 'all' || S.gq);
  let pool = (filtered ? gamesFiltered() : games()).filter(i => !isMissing(i));
  if (pool.length < 2) { toast('Hacen falta al menos dos juegos para elegir', 'err'); return; }
  let pick = null, spin = 0;
  const m = openModal({
    cls: 'dice', html: `<h2>¿A qué juegas hoy?</h2><div class="reel"><div class="strip"></div></div><div class="dname" aria-live="polite"></div>
      <div class="acts"><button class="btn big pri" data-f data-act="__dplay" data-key="dc:play" data-ha="Jugar">${ic('play')}Jugar</button><button class="btn big glass" data-f data-act="__dagain" data-key="dc:again" data-ha="Otra vez">${ic('dice')}Otra vez</button></div>`,
  });
  const strip = m.el.querySelector('.strip'), name = m.el.querySelector('.dname');
  m.roll = () => {
    const my = ++spin;
    // Los que menos se han jugado tienen más papeletas.
    const bag = pool.filter(i => i !== pick).flatMap(i => Array(!i.lastPlayed ? 3 : Date.now() / 1000 - i.lastPlayed > 30 * 86400 ? 2 : 1).fill(i));
    pick = bag[Math.floor(Math.random() * bag.length)];
    const n = 22;
    const seq = [];
    for (let k = 0; k < n + 3; k++) {
      const no = [seq[k - 1], Math.abs(k - n) === 1 ? pick : null], ok = pool.filter(i => !no.includes(i));
      seq.push(k === n ? pick : (ok.length ? ok : pool)[Math.floor(Math.random() * (ok.length || pool.length))]);
    }
    strip.innerHTML = seq.map(i => `<div class="dc"><div class="art">${i.cover ? `<img src="${img(i.cover)}" alt="">` : genArt(i)}</div></div>`).join('');
    name.textContent = '';
    m.el.classList.remove('done');
    const step = strip.children[1].offsetLeft - strip.children[0].offsetLeft;
    const end = `translateX(${-step * n}px)`;
    const finish = () => {
      if (my !== spin || !S.modals.includes(m)) return;
      strip.style.transform = end;
      strip.children[n].classList.add('win');
      m.el.classList.add('done');
      name.textContent = pick.name;
      setBg(pick); snd('launch'); call('vibrate', 120).catch(() => { });
    };
    strip.style.transform = 'none';
    if (calm()) return finish();
    const a = strip.animate([{ transform: 'none' }, { transform: end }], { duration: 2600, easing: 'cubic-bezier(.12,.75,.12,1)', fill: 'forwards' });
    let t = 0; const tk = setInterval(() => { snd('move'); if (++t > 11) clearInterval(tk); }, 160);
    a.onfinish = () => { clearInterval(tk); a.cancel(); finish(); };
  };
  m.play = () => { if (m.el.classList.contains('done')) { const id = pick.id; m.close(); launch(id); } };
  requestAnimationFrame(m.roll);
}
ACT.random = () => openRandom();
ACT.__dplay = () => topModal().play();
ACT.__dagain = () => topModal().roll();
