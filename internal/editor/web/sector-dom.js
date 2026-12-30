'use strict';
// mise en page d'un secteur dans le PDF (model.SectorLayouts)
/* Éditeur de secteur : construction du DOM (el), barre d'outils de la photo, colonne de droite (onglets Voies, Annotations, Infos et PDF), panneau Photos.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initDom(), appelée par editorPage()
   dans l'ordre des fichiers. */

let cur, infoPanel, pdfPanel, TABS;

const el = {};

const svgIco = kids => sv('svg', { class: 'ico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true', focusable: 'false' }, ...kids);

const sectorOptions = () => {
  const st = siteOf(site);
  const others = (WS.sites || []).filter(x => x.slug !== site && !x.error);
  return [h('optgroup', { label: tr('Secteurs du site ') + siteName() }, (st ? st.sectors : []).map(x => h('option', { value: x.slug, selected: x.slug === slug }, x.name))),
    h('optgroup', { label: tr('Ailleurs') }, h('option', { value: 'site:' + site }, tr('↑ Page du site « {0} »', siteName())), others.map(x => h('option', { value: 'site:' + x.slug }, '→ ' + x.name)))];
};


// « Aperçu avec le topo … » : seulement s'il y a plusieurs topos qui utilisent le site
function previewItems() {
  const sc = libMode() ? (WS.sites || []).find(x => x.slug === site) : null;
  if (!sc || sc.used_by.length < 2) return [];
  return sc.used_by.map(t => ({ label: tr('Avec le topo « {0} »', t.title), checked: t.slug === CTX.topo, onclick: () => {
    if (t.slug === CTX.topo) return;
    const u = new URL(location.href); u.searchParams.set('topo', t.slug);
    try { localStorage.setItem(pvKey(site), t.slug); } catch (e) { /* stockage indisponible */ }
    const href = u.pathname + u.search;
    if (guardLeave(href)) location.href = href;
  } }));
}

const Z_MIN = 0.02, Z_MAX = 12, zToV = z => Math.round(Math.log(z) * 100), vToZ = v => Math.exp(v / 100);


// ----- outils de la photo : Sélection, Tracer, Relais, Annoter (un seul actif à la fois) ; retirer un point : clic droit, Suppr ou barre de la voie -----
const TOOLS = [
  { id: 'select', label: tr('Sélection'), key: 'S', tip: tr('choisir une voie, déplacer un point, une pastille ou une cotation'), ico: () => [sv('path', { d: 'M3.5 2.5l8 4.6-3.6 1-1.8 3.4z' })] },
  { id: 'draw', label: tr('Tracer'), key: 'T', tip: tr('tracer une nouvelle voie du pied au sommet (ou la voie choisie si elle n\'a pas encore de tracé)'), ico: () => [sv('path', { d: 'M2.5 13.5C4 8 6.5 11 8 7s3.5-3 5.5-4.5' }), sv('circle', { cx: 2.8, cy: 13.2, r: 1.4, fill: 'currentColor', stroke: 'none' })] },
  { id: 'belay', label: tr('Relais'), key: 'R', tip: tr('mettre ou retirer un relais sur un point du tracé'), ico: () => [sv('circle', { cx: 8, cy: 8, r: 5 }), sv('circle', { cx: 8, cy: 8, r: 1.8, fill: 'currentColor', stroke: 'none' })] },
  { id: 'annot', label: tr('Annoter'), key: 'D', tip: tr('chemins, textes, pictogrammes et zones interdites, hors des voies'), ico: () => [sv('path', { d: 'M2.5 13.5l2-1 7-7-1-1-7 7z' }), sv('path', { d: 'M9.5 2.5l3 3M2.5 2.8h3M2.5 5.2h2' })] },
  { id: 'schema', label: tr('Schéma'), key: 'K', tip: tr('dessiner la falaise au trait, comme dans un vieux topo (style « Old school »)'), ico: () => [sv('path', { d: 'M1.5 12c2-5 3-7 5-7s2 3 4 3 2-4 4-5' }), sv('path', { d: 'M4 13.5l1-2M7 13.5l1-2M10 13.5l1-2' })] },
];

// taille du texte écrit sur les tracés de la photo courante (facteurs, 1 = taille du thème)
const WARN_EXAMPLE = tr('ex. Escalade interdite du 15/02 au 15/06.');

const WARN_HELP = tr('Affiché en rouge dans le PDF et la page web.');

const TEXT_SLIDERS = [['grade', tr('Cotations')], ['name', tr('Noms')], ['badge', tr('Pastilles')]];


// gestion des secteurs : actions immédiates (hors historique) ; ce secteur est d'abord enregistré
async function settle(what) {
  if (await AS.flush()) return true;
  await dialog({ title: tr('Enregistrement impossible pour l\'instant'), confirm: 'OK', hideCancel: true,
    body: [h('p', null, what + tr(' : ce secteur doit d\'abord être enregistré.')), h('p', { class: 'note' }, AS.reason() ? tr('Raison : ') + AS.reason() + '.' : '')] });
  return false;
}

const mySite = () => siteOf(site);

function syncSectorSel() { el.sectorSel.replaceChildren(...sectorOptions()); }

const section = (id, title, kids, open) => {
  const cnt = h('span', { class: 'seccount', hidden: true });
  el.secCount[id] = cnt;
  return h('details', { class: 'sect', id: 'sec-' + id, open: open || null }, h('summary', null, h('span', { class: 'sectitle' }, title), cnt), h('div', { class: 'secbody' }, ...kids));
};

// Petit écran (≤ 900 px) : la photo est en haut, le panneau en bas ; cette glissière (souris, doigt, flèches) règle sa
// hauteur, et le bouton la replie (la photo prend toute la place) ou la rouvre.
const SIDE_KEY = 'topo.sideh';

const sideMax = () => Math.max(160, Math.round(el.editor.getBoundingClientRect().height * 0.8));

const SIDE_MIN = 52;

let sideH = 0;

const setSideH = (px, keep) => {
  sideH = Math.round(Math.min(Math.max(px, SIDE_MIN), sideMax()));
  el.main.style.setProperty('--side-h', sideH + 'px');
  const expanded = sideH > SIDE_MIN + 8;
  if (!phone()) el.side.classList.toggle('collapsed', !expanded); // téléphone : la feuille à crans (applySheet)
  el.sideToggle.setAttribute('aria-expanded', String(expanded));
  el.sideToggle.textContent = expanded ? tr('▾ Masquer le panneau') : tr('▴ Voies et réglages');
  if (!keep) { try { sessionStorage.setItem(SIDE_KEY, String(sideH)); } catch (e) { /* ignoré */ } }
};

// Téléphone (≤ 600 px) : la photo prend tout l'écran ; le panneau est une feuille posée dessus, à trois crans. Fermé :
// la poignée et une ligne (la voie choisie entre ‹ et ›, ou « Voies et réglages ») ; aperçu : la moitié de l'écran ;
// complet : presque tout. La poignée se tire (relâchée, elle va au cran le plus proche), se touche (cran suivant) ou se
// règle aux flèches haut et bas. Une page de secteur s'ouvre feuille fermée : la photo d'abord.
const SHEETS = ['ferme', 'apercu', 'complet'];
const SHEET_LABEL = { ferme: tr('fermé'), apercu: tr('aperçu'), complet: tr('complet') };
// (requête de média gardée, pas window.innerWidth : sur mobile, la lire oblige le navigateur à refaire toute la mise en
// page, à chaque image d'un geste)
const phoneMQ = matchMedia('(max-width: 600px)');
const phone = () => phoneMQ.matches;
let sheetStop = 'ferme';
let sheetShut = 0, peekPx = 0;
const sheetPx = () => {
  const mb = el.main.getBoundingClientRect(), mh = mb.height || window.innerHeight;
  // hauteur de la feuille fermée : ouverte, son en-tête change (nom de la voie, ou rien) ; celle d'avant reste la bonne
  if (sheetStop === 'ferme' && el.sideGrip.offsetHeight) peekPx = el.sideGrip.offsetHeight;
  const peek = peekPx || 78;
  // aperçu : la moitié de l'écran ; sans voie choisie, tout ce que la photo entière laisse libre (la liste des voies)
  let half = mh * 0.5;
  if (S.sel == null && photo() && S.W > 0) {
    const st = el.stage.getBoundingClientRect();
    half = Math.min(mh * 0.7, Math.max(half, mb.bottom - st.top - st.width * S.H / S.W - 6));
  }
  return { ferme: peek, apercu: Math.max(peek + 80, Math.round(half)), complet: Math.max(peek + 120, Math.round(mh * 0.9)) };
};
// ce que la feuille ouverte couvre de la photo (au cran complet, qui la couvre presque toute : comme à l'aperçu) ; mesuré
// quand la feuille change (applySheet), pas à chaque rendu
let sheetOver = 0;
const sheetCover = () => (phone() && !S.fs && !S.field && sheetStop !== 'ferme' ? sheetOver : 0);
// messages : en haut de la photo sur téléphone, jamais sur les champs de la feuille (edit.css) ; feuille complète : tout en haut
function placeToasts() {
  if (!phone()) return;
  const full = sheetStop === 'complet' && !S.fs;
  document.documentElement.style.setProperty('--toast-top', (full ? 6 : Math.round(el.stage.getBoundingClientRect().top + 8)) + 'px');
}
// px : hauteur pendant qu'on tire la poignée ; sans : celle du cran
function applySheet(px) {
  el.side.dataset.sheet = sheetStop; // avant de mesurer (sheetPx)
  const st = sheetPx(), hh = px == null ? st[sheetStop] : Math.round(Math.min(Math.max(px, st.ferme), st.complet));
  el.main.style.setProperty('--sheet-h', hh + 'px');
  el.main.style.setProperty('--peek-h', st.ferme + 'px');
  sheetOver = Math.max(0, st.apercu - st.ferme - el.bar.offsetHeight);
  placeToasts();
  // téléphone : la poignée choisit un cran (curseur à 3 valeurs) ; tablette : elle sépare la photo et le panneau
  el.sheetGrip.setAttribute('role', phone() ? 'slider' : 'separator');
  el.sheetGrip.setAttribute('aria-orientation', phone() ? 'vertical' : 'horizontal');
  if (!phone()) { for (const a of ['aria-valuemin', 'aria-valuemax', 'aria-valuenow', 'aria-valuetext']) el.sheetGrip.removeAttribute(a); return; }
  el.sheetGrip.setAttribute('aria-valuemin', '0'); el.sheetGrip.setAttribute('aria-valuemax', '2');
  const shut = px == null ? sheetStop === 'ferme' : hh < st.ferme + 24;
  clearTimeout(sheetShut);
  // en se refermant, le contenu reste visible le temps que la feuille descende (.2 s, edit.css)
  if (shut && px == null && !el.side.classList.contains('collapsed') && !matchMedia('(prefers-reduced-motion: reduce)').matches) sheetShut = setTimeout(() => { if (sheetStop === 'ferme') el.side.classList.add('collapsed'); }, 200);
  else el.side.classList.toggle('collapsed', shut);
  el.sheetGrip.setAttribute('aria-valuenow', String(SHEETS.indexOf(sheetStop)));
  el.sheetGrip.setAttribute('aria-valuetext', tr('Panneau ') + SHEET_LABEL[sheetStop]);
  el.sheetTitle.setAttribute('aria-expanded', String(sheetStop !== 'ferme'));
}
function setSheet(stop) {
  if (!SHEETS.includes(stop)) stop = 'ferme';
  const was = sheetStop;
  sheetStop = stop; applySheet();
  // la feuille couvre le bas de la photo : vue en entier ou en hauteur, elle se cale dans la partie visible ; sinon la voie
  // choisie y remonte (reframe)
  if (phone() && stop !== was && S.view && S.W > 0) { reframe(); syncMini(); }
}
// Téléphone : mettre le curseur dans un champ de la feuille (Nom d'une voie neuve…). Fermée, la feuille le cache : on
// l'ouvre au cran aperçu ; puis on le garde à l'écran, le clavier virtuel pouvant le recouvrir (voir keepFieldVisible).
let lastPointer = 'mouse'; // type du dernier appui (mouse, touch, pen)
window.addEventListener('pointerdown', ev => { lastPointer = ev.pointerType; }, true);
function focusField(inp, select = true, late = false) {
  if (!inp) return;
  if (phone() && !S.fs && sheetStop === 'ferme') setSheet('apercu');
  // un doigt vient de se lever : la souris simulée qui le suit (mousedown) retirerait aussitôt le curseur du champ (et
  // refermerait le clavier) ; on attend qu'elle soit passée, en retrouvant le champ si le formulaire a été refait
  if (lastPointer === 'touch' && !late) { setTimeout(() => focusField(inp.isConnected || !inp.id ? inp : document.getElementById(inp.id), select, true), 350); return; }
  if (!inp) return;
  inp.focus({ preventScroll: true });
  if (select && inp.select) inp.select();
  keepFieldVisible();
}
// Le clavier virtuel rétrécit la fenêtre (Android : adjustResize) ou la seule zone visible (visualViewport) : le champ en
// cours de saisie, dans la feuille, reste à l'écran. Un aperçu trop bas pour le montrer passe au cran complet.
function keepFieldVisible() {
  const a = document.activeElement;
  if (!phone() || !a || !el.side || !el.side.contains(a) || !/^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName)) return;
  const vh = window.visualViewport ? window.visualViewport.height : window.innerHeight;
  if (sheetStop === 'apercu' && vh < 600) setSheet('complet');
  a.scrollIntoView({ block: 'nearest' });
}
const nearestSheet = px => { const st = sheetPx(); return SHEETS.reduce((a, b) => (Math.abs(st[b] - px) < Math.abs(st[a] - px) ? b : a)); };
// ligne de la feuille fermée : la voie choisie (pastille, nom, cotation) ou, sans voie, le nombre de voies
function syncSheetHead() {
  if (!el.sheetTitle) return;
  const r = selRoute();
  if (r) {
    const pill = h('span', { class: 'pill' + (r.ext ? ' border' : '') }, r.num || '?');
    pill.style.background = r.ext ? '#fff' : routeBg(r); pill.style.color = r.ext ? r.color : (r.text || '#fff');
    if (r.ext) pill.style.borderColor = r.color;
    el.sheetTitle.replaceChildren(pill, h('b', { class: 'shname' }, r.name || tr('(sans nom)')), r.grade ? h('span', { class: 'shgrade' }, r.grade) : '');
  } else {
    el.sheetTitle.replaceChildren(h('b', { class: 'shname' }, tr('Voies et réglages')), h('span', { class: 'shgrade' }, S.routes.length ? trn(S.routes.length, '{0} voie', '{0} voies', S.routes.length) : tr('aucune voie')));
  }
  el.sheetHead.classList.toggle('sel', !!r);
  el.sheetPrev.disabled = el.sheetNext.disabled = !S.routes.length;
}
// Téléphone, feuille ouverte sur une voie : son numéro, son nom (modifiables) et son menu ⋯ sont dans l'en-tête de la
// feuille, une seule fois ; ailleurs (ordinateur, tablette, plein écran), en tête de la fiche. Les mêmes éléments changent
// de place : après chaque rendu de la fiche, à l'entrée et à la sortie du plein écran, au passage téléphone / tablette.
function placeTitle() {
  if (!el.sheetSlot) return;
  const up = phone() && !S.fs, fresh = el.form.querySelector('.titlerow'), row = fresh || el.sheetSlot.firstElementChild;
  if (up) { if (fresh || !el.form.children.length) el.sheetSlot.replaceChildren(...(fresh ? [fresh] : [])); }
  else {
    if (!fresh && row && el.form.children.length) el.form.prepend(row);
    el.sheetSlot.replaceChildren();
  }
  const menu = el.routeMenu.parentElement, home = up ? el.sheetHead : el.detailHead;
  if (menu.parentElement !== home) { if (up) el.sheetNext.before(menu); else home.append(menu); }
}

// Photos : un fichier glissé n'importe où sur l'écran est ajouté au secteur
const hasFiles = ev => ev.dataTransfer && [...(ev.dataTransfer.types || [])].includes('Files');

let dragDepth = 0;


// section repliable à ouvrir (avec celles qui la contiennent) pour atteindre un réglage
function openSect(id) {
  const d = $('#sec-' + id);
  if (d) { d.open = true; for (let a = d.parentElement.closest('details'); a; a = a.parentElement.closest('details')) a.open = true; }
}

// Photos : panneau par-dessus la photo, ouvert par le bouton « Photos » de la barre du bas (Échap ou × le ferme)
function showPhotos(on, sect) {
  el.photosPanel.hidden = !on;
  el.photosBtn.setAttribute('aria-expanded', String(on));
  if (!on) return;
  if (sect) openSect(sect);
  el.photosPanel.focus();
}

// onglets : routes, annots, infos, pdf ; « photos » et « ref » ouvrent le panneau Photos, « ill » l'onglet PDF ;
// « sector » (ancien onglet Secteur) mène aux infos
function showTab(id, focus) {
  if (id === 'photos' || id === 'ref') { showPhotos(true, id === 'ref' ? 'ref' : null); return; }
  if (id === 'ill') { id = 'pdf'; openSect('ill'); }
  if (id === 'sector') id = 'infos';
  const was = S.tab;
  S.tab = id;
  // quitter l'onglet Annotations rend l'outil Sélection : un clic sur la photo choisit de nouveau une voie (sans cela,
  // il traçait un chemin depuis Infos ou PDF)
  if (was === 'annots' && id !== 'annots' && S.mode === 'annot') setMode('select');
  if (id === 'annots') { if (S.mode !== 'annot' && photo()) setMode('annot'); annotPanelSync(); }
  if (id === 'pdf' && PT.stale) pdfThumbSchedule(150); // aperçu du PDF : recalculé à l'ouverture de l'onglet
  for (const [tid] of TABS) {
    const on = tid === id;
    el.tabBtn[tid].setAttribute('aria-selected', String(on));
    el.tabBtn[tid].tabIndex = on ? 0 : -1;
    el.tabPanel[tid].hidden = !on;
  }
  if (focus) el.tabBtn[id].focus();
}

function tabKey(ev, id) {
  const ids = TABS.map(t => t[0]);
  const i = ids.indexOf(id);
  const j = ev.key === 'ArrowRight' ? (i + 1) % ids.length : ev.key === 'ArrowLeft' ? (i + ids.length - 1) % ids.length : ev.key === 'Home' ? 0 : ev.key === 'End' ? ids.length - 1 : -1;
  if (j < 0) return;
  ev.preventDefault(); showTab(ids[j], true);
}

// compteurs : le nombre de voies sur l'onglet, celui des photos, illustrations et références sur leurs sections
function renderTabs() {
  const p = photo();
  el.tabBadge.routes.hidden = !S.routes.length; el.tabBadge.routes.textContent = S.routes.length;
  const used = el.photosBody.querySelector('.f-photo-used');
  if (used && p) used.textContent = photoUsed(p);
  const na = p && p.annotations ? p.annotations.length : 0;
  el.tabBadge.annots.hidden = !na; el.tabBadge.annots.textContent = na;
  for (const [id, n] of Object.entries({ photos: S.photos.length, ill: S.illustrations.length, ref: p ? p.references.length : 0 })) { el.secCount[id].hidden = !n; el.secCount[id].textContent = n; }
}


// étapes guidées d'un secteur neuf : photo, voie, tracé ; elles disparaissent d'elles-mêmes
function syncGuide() {
  const hasPhoto = S.photos.length > 0, hasRoute = S.routes.length > 0, drawn = S.routes.some(r => r.lines.some(l => l.points.length >= 2));
  if (hasPhoto && hasRoute && drawn) S.guideDone = true;
  el.guide.hidden = !!S.guideDone;
  if (S.guideDone) return;
  const r = selRoute();
  const step = (n, label, done, now, action) => h('li', { class: done ? 'done' : now ? 'now' : '', 'aria-current': now ? 'step' : null },
    h('span', { class: 'stepn', 'aria-hidden': 'true' }, done ? '✓' : String(n)), h('span', { class: 'steptxt' }, label), now ? action : null);
  el.guide.replaceChildren(h('ol', { class: 'steps', 'aria-label': tr('Pour commencer') },
    step(1, tr('Photo'), hasPhoto, !hasPhoto, h('span', { class: 'stepnote' }, tr('déposez-la dans la zone ci-dessous'))),
    step(2, tr('Voie'), hasRoute, hasPhoto && !hasRoute, h('button', { class: 'btn sm primary', id: 'f-guide-route', onclick: () => setMode('draw') }, tr('Tracez la première voie'))),
    step(3, tr('Tracé'), drawn, hasPhoto && hasRoute && !drawn, r && !(r.line && r.line.points.length >= 2)
      ? h('button', { class: 'btn sm primary', id: 'f-guide-draw', onclick: () => startDraw(r) }, tr('Tracer cette voie'))
      : h('span', { class: 'stepnote' }, tr('choisissez une voie, puis « Tracer »')))));
}


// sélecteur et avertissement de superposition pour la photo courante
function syncOverlay() {
  const p = photo(), ov = (p && p.overlay) || '';
  el.overlayBox.hidden = !p;
  el.overlay.value = ov;
  // automatique : tracés seuls sur une vue d'ensemble qui porte des cadres de sous-secteurs
  const eff = ov || (p && !p.part && S.photos.some(q => q.part && q.zoom && q.zoom.of === p.id) ? 'lines' : 'full');
  el.overlay.options[0].textContent = tr('automatique ({0})', eff === 'lines' ? tr('tracés seuls') : tr('tout'));
  const note = { lines: tr('Cotations, pastilles et relais masqués dans le PDF et la page web (numéros seuls)'), badges: tr('Tracés masqués dans le PDF et la page web'), none: tr('Tracés et numéros masqués dans le PDF et la page web') }[eff];
  el.overlayNote.hidden = el.stageNote.hidden = !note;
  if (note) el.overlayNote.textContent = el.stageNote.textContent = note;
}

function syncText() {
  const p = photo();
  el.textBox.hidden = !p;
  if (!p) return;
  const ts = tscale(p), th = topo.text || {};
  for (const [k] of TEXT_SLIDERS) {
    const row = el.tsRows[k];
    row.inp.value = ts[k];
    row.val.textContent = '×' + ts[k].toFixed(2);
    row.reset.disabled = ts[k] === 1;
  }
  const mult = TEXT_SLIDERS.filter(([k]) => (th[k] || 1) !== 1).map(([k, l]) => `${l.toLowerCase()} ×${th[k]}`);
  el.textNote.hidden = !mult.length;
  el.textNote.textContent = mult.length ? tr('Multipliés par le thème : ') + mult.join(', ') : '';
}

// style des tracés de la photo (line_style) : hérité du thème, ajustable ensuite par voie
function syncLineStyle() {
  const p = photo();
  el.lineBox.hidden = !p;
  if (p) el.lineCtl.refresh();
}

// H : masque tous les tracés, pastilles et cotations, pas les annotations (affichage seulement, jamais enregistré)
function toggleHideLines() {
  S.hideLines = !S.hideLines;
  el.hidden.hidden = !S.hideLines;
  renderSvg();
}


// ----- état & statut -----
// Rose des vents de l'orientation du secteur : la seule saisie de l'orientation. Huit secteurs à cocher (clic, Entrée ou
// Espace) écrivent S.orientation (« S, SE ») ; le résultat s'affiche en texte à côté. Un texte libre d'un ancien fichier
// (« variable ») est montré tel quel, avec un avertissement : un clic sur une direction le remplace, « Effacer » le retire
// (lecture de orient.js, la même que le site).
function buildOrientRose() {
  const r = 44, pt = (deg, rad) => { const a = (deg - 90) * Math.PI / 180; return [+(rad * Math.cos(a)).toFixed(2), +(rad * Math.sin(a)).toFixed(2)]; };
  const pick = d => {
    S.typing = false;
    field(() => { S.orientation = Orient.toggle(S.orientation, d); });
    S.typing = false;
    syncOrient();
  };
  el.orientWedges = {};
  const wedges = Orient.DIRS.map((d, i) => {
    const [x1, y1] = pt(i * 45 - 22.5, r), [x2, y2] = pt(i * 45 + 22.5, r);
    const w = sv('path', { class: 'ow', 'data-dir': d, d: `M0 0L${x1} ${y1}A${r} ${r} 0 0 1 ${x2} ${y2}Z`, role: 'checkbox', tabindex: 0, 'aria-checked': 'false', 'aria-label': Orient.NAME[d] },
      sv('title', null, Orient.NAME[d]));
    w.addEventListener('click', () => pick(d));
    w.addEventListener('keydown', ev => { if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); pick(d); } });
    el.orientWedges[d] = w;
    return w;
  });
  const letters = ['N', 'E', 'S', 'O'].map((l, i) => { const [x, y] = pt(i * 90, r + 11); return sv('text', { class: 'ow-l', x, y }, l); });
  return sv('svg', { class: 'orose', id: 'f-orient-rose', viewBox: '-62 -62 124 124', role: 'group', 'aria-label': tr('Orientation : cliquez les directions') },
    sv('circle', { class: 'ow-ring', r }), ...wedges, ...letters, sv('circle', { class: 'ow-hub', r: 3 }));
}
function syncOrient() {
  const dirs = Orient.parse(S.orientation);
  for (const [d, w] of Object.entries(el.orientWedges)) { const on = dirs.includes(d); w.classList.toggle('on', on); w.setAttribute('aria-checked', String(on)); }
  const unk = Orient.unknown(S.orientation);
  el.orientNote.replaceChildren(...(unk
    ? trh('{0} : non reconnue, affichée telle quelle sur le site, sans rose. Cliquez une direction pour la remplacer.', h('b', null, tr('« {0} »', S.orientation.trim())))
    : dirs.length ? [h('b', null, Orient.format(dirs)), ' · ' + Orient.DIRS.filter(d => dirs.includes(d)).map(d => Orient.NAME[d]).join(' / ')]
      : [tr('Cliquez les directions face auxquelles le secteur est tourné.')]));
  el.orientNote.classList.toggle('warn', unk);
  el.orientClear.hidden = !String(S.orientation || '').trim();
}

function updateStatus() {
  renderTabs(); syncGuide();
  el.undo.disabled = !S.undo.length;
  el.redo.disabled = !S.redo.length;
  if (el.fsUndo) { el.fsUndo.disabled = el.undo.disabled; el.fsRedo.disabled = el.redo.disabled; }
  const o = el.sectorSel.selectedOptions[0]; if (o && o.value === slug) o.textContent = S.name || tr('(sans nom)');
  syncField();
  AS.touch();
  PV.notify();
  schedulePdfWidths();
}

function initDom() {
  el.status = statusEl();
  el.undo = undoBtn(undo);
  el.redo = redoBtn(redo);
  el.photoSel = h('select', { id: 'f-photosel', title: tr('Photo affichée'), 'aria-label': tr('Photo affichée'), onchange: ev => setPhoto(ev.target.value) });
  el.upload = h('input', { type: 'file', id: 'f-upload', accept: 'image/jpeg,image/png', hidden: true, onchange: ev => { const f = ev.target.files[0]; ev.target.value = ''; uploadPhotoFile(f); } });
  el.banner = h('div');
  cur = site + '/' + slug;
  // secteurs de CE site, puis la page du site et les autres sites (leur page : on n'y mélange pas leurs secteurs)
  el.sectorSel = h('select', { id: 'f-sectorsel', title: tr('Changer de secteur'), 'aria-label': tr('Secteur affiché : en choisir un autre'), onchange: ev => {
    const v = ev.target.value;
    if (v === cur) return;
    const href = v.startsWith('site:') ? siteURL(v.slice(5)) : secURL(site, v);
    if (!guardLeave(href)) ev.target.value = cur;
    else location.href = href;
  } });
  el.sectorSel.replaceChildren(...sectorOptions());

  el.top = appHeader({
    active: 'sites', guard: guardLeave, sector: true, web: previewSectorPath(site, slug),
    crumbs: [{ label: siteName(), href: siteURL(site), level: 'site', node: siteSelect(site, s => siteURL(s), guardLeave) }, { label: data.name, level: 'sector', node: el.sectorSel }],
    previewItems,
    status: el.status, undo: el.undo, redo: el.redo,
    pv: PV.attach({ empty: () => !S.photos.length && !S.routes.length, scope: () => 'sector:' + site + '/' + slug, draft: () => (S.photos.length && S.routes.length ? { sector: snapshot().body } : null) }),
  });

  el.img = h('img', { alt: '', draggable: false });
  el.ref = h('img', { class: 'ref', alt: '', draggable: false, onload: () => {
    const r = curRef();
    if (r && !(r.w && r.h)) { r.w = el.ref.naturalWidth; r.h = el.ref.naturalHeight; applyRef(); }
  } });
  el.ov = document.createElementNS(SVGNS, 'svg');
  el.ov.id = 'ov';
  el.world = h('div', { id: 'world' }, el.img, el.ref, el.ov);
  el.zoom = h('span', { class: 'zoom', 'aria-live': 'off' }, '100%');
  el.zoomRange = h('input', { type: 'range', id: 'f-zoom', class: 'zoomrange', min: zToV(Z_MIN), max: zToV(Z_MAX), step: 1, value: 0, 'aria-label': tr('Zoom de la photo'), title: tr('Zoom (molette de la souris, touches + et −)'),
    oninput: ev => { const r = el.stage.getBoundingClientRect(); zoomAt(vToZ(+ev.target.value) / S.view.s, r.width / 2, r.height / 2); } });
  el.bufbox = h('span', { class: 'buf', hidden: true });
  el.stageNote = h('span', { class: 'chip warnchip', hidden: true }, tr('Tracés masqués dans le PDF et la page web'));
  el.hidden = h('button', { class: 'chip warnchip', hidden: true, title: tr('Afficher de nouveau les tracés (H)'), onclick: () => toggleHideLines() }, tr('◌ Tracés masqués · H pour afficher'));
  el.selRect = h('div', { class: 'selrect', hidden: true });
  // photo absente : zone où l'on dépose une photo (ou que l'on remplace par le choix d'un fichier)
  el.empty = h('div', { class: 'empty', hidden: true },
    h('div', { class: 'dropbox' },
      svgIco([sv('rect', { x: 2, y: 3, width: 12, height: 10, rx: 1.5 }), sv('path', { d: 'M2.5 11l3-3 2.5 2 2-1.5L13.5 11' }), sv('circle', { cx: 10.6, cy: 6, r: 1 })]),
      h('p', { class: 'droptitle' }, tr('Déposez une photo ici ou choisissez un fichier')),
      h('button', { class: 'btn primary', id: 'f-pick-photo', onclick: () => el.upload.click() }, tr('Choisir une photo…')),
      h('p', { class: 'note' }, tr('Image JPEG ou PNG : de préférence la falaise vue de face.'))));
  el.dropHint = h('div', { class: 'drophint', hidden: true, 'aria-hidden': 'true' }, tr('Déposez la photo pour l\'ajouter au secteur'));
  el.stage = h('div', { id: 'stage', class: 'm-select' }, el.world, el.empty, el.selRect, el.dropHint);
  // indication des nœuds partagés : pastille posée sur le coin de la photo (la barre du bas garde une hauteur stable)
  el.sharedGrp = h('div', { class: 'sharedgrp', role: 'group', 'aria-label': tr('Nœud partagé avec d\'autres voies'), hidden: true },
      el.sharedTxt = h('span', { class: 'sharedtxt' }),
      el.togetherBtn = h('button', { class: 'btn sm ib', type: 'button', id: 'f-together', 'aria-pressed': 'true', onclick: toggleTogether, 'aria-label': tr('Déplacer ensemble'),
        title: tr('Déplacer ensemble : glisser ce nœud déplace aussi les nœuds confondus des autres voies (Alt + glisser : cette voie seulement)') },
        sv('svg', { class: 'ico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'aria-hidden': 'true' },
          sv('circle', { cx: 6, cy: 8, r: 3.6 }), sv('circle', { cx: 10, cy: 8, r: 3.6 })),
        h('span', { class: 'lb' }, tr('Déplacer ensemble'))));
  el.toolBtns = {};
  el.finishBtn = h('button', { class: 'btn sm primary', type: 'button', id: 'f-finish', onclick: () => finishDraw() }, tr('✓ Terminer'));
  el.restartBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-restart', title: tr('Effacer le tracé de cette voie et le refaire (Ctrl+Z pour revenir)'), onclick: () => restartLine() }, tr('Recommencer le tracé'));
  el.belayMenu = kebab(tr('Type de relais posé par l\'outil'), () => S.belayTypes.map(b => ({
    label: b.label, checked: b.id === (S.belayPick || S.belayDefault), icon: belayIco(b.id),
    onclick: () => pickBelay(b.id),
  })), { text: '…', cls: 'btn sm ib belaymenu', title: tr('Choisir le type de relais') });
  el.belayMenuBox = h('span', { class: 'kebabbox' }, el.belayMenu);
  // consigne de l'outil : au bout de la barre d'outils, au-dessus de la photo (là où l'on regarde) ; une ligne, le texte entier en infobulle
  el.toolHelp = h('div', { class: 'toolhelp', id: 'f-toolhelp', 'aria-live': 'polite' });
  // aimant : un réglage, pas une action sur une voie ; interrupteur près des outils qui posent des points
  el.magnetBtn = h('button', { class: 'btn sm ib magnetbtn', type: 'button', id: 'f-magnet', 'aria-pressed': String(!!S.magnetOn),
    title: tr('Aimant : un point posé ou déplacé près d\'un nœud d\'une autre voie s\'y accroche (M maintenu : sans aimant)'), onclick: () => toggleMagnet() },
    svgIco([sv('path', { d: 'M4 2.5v5a4 4 0 0 0 8 0v-5' }), sv('path', { d: 'M4 5h2.5M9.5 5H12M6.5 2.5v5a1.5 1.5 0 0 0 3 0v-5' })]), h('span', { class: 'lb' }, tr('Aimant')));
  // à la chaîne : réglage de l'outil Tracer (toggleChain), retenu d'une visite à l'autre
  el.chainBtn = h('button', { class: 'btn sm ib chainbtn', type: 'button', id: 'f-chain', 'aria-pressed': String(!!S.chain),
    title: tr('À la chaîne : après chaque tracé, l\'outil Tracer passe à la voie suivante sans tracé (ou en crée une) ; Échap pour arrêter'), onclick: () => toggleChain() },
    svgIco([sv('path', { d: 'M6.5 9.5l3-3' }), sv('path', { d: 'M7 4.5l1.5-1.5a2.5 2.5 0 0 1 3.5 3.5L10.5 8M9 11.5L7.5 13a2.5 2.5 0 0 1-3.5-3.5L5.5 8' })]), h('span', { class: 'lb' }, tr('À la chaîne')));
  el.toolExtra = h('div', { class: 'toolextra' });
  el.annotBoxBtn = h('button', { class: 'btn small', type: 'button', id: 'f-annotbox', title: tr('Boîte à outils flottante : tout ce qui se pose sur la photo'), onclick: () => toggleAnnotBox(!annotBoxOpen()) }, tr('Boîte à outils'));
  el.annotBox = h('div', { class: 'annotbox', role: 'region', 'aria-label': tr('Boîte à outils'), hidden: true },
    h('div', { class: 'annotboxhead', title: tr('Glisser pour déplacer') }, h('strong', null, tr('Boîte à outils')),
      h('button', { class: 'btn small', type: 'button', title: tr('Fermer la boîte à outils'), 'aria-label': tr('Fermer la boîte à outils'), onclick: () => { toggleAnnotBox(false); el.annotBoxBtn.focus(); } }, '×')), h('div'));
  // calage d'une image de référence (barre bleue) : ce qu'on fait et comment en sortir, en vue (pas seulement Échap)
  el.calTitle = h('span', { class: 'caltitle' });
  el.calDone = h('button', { class: 'btn sm', type: 'button', id: 'f-cal-done', onclick: () => leaveModes() });
  el.calBox = h('div', { class: 'calbox', role: 'group', 'aria-label': tr('Calage de l\'image de référence'), hidden: true }, el.calTitle, el.calDone);
  el.toolbar = h('div', { class: 'toolbar', role: 'toolbar', 'aria-label': tr('Outils de la photo') },
    h('div', { class: 'toolgrp' }, TOOLS.map(t => el.toolBtns[t.id] = h('button', { class: 'btn tool', type: 'button', 'data-tool': t.id, 'aria-pressed': String(t.id === S.mode), 'aria-keyshortcuts': t.key,
      title: `${t.label} (${t.key}) : ${t.tip}`, onclick: () => setMode(t.id) }, svgIco(t.ico()), h('span', { class: 'lb' }, t.label)))));
  // suite de la barre (voie choisie, actions de l'outil, actions du tracé, nœud partagé) : ajoutée avec la barre de la
  // voie, plus bas
  el.guide = h('div', { class: 'guide', hidden: true });

  // actions sur le tracé de la voie choisie (outil Sélection), à droite de la barre d'outils. Type du ou des nœuds
  // sélectionnés (un menu), prolonger un bout, retirer ; les outils du tracé suivent (el.traceGrp).
  el.nodeBar = h('div', { class: 'nodegrp', role: 'group', 'aria-label': tr('Type du ou des nœuds sélectionnés'), hidden: true });
  el.extendBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-extend', hidden: true, 'aria-pressed': 'false', onclick: () => startExtend(el.extendBtn.dataset.end) });
  el.removePtBtn = h('button', { class: 'btn sm ib', type: 'button', id: 'f-removept', onclick: () => removeSelPts() },
    svgIco([sv('path', { d: 'M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5' })]), h('span', { class: 'lb' }, tr('Retirer')));
  // outils du tracé de la voie choisie, dans la barre au-dessus de la photo (tous les outils) : type des relais (un menu
  // qui les liste tous), simplifier, départ commun, autre départ en icônes ; le reste (positions automatiques, retirer
  // les autres départs, effacer) dans un menu ⋯. Contenu et état : syncTraceBar.
  el.relayMenu = kebab(tr('Relais de la voie'), () => relayMenuItems(), { id: 'f-relaymenu', cls: 'btn sm ib menubtn',
    title: tr('Relais de la voie et leur type (point choisi : B relais oui/non, Maj+B type suivant)') });
  const traceBtn = (id, label, ico) => h('button', { class: 'btn sm ib', type: 'button', id, 'aria-label': label, onclick: () => runTraceItem(label) }, svgIco(ico));
  el.simplifyBtn = traceBtn('f-simplify', tr('Simplifier…'), [sv('path', { d: 'M2 11c2-6 4-6 6 0s4 6 6 0' }), sv('circle', { cx: 2, cy: 11, r: 1, fill: 'currentColor' }), sv('circle', { cx: 14, cy: 11, r: 1, fill: 'currentColor' })]);
  el.commonBtn = traceBtn('f-common', tr('Départ commun…'), [sv('path', { d: 'M5 14V9l5-6M5 9l-3-6' }), sv('circle', { cx: 5, cy: 9, r: 1.3, fill: 'currentColor' })]);
  el.startBtn = traceBtn('f-addstart', tr('+ Autre départ'), [sv('path', { d: 'M9 14V7l3-5M9 7L4 12' }), sv('path', { d: 'M2 3h4M4 1v4' })]);
  el.traceMore = kebab(tr('Autres actions sur le tracé'), () => [...phoneTraceItems(), ...traceItems(selRoute()).filter(it => phone() || !TRACE_ICONS.includes(it.label))].flatMap(it => it.danger ? ['-', it] : [it]),
    { id: 'f-tracemore', cls: 'btn sm icon kebab', title: tr('Autres actions sur le tracé : positions automatiques, autres départs, effacer le tracé') });
  el.traceGrp = h('div', { class: 'tracegrp', id: 'f-tracegrp', role: 'group', 'aria-label': tr('Outils du tracé de la voie choisie'), hidden: true },
    el.relayMenu, el.simplifyBtn, el.commonBtn, el.startBtn, el.traceMore);
  // voie choisie dans la barre d'outils (une seule barre au-dessus de la photo, jamais sur la photo) : pastille, nom et
  // cotation après les outils, puis à droite les actions sur le tracé (outil Sélection) et le nœud partagé
  el.ctxNum = h('span', { class: 'ctxnum', 'aria-hidden': 'true' });
  el.ctxName = h('span', { class: 'ctxname' });
  el.ctxRoute = h('span', { class: 'ctxroute', hidden: true }, el.ctxNum, el.ctxName);
  el.ctxActs = h('div', { class: 'ctxacts', id: 'f-ctxbar', role: 'group', 'aria-label': tr('Actions sur le tracé de la voie choisie'), hidden: true },
    el.extendBtn, el.nodeBar, el.removePtBtn, el.magnetSlot = h('span', { class: 'magnetslot' }));
  buildSchema();
  el.ov.before(el.schDraw);
  el.toolbar.append(el.calBox, el.ctxRoute, el.toolExtra, el.ctxActs, el.traceGrp, el.sharedGrp, el.toolHelp);

  // barre sous la photo : zoom, Ajuster, photo affichée ; elle ne recouvre jamais la photo
  el.photoBox = h('label', { class: 'photobox', hidden: true }, tr('Photo '), el.photoSel);
  // plein écran (setFullscreen) : la colonne des voies et l'en-tête disparaissent ; la barre du bas, la même dans les
  // deux modes, reçoit en plus Infos et Annuler / Rétablir. Le bouton est une icône dans le coin de la photo, comme sur une
  // carte ou une vidéo ; il y reste pour sortir du plein écran.
  el.fsBtn = h('button', { class: 'btn ib fsbtn', type: 'button', id: 'f-fs', 'aria-pressed': 'false', 'aria-keyshortcuts': 'E', onclick: () => toggleFullscreen() });
  el.fsRoute = h('select', { id: 'f-fsroute', class: 'fsnav', 'aria-label': tr('Voie choisie'), title: tr('Voie choisie (○ : pas encore tracée)'), onchange: ev => {
    const r = S.routes[+ev.target.value]; ev.target.blur();
    if (r) selectRoute(r.id); else if (S.sel != null) deselect();
  } });
  el.fsPrev = h('button', { class: 'btn sm fsnav', type: 'button', title: tr('Voie précédente (↑)'), 'aria-label': tr('Voie précédente'), onclick: () => stepRoute(-1) }, '‹');
  el.fsNext = h('button', { class: 'btn sm fsnav', type: 'button', title: tr('Voie suivante (↓)'), 'aria-label': tr('Voie suivante'), onclick: () => stepRoute(1) }, '›');
  // Annuler / Rétablir du plein écran : les mêmes icônes que dans l'en-tête (masqué en plein écran)
  el.fsUndo = undoBtn(() => undo()); el.fsUndo.classList.add('sm', 'fsonly'); el.fsUndo.type = 'button';
  el.fsRedo = redoBtn(() => redo()); el.fsRedo.classList.add('sm', 'fsonly'); el.fsRedo.type = 'button';
  el.fsInfo = h('button', { class: 'btn sm ib fsonly', type: 'button', id: 'f-fsinfo', 'aria-pressed': 'false', title: tr('Fiche de la voie dans la barre du bas : nom, cotation, longueur, statut'), onclick: () => toggleFsCard() },
    svgIco([sv('path', { d: 'M10.5 2.5l3 3-7.5 7.5H3v-3z' }), sv('path', { d: 'M9 4l3 3' })]), h('span', { class: 'lb' }, tr('Infos')));
  // choix de la voie (‹ voie ›) dans les deux modes ; Infos, Annuler et Rétablir en plein écran seulement (.fsonly) :
  // en mode normal, la colonne des voies et l'en-tête les portent déjà
  el.fsGrp = h('div', { class: 'fsgrp', role: 'group', 'aria-label': tr('Voie choisie et historique') }, el.fsPrev, el.fsRoute, el.fsNext, el.fsInfo, el.fsUndo, el.fsRedo);
  // Multi : sélection multiple sans clavier (écran tactile, stylet) ; tant qu'il est enfoncé, toucher un nœud l'ajoute
  // ou le retire (comme Ctrl + clic) et glisser sur le fond trace un rectangle qui ajoute (comme Ctrl + glisser)
  el.multiBtn = h('button', { class: 'btn sm ib multibtn', type: 'button', id: 'f-multi', hidden: true, 'aria-pressed': 'false',
    title: tr('Sélection multiple : toucher un nœud l\'ajoute ou le retire, glisser sur la photo encadre plusieurs nœuds (Ctrl + clic au clavier). Relâcher Multi pour déplacer le groupe.'),
    onclick: () => { S.multi = !S.multi; syncMulti(); } },
    svgIco([sv('rect', { x: 2.5, y: 2.5, width: 11, height: 11, rx: 1.5, 'stroke-dasharray': '2.2 1.8' }), sv('circle', { cx: 6, cy: 7, r: 1.3, fill: 'currentColor', stroke: 'none' }), sv('circle', { cx: 10, cy: 9.5, r: 1.3, fill: 'currentColor', stroke: 'none' })]), h('span', { class: 'lb' }, tr('Multi')));
  el.penBtn = h('button', { class: 'btn sm ib penbtn', type: 'button', id: 'f-pen', hidden: true, 'aria-pressed': 'false', onclick: () => { S.fingerEdit = !S.fingerEdit; setPen(true); } },
    svgIco([sv('path', { d: 'M5.5 9V3.8a1 1 0 0 1 2 0V8m0-3.2V3a1 1 0 0 1 2 0v5m0-3.6a1 1 0 0 1 2 0V9m0-2.6a1 1 0 0 1 2 0v3.4c0 2.6-1.8 4.7-4.6 4.7-1.8 0-2.8-.8-3.7-2.2L3 9.8a1 1 0 0 1 1.6-1.2l.9 1' })]), h('span', { class: 'lb' }, ''));
  // Photos : vignettes, ajout, réglages et affichage de la photo, image de référence, dans un panneau sur la photo
  el.secCount = {};
  el.secCount.photos = h('span', { class: 'badge', hidden: true });
  el.photosBtn = h('button', { class: 'btn sm ib photosbtn', type: 'button', id: 'f-photos', 'aria-expanded': 'false', 'aria-controls': 'f-photos-panel',
    title: tr('Photos du secteur : ajouter, ordonner, remplacer ; affichage sur la photo ; image de référence'),
    onclick: () => showPhotos(el.photosPanel.hidden) },
    svgIco([sv('rect', { x: 2, y: 3, width: 12, height: 10, rx: 1.5 }), sv('path', { d: 'M2.5 11.5l3.5-3.5 2.5 2.5 2-2 3 3' }), sv('circle', { cx: 10.5, cy: 6, r: 1 })]),
    h('span', { class: 'lb' }, tr('Photos')), el.secCount.photos);
  // plein écran, Infos : fiche courte de la voie choisie, à la place de Photos et du zoom (setFsCard) ; Tout ouvre le
  // panneau complet par-dessus la photo (setFsSide)
  const fsIn = (k, attrs) => h('input', { ...attrs, id: 'f-fsc-' + k, autocomplete: 'off', enterkeyhint: 'done',
    oninput: ev => fsCardEdit(k, ev.target.value), onkeydown: ev => { if (ev.key === 'Enter') { ev.preventDefault(); ev.target.blur(); } } });
  const fsLb = (t, inp) => h('label', { class: 'fsclb' }, h('span', { class: 'k' }, t), inp);
  el.fsCardIn = {
    name: fsIn('name', { type: 'text', 'aria-label': tr('Nom'), placeholder: tr('Nom de la voie') }),
    grade: fsIn('grade', { type: 'text', 'aria-label': tr('Cotation'), placeholder: tr('Cotation'), autocapitalize: 'none' }),
    length: fsIn('length', { type: 'number', min: 0, step: 1, inputmode: 'numeric', 'aria-label': tr('Longueur (m)'), placeholder: tr('m') }),
    status: h('select', { id: 'f-fsc-status', 'aria-label': tr('Statut'), onchange: ev => { fsCardEdit('status', ev.target.value); ev.target.blur(); } },
      [['', tr('normale')], ['project', tr('projet')], ['closed', tr('fermée')]].map(([v, t]) => h('option', { value: v }, t))),
  };
  el.fsAll = h('button', { class: 'btn sm', type: 'button', id: 'f-fsall', 'aria-pressed': 'false', title: tr('Tout : la fiche complète et les réglages du secteur, par-dessus la photo'), onclick: () => toggleFsSide() }, tr('Tout'));
  el.fsCard = h('div', { class: 'fscard', id: 'f-fscard', role: 'group', 'aria-label': tr('Fiche de la voie choisie') },
    fsLb(tr('Nom'), el.fsCardIn.name), fsLb(tr('Cotation'), el.fsCardIn.grade), fsLb(tr('Longueur'), el.fsCardIn.length),
    fsLb(tr('Statut'), el.fsCardIn.status), el.fsAll);
  // trois groupes, sans effet hors du plein écran (display: contents) : ce qui est toujours là (Photos, zoom), la voie et
  // l'historique, puis ce qui va et vient (Multi, stylet, photo, saisie, avertissements). En plein écran, les barres
  // gardent ainsi une hauteur fixe : ce qui apparaît défile dans sa rangée au lieu d'en ajouter une (edit.css, .sfs)
  el.bar = h('div', { class: 'stagebar' },
    el.barMain = h('div', { class: 'barmain' }, el.photosBtn,
      el.zoomGrp = h('div', { class: 'zoomgrp', role: 'group', 'aria-label': tr('Zoom de la photo') }, el.zoomRange, el.zoom,
        h('button', { class: 'btn sm', id: 'f-fit', title: tr('Tout voir (F)'), onclick: () => fit() }, tr('Ajuster')))),
    el.fsGrp, el.fsCard,
    h('div', { class: 'barextra' }, el.multiBtn, el.penBtn, el.photoBox, el.bufbox, el.hidden, el.stageNote));

  // superposition de la photo courante : ce que le PDF et le site dessinent (l'éditeur trace toujours tout)
  el.overlay = h('select', { title: tr('Ce que le PDF et le site dessinent sur la photo'), onchange: ev => {
    const p = photo(); if (!p) return;
    pushHistory(); p.overlay = ev.target.value; ev.target.blur();
    syncOverlay(); updateStatus();
  } },
    [['', tr('automatique')], ['full', tr('tout : tracés, cotations, pastilles')], ['lines', tr('tracés et numéros seuls')], ['badges', tr('pastilles seules')], ['none', tr('rien')]].map(([v, t]) => h('option', { value: v }, t)));
  el.overlayNote = h('p', { class: 'note', hidden: true }, tr('Tracés masqués dans le PDF et la page web'));
  el.overlayBox = h('div', { class: 'overlaybox' }, h('label', null, tr('Montrer dans le PDF et la page web : '), el.overlay), el.overlayNote);
  el.tsRows = {};
  el.textBox = h('div', { class: 'textbox' }, h('h3', null, tr('Taille du texte')),
    ...TEXT_SLIDERS.map(([k, label]) => {
      const val = h('span', { class: 'val' });
      const inp = h('input', { type: 'range', id: 'f-ts-' + k, min: 0.3, max: 3, step: 0.05, value: 1,
        'aria-label': tr('Taille des ') + label.toLowerCase(),
        oninput: ev => {
          const p = photo(); if (!p) return;
          field(() => { p.text_scale = { ...tscale(p), [k]: r2(+ev.target.value) }; });
          syncText();
        } });
      const reset = h('button', { class: 'btn sm', id: 'f-tsr-' + k, title: tr('Revenir à 1'), onclick: () => {
        const p = photo(); if (!p || tscale(p)[k] === 1) return;
        pushHistory(); p.text_scale = { ...tscale(p), [k]: 1 }; S.typing = false;
        syncText(); renderSvg(); updateStatus();
      } }, '⟲');
      el.tsRows[k] = { inp, val, reset };
      return h('label', null, label + ' ', val, h('span', { class: 'rangerow' }, inp, reset));
    }),
    el.textNote = h('p', { class: 'note', hidden: true }));
  el.lineCtl = LineStyleCtl({ idp: 'f-pls', inherit: tr('le thème'),
    get: () => { const p = photo(); return (p && p.line_style) || {}; },
    set: s => { const p = photo(); if (p) field(() => { p.line_style = s; }); },
    disabled: () => !photo() });
  el.lineBox = h('div', { class: 'textbox linebox' }, h('h3', null, tr('Tracés')), el.lineCtl.el,
    h('p', { class: 'note' }, tr('Pour toutes les voies de la photo ; chaque voie peut avoir le sien (fiche de la voie, « Sur la photo »). Vue d\'ensemble (photo qui a des zooms) : en tirets tant que le trait est « Hérité ».')));
  el.sname = h('input', { type: 'text', id: 'f-sname', maxlength: 200, oninput: ev => field(() => { S.name = ev.target.value; }) });
  el.sabbr = h('input', { type: 'text', id: 'f-sabbr', maxlength: 4, size: 5, 'aria-describedby': 'f-sabbr-note', oninput: ev => field(() => { S.abbr = ev.target.value.trim(); }) });
  el.sapproach = h('input', { type: 'text', id: 'f-approach', maxlength: 300, placeholder: tr('ex. 5 min depuis le parking'), oninput: ev => field(() => { S.approach = ev.target.value; }) });
  // départ du secteur (point GPS) ; une saisie invalide garde la dernière valeur valide (S.footOk) à l'enregistrement
  const footField = { get foot() { return S.foot; }, set foot(v) { if (v !== S.foot) field(() => { S.foot = v; }); } };
  el.footErr = Autosave.fieldErrors();
  el.sfoot = geoField({ get: () => footField, key: 'foot', label: tr('Départ du secteur'), errSlot: el.footErr.slot, near: () => S.near,
    note: tr('Au pied des voies : la page du secteur en tire un itinéraire et un fichier GPX.'),
    changed: now => { syncFoot(); if (now) S.typing = false; } });
  el.orientRose = buildOrientRose();
  el.orientNote = h('p', { class: 'note', id: 'f-orient-note', 'aria-live': 'polite' });
  el.orientClear = h('button', { class: 'btn sm', type: 'button', id: 'f-orient-clear', hidden: true, title: tr('Retirer l\'orientation du secteur'),
    onclick: () => { if (!S.orientation) return; field(() => { S.orientation = ''; }); S.typing = false; syncOrient(); } }, tr('Effacer'));
  // mise en page du PDF (disposition en vignettes, photos multiples, sauts de page) : rempli par renderPhotoPdf
  el.photoPdf = h('div', { class: 'photopdf', id: 'f-pdf-layout' });
  el.swarn = h('input', { type: 'text', id: 'f-swarn', maxlength: WARN_MAX, placeholder: WARN_EXAMPLE, 'aria-describedby': 'f-swarn-note', oninput: ev => field(() => { S.warning = ev.target.value; }) });
  // même éditeur que les pages, en version compacte (gras, italique, liste, lien ; « Markdown » montre les symboles)
  const sdescEd = docEditor({ value: '', label: tr('Description du secteur'), id: 'f-sdesc', compact: true, placeholder: tr('Le rocher, l\'ambiance, les conseils…'),
    oninput: () => field(() => { S.description = sdescEd.value(); }) });
  // el.sdesc.value : lu et écrit comme un champ (rechargement, annuler) ; ne réécrit pas un texte identique (curseur gardé)
  el.sdesc = { root: sdescEd.root, get value() { return sdescEd.value(); }, set value(v) { if (v !== sdescEd.value()) sdescEd.set(v || ''); } };
  el.list = h('ul', { id: 'routes', role: 'listbox', 'aria-label': tr('Voies') });
  sortable(el.list, { itemSel: 'li', key: e => e.dataset.id, label: e => tr('Voie ') + ((S.routes.find(r => String(r.id) === e.dataset.id) || {}).num || ''),
    enabled: () => !!el.listDnD, undo: false, onMove: (from, to) => moveRouteTo(from, to) });
  el.form = h('div', { class: 'form' });

  el.photosBody = h('div', { class: 'panelbody' });
  el.illBody = h('div', { class: 'panelbody' });
  sortable(el.illBody, { itemSel: '.item', undo: false, key: e => e.dataset.iid, label: e => tr('Illustration ') + (+e.dataset.ill + 1),
    enabled: () => S.illustrations.length > 1, onMove: (from, to) => moveIllTo(from, to, true) });
  el.replaceFile = h('input', { type: 'file', id: 'f-replace-file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadReplace });
  el.illFile = h('input', { type: 'file', id: 'f-ill-file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadIllustration });
  // ----- colonne de droite : onglets Voies, Annotations, Infos et PDF -----
  el.filter = h('input', { type: 'search', id: 'f-filter', placeholder: tr('Filtrer : numéro ou nom'), 'aria-label': tr('Filtrer les voies par numéro ou nom'), autocomplete: 'off',
    oninput: ev => { S.filter = ev.target.value; renderList(); },
    onkeydown: ev => {
      if (ev.key === 'Enter') { const v = visibleRoutes(); if (v.length) { ev.preventDefault(); el.filter.blur(); selectRoute(v[0].id); } }
      else if (ev.key === 'Escape' && el.filter.value) { ev.stopPropagation(); el.filter.value = ''; S.filter = ''; renderList(); }
    } });
  el.count = h('p', { class: 'listcount', hidden: true, 'aria-live': 'polite' });
  el.listEmpty = h('p', { class: 'listempty', hidden: true });
  // voies des secteurs voisins tracées ici (S.borders) : sous la liste, à part (renderBorders)
  el.borderBox = h('section', { class: 'borderbox', id: 'f-borders', 'aria-labelledby': 'f-borders-title' });
  el.dPill = h('span', { class: 'pill' });
  el.dName = h('span', { class: 'nm' });
  // le menu ⋯ de la voie, seul et toujours au même endroit (en tête de la fiche) : la voie dans la liste (routeMenuItems)
  el.routeMenu = kebab(tr('Actions de la voie'), () => routeMenuItems(), { id: 'f-routemenu', title: tr('Actions de la voie : ajouter après, variante, monter, descendre, renuméroter ; simplifier, départ commun, effacer le tracé ; supprimer') });
  el.listMenu = kebab(tr('Autres actions sur la liste des voies'), () => [
    { label: tr('Renuméroter dans l\'ordre de la liste…'), disabled: S.routes.length < 2, note: tr('toute la liste, avec un aperçu'), onclick: () => renumberInOrder() },
    // découper le secteur en zones : sans zone, c'est la seule entrée (la barre des zones n'apparaît qu'avec une zone)
    ...(!sectorParts().length && zoneSource() ? ['-', { label: tr('Découper en zones…'), note: tr('une vue zoomée par zone, tirée sur la photo'), onclick: () => newZone() }] : []),
  ], { id: 'f-listmenu', title: tr('Renuméroter, découper en zones') });
  // saisie rapide : bascule sous les outils de la liste (état mémorisé)
  el.quickBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-quick', 'aria-pressed': String(!!S.quick), onclick: () => toggleQuick(),
    title: tr('Nom et cotation de chaque voie directement dans la liste. Entrée : voie suivante ; sur la dernière, nouvelle voie.') }, tr('✎ Saisie rapide'));
  // « À tracer (n) » : n'affiche que les voies sans tracé complet (bouton absent quand tout est tracé)
  el.todoBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-todo', hidden: true, 'aria-pressed': 'false', onclick: () => toggleTodo(),
    title: tr('Ne montrer que les voies sans tracé (ou avec un seul point)') }, tr('À tracer'));
  // « ◆ Voies choisies (n) » : n'affiche que les voies à fiche détaillée (bouton absent sans voie choisie)
  el.chosenBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-chosen', hidden: true, 'aria-pressed': 'false', onclick: () => toggleChosen(),
    title: tr('Ne montrer que les voies choisies (fiche détaillée dans le PDF)') }, tr('◆ Voies choisies'));
  el.quickBar = h('div', { class: 'quickbar' }, el.quickBtn, h('span', { class: 'note' }, tr('Entrée : voie suivante')), el.todoBtn, el.chosenBtn);
  el.listView = h('div', { id: 'listview' },
    h('div', { class: 'listtools' }, el.filter, h('button', { class: 'btn accent', id: 'f-addroute', onclick: addRoute, title: tr('Ajouter une voie (après la sélection ; les numéros suivants se décalent si besoin)') }, tr('+ Voie')), h('span', { class: 'kebabbox' }, el.listMenu)),
    el.quickBar,
    el.count, el.listEmpty, el.list, el.borderBox);
  el.detailView = h('div', { id: 'detailview', hidden: true },
    // une ligne : retour à la liste, voie précédente / suivante, ⋯ (ajouter après, monter, descendre, supprimer) ; le
    // numéro et le nom, en tête du formulaire, servent de titre (renderForm)
    el.detailHead = h('div', { class: 'detailhead' },
      h('button', { class: 'btn sm', id: 'f-back', title: tr('Revenir à la liste des voies (Échap)'), onclick: () => deselect() }, tr('‹ Voies')),
      h('span', { class: 'sp' }),
      h('button', { class: 'btn sm icon', id: 'f-prev', type: 'button', title: tr('Voie précédente (↑)'), 'aria-label': tr('Voie précédente'), onclick: () => stepRoute(-1) }, '‹'),
      h('button', { class: 'btn sm icon', id: 'f-next', type: 'button', title: tr('Voie suivante (↓)'), 'aria-label': tr('Voie suivante'), onclick: () => stepRoute(1) }, '›'),
      h('span', { class: 'kebabbox' }, el.routeMenu)),
    el.toolBox = h('section', { class: 'toolbox', id: 'toolbox', role: 'group', hidden: true }), el.form);

  // onglet Infos : les données du secteur seules ; l'ordre, l'ajout et la suppression des secteurs se font sur la page
  // du site (menu ⋯ de chaque secteur)
  infoPanel = [
    h('label', null, tr('Nom du secteur'), el.sname),
    h('div', { class: 'row2' }, h('label', null, tr('Approche'), el.sapproach),
      h('div', { class: 'orientfield', role: 'group', 'aria-labelledby': 'f-orient-k', 'aria-describedby': 'f-orient-note' }, h('span', { class: 'k', id: 'f-orient-k' }, tr('Orientation')),
        h('div', { class: 'orientrow' }, el.orientRose, h('div', { class: 'orientout' }, el.orientNote, el.orientClear)))),
    h('div', { class: 'docfield' }, h('span', { class: 'k' }, tr('Description')), el.sdesc.root),
    el.sfoot,
    // interdiction propre au secteur (en plus de celles du site et des voies) ; sa portée (PDF, page web) en infobulle
    h('label', { class: 'warnfield', title: WARN_HELP }, tr('Interdiction / avertissement du secteur'), el.swarn),
    h('p', { class: 'note', id: 'f-swarn-note' }, tr('Vaut pour tout le secteur, en plus de celui du site et de ceux des voies.')),
    h('div', { class: 'abbrrow' }, h('label', null, tr('Abréviation'), el.sabbr),
      h('p', { class: 'note', id: 'f-sabbr-note' }, tr('Écrite devant le numéro des voies de ce secteur tracées dans un secteur voisin (« P12 ») ; vide : l\'initiale du nom.'))),
    h('p', { class: 'note secmgmt', id: 'f-secmgmt' }, tr('Ordre, ajout et suppression des secteurs : '),
      h('a', { href: siteURL(site), onclick: ev => { if (!guardLeave(siteURL(site))) ev.preventDefault(); } }, tr('page du site')), tr(' (menu ⋯ de chaque secteur).')),
    el.trNote = h('p', { class: 'note trbadges', id: 'f-tr', hidden: true })];
  fillTrNote(el.trNote);
  // onglet PDF : l'aperçu des pages (vignette cliquable qui ouvre « Mise en page PDF ») et ses avertissements, la
  // disposition, les sauts de page, les illustrations
  pdfPanel = [
    noBuild() ? h('p', { class: 'note' }, tr('Le PDF ne s\'affiche pas sur cet appareil : vos réglages s\'appliquent à la publication.'))
      : el.pdfThumb = h('div', { class: 'pthbox', id: 'f-pdf-thumb' }),
    el.photoPdf,
    section('ill', tr('Illustrations'), [el.illBody, el.illFile])];
  el.photosPanel = h('section', { class: 'side photopanel', id: 'f-photos-panel', role: 'dialog', 'aria-labelledby': 'f-photos-title', tabindex: -1, hidden: true,
    onkeydown: ev => { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); showPhotos(false); el.photosBtn.focus(); } } },
    h('div', { class: 'photopanelhead' },
      h('h2', { id: 'f-photos-title' }, tr('Photos du secteur')),
      h('button', { class: 'btn sm icon', type: 'button', id: 'f-photos-close', title: tr('Fermer (Échap)'), 'aria-label': tr('Fermer les photos'), onclick: () => { showPhotos(false); el.photosBtn.focus(); } }, '×')),
    el.photosBody, el.replaceFile,
    section('display', tr('Affichage sur la photo'), [el.overlayBox, el.textBox, el.lineBox]),
    section('ref', tr('Image de référence'), [buildRefPanel()]));
  el.annotPanel = h('div', { class: 'annotpanelwrap', id: 'f-annots' });
  TABS = [
    ['routes', tr('Voies'), [el.listView, el.detailView], true],
    ['annots', tr('Annotations'), [el.annotPanel]],
    ['infos', tr('Infos'), infoPanel],
    ['pdf', 'PDF', pdfPanel],
  ];
  el.tabBadge = {}; el.tabBtn = {}; el.tabPanel = {};
  for (const [id, label, kids, flush] of TABS) {
    el.tabBadge[id] = h('span', { class: 'badge', hidden: true });
    el.tabBtn[id] = h('button', { class: 'tab', role: 'tab', id: 'tab-' + id, 'aria-controls': 'tp-' + id, 'aria-selected': 'false', tabindex: -1,
      onclick: () => {
        // téléphone : la fiche ouverte n'a pas de « ‹ Voies » ; toucher l'onglet Voies ramène à la liste
        if (id === 'routes' && S.tab === 'routes' && phone() && !S.fs && S.sel != null && !S.quick) deselect(); else showTab(id);
      }, onkeydown: ev => tabKey(ev, id) }, label, el.tabBadge[id]);
    el.tabPanel[id] = h('div', { class: 'tabpanel' + (flush ? ' flush' : ''), id: 'tp-' + id, role: 'tabpanel', 'aria-labelledby': 'tab-' + id, hidden: true }, ...kids);
  }
  try { sideH = +sessionStorage.getItem(SIDE_KEY) || 0; } catch (e) { /* stockage indisponible */ }
  el.sideToggle = h('button', { type: 'button', id: 'f-side-toggle', class: 'btn sm sidetoggle', 'aria-controls': 'f-side',
    onclick: () => setSideH(sideH > SIDE_MIN + 8 ? SIDE_MIN : Math.round(el.editor.getBoundingClientRect().height * 0.45)) });
  // feuille du téléphone : ‹ voie › et le nom de la voie (un toucher ouvre ou ferme la feuille)
  el.sheetPrev = h('button', { class: 'btn sm icon', type: 'button', id: 'f-sheet-prev', title: tr('Voie précédente'), 'aria-label': tr('Voie précédente'), onclick: () => stepRoute(-1) }, '‹');
  el.sheetNext = h('button', { class: 'btn sm icon', type: 'button', id: 'f-sheet-next', title: tr('Voie suivante'), 'aria-label': tr('Voie suivante'), onclick: () => stepRoute(1) }, '›');
  el.sheetTitle = h('button', { class: 'sheettitle', type: 'button', id: 'f-sheet-title', 'aria-controls': 'f-side', 'aria-expanded': 'false', title: tr('Ouvrir ou fermer le panneau'),
    onclick: () => setSheet(sheetStop === 'ferme' ? 'apercu' : 'ferme') });
  el.sheetHead = h('div', { class: 'sheethead' }, el.sheetPrev, el.sheetTitle, el.sheetSlot = h('div', { class: 'sheetslot' }), el.sheetNext);
  el.sheetGrip = h('div', { class: 'gripbar', role: 'separator', 'aria-orientation': 'horizontal', tabindex: 0,
    'aria-label': tr('Hauteur du panneau : glisser, toucher, ou flèches haut et bas'),
    onkeydown: ev => {
      if (ev.key !== 'ArrowUp' && ev.key !== 'ArrowDown') return;
      ev.preventDefault(); ev.stopPropagation(); // pas la voie précédente / suivante (↑ ↓ de la page)
      if (!phone()) { setSideH(sideH + (ev.key === 'ArrowUp' ? 40 : -40)); return; }
      const i = SHEETS.indexOf(sheetStop) + (ev.key === 'ArrowUp' ? 1 : -1);
      setSheet(SHEETS[Math.max(0, Math.min(SHEETS.length - 1, i))]);
    },
    onpointerdown: ev => {
      ev.preventDefault(); const g = ev.currentTarget; g.setPointerCapture(ev.pointerId);
      const y0 = ev.clientY, h0 = phone() ? sheetPx()[sheetStop] : sideH;
      let moved = false;
      el.side.classList.add('sheetdrag'); // suit le doigt, sans l'animation des crans
      const mv = e => {
        if (Math.abs(e.clientY - y0) > 6) moved = true;
        if (phone()) applySheet(h0 + (y0 - e.clientY)); else setSideH(h0 + (y0 - e.clientY), true);
      };
      const up = e => {
        g.removeEventListener('pointermove', mv); g.removeEventListener('pointerup', up); g.removeEventListener('pointercancel', up);
        el.side.classList.remove('sheetdrag');
        if (!phone()) { setSideH(sideH); return; }
        // toucher sans tirer : cran suivant (du complet, on referme) ; tirer : le cran le plus proche
        if (!moved) setSheet(SHEETS[(SHEETS.indexOf(sheetStop) + 1) % SHEETS.length]);
        else setSheet(nearestSheet(h0 + (y0 - e.clientY)));
      };
      g.addEventListener('pointermove', mv); g.addEventListener('pointerup', up); g.addEventListener('pointercancel', up);
    } }, h('span', { 'aria-hidden': 'true' }));
  el.sideGrip = h('div', { class: 'sidegrip' }, el.sheetGrip, el.sideToggle, el.sheetHead);
  // plein écran, panneau posé sur la photo : poignée (téléphone, tablette en hauteur) et fermeture
  el.fsHead = h('div', { class: 'fsvhead' },
    h('span', { class: 'fsgrip', role: 'separator', 'aria-orientation': 'horizontal', title: tr('Glisser pour agrandir ou réduire le panneau'), onpointerdown: fsGripDown }),
    h('button', { class: 'btn sm ib', type: 'button', id: 'f-fsside-close', title: tr('Fermer le panneau (Échap)'), 'aria-label': tr('Fermer le panneau'), onclick: () => setFsSide(false) }, '✕'));
  el.side = h('aside', { class: 'side', id: 'f-side', 'aria-label': tr('Voies et réglages du secteur') },
    el.fsHead, el.sideGrip,
    h('div', { class: 'tablist', role: 'tablist', 'aria-label': tr('Sections du secteur') }, ...TABS.map(t => el.tabBtn[t[0]])),
    ...TABS.map(t => el.tabPanel[t[0]]));

  // zones du secteur (onglets, syncZoneBar) : au-dessus des outils, elles changent la photo et la liste
  el.zoneBar = h('div', { class: 'zonebar', id: 'f-zones', hidden: true });
  el.main = h('div', { class: 'main' }, h('div', { class: 'stagecol' }, el.guide, el.zoneBar, el.toolbar, h('div', { class: 'stagewrap' }, el.stage, buildMini(), el.annotBox, el.schBox, el.schActs, el.schCard, el.fsBtn, el.photosPanel), el.bar), el.side);
  el.editor = h('div', { class: 'editor' }, el.top, el.banner, el.main);
  app.replaceChildren(el.editor);
  setSideH(sideH || Math.round(el.editor.getBoundingClientRect().height * 0.42) || 300, true);
  applySheet(); syncSheetHead();
  // rotation, fenêtre redimensionnée : passage entre téléphone (feuille à crans) et tablette (glissière)
  window.addEventListener('resize', () => { if (phone()) applySheet(); else setSideH(sideH, true); });
  phoneMQ.addEventListener('change', placeTitle);
  window.addEventListener('resize', keepFieldVisible);
  if (window.visualViewport) window.visualViewport.addEventListener('resize', keepFieldVisible);
  el.side.addEventListener('focusin', keepFieldVisible);
  el.editor.addEventListener('dragenter', ev => { if (hasFiles(ev)) { ev.preventDefault(); dragDepth++; el.dropHint.hidden = false; el.stage.classList.add('dropping'); } });
  el.editor.addEventListener('dragover', ev => { if (hasFiles(ev)) { ev.preventDefault(); ev.dataTransfer.dropEffect = 'copy'; } });
  el.editor.addEventListener('dragleave', ev => { if (hasFiles(ev) && --dragDepth <= 0) { dragDepth = 0; el.dropHint.hidden = true; el.stage.classList.remove('dropping'); } });
  el.editor.addEventListener('drop', async ev => {
    if (!hasFiles(ev)) return;
    ev.preventDefault(); dragDepth = 0; el.dropHint.hidden = true; el.stage.classList.remove('dropping');
    for (const f of [...ev.dataTransfer.files]) await uploadPhotoFile(f);
  });
}

// Repère des traductions du secteur (topo publié en plusieurs langues) : pour chaque autre langue, « EN ✓ » ou ce qui
// reste à traduire et à revoir, avec un lien vers ses lignes de la page Traductions. Compté à l'ouverture du secteur.
function fillTrNote(box) {
  const langs = topoLangs().slice(1);
  if (!langs.length || !CTX.topo || !topo || topo.provisional) return;
  const key = 'sector/' + site + '/' + slug;
  const href = topoURL(CTX.topo, '_traductions') + '#' + key;
  Promise.all(langs.map(l => api('/api/translations?lang=' + encodeURIComponent(l)).then(d => {
    const g = d.groups.find(x => x.key === key);
    let todo = 0, review = 0;
    for (const e of g ? g.entries : []) {
      if (e.translation === '' && !e.name) todo++;
      else if (e.translation !== '' && e.review) review++;
    }
    const parts = [todo ? trn(todo, '{0} à traduire', '{0} à traduire', todo) : '', review ? trn(review, '{0} à revoir', '{0} à revoir', review) : ''].filter(Boolean);
    return h('a', { class: 'trbadge' + (parts.length ? ' todo' : ' ok'), href, lang: l, title: tr('Traductions du secteur : ') + langName(l),
      onclick: ev => { try { localStorage.setItem('topo.trlang.' + CTX.topo, l); } catch (x) { /* ignoré */ } if (!guardLeave(href)) ev.preventDefault(); } },
    l.toUpperCase() + ' ' + (parts.length ? parts.join(', ') : '✓'));
  }, () => null))).then(links => {
    links = links.filter(Boolean);
    if (!links.length) return;
    box.replaceChildren(tr('Traductions : '), ...links.flatMap((a, i) => (i ? [' · ', a] : [a])));
    box.hidden = false;
  });
}
