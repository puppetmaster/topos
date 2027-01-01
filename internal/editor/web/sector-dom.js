'use strict';
// mise en page d'un secteur dans le PDF (model.SectorLayouts)
/* Éditeur de secteur : construction du DOM (el), barre d'outils de la photo, colonne de droite (onglets Voies, Annotations, Infos et PDF), panneau Photos.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initDom(), appelée par editorPage()
   dans l'ordre des fichiers. */

let cur, infoPanel, pdfPanel, PANELS;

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
  el.sideToggle.textContent = expanded ? tr('▾ Masquer le panneau') : tr('▴ Voies');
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
  // question de la cotation : la feuille la montre en entier, boutons compris
  const card = S.ask != null && el.form.querySelector('.askcard');
  if (card) half = Math.min(mh * 0.85, card.offsetHeight + 60);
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
  if (S.ask != null && sheetStop !== 'ferme') el.side.classList.remove('collapsed'); // repliée, la question ne se mesure pas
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
  // Infos ou PDF refermés : retour aux voies, la photo retrouve sa barre
  if (stop === 'ferme' && phone() && (S.tab === 'infos' || S.tab === 'pdf')) showTab('routes');
  sheetStop = stop;
  if (stop === 'ferme' && S.ask != null) { S.ask = null; renderForm(); syncToolbar(); } // question de la cotation passée
  applySheet(); syncSheetHead();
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
  const r = S.tab === 'routes' ? selRoute() : null, other = S.tab !== 'routes' && PANELS.find(t => t[0] === S.tab);
  if (r) {
    const pill = h('span', { class: 'pill' + (r.ext ? ' border' : '') }, r.num || '?');
    pill.style.background = r.ext ? '#fff' : routeBg(r); pill.style.color = r.ext ? r.color : (r.text || '#fff');
    if (r.ext) pill.style.borderColor = r.color;
    el.sheetTitle.replaceChildren(pill, h('b', { class: 'shname' }, r.name || tr('(sans nom)')), r.grade ? h('span', { class: 'shgrade' }, r.grade) : '');
  } else if (other) el.sheetTitle.replaceChildren(h('b', { class: 'shname' }, other[1]));
  else {
    el.sheetTitle.replaceChildren(h('b', { class: 'shname' }, tr('Voies')), h('span', { class: 'shgrade' }, S.routes.length ? trn(S.routes.length, '{0} voie', '{0} voies', S.routes.length) : tr('aucune voie')));
  }
  // outil en cours : sa consigne prend la place du nom (la barre d'outils n'a pas la largeur de la porter)
  const busy = phone() && (S.mode !== 'select' || !!S.startDraw);
  if (busy) el.sheetTitle.replaceChildren(...(r ? [el.sheetTitle.firstElementChild] : []), h('span', { class: 'shname shhint' }, S.chainDone ? el.toolHelp.textContent : el.toolHelp.textContent.split(' · ')[0]));
  el.sheetHead.classList.toggle('sel', !!r);
  const open = sheetStop !== 'ferme';
  el.sheetPrev.hidden = el.sheetNext.hidden = !!other || busy || (open && !!r); // fiche ouverte : « Précédente » et « Suivante » sont à la fin
  el.sheetBack.hidden = !r || busy;
  el.sheetBack.textContent = open ? '‹' : '✕';
  el.sheetBack.title = open ? tr('Fermer la fiche') : tr('Revenir à la liste des voies (Échap)');
  el.sheetBack.setAttribute('aria-label', el.sheetBack.title);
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
  if (menu.parentElement !== home) { if (up) el.sheetPrev.before(menu); else home.append(menu); }
}

// Téléphone : la barre de la photo est en haut de la feuille, sous le pouce et jamais recouverte (elle compte dans la
// hauteur de la feuille fermée) ; ordinateur, tablette et plein écran : au-dessus de la photo.
function placeToolbar() {
  const low = phone() && !S.fs && !S.field;
  if (low) { if (el.toolbar.parentElement !== el.sideGrip) el.sideGrip.append(el.toolbar); }
  else if (el.toolbar.parentElement === el.sideGrip) el.zoneBar.after(el.toolbar);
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
  el.photosPanel.hidden = !on; S.photosFrom = null;
  el.photosBtn.setAttribute('aria-expanded', String(on));
  if (!on) return;
  if (phone() && !S.fs && sheetStop !== 'ferme') { S.photosFrom = S.tab === 'routes' ? sheetStop : 'apercu'; setSheet('ferme'); } // la feuille le couvrirait
  if (sect) openSect(sect);
  el.photosPanel.focus();
}
// fermé par × ou Échap : la feuille revient où elle était, le clavier au bouton qui l'ouvre
function closePhotos() {
  const back = S.photosFrom;
  showPhotos(false);
  if (back && phone() && !S.fs && sheetStop === 'ferme') setSheet(back);
  (el.photosBtn.offsetWidth ? el.photosBtn : $('.morebtn')).focus();
}

// panneaux de la colonne : routes (la liste des voies ou la fiche de celle choisie), annots, infos, pdf. Un seul est
// affiché ; les trois derniers portent « ‹ Retour » (panelHead). Infos et PDF s'ouvrent depuis le menu ⋯ de l'en-tête
// (sectorItems), Annotations avec l'outil Annoter. « photos » et « ref » ouvrent le panneau Photos, « ill » le panneau
// PDF ; « sector » (ancien onglet Secteur) mène aux infos
function showTab(id, focus) {
  if (id === 'photos' || id === 'ref') { showPhotos(true, id === 'ref' ? 'ref' : null); return; }
  if (id === 'ill') { id = 'pdf'; openSect('ill'); }
  if (id === 'sector') id = 'infos';
  const was = S.tab;
  S.tab = id; el.side.dataset.tab = id;
  // quitter le panneau Annotations rend l'outil Sélection : un clic sur la photo choisit de nouveau une voie (sans cela,
  // il traçait un chemin depuis Infos ou PDF)
  if (was === 'annots' && id !== 'annots' && S.mode === 'annot') setMode('select');
  if (id === 'annots') { if (S.mode !== 'annot' && photo()) setMode('annot'); annotPanelSync(); }
  if (id === 'pdf' && PT.stale) pdfThumbSchedule(150); // aperçu du PDF : recalculé à l'ouverture du panneau
  for (const [tid] of PANELS) el.tabPanel[tid].hidden = tid !== id;
  syncSheetHead();
  if (focus && el.panelTitle[id]) el.panelTitle[id].focus();
}

// ouvre un panneau du secteur depuis le menu ⋯ de l'en-tête : la colonne repliée ou la feuille fermée se rouvre
function openPanel(id) {
  if (S.mode !== 'select') setMode('select');
  showTab(id, true);
  if (phone()) setSheet('complet');
  else if (el.side.classList.contains('collapsed')) el.sideToggle.click();
}

// « ‹ Retour » et le titre, en tête des panneaux Annotations, Infos et PDF
function panelHead(id, label) {
  el.panelTitle[id] = h('h2', { id: 'tp-title-' + id, tabindex: -1 }, label);
  return h('div', { class: 'panelhead' }, h('button', { class: 'btn sm panelback', type: 'button', title: tr('Revenir aux voies'), onclick: () => { showTab('routes'); if (phone() && !S.fs) setSheet('apercu'); } }, tr('‹ Retour')), el.panelTitle[id]);
}

// Le secteur lui-même, en tête du menu ⋯ de l'en-tête : ce qui se règle une fois, hors du tracé des voies
const sectorItems = () => [
  { label: tr('Infos du secteur'), note: tr('nom, approche, orientation, avertissement'), onclick: () => openPanel('infos') },
  { label: tr('Photos du secteur'), note: tr('ajouter, ordonner, régler l\'affichage'), onclick: () => showPhotos(true) },
  { label: tr('Mise en page du PDF'), note: tr('disposition, sauts de page, illustrations'), onclick: () => openPanel('pdf') },
  { label: tr('Image à partager'), note: tr('la photo affichée, ses voies et leur liste'), disabled: !photo() || !S.routes.some(r => r.line && r.line.points.length > 1), onclick: () => shareImage(null) },
  '-',
  { label: tr('Saisie rapide'), note: tr('nom et cotation directement dans la liste'), checked: !!S.quick, disabled: !S.routes.length, onclick: () => { if (S.mode !== 'select') setMode('select'); showTab('routes'); toggleQuick(); } },
  { label: tr('Renuméroter dans l\'ordre de la liste…'), disabled: S.routes.length < 2, onclick: () => renumberInOrder() },
  // sans zone, c'est la seule entrée (la barre des zones n'apparaît qu'avec une zone)
  ...(!sectorParts().length && zoneSource() ? [{ label: tr('Découper en zones…'), note: tr('une vue zoomée par zone, tirée sur la photo'), onclick: () => newZone() }] : []),
  '-',
];

// compteurs des photos, illustrations et références sur leurs sections
function renderTabs() {
  const p = photo();
  const used = el.photosBody.querySelector('.f-photo-used');
  if (used && p) used.textContent = photoUsed(p);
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
      : h('span', { class: 'stepnote' }, tr('choisissez une voie, puis « Tracer cette voie »')))));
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
    active: 'sites', guard: guardLeave, sector: true, back: siteURL(site), web: previewSectorPath(site, slug),
    crumbs: [{ label: siteName(), href: siteURL(site), level: 'site', node: siteSelect(site, s => siteURL(s), guardLeave) }, { label: data.name, level: 'sector', node: el.sectorSel }],
    previewItems, menu: sectorItems,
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
  // Barre de la photo : ce qu'on peut faire maintenant, rien d'autre. Sans voie choisie : « Nouvelle voie » et
  // « Ajouter » ; voie choisie : ses relais et son menu ⋯ ; dans un outil : ses commandes et « Terminé » (syncMode).
  el.newBtn = h('button', { class: 'btn ib newroute', type: 'button', id: 'f-new', 'aria-keyshortcuts': 'T', onclick: () => setMode('draw') });
  el.addMenu = kebab(tr('Ajouter au secteur'), () => addItems(), { id: 'f-add', cls: 'btn ib menubtn', text: tr('+ Ajouter'), title: tr('Ajouter une annotation, une photo ou une voie sans tracé') });
  el.addBox = h('span', { class: 'kebabbox' }, el.addMenu);
  // téléphone : la fiche de la voie choisie (ordinateur : elle est dans la colonne)
  el.ficheBtn = h('button', { class: 'btn fichebtn', type: 'button', id: 'f-fiche', title: tr('Nom, cotation, longueur, description'), onclick: () => setSheet('complet') }, tr('Fiche'));
  el.exitBtn = h('button', { class: 'btn sm primary', type: 'button', id: 'f-exit', onclick: () => exitMode() });
  el.dropPtBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-droppt', title: tr('Retirer le dernier point posé (Retour arrière)'), onclick: () => dropDrawPoint() }, tr('Retirer le point'));
  el.drawMore = kebab(tr('Réglages du tracé'), () => drawItems(), { id: 'f-drawmore', title: tr('Aimant, tracé à la chaîne, recommencer') });
  el.drawMoreBox = h('span', { class: 'kebabbox' }, el.drawMore);
  el.finishBtn = h('button', { class: 'btn sm primary', type: 'button', id: 'f-finish', onclick: () => finishDraw() }, tr('✓ Terminer'));
  el.belayMenu = kebab(tr('Type de relais posé par l\'outil'), () => S.belayTypes.map(b => ({
    label: b.label, checked: b.id === (S.belayPick || S.belayDefault), icon: belayIco(b.id),
    onclick: () => pickBelay(b.id),
  })), { text: '…', cls: 'btn sm ib belaymenu', title: tr('Choisir le type de relais') });
  el.belayMenuBox = h('span', { class: 'kebabbox' }, el.belayMenu);
  // consigne de l'outil : au bout de la barre d'outils, au-dessus de la photo (là où l'on regarde) ; une ligne, le texte entier en infobulle
  el.toolHelp = h('div', { class: 'toolhelp', id: 'f-toolhelp', 'aria-live': 'polite' });
  el.toolExtra = h('div', { class: 'toolextra' });
  el.annotBoxBtn = h('button', { class: 'btn small', type: 'button', id: 'f-annotbox', title: tr('Boîte à outils flottante : tout ce qui se pose sur la photo'), onclick: () => toggleAnnotBox(!annotBoxOpen()) }, tr('Boîte à outils'));
  el.annotBox = h('div', { class: 'annotbox', role: 'region', 'aria-label': tr('Boîte à outils'), hidden: true },
    h('div', { class: 'annotboxhead', title: tr('Glisser pour déplacer') }, h('strong', null, tr('Boîte à outils')),
      h('button', { class: 'btn small', type: 'button', title: tr('Fermer la boîte à outils'), 'aria-label': tr('Fermer la boîte à outils'), onclick: () => { toggleAnnotBox(false); el.annotBoxBtn.focus(); } }, '×')), h('div'));
  // calage d'une image de référence (barre bleue) : ce qu'on fait et comment en sortir, en vue (pas seulement Échap)
  el.calTitle = h('span', { class: 'caltitle' });
  el.calDone = h('button', { class: 'btn sm', type: 'button', id: 'f-cal-done', onclick: () => leaveModes() });
  el.calBox = h('div', { class: 'calbox', role: 'group', 'aria-label': tr('Calage de l\'image de référence'), hidden: true }, el.calTitle, el.calDone);
  el.toolbar = h('div', { class: 'toolbar', role: 'toolbar', 'aria-label': tr('Outils de la photo') });
  // suite de la barre (voie choisie, actions de l'outil, actions du tracé, nœud partagé) : ajoutée avec la barre de la
  // voie, plus bas
  el.guide = h('div', { class: 'guide', hidden: true });

  // actions sur le tracé de la voie choisie (outil Sélection), à droite de la barre d'outils. Type du ou des nœuds
  // sélectionnés (un menu), prolonger un bout, retirer ; les outils du tracé suivent (el.traceGrp).
  el.nodeBar = h('div', { class: 'nodegrp', role: 'group', 'aria-label': tr('Type du ou des nœuds sélectionnés'), hidden: true });
  el.extendBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-extend', hidden: true, 'aria-pressed': 'false', onclick: () => startExtend(el.extendBtn.dataset.end) });
  el.removePtBtn = h('button', { class: 'btn sm ib', type: 'button', id: 'f-removept', onclick: () => removeSelPts() },
    svgIco([sv('path', { d: 'M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5' })]), h('span', { class: 'lb' }, tr('Retirer')));
  // outils du tracé de la voie choisie : type des relais (un menu qui les liste tous) ; tout le reste (simplifier, départs,
  // aimant, positions automatiques, effacer) dans un menu ⋯. Contenu et état : syncBelayBox.
  el.relayMenu = kebab(tr('Relais de la voie'), () => relayMenuItems(), { id: 'f-relaymenu', cls: 'btn sm ib menubtn',
    title: tr('Relais de la voie et leur type (point choisi : B relais oui/non, Maj+B type suivant)') });
  el.traceMore = kebab(tr('Autres actions sur le tracé'), () => [...barItems(), ...traceItems(selRoute())].flatMap(it => it.danger ? ['-', it] : [it]),
    { id: 'f-tracemore', cls: 'btn sm icon kebab', title: tr('Simplifier, départs, aimant, positions automatiques, effacer le tracé') });
  el.traceGrp = h('div', { class: 'tracegrp', id: 'f-tracegrp', role: 'group', 'aria-label': tr('Outils du tracé de la voie choisie'), hidden: true },
    el.relayMenu, el.traceMore);
  // voie choisie dans la barre d'outils (une seule barre au-dessus de la photo, jamais sur la photo) : pastille, nom et
  // cotation après les outils, puis à droite les actions sur le tracé (outil Sélection) et le nœud partagé
  el.ctxNum = h('span', { class: 'ctxnum', 'aria-hidden': 'true' });
  el.ctxName = h('span', { class: 'ctxname' });
  el.ctxRoute = h('span', { class: 'ctxroute', hidden: true }, el.ctxNum, el.ctxName);
  el.ctxActs = h('div', { class: 'ctxacts', id: 'f-ctxbar', role: 'group', 'aria-label': tr('Actions sur le tracé de la voie choisie'), hidden: true },
    el.extendBtn, el.nodeBar, el.removePtBtn);
  buildSchema();
  el.ov.before(el.schDraw);
  el.toolbar.append(el.calBox, el.ficheBtn, el.ctxRoute, el.toolExtra, el.ctxActs, el.traceGrp, el.newBtn, el.addBox, el.sharedGrp, el.toolHelp, el.exitBtn);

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
  // ----- colonne de droite : la liste des voies ou la fiche de celle choisie -----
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
  // saisie rapide : ouverte par le menu ⋯ de l'en-tête ; le bouton, sous le filtre, n'est là que pour en sortir (syncListTools)
  el.quickBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-quick', 'aria-pressed': String(!!S.quick), onclick: () => toggleQuick(),
    title: tr('Nom et cotation de chaque voie directement dans la liste. Entrée : voie suivante ; sur la dernière, nouvelle voie.') }, tr('✎ Saisie rapide'));
  // « À tracer (n) » : n'affiche que les voies sans tracé complet (bouton absent quand tout est tracé)
  el.todoBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-todo', hidden: true, 'aria-pressed': 'false', onclick: () => toggleTodo(),
    title: tr('Ne montrer que les voies sans tracé (ou avec un seul point)') }, tr('À tracer'));
  // « ◆ Voies choisies (n) » : n'affiche que les voies à fiche détaillée (bouton absent sans voie choisie)
  el.chosenBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-chosen', hidden: true, 'aria-pressed': 'false', onclick: () => toggleChosen(),
    title: tr('Ne montrer que les voies choisies (fiche détaillée dans le PDF)') }, tr('◆ Voies choisies'));
  el.quickNote = h('span', { class: 'note' }, tr('Entrée : voie suivante'));
  el.quickBar = h('div', { class: 'quickbar' }, el.quickBtn, el.quickNote, el.todoBtn, el.chosenBtn);
  el.addRouteBtn = h('button', { class: 'btn accent', id: 'f-addroute', onclick: addRoute, title: tr('Ajouter une voie (après la sélection ; les numéros suivants se décalent si besoin)') }, tr('+ Voie'));
  el.listView = h('div', { id: 'listview' },
    el.listTools = h('div', { class: 'listtools' }, el.filter, el.addRouteBtn),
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

  // panneau Infos : les données du secteur seules ; l'ordre, l'ajout et la suppression des secteurs se font sur la page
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
  // panneau PDF : l'aperçu des pages (vignette cliquable qui ouvre « Mise en page PDF ») et ses avertissements, la
  // disposition, les sauts de page, les illustrations
  pdfPanel = [
    noBuild() ? h('p', { class: 'note' }, tr('Le PDF ne s\'affiche pas sur cet appareil : vos réglages s\'appliquent à la publication.'))
      : el.pdfThumb = h('div', { class: 'pthbox', id: 'f-pdf-thumb' }),
    el.photoPdf,
    section('ill', tr('Illustrations'), [el.illBody, el.illFile])];
  el.photosPanel = h('section', { class: 'side photopanel', id: 'f-photos-panel', role: 'dialog', 'aria-labelledby': 'f-photos-title', tabindex: -1, hidden: true,
    onkeydown: ev => { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); closePhotos(); } } },
    h('div', { class: 'photopanelhead' },
      h('h2', { id: 'f-photos-title' }, tr('Photos du secteur')),
      h('button', { class: 'btn sm icon', type: 'button', id: 'f-photos-close', title: tr('Fermer (Échap)'), 'aria-label': tr('Fermer les photos'), onclick: () => closePhotos() }, '×')),
    el.photosBody, el.replaceFile,
    section('display', tr('Affichage sur la photo'), [el.overlayBox, el.textBox, el.lineBox]),
    section('ref', tr('Image de référence'), [buildRefPanel()]));
  el.annotPanel = h('div', { class: 'annotpanelwrap', id: 'f-annots' });
  el.tabPanel = {}; el.panelTitle = {};
  PANELS = [
    ['routes', tr('Voies'), [el.listView, el.detailView]],
    ['annots', tr('Annotations'), [el.annotPanel]],
    ['infos', tr('Infos du secteur'), infoPanel],
    ['pdf', tr('Mise en page du PDF'), pdfPanel],
  ];
  for (const [id, label, kids] of PANELS) {
    const main = id === 'routes';
    el.tabPanel[id] = h('div', { class: 'tabpanel' + (main ? ' flush' : ''), id: 'tp-' + id, role: 'region', 'aria-label': main ? label : null, 'aria-labelledby': main ? null : 'tp-title-' + id, hidden: true }, main ? null : panelHead(id, label), ...kids);
  }
  try { sideH = +sessionStorage.getItem(SIDE_KEY) || 0; } catch (e) { /* stockage indisponible */ }
  el.sideToggle = h('button', { type: 'button', id: 'f-side-toggle', class: 'btn sm sidetoggle', 'aria-controls': 'f-side',
    onclick: () => setSideH(sideH > SIDE_MIN + 8 ? SIDE_MIN : Math.round(el.editor.getBoundingClientRect().height * 0.45)) });
  // feuille du téléphone : ‹ voie › et le nom de la voie (un toucher ouvre ou ferme la feuille)
  el.sheetPrev = h('button', { class: 'btn sm icon', type: 'button', id: 'f-sheet-prev', title: tr('Voie précédente'), 'aria-label': tr('Voie précédente'), onclick: () => stepRoute(-1) }, '‹');
  el.sheetNext = h('button', { class: 'btn sm icon', type: 'button', id: 'f-sheet-next', title: tr('Voie suivante'), 'aria-label': tr('Voie suivante'), onclick: () => stepRoute(1) }, '›');
  el.sheetTitle = h('button', { class: 'sheettitle', type: 'button', id: 'f-sheet-title', 'aria-controls': 'f-side', 'aria-expanded': 'false', title: tr('Ouvrir ou fermer le panneau'),
    onclick: () => setSheet(sheetStop === 'ferme' ? 'apercu' : 'ferme') });
  // voie choisie : ✕ revient à la liste ; fiche ouverte : ‹ la referme (syncSheetHead)
  el.sheetBack = h('button', { class: 'btn sm icon', type: 'button', id: 'f-sheet-back', onclick: () => { if (sheetStop === 'ferme') deselect(); else setSheet('ferme'); } });
  el.sheetHead = h('div', { class: 'sheethead' }, el.sheetBack, el.sheetTitle, el.sheetSlot = h('div', { class: 'sheetslot' }), el.sheetPrev, el.sheetNext);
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
    ...PANELS.map(t => el.tabPanel[t[0]]));

  // zones du secteur (onglets, syncZoneBar) : au-dessus des outils, elles changent la photo et la liste
  el.zoneBar = h('div', { class: 'zonebar', id: 'f-zones', hidden: true });
  el.main = h('div', { class: 'main' }, h('div', { class: 'stagecol' }, el.guide, el.zoneBar, el.toolbar, h('div', { class: 'stagewrap' }, el.stage, buildMini(), el.annotBox, el.schBox, el.schActs, el.schCard, el.fsBtn, el.photosPanel), el.bar), el.side);
  el.editor = h('div', { class: 'editor' }, el.top, el.banner, el.main);
  app.replaceChildren(el.editor);
  setSideH(sideH || Math.round(el.editor.getBoundingClientRect().height * 0.42) || 300, true);
  applySheet(); syncSheetHead();
  // rotation, fenêtre redimensionnée : passage entre téléphone (feuille à crans) et tablette (glissière)
  window.addEventListener('resize', () => { if (phone()) applySheet(); else setSideH(sideH, true); });
  // téléphone : la barre d'outils, dans la feuille, change parfois de hauteur (deux rangées) ; la photo s'arrête au-dessus
  new ResizeObserver(() => { if (phone() && !S.fs && sheetStop === 'ferme' && !el.side.classList.contains('sheetdrag') && el.sideGrip.offsetHeight !== peekPx) applySheet(); }).observe(el.sideGrip);
  phoneMQ.addEventListener('change', () => { renderForm(); placeTitle(); placeToolbar(); applySheet(); });
  placeToolbar();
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
