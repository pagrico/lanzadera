// =========================================================================
// Actualizaciones (Ajustes › Actualizaciones)
// =========================================================================
window.__onUpdate = u => {
  const before = S.upd || {};
  S.upd = u;
  renderUpd();
  if (S.page !== 'settings' || S.setCat !== 'updates') return;
  const bar = $('#updbar');
  if (bar && before.phase === 'downloading' && u.phase === 'downloading') { // sin rehacer la página en cada paso
    bar.setAttribute('aria-valuenow', u.progress);
    bar.firstElementChild.style.width = u.progress + '%';
    $('#updpct').textContent = `Descargando… ${u.progress} %`;
  } else softRender();
};

// Aviso de arriba: solo cuando hay una versión nueva.
function renderUpd() {
  const el = $('#updp'), u = S.upd || {}; if (!el) return;
  el.hidden = !u.newer;
  if (u.newer) el.innerHTML = `${ic('download')}<span><b>${u.phase ? 'Actualizando…' : 'Actualizar'}</b><small>Versión ${esc(u.latest)}</small></span>`;
}
ACT.goUpdates = () => { S.setCat = 'updates'; goPage('settings'); };

// Las notas de GitHub: títulos, listas y párrafos, sin más formato.
function notesHTML(md) {
  const plain = s => esc(s.replace(/\[([^\]]+)\]\([^)]*\)/g, '$1').replace(/\*\*|`/g, ''));
  return (md || '').split(/\r?\n/).map(l => l.trim()).filter(Boolean).map(l =>
    /^#+ /.test(l) ? `<h4>${plain(l.replace(/^#+ /, ''))}</h4>` : /^[-*] /.test(l) ? `<p class="li">${plain(l.slice(2))}</p>` : `<p>${plain(l)}</p>`).join('');
}

function updatesHTML(group) {
  const u = S.upd || {}, busy = !!u.phase, mb = u.size ? ` · ${(u.size / 1048576).toFixed(0)} MB` : '';
  const day = u.date ? new Date(u.date).toLocaleDateString('es-ES', { day: 'numeric', month: 'long', year: 'numeric' }) : '';
  const title = u.newer ? `Lanzadera ${u.latest} está lista` : u.checkedAt ? 'Tienes la última versión' : 'Lanzadera ' + (S.st.version || '');
  const sub = u.newer ? `Tienes la ${S.st.version}${day ? ' · publicada el ' + day : ''}${mb}`
    : u.checkedAt ? `Versión ${S.st.version} · comprobado ${new Date(u.checkedAt * 1000).toLocaleString('es-ES', { weekday: 'long', hour: '2-digit', minute: '2-digit' })}` : 'Todavía no se ha comprobado si hay una versión nueva';
  const step = u.phase === 'downloading' ? `Descargando… ${u.progress} %` : u.phase === 'installing' ? 'Instalando: Lanzadera se cierra y vuelve a abrirse sola' : '';
  const main = u.newer
    ? `<button class="btn big pri" data-f data-act="__updgo" data-key="s:updgo" data-ha="Actualizar"${busy ? ' aria-disabled="true"' : ''}>${ic('download')}${busy ? 'Actualizando…' : 'Actualizar ahora'}</button>`
    : `<button class="btn big pri" data-f data-act="__updchk" data-key="s:updgo" data-ha="Buscar"${busy ? ' aria-disabled="true"' : ''}>${ic('refresh')}${busy ? 'Buscando…' : 'Buscar actualizaciones'}</button>`;
  return `<div class="sxabout upd"><div class="sxlogo">${ic(u.newer ? 'download' : u.checkedAt ? 'check' : 'refresh')}</div><div class="updt"><b>${esc(title)}</b><small>${esc(sub)}</small></div>${main}
      ${step ? `<div class="updst"><span id="updpct" role="status">${step}</span><div id="updbar" class="updbar" role="progressbar" aria-label="Descarga" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${u.progress}"><i style="width:${u.progress}%"></i></div></div>` : ''}
      ${u.error ? `<div class="updst bad" role="alert">${esc(u.error[0].toUpperCase() + u.error.slice(1))}</div>` : ''}</div>` +
    (u.notes ? group(u.newer ? 'Qué trae la versión ' + u.latest : 'Novedades de esta versión', `<div class="updn">${notesHTML(u.notes)}</div>`) : '') +
    group('Opciones',
      tglCtl('Buscar actualizaciones automáticamente', !S.set.noUpdateCheck, on => saveSettings({ noUpdateCheck: !on }), { key: 's:updauto', sub: 'Al abrir Lanzadera y dos veces al día. Solo avisa: nada se descarga ni se instala hasta que tú lo pides' }) +
      `<button class="srow" data-f data-act="__updweb" data-key="s:updweb" data-ha="Abrir"><span class="lbl"><b>Todas las versiones</b><small>Abre la página de Lanzadera en GitHub, con las novedades y la app del móvil</small></span>${ic('ext')}</button>`);
}
ACT.__updchk = () => { if (!S.upd?.phase) call('checkUpdate').catch(e => toast(e.message, 'err')); };
ACT.__updgo = async () => {
  if (S.upd?.phase) return;
  if ((S.playing || []).length && !(await confirmBox('Hay un juego abierto', 'Lanzadera se cierra y se vuelve a abrir al actualizar. El juego sigue abierto, pero su tiempo deja de contarse.', 'Actualizar'))) return;
  try { await call('installUpdate'); } catch (e) { toast(e.message, 'err'); }
};
ACT.__updweb = () => call('openURL', 'https://github.com/pagrico/lanzadera/releases');
