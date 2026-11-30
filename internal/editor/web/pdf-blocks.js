'use strict';
/* « Mise en page PDF » de l'onglet Secteur : fenêtre qui montre les pages du PDF du secteur enregistré (rendues seules
   par Typst, API GET /api/pdf-preview/{site}/{secteur}, voir internal/editor/pdf_preview_api.go) avec, en surimpression,
   le cadre de chaque bloc posé par le gabarit : titre, description, photos, liste des voies, illustrations, et la
   position de chaque voie dans la liste (repères « route »). Les cadres sont positionnés en pourcentages de la page
   (x, y, w, h en mm sur page_w_mm × page_h_mm).

   Seules les illustrations et les sauts de page se règlent ici (les photos, le titre et la liste ne bougent pas) :
   - clic : sélection (poignées aux quatre coins) ; Tab passe d'une illustration à l'autre ;
   - glisser : zones d'accroche (après une voie, à côté de la liste, page à part, pleine page, hors du PDF) qui
     aimantent ; lâcher met à jour place / route et remet le décalage à 0 ;
   - Maj (ou Alt) + glisser : décalage fin dans l'emplacement (mm, ±40, pas de 0,5) ; flèches : ±1 mm (Maj : ±5) ;
   - poignée de coin : échelle (0,25 à 1,6, pas de 0,05) ; double-clic : échelle 1 et décalage 0 ;
   - « couper ici » entre deux voies : saut de page (page_breaks) ;
   - chaque geste a son équivalent en boutons dans la barre du haut.
   Chaque action passe par l'état du formulaire (S.illustrations, S.pageBreaks, historique, enregistrement
   automatique et contrôle de conflit existants), puis l'aperçu est rechargé ; pendant un glisser, seul un cadre
   fantôme bouge (aucun rendu Typst). */

/** @typedef {{ kind: string, site?: string, sector: string, id: string, page: number, x: number, y: number, w: number, h: number }} PdfElement */
/** @typedef {{ pages: { url: string, w: number, h: number }[], elements: PdfElement[], page_w_mm: number, page_h_mm: number, truncated?: boolean, cached?: boolean, ms?: number }} PdfPreview */

const PDFB_KINDS = { title: 'Titre', desc: 'Description', photo: 'Photo', list: 'Liste des voies', illustration: 'Illustration', route: 'Voie' };
const PDFB_LEGEND = ['title', 'desc', 'photo', 'list', 'illustration'];
const PDFB_ZONES = [['list', 'À côté de la liste'], ['after', 'À la suite de la liste'], ['page', 'Page à part'], ['full', 'Pleine page'], ['none', 'Hors du PDF']];
const PDFB_PLACE_TXT = { auto: 'automatique', list: 'à côté de la liste', after: 'à la suite de la liste', page: 'page à part', full: 'pleine page', none: 'hors du PDF' };
const pdfbRound = (v, step) => Math.round(v / step) * step;
const pdfbNum = v => String(Math.round(v * 100) / 100).replace('.', ',');

/** Une illustration : texte de son emplacement actuel. */
const pdfbWhere = il => (il.route ? 'après la voie ' + il.route : PDFB_PLACE_TXT[il.place || 'auto'] || il.place);

async function pdfBlocksDialog() {
  if (!await settle('Mise en page PDF')) return;
  /** État de la fenêtre : données du dernier rendu, illustration choisie (rang dans S.illustrations), glisser en cours. */
  const M = { /** @type {PdfPreview|null} */ d: null, sel: -1, token: 0, drag: null, nudgeAt: 0, closed: false, focusSel: false };
  const prev = document.activeElement;
  const status = h('span', { class: 'pbstatus note', role: 'status' }, 'Rendu du secteur en cours…');
  const pagesBox = h('div', { class: 'pbpages' });
  const tray = h('div', { class: 'pbtray', hidden: true });
  const bar = h('div', { class: 'pbbar' });
  const dock = h('div', { class: 'pbdock', 'aria-hidden': 'true' },
    ...PDFB_ZONES.map(([z, t]) => h('div', { class: 'pbzone dockzone', 'data-zone': z }, t)));
  const top = h('div', { class: 'pbtop' }, bar, dock);
  const help = h('details', { class: 'pbhelp' }, h('summary', null, 'Comment faire'),
    h('ul', null,
      h('li', null, 'Cliquez une illustration pour la choisir, puis glissez-la : des zones apparaissent (après chaque voie, à côté de la liste, page à part, pleine page, hors du PDF) ; elle s\'aimante à la plus proche.'),
      h('li', null, 'Maj (ou Alt) + glisser : décalage fin dans son emplacement. Flèches : 1 mm (Maj : 5 mm).'),
      h('li', null, 'Poignées de coin : échelle. Double-clic : taille et position d\'origine.'),
      h('li', null, 'Survolez le début d\'une voie : « couper ici » force un saut de page avant elle.'),
      h('li', null, 'Sans souris : Tab choisit une illustration ; les boutons et listes de la barre font les mêmes réglages.'),
      h('li', null, 'Les photos, le titre et la liste ne se déplacent pas : ils ne servent que de repères.')));
  const body = h('div', { class: 'pbbody' },
    h('p', { class: 'note' }, 'Secteur enregistré, rendu seul. Les cadres pointillés sont les blocs de la mise en page ; chaque réglage est enregistré puis l\'aperçu est recalculé.'),
    help, h('p', { class: 'pblegend' }, ...PDFB_LEGEND.map(k => h('span', { class: 'pbkey' }, h('i', { class: 'pbsw pb-' + k }), PDFB_KINDS[k]))),
    top, pagesBox, tray);
  const close = () => {
    M.closed = true; M.token++;
    if (M.drag) endDrag();
    box.remove(); document.removeEventListener('keydown', onkey, true);
    if (prev && prev.focus) prev.focus();
  };
  const onkey = ev => {
    if ($('.modal.dlg:not(.pb)')) return;
    const mod = ev.ctrlKey || ev.metaKey, k = ev.key;
    if (k === 'Escape') {
      ev.preventDefault(); ev.stopPropagation();
      if (M.drag) endDrag(); else close();
    } else if (mod && !ev.altKey && (k === 'z' || k === 'Z' || k === 'y' || k === 'Y') && !isTyping(ev.target)) {
      ev.preventDefault(); ev.stopPropagation();
      stepHistory(k === 'z' || k === 'Z' ? (ev.shiftKey ? 'redo' : 'undo') : 'redo');
    }
  };
  const box = h('div', { class: 'modal dlg pb', onclick: ev => { if (ev.target === box) close(); } },
    h('div', { class: 'box wide pbbox', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Mise en page du PDF du secteur' },
      h('h2', null, 'Mise en page du PDF'), body,
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: close }, 'Fermer'))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);
  const scroller = box.firstElementChild;

  // ----- données et accès -----
  const ills = () => S.illustrations;
  const illEl = i => (M.d ? M.d.elements.find(e => e.kind === 'illustration' && e.id === String(i)) : null);
  const routeEls = () => (M.d ? M.d.elements.filter(e => e.kind === 'route') : []);
  const routeNums = () => S.routes.map(r => r.num);
  const breaks = () => pageBreakList(S.pageBreaks);
  const pageBox = k => pagesBox.children[k - 1] && pagesBox.children[k - 1].querySelector('.pbpage');
  const pct = (v, tot) => (100 * v / tot).toFixed(3) + '%';
  const frameStyle = (r, d) => ({ left: pct(r.x, d.page_w_mm), top: pct(r.y, d.page_h_mm), width: pct(r.w, d.page_w_mm), height: pct(r.h, d.page_h_mm) });

  // ----- action : état du formulaire -> enregistrement -> nouvel aperçu -----
  /** Applique mut() à l'état (un point d'historique, sauf regroupement), enregistre, recharge l'aperçu. */
  async function commit(mut, opts = {}) {
    const group = opts.group && Date.now() - M.nudgeAt < 1500;
    if (!group) pushHistory();
    M.nudgeAt = opts.group ? Date.now() : 0;
    mut();
    syncForm();
    await load();
  }
  function syncForm() {
    renderIllPanel(); updateStatus();
    el.spbreaks.value = S.pageBreaks || '';
  }
  async function stepHistory(which) {
    M.nudgeAt = 0;
    (which === 'undo' ? undo : redo)();
    if (M.sel >= ills().length) M.sel = -1;
    await load();
  }

  function setPlace(i, place, route) {
    return commit(() => { const il = ills()[i]; il.place = place; il.route = route || ''; il.ox = 0; il.oy = 0; });
  }
  function setScale(i, v) {
    const s = clampNum(pdfbRound(v, 0.05), 0.25, 1.6, 1);
    return commit(() => { ills()[i].scale = s; }, { group: true });
  }
  function nudge(i, dx, dy) {
    return commit(() => {
      const il = ills()[i];
      il.ox = clampNum(pdfbRound((il.ox || 0) + dx, 0.5), -40, 40, 0); il.oy = clampNum(pdfbRound((il.oy || 0) + dy, 0.5), -40, 40, 0);
    }, { group: true });
  }
  function setOffset(i, x, y) {
    return commit(() => { ills()[i].ox = clampNum(pdfbRound(x, 0.5), -40, 40, 0); ills()[i].oy = clampNum(pdfbRound(y, 0.5), -40, 40, 0); });
  }
  function resetIll(i) { return commit(() => { const il = ills()[i]; il.scale = 1; il.ox = 0; il.oy = 0; }); }
  function toggleBreak(num) {
    return commit(() => {
      const l = breaks(), at = l.indexOf(num);
      if (at < 0) l.push(num); else l.splice(at, 1);
      const rank = n => { const r = routeNums().indexOf(n); return r < 0 ? 1e9 : r; };
      S.pageBreaks = l.sort((a, b) => rank(a) - rank(b)).join(', ');
    });
  }

  // ----- chargement de l'aperçu -----
  async function load() {
    const tok = ++M.token;
    pagesBox.classList.add('loading'); pagesBox.setAttribute('aria-busy', 'true');
    status.textContent = 'Enregistrement…';
    const done = () => { pagesBox.classList.remove('loading'); pagesBox.removeAttribute('aria-busy'); };
    if (!await AS.flush()) {
      if (tok !== M.token || M.closed) return;
      done();
      status.textContent = 'Pas enregistré : ' + (AS.reason() || 'voir le bandeau') + '. L\'aperçu n\'est pas à jour.';
      status.classList.add('warn');
      if (M.d) renderBar();
      return;
    }
    status.classList.remove('warn');
    status.textContent = 'Rendu du secteur en cours…';
    /** @type {PdfPreview} */
    let d;
    try { d = await api('/api/pdf-preview/' + enc(site) + '/' + enc(slug)); } catch (e) {
      if (tok !== M.token || M.closed) return;
      done();
      status.textContent = 'Aperçu impossible : ' + e.message; status.classList.add('warn');
      return;
    }
    if (tok !== M.token || M.closed) return;
    M.d = d;
    const keep = scroller.scrollTop;
    render();
    scroller.scrollTop = keep;
    done();
    status.textContent = d.pages.length + ' page' + (d.pages.length > 1 ? 's' : '') + ' · ' + (d.ms || 0) + ' ms' + (d.cached ? ' · en cache' : '') + (d.truncated ? ' · seules les premières pages sont montrées' : '');
    if (M.focusSel) { M.focusSel = false; const f = pagesBox.querySelector('.pbel.sel'); if (f) f.focus({ preventScroll: true }); }
  }

  // ----- dessin -----
  function render() {
    const d = M.d;
    pagesBox.replaceChildren(...d.pages.map((_, i) => pageFigure(d, i)));
    renderTray(); renderBar();
  }

  function pageFigure(d, i) {
    const pg = d.pages[i];
    const pbox = h('div', { class: 'pbpage', 'data-page': i + 1, style: { aspectRatio: pg.w + ' / ' + pg.h }, onpointerdown: ev => { if (ev.target === pbox || ev.target.tagName === 'IMG') selectIll(-1); } },
      h('img', { src: pg.url, alt: 'Page ' + (i + 1) + ' du PDF', width: pg.w, height: pg.h, draggable: false }));
    const here = d.elements.filter(x => x.page === i + 1);
    // blocs fixes : survol informatif seulement
    for (const e of here.filter(x => x.kind !== 'illustration' && x.kind !== 'route')) {
      pbox.append(h('div', { class: 'pbel pb-' + e.kind, title: PDFB_KINDS[e.kind] + (e.kind === 'photo' ? ' « ' + e.id + ' »' : '') + ' : ' + Math.round(e.w) + ' × ' + Math.round(e.h) + ' mm (ne se déplace pas)', style: frameStyle(e, d) },
        h('span', { class: 'pbtag' }, PDFB_KINDS[e.kind] + (e.kind === 'photo' ? ' ' + e.id : ''))));
    }
    // voies : bouton « couper ici » au début de chacune (sauf la première de la liste)
    const first = routeNums()[0], cuts = breaks();
    for (const e of here.filter(x => x.kind === 'route')) {
      const on = cuts.includes(e.id);
      pbox.append(h('div', { class: 'pbroute', title: 'Voie ' + e.id, 'data-route': e.id, style: frameStyle(e, d) },
        e.id === first ? null : h('button', { class: 'pbcut' + (on ? ' on' : ''), type: 'button', tabindex: -1, 'data-cut': e.id,
          title: on ? 'Retirer le saut de page avant la voie ' + e.id : 'Forcer un saut de page avant la voie ' + e.id,
          onclick: () => toggleBreak(e.id) }, on ? '✂ retirer la coupure' : '✂ couper ici')));
    }
    for (const e of here.filter(x => x.kind === 'illustration')) pbox.append(illFrame(d, e));
    return h('figure', { class: 'pbfig' }, pbox, h('figcaption', { class: 'note' }, 'Page ' + (i + 1) + ' / ' + d.pages.length));
  }

  const handles = (i, e) => ['nw', 'ne', 'sw', 'se'].map(c => h('span', { class: 'pbh pbh-' + c, 'data-h': c, title: 'Échelle : glisser (double-clic : taille d\'origine)', onpointerdown: ev => scaleDown(ev, i, e) }));

  function illFrame(d, e) {
    const i = +e.id, il = ills()[i];
    if (!il) return h('span');
    const sel = i === M.sel;
    const f = h('div', { class: 'pbel pb-illustration pbill' + (sel ? ' sel' : ''), tabindex: 0, role: 'button', 'data-ill': i,
      'aria-label': 'Illustration ' + (i + 1) + ', ' + pdfbWhere(il) + (il.scale && il.scale !== 1 ? ', échelle ' + pdfbNum(il.scale) : ''),
      'aria-pressed': sel ? 'true' : 'false',
      title: 'Illustration ' + (i + 1) + ' : ' + Math.round(e.w) + ' × ' + Math.round(e.h) + ' mm. Glisser pour la placer ; Maj + glisser : décalage fin ; double-clic : taille d\'origine.',
      style: frameStyle(e, d),
      onpointerdown: ev => illDown(ev, i), ondblclick: () => resetIll(i),
      onfocus: () => { if (M.sel !== i) selectIll(i); },
      onkeydown: ev => illKey(ev, i),
      oncontextmenu: ev => { ev.preventDefault(); selectIll(i); const s = bar.querySelector('select, button'); if (s) s.focus(); } },
    h('span', { class: 'pbtag' }, 'Illustration ' + (i + 1)));
    if (sel) f.append(...handles(i, e));
    return f;
  }

  /** Illustrations sans cadre sur une page (hors du PDF, ou sans place) : à glisser ou à régler avec la barre. */
  function renderTray() {
    const out = ills().map((il, i) => [il, i]).filter(([, i]) => !illEl(i));
    tray.hidden = !out.length;
    tray.replaceChildren(...(out.length ? [h('strong', null, 'Hors des pages : ')] : []), ...out.map(([il, i]) =>
      h('button', { class: 'pbchip' + (i === M.sel ? ' sel' : ''), type: 'button', 'data-ill': i, 'aria-pressed': i === M.sel ? 'true' : 'false',
        title: 'Illustration ' + (i + 1) + ' (' + pdfbWhere(il) + ') : cliquer pour la choisir, glisser sur une zone pour la placer',
        onpointerdown: ev => illDown(ev, i), onclick: () => selectIll(i) },
      h('img', { src: il.url, alt: '' }), 'Illustration ' + (i + 1) + ' · ' + pdfbWhere(il))));
  }

  function renderBar() {
    const i = M.sel, il = i >= 0 ? ills()[i] : null;
    const btn = (label, fn, title, cls) => h('button', { class: 'btn sm ' + cls, type: 'button', title, onclick: fn }, label);
    const undoRedo = h('span', { class: 'pbundo' },
      btn('Annuler', () => stepHistory('undo'), 'Annuler le dernier réglage (Ctrl+Z)', 'f-pb-undo'), btn('Rétablir', () => stepHistory('redo'), 'Rétablir (Ctrl+Maj+Z)', 'f-pb-redo'));
    const cutSel = h('select', { 'aria-label': 'Saut de page avant la voie…', class: 'f-pb-cut', onchange: ev => { const v = ev.target.value; ev.target.value = ''; if (v) toggleBreak(v); } },
      h('option', { value: '' }, 'Saut de page avant la voie…'),
      ...S.routes.slice(1).map(r => h('option', { value: r.num }, (breaks().includes(r.num) ? '✂ retirer : ' : '') + 'voie ' + r.num + (r.name ? ' – ' + r.name : ''))));
    const cuts = breaks().length ? h('span', { class: 'note' }, 'Sauts de page avant : ' + breaks().join(', ')) : null;
    if (!il) {
      bar.replaceChildren(h('span', { class: 'note' }, 'Choisissez une illustration (clic ou Tab) pour la placer.'), cutSel, ...(cuts ? [cuts] : []), undoRedo, status);
      return;
    }
    const afterSel = h('select', { 'aria-label': 'Placer après la voie…', class: 'f-pb-after', onchange: ev => { const v = ev.target.value; ev.target.value = ''; if (v) setPlace(i, 'after', v); } },
      h('option', { value: '' }, 'Placer après la voie…'),
      ...S.routes.map(r => h('option', { value: r.num }, 'voie ' + r.num + (r.name ? ' – ' + r.name : ''))));
    bar.replaceChildren(
      h('strong', { class: 'pbsel' }, 'Illustration ' + (i + 1)), h('span', { class: 'note f-pb-where' }, pdfbWhere(il) + (il.scale && il.scale !== 1 ? ' · échelle ' + pdfbNum(il.scale) : '') + (il.ox || il.oy ? ' · décalage ' + pdfbNum(il.ox || 0) + ' ; ' + pdfbNum(il.oy || 0) + ' mm' : '')),
      afterSel,
      btn('À côté de la liste', () => setPlace(i, 'list'), 'Placer à côté de la liste des voies', 'f-pb-list'),
      btn('Page à part', () => setPlace(i, 'page'), 'Une page d\'illustrations', 'f-pb-page'),
      btn('Pleine page', () => setPlace(i, 'full'), 'Seule sur sa page, la plus grande possible', 'f-pb-full'),
      btn('Hors du PDF', () => setPlace(i, 'none'), 'Ne pas mettre cette illustration dans le PDF', 'f-pb-none'),
      btn('Automatique', () => setPlace(i, 'auto'), 'Laisser la mise en page choisir', 'f-pb-auto'),
      h('span', { class: 'pbscale' }, btn('−', () => setScale(i, (il.scale || 1) - 0.05), 'Réduire de 0,05', 'f-pb-smaller'), btn('+', () => setScale(i, (il.scale || 1) + 0.05), 'Agrandir de 0,05', 'f-pb-bigger')),
      btn('Taille d\'origine', () => resetIll(i), 'Échelle 1, décalage 0', 'f-pb-reset'),
      cutSel, ...(cuts ? [cuts] : []), undoRedo, status);
  }

  function selectIll(i) {
    if (M.sel === i) return;
    M.sel = i;
    for (const f of pagesBox.querySelectorAll('.pbill')) {
      const on = +f.dataset.ill === i;
      f.classList.toggle('sel', on); f.setAttribute('aria-pressed', on ? 'true' : 'false');
      f.querySelectorAll('.pbh').forEach(x => x.remove());
      if (on) f.append(...handles(i, illEl(i)));
    }
    for (const c of tray.querySelectorAll('.pbchip')) c.classList.toggle('sel', +c.dataset.ill === i);
    renderBar();
  }

  function illKey(ev, i) {
    const step = ev.shiftKey ? 5 : 1;
    const d = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[ev.key];
    if (d && !ev.ctrlKey && !ev.metaKey && !ev.altKey) { ev.preventDefault(); M.focusSel = true; nudge(i, d[0], d[1]); }
    else if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); selectIll(i); }
    else if (ev.key === 'ContextMenu' || (ev.key === 'F10' && ev.shiftKey)) { ev.preventDefault(); const s = bar.querySelector('select, button'); if (s) s.focus(); }
  }

  // ----- glisser une illustration -----
  const mmOf = (ev, pbox) => { const r = pbox.getBoundingClientRect(); return [(ev.clientX - r.left) / r.width * M.d.page_w_mm, (ev.clientY - r.top) / r.height * M.d.page_h_mm]; };
  const inRect = (ev, r) => ev.clientX >= r.left && ev.clientX <= r.right && ev.clientY >= r.top && ev.clientY <= r.bottom;

  function illDown(ev, i) {
    if (ev.button !== 0 || ev.target.closest('.pbh') || M.drag) return;
    selectIll(i);
    const e = illEl(i), il = ills()[i];
    M.drag = { i, e, x0: ev.clientX, y0: ev.clientY, ox0: il.ox || 0, oy0: il.oy || 0, started: false, target: null, ghost: null, id: ev.pointerId };
    ev.preventDefault();
    document.addEventListener('pointermove', dragMove);
    document.addEventListener('pointerup', dragUp);
    document.addEventListener('pointercancel', endDrag);
  }

  function startDrag(drag) {
    drag.started = true;
    const il = ills()[drag.i];
    drag.w = drag.e ? drag.e.w : 60; drag.h = drag.e ? drag.e.h : 60 * (il.h || 1) / (il.w || 1);
    drag.ghost = h('div', { class: 'pbghost' }, h('span', { class: 'pbtag' }));
    // point saisi, en mm, relatif à l'angle du cadre (centre pour une illustration hors page)
    const pb = drag.e && pageBox(drag.e.page);
    if (pb) { const [mx, my] = mmOf({ clientX: drag.x0, clientY: drag.y0 }, pb); drag.gx = mx - drag.e.x; drag.gy = my - drag.e.y; } else { drag.gx = drag.w / 2; drag.gy = drag.h / 2; }
    // zones d'accroche : une barre au bas de chaque voie, la liste, le bandeau ; visibles pendant tout le glisser
    const d = M.d;
    for (const r of routeEls()) {
      const pb2 = pageBox(r.page);
      if (pb2) pb2.append(h('div', { class: 'pbzone routezone', 'data-after': r.id, style: { left: pct(r.x, d.page_w_mm), top: pct(r.y + r.h, d.page_h_mm), width: pct(r.w, d.page_w_mm) } }, h('span', null, 'après la voie ' + r.id)));
    }
    for (const l of d.elements.filter(x => x.kind === 'list')) {
      const pb2 = pageBox(l.page);
      if (pb2) pb2.append(h('div', { class: 'pbzone listzone', 'data-page': l.page, style: frameStyle(l, d) }, h('span', null, 'à côté de la liste')));
    }
    top.classList.add('dragging'); pagesBox.classList.add('dragging'); box.classList.add('pbdragging');
    // défilement automatique près des bords de la fenêtre (cible sur une autre page)
    drag.timer = setInterval(() => {
      const r = scroller.getBoundingClientRect(), y = drag.last ? drag.last.clientY : -1e9, edge = 48;
      const v = y < r.top + edge + 70 && y > r.top - 40 ? -Math.ceil((r.top + edge + 70 - y) / 6) : y > r.bottom - edge && y < r.bottom + 40 ? Math.ceil((y - (r.bottom - edge)) / 6) : 0;
      if (v) { scroller.scrollTop += v; dragMove(drag.last); }
    }, 30);
    if (drag.e) { const f = pagesBox.querySelector('.pbill[data-ill="' + drag.i + '"]'); if (f) f.classList.add('lifted'); }
  }

  function dragMove(ev) {
    const g = M.drag;
    if (!g || ev.pointerId !== g.id) return;
    if (!g.started) { if (Math.hypot(ev.clientX - g.x0, ev.clientY - g.y0) < 4) return; startDrag(g); }
    ev.preventDefault();
    g.last = { clientX: ev.clientX, clientY: ev.clientY, altKey: ev.altKey, shiftKey: ev.shiftKey, pointerId: ev.pointerId, preventDefault() {} };
    const d = M.d;
    const fine = !!(g.e && (ev.altKey || ev.shiftKey));
    g.target = null;
    for (const z of pagesBox.querySelectorAll('.routezone, .listzone')) z.classList.remove('on');
    for (const z of dock.children) z.classList.remove('on');
    const ghost = g.ghost, tag = ghost.firstChild;
    if (fine) {
      const pb = pageBox(g.e.page), r = pb.getBoundingClientRect(), k = d.page_w_mm / r.width;
      const nx = clampNum(pdfbRound(g.ox0 + (ev.clientX - g.x0) * k, 0.5), -40, 40, 0), ny = clampNum(pdfbRound(g.oy0 + (ev.clientY - g.y0) * k, 0.5), -40, 40, 0);
      g.target = { fine: true, x: nx, y: ny };
      place(pb, g.e.x + nx - g.ox0, g.e.y + ny - g.oy0, 'fine');
      tag.textContent = 'décalage ' + pdfbNum(nx) + ' ; ' + pdfbNum(ny) + ' mm';
      return;
    }
    // zone du bandeau sous le pointeur ?
    for (const z of dock.children) {
      if (inRect(ev, z.getBoundingClientRect())) { z.classList.add('on'); g.target = { place: z.dataset.zone, route: '' }; ghost.remove(); return; }
    }
    const pb = [...pagesBox.querySelectorAll('.pbpage')].find(p => inRect(ev, p.getBoundingClientRect()));
    if (!pb) { ghost.remove(); return; }
    const pageNo = +pb.dataset.page, [mx, my] = mmOf(ev, pb);
    // 1. bas d'une voie (à 5 mm près, dans sa colonne) ; 2. à défaut, la liste
    let best = null;
    for (const r of routeEls()) {
      if (r.page !== pageNo || mx < r.x - 3 || mx > r.x + r.w + 3) continue;
      const dist = Math.abs(my - (r.y + r.h));
      if (dist <= 5 && (!best || dist < best.dist)) best = { r, dist };
    }
    if (best) {
      const r = best.r;
      g.target = { place: 'after', route: r.id };
      for (const z of pb.querySelectorAll('.routezone')) if (z.dataset.after === r.id) z.classList.add('on');
      place(pb, r.x + (r.w - g.w) / 2, r.y + r.h - g.h / 2, 'snap');
      tag.textContent = 'après la voie ' + r.id;
      return;
    }
    const l = d.elements.find(x => x.kind === 'list' && x.page === pageNo && mx >= x.x && mx <= x.x + x.w && my >= x.y && my <= x.y + x.h);
    if (l) {
      g.target = { place: 'list', route: '' };
      for (const z of pb.querySelectorAll('.listzone')) z.classList.add('on');
      place(pb, l.x + l.w - g.w, l.y, 'snap');
      tag.textContent = 'à côté de la liste';
      return;
    }
    place(pb, mx - g.gx, my - g.gy, 'free');
    tag.textContent = 'glissez sur une zone';
  }

  /** Cadre fantôme à (x, y) mm sur la page pb. */
  function place(pb, x, y, kind) {
    const g = M.drag;
    if (g.ghost.parentNode !== pb) pb.append(g.ghost);
    g.ghost.className = 'pbghost ' + kind;
    Object.assign(g.ghost.style, frameStyle({ x, y, w: g.w, h: g.h }, M.d));
  }

  /** Fin (ou abandon) du glisser : retire écouteurs, fantôme et zones ; renvoie le glisser terminé. */
  function endDrag() {
    document.removeEventListener('pointermove', dragMove);
    document.removeEventListener('pointerup', dragUp);
    document.removeEventListener('pointercancel', endDrag);
    const g = M.drag; M.drag = null;
    if (g && g.timer) clearInterval(g.timer);
    if (g && g.ghost) g.ghost.remove();
    box.classList.remove('pbdragging');
    for (const z of pagesBox.querySelectorAll('.routezone, .listzone')) z.remove();
    for (const z of dock.children) z.classList.remove('on');
    top.classList.remove('dragging'); pagesBox.classList.remove('dragging');
    for (const f of pagesBox.querySelectorAll('.lifted')) f.classList.remove('lifted');
    return g;
  }

  function dragUp(ev) {
    const g = M.drag;
    if (!g || ev.pointerId !== g.id) return;
    endDrag();
    const t = g.target;
    if (!g.started || !t) return;
    M.focusSel = true;
    if (t.fine) { if (t.x !== g.ox0 || t.y !== g.oy0) setOffset(g.i, t.x, t.y); } else setPlace(g.i, t.place, t.route);
  }

  // ----- échelle par une poignée de coin -----
  function scaleDown(ev, i, e) {
    if (ev.button !== 0 || !e) return;
    ev.preventDefault(); ev.stopPropagation();
    const f = ev.target.closest('.pbill'), r = f.getBoundingClientRect();
    const cx = r.left + r.width / 2, cy = r.top + r.height / 2, r0 = Math.hypot(ev.clientX - cx, ev.clientY - cy) || 1;
    const s0 = ills()[i].scale || 1, id = ev.pointerId, d = M.d;
    let s = s0;
    const tag = f.querySelector('.pbtag');
    const off = () => { document.removeEventListener('pointermove', move); document.removeEventListener('pointerup', up); document.removeEventListener('pointercancel', stop); };
    const move = mv => {
      if (mv.pointerId !== id) return;
      s = clampNum(pdfbRound(s0 * Math.hypot(mv.clientX - cx, mv.clientY - cy) / r0, 0.05), 0.25, 1.6, 1);
      const k = s / s0, w = e.w * k, hh = e.h * k;
      Object.assign(f.style, frameStyle({ x: e.x + e.w / 2 - w / 2, y: e.y + e.h / 2 - hh / 2, w, h: hh }, d));
      tag.textContent = 'échelle ' + pdfbNum(s);
    };
    const up = mv => {
      if (mv.pointerId !== id) return;
      off();
      if (s !== s0) { M.focusSel = true; commit(() => { ills()[i].scale = s; }); }
    };
    const stop = () => { off(); Object.assign(f.style, frameStyle(e, d)); tag.textContent = 'Illustration ' + (i + 1); };
    document.addEventListener('pointermove', move); document.addEventListener('pointerup', up); document.addEventListener('pointercancel', stop);
  }

  renderBar();
  await load();
}
