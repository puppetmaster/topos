'use strict';
/* « Mise en page PDF » de l'onglet Secteur : fenêtre qui montre les pages du PDF du secteur enregistré (rendues seules
   par Typst, API GET /api/pdf-preview/{site}/{secteur}, voir internal/editor/pdf_preview_api.go) avec, en surimpression,
   le cadre de chaque bloc posé par le gabarit : titre, description, photos, liste des voies, illustrations, et la
   position de chaque voie dans la liste (repères « route »). Les cadres sont positionnés en pourcentages de la page
   (x, y, w, h en mm sur page_w_mm × page_h_mm).

   Seules les illustrations et les sauts de page se règlent ici (les photos, le titre et la liste ne bougent pas).
   Une illustration a trois réglages, les mêmes mots que les images des pages (illControls, aussi dans le panneau
   Illustrations) ; le gabarit choisit la disposition qui tient (voir topo.typ) :
   - où : avec les voies, page à part, hors du PDF. Glisser l'illustration sur la liste ou sur une zone du bandeau ;
   - taille : petite, moyenne (une colonne, le défaut), grande (habillée par les voies) ; au pour cent près :
     curseur, poignées de coin ou flèches ← → (5 %) ;
   - côté : à gauche ou à droite des voies.
   - « couper ici » entre deux voies : saut de page (page_breaks).
   Chaque action passe par l'état du formulaire (S.illustrations, S.pageBreaks, historique, enregistrement
   automatique et contrôle de conflit existants), puis l'aperçu est rechargé ; pendant un glisser, seul un cadre
   fantôme bouge (aucun rendu Typst). */

/** @typedef {{ kind: string, site?: string, sector: string, id: string, page: number, x: number, y: number, w: number, h: number }} PdfElement */
/** @typedef {{ pages: { url: string, w: number, h: number }[], elements: PdfElement[], page_w_mm: number, page_h_mm: number, truncated?: boolean, cached?: boolean, ms?: number }} PdfPreview */

const PDFB_KINDS = { title: 'Titre', desc: 'Description', photo: 'Photo', list: 'Liste des voies', illustration: 'Illustration', route: 'Voie' };
const PDFB_LEGEND = ['title', 'desc', 'photo', 'list', 'illustration'];
const PDFB_ZONES = [['auto', 'Avec les voies'], ['page', 'Page à part'], ['none', 'Hors du PDF']];
const PDFB_PLACE_TXT = { auto: 'avec les voies', page: 'page à part', none: 'hors du PDF' };

// ----- réglages d'une illustration : mêmes mots que les images des pages (taille, côté), et où -----
// Tailles : largeur voulue en % de la page (0 : une colonne de la liste) ; une autre largeur est « personnalisée ».
// Grande dépasse une colonne : les voies l'habillent (topo.typ, wrap).
const ILL_SIZES = [['small', 'Petite', 25], ['medium', 'Moyenne', 0], ['large', 'Grande', 60]];
const ILL_SIDES = [['left', 'À gauche'], ['right', 'À droite']];
const illSize = il => { const w = il.width || 0; if (illIsCol(w)) return 'medium'; const s = ILL_SIZES.find(x => x[2] === w); return s ? s[0] : ''; };
const illSizeTxt = il => { const s = ILL_SIZES.find(x => x[0] === illSize(il)); return s ? String(s[1]).toLowerCase() : 'personnalisée (' + il.width + ' %)'; };
function illSeg(cls, label, opts, cur, on) {
  return h('div', { class: 'seg illseg ' + cls, role: 'group', 'aria-label': label },
    opts.map(([v, l]) => h('button', { type: 'button', class: 'btn sm', 'data-v': v, 'aria-pressed': String(cur === v), onclick: () => { if (cur !== v) on(v); } }, l)));
}
/** Largeur précise (% de la page) : curseur, valeur au lâcher ; « colonne » pour la largeur d'une colonne (défaut). */
function illWidthRange(il, n, on) {
  const txt = w => (illIsCol(w) ? 'colonne' : w + ' %');
  const out = h('output', { class: 'f-ill-wv' }, txt(il.width || 0));
  return h('label', { class: 'illwidth' },
    h('input', { type: 'range', class: 'f-ill-width', min: ILL_W_MIN, max: ILL_W_MAX, step: 1, value: illWidthPct(il), 'aria-label': 'Largeur de l\'illustration ' + n + ', en % de la page',
      oninput: ev => { out.textContent = txt(+ev.target.value); },
      onchange: ev => { const w = pdfbW(+ev.target.value); if (w !== (il.width || ILL_W_COL)) on(illIsCol(w) ? 0 : w); } }), out);
}
/** Les trois réglages de l'illustration il (rang n, à partir de 1) ; set(mut) applique mut (historique et enregistrement : l'appelant). */
function illControls(il, n, set) {
  const auto = (il.place || 'auto') === 'auto';
  const row = (lab, ...kids) => h('div', { class: 'illrow' }, h('span', { class: 'illlab' }, lab), ...kids);
  const out = [row('Où', illSeg('f-ill-where', 'Où, dans le PDF, l\'illustration ' + n, PDFB_ZONES, il.place || 'auto',
    v => set(() => { il.place = v; if (v !== 'auto') il.route = ''; })))];
  if (!auto) return out;
  const size = illSize(il);
  out.push(row('Taille', illSeg('f-ill-size', 'Taille de l\'illustration ' + n, ILL_SIZES.map(([v, l]) => [v, l]), size,
    v => set(() => { il.width = ILL_SIZES.find(x => x[0] === v)[2]; })),
  illWidthRange(il, n, w => set(() => { il.width = w; }))));
  out.push(row('Côté', illSeg('f-ill-side', 'Côté de l\'illustration ' + n + ' par rapport aux voies', ILL_SIDES, il.side === 'left' ? 'left' : 'right',
    v => set(() => { il.side = v; }))));
  // ancien réglage « après la voie N » (YAML route) : gardé, mais suivi seulement dans une colonne de la liste
  if (il.route) {
    out.push(h('p', { class: 'note f-ill-route' }, 'Placée après la voie ' + il.route + ' (ancien réglage) : suivi seulement si l\'image tient dans une colonne. ',
      h('button', { type: 'button', class: 'btn sm f-ill-unroute', onclick: () => set(() => { il.route = ''; }) }, 'Retirer')));
  }
  return out;
}
const pdfbW = v => clampNum(Math.round(v), ILL_W_MIN, ILL_W_MAX, ILL_W_COL);

const PDFB_GOT_TXT = { page: 'en page d\'illustrations' };
/** Emplacement voulu d'une illustration déplacée (want du repère « displaced » : list | route). */
const pdfbWantTxt = (want, il) => (want === 'route' ? 'après la voie ' + il.route : 'avec la liste');

/** Une illustration : texte de son emplacement actuel. */
const pdfbWhere = il => (PDFB_PLACE_TXT[il.place || 'auto'] || il.place) + ((il.place || 'auto') === 'auto' ? ' · ' + illSizeTxt(il) + ' · ' + (il.side === 'left' ? 'à gauche' : 'à droite') : '');

// ----- aperçu du PDF dans le groupe PDF de l'onglet Secteur -----
// Les pages du secteur enregistré (même rendu que la fenêtre, mis en cache par le serveur) en petites images, dans un
// bouton qui ouvre « Mise en page PDF », et sous elles les illustrations déplacées faute de place. Recalculé après
// chaque enregistrement (avec un délai), seulement quand l'onglet Secteur est ouvert ; sinon à son ouverture.
const PT = { timer: 0, token: 0, stale: true, d: null, err: '', busy: false };
const PT_MAX = 4; // pages montrées

function pdfThumbSchedule(ms = 1200) {
  PT.stale = true;
  clearTimeout(PT.timer);
  if (!el.pdfThumb || S.tab !== 'sector') return; // recalculé à l'ouverture de l'onglet
  if (!PT.busy) { PT.busy = true; renderPdfThumb(); } // l'image affichée n'est plus à jour : grisée jusqu'au nouveau rendu
  PT.timer = setTimeout(pdfThumbLoad, ms);
}

async function pdfThumbLoad() {
  if (!PT.stale || !el.pdfThumb) return;
  if (AS.hasUnsaved() || S.sending) { PT.timer = setTimeout(pdfThumbLoad, 1500); return; } // l'aperçu montre le secteur enregistré
  const tok = ++PT.token;
  PT.stale = false; PT.busy = true; renderPdfThumb();
  try {
    const d = await api('/api/pdf-preview/' + enc(site) + '/' + enc(slug));
    if (tok !== PT.token) return;
    PT.d = d; PT.err = '';
  } catch (e) {
    if (tok !== PT.token) return;
    PT.err = e.message;
    if (e.status === 429) { PT.stale = true; PT.timer = setTimeout(pdfThumbLoad, 2500); } // trop de demandes : on réessaie
  }
  PT.busy = false; renderPdfThumb();
  syncIllMoved(); // « ne tient pas avec la liste » sous chaque illustration déplacée
}

// disposition voulue que la mise en page n'a pas pu suivre (repère « layout » du gabarit) : une ligne
const PDF_LAYOUT_TXT = { above: 'Photo dessus', left: 'Photo à gauche', right: 'Photo à droite' };
function pdfLayoutNotes(list) {
  return (list || []).map(e => h('div', { class: 'banner warn pthwarn pthlayout', role: 'status' },
    h('p', null, '« ' + (PDF_LAYOUT_TXT[e.want] || e.want) + ' » ne tient pas : la photo y serait trop petite. ' +
      (e.got === 'above' ? 'Elle est au-dessus de la liste.' : 'Elle est seule sur sa page, la liste sur la suivante.'))));
}

// illustrations déplacées faute de place (repères « displaced » du gabarit) : une ligne chacune
function pdfMovedNotes(list) {
  const ok = (list || []).filter(e => S.illustrations[+e.id]);
  if (!ok.length) return [];
  return [h('div', { class: 'banner warn pthwarn', role: 'status' },
    ...ok.map(e => h('p', null, 'Illustration ' + (+e.id + 1) + ' : voulue ' + pdfbWantTxt(e.want, S.illustrations[+e.id]) + ', posée ' + (PDFB_GOT_TXT[e.got] || e.got) + '. ')),
    h('p', { class: 'note' }, 'Pour la ramener avec la liste : réduisez sa largeur, choisissez « Deux pages », ou ajoutez un saut de page.'))];
}

function renderPdfThumb() {
  if (!el.pdfThumb) return;
  const d = PT.d;
  const pages = d ? d.pages.slice(0, PT_MAX) : [];
  const more = d && d.pages.length > PT_MAX ? h('span', { class: 'pthmore' }, '+' + (d.pages.length - PT_MAX)) : null;
  const label = PT.busy && !d ? 'Aperçu du PDF en cours…' : PT.err ? 'Aperçu impossible : ' + PT.err
    : d ? plural(d.pages.length, 'page', 'pages') + ' — cliquer pour ajuster' : 'Mise en page PDF…';
  el.pdfThumb.replaceChildren(
    h('button', { type: 'button', class: 'pthumb' + (PT.busy ? ' busy' : ''), id: 'f-pdfblocks', 'aria-busy': PT.busy ? 'true' : null, onclick: () => pdfBlocksDialog(),
      title: 'Voir les pages du PDF de ce secteur et y ajuster la mise en page à la souris (illustrations, sauts de page)' },
    pages.length ? h('span', { class: 'pthpages' }, ...pages.map((p, i) => h('img', { src: p.url, alt: 'Page ' + (i + 1) + ' du PDF', width: p.w, height: p.h, draggable: false })), more) : null,
    h('span', { class: 'pthlabel' }, label)),
    ...pdfLayoutNotes(d && !PT.busy && d.layout), ...pdfMovedNotes(d && d.displaced));
}

// sel : rang de l'illustration à choisir à l'ouverture (bouton « Placer dans l'aperçu » du panneau Illustrations)
async function pdfBlocksDialog(sel) {
  if (!await settle('Mise en page PDF')) return;
  /** État de la fenêtre : données du dernier rendu, illustration choisie (rang dans S.illustrations), glisser en cours. */
  const pre = Number.isInteger(sel) && sel >= 0 && sel < S.illustrations.length ? sel : -1;
  const M = { /** @type {PdfPreview|null} */ d: null, sel: pre, token: 0, drag: null, nudgeAt: 0, closed: false, focusSel: pre >= 0, reveal: pre >= 0 };
  const prev = document.activeElement;
  const status = h('span', { class: 'pbstatus note', role: 'status' }, 'Rendu du secteur en cours…');
  const pagesBox = h('div', { class: 'pbpages' });
  const tray = h('div', { class: 'pbtray', hidden: true });
  const moved = h('div', { class: 'banner warn pbmoved', role: 'status', hidden: true });
  const layoutNote = h('div', { class: 'pblayoutnote' });
  // photos dans le PDF (pdf_photos, pdf_side) : mêmes réglages que le groupe PDF de l'onglet Secteur
  const photoRow = h('div', { class: 'pbphotos' });
  const renderPhotoRow = () => photoRow.replaceChildren(...pdfLayoutControls(mut => commit(mut), 'pb-', false));
  const bar = h('div', { class: 'pbbar' });
  const dock = h('div', { class: 'pbdock', 'aria-hidden': 'true' },
    ...PDFB_ZONES.map(([z, t]) => h('div', { class: 'pbzone dockzone', 'data-zone': z }, t)));
  const top = h('div', { class: 'pbtop' }, bar, dock);
  const help = h('details', { class: 'pbhelp' }, h('summary', null, 'Comment faire'),
    h('ul', null,
      h('li', null, 'Cliquez une illustration pour la choisir : la barre du haut règle où elle va, sa taille et son côté. Glissez-la sur la liste, ou sur « Page à part » / « Hors du PDF » en haut.'),
      h('li', null, 'Petite ou moyenne, elle se pose dans une colonne de la liste ; grande, les voies l\'habillent. Le PDF la place là où elle tient ; réduisez-la pour la rapprocher de la liste. Réglage fin : poignées de coin ou flèches ← →.'),
      h('li', null, 'Survolez le début d\'une voie : « couper ici » force un saut de page avant elle.'),
      h('li', null, 'Sans souris : Tab choisit une illustration ; les boutons et listes de la barre font les mêmes réglages.'),
      h('li', null, 'Les photos, le titre et la liste ne se déplacent pas : ils ne servent que de repères.')));
  const body = h('div', { class: 'pbbody' },
    h('p', { class: 'note' }, 'Secteur enregistré, rendu seul. Les cadres pointillés sont les blocs de la mise en page ; chaque réglage est enregistré puis l\'aperçu est recalculé.'),
    help, h('p', { class: 'pblegend' }, ...PDFB_LEGEND.map(k => h('span', { class: 'pbkey' }, h('i', { class: 'pbsw pb-' + k }), PDFB_KINDS[k]))),
    photoRow, layoutNote, top, moved, pagesBox, tray);
  const close = () => {
    M.closed = true; M.token++;
    if (M.drag) endDrag();
    box.remove(); document.removeEventListener('keydown', onkey, true);
    if (PT.stale) pdfThumbSchedule(0);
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
  renderPhotoRow();
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);
  const scroller = box.firstElementChild;

  // ----- données et accès -----
  const ills = () => S.illustrations;
  const illEl = i => (M.d ? M.d.elements.find(e => e.kind === 'illustration' && e.id === String(i)) : null);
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
    renderIllPanel(); renderPhotoPdf(); renderPhotoRow(); updateStatus();
  }
  async function stepHistory(which) {
    M.nudgeAt = 0;
    (which === 'undo' ? undo : redo)();
    renderPhotoRow();
    if (M.sel >= ills().length) M.sel = -1;
    await load();
  }

  function setPlace(i, place) {
    return commit(() => { const il = ills()[i]; il.place = place; if (place !== 'auto') il.route = ''; });
  }
  // v : % de la page, ou 0 : la largeur de la colonne
  function setWidth(i, v, group) {
    const w = v === 0 ? 0 : pdfbW(v);
    if (w === ills()[i].width) return;
    return commit(() => { ills()[i].width = w; }, { group });
  }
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
    if (M.focusSel) {
      M.focusSel = false;
      const f = pagesBox.querySelector('.pbel.sel') || tray.querySelector('.pbchip.sel');
      if (f) { if (M.reveal) f.scrollIntoView({ block: 'center' }); f.focus({ preventScroll: true }); }
      M.reveal = false;
    }
  }

  // ----- dessin -----
  function render() {
    const d = M.d;
    pagesBox.replaceChildren(...d.pages.map((_, i) => pageFigure(d, i)));
    renderTray(); renderMoved(); renderBar();
  }

  /** Illustrations du fil parties en page d'illustrations, faute de place (repères « displaced » du gabarit) : dites, jamais tues. */
  function renderMoved() {
    layoutNote.replaceChildren(...pdfLayoutNotes(M.d.layout));
    const list = (M.d.displaced || []).filter(e => ills()[+e.id]);
    moved.hidden = !list.length;
    for (const f of pagesBox.querySelectorAll('.pbill')) f.classList.toggle('moved', list.some(e => +e.id === +f.dataset.ill));
    for (const c of tray.querySelectorAll('.pbchip')) c.classList.toggle('moved', list.some(e => +e.id === +c.dataset.ill));
    if (!list.length) { moved.replaceChildren(); return; }
    moved.replaceChildren(
      h('strong', null, list.length > 1 ? list.length + ' illustrations déplacées faute de place' : 'Une illustration déplacée faute de place'),
      h('ul', null, ...list.map(e => {
        const i = +e.id;
        return h('li', null, h('button', { class: 'btn sm f-pb-moved', type: 'button', 'data-ill': i, title: 'Choisir cette illustration', onclick: () => selectIll(i) }, 'Illustration ' + (i + 1)),
          ' : voulue ' + pdfbWantTxt(e.want, ills()[i]) + ', posée ' + (PDFB_GOT_TXT[e.got] || e.got) + '.');
      })),
      h('p', { class: 'note' }, 'Pour la ramener avec la liste : réduisez sa largeur, choisissez « Deux pages » pour la disposition, ou ajoutez un saut de page dans la liste.'));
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

  const handles = (i, e) => ['nw', 'ne', 'sw', 'se'].map(c => h('span', { class: 'pbh pbh-' + c, 'data-h': c, title: 'Largeur : glisser', onpointerdown: ev => scaleDown(ev, i, e) }));

  function illFrame(d, e) {
    const i = +e.id, il = ills()[i];
    if (!il) return h('span');
    const sel = i === M.sel;
    const f = h('div', { class: 'pbel pb-illustration pbill' + (sel ? ' sel' : ''), tabindex: 0, role: 'button', 'data-ill': i,
      'aria-label': 'Illustration ' + (i + 1) + ', ' + pdfbWhere(il),
      'aria-pressed': sel ? 'true' : 'false',
      title: 'Illustration ' + (i + 1) + ' : ' + Math.round(e.w) + ' × ' + Math.round(e.h) + ' mm. Glisser pour la placer ; coins ou ← → : largeur.',
      style: frameStyle(e, d),
      onpointerdown: ev => illDown(ev, i),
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
      h('img', { src: mediaAt(il.url, 48, il.w), alt: '', decoding: 'async' }), 'Illustration ' + (i + 1) + ' · ' + pdfbWhere(il))));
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
    // mêmes réglages que le panneau Illustrations
    const ctl = h('div', { class: 'pbctl' }, ...illControls(il, i + 1, mut => { M.focusSel = true; return commit(mut); }));
    bar.replaceChildren(
      h('strong', { class: 'pbsel' }, 'Illustration ' + (i + 1)), ctl,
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
    const d = { ArrowLeft: -5, ArrowRight: 5 }[ev.key];
    if (d && !ev.ctrlKey && !ev.metaKey && !ev.altKey && ills()[i].place === 'auto') { ev.preventDefault(); M.focusSel = true; setWidth(i, illWidthPct(ills()[i]) + d, true); }
    else if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); selectIll(i); }
    else if (ev.key === 'ContextMenu' || (ev.key === 'F10' && ev.shiftKey)) { ev.preventDefault(); const s = bar.querySelector('select, button'); if (s) s.focus(); }
  }

  // ----- glisser une illustration -----
  const mmOf = (ev, pbox) => { const r = pbox.getBoundingClientRect(); return [(ev.clientX - r.left) / r.width * M.d.page_w_mm, (ev.clientY - r.top) / r.height * M.d.page_h_mm]; };
  const inRect = (ev, r) => ev.clientX >= r.left && ev.clientX <= r.right && ev.clientY >= r.top && ev.clientY <= r.bottom;

  function illDown(ev, i) {
    if (ev.button !== 0 || ev.target.closest('.pbh') || M.drag) return;
    selectIll(i);
    const e = illEl(i);
    M.drag = { i, e, x0: ev.clientX, y0: ev.clientY, started: false, target: null, ghost: null, id: ev.pointerId };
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
    // zones d'accroche : la liste, le bandeau ; visibles pendant tout le glisser
    const d = M.d;
    for (const l of d.elements.filter(x => x.kind === 'list')) {
      const pb2 = pageBox(l.page);
      if (pb2) pb2.append(h('div', { class: 'pbzone listzone', 'data-page': l.page, style: frameStyle(l, d) }, h('span', null, 'avec les voies')));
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
    g.target = null;
    for (const z of pagesBox.querySelectorAll('.listzone')) z.classList.remove('on');
    for (const z of dock.children) z.classList.remove('on');
    const ghost = g.ghost, tag = ghost.firstChild;
    // zone du bandeau sous le pointeur ?
    for (const z of dock.children) {
      if (inRect(ev, z.getBoundingClientRect())) { z.classList.add('on'); g.target = { place: z.dataset.zone }; ghost.remove(); return; }
    }
    const pb = [...pagesBox.querySelectorAll('.pbpage')].find(p => inRect(ev, p.getBoundingClientRect()));
    if (!pb) { ghost.remove(); return; }
    const pageNo = +pb.dataset.page, [mx, my] = mmOf(ev, pb);
    const l = d.elements.find(x => x.kind === 'list' && x.page === pageNo && mx >= x.x && mx <= x.x + x.w && my >= x.y && my <= x.y + x.h);
    if (l) {
      g.target = { place: 'auto' };
      for (const z of pb.querySelectorAll('.listzone')) z.classList.add('on');
      const left = ills()[g.i].side === 'left';
      place(pb, left ? l.x : l.x + l.w - g.w, l.y, 'snap');
      tag.textContent = 'avec les voies';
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
    for (const z of pagesBox.querySelectorAll('.listzone')) z.remove();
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
    const il = ills()[g.i];
    if (t.place !== il.place) setPlace(g.i, t.place);
  }

  // ----- largeur par une poignée de coin : le cadre suit, la largeur voulue change au lâcher -----
  function scaleDown(ev, i, e) {
    if (ev.button !== 0 || !e || ills()[i].place !== 'auto') return;
    ev.preventDefault(); ev.stopPropagation();
    const f = ev.target.closest('.pbill'), r = f.getBoundingClientRect();
    const cx = r.left + r.width / 2, cy = r.top + r.height / 2, r0 = Math.hypot(ev.clientX - cx, ev.clientY - cy) || 1;
    const w0 = illWidthPct(ills()[i]), id = ev.pointerId, d = M.d;
    let w = w0;
    const tag = f.querySelector('.pbtag');
    const off = () => { document.removeEventListener('pointermove', move); document.removeEventListener('pointerup', up); document.removeEventListener('pointercancel', stop); };
    const move = mv => {
      if (mv.pointerId !== id) return;
      w = pdfbW(w0 * Math.hypot(mv.clientX - cx, mv.clientY - cy) / r0);
      const k = w / w0, ww = e.w * k, hh = e.h * k;
      Object.assign(f.style, frameStyle({ x: e.x + e.w / 2 - ww / 2, y: e.y + e.h / 2 - hh / 2, w: ww, h: hh }, d));
      tag.textContent = 'largeur ' + w + ' %';
    };
    const up = mv => {
      if (mv.pointerId !== id) return;
      off();
      if (w !== w0) { M.focusSel = true; setWidth(i, w); } else stop();
    };
    const stop = () => { off(); Object.assign(f.style, frameStyle(e, d)); tag.textContent = 'Illustration ' + (i + 1); };
    document.addEventListener('pointermove', move); document.addEventListener('pointerup', up); document.addEventListener('pointercancel', stop);
  }

  renderBar();
  await load();
}
